package client

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestValidateFolderTitle(t *testing.T) {
	if err := validateFolderTitle("خانواده"); err != nil {
		t.Fatalf("valid title rejected: %v", err)
	}
	if err := validateFolderTitle(""); err == nil {
		t.Fatal("empty title accepted")
	}
	if err := validateFolderTitle("1234567890123"); err == nil {
		t.Fatal("13-char title accepted")
	}
	if err := validateFolderTitle("123456789012"); err != nil {
		t.Fatalf("12-char title rejected: %v", err)
	}
}

func TestFreeFolderID(t *testing.T) {
	id, err := freeFolderID(map[int]bool{})
	if err != nil || id != 2 {
		t.Fatalf("empty: id=%d err=%v", id, err)
	}
	id, err = freeFolderID(map[int]bool{2: true, 3: true, 5: true})
	if err != nil || id != 4 {
		t.Fatalf("gap: id=%d err=%v", id, err)
	}
}

func TestInputPeerID(t *testing.T) {
	if id, typ := inputPeerID(&tg.InputPeerUser{UserID: 7}); id != 7 || typ != "user" {
		t.Fatalf("user: %d %q", id, typ)
	}
	if id, typ := inputPeerID(&tg.InputPeerChannel{ChannelID: 9}); id != 9 || typ != "channel" {
		t.Fatalf("channel: %d %q", id, typ)
	}
	if id, typ := inputPeerID(&tg.InputPeerChat{ChatID: 11}); id != 11 || typ != "chat" {
		t.Fatalf("chat: %d %q", id, typ)
	}
}
