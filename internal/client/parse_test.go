package client

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestResolveTarget(t *testing.T) {
	cases := map[string]string{
		"@alice":             "alice",
		"alice":              "alice",
		"https://t.me/alice": "alice",
		"http://t.me/alice":  "alice",
		"t.me/alice":         "alice",
		"  @bob  ":           "bob",
	}
	for in, want := range cases {
		if got := resolveTarget(in); got != want {
			t.Errorf("resolveTarget(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseMessages(t *testing.T) {
	res := &tg.MessagesMessages{
		Messages: []tg.MessageClass{
			&tg.Message{ID: 1, Date: 1700000000, Message: "hi", PeerID: &tg.PeerUser{UserID: 7}, FromID: &tg.PeerUser{UserID: 7}},
			&tg.Message{ID: 2, Date: 1700000001, Message: "yo", Out: true, PeerID: &tg.PeerUser{UserID: 7}},
			&tg.MessageEmpty{ID: 3},
			&tg.Message{ID: 4, Date: 1700000002, Message: "a reply", PeerID: &tg.PeerUser{UserID: 7}, ReplyTo: &tg.MessageReplyHeader{ReplyToMsgID: 1}},
		},
	}
	msgs := parseMessages(res)
	if len(msgs) != 3 {
		t.Fatalf("parseMessages must skip empty messages, got %d", len(msgs))
	}
	if msgs[0].ID != 1 || msgs[0].Text != "hi" || msgs[0].Out || msgs[0].ChatID != 7 {
		t.Fatalf("first message wrong: %+v", msgs[0])
	}
	if !msgs[1].Out {
		t.Fatalf("second message must be marked out: %+v", msgs[1])
	}
	if msgs[2].ReplyTo != 1 {
		t.Fatalf("reply-to must be parsed, got %+v", msgs[2])
	}
}

func TestParseMessagesChannelMessages(t *testing.T) {
	// messages.getHistory on a channel returns
	// messages.channelMessages; dropping that type made every channel
	// read come back empty.
	res := &tg.MessagesChannelMessages{
		Count: 2,
		Messages: []tg.MessageClass{
			&tg.Message{ID: 10, Date: 1700000000, Message: "channel post", PeerID: &tg.PeerChannel{ChannelID: 4382000216}},
			&tg.Message{ID: 11, Date: 1700000001, Message: "second post", PeerID: &tg.PeerChannel{ChannelID: 4382000216}},
		},
	}
	msgs := parseMessages(res)
	if len(msgs) != 2 {
		t.Fatalf("parseMessages must handle MessagesChannelMessages, got %d", len(msgs))
	}
	if msgs[0].ID != 10 || msgs[0].Text != "channel post" || msgs[0].ChatID != 4382000216 {
		t.Fatalf("first channel message wrong: %+v", msgs[0])
	}
}

func TestParseDialogs(t *testing.T) {
	res := &tg.MessagesDialogs{
		Dialogs: []tg.DialogClass{
			&tg.Dialog{Peer: &tg.PeerUser{UserID: 7}, UnreadCount: 3, TopMessage: 9},
			&tg.Dialog{Peer: &tg.PeerChannel{ChannelID: 5}, UnreadCount: 0, TopMessage: 4},
		},
		Messages: []tg.MessageClass{
			&tg.Message{ID: 9, Date: 1700000000, Message: "last", PeerID: &tg.PeerUser{UserID: 7}},
			&tg.Message{ID: 4, Date: 1700000000, Message: "post", PeerID: &tg.PeerChannel{ChannelID: 5}},
		},
		Chats: []tg.ChatClass{
			&tg.Channel{ID: 5, Title: "News", Username: "news"},
		},
		Users: []tg.UserClass{
			&tg.User{ID: 7, FirstName: "Al", LastName: "Ice", Username: "alice"},
		},
	}
	dialogs := parseDialogs(res)
	if len(dialogs) != 2 {
		t.Fatalf("parseDialogs must return 2 dialogs, got %d", len(dialogs))
	}
	if dialogs[0].Type != "user" || dialogs[0].Title != "Al Ice" || dialogs[0].Unread != 3 || dialogs[0].LastMessageText != "last" {
		t.Fatalf("user dialog wrong: %+v", dialogs[0])
	}
	if dialogs[1].Type != "channel" || dialogs[1].Title != "News" || dialogs[1].Username != "news" {
		t.Fatalf("channel dialog wrong: %+v", dialogs[1])
	}
}

func TestExtractSentMessageID(t *testing.T) {
	upd := &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateNewMessage{Message: &tg.Message{ID: 77, PeerID: &tg.PeerUser{UserID: 7}}},
		},
	}
	if got := extractSentMessageID(upd); got != 77 {
		t.Fatalf("extractSentMessageID = %d, want 77", got)
	}
	if got := extractSentMessageID(&tg.Updates{}); got != 0 {
		t.Fatalf("empty updates must give 0, got %d", got)
	}
}
