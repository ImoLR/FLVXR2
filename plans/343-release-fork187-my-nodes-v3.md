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
- [x] Gates: go vet, go test SQLite ./..., PG handler/repo/contract `-p 1 -timeout 60m`, npm build, eslint on changed files
- [x] Lab on a prod-DB copy (network-isolated): 我的节点 phone + desktop (admin 只看我的 / 全部用户, wings, a normal user), 转发页 「复制」 + 流程条
- [x] Gallery /my-nodes-v3/ section 「fork.187」; delete the DB copy
- [ ] Push branch, tag 3.0.27-fork.187, CI + Images green, Latest, 10 assets, gost sha256
- [ ] Prod backup pre-fork187-*, panel swap (sed image tags), outside 01:30–06:00 TW, no other worker mid-OTA
- [ ] Post-swap light checks: states identical, redeploys failed=0, logs 15 min, subs byte-identical via CF
- [ ] Read-only feature check on prod (admin + wings): 我的节点 v3 as in the gallery, landing-users 403 for a normal user
- [ ] Prune backups to 2 newest after the swap
- [ ] Ledger row 339 → 已发布 (fork.187); memories fork-release-and-deploy + my-nodes-tree; plan 339 checklist done
- [ ] Remove merged worktrees flvxx-339 / flvxx-387 once pushed

## Notes
- Merge baa8a338: no textual conflict. Only shared file = forward.tsx: 341 flow strip + HelpTip/TipLabel kept, 339 「复制一条」 → 「复制」 (3 buttons) kept.
  Every other 339 file = 339 head, every other 341/340 file = fork.186 head (checked per file).
- Gates (11-29 21:00–21:40 TW): go vet ok; SQLite ./... 29/30 packages ok, contract had 1 failure
  TestLeiKwanEndInContract/sqlite 「no sample」 (line-monitor minute bucket timing) → re-run -count=5 on fork.187 5/5 ok and on
  the untouched fork.186 tree a6ded9fd 5/5 ok = rare timing flake, not from 339 (339 does not touch line monitor / 利群).
  PG (local 15471) `-p 1 -timeout 60m`: handler ok 485 s, repo ok 576 s, contract ok 734 s. npm run build (tsc + vite) ok.
  eslint on 21 changed TS files: 16 errors all in forward.tsx = the same 16 jsx-a11y errors as fork.186 (pre-existing), 0 in 339 files.
  Branch CI 46266586764 green (incl. Go Backend PostgreSQL Contract).
- Lab (prod-DB copy in `unshare -n -m`, fork.187 paneld + dist, status overlay from read-only prod list calls, test-v2 made via the
  lab API): 40/40 — landing-users admin 200 / wings + test-v2 403; 我的节点 admin 只看我的 + 全部用户 (14 users), wings, test-v2
  (vertical pips 2/3, 出口 #8200db 7.07:1, ⋯ menu, 订阅条 复制链接 | ▦ for wings, 创建 for test-v2), ⚠ popover; 转发 (wings)
  流程条 + 「复制」, no 「复制一条」, no horizontal overflow; 隧道 (admin) 流程条; no page errors. Shots: gallery /my-nodes-v3/ 「fork.187」.
  DB copy + snapshot deleted.
