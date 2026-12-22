package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gotd/td/telegram/message"
	"github.com/gotd/td/telegram/message/styling"
	"github.com/gotd/td/telegram/uploader"
)

// maxFileSize is the largest document GramAgent will send: Telegram
// user clients cap uploads at 2 GiB for non-Premium accounts.
const maxFileSize = 2 << 30

// SendFile uploads a local file and sends it as a document, so the
// original bytes arrive unchanged (no photo/video recompression),
// optionally with a caption. The filename and a MIME type derived
// from the extension are attached. Returns the sent message ID (0 if
// Telegram did not report one).
func (c *Client) SendFile(ctx context.Context, peer, filePath, caption string) (int, error) {
	if err := c.checkMediaPath(filePath); err != nil {
		return 0, err
	}
	inputPeer, err := c.ResolvePeer(ctx, peer)
	if err != nil {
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
	switch {
	case info.Size() == 0:
		return 0, fmt.Errorf("file is empty: %s", filePath)
	case info.Size() > maxFileSize:
		return 0, fmt.Errorf("file is too large to send (%d bytes, max %d)", info.Size(), maxFileSize)
	}
	up := uploader.NewUploader(c.api)
	inputFile, err := up.Upload(ctx, uploader.NewUpload(filepath.Base(filePath), f, info.Size()))
	if err != nil {
		return 0, err
	}
	var opts []styling.StyledTextOption
	if strings.TrimSpace(caption) != "" {
		opts = []styling.StyledTextOption{styling.Plain(caption)}
	}
	doc := message.UploadedDocument(inputFile, opts...).
		MIME(mimeForFile(filePath)).
		Filename(filepath.Base(filePath)).
		ForceFile(true)
	sender := message.NewSender(c.api)
	upd, err := sender.To(inputPeer).Media(ctx, doc)
	if err != nil {
		return 0, err
	}
	return extractSentMessageID(upd), nil
}

// mimeForFile picks a MIME type from the file extension. Unknown
// extensions fall back to a generic binary type, which Telegram
// accepts for any document.
func mimeForFile(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".webp":
		return "image/webp"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webm":
		return "video/webm"
	case ".mp4":
		return "video/mp4"
	case ".zip":
		return "application/zip"
	case ".pdf":
		return "application/pdf"
	case ".txt", ".md":
		return "text/plain"
	case ".json":
		return "application/json"
	default:
		return "application/octet-stream"
	}
}
