# 332 — release fork.181 (plan 329: 端内 legend pill plain number)

Task `release-fork181-endin-plain` (Claude high). User 2026-11-28 after fork.179: 「端内那里不要写平均两个字，虽然用的是平均值，
但就是一个数字，之前那个设计就可以了」.

Plan number: 330 (单目标洪水) and 331 (巡检) were already taken → this release doc is 332.

Base: fork.180 branch `maintenance/3.0.27-fork.180-my-nodes-tree` @ ddf43a8b (tag 3.0.27-fork.180 → 27100870, live on prod).
Branch: `maintenance/3.0.27-fork.181-endin-plain` = ddf43a8b + merge of `feature/3.0.27-329-endin-plain` @ d3e76915 +
comment fix (Plan 328 → 329) + this doc. Only `vite-frontend/src/pages/node-monitor/chart-card.tsx` changes → panel only,
no Go, no DB column, **no agent OTA**. Rollback = image swap.

## Checklist
- [x] preconditions: fork.180 live + healthy on prod (images fork.180, version.json, /flow/test 200); fork.181 tag free
- [x] merge 329 into the fork.180 branch (clean; only chart-card.tsx + plan doc)
- [x] npm build (tsc + vite) + eslint on chart-card.tsx
- [x] push branch, tag `3.0.27-fork.181`, CI + Images green, Latest, 10 assets, gost sha256, compose tags
- [x] baseline before swap: state, subs through CF, public probe
- [x] backup (pre-fork181 rollback dir) + swap, prune backups to 2 newest
- [x] checks after: state identical, redeploys failed=0, logs 15 min, subs byte-identical
- [x] feature check on prod: 线路监测 「利群专线端内」 pills = 「X ms」 only (admin + normal user), table 「平均」 column still there; screenshots desktop + 390 px → http://104.145.236.29:8791/plan-323/ 「fork.181 正式环境」
- [x] ledger row 329 → released, memory, plan 329 + 332 done, worktrees cleaned

## Results
- Tag `3.0.27-fork.181` → 39413169 (= fork.180 branch ddf43a8b + merge c6559da3 of feature/3.0.27-329-endin-plain @ d3e76915
  + comment fix + this doc). Only `chart-card.tsx` differs from fork.180 → no go-gost / install / compose / workflow diff → no OTA.
  Branch CI 46156582674 ok, Build and Push Images 46156584420 ok (frontend job ~16 min, no hang; GOST release update
  skipped as usual), release not prerelease, Latest, 10 assets (same set as fork.180), compose images
  `flvxr2-svc-*:3.0.27-fork.181`, PINNED_VERSION ok, gost-amd64 sha256 ok.
- Local: npm install + `npm run build` (tsc + vite) ok, eslint on chart-card.tsx ok. No Go change → no go tests.
- Backup + swap 23:06:16–23:06:25 TW (deploy-181.sh in the run dir). Rollback dir
  `/opt/flvx-svc/rollback/pre-fork181-20261128T150615Z/` (rollback.sh → fork.180 image swap). Kept: pre-fork180 +
  pre-fork181 (prune removed pre-fork179 and the fork.178 images).
- After: 33 nodes / 34 landing nodes / 65 forwards (63 on, 2 off) identical; 火山上海 came back online (was offline
  before). 利群 tables identical except heartbeat columns (report / synced_at / sync_error text of an offline host).
  Bestvm US landing server revision 257 → 259 right after start (startup re-push, egress still applied; the fork.180
  swap bumped two other servers the same way). 31 redeploys failed=0. Public probe identical (first read 33/38, full
  after ~1 min, as before). Subs 117/117 byte-identical through Cloudflare (last_pull restored on 9 subs).
- Busiest forwards: diagnose same before/after (#78 clot88 0/3 before and after — his own target unreachable).
  AWS HK → vmsilo 沪日首发 entry TCP connects 10/10 before, 0/10 then 3/10 after; diagnose 3/3 ~33 ms both times →
  the known vendor-side per-source inbound drop on that entry, not the panel swap (no node was touched).
- Prod UI (read-only, writes aborted, admin imolr + normal user test-ns-fx, 1440×900 + 390×844): before = 「平均 8.5 ms」…,
  after = 「8.9 ms」「30.6 ms」「18.6 ms」「7.8 ms」「117 ms」 = table 平均 column; table 「平均」 column still there;
  0 page errors. Shots → http://104.145.236.29:8791/plan-323/ section C (fork181-before/, fork181-after/).
