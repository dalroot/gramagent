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

// CreateGroup creates a new private supergroup owned by the account.
func (c *Client) CreateGroup(ctx context.Context, title, about string) (int64, string, error) {
	upd, err := c.api.ChannelsCreateChannel(ctx, &tg.ChannelsCreateChannelRequest{
		Megagroup: true,
		Title:     title,
		About:     about,
	})
	if err != nil {
		return 0, "", err
	}
	chats := updatesChats(upd)
	if len(chats) == 0 {
		return 0, "", fmt.Errorf("group created, but Telegram did not report it")
	}
	return chatInfo(chats[0])
}

func (c *Client) inputChannel(ctx context.Context, ref string) (*tg.InputChannel, tg.InputPeerClass, error) {
	peer, err := c.ResolvePeer(ctx, ref)
	if err != nil {
		return nil, nil, err
	}
	ch, ok := peer.(*tg.InputPeerChannel)
	if !ok {
		return nil, nil, fmt.Errorf("%s is not a channel/group", ref)
	}
	return &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash}, peer, nil
}

// SetChannelPhoto uploads a local image and sets it as the
// channel/supergroup photo.
func (c *Client) SetChannelPhoto(ctx context.Context, ref, filePath string) error {
	if err := c.checkMediaPath(filePath); err != nil {
		return err
	}
	ch, _, err := c.inputChannel(ctx, ref)
	if err != nil {
		return err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return fmt.Errorf("file is empty: %s", filePath)
	}
	up := uploader.NewUploader(c.api)
	inputFile, err := up.Upload(ctx, uploader.NewUpload(filepath.Base(filePath), f, info.Size()))
	if err != nil {
		return err
	}
	photo := &tg.InputChatUploadedPhoto{}
	photo.SetFile(inputFile)
	_, err = c.api.ChannelsEditPhoto(ctx, &tg.ChannelsEditPhotoRequest{
		Channel: ch,
		Photo:   photo,
	})
	return err
}

// InviteToChannel adds users/bots to a channel/supergroup.
func (c *Client) InviteToChannel(ctx context.Context, ref string, users []string) error {
	ch, _, err := c.inputChannel(ctx, ref)
	if err != nil {
		return err
	}
	var inputUsers []tg.InputUserClass
	for _, u := range users {
		peer, err := c.ResolvePeer(ctx, u)
		if err != nil {
			return err
		}
		iu, ok := peer.(*tg.InputPeerUser)
		if !ok {
			return fmt.Errorf("%s is not a user", u)
		}
		inputUsers = append(inputUsers, &tg.InputUser{UserID: iu.UserID, AccessHash: iu.AccessHash})
	}
	_, err = c.api.ChannelsInviteToChannel(ctx, &tg.ChannelsInviteToChannelRequest{
		Channel: ch,
		Users:   inputUsers,
	})
	return err
}

// ExportInviteLink creates a private invite link for a chat.
func (c *Client) ExportInviteLink(ctx context.Context, ref, title string) (string, error) {
	_, peer, err := c.inputChannel(ctx, ref)
	if err != nil {
		return "", err
	}
	req := &tg.MessagesExportChatInviteRequest{Peer: peer}
	if title != "" {
		req.SetTitle(title)
	}
	res, err := c.api.MessagesExportChatInvite(ctx, req)
	if err != nil {
		return "", err
	}
	inv, ok := res.(*tg.ChatInviteExported)
	if !ok {
		return "", fmt.Errorf("unexpected invite type %T", res)
	}
	return inv.Link, nil
}

// PinMessage pins a message in a channel/supergroup.
func (c *Client) PinMessage(ctx context.Context, ref string, messageID int) error {
	_, peer, err := c.inputChannel(ctx, ref)
	if err != nil {
		return err
	}
	_, err = c.api.MessagesUpdatePinnedMessage(ctx, &tg.MessagesUpdatePinnedMessageRequest{
		Peer: peer,
		ID:   messageID,
	})
	return err
}

// UsernameStatus is one username availability result.
type UsernameStatus struct {
	Username string `json:"username"`
	Status   string `json:"status"` // taken | free | invalid | error
	Type     string `json:"type,omitempty"`
	Title    string `json:"title,omitempty"`
	Error    string `json:"error,omitempty"`
}

// CheckUsername resolves a username: taken if it resolves, free if
// Telegram reports it unoccupied. It claims nothing.
func (c *Client) CheckUsername(ctx context.Context, username string) UsernameStatus {
	res, err := c.api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: username})
	if err != nil {
		msg := err.Error()
		switch {
		case strings.Contains(msg, "USERNAME_NOT_OCCUPIED"):
			return UsernameStatus{Username: username, Status: "free"}
		case strings.Contains(msg, "USERNAME_INVALID"):
			return UsernameStatus{Username: username, Status: "invalid"}
		default:
			return UsernameStatus{Username: username, Status: "error", Error: msg}
		}
	}
	st := UsernameStatus{Username: username, Status: "taken"}
	for _, u := range res.Users {
		if user, ok := u.(*tg.User); ok {
			st.Title = userDisplayName(user)
			if user.Bot {
				st.Type = "bot"
			} else {
				st.Type = "user"
			}
		}
	}
	for _, ch := range res.Chats {
		if channel, ok := ch.(*tg.Channel); ok {
			st.Title = channel.Title
			if channel.Megagroup {
				st.Type = "group"
			} else {
				st.Type = "channel"
			}
		}
	}
	return st
}

// SetChannelUsername claims a public username for a channel/group.
func (c *Client) SetChannelUsername(ctx context.Context, ref, username string) error {
	ch, _, err := c.inputChannel(ctx, ref)
	if err != nil {
		return err
	}
	ok, err := c.api.ChannelsCheckUsername(ctx, &tg.ChannelsCheckUsernameRequest{
		Channel:  ch,
		Username: username,
	})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("username %s is not available", username)
	}
	_, err = c.api.ChannelsUpdateUsername(ctx, &tg.ChannelsUpdateUsernameRequest{
		Channel:  ch,
		Username: username,
	})
	return err
}

// DeleteOldUserPhotos deletes all profile photos of a user/bot except
// the newest one. Returns kept count and deleted count.
func (c *Client) DeleteOldUserPhotos(ctx context.Context, username string) (int, int, error) {
	name := strings.TrimPrefix(strings.TrimSpace(username), "@")
	res, err := c.api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: name})
	if err != nil {
		return 0, 0, err
	}
	var input *tg.InputUser
	for _, u := range res.Users {
		if user, ok := u.(*tg.User); ok {
			input = &tg.InputUser{UserID: user.ID, AccessHash: user.AccessHash}
			break
		}
	}
	if input == nil {
		return 0, 0, fmt.Errorf("@%s is not a user/bot", name)
	}
	photosRes, err := c.api.PhotosGetUserPhotos(ctx, &tg.PhotosGetUserPhotosRequest{UserID: input, Limit: 100})
	if err != nil {
		return 0, 0, err
	}
	var photos []tg.PhotoClass
	switch v := photosRes.(type) {
	case *tg.PhotosPhotos:
		photos = v.Photos
	case *tg.PhotosPhotosSlice:
		photos = v.Photos
	default:
		return 0, 0, fmt.Errorf("unexpected photos type %T", photosRes)
	}
	if len(photos) <= 1 {
		return len(photos), 0, nil
	}
	var del []tg.InputPhotoClass
	for _, p := range photos[1:] {
		if photo, ok := p.(*tg.Photo); ok {
			del = append(del, &tg.InputPhoto{ID: photo.ID, AccessHash: photo.AccessHash})
		}
	}
	if len(del) == 0 {
		return 1, 0, nil
	}
	deleted, err := c.api.PhotosDeletePhotos(ctx, del)
	if err != nil {
		return 1, 0, err
	}
	return 1, len(deleted), nil
}

// ArchiveChat moves a chat to the archive folder (folder 1).
func (c *Client) ArchiveChat(ctx context.Context, ref string) error {
	peer, err := c.ResolvePeer(ctx, ref)
	if err != nil {
		return err
	}
	_, err = c.api.FoldersEditPeerFolders(ctx, []tg.InputFolderPeer{
		{Peer: peer, FolderID: 1},
	})
	return err
}

// HideMembers hides the participant list from non-admins.
func (c *Client) HideMembers(ctx context.Context, ref string, hidden bool) error {
	peer, err := c.ResolvePeer(ctx, ref)
	if err != nil {
		return err
	}
	ch, ok := peer.(*tg.InputPeerChannel)
	if !ok {
		return fmt.Errorf("not a supergroup/channel")
	}
	_, err = c.api.ChannelsToggleParticipantsHidden(ctx, &tg.ChannelsToggleParticipantsHiddenRequest{
		Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
		Enabled: hidden,
	})
	return err
}

// SetChatAbout sets a supergroup/channel description.
func (c *Client) SetChatAbout(ctx context.Context, ref, about string) error {
	peer, err := c.ResolvePeer(ctx, ref)
	if err != nil {
		return err
	}
	ch, ok := peer.(*tg.InputPeerChannel)
	if !ok {
		return fmt.Errorf("not a supergroup/channel")
	}
	_, err = c.api.MessagesEditChatAbout(ctx, &tg.MessagesEditChatAboutRequest{
		Peer:  &tg.InputPeerChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
		About: about,
	})
	return err
}
