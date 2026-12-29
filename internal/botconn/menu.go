package botconn

import (
	"fmt"
	"strings"

	"github.com/dalroot/gramagent/internal/approvals"
)

// The bot is the agent's full control panel in Telegram: chat,
// approvals, tasks, notifications and settings, all behind glass
// buttons and a command menu. Texts are Persian by default; the
// owner can switch the bot's own texts to English in /settings.

func (s *Service) lang() string {
	if s.panel != nil && s.panel.Settings().Language == "en" {
		return "en"
	}
	return "fa"
}

// tr picks the owner's language.
func (s *Service) tr(fa, en string) string {
	if s.lang() == "en" {
		return en
	}
	return fa
}

// botCommands is the command menu registered with setMyCommands.
func botCommands() []BotCommand {
	return []BotCommand{
		{Command: "start", Description: "منوی اصلی پنل ایجنت"},
		{Command: "status", Description: "وضعیت ایجنت و ربات"},
		{Command: "tasks", Description: "کارهای در حال انجام"},
		{Command: "approvals", Description: "تأییدهای در انتظار"},
		{Command: "settings", Description: "تنظیمات ربات"},
		{Command: "help", Description: "راهنما"},
	}
}

func (s *Service) mainMenu() (string, [][]InlineButton) {
	text := s.tr("🤖 پنل کنترل ایجنت\n\nهمین‌جا با ایجنت چت کن، کارهاش رو ببین و کنترل کن، و درخواست‌های تأیید رو جواب بده.",
		"🤖 Agent control panel\n\nChat with the agent here, watch and control its tasks, and answer approval requests.")
	buttons := [][]InlineButton{
		{{Text: s.tr("📊 وضعیت", "📊 Status"), CallbackData: "menu:status"}, {Text: s.tr("🧩 کارها", "🧩 Tasks"), CallbackData: "menu:tasks"}},
		{{Text: s.tr("🔐 تأییدهای در انتظار", "🔐 Pending approvals"), CallbackData: "menu:approvals"}, {Text: s.tr("⚙️ تنظیمات", "⚙️ Settings"), CallbackData: "menu:settings"}},
		{{Text: s.tr("❓ راهنما", "❓ Help"), CallbackData: "menu:help"}},
	}
	return text, buttons
}

func (s *Service) backButton() []InlineButton {
	return []InlineButton{{Text: s.tr("⬅️ منوی اصلی", "⬅️ Main menu"), CallbackData: "menu:main"}}
}

func (s *Service) statusMenu() (string, [][]InlineButton) {
	st := s.Status()
	pending := len(s.approvals.List(approvals.StatusPending))
	tasks := s.panel.Tasks()
	running := 0
	for _, t := range tasks {
		if t.Status == "running" || t.Status == "pending" {
			running++
		}
	}
	text := fmt.Sprintf(s.tr("📊 وضعیت\n\nربات: @%s\nمتصل: %v\nمالک جفت‌شده: %v\nکار فعال: %d\nتأیید در انتظار: %d",
		"📊 Status\n\nBot: @%s\nConnected: %v\nOwner paired: %v\nActive tasks: %d\nPending approvals: %d"),
		st.Username, st.Connected, st.Paired, running, pending)
	return text, [][]InlineButton{s.backButton()}
}

func taskStatusIcon(status string) string {
	switch status {
	case "running":
		return "▶️"
	case "pending":
		return "⏳"
	case "paused":
		return "⏸️"
	case "cancelled":
		return "🚫"
	case "done":
		return "✅"
	case "failed":
		return "❌"
	}
	return "•"
}

func (s *Service) tasksMenu() (string, [][]InlineButton) {
	tasks := s.panel.Tasks()
	if len(tasks) == 0 {
		return s.tr("🧩 کاری ثبت نشده.\n\nایجنت وقتی کاری شروع کنه اینجا نشونش می‌ده و می‌تونی متوقف، ادامه یا لغوش کنی.",
				"🧩 No tasks yet.\n\nWhen the agent starts work it appears here; you can pause, resume or cancel it."),
			[][]InlineButton{s.backButton()}
	}
	var b strings.Builder
	b.WriteString(s.tr("🧩 کارها\n", "🧩 Tasks\n"))
	var buttons [][]InlineButton
	for _, t := range tasks {
		fmt.Fprintf(&b, "\n%s %s — %s", taskStatusIcon(t.Status), t.Title, t.Status)
		if t.Detail != "" {
			fmt.Fprintf(&b, "\n   %s", t.Detail)
		}
		switch t.Status {
		case "running", "pending":
			buttons = append(buttons, []InlineButton{
				{Text: s.tr("⏸️ متوقف: ", "⏸️ Pause: ") + shortTitle(t.Title), CallbackData: "task:pause:" + t.ID},
				{Text: s.tr("🚫 لغو", "🚫 Cancel"), CallbackData: "task:cancel:" + t.ID},
			})
		case "paused":
			buttons = append(buttons, []InlineButton{
				{Text: s.tr("▶️ ادامه: ", "▶️ Resume: ") + shortTitle(t.Title), CallbackData: "task:resume:" + t.ID},
				{Text: s.tr("🚫 لغو", "🚫 Cancel"), CallbackData: "task:cancel:" + t.ID},
			})
		}
	}
	buttons = append(buttons, s.backButton())
	return b.String(), buttons
}

func shortTitle(title string) string {
	r := []rune(title)
	if len(r) > 24 {
		return string(r[:24]) + "…"
	}
	return title
}

func (s *Service) approvalsMenu() (string, [][]InlineButton) {
	pending := s.approvals.List(approvals.StatusPending)
	if len(pending) == 0 {
		return s.tr("🔐 تأیید در انتظاری نیست.", "🔐 No pending approvals."),
			[][]InlineButton{s.backButton()}
	}
	var b strings.Builder
	b.WriteString(s.tr("🔐 تأییدهای در انتظار\n", "🔐 Pending approvals\n"))
	var buttons [][]InlineButton
	for _, r := range pending {
		fmt.Fprintf(&b, "\n• %s", r.Title)
		if r.Destination != "" {
			fmt.Fprintf(&b, " (%s)", r.Destination)
		}
		buttons = append(buttons, []InlineButton{
			{Text: "✅ " + shortTitle(r.Title), CallbackData: "approve:" + r.ID},
			{Text: "❌ " + shortTitle(r.Title), CallbackData: "deny:" + r.ID},
		})
	}
	buttons = append(buttons, s.backButton())
	return b.String(), buttons
}

func (s *Service) settingsMenu() (string, [][]InlineButton) {
	set := s.panel.Settings()
	notif := s.tr("روشن", "on")
	if !set.Notifications {
		notif = s.tr("خاموش", "off")
	}
	text := fmt.Sprintf(s.tr("⚙️ تنظیمات\n\nاعلان‌ها: %s\nمهلت تأیید: %d ثانیه\nزبان ربات: %s",
		"⚙️ Settings\n\nNotifications: %s\nApproval timeout: %d seconds\nBot language: %s"),
		notif, set.ApprovalTimeoutSec, set.Language)
	buttons := [][]InlineButton{
		{{Text: s.tr("🔔 اعلان روشن/خاموش", "🔔 Toggle notifications"), CallbackData: "settings:notifications"}},
		{{Text: s.tr("⏱️ مهلت تأیید: ۱ / ۵ / ۱۵ دقیقه", "⏱️ Approval timeout: 1 / 5 / 15 min"), CallbackData: "settings:timeout"}},
		{{Text: s.tr("🌐 زبان: فارسی / English", "🌐 Language: فارسی / English"), CallbackData: "settings:language"}},
		s.backButton(),
	}
	return text, buttons
}

func (s *Service) helpMenu() (string, [][]InlineButton) {
	text := s.tr("❓ راهنما\n\n• هر پیامی بفرستی مستقیم به ایجنت می‌رسه؛ عکس، ویس و فایل هم همین‌طور.\n• /status وضعیت، /tasks کارها، /approvals تأییدها، /settings تنظیمات.\n• درخواست‌های حساس با کارت تأیید و دکمهٔ شیشه‌ای میان؛ فقط تو می‌تونی تأیید کنی.",
		"❓ Help\n\n• Any message you send goes straight to the agent; photos, voice and files too.\n• /status, /tasks, /approvals, /settings.\n• Sensitive work arrives as an approval card with glass buttons; only you can approve.")
	return text, [][]InlineButton{s.backButton()}
}

// menuView renders one panel view by name.
func (s *Service) menuView(name string) (string, [][]InlineButton) {
	switch name {
	case "status":
		return s.statusMenu()
	case "tasks":
		return s.tasksMenu()
	case "approvals":
		return s.approvalsMenu()
	case "settings":
		return s.settingsMenu()
	case "help":
		return s.helpMenu()
	default:
		return s.mainMenu()
	}
}
