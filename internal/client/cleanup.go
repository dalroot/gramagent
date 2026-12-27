package client

import (
	"context"
	"fmt"
	"time"

	"github.com/gotd/td/tg"
)

// JoinAction is the service action name for "contact joined
// Telegram" messages (MessageActionContactSignUp).
const JoinAction = "joined_telegram"

// DeleteMessages deletes messages by ID in a chat. Channel and
// supergroup peers route to channels.deleteMessages; everyone else
// uses messages.deleteMessages. revoke deletes for all participants
// where Telegram allows it; without revoke the deletion applies to
// this account only. IDs are chunked to Telegram's per-call cap.
func (c *Client) DeleteMessages(ctx context.Context, peer string, ids []int, revoke bool) error {
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return err
	}
	return c.deleteMessages(ctx, inputPeer, ids, revoke)
}

func (c *Client) deleteMessages(ctx context.Context, peer tg.InputPeerClass, ids []int, revoke bool) error {
	if len(ids) == 0 {
		return nil
	}
	for start := 0; start < len(ids); start += 100 {
		end := start + 100
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		if ch, ok := peer.(*tg.InputPeerChannel); ok {
			_, err := c.api.ChannelsDeleteMessages(ctx, &tg.ChannelsDeleteMessagesRequest{
				Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
				ID:      chunk,
			})
			if err != nil {
				return err
			}
			continue
		}
		_, err := c.api.MessagesDeleteMessages(ctx, &tg.MessagesDeleteMessagesRequest{
			ID:     chunk,
			Revoke: revoke,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// DeleteHistory deletes the whole history of a chat, removing the
// dialog from the chat list. Telegram may need several calls for a
// long history; the affected-history offset drives the loop.
func (c *Client) DeleteHistory(ctx context.Context, peer string, revoke bool) error {
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return err
	}
	return c.deleteHistory(ctx, inputPeer, revoke)
}

func (c *Client) deleteHistory(ctx context.Context, peer tg.InputPeerClass, revoke bool) error {
	for i := 0; i < 100; i++ {
		affected, err := c.api.MessagesDeleteHistory(ctx, &tg.MessagesDeleteHistoryRequest{
			Peer:      peer,
			MaxID:     0,
			JustClear: false,
			Revoke:    revoke,
		})
		if err != nil {
			return err
		}
		if affected.Offset == 0 {
			return nil
		}
	}
	return fmt.Errorf("delete history: offset did not reach zero after 100 calls")
}

// JoinCleanupOptions controls CleanupJoins.
type JoinCleanupOptions struct {
	// DryRun scans and verifies but deletes nothing.
	DryRun bool
	// Limit caps how many dialogs get deleted (0 = all). Skipped
	// dialogs do not count against the limit.
	Limit int
	// Delay is the pause between dialogs, on top of the rate
	// limiter's write spacing. Zero uses 2500ms.
	Delay time.Duration
	// Allow, when set, filters candidate dialogs by numeric ID.
	// Dialogs it rejects are reported as skipped.
	Allow func(id int64) bool
	// Progress, when set, receives one line per dialog processed.
	Progress func(line string)
}

// JoinCleanupItem is the per-dialog outcome of a join cleanup.
type JoinCleanupItem struct {
	ChatID        int64  `json:"chat_id"`
	Title         string `json:"title,omitempty"`
	Mode          string `json:"mode"` // delete_history | delete_messages | planned_delete_history | planned_delete_messages | skipped | error
	JoinMessages  int    `json:"join_messages"`
	TotalMessages int    `json:"total_messages"`
	Reason        string `json:"reason,omitempty"`
}

// JoinCleanupReport summarizes a CleanupJoins run.
type JoinCleanupReport struct {
	DryRun          bool              `json:"dry_run"`
	TotalDialogs    int               `json:"total_dialogs"`
	ScannedDialogs  int               `json:"scanned_dialogs"`
	Candidates      int               `json:"candidates"`
	DeletedDialogs  int               `json:"deleted_dialogs"`
	DeletedMessages int               `json:"deleted_messages"`
	PlannedDialogs  int               `json:"planned_dialogs,omitempty"`
	Stopped         string            `json:"stopped,omitempty"`
	Items           []JoinCleanupItem `json:"items"`
}

// decideJoinCleanup classifies one verified history. msgs is the
// parsed history, total the full history count Telegram reports,
// rawCount the number of raw messages fetched. It returns the
// deletion mode and the join message IDs.
func decideJoinCleanup(msgs []Message, total, rawCount int) (mode string, joinIDs []int, reason string) {
	for _, m := range msgs {
		if m.Type == "service" && m.Action == JoinAction {
			joinIDs = append(joinIDs, m.ID)
		}
	}
	if len(joinIDs) == 0 {
		return "skipped", nil, "no joined_telegram messages in verified history"
	}
	if total > 0 && rawCount < total {
		return "skipped", joinIDs, "history larger than scan cap; not fully verified"
	}
	if len(joinIDs) == rawCount && len(joinIDs) == len(msgs) {
		return "delete_history", joinIDs, ""
	}
	return "delete_messages", joinIDs, ""
}

const joinScanCap = 1000

// CleanupJoins deletes "contact joined Telegram" clutter: user
// dialogs whose top message is a joined_telegram service message.
// Every candidate's history is verified without marking it read
// before anything is deleted. A dialog holding only join service
// messages loses its whole history (the dialog disappears); a
// dialog with other messages loses only the join messages. The
// batch stops at the first delete error and reports what was done;
// re-running resumes safely because deleted dialogs no longer
// appear as candidates.
func (c *Client) CleanupJoins(ctx context.Context, opts JoinCleanupOptions) (JoinCleanupReport, error) {
	delay := opts.Delay
	if delay == 0 {
		delay = 2500 * time.Millisecond
	}
	report := JoinCleanupReport{DryRun: opts.DryRun, Items: []JoinCleanupItem{}}

	dialogs, total, err := c.allDialogs(ctx, 0)
	if err != nil {
		return report, err
	}
	report.ScannedDialogs = len(dialogs)
	report.TotalDialogs = total
	if report.TotalDialogs == 0 {
		report.TotalDialogs = len(dialogs)
	}

	var candidates []dialogWithPeer
	for _, d := range dialogs {
		if d.Type == "user" && d.LastMessageAction == JoinAction {
			candidates = append(candidates, d)
		}
	}
	report.Candidates = len(candidates)

	deleted := 0
	for i, cand := range candidates {
		if !opts.DryRun && opts.Limit > 0 && deleted >= opts.Limit {
			break
		}
		item := JoinCleanupItem{ChatID: cand.ID, Title: cand.Title}
		if cand.peer == nil {
			item.Mode = "skipped"
			item.Reason = "dialog entity missing from scan page"
			report.Items = append(report.Items, item)
			continue
		}
		if opts.Allow != nil && !opts.Allow(cand.ID) {
			item.Mode = "skipped"
			item.Reason = "not in allowlist"
			report.Items = append(report.Items, item)
			continue
		}

		msgs, histTotal, rawCount, err := c.fullHistoryNoMark(ctx, cand.peer)
		if err != nil {
			item.Mode = "error"
			item.Reason = err.Error()
			report.Items = append(report.Items, item)
			report.Stopped = fmt.Sprintf("history read failed for chat %d", cand.ID)
			return report, err
		}
		item.TotalMessages = histTotal
		mode, joinIDs, reason := decideJoinCleanup(msgs, histTotal, rawCount)
		item.JoinMessages = len(joinIDs)
		item.Reason = reason

		switch mode {
		case "skipped":
			item.Mode = "skipped"
		case "delete_history", "delete_messages":
			if opts.DryRun {
				item.Mode = "planned_" + mode
				report.PlannedDialogs++
			} else {
				var derr error
				if mode == "delete_history" {
					derr = c.deleteHistory(ctx, cand.peer, false)
				} else {
					derr = c.deleteMessages(ctx, cand.peer, joinIDs, false)
				}
				if derr != nil {
					item.Mode = "error"
					item.Reason = derr.Error()
					report.Items = append(report.Items, item)
					report.Stopped = fmt.Sprintf("delete failed for chat %d", cand.ID)
					if opts.Progress != nil {
						opts.Progress(fmt.Sprintf("chat %d (%s): ERROR %v", cand.ID, cand.Title, derr))
					}
					return report, derr
				}
				item.Mode = mode
				deleted++
				report.DeletedDialogs++
				report.DeletedMessages += len(joinIDs)
			}
		}
		report.Items = append(report.Items, item)
		if opts.Progress != nil {
			opts.Progress(fmt.Sprintf("chat %d (%s): %s join=%d total=%d", cand.ID, cand.Title, item.Mode, item.JoinMessages, item.TotalMessages))
		}
		if i < len(candidates)-1 {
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
	return report, nil
}

// fullHistoryNoMark pages a whole history without marking it read,
// up to joinScanCap raw messages. It returns the parsed messages,
// the reported total, and the raw fetched count.
func (c *Client) fullHistoryNoMark(ctx context.Context, peer tg.InputPeerClass) ([]Message, int, int, error) {
	var all []Message
	raw := 0
	total := 0
	offsetID := 0
	for {
		msgs, pageTotal, pageRaw, err := c.historyPage(ctx, peer, 100, offsetID)
		if err != nil {
			return all, total, raw, err
		}
		if pageTotal > 0 {
			total = pageTotal
		}
		raw += pageRaw
		all = append(all, msgs...)
		if pageRaw == 0 || (total > 0 && raw >= total) || raw >= joinScanCap {
			break
		}
		if len(msgs) == 0 {
			break
		}
		offsetID = msgs[len(msgs)-1].ID
	}
	if total == 0 {
		total = raw
	}
	return all, total, raw, nil
}

// BotsCleanupOptions controls CleanupBots.
type BotsCleanupOptions struct {
	DryRun     bool
	Limit      int // max bots to stop (0 = all)
	Delay      time.Duration
	ExcludeIDs map[int64]bool
	Allow      func(id int64) bool
	Progress   func(line string)
}

// BotsCleanupItem is the per-bot outcome.
type BotsCleanupItem struct {
	ChatID   int64  `json:"chat_id"`
	Title    string `json:"title"`
	Username string `json:"username,omitempty"`
	Mode     string `json:"mode"` // stopped | planned | skipped | error
	Reason   string `json:"reason,omitempty"`
}

// BotsCleanupReport summarizes a CleanupBots run.
type BotsCleanupReport struct {
	DryRun         bool              `json:"dry_run"`
	TotalDialogs   int               `json:"total_dialogs"`
	ScannedDialogs int               `json:"scanned_dialogs"`
	Bots           int               `json:"bots"`
	Stopped        int               `json:"stopped"`
	Planned        int               `json:"planned,omitempty"`
	RemainingBots  int               `json:"remaining_bots"`
	StoppedReason  string            `json:"stopped_reason,omitempty"`
	Items          []BotsCleanupItem `json:"items"`
}

// blockedIDs returns the set of currently blocked user IDs.
func (c *Client) blockedIDs(ctx context.Context) (map[int64]bool, error) {
	res, err := c.api.ContactsGetBlocked(ctx, &tg.ContactsGetBlockedRequest{Limit: 100})
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	for _, b := range parseBlocked(res) {
		out[b.ID] = true
	}
	return out, nil
}

// CleanupBots stops bots so they cannot message the account and
// removes their dialogs: each bot is blocked first, then its
// history is deleted. Blocking is reversible by unblocking. The
// batch stops at the first error and is resumable by re-running.
func (c *Client) CleanupBots(ctx context.Context, opts BotsCleanupOptions) (BotsCleanupReport, error) {
	delay := opts.Delay
	if delay == 0 {
		delay = 2500 * time.Millisecond
	}
	report := BotsCleanupReport{DryRun: opts.DryRun, Items: []BotsCleanupItem{}}

	dialogs, total, err := c.allDialogs(ctx, 0)
	if err != nil {
		return report, err
	}
	report.TotalDialogs = total
	if report.TotalDialogs == 0 {
		report.TotalDialogs = len(dialogs)
	}
	report.ScannedDialogs = len(dialogs)

	stopped := 0
	for i, d := range dialogs {
		if d.user == nil || !d.user.Bot {
			continue
		}
		report.Bots++
		item := BotsCleanupItem{ChatID: d.ID, Title: d.Title, Username: d.Username}
		if opts.ExcludeIDs[d.ID] {
			item.Mode = "skipped"
			item.Reason = "excluded by operator"
			report.Items = append(report.Items, item)
			continue
		}
		if opts.Allow != nil && !opts.Allow(d.ID) {
			item.Mode = "skipped"
			item.Reason = "not in allowlist"
			report.Items = append(report.Items, item)
			continue
		}
		peer, ok := d.peer.(*tg.InputPeerUser)
		if !ok {
			item.Mode = "skipped"
			item.Reason = "user peer missing"
			report.Items = append(report.Items, item)
			continue
		}
		if opts.DryRun {
			item.Mode = "planned"
			report.Planned++
			report.Items = append(report.Items, item)
			if opts.Progress != nil {
				opts.Progress(fmt.Sprintf("chat %d (%s): planned stop+delete", d.ID, d.Title))
			}
			continue
		}
		if opts.Limit > 0 && stopped >= opts.Limit {
			item.Mode = "skipped"
			item.Reason = "limit reached"
			report.Items = append(report.Items, item)
			continue
		}
		if _, err := c.api.ContactsBlock(ctx, &tg.ContactsBlockRequest{ID: peer}); err != nil {
			item.Mode = "error"
			item.Reason = "block: " + err.Error()
			report.Items = append(report.Items, item)
			report.StoppedReason = fmt.Sprintf("block failed for chat %d", d.ID)
			return report, err
		}
		if err := c.deleteHistory(ctx, peer, false); err != nil {
			item.Mode = "error"
			item.Reason = "delete history: " + err.Error()
			report.Items = append(report.Items, item)
			report.StoppedReason = fmt.Sprintf("delete failed for chat %d (bot already blocked)", d.ID)
			return report, err
		}
		item.Mode = "stopped"
		stopped++
		report.Stopped++
		report.Items = append(report.Items, item)
		if opts.Progress != nil {
			opts.Progress(fmt.Sprintf("chat %d (%s): blocked + dialog deleted", d.ID, d.Title))
		}
		if i < len(dialogs)-1 {
			t := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				t.Stop()
				report.StoppedReason = "context cancelled"
				return report, ctx.Err()
			case <-t.C:
			}
		}
	}

	if !opts.DryRun {
		after, _, aerr := c.allDialogs(ctx, 0)
		if aerr == nil {
			for _, d := range after {
				if d.user != nil && d.user.Bot {
					report.RemainingBots++
				}
			}
		}
		blocked, berr := c.blockedIDs(ctx)
		if berr == nil {
			for j := range report.Items {
				if report.Items[j].Mode == "stopped" && !blocked[report.Items[j].ChatID] {
					report.Items[j].Reason = "blocked state not confirmed in blocked list"
				}
			}
		}
	}
	return report, nil
}

// DeletedCleanupOptions controls CleanupDeletedAccounts.
type DeletedCleanupOptions struct {
	DryRun   bool
	Limit    int // max dialogs to delete (0 = all)
	Delay    time.Duration
	Allow    func(id int64) bool
	Progress func(line string)
}

// DeletedCleanupItem is the per-dialog outcome.
type DeletedCleanupItem struct {
	ChatID   int64  `json:"chat_id"`
	Title    string `json:"title"`
	Mode     string `json:"mode"` // deleted | planned | skipped | error
	Messages int    `json:"messages,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// DeletedCleanupReport summarizes a CleanupDeletedAccounts run.
type DeletedCleanupReport struct {
	DryRun         bool                 `json:"dry_run"`
	TotalDialogs   int                  `json:"total_dialogs"`
	ScannedDialogs int                  `json:"scanned_dialogs"`
	Candidates     int                  `json:"candidates"`
	DeletedDialogs int                  `json:"deleted_dialogs"`
	Planned        int                  `json:"planned,omitempty"`
	Stopped        string               `json:"stopped,omitempty"`
	Items          []DeletedCleanupItem `json:"items"`
}

// verifyUserDeleted re-checks with Telegram that a user account is
// deleted, so a live account is never removed on a stale entity.
func (c *Client) verifyUserDeleted(ctx context.Context, peer *tg.InputPeerUser) (bool, error) {
	res, err := c.api.UsersGetFullUser(ctx, &tg.InputUser{UserID: peer.UserID, AccessHash: peer.AccessHash})
	if err != nil {
		return false, err
	}
	for _, u := range res.Users {
		if user, ok := u.(*tg.User); ok && user.ID == peer.UserID {
			return user.Deleted, nil
		}
	}
	return false, fmt.Errorf("user %d not in full-user result", peer.UserID)
}

// CleanupDeletedAccounts removes dialogs whose other account is
// deleted: the whole history is deleted (revoke=false), which
// clears the dialog from the chat list. Every candidate is
// re-verified as deleted immediately before removal. The batch
// stops at the first error and is resumable by re-running.
func (c *Client) CleanupDeletedAccounts(ctx context.Context, opts DeletedCleanupOptions) (DeletedCleanupReport, error) {
	delay := opts.Delay
	if delay == 0 {
		delay = 2500 * time.Millisecond
	}
	report := DeletedCleanupReport{DryRun: opts.DryRun, Items: []DeletedCleanupItem{}}

	dialogs, total, err := c.allDialogs(ctx, 0)
	if err != nil {
		return report, err
	}
	report.TotalDialogs = total
	if report.TotalDialogs == 0 {
		report.TotalDialogs = len(dialogs)
	}
	report.ScannedDialogs = len(dialogs)

	self, err := c.Self(ctx)
	if err != nil {
		return report, err
	}

	deleted := 0
	for i, d := range dialogs {
		if d.user == nil || !d.user.Deleted {
			continue
		}
		report.Candidates++
		item := DeletedCleanupItem{ChatID: d.ID, Title: d.Title}
		if d.ID == self.ID {
			item.Mode = "skipped"
			item.Reason = "self dialog"
			report.Items = append(report.Items, item)
			continue
		}
		if opts.Allow != nil && !opts.Allow(d.ID) {
			item.Mode = "skipped"
			item.Reason = "not in allowlist"
			report.Items = append(report.Items, item)
			continue
		}
		peer, ok := d.peer.(*tg.InputPeerUser)
		if !ok {
			item.Mode = "skipped"
			item.Reason = "user peer missing"
			report.Items = append(report.Items, item)
			continue
		}
		isDeleted, verr := c.verifyUserDeleted(ctx, peer)
		if verr != nil {
			item.Mode = "error"
			item.Reason = verr.Error()
			report.Items = append(report.Items, item)
			report.Stopped = fmt.Sprintf("deleted-verify failed for chat %d", d.ID)
			return report, verr
		}
		if !isDeleted {
			item.Mode = "skipped"
			item.Reason = "account is not deleted (verified)"
			report.Items = append(report.Items, item)
			continue
		}
		if opts.DryRun {
			item.Mode = "planned"
			report.Planned++
			report.Items = append(report.Items, item)
			if opts.Progress != nil {
				opts.Progress(fmt.Sprintf("chat %d: planned (deleted account)", d.ID))
			}
			continue
		}
		if opts.Limit > 0 && deleted >= opts.Limit {
			item.Mode = "skipped"
			item.Reason = "limit reached"
			report.Items = append(report.Items, item)
			continue
		}
		if err := c.deleteHistory(ctx, peer, false); err != nil {
			item.Mode = "error"
			item.Reason = err.Error()
			report.Items = append(report.Items, item)
			report.Stopped = fmt.Sprintf("delete failed for chat %d", d.ID)
			if opts.Progress != nil {
				opts.Progress(fmt.Sprintf("chat %d: ERROR %v", d.ID, err))
			}
			return report, err
		}
		item.Mode = "deleted"
		deleted++
		report.DeletedDialogs++
		report.Items = append(report.Items, item)
		if opts.Progress != nil {
			opts.Progress(fmt.Sprintf("chat %d: deleted (deleted account)", d.ID))
		}
		if i < len(dialogs)-1 {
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
	return report, nil
}
