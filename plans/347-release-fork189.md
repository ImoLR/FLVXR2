# 347 — Release fork.189: plan 346 利群汇聚 less small text on fork.188

Task `release-fork189-leikwan-less-text` (Claude high worker, 11-30 TW).
User decision 11-30 ~04:30 TW after gallery /leikwan-less-small-text/: 「可以，你安排发货。」 → release as built.

## Scope
- Base: `maintenance/3.0.27-fork.188-phone-entry` @ 34d6f364 (prod fork.188).
- Fast-forward: `feature/3.0.27-346-leikwan-less-small-text` @ 34e0264a (fork.188 branch already merged in).
- Frontend only (16 利群汇聚 files + shared flow-strip.tsx 利群 variant). No backend, no DB column, no agent OTA.
- Branch `maintenance/3.0.27-fork.189-leikwan-less-text`, tag `3.0.27-fork.189`.

## Checklist
- [x] Verify prod = fork.188; branch from the fork.188 head (fast-forward to 346 34e0264a)
- [x] Gates: npm build + tsc + eslint on changed files; go vet + SQLite ./... (backend tree = fork.188)
- [ ] Push branch, tag 3.0.27-fork.189, CI + Images green, Latest, 10 assets, gost sha256
- [ ] Pre-swap baseline (states, subs, 利群), no other worker mid-OTA, no idle.py re-sample running
- [ ] Prod backup pre-fork189-*, panel swap (marker SWAP-IN-PROGRESS)
- [ ] Post-swap light checks: states identical, redeploys failed=0, logs 15 min, subs byte-identical via CF
- [ ] Read-only prod UI check: 利群汇聚 flow strip, ⓘ opens, small text ≈ gallery; 转发/隧道 flow strips unchanged
- [ ] Prune backups to the 2 newest after the swap
- [ ] Ledger row 346 → 已发布; memories fork-release-and-deploy + app-phone-entry-one; plan 346 checklist done
- [ ] Remove worktrees flvxx-346 + flvxx-344 if pushed and unused

## Notes
- Gates (11-30 04:35–04:36 TW): go vet ok; SQLite ./... 30/30 packages ok (go test cache: backend tree identical to fork.188);
  npm run build ok; tsc --noEmit 0 errors; eslint on the 17 changed frontend files 0 problems.
