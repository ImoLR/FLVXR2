# 417 — 「TG 面板」: Telegram Mini App + 用户绑定 + 机器人快捷命令 + 双向机器人 + 发送通知

Task `tg-miniapp-417` (Claude xhigh, BUILD ONLY — no release, no prod, no real Telegram calls).
Base: tag `3.0.27-fork.212` (c418972b). Branch `feature/3.0.27-417-tg-miniapp`, worktree `/root/projects/flvxx/flvxx-417`.
Brief: `/root/flvx-workers/runs/tg-miniapp-417/brief.md`. Release later = fork.213 after the user OKs the screens.

## Defaults chosen (user may change after the screens)
- Master switch 「TG 面板（Mini App）」 on the Telegram card, default OFF. OFF = today's bot byte-for-byte.
- Mini App URL = admin-editable 「面板网址」 (https only), prefilled from the page origin → prod `https://flvxx.imgamer.top/?tgapp=1`.
- User bind link `https://t.me/<bot>?start=u_<22 chars base64url = 128 bit>`, 7 days, single use, stored as SHA-256 hash, regenerate revokes.
- One panel user ↔ at most one TG; one TG ↔ several panel users (usb + usb2).
- Mini App login returns the same JWT as the password login (cookie + token in body; TG mode keeps it in sessionStorage for the Authorization header because Telegram Web runs Mini Apps in a cross-site iframe).
- Multi-account: last pick remembered on the device; 「切换账号」 only when > 1 linked.
- Relay: text → one message 「来自 …」 + text; media → copyMessage with the header in the caption; admin replies (Telegram reply) go back via copyMessage, 👌 reaction (fallback 「已发送」).
- Broadcast: one background goroutine, ~1 msg/s, 429 retry_after honoured (max 2 retries), image uploaded once then re-sent by file_id, one message per TG user, log keeps last 20.

## Checklist
- [x] 0. Plan doc, worktree, deps (npm install / node_modules)
- [x] 1. Models + AutoMigrate: tg_user_link, tg_user_bind_code, tg_relay_map, tg_broadcast_log (TableName, no jsonb/serial)
- [x] 2. Repo methods (links, codes hashed, relay map prune, broadcast log prune, user summary counts, recipients by landing server, cleanup on user delete)
- [x] 3. tgbot client: web_app/url buttons, copyMessage, sendPhoto (multipart + file_id), setChatMenuButton, setMyCommands/deleteMyCommands, setMessageReaction; Message fields (reply_to, photo, document, caption…)
- [x] 4. Master switch + menu/commands sync (admin API + loop retry), bot runs when switch ON
- [x] 5. initData verify (spec HMAC, 24 h, user id) + POST /api/v1/tg/webapp/login (0/1/many links, disabled user, rate limit, no Turnstile, last_seen)
- [x] 6. Bot: /start u_<code> bind (private only, switch ON), bad code reply, /unbind with confirm, /start /me /sub /help, unbound reply ≤ 1 per 10 min
- [x] 7. Relay user → admins (+ map) and admin reply → user; per-user relay cap
- [x] 8. 发送通知: recipients (all bound / by 落地服务器 / manual), text + image ≤ 5 MB, sequential send, results, log (last 20)
- [x] 9. Admin + self API: user TG link status / gen link / unbind; recipients preview; broadcast start/status/log
- [x] 10. Go tests via tgtest fake (verify, login, bind, commands, relay, broadcast 429/blocked/dedupe, switch ON/OFF calls) + contract test (SQLite + PG)
- [x] 11. Frontend TG mode: detect, load telegram-web-app.js only in TG, ready/expand, auto-login, picker, unbound screen, theme follow, header/bg colours, BackButton, 全屏 (desktop TG, 8.0+), hide 退出登录 / 切换账号, no SW in TG
- [x] 12. Frontend TG WebView fixes: external links, downloads, clipboard, window.open, file inputs; 手机本地 hidden (no bridge)
- [x] 13. Admin UI: Telegram card switch + URL, 用户 row 「TG 绑定」 dialog, 「发送通知」 dialog + result list + log; 个人中心 Telegram card
- [x] 14. Gates: vet, go test (SQLite), PG handler/repo/contract, tsc, eslint (changed files), build
- [x] 15. Lab on prod-DB copy + playwright TG mock (signed initData) + screenshots gallery `/root/mmwx-preview/tg-miniapp-417/`
- [x] 16. Resource numbers (RSS / goroutines idle 10 min + 30-recipient fake broadcast)
- [x] 17. Push branch, CI green, clean lab copies, summary (gallery http://104.145.236.29:8791/tg-miniapp-417/, summary runs/tg-miniapp-417/summary.md; NOT released — fork.213 after the user OKs the screens)

## Notes

### What was built
- Backend: `internal/tgbot/{webapp,panel,client_panel}.go` (switch, initData verify, bind codes, commands, relay, broadcast, menu sync), `internal/http/handler/tgpanel.go` (Mini App login, link APIs, directory/recipients/broadcast APIs, `tgbot.Panel` adapter), `internal/store/{model,repo}/…tgpanel.go` (4 tables), middleware: `/api/v1/tg/webapp/login` public, `/api/v1/tg/admin/` admin-only; `DeleteUserCascade` drops link + code.
- Frontend: `utils/tg-webapp.ts` (detect / script load / fallback bridge / login / links / clipboard), `components/tg/*` (gate + picker + unbound screen + BackButton/colour bridge, 全屏 button, bind panel/dialog, broadcast dialog, card section), small add-only hooks in `main.tsx`, `admin-main.tsx`, layouts (退出登录 hidden in TG, 切换账号, 全屏), `profile.tsx` (Telegram card), `user.tsx` (TG row/button, 发送通知), `telegram-bot-card.tsx` (section), `config.tsx` (export hidden in TG), `themes/registry.ts` (system mode = Telegram scheme), `session.ts`/`auth.ts` (token fallback to the TG session key), node realtime WS (`?secret=` only in TG mode).
- Switch OFF = old bot byte-for-byte: TestTelegramBotContract unchanged and green (methods used: answerCallbackQuery editMessageText getMe getUpdates sendMessage); lab browser run with the switch off: only getUpdates.

### Telegram API calls of the switch
- ON: `setChatMenuButton {menu_button:{type:"web_app",text:"打开面板",web_app:{url}}}` (no chat_id = default for all private chats) + `setMyCommands {commands:[start 打开面板, me 已用流量和到期时间, sub 我的订阅链接, help 帮助], scope:{type:"all_private_chats"}}`.
- OFF: `setChatMenuButton {menu_button:{type:"default"}}` + `deleteMyCommands {scope:{type:"all_private_chats"}}`. Never switched on = no call at all. A failed sync is retried by the poll loop (back-off 30 s → 10 min).
- Runtime (switch on): sendMessage (+ inline web_app button), copyMessage, setMessageReaction 👌, sendPhoto (multipart once, then file_id), editMessageText + answerCallbackQuery (/unbind confirm). getUpdates unchanged (message + callback_query).

### Measured (lab, prod-DB copy, netns, fake Telegram with 25 s empty long polls)
- Switch OFF idle 10 min: RSS 45.7 → 49.3 MB, goroutines 37, threads 8, fds 11–12.
- Switch ON, 30 TG users bound (real flow), idle 10 min: RSS 46.4 → 51.9 MB, goroutines 37, threads 9, fds 11–12.
- 30-recipient broadcast with a 147 KB image: 29.8 s (≈1/s), 30 sendPhoto = 1 upload + 29 file_id re-sends, RSS 48.9–49.9 MB during, 51.6 MB 60 s later; 58 getUpdates in 695 s.

### Desktop window size
- Telegram Desktop (tdesktop) Mini App panel inner size `botWebViewPanelSize: size(384px, 694px)` (Telegram/SourceFiles/payments/ui/payments.style, scaled by the interface scale). macOS / Web K / Web A / Unigram: no official number found → check after release.

### Only checkable with real Telegram (after release)
- Real window sizes (macOS, Web K/A, Unigram) and 全屏 on each; expand() on Android/iOS; header colour.
- CN reachability: the panel URL from a phone without a system proxy; telegram.org script (fallback covers it: launch-hash login + postEvent bridge, no BackButton then).
- initData from real clients (with `signature`; both HMAC variants accepted).
- Telegram Web (iframe): cookie blocked → Authorization header from sessionStorage; WS realtime via `?secret=`.
- File inputs (发送通知 image, brand upload) and clipboard inside the Android/iOS WebViews; reactions (fallback text 「已发送」).
- Relay of media kinds in real chats; replies inside a group admin chat (bot privacy mode delivers replies to its own messages).

### Gates
- vet 0; SQLite `go test ./...` ok except known flake TestLandingRateTrackerMemoryFootprint (passes alone); new tgbot tests -race ×3 ok; contract TestTelegramPanelContract + TestTelegramBotContract SQLite + PG ok; PG handler 726 s / repo 1162 s / contract 1271 s ok; tsc 0; eslint: 0 errors on new files, user.tsx 7 errors = base (pre-existing); build ok; CI 49635751683 green (b9d8d726).

## Round 2 (user 12-16)

Task `tg-miniapp-417-r2` (Claude xhigh, BUILD ONLY — no release, no prod, no real Telegram calls). Same branch/worktree, from 34d105ee.
User 12-16: round 1 OK; asked for full-length framed shots, a typable 授权码, a light 「我的状态」 page first, a 「接收通知」 switch and strict send rules (「这个一定要测试准确」).

### Decisions
- 授权码 = 8 chars from `ABCDEFGHJKMNPQRSTUVWXYZ23456789` (no 0/O/1/I/L), shown `ABCD-2345`; the same code in the link `?start=u_ABCD2345` and typed (`ABCD2345`, `abcd-2345`, `/bind …`, `/start …`, spaces/dashes/full-width ignored), private chats only. Hashed (SHA-256), single use, 7 days, regenerate revokes. Round-1 22-char codes are gone (never released).
- Admin-chat `/start <CODE>` keeps working: `/start X` is matched against the pending admin code first (in memory, 10 min), then as a 授权码; a new 授权码 is never equal to the pending admin code (and a new admin code never equals a pending 授权码) → one string can never mean both.
- Brute-force guard: per Telegram chat 5 wrong codes / 10 min → 「尝试太多，10 分钟后再试」; global 60 wrong / 10 min across all chats. Malformed text is not a try.
- 接收通知 per Telegram user (`tg_user_pref`, default ON = no row), also remembers 「已屏蔽机器人」 (403 blocked) until the user writes to the bot again. Dropped when the Telegram user's last link goes (re-bind = default ON).
- ONE eligibility function `tgbot.CheckSend` (policy: notice / notice incl. expired / 1-to-1 reply) used by the recipient preview, every single broadcast send (checked again right before it), the admin reply relay and any future automatic user notice.
- Notice rule: ≥1 selected account still linked to that Telegram user, existing, not 停用, not expired (unless 「也发给已过期的用户」), AND 接收通知 ON AND not blocked. Reply rule: ≥1 linked existing non-停用 account (接收通知 / expiry ignored).
- User delete / 解绑 (admin, user, /unbind, re-bind to another TG) in ONE transaction: link + bind code gone; if that Telegram user has no link left: its relay rows lose the Telegram id (tombstone → admin reply refused 「该用户已删除或已解绑，未发送」) and its pref row is deleted.
- TG-issued JWT carries `tg:<telegram id>` (password tokens unchanged); the JWT middleware + WebSocket refuse it once that link is gone (same 401 as a deleted user, 5 s cache, invalidated at once).
- 「我的状态」 = new lazy route `/tg` (no layout), one call `POST /api/v1/tg/status`; Mini App start at `/` → `/tg`; 「打开完整面板」 → `/dashboard` (`/myhome` when restricted); full panel root shows Telegram's BackButton → `/tg`.

### Checklist
- [x] R2-1. Plan section (this) + base check (branch head 34d105ee, CI green)
- [x] R2-2. 授权码: new alphabet/normalize/hash/format, link + typed parsing (`/start`, `/bind`, plain), admin-code precedence + no-collision guard, wrong-code limiter (chat + global), plain /start guide
- [x] R2-3. `tg_user_pref` model + repo (notify, blocked), cleanup of orphan relay rows + prefs in DeleteUserCascade / unbind / re-bind (one transaction)
- [x] R2-4. `tgbot.CheckSend` + Panel hooks (NoticeCheck, ReplyCheck, SetNotify, MarkBlocked, ClearBlocked); broadcast re-checks before every send, skipped results, blocked memory; admin reply refused when deleted/unbound/disabled
- [x] R2-5. Bot: /notify on|off|status + buttons, /me 「我的状态」+「打开完整面板」, relay header status tags, command menu + /notify
- [x] R2-6. JWT `tg` claim + authstate link check (middleware + WS)
- [x] R2-7. API: `tg/status`, `tg/notify`, recipients preview with reasons + totals + includeExpired, broadcast skipped/includeExpired, directory notify/blocked, link code view (code + text)
- [x] R2-8. Go tests (fake TG): every case in the brief's §5 + contract test (SQLite + PG) for the delete cascade / JWT / broadcast
- [x] R2-9. Frontend: `/tg` status page (cards, sub client select + copy, 通知 switch, admin 管理 card + TG 绑定 list), start route, BackButton → /tg, bind dialog with 授权码, 个人中心 notify switch, broadcast dialog (checkbox, reasons, totals)
- [x] R2-10. Gates: vet, go test SQLite, PG handler/repo/contract, tsc, eslint (changed), build
- [x] R2-11. Lab on prod-DB copy: ~10 real accounts in the states, broadcast via fake TG, result table; full-length TG-framed shots (DSF 1 + one DSF 3 set), gallery update (round 1 → 「第一轮」)
- [x] R2-12. Resource numbers (idle + 30-recipient broadcast), push, CI green, clean lab, summary

### Round 2 notes
- Backend: `tgbot/notice.go` (CheckSend + reasons), `tgbot/panel.go` (授权码 routing + limiter, /notify, /me buttons, relay tags, admin reply check, broadcast re-check per send + blocked memory), `tgbot/webapp.go` (code alphabet / normalize / format, PathURL), `handler/tgpanel.go` (Recipient/SetNotify/SetBlocked/CodeTaken hooks, tg/notify, link view notify, code view, preview reasons + totals, broadcast skipped/includeExpired), `handler/tgstatus.go` (tg/status), `repo/repository_tgpanel.go` (prefs, orphan cleanup, forward counts), `model.TGUserPref` (+ `tg_broadcast_log.skipped/include_expired`), `auth` tg claim, `authstate.CheckTG`, middleware + WS.
- Frontend: `pages/tg-status.tsx` (/tg, lazy, 11.9 kB / 4.3 kB gz), `components/tg/tg-links-dialog.tsx`, bind panel (授权码 + notify row), broadcast dialog (reasons, totals, checkbox), gate start → /tg, BackButton panel root → /tg.
- Who gets a 发送通知 (checked again right before EACH send): ≥1 of the addressed accounts still linked to him, existing, not 停用, not expired (unless 「也发给已过期的用户」); 接收通知 on; not known to block the bot. Admin reply: still bound + ≥1 linked account not 停用 (expiry / 接收通知 ignored). Messages from users always reach the admin (also expired / 停用 / notify off).
- Tests: `notice_test.go` (CheckSend 29 cases, typed formats, limiter per chat + global, admin chat code, /notify, broadcast rules incl. delete during the run, relay/reply rules) + `TestTelegramNoticeContract` (SQLite + PG: real handler, delete cascade, JWT, previews, 5 broadcasts). Mutation checks: disabling the notify rule, the per-send re-check or the orphan cleanup each fails the tests.
- Lab (prod-DB copy, netns, fake Telegram): 11 accounts bound by typed 授权码 (7 forms), 39/39 checks; broadcasts A (default) / B (也发给已过期) / C (by server Seednet) tables in the gallery. Gallery: http://104.145.236.29:8791/tg-miniapp-417/ (round 1 → r1.html).
- Measured (lab, switch on, 30 bound, fake Telegram 25 s polls): idle 10 min RSS 45.5 → 52.5 MB, goroutines 37, threads 8, fds 11–12; 30-recipient broadcast with image 29.8 s (1 upload + 29 file_id), RSS ≈ 48.9 MB during.
- Gates (r2): vet 0; SQLite `go test ./...` 30 packages ok; PG handler 456 s ok, repo 544 s ok, contract 1749 s ok except the known flake `TestUserAccessCleanupContract/postgres` line 284 (plan 321 code; failed 1/40 on the base in app-phone-entry-one-r2; passes 3/3 alone here); TG contracts SQLite + PG ok; tgbot + authstate `-race` ×3 ok; tsc 0; eslint 0 on the 8 changed frontend files; build ok; CI green. Switch-OFF idle 10 min: RSS 45.3 → 50.3 MB, goroutines 37. NOT released — fork.213 after the user OKs the round-2 screens.

## Release
- [x] Released in **fork.213** (plan 418) 12-16 21:02 TW, panel only, no OTA; switch 「TG 面板（Mini App）」 ON 21:18 TW;
  one 授权码 generated for imolr (owner tries binding himself). Real-Telegram checks (window sizes, CN reachability,
  initData from real clients, web TG, file pickers, 👌) are with the owner.

