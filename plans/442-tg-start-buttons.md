# 442 — TG bot /start + welcome: greeting + buttons only (no numbers)

Owner 12-20 (voice; coordinator proposal accepted 「先按你推荐的改吧，然后做出来看看效果」):
the 流量 numbers are already on the Mini App 流量与订阅 page, so the chat message
after /start (and the welcome after a bind) should not repeat them — a short
greeting and buttons to jump in. BUILD ONLY from `3.0.27-fork.221` (= prod),
branch `feature/3.0.27-442-tg-start-buttons`; the fork number is picked at release.

## Design
- /start of a bound user and the welcome after a bind:
  ```
  (✅ <b>绑定成功</b>)            ← welcome only
  👋 你好，<b>usb</b> · <b>usb2</b>   ← > 3 accounts: first 3 + 「等 N 个账号」 (N = total)
  🔴 usb2 已过期 <b>3</b> 天        ← only when something is wrong (one line per affected account)
  点下面的按钮查看 👇
  ```
  Problem per account, most severe wins: ⚪ 已停用 > 🔴 已过期 N 天 > 🔴 流量已用完
  (FlowGB < 99999, total > 0, used ≥ total — same rule as /me's 「已用完」).
  Normal / 快到期 / 长期 / 永久 → nothing. **Single account: the name is dropped
  from the problem line** (`🔴 已过期 3 天`) because it is right above in the greeting.
- Names = login name (Account.Name, as /me), escaped with EscLine, cut at 20 runes
  so a long name does not wrap badly; between names 「NBSP· 」 so a wrapped line
  ends with 「·」 instead of starting with it.
- Same reads as before (Linked + one Summary per account). A failed Summary →
  noteErr + the account's own Status/ExpTime (from Linked) only: 停用/过期 still
  shown, no 流量 line; the greeting + buttons always go out.
- mainButtons: row 1 📊 流量与订阅 (full width) · row 2 🛰 线路状态 · 📎 订阅 ·
  row 3 📱 完整面板. Same targets. Fallback without a usable Mini App URL unchanged
  (📱 打开面板 + 📎 订阅).
- Unchanged: /me (2-line numbers per account; only its buttons follow the shared
  layout), unbound /start, /sub, /help, /notify, /unbind, relay, broadcasts, Mini App.

## Tasks
- [x] panel_text.go: GreetText / StartText / WelcomeText + problemLine + usedUp
- [x] panel.go: greetSummaries (same reads), /start + bindUser use it; mainButtons 1/2/1
- [x] tests: single normal (no numbers), multi + 「等 N 个账号」, each problem kind,
      welcome, summary-failure fallback, button rows 1/2/1, fallback buttons, /me unchanged
- [x] go vet + go test ./internal/tgbot/... ./internal/http/handler/... (SQLite)
- [x] screenshots from real text (prod DB copy, deleted afterwards) → gallery /tg-start-442/
- [x] commit + push, CI green (code ebde64a4, CI 50605804903: agent / backend / frontend / PG contract all green)
- [x] RELEASE-LEDGER row 442 「待发布」, summary (runs/tg-start-buttons-442/summary.md). BUILD ONLY — release when the owner OKs the shots.

## Results
- go vet ./... 0; `go test ./internal/tgbot/...` ok; `go test ./internal/http/handler/...` (SQLite) ok 287 s.
  Handler package not touched (PG not needed).
- Gallery http://104.145.236.29:8791/tg-start-442/ — real texts from the branch code
  (改后) and fork.221 code (改前) for accounts read from a prod DB copy through the
  real tgPanel adapter (copy deleted). Real: imolr, imolr + usb2 (owner TG), usb2
  welcome, @sure 流量已用完, test-ns-fx 已停用. 概念: ns-summer-ovo 已过期 (prod has
  no expired user; exp moved on the copy), 4 accounts on one TG.

## 第二轮 · 联系管理员 (owner 12-20)
The new short /start no longer told users they can message the admin through
the bot (plan 417 relay). Owner: 「可以直接加一个这个说明比较好一点」.
- New callback button 「💬 联系管理员」 (`tgp:contact`, own private chat only like
  every tgp:* button). mainButtons rows **1 / 2 / 2**: 📊 流量与订阅 ·
  🛰 线路状态 + 📎 订阅 · 📱 完整面板 + 💬 联系管理员. Fallback (no usable Mini App
  URL): 📱 打开面板 · 📎 订阅 + 💬 联系管理员. Shared by /start, the welcome and /me.
- Tap → spinner stopped + one message (TextContact):
  `💬 <b>联系管理员</b>` / 直接在这里发消息给我（文字、图片、语音都行），我会转给管理员。 /
  管理员的回复也会发到这里。 Nothing goes to the admins.
  - no admin chat other than this one → TextNoAdmin instead (same as a failed relay);
    a failed chat-list read counts as 「has admins」 (the relay then reports itself).
  - unbound → toast 「还没有绑定面板账号」, no message (= the other quick buttons);
    停用 / 过期 accounts are linked → same hint (their messages are relayed too).
  - the chat is itself an admin chat (prod: the owner's TG is the only one) → toast
    「你就是管理员：这里发的消息不会转发（用户点这个按钮会看到转发说明）」, no message
    (an admin chat's messages are never relayed).
  - repeated taps: noticeAllowed("contact", chat, 10 s) — within 10 s only the
    spinner is stopped.
- /help and everything else unchanged.

### Tasks
- [x] panel.go: ContactButtonText / TextContact / cbContact, mainButtons 1/2/2 + fallback, contactCallback + relayTargets
- [x] tests: layout 1/2/2 + fallback shape, /start + /me + welcome buttons, contact text, no admin, repeat within 10 s, 停用, unbound, admin chat
- [x] go vet + go test ./internal/tgbot/... ./internal/http/handler/... (SQLite) — vet 0, tgbot ok, handler ok 284 s
- [x] screenshots (prod DB copy, deleted afterwards) → top of gallery /tg-start-442/ (owner /start, usb2 tap → hint, owner tap → toast, no-admin, fallback; light + dark, 1×)
- [x] commit + push, CI green (code 7ef63a8b, CI 50608224565: agent / backend / frontend / PG contract all green; merge with fork.222 clean)
- [x] RELEASE-LEDGER row 442 note r2 (still 「待发布」), summary runs/tg-start-buttons-442-r2/summary.md. BUILD ONLY.
