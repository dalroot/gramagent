package client

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// atom builds a minimal MP4 atom: 32-bit big-endian size, 4-byte type,
// payload.
func atom(typ string, payload []byte) []byte {
	out := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(out[0:4], uint32(len(out)))
	copy(out[4:8], typ)
	copy(out[8:], payload)
	return out
}

// mvhdV0 builds a version-0 movie header with the given timescale
// and duration (in timescale ticks).
func mvhdV0(timescale, duration uint32) []byte {
	p := make([]byte, 20)
	// version (0) + flags (0), creation (0), modification (0).
	binary.BigEndian.PutUint32(p[12:16], timescale)
	binary.BigEndian.PutUint32(p[16:20], duration)
	return atom("mvhd", p)
}

// mvhdV1 builds a version-1 movie header with the given timescale
// and duration (in timescale ticks).
func mvhdV1(timescale uint32, duration uint64) []byte {
	p := make([]byte, 32)
	p[0] = 1 // version
	binary.BigEndian.PutUint32(p[20:24], timescale)
	binary.BigEndian.PutUint64(p[24:32], duration)
	return atom("mvhd", p)
}

// tkhdV0 builds a version-0 track header with the given width and
// height (stored as 16.16 fixed-point at offsets 76/80).
func tkhdV0(w, h int) []byte {
	p := make([]byte, 84)
	binary.BigEndian.PutUint32(p[76:80], uint32(w<<16))
	binary.BigEndian.PutUint32(p[80:84], uint32(h<<16))
	return atom("tkhd", p)
}

func writeTempMP4(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.mp4")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write temp mp4: %v", err)
	}
	return path
}

func TestProbeMP4V0(t *testing.T) {
	// moov after a fake mdat, to prove the parser seeks past media.
	moov := atom("moov", concat(mvhdV0(1000, 171750), atom("trak", tkhdV0(720, 1280))))
	data := concat(atom("ftyp", make([]byte, 16)), atom("mdat", make([]byte, 64)), moov)
	dur, w, h := probeMP4(writeTempMP4(t, data))
	if dur != 171750*time.Millisecond {
		t.Errorf("duration = %v, want 171.75s", dur)
	}
	if w != 720 || h != 1280 {
		t.Errorf("resolution = %dx%d, want 720x1280", w, h)
	}
}

func TestProbeMP4V1(t *testing.T) {
	moov := atom("moov", concat(mvhdV1(1000, 45000), atom("trak", tkhdV0(1920, 1080))))
	dur, w, h := probeMP4(writeTempMP4(t, moov))
	if dur != 45*time.Second {
		t.Errorf("duration = %v, want 45s", dur)
	}
	if w != 1920 || h != 1080 {
		t.Errorf("resolution = %dx%d, want 1920x1080", w, h)
	}
}

func TestProbeMP4NotMP4(t *testing.T) {
	dur, w, h := probeMP4(writeTempMP4(t, []byte("this is not an mp4 file at all")))
	if dur != 0 || w != 0 || h != 0 {
		t.Errorf("non-mp4 = %v %dx%d, want zeros", dur, w, h)
	}
}

func TestProbeMP4NoMoov(t *testing.T) {
	data := concat(atom("ftyp", make([]byte, 16)), atom("mdat", make([]byte, 64)))
	dur, w, h := probeMP4(writeTempMP4(t, data))
	if dur != 0 || w != 0 || h != 0 {
		t.Errorf("no-moov = %v %dx%d, want zeros", dur, w, h)
	}
}

func TestMimeForVideo(t *testing.T) {
	cases := map[string]string{
		"clip.mp4":  "video/mp4",
		"clip.MP4":  "video/mp4",
		"clip.mov":  "video/quicktime",
		"clip.webm": "video/webm",
		"clip.mkv":  "video/x-matroska",
		"clip.avi":  "video/x-msvideo",
		"clip.xyz":  "video/mp4",
		"clip":      "video/mp4",
	}
	for in, want := range cases {
		if got := mimeForVideo(in); got != want {
			t.Errorf("mimeForVideo(%q) = %q, want %q", in, got, want)
		}
	}
}

func concat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
