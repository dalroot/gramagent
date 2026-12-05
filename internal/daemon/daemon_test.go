package daemon

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestPeerID(t *testing.T) {
	if got := peerID(&tg.PeerUser{UserID: 7}); got != 7 {
		t.Errorf("user peer: got %d", got)
	}
	if got := peerID(&tg.PeerChat{ChatID: 8}); got != 8 {
		t.Errorf("chat peer: got %d", got)
	}
	if got := peerID(&tg.PeerChannel{ChannelID: 9}); got != 9 {
		t.Errorf("channel peer: got %d", got)
	}
	if got := peerID(nil); got != 0 {
		t.Errorf("nil peer: got %d", got)
	}
}
