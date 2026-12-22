package client

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

// Channel roles for the logged-in account.
const (
	RoleCreator = "creator"
	RoleAdmin   = "admin"
	RoleMember  = "member"
	RoleLeft    = "left"
	RoleUnknown = "unknown"
)

// ChannelInfo is one channel, supergroup or basic group in the
// dialog list, with the account's role in it.
type ChannelInfo struct {
	ChatID            int64  `json:"chat_id"`
	Title             string `json:"title"`
	Username          string `json:"username,omitempty"`
	Kind              string `json:"kind"` // channel | supergroup | group
	Public            bool   `json:"public"`
	Role              string `json:"role"`
	ParticipantsCount int    `json:"participants_count,omitempty"`
	Unread            int    `json:"unread"`
	VerifyError       string `json:"verify_error,omitempty"`
}

// channelRoleFromEntity classifies the account's role from the
// channel entity Telegram sends with the dialog list.
func channelRoleFromEntity(ch *tg.Channel) string {
	if ch == nil {
		return RoleUnknown
	}
	if ch.Creator {
		return RoleCreator
	}
	if ch.Left {
		return RoleLeft
	}
	if _, ok := ch.GetAdminRights(); ok {
		return RoleAdmin
	}
	return RoleMember
}

func chatRoleFromEntity(ch *tg.Chat) string {
	if ch == nil {
		return RoleUnknown
	}
	if ch.Creator {
		return RoleCreator
	}
	if ch.Left {
		return RoleLeft
	}
	if _, ok := ch.GetAdminRights(); ok {
		return RoleAdmin
	}
	return RoleMember
}

func participantRole(p tg.ChannelParticipantClass) string {
	switch p.(type) {
	case *tg.ChannelParticipantCreator:
		return RoleCreator
	case *tg.ChannelParticipantAdmin:
		return RoleAdmin
	case *tg.ChannelParticipantLeft:
		return RoleLeft
	case *tg.ChannelParticipantBanned:
		return RoleLeft
	default:
		return RoleMember
	}
}

// verifyChannelRole asks Telegram for the account's participant
// record in a channel/supergroup. It is the authoritative check
// before leaving: dialog entities can be minimized.
func (c *Client) verifyChannelRole(ctx context.Context, ch *tg.InputPeerChannel) (string, error) {
	res, err := c.api.ChannelsGetParticipant(ctx, &tg.ChannelsGetParticipantRequest{
		Channel:     &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
		Participant: &tg.InputPeerSelf{},
	})
	if err != nil {
		if tgerr.Is(err, "USER_NOT_PARTICIPANT") {
			return RoleLeft, nil
		}
		return RoleUnknown, err
	}
	return participantRole(res.Participant), nil
}

// verifyChatRole asks Telegram for the account's participant record
// in a basic group.
func (c *Client) verifyChatRole(ctx context.Context, chatID int64) (string, error) {
	self, err := c.Self(ctx)
	if err != nil {
		return RoleUnknown, err
	}
	res, err := c.api.MessagesGetFullChat(ctx, chatID)
	if err != nil {
		return RoleUnknown, err
	}
	full, ok := res.FullChat.(*tg.ChatFull)
	if !ok {
		return RoleUnknown, fmt.Errorf("unexpected full chat result: %T", res.FullChat)
	}
	parts, ok := full.Participants.(*tg.ChatParticipants)
	if !ok {
		return RoleUnknown, nil
	}
	for _, p := range parts.Participants {
		switch v := p.(type) {
		case *tg.ChatParticipantCreator:
			if v.UserID == self.ID {
				return RoleCreator, nil
			}
		case *tg.ChatParticipantAdmin:
			if v.UserID == self.ID {
				return RoleAdmin, nil
			}
		case *tg.ChatParticipant:
			if v.UserID == self.ID {
				return RoleMember, nil
			}
		}
	}
	return RoleLeft, nil
}

// ChannelsAudit lists every channel, supergroup and basic group in
// the dialog list with the account's verified role in each.
func (c *Client) ChannelsAudit(ctx context.Context) ([]ChannelInfo, int, error) {
	dialogs, total, err := c.allDialogs(ctx, 0)
	if err != nil {
		return nil, total, err
	}
	out, err := c.auditDialogs(ctx, dialogs)
	if err != nil {
		return nil, total, err
	}
	if total == 0 {
		total = len(dialogs)
	}
	return out, total, nil
}

// auditDialogs verifies roles for the channel/group dialogs in an
// already-fetched dialog list, without fetching dialogs again.
func (c *Client) auditDialogs(ctx context.Context, dialogs []dialogWithPeer) ([]ChannelInfo, error) {
	out := []ChannelInfo{}
	for _, d := range dialogs {
		switch d.Type {
		case "channel":
			info := ChannelInfo{
				ChatID:   d.ID,
				Title:    d.Title,
				Username: d.Username,
				Kind:     "channel",
				Public:   d.Username != "",
				Role:     channelRoleFromEntity(d.channel),
				Unread:   d.Unread,
			}
			if d.channel != nil {
				if d.channel.Megagroup {
					info.Kind = "supergroup"
				}
				info.ParticipantsCount = d.channel.ParticipantsCount
			}
			if peer, ok := d.peer.(*tg.InputPeerChannel); ok {
				role, verr := c.verifyChannelRole(ctx, peer)
				if verr != nil {
					info.VerifyError = verr.Error()
				} else {
					info.Role = role
				}
				// Dialog entities can be minimized and omit the
				// username; confirm public/private from the full
				// channel before classifying.
				if info.Username == "" {
					if full, ferr := c.api.ChannelsGetFullChannel(ctx, &tg.InputChannel{ChannelID: peer.ChannelID, AccessHash: peer.AccessHash}); ferr == nil {
						for _, ch := range full.Chats {
							if fc, ok := ch.(*tg.Channel); ok && fc.ID == peer.ChannelID {
								info.Username = fc.Username
								info.Public = fc.Username != ""
								if fc.ParticipantsCount > 0 {
									info.ParticipantsCount = fc.ParticipantsCount
								}
							}
						}
					}
				}
			}
			out = append(out, info)
		case "chat":
			info := ChannelInfo{
				ChatID: d.ID,
				Title:  d.Title,
				Kind:   "group",
				Public: false,
				Role:   chatRoleFromEntity(d.chat),
				Unread: d.Unread,
			}
			if d.chat != nil {
				info.ParticipantsCount = d.chat.ParticipantsCount
			}
			role, verr := c.verifyChatRole(ctx, d.ID)
			if verr != nil {
				info.VerifyError = verr.Error()
			} else if role != RoleUnknown {
				info.Role = role
			}
			out = append(out, info)
		}
	}
	return out, nil
}

// LeaveChannelsOptions controls LeaveChannels.
type LeaveChannelsOptions struct {
	DryRun         bool
	Limit          int // max channels to leave (0 = all in scope)
	Delay          time.Duration
	IncludeAdmin   bool // also leave channels where the account is admin (not creator)
	IncludePrivate bool // also leave private channels/groups (no public username)
	IncludeGroups  bool // also leave basic groups
	ExcludeIDs     map[int64]bool
	Allow          func(id int64) bool
	Progress       func(line string)
}

// LeaveChannelsItem is the per-channel outcome.
type LeaveChannelsItem struct {
	ChatID   int64  `json:"chat_id"`
	Title    string `json:"title"`
	Username string `json:"username,omitempty"`
	Kind     string `json:"kind"`
	Role     string `json:"role"`
	Mode     string `json:"mode"` // left | planned | skipped | error
	Reason   string `json:"reason,omitempty"`
}

// LeaveChannelsReport summarizes a LeaveChannels run.
type LeaveChannelsReport struct {
	DryRun           bool                `json:"dry_run"`
	TotalDialogs     int                 `json:"total_dialogs"`
	Channels         int                 `json:"channels"`
	Owned            int                 `json:"owned"`
	Left             int                 `json:"left"`
	Planned          int                 `json:"planned,omitempty"`
	RemainingInScope int                 `json:"remaining_in_scope"`
	Stopped          string              `json:"stopped,omitempty"`
	Items            []LeaveChannelsItem `json:"items"`
}

// decideLeave applies the leave scope to one audited channel. It
// returns whether to leave and the skip reason when not.
func decideLeave(info ChannelInfo, opts LeaveChannelsOptions) (bool, string) {
	if info.Role == RoleCreator {
		return false, "owned by this account"
	}
	if info.Role == RoleLeft {
		return false, "already left"
	}
	if info.Role == RoleUnknown {
		return false, "role could not be verified"
	}
	if info.Kind == "group" && !opts.IncludeGroups {
		return false, "basic group (needs --include-groups)"
	}
	if info.Role == RoleAdmin && !opts.IncludeAdmin {
		return false, "admin but not creator (needs --include-admin)"
	}
	if !info.Public && !opts.IncludePrivate {
		return false, "private, no public username (needs --include-private)"
	}
	return true, ""
}

// LeaveChannels leaves channels the account does not own, within
// the option scope. Every candidate's role is re-verified with
// Telegram immediately before leaving, so an owned channel is never
// left on a stale dialog flag. The batch stops at the first error
// and is resumable by re-running.
func (c *Client) LeaveChannels(ctx context.Context, opts LeaveChannelsOptions) (LeaveChannelsReport, error) {
	delay := opts.Delay
	if delay == 0 {
		delay = 2500 * time.Millisecond
	}
	report := LeaveChannelsReport{DryRun: opts.DryRun, Items: []LeaveChannelsItem{}}

	dialogs, total, err := c.allDialogs(ctx, 0)
	if err != nil {
		return report, err
	}
	report.TotalDialogs = total
	if report.TotalDialogs == 0 {
		report.TotalDialogs = len(dialogs)
	}
	byID := make(map[int64]dialogWithPeer, len(dialogs))
	for _, d := range dialogs {
		byID[d.ID] = d
	}

	audit, err := c.auditDialogs(ctx, dialogs)
	if err != nil {
		return report, err
	}
	report.Channels = len(audit)
	for _, info := range audit {
		if info.Role == RoleCreator {
			report.Owned++
		}
	}

	left := 0
	for i, info := range audit {
		item := LeaveChannelsItem{
			ChatID: info.ChatID, Title: info.Title, Username: info.Username,
			Kind: info.Kind, Role: info.Role,
		}
		leave, reason := decideLeave(info, opts)
		if leave && opts.ExcludeIDs[info.ChatID] {
			leave, reason = false, "excluded by operator"
		}
		if leave && opts.Allow != nil && !opts.Allow(info.ChatID) {
			leave, reason = false, "not in allowlist"
		}
		if !leave {
			item.Mode = "skipped"
			item.Reason = reason
			report.Items = append(report.Items, item)
			continue
		}
		if !opts.DryRun && opts.Limit > 0 && left >= opts.Limit {
			item.Mode = "skipped"
			item.Reason = "limit reached"
			report.Items = append(report.Items, item)
			continue
		}
		d := byID[info.ChatID]

		// Re-verify the role right before leaving.
		role := info.Role
		if info.Kind == "group" {
			r, verr := c.verifyChatRole(ctx, info.ChatID)
			if verr != nil {
				item.Mode = "error"
				item.Reason = verr.Error()
				report.Items = append(report.Items, item)
				report.Stopped = fmt.Sprintf("role verify failed for chat %d", info.ChatID)
				return report, verr
			}
			role = r
		} else if peer, ok := d.peer.(*tg.InputPeerChannel); ok {
			r, verr := c.verifyChannelRole(ctx, peer)
			if verr != nil {
				item.Mode = "error"
				item.Reason = verr.Error()
				report.Items = append(report.Items, item)
				report.Stopped = fmt.Sprintf("role verify failed for chat %d", info.ChatID)
				return report, verr
			}
			role = r
		}
		item.Role = role
		if role == RoleCreator || role == RoleLeft {
			item.Mode = "skipped"
			item.Reason = "verified role is " + role
			report.Items = append(report.Items, item)
			continue
		}
		if role == RoleAdmin && !opts.IncludeAdmin {
			item.Mode = "skipped"
			item.Reason = "verified admin (needs --include-admin)"
			report.Items = append(report.Items, item)
			continue
		}

		if opts.DryRun {
			item.Mode = "planned"
			report.Planned++
			report.Items = append(report.Items, item)
			if opts.Progress != nil {
				opts.Progress(fmt.Sprintf("chat %d (%s): planned kind=%s role=%s", info.ChatID, info.Title, info.Kind, role))
			}
			continue
		}

		var lerr error
		if info.Kind == "group" {
			_, lerr = c.api.MessagesDeleteChatUser(ctx, &tg.MessagesDeleteChatUserRequest{
				ChatID:        info.ChatID,
				UserID:        &tg.InputUserSelf{},
				RevokeHistory: false,
			})
		} else if peer, ok := d.peer.(*tg.InputPeerChannel); ok {
			_, lerr = c.api.ChannelsLeaveChannel(ctx, &tg.InputChannel{ChannelID: peer.ChannelID, AccessHash: peer.AccessHash})
		} else {
			lerr = fmt.Errorf("channel peer missing for chat %d", info.ChatID)
		}
		if lerr != nil {
			item.Mode = "error"
			item.Reason = lerr.Error()
			report.Items = append(report.Items, item)
			report.Stopped = fmt.Sprintf("leave failed for chat %d", info.ChatID)
			if opts.Progress != nil {
				opts.Progress(fmt.Sprintf("chat %d (%s): ERROR %v", info.ChatID, info.Title, lerr))
			}
			return report, lerr
		}
		item.Mode = "left"
		left++
		report.Left++
		report.Items = append(report.Items, item)
		if opts.Progress != nil {
			opts.Progress(fmt.Sprintf("chat %d (%s): left kind=%s role=%s", info.ChatID, info.Title, info.Kind, role))
		}
		if i < len(audit)-1 {
			t := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				t.Stop()
				report.Stopped = "context cancelled"
				return report, ctx.Err()
			case <-t.C:
			}
		}
	}

	if !opts.DryRun {
		after, _, aerr := c.ChannelsAudit(ctx)
		if aerr == nil {
			for _, info := range after {
				if ok, _ := decideLeave(info, opts); ok {
					report.RemainingInScope++
				}
			}
		}
	} else {
		for _, info := range audit {
			if ok, _ := decideLeave(info, opts); ok {
				report.RemainingInScope++
			}
		}
	}
	return report, nil
}

// LeaveChannel leaves one channel or group by reference.
func (c *Client) LeaveChannel(ctx context.Context, ref string) error {
	inputPeer, err := c.ResolvePeer(ctx, ref)
	if err != nil {
		return err
	}
	switch peer := inputPeer.(type) {
	case *tg.InputPeerChannel:
		_, err := c.api.ChannelsLeaveChannel(ctx, &tg.InputChannel{ChannelID: peer.ChannelID, AccessHash: peer.AccessHash})
		return err
	case *tg.InputPeerChat:
		_, err := c.api.MessagesDeleteChatUser(ctx, &tg.MessagesDeleteChatUserRequest{
			ChatID:        peer.ChatID,
			UserID:        &tg.InputUserSelf{},
			RevokeHistory: false,
		})
		return err
	default:
		return fmt.Errorf("%s is not a channel or group", strings.TrimSpace(ref))
	}
}
