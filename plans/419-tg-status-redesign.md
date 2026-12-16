# 419 — TG Mini App 「我的状态」 redesign + account picker fix + layered bot messages

Task `tg-status-redesign-419` (Claude xhigh, BUILD ONLY — no release, no prod, no real Telegram calls).
Base: tag `3.0.27-fork.213` (54dbcda1). Branch `feature/3.0.27-419-tg-status-redesign`, worktree `/root/projects/flvxx/flvxx-419`.
Brief: `/root/flvx-workers/runs/tg-status-redesign-419/brief.md`. Gallery `/root/mmwx-preview/tg-status-419/` (http://104.145.236.29:8791/tg-status-419/).
Release later = fork.214 after the owner OKs the screens.

## Owner feedback (12-16 night, real Telegram with imolr + usb2 bound)
- A. With 2 accounts bound the picker never showed (remembered `flvx:tg-last-uid` was sent as userId → straight login).
- B. 「我的状态」 looks plain/grey, 「切换账号」 not noticed → redesign in the panel's 主页 look, new order:
  账号 header (+ small 到期) → 订阅 (copy) → 流量: 总流量 → 入口服务器 → 落地服务器 → 节点 (我的节点, sorted by used) → 状态 / 通知 / 管理 / 打开完整面板.
- C. Bot messages read flat → parse_mode HTML with icons, bold titles, status markers, text bars, `<code>`, expandable blockquotes, icon buttons; /me = same order/data as 我的状态.

## Decisions
- Picker rule: ≥2 linked accounts AND this boot is a fresh Telegram launch (launch hash `#tgWebAppData=` present) at the root (`/` = menu button / `/?tgapp=1`) → always the picker (no userId sent), last-used first with 「上次使用」. Deep links (`/dashboard?tgapp=1`, `/tg?tgapp=1` from /me) and in-app reloads (no launch hash) keep the last pick. 「切换账号」 → picker (as before). One account → straight in.
- `GET|POST /api/v1/tg/status` gains `traffic` (one builder, also used by the bot's /me): period (start / next reset), 入口服务器 rows (= the 主页 「服务器流量」 rows with the entry role), 落地服务器 rows (landing role / servers holding the user's nodes) each with its 我的节点 (name, 本期已用 = billed in+out, node limit), all from data the panel already has (UserServerTraffic + the 落地 monitor snapshot already read by this endpoint). No new counters, no probes, no polling.
- Bot texts: `parse_mode=HTML`, every dynamic value html-escaped; visible length capped (tags closed on cut); a Telegram 400 「can't parse entities」 → resend once as plain text (tags stripped). Relay to admins and admin-typed broadcast bodies stay plain (unchanged).

## Checklist
- [x] 0. Plan doc, worktree check (clean, = tag fork.213), deps
- [x] 1. Backend: status traffic builder (entries / landings + nodes, sorted), tg/status `traffic`, user-scoped; /me Summary from the same builder
- [x] 2. Backend: tgbot HTML toolkit (escape, bar, cap with tag closing, strip fallback), SendMessage/EditMessage HTML + plain fallback
- [x] 3. Backend: bot texts → HTML (welcome, start, help, notify, me, sub, unbind ask/done/cancel, unbound guide, code errors, too many, no admin) + icon buttons (📊 我的状态 · 📱 打开完整面板 · 📎 订阅 · 🔔 通知)
- [x] 4. Go tests: hostile names escaped, cap with entities, fallback path, /me usb2-like content, status traffic builder (user scoped, sorting, admin)
- [x] 5. Frontend: picker rule (fresh launch at root → picker, last used first + 「上次使用」), picker restyle
- [x] 6. Frontend: 「我的状态」 redesign (header + small 到期, 订阅, 流量 总/入口/落地→节点 方案 A tree, 状态/通知/管理/打开完整面板), eye-catching 切换账号
- [x] 7. Lab on a COPY of the prod DB (netns, fake TG), accounts usb2 60 / imolr 1 (+60 linked) / ns-robot 79 / ns-pccly 80; 改前 shots from the fork.213 build
- [x] 8. Mockups: 方案 B (stacked share bar + 按服务器/按节点) as a lab-only build (not committed), no 方案 C (none clearly better); bot message bubbles 改前 / 改后 (light + dark)
- [x] 9. Gallery `/root/mmwx-preview/tg-status-419/` (简体 captions, DSF 1 + one DSF 1.25 set, light + dark, picker before/after, desktop TG ~450 px)
- [x] 10. Gates: vet, go test SQLite + PG handler/repo/contract, tsc, eslint (changed files), build
- [x] 11. Push branch, CI green, clean lab copy + secrets, summary (runs/tg-status-redesign-419/summary.md); NOT released

## Notes

### What was built
- Backend: `handler/tgstatus_traffic.go` (`tgTrafficOf`: UserServerTraffic rows split into 入口 / 落地, the user's own landing nodes from the 落地 monitor snapshot attached to their server by quota key — native = node:<agent id>, shared = landing:<id> — most used first; 不限 + unused + no node rows hidden with a count; admins: own nodes only, server used = sum of the nodes), `handler/tgstatus.go` (`tgStatusCoreOf` shared by `tg/status` and the bot's `/me`; admins read the admin snapshot filtered to their own nodes), `handler/tgpanel.go` (Summary from the core; pick accounts carry `expTime`), `repo`: unused `TGUserCounts` removed.
- Bot: `tgbot/html.go` (Esc, Bold, Code, TextBar, CapHTML with tag closing, VisibleLen, StripHTML, `Client.SendHTML` / `EditHTML` = parse_mode HTML + one plain resend on 400 「can't parse entities」), `tgbot/panel_text.go` (all user-facing texts), `panel.go` (reply = HTML + cap; icon buttons; quick buttons `tgp:me` / `tgp:sub` / `tgp:notify`; /sub copy hint once). Relay to admins and admin broadcast bodies unchanged (plain).
- Frontend: `utils/tg-webapp.ts` (`isMenuLaunch`: launch hash at boot + path `/`), `components/tg/telegram-gate.tsx` (picker rule + restyle), `components/tg/tg-ui.tsx` (tinted Tag / IconTile / Section / Bar / Avatar / dates), `components/tg/tg-traffic.tsx` (总流量, ServerRow = 主页 服务器流量 row, 落地 → 节点 tree on the teal tree line, top 5 nodes / 6 servers + 展开全部), `pages/tg-status.tsx` (new order). /tg chunk 21.1 kB (7.1 kB gz; was 11.9 / 4.3).

### Lab (prod-DB copy, netns, fake Telegram)
- Real accounts: usb2 60 (entries Dmit Nathan + 沪台IPLC 100 G, Boil Hinet 158 1000 G with nodes vless 直连 / ss 禁直连, Tcscloud Seednet 备用线路), imolr 1 (9 landing servers, 16 nodes), ns-robot 79 (no sub, entry only), ns-pccly 80 (exp 12-17, no reset). The owner's Telegram 5746613245 already links 1 + 60 in the copy.
- 9/9 browser checks: picker shows on menu open with a remembered account (usb2 first), pick → usb2 page, deep link /tg keeps the pick, 切换账号 → picker, single account → straight in, imolr list folds after 6, HTML fallback.
- Gallery http://104.145.236.29:8791/tg-status-419/ (52 shots).

### Gates
- vet 0 (06aa7265 and final head). tsc 0, eslint 0 on the 6 changed frontend files, `npm run build` ok.
- SQLite `go test ./...`: 29 packages ok; tests/contract failed only on the two TG contract pins of the old welcome text (「绑定好了：」, compiled before 6b3fb1b8 updated them) → tests/contract + tgbot re-run on the final head: ok (250 s).
- PG (FLVX_POSTGRES_TEST_DSN, `-timeout 60m`): handler ok 983 s, repo ok 2096 s, contract 1951 s: all ok except `TestLeiKwanEndInContract/postgres` 「no sample」 (line monitor bucket; code not touched here) — passes 3/3 alone on the base fork.213 and 3/3 on this head; the full run was under heavy parallel load (lab + SQLite contract).
- tgbot `-race` ×2 ok. New tests: `TestTGStatusTraffic` (SQLite + PG), `TestHTMLEscapesHostileNames`, `TestCapHTMLKeepsMarkupValid`, `TestTextBar`, `TestMeTextUsb2`, `TestMeCommandHTML`, `TestHTMLFallbackToPlain`, `TestLongMessageCapped`.
- CI 49844619854 green (6b3fb1b8). Status call in the lab: 5–16 ms per open (fork.213 2–8 ms), measured while PG tests loaded the box.
- NOT released. Release later = fork.214 (panel only, no OTA, no schema change).

