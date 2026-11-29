# 345 — Release fork.188: plan 344 App 利群汇聚 one entry picker on fork.187

Task `release-fork188-phone-entry` (Claude high worker, 11-30 TW).
User decision 11-30 ~00:20 TW after gallery /app-phone-entry-one/: 「其实没什么问题」 → release, no further screenshot OK.

## Scope
- Base: `maintenance/3.0.27-fork.187-my-nodes-v3` @ 69d3c4bd (prod fork.187).
- Fast-forward: `feature/3.0.27-344-app-phone-entry-one` @ dc8d9cf8.
- Panel only (frontend + backend: 手机备线 dropped from caps/preview). No DB column, no agent OTA.
- Branch `maintenance/3.0.27-fork.188-phone-entry`, tag `3.0.27-fork.188`.
- App private prerelease `v1.0.11-panel` in ImoLR/leikwan-local-bridge → e937557 (signed APK vc5 + SHA256SUMS).

## Checklist
- [x] Verify prod = fork.187; branch from the fork.187 head (fast-forward to 344 dc8d9cf8)
- [x] Gates: go vet, go test SQLite ./..., npm build (PG skipped: tree = dc8d9cf8 + this doc, branch CI 46282156498 green incl. PG contract)
- [x] Push branch, tag 3.0.27-fork.188, CI + Images green, Latest, 10 assets, gost sha256
- [x] Pre-swap baseline (states, subs, 利群), no other worker mid-OTA, no idle.py re-sample running
- [x] Prod backup pre-fork188-*, panel swap (marker SWAP-IN-PROGRESS)
- [x] Post-swap light checks: states identical, redeploys failed=0, logs 15 min, subs byte-identical via CF
- [x] Read-only prod check: 换主入口 preview 百度云广州 → 阿里广州 = 「功能不变」; browser 授权 unchanged; normal user unchanged
- [x] Prune backups to the 2 newest after the swap
- [x] App prerelease v1.0.11-panel → e937557 + APK + SHA256SUMS, asset sha256 verified
- [x] Delete Android build cache (/root/.cache/leikwan-android-build + android-wt/app/build)
- [x] Ledger row → 已发布; memories fork-release-and-deploy + app-phone-entry-one; plan 344 checklist done
- [x] Remove worktree flvxx-344 once pushed (removed right after this commit was pushed; branch stays on origin)

## Notes
- Gates (11-30 00:22–00:28 TW): go vet ok; SQLite ./... 30/30 packages ok (0 FAIL); npm run build ok. Branch CI 46283685949 green.
- App prerelease v1.0.11-panel → e937557 (00:24 TW), assets APK + idsig + SHA256SUMS; re-downloaded, sha256 ok
  (APK 0743a619…d60555b). Latest stays 利群原版 v1.0.7; 重仓利群 releases untouched.
- Release: tag 3.0.27-fork.188 → 335eb298 (= 344 dc8d9cf8 + this doc); Images 46284169195 green (frontend ~15 min, no hang);
  Latest, not prerelease, 10 assets = fork.187 set, compose images flvxr2-svc-*:3.0.27-fork.188, PINNED_VERSION/REPO ok in both
  scripts, gost amd64/arm64 sha256 ok.
- Swap 00:46:38–00:46:45 TW (runs/release-fork188-phone-entry/work/deploy-188.sh, marker SWAP-IN-PROGRESS during the swap), right
  after landing-scan-flood-r2's 00:32–00:42 idle re-sample; public-ip-whoami worker not doing OTA. Version 3.0.27-fork.188-mx222nl7.
- Checks: nodes 33 (31 online) / 11 landing servers / 42 landing nodes / 79 forwards (76 on, 3 off) identical before vs after,
  except Bestvm US revision 276 → 277 (startup re-push, benign). 32 redeploys failed=0. 利群 tables: config identical; only
  report/heartbeat/usage columns moved (leikwan_host report/reported_at/synced_at, host_state captured_at/data, usage snapshot).
  Probe identical on the 2nd read (5 nodes missing seconds after start, as before). Subs 117/117 byte-identical through CF,
  last_pull restored on 9. Light forward check (6 busiest forwards diagnose + RTT) = same values as after fork.187
  (#78 target 0/3 before and after, mainland entries via fleet-baidu-gz).
- Read-only prod UI (fork.188 dist via front-prod.py, writes blocked, App mode = mocked bridge 1.0.11-panel): 17/17 —
  授权 「我的入口」 card gone (local/server, 100 %/125 %), 换主入口 百度云广州 → 阿里广州 「功能不变」, 入口机 手机本地 pill
  未连接 / 连接中 3/7 / 就绪, browser 授权 + 入口机 no 手机本地 (screens same as fork.187; only the live 入口机 n/4 count moved).
  API preview: 手机备线 gone from `missing` (before ["手机备线"] on both). Normal user wings: /leikwan → /dashboard and /forward
  text identical before vs after.
- Rollback: /opt/flvx-svc/rollback/pre-fork188-20261129T164637Z/rollback.sh (→ fork.187, no DB change) + pre-fork187-* (→ 186).
  pre-fork186 pruned.
- Android build cache deleted (/root/.cache/leikwan-android-build 1.7 GB + android-wt/app/build 141 MB).
- No agent OTA, no Boil Hinet 158 / mmwx change, no prod data write except restoring the subs' last_pull fields.
- Logs 00:46–01:02 TW: 676 lines, 0 panic, 0 HTTP 5xx; only 火山上海 「等待节点响应超时」 (×3, same as before the swap). State at +15 min
  identical (33/31 nodes, 79 forwards 76/3).
