# 375 — release fork.200 = fork.199 + plan 374 (利群提示自动刷新)

Task `leikwan-live-state-374`, Claude high. User 12-03 ~18:05 TW: after 换主入口 the yellow hints
(正在改指 / 正在就绪 / 旧入口保留中) should change by themselves without a page reload → approved
「auto refresh only, no new visuals」, then release.

Base: `maintenance/3.0.27-fork.199-ui-tips-mytree` @ 5c3fc38a (prod fork.199, released 12-03 18:08 TW by 372).
Feature: `feature/3.0.27-374-leikwan-live-state` @ 44ddb939 (built on fork.198 fd0e3a13; worktree flvxx-374).
Release branch: `maintenance/3.0.27-fork.200-leikwan-live-state` = fork.199 + merge 374 (85e97e38, no conflict;
372 only moved lk-accordion imports in the shared files).

Frontend only: go-backend / go-gost unchanged vs fork.199, no DB change, no agent OTA, App unchanged (loads the web panel).

## Checklist
- [x] Gates on the merge: tsc 0, eslint 0 on changed files, npm build ok (no backend change → no go test)
- [x] Lab re-run on the merged dist: 26/26 (gallery http://104.145.236.29:8791/leikwan-live-state/)
- [x] Branch CI green (feature 47083827210 / 47086500955, release branch 47087522537)
- [x] Tag 3.0.27-fork.200 → 2ca229df; Images 47087598025 green; Latest; 10 assets = fork.199 set; PINNED_VERSION/REPO ok; compose :3.0.27-fork.200; gost amd64/arm64 sha256 ok
- [x] Pre-swap baseline (states, 利群 tables, probe, nft drop sets 百度云广州/阿里广州, 6-forward light check FIDS 90,625,627,616,659,78)
- [x] Swap 18:47:47–18:47:55 TW (deploy-200.sh) + rollback /opt/flvx-svc/rollback/pre-fork200-20261203T104746Z; prune: pre-fork198 dir + fork.197 images removed (kept pre-fork200 + pre-fork199)
- [x] Post: redeploys failed=0, logs clean 15 min (0 panic), states / 利群 identical, prod read-only UI (admin + user) 6/6
- [x] Ledger + memories + summary

## Release results (12-03 TW)
- Tag 3.0.27-fork.200 → 2ca229df (fork.199 5c3fc38a + merge 374 85e97e38 + this doc). Images 47087598025 (~11 min, no hang).
- Swap 18:47:47–18:47:55 TW; live `{"build":"3.0.27-fork.200-mx7f88ma"}`.
  Rollback: `/opt/flvx-svc/rollback/pre-fork200-20261203T104746Z/rollback.sh` (→ fork.199, image swap only).
- Post: 32 redeploys failed=0 (no `ListServices failed`), 0 panic / fatal; states identical except Bestvm US server
  revision +2 (startup re-push, as every swap); forwards 65 (60 on / 5 off) = before; 利群 tables: only counters / host
  reports changed (rule in/out_flow, host counters/report, host_state data), grants + entry names identical; probe identical
  after reconnect (first read 34/39, then 39/39); nft drop sets on 百度云广州 / 阿里广州 identical; 6-forward light check = before
  (#78 diag 0/3 was already 0/3 on fork.199).
- Prod read-only UI (live dist, writes blocked by the proxy) 6/6: admin imolr desktop + 390 px phone show the grant card and
  entry name; nothing in transition → 0 grant/list reads in 20 s (no polling); wings (no 利群 grant) → dashboard as before,
  no 利群 reads, no page errors. No real grant's 主入口 was changed on prod.
- 15 min logs (18:47–19:03 TW): 0 panic / fatal. 火山上海 (61) ws pong timeouts (routine on every release, offline before).
  18:58:05 TW 百度云广州 (58) + 阿里广州 (60) control WebSocket ended at the same moment (both via Cloudflare 172.67.189.12;
  agent side: EOF / write timeout after 10 min 16 s), both reconnected within 2 s, agents not restarted, redeploy failed=0,
  nft drop sets re-checked identical → a CF-path blip on the control channel, not the frontend change; data plane untouched.
- Lab DB copy, lab jwt secret, extracted paneld and dist copies deleted; worktree flvxx-374 removed after push.
