# بررسی اکسپورت رسمی تلگرام دسکتاپ — برای هم‌تراز کردن اکسپورت گرام‌ایجنت

تاریخ بررسی: ۲۰۲۶-۱۲-۰۷
منبع اصلی: [Telegram Data Export Schema](https://core.telegram.org/import-export) (مستند رسمی تلگرام)
منبع دوم: `Telegram/SourceFiles/export/output/export_output_html.cpp` در ریپوی `telegramdesktop/tdesktop`
(از طریق سند DOM مرجع در `Mahmoudimahyar/paper-to-allele`)

## ۱. اکسپورت رسمی چیست و از کجا اجرا می‌شود

دو مسیر دارد:

- **تک‌چت** — داخل چت، منوی ⋮ → ‏«Export chat history»
- **کل اکانت** — ‏Settings → Advanced → Export Telegram data
  (اطلاعات اکانت، لیست مخاطب‌ها، استوری‌ها، سشن‌های فعال و همه چت‌ها)

فقط تلگرام دسکتاپ (ویندوز/مک/لینوکس، نسخه دانلودشده از `desktop.telegram.org`) این قابلیت را دارد؛
موبایل، وب و نسخه مک اپ‌استور ندارند. سکرت‌چت اصلاً اکسپورت نمی‌شود.
اکسپورت کامل اکانت روی لاگین تازه ممکن است ۲۴ ساعت تأخیر امنیتی داشته باشد.

### گزینه‌های پنجره اکسپورت تک‌چت

| گزینه | انتخاب‌ها |
|---|---|
| نوع مدیا | Photos, Videos, Voice messages, Video messages, Stickers, GIFs, Files (متن همیشه هست) |
| Size limit | حداکثر حجم هر فایل، اسلایدر ۱ تا ۴٬۰۰۰ مگابایت |
| فرمت | Human-readable HTML ،Machine-readable JSON یا Both |
| مسیر دانلود | پوشه خروجی (پیش‌فرض `Downloads/Telegram Desktop/ChatExport_<date>`) |
| بازه تاریخ | From و to — پیش‌فرض از قدیمی‌ترین پیام تا الان |

## ۲. لی‌اوت پوشه خروجی (تک‌چت)

```
ChatExport_<date>/
├── result.json            # تک آبجکت Chat (نه Result کلی)
├── messages.html          # صفحه ۱؛ هر فایل ۱۰۰۰ پیام: messages.html, messages2.html, ...
├── photos/                # photo_1@DD-MM-YYYY_hh-mm-ss.jpg
├── video_files/           # video_1@DD-MM-YYYY_hh-mm-ss.mp4 (+ *_thumb.jpg)
├── round_video_messages/  # file_1@DD-MM-YYYY_hh-mm-ss.mp4 (+ *_thumb.jpg)
├── animations/            # گیف‌ها
├── stickers/              # sticker.webp / AnimatedSticker.tgs (+ *_thumb.jpg)
├── voice_messages/        # audio_1@DD-MM-YYYY_hh-mm-ss.ogg
└── files/                 # بقیه فایل‌ها با نام اصلی (+ *_thumb.jpg برای ویدیو/عکس)
```

- در اکسپورت **کامل** اکانت، همین ساختار زیر `chats/chat_01/` و غیره تکرار می‌شود،
  به‌علاوه `profile_pictures/` ،`stories/` ،`lists/other_data.json`.
- همه مدیاها در `result.json` با **مسیر نسبی** ارجاع می‌شوند، مثلاً
  `"photo": "photos/photo_2@29-10-2021_09-30-00.jpg"`.
- مدیای ردشده (بالای حد حجم یا تیک‌نخورده) در JSON با هشدار جایگزین می‌شود،
  نه با مسیر فایل.

## ۳. اسکیمای JSON رسمی

### Chat (در اکسپورت تک‌چت، خود `result.json` همین است)

| فیلد | توضیح |
|---|---|
| `id` | آیدی عددی چت (تا ۵۲ بیت — عدد ۶۴ بیتی) |
| `name` | نام چت |
| `type` | یکی از: `saved_messages`, `replies`, `personal_chat`, `bot_chat`, `private_group`, `private_supergroup`, `public_supergroup`, `private_channel`, `public_channel` |
| `messages` | آرایه پیام‌ها |

نکته: اکسپورت گروه/کانال **عمومی** فقط پیام‌های خودِ درخواست‌کننده را دارد، نه کل تاریخچه.

### Message — فیلدهای اصلی

| فیلد | توضیح |
|---|---|
| `id` | آیدی پیام در چت |
| `type` | `message` یا `service` |
| `action` | برای سرویس‌مسیج‌ها (مثل `pin_message`, `join_group_by_link`, `phone_call` و ~۴۰ مورد) |
| `date` / `date_unixtime` | تاریخ ISO 8601 (مثل `2023-09-03T17:05:43`) + یونیکس |
| `from` / `from_id` | نام فرستنده؛ آیدی به شکل `user123456` / `channel123456` / `chat123456` |
| `edited` / `edited_unixtime` | تاریخ ویرایش |
| `reply_to_message_id` | آیدی پیام اصلی |
| `text` | رشته، یا آرایه‌ای از رشته + MessageEntity (وقتی انتیتی دارد؛ `plain` باز می‌شود) |
| `text_entities` | همیشه آرایه کامل MessageEntity (شامل `plain`) |
| `photo` / `file` / `thumbnail` | مسیر نسبی مدیا |
| `width` / `height` | ابعاد مدیا (رشته) |
| `media_type` | یکی از: `sticker`, `video_message`, `voice_message`, `animation`, `video_file`, `audio_file` |
| `mime_type` | MIME مدیا (برای استیکر ندارد) |
| `performer` | برای `audio_file` |
| `duration_seconds` | برای تماس و مدیای صوتی/تصویری |
| `forwarded_from` / `saved_from` | نام مرجع فوروارد / سیو |
| `via_bot` | یوزرنیم بات (اگر از طریق بات فرستاده شده) |
| `author` | امضای نویسنده در کانال |
| `contact_information` + `contact_vcard` | مخاطب به‌اشتراک‌گذاشته‌شده |
| `location_information`, `live_location_period_seconds`, `place_name`, `address` | لوکیشن |
| `poll` (+ `PollAnswer`: `text`, `voters`, `chosen`) | نظرسنجی |
| `invoice_information` | فاکتور |
| `game_title` / `game_description` / `game_link` | بازی HTML5 |
| `members`, `actor` / `actor_id`, `title`, `inviter`, `message_id`, `score`, `amount`, `currency` | فیلدهای مخصوص سرویس‌مسیج‌ها |

### MessageEntity

`type` یکی از: `unknown`, `mention`, `hashtag`, `bot_command`, `link`, `email`,
`bold`, `italic`, `code`, `pre`, `plain`, `text_link`, `mention_name`, `phone`,
`cashtag`, `underline`, `strikethrough`, `blockquote`, `bank_card`, `spoiler`, `custom_emoji`
— هرکدام با `text` خودش.

## ۴. فرمت HTML رسمی

- فایل `messages.html` (+ `messages2.html` …)؛ هر فایل دقیقاً ۱٬۰۰۰ پیام (`kMessagesInFile = 1000`)،
  با لینک صفحه‌بندی «Next/Previous messages».
- هر پیام: `<div class="message default clearfix" id="message<ID>">`.
- **پیام joined** (همان فرستنده، همان روز، کمتر از ۹۰۰ ثانیه فاصله، بدون فوروارد متفاوت):
  کلاس `joined` می‌گیرد و **بلوک آواتار و `from_name` را ندارد** — فرستنده از پیام قبلی ارث می‌برد.
  پیام سرویس همیشه زنجیره را می‌شکند.
- تاریخ: `<div class="pull_right date details" title="03.12.2025 19:07:28 UTC+02:00">19:07</div>`
  (متن فقط HH:MM، تایم‌استمپ کامل در `title`).
- **فوروارد**: بلاک `forwarded` داخل `body` پیام فعلی است؛ `body` بیرونی فرستنده و زمان فعلی را دارد،
  بلاک داخلی نویسنده و تاریخ اصلی را.
- **ریپلای**: `<div class="reply_to details">In reply to <a href="#go_to_message<ID>" onclick="return GoToMessage(ID)">…`
  (ریپلای بین‌فایلی پیشوند نام فایل می‌گیرد و `onclick` ندارد؛ بین‌چتی لینک ندارد).
- **مدیا — دو شکل**:
  - فایل موجود: `<div class="media_wrap clearfix"><a class="photo_wrap …" href="photos/…"><img class="photo" src="photos/…_thumb.jpg" style="width: …; height: …"/></a></div>`
  - فایل غایب / بدون تامبنیل (داکیومنت، ویس، ویدیوی گرد، استیکر `.tgs`): بلاک generic با `div.description`
    که دقیقاً یکی از این سه متن را دارد: `Unavailable, please try again later.` /
    `Exceeds maximum size, change data exporting settings to download.` /
    `Not included, change data exporting settings to download.`
- **نام تامبنیل**: عکس و استیکر `_thumb` قبل از اولین نقطه بعد از آخرین اسلش
  (`photo_1@…jpg` → `photo_1@…_thumb.jpg`)؛ داکیومنت `_thumb.jpg` به انتهای کل نام فایل
  (`video_1.mp4` → `video_1.mp4_thumb.jpg`).
- **تقسیم‌کننده تاریخ**: `<div class="message service" id="message-1"><div class="body details">3 December 2025</div></div>`
  (آیدی منفی و کاهشی؛ آیدی واقعی پیام نیست).
- استایل از `css/style.css` همراه اکسپورت می‌آید.

## ۵. وضعیت فعلی گرام‌ایجنت

| قابلیت | وضعیت |
|---|---|
| `export` (CLI + `GET /export`) | JSON آرایه‌ای از `{id, date (یونیکس), text, out, from_id (عدد), chat_id, reply_to}` — بدون هدر چت، بدون نام فرستنده، بدون انتیتی، بدون مدیا، بدون تاریخ ISO |
| دانلود عکس | انجام شد (۲۰۲۶-۱۲-۰۷): بزرگ‌ترین سایز، `msg-<id>.jpg` |
| دانلود داکیومنت/ویدیو/ویس/استیکر | ندارد (فقط `InputPhotoFileLocation`) |
| خروجی HTML | ندارد |
| بازه تاریخ / حد حجم / انتخاب نوع مدیا | ندارد (فقط `--max`) |
| سرویس‌مسیج / فوروارد / ریپلای کامل / انتیتی | ندارد |

## ۶. فاصله‌ها — چه چیزی باید ساخته شود

1. **مدل پیام کامل**: ساختار `ExportMessage` مطابق اسکیمای بالا — نام و `from_id` به شکل `user…`،
   تاریخ ISO + یونیکس، `edited`، `forwarded_from`/`saved_from`/`via_bot`، `reply_to_message_id`،
   انتیتی‌ها → `text` + `text_entities`، نگاشت سرویس‌مسیج‌ها به `action`، طبقه‌بندی مدیا
   (`media_type`, `mime_type`, `performer`, `width`/`height`/`duration_seconds`)،
   مخاطب/لوکیشن/نظرسنجی/فاکتور/بازی.
2. **دانلود همه نوع مدیا**: تعمیم دانلود به `InputDocumentFileLocation` — ویدیو، ویس، ویدیو گرد،
   استیکر (`.webp`/`.tgs`)، گیف، فایل؛ به‌علاوه تامبنیل عکس/ویدیو با نام‌گذاری `_thumb` رسمی.
3. **نام‌گذاری و لی‌اوت رسمی**: `photo_1@DD-MM-YYYY_hh-mm-ss.jpg` و غیره، پوشه‌های
   `photos/` ،`video_files/` ،`animations/` ،`stickers/` ،`voice_messages/` ،`round_video_messages/` ،`files/`،
   `result.json` به‌صورت تک آبجکت Chat.
4. **HTML**: تولید `messages.html` با ساختار DOM بالا (joined با قانون ۹۰۰ ثانیه، تقسیم‌کننده تاریخ،
   فوروارد تو در تو، لینک ریپلای، دو شکل مدیا، صفحه‌بندی ۱٬۰۰۰تایی) + استایل‌شیت همراه.
5. **فلگ‌ها**: `--format html|json|both` ،`--from/--to` تاریخ، `--media photos,videos,…` یا `--no-media`،
   `--size-limit MB`.

## ۷. تصمیم‌هایی که لازم است

- **سازگاری عقب‌رو**: خروجی فعلی `export` (آرایه JSON ساده) عوض شود یا با فلگ `--legacy` بماند؟
  (پیشنهاد: پیش‌فرض جدید = لی‌اوت رسمی؛ خروجی قدیمی با `--format legacy` قابل دسترس بماند.)
- **محدوده**: فقط تک‌چت (مثل الان) یا اکسپورت کامل اکانت هم (مخاطب، سشن، استوری، `other_data`)؟
  (پیشنهاد: فاز ۱ فقط تک‌چت؛ فاز ۲ اکانت کامل.)
- **قانون گروه عمومی**: دسکتاپ در گروه/کانال عمومی فقط پیام‌های خودت را اکسپورت می‌کند؛
  گرام‌ایجنت الان همه را می‌خواند — موقع هم‌ترازی، فیلتر کنیم یا نه؟
- **CSS**: استایل‌شیت دسکتاپ GPL است؛ برای گرام‌ایجنت (MIT) بهتر است CSS تازه و هم‌شکل نوشته شود،
  نه کپی مستقیم.

## ۸. چیزهایی که با MTProto نمی‌شود (یا سخت است)

- سکرت‌چت: اصلاً قابل دسترس نیست (E2EE).
- `other_data` کامل (تاریخچه IP، تغییر یوزرنیم/شماره): از API عمومی در دسترس نیست.
- استوری‌ها: API جداگانه می‌خواهد (فاز ۲).
- سشن‌های فعال: از طریق `account.getAuthorizations` ممکن است (فاز ۲).
