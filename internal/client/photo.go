package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/telegram/downloader/fileref"
	"github.com/gotd/td/tg"
)

// DownloadResult describes a downloaded photo.
type DownloadResult struct {
	Path      string `json:"path"`
	MessageID int    `json:"message_id"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Bytes     int64  `json:"bytes"`
	SizeType  string `json:"size_type"`
}

// DownloadPhoto downloads the largest size of a photo message into
// outDir (created if needed) and returns where it landed. The file is
// written 0600 as msg-<id>.<ext>.
//
// Telegram serves photos as sized thumbnails; the largest size is the
// full rendition for screenshots and phone photos. A fresh file
// reference is fetched with the message, and an expired reference is
// refreshed by re-fetching the message (FILE_REFERENCE_EXPIRED).
func (c *Client) DownloadPhoto(ctx context.Context, peer string, messageID int, outDir string) (DownloadResult, error) {
	if messageID <= 0 {
		return DownloadResult{}, fmt.Errorf("invalid message id %d", messageID)
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
		return DownloadResult{}, err
	}
	msg, err := c.fetchMessageByID(ctx, inputPeer, messageID)
	if err != nil {
		return DownloadResult{}, err
	}
	if media, ok := msg.GetMedia(); ok {
		if md, ok := media.(*tg.MessageMediaDocument); ok {
			if doc, ok := md.Document.(*tg.Document); ok {
				if strings.TrimSpace(outDir) == "" {
					outDir = "."
				}
				if err := os.MkdirAll(outDir, 0o755); err != nil {
					return DownloadResult{}, err
				}
				loc := &tg.InputDocumentFileLocation{ID: doc.ID, AccessHash: doc.AccessHash, FileReference: doc.FileReference}
				finalPath := filepath.Join(outDir, fmt.Sprintf("msg-%d.txt", messageID))
				if _, err := c.downloadFileLocation(ctx, loc, fileref.Message(c.api, inputPeer, messageID, loc), finalPath); err != nil {
					return DownloadResult{}, err
				}
				info, err := os.Stat(finalPath)
				if err != nil {
					return DownloadResult{}, err
				}
				return DownloadResult{Path: finalPath, MessageID: messageID, Bytes: info.Size()}, nil
			}
		}
	}
	photo, err := photoOfMessage(msg)
	if err != nil {
		return DownloadResult{}, err
	}
	sizeType, w, h, ok := largestPhotoSize(photo)
	if !ok {
		return DownloadResult{}, fmt.Errorf("message %d photo has no downloadable size", messageID)
	}
	if strings.TrimSpace(outDir) == "" {
		outDir = "."
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return DownloadResult{}, err
	}
	loc := &tg.InputPhotoFileLocation{
		ID:            photo.ID,
		AccessHash:    photo.AccessHash,
		FileReference: photo.FileReference,
		ThumbSize:     sizeType,
	}
	tmpPath := filepath.Join(outDir, fmt.Sprintf("msg-%d.tmp", messageID))
	typ, err := c.downloadFileLocation(ctx, loc, fileref.Message(c.api, inputPeer, messageID, loc), tmpPath)
	if err != nil {
		return DownloadResult{}, err
	}
	finalPath := filepath.Join(outDir, fmt.Sprintf("msg-%d.%s", messageID, photoExt(typ)))
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return DownloadResult{}, err
	}
	info, err := os.Stat(finalPath)
	if err != nil {
		return DownloadResult{}, err
	}
	return DownloadResult{
		Path:      finalPath,
		MessageID: messageID,
		Width:     w,
		Height:    h,
		Bytes:     info.Size(),
		SizeType:  sizeType,
	}, nil
}

// downloadFileLocation downloads a file location to outPath (0600),
// refreshing an expired file reference via refresh (nil means no
// refresh). It returns the storage file type Telegram reported.
// A failed download removes the partial file.
func (c *Client) downloadFileLocation(ctx context.Context, loc tg.InputFileLocationClass, refresh downloader.RefreshFunc, outPath string) (tg.StorageFileTypeClass, error) {
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	dl := downloader.NewDownloader().WithPartSize(1 << 20)
	b := dl.Download(c.api, loc)
	if refresh != nil {
		b = b.WithRefresh(refresh)
	}
	typ, err := b.Stream(ctx, f)
	closeErr := f.Close()
	if err != nil {
		_ = os.Remove(outPath)
		return nil, err
	}
	if closeErr != nil {
		_ = os.Remove(outPath)
		return nil, closeErr
	}
	return typ, nil
}

// fetchMessageByID fetches one message by ID from a peer. Channels use
// channels.getMessages; everyone else uses messages.getMessages.
func (c *Client) fetchMessageByID(ctx context.Context, peer tg.InputPeerClass, messageID int) (*tg.Message, error) {
	ids := []tg.InputMessageClass{&tg.InputMessageID{ID: messageID}}
	var res tg.MessagesMessagesClass
	var err error
	if ch, ok := peer.(*tg.InputPeerChannel); ok {
		res, err = c.api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
			Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
			ID:      ids,
		})
	} else {
		res, err = c.api.MessagesGetMessages(ctx, ids)
	}
	if err != nil {
		return nil, err
	}
	modified, ok := res.AsModified()
	if !ok {
		return nil, fmt.Errorf("unexpected messages result %T", res)
	}
	for _, m := range modified.GetMessages() {
		if msg, ok := m.(*tg.Message); ok && msg.ID == messageID {
			return msg, nil
		}
	}
	return nil, fmt.Errorf("message %d not found", messageID)
}

// photoOfMessage extracts the photo of a message, or reports why the
// message has no downloadable photo.
func photoOfMessage(msg *tg.Message) (*tg.Photo, error) {
	media, ok := msg.GetMedia()
	if !ok {
		return nil, fmt.Errorf("message %d has no media", msg.ID)
	}
	mp, ok := media.(*tg.MessageMediaPhoto)
	if !ok {
		return nil, fmt.Errorf("message %d media is not a photo", msg.ID)
	}
	photo, ok := mp.Photo.(*tg.Photo)
	if !ok {
		return nil, fmt.Errorf("message %d photo is not available", msg.ID)
	}
	return photo, nil
}

// largestPhotoSize picks the largest downloadable size of a photo by
// pixel count, considering both PhotoSize and PhotoSizeProgressive.
// Cached and stripped sizes are tiny previews and are skipped.
func largestPhotoSize(photo *tg.Photo) (typ string, w, h int, ok bool) {
	best := -1
	for _, s := range photo.Sizes {
		var t string
		var pw, ph int
		switch v := s.(type) {
		case *tg.PhotoSize:
			t, pw, ph = v.Type, v.W, v.H
		case *tg.PhotoSizeProgressive:
			t, pw, ph = v.Type, v.W, v.H
		default:
			continue
		}
		if pw*ph > best {
			best, typ, w, h = pw*ph, t, pw, ph
		}
	}
	return typ, w, h, best >= 0
}

// photoExt maps the storage file type Telegram reports for a download
// to a filename extension.
func photoExt(typ tg.StorageFileTypeClass) string {
	switch typ.(type) {
	case *tg.StorageFilePng:
		return "png"
	case *tg.StorageFileWebp:
		return "webp"
	case *tg.StorageFileGif:
		return "gif"
	default:
		return "jpg"
	}
}
