// Telegram Business routes: the account-owner Business surface and
// quick replies. See docs/business-capabilities.md for the full
// capability matrix.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dalroot/gramagent/internal/client"
)

// recipientsJSON is the shared recipient-selection body. With no
// category set it defaults to all chats (the Telegram client
// default).
type recipientsJSON struct {
	ExistingChats   bool    `json:"existing_chats"`
	NewChats        bool    `json:"new_chats"`
	Contacts        bool    `json:"contacts"`
	NonContacts     bool    `json:"non_contacts"`
	ExcludeSelected bool    `json:"exclude_selected"`
	Users           []int64 `json:"users"`
	ExcludeUsers    []int64 `json:"exclude_users"`
}

func (r recipientsJSON) recipients() client.Recipients {
	rec := client.Recipients{
		ExistingChats:   r.ExistingChats,
		NewChats:        r.NewChats,
		Contacts:        r.Contacts,
		NonContacts:     r.NonContacts,
		ExcludeSelected: r.ExcludeSelected,
		Users:           r.Users,
	}
	if !rec.ExistingChats && !rec.NewChats && !rec.Contacts && !rec.NonContacts {
		rec.ExistingChats, rec.NewChats, rec.Contacts, rec.NonContacts = true, true, true, true
	}
	return rec
}

func (r recipientsJSON) botRecipients() client.BotRecipients {
	return client.BotRecipients{Recipients: r.recipients(), ExcludeUsers: r.ExcludeUsers}
}

// decodeBody decodes a JSON request body, writing a 400 on failure.
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return false
	}
	return true
}

// telegramError audits and writes a 503 for a failed Telegram call.
func (s *Server) telegramError(w http.ResponseWriter, action, chat string, err error) {
	s.audit(action, chat, "error: "+err.Error(), "")
	writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
}

func postOnly(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return false
	}
	return true
}

func getOnly(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
		return false
	}
	return true
}

// handleBusiness returns the Telegram Business snapshot.
func (s *Server) handleBusiness(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	biz, err := s.client.Business(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "business": biz})
}

// handleBusinessTimezones lists timezones for opening hours.
func (s *Server) handleBusinessTimezones(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	tzs, err := s.client.Timezones(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "timezones": tzs})
}

// handleBusinessHours sets or clears opening hours. Body:
// {"timezone_id": "...", "spec": "mon 09:00-18:00,..."} or
// {"timezone_id": "...", "weekly_open": [{"start_minute":0,"end_minute":60}]}
// or {"clear": true}.
func (s *Server) handleBusinessHours(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		TimezoneID string                  `json:"timezone_id"`
		Spec       string                  `json:"spec"`
		WeeklyOpen []client.WeeklyInterval `json:"weekly_open"`
		Clear      bool                    `json:"clear"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if req.Clear {
		ok, err := s.client.ClearWorkHours(ctx)
		if err != nil {
			s.telegramError(w, "business-hours-clear", "", err)
			return
		}
		s.audit("business-hours-clear", "", "ok", "")
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "cleared": true})
		return
	}
	intervals := req.WeeklyOpen
	if strings.TrimSpace(req.Spec) != "" {
		parsed, err := client.ParseWorkHoursSpec(req.Spec)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		intervals = parsed
	}
	hours, err := s.client.SetWorkHours(ctx, req.TimezoneID, intervals)
	if err != nil {
		s.telegramError(w, "business-hours", "", err)
		return
	}
	s.audit("business-hours", "", "ok", req.TimezoneID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "work_hours": hours})
}

// handleBusinessLocation sets or clears the business location.
// Body: {"address": "...", "lat": 0.0, "long": 0.0} or {"clear": true}.
func (s *Server) handleBusinessLocation(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Address string   `json:"address"`
		Lat     *float64 `json:"lat"`
		Long    *float64 `json:"long"`
		Clear   bool     `json:"clear"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if req.Clear {
		ok, err := s.client.ClearBusinessLocation(ctx)
		if err != nil {
			s.telegramError(w, "business-location-clear", "", err)
			return
		}
		s.audit("business-location-clear", "", "ok", "")
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "cleared": true})
		return
	}
	loc, err := s.client.SetBusinessLocation(ctx, req.Address, req.Lat, req.Long)
	if err != nil {
		s.telegramError(w, "business-location", "", err)
		return
	}
	s.audit("business-location", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "location": loc})
}

// handleBusinessGreeting configures the greeting automation. Body:
// {"shortcut_id": 1, "no_activity_days": 0, "recipients": {...}} or
// {"clear": true}.
func (s *Server) handleBusinessGreeting(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		ShortcutID     int            `json:"shortcut_id"`
		NoActivityDays int            `json:"no_activity_days"`
		Recipients     recipientsJSON `json:"recipients"`
		Clear          bool           `json:"clear"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if req.Clear {
		ok, err := s.client.ClearGreeting(ctx)
		if err != nil {
			s.telegramError(w, "business-greeting-clear", "", err)
			return
		}
		s.audit("business-greeting-clear", "", "ok", "")
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "cleared": true})
		return
	}
	greeting, err := s.client.SetGreeting(ctx, req.ShortcutID, req.Recipients.recipients(), req.NoActivityDays)
	if err != nil {
		s.telegramError(w, "business-greeting", "", err)
		return
	}
	s.audit("business-greeting", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "greeting": greeting})
}

// handleBusinessAway configures the away automation. Body:
// {"shortcut_id": 1, "schedule": "always|outside_work_hours|custom",
// "start_date": 0, "end_date": 0, "offline_only": false,
// "recipients": {...}} or {"clear": true}.
func (s *Server) handleBusinessAway(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		ShortcutID  int            `json:"shortcut_id"`
		Schedule    string         `json:"schedule"`
		StartDate   int64          `json:"start_date"`
		EndDate     int64          `json:"end_date"`
		OfflineOnly bool           `json:"offline_only"`
		Recipients  recipientsJSON `json:"recipients"`
		Clear       bool           `json:"clear"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if req.Clear {
		ok, err := s.client.ClearAway(ctx)
		if err != nil {
			s.telegramError(w, "business-away-clear", "", err)
			return
		}
		s.audit("business-away-clear", "", "ok", "")
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "cleared": true})
		return
	}
	away, err := s.client.SetAway(ctx, req.ShortcutID, req.Schedule, req.StartDate, req.EndDate, req.OfflineOnly, req.Recipients.recipients())
	if err != nil {
		s.telegramError(w, "business-away", "", err)
		return
	}
	s.audit("business-away", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "away": away})
}

// handleBusinessIntro sets or clears the business introduction.
// Body: {"title": "...", "description": "...", "sticker_id": 0,
// "sticker_hash": 0} or {"clear": true}.
func (s *Server) handleBusinessIntro(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		StickerID   int64  `json:"sticker_id"`
		StickerHash int64  `json:"sticker_hash"`
		Clear       bool   `json:"clear"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if req.Clear {
		ok, err := s.client.ClearIntro(ctx)
		if err != nil {
			s.telegramError(w, "business-intro-clear", "", err)
			return
		}
		s.audit("business-intro-clear", "", "ok", "")
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "cleared": true})
		return
	}
	intro, err := s.client.SetIntro(ctx, req.Title, req.Description, req.StickerID, req.StickerHash)
	if err != nil {
		s.telegramError(w, "business-intro", "", err)
		return
	}
	s.audit("business-intro", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "intro": intro})
}

// handleBusinessLinks lists business chat links.
func (s *Server) handleBusinessLinks(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	links, err := s.client.ChatLinks(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "links": links})
}

// handleBusinessLinkCreate creates a business chat link. Body:
// {"message": "...", "title": "..."}.
func (s *Server) handleBusinessLinkCreate(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Message string `json:"message"`
		Title   string `json:"title"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	link, err := s.client.CreateChatLink(ctx, req.Message, req.Title)
	if err != nil {
		s.telegramError(w, "business-link-create", "", err)
		return
	}
	s.audit("business-link-create", "", "ok", link.Slug)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "link": link})
}

// handleBusinessLinkEdit edits a business chat link. Body:
// {"slug": "...", "message": "...", "title": "..."}.
func (s *Server) handleBusinessLinkEdit(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Slug    string `json:"slug"`
		Message string `json:"message"`
		Title   string `json:"title"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	link, err := s.client.EditChatLink(ctx, req.Slug, req.Message, req.Title)
	if err != nil {
		s.telegramError(w, "business-link-edit", "", err)
		return
	}
	s.audit("business-link-edit", "", "ok", link.Slug)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "link": link})
}

// handleBusinessLinkDelete deletes a business chat link. Body:
// {"slug": "..."}.
func (s *Server) handleBusinessLinkDelete(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Slug string `json:"slug"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.DeleteChatLink(ctx, req.Slug)
	if err != nil {
		s.telegramError(w, "business-link-delete", "", err)
		return
	}
	s.audit("business-link-delete", "", "ok", req.Slug)
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "deleted": true})
}

// handleBusinessLinkResolve opens a business chat link. Body:
// {"slug": "..."}.
func (s *Server) handleBusinessLinkResolve(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Slug string `json:"slug"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	resolved, err := s.client.ResolveChatLink(ctx, req.Slug)
	if err != nil {
		s.telegramError(w, "business-link-resolve", "", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "resolved": resolved})
}

// handleBusinessBots lists connected business bots.
func (s *Server) handleBusinessBots(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	bots, err := s.client.ConnectedBots(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bots": bots})
}

// handleBusinessBotConnect connects a business bot. Body:
// {"bot": "@bot", "rights": ["reply", ...] | "all",
// "recipients": {...}}.
func (s *Server) handleBusinessBotConnect(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Bot        string          `json:"bot"`
		Rights     json.RawMessage `json:"rights"`
		Recipients recipientsJSON  `json:"recipients"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Bot) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "bot is required")
		return
	}
	rights, err := parseRightsJSON(req.Rights)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	info, err := s.client.ConnectBot(ctx, req.Bot, req.Recipients.botRecipients(), rights)
	if err != nil {
		s.telegramError(w, "business-bot-connect", "", err)
		return
	}
	s.audit("business-bot-connect", "", "ok", req.Bot)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bot": info})
}

// parseRightsJSON accepts a rights array (["reply", ...]), the
// string "all", or a BotRights object.
func parseRightsJSON(raw json.RawMessage) (client.BotRights, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return client.BotRights{}, nil
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err == nil {
		return client.ParseBotRights(strings.Join(names, ","))
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		return client.ParseBotRights(single)
	}
	var obj client.BotRights
	if err := json.Unmarshal(raw, &obj); err == nil {
		return obj, nil
	}
	return client.BotRights{}, errInvalidRights
}

var errInvalidRights = &rightsError{}

type rightsError struct{}

func (e *rightsError) Error() string {
	return "rights must be an array of right names, \"all\", or a rights object"
}

// handleBusinessBotDisconnect disconnects a business bot. Body:
// {"bot": "@bot"}.
func (s *Server) handleBusinessBotDisconnect(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Bot string `json:"bot"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Bot) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "bot is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.DisconnectBot(ctx, req.Bot)
	if err != nil {
		s.telegramError(w, "business-bot-disconnect", "", err)
		return
	}
	s.audit("business-bot-disconnect", "", "ok", req.Bot)
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "disconnected": true})
}

// handleBusinessBotPause pauses/resumes bot handling for a chat.
// Body: {"chat": "...", "paused": true}.
func (s *Server) handleBusinessBotPause(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Chat   string `json:"chat"`
		Paused *bool  `json:"paused"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Chat) == "" || req.Paused == nil {
		writeError(w, http.StatusBadRequest, "bad_request", "chat and paused are required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.SetBotPaused(ctx, req.Chat, *req.Paused)
	if err != nil {
		s.telegramError(w, "business-bot-pause", req.Chat, err)
		return
	}
	s.audit("business-bot-pause", req.Chat, "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "paused": *req.Paused})
}

// handleBusinessBotDisablePeer disconnects a chat from business
// bots. Body: {"chat": "..."}.
func (s *Server) handleBusinessBotDisablePeer(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Chat string `json:"chat"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Chat) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "chat is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.DisablePeerBot(ctx, req.Chat)
	if err != nil {
		s.telegramError(w, "business-bot-disable-peer", req.Chat, err)
		return
	}
	s.audit("business-bot-disable-peer", req.Chat, "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "disabled": true})
}

// handleBusinessBotConfirm confirms a bot connection request.
// Body: {"bot": "@bot"}.
func (s *Server) handleBusinessBotConfirm(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Bot string `json:"bot"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Bot) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "bot is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.ConfirmBotConnection(ctx, req.Bot)
	if err != nil {
		s.telegramError(w, "business-bot-confirm", "", err)
		return
	}
	s.audit("business-bot-confirm", "", "ok", req.Bot)
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "confirmed": true})
}

// handleBusinessAds toggles sponsored messages. Body:
// {"enabled": true}.
func (s *Server) handleBusinessAds(w http.ResponseWriter, r *http.Request) {
	s.handleBoolToggle(w, r, "business-ads", func(ctx context.Context, enabled bool) (bool, error) {
		return s.client.SetSponsoredMessages(ctx, enabled)
	}, "sponsored_enabled")
}

// handleBusinessFolderTags toggles folder tags. Body:
// {"enabled": true}.
func (s *Server) handleBusinessFolderTags(w http.ResponseWriter, r *http.Request) {
	s.handleBoolToggle(w, r, "business-folder-tags", func(ctx context.Context, enabled bool) (bool, error) {
		return s.client.SetFolderTags(ctx, enabled)
	}, "folder_tags")
}

func (s *Server) handleBoolToggle(w http.ResponseWriter, r *http.Request, action string, fn func(context.Context, bool) (bool, error), field string) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Enabled == nil {
		writeError(w, http.StatusBadRequest, "bad_request", "enabled is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := fn(ctx, *req.Enabled)
	if err != nil {
		s.telegramError(w, action, "", err)
		return
	}
	s.audit(action, "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, field: *req.Enabled})
}

// handleBusinessEmojiStatus sets or clears the emoji status. Body:
// {"document_id": 123} or {"clear": true}.
func (s *Server) handleBusinessEmojiStatus(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		DocumentID int64 `json:"document_id"`
		Clear      bool  `json:"clear"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if !req.Clear && req.DocumentID == 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "document_id or clear is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.SetEmojiStatus(ctx, req.DocumentID)
	if err != nil {
		s.telegramError(w, "business-emoji-status", "", err)
		return
	}
	s.audit("business-emoji-status", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "document_id": req.DocumentID})
}

// handleQuickReplies lists quick-reply shortcuts.
func (s *Server) handleQuickReplies(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	replies, err := s.client.QuickReplies(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "quick_replies": replies})
}

// handleQuickReplyMessages lists a shortcut's messages:
// GET /quick-replies/messages?shortcut_id=N
func (s *Server) handleQuickReplyMessages(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	shortcutID, err := strconv.Atoi(r.URL.Query().Get("shortcut_id"))
	if err != nil || shortcutID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "shortcut_id query parameter is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	messages, err := s.client.QuickReplyMessages(ctx, shortcutID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "messages": messages})
}

// handleQuickReplyAdd adds a text message to a shortcut. Body:
// {"shortcut": "name", "shortcut_id": 0, "text": "..."}.
func (s *Server) handleQuickReplyAdd(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Shortcut   string `json:"shortcut"`
		ShortcutID int    `json:"shortcut_id"`
		Text       string `json:"text"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	id, msgID, err := s.client.AddQuickReplyMessage(ctx, req.Shortcut, req.ShortcutID, req.Text)
	if err != nil {
		s.telegramError(w, "quick-reply-add", "", err)
		return
	}
	s.audit("quick-reply-add", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "shortcut_id": id, "message_id": msgID})
}

// handleQuickReplySend sends a shortcut to a chat. Body:
// {"chat": "...", "shortcut_id": 1, "ids": [1, 2]}.
func (s *Server) handleQuickReplySend(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Chat       string `json:"chat"`
		ShortcutID int    `json:"shortcut_id"`
		IDs        []int  `json:"ids"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Chat) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "chat is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	sent, err := s.client.SendQuickReply(ctx, req.Chat, req.ShortcutID, req.IDs)
	if err != nil {
		s.telegramError(w, "quick-reply-send", req.Chat, err)
		return
	}
	s.audit("quick-reply-send", req.Chat, "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": sent})
}

// handleQuickReplyEdit edits a shortcut message. Body:
// {"shortcut_id": 1, "id": 2, "text": "..."}.
func (s *Server) handleQuickReplyEdit(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		ShortcutID int    `json:"shortcut_id"`
		ID         int    `json:"id"`
		Text       string `json:"text"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.EditQuickReplyMessage(ctx, req.ShortcutID, req.ID, req.Text)
	if err != nil {
		s.telegramError(w, "quick-reply-edit", "", err)
		return
	}
	s.audit("quick-reply-edit", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "edited": true})
}

// handleQuickReplyDeleteMessages deletes shortcut messages. Body:
// {"shortcut_id": 1, "ids": [1, 2]}.
func (s *Server) handleQuickReplyDeleteMessages(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		ShortcutID int   `json:"shortcut_id"`
		IDs        []int `json:"ids"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.DeleteQuickReplyMessages(ctx, req.ShortcutID, req.IDs)
	if err != nil {
		s.telegramError(w, "quick-reply-delete-messages", "", err)
		return
	}
	s.audit("quick-reply-delete-messages", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "deleted": len(req.IDs)})
}

// handleQuickReplyRename renames a shortcut. Body:
// {"shortcut_id": 1, "name": "..."}.
func (s *Server) handleQuickReplyRename(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		ShortcutID int    `json:"shortcut_id"`
		Name       string `json:"name"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.RenameQuickReply(ctx, req.ShortcutID, req.Name)
	if err != nil {
		s.telegramError(w, "quick-reply-rename", "", err)
		return
	}
	s.audit("quick-reply-rename", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "renamed": true})
}

// handleQuickReplyReorder reorders shortcuts. Body:
// {"order": [1, 2, 3]}.
func (s *Server) handleQuickReplyReorder(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Order []int `json:"order"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.ReorderQuickReplies(ctx, req.Order)
	if err != nil {
		s.telegramError(w, "quick-reply-reorder", "", err)
		return
	}
	s.audit("quick-reply-reorder", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "reordered": true})
}

// handleQuickReplyDelete deletes a shortcut. Body:
// {"shortcut_id": 1}.
func (s *Server) handleQuickReplyDelete(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		ShortcutID int `json:"shortcut_id"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.DeleteQuickReply(ctx, req.ShortcutID)
	if err != nil {
		s.telegramError(w, "quick-reply-delete", "", err)
		return
	}
	s.audit("quick-reply-delete", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "deleted": true})
}

// handleQuickReplyCheck checks a shortcut name. Body:
// {"name": "..."}.
func (s *Server) handleQuickReplyCheck(w http.ResponseWriter, r *http.Request) {
	if !postOnly(w, r) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	ok, err := s.client.CheckQuickReply(ctx, req.Name)
	if err != nil {
		s.telegramError(w, "quick-reply-check", "", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": ok})
}
