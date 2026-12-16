# 418 — Release fork.213: plan 417 「TG 面板」 (Telegram Mini App + 绑定 + 我的状态 + 接收通知 + 发送通知), then switch ON

User 12-16: 「我感觉没什么问题，那你就发布吧，如果不影响其他用户的话就直接可以发布了」. Feature approved as built (branch
`feature/3.0.27-417-tg-miniapp` @ e8ddc9d8). Hard condition: no effect on other users — nothing they see or use changes,
no messages to anyone. Panel only, no agent OTA.

Release branch `maintenance/3.0.27-fork.213-tg-miniapp` = feature branch + merge of `maintenance/3.0.27-fork.212-app-cred-verify`
(e9109ccc, plan 416 docs only) + this doc. Tag `3.0.27-fork.213`.

## Checklist
- [x] 0. Read briefs/summaries/plan 417 + memories; no other release/OTA worker running (`flvx-w-*` = only this task)
- [x] 1. Scope check: diff vs fork.212 touches only go-backend / vite-frontend / plans (no go-gost, install scripts, compose, CI, go.mod, package.json)
- [x] 2. Release branch + plan doc 418
- [x] 3. Gates on the final tree: go vet, go test SQLite, PG handler/repo/contract, tsc, eslint (touched files), npm build
- [x] 4. Prod-copy check (unshare -n, fork.212 vs fork.213 binaries on copies of the prod DB): subscriptions identical, schema diff = only TG tables/columns, tg_bot_* config + tg_bot_chat untouched, switch OFF after migration
- [ ] 5. Push branch, CI green; tag 3.0.27-fork.213, Images green; release Latest, assets = fork.212 set, PINNED/REPO, gost sha256
- [ ] 6. Baseline before swap (5 busiest forwards diagnose, node/forward/landing states, subs via CF, bot last_run)
- [ ] 7. Prod backup + rollback dir pre-fork213-*, prune (KEEP=1), swap (compose image sed only)
- [ ] 8. Panel check after swap (switch still OFF): diagnose before = after, agents online, states identical, subs byte-identical, logs 15 min 0 panic, pages load, bot unchanged
- [ ] 9. Switch 「TG 面板（Mini App）」 ON via admin API; Bot API read-only check (menu button + commands); HTTPS checks (`/?tgapp=1`, `/tg`, webapp/login garbage → clean refusal)
- [ ] 10. One 授权码 for imolr (user 1) via the admin API (not used by us)
- [ ] 11. Prod screenshots (390 px DSF 1, read-only) → `/root/mmwx-preview/tg-miniapp-417/prod/`, gallery link
- [ ] 12. RELEASE-LEDGER row, memories, plan 417 release items, `docs(plan): mark fork.213 rollout complete`

## Rollback
- First undo: switch OFF (admin API / Telegram card) → `setChatMenuButton default` + `deleteMyCommands`.
- Full: `/opt/flvx-svc/rollback/pre-fork213-*/rollback.sh` → fork.212 (new TG tables stay, unused by 212, harmless).

## Notes
- Gates (12-16, final tree = e8ddc9d8 code + docs): vet 0; SQLite `go test ./...` ok; PG handler 757 s ok, repo 1794 s ok,
  contract 1487 s ok (known flake TestUserAccessCleanupContract/postgres did not fire); tsc 0; eslint on the 24 changed
  frontend files: user.tsx 7 errors / registry.ts 0 = same rules and counts as the fork.212 base files (no new problems);
  `npm run build` ok. Branch CI 49789666686 green.
- Prod-copy check (unshare -m -n, paneld fork.212 from the prod image vs fork.213 built from the tree, prod-DB copies, 3 runs):
  15 subs × 8 client UAs = 120/120 byte-identical; 84 API views (admin forward/node/user/tunnel/landing lists + every
  user's forward/landing lists) identical apart from `bestPick.updatedAt` (startup timestamp, ms apart); no new keys in
  existing responses. Schema: only + tg_broadcast_log (incl. skipped/include_expired), tg_relay_map, tg_user_bind_code,
  tg_user_link, tg_user_pref + 7 indexes; no existing table changed; row counts of all 114 tables equal.
  tg_bot_last_run/profile/secret/token unchanged, tg_bot_chat identical (1 row), tg_bot_webapp absent (= OFF); garbage
  initData → `{"code":-1,"msg":"TG 面板没有开启，请用浏览器登录"}`. Lab bot could not reach Telegram (no network).
- Bot API before (read-only): menu button `commands`; all_private_chats commands empty; default scope = an old 16-command
  list from earlier software (untouched by the switch: it only writes/deletes the all_private_chats scope).

