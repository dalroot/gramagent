# Telegram Business & bot-automation capabilities

Capability matrix for GramAgent against the official Telegram Business
surface. Sources (checked 2026-12-19):

- MTProto: <https://core.telegram.org/api/business> and
  <https://core.telegram.org/api/bots/connected-business-bots>
- Bot API changelog (latest Bot API 10.5, 2026-11-22):
  <https://core.telegram.org/bots/api-changelog>
- gotd/td v0.170.0 (the version in `go.mod`) — its `tg` package
  already contains every MTProto method below; no upgrade is needed.

GramAgent is a **user client**. It implements the account-owner side
of Telegram Business (everything under Settings → Telegram Business,
including the "Automation" / connected-bots section). The bot side
(a bot answering on the owner's behalf) is exercised by the connected
bot itself through `invokeWithBusinessConnection` / Bot API
`business_connection_id`; GramAgent enables and controls it by
connecting the bot and setting its rights and recipients.

Premium note: all Business features except connected bots require a
Telegram Premium subscription (Business is bundled with Premium).
Connected bots work without Premium. The server enforces this
(`PREMIUM_ACCOUNT_REQUIRED`); GramAgent surfaces the error unchanged.

## Account-owner surface (MTProto)

| # | Feature | Official MTProto method | gotd v0.170.0 | GramAgent |
|---|---------|------------------------|---------------|-----------|
| 1 | Business snapshot (hours, location, greeting, away, intro, ads toggle, Premium) | `users.getFullUser` (`userFull.business_*`, `sponsored_enabled`) | yes | done — `business`, `GET /business` |
| 2 | Timezone list for opening hours | `help.getTimezonesList` | yes | done — `business-timezones`, `GET /business/timezones` |
| 3 | Set opening hours | `account.updateBusinessWorkHours` | yes | done — `business-hours`, `POST /business/hours` (client-side interval validation/merge per official algorithm) |
| 4 | Remove opening hours | `account.updateBusinessWorkHours` (no flag) | yes | done — `business-hours --clear` |
| 5 | Set business location (address + optional geo) | `account.updateBusinessLocation` | yes | done — `business-location`, `POST /business/location` |
| 6 | Remove business location | `account.updateBusinessLocation` (no params) | yes | done — `business-location --clear` |
| 7 | List quick-reply shortcuts | `messages.getQuickReplies` | yes | done — `quick-replies`, `GET /quick-replies` |
| 8 | Read messages of a shortcut | `messages.getQuickReplyMessages` | yes | done — `quick-reply-messages`, `GET /quick-replies/messages` |
| 9 | Check shortcut name limits | `messages.checkQuickReplyShortcut` | yes | done — `quick-reply-check`, `POST /quick-replies/check` |
| 10 | Add a text message to a shortcut (creates it) | `messages.sendMessage` peer=self + `quick_reply_shortcut` | yes | done — `quick-reply-add`, `POST /quick-replies/add` |
| 11 | Send a shortcut to a chat | `messages.sendQuickReplyMessages` | yes | done — `quick-reply-send`, `POST /quick-replies/send` |
| 12 | Edit a shortcut message | `messages.editMessage` + `quick_reply_shortcut_id` | yes | done — `quick-reply-edit`, `POST /quick-replies/edit` |
| 13 | Delete shortcut messages | `messages.deleteQuickReplyMessages` | yes | done — `quick-reply-delete-messages`, `POST /quick-replies/delete-messages` |
| 14 | Rename a shortcut | `messages.editQuickReplyShortcut` | yes | done — `quick-reply-rename`, `POST /quick-replies/rename` |
| 15 | Reorder shortcuts | `messages.reorderQuickReplies` | yes | done — `quick-reply-reorder`, `POST /quick-replies/reorder` |
| 16 | Delete a shortcut | `messages.deleteQuickReplyShortcut` | yes | done — `quick-reply-delete`, `POST /quick-replies/delete` |
| 17 | Set greeting message (shortcut + recipients + inactivity days) | `account.updateBusinessGreetingMessage` | yes | done — `business-greeting`, `POST /business/greeting` |
| 18 | Disable greeting message | `account.updateBusinessGreetingMessage` (no flag) | yes | done — `business-greeting --clear` |
| 19 | Set away message (shortcut + schedule + recipients + offline-only) | `account.updateBusinessAwayMessage` | yes | done — `business-away`, `POST /business/away` |
| 20 | Disable away message | `account.updateBusinessAwayMessage` (no flag) | yes | done — `business-away --clear` |
| 21 | Set business intro (title, description, sticker) | `account.updateBusinessIntro` | yes | done — `business-intro`, `POST /business/intro` |
| 22 | Remove business intro | `account.updateBusinessIntro` (no flag) | yes | done — `business-intro --clear` |
| 23 | List business chat links (with view counts) | `account.getBusinessChatLinks` | yes | done — `business-links`, `GET /business/links` |
| 24 | Create a business chat link | `account.createBusinessChatLink` | yes | done — `business-link-create`, `POST /business/links/create` |
| 25 | Edit a business chat link | `account.editBusinessChatLink` | yes | done — `business-link-edit`, `POST /business/links/edit` |
| 26 | Delete a business chat link | `account.deleteBusinessChatLink` | yes | done — `business-link-delete`, `POST /business/links/delete` |
| 27 | Resolve (open) a business chat link | `account.resolveBusinessChatLink` | yes | done — `business-link-resolve`, `POST /business/links/resolve` |
| 28 | List connected business bots | `account.getConnectedBots` | yes | done — `business-bots`, `GET /business/bots` |
| 29 | Connect a business bot / change recipients & rights | `account.updateConnectedBot` | yes | done — `business-bot-connect`, `POST /business/bots/connect` |
| 30 | Disconnect a business bot | `account.updateConnectedBot` (`deleted`) | yes | done — `business-bot-disconnect`, `POST /business/bots/disconnect` |
| 31 | Pause/resume bot handling for one chat | `account.toggleConnectedBotPaused` | yes | done — `business-bot-pause`, `POST /business/bots/pause` |
| 32 | Permanently disconnect one chat from bots | `account.disablePeerConnectedBot` | yes | done — `business-bot-disable-peer`, `POST /business/bots/disable-peer` |
| 33 | Confirm a bot connection request (deep-link flow) | `account.confirmBotConnection` | yes | done — `business-bot-confirm`, `POST /business/bots/confirm` |
| 34 | Re-enable sponsored messages (ads toggle) | `account.toggleSponsoredMessages` | yes | done — `business-ads`, `POST /business/ads` |
| 35 | Folder tags on/off | `messages.toggleDialogFilterTags` | yes | done — `business-folder-tags`, `POST /business/folder-tags` |
| 36 | Custom emoji status (Business promo feature) | `account.updateEmojiStatus` | yes | done — `business-emoji-status`, `POST /business/emoji-status` |
| 37 | Business promo feature order (settings UI) | `help.getAppConfig` (`business_promo_order`) | yes | informational — GramAgent exposes the features directly; no promo modal needed |

Before this work GramAgent had **0 of 36** implemented rows (only the
raw `users.getFullUser` call inside `settings`, without business
fields). After: **36 of 36** implemented; row 37 is UI-only.

Quick-reply media: adding media/files/stickers to a shortcut uses
`messages.sendMedia` / `sendMultiMedia` / `forwardMessages` with the
same `quick_reply_shortcut` flag. GramAgent implements the text path
(row 10); media shortcut messages can be sent, read, edited (text)
and deleted through rows 8/11/12/13. Uploading new media into a
shortcut is the one partial item — see "Known gaps".

## Bot side (exercised by the connected bot, not the user client)

A connected bot receives `updateBotBusinessConnect`,
`updateBotNewBusinessMessage`, `updateBotEditBusinessMessage`,
`updateBotDeleteBusinessMessage` and
`updateBusinessBotCallbackQuery`, and may act for the owner via
`invokeWithBusinessConnection` (MTProto) or `business_connection_id`
(Bot API ≥ 7.2; rights object since Bot API 9.0). GramAgent's job on
this side is rows 28–33 above: connect the bot, scope its chats
(recipients: existing/new chats, contacts/non-contacts, include or
exclude lists) and grant its rights.

`businessBotRights` (all 14 flags are settable through
`business-bot-connect --rights` / `POST /business/bots/connect`):

`reply`, `read_messages`, `delete_sent_messages`,
`delete_received_messages`, `edit_name`, `edit_bio`,
`edit_profile_photo`, `edit_username`, `view_gifts`, `sell_gifts`,
`change_gift_settings`, `transfer_and_upgrade_gifts`,
`transfer_stars`, `manage_stories`.

Bot-side capabilities those rights unlock (Bot API names; MTProto
equivalents in the connected-bots doc): send/edit/read/delete
business messages (`readBusinessMessage`, `deleteBusinessMessages`),
edit the account name/bio/username/photo
(`setBusinessAccountName/Bio/Username/ProfilePhoto`,
`removeBusinessAccountProfilePhoto`), gift settings and gifts
(`setBusinessAccountGiftSettings`, `getBusinessAccountGifts`,
`convertGiftToStars`, `upgradeGift`, `transferGift`,
`deleteBusinessAccountGift` since Bot API 10.4), Stars
(`getBusinessAccountStarBalance`, `transferBusinessAccountStars`),
stories (`postStory`, `editStory`, `deleteStory`, `repostStory`
since Bot API 9.3), and `getBusinessConnection`. These run in the
bot's own session; a user client cannot and must not invoke them.

## Known gaps

- **Quick-reply media upload**: creating a shortcut message from a
  local photo/video/file is not wired yet (text creation is). The
  MTProto path is `messages.sendMedia` with `quick_reply_shortcut`;
  GramAgent's existing uploaders (`send-photo`/`send-video`) can be
  extended with the flag in a follow-up.
- **Intro sticker picker**: `business-intro` accepts a sticker by
  document ID + access hash; browsing sticker categories is a UI
  concern left to the caller.
- **Premium gating**: rows 1–27 and 34–36 need Premium on the
  account (server-enforced). Rows 28–33 (connected bots) do not.
- **Live verification**: implementation is covered by unit tests and
  a green build; no live writes were performed against a real
  account during development.
