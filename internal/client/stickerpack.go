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

// StickerPackItem is one sticker to place in a new set.
type StickerPackItem struct {
	Name  string `json:"name"`
	File  string `json:"file"`
	Emoji string `json:"emoji"`
}

// StickerPackResult reports a created set and the stickers sent from it.
type StickerPackResult struct {
	SetID     int64         `json:"set_id"`
	ShortName string        `json:"short_name"`
	Title     string        `json:"title"`
	Link      string        `json:"link"`
	Sent      []SentSticker `json:"sent,omitempty"`
}

// SentSticker is one sticker message sent after pack creation.
type SentSticker struct {
	Name      string `json:"name"`
	MessageID int    `json:"message_id"`
}

// uploadStickerDocument uploads one sticker file and returns its
// InputDocument via messages.uploadMedia.
func (c *Client) uploadStickerDocument(ctx context.Context, filePath string) (*tg.InputDocument, error) {
	if err := c.checkMediaPath(filePath); err != nil {
		return nil, err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() == 0 {
		return nil, fmt.Errorf("file is empty: %s", filePath)
	}
	up := uploader.NewUploader(c.api)
	inputFile, err := up.Upload(ctx, uploader.NewUpload(filepath.Base(filePath), f, info.Size()))
	if err != nil {
		return nil, err
	}
	media, err := c.api.MessagesUploadMedia(ctx, &tg.MessagesUploadMediaRequest{
		Peer: &tg.InputPeerSelf{},
		Media: &tg.InputMediaUploadedDocument{
			File:     inputFile,
			MimeType: mimeForFile(filePath),
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeFilename{FileName: filepath.Base(filePath)},
				&tg.DocumentAttributeVideo{SupportsStreaming: true, Duration: 2, W: 512, H: 512},
			},
		},
	})
	if err != nil {
		return nil, err
	}
	docMedia, ok := media.(*tg.MessageMediaDocument)
	if !ok {
		return nil, fmt.Errorf("unexpected upload media type %T", media)
	}
	doc, ok := docMedia.Document.(*tg.Document)
	if !ok {
		return nil, fmt.Errorf("unexpected document type %T", docMedia.Document)
	}
	return &tg.InputDocument{ID: doc.ID, AccessHash: doc.AccessHash, FileReference: doc.FileReference}, nil
}

// CreateStickerPack creates a sticker set owned by the logged-in
// account from local sticker files, then optionally sends every
// sticker to the given peer ("me" = Saved Messages) so they arrive
// as real stickers. Short-name collisions retry with a numeric
// suffix. Returns the set ID, final short name, link and sent IDs.
func (c *Client) CreateStickerPack(ctx context.Context, title, shortName string, items []StickerPackItem, sendTo string) (*StickerPackResult, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("no stickers given")
	}
	setItems := make([]tg.InputStickerSetItem, 0, len(items))
	for _, it := range items {
		doc, err := c.uploadStickerDocument(ctx, it.File)
		if err != nil {
			return nil, fmt.Errorf("upload %s: %w", it.Name, err)
		}
		setItems = append(setItems, tg.InputStickerSetItem{Document: doc, Emoji: it.Emoji})
	}
	var created *tg.MessagesStickerSet
	finalName := shortName
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			finalName = fmt.Sprintf("%s_%d", shortName, attempt+1)
		}
		res, err := c.api.StickersCreateStickerSet(ctx, &tg.StickersCreateStickerSetRequest{
			UserID:    &tg.InputUserSelf{},
			Title:     title,
			ShortName: finalName,
			Stickers:  setItems,
		})
		if err == nil {
			set, ok := res.(*tg.MessagesStickerSet)
			if !ok {
				return nil, fmt.Errorf("unexpected sticker set result %T", res)
			}
			created = set
			break
		}
		if strings.Contains(err.Error(), "SHORT_NAME_OCCUPIED") || strings.Contains(err.Error(), "STICKERSET_INVALID") {
			continue
		}
		return nil, fmt.Errorf("create sticker set: %w", err)
	}
	if created == nil {
		return nil, fmt.Errorf("could not create sticker set: short name %q and suffixes are taken", shortName)
	}
	out := &StickerPackResult{
		SetID:     created.Set.ID,
		ShortName: created.Set.ShortName,
		Title:     created.Set.Title,
		Link:      "https://t.me/addstickers/" + created.Set.ShortName,
	}
	if strings.TrimSpace(sendTo) == "" {
		return out, nil
	}
	peer, err := c.ResolvePeer(ctx, sendTo)
	if err != nil {
		return out, fmt.Errorf("resolve send peer: %w", err)
	}
	docs := created.Documents
	for i, it := range items {
		if i >= len(docs) {
			break
		}
		doc, ok := docs[i].(*tg.Document)
		if !ok {
			continue
		}
		upd, err := c.api.MessagesSendMedia(ctx, &tg.MessagesSendMediaRequest{
			Peer:     peer,
			Media:    &tg.InputMediaDocument{ID: &tg.InputDocument{ID: doc.ID, AccessHash: doc.AccessHash, FileReference: doc.FileReference}},
			RandomID: randomID(),
		})
		if err != nil {
			return out, fmt.Errorf("send sticker %s: %w", it.Name, err)
		}
		out.Sent = append(out.Sent, SentSticker{Name: it.Name, MessageID: extractSentMessageID(upd)})
	}
	return out, nil
}
