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
- [ ] push branch, tag `3.0.27-fork.181`, CI + Images green, Latest, 10 assets, gost sha256, compose tags
- [ ] baseline before swap: state, subs through CF, public probe
- [ ] backup (pre-fork181 rollback dir) + swap, prune backups to 2 newest
- [ ] checks after: state identical, redeploys failed=0, logs 15 min, subs byte-identical
- [ ] feature check on prod: 线路监测 「利群专线端内」 pills = 「X ms」 only (admin + normal user), table 「平均」 column still there; screenshots desktop + 390 px → http://104.145.236.29:8791/plan-323/ 「fork.181 正式环境」
- [ ] ledger row 329 → released, memory, plan 329 + 332 done, worktrees cleaned
