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
- [ ] push branch, tag 3.0.27-fork.227, CI + Images green; release Latest, assets = fork.226 set,
      compose images :3.0.27-fork.227, PINNED_VERSION / REPO in both scripts, gost sha256
- [ ] baseline before swap: agents, subs, DDNS rows + alerts, admin 我的节点 data calls
- [ ] prod backup /opt/flvx-svc/rollback/pre-fork227-* + image tags + rollback.sh → 226; prune
- [ ] swap, backend healthy, version.json 3.0.27-fork.227
- [ ] checks: agents before = after; subs byte-identical; DDNS unchanged, 0 alerts; logs 15 min
      0 panic; served JS has 按服务器; admin data GETs 200 + same counts; fresh load = new build
- [ ] memory + ledger updates, plan marked complete
