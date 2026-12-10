# 412 — release fork.211: plan 411 (主页流量条 ⓘ) + plan 403 (panel tini + timeouts)

Task `release-fork211-411` (Claude high). Panel only — no agent change, no OTA, no schema change.
User 12-10 (after gallery :8791/traffic-bars-411/): 「可以，没问题…安排一下发布」. UI shipped as built.

Branch `maintenance/3.0.27-fork.211-traffic-bars-403` = feature/3.0.27-411-dashboard-traffic-bars @ 7a4fbed1
(on fork.210 branch head 41f1fa6f) + merge of fix/3.0.27-403-panel-init-timeouts @ 9633c608 (clean, no conflicts).

## Checklist
- [x] Release branch + merge 403 (clean; Dockerfile installs `tini` in the runtime stage, ENTRYPOINT `/usr/bin/tini -- /app/paneld`)
- [ ] Gates on the merged tree: tsc, eslint (touched files), build, go vet, SQLite `go test ./...`, PG handler/health/payment (+ contract)
- [ ] Push branch, branch CI green
- [ ] No other release/OTA worker running; tag `3.0.27-fork.211`, Images + release assets green (Latest, same asset set, PINNED/REPO, gost sha256)
- [ ] Panel baseline before swap (5 busiest forwards diagnose + RTT, agents online)
- [ ] Prod backup (rollback dir + validated DB + image tags) + prune to 2 newest
- [ ] Swap fork.210 → fork.211, health ok
- [ ] `docker top flvx-svc-backend`: tini PID 1, paneld its child (403 open check)
- [ ] Light panel check after: same forwards diagnose + RTT, pages load, logs clean, agents online
- [ ] Prod screenshots (desktop + 390 px, DSF 1, read-only) → :8791/traffic-bars-411/prod/
- [ ] RELEASE-LEDGER row, plan ticks 403 / 411 / 412, memory update, DB copies deleted
