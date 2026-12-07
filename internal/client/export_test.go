package client

import (
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

func TestSplitTextEntitiesPlain(t *testing.T) {
	text, ents := splitTextEntities("سلام دنیا", nil)
	s, ok := text.(string)
	if !ok || s != "سلام دنیا" {
		t.Fatalf("plain text should stay a string, got %#v", text)
	}
	if len(ents) != 1 || ents[0].Type != "plain" || ents[0].Text != "سلام دنیا" {
		t.Fatalf("plain text_entities wrong: %#v", ents)
	}
}

func TestSplitTextEntitiesBold(t *testing.T) {
	ents := []tg.MessageEntityClass{
		&tg.MessageEntityBold{Offset: 6, Length: 5},
	}
	text, out := splitTextEntities("hello world", ents)
	arr, ok := text.([]any)
	if !ok || len(arr) != 2 {
		t.Fatalf("expected 2 segments, got %#v", text)
	}
	if arr[0] != "hello " {
		t.Fatalf("first segment wrong: %#v", arr[0])
	}
	e, ok := arr[1].(ExportEntity)
	if !ok || e.Type != "bold" || e.Text != "world" {
		t.Fatalf("bold segment wrong: %#v", arr[1])
	}
	if len(out) != 2 || out[0].Type != "plain" || out[1].Type != "bold" {
		t.Fatalf("text_entities wrong: %#v", out)
	}
}

func TestSplitTextEntitiesPersianEmoji(t *testing.T) {
	// "سلام " = 5 UTF-16 units, "😀" = 2 (surrogate pair), " " = 1,
	// so "دنیا" starts at UTF-16 offset 8.
	ents := []tg.MessageEntityClass{
		&tg.MessageEntityBold{Offset: 8, Length: 4},
	}
	text, out := splitTextEntities("سلام 😀 دنیا", ents)
	arr, ok := text.([]any)
	if !ok || len(arr) != 2 {
		t.Fatalf("expected 2 segments, got %#v", text)
	}
	if arr[0] != "سلام 😀 " {
		t.Fatalf("first segment wrong: %#v", arr[0])
	}
	e, ok := arr[1].(ExportEntity)
	if !ok || e.Type != "bold" || e.Text != "دنیا" {
		t.Fatalf("bold segment wrong: %#v", arr[1])
	}
	if len(out) != 2 || out[1].Text != "دنیا" {
		t.Fatalf("text_entities wrong: %#v", out)
	}
}

func TestSplitTextEntitiesLinkURL(t *testing.T) {
	ents := []tg.MessageEntityClass{
		&tg.MessageEntityTextURL{Offset: 0, Length: 4, URL: "https://example.com"},
	}
	_, out := splitTextEntities("link text", ents)
	if len(out) != 2 || out[0].Type != "text_link" || out[0].URL != "https://example.com" {
		t.Fatalf("text_link URL not kept: %#v", out)
	}
}

func TestServiceActionName(t *testing.T) {
	cases := map[tg.MessageActionClass]string{
		&tg.MessageActionPinMessage{}:     "pin_message",
		&tg.MessageActionChatAddUser{}:    "invite_members",
		&tg.MessageActionChannelCreate{}:  "create_channel",
		&tg.MessageActionContactSignUp{}:  "joined_telegram",
		&tg.MessageActionSetChatTheme{}:   "edit_chat_theme",
		&tg.MessageActionGiveawayLaunch{}: "giveaway_launch",
		&tg.MessageActionGiftPremium{}:    "send_premium_gift",
		&tg.MessageActionPhoneCall{}:      "phone_call",
	}
	for action, want := range cases {
		if got := serviceActionName(action); got != want {
			t.Fatalf("action %T: got %q, want %q", action, got, want)
		}
	}
	if got := serviceActionName(nil); got != "" {
		t.Fatalf("nil action should map to empty, got %q", got)
	}
}

func TestFromIDString(t *testing.T) {
	if got := fromIDString(&tg.PeerUser{UserID: 123}); got != "user123" {
		t.Fatalf("got %q", got)
	}
	if got := fromIDString(&tg.PeerChannel{ChannelID: 456}); got != "channel456" {
		t.Fatalf("got %q", got)
	}
	if got := fromIDString(&tg.PeerChat{ChatID: 789}); got != "chat789" {
		t.Fatalf("got %q", got)
	}
}

func TestDisplayName(t *testing.T) {
	u := &tg.User{FirstName: "علی", LastName: "رضایی"}
	if got := displayName(u); got != "علی رضایی" {
		t.Fatalf("got %q", got)
	}
	u = &tg.User{Username: "ali123"}
	if got := displayName(u); got != "ali123" {
		t.Fatalf("got %q", got)
	}
	u = &tg.User{Deleted: true}
	if got := displayName(u); got != "Deleted Account" {
		t.Fatalf("got %q", got)
	}
}

func TestChatInfo(t *testing.T) {
	e := &exporter{
		users: map[int64]*tg.User{
			1: {ID: 1, FirstName: "علی"},
			2: {ID: 2, FirstName: "Bot", Bot: true},
		},
		chats: map[int64]tg.ChatClass{
			10: &tg.Channel{ID: 10, Title: "My Group", Megagroup: true, Username: "mygroup"},
			11: &tg.Channel{ID: 11, Title: "Private", Megagroup: true},
			12: &tg.Channel{ID: 12, Title: "News", Username: "news"},
			13: &tg.Chat{ID: 13, Title: "Old Group"},
		},
	}
	if _, name, typ, pub := e.chatInfo(&tg.InputPeerUser{UserID: 1}); name != "علی" || typ != "personal_chat" || pub {
		t.Fatalf("user chat: %q %q %v", name, typ, pub)
	}
	if _, _, typ, _ := e.chatInfo(&tg.InputPeerUser{UserID: 2}); typ != "bot_chat" {
		t.Fatalf("bot chat type: %q", typ)
	}
	if _, name, typ, pub := e.chatInfo(&tg.InputPeerChannel{ChannelID: 10}); name != "My Group" || typ != "public_supergroup" || !pub {
		t.Fatalf("public supergroup: %q %q %v", name, typ, pub)
	}
	if _, _, typ, pub := e.chatInfo(&tg.InputPeerChannel{ChannelID: 11}); typ != "private_supergroup" || pub {
		t.Fatalf("private supergroup: %q %v", typ, pub)
	}
	if _, _, typ, pub := e.chatInfo(&tg.InputPeerChannel{ChannelID: 12}); typ != "public_channel" || !pub {
		t.Fatalf("public channel: %q %v", typ, pub)
	}
	if _, name, typ, _ := e.chatInfo(&tg.InputPeerChat{ChatID: 13}); name != "Old Group" || typ != "private_group" {
		t.Fatalf("basic group: %q %q", name, typ)
	}
}

func TestDesktopDateFormat(t *testing.T) {
	got := desktopDate(1765049227)
	parts := strings.Split(got, "_")
	if len(parts) != 2 || len(parts[0]) != 10 || len(parts[1]) != 8 {
		t.Fatalf("bad desktop date %q", got)
	}
	if parts[0][2] != '-' || parts[0][5] != '-' || parts[1][2] != '-' || parts[1][5] != '-' {
		t.Fatalf("bad desktop date separators %q", got)
	}
}

func TestJoinable(t *testing.T) {
	e := &exporter{}
	a := &ExportMessage{FromID: "user1", DateUnixtime: "1000000"}
	b := &ExportMessage{FromID: "user1", DateUnixtime: "1000100"}
	if !e.joinable(a, b) {
		t.Fatalf("same sender within 100s should join")
	}
	c := &ExportMessage{FromID: "user1", DateUnixtime: "1001000"}
	if e.joinable(a, c) {
		t.Fatalf("1000s apart should not join")
	}
	d := &ExportMessage{FromID: "user2", DateUnixtime: "1000100"}
	if e.joinable(a, d) {
		t.Fatalf("different sender should not join")
	}
	fwd := &ExportMessage{FromID: "user1", DateUnixtime: "1000002", ForwardedFrom: "Someone"}
	if e.joinable(a, fwd) {
		t.Fatalf("forwarded state differs, should not join")
	}
	f1 := &ExportMessage{FromID: "user1", DateUnixtime: "1000000", ForwardedFrom: "Someone"}
	f2 := &ExportMessage{FromID: "user1", DateUnixtime: "1000002", ForwardedFrom: "Someone"}
	if e.joinable(f1, f2) {
		t.Fatalf("forwarded messages join only within 1s")
	}
	f3 := &ExportMessage{FromID: "user1", DateUnixtime: "1000001", ForwardedFrom: "Someone"}
	if !e.joinable(f1, f3) {
		t.Fatalf("forwarded messages within 1s should join")
	}
}

func TestEntitiesToHTML(t *testing.T) {
	ents := []ExportEntity{
		{Type: "plain", Text: "a <b> tag & "},
		{Type: "bold", Text: "bold"},
		{Type: "link", Text: "https://x.com"},
	}
	out := entitiesToHTML(ents)
	if !strings.Contains(out, "a &lt;b&gt; tag &amp; ") {
		t.Fatalf("escaping wrong: %s", out)
	}
	if !strings.Contains(out, "<b>bold</b>") {
		t.Fatalf("bold missing: %s", out)
	}
	if !strings.Contains(out, "<a href=\"https://x.com\">https://x.com</a>") {
		t.Fatalf("link missing: %s", out)
	}
}

func TestClassifyDocument(t *testing.T) {
	video := &tg.Document{Attributes: []tg.DocumentAttributeClass{
		&tg.DocumentAttributeVideo{Duration: 12, W: 640, H: 360},
	}}
	if k := classifyDocument(video); k.mediaType != "video_file" || k.folder != folderVideoFiles {
		t.Fatalf("video: %#v", k)
	}
	round := &tg.Document{Attributes: []tg.DocumentAttributeClass{
		&tg.DocumentAttributeVideo{RoundMessage: true, Duration: 5},
	}}
	if k := classifyDocument(round); k.mediaType != "video_message" || k.folder != folderRoundVideo {
		t.Fatalf("round: %#v", k)
	}
	voice := &tg.Document{Attributes: []tg.DocumentAttributeClass{
		&tg.DocumentAttributeAudio{Voice: true, Duration: 30},
	}}
	if k := classifyDocument(voice); k.mediaType != "voice_message" || k.folder != folderVoice {
		t.Fatalf("voice: %#v", k)
	}
	sticker := &tg.Document{MimeType: "image/webp", Attributes: []tg.DocumentAttributeClass{
		&tg.DocumentAttributeSticker{Alt: "😀"},
	}}
	if k := classifyDocument(sticker); k.mediaType != "sticker" || k.folder != folderStickers {
		t.Fatalf("sticker: %#v", k)
	}
	plain := &tg.Document{Attributes: []tg.DocumentAttributeClass{
		&tg.DocumentAttributeFilename{FileName: "doc.pdf"},
	}}
	if k := classifyDocument(plain); k.mediaType != "" || k.folder != folderFiles {
		t.Fatalf("plain file: %#v", k)
	}
}

func TestLargestSize(t *testing.T) {
	photo := &tg.Photo{Sizes: []tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "s", W: 90, H: 90},
		&tg.PhotoSizeProgressive{Type: "x", W: 697, H: 405},
		&tg.PhotoSize{Type: "m", W: 320, H: 186},
	}}
	typ, w, h, ok := largestSize(photo.Sizes)
	if !ok || typ != "x" || w != 697 || h != 405 {
		t.Fatalf("largest: %q %d %d %v", typ, w, h, ok)
	}
	thumb, ok := thumbPhotoSize(photo)
	if !ok || thumb != "m" {
		t.Fatalf("thumb should be m (<=320), got %q %v", thumb, ok)
	}
}

func TestInferSender(t *testing.T) {
	e := &exporter{
		chatID: 8629398713, chatName: "J4MASB", chatType: "personal_chat",
		users: map[int64]*tg.User{
			9187558936: {ID: 9187558936, FirstName: "رحیم", Self: true},
		},
	}
	if name, id := e.inferSender(false); name != "J4MASB" || id != "user8629398713" {
		t.Fatalf("incoming private: got %q %q", name, id)
	}
	if name, id := e.inferSender(true); name != "رحیم" || id != "user9187558936" {
		t.Fatalf("outgoing private: got %q %q", name, id)
	}
	e.chatType = "private_channel"
	if name, id := e.inferSender(false); name != "J4MASB" || id != "channel8629398713" {
		t.Fatalf("channel post: got %q %q", name, id)
	}
}

func TestServiceText(t *testing.T) {
	m := &ExportMessage{Action: "pin_message", From: "علی"}
	if got := serviceText(m); !strings.Contains(got, "pinned") {
		t.Fatalf("got %q", got)
	}
	m = &ExportMessage{Action: "invite_members", From: "علی", Members: []string{"رضا", "سارا"}}
	if got := serviceText(m); !strings.Contains(got, "رضا") {
		t.Fatalf("got %q", got)
	}
}
