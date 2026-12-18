// Connected business bots (the "Automation" section of Telegram
// Business settings): connect a bot that answers chats on the
// account owner's behalf, scope the chats it handles, grant its
// rights, pause or disconnect it per chat.
//
// Method reference:
// https://core.telegram.org/api/bots/connected-business-bots
// Connecting a bot does not require Telegram Premium. The bot must
// have business mode enabled in @BotFather (user.bot_business).
package client

import (
	"context"
	"fmt"
	"strings"

	"github.com/gotd/td/tg"
)

// BotRights mirrors businessBotRights: what a connected bot may do
// on the owner's behalf.
type BotRights struct {
	Reply                   bool `json:"reply,omitempty"`
	ReadMessages            bool `json:"read_messages,omitempty"`
	DeleteSentMessages      bool `json:"delete_sent_messages,omitempty"`
	DeleteReceivedMessages  bool `json:"delete_received_messages,omitempty"`
	EditName                bool `json:"edit_name,omitempty"`
	EditBio                 bool `json:"edit_bio,omitempty"`
	EditProfilePhoto        bool `json:"edit_profile_photo,omitempty"`
	EditUsername            bool `json:"edit_username,omitempty"`
	ViewGifts               bool `json:"view_gifts,omitempty"`
	SellGifts               bool `json:"sell_gifts,omitempty"`
	ChangeGiftSettings      bool `json:"change_gift_settings,omitempty"`
	TransferAndUpgradeGifts bool `json:"transfer_and_upgrade_gifts,omitempty"`
	TransferStars           bool `json:"transfer_stars,omitempty"`
	ManageStories           bool `json:"manage_stories,omitempty"`
}

// botRightNames maps the wire names accepted by ParseBotRights.
var botRightNames = map[string]func(*BotRights){
	"reply":                      func(r *BotRights) { r.Reply = true },
	"read_messages":              func(r *BotRights) { r.ReadMessages = true },
	"delete_sent_messages":       func(r *BotRights) { r.DeleteSentMessages = true },
	"delete_received_messages":   func(r *BotRights) { r.DeleteReceivedMessages = true },
	"edit_name":                  func(r *BotRights) { r.EditName = true },
	"edit_bio":                   func(r *BotRights) { r.EditBio = true },
	"edit_profile_photo":         func(r *BotRights) { r.EditProfilePhoto = true },
	"edit_username":              func(r *BotRights) { r.EditUsername = true },
	"view_gifts":                 func(r *BotRights) { r.ViewGifts = true },
	"sell_gifts":                 func(r *BotRights) { r.SellGifts = true },
	"change_gift_settings":       func(r *BotRights) { r.ChangeGiftSettings = true },
	"transfer_and_upgrade_gifts": func(r *BotRights) { r.TransferAndUpgradeGifts = true },
	"transfer_stars":             func(r *BotRights) { r.TransferStars = true },
	"manage_stories":             func(r *BotRights) { r.ManageStories = true },
}

// ParseBotRights parses a comma-separated rights list such as
// "reply,read_messages". "all" grants every right; "" grants none.
func ParseBotRights(s string) (BotRights, error) {
	var out BotRights
	s = strings.TrimSpace(s)
	if s == "" {
		return out, nil
	}
	for _, name := range strings.Split(s, ",") {
		name = strings.TrimSpace(strings.ToLower(name))
		if name == "" {
			continue
		}
		if name == "all" {
			for _, set := range botRightNames {
				set(&out)
			}
			continue
		}
		set, ok := botRightNames[name]
		if !ok {
			return BotRights{}, fmt.Errorf("unknown bot right %q", name)
		}
		set(&out)
	}
	return out, nil
}

// RightsList returns the granted rights as wire names.
func (r BotRights) RightsList() []string {
	var out []string
	for _, item := range []struct {
		name string
		on   bool
	}{
		{"reply", r.Reply},
		{"read_messages", r.ReadMessages},
		{"delete_sent_messages", r.DeleteSentMessages},
		{"delete_received_messages", r.DeleteReceivedMessages},
		{"edit_name", r.EditName},
		{"edit_bio", r.EditBio},
		{"edit_profile_photo", r.EditProfilePhoto},
		{"edit_username", r.EditUsername},
		{"view_gifts", r.ViewGifts},
		{"sell_gifts", r.SellGifts},
		{"change_gift_settings", r.ChangeGiftSettings},
		{"transfer_and_upgrade_gifts", r.TransferAndUpgradeGifts},
		{"transfer_stars", r.TransferStars},
		{"manage_stories", r.ManageStories},
	} {
		if item.on {
			out = append(out, item.name)
		}
	}
	return out
}

func (r BotRights) toTG() tg.BusinessBotRights {
	return tg.BusinessBotRights{
		Reply:                   r.Reply,
		ReadMessages:            r.ReadMessages,
		DeleteSentMessages:      r.DeleteSentMessages,
		DeleteReceivedMessages:  r.DeleteReceivedMessages,
		EditName:                r.EditName,
		EditBio:                 r.EditBio,
		EditProfilePhoto:        r.EditProfilePhoto,
		EditUsername:            r.EditUsername,
		ViewGifts:               r.ViewGifts,
		SellGifts:               r.SellGifts,
		ChangeGiftSettings:      r.ChangeGiftSettings,
		TransferAndUpgradeGifts: r.TransferAndUpgradeGifts,
		TransferStars:           r.TransferStars,
		ManageStories:           r.ManageStories,
	}
}

func parseBotRights(v tg.BusinessBotRights) BotRights {
	return BotRights{
		Reply:                   v.Reply,
		ReadMessages:            v.ReadMessages,
		DeleteSentMessages:      v.DeleteSentMessages,
		DeleteReceivedMessages:  v.DeleteReceivedMessages,
		EditName:                v.EditName,
		EditBio:                 v.EditBio,
		EditProfilePhoto:        v.EditProfilePhoto,
		EditUsername:            v.EditUsername,
		ViewGifts:               v.ViewGifts,
		SellGifts:               v.SellGifts,
		ChangeGiftSettings:      v.ChangeGiftSettings,
		TransferAndUpgradeGifts: v.TransferAndUpgradeGifts,
		TransferStars:           v.TransferStars,
		ManageStories:           v.ManageStories,
	}
}

// ConnectedBotInfo is one connected business bot.
type ConnectedBotInfo struct {
	BotID      int64         `json:"bot_id"`
	Username   string        `json:"username,omitempty"`
	Name       string        `json:"name,omitempty"`
	Recipients BotRecipients `json:"recipients"`
	Rights     BotRights     `json:"rights"`
	Device     string        `json:"device,omitempty"`
	Date       int64         `json:"date,omitempty"`
	Location   string        `json:"location,omitempty"`
}

// ConnectedBots lists the bots connected to this account.
func (c *Client) ConnectedBots(ctx context.Context) ([]ConnectedBotInfo, error) {
	res, err := c.api.AccountGetConnectedBots(ctx)
	if err != nil {
		return nil, err
	}
	usersByID := make(map[int64]*tg.User, len(res.Users))
	for _, u := range res.Users {
		if user, ok := u.(*tg.User); ok {
			usersByID[user.ID] = user
		}
	}
	out := make([]ConnectedBotInfo, 0, len(res.ConnectedBots))
	for _, b := range res.ConnectedBots {
		info := ConnectedBotInfo{
			BotID:      b.BotID,
			Recipients: parseBotRecipients(b.Recipients),
			Rights:     parseBotRights(b.Rights),
			Device:     b.Device,
			Date:       int64(b.Date),
			Location:   b.Location,
		}
		if u := usersByID[b.BotID]; u != nil {
			info.Username = u.Username
			info.Name = userDisplayName(u)
		}
		out = append(out, info)
	}
	return out, nil
}

// resolveBotUser resolves a bot reference (@username or ID) to an
// input user, verifying it is a business-capable bot.
func (c *Client) resolveBotUser(ctx context.Context, botRef string) (tg.InputUserClass, *tg.User, error) {
	peer, err := c.ResolvePeer(ctx, botRef)
	if err != nil {
		return nil, nil, err
	}
	pu, ok := peer.(*tg.InputPeerUser)
	if !ok {
		return nil, nil, fmt.Errorf("%q is not a user", botRef)
	}
	inputUser := &tg.InputUser{UserID: pu.UserID, AccessHash: pu.AccessHash}
	full, err := c.api.UsersGetFullUser(ctx, inputUser)
	if err != nil {
		return nil, nil, err
	}
	var bot *tg.User
	for _, u := range full.Users {
		if user, ok := u.(*tg.User); ok && user.ID == pu.UserID {
			bot = user
			break
		}
	}
	if bot == nil {
		return nil, nil, fmt.Errorf("bot %q not found", botRef)
	}
	if !bot.Bot {
		return nil, nil, fmt.Errorf("%q is not a bot", botRef)
	}
	if !bot.BotBusiness {
		return nil, nil, fmt.Errorf("bot %q has no business mode (enable it in @BotFather first)", botRef)
	}
	return inputUser, bot, nil
}

// ConnectBot connects a business bot (or updates its recipients and
// rights). Only one bot may be connected at a time.
func (c *Client) ConnectBot(ctx context.Context, botRef string, rec BotRecipients, rights BotRights) (ConnectedBotInfo, error) {
	inputUser, bot, err := c.resolveBotUser(ctx, botRef)
	if err != nil {
		return ConnectedBotInfo{}, err
	}
	recipients, err := c.buildBotRecipients(ctx, rec)
	if err != nil {
		return ConnectedBotInfo{}, err
	}
	req := &tg.AccountUpdateConnectedBotRequest{
		Bot:        inputUser,
		Recipients: recipients,
	}
	req.SetRights(rights.toTG())
	if _, err := c.api.AccountUpdateConnectedBot(ctx, req); err != nil {
		return ConnectedBotInfo{}, err
	}
	return ConnectedBotInfo{
		BotID:      bot.ID,
		Username:   bot.Username,
		Name:       userDisplayName(bot),
		Recipients: rec,
		Rights:     rights,
	}, nil
}

// DisconnectBot fully disconnects a business bot.
func (c *Client) DisconnectBot(ctx context.Context, botRef string) (bool, error) {
	inputUser, _, err := c.resolveBotUser(ctx, botRef)
	if err != nil {
		return false, err
	}
	req := &tg.AccountUpdateConnectedBotRequest{Bot: inputUser}
	req.SetDeleted(true)
	if _, err := c.api.AccountUpdateConnectedBot(ctx, req); err != nil {
		return false, err
	}
	return true, nil
}

// SetBotPaused pauses or resumes business-bot handling for one chat.
func (c *Client) SetBotPaused(ctx context.Context, peer string, paused bool) (bool, error) {
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return false, err
	}
	return c.api.AccountToggleConnectedBotPaused(ctx, &tg.AccountToggleConnectedBotPausedRequest{
		Peer:   inputPeer,
		Paused: paused,
	})
}

// DisablePeerBot permanently disconnects one chat from business
// bots (reconnecting requires reconnecting the whole bot).
func (c *Client) DisablePeerBot(ctx context.Context, peer string) (bool, error) {
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return false, err
	}
	return c.api.AccountDisablePeerConnectedBot(ctx, inputPeer)
}

// ConfirmBotConnection confirms a pending bot connection request
// (the deep-link flow where the bot asked to connect).
func (c *Client) ConfirmBotConnection(ctx context.Context, botRef string) (bool, error) {
	inputUser, _, err := c.resolveBotUser(ctx, botRef)
	if err != nil {
		return false, err
	}
	return c.api.AccountConfirmBotConnection(ctx, inputUser)
}
