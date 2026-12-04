# 391 — Release fork.204 = fork.203 + 389 (服务器列表去掉「线路监测」按钮) + 390 (手机本地四个小方块：光圈 + 商家账号)

Task `release-fork204-389-390` (Claude high). Panel only, frontend only, no DB change, no agent OTA, no App release.
User OK 12-04 evening TW (gallery :8791/phone-cards-390/): 390 as built (ring A), 389 as built, plus plan docs 384/387/388 (ops already done on prod, docs only).

Branch `maintenance/3.0.27-fork.204-phone-cards-node-btn` = fork.203 branch head 97fc534c
+ merge `feature/3.0.27-389-node-page-no-monitor-btn` @ 6b32858f
+ merge `feature/3.0.27-390-phone-cards-ring-cred` @ 596c079c (code 12beba4f)
+ merge `ops/388-vendor-price-bestvm` @ 5447fe2e (brings plans 384 / 387 / 388 docs only).

## Checklist
- [x] Coordination: no other worker mid-swap / OTA / data op (only this task's unit running); plan 391 = first free number (plans on all origin branches, ledger, briefs).
- [x] Worktree flvxx-204, merges without conflicts; diff vs fork.203 = node.tsx, onboarding-ring.tsx, phone-cards.tsx, phone-setup.tsx, globals.css, panel-app-bridge.md + plan docs.
- [x] OnboardingRing default path unchanged (strong defaults false: same class, same lap/rest, no observer; new CSS only under `--strong`).
- [x] Gates: go vet 0; go test ./... 30/30 (SQLite, contract 242 s); tsc 0; npm build ok; eslint on the 4 changed tsx = 7 errors, all pre-existing in fork.203 node.tsx (same 7 on the unmodified base; warnings 359 → 349).
- [x] Push branch, tag 3.0.27-fork.204 (→ db7f8983), CI 47338039325 + Images 47338049358 green after one rerun of the frontend jobs (npm 404 on rollup 4.70.0: published 12:50:58 UTC, CI fetched it seconds later before the CDN had it), release Latest, 10 assets, PINNED/REPO ok, gost sha256 ok.
- [x] Baseline before (state / 利群 / subs / 5-forward diagnose + RTT); state re-snapshotted right before the swap (users had added 2 landing nodes + 2 forwards meanwhile).
- [x] Panel swap fork.203 → fork.204 21:13:46–21:13:53 TW (work/deploy-204.sh), rollback /opt/flvx-svc/rollback/pre-fork204-20261204T131345Z; schema hash identical (5140ed69cd87b706).
- [x] After checks: 33 redeploys failed=0, 0 panic; nodes/landings/forwards identical (Boil HKT 99u revision +2 = restart re-push); 利群 only report/counter columns; subs 130/130 byte-identical (last_pull restored); 5 forwards diagnose 3/3 before and after, medians within 0.5 ms; logs 15 min clean (0 panic, `runtime:` rss 96 MB, goroutines 107; only 2 landing-pause retries that recovered by themselves + 火山上海 reconnect timeouts, both seen before).
- [x] UI checks read-only (live dist via front-prod.py, writes blocked): 15/15 — no 「线路监测」 toolbar button (desktop 1440 + phone 390), sidebar / 更多 entry opens /node-monitor; browser shows no phone cards; prod bundle in a mocked App: ring from 电池, strong ring, 商家账号 已连接 → 我知道了 → shatters; normal ring computed style identical to fork.203; CF-served CSS has the strong ring. Shots → http://104.145.236.29:8791/fork204/.
- [x] Prune backups to 2 newest (pre-fork202 dir + fork.201 images removed); worktrees flvxx-389 / flvxx-390 removed (heads = origin, nothing unpushed).
- [x] Ledger (389 row added, 389 + 390 → 已发布 fork.204), memory, plan 389/390 checklists.

## Result
fork.204 live since 12-04 21:13:53 TW. Panel only, frontend only, no DB change, no agent OTA, no App release.
Rollback → fork.203: `/opt/flvx-svc/rollback/pre-fork204-20261204T131345Z/rollback.sh` (image swap only); further back pre-fork203-20261204T104943Z (→ fork.202).
