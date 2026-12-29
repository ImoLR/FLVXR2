# 449 — release fork.227 = fork.226 + plan 448 (全部用户「按用户 | 按服务器」)

Task `release-fork227-448` (Claude high, coordinator 2afd5a3e). Owner OK 12-29 TW on the gallery
(「可以，没什么问题，你这边安排一下发布吧」). Ship as built, no code changes.

## Scope
- Branch `maintenance/3.0.27-fork.227-all-users-by-server` = `feature/3.0.27-448-all-users-by-server`
  @ 38b78c1e (code eddd5c94), fast-forward over `maintenance/3.0.27-fork.226-admin-user-view` @ 7dd7532e.
- Frontend only (landing.tsx, landing/my-tree-server.tsx, globals.css). Panel only: no agent OTA,
  no App, no DB change.

## Checklist
- [x] prod = fork.226 confirmed (docker ps)
- [x] branch = 448 head (ff over fork.226)
- [x] gates: tsc 0; eslint changed files 0; npm build ok; go vet 0 (backend untouched)
- [x] push branch, tag 3.0.27-fork.227 (→ 290c0673), CI 52533441026 + Images 52533444964 green; release
      Latest, not prerelease, 10 assets = fork.226 set, compose images :3.0.27-fork.227, PINNED_VERSION /
      REPO=ImoLR/FLVXR2 in both scripts, gost-amd64 sha256 OK
- [x] baseline before swap: agents 34/36, subs 195 (15 subs × 13 UAs), DDNS rows + dig, 0 DDNS alerts,
      admin 我的节点 data calls (servers 13, nodes 60, forwards 73, tree externals 6, sub/list 1, landing-users 28)
- [x] prod backup /opt/flvx-svc/rollback/pre-fork227-20261229T135948Z (gost.db.validated quick_check ok, image tags
      local/flvxx-*:pre-fork227-20261229T135948Z, rollback.sh → 226); prune → pre-fork226 + fork.225 images removed
- [x] swap 21:59:50–21:59:56 TW, backend healthy, version.json 3.0.27-fork.227-my8rf6v9
- [x] checks: agents 34/36 before = after (ids/status/versions, again at +15 min); subs 195/195
      byte-identical (last_pull restored on 14); DDNS rows + dig identical, 0 alerts; logs 15 min 0 panic,
      0 restarts; served landing chunk (via Cloudflare) has 按服务器 + flvx.mytree.allArrange; admin 我的节点
      data calls 200 + same counts; fresh headless load = new index-9nY0W9IB.js, sw.js precaches it
- [x] cleanup: subs dumps + JS copies deleted; backups pruned to one (pre-fork227)
- [x] memory + ledger updates, plan marked complete

## Status
DONE 12-29 21:59 TW: production panel = 3.0.27-fork.227. Rollback:
/opt/flvx-svc/rollback/pre-fork227-20261229T135948Z/rollback.sh (→ fork.226; image swap, no schema change).
