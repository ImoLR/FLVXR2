# Plan 354 — release fork.192 (plan 353, 利群汇聚 deferred collapse, option C)

User 11-30 ~23:xx TW after the gallery /leikwan-accordion-defer/: 「感觉好像没什么问题，发布吧。」 → release 353 exactly as
built (option C, `LK_CLOSE_PENDING_ON_SCROLL_STOP = true`). 落地 same fix still not answered → 落地 unchanged.

Branch `maintenance/3.0.27-fork.192-leikwan-defer` = fork.191 branch head 0b51801b fast-forwarded to
`feature/3.0.27-353-leikwan-accordion-defer` @ 9f49a504 (code b521000e). Frontend only (利群汇聚 5 files + new
lk-accordion.ts), no backend change, no DB change, no agent OTA, App unchanged. Prod before = fork.191.

## Tasks

- [x] Release branch = fork.191 head fast-forwarded to 353 head (0b51801b is an ancestor, verified; prod = fork.191 verified)
- [x] Gates: npm build ok, tsc 0, eslint 0 (changed files), go vet ok, SQLite ./... 30/30 packages ok (backend = fork.191). node_modules hard-linked from the 353 worktree (same package.json)
- [ ] Push branch, tag 3.0.27-fork.192, branch CI + Images green, Latest, 10 assets = fork.191 set, PINNED_VERSION/REPO ok, gost sha256 ok
- [ ] Backup + rollback dir /opt/flvx-svc/rollback/pre-fork192-* (→ fork.191), panel swap, prune to the 2 newest
- [ ] Light checks: nodes / servers / landing nodes / forwards identical, redeploys failed=0, 15 min logs clean, probe, subs via CF byte-identical (last_pull restored), 利群 config identical
- [ ] Read-only prod UI check of 利群汇聚 (phone 390 125 % + desktop): user case Δy 0, room case Δy 0, one 「专线」 button; 转发 / 隧道 / 落地 / 订阅 = fork.191
- [ ] Ledger 353 → 已发布 (fork.192), memories, plan 353 checklist, worktree cleanup

## Status

In progress.
