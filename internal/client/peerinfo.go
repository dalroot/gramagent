package client

import (
	"context"
	"fmt"
	"strings"

	"github.com/gotd/td/tg"
)

// PeerInfo identifies a resolved chat target.
type PeerInfo struct {
	// ChatID is the numeric ID of the chat (user, group or channel).
	ChatID int64
	// UserID is set when the chat is a single user (including Saved
	// Messages, where it is the account's own ID). It is the only
	// user allowed to decide an approval request sent to this chat.
	UserID int64
	// IsUser reports whether the chat is a single user.
	IsUser bool
}

// PeerInfo resolves a chat target and reports its numeric IDs, so
// callers can bind an action (for example an approval request) to the
// exact user it was sent to.
func (c *Client) PeerInfo(ctx context.Context, target string) (PeerInfo, error) {
	peer, err := c.ResolvePeer(ctx, target)
	if err != nil {
		return PeerInfo{}, err
	}
	switch p := peer.(type) {
	case *tg.InputPeerSelf:
		self, err := c.Self(ctx)
		if err != nil {
			return PeerInfo{}, err
		}
		return PeerInfo{ChatID: self.ID, UserID: self.ID, IsUser: true}, nil
	case *tg.InputPeerUser:
		return PeerInfo{ChatID: p.UserID, UserID: p.UserID, IsUser: true}, nil
	case *tg.InputPeerChat:
		return PeerInfo{ChatID: p.ChatID}, nil
	case *tg.InputPeerChannel:
		return PeerInfo{ChatID: p.ChannelID}, nil
	default:
		return PeerInfo{}, fmt.Errorf("cannot identify chat %q", target)
	}
}

// Edit replaces the text of an existing own message with plain text
// (no markdown parsing, so the text is shown exactly as given).
func (c *Client) Edit(ctx context.Context, peer string, msgID int, text string) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("message text is empty")
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return err
	}
	_, err = c.api.MessagesEditMessage(ctx, &tg.MessagesEditMessageRequest{
		Peer:    inputPeer,
		ID:      msgID,
		Message: text,
	})
	return err
}
