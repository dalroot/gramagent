package client

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestReadTarget(t *testing.T) {
	// Plain incoming message.
	peer, id, out, ok := ReadTarget(&tg.Message{
		ID:     42,
		PeerID: &tg.PeerUser{UserID: 7},
		Out:    false,
	})
	if !ok || id != 42 || out {
		t.Fatalf("incoming message: ok=%v id=%d out=%v", ok, id, out)
	}
	if _, ok := peer.(*tg.PeerUser); !ok {
		t.Fatalf("incoming message: peer is %T, want *tg.PeerUser", peer)
	}

	// Own outgoing message is still a target (the caller skips it).
	_, _, out, ok = ReadTarget(&tg.Message{ID: 43, Out: true})
	if !ok || !out {
		t.Fatalf("outgoing message: ok=%v out=%v", ok, out)
	}

	// Service messages (e.g. join/leave) are readable too.
	_, id, out, ok = ReadTarget(&tg.MessageService{ID: 44, Out: false})
	if !ok || id != 44 || out {
		t.Fatalf("service message: ok=%v id=%d out=%v", ok, id, out)
	}

	// Empty/unknown message types are not targets.
	if _, _, _, ok := ReadTarget(&tg.MessageEmpty{ID: 45}); ok {
		t.Fatalf("empty message must not be a read target")
	}
	if _, _, _, ok := ReadTarget(nil); ok {
		t.Fatalf("nil message must not be a read target")
	}
}

func TestInputPeerForMessage(t *testing.T) {
	ents := tg.Entities{
		Users: map[int64]*tg.User{
			7: {ID: 7, AccessHash: 111},
		},
		Channels: map[int64]*tg.Channel{
			9: {ID: 9, AccessHash: 222},
		},
	}

	// User with a known access hash.
	p, ok := InputPeerForMessage(&tg.PeerUser{UserID: 7}, ents)
	if !ok {
		t.Fatalf("known user must resolve")
	}
	u, ok := p.(*tg.InputPeerUser)
	if !ok || u.UserID != 7 || u.AccessHash != 111 {
		t.Fatalf("user peer = %#v", p)
	}

	// Unknown user (not in the update's entities) cannot be resolved.
	if _, ok := InputPeerForMessage(&tg.PeerUser{UserID: 8}, ents); ok {
		t.Fatalf("unknown user must not resolve")
	}

	// Group chats need no access hash.
	p, ok = InputPeerForMessage(&tg.PeerChat{ChatID: 5}, ents)
	if !ok {
		t.Fatalf("chat must resolve")
	}
	if ch, ok := p.(*tg.InputPeerChat); !ok || ch.ChatID != 5 {
		t.Fatalf("chat peer = %#v", p)
	}

	// Channel with a known access hash.
	p, ok = InputPeerForMessage(&tg.PeerChannel{ChannelID: 9}, ents)
	if !ok {
		t.Fatalf("known channel must resolve")
	}
	ch, ok := p.(*tg.InputPeerChannel)
	if !ok || ch.ChannelID != 9 || ch.AccessHash != 222 {
		t.Fatalf("channel peer = %#v", p)
	}

	// Unknown channel cannot be resolved.
	if _, ok := InputPeerForMessage(&tg.PeerChannel{ChannelID: 10}, ents); ok {
		t.Fatalf("unknown channel must not resolve")
	}

	// Unknown peer kinds cannot be resolved.
	if _, ok := InputPeerForMessage(nil, ents); ok {
		t.Fatalf("nil peer must not resolve")
	}
}
