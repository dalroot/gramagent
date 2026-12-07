package client

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestLargestPhotoSize(t *testing.T) {
	photo := &tg.Photo{Sizes: []tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "s", W: 90, H: 68},
		&tg.PhotoSizeProgressive{Type: "x", W: 697, H: 405},
		&tg.PhotoSize{Type: "m", W: 320, H: 186},
		&tg.PhotoCachedSize{Type: "i", W: 10, H: 10},
		&tg.PhotoStrippedSize{Type: "j"},
	}}
	typ, w, h, ok := largestPhotoSize(photo)
	if !ok || typ != "x" || w != 697 || h != 405 {
		t.Fatalf("largestPhotoSize = (%q, %d, %d, %v), want (\"x\", 697, 405, true)", typ, w, h, ok)
	}
	// Only cached/stripped sizes: nothing downloadable.
	_, _, _, ok = largestPhotoSize(&tg.Photo{Sizes: []tg.PhotoSizeClass{
		&tg.PhotoCachedSize{Type: "i", W: 10, H: 10},
		&tg.PhotoStrippedSize{Type: "j"},
	}})
	if ok {
		t.Fatalf("largestPhotoSize with only previews should report not ok")
	}
	// No sizes at all.
	_, _, _, ok = largestPhotoSize(&tg.Photo{})
	if ok {
		t.Fatalf("largestPhotoSize with no sizes should report not ok")
	}
}

func TestPhotoOfMessage(t *testing.T) {
	// No media.
	if _, err := photoOfMessage(&tg.Message{ID: 1}); err == nil {
		t.Fatalf("expected error for message without media")
	}
	// Non-photo media.
	doc := &tg.Message{ID: 2}
	doc.SetMedia(&tg.MessageMediaDocument{Document: &tg.Document{ID: 5}})
	if _, err := photoOfMessage(doc); err == nil {
		t.Fatalf("expected error for non-photo media")
	}
	// Photo media.
	photo := &tg.Photo{ID: 7, Sizes: []tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "x", W: 100, H: 50},
	}}
	msg := &tg.Message{ID: 3}
	msg.SetMedia(&tg.MessageMediaPhoto{Photo: photo})
	got, err := photoOfMessage(msg)
	if err != nil {
		t.Fatalf("photoOfMessage: %v", err)
	}
	if got.ID != 7 {
		t.Fatalf("photoOfMessage ID = %d, want 7", got.ID)
	}
}

func TestPhotoExt(t *testing.T) {
	cases := []struct {
		typ  tg.StorageFileTypeClass
		want string
	}{
		{&tg.StorageFileJpeg{}, "jpg"},
		{&tg.StorageFilePng{}, "png"},
		{&tg.StorageFileWebp{}, "webp"},
		{&tg.StorageFileGif{}, "gif"},
		{nil, "jpg"},
	}
	for _, tc := range cases {
		if got := photoExt(tc.typ); got != tc.want {
			t.Fatalf("photoExt(%T) = %q, want %q", tc.typ, got, tc.want)
		}
	}
}
