# 422 — Reality 握手流量计入（每节点独立 guard + ⓘ 明细）

Task `reality-handshake-billing-422` (Claude xhigh, BUILD + LAB PERF PROOF ONLY — no release, no prod change, no OTA).
Base: tag `3.0.27-fork.213` (54dbcda1). Branch `feature/3.0.27-422-reality-handshake-billing`, worktree `/root/projects/flvxx/flvxx-422`.
Run dir: `/root/flvx-workers/runs/reality-handshake-billing-422/`. Release later (separate step, decided by the coordinator).
Parallel: plan 419 (TG Mini App redesign, frontend + tgbot) — this diff stays away from TG files.

## Owner decisions (12-17)
1. Per-node guard: every native VLESS Reality landing node gets its own loopback guard port (same allocation rules as today's guard ports); client port / subscription / client config unchanged; automatic, no setting.
2. Agent reports per-node guard ↑/↓ next to the node's counters; the panel adds them into every total (node traffic, user 已用, user_server_quota, traffic pools, landing node limits, traffic_daily, admin 用户 list, 我的节点, dashboard). Own-landing rules (planLandingForwardBilling) charged once.
3. All guard bytes of a node count (authenticated + unauthenticated/fallback).
4. Not retroactive: counting starts at rollout (first sample = baseline).
5. ⓘ 「其中 Reality 握手 ↑x ↓y（已计入）」 wherever a Reality item's traffic is shown; only when there are handshake bytes. Numbers also in the existing summary API (for 419's TG screens; no TG file edits).
6. No VLESS/REALITY/SS protocol patches.
7. Native FLVX landings only; Boil Hinet 158 hands off; shared/mmwx landings → cross-project follow-up.

## Checklist
- [x] 0. Plan doc, worktree, memory + investigation report read
- [ ] 1. Panel: per-node guard port allocation (landing nodes one port each; chain copies keep group sharing, never share with a node)
- [ ] 2. Agent: report per-node guard counters (guard_tag / guard_up_bytes / guard_down_bytes) from the same statsquery; capability flag
- [ ] 3. Panel: model columns + billing (applyLandingCountersTx) with baseline/epoch/tag rules; handshake totals (period + lifetime)
- [ ] 4. Panel: expose handshake numbers in APIs (user summary / myhome, 我的节点, admin user list/detail, landing node/server views)
- [ ] 5. Frontend ⓘ on every Reality traffic view (help-tip, only when > 0)
- [ ] 6. Tests: agent (guard counters, per-node grouping), repo billing (baseline, epoch, tag change, period reset, no double billing incl. own-landing rule), contract
- [ ] 7. Gates: go vet, go test SQLite + PG (handler/repo/contract), go-gost/x landing tests, tsc, eslint changed files, build
- [ ] 8. Lab perf: shared vs per-node guard (handshake p50/p95 ≥500 conns, throughput 1 + 8 streams ≥30 s, CPU/RSS Core+agent, fds/sockets, listeners), N-guard resource cost, switch-over behaviour
- [ ] 9. Prod-copy proof (unshare -n): fork.213 vs new paneld — subs byte-identical, API views identical except new fields, billing check
- [ ] 10. Screenshots of every ⓘ (390 px + desktop, light/dark) → `/root/mmwx-preview/reality-hs-422/`
- [ ] 11. Push, CI green, summary (Chinese) → runs/reality-handshake-billing-422/summary.md

## Notes
