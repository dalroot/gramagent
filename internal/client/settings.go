// Account settings: read and write the logged-in account's full
// configuration, like a complete Telegram client — profile, privacy
// rules, notification settings, sessions, blocked users, two-factor
// status and the profile photo.
//
// Two-factor password change (SRP) is intentionally NOT here: it needs
// an interactive password flow and is a separate follow-up.
package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"
)

// ProfileSettings is the account's public profile.
type ProfileSettings struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
	Phone     string `json:"phone,omitempty"`
	About     string `json:"about,omitempty"`
}

// PrivacyRule is one privacy key's rule set. Rule is everybody,
// contacts, nobody or custom (a per-user list without a base rule).
// Allow/Deny are user IDs the rule explicitly allows or denies.
type PrivacyRule struct {
	Rule  string   `json:"rule"`
	Allow []int64  `json:"allow,omitempty"`
	Deny  []int64  `json:"deny,omitempty"`
	Extra []string `json:"extra,omitempty"` // rule kinds we don't model
}

// NotifySettings is one notification source's settings. Nil pointers
// mean "use the Telegram default".
type NotifySettings struct {
	ShowPreviews *bool `json:"show_previews,omitempty"`
	Silent       *bool `json:"silent,omitempty"`
	MuteUntil    int64 `json:"mute_until,omitempty"` // unix time, 0 = not muted
}

// SessionInfo is one logged-in session.
type SessionInfo struct {
	Hash          int64  `json:"hash"`
	DeviceModel   string `json:"device_model,omitempty"`
	Platform      string `json:"platform,omitempty"`
	SystemVersion string `json:"system_version,omitempty"`
	AppName       string `json:"app_name,omitempty"`
	AppVersion    string `json:"app_version,omitempty"`
	Country       string `json:"country,omitempty"`
	Region        string `json:"region,omitempty"`
	IP            string `json:"ip,omitempty"`
	Current       bool   `json:"current,omitempty"`
	OfficialApp   bool   `json:"official_app,omitempty"`
	DateActive    int64  `json:"date_active,omitempty"`
	DateCreated   int64  `json:"date_created,omitempty"`
}

// BlockedUser is one blocked peer.
type BlockedUser struct {
	ID       int64  `json:"id"`
	Name     string `json:"name,omitempty"`
	Username string `json:"username,omitempty"`
}

// TwoFactorStatus is the two-step verification state (read-only here).
type TwoFactorStatus struct {
	HasPassword     bool   `json:"has_password"`
	HasRecovery     bool   `json:"has_recovery"`
	HasSecureValues bool   `json:"has_secure_values"`
	Hint            string `json:"hint,omitempty"`
}

// AccountSettings is the full account snapshot returned by Settings.
type AccountSettings struct {
	Profile          ProfileSettings           `json:"profile"`
	Privacy          map[string]PrivacyRule    `json:"privacy"`
	Notify           NotifySettings            `json:"notify"` // global (users default)
	NotifyCategories map[string]NotifySettings `json:"notify_categories,omitempty"`
	Sessions         []SessionInfo             `json:"sessions"`
	Blocked          []BlockedUser             `json:"blocked"`
	TwoFactor        TwoFactorStatus           `json:"two_factor"`
}

// privacyKeys is every privacy key Telegram Desktop exposes.
var privacyKeys = []struct {
	name string
	key  tg.InputPrivacyKeyClass
}{
	{"last_seen", &tg.InputPrivacyKeyStatusTimestamp{}},
	{"profile_photo", &tg.InputPrivacyKeyProfilePhoto{}},
	{"phone_number", &tg.InputPrivacyKeyPhoneNumber{}},
	{"phone_calls", &tg.InputPrivacyKeyPhoneCall{}},
	{"phone_p2p", &tg.InputPrivacyKeyPhoneP2P{}},
	{"forwards", &tg.InputPrivacyKeyForwards{}},
	{"chat_invite", &tg.InputPrivacyKeyChatInvite{}},
	{"added_by_phone", &tg.InputPrivacyKeyAddedByPhone{}},
	{"voice_messages", &tg.InputPrivacyKeyVoiceMessages{}},
	{"about", &tg.InputPrivacyKeyAbout{}},
	{"birthday", &tg.InputPrivacyKeyBirthday{}},
	{"star_gifts_auto_save", &tg.InputPrivacyKeyStarGiftsAutoSave{}},
}

func privacyKeyByName(name string) (tg.InputPrivacyKeyClass, bool) {
	for _, k := range privacyKeys {
		if k.name == name {
			return k.key, true
		}
	}
	return nil, false
}

// Settings returns the full account snapshot.
func (c *Client) Settings(ctx context.Context) (*AccountSettings, error) {
	out := &AccountSettings{
		Privacy:          make(map[string]PrivacyRule, len(privacyKeys)),
		NotifyCategories: make(map[string]NotifySettings, 3),
	}

	self, err := c.Self(ctx)
	if err != nil {
		return nil, err
	}
	out.Profile = FromTGUser(self).toProfile()
	full, err := c.api.UsersGetFullUser(ctx, &tg.InputUserSelf{})
	if err != nil {
		return nil, err
	}
	out.Profile.About = full.FullUser.About

	for _, k := range privacyKeys {
		res, err := c.api.AccountGetPrivacy(ctx, k.key)
		if err != nil {
			return nil, fmt.Errorf("privacy %s: %w", k.name, err)
		}
		out.Privacy[k.name] = parsePrivacyRules(res)
	}

	for name, peer := range map[string]tg.InputNotifyPeerClass{
		"users":      &tg.InputNotifyUsers{},
		"chats":      &tg.InputNotifyChats{},
		"broadcasts": &tg.InputNotifyBroadcasts{},
	} {
		res, err := c.api.AccountGetNotifySettings(ctx, peer)
		if err != nil {
			return nil, fmt.Errorf("notify %s: %w", name, err)
		}
		parsed := parseNotifySettings(res)
		out.NotifyCategories[name] = parsed
		if name == "users" {
			out.Notify = parsed
		}
	}

	auths, err := c.api.AccountGetAuthorizations(ctx)
	if err != nil {
		return nil, err
	}
	out.Sessions = make([]SessionInfo, 0, len(auths.Authorizations))
	for _, a := range auths.Authorizations {
		out.Sessions = append(out.Sessions, SessionInfo{
			Hash:          a.Hash,
			DeviceModel:   a.DeviceModel,
			Platform:      a.Platform,
			SystemVersion: a.SystemVersion,
			AppName:       a.AppName,
			AppVersion:    a.AppVersion,
			Country:       a.Country,
			Region:        a.Region,
			IP:            a.IP,
			Current:       a.Current,
			OfficialApp:   a.OfficialApp,
			DateActive:    int64(a.DateActive),
			DateCreated:   int64(a.DateCreated),
		})
	}

	blocked, err := c.api.ContactsGetBlocked(ctx, &tg.ContactsGetBlockedRequest{Limit: 100})
	if err != nil {
		return nil, err
	}
	out.Blocked = parseBlocked(blocked)

	pw, err := c.api.AccountGetPassword(ctx)
	if err != nil {
		return nil, err
	}
	out.TwoFactor = TwoFactorStatus{
		HasPassword:     pw.HasPassword,
		HasRecovery:     pw.HasRecovery,
		HasSecureValues: pw.HasSecureValues,
		Hint:            pw.Hint,
	}
	return out, nil
}

func (u User) toProfile() ProfileSettings {
	return ProfileSettings{
		ID:        u.ID,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Username:  u.Username,
		Phone:     u.Phone,
	}
}

func parsePrivacyRules(res *tg.AccountPrivacyRules) PrivacyRule {
	out := PrivacyRule{}
	var extra []string
	for _, r := range res.Rules {
		switch v := r.(type) {
		case *tg.PrivacyValueAllowAll:
			out.Rule = "everybody"
		case *tg.PrivacyValueAllowContacts:
			if out.Rule == "" {
				out.Rule = "contacts"
			}
		case *tg.PrivacyValueDisallowAll:
			out.Rule = "nobody"
		case *tg.PrivacyValueAllowUsers:
			out.Allow = append(out.Allow, v.Users...)
		case *tg.PrivacyValueDisallowUsers:
			out.Deny = append(out.Deny, v.Users...)
		case *tg.PrivacyValueAllowChatParticipants:
			extra = append(extra, "allow_chat_participants")
		case *tg.PrivacyValueDisallowChatParticipants:
			extra = append(extra, "disallow_chat_participants")
		case *tg.PrivacyValueAllowPremium:
			extra = append(extra, "allow_premium")
		case *tg.PrivacyValueAllowBots:
			extra = append(extra, "allow_bots")
		case *tg.PrivacyValueDisallowBots:
			extra = append(extra, "disallow_bots")
		case *tg.PrivacyValueAllowCloseFriends:
			extra = append(extra, "allow_close_friends")
		case *tg.PrivacyValueDisallowContacts:
			extra = append(extra, "disallow_contacts")
		default:
			extra = append(extra, fmt.Sprintf("%T", r))
		}
	}
	if out.Rule == "" {
		if len(out.Allow) > 0 || len(out.Deny) > 0 {
			out.Rule = "custom"
		} else {
			out.Rule = "unknown"
		}
	}
	if len(extra) > 0 {
		out.Extra = extra
	}
	return out
}

func parseNotifySettings(s *tg.PeerNotifySettings) NotifySettings {
	out := NotifySettings{}
	if v, ok := s.GetShowPreviews(); ok {
		out.ShowPreviews = &v
	}
	if v, ok := s.GetSilent(); ok {
		out.Silent = &v
	}
	if v, ok := s.GetMuteUntil(); ok {
		out.MuteUntil = int64(v)
	}
	return out
}

func parseBlocked(res tg.ContactsBlockedClass) []BlockedUser {
	blocked, ok := res.(*tg.ContactsBlocked)
	if !ok {
		return nil
	}
	usersByID := make(map[int64]*tg.User, len(blocked.Users))
	for _, u := range blocked.Users {
		if user, ok := u.(*tg.User); ok {
			usersByID[user.ID] = user
		}
	}
	out := make([]BlockedUser, 0, len(blocked.Blocked))
	for _, b := range blocked.Blocked {
		id := peerID(b.PeerID)
		item := BlockedUser{ID: id}
		if u := usersByID[id]; u != nil {
			item.Name = userDisplayName(u)
			item.Username = u.Username
		}
		out = append(out, item)
	}
	return out
}

// ProfileUpdate changes profile fields. A nil pointer leaves the field
// untouched; a non-nil pointer sets it (even to the empty string,
// which clears last name / bio).
type ProfileUpdate struct {
	FirstName *string
	LastName  *string
	About     *string
}

// UpdateProfile updates the profile fields present in upd and returns
// the new profile.
func (c *Client) UpdateProfile(ctx context.Context, upd ProfileUpdate) (ProfileSettings, error) {
	if upd.FirstName == nil && upd.LastName == nil && upd.About == nil {
		return ProfileSettings{}, fmt.Errorf("nothing to update: set first_name, last_name or about")
	}
	req := &tg.AccountUpdateProfileRequest{}
	if upd.FirstName != nil {
		req.SetFirstName(*upd.FirstName)
	}
	if upd.LastName != nil {
		req.SetLastName(*upd.LastName)
	}
	if upd.About != nil {
		req.SetAbout(*upd.About)
	}
	res, err := c.api.AccountUpdateProfile(ctx, req)
	if err != nil {
		return ProfileSettings{}, err
	}
	user, ok := res.(*tg.User)
	if !ok {
		return ProfileSettings{}, fmt.Errorf("unexpected user type %T", res)
	}
	prof := FromTGUser(user).toProfile()
	full, err := c.api.UsersGetFullUser(ctx, &tg.InputUserSelf{})
	if err == nil {
		prof.About = full.FullUser.About
	}
	return prof, nil
}

// UpdateUsername sets the account username. An empty username removes it.
func (c *Client) UpdateUsername(ctx context.Context, username string) (ProfileSettings, error) {
	res, err := c.api.AccountUpdateUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return ProfileSettings{}, err
	}
	user, ok := res.(*tg.User)
	if !ok {
		return ProfileSettings{}, fmt.Errorf("unexpected user type %T", res)
	}
	prof := FromTGUser(user).toProfile()
	full, err := c.api.UsersGetFullUser(ctx, &tg.InputUserSelf{})
	if err == nil {
		prof.About = full.FullUser.About
	}
	return prof, nil
}

// SetPrivacy sets one privacy key's rule. rule is everybody, contacts
// or nobody; allow/deny are user IDs to explicitly allow or deny on
// top of the base rule.
func (c *Client) SetPrivacy(ctx context.Context, key, rule string, allow, deny []int64) (PrivacyRule, error) {
	k, ok := privacyKeyByName(key)
	if !ok {
		return PrivacyRule{}, fmt.Errorf("unknown privacy key %q (see GET /settings for the list)", key)
	}
	var rules []tg.InputPrivacyRuleClass
	switch rule {
	case "everybody":
		rules = append(rules, &tg.InputPrivacyValueAllowAll{})
	case "contacts":
		rules = append(rules, &tg.InputPrivacyValueAllowContacts{})
	case "nobody":
		rules = append(rules, &tg.InputPrivacyValueDisallowAll{})
	default:
		return PrivacyRule{}, fmt.Errorf("unknown privacy rule %q (everybody, contacts or nobody)", rule)
	}
	if len(allow) > 0 {
		users, err := c.inputUsers(ctx, allow)
		if err != nil {
			return PrivacyRule{}, err
		}
		rules = append(rules, &tg.InputPrivacyValueAllowUsers{Users: users})
	}
	if len(deny) > 0 {
		users, err := c.inputUsers(ctx, deny)
		if err != nil {
			return PrivacyRule{}, err
		}
		rules = append(rules, &tg.InputPrivacyValueDisallowUsers{Users: users})
	}
	res, err := c.api.AccountSetPrivacy(ctx, &tg.AccountSetPrivacyRequest{Key: k, Rules: rules})
	if err != nil {
		return PrivacyRule{}, err
	}
	return parsePrivacyRules(res), nil
}

// inputUsers resolves user IDs to input users (needs the access hash
// from the dialog list).
func (c *Client) inputUsers(ctx context.Context, ids []int64) ([]tg.InputUserClass, error) {
	out := make([]tg.InputUserClass, 0, len(ids))
	for _, id := range ids {
		peer, err := c.resolveByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("user %d: %w", id, err)
		}
		u, ok := peer.(*tg.InputPeerUser)
		if !ok {
			return nil, fmt.Errorf("user %d is not a user", id)
		}
		out = append(out, &tg.InputUser{UserID: u.UserID, AccessHash: u.AccessHash})
	}
	return out, nil
}

// NotifyUpdate changes notification settings. Peer "" means the global
// (users) default. Nil pointers leave the field untouched.
type NotifyUpdate struct {
	Peer         string
	ShowPreviews *bool
	Silent       *bool
	MuteUntil    *int
}

// GetNotify returns the current notification settings for a peer
// ("" = global users default).
func (c *Client) GetNotify(ctx context.Context, peer string) (NotifySettings, error) {
	p, err := c.notifyPeer(ctx, peer)
	if err != nil {
		return NotifySettings{}, err
	}
	res, err := c.api.AccountGetNotifySettings(ctx, p)
	if err != nil {
		return NotifySettings{}, err
	}
	return parseNotifySettings(res), nil
}

// UpdateNotify applies upd and returns the settings afterwards.
func (c *Client) UpdateNotify(ctx context.Context, upd NotifyUpdate) (NotifySettings, error) {
	if upd.ShowPreviews == nil && upd.Silent == nil && upd.MuteUntil == nil {
		return NotifySettings{}, fmt.Errorf("nothing to update: set show_previews, silent or mute_until")
	}
	p, err := c.notifyPeer(ctx, upd.Peer)
	if err != nil {
		return NotifySettings{}, err
	}
	settings := tg.InputPeerNotifySettings{}
	if upd.ShowPreviews != nil {
		settings.SetShowPreviews(*upd.ShowPreviews)
	}
	if upd.Silent != nil {
		settings.SetSilent(*upd.Silent)
	}
	if upd.MuteUntil != nil {
		settings.SetMuteUntil(*upd.MuteUntil)
	}
	if _, err := c.api.AccountUpdateNotifySettings(ctx, &tg.AccountUpdateNotifySettingsRequest{
		Peer:     p,
		Settings: settings,
	}); err != nil {
		return NotifySettings{}, err
	}
	return c.GetNotify(ctx, upd.Peer)
}

func (c *Client) notifyPeer(ctx context.Context, peer string) (tg.InputNotifyPeerClass, error) {
	if strings.TrimSpace(peer) == "" {
		return &tg.InputNotifyUsers{}, nil
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return nil, err
	}
	return &tg.InputNotifyPeer{Peer: inputPeer}, nil
}

// Block adds a peer to the blocklist.
func (c *Client) Block(ctx context.Context, peer string) (bool, error) {
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return false, err
	}
	return c.api.ContactsBlock(ctx, &tg.ContactsBlockRequest{ID: inputPeer})
}

// Unblock removes a peer from the blocklist.
func (c *Client) Unblock(ctx context.Context, peer string) (bool, error) {
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return false, err
	}
	return c.api.ContactsUnblock(ctx, &tg.ContactsUnblockRequest{ID: inputPeer})
}

// RevokeSession terminates one session by hash. The current session
// cannot be revoked (that would log this client out), so it is
// refused with a clear error.
func (c *Client) RevokeSession(ctx context.Context, hash int64) (bool, error) {
	auths, err := c.api.AccountGetAuthorizations(ctx)
	if err != nil {
		return false, err
	}
	for _, a := range auths.Authorizations {
		if a.Hash == hash && a.Current {
			return false, fmt.Errorf("cannot revoke the current session (hash %d)", hash)
		}
	}
	return c.api.AccountResetAuthorization(ctx, hash)
}

// SetProfilePhoto uploads a local image file and sets it as the
// account's profile photo. Returns the new photo ID.
func (c *Client) SetProfilePhoto(ctx context.Context, filePath string) (int64, error) {
	if err := c.checkPhotoPath(filePath); err != nil {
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
	req := &tg.PhotosUploadProfilePhotoRequest{}
	req.SetFile(inputFile)
	res, err := c.api.PhotosUploadProfilePhoto(ctx, req)
	if err != nil {
		return 0, err
	}
	if photo, ok := res.Photo.(*tg.Photo); ok {
		return photo.ID, nil
	}
	return 0, nil
}

// DeleteProfilePhoto deletes the current (most recent) profile photo
// and returns its ID.
func (c *Client) DeleteProfilePhoto(ctx context.Context) (int64, error) {
	res, err := c.api.PhotosGetUserPhotos(ctx, &tg.PhotosGetUserPhotosRequest{
		UserID: &tg.InputUserSelf{},
		Limit:  1,
	})
	if err != nil {
		return 0, err
	}
	var photos []tg.PhotoClass
	switch v := res.(type) {
	case *tg.PhotosPhotos:
		photos = v.Photos
	case *tg.PhotosPhotosSlice:
		photos = v.Photos
	default:
		return 0, fmt.Errorf("unexpected photos type %T", res)
	}
	if len(photos) == 0 {
		return 0, fmt.Errorf("no profile photo to delete")
	}
	photo, ok := photos[0].(*tg.Photo)
	if !ok {
		return 0, fmt.Errorf("unexpected photo type %T", photos[0])
	}
	if _, err := c.api.PhotosDeletePhotos(ctx, []tg.InputPhotoClass{
		&tg.InputPhoto{ID: photo.ID, AccessHash: photo.AccessHash},
	}); err != nil {
		return 0, err
	}
	return photo.ID, nil
}
