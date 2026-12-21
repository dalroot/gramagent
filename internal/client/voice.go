package client

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gotd/td/telegram/message"
	"github.com/gotd/td/telegram/message/styling"
	"github.com/gotd/td/telegram/uploader"
)

// SendVoice uploads a local OGG/Opus audio file and sends it as a
// Telegram voice message, optionally with a caption. Duration is read
// from the OGG container when possible (best effort); an unknown
// duration is left unset and Telegram still accepts the voice.
// Returns the sent message ID (0 if Telegram did not report one).
func (c *Client) SendVoice(ctx context.Context, peer, filePath, caption string) (int, error) {
	if err := c.checkMediaPath(filePath); err != nil {
		return 0, err
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return 0, err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if info.Size() == 0 {
		return 0, fmt.Errorf("file is empty: %s", filePath)
	}
	up := uploader.NewUploader(c.api)
	inputFile, err := up.Upload(ctx, uploader.NewUpload(filepath.Base(filePath), f, info.Size()))
	if err != nil {
		return 0, err
	}
	var opts []styling.StyledTextOption
	if strings.TrimSpace(caption) != "" {
		opts = []styling.StyledTextOption{styling.Plain(caption)}
	}
	voice := message.UploadedDocument(inputFile, opts...).Voice()
	if dur := probeOGGDuration(filePath); dur > 0 {
		voice = voice.Duration(dur)
	}
	sender := message.NewSender(c.api)
	upd, err := sender.To(inputPeer).Media(ctx, voice)
	if err != nil {
		return 0, err
	}
	return extractSentMessageID(upd), nil
}

// probeOGGDuration returns the duration of an OGG/Opus file from the
// granule position of its last page (Opus granule positions count
// 48 kHz samples). It scans only the tail of the file. Any failure
// returns 0 — the caller sends the voice without a duration instead
// of failing.
func probeOGGDuration(path string) time.Duration {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() < 27 {
		return 0
	}
	const tailSize = 64 << 10
	start := info.Size() - tailSize
	if start < 0 {
		start = 0
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return 0
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return 0
	}
	// Find the last OggS page header; its granule position is the
	// 8-byte little-endian value at offset 6.
	for i := len(b) - 27; i >= 0; i-- {
		if string(b[i:i+4]) != "OggS" {
			continue
		}
		granule := binary.LittleEndian.Uint64(b[i+6 : i+14])
		if granule == 0 || granule == ^uint64(0) {
			continue
		}
		return time.Duration(granule) * time.Second / 48000
	}
	return 0
}
