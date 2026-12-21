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
- [ ] push branch, tag 3.0.27-fork.226, CI + images green, release assets verified
- [ ] baseline before swap: agents online, subs, DDNS rows, rule-best auto-off list
- [ ] prod backup pre-fork226-*, prune (keep one)
- [ ] swap panel to fork.226, health
- [ ] checks: agents before = after, subs identical, DDNS unchanged, 15 min logs 0 panic,
      ranking API quotas, admin view = user's own TG status
- [ ] 全部重新开启 (rule-best reenable-all) + re-check ~30 min later
- [ ] cleanup: lab dir, backups
- [ ] memory + ledger updates, plan marked complete
