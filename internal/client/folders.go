package client

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gotd/td/tg"
)

// FolderPeer is one chat referenced by a folder.
type FolderPeer struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title,omitempty"`
}

// FolderInfo is one Telegram chat folder (dialog filter).
type FolderInfo struct {
	ID              int          `json:"id"`
	Title           string       `json:"title"`
	Emoticon        string       `json:"emoticon,omitempty"`
	Contacts        bool         `json:"contacts,omitempty"`
	NonContacts     bool         `json:"non_contacts,omitempty"`
	Groups          bool         `json:"groups,omitempty"`
	Broadcasts      bool         `json:"broadcasts,omitempty"`
	Bots            bool         `json:"bots,omitempty"`
	ExcludeMuted    bool         `json:"exclude_muted,omitempty"`
	ExcludeRead     bool         `json:"exclude_read,omitempty"`
	ExcludeArchived bool         `json:"exclude_archived,omitempty"`
	Pinned          []FolderPeer `json:"pinned,omitempty"`
	Included        []FolderPeer `json:"included,omitempty"`
	Excluded        []FolderPeer `json:"excluded,omitempty"`
}

// FolderFlags are the dynamic inclusion rules of a folder.
type FolderFlags struct {
	Contacts        bool
	NonContacts     bool
	Groups          bool
	Broadcasts      bool
	Bots            bool
	ExcludeMuted    bool
	ExcludeRead     bool
	ExcludeArchived bool
}

func inputPeerID(peer tg.InputPeerClass) (int64, string) {
	switch p := peer.(type) {
	case *tg.InputPeerUser:
		return p.UserID, "user"
	case *tg.InputPeerChat:
		return p.ChatID, "chat"
	case *tg.InputPeerChannel:
		return p.ChannelID, "channel"
	case *tg.InputPeerSelf:
		return 0, "self"
	default:
		return 0, "unknown"
	}
}

func folderPeer(peer tg.InputPeerClass, titles map[int64]dialogWithPeer, selfID int64) FolderPeer {
	id, typ := inputPeerID(peer)
	if typ == "self" {
		id = selfID
	}
	fp := FolderPeer{ID: id, Type: typ}
	if d, ok := titles[id]; ok {
		fp.Title = d.Title
		fp.Type = d.Type
	}
	return fp
}

func folderPeers(peers []tg.InputPeerClass, titles map[int64]dialogWithPeer, selfID int64) []FolderPeer {
	out := make([]FolderPeer, 0, len(peers))
	for _, p := range peers {
		out = append(out, folderPeer(p, titles, selfID))
	}
	return out
}

func folderInfo(f *tg.DialogFilter, titles map[int64]dialogWithPeer, selfID int64) FolderInfo {
	info := FolderInfo{
		ID:              f.ID,
		Title:           f.Title.Text,
		Contacts:        f.Contacts,
		NonContacts:     f.NonContacts,
		Groups:          f.Groups,
		Broadcasts:      f.Broadcasts,
		Bots:            f.Bots,
		ExcludeMuted:    f.ExcludeMuted,
		ExcludeRead:     f.ExcludeRead,
		ExcludeArchived: f.ExcludeArchived,
		Pinned:          folderPeers(f.PinnedPeers, titles, selfID),
		Included:        folderPeers(f.IncludePeers, titles, selfID),
		Excluded:        folderPeers(f.ExcludePeers, titles, selfID),
	}
	if e, ok := f.GetEmoticon(); ok {
		info.Emoticon = e
	}
	return info
}

// dialogTitleMap indexes dialogs by ID for folder peer titles.
func (c *Client) dialogTitleMap(ctx context.Context) (map[int64]dialogWithPeer, int64, error) {
	dialogs, _, err := c.allDialogs(ctx, 0)
	if err != nil {
		return nil, 0, err
	}
	titles := make(map[int64]dialogWithPeer, len(dialogs))
	for _, d := range dialogs {
		titles[d.ID] = d
	}
	self, err := c.Self(ctx)
	if err != nil {
		return titles, 0, nil
	}
	return titles, self.ID, nil
}

// Folders lists the account's chat folders.
func (c *Client) Folders(ctx context.Context) ([]FolderInfo, bool, error) {
	res, err := c.api.MessagesGetDialogFilters(ctx)
	if err != nil {
		return nil, false, err
	}
	titles, selfID, _ := c.dialogTitleMap(ctx)
	out := []FolderInfo{}
	for _, fc := range res.Filters {
		switch f := fc.(type) {
		case *tg.DialogFilter:
			out = append(out, folderInfo(f, titles, selfID))
		case *tg.DialogFilterDefault:
			out = append(out, FolderInfo{ID: 0, Title: "All Chats"})
		}
	}
	return out, res.TagsEnabled, nil
}

func validateFolderTitle(title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return fmt.Errorf("folder title is required")
	}
	if utf8.RuneCountInString(title) > 12 {
		return fmt.Errorf("folder title %q is longer than 12 characters", title)
	}
	return nil
}

func freeFolderID(used map[int]bool) (int, error) {
	for id := 2; id <= 255; id++ {
		if !used[id] {
			return id, nil
		}
	}
	return 0, fmt.Errorf("no free folder ID (folder limit reached)")
}

func (c *Client) peersByIDs(ctx context.Context, ids []int64) ([]tg.InputPeerClass, error) {
	titles, _, err := c.dialogTitleMap(ctx)
	if err != nil {
		return nil, err
	}
	peers := make([]tg.InputPeerClass, 0, len(ids))
	var missing []int64
	for _, id := range ids {
		d, ok := titles[id]
		if !ok || d.peer == nil {
			missing = append(missing, id)
			continue
		}
		peers = append(peers, d.peer)
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("chats not found in dialog list: %v", missing)
	}
	return peers, nil
}

// CreateFolder creates a chat folder with the given chats and
// dynamic inclusion flags.
func (c *Client) CreateFolder(ctx context.Context, title, emoticon string, chatIDs []int64, flags FolderFlags) (FolderInfo, error) {
	if err := validateFolderTitle(title); err != nil {
		return FolderInfo{}, err
	}
	res, err := c.api.MessagesGetDialogFilters(ctx)
	if err != nil {
		return FolderInfo{}, err
	}
	used := map[int]bool{}
	for _, fc := range res.Filters {
		if f, ok := fc.(*tg.DialogFilter); ok {
			used[f.ID] = true
		}
	}
	id, err := freeFolderID(used)
	if err != nil {
		return FolderInfo{}, err
	}
	peers, err := c.peersByIDs(ctx, chatIDs)
	if err != nil {
		return FolderInfo{}, err
	}
	filter := &tg.DialogFilter{
		ID:              id,
		Title:           tg.TextWithEntities{Text: strings.TrimSpace(title)},
		Contacts:        flags.Contacts,
		NonContacts:     flags.NonContacts,
		Groups:          flags.Groups,
		Broadcasts:      flags.Broadcasts,
		Bots:            flags.Bots,
		ExcludeMuted:    flags.ExcludeMuted,
		ExcludeRead:     flags.ExcludeRead,
		ExcludeArchived: flags.ExcludeArchived,
		IncludePeers:    peers,
	}
	if emoticon != "" {
		filter.SetEmoticon(emoticon)
	}
	req := &tg.MessagesUpdateDialogFilterRequest{ID: id}
	req.SetFilter(filter)
	if _, err := c.api.MessagesUpdateDialogFilter(ctx, req); err != nil {
		return FolderInfo{}, err
	}
	titles, selfID, _ := c.dialogTitleMap(ctx)
	return folderInfo(filter, titles, selfID), nil
}

func (c *Client) getFilter(ctx context.Context, id int) (*tg.DialogFilter, error) {
	res, err := c.api.MessagesGetDialogFilters(ctx)
	if err != nil {
		return nil, err
	}
	for _, fc := range res.Filters {
		if f, ok := fc.(*tg.DialogFilter); ok && f.ID == id {
			return f, nil
		}
	}
	return nil, fmt.Errorf("folder %d not found", id)
}

// SetFolderPeers adds and/or removes chats from a folder's
// included list.
func (c *Client) SetFolderPeers(ctx context.Context, id int, addIDs, removeIDs []int64) (FolderInfo, error) {
	filter, err := c.getFilter(ctx, id)
	if err != nil {
		return FolderInfo{}, err
	}
	remove := map[int64]bool{}
	for _, rid := range removeIDs {
		remove[rid] = true
	}
	kept := make([]tg.InputPeerClass, 0, len(filter.IncludePeers))
	present := map[int64]bool{}
	for _, p := range filter.IncludePeers {
		pid, _ := inputPeerID(p)
		if remove[pid] {
			continue
		}
		kept = append(kept, p)
		present[pid] = true
	}
	var toAdd []int64
	for _, aid := range addIDs {
		if !present[aid] {
			toAdd = append(toAdd, aid)
		}
	}
	if len(toAdd) > 0 {
		peers, err := c.peersByIDs(ctx, toAdd)
		if err != nil {
			return FolderInfo{}, err
		}
		kept = append(kept, peers...)
	}
	filter.IncludePeers = kept
	req := &tg.MessagesUpdateDialogFilterRequest{ID: id}
	req.SetFilter(filter)
	if _, err := c.api.MessagesUpdateDialogFilter(ctx, req); err != nil {
		return FolderInfo{}, err
	}
	titles, selfID, _ := c.dialogTitleMap(ctx)
	return folderInfo(filter, titles, selfID), nil
}

// DeleteFolder deletes a chat folder. Chats are not deleted.
func (c *Client) DeleteFolder(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("folder %d cannot be deleted", id)
	}
	if _, err := c.getFilter(ctx, id); err != nil {
		return err
	}
	_, err := c.api.MessagesUpdateDialogFilter(ctx, &tg.MessagesUpdateDialogFilterRequest{ID: id})
	return err
}

// SuggestedFolder is one Telegram-suggested folder.
type SuggestedFolder struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// SuggestedFolders lists Telegram's suggested folders for the
// account (read-only; nothing is created).
func (c *Client) SuggestedFolders(ctx context.Context) ([]SuggestedFolder, error) {
	res, err := c.api.MessagesGetSuggestedDialogFilters(ctx)
	if err != nil {
		return nil, err
	}
	out := []SuggestedFolder{}
	for _, s := range res {
		title := ""
		if f, ok := s.Filter.(*tg.DialogFilter); ok {
			title = f.Title.Text
		}
		out = append(out, SuggestedFolder{Title: title, Description: s.Description})
	}
	return out, nil
}
