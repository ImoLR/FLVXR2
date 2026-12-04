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
- [x] Push branch, tag 3.0.27-fork.205 (→ c78750b4), CI 47386665713 + Images 47386670559 green first try, release Latest, 10 assets (same names as fork.204), PINNED_VERSION / REPO ok, gost sha256 ok (amd64 + arm64).
- [x] Baseline before (state / 利群 / node-total / subs 143 / 5-forward diagnose + RTT / probe snapshot; public probe shots before: 17 月付 sky, 21 年付 violet); state re-snapshotted right before the swap.
- [x] Panel swap fork.204 → fork.205 01:38:42–01:38:49 TW (12-05, work/deploy-205.sh), rollback /opt/flvx-svc/rollback/pre-fork205-20261204T173842Z; schema hash identical (5140ed69cd87b706).
- [x] After: node-total snapshot identical (12 servers default 0, 38 nodes 0, no `nt=`, no `[landing-node-total]` log → migration did not fire), also at +15 min; 32 redeploys failed=0, 0 panic; nodes / landings / forwards identical (Tcscloud Seednet revision +2 = startup re-push); 利群 only heartbeat tables; subs 143/143 byte-identical (last_pull restored on 11); 5 forwards diag 3/3 before and after, same latency; probe snapshot identical; 15-min logs clean (`runtime:` rss 98 MB, goroutines 110; 2 landing pauses retried ok, one Lightlayer TW timeout at restart); flvx-conn-watch runs OK every minute.
- [x] Prod UI read-only (public 探针, 「全部」 group, DSF 1): 25/25 — 17 月付 pills 橘红 (light rgb(255,228,214)/rgb(217,72,15), dark rgba(140,40,10,0.45)/rgb(255,158,110)), 21 年付 violet, 38 days pills green/amber/red, no new errors → http://104.145.236.29:8791/fork205/ (before/after, link to /probe-month-color/).
- [x] Prune backups to 2 newest (pre-fork203 dir + fork.202 images removed, plus runs/node-total-off-1204/gost-before.db); worktrees flvxx-392 / flvxx-204 removed after checking nothing unpushed.
- [x] Ledger (392 + 393 → 已发布 fork.205), memory, plan 392/393 checklists.

## Result
fork.205 live since 12-05 01:38:49 TW. Panel only, no DB schema change, no agent OTA, no App release, no prod data writes.
Rollback → fork.204: `/opt/flvx-svc/rollback/pre-fork205-20261204T173842Z/rollback.sh` (image swap only); further back pre-fork204-20261204T131345Z (→ fork.203).
