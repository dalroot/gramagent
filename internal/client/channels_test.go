package client

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestChannelRoleFromEntity(t *testing.T) {
	if got := channelRoleFromEntity(&tg.Channel{Creator: true}); got != RoleCreator {
		t.Fatalf("creator: got %q", got)
	}
	if got := channelRoleFromEntity(&tg.Channel{Left: true}); got != RoleLeft {
		t.Fatalf("left: got %q", got)
	}
	adminCh := &tg.Channel{}
	adminCh.SetAdminRights(tg.ChatAdminRights{})
	if got := channelRoleFromEntity(adminCh); got != RoleAdmin {
		t.Fatalf("admin: got %q", got)
	}
	if got := channelRoleFromEntity(&tg.Channel{}); got != RoleMember {
		t.Fatalf("member: got %q", got)
	}
	if got := channelRoleFromEntity(nil); got != RoleUnknown {
		t.Fatalf("nil: got %q", got)
	}
}

func TestDecideLeave(t *testing.T) {
	base := LeaveChannelsOptions{}
	cases := []struct {
		name string
		info ChannelInfo
		opts LeaveChannelsOptions
		want bool
	}{
		{"owned kept", ChannelInfo{Kind: "channel", Role: RoleCreator, Public: true}, base, false},
		{"member public left", ChannelInfo{Kind: "channel", Role: RoleMember, Public: true}, base, true},
		{"member private kept", ChannelInfo{Kind: "channel", Role: RoleMember, Public: false}, base, false},
		{"member private included", ChannelInfo{Kind: "channel", Role: RoleMember, Public: false}, LeaveChannelsOptions{IncludePrivate: true}, true},
		{"admin kept", ChannelInfo{Kind: "supergroup", Role: RoleAdmin, Public: true}, base, false},
		{"admin included", ChannelInfo{Kind: "supergroup", Role: RoleAdmin, Public: true}, LeaveChannelsOptions{IncludeAdmin: true}, true},
		{"group kept", ChannelInfo{Kind: "group", Role: RoleMember, Public: false}, LeaveChannelsOptions{IncludePrivate: true}, false},
		{"group included", ChannelInfo{Kind: "group", Role: RoleMember, Public: false}, LeaveChannelsOptions{IncludePrivate: true, IncludeGroups: true}, true},
		{"already left", ChannelInfo{Kind: "channel", Role: RoleLeft, Public: true}, base, false},
		{"unknown kept", ChannelInfo{Kind: "channel", Role: RoleUnknown, Public: true}, base, false},
	}
	for _, tc := range cases {
		got, reason := decideLeave(tc.info, tc.opts)
		if got != tc.want {
			t.Fatalf("%s: decideLeave=%v (%q), want %v", tc.name, got, reason, tc.want)
		}
		if !got && reason == "" {
			t.Fatalf("%s: skipped without reason", tc.name)
		}
	}
}
