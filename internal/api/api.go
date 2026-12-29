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
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dalroot/gramagent/internal/approvals"
	"github.com/dalroot/gramagent/internal/audit"
	"github.com/dalroot/gramagent/internal/botconn"
	"github.com/dalroot/gramagent/internal/client"
	"github.com/dalroot/gramagent/internal/config"
	"github.com/dalroot/gramagent/internal/events"
)

// Server is the local HTTP API server.
type Server struct {
	addr          string
	token         string
	client        *client.Client
	events        *events.Sink
	proxyPath     string
	autoReadPath  string
	allowlistPath string
	auditPath     string
	approvals     *approvals.Store
	bot           *botconn.Service
	// sender is the Telegram surface approval requests need. It is
	// the client in production and a fake in tests.
	sender approvalSender
	srv    *http.Server
}

// approvalSender is what the approval handlers need from Telegram.
type approvalSender interface {
	PeerInfo(ctx context.Context, target string) (client.PeerInfo, error)
	Send(ctx context.Context, peer, text string) (int, error)
	Edit(ctx context.Context, peer string, msgID int, text string) error
	AllowChat(ctx context.Context, allowlistPath, target string) (bool, error)
}

// New builds a Server. The client must already be started by the daemon.
// proxyPath is the proxy.json file (0600) the /proxy routes read/write;
// autoReadPath is the auto-read.json file (0600) the /auto-read routes
// read/write; allowlistPath is the allowlist.json file (0600);
// auditPath is the audit.jsonl file (0600).
func New(addr, token string, c *client.Client, sink *events.Sink, proxyPath, autoReadPath, allowlistPath, auditPath string, approvalStore *approvals.Store, botService *botconn.Service) *Server {
	s := &Server{addr: addr, token: token, client: c, events: sink, proxyPath: proxyPath, autoReadPath: autoReadPath, allowlistPath: allowlistPath, auditPath: auditPath, approvals: approvalStore, bot: botService}
	if c != nil {
		s.sender = c
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/status", s.handleStatus)
	mux.HandleFunc("/whoami", s.handleWhoami)
	mux.HandleFunc("/chats", s.handleChats)
	mux.HandleFunc("/read", s.handleRead)
	mux.HandleFunc("/export", s.handleExport)
	mux.HandleFunc("/export-chat", s.handleExportChat)
	mux.HandleFunc("/download", s.handleDownload)
	mux.HandleFunc("/send", s.handleSend)
	mux.HandleFunc("/send-photo", s.handleSendPhoto)
	mux.HandleFunc("/send-video", s.handleSendVideo)
	mux.HandleFunc("/click", s.handleClick)
	mux.HandleFunc("/join", s.handleJoin)
	mux.HandleFunc("/search", s.handleSearch)
	mux.HandleFunc("/proxy", s.handleProxy)
	mux.HandleFunc("/proxy/clear", s.handleProxyClear)
	mux.HandleFunc("/proxy/test", s.handleProxyTest)
	mux.HandleFunc("/proxy/import", s.handleProxyImport)
	mux.HandleFunc("/auto-read", s.handleAutoRead)
	mux.HandleFunc("/allowlist", s.handleAllowlist)
	mux.HandleFunc("/allowlist/add", s.handleAllowlistAdd)
	mux.HandleFunc("/allowlist/remove", s.handleAllowlistRemove)
	mux.HandleFunc("/settings", s.handleSettings)
	mux.HandleFunc("/settings/profile", s.handleSettingsProfile)
	mux.HandleFunc("/settings/username", s.handleSettingsUsername)
	mux.HandleFunc("/settings/privacy", s.handleSettingsPrivacy)
	mux.HandleFunc("/settings/notify", s.handleSettingsNotify)
	mux.HandleFunc("/settings/block", s.handleSettingsBlock)
	mux.HandleFunc("/settings/unblock", s.handleSettingsUnblock)
	mux.HandleFunc("/settings/revoke-session", s.handleSettingsRevokeSession)
	mux.HandleFunc("/settings/photo", s.handleSettingsPhoto)
	mux.HandleFunc("/settings/photo-delete", s.handleSettingsPhotoDelete)
	mux.HandleFunc("/business", s.handleBusiness)
	mux.HandleFunc("/business/timezones", s.handleBusinessTimezones)
	mux.HandleFunc("/business/hours", s.handleBusinessHours)
	mux.HandleFunc("/business/location", s.handleBusinessLocation)
	mux.HandleFunc("/business/greeting", s.handleBusinessGreeting)
	mux.HandleFunc("/business/away", s.handleBusinessAway)
	mux.HandleFunc("/business/intro", s.handleBusinessIntro)
	mux.HandleFunc("/business/links", s.handleBusinessLinks)
	mux.HandleFunc("/business/links/create", s.handleBusinessLinkCreate)
	mux.HandleFunc("/business/links/edit", s.handleBusinessLinkEdit)
	mux.HandleFunc("/business/links/delete", s.handleBusinessLinkDelete)
	mux.HandleFunc("/business/links/resolve", s.handleBusinessLinkResolve)
	mux.HandleFunc("/business/bots", s.handleBusinessBots)
	mux.HandleFunc("/business/bots/connect", s.handleBusinessBotConnect)
	mux.HandleFunc("/business/bots/disconnect", s.handleBusinessBotDisconnect)
	mux.HandleFunc("/business/bots/pause", s.handleBusinessBotPause)
	mux.HandleFunc("/business/bots/disable-peer", s.handleBusinessBotDisablePeer)
	mux.HandleFunc("/business/bots/confirm", s.handleBusinessBotConfirm)
	mux.HandleFunc("/business/ads", s.handleBusinessAds)
	mux.HandleFunc("/business/folder-tags", s.handleBusinessFolderTags)
	mux.HandleFunc("/business/emoji-status", s.handleBusinessEmojiStatus)
	mux.HandleFunc("/quick-replies", s.handleQuickReplies)
	mux.HandleFunc("/quick-replies/messages", s.handleQuickReplyMessages)
	mux.HandleFunc("/quick-replies/add", s.handleQuickReplyAdd)
	mux.HandleFunc("/quick-replies/send", s.handleQuickReplySend)
	mux.HandleFunc("/quick-replies/edit", s.handleQuickReplyEdit)
	mux.HandleFunc("/quick-replies/delete-messages", s.handleQuickReplyDeleteMessages)
	mux.HandleFunc("/quick-replies/rename", s.handleQuickReplyRename)
	mux.HandleFunc("/quick-replies/reorder", s.handleQuickReplyReorder)
	mux.HandleFunc("/quick-replies/delete", s.handleQuickReplyDelete)
	mux.HandleFunc("/quick-replies/check", s.handleQuickReplyCheck)
	mux.HandleFunc("/events", s.handleEvents)
	mux.HandleFunc("/approvals", s.handleApprovals)
	mux.HandleFunc("/approvals/", s.handleApproval)
	mux.HandleFunc("/bot/status", s.handleBotStatus)
	mux.HandleFunc("/bot/send", s.handleBotSend)
	mux.HandleFunc("/bot/setup", s.handleBotSetup)
	mux.HandleFunc("/bot/approvals", s.handleApprovals)
	mux.HandleFunc("/bot/approvals/", s.handleApproval)
	mux.HandleFunc("/bot/messages", s.handleBotMessages)
	mux.HandleFunc("/bot/reply", s.handleBotReply)
	mux.HandleFunc("/bot/typing", s.handleBotTyping)
	mux.HandleFunc("/bot/edit", s.handleBotEdit)
	mux.HandleFunc("/bot/media", s.handleBotMedia)
	mux.HandleFunc("/bot/tasks", s.handleBotTasks)
	mux.HandleFunc("/bot/tasks/update", s.handleBotTaskUpdate)
	mux.HandleFunc("/bot/notify", s.handleBotNotify)
	mux.HandleFunc("/bot/settings", s.handleBotSettings)
	s.srv = &http.Server{
		Addr:         addr,
		Handler:      s.authMiddleware(mux),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 120 * time.Second,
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

// checkAllowed enforces the chat allowlist for a chat-targeted
// action. It writes the error response and returns false when the
// chat is not allowed.
func (s *Server) checkAllowed(ctx context.Context, w http.ResponseWriter, target string) bool {
	allowed, err := s.client.AllowChat(ctx, s.allowlistPath, target)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return false
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "not_allowed", fmt.Sprintf("chat %q is not in the allowlist", target))
		return false
	}
	return true
}

// audit records a mutating action in the audit log. Best effort: a
// failed write never fails the action.
func (s *Server) audit(action, chat, result, detail string) {
	_ = audit.Log(s.auditPath, audit.Entry{Action: action, Chat: chat, Result: result, Detail: detail})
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
	offset := queryInt(r, "offset_id", 0)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if !s.checkAllowed(ctx, w, chat) {
		return
	}
	msgs, err := s.client.History(ctx, chat, limit, offset)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("read", chat, "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "messages": msgs})
}

// handleExport returns a chat's full history as one JSON payload
// (oldest first). Query: ?chat=X&max=N (max 0 = all).
func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	chat := strings.TrimSpace(r.URL.Query().Get("chat"))
	if chat == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "missing ?chat=")
		return
	}
	max := queryInt(r, "max", 0)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	if !s.checkAllowed(ctx, w, chat) {
		return
	}
	msgs, err := s.client.ExportHistory(ctx, chat, max)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("export", chat, "ok", strconv.Itoa(len(msgs)))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chat": chat, "count": len(msgs), "messages": msgs})
}

// handleExportChat exports a chat in the official Telegram Desktop
// format (result.json and/or messages.html with media) into a
// directory on the daemon host and returns where it landed.
// Query: ?chat=X&format=json|html|both&out=dir&from=YYYY-MM-DD&to=YYYY-MM-DD
// &media=photos,videos,...&no_media=true&size_limit_mb=N&max=N
// (format defaults to both; out defaults to export-<chat>-<date>).
func (s *Server) handleExportChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	chat := strings.TrimSpace(r.URL.Query().Get("chat"))
	if chat == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "missing ?chat=")
		return
	}
	format := strings.TrimSpace(r.URL.Query().Get("format"))
	if format == "" {
		format = "both"
	}
	switch format {
	case "json", "html", "both":
	default:
		writeError(w, http.StatusBadRequest, "bad_request", "unknown format (want json, html or both)")
		return
	}
	from, err := parseQueryDate(r.URL.Query().Get("from"), true)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "bad from date: "+err.Error())
		return
	}
	to, err := parseQueryDate(r.URL.Query().Get("to"), false)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "bad to date: "+err.Error())
		return
	}
	var mediaMap map[string]bool
	switch {
	case r.URL.Query().Get("no_media") == "true":
		mediaMap = map[string]bool{}
	case strings.TrimSpace(r.URL.Query().Get("media")) != "":
		mediaMap = map[string]bool{}
		for _, name := range strings.Split(r.URL.Query().Get("media"), ",") {
			name = strings.TrimSpace(name)
			switch name {
			case "photos", "videos", "voice", "round", "stickers", "gifs", "files":
				mediaMap[name] = true
			default:
				writeError(w, http.StatusBadRequest, "bad_request", "unknown media type "+name)
				return
			}
		}
	}
	out := strings.TrimSpace(r.URL.Query().Get("out"))
	if out == "" {
		out = "export-" + sanitizeDirName(chat) + "-" + time.Now().Format("20060102-150405")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	if !s.checkAllowed(ctx, w, chat) {
		return
	}
	rep, err := s.client.ExportChatOfficial(ctx, chat, client.ExportOptions{
		Format:    client.ExportFormat(format),
		From:      from,
		To:        to,
		Media:     mediaMap,
		SizeLimit: int64(queryInt(r, "size_limit_mb", 0)) * 1024 * 1024,
		Max:       queryInt(r, "max", 0),
		OutDir:    out,
	})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("export-chat", chat, "ok", rep.Dir)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "chat": rep.ChatName, "chat_type": rep.ChatType,
		"format": format, "message_count": rep.MessageCount,
		"media_files": rep.MediaFiles, "media_skipped": rep.MediaSkipped,
		"dir": rep.Dir, "result_json": rep.ResultJSON, "messages_html": rep.MessagesHTML,
	})
}

// sanitizeDirName strips a chat name down to filename-safe runes.
func sanitizeDirName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "chat"
	}
	return b.String()
}

// parseQueryDate parses a YYYY-MM-DD or RFC3339 query date. A bare
// date means the start of the day (from) or the end of the day (to).
func parseQueryDate(s string, isFrom bool) (time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		if isFrom {
			return t, nil
		}
		return t.Add(24*time.Hour - time.Second), nil
	}
	return time.Parse(time.RFC3339, s)
}

// handleDownload downloads a photo message into a directory on the
// daemon host and returns where it landed.
// Query: ?chat=X&message_id=N&out=dir (out defaults to ".").
func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	chat := strings.TrimSpace(r.URL.Query().Get("chat"))
	messageID := queryInt(r, "message_id", 0)
	if chat == "" || messageID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "missing ?chat= or ?message_id=")
		return
	}
	out := strings.TrimSpace(r.URL.Query().Get("out"))
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	if !s.checkAllowed(ctx, w, chat) {
		return
	}
	res, err := s.client.DownloadPhoto(ctx, chat, messageID, out)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("download", chat, "ok", res.Path)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chat": chat, "message_id": res.MessageID, "path": res.Path, "width": res.Width, "height": res.Height, "bytes": res.Bytes, "size_type": res.SizeType})
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Chat    string `json:"chat"`
		Text    string `json:"text"`
		ReplyTo int    `json:"reply_to"`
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
	if !s.checkAllowed(ctx, w, req.Chat) {
		s.audit("send", req.Chat, "error: not in allowlist", "")
		return
	}
	id, err := s.client.SendReply(ctx, req.Chat, req.Text, req.ReplyTo)
	if err != nil {
		s.audit("send", req.Chat, "error: "+err.Error(), "")
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	detail := ""
	if req.ReplyTo > 0 {
		detail = fmt.Sprintf("reply_to=%d", req.ReplyTo)
	}
	s.audit("send", req.Chat, "ok", detail)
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
	if !s.checkAllowed(ctx, w, req.Chat) {
		s.audit("send-photo", req.Chat, "error: not in allowlist", req.File)
		return
	}
	id, err := s.client.SendPhoto(ctx, req.Chat, req.File, req.Caption)
	if err != nil {
		s.audit("send-photo", req.Chat, "error: "+err.Error(), req.File)
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("send-photo", req.Chat, "ok", req.File)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message_id": id})
}

// handleSendVideo uploads a local video file and sends it as a video.
// Body: {"chat": "...", "file": "/abs/path.mp4", "caption": "..."}.
// The file path is read by the daemon on this machine. The timeout is
// generous: a large video upload can take minutes on a slow link.
func (s *Server) handleSendVideo(w http.ResponseWriter, r *http.Request) {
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
	ctx, cancel := context.WithTimeout(r.Context(), 600*time.Second)
	defer cancel()
	if !s.checkAllowed(ctx, w, req.Chat) {
		s.audit("send-video", req.Chat, "error: not in allowlist", req.File)
		return
	}
	id, err := s.client.SendVideo(ctx, req.Chat, req.File, req.Caption)
	if err != nil {
		s.audit("send-video", req.Chat, "error: "+err.Error(), req.File)
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("send-video", req.Chat, "ok", req.File)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message_id": id})
}

// handleJoin joins a private channel or group via an invite link or hash,
// or a public channel/group by username.
// Body: {"link": "https://t.me/+HASH"} or {"hash": "HASH"} or
// {"username": "name"} or {"link": "https://t.me/name"}.
func (s *Server) handleJoin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Link     string `json:"link"`
		Hash     string `json:"hash"`
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	var id int64
	var title string
	var err error
	if strings.TrimSpace(req.Username) != "" {
		id, title, err = s.client.JoinPublic(ctx, req.Username)
	} else {
		hash := strings.TrimSpace(req.Hash)
		if hash == "" {
			hash = strings.TrimSpace(req.Link)
		}
		if hash == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "link, hash or username is required")
			return
		}
		trimmed := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(hash, "https://"), "http://"), "t.me/")
		if strings.HasPrefix(trimmed, "+") || strings.HasPrefix(trimmed, "joinchat/") || req.Hash != "" {
			id, title, err = s.client.JoinInvite(ctx, hash)
		} else {
			id, title, err = s.client.JoinPublic(ctx, hash)
		}
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("join", strconv.FormatInt(id, 10), "ok", title)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chat_id": id, "title": title})
}

// handleSearch runs Telegram's public search for users, groups and
// channels. Query: /search?q=<text>&limit=20.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "q is required")
		return
	}
	limit := 20
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	results, err := s.client.SearchPublic(ctx, q, limit)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("search", q, "ok", strconv.Itoa(len(results)))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "results": results})
}

// handleClick presses an inline callback button on a bot message.
// Body: {"chat": "...", "message_id": N, "data_base64": "..."} or
// {"chat": "...", "message_id": N, "data_text": "..."} — the data as
// carried by a button in a /read or /export response.
func (s *Server) handleClick(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Chat       string `json:"chat"`
		MessageID  int    `json:"message_id"`
		DataBase64 string `json:"data_base64"`
		DataText   string `json:"data_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Chat) == "" || req.MessageID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "chat and message_id are required")
		return
	}
	data, err := client.DecodeCallbackData(req.DataBase64, req.DataText)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	detail := "message_id=" + strconv.Itoa(req.MessageID)
	if !s.checkAllowed(ctx, w, req.Chat) {
		s.audit("click", req.Chat, "error: not in allowlist", detail)
		return
	}
	ans, err := s.client.ClickCallback(ctx, req.Chat, req.MessageID, data)
	if err != nil {
		s.audit("click", req.Chat, "error: "+err.Error(), detail)
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("click", req.Chat, "ok", detail)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chat": req.Chat, "message_id": req.MessageID, "answer": ans})
}

// handleSettings returns the full account snapshot: profile, privacy
// rules, notification settings, sessions, blocked users, 2FA status.
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	settings, err := s.client.Settings(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": settings})
}

// handleSettingsProfile updates profile fields. Body:
// {"first_name": "...", "last_name": "...", "about": "..."}.
// Only the fields present are changed; at least one is required.
func (s *Server) handleSettingsProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		FirstName *string `json:"first_name"`
		LastName  *string `json:"last_name"`
		About     *string `json:"about"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	prof, err := s.client.UpdateProfile(ctx, client.ProfileUpdate{
		FirstName: req.FirstName,
		LastName:  req.LastName,
		About:     req.About,
	})
	if err != nil {
		s.audit("settings-profile", "", "error: "+err.Error(), "")
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("settings-profile", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "profile": prof})
}

// handleSettingsUsername sets the account username. Body:
// {"username": "..."}. An empty username removes it.
func (s *Server) handleSettingsUsername(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Username *string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if req.Username == nil {
		writeError(w, http.StatusBadRequest, "bad_request", "username is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	prof, err := s.client.UpdateUsername(ctx, *req.Username)
	if err != nil {
		s.audit("settings-username", "", "error: "+err.Error(), *req.Username)
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("settings-username", "", "ok", *req.Username)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "profile": prof})
}

// handleSettingsPrivacy sets one privacy key's rule. Body:
// {"key": "last_seen", "rule": "contacts", "allow": [123], "deny": [456]}.
// rule is everybody, contacts or nobody.
func (s *Server) handleSettingsPrivacy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Key   string  `json:"key"`
		Rule  string  `json:"rule"`
		Allow []int64 `json:"allow"`
		Deny  []int64 `json:"deny"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Key) == "" || strings.TrimSpace(req.Rule) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "key and rule are required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	rule, err := s.client.SetPrivacy(ctx, req.Key, req.Rule, req.Allow, req.Deny)
	if err != nil {
		s.audit("settings-privacy", "", "error: "+err.Error(), req.Key+"="+req.Rule)
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("settings-privacy", "", "ok", req.Key+"="+req.Rule)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "key": req.Key, "privacy": rule})
}

// handleSettingsNotify reads or updates notification settings. Body:
// {"peer": "...", "show_previews": true, "silent": false, "mute_until": 0}.
// peer is empty for the global (users) default. With no value fields
// it only returns the current settings.
func (s *Server) handleSettingsNotify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Peer         string `json:"peer"`
		ShowPreviews *bool  `json:"show_previews"`
		Silent       *bool  `json:"silent"`
		MuteUntil    *int   `json:"mute_until"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if req.ShowPreviews == nil && req.Silent == nil && req.MuteUntil == nil {
		cur, err := s.client.GetNotify(ctx, req.Peer)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "peer": req.Peer, "notify": cur})
		return
	}
	updated, err := s.client.UpdateNotify(ctx, client.NotifyUpdate{
		Peer:         req.Peer,
		ShowPreviews: req.ShowPreviews,
		Silent:       req.Silent,
		MuteUntil:    req.MuteUntil,
	})
	if err != nil {
		s.audit("settings-notify", req.Peer, "error: "+err.Error(), "")
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("settings-notify", req.Peer, "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "peer": req.Peer, "notify": updated})
}

// handleSettingsBlock adds a peer to the blocklist. Body: {"chat": "..."}.
func (s *Server) handleSettingsBlock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Chat string `json:"chat"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Chat) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "chat is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if !s.checkAllowed(ctx, w, req.Chat) {
		s.audit("settings-block", req.Chat, "error: not in allowlist", "")
		return
	}
	ok, err := s.client.Block(ctx, req.Chat)
	if err != nil {
		s.audit("settings-block", req.Chat, "error: "+err.Error(), "")
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("settings-block", req.Chat, "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "blocked": ok, "chat": req.Chat})
}

// handleSettingsUnblock removes a peer from the blocklist.
// Body: {"chat": "..."}.
func (s *Server) handleSettingsUnblock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Chat string `json:"chat"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Chat) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "chat is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if !s.checkAllowed(ctx, w, req.Chat) {
		s.audit("settings-unblock", req.Chat, "error: not in allowlist", "")
		return
	}
	ok, err := s.client.Unblock(ctx, req.Chat)
	if err != nil {
		s.audit("settings-unblock", req.Chat, "error: "+err.Error(), "")
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("settings-unblock", req.Chat, "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unblocked": ok, "chat": req.Chat})
}

// handleSettingsRevokeSession terminates one session by hash.
// Body: {"hash": 123456789}. The current session cannot be revoked.
func (s *Server) handleSettingsRevokeSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Hash int64 `json:"hash"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if req.Hash == 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "hash is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.RevokeSession(ctx, req.Hash)
	if err != nil {
		s.audit("settings-revoke-session", "", "error: "+err.Error(), fmt.Sprintf("hash=%d", req.Hash))
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("settings-revoke-session", "", "ok", fmt.Sprintf("hash=%d", req.Hash))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "revoked": ok, "hash": req.Hash})
}

// handleSettingsPhoto uploads a local image file and sets it as the
// profile photo. Body: {"file": "/abs/path.jpg"}.
func (s *Server) handleSettingsPhoto(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.File) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "file is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	id, err := s.client.SetProfilePhoto(ctx, req.File)
	if err != nil {
		s.audit("settings-photo", "", "error: "+err.Error(), req.File)
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("settings-photo", "", "ok", req.File)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "photo_id": id})
}

// handleSettingsPhotoDelete deletes the current profile photo.
func (s *Server) handleSettingsPhotoDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	id, err := s.client.DeleteProfilePhoto(ctx)
	if err != nil {
		s.audit("settings-photo-delete", "", "error: "+err.Error(), "")
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	s.audit("settings-photo-delete", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "photo_id": id})
}

// handleProxy returns the current user proxy setting (GET, secrets
// masked) or sets it (POST). POST body:
// {"type": "socks5"|"http"|"mtproto", "host": "...", "port": 443,
//
//	"username": "...", "password": "...", "secret": "..."}.
//
// A change applies on the next daemon start; the running daemon keeps
// its existing connection.
func (s *Server) handleProxy(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		p, err := config.LoadProxy(s.proxyPath)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "proxy_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "proxy": p.View()})
	case http.MethodPost:
		var req struct {
			Type     string `json:"type"`
			Host     string `json:"host"`
			Port     int    `json:"port"`
			Username string `json:"username"`
			Password string `json:"password"`
			Secret   string `json:"secret"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
			return
		}
		p := config.ProxyConfig{
			Type:     config.ProxyType(strings.ToLower(strings.TrimSpace(req.Type))),
			Host:     strings.TrimSpace(req.Host),
			Port:     req.Port,
			Username: req.Username,
			Password: req.Password,
			Secret:   strings.TrimSpace(req.Secret),
		}
		if err := config.SaveProxy(s.proxyPath, p); err != nil {
			s.audit("proxy-set", "", "error: "+err.Error(), string(p.Type))
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		s.audit("proxy-set", "", "ok", string(p.Type))
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"proxy": p.View(),
			"note":  "applies on next daemon start",
		})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET or POST")
	}
}

// handleProxyClear removes the user proxy setting (POST).
func (s *Server) handleProxyClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	if err := config.SaveProxy(s.proxyPath, config.ProxyConfig{Type: config.ProxyNone}); err != nil {
		s.audit("proxy-clear", "", "error: "+err.Error(), "")
		writeError(w, http.StatusServiceUnavailable, "proxy_error", err.Error())
		return
	}
	s.audit("proxy-clear", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"proxy": config.ProxyConfig{Type: config.ProxyNone}.View(),
		"note":  "applies on next daemon start",
	})
}

// handleProxyTest verifies the configured proxy can reach Telegram
// (POST). It builds a throwaway client and performs the full MTProto
// handshake; it never logs in and never touches the daemon's session.
func (s *Server) handleProxyTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	p, err := config.LoadProxy(s.proxyPath)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "proxy_error", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if err := client.TestProxyConnection(ctx, s.client.AppID(), s.client.AppHash(), p); err != nil {
		writeError(w, http.StatusServiceUnavailable, "proxy_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "proxy": p.View(), "reachable": true})
}

// handleProxyImport imports a proxy from a share link (POST).
// Body: {"link": "https://t.me/proxy?..."}.
func (s *Server) handleProxyImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Link string `json:"link"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	p, err := client.ParseProxyLink(req.Link)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := config.SaveProxy(s.proxyPath, p); err != nil {
		s.audit("proxy-import", "", "error: "+err.Error(), "")
		writeError(w, http.StatusServiceUnavailable, "proxy_error", err.Error())
		return
	}
	s.audit("proxy-import", "", "ok", string(p.Type))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"proxy": p.View(),
		"note":  "applies on next daemon start",
	})
}

// handleAutoRead returns the auto-read flag (GET) or sets it (POST).
// POST body: {"enabled": true|false}. A change takes effect
// immediately: the daemon re-reads the flag on every new message, so
// no restart is needed.
func (s *Server) handleAutoRead(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		enabled, err := config.LoadAutoRead(s.autoReadPath)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "auto_read_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "auto_read": map[string]any{"enabled": enabled}})
	case http.MethodPost:
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
			return
		}
		if req.Enabled == nil {
			writeError(w, http.StatusBadRequest, "bad_request", "enabled is required")
			return
		}
		if err := config.SaveAutoRead(s.autoReadPath, *req.Enabled); err != nil {
			s.audit("auto-read", "", "error: "+err.Error(), fmt.Sprintf("enabled=%v", *req.Enabled))
			writeError(w, http.StatusServiceUnavailable, "auto_read_error", err.Error())
			return
		}
		s.audit("auto-read", "", "ok", fmt.Sprintf("enabled=%v", *req.Enabled))
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"auto_read": map[string]any{"enabled": *req.Enabled},
			"note":      "applies immediately, no restart needed",
		})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET or POST")
	}
}

// handleAllowlist returns the chat allowlist (GET). An empty list
// means "allow all".
func (s *Server) handleAllowlist(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	l, err := config.LoadAllowlist(s.allowlistPath)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "allowlist_error", err.Error())
		return
	}
	chats := l.Chats
	if chats == nil {
		chats = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "allowlist": map[string]any{"chats": chats}})
}

// handleAllowlistAdd adds a chat to the allowlist (POST).
// Body: {"chat": "..."} (numeric ID or username).
func (s *Server) handleAllowlistAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Chat string `json:"chat"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	chat := strings.TrimSpace(req.Chat)
	if chat == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "chat is required")
		return
	}
	l, err := config.LoadAllowlist(s.allowlistPath)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "allowlist_error", err.Error())
		return
	}
	for _, c := range l.Chats {
		if config.NormalizeChatRef(c) == config.NormalizeChatRef(chat) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "allowlist": map[string]any{"chats": l.Chats}})
			return
		}
	}
	l.Chats = append(l.Chats, chat)
	if err := config.SaveAllowlist(s.allowlistPath, l); err != nil {
		writeError(w, http.StatusServiceUnavailable, "allowlist_error", err.Error())
		return
	}
	s.audit("allowlist-add", chat, "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "allowlist": map[string]any{"chats": l.Chats}})
}

// handleAllowlistRemove removes a chat from the allowlist (POST).
// Body: {"chat": "..."}.
func (s *Server) handleAllowlistRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	var req struct {
		Chat string `json:"chat"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	chat := strings.TrimSpace(req.Chat)
	if chat == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "chat is required")
		return
	}
	l, err := config.LoadAllowlist(s.allowlistPath)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "allowlist_error", err.Error())
		return
	}
	kept := l.Chats[:0]
	for _, c := range l.Chats {
		if config.NormalizeChatRef(c) != config.NormalizeChatRef(chat) {
			kept = append(kept, c)
		}
	}
	l.Chats = kept
	if l.Chats == nil {
		l.Chats = []string{}
	}
	if err := config.SaveAllowlist(s.allowlistPath, l); err != nil {
		writeError(w, http.StatusServiceUnavailable, "allowlist_error", err.Error())
		return
	}
	s.audit("allowlist-remove", chat, "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "allowlist": map[string]any{"chats": l.Chats}})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	limit := queryInt(r, "limit", 50)
	after := strings.TrimSpace(r.URL.Query().Get("after"))
	var evs []events.Event
	if after != "" {
		evs = s.events.After(after, limit)
	} else {
		evs = s.events.Recent(limit)
	}
	cursor := ""
	if len(evs) > 0 {
		cursor = evs[len(evs)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "events": evs, "cursor": cursor})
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
