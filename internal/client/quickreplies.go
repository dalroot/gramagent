// Quick-reply shortcuts (Telegram Business): named sets of preset
// messages the owner can drop into any private chat. Greeting and
// away automations reference shortcuts by ID.
//
// Method reference: https://core.telegram.org/api/business
package client

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/gotd/td/tg"
)

// QuickReplyInfo is one quick-reply shortcut.
type QuickReplyInfo struct {
	ShortcutID int    `json:"shortcut_id"`
	Shortcut   string `json:"shortcut"`
	TopMessage int    `json:"top_message"`
	Count      int    `json:"count"`
}

// QuickReplies lists all quick-reply shortcuts.
func (c *Client) QuickReplies(ctx context.Context) ([]QuickReplyInfo, error) {
	res, err := c.api.MessagesGetQuickReplies(ctx, 0)
	if err != nil {
		return nil, err
	}
	switch v := res.(type) {
	case *tg.MessagesQuickReplies:
		out := make([]QuickReplyInfo, 0, len(v.QuickReplies))
		for _, q := range v.QuickReplies {
			out = append(out, QuickReplyInfo{
				ShortcutID: q.ShortcutID,
				Shortcut:   q.Shortcut,
				TopMessage: q.TopMessage,
				Count:      q.Count,
			})
		}
		return out, nil
	case *tg.MessagesQuickRepliesNotModified:
		return nil, nil
	default:
		return nil, fmt.Errorf("unexpected quick replies type %T", res)
	}
}

// QuickReplyMessages returns the messages stored in a shortcut.
// Shortcut message IDs live in their own sequence.
func (c *Client) QuickReplyMessages(ctx context.Context, shortcutID int) ([]Message, error) {
	if shortcutID <= 0 {
		return nil, fmt.Errorf("shortcut_id is required")
	}
	res, err := c.api.MessagesGetQuickReplyMessages(ctx, &tg.MessagesGetQuickReplyMessagesRequest{
		ShortcutID: shortcutID,
		Hash:       0,
	})
	if err != nil {
		return nil, err
	}
	return parseMessages(res), nil
}

// CheckQuickReply reports whether a shortcut name can be created
// (false when a limit was reached).
func (c *Client) CheckQuickReply(ctx context.Context, name string) (bool, error) {
	if strings.TrimSpace(name) == "" {
		return false, fmt.Errorf("shortcut name is required")
	}
	return c.api.MessagesCheckQuickReplyShortcut(ctx, name)
}

func randomID() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 1
	}
	id := int64(binary.LittleEndian.Uint64(b[:]) & (1<<63 - 1))
	if id == 0 {
		return 1
	}
	return id
}

// AddQuickReplyMessage appends a text message to a shortcut,
// creating the shortcut when shortcutID is 0 (shortcut names it).
// Returns the shortcut ID and the new message ID.
func (c *Client) AddQuickReplyMessage(ctx context.Context, shortcut string, shortcutID int, text string) (int, int, error) {
	if strings.TrimSpace(text) == "" {
		return 0, 0, fmt.Errorf("message text is empty")
	}
	var input tg.InputQuickReplyShortcutClass
	switch {
	case shortcutID > 0:
		input = &tg.InputQuickReplyShortcutID{ShortcutID: shortcutID}
	case strings.TrimSpace(shortcut) != "":
		input = &tg.InputQuickReplyShortcut{Shortcut: shortcut}
	default:
		return 0, 0, fmt.Errorf("set shortcut (name) or shortcut_id")
	}
	req := &tg.MessagesSendMessageRequest{
		Peer:     &tg.InputPeerSelf{},
		Message:  text,
		RandomID: randomID(),
	}
	req.SetQuickReplyShortcut(input)
	upd, err := c.api.MessagesSendMessage(ctx, req)
	if err != nil {
		return 0, 0, err
	}
	msgID, foundID := extractQuickReplyMessage(upd)
	if shortcutID == 0 {
		shortcutID = foundID
	}
	return shortcutID, msgID, nil
}

// extractQuickReplyMessage pulls the message ID and shortcut ID out
// of the updates returned when adding a shortcut message.
func extractQuickReplyMessage(upd tg.UpdatesClass) (int, int) {
	var list []tg.UpdateClass
	switch u := upd.(type) {
	case *tg.Updates:
		list = u.Updates
	case *tg.UpdatesCombined:
		list = u.Updates
	default:
		return 0, 0
	}
	msgID, shortcutID := 0, 0
	for _, e := range list {
		switch m := e.(type) {
		case *tg.UpdateQuickReplyMessage:
			if msg, ok := m.Message.(*tg.Message); ok {
				msgID = msg.ID
				if id, ok := msg.GetQuickReplyShortcutID(); ok {
					shortcutID = id
				}
			}
		case *tg.UpdateNewQuickReply:
			shortcutID = m.QuickReply.ShortcutID
		}
	}
	return msgID, shortcutID
}

// SendQuickReply sends a shortcut's messages to a private chat.
// Empty msgIDs sends all of them. Returns the number sent.
func (c *Client) SendQuickReply(ctx context.Context, peer string, shortcutID int, msgIDs []int) (int, error) {
	if shortcutID <= 0 {
		return 0, fmt.Errorf("shortcut_id is required")
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return 0, err
	}
	if len(msgIDs) == 0 {
		msgs, err := c.QuickReplyMessages(ctx, shortcutID)
		if err != nil {
			return 0, err
		}
		for _, m := range msgs {
			msgIDs = append(msgIDs, m.ID)
		}
	}
	if len(msgIDs) == 0 {
		return 0, fmt.Errorf("shortcut %d has no messages", shortcutID)
	}
	randomIDs := make([]int64, len(msgIDs))
	for i := range randomIDs {
		randomIDs[i] = randomID()
	}
	if _, err := c.api.MessagesSendQuickReplyMessages(ctx, &tg.MessagesSendQuickReplyMessagesRequest{
		Peer:       inputPeer,
		ShortcutID: shortcutID,
		ID:         msgIDs,
		RandomID:   randomIDs,
	}); err != nil {
		return 0, err
	}
	return len(msgIDs), nil
}

// EditQuickReplyMessage edits the text of a shortcut message.
func (c *Client) EditQuickReplyMessage(ctx context.Context, shortcutID, msgID int, text string) (bool, error) {
	if shortcutID <= 0 || msgID <= 0 {
		return false, fmt.Errorf("shortcut_id and message id are required")
	}
	if strings.TrimSpace(text) == "" {
		return false, fmt.Errorf("message text is empty")
	}
	req := &tg.MessagesEditMessageRequest{
		Peer: &tg.InputPeerSelf{},
		ID:   msgID,
	}
	req.SetMessage(text)
	req.SetQuickReplyShortcutID(shortcutID)
	if _, err := c.api.MessagesEditMessage(ctx, req); err != nil {
		return false, err
	}
	return true, nil
}

// DeleteQuickReplyMessages deletes messages from a shortcut.
func (c *Client) DeleteQuickReplyMessages(ctx context.Context, shortcutID int, msgIDs []int) (bool, error) {
	if shortcutID <= 0 {
		return false, fmt.Errorf("shortcut_id is required")
	}
	if len(msgIDs) == 0 {
		return false, fmt.Errorf("at least one message id is required")
	}
	if _, err := c.api.MessagesDeleteQuickReplyMessages(ctx, &tg.MessagesDeleteQuickReplyMessagesRequest{
		ShortcutID: shortcutID,
		ID:         msgIDs,
	}); err != nil {
		return false, err
	}
	return true, nil
}

// RenameQuickReply renames a shortcut.
func (c *Client) RenameQuickReply(ctx context.Context, shortcutID int, name string) (bool, error) {
	if shortcutID <= 0 {
		return false, fmt.Errorf("shortcut_id is required")
	}
	if strings.TrimSpace(name) == "" {
		return false, fmt.Errorf("shortcut name is required")
	}
	return c.api.MessagesEditQuickReplyShortcut(ctx, &tg.MessagesEditQuickReplyShortcutRequest{
		ShortcutID: shortcutID,
		Shortcut:   name,
	})
}

// ReorderQuickReplies sets the shortcut order (all shortcut IDs).
func (c *Client) ReorderQuickReplies(ctx context.Context, order []int) (bool, error) {
	if len(order) == 0 {
		return false, fmt.Errorf("order is required")
	}
	return c.api.MessagesReorderQuickReplies(ctx, order)
}

// DeleteQuickReply deletes a whole shortcut.
func (c *Client) DeleteQuickReply(ctx context.Context, shortcutID int) (bool, error) {
	if shortcutID <= 0 {
		return false, fmt.Errorf("shortcut_id is required")
	}
	return c.api.MessagesDeleteQuickReplyShortcut(ctx, shortcutID)
}
