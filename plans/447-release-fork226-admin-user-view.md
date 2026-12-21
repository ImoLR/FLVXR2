# 447 — release fork.226 = fork.225 + plan 445 (admin user view, H5 r2)

Task `release-fork226-445` (Claude high, coordinator 268a9d6a). Owner OK 12-21 ~21:15 TW
(「其他的可以发布吧，就按你推荐的做就行了」).

## Scope
- Branch `maintenance/3.0.27-fork.226-admin-user-view` = tag 3.0.27-fork.225 (afaabc15, plan 444)
  + merge `feature/3.0.27-445-admin-user-view` (r1 c21f47fb + r2 09c24456 / 1af6fc31). Clean merge.
- r2 (owner): H5 流量排行 row = name + tiny red dot (总额 or ≥ 1 server used up), tags in the
  opened row; desktop unchanged; keep red 「N 台服务器已用完」; picker order as built.
- Panel only: no agent OTA, no App, no DB change.
- Data step after the swap (owner approved): POST /api/v1/forward/rule-best/reenable-all once.

## Checklist
- [x] prod = fork.225 confirmed (docker ps)
- [x] disk: go clean -cache (9.0 G) → 97 % → 81 %
- [x] H5 tweak on the 445 branch, tsc 0, eslint clean, lab shots 19/19 → gallery 「r2 手机」
- [x] branch from fork.225 + merge 445 (clean)
- [x] gates: go vet 0; go test handler (288 s) + repo (39 s) SQLite ok; tsc 0; eslint changed
      files = base (user.tsx 7 errors / 12 warnings on fork.225 too, others 0); npm build ok
- [x] push branch, tag 3.0.27-fork.226 (→ dff14145), CI 50811842309 + Images 50811845975 green;
      release Latest, not prerelease, 10 assets = fork.225 set, compose images :3.0.27-fork.226,
      PINNED_VERSION / REPO=ImoLR/FLVXR2 in both scripts, gost-amd64 sha256 matches
- [x] baseline before swap: agents 34/36, subs 195 (15 subs × 13 UAs), DDNS rows + dig, 0 DDNS
      alerts, rule-best auto-off 14
- [x] prod backup /opt/flvx-svc/rollback/pre-fork226-20261221T135211Z (gost.db.validated quick_check ok,
      image tags local/flvxx-*:pre-fork226-20261221T135211Z, rollback.sh → 225); prune → pre-fork225 removed
- [x] swap 21:52:13–21:52:19 TW, backend healthy, version.json 3.0.27-fork.226
- [x] checks: agents 34/36 before = after (ids/status/versions); subs 195/195 byte-identical
      (last_pull restored on 14); DDNS rows + dig identical, 0 alerts; logs 30 min 0 panic, 0 restarts
      (one transient node 60 利群主机同步 timeout at 21:53:08 = reconnect race); ranking quotas 24/24,
      red-dot users = khalilgao (1 server used up) + @sure (总额 used up); admin view/status of
      khalilgao = his own /tg/status (all keys equal); his token on admin view → 403
- [x] 全部重新开启 21:54:11 TW: {total 14, done 14, failed 0}; 22:24 TW re-check 0 auto-off, no new
      rule-best events
- [x] cleanup: runs/admin-user-view-445/lab deleted (270 MB incl. jwt.secret / tg.token / prod DB copy),
      subs dumps deleted, backups pruned to one
- [x] memory + ledger updates, plan marked complete

## Status
DONE 12-21 21:52 TW: production panel = 3.0.27-fork.226. Rollback:
/opt/flvx-svc/rollback/pre-fork226-20261221T135211Z/rollback.sh (→ fork.225; image swap, no schema change).
