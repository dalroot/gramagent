package client

import (
	"fmt"
	"strings"

	"github.com/gotd/td/tg"
)

// parseMedia describes a message's media attachment for a read: the
// kind plus every field that kind reports, so a photo/poll/webpage
// message never reads as an empty shell. It returns nil for no media
// (and for the explicit empty-media marker).
func parseMedia(media tg.MessageMediaClass) *MediaInfo {
	switch m := media.(type) {
	case *tg.MessageMediaEmpty:
		return nil
	case *tg.MessageMediaPhoto:
		info := &MediaInfo{Kind: "photo", Spoiler: m.Spoiler, TTLSeconds: m.TTLSeconds}
		if photo, ok := m.Photo.(*tg.Photo); ok {
			if _, w, h, ok := largestPhotoSize(photo); ok {
				info.Width, info.Height = w, h
			}
			for _, s := range photo.Sizes {
				switch v := s.(type) {
				case *tg.PhotoSize:
					info.PhotoSizes = append(info.PhotoSizes, v.Type)
				case *tg.PhotoSizeProgressive:
					info.PhotoSizes = append(info.PhotoSizes, v.Type)
				case *tg.PhotoCachedSize:
					info.PhotoSizes = append(info.PhotoSizes, v.Type)
				case *tg.PhotoPathSize:
					info.PhotoSizes = append(info.PhotoSizes, v.Type)
				}
			}
		}
		return info
	case *tg.MessageMediaDocument:
		info := &MediaInfo{Kind: "document", Spoiler: m.Spoiler, TTLSeconds: m.TTLSeconds}
		doc, ok := m.Document.(*tg.Document)
		if !ok {
			return info
		}
		info.MimeType = doc.MimeType
		info.SizeBytes = doc.Size
		kind := classifyDocument(doc)
		switch kind.mediaType {
		case "video_file":
			info.Kind = "video"
		case "video_message":
			info.Kind = "video_message"
			info.Round = true
		case "voice_message":
			info.Kind = "voice"
			info.Voice = true
		case "audio_file":
			info.Kind = "audio"
		case "sticker":
			info.Kind = "sticker"
		case "animation":
			info.Kind = "animation"
		}
		for _, a := range doc.Attributes {
			switch v := a.(type) {
			case *tg.DocumentAttributeFilename:
				info.FileName = v.FileName
			case *tg.DocumentAttributeVideo:
				info.Width, info.Height = v.W, v.H
				info.DurationSec = int(v.Duration)
				info.Round = v.RoundMessage
			case *tg.DocumentAttributeAudio:
				info.DurationSec = v.Duration
				info.Title = v.Title
				info.Performer = v.Performer
				info.Voice = v.Voice
			case *tg.DocumentAttributeSticker:
				info.StickerAlt = v.Alt
			case *tg.DocumentAttributeImageSize:
				info.Width, info.Height = v.W, v.H
			}
		}
		return info
	case *tg.MessageMediaWebPage:
		info := &MediaInfo{Kind: "webpage"}
		if page, ok := m.Webpage.(*tg.WebPage); ok {
			info.URL = page.URL
			info.SiteName = page.SiteName
			info.Title = page.Title
			info.Description = page.Description
			info.Author = page.Author
		}
		return info
	case *tg.MessageMediaGeo:
		info := &MediaInfo{Kind: "geo"}
		if gp, ok := m.Geo.(*tg.GeoPoint); ok {
			info.Latitude, info.Longitude = gp.Lat, gp.Long
		}
		return info
	case *tg.MessageMediaGeoLive:
		info := &MediaInfo{Kind: "geo_live", DurationSec: m.Period}
		if gp, ok := m.Geo.(*tg.GeoPoint); ok {
			info.Latitude, info.Longitude = gp.Lat, gp.Long
		}
		return info
	case *tg.MessageMediaVenue:
		info := &MediaInfo{Kind: "venue", PlaceTitle: m.Title, Address: m.Address}
		if gp, ok := m.Geo.(*tg.GeoPoint); ok {
			info.Latitude, info.Longitude = gp.Lat, gp.Long
		}
		return info
	case *tg.MessageMediaContact:
		return &MediaInfo{
			Kind:          "contact",
			ContactName:   strings.TrimSpace(m.FirstName + " " + m.LastName),
			ContactPhone:  m.PhoneNumber,
			ContactUserID: m.UserID,
		}
	case *tg.MessageMediaPoll:
		info := &MediaInfo{Kind: "poll", Question: m.Poll.Question.Text, TotalVoters: m.Results.TotalVoters}
		for _, a := range m.Poll.Answers {
			if ans, ok := a.(*tg.PollAnswer); ok {
				info.Options = append(info.Options, ans.Text.Text)
			}
		}
		return info
	case *tg.MessageMediaGame:
		return &MediaInfo{Kind: "game", Title: m.Game.Title, Description: m.Game.Description}
	case *tg.MessageMediaInvoice:
		return &MediaInfo{Kind: "invoice", Title: m.Title, Description: m.Description}
	case *tg.MessageMediaDice:
		return &MediaInfo{Kind: "dice", DiceEmoticon: m.Emoticon, DiceValue: m.Value}
	case *tg.MessageMediaStory:
		return &MediaInfo{Kind: "story", StoryID: m.ID, StoryPeerID: peerIDNum(m.Peer)}
	case *tg.MessageMediaPaidMedia:
		return &MediaInfo{Kind: "paid_media", StarsAmount: m.StarsAmount, MediaCount: len(m.ExtendedMedia)}
	case *tg.MessageMediaUnsupported:
		return &MediaInfo{Kind: "unsupported"}
	default:
		return &MediaInfo{Kind: fmt.Sprintf("%T", media)}
	}
}

// parseEntities flattens message entities to type/offset/length plus
// the payload a reader needs (link URL, mentioned user, code language).
func parseEntities(entities []tg.MessageEntityClass) []Entity {
	if len(entities) == 0 {
		return nil
	}
	out := make([]Entity, 0, len(entities))
	for _, e := range entities {
		ent := Entity{Offset: entityOffset(e), Length: entityLength(e)}
		switch v := e.(type) {
		case *tg.MessageEntityMention:
			ent.Type = "mention"
		case *tg.MessageEntityHashtag:
			ent.Type = "hashtag"
		case *tg.MessageEntityBotCommand:
			ent.Type = "bot_command"
		case *tg.MessageEntityURL:
			ent.Type = "url"
		case *tg.MessageEntityEmail:
			ent.Type = "email"
		case *tg.MessageEntityBold:
			ent.Type = "bold"
		case *tg.MessageEntityItalic:
			ent.Type = "italic"
		case *tg.MessageEntityCode:
			ent.Type = "code"
		case *tg.MessageEntityPre:
			ent.Type = "pre"
			ent.Language = v.Language
		case *tg.MessageEntityTextURL:
			ent.Type = "text_url"
			ent.URL = v.URL
		case *tg.MessageEntityMentionName:
			ent.Type = "mention_name"
			ent.UserID = v.UserID
		case *tg.MessageEntityPhone:
			ent.Type = "phone"
		case *tg.MessageEntityCashtag:
			ent.Type = "cashtag"
		case *tg.MessageEntityUnderline:
			ent.Type = "underline"
		case *tg.MessageEntityStrike:
			ent.Type = "strike"
		case *tg.MessageEntityBlockquote:
			ent.Type = "blockquote"
		case *tg.MessageEntitySpoiler:
			ent.Type = "spoiler"
		case *tg.MessageEntityCustomEmoji:
			ent.Type = "custom_emoji"
			ent.UserID = v.DocumentID
		case *tg.MessageEntityBankCard:
			ent.Type = "bank_card"
		default:
			ent.Type = fmt.Sprintf("%T", e)
		}
		out = append(out, ent)
	}
	return out
}

// parseForward describes a forwarded message's origin, or nil.
func parseForward(msg *tg.Message) *ForwardInfo {
	fwd, ok := msg.GetFwdFrom()
	if !ok {
		return nil
	}
	info := &ForwardInfo{
		FromID:      peerIDNum(fwd.FromID),
		FromName:    fwd.FromName,
		Date:        int64(fwd.Date),
		ChannelPost: fwd.ChannelPost,
		PostAuthor:  fwd.PostAuthor,
	}
	if fwd.SavedFromPeer != nil {
		info.SavedFromID = peerIDNum(fwd.SavedFromPeer)
		info.SavedFromMsg = fwd.SavedFromMsgID
	}
	return info
}

// parseReactions flattens reaction counts, or nil when there are none.
func parseReactions(r tg.MessageReactions) []ReactionInfo {
	if len(r.Results) == 0 {
		return nil
	}
	out := make([]ReactionInfo, 0, len(r.Results))
	for _, rc := range r.Results {
		info := ReactionInfo{Count: rc.Count, Chosen: rc.ChosenOrder > 0}
		switch v := rc.Reaction.(type) {
		case *tg.ReactionEmoji:
			info.Emoticon = v.Emoticon
		case *tg.ReactionCustomEmoji:
			info.CustomEmojiID = v.DocumentID
		case *tg.ReactionPaid:
			info.Paid = true
		}
		out = append(out, info)
	}
	return out
}

// parseRichMessage flattens a rich (Instant-View style) message to
// text. Bots that send rich messages carry their words in blocks, not
// in the plain Message field, so without this a read comes back empty.
func parseRichMessage(msg *tg.Message) *RichInfo {
	rich, ok := msg.GetRichMessage()
	if !ok || len(rich.Blocks) == 0 {
		return nil
	}
	var lines []string
	for _, b := range rich.Blocks {
		if t := strings.TrimSpace(pageBlockText(b)); t != "" {
			lines = append(lines, t)
		}
	}
	return &RichInfo{
		Text:      strings.Join(lines, "\n"),
		Blocks:    len(rich.Blocks),
		Photos:    len(rich.Photos),
		Documents: len(rich.Documents),
	}
}

// pageBlockText extracts the readable text of one rich-message block,
// recursing into containers and marking media blocks.
func pageBlockText(b tg.PageBlockClass) string {
	switch v := b.(type) {
	case *tg.PageBlockTitle:
		return richTextString(v.Text)
	case *tg.PageBlockSubtitle:
		return richTextString(v.Text)
	case *tg.PageBlockHeader:
		return richTextString(v.Text)
	case *tg.PageBlockSubheader:
		return richTextString(v.Text)
	case *tg.PageBlockKicker:
		return richTextString(v.Text)
	case *tg.PageBlockParagraph:
		return richTextString(v.Text)
	case *tg.PageBlockPreformatted:
		return richTextString(v.Text)
	case *tg.PageBlockFooter:
		return richTextString(v.Text)
	case *tg.PageBlockBlockquote:
		return joinNonEmpty(richTextString(v.Text), richTextString(v.Caption))
	case *tg.PageBlockPullquote:
		return joinNonEmpty(richTextString(v.Text), richTextString(v.Caption))
	case *tg.PageBlockPhoto:
		return joinNonEmpty("[photo]", captionText(v.Caption))
	case *tg.PageBlockVideo:
		return joinNonEmpty("[video]", captionText(v.Caption))
	case *tg.PageBlockAudio:
		return joinNonEmpty("[audio]", captionText(v.Caption))
	case *tg.PageBlockMap:
		return joinNonEmpty("[map]", captionText(v.Caption))
	case *tg.PageBlockCover:
		return pageBlockText(v.Cover)
	case *tg.PageBlockList:
		var lines []string
		for _, item := range v.Items {
			switch it := item.(type) {
			case *tg.PageListItemText:
				lines = append(lines, "- "+richTextString(it.Text))
			case *tg.PageListItemBlocks:
				for _, inner := range it.Blocks {
					lines = append(lines, pageBlockText(inner))
				}
			}
		}
		return strings.Join(lines, "\n")
	case *tg.PageBlockOrderedList:
		var lines []string
		for _, item := range v.Items {
			switch it := item.(type) {
			case *tg.PageListOrderedItemText:
				lines = append(lines, strings.TrimSpace(it.Num+" "+richTextString(it.Text)))
			case *tg.PageListOrderedItemBlocks:
				for _, inner := range it.Blocks {
					lines = append(lines, pageBlockText(inner))
				}
			}
		}
		return strings.Join(lines, "\n")
	case *tg.PageBlockDetails:
		var lines []string
		lines = append(lines, richTextString(v.Title))
		for _, inner := range v.Blocks {
			lines = append(lines, pageBlockText(inner))
		}
		return strings.Join(lines, "\n")
	case *tg.PageBlockCollage:
		var lines []string
		for _, inner := range v.Items {
			lines = append(lines, pageBlockText(inner))
		}
		lines = append(lines, captionText(v.Caption))
		return strings.Join(lines, "\n")
	case *tg.PageBlockSlideshow:
		var lines []string
		for _, inner := range v.Items {
			lines = append(lines, pageBlockText(inner))
		}
		lines = append(lines, captionText(v.Caption))
		return strings.Join(lines, "\n")
	case *tg.PageBlockTable:
		var lines []string
		if t := richTextString(v.Title); t != "" {
			lines = append(lines, t)
		}
		for _, row := range v.Rows {
			var cells []string
			for _, cell := range row.Cells {
				if cell.Text != nil {
					cells = append(cells, richTextString(cell.Text))
				}
			}
			lines = append(lines, strings.Join(cells, " | "))
		}
		return strings.Join(lines, "\n")
	case *tg.PageBlockEmbed:
		return joinNonEmpty(v.URL, captionText(v.Caption))
	case *tg.PageBlockEmbedPost:
		var lines []string
		for _, inner := range v.Blocks {
			lines = append(lines, pageBlockText(inner))
		}
		lines = append(lines, captionText(v.Caption))
		return strings.Join(lines, "\n")
	case *tg.PageBlockRelatedArticles:
		return richTextString(v.Title)
	case *tg.PageBlockAuthorDate:
		return richTextString(v.Author)
	default:
		return ""
	}
}

// captionText renders a block caption (text plus credit).
func captionText(c tg.PageCaption) string {
	return joinNonEmpty(richTextString(c.Text), richTextString(c.Credit))
}

// joinNonEmpty joins the non-empty parts with a space.
func joinNonEmpty(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			kept = append(kept, strings.TrimSpace(p))
		}
	}
	return strings.Join(kept, " ")
}

// richTextString flattens a rich-text tree to its plain words.
func richTextString(rt tg.RichTextClass) string {
	switch v := rt.(type) {
	case nil:
		return ""
	case *tg.TextEmpty:
		return ""
	case *tg.TextPlain:
		return v.Text
	case *tg.TextConcat:
		var sb strings.Builder
		for _, inner := range v.Texts {
			sb.WriteString(richTextString(inner))
		}
		return sb.String()
	case *tg.TextBold:
		return richTextString(v.Text)
	case *tg.TextItalic:
		return richTextString(v.Text)
	case *tg.TextUnderline:
		return richTextString(v.Text)
	case *tg.TextStrike:
		return richTextString(v.Text)
	case *tg.TextFixed:
		return richTextString(v.Text)
	case *tg.TextAutoURL:
		return richTextString(v.Text)
	case *tg.TextAutoEmail:
		return richTextString(v.Text)
	case *tg.TextAutoPhone:
		return richTextString(v.Text)
	case *tg.TextBankCard:
		return richTextString(v.Text)
	case *tg.TextTonAddress:
		return richTextString(v.Text)
	case *tg.TextButton:
		return richTextString(v.Text)
	case *tg.TextDate:
		return richTextString(v.Text)
	case *tg.TextSpoiler:
		return richTextString(v.Text)
	case *tg.TextMarked:
		return richTextString(v.Text)
	case *tg.TextSubscript:
		return richTextString(v.Text)
	case *tg.TextSuperscript:
		return richTextString(v.Text)
	case *tg.TextURL:
		return richTextString(v.Text)
	case *tg.TextEmail:
		return richTextString(v.Text)
	case *tg.TextMention:
		return richTextString(v.Text)
	case *tg.TextMentionName:
		return richTextString(v.Text)
	case *tg.TextHashtag:
		return richTextString(v.Text)
	case *tg.TextCashtag:
		return richTextString(v.Text)
	case *tg.TextBotCommand:
		return richTextString(v.Text)
	case *tg.TextPhone:
		return richTextString(v.Text)
	case *tg.TextAnchor:
		return richTextString(v.Text)
	case *tg.TextMath:
		return v.Source
	case *tg.TextCustomEmoji:
		return v.Alt
	case *tg.TextImage:
		return "[image]"
	case *tg.TextDiff:
		return richTextString(v.Text)
	default:
		return ""
	}
}
