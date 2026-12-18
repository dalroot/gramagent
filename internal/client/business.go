// Telegram Business: the account-owner surface from Settings →
// Telegram Business — opening hours, location, greeting and away
// messages, business intro, chat links, the sponsored-messages
// toggle, folder tags and the custom emoji status. Connected bots
// live in business_bots.go, quick replies in quickreplies.go.
//
// Method reference: https://core.telegram.org/api/business
// Everything except connected bots requires Telegram Premium
// (server-enforced); errors pass through unchanged.
package client

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gotd/td/tg"
)

// WeeklyInterval is one opening-hours interval in minutes of the
// week (Monday 00:00 = 0). EndMinute may exceed 7*24*60 for
// intervals spanning Sunday into Monday.
type WeeklyInterval struct {
	StartMinute int `json:"start_minute"`
	EndMinute   int `json:"end_minute"`
}

// WorkHours is the business opening-hours configuration.
type WorkHours struct {
	TimezoneID string           `json:"timezone_id"`
	OpenNow    bool             `json:"open_now,omitempty"`
	WeeklyOpen []WeeklyInterval `json:"weekly_open,omitempty"`
}

// TimezoneInfo is one timezone offered by help.getTimezonesList.
type TimezoneInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	UTCOffset int    `json:"utc_offset"` // seconds
}

// BusinessLocationInfo is the advertised business location.
type BusinessLocationInfo struct {
	Address string  `json:"address"`
	HasGeo  bool    `json:"has_geo,omitempty"`
	Lat     float64 `json:"lat,omitempty"`
	Long    float64 `json:"long,omitempty"`
}

// Recipients selects which chats an automated message or a
// connected bot applies to. Users are explicit user IDs: included
// chats by default, excluded chats when ExcludeSelected is true.
type Recipients struct {
	ExistingChats   bool    `json:"existing_chats,omitempty"`
	NewChats        bool    `json:"new_chats,omitempty"`
	Contacts        bool    `json:"contacts,omitempty"`
	NonContacts     bool    `json:"non_contacts,omitempty"`
	ExcludeSelected bool    `json:"exclude_selected,omitempty"`
	Users           []int64 `json:"users,omitempty"`
}

// BotRecipients is Recipients plus an explicit exclude list, as used
// by connected-bot configuration.
type BotRecipients struct {
	Recipients
	ExcludeUsers []int64 `json:"exclude_users,omitempty"`
}

// GreetingMessage is the configured greeting automation.
type GreetingMessage struct {
	ShortcutID     int        `json:"shortcut_id"`
	Recipients     Recipients `json:"recipients"`
	NoActivityDays int        `json:"no_activity_days"`
}

// AwayMessage is the configured away automation. Schedule is
// "always", "outside_work_hours" or "custom" (StartDate/EndDate are
// unix timestamps for custom).
type AwayMessage struct {
	ShortcutID  int        `json:"shortcut_id"`
	Schedule    string     `json:"schedule"`
	StartDate   int64      `json:"start_date,omitempty"`
	EndDate     int64      `json:"end_date,omitempty"`
	OfflineOnly bool       `json:"offline_only,omitempty"`
	Recipients  Recipients `json:"recipients"`
}

// BusinessIntroInfo is the custom profile introduction.
type BusinessIntroInfo struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	StickerID   int64  `json:"sticker_id,omitempty"`
}

// ChatLink is one business chat deep link.
type ChatLink struct {
	Link    string `json:"link"`
	Slug    string `json:"slug"`
	Message string `json:"message"`
	Title   string `json:"title,omitempty"`
	Views   int    `json:"views"`
}

// BusinessSettings is the full Telegram Business snapshot.
type BusinessSettings struct {
	Premium          bool                  `json:"premium"`
	WorkHours        *WorkHours            `json:"work_hours,omitempty"`
	Location         *BusinessLocationInfo `json:"location,omitempty"`
	Greeting         *GreetingMessage      `json:"greeting,omitempty"`
	Away             *AwayMessage          `json:"away,omitempty"`
	Intro            *BusinessIntroInfo    `json:"intro,omitempty"`
	SponsoredEnabled bool                  `json:"sponsored_enabled,omitempty"`
}

// Business returns the account's Telegram Business snapshot.
func (c *Client) Business(ctx context.Context) (*BusinessSettings, error) {
	self, err := c.Self(ctx)
	if err != nil {
		return nil, err
	}
	full, err := c.api.UsersGetFullUser(ctx, &tg.InputUserSelf{})
	if err != nil {
		return nil, err
	}
	fu := full.FullUser
	out := &BusinessSettings{Premium: self.Premium, SponsoredEnabled: fu.SponsoredEnabled}
	if v, ok := fu.GetBusinessWorkHours(); ok {
		wh := parseWorkHours(v)
		out.WorkHours = &wh
	}
	if v, ok := fu.GetBusinessLocation(); ok {
		loc := parseBusinessLocation(v)
		out.Location = &loc
	}
	if v, ok := fu.GetBusinessGreetingMessage(); ok {
		g := GreetingMessage{
			ShortcutID:     v.ShortcutID,
			Recipients:     parseRecipients(v.Recipients),
			NoActivityDays: v.NoActivityDays,
		}
		out.Greeting = &g
	}
	if v, ok := fu.GetBusinessAwayMessage(); ok {
		a := parseAwayMessage(v)
		out.Away = &a
	}
	if v, ok := fu.GetBusinessIntro(); ok {
		intro := BusinessIntroInfo{Title: v.Title, Description: v.Description}
		if doc, ok := v.Sticker.(*tg.Document); ok {
			intro.StickerID = doc.ID
		}
		out.Intro = &intro
	}
	return out, nil
}

func parseWorkHours(v tg.BusinessWorkHours) WorkHours {
	out := WorkHours{TimezoneID: v.TimezoneID, OpenNow: v.OpenNow}
	for _, iv := range v.WeeklyOpen {
		out.WeeklyOpen = append(out.WeeklyOpen, WeeklyInterval{StartMinute: iv.StartMinute, EndMinute: iv.EndMinute})
	}
	return out
}

func parseBusinessLocation(v tg.BusinessLocation) BusinessLocationInfo {
	out := BusinessLocationInfo{Address: v.Address}
	if gp, ok := v.GeoPoint.(*tg.GeoPoint); ok {
		out.HasGeo = true
		out.Lat = gp.Lat
		out.Long = gp.Long
	}
	return out
}

func parseRecipients(v tg.BusinessRecipients) Recipients {
	return Recipients{
		ExistingChats:   v.ExistingChats,
		NewChats:        v.NewChats,
		Contacts:        v.Contacts,
		NonContacts:     v.NonContacts,
		ExcludeSelected: v.ExcludeSelected,
		Users:           v.Users,
	}
}

func parseBotRecipients(v tg.BusinessBotRecipients) BotRecipients {
	return BotRecipients{
		Recipients: Recipients{
			ExistingChats:   v.ExistingChats,
			NewChats:        v.NewChats,
			Contacts:        v.Contacts,
			NonContacts:     v.NonContacts,
			ExcludeSelected: v.ExcludeSelected,
			Users:           v.Users,
		},
		ExcludeUsers: v.ExcludeUsers,
	}
}

func parseAwayMessage(v tg.BusinessAwayMessage) AwayMessage {
	out := AwayMessage{
		ShortcutID:  v.ShortcutID,
		OfflineOnly: v.OfflineOnly,
		Recipients:  parseRecipients(v.Recipients),
	}
	switch s := v.Schedule.(type) {
	case *tg.BusinessAwayMessageScheduleAlways:
		out.Schedule = "always"
	case *tg.BusinessAwayMessageScheduleOutsideWorkHours:
		out.Schedule = "outside_work_hours"
	case *tg.BusinessAwayMessageScheduleCustom:
		out.Schedule = "custom"
		out.StartDate = int64(s.StartDate)
		out.EndDate = int64(s.EndDate)
	default:
		out.Schedule = fmt.Sprintf("%T", v.Schedule)
	}
	return out
}

// Timezones lists the timezones accepted by SetWorkHours.
func (c *Client) Timezones(ctx context.Context) ([]TimezoneInfo, error) {
	res, err := c.api.HelpGetTimezonesList(ctx, 0)
	if err != nil {
		return nil, err
	}
	list, ok := res.(*tg.HelpTimezonesList)
	if !ok {
		return nil, fmt.Errorf("unexpected timezones type %T", res)
	}
	out := make([]TimezoneInfo, 0, len(list.Timezones))
	for _, tz := range list.Timezones {
		out = append(out, TimezoneInfo{ID: tz.ID, Name: tz.Name, UTCOffset: tz.UtcOffset})
	}
	return out, nil
}

const (
	minutesPerDay  = 24 * 60
	minutesPerWeek = 7 * minutesPerDay
	maxWorkHours   = 28 // official weekly_open limit
)

// NormalizeWorkHours validates and merges opening-hours intervals
// following the official client algorithm
// (core.telegram.org/api/business#opening-hours): drop invalid
// intervals, cap lengths at one week, merge intersecting/adjacent
// intervals modulo the week, splitting the special Sunday→Monday
// case that cannot fit in one interval.
func NormalizeWorkHours(intervals []WeeklyInterval) ([]WeeklyInterval, error) {
	type seg struct{ start, end int }
	var segs []seg
	for _, iv := range intervals {
		if iv.StartMinute < 0 || iv.StartMinute > minutesPerWeek ||
			iv.EndMinute < 1 || iv.EndMinute > 8*minutesPerDay ||
			iv.EndMinute-iv.StartMinute < 1 {
			continue // invalid intervals are dropped, per the docs
		}
		end := iv.EndMinute
		if end-iv.StartMinute > minutesPerWeek {
			end = iv.StartMinute + minutesPerWeek
		}
		if end <= minutesPerWeek {
			segs = append(segs, seg{iv.StartMinute, end})
		} else {
			segs = append(segs, seg{iv.StartMinute, minutesPerWeek}, seg{0, end - minutesPerWeek})
		}
	}
	if len(segs) == 0 {
		return nil, fmt.Errorf("no valid opening-hours intervals")
	}
	sort.Slice(segs, func(i, j int) bool {
		if segs[i].start != segs[j].start {
			return segs[i].start < segs[j].start
		}
		return segs[i].end < segs[j].end
	})
	merged := []seg{segs[0]}
	for _, s := range segs[1:] {
		last := &merged[len(merged)-1]
		if s.start <= last.end {
			if s.end > last.end {
				last.end = s.end
			}
		} else {
			merged = append(merged, s)
		}
	}
	out := make([]WeeklyInterval, 0, len(merged))
	// Re-join a Sunday→Monday wrap into one interval when it fits.
	if len(merged) >= 2 && merged[0].start == 0 && merged[len(merged)-1].end == minutesPerWeek {
		first, last := merged[0], merged[len(merged)-1]
		if minutesPerWeek+first.end <= 8*minutesPerDay && last.start > 0 {
			for _, s := range merged[1 : len(merged)-1] {
				out = append(out, WeeklyInterval{s.start, s.end})
			}
			out = append(out, WeeklyInterval{last.start, minutesPerWeek + first.end})
			sort.Slice(out, func(i, j int) bool { return out[i].StartMinute < out[j].StartMinute })
			if len(out) > maxWorkHours {
				return nil, fmt.Errorf("too many opening-hours intervals: %d (max %d)", len(out), maxWorkHours)
			}
			return out, nil
		}
	}
	for _, s := range merged {
		out = append(out, WeeklyInterval{s.start, s.end})
	}
	if len(out) > maxWorkHours {
		return nil, fmt.Errorf("too many opening-hours intervals: %d (max %d)", len(out), maxWorkHours)
	}
	return out, nil
}

var weekDays = map[string]int{
	"mon": 0, "monday": 0,
	"tue": 1, "tuesday": 1,
	"wed": 2, "wednesday": 2,
	"thu": 3, "thursday": 3,
	"fri": 4, "friday": 4,
	"sat": 5, "saturday": 5,
	"sun": 6, "sunday": 6,
}

// ParseWorkHoursSpec parses a compact opening-hours spec such as
// "mon 09:00-18:00, tue 09:00-18:00, fri 22:00-sat 02:00" into
// weekly intervals. Each item is "DAY HH:MM-HH:MM" (same day) or
// "DAY HH:MM-DAY HH:MM". An end earlier than the start in the
// same-day form rolls into the next day.
func ParseWorkHoursSpec(spec string) ([]WeeklyInterval, error) {
	var out []WeeklyInterval
	for _, item := range strings.Split(spec, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.Split(item, "-")
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid interval %q (want \"mon 09:00-18:00\")", item)
		}
		start, err := parseDayTime(strings.TrimSpace(parts[0]), -1)
		if err != nil {
			return nil, err
		}
		end, err := parseDayTime(strings.TrimSpace(parts[1]), start/minutesPerDay)
		if err != nil {
			return nil, err
		}
		if end <= start {
			end += minutesPerDay
		}
		out = append(out, WeeklyInterval{StartMinute: start, EndMinute: end})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty opening-hours spec")
	}
	return out, nil
}

// parseDayTime parses "mon 09:30" or, when defaultDay >= 0, a bare
// "09:30" on that day.
func parseDayTime(s string, defaultDay int) (int, error) {
	fields := strings.Fields(s)
	var day int
	var clock string
	switch len(fields) {
	case 1:
		if defaultDay < 0 {
			return 0, fmt.Errorf("missing day in %q", s)
		}
		day, clock = defaultDay, fields[0]
	case 2:
		d, ok := weekDays[strings.ToLower(fields[0])]
		if !ok {
			return 0, fmt.Errorf("unknown day %q", fields[0])
		}
		day, clock = d, fields[1]
	default:
		return 0, fmt.Errorf("invalid day/time %q", s)
	}
	hm := strings.Split(clock, ":")
	if len(hm) != 2 {
		return 0, fmt.Errorf("invalid time %q (want HH:MM)", clock)
	}
	h, errH := strconv.Atoi(hm[0])
	m, errM := strconv.Atoi(hm[1])
	if errH != nil || errM != nil || h < 0 || h > 24 || m < 0 || m > 59 || (h == 24 && m != 0) {
		return 0, fmt.Errorf("invalid time %q (want HH:MM)", clock)
	}
	return day*minutesPerDay + h*60 + m, nil
}

// SetWorkHours sets the opening hours. Intervals are normalized with
// NormalizeWorkHours before uploading.
func (c *Client) SetWorkHours(ctx context.Context, timezoneID string, intervals []WeeklyInterval) (WorkHours, error) {
	if strings.TrimSpace(timezoneID) == "" {
		return WorkHours{}, fmt.Errorf("timezone_id is required (see business-timezones)")
	}
	norm, err := NormalizeWorkHours(intervals)
	if err != nil {
		return WorkHours{}, err
	}
	wh := tg.BusinessWorkHours{TimezoneID: timezoneID}
	for _, iv := range norm {
		wh.WeeklyOpen = append(wh.WeeklyOpen, tg.BusinessWeeklyOpen{StartMinute: iv.StartMinute, EndMinute: iv.EndMinute})
	}
	req := &tg.AccountUpdateBusinessWorkHoursRequest{}
	req.SetBusinessWorkHours(wh)
	if _, err := c.api.AccountUpdateBusinessWorkHours(ctx, req); err != nil {
		return WorkHours{}, err
	}
	return WorkHours{TimezoneID: timezoneID, WeeklyOpen: norm}, nil
}

// ClearWorkHours removes all opening-hours information.
func (c *Client) ClearWorkHours(ctx context.Context) (bool, error) {
	return c.api.AccountUpdateBusinessWorkHours(ctx, &tg.AccountUpdateBusinessWorkHoursRequest{})
}

// SetBusinessLocation sets the business address (max 96 chars) and,
// when lat/long are both set, its geo point.
func (c *Client) SetBusinessLocation(ctx context.Context, address string, lat, long *float64) (BusinessLocationInfo, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return BusinessLocationInfo{}, fmt.Errorf("address is required")
	}
	if utf8.RuneCountInString(address) > 96 {
		return BusinessLocationInfo{}, fmt.Errorf("address is too long (max 96 characters)")
	}
	if (lat == nil) != (long == nil) {
		return BusinessLocationInfo{}, fmt.Errorf("lat and long must be set together")
	}
	req := &tg.AccountUpdateBusinessLocationRequest{}
	req.SetAddress(address)
	out := BusinessLocationInfo{Address: address}
	if lat != nil {
		req.SetGeoPoint(&tg.InputGeoPoint{Lat: *lat, Long: *long})
		out.HasGeo = true
		out.Lat = *lat
		out.Long = *long
	}
	if _, err := c.api.AccountUpdateBusinessLocation(ctx, req); err != nil {
		return BusinessLocationInfo{}, err
	}
	return out, nil
}

// ClearBusinessLocation removes the business location.
func (c *Client) ClearBusinessLocation(ctx context.Context) (bool, error) {
	return c.api.AccountUpdateBusinessLocation(ctx, &tg.AccountUpdateBusinessLocationRequest{})
}

// buildRecipients converts Recipients to the MTProto input form,
// resolving user IDs to input users.
func (c *Client) buildRecipients(ctx context.Context, rec Recipients) (tg.InputBusinessRecipients, error) {
	out := tg.InputBusinessRecipients{}
	out.SetExistingChats(rec.ExistingChats)
	out.SetNewChats(rec.NewChats)
	out.SetContacts(rec.Contacts)
	out.SetNonContacts(rec.NonContacts)
	out.SetExcludeSelected(rec.ExcludeSelected)
	if len(rec.Users) > 0 {
		users, err := c.inputUsers(ctx, rec.Users)
		if err != nil {
			return out, err
		}
		out.SetUsers(users)
	}
	return out, nil
}

// buildBotRecipients converts BotRecipients to the MTProto input form.
func (c *Client) buildBotRecipients(ctx context.Context, rec BotRecipients) (tg.InputBusinessBotRecipients, error) {
	out := tg.InputBusinessBotRecipients{}
	out.SetExistingChats(rec.ExistingChats)
	out.SetNewChats(rec.NewChats)
	out.SetContacts(rec.Contacts)
	out.SetNonContacts(rec.NonContacts)
	out.SetExcludeSelected(rec.ExcludeSelected)
	if len(rec.Users) > 0 {
		users, err := c.inputUsers(ctx, rec.Users)
		if err != nil {
			return out, err
		}
		out.SetUsers(users)
	}
	if len(rec.ExcludeUsers) > 0 {
		users, err := c.inputUsers(ctx, rec.ExcludeUsers)
		if err != nil {
			return out, err
		}
		out.SetExcludeUsers(users)
	}
	return out, nil
}

// SetGreeting configures the greeting automation: the quick-reply
// shortcut to send, to whom, and after how many days of inactivity
// it re-triggers.
func (c *Client) SetGreeting(ctx context.Context, shortcutID int, rec Recipients, noActivityDays int) (GreetingMessage, error) {
	if shortcutID <= 0 {
		return GreetingMessage{}, fmt.Errorf("shortcut_id is required")
	}
	if noActivityDays < 0 {
		return GreetingMessage{}, fmt.Errorf("no_activity_days must be >= 0")
	}
	recipients, err := c.buildRecipients(ctx, rec)
	if err != nil {
		return GreetingMessage{}, err
	}
	req := &tg.AccountUpdateBusinessGreetingMessageRequest{}
	req.SetMessage(tg.InputBusinessGreetingMessage{
		ShortcutID:     shortcutID,
		Recipients:     recipients,
		NoActivityDays: noActivityDays,
	})
	if _, err := c.api.AccountUpdateBusinessGreetingMessage(ctx, req); err != nil {
		return GreetingMessage{}, err
	}
	return GreetingMessage{ShortcutID: shortcutID, Recipients: rec, NoActivityDays: noActivityDays}, nil
}

// ClearGreeting disables the greeting automation.
func (c *Client) ClearGreeting(ctx context.Context) (bool, error) {
	return c.api.AccountUpdateBusinessGreetingMessage(ctx, &tg.AccountUpdateBusinessGreetingMessageRequest{})
}

// awaySchedule builds the MTProto schedule for SetAway.
func awaySchedule(schedule string, startDate, endDate int64) (tg.BusinessAwayMessageScheduleClass, error) {
	switch schedule {
	case "always":
		return &tg.BusinessAwayMessageScheduleAlways{}, nil
	case "outside_work_hours":
		return &tg.BusinessAwayMessageScheduleOutsideWorkHours{}, nil
	case "custom":
		if startDate <= 0 || endDate <= startDate {
			return nil, fmt.Errorf("custom schedule needs start_date < end_date (unix timestamps)")
		}
		return &tg.BusinessAwayMessageScheduleCustom{StartDate: int(startDate), EndDate: int(endDate)}, nil
	default:
		return nil, fmt.Errorf("unknown away schedule %q (always, outside_work_hours or custom)", schedule)
	}
}

// SetAway configures the away automation.
func (c *Client) SetAway(ctx context.Context, shortcutID int, schedule string, startDate, endDate int64, offlineOnly bool, rec Recipients) (AwayMessage, error) {
	if shortcutID <= 0 {
		return AwayMessage{}, fmt.Errorf("shortcut_id is required")
	}
	sched, err := awaySchedule(schedule, startDate, endDate)
	if err != nil {
		return AwayMessage{}, err
	}
	recipients, err := c.buildRecipients(ctx, rec)
	if err != nil {
		return AwayMessage{}, err
	}
	msg := tg.InputBusinessAwayMessage{
		ShortcutID: shortcutID,
		Schedule:   sched,
		Recipients: recipients,
	}
	msg.SetOfflineOnly(offlineOnly)
	req := &tg.AccountUpdateBusinessAwayMessageRequest{}
	req.SetMessage(msg)
	if _, err := c.api.AccountUpdateBusinessAwayMessage(ctx, req); err != nil {
		return AwayMessage{}, err
	}
	return AwayMessage{
		ShortcutID:  shortcutID,
		Schedule:    schedule,
		StartDate:   startDate,
		EndDate:     endDate,
		OfflineOnly: offlineOnly,
		Recipients:  rec,
	}, nil
}

// ClearAway disables the away automation.
func (c *Client) ClearAway(ctx context.Context) (bool, error) {
	return c.api.AccountUpdateBusinessAwayMessage(ctx, &tg.AccountUpdateBusinessAwayMessageRequest{})
}

// SetIntro sets the business introduction. stickerID/stickerHash
// identify an optional sticker document (both zero = no sticker).
func (c *Client) SetIntro(ctx context.Context, title, description string, stickerID, stickerHash int64) (BusinessIntroInfo, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return BusinessIntroInfo{}, fmt.Errorf("intro title is required")
	}
	intro := tg.InputBusinessIntro{Title: title, Description: description}
	if stickerID != 0 {
		intro.SetSticker(&tg.InputDocument{ID: stickerID, AccessHash: stickerHash})
	}
	req := &tg.AccountUpdateBusinessIntroRequest{}
	req.SetIntro(intro)
	if _, err := c.api.AccountUpdateBusinessIntro(ctx, req); err != nil {
		return BusinessIntroInfo{}, err
	}
	return BusinessIntroInfo{Title: title, Description: description, StickerID: stickerID}, nil
}

// ClearIntro removes the custom business introduction.
func (c *Client) ClearIntro(ctx context.Context) (bool, error) {
	return c.api.AccountUpdateBusinessIntro(ctx, &tg.AccountUpdateBusinessIntroRequest{})
}

// slugFromLink extracts the slug from a business chat link (or
// returns the input unchanged when it already is a slug).
func slugFromLink(link string) string {
	link = strings.TrimSpace(link)
	link = strings.TrimSuffix(link, "/")
	if i := strings.LastIndex(link, "/"); i >= 0 {
		return link[i+1:]
	}
	return link
}

func parseChatLink(v tg.BusinessChatLink) ChatLink {
	return ChatLink{
		Link:    v.Link,
		Slug:    slugFromLink(v.Link),
		Message: v.Message,
		Title:   v.Title,
		Views:   v.Views,
	}
}

// ChatLinks lists the account's business chat links.
func (c *Client) ChatLinks(ctx context.Context) ([]ChatLink, error) {
	res, err := c.api.AccountGetBusinessChatLinks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ChatLink, 0, len(res.Links))
	for _, l := range res.Links {
		out = append(out, parseChatLink(l))
	}
	return out, nil
}

// CreateChatLink creates a business chat link pre-filling message.
func (c *Client) CreateChatLink(ctx context.Context, message, title string) (ChatLink, error) {
	if strings.TrimSpace(message) == "" {
		return ChatLink{}, fmt.Errorf("message is required")
	}
	link := tg.InputBusinessChatLink{Message: message}
	if title != "" {
		link.SetTitle(title)
	}
	res, err := c.api.AccountCreateBusinessChatLink(ctx, link)
	if err != nil {
		return ChatLink{}, err
	}
	return parseChatLink(*res), nil
}

// EditChatLink replaces a business chat link's message/title.
func (c *Client) EditChatLink(ctx context.Context, slug, message, title string) (ChatLink, error) {
	slug = slugFromLink(slug)
	if slug == "" {
		return ChatLink{}, fmt.Errorf("slug is required")
	}
	if strings.TrimSpace(message) == "" {
		return ChatLink{}, fmt.Errorf("message is required")
	}
	link := tg.InputBusinessChatLink{Message: message}
	if title != "" {
		link.SetTitle(title)
	}
	res, err := c.api.AccountEditBusinessChatLink(ctx, &tg.AccountEditBusinessChatLinkRequest{Slug: slug, Link: link})
	if err != nil {
		return ChatLink{}, err
	}
	return parseChatLink(*res), nil
}

// DeleteChatLink deletes a business chat link.
func (c *Client) DeleteChatLink(ctx context.Context, slug string) (bool, error) {
	slug = slugFromLink(slug)
	if slug == "" {
		return false, fmt.Errorf("slug is required")
	}
	return c.api.AccountDeleteBusinessChatLink(ctx, slug)
}

// ResolvedChatLink is the result of opening a business chat link.
type ResolvedChatLink struct {
	PeerID  int64  `json:"peer_id"`
	Message string `json:"message,omitempty"`
}

// ResolveChatLink opens a business chat link (increments its view
// counter) and returns the peer and pre-filled message.
func (c *Client) ResolveChatLink(ctx context.Context, slug string) (ResolvedChatLink, error) {
	slug = slugFromLink(slug)
	if slug == "" {
		return ResolvedChatLink{}, fmt.Errorf("slug is required")
	}
	res, err := c.api.AccountResolveBusinessChatLink(ctx, slug)
	if err != nil {
		return ResolvedChatLink{}, err
	}
	return ResolvedChatLink{PeerID: peerID(res.Peer), Message: res.Message}, nil
}

// SetSponsoredMessages toggles sponsored messages (the Business
// "re-enable ads" switch).
func (c *Client) SetSponsoredMessages(ctx context.Context, enabled bool) (bool, error) {
	return c.api.AccountToggleSponsoredMessages(ctx, enabled)
}

// SetFolderTags enables or disables folder tags.
func (c *Client) SetFolderTags(ctx context.Context, enabled bool) (bool, error) {
	return c.api.MessagesToggleDialogFilterTags(ctx, enabled)
}

// SetEmojiStatus sets the custom emoji status by document ID;
// documentID 0 clears it.
func (c *Client) SetEmojiStatus(ctx context.Context, documentID int64) (bool, error) {
	var status tg.EmojiStatusClass = &tg.EmojiStatusEmpty{}
	if documentID != 0 {
		status = &tg.EmojiStatus{DocumentID: documentID}
	}
	return c.api.AccountUpdateEmojiStatus(ctx, status)
}
