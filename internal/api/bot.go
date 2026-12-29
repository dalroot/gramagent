package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dalroot/gramagent/internal/approvals"
)

// Approval and bot-connector routes. Every sensitive step is an
// approval card: before a bot exists the card goes from the AgentGram
// account and the user replies «تأیید»/«رد»; after setup the card
// arrives in the bot with glass buttons and is edited in place after
// the click. The bot token never appears in any response.

type approvalCreateRequest struct {
	Title       string `json:"title"`
	Details     string `json:"details"`
	Destination string `json:"destination"`
	Chat        string `json:"chat"`
	TimeoutSecs int    `json:"timeout_seconds"`
}

// handleApprovals creates an approval card (POST /approvals, and the
// bot-connector alias POST /bot/approvals).
func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if s.bot == nil {
			writeError(w, http.StatusServiceUnavailable, "bot_not_configured", "bot connector is not configured")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "approvals": s.bot.PendingApprovals()})
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	if s.bot == nil {
		writeError(w, http.StatusServiceUnavailable, "bot_not_configured", "bot connector is not configured")
		return
	}
	var in approvalCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(in.Title) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "title is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	req, err := s.bot.RequestApproval(ctx, in.Title, in.Details, in.Destination, in.Chat, time.Duration(in.TimeoutSecs)*time.Second)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "approval_error", err.Error())
		return
	}
	s.audit("approval-request", req.Chat, "ok", req.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "approval": req})
}

// handleApproval reads one approval card, optionally long-polling
// with ?wait=<seconds> until the user decides (GET /approvals/:id,
// alias GET /bot/approvals/:id).
func (s *Server) handleApproval(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	if s.bot == nil {
		writeError(w, http.StatusServiceUnavailable, "bot_not_configured", "bot connector is not configured")
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/bot/approvals/"), "/")
	id = strings.Trim(strings.TrimPrefix(id, "/approvals/"), "/")
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusBadRequest, "bad_request", "missing approval id")
		return
	}
	wait := queryInt(r, "wait", 0)
	if wait > 110 {
		wait = 110
	}
	req, err := s.bot.WaitApproval(r.Context(), id, time.Duration(wait)*time.Second)
	if errors.Is(err, approvals.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "approval request not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "approval_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "approval": req})
}

// handleBotStatus reports the connected bot (GET /bot/status).
func (s *Server) handleBotStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return
	}
	if s.bot == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bot": map[string]any{"connected": false, "running": false}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bot": s.bot.Status()})
}

type botSendRequest struct {
	Text string `json:"text"`
}

// handleBotSend sends a message to the owner through the bot
// (POST /bot/send).
func (s *Server) handleBotSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	if s.bot == nil {
		writeError(w, http.StatusServiceUnavailable, "bot_not_configured", "bot connector is not configured")
		return
	}
	var in botSendRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Text) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "text is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	msgID, err := s.bot.SendToOwner(ctx, in.Text)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "bot_error", err.Error())
		return
	}
	s.audit("bot-send", "", "ok", strconv.Itoa(msgID))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message_id": msgID})
}

type botSetupRequest struct {
	Mode        string `json:"mode"` // "connect" or "create"
	Name        string `json:"name"`
	Username    string `json:"username"`
	TokenFile   string `json:"token_file"`
	OwnerChatID int64  `json:"owner_chat_id"`
	Chat        string `json:"chat"` // approver chat for the pre-bot card
}

// handleBotSetup connects an existing bot or creates a new one
// (POST /bot/setup). Both paths wait for the user's approval card
// before anything is stored or created.
func (s *Server) handleBotSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	if s.bot == nil {
		writeError(w, http.StatusServiceUnavailable, "bot_not_configured", "bot connector is not configured")
		return
	}
	var in botSetupRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 110*time.Second)
	defer cancel()
	var err error
	switch in.Mode {
	case "connect":
		_, err = s.bot.ConnectExisting(ctx, in.TokenFile, in.OwnerChatID, in.Chat)
	case "create":
		_, err = s.bot.CreateBot(ctx, in.Name, in.Username, in.OwnerChatID, in.Chat, nil)
	default:
		writeError(w, http.StatusBadRequest, "bad_request", `mode must be "connect" or "create"`)
		return
	}
	if err != nil {
		s.audit("bot-setup", in.Chat, "error: "+err.Error(), in.Mode)
		writeError(w, http.StatusServiceUnavailable, "bot_setup_error", err.Error())
		return
	}
	s.bot.Start(context.Background())
	s.audit("bot-setup", in.Chat, "ok", in.Mode)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bot": s.bot.Status()})
}
