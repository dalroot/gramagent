package client

import (
	"encoding/base64"
	"testing"

	"github.com/gotd/td/tg"
)

func TestDecodeCallbackDataBase64(t *testing.T) {
	want := []byte{0x06, 0x0f, 0x00, 0xff}
	got, err := DecodeCallbackData(base64.StdEncoding.EncodeToString(want), "")
	if err != nil {
		t.Fatalf("DecodeCallbackData: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("got %x, want %x", got, want)
	}
}

func TestDecodeCallbackDataText(t *testing.T) {
	got, err := DecodeCallbackData("", "block-123+456")
	if err != nil {
		t.Fatalf("DecodeCallbackData: %v", err)
	}
	if string(got) != "block-123+456" {
		t.Fatalf("got %q", got)
	}
}

func TestDecodeCallbackDataErrors(t *testing.T) {
	if _, err := DecodeCallbackData("", ""); err == nil {
		t.Fatal("empty data should error")
	}
	if _, err := DecodeCallbackData("aGVsbG8=", "hello"); err == nil {
		t.Fatal("both forms should error")
	}
	if _, err := DecodeCallbackData("not!base64", ""); err == nil {
		t.Fatal("invalid base64 should error")
	}
}

func TestCallbackAnswerFromTG(t *testing.T) {
	ans := callbackAnswerFromTG(&tg.MessagesBotCallbackAnswer{
		Alert:     true,
		Message:   "done",
		URL:       "https://example.com",
		CacheTime: 5,
		NativeUI:  true,
	})
	if !ans.Alert || ans.Message != "done" || ans.URL != "https://example.com" || ans.CacheTime != 5 || !ans.NativeUI {
		t.Fatalf("unexpected answer: %+v", ans)
	}
	if got := callbackAnswerFromTG(nil); got == nil || got.Alert || got.Message != "" {
		t.Fatalf("nil answer should map to empty answer, got %+v", got)
	}
}
