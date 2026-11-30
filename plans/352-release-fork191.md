# Plan 352 — release fork.191 (plans 350 + 351, 利群汇聚)

User 11-30 evening TW after both galleries (/leikwan-chips-entry/ and /leikwan-accordion-line/):
「可以发布试一下吧，发布吧。然后我让我朋友试一试。」 → release 350 + 351 exactly as built. The open 351 questions
(落地 page same fix? clamp case near the top OK?) were not answered → no change, 落地 stays as is.

Branch `maintenance/3.0.27-fork.191-leikwan-350-351` = fork.190 branch head 13d3599b fast-forwarded to
`feature/3.0.27-351-leikwan-accordion-line` @ 3a94db5b (350 @ bfedd2d8 + 351). Frontend only, no backend change,
no DB change, no agent OTA, App 1.0.11-panel unchanged. Prod before = fork.190.

## Tasks

- [x] Release branch = fork.190 head fast-forwarded to 351 head (13d3599b is an ancestor, verified)
- [ ] Gates: npm build + tsc + eslint (changed files), go vet + SQLite ./...
- [ ] Push branch, tag 3.0.27-fork.191, branch CI + Images green, Latest, 10 assets, PINNED_VERSION/REPO, gost sha256
- [ ] Backup + rollback dir /opt/flvx-svc/rollback/pre-fork191-* (→ fork.190), panel swap, prune to the 2 newest
- [ ] Light checks: nodes / landing nodes / forwards / 利群 identical, redeploys failed=0, logs clean 15 min, subs byte-identical via CF (last_pull restored)
- [ ] Read-only prod UI check of 利群汇聚 (phone 390 + desktop, light + dark) + 转发 / 隧道 / 落地 / 订阅 unchanged vs fork.190
- [ ] Ledger 350 + 351 → 已发布 (fork.191), memories, plans 350/351 checklists, worktree cleanup

## Status

In progress.
