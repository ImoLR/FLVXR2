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
- [x] 1. Panel: per-node guard port allocation (landing nodes one port each; chain copies keep group sharing, never share with a node)
- [x] 2. Agent: report per-node guard counters (guard_tag / guard_up_bytes / guard_down_bytes) from the same statsquery; capability flag
- [x] 3. Panel: model columns + billing (applyLandingCountersTx) with baseline/epoch/tag rules; handshake totals (period + lifetime)
- [x] 4. Panel: expose handshake numbers in APIs (user summary / myhome, 我的节点, admin user list/detail, landing node/server views)
- [x] 5. Frontend ⓘ on every Reality traffic view (help-tip, only when > 0)
- [x] 6. Tests: agent (guard counters, per-node grouping), repo billing (baseline, epoch, tag change, period reset, no double billing incl. own-landing rule), contract
- [x] 7. Gates: go vet, go test SQLite + PG (handler/repo/contract), go-gost/x landing tests, tsc, eslint changed files, build
- [x] 8. Lab perf: shared vs per-node guard (handshake p50/p95 ≥500 conns, throughput 1 + 8 streams ≥30 s, CPU/RSS Core+agent, fds/sockets, listeners), N-guard resource cost, switch-over behaviour
- [x] 9. Prod-copy proof (unshare -n): fork.213 vs new paneld — subs byte-identical, API views identical except new fields, billing check
- [x] 10. Screenshots of every ⓘ (390 px + desktop, light/dark) → `/root/mmwx-preview/reality-hs-422/`
- [x] 11. Push, CI green, summary (Chinese) → runs/reality-handshake-billing-422/summary.md

## Notes

### Design (as built)
- **Agent (go-gost/x/landing, GuardVersion 3 → 4).** `collect()` already reads every `inbound>>>` counter with one `statsquery`; a node that is the *only* node on its guard port (`guardSoleTags(m.guardByTag)`) now also reports that guard's cumulative counters as `guard_tag` / `guard_up_bytes` / `guard_down_bytes` (no extra Core call). Shared guards (older panel) are attributed to nobody. Guard routing rules of guards with the same dest + serverNames are rendered as ONE allow + ONE block rule listing all their tags (a key with one port renders byte-identically to before), so per-node guards do not add routing rules. Nothing in VLESS/REALITY/SS changes; the Core is unchanged (pin v1.4.96).
- **Panel guard ports.** `EnsureLandingGuardPorts(serverID, perNode)`; `perNode = node.landing_guard >= 4` (the agent that reports guard counters). Every landing node is its own group (`node|<id>`), chain copies keep sharing among themselves (`chain|dest|names`, never with a node). Same allocator/conflict rules as plan 127 (top of the server's port range, every port check counts guard ports). The first (lowest id) node of a shared group keeps the old port; the others get new ports. An older agent (rollback) regroups to shared ports.
- **Billing (`applyLandingCountersTx`, native counters only).** `landingHandshakeDelta`: no guard in the report → nothing, baseline forgotten; tag new to the node in the same Core epoch (rollout, new node, port move) → baseline only (not retroactive; a reused port's old bytes are never billed); newer Core epoch → whole counter; same tag + epoch → increase; decrease → re-baseline. The delta is added to the node's up/down BEFORE billing → node bytes, BilledIn/Out (node traffic limit), user in/out (已用), monthly quota, user_server_quota, traffic pools, traffic_daily all include it. Kept apart: `handshake_up/down_bytes` (raw since rollout), `handshake_billed_in/out` (this period; reset with billed_in/out by the period job and the admin flow reset), `handshake_tag` + last-seen (baseline). New columns via AutoMigrate (7 × landing_node, defaults 0/'').
- **Own-landing rules stay billed once:** `planLandingForwardBilling` subtracts the landing bill computed from the ENTRY counter (which already contains the handshake); with the handshake now in the landing counter, user total = forward bill (= entry counter × tunnel rate when rates match). Test `TestLandingHandshakeOwnLandingRuleBilledOnce` + contract `TestRealityHandshakeContract` (SQLite + PG): before = short by the handshake, after = exactly the rule's bill; quota, server quota and traffic_daily equal.
- **APIs (ⓘ numbers, omitted while 0 → byte-identical JSON without handshake):** landing node JSON `handshakeUpBytes/DownBytes/BilledIn/BilledOut`; `/user/package` userInfo + `/user/list` items `handshakeIn/handshakeOut` (Σ the user's nodes in the user's current period, capped by inFlow/outFlow); admin server list `handshakeIn/Out`; landing monitor node + server `handshakeIn/Out`. Repo `UserHandshakeTotals(resetDays, now)` (one grouped query) is what plan 419's TG screens can call; no TG file touched.
- **Frontend:** `components/reality-handshake-tip.tsx` (HelpTip, label 「Reality 握手」, text 「其中 Reality 握手 ↑x ↓y（已计入）」 + one line why), rendered only when > 0: 主页 已用流量, admin 用户 list (table + card + 归零 dialog), 我的节点 node rows (desktop + phone), server traffic chip (not on a 流量池 bar), admin 全部用户 header, admin 节点详情, admin server ⋯ facts row, 监控 → 落地 node card/list/table + server 本期流量.
- **Scope:** native FLVX landings only. Boil Hinet 158 = landing server 7, source `shared` (mmwx Helper renders its Core and guards) → untouched, no FLVX guard there. Shared/mmwx-integrated landings would need the mmwx Helper to render per-node guards and report their counters → cross-project follow-up, not done.

### Lab perf (TestGuardPerfNetnsLab, pinned Core v1.4.96, 3 netns, real Manager, 8 Reality nodes; run3 + scale-only)
| metric | shared #1 | per-node #1 | shared #2 | per-node #2 |
|---|---|---|---|---|
| setup p50 / p95 / p99 (ms, 600 sequential, HTTP request) | 4.08 / 8.40 / 30.0 | 2.98 / 4.51 / 6.5 | 2.84 / 4.08 / 6.5 | 3.62 / 6.81 / 9.3 |
| failed connections | 0 | 0 | 0 | 0 |
| iperf3 1 / 8 streams 30 s (Mbit/s) | 3549 / 16076 | 3697 / 16338 | 3658 / 14659 | 3256 / 14414 |
| Core CPU s: 1 / 8 streams | 32.4 / 97.8 | 32.1 / 98.0 | 32.6 / 98.0 | 33.1 / 97.6 |
| Core RSS after load (MiB) | 49.6 | 55.1 | 56.5 | 55.2 |
| loopback guard listeners | 1 | 8 | 1 | 8 |
| agent collect() ms | 20.1 | 21.1 | 30.0 | 23.5 |
No regression beyond noise (dev box shared with another worker). 32 nodes idle 60 s: per-node +31 listeners/fds (72 vs 41), RSS 37.7 vs 37.9 MiB; switch 32 nodes ≈ 2 s / 99 hot API calls, steady tick unchanged (statsquery + lsi). Transient after a big switch: API-call sockets + Go pipe cache gone within 15 s / next GC.
Switch-over shared → per-node (and back): 20 held conns through the moving node + 10 through a node that keeps its port all alive; prober every 20 ms: 289/289 and 290/290 ok, one connection ~0.2 s slower at the switch. Moving nodes: rmi + adi of their inbound (hot), new guard adi, one adrules.
Counters on the real Core: only the node's own guard grows (600 conns ≈ ↑1.06 MB ↓0.57 MB); 50 unauthenticated right-SNI probes counted on the node's guard (↑82 KB ↓122 KB).

### Prod-copy proof (`unshare -n`, fork.213 paneld vs plan-422 paneld)
- Subscriptions: 15 subs × 8 UAs = 120/120 byte-identical, with b.db re-planned to per-node guard ports (all agents simulated at landing_guard 4).
- API views (admin + every user: forward/node/user/tunnel/landing lists, landing/monitor, traffic/*, user/package): 152 identical, 13 differ only in volatile bestPick.updatedAt; no new keys (handshake fields omitted while 0).
- Guard plan on the copy: 21 native Reality nodes, 9 keep their port, 12 move (Bestvm US 197/199, 马年 268/274/277/299, Tcscloud 284/285/287/288/289/292), no range warning.
- Billing replay (rule 625 Dmit Echo → own node 197, real rows): baseline report bills nothing; then user +214 000 / +1 160 000 = the rule's bill exactly once (old way 104 000 / 600 000); server quota, traffic_daily, node billed equal.

### Screenshots
42 shots (phone 390 + desktop 1440, light/dark, DSF 1) at http://104.145.236.29:8791/reality-hs-422/ — lab paneld on a prod-DB copy, handshake values 概念 (seeded from fleet_guard.txt ratios × each node's billed this period).

### Fix found in self-review
- The handshake columns were written only while "in use" (checked after the baseline was cleared / the period reset zeroed them) → a forgotten baseline or a period reset without a billed delta could stay stale. Now the columns are written whenever any of them changed (`handshakeColumnsOf` before/after); test `TestLandingHandshakeColumnsWritten`.

### Gates (final tree 2ba255e0)
- go vet: go-backend 0, go-gost/x (landing, service, socket) 0; go-gost/x landing tests ok.
- SQLite `go test -p 1 ./...`: all packages ok except handler `TestLandingRateTrackerMemoryFootprint` (heap delta underflow → 1.8e19 B): test + landing_monitor_rates.go identical to fork.213, 3/3 alone (174 B/entry), same known flake recorded in the fork.203 / fork.210 / fork.211 gates, not in CI → pre-existing.
- PG (`FLVX_POSTGRES_TEST_DSN`, -p 1): handler ok 440 s, repo ok 456 s, contract ok 697 s (contract re-run alone after the session stop at the usage limit; first log was empty).
- Frontend: tsc 0, vite build ok, eslint on changed files = fork.213 base (25 findings / 8 errors, all pre-existing; none new).
- CI: run 50042257196 (2ba255e0) and 50040676754 (235f7d03) green — Build Go Backend, Build Frontend, Go Backend PostgreSQL Contract, Build Agent.
- Summary (Chinese): /root/flvx-workers/runs/reality-handshake-billing-422/summary.md. NOT released; release = separate step (panel any time; then targeted OTA of the 7 native Reality landing hosts in the 02–06 window / idle).

