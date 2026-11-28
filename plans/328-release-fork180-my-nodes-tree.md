# 328 — release fork.180 (plan 327: 我的节点 tree + 服务器 page + forward 复制链接 ›, round 2)

Task `my-nodes-tree-r2-release` (Claude xhigh). User approved the plan 327 screens (round 1, gallery
http://104.145.236.29:8791/my-nodes-tree/) on 2026-11-28 ~21:00 TW: 「补全一下这个逻辑就发布吧」 → round 2
(virtual card name, 链式代理 node chip + last 链式出口 row + dialog note + failed red, admin guard on node-tag /
tunnel folder APIs), then release.

Base: fork.179 branch `maintenance/3.0.27-fork.179-node-groups` @ a78341d9 (tag 3.0.27-fork.179 → c347193b).
Branch: `maintenance/3.0.27-fork.180-my-nodes-tree` = a78341d9 + merge of `feature/3.0.27-327-my-nodes-tree`
(built on 0c3b70d8 = fork.179 code) + this doc.
Panel only: go-gost, install scripts, compose files, workflows untouched → **no agent OTA**. No DB column
(new read-only POST /api/v1/landing/tree). Rollback = image swap.

## Checklist
- [x] fork.180 / plan 328 free (tags, ledger, plans); 329 is taken by endin-plain (fork.181 after this)
- [ ] round 2 built + tested (go vet, SQLite go test ./..., PG handler/repo/contract, npm build, lab 62 checks)
- [x] merge into the fork.179 branch (clean), no go-gost / install / compose / workflow diff
- [ ] push branch, tag `3.0.27-fork.180`, CI + Images green, Latest, 10 assets, gost sha256, compose tags
- [ ] baseline before swap: state, 5 busiest forwards diagnose + RTT, subs through CF, public probe, guard gap on prod
- [ ] backup (pre-fork180 rollback dir) + swap, prune backups to 2 newest
- [ ] checks after: state identical, redeploys failed=0, diagnose + RTT, logs, subs byte-identical, public probe unchanged
- [ ] guard on prod: normal user 403 on node-tag / tunnel-group-new / tunnel-group / tunnel-list, admin OK
- [ ] UI smoke on prod (read-only, writes aborted): 我的节点 / 服务器 / 转发 as admin + normal users, desktop + 390
- [ ] ledger row 327 → released, memory, plan 327 + 328 done, lab + build leftovers cleaned

## Results
