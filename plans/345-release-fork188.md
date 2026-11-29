# 345 — Release fork.188: plan 344 App 利群汇聚 one entry picker on fork.187

Task `release-fork188-phone-entry` (Claude high worker, 11-30 TW).
User decision 11-30 ~00:20 TW after gallery /app-phone-entry-one/: 「其实没什么问题」 → release, no further screenshot OK.

## Scope
- Base: `maintenance/3.0.27-fork.187-my-nodes-v3` @ 69d3c4bd (prod fork.187).
- Fast-forward: `feature/3.0.27-344-app-phone-entry-one` @ dc8d9cf8.
- Panel only (frontend + backend: 手机备线 dropped from caps/preview). No DB column, no agent OTA.
- Branch `maintenance/3.0.27-fork.188-phone-entry`, tag `3.0.27-fork.188`.
- App private prerelease `v1.0.11-panel` in ImoLR/leikwan-local-bridge → e937557 (signed APK vc5 + SHA256SUMS).

## Checklist
- [x] Verify prod = fork.187; branch from the fork.187 head (fast-forward to 344 dc8d9cf8)
- [ ] Gates: go vet, go test SQLite ./..., npm build (PG skipped: tree = dc8d9cf8 + this doc, branch CI 46282156498 green incl. PG contract)
- [ ] Push branch, tag 3.0.27-fork.188, CI + Images green, Latest, 10 assets, gost sha256
- [ ] Pre-swap baseline (states, subs, 利群), no other worker mid-OTA, no idle.py re-sample running
- [ ] Prod backup pre-fork188-*, panel swap (marker SWAP-IN-PROGRESS)
- [ ] Post-swap light checks: states identical, redeploys failed=0, logs 15 min, subs byte-identical via CF
- [ ] Read-only prod check: 换主入口 preview 百度云广州 → 阿里广州 = 「功能不变」; browser 授权 unchanged; normal user unchanged
- [ ] Prune backups to the 2 newest after the swap
- [ ] App prerelease v1.0.11-panel → e937557 + APK + SHA256SUMS, asset sha256 verified
- [ ] Delete Android build cache (/root/.cache/leikwan-android-build + android-wt/app/build)
- [ ] Ledger row → 已发布; memories fork-release-and-deploy + app-phone-entry-one; plan 344 checklist done
- [ ] Remove worktree flvxx-344 once pushed

## Notes
