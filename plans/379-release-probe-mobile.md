# 379 — Release fork.202: 公开探针手机版 + 价格/皇冠 + 组内排序 + 默认打开分组 (plan 378)

Task `probe-mobile-378` (Claude xhigh). Panel only (backend + frontend), additive DB columns
(`node.price_cents`, `node.price_currency`, `node.crown`) + additive config JSON
(`probe_groups[].order`, `probe_nodes.old_prices/old_crowns`, `probe_default_group`). No agent
change, no OTA, App unchanged.

Order: after 376's fork.201 is live on prod → `maintenance/3.0.27-fork.202-probe-mobile` =
fork.201 head + merge `feature/3.0.27-378-probe-mobile`.

## Checklist

- [ ] fork.201 live on prod (docker image tag / ledger)
- [ ] Branch `maintenance/3.0.27-fork.202-probe-mobile` = fork.201 head + merge 378
- [ ] Gates on the merge: go vet, go test ./... (SQLite, vs base), probe / node-group
      contract tests (SQLite + PG), tsc 0, eslint 0 on changed files, npm build
- [ ] Push branch, CI green
- [ ] Tag `3.0.27-fork.202`, Images + release: Latest, 10 assets, gost sha256, PINNED/REPO
- [ ] Prod baseline (states, 利群, probe, nft, light check)
- [ ] Backup + rollback dir `pre-fork202-*`, swap (deploy-202.sh), prune to 2 newest
- [ ] Post checks: nodes / landings / forwards / 利群 identical, redeploys failed=0,
      logs clean 15 min, probe on tzgo renders (phone + desktop, read-only shots)
- [ ] Set 默认打开分组 = 线路机 on prod (admin API, backup first); fresh browser lands on it
- [ ] Ledger → 已发布, memories, worktree removed
