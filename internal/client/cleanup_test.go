package client

import (
	"testing"

	"github.com/gotd/td/tg"
)

func joinMsg(id int) Message {
	return Message{ID: id, Type: "service", Action: JoinAction}
}

func textMsg(id int) Message {
	return Message{ID: id, Type: "message", Text: "hi"}
}

func TestDecideJoinCleanupOnlyJoin(t *testing.T) {
	mode, ids, _ := decideJoinCleanup([]Message{joinMsg(7)}, 1, 1)
	if mode != "delete_history" || len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("mode=%q ids=%v, want delete_history [7]", mode, ids)
	}
}

func TestDecideJoinCleanupMixed(t *testing.T) {
	mode, ids, _ := decideJoinCleanup([]Message{textMsg(9), joinMsg(7)}, 2, 2)
	if mode != "delete_messages" || len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("mode=%q ids=%v, want delete_messages [7]", mode, ids)
	}
}

func TestDecideJoinCleanupNoJoin(t *testing.T) {
	mode, _, _ := decideJoinCleanup([]Message{textMsg(3)}, 1, 1)
	if mode != "skipped" {
		t.Fatalf("mode=%q, want skipped", mode)
	}
}

func TestDecideJoinCleanupPartialScan(t *testing.T) {
	mode, _, reason := decideJoinCleanup([]Message{joinMsg(7)}, 500, 100)
	if mode != "skipped" || reason == "" {
		t.Fatalf("mode=%q reason=%q, want skipped with reason", mode, reason)
	}
}

func TestDecideJoinCleanupOtherServiceKept(t *testing.T) {
	pin := Message{ID: 8, Type: "service", Action: "pin_message"}
	mode, ids, _ := decideJoinCleanup([]Message{pin, joinMsg(7)}, 2, 2)
	if mode != "delete_messages" || len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("mode=%q ids=%v, want delete_messages [7]", mode, ids)
	}
}

func TestParseDialogsPageServiceTopMessage(t *testing.T) {
	res := &tg.MessagesDialogsSlice{
		Count: 1,
		Dialogs: []tg.DialogClass{
			&tg.Dialog{
				Peer:        &tg.PeerUser{UserID: 42},
				TopMessage:  3052,
				UnreadCount: 1,
			},
		},
		Messages: []tg.MessageClass{
			&tg.MessageService{
				ID:     3052,
				Date:   1797321011,
				PeerID: &tg.PeerUser{UserID: 42},
				Action: &tg.MessageActionContactSignUp{},
			},
		},
		Users: []tg.UserClass{
			&tg.User{ID: 42, AccessHash: 99, FirstName: "Test"},
		},
	}
	page := parseDialogsPage(res)
	if len(page.dialogs) != 1 {
		t.Fatalf("dialogs=%d, want 1", len(page.dialogs))
	}
	d := page.dialogs[0]
	if d.LastMessageAction != JoinAction {
		t.Fatalf("LastMessageAction=%q, want %q", d.LastMessageAction, JoinAction)
	}
	if d.LastMessageDate != 1797321011 {
		t.Fatalf("LastMessageDate=%d, want 1797321011", d.LastMessageDate)
	}
	if d.peer == nil {
		t.Fatal("peer is nil, want input peer for paging")
	}
	if !page.hasNext || page.nextID != 3052 {
		t.Fatalf("hasNext=%v nextID=%d, want true/3052", page.hasNext, page.nextID)
	}
	if page.count != 1 {
		t.Fatalf("count=%d, want 1", page.count)
	}
}
