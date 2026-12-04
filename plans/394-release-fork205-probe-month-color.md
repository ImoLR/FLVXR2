# 394 — Release fork.205 = fork.204 + 392 (探针月付标签 橘红) + 393 (新落地服务器节点总连接数默认 0)

Task `release-fork205-392-393` (Claude high). Panel only, no DB schema change, no agent OTA, no App release, no prod data writes.
User 12-04 ~22:45 TW: 月付 = B 橘红（先暂时用 B，其余候选保存）；节点总连接数全关（12-04 22:24 TW 生产数据已改 0），代码里新服务器默认也改 0。

Branch `maintenance/3.0.27-fork.205-probe-month-color` = fork.204 branch head 2778c166
+ merge `feature/3.0.27-392-probe-month-orange-red` @ 38e486b6 (vite-frontend/src/probe/tags.tsx + plan 392)
+ merge `feature/3.0.27-393-landing-node-total-default-0` @ 02aa9f2f (repository_landing_nodetotal.go + test + plan 393)
+ test fix on the release branch: landing_monitor_test.go expects the new default.

## Checklist
- [x] Coordination: only this task's unit running, no SWAP-IN-PROGRESS markers; plans 393 / 394 free on all origin branches + ledger + briefs.
- [x] Worktree flvxx-205; 393 built on fork.204 head; merges without conflicts; diff vs fork.204 = tags.tsx, repository_landing_nodetotal{,_test}.go + plan docs.
- [x] Gates: tsc 0, eslint tags.tsx 0, npm build ok; built CSS has `bg-[#ffe4d6]`, `text-[#d9480f]`, `dark:bg-[rgba(140,40,10,0.45)]` (#8c280a73), `dark:text-[#ff9e6e]`; go vet 0
- [x] go test ./... with the PostgreSQL DSN: 27/30 packages ok on the first run; handler failed `TestLandingMonitorEndpointVisibilityAndRates` (expected the old default 400 → fixed to `repo.LandingDefaultNodeTotal`), repo + contract hit the default 10-min timeout (PG variants). Rerun with `-timeout 60m`: handler ok (633 s), repo ok (847 s), contract: only `TestUserAccessCleanupContract/postgres` (known flake) → 3/3 ok alone.
- [ ] Push branch, tag 3.0.27-fork.205, CI + Images green, release Latest, 10 assets, PINNED/REPO ok, gost sha256 ok
- [ ] Baseline before (state / 利群 / node-total / subs / 5-forward diagnose + RTT; public probe shots before)
- [ ] Panel swap fork.204 → fork.205, rollback dir pre-fork205-*, schema hash identical
- [ ] After: node-total still 0 on every landing server / node (migration did not fire), states identical, redeploys failed=0, logs 15 min clean, subs byte-identical, 5 forwards = before, flvx-conn-watch OK
- [ ] Prod UI read-only: 探针 phone 390 + desktop 1440, DSF 1, light + dark → http://104.145.236.29:8791/fork205/
- [ ] Prune backups to 2 newest; remove worktrees flvxx-392 / flvxx-204
- [ ] Ledger, memory, plan 392/393 checklists
