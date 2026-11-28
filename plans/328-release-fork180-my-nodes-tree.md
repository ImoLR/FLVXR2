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
- [x] round 2 built + tested (go vet, SQLite go test ./..., PG handler/repo/contract, npm build, lab 62 checks)
- [x] merge into the fork.179 branch (clean), no go-gost / install / compose / workflow diff
- [x] push branch, tag `3.0.27-fork.180`, CI + Images green, Latest, 10 assets, gost sha256, compose tags
- [x] baseline before swap: state, 5 busiest forwards diagnose + RTT, subs through CF, public probe, guard gap on prod
- [x] backup (pre-fork180 rollback dir) + swap, prune backups to 2 newest
- [x] checks after: state identical, redeploys failed=0, diagnose + RTT, logs, subs byte-identical, public probe unchanged
- [x] guard on prod: normal user 403 on node-tag / tunnel-group-new / tunnel-group / tunnel-list, admin OK
- [x] UI smoke on prod (read-only, writes aborted): 我的节点 / 服务器 / 转发 as admin + normal users, desktop + 390
- [x] ledger row 327 → released, memory, plan 327 + 328 done, lab + build leftovers cleaned

## Results
- Tag `3.0.27-fork.180` → 27100870 (= fork.179 branch a78341d9 + merge c593d6f5 of feature/3.0.27-327-my-nodes-tree
  @ c6fa9122 + this doc). Release tree = tested feature tree + only the fork.179 plan docs. No go-gost / install /
  compose / workflow diff → no OTA. Branch CI 46151995741 ok (feature CI 46150297209 ok), Build and Push Images
  46152715991 ok (all jobs, GOST release update skipped as usual), release not prerelease, Latest, 10 assets (same set
  as fork.179), compose images `flvxr2-svc-*:3.0.27-fork.180`, PINNED_VERSION / REPO ok, gost-amd64 sha256 ok.
- Local tests: go vet ok; SQLite `go test ./...` 30 packages ok (no failures this time); PG handler / repo /
  contract `-p 1` ok; npm build ok; lab 62/62 checks.
- Guard before the swap (fork.179, read-only list calls as normal user test-ns-fx): node-tag/list 0 tags,
  tunnel-group-new/list and tunnel-group/list = the 4 tunnel folders (names contain node names), tunnel-list/list
  0 → the gap was real. After: user 403 「权限不足，仅管理员可操作」 on all 4 lists + 7 write routes (invalid ids);
  admin unchanged (4 folders, 0 tags, 0 lists; node-group 4).
- Backup + swap 22:24:31–22:24:39 TW (work/deploy-180.sh). Rollback dir
  `/opt/flvx-svc/rollback/pre-fork180-20261128T142431Z/` (rollback.sh → fork.179 image swap). Kept: pre-fork179 +
  pre-fork180 (prune removed pre-fork178 and the fork.177 images).
- After the swap: nodes / landing nodes / forwards identical (31/33 online, 63 on / 2 off; servers only the usual
  revision bump on 2), 31 redeploys failed=0, public probe identical (38 nodes, same 8 groups, no 利群);
  subs through CF: 104/117 byte-identical, the 13 others = all formats of subscription 31 (ns-hajimi), which its
  owner edited at 21:54:44 TW on fork.179 (between baseline and swap: a VLESS node swapped for his 「SS-hk」);
  last_pull restored on 9 subs. 5 busiest forwards + #78: diagnose / RTT same as before (#660 known Bestvm US hop
  spikes; #78 clot88 → jp.okonfu.com:6666 fails at Bestvm JP B before and after = the user's own target). Logs:
  only 火山上海 (node 61) push timeouts after the restart.
- UI smoke on prod (read-only, write-like requests aborted, 0 aborted, 0 page errors): admin imolr 我的节点
  (14 server groups in 全部用户), 服务器 (switch 服务器 | 出站与路由 | 妙妙屋接入, 33 cards, monitor connected), 转发
  (list: 8 复制链接 ›, 2 复制地址, 10 复制一条); ns-hajimi: 「落地」 chip 「链式代理 → VLESS-MN-ipv6」, last row
  「全部流量从「VLESS-MN-ipv6」出去（本节点 + 上面 1 条转发）」 (applied), 外部节点 group; sunflorian: pasted cards
  「干杯云 #607」 / 「ATTVPS #602」 with 未加入外部节点列表 + address. Shots
  http://104.145.236.29:8791/my-nodes-tree/prod/ (real data — admin only, not for the friend share page).
