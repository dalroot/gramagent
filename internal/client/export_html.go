package client

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// messagesPerHTMLFile is the official pagination size.
const messagesPerHTMLFile = 1000

// writeHTML renders messages.html (+ messages2.html, ...) and the
// stylesheet for an exported chat, following the structure of the
// Telegram Desktop generator (export_output_html.cpp).
func (e *exporter) writeHTML(chat ExportChat, outPath string) error {
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(filepath.Join(dir, "css"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "css", "style.css"), []byte(exportCSS), 0o644); err != nil {
		return err
	}
	// Message id -> page index, for reply links.
	pageOf := map[int]int{}
	pages := [][]ExportMessage{}
	for i, m := range chat.Messages {
		if i%messagesPerHTMLFile == 0 {
			pages = append(pages, []ExportMessage{})
		}
		pages[len(pages)-1] = append(pages[len(pages)-1], m)
		pageOf[m.ID] = len(pages) - 1
	}
	if len(pages) == 0 {
		pages = [][]ExportMessage{{}}
	}
	for pi, page := range pages {
		name := "messages.html"
		if pi > 0 {
			name = fmt.Sprintf("messages%d.html", pi+1)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(e.renderHTMLPage(chat, page, pi, len(pages), pageOf)), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// renderHTMLPage renders one paginated HTML file.
func (e *exporter) renderHTMLPage(chat ExportChat, page []ExportMessage, pageIdx, pageCount int, pageOf map[int]int) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html>\n<head>\n<meta charset=\"utf-8\" />\n")
	b.WriteString("<title>" + html.EscapeString(chat.Name) + "</title>\n")
	b.WriteString("<link rel=\"stylesheet\" href=\"css/style.css\" />\n")
	b.WriteString("<script>\n" + exportJS + "\n</script>\n")
	b.WriteString("</head>\n<body>\n")
	b.WriteString("<div class=\"page_wrap\">\n")
	b.WriteString("<div class=\"page_header\"><div class=\"content\"><div class=\"text bold\">" + html.EscapeString(chat.Name) + "</div></div></div>\n")
	b.WriteString("<div class=\"page_body chat_page\">\n")
	b.WriteString("<div class=\"history\">\n")
	divider := 0
	var prev *ExportMessage
	for i := range page {
		m := &page[i]
		// Date divider at the start of a new calendar day.
		day := time.Unix(m.dateUnix(), 0).Format("2006-01-02")
		if i == 0 || time.Unix(prev.dateUnix(), 0).Format("2006-01-02") != day {
			divider--
			b.WriteString("<div class=\"message service\" id=\"message" + strconv.Itoa(divider) + "\">\n")
			b.WriteString(" <div class=\"body details\">\n")
			b.WriteString("  " + time.Unix(m.dateUnix(), 0).Format("2 January 2006") + "\n")
			b.WriteString(" </div>\n</div>\n")
		}
		if m.Type == "service" {
			b.WriteString(e.renderServiceHTML(m))
			prev = nil // a service message breaks the join chain
			continue
		}
		joined := prev != nil && e.joinable(prev, m)
		b.WriteString(e.renderMessageHTML(m, joined, pageOf, pageIdx))
		prev = m
	}
	b.WriteString("</div>\n") // history
	// Pagination.
	if pageCount > 1 {
		b.WriteString("<div class=\"pagination\">\n")
		if pageIdx > 0 {
			prevName := "messages.html"
			if pageIdx > 1 {
				prevName = fmt.Sprintf("messages%d.html", pageIdx)
			}
			b.WriteString("<a class=\"pagination block_link\" href=\"" + prevName + "\">Previous messages</a>\n")
		}
		if pageIdx < pageCount-1 {
			nextName := fmt.Sprintf("messages%d.html", pageIdx+2)
			b.WriteString("<a class=\"pagination block_link\" href=\"" + nextName + "\">Next messages</a>\n")
		}
		b.WriteString("</div>\n")
	}
	b.WriteString("</div>\n</div>\n</body>\n</html>\n")
	return b.String()
}

// dateUnix returns the message's unix date.
func (m *ExportMessage) dateUnix() int64 {
	u, _ := strconv.ParseInt(m.DateUnixtime, 10, 64)
	return u
}

// joinable reports whether m joins to prev in the HTML view: same
// sender, same bot, same calendar day, identical forwarded state and
// within 900 seconds (1 second when forwarded).
func (e *exporter) joinable(prev, m *ExportMessage) bool {
	if prev.FromID != m.FromID || prev.ViaBot != m.ViaBot {
		return false
	}
	if time.Unix(prev.dateUnix(), 0).Format("2006-01-02") != time.Unix(m.dateUnix(), 0).Format("2006-01-02") {
		return false
	}
	if (prev.ForwardedFrom != "") != (m.ForwardedFrom != "") {
		return false
	}
	limit := int64(900)
	if m.ForwardedFrom != "" {
		limit = 1
	}
	return m.dateUnix()-prev.dateUnix() <= limit
}

// renderMessageHTML renders one normal message div.
func (e *exporter) renderMessageHTML(m *ExportMessage, joined bool, pageOf map[int]int, pageIdx int) string {
	var b strings.Builder
	cls := "message default clearfix"
	if joined {
		cls += " joined"
	}
	b.WriteString("<div class=\"" + cls + "\" id=\"message" + strconv.Itoa(m.ID) + "\">\n")
	if !joined {
		b.WriteString(" <div class=\"pull_left userpic_wrap\">\n")
		b.WriteString("  <div class=\"userpic\" style=\"background-color: " + senderColor(m.FromID) + "\">\n")
		b.WriteString("   <div class=\"initials\" style=\"line-height: 42px\">" + html.EscapeString(initials(m.From)) + "</div>\n")
		b.WriteString("  </div>\n </div>\n")
	}
	b.WriteString(" <div class=\"body\">\n")
	b.WriteString("  <div class=\"pull_right date details\" title=\"" + html.EscapeString(fullTimestamp(m.dateUnix())) + "\">" + time.Unix(m.dateUnix(), 0).Format("15:04") + "</div>\n")
	if !joined {
		b.WriteString("  <div class=\"from_name\">\n   " + html.EscapeString(m.From) + "\n  </div>\n")
	}
	if m.ReplyToMessageID != 0 {
		b.WriteString("  <div class=\"reply_to details\">\n   In reply to " + e.replyLink(m.ReplyToMessageID, pageOf, pageIdx) + "\n  </div>\n")
	}
	if m.ForwardedFrom != "" {
		b.WriteString("  <div class=\"pull_left forwarded userpic_wrap\">\n")
		b.WriteString("   <div class=\"userpic\" style=\"background-color: " + senderColor(m.ForwardedFrom) + "\">\n")
		b.WriteString("    <div class=\"initials\" style=\"line-height: 42px\">" + html.EscapeString(initials(m.ForwardedFrom)) + "</div>\n")
		b.WriteString("   </div>\n  </div>\n")
		b.WriteString("  <div class=\"forwarded body\">\n")
		b.WriteString("   <div class=\"from_name\">\n    " + html.EscapeString(m.ForwardedFrom))
		if fwdDate := forwardedDate(m); fwdDate > 0 {
			b.WriteString(" <span class=\"date details\" title=\"" + html.EscapeString(fullTimestamp(fwdDate)) + "\"> " + isoDate(fwdDate) + "</span>")
		}
		b.WriteString("\n   </div>\n")
		b.WriteString(e.renderContentHTML(m))
		b.WriteString("  </div>\n")
	} else {
		b.WriteString(e.renderContentHTML(m))
	}
	b.WriteString(" </div>\n</div>\n")
	return b.String()
}

// forwardedDate returns the original date of a forwarded message.
// The JSON model does not carry it separately, so the message date is
// used (the forwarded block's own date is the posting date).
func forwardedDate(m *ExportMessage) int64 {
	return m.dateUnix()
}

// renderContentHTML renders a message's text and media blocks.
func (e *exporter) renderContentHTML(m *ExportMessage) string {
	var b strings.Builder
	if media := e.renderMediaHTML(m); media != "" {
		b.WriteString(media)
	}
	text := entitiesToHTML(m.TextEntities)
	if text != "" {
		b.WriteString("  <div class=\"text\">\n   " + text + "\n  </div>\n")
	}
	return b.String()
}

// renderMediaHTML renders a message's media block.
func (e *exporter) renderMediaHTML(m *ExportMessage) string {
	// Photo with a file: linked thumbnail image.
	if m.Photo != "" && !isWarning(m.Photo) {
		src := m.Photo
		if m.Thumbnail != "" {
			src = m.Thumbnail
		}
		w, h := scaledThumb(m.Width, m.Height)
		return "  <div class=\"media_wrap clearfix\">\n" +
			"   <a class=\"photo_wrap clearfix pull_left\" href=\"" + html.EscapeString(m.Photo) + "\">\n" +
			"    <img class=\"photo\" src=\"" + html.EscapeString(src) + "\" style=\"width: " + strconv.Itoa(w) + "px; height: " + strconv.Itoa(h) + "px\"/>\n" +
			"   </a>\n  </div>\n"
	}
	// Document / generic file with a thumbnail: linked image.
	if m.File != "" && !isWarning(m.File) {
		if m.Thumbnail != "" {
			w, h := scaledThumb(m.Width, m.Height)
			return "  <div class=\"media_wrap clearfix\">\n" +
				"   <a class=\"photo_wrap clearfix pull_left\" href=\"" + html.EscapeString(m.File) + "\">\n" +
				"    <img class=\"photo\" src=\"" + html.EscapeString(m.Thumbnail) + "\" style=\"width: " + strconv.Itoa(w) + "px; height: " + strconv.Itoa(h) + "px\"/>\n" +
				"   </a>\n  </div>\n"
		}
		return genericMediaBlock(mediaTitle(m), mediaDescription(m))
	}
	// Skipped or unavailable media: generic block with the warning.
	if m.Photo != "" || m.File != "" {
		warn := m.Photo
		if warn == "" {
			warn = m.File
		}
		return genericMediaBlock(mediaTitle(m), warn)
	}
	return ""
}

// genericMediaBlock renders the generic media_file block.
func genericMediaBlock(title, description string) string {
	return "  <div class=\"media_wrap clearfix\">\n" +
		"   <div class=\"media clearfix pull_left media_file\">\n" +
		"    <div class=\"fill pull_left\"></div>\n" +
		"    <div class=\"body\">\n" +
		"     <div class=\"title bold\">" + html.EscapeString(title) + "</div>\n" +
		"     <div class=\"description\">" + html.EscapeString(description) + "</div>\n" +
		"    </div>\n" +
		"   </div>\n  </div>\n"
}

// mediaTitle picks the title for a generic media block.
func mediaTitle(m *ExportMessage) string {
	if m.Title != "" {
		return m.Title
	}
	if m.File != "" {
		if base := filepath.Base(m.File); base != "." && base != "/" {
			return base
		}
	}
	switch m.MediaType {
	case "voice_message":
		return "Voice message"
	case "video_message":
		return "Video message"
	case "video_file":
		return "Video"
	case "audio_file":
		return "Audio"
	case "animation":
		return "GIF"
	case "sticker":
		return "Sticker"
	}
	return "File"
}

// mediaDescription picks the description for a generic media block.
func mediaDescription(m *ExportMessage) string {
	if m.DurationSeconds > 0 {
		return fmt.Sprintf("%02d:%02d", m.DurationSeconds/60, m.DurationSeconds%60)
	}
	if m.MimeType != "" {
		return m.MimeType
	}
	return ""
}

// isWarning reports whether a media path is an official warning string.
func isWarning(s string) bool {
	return s == warnUnavailable || s == warnTooBig || s == warnNotIncluded
}

// scaledThumb scales dimensions to at most 260px wide (Desktop's
// thumbnail width), keeping the ratio.
func scaledThumb(wStr, hStr string) (int, int) {
	w, _ := strconv.Atoi(wStr)
	h, _ := strconv.Atoi(hStr)
	if w <= 0 || h <= 0 {
		return 260, 195
	}
	if w <= 260 {
		return w, h
	}
	return 260, h * 260 / w
}

// replyLink renders the reply target link for a message.
func (e *exporter) replyLink(targetID int, pageOf map[int]int, pageIdx int) string {
	pi, ok := pageOf[targetID]
	if !ok {
		// Cross-chat reply: no link at all.
		return "this message"
	}
	if pi == pageIdx {
		return "<a href=\"#go_to_message" + strconv.Itoa(targetID) + "\" onclick=\"return GoToMessage(" + strconv.Itoa(targetID) + ")\">this message</a>"
	}
	file := "messages.html"
	if pi > 0 {
		file = fmt.Sprintf("messages%d.html", pi+1)
	}
	return "<a href=\"" + file + "#go_to_message" + strconv.Itoa(targetID) + "\">this message</a>"
}

// renderServiceHTML renders a service message div.
func (e *exporter) renderServiceHTML(m *ExportMessage) string {
	text := serviceText(m)
	return "<div class=\"message service\" id=\"message" + strconv.Itoa(m.ID) + "\">\n" +
		" <div class=\"body details\">\n  " + html.EscapeString(text) + "\n </div>\n</div>\n"
}

// serviceText describes a service message in plain English.
func serviceText(m *ExportMessage) string {
	actor := m.From
	if actor == "" {
		actor = m.Actor
	}
	switch m.Action {
	case "create_group":
		return actor + " created the group"
	case "edit_group_title":
		return actor + " changed the group name to “" + m.Title + "”"
	case "edit_group_photo":
		return actor + " changed the group photo"
	case "delete_group_photo":
		return actor + " deleted the group photo"
	case "invite_members":
		return actor + " invited " + strings.Join(m.Members, ", ")
	case "remove_members":
		return actor + " removed " + strings.Join(m.Members, ", ")
	case "join_group_by_link":
		return actor + " joined the group via invite link"
	case "create_channel":
		return actor + " created the channel"
	case "migrate_to_supergroup":
		return "Group upgraded to supergroup"
	case "migrate_from_group":
		return "Group upgraded to supergroup"
	case "pin_message":
		return actor + " pinned a message"
	case "clear_history":
		return actor + " cleared the chat history"
	case "score_in_game":
		return actor + " scored " + strconv.Itoa(m.Score) + " in the game"
	case "send_payment":
		return actor + " sent " + strconv.FormatInt(m.Amount, 10) + " " + m.Currency
	case "phone_call":
		if m.DurationSeconds > 0 {
			return "Call with " + actor + " (" + strconv.Itoa(m.DurationSeconds) + "s)"
		}
		return "Call with " + actor
	case "take_screenshot":
		return actor + " took a screenshot"
	case "joined_telegram":
		return actor + " joined Telegram"
	case "group_call":
		return actor + " started a group call"
	case "set_messages_ttl":
		return actor + " set messages to auto-delete after " + strconv.Itoa(m.Period) + " seconds"
	case "group_call_scheduled":
		return actor + " scheduled a group call"
	case "join_group_by_request":
		return actor + " joined the group"
	case "topic_created":
		return actor + " created topic “" + m.Title + "”"
	case "topic_edit":
		return actor + " edited the topic"
	case "send_premium_gift":
		return actor + " gifted Telegram Premium"
	case "gift_code_prize":
		return actor + " won a gift code"
	case "giveaway_launch":
		return actor + " launched a giveaway"
	default:
		if m.Action != "" {
			return actor + " " + m.Action
		}
		return "Service message"
	}
}

// entitiesToHTML converts text_entities to HTML with escaping.
func entitiesToHTML(entities []ExportEntity) string {
	var b strings.Builder
	for _, ent := range entities {
		esc := html.EscapeString(ent.Text)
		switch ent.Type {
		case "bold":
			b.WriteString("<b>" + esc + "</b>")
		case "italic":
			b.WriteString("<i>" + esc + "</i>")
		case "code":
			b.WriteString("<code>" + esc + "</code>")
		case "pre":
			b.WriteString("<pre>" + esc + "</pre>")
		case "underline":
			b.WriteString("<u>" + esc + "</u>")
		case "strikethrough":
			b.WriteString("<s>" + esc + "</s>")
		case "blockquote":
			b.WriteString("<blockquote>" + esc + "</blockquote>")
		case "spoiler":
			b.WriteString("<span class=\"spoiler\">" + esc + "</span>")
		case "link":
			b.WriteString("<a href=\"" + html.EscapeString(ent.Text) + "\">" + esc + "</a>")
		case "text_link":
			href := ent.URL
			if href == "" {
				href = ent.Text
			}
			b.WriteString("<a href=\"" + html.EscapeString(href) + "\">" + esc + "</a>")
		case "mention":
			name := strings.TrimPrefix(ent.Text, "@")
			b.WriteString("<a href=\"https://t.me/" + html.EscapeString(name) + "\">" + esc + "</a>")
		case "mention_name":
			href := ent.URL
			if href == "" {
				href = "tg://user?id=0"
			}
			b.WriteString("<a href=\"" + html.EscapeString(href) + "\">" + esc + "</a>")
		case "hashtag":
			tag := strings.TrimPrefix(ent.Text, "#")
			b.WriteString("<a href=\"https://t.me/s/" + html.EscapeString(tag) + "\">" + esc + "</a>")
		default:
			b.WriteString(esc)
		}
	}
	return strings.ReplaceAll(b.String(), "\n", "<br>")
}

// fullTimestamp renders a unix timestamp like the official title
// attribute: "03.12.2025 19:07:28 UTC+02:00" (exporter-local zone).
func fullTimestamp(unix int64) string {
	t := time.Unix(unix, 0)
	zone := t.Format("-07:00")
	return t.Format("02.01.2006 15:04:05") + " UTC" + zone
}

// initials returns up to two initials for a userpic.
func initials(name string) string {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return "?"
	}
	runes := []rune(parts[0])
	out := string(runes[0])
	if len(parts) > 1 {
		r2 := []rune(parts[1])
		out += string(r2[0])
	}
	return out
}

// senderColor picks a stable color for a sender id/name.
func senderColor(key string) string {
	colors := []string{"#5b8def", "#e17076", "#f2a541", "#7bc47f", "#9b7ede", "#4db6ac", "#ec407a"}
	sum := 0
	for _, r := range key {
		sum += int(r)
	}
	return colors[sum%len(colors)]
}

// exportJS is the small inline script for reply navigation.
const exportJS = `function GoToMessage(id) {
  var el = document.getElementById('message' + id);
  if (!el) return true;
  el.scrollIntoView({behavior: 'smooth', block: 'center'});
  el.classList.add('highlight');
  setTimeout(function(){ el.classList.remove('highlight'); }, 1500);
  return false;
}`

// exportCSS is an original stylesheet for the exported pages, using
// the same class names as the Desktop generator.
const exportCSS = `body { margin: 0; background: #e7ebf0; color: #222; font-family: -apple-system, "Segoe UI", Roboto, Helvetica, Arial, sans-serif; font-size: 15px; line-height: 1.45; }
.page_wrap { max-width: 800px; margin: 0 auto; padding: 16px 12px 48px; }
.page_header { background: #fff; border-radius: 12px; padding: 14px 18px; margin-bottom: 12px; box-shadow: 0 1px 2px rgba(0,0,0,.08); }
.page_header .text { font-size: 18px; }
.page_body { background: #fff; border-radius: 12px; padding: 18px 20px; box-shadow: 0 1px 2px rgba(0,0,0,.08); }
.history { display: flex; flex-direction: column; }
.message { display: flex; margin: 10px 0; }
.message .body { flex: 1; min-width: 0; }
.message .from_name { color: #5b8def; font-weight: 600; margin-bottom: 2px; }
.message .date { color: #999; font-size: 12px; }
.message .text { white-space: pre-wrap; word-break: break-word; }
.message .text a { color: #2f7fc1; text-decoration: none; }
.message .text a:hover { text-decoration: underline; }
.message .text code { background: #f0f2f5; padding: 1px 4px; border-radius: 4px; font-size: 13px; }
.message .text pre { background: #f0f2f5; padding: 8px 10px; border-radius: 6px; overflow-x: auto; }
.message .text blockquote { border-left: 3px solid #5b8def; margin: 4px 0; padding-left: 10px; color: #555; }
.message .text .spoiler { background: #cfd8dc; color: #cfd8dc; border-radius: 3px; }
.message .text .spoiler:hover { color: inherit; }
.message.service { justify-content: center; margin: 16px 0 6px; }
.message.service .body { flex: none; background: #eef1f4; color: #777; border-radius: 12px; padding: 4px 14px; font-size: 13px; text-align: center; }
.userpic_wrap { margin-right: 10px; flex: none; }
.userpic { width: 42px; height: 42px; border-radius: 50%; display: flex; align-items: center; justify-content: center; color: #fff; font-weight: 600; }
.userpic .initials { font-size: 16px; }
.message.joined { margin-top: -4px; }
.message.joined .body { margin-left: 52px; }
.reply_to { color: #999; font-size: 13px; margin-bottom: 2px; }
.reply_to a { color: #2f7fc1; text-decoration: none; }
.forwarded.body { border-left: 3px solid #5b8def; padding-left: 10px; margin: 4px 0; }
.forwarded.userpic_wrap { margin-right: 8px; }
.media_wrap { margin: 6px 0; }
.media_wrap .photo { border-radius: 8px; display: block; }
.media_file { display: flex; align-items: center; background: #f0f2f5; border-radius: 10px; padding: 10px 14px; }
.media_file .fill { width: 36px; height: 36px; border-radius: 50%; background: #5b8def; margin-right: 12px; flex: none; }
.media_file .title { font-weight: 600; }
.media_file .description { color: #777; font-size: 13px; }
.pagination { margin-top: 24px; text-align: center; }
.pagination a { color: #2f7fc1; text-decoration: none; margin: 0 12px; font-weight: 600; }
.highlight { background: #fff8e1; border-radius: 8px; }
`
