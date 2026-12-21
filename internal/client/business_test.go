package client

import (
	"reflect"
	"testing"

	"github.com/gotd/td/tg"
)

func TestNormalizeWorkHoursDocExamples(t *testing.T) {
	const day = 24 * 60
	cases := []struct {
		name string
		in   []WeeklyInterval
		want []WeeklyInterval
	}{
		{
			name: "adjacent merge",
			in:   []WeeklyInterval{{0, 1}, {1, 10}},
			want: []WeeklyInterval{{0, 10}},
		},
		{
			name: "overlap merge",
			in:   []WeeklyInterval{{0, 5}, {1, 10}},
			want: []WeeklyInterval{{0, 10}},
		},
		{
			name: "contained merge",
			in:   []WeeklyInterval{{0, 60}, {1, 10}},
			want: []WeeklyInterval{{0, 60}},
		},
		{
			name: "sunday to monday rejoins",
			in:   []WeeklyInterval{{6*day + 16*60, 7*day + 60}, {60, 3 * 60}},
			want: []WeeklyInterval{{6*day + 16*60, 7*day + 3*60}},
		},
		{
			name: "sunday to thursday splits",
			in:   []WeeklyInterval{{6*day + 16*60, 7*day + 60}, {30, 3*day + 3*60}},
			want: []WeeklyInterval{{0, 3*day + 3*60}, {6*day + 16*60, 7 * day}},
		},
		{
			name: "invalid dropped",
			in:   []WeeklyInterval{{100, 100}, {-5, 10}, {0, 8*day + 1}, {60, 120}},
			want: []WeeklyInterval{{60, 120}},
		},
		{
			name: "sorted output",
			in:   []WeeklyInterval{{day + 60, day + 120}, {60, 120}},
			want: []WeeklyInterval{{60, 120}, {day + 60, day + 120}},
		},
		{
			name: "always open",
			in:   []WeeklyInterval{{0, 7 * day}},
			want: []WeeklyInterval{{0, 7 * day}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeWorkHours(tc.in)
			if err != nil {
				t.Fatalf("NormalizeWorkHours: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNormalizeWorkHoursErrors(t *testing.T) {
	if _, err := NormalizeWorkHours(nil); err == nil {
		t.Fatal("empty intervals must error")
	}
	if _, err := NormalizeWorkHours([]WeeklyInterval{{5, 5}}); err == nil {
		t.Fatal("all-invalid intervals must error")
	}
	var many []WeeklyInterval
	for i := 0; i < 29; i++ {
		many = append(many, WeeklyInterval{i * 300, i*300 + 60})
	}
	if _, err := NormalizeWorkHours(many); err == nil {
		t.Fatal("more than 28 intervals must error")
	}
}

func TestParseWorkHoursSpec(t *testing.T) {
	got, err := ParseWorkHoursSpec("mon 09:00-18:00, fri 22:00-sat 02:00, sun 10:00-02:00")
	if err != nil {
		t.Fatalf("ParseWorkHoursSpec: %v", err)
	}
	want := []WeeklyInterval{
		{9 * 60, 18 * 60},
		{4*1440 + 22*60, 5*1440 + 2*60},
		{6*1440 + 10*60, 7*1440 + 2*60}, // same-day end rolls to Monday
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, bad := range []string{"", "mon 25:00-26:00", "xyz 09:00-10:00", "mon 09:00", "09:00-10:00"} {
		if _, err := ParseWorkHoursSpec(bad); err == nil {
			t.Fatalf("spec %q must error", bad)
		}
	}
}

func TestParseBotRights(t *testing.T) {
	r, err := ParseBotRights("reply, read_messages,transfer_stars")
	if err != nil {
		t.Fatalf("ParseBotRights: %v", err)
	}
	if !r.Reply || !r.ReadMessages || !r.TransferStars || r.EditName {
		t.Fatalf("wrong rights: %+v", r)
	}
	if got := r.RightsList(); !reflect.DeepEqual(got, []string{"reply", "read_messages", "transfer_stars"}) {
		t.Fatalf("RightsList = %v", got)
	}
	all, err := ParseBotRights("all")
	if err != nil {
		t.Fatalf("ParseBotRights(all): %v", err)
	}
	if len(all.RightsList()) != 14 {
		t.Fatalf("all must grant 14 rights, got %v", all.RightsList())
	}
	none, err := ParseBotRights("")
	if err != nil || len(none.RightsList()) != 0 {
		t.Fatalf("empty rights: %+v, %v", none, err)
	}
	if _, err := ParseBotRights("fly"); err == nil {
		t.Fatal("unknown right must error")
	}
	// Round trip through the TG form.
	if back := parseBotRights(r.toTG()); back != r {
		t.Fatalf("TG round trip changed rights: %+v -> %+v", r, back)
	}
}

func TestSlugFromLink(t *testing.T) {
	cases := map[string]string{
		"abc123":                 "abc123",
		"https://t.me/m/abc123":  "abc123",
		"https://t.me/m/abc123/": "abc123",
		"  https://t.me/m/xyz  ": "xyz",
		"":                       "",
	}
	for in, want := range cases {
		if got := slugFromLink(in); got != want {
			t.Fatalf("slugFromLink(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAwaySchedule(t *testing.T) {
	if _, err := awaySchedule("always", 0, 0); err != nil {
		t.Fatalf("always: %v", err)
	}
	if _, err := awaySchedule("outside_work_hours", 0, 0); err != nil {
		t.Fatalf("outside_work_hours: %v", err)
	}
	s, err := awaySchedule("custom", 100, 200)
	if err != nil {
		t.Fatalf("custom: %v", err)
	}
	custom, ok := s.(*tg.BusinessAwayMessageScheduleCustom)
	if !ok || custom.StartDate != 100 || custom.EndDate != 200 {
		t.Fatalf("custom schedule = %#v", s)
	}
	if _, err := awaySchedule("custom", 200, 100); err == nil {
		t.Fatal("custom with end <= start must error")
	}
	if _, err := awaySchedule("sometimes", 0, 0); err == nil {
		t.Fatal("unknown schedule must error")
	}
}

func TestParseAwayMessage(t *testing.T) {
	in := tg.BusinessAwayMessage{
		ShortcutID: 7,
		Schedule:   &tg.BusinessAwayMessageScheduleCustom{StartDate: 10, EndDate: 20},
		Recipients: tg.BusinessRecipients{Contacts: true, Users: []int64{42}},
	}
	in.SetOfflineOnly(true)
	got := parseAwayMessage(in)
	if got.ShortcutID != 7 || got.Schedule != "custom" || got.StartDate != 10 || got.EndDate != 20 ||
		!got.OfflineOnly || !got.Recipients.Contacts || len(got.Recipients.Users) != 1 {
		t.Fatalf("parseAwayMessage = %+v", got)
	}
}

func TestExtractQuickReplyMessage(t *testing.T) {
	msg := &tg.Message{ID: 55}
	msg.SetQuickReplyShortcutID(3)
	upd := &tg.Updates{Updates: []tg.UpdateClass{
		&tg.UpdateNewQuickReply{QuickReply: tg.QuickReply{ShortcutID: 3, Shortcut: "hi"}},
		&tg.UpdateQuickReplyMessage{Message: msg},
	}}
	msgID, shortcutID := extractQuickReplyMessage(upd)
	if msgID != 55 || shortcutID != 3 {
		t.Fatalf("got (%d, %d), want (55, 3)", msgID, shortcutID)
	}
	if id, sid := extractQuickReplyMessage(&tg.Updates{}); id != 0 || sid != 0 {
		t.Fatalf("empty updates = (%d, %d)", id, sid)
	}
}

func TestParseWorkHoursAndLocation(t *testing.T) {
	wh := parseWorkHours(tg.BusinessWorkHours{
		TimezoneID: "Asia/Tehran",
		WeeklyOpen: []tg.BusinessWeeklyOpen{{StartMinute: 60, EndMinute: 120}},
	})
	if wh.TimezoneID != "Asia/Tehran" || len(wh.WeeklyOpen) != 1 || wh.WeeklyOpen[0].EndMinute != 120 {
		t.Fatalf("parseWorkHours = %+v", wh)
	}
	loc := parseBusinessLocation(tg.BusinessLocation{
		Address:  "Tehran",
		GeoPoint: &tg.GeoPoint{Lat: 35.7, Long: 51.4},
	})
	if !loc.HasGeo || loc.Lat != 35.7 || loc.Long != 51.4 {
		t.Fatalf("parseBusinessLocation = %+v", loc)
	}
}
