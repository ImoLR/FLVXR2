# 368 — release fork.197 = fork.196 + plan 364 + plan 365 (panel only)

Task `release-fork197-364-365` (coordinator ce8de82c), Claude high.
User 12-02 ~22:00 TW: 「对，都发布吧。」 — release 364 and 365 exactly as built.

Base: `maintenance/3.0.27-fork.196-admin-entry-lock` @ b28b0b1b (prod fork.196, plan 366).
Branch: `maintenance/3.0.27-fork.197-grace-scroll-onedir`, worktree `/root/projects/flvxx/flvxx-197`.

- 364 `feature/3.0.27-364-grace-sub-scroll` @ a315885c (code af0f79e6): 换主入口宽限 fixed 3 min
  (light pass ends it), 订阅编辑页 H5 one scroller.
- 365 `feature/3.0.27-365-leikwan-one-direction` @ a7244dba (code bd29e3cf): 利群汇聚 one tap =
  one direction (lk-accordion.ts only).

## Merge semantics
- 366 wins on WHO is held: admins are held like users (no admin skip anywhere).
- 364 wins on HOW LONG: 3 min fixed for everyone held.
- Conflict: `grant-dialog.tsx` (366 removed `ownerAdmin`; 364 changed wording) → 366 structure +
  364 wording 「旧入口 X 保留到用户刷新任一订阅（最多 3 分钟），然后停用。」.
- `leikwan_grace_test.go` (from 364) used the removed `AdminUserIDs` and assumed admin rules are never
  held → fixed for 366; new `TestLeiKwanAdminGraceLightPass`.
- GraceNotice (entry-state.tsx, admin + user pages) shows 「旧地址最晚 HH:mm 停用」 with until =
  change + 3 min (backend `lkEntryGrace`).
- 365 merged without conflicts.

## Checklist
- [x] Worktree + branch, merge 364 (conflict resolved), merge 365
- [x] Gates: go vet ok, SQLite ./... 30/30 ok, grace tests -race ok (incl. new admin test), tsc 0, eslint 0, npm build ok
- [x] Push branch, CI green (46899788425: backend, PG contract, frontend, agent)
- [ ] Tag 3.0.27-fork.197, Images green, release Latest, 10 assets, PINNED/REPO, gost sha256
- [ ] Pre-swap: baseline (states, subs, light check), 利群 grants inside a grace (read-only)
- [ ] Swap + backup/rollback dir, prune to 2 newest
- [ ] Post checks: states, redeploys, logs 15 min + runtime:, subs, light check, grace ended, UI read-only
- [ ] Ledger, memories, summary; worktrees removed
