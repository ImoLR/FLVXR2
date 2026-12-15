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
- [ ] 14. Gates: vet, go test (SQLite), PG handler/repo/contract, tsc, eslint (changed files), build
- [ ] 15. Lab on prod-DB copy + playwright TG mock (signed initData) + screenshots gallery `/root/mmwx-preview/tg-miniapp-417/`
- [ ] 16. Resource numbers (RSS / goroutines idle 10 min + 30-recipient fake broadcast)
- [ ] 17. Push branch, CI green, clean lab copies, summary

## Notes
