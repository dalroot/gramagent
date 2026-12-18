package client

import (
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

func TestParseMessagesPhotoMedia(t *testing.T) {
	res := &tg.MessagesMessages{
		Messages: []tg.MessageClass{
			&tg.Message{
				ID: 5, Date: 1700000000, PeerID: &tg.PeerUser{UserID: 7}, FromID: &tg.PeerUser{UserID: 7},
				Media: &tg.MessageMediaPhoto{
					Spoiler: true,
					Photo: &tg.Photo{Sizes: []tg.PhotoSizeClass{
						&tg.PhotoSize{Type: "m", W: 320, H: 240},
						&tg.PhotoSize{Type: "x", W: 1280, H: 960},
					}},
				},
			},
		},
		Users: []tg.UserClass{&tg.User{ID: 7, FirstName: "Bot", Username: "somebot"}},
	}
	msgs := parseMessages(res)
	if len(msgs) != 1 {
		t.Fatalf("want 1 message, got %d", len(msgs))
	}
	m := msgs[0]
	if m.Media == nil || m.Media.Kind != "photo" || m.Media.Width != 1280 || m.Media.Height != 960 || !m.Media.Spoiler {
		t.Fatalf("photo media not parsed completely: %+v", m.Media)
	}
	if len(m.Media.PhotoSizes) != 2 {
		t.Fatalf("photo sizes missing: %+v", m.Media.PhotoSizes)
	}
	if m.FromName != "Bot" || m.FromUsername != "somebot" {
		t.Fatalf("sender not resolved: %+v", m)
	}
}

func TestParseMessagesRichMessageText(t *testing.T) {
	msg := &tg.Message{ID: 6, Date: 1700000000, PeerID: &tg.PeerUser{UserID: 7}}
	msg.SetRichMessage(tg.RichMessage{
		Blocks: []tg.PageBlockClass{
			&tg.PageBlockTitle{Text: &tg.TextPlain{Text: "Check someone"}},
			&tg.PageBlockParagraph{Text: &tg.TextConcat{Texts: []tg.RichTextClass{
				&tg.TextPlain{Text: "Send a "},
				&tg.TextBold{Text: &tg.TextPlain{Text: "user ID"}},
				&tg.TextPlain{Text: " to see the history."},
			}}},
			&tg.PageBlockPhoto{PhotoID: 42},
		},
		Photos: []tg.PhotoClass{&tg.Photo{ID: 42}},
	})
	res := &tg.MessagesMessages{Messages: []tg.MessageClass{msg}}
	msgs := parseMessages(res)
	if len(msgs) != 1 {
		t.Fatalf("want 1 message, got %d", len(msgs))
	}
	m := msgs[0]
	if m.Rich == nil || m.Rich.Blocks != 3 || m.Rich.Photos != 1 {
		t.Fatalf("rich info missing: %+v", m.Rich)
	}
	if !strings.Contains(m.Text, "Check someone") || !strings.Contains(m.Text, "Send a user ID to see the history.") || !strings.Contains(m.Text, "[photo]") {
		t.Fatalf("rich text not flattened into Text: %q", m.Text)
	}
}

func TestParseMessagesServiceAndReactions(t *testing.T) {
	res := &tg.MessagesMessages{
		Messages: []tg.MessageClass{
			&tg.MessageService{
				ID: 7, Date: 1700000000, PeerID: &tg.PeerChat{ChatID: 3}, FromID: &tg.PeerUser{UserID: 7},
				Action: &tg.MessageActionPinMessage{},
			},
			&tg.Message{
				ID: 8, Date: 1700000001, Message: "post", PeerID: &tg.PeerChannel{ChannelID: 5},
				Views: 100, Forwards: 4, EditDate: 1700000100,
				Entities: []tg.MessageEntityClass{&tg.MessageEntityTextURL{Offset: 0, Length: 4, URL: "https://example.com"}},
				Reactions: tg.MessageReactions{Results: []tg.ReactionCount{
					{Reaction: &tg.ReactionEmoji{Emoticon: "🔥"}, Count: 3, ChosenOrder: 1},
				}},
			},
		},
	}
	msgs := parseMessages(res)
	if len(msgs) != 2 {
		t.Fatalf("service messages must be kept, got %d", len(msgs))
	}
	if msgs[0].Type != "service" || msgs[0].Action != "pin_message" {
		t.Fatalf("service message wrong: %+v", msgs[0])
	}
	m := msgs[1]
	if m.Views != 100 || m.Forwards != 4 || m.EditDate != 1700000100 {
		t.Fatalf("views/forwards/edit missing: %+v", m)
	}
	if len(m.Entities) != 1 || m.Entities[0].Type != "text_url" || m.Entities[0].URL != "https://example.com" {
		t.Fatalf("entities wrong: %+v", m.Entities)
	}
	if len(m.Reactions) != 1 || m.Reactions[0].Emoticon != "🔥" || m.Reactions[0].Count != 3 || !m.Reactions[0].Chosen {
		t.Fatalf("reactions wrong: %+v", m.Reactions)
	}
}

func TestParseMediaDocumentVideo(t *testing.T) {
	info := parseMedia(&tg.MessageMediaDocument{
		Document: &tg.Document{
			MimeType: "video/mp4", Size: 12345,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeFilename{FileName: "clip.mp4"},
				&tg.DocumentAttributeVideo{W: 640, H: 360, Duration: 12.5},
			},
		},
	})
	if info == nil || info.Kind != "video" || info.FileName != "clip.mp4" || info.Width != 640 || info.DurationSec != 12 || info.SizeBytes != 12345 {
		t.Fatalf("document media wrong: %+v", info)
	}
	if parseMedia(&tg.MessageMediaEmpty{}) != nil {
		t.Fatal("empty media must stay nil")
	}
}
