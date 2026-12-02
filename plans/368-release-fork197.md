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
- [x] Tag 3.0.27-fork.197 → 9536932e; Images 46900183942 green (frontend job rerun once: Docker Hub connection reset in buildx setup), Latest, not prerelease, 10 assets = fork.196 set, PINNED/REPO ok, compose :3.0.27-fork.197, gost sha256 ok
- [x] Pre-swap: baseline (states, subs 130, 6-forward light check, nft, probe); 利群 grants inside a grace: none (only imolr's grant, prev entry empty) — re-checked right before the swap
- [x] Swap 22:37:53–22:38:01 TW (work/deploy-197.sh); rollback /opt/flvx-svc/rollback/pre-fork197-20261202T143752Z (→ fork.196); prune: pre-fork195 + fork.194 images removed; no AutoMigrate diff (model/repo diff = comments + one read query)
- [x] Post checks: states identical (NexKR revision +2), 31 redeploys — node 47 AWS HK ListServices timeout → tunnel 4 exit :10033 dropped (~22:38:27–22:41 TW, best-path failed over to Datawave HK 2 22:39:09) → fixed by tunnel 4 重新部署, all 6 tunnel-4 forwards + tunnels 74/88 diagnose ok; 0 panic; probe identical; subs 130/130 byte-identical (last_pull restored on 10); light check = before; 利群 only counter columns; nft unchanged (no grace running); UI read-only ui197.cjs: phone editor one scroller, desktop editor identical, 利群 taps Δy 0 (desktop right column shift 232 px = fork.196, open point)
- [x] Ledger (364 + 365 → 已发布 fork.197, header line), memories (fork-release-and-deploy, leikwan-diagnose, leikwan-accordion-defer-353, sub-link-design + MEMORY.md), summary; worktrees flvxx-364 / flvxx-365 / flvxx-197 removed

## Release results (12-02 TW)
- Tag 3.0.27-fork.197 → 9536932e. CI 46899788425, Images 46900183942.
- Swap 22:37:53–22:38:01 TW. Rollback: `/opt/flvx-svc/rollback/pre-fork197-20261202T143752Z/rollback.sh`.
- Side effect fixed: AWS HK agent slow right after the swap → full redeploy dropped tunnel 4's AWS HK exit
  (the panel's redeploy-retry 22:40:07 timed out too) → `tunnel/batch-redeploy [4]` at ~22:40 TW restored it.
