# 347 — Release fork.189: plan 346 利群汇聚 less small text on fork.188

Task `release-fork189-leikwan-less-text` (Claude high worker, 11-30 TW).
User decision 11-30 ~04:30 TW after gallery /leikwan-less-small-text/: 「可以，你安排发货。」 → release as built.

## Scope
- Base: `maintenance/3.0.27-fork.188-phone-entry` @ 34d6f364 (prod fork.188).
- Fast-forward: `feature/3.0.27-346-leikwan-less-small-text` @ 34e0264a (fork.188 branch already merged in).
- Frontend only (16 利群汇聚 files + shared flow-strip.tsx 利群 variant). No backend, no DB column, no agent OTA.
- Branch `maintenance/3.0.27-fork.189-leikwan-less-text`, tag `3.0.27-fork.189`.

## Checklist
- [x] Verify prod = fork.188; branch from the fork.188 head (fast-forward to 346 34e0264a)
- [x] Gates: npm build + tsc + eslint on changed files; go vet + SQLite ./... (backend tree = fork.188)
- [x] Push branch, tag 3.0.27-fork.189, CI + Images green, Latest, 10 assets, gost sha256
- [x] Pre-swap baseline (states, subs, 利群), no other worker mid-OTA, no idle.py re-sample running
- [x] Prod backup pre-fork189-*, panel swap (marker SWAP-IN-PROGRESS)
- [x] Post-swap light checks: states identical, redeploys failed=0, logs 15 min, subs byte-identical via CF
- [x] Read-only prod UI check: 利群汇聚 flow strip, ⓘ opens, small text ≈ gallery; 转发/隧道 flow strips unchanged
- [x] Prune backups to the 2 newest after the swap
- [x] Ledger row 346 → 已发布; memories fork-release-and-deploy + app-phone-entry-one; plan 346 checklist done
- [x] Remove worktrees flvxx-346 + flvxx-344 if pushed and unused

## Notes
- Gates (11-30 04:35–04:36 TW): go vet ok; SQLite ./... 30/30 packages ok (go test cache: backend tree identical to fork.188);
  npm run build ok; tsc --noEmit 0 errors; eslint on the 17 changed frontend files 0 problems.
- Release: tag 3.0.27-fork.189 → 98ae5c26 (= 346 34e0264a + this doc); branch CI 46307451003 green; Images 46307452107 green
  (frontend ~17 min, no hang); Latest, not prerelease, 10 assets = fork.188 set, compose images flvxr2-svc-*:3.0.27-fork.189,
  PINNED_VERSION/REPO ok in both scripts, gost amd64/arm64 sha256 ok.
- Swap 04:55:20–04:55:27 TW (runs/release-fork189-leikwan-less-text/work/deploy-189.sh, marker SWAP-IN-PROGRESS), held until the
  public-ip-whoami worker's 04:45 log gather (reads `docker logs` of the backend since 03:58) had finished; no OTA running, no
  idle.py re-sample. Version 3.0.27-fork.189-mx2axzn2. Rollback /opt/flvx-svc/rollback/pre-fork189-20261129T205519Z/rollback.sh
  (→ fork.188); kept pre-fork188 + pre-fork189, pre-fork187 + fork.186 images pruned.
- Checks: nodes 33 / 11 landing servers / 35 landing nodes / 64 forwards (61 on, 3 off) identical before vs after, except
  Tcscloud Seednet back online and landing revisions +1 on 10 servers (NexKR +3) = startup re-push. 31 redeploys failed=0;
  15 min logs 0 panic / 0 5xx / 0 errors. Probe identical on the 2nd read. Subs 117/117 byte-identical through CF, last_pull
  restored on 9. 利群 tables: config identical; only leikwan_rule in/out_flow, leikwan_host counters/report/reported_at/synced_at,
  host_state captured_at/data moved. Light forward check (6 forwards diagnose + RTT) = before values (#660 Dmit Echo last-hop
  jitter on both sides; re-check 3/3 57.0 ms).
- Prod UI read-only (container dist via the 346 lab deny-by-default proxy, admin imolr, phone 390 + desktop 1440): 利群 flow strip
  open on the first visit → collapsed 「利群汇聚是什么？」 after reload; ⓘ opens on tap (phone 授权 tab) and hover (desktop); desktop
  main page grey small text 22 → 17 (gallery 21 → 16); 转发 / 隧道 flow strip text identical to fork.188; 0 page errors.

