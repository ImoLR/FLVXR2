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
- [ ] 5. Frontend: picker rule (fresh launch at root → picker, last used first + 「上次使用」), picker restyle
- [ ] 6. Frontend: 「我的状态」 redesign (header + small 到期, 订阅, 流量 总/入口/落地→节点 方案 A tree, 状态/通知/管理/打开完整面板), eye-catching 切换账号
- [ ] 7. Lab on a COPY of the prod DB (netns, fake TG), accounts usb2 60 / imolr 1 (+60 linked) / ns-robot 79 / ns-pccly 80; 改前 shots from the fork.213 build
- [ ] 8. Mockups: 方案 B (stacked share bar + 按服务器/按节点) static, optional 方案 C; bot message bubbles 改前 / 改后 (light + dark)
- [ ] 9. Gallery `/root/mmwx-preview/tg-status-419/` (简体 captions, DSF 1 + one DSF 1.25 set, light + dark, picker before/after, desktop TG ~450 px)
- [ ] 10. Gates: vet, go test SQLite + PG handler/repo/contract, tsc, eslint (changed files), build
- [ ] 11. Push branch, CI green, clean lab copy + secrets, summary (runs/tg-status-redesign-419/summary.md); NOT released

## Notes
