package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/telegram/downloader/fileref"
	"github.com/gotd/td/tg"
)

// Official media subfolders (single-chat export layout).
const (
	folderPhotos     = "photos"
	folderVideoFiles = "video_files"
	folderRoundVideo = "round_video_messages"
	folderAnimations = "animations"
	folderStickers   = "stickers"
	folderVoice      = "voice_messages"
	folderFiles      = "files"
	folderContacts   = "contacts"
)

// mediaAllowed reports whether a media category is selected in the
// export options. A nil Media map means all categories are included.
func (e *exporter) mediaAllowed(cat string) bool {
	if e.opts.Media == nil {
		return true
	}
	return e.opts.Media[cat]
}

// overLimit reports whether a file of size bytes exceeds the export
// size limit (0 = unlimited).
func (e *exporter) overLimit(size int64) bool {
	return e.opts.SizeLimit > 0 && size > e.opts.SizeLimit
}

// desktopDate formats a unix timestamp like the official media
// filenames do: DD-MM-YYYY_hh-mm-ss (exporter-local time).
func desktopDate(unix int64) string {
	return time.Unix(unix, 0).Format("02-01-2006_15-04-05")
}

// convertMedia fills the media fields of an ExportMessage: photo,
// file, thumbnail, media_type, mime_type, dimensions, duration,
// performer, contact, location, poll, invoice and game. Media files
// are downloaded into the official subfolders; a skipped file leaves
// the official warning string in place of the path.
func (e *exporter) convertMedia(ctx context.Context, msg *tg.Message, em *ExportMessage) error {
	media, ok := msg.GetMedia()
	if !ok {
		return nil
	}
	switch m := media.(type) {
	case *tg.MessageMediaPhoto:
		return e.convertPhoto(ctx, msg, m, em)
	case *tg.MessageMediaDocument:
		return e.convertDocument(ctx, msg, m, em)
	case *tg.MessageMediaContact:
		em.ContactInformation = &ExportContact{
			FirstName:   m.FirstName,
			LastName:    m.LastName,
			PhoneNumber: m.PhoneNumber,
		}
		return e.writeVCard(m, em)
	case *tg.MessageMediaGeo:
		if gp, ok := m.Geo.(*tg.GeoPoint); ok {
			em.LocationInformation = &ExportLocation{Latitude: gp.Lat, Longitude: gp.Long}
		}
	case *tg.MessageMediaVenue:
		if gp, ok := m.Geo.(*tg.GeoPoint); ok {
			em.LocationInformation = &ExportLocation{Latitude: gp.Lat, Longitude: gp.Long}
		}
		em.PlaceName = m.Title
		em.Address = m.Address
	case *tg.MessageMediaGame:
		em.GameTitle = m.Game.Title
		em.GameDescription = m.Game.Description
	case *tg.MessageMediaPoll:
		em.Poll = convertPoll(m)
	case *tg.MessageMediaInvoice:
		em.InvoiceInformation = &ExportInvoice{
			Title:            m.Title,
			Description:      m.Description,
			Amount:           m.TotalAmount,
			Currency:         m.Currency,
			ReceiptMessageID: m.ReceiptMsgID,
		}
	}
	return nil
}

// convertPoll converts a poll message to the official shape.
func convertPoll(m *tg.MessageMediaPoll) *ExportPoll {
	p := &ExportPoll{
		Question: m.Poll.Question.Text,
		Closed:   "false",
		Answers:  []ExportPollAnswer{},
	}
	if m.Poll.Closed {
		p.Closed = "true"
	}
	p.TotalVoters = m.Results.TotalVoters
	votes := map[string]ExportPollAnswer{}
	for _, r := range m.Results.Results {
		chosen := "false"
		if r.Chosen {
			chosen = "true"
		}
		votes[string(r.Option)] = ExportPollAnswer{Voters: r.Voters, Chosen: chosen}
	}
	for _, a := range m.Poll.Answers {
		pa, ok := a.(*tg.PollAnswer)
		if !ok {
			continue
		}
		ans := ExportPollAnswer{Text: pa.Text.Text, Chosen: "false"}
		if v, ok := votes[string(pa.Option)]; ok {
			ans.Voters = v.Voters
			ans.Chosen = v.Chosen
		}
		p.Answers = append(p.Answers, ans)
	}
	return p
}

// writeVCard writes a shared contact as a vCard file and records its
// relative path.
func (e *exporter) writeVCard(m *tg.MessageMediaContact, em *ExportMessage) error {
	n := e.nextCounter("contact")
	name := fmt.Sprintf("contact_%d.vcard", n)
	dir := filepath.Join(e.opts.OutDir, folderContacts)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fn := strings.TrimSpace(m.FirstName + " " + m.LastName)
	vcard := "BEGIN:VCARD\r\nVERSION:3.0\r\n" +
		"FN:" + fn + "\r\n" +
		"N:" + m.LastName + ";" + m.FirstName + ";;;\r\n" +
		"TEL;TYPE=CELL:" + m.PhoneNumber + "\r\n" +
		"END:VCARD\r\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(vcard), 0o600); err != nil {
		return err
	}
	em.ContactVCard = folderContacts + "/" + name
	e.mediaFiles++
	return nil
}

// nextCounter returns the next 1-based counter for a prefix.
func (e *exporter) nextCounter(prefix string) int {
	e.counters[prefix]++
	return e.counters[prefix]
}

// uniqueName returns name, or name with a (N) suffix before the
// extension when it was already used (the official sticker pattern).
func (e *exporter) uniqueName(name string) string {
	if !e.usedNames[name] {
		e.usedNames[name] = true
		return name
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		cand := fmt.Sprintf("%s(%d)%s", base, i, ext)
		if !e.usedNames[cand] {
			e.usedNames[cand] = true
			return cand
		}
	}
}

// convertPhoto downloads a photo message into photos/ and fills the
// message's photo, width and height.
func (e *exporter) convertPhoto(ctx context.Context, msg *tg.Message, m *tg.MessageMediaPhoto, em *ExportMessage) error {
	photo, ok := m.Photo.(*tg.Photo)
	if !ok {
		em.Photo = warnUnavailable
		e.mediaSkip++
		return nil
	}
	sizeType, w, h, ok := largestPhotoSize(photo)
	if !ok {
		em.Photo = warnUnavailable
		e.mediaSkip++
		return nil
	}
	if !e.mediaAllowed(mediaPhotos) {
		em.Photo = warnNotIncluded
		e.mediaSkip++
		return nil
	}
	if e.overLimit(photoSizeBytes(photo, sizeType)) {
		em.Photo = warnTooBig
		e.mediaSkip++
		return nil
	}
	dir := filepath.Join(e.opts.OutDir, folderPhotos)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	n := e.nextCounter("photo")
	base := fmt.Sprintf("photo_%d@%s", n, desktopDate(int64(msg.Date)))
	loc := &tg.InputPhotoFileLocation{
		ID:            photo.ID,
		AccessHash:    photo.AccessHash,
		FileReference: photo.FileReference,
		ThumbSize:     sizeType,
	}
	tmp := filepath.Join(dir, ".tmp-"+base)
	typ, err := e.c.downloadFileLocation(ctx, loc, fileref.Message(e.c.api, e.peer, msg.ID, loc), tmp)
	if err != nil {
		em.Photo = warnUnavailable
		e.mediaSkip++
		return nil
	}
	ext := photoExt(typ)
	name := base + "." + ext
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	em.Photo = folderPhotos + "/" + name
	em.Width = strconv.Itoa(w)
	em.Height = strconv.Itoa(h)
	e.mediaFiles++
	// Thumbnail: largest size at most 320px wide, else the smallest.
	if thumbType, ok := thumbPhotoSize(photo); ok && thumbType != sizeType {
		thumbLoc := &tg.InputPhotoFileLocation{
			ID:            photo.ID,
			AccessHash:    photo.AccessHash,
			FileReference: photo.FileReference,
			ThumbSize:     thumbType,
		}
		thumbName := base + "_thumb.jpg"
		if _, err := e.c.downloadFileLocation(ctx, thumbLoc, fileref.Message(e.c.api, e.peer, msg.ID, thumbLoc), filepath.Join(dir, thumbName)); err == nil {
			em.Thumbnail = folderPhotos + "/" + thumbName
			e.mediaFiles++
		}
	}
	return nil
}

// photoSizeBytes returns the byte size of a photo size type.
func photoSizeBytes(photo *tg.Photo, typ string) int64 {
	for _, s := range photo.Sizes {
		switch v := s.(type) {
		case *tg.PhotoSize:
			if v.Type == typ {
				return int64(v.Size)
			}
		case *tg.PhotoSizeProgressive:
			if v.Type == typ && len(v.Sizes) > 0 {
				return int64(v.Sizes[len(v.Sizes)-1])
			}
		}
	}
	return 0
}

// largestSize picks the largest size (by pixels) of a size list.
func largestSize(sizes []tg.PhotoSizeClass) (typ string, w, h int, ok bool) {
	best := -1
	for _, s := range sizes {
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

// thumbPhotoSize picks the thumbnail size for a photo: the largest
// size at most 320px wide, else the smallest available size.
func thumbPhotoSize(photo *tg.Photo) (string, bool) {
	var best string
	bestW := -1
	var smallest string
	smallW := 1 << 30
	for _, s := range photo.Sizes {
		var t string
		var w int
		switch v := s.(type) {
		case *tg.PhotoSize:
			t, w = v.Type, v.W
		case *tg.PhotoSizeProgressive:
			t, w = v.Type, v.W
		default:
			continue
		}
		if w <= 320 && w > bestW {
			best, bestW = t, w
		}
		if w < smallW {
			smallest, smallW = t, w
		}
	}
	if best != "" {
		return best, true
	}
	return smallest, smallest != ""
}

// docKind describes a document's official classification.
type docKind struct {
	category  string // media option category
	mediaType string // official media_type ("" for plain files/photos)
	folder    string
	prefix    string // filename prefix for dated names
}

// classifyDocument maps a document to its official kind from its
// attributes.
func classifyDocument(doc *tg.Document) docKind {
	var video *tg.DocumentAttributeVideo
	var audio *tg.DocumentAttributeAudio
	var filename string
	var sticker *tg.DocumentAttributeSticker
	var animated bool
	var imgSize *tg.DocumentAttributeImageSize
	for _, a := range doc.Attributes {
		switch v := a.(type) {
		case *tg.DocumentAttributeVideo:
			video = v
		case *tg.DocumentAttributeAudio:
			audio = v
		case *tg.DocumentAttributeFilename:
			filename = v.FileName
		case *tg.DocumentAttributeSticker:
			sticker = v
		case *tg.DocumentAttributeAnimated:
			animated = true
		case *tg.DocumentAttributeImageSize:
			imgSize = v
		}
	}
	_ = imgSize
	if sticker != nil {
		return docKind{category: mediaStickers, mediaType: "sticker", folder: folderStickers, prefix: "sticker"}
	}
	if video != nil && video.RoundMessage {
		return docKind{category: mediaRound, mediaType: "video_message", folder: folderRoundVideo, prefix: "file"}
	}
	if video != nil {
		return docKind{category: mediaVideos, mediaType: "video_file", folder: folderVideoFiles, prefix: "video"}
	}
	if audio != nil && audio.Voice {
		return docKind{category: mediaVoice, mediaType: "voice_message", folder: folderVoice, prefix: "audio"}
	}
	if audio != nil {
		return docKind{category: mediaFiles, mediaType: "audio_file", folder: folderFiles, prefix: "file"}
	}
	if animated {
		return docKind{category: mediaGIFs, mediaType: "animation", folder: folderAnimations, prefix: "animation"}
	}
	_ = filename
	return docKind{category: mediaFiles, mediaType: "", folder: folderFiles, prefix: "file"}
}

// convertDocument downloads a document message into its official
// folder and fills the message's file, thumbnail and media fields.
func (e *exporter) convertDocument(ctx context.Context, msg *tg.Message, m *tg.MessageMediaDocument, em *ExportMessage) error {
	doc, ok := m.Document.(*tg.Document)
	if !ok {
		em.File = warnUnavailable
		e.mediaSkip++
		return nil
	}
	kind := classifyDocument(doc)
	if !e.mediaAllowed(kind.category) {
		em.File = warnNotIncluded
		e.mediaSkip++
		return nil
	}
	if e.overLimit(doc.Size) {
		em.File = warnTooBig
		e.mediaSkip++
		return nil
	}
	dir := filepath.Join(e.opts.OutDir, kind.folder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	name := e.documentName(doc, kind, msg)
	loc := &tg.InputDocumentFileLocation{
		ID:            doc.ID,
		AccessHash:    doc.AccessHash,
		FileReference: doc.FileReference,
		ThumbSize:     "",
	}
	tmp := filepath.Join(dir, ".tmp-"+name)
	if _, err := e.c.downloadFileLocation(ctx, loc, fileref.Message(e.c.api, e.peer, msg.ID, loc), tmp); err != nil {
		em.File = warnUnavailable
		e.mediaSkip++
		return nil
	}
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	em.File = kind.folder + "/" + name
	em.MimeType = doc.MimeType
	if kind.mediaType == "sticker" {
		// The official schema carries no mime type for stickers.
		em.MimeType = ""
	}
	em.MediaType = kind.mediaType
	e.mediaFiles++
	e.fillDocumentAttrs(doc, kind, em)
	// Thumbnail for video-like and file media (largest thumb).
	if thumbType, _, _, ok := largestSize(doc.Thumbs); ok {
		thumbLoc := &tg.InputDocumentFileLocation{
			ID:            doc.ID,
			AccessHash:    doc.AccessHash,
			FileReference: doc.FileReference,
			ThumbSize:     thumbType,
		}
		thumbName := name + "_thumb.jpg"
		if _, err := e.c.downloadFileLocation(ctx, thumbLoc, fileref.Message(e.c.api, e.peer, msg.ID, thumbLoc), filepath.Join(dir, thumbName)); err == nil {
			em.Thumbnail = kind.folder + "/" + thumbName
			e.mediaFiles++
		}
	}
	return nil
}

// documentName picks the official filename for a document.
func (e *exporter) documentName(doc *tg.Document, kind docKind, msg *tg.Message) string {
	date := desktopDate(int64(msg.Date))
	// Stickers use the official base names with (N) dedup.
	if kind.category == mediaStickers {
		if doc.MimeType == "application/x-tgs" {
			return e.uniqueName("AnimatedSticker.tgs")
		}
		return e.uniqueName("sticker.webp")
	}
	// Plain files keep their original filename.
	if kind.category == mediaFiles && kind.mediaType == "" {
		for _, a := range doc.Attributes {
			if fn, ok := a.(*tg.DocumentAttributeFilename); ok && strings.TrimSpace(fn.FileName) != "" {
				return e.uniqueName(fn.FileName)
			}
		}
	}
	if kind.category == mediaFiles && kind.mediaType == "audio_file" {
		for _, a := range doc.Attributes {
			if fn, ok := a.(*tg.DocumentAttributeFilename); ok && strings.TrimSpace(fn.FileName) != "" {
				return e.uniqueName(fn.FileName)
			}
		}
	}
	n := e.nextCounter(kind.prefix)
	return fmt.Sprintf("%s_%d@%s.%s", kind.prefix, n, date, extForDocument(doc, kind))
}

// extForDocument picks a file extension for a document.
func extForDocument(doc *tg.Document, kind docKind) string {
	switch doc.MimeType {
	case "video/mp4":
		return "mp4"
	case "video/webm":
		return "webm"
	case "audio/ogg", "audio/opus":
		return "ogg"
	case "audio/mpeg":
		return "mp3"
	case "audio/mp4":
		return "m4a"
	case "image/jpeg":
		return "jpg"
	case "image/png":
		return "png"
	case "image/webp":
		return "webp"
	case "image/gif":
		return "gif"
	case "application/x-tgs":
		return "tgs"
	case "application/pdf":
		return "pdf"
	}
	for _, a := range doc.Attributes {
		if fn, ok := a.(*tg.DocumentAttributeFilename); ok {
			if ext := strings.TrimPrefix(filepath.Ext(fn.FileName), "."); ext != "" {
				return ext
			}
		}
	}
	if kind.category == mediaVideos || kind.category == mediaRound || kind.category == mediaGIFs {
		return "mp4"
	}
	if kind.category == mediaVoice {
		return "ogg"
	}
	return "bin"
}

// fillDocumentAttrs fills width, height, duration and performer from
// a document's attributes.
func (e *exporter) fillDocumentAttrs(doc *tg.Document, kind docKind, em *ExportMessage) {
	for _, a := range doc.Attributes {
		switch v := a.(type) {
		case *tg.DocumentAttributeVideo:
			if v.W > 0 {
				em.Width = strconv.Itoa(v.W)
			}
			if v.H > 0 {
				em.Height = strconv.Itoa(v.H)
			}
			if v.Duration > 0 {
				em.DurationSeconds = int(v.Duration)
			}
		case *tg.DocumentAttributeAudio:
			if v.Duration > 0 {
				em.DurationSeconds = v.Duration
			}
			if v.Performer != "" {
				em.Performer = v.Performer
			}
			if v.Title != "" && kind.mediaType == "audio_file" {
				em.Title = v.Title
			}
		case *tg.DocumentAttributeSticker:
			em.StickerEmoji = v.Alt
		case *tg.DocumentAttributeImageSize:
			if v.W > 0 {
				em.Width = strconv.Itoa(v.W)
			}
			if v.H > 0 {
				em.Height = strconv.Itoa(v.H)
			}
		}
	}
}
