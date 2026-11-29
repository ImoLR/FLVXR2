# 343 — Release fork.187: plan 339 我的节点 v3 (rounds 1–4) on fork.186

Task `release-fork187-my-nodes-v3` (Claude xhigh worker, 11-29 night TW).
User decision 11-29 night: round 4 then release, no further screenshot approval.

## Scope
- Base: `maintenance/3.0.27-fork.186-less-small-text` @ a6ded9fd (prod fork.186 = plan 341 less-small-text + 340 DDNS IP wrap).
- Merge: `feature/3.0.27-339-my-nodes-v3` @ d67ea11a (rounds 1–4).
- Panel only: frontend + backend traffic pool numbers + admin-only `/api/v1/traffic/landing-users`. No DB column, no agent OTA.
- Branch `maintenance/3.0.27-fork.187-my-nodes-v3`, tag `3.0.27-fork.187`.

## Checklist
- [x] Verify prod = fork.186 and fork.186 release finished (images 3.0.27-fork.186, runs/release-fork186-less-small-text/final.md)
- [x] Worktree flvxx-387 from the fork.186 branch head, merge 339 (no textual conflict; forward.tsx keeps 341 flow strip / ⓘ + 339 「复制」)
- [ ] Gates: go vet, go test SQLite ./..., PG handler/repo/contract `-p 1 -timeout 60m`, npm build, eslint on changed files
- [ ] Lab on a prod-DB copy (network-isolated): 我的节点 phone + desktop (admin 只看我的 / 全部用户, wings, a normal user), 转发页 「复制」 + 流程条
- [ ] Gallery /my-nodes-v3/ section 「fork.187」; delete the DB copy
- [ ] Push branch, tag 3.0.27-fork.187, CI + Images green, Latest, 10 assets, gost sha256
- [ ] Prod backup pre-fork187-*, panel swap (sed image tags), outside 01:30–06:00 TW, no other worker mid-OTA
- [ ] Post-swap light checks: states identical, redeploys failed=0, logs 15 min, subs byte-identical via CF
- [ ] Read-only feature check on prod (admin + wings): 我的节点 v3 as in the gallery, landing-users 403 for a normal user
- [ ] Prune backups to 2 newest after the swap
- [ ] Ledger row 339 → 已发布 (fork.187); memories fork-release-and-deploy + my-nodes-tree; plan 339 checklist done
- [ ] Remove merged worktrees flvxx-339 / flvxx-387 once pushed

## Notes
