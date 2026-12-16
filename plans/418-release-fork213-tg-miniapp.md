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
- [ ] 3. Gates on the final tree: go vet, go test SQLite, PG handler/repo/contract, tsc, eslint (touched files), npm build
- [ ] 4. Prod-copy check (unshare -n, fork.212 vs fork.213 binaries on copies of the prod DB): subscriptions identical, schema diff = only TG tables/columns, tg_bot_* config + tg_bot_chat untouched, switch OFF after migration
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
