# 412 — release fork.211: plan 411 (主页流量条 ⓘ) + plan 403 (panel tini + timeouts)

Task `release-fork211-411` (Claude high). Panel only — no agent change, no OTA, no schema change.
User 12-10 (after gallery :8791/traffic-bars-411/): 「可以，没问题…安排一下发布」. UI shipped as built.

Branch `maintenance/3.0.27-fork.211-traffic-bars-403` = feature/3.0.27-411-dashboard-traffic-bars @ 7a4fbed1
(on fork.210 branch head 41f1fa6f) + merge of fix/3.0.27-403-panel-init-timeouts @ 9633c608 (clean, no conflicts).

## Checklist
- [x] Release branch + merge 403 (clean; Dockerfile installs `tini` in the runtime stage, ENTRYPOINT `/usr/bin/tini -- /app/paneld`)
- [x] Gates on the merged tree: tsc 0; eslint on the 4 touched files = only 3 pre-existing problems in dashboard.tsx
      lines 726/764 (411 changes only line 1106) → no new problems; `npm run build` ok; go vet 0; SQLite `go test ./...`
      29/30 ok + handler only the known flake `TestLandingRateTrackerMemoryFootprint` (3/3 ok alone, same as fork.210);
      PG (`-timeout 60m`) handler 563 s / health / contract 875 s ok (payment has no tests)
- [x] Push branch, branch CI green (run 48593322989: backend, agent, frontend, PG contract)
- [x] No other release/OTA worker running; tag `3.0.27-fork.211` (→ 12772bcb), Images 48598005404 + branch CI 48598000780 green;
      release job hit GitHub HTTP 500 once (empty release created) → empty release deleted (tag kept), job rerun ok;
      Latest, not prerelease, 10 assets = fork.210 set, compose images `flvxr2-svc-*:3.0.27-fork.211`, PINNED/REPO ok, gost sha256 ok;
      backend image ENTRYPOINT `["/usr/bin/tini","--","/app/paneld"]`, tini 0.19.0
- [x] Panel baseline before swap: 33/35 nodes online (offline 火山广州 / 火山上海 = known), 63 forwards all active;
      forwards 90 / 625 / 617 / 717 / 627 diag 3/3
- [x] Prod backup `/opt/flvx-svc/rollback/pre-fork211-20261210T171933Z/` (compose + .env, gost.db.validated quick_check ok,
      counts, local/flvxx-*:pre-fork211-* = fork.210 images, rollback.sh); prune → kept pre-fork210 + pre-fork211
- [x] Swap 12-11 01:19:34–01:19:42 TW (work/deploy-211.sh, compose image sed only), backend healthy, version.json fork.211
- [x] `docker top flvx-svc-backend`: `/usr/bin/tini -- /app/paneld` (parent = containerd shim) → child `/app/paneld`; 0 zombies on host
- [x] Light panel check after: same 5 forwards diag 3/3, RTT same (e.g. 90 gz 34.5→33.3 ms, 625 hk 151→151 ms); node /
      forward / landing-node states identical to before; 33 reconnect redeploys failed=0; no error/panic in logs;
      login / 主页 / 转发 / 我的节点 load (only the pre-existing `probe/host` 404)
- [x] Prod screenshots (20, desktop 1440 + phone 390, DSF 1, read-only minted JWTs, writes blocked — none attempted) →
      :8791/traffic-bars-411/#prod (admin 流量排行 + ⓘ, split dialog; users @jiuwei / ns-panfeng 服务器流量 + ⓘ, 1 dark)
- [x] RELEASE-LEDGER row, plan ticks 403 / 411 / 412, memory update, DB copies deleted (none left in run dirs)
