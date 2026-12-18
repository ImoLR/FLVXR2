# 430 — Release fork.218: plan 429 转发页「全部重新开启」转发最优

Task `rule-best-reenable-all-429` (Claude high, coordinator 5e3d53ab). Panel only, no agent OTA, no schema change, no install-script / compose / CI change.

## Composition
- `feature/3.0.27-429-rule-best-reenable-all` = tag `3.0.27-fork.217` (d09c7c3c) + aa37fb4c (plan 429) + plan docs 429/430. Tag `3.0.27-fork.218` on its head.

## Checklist
- [x] Gates (see plan 429): tsc, eslint, build, vet, SQLite
- [x] PG handler / repo / contract
- [x] Prod-copy check fork.217 vs fork.218 (subs, API, schema)
- [x] CI Build Check green on the branch
- [x] Tag `3.0.27-fork.218`, Images + release green, Latest, assets
- [x] Prod backup + rollback dir pre-fork218-* (→ fork.217), prune to one per kind
- [x] Swap (compose image sed + .env FLUX_VERSION only)
- [x] Panel check: 5 busiest forwards diagnose before = after, agents online, subs byte-identical, logs 15 min 0 panic, 主页/转发/TG 线路状态 load, 规则最优 counters same
- [x] Prod 转发 page shot (button NOT pressed) → gallery `prod/`
- [x] RELEASE-LEDGER row; memories updated
- [x] Plan marked complete

## Results
- Gates (tree = aa37fb4c): go vet 0; SQLite `go test ./...` all ok (known flakes did not fire); PG handler 495 s / repo 548 s / contract 774 s ok. CI Build Check 50284579227 green.
- Tag `3.0.27-fork.218` → 2f2aae53. Images 50288869671 green (backend, frontend, gost, release), Release Latest, not prerelease, 10 assets, PINNED_VERSION / compose image = fork.218.
- Swap 20:03:42–20:03:50 TW (runs/rule-best-reenable-all-429/work/deploy-218.sh). Rollback `/opt/flvx-svc/rollback/pre-fork218-20261218T120341Z/rollback.sh` (→ fork.217; `--restore-db` = pre-swap DB). Prune (KEEP=1) removed pre-fork217 + fork.216 images.
- Panel check: nodes 33/35 online before = after (火山广州 / 火山上海 offline as before); node / landing / forward states identical, only landing revision +2 on Boil Hinet 马年 + AWS HK (normal at panel restart). 5 busiest forwards diagnose 3/3 before = after: #90 26.6→26.5 ms, #717 27.5→28.5, #835 45.4→44.3, #798 45.7→45.7, #156 32.9→31.9. Subs via Cloudflare 195/195 byte-identical (last_pull restored on 15). 规则最优 round 40 nodes / 29 pairs / 26 picks / withTarget 18 before = after. Logs 20:03:40–20:19 TW: 0 panic, 0 redeploy failures, only the old 「landing reality server=7 daily probe failed」. Pages (admin, desktop + 390 px, writes aborted): 主页 / 转发 / 用户 / 落地 / 监控 load, 0 page errors; TG 线路状态 (owner, web route) 200.
- **8 auto-off rules on prod now** (6 hy, 91 test2, 102 hinet boil, 103 hinet miaoli, 346 / 719 Dmit中转, 837 arxiv · Nathan → Hinet, 845 usb · Nathan → Hinet): written by fork.217 at 19:48:02 TW (12 s after the pre-release baseline), i.e. the existing plan 180 r2 path 1/3/10/60 min after the admin re-enable at 18:38–18:46 TW — not by this release. The button is live on prod (「转发最优已关闭 8 条」 + 「全部重新开启」); the confirm was opened and cancelled in the shots, **never confirmed** — left for the owner. Prod shots in the gallery `prod/`.
