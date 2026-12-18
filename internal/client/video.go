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

// maxVideoSize is the largest video GramAgent will send: Telegram user
// clients cap uploads at 2 GiB for non-Premium accounts.
const maxVideoSize = 2 << 30

// SendVideo uploads a local video file and sends it as a video message,
// optionally with a caption. Duration and resolution are read from the
// MP4 header when possible (best effort); unknown values are left
// unset and Telegram still accepts the video. Returns the sent message
// ID (0 if Telegram did not report one).
func (c *Client) SendVideo(ctx context.Context, peer, filePath, caption string) (int, error) {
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
	switch {
	case info.Size() == 0:
		return 0, fmt.Errorf("file is empty: %s", filePath)
	case info.Size() > maxVideoSize:
		return 0, fmt.Errorf("file is too large to send (%d bytes, max %d)", info.Size(), maxVideoSize)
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
	video := message.UploadedDocument(inputFile, opts...).MIME(mimeForVideo(filePath)).Video().SupportsStreaming()
	if dur, w, h := probeMP4(filePath); dur > 0 || (w > 0 && h > 0) {
		if dur > 0 {
			video = video.Duration(dur)
		}
		if w > 0 && h > 0 {
			video = video.Resolution(w, h)
		}
	}
	sender := message.NewSender(c.api)
	upd, err := sender.To(inputPeer).Media(ctx, video)
	if err != nil {
		return 0, err
	}
	return extractSentMessageID(upd), nil
}

// mimeForVideo picks the MIME type from the file extension.
// Unknown extensions fall back to MP4, which is also what Telegram
// expects for the generic video document.
func mimeForVideo(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	case ".avi":
		return "video/x-msvideo"
	default:
		return message.DefaultVideoMIME
	}
}

// probeMP4 reads duration and resolution from an MP4 file's header
// atoms (mvhd + tkhd). It only reads atom headers, seeking past media
// data, so it is cheap even on large files. Any failure (not an MP4,
// truncated header, missing atoms) returns zeros — the caller sends
// the video without attributes instead of failing.
func probeMP4(path string) (dur time.Duration, w, h int) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, 0
	}
	defer f.Close()
	for {
		typ, size, hdr, err := readAtomHeader(f)
		if err != nil || size < int64(hdr) {
			return 0, 0, 0
		}
		if typ == "moov" {
			return parseMoov(f, size-int64(hdr))
		}
		if _, err := f.Seek(size-int64(hdr), io.SeekCurrent); err != nil {
			return 0, 0, 0
		}
	}
}

// readAtomHeader reads one MP4 atom header at the current position.
// It returns the atom type, total atom size (including header) and
// header size. A 64-bit largesize (size == 1) is handled; size == 0
// (extends to EOF) is reported as an error because a container atom
// we care about never uses it.
func readAtomHeader(f *os.File) (typ string, size int64, hdr int, err error) {
	var head [8]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return "", 0, 0, err
	}
	s := binary.BigEndian.Uint32(head[0:4])
	typ = string(head[4:8])
	switch s {
	case 1:
		var large [8]byte
		if _, err := io.ReadFull(f, large[:]); err != nil {
			return "", 0, 0, err
		}
		return typ, int64(binary.BigEndian.Uint64(large[:])), 16, nil
	case 0:
		return "", 0, 0, io.ErrUnexpectedEOF
	default:
		return typ, int64(s), 8, nil
	}
}

// parseMoov scans a moov atom of the given payload size for mvhd
// (duration) and the first video trak's tkhd (resolution).
func parseMoov(f *os.File, size int64) (dur time.Duration, w, h int) {
	end, _ := f.Seek(0, io.SeekCurrent)
	end += size
	for {
		pos, _ := f.Seek(0, io.SeekCurrent)
		if pos >= end {
			break
		}
		typ, atomSize, hdr, err := readAtomHeader(f)
		if err != nil || atomSize < int64(hdr) || pos+atomSize > end {
			break
		}
		payload := atomSize - int64(hdr)
		switch typ {
		case "mvhd":
			dur = parseMVHD(f, payload)
		case "trak":
			if tw, th := parseTrak(f, payload); tw > 0 && th > 0 && w == 0 {
				w, h = tw, th
			}
		}
		if _, err := f.Seek(pos+atomSize, io.SeekStart); err != nil {
			break
		}
	}
	return dur, w, h
}

// parseMVHD reads timescale and duration from an mvhd payload.
// Version 0 stores 32-bit values; version 1 stores 64-bit durations.
func parseMVHD(f *os.File, payload int64) time.Duration {
	need := int64(32)
	if payload < need {
		need = payload
	}
	if need < 20 {
		return 0
	}
	b := make([]byte, need)
	if _, err := io.ReadFull(f, b); err != nil {
		return 0
	}
	version := b[0]
	switch version {
	case 0:
		timescale := binary.BigEndian.Uint32(b[12:16])
		duration := binary.BigEndian.Uint32(b[16:20])
		if timescale == 0 {
			return 0
		}
		return time.Duration(duration) * time.Second / time.Duration(timescale)
	case 1:
		if need < 32 {
			return 0
		}
		timescale := binary.BigEndian.Uint32(b[20:24])
		duration := binary.BigEndian.Uint64(b[24:32])
		if timescale == 0 {
			return 0
		}
		return time.Duration(duration) * time.Second / time.Duration(timescale)
	default:
		return 0
	}
}

// parseTrak scans a trak atom for its tkhd and returns the track's
// width and height (0, 0 when absent or not a video track).
func parseTrak(f *os.File, size int64) (w, h int) {
	end, _ := f.Seek(0, io.SeekCurrent)
	end += size
	for {
		pos, _ := f.Seek(0, io.SeekCurrent)
		if pos >= end {
			break
		}
		typ, atomSize, hdr, err := readAtomHeader(f)
		if err != nil || atomSize < int64(hdr) || pos+atomSize > end {
			break
		}
		if typ == "tkhd" {
			w, h = parseTKHD(f, atomSize-int64(hdr))
		}
		if _, err := f.Seek(pos+atomSize, io.SeekStart); err != nil {
			break
		}
	}
	return w, h
}

// parseTKHD reads width and height from a tkhd payload. They are
// 16.16 fixed-point values; version 0 stores them at offsets 76/80,
// version 1 at 88/92.
func parseTKHD(f *os.File, payload int64) (w, h int) {
	need := int64(96)
	if payload < need {
		need = payload
	}
	if need < 84 {
		return 0, 0
	}
	b := make([]byte, need)
	if _, err := io.ReadFull(f, b); err != nil {
		return 0, 0
	}
	switch b[0] {
	case 0:
		return int(binary.BigEndian.Uint32(b[76:80]) >> 16), int(binary.BigEndian.Uint32(b[80:84]) >> 16)
	case 1:
		if need < 96 {
			return 0, 0
		}
		return int(binary.BigEndian.Uint32(b[88:92]) >> 16), int(binary.BigEndian.Uint32(b[92:96]) >> 16)
	default:
		return 0, 0
	}
}
