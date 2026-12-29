package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dalroot/gramagent/internal/botconn"
)

// Bot panel routes: the bot is the agent's full control panel in
// Telegram — two-way chat with long-poll, media both ways, tasks the
// owner controls with glass buttons, notifications and settings.
// Approval cards live in bot.go; everything here is owner-only by
// construction (the runtime ignores everyone else).

func (s *Server) botReady(w http.ResponseWriter) bool {
	if s.bot == nil {
		writeError(w, http.StatusServiceUnavailable, "bot_not_configured", "bot connector is not configured")
		return false
	}
	return true
}

// handleBotMessages long-polls owner events (GET /bot/messages?wait=&after=).
func (s *Server) handleBotMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	if !s.botReady(w) {
		return
	}
	wait := queryInt(r, "wait", 0)
	if wait > 110 {
		wait = 110
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	events := s.bot.WaitBotEvents(r.Context(), after, time.Duration(wait)*time.Second)
	if events == nil {
		events = []botconn.BotEvent{}
	}
	next := after
	for _, ev := range events {
		if ev.ID > next {
			next = ev.ID
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "events": events, "next_after": next})
}

type botReplyRequest struct {
	Text    string `json:"text"`
	ReplyTo int    `json:"reply_to"`
}

// handleBotReply sends a chat reply to the owner (POST /bot/reply).
func (s *Server) handleBotReply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	if !s.botReady(w) {
		return
	}
	var in botReplyRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Text) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "text is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	msgID, err := s.bot.Reply(ctx, in.Text, in.ReplyTo)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "bot_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message_id": msgID})
}

// handleBotTyping shows "typing…" to the owner (POST /bot/typing).
func (s *Server) handleBotTyping(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	if !s.botReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := s.bot.Typing(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "bot_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type botEditRequest struct {
	MessageID int    `json:"message_id"`
	Text      string `json:"text"`
}

// handleBotEdit edits an agent-sent bot message (POST /bot/edit).
func (s *Server) handleBotEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	if !s.botReady(w) {
		return
	}
	var in botEditRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.MessageID <= 0 || strings.TrimSpace(in.Text) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "message_id and text are required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.bot.EditBotMessage(ctx, in.MessageID, in.Text); err != nil {
		writeError(w, http.StatusServiceUnavailable, "bot_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type botMediaRequest struct {
	Path    string `json:"path"`
	Caption string `json:"caption"`
	Kind    string `json:"kind"`
}

// handleBotMedia sends a local media file to the owner (POST /bot/media).
func (s *Server) handleBotMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	if !s.botReady(w) {
		return
	}
	var in botMediaRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Path) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "path is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 110*time.Second)
	defer cancel()
	msgID, err := s.bot.SendMediaFile(ctx, in.Path, in.Caption, in.Kind)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "bot_error", err.Error())
		return
	}
	s.audit("bot-media", "", "ok", in.Path)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message_id": msgID})
}

type botTaskRequest struct {
	Title  string `json:"title"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

// handleBotTasks lists tasks (GET) or registers one (POST /bot/tasks).
func (s *Server) handleBotTasks(w http.ResponseWriter, r *http.Request) {
	if !s.botReady(w) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tasks": s.bot.Tasks()})
	case http.MethodPost:
		var in botTaskRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Title) == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "title is required")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		task, err := s.bot.CreateTask(ctx, in.Title, in.Status, in.Detail)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": task})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET or POST")
	}
}

type botTaskUpdateRequest struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

// handleBotTaskUpdate changes a task's status (POST /bot/tasks/update).
func (s *Server) handleBotTaskUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	if !s.botReady(w) {
		return
	}
	var in botTaskUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.ID == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "id is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	task, err := s.bot.UpdateTask(ctx, in.ID, in.Status, in.Detail)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": task})
}

type botNotifyRequest struct {
	Text    string                 `json:"text"`
	Urgent  bool                   `json:"urgent"`
	Buttons []botconn.NotifyButton `json:"buttons"`
}

// handleBotNotify sends a result/news notification (POST /bot/notify).
// Suppressed when the owner turned notifications off, unless urgent.
func (s *Server) handleBotNotify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	if !s.botReady(w) {
		return
	}
	var in botNotifyRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Text) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "text is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	msgID, sent, err := s.bot.Notify(ctx, in.Text, in.Urgent, in.Buttons)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "bot_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": sent, "message_id": msgID})
}

// handleBotSettings reads (GET) or updates (POST) panel preferences.
func (s *Server) handleBotSettings(w http.ResponseWriter, r *http.Request) {
	if !s.botReady(w) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": s.bot.PanelSettings()})
	case http.MethodPost:
		var in botconn.PanelSettings
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
			return
		}
		out, err := s.bot.UpdatePanelSettings(in)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "bot_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": out})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET or POST")
	}
}
