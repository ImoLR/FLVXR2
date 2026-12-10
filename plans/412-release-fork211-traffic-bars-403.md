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
- [ ] No other release/OTA worker running; tag `3.0.27-fork.211`, Images + release assets green (Latest, same asset set, PINNED/REPO, gost sha256)
- [ ] Panel baseline before swap (5 busiest forwards diagnose + RTT, agents online)
- [ ] Prod backup (rollback dir + validated DB + image tags) + prune to 2 newest
- [ ] Swap fork.210 → fork.211, health ok
- [ ] `docker top flvx-svc-backend`: tini PID 1, paneld its child (403 open check)
- [ ] Light panel check after: same forwards diagnose + RTT, pages load, logs clean, agents online
- [ ] Prod screenshots (desktop + 390 px, DSF 1, read-only) → :8791/traffic-bars-411/prod/
- [ ] RELEASE-LEDGER row, plan ticks 403 / 411 / 412, memory update, DB copies deleted
