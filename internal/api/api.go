// Package api is the local HTTP API the daemon exposes to agents.
//
// It listens on 127.0.0.1 only and requires a Bearer token on every
// request. It never exposes Telegram credentials: agents talk to
// GramAgent, and only the daemon talks to Telegram.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dalroot/gramagent/internal/client"
	"github.com/dalroot/gramagent/internal/events"
)

// Server is the local HTTP API server.
type Server struct {
	addr   string
	token  string
	client *client.Client
	events *events.Sink
	srv    *http.Server
}

// New builds a Server. The client must already be started by the daemon.
func New(addr, token string, c *client.Client, sink *events.Sink) *Server {
	s := &Server{addr: addr, token: token, client: c, events: sink}
	mux := http.NewServeMux()
	mux.HandleFunc("/status", s.handleStatus)
	mux.HandleFunc("/whoami", s.handleWhoami)
	mux.HandleFunc("/chats", s.handleChats)
	mux.HandleFunc("/read", s.handleRead)
	mux.HandleFunc("/send", s.handleSend)
	mux.HandleFunc("/send-photo", s.handleSendPhoto)
	mux.HandleFunc("/events", s.handleEvents)
	s.srv = &http.Server{
		Addr:         addr,
		Handler:      s.authMiddleware(mux),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
	}
	return s
}

// Start serves until ctx is done, then shuts down gracefully.
func (s *Server) Start(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		errCh <- s.srv.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.srv.Shutdown(shutCtx)
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid or missing Bearer token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	st, err := s.client.Status(ctx)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"logged_in": false,
			"error":     err.Error(),
		})
		return
	}
	out := map[string]any{"ok": true, "logged_in": st.Authorized}
	if st.User != nil {
		out["user"] = client.FromTGUser(st.User)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleWhoami(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	u, err := s.client.Self(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "not_logged_in", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": client.FromTGUser(u)})
}

func (s *Server) handleChats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	limit := queryInt(r, "limit", 20)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	dialogs, err := s.client.Dialogs(ctx, limit)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chats": dialogs})
}

func (s *Server) handleRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	chat := strings.TrimSpace(r.URL.Query().Get("chat"))
	if chat == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "missing ?chat=")
		return
	}
	limit := queryInt(r, "limit", 20)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	msgs, err := s.client.History(ctx, chat, limit)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "messages": msgs})
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Chat string `json:"chat"`
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Chat) == "" || strings.TrimSpace(req.Text) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "chat and text are required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	id, err := s.client.Send(ctx, req.Chat, req.Text)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message_id": id})
}

// handleSendPhoto uploads a local image file and sends it as a photo.
// Body: {"chat": "...", "file": "/abs/path.jpg", "caption": "..."}.
// The file path is read by the daemon on this machine.
func (s *Server) handleSendPhoto(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Chat    string `json:"chat"`
		File    string `json:"file"`
		Caption string `json:"caption"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Chat) == "" || strings.TrimSpace(req.File) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "chat and file are required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	id, err := s.client.SendPhoto(ctx, req.Chat, req.File, req.Caption)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message_id": id})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	limit := queryInt(r, "limit", 50)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "events": s.events.Recent(limit)})
}

func queryInt(r *http.Request, key string, def int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, errCode, msg string) {
	writeJSON(w, code, map[string]any{
		"ok":    false,
		"error": map[string]any{"code": errCode, "message": msg},
	})
}
