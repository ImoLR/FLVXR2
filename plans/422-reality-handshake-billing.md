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
- [ ] 7. Gates: go vet, go test SQLite + PG (handler/repo/contract), go-gost/x landing tests, tsc, eslint changed files, build
- [ ] 8. Lab perf: shared vs per-node guard (handshake p50/p95 ≥500 conns, throughput 1 + 8 streams ≥30 s, CPU/RSS Core+agent, fds/sockets, listeners), N-guard resource cost, switch-over behaviour
- [ ] 9. Prod-copy proof (unshare -n): fork.213 vs new paneld — subs byte-identical, API views identical except new fields, billing check
- [ ] 10. Screenshots of every ⓘ (390 px + desktop, light/dark) → `/root/mmwx-preview/reality-hs-422/`
- [ ] 11. Push, CI green, summary (Chinese) → runs/reality-handshake-billing-422/summary.md

## Notes

### Design (as built)
- **Agent (go-gost/x/landing, GuardVersion 3 → 4).** `collect()` already reads every `inbound>>>` counter with one `statsquery`; a node that is the *only* node on its guard port (`guardSoleTags(m.guardByTag)`) now also reports that guard's cumulative counters as `guard_tag` / `guard_up_bytes` / `guard_down_bytes` (no extra Core call). Shared guards (older panel) are attributed to nobody. Guard routing rules of guards with the same dest + serverNames are rendered as ONE allow + ONE block rule listing all their tags (a key with one port renders byte-identically to before), so per-node guards do not add routing rules. Nothing in VLESS/REALITY/SS changes; the Core is unchanged (pin v1.4.96).
- **Panel guard ports.** `EnsureLandingGuardPorts(serverID, perNode)`; `perNode = node.landing_guard >= 4` (the agent that reports guard counters). Every landing node is its own group (`node|<id>`), chain copies keep sharing among themselves (`chain|dest|names`, never with a node). Same allocator/conflict rules as plan 127 (top of the server's port range, every port check counts guard ports). The first (lowest id) node of a shared group keeps the old port; the others get new ports. An older agent (rollback) regroups to shared ports.
- **Billing (`applyLandingCountersTx`, native counters only).** `landingHandshakeDelta`: no guard in the report → nothing, baseline forgotten; tag new to the node in the same Core epoch (rollout, new node, port move) → baseline only (not retroactive; a reused port's old bytes are never billed); newer Core epoch → whole counter; same tag + epoch → increase; decrease → re-baseline. The delta is added to the node's up/down BEFORE billing → node bytes, BilledIn/Out (node traffic limit), user in/out (已用), monthly quota, user_server_quota, traffic pools, traffic_daily all include it. Kept apart: `handshake_up/down_bytes` (raw since rollout), `handshake_billed_in/out` (this period; reset with billed_in/out by the period job and the admin flow reset), `handshake_tag` + last-seen (baseline). New columns via AutoMigrate (7 × landing_node, defaults 0/'').
- **Own-landing rules stay billed once:** `planLandingForwardBilling` subtracts the landing bill computed from the ENTRY counter (which already contains the handshake); with the handshake now in the landing counter, user total = forward bill (= entry counter × tunnel rate when rates match). Test `TestLandingHandshakeOwnLandingRuleBilledOnce` + contract `TestRealityHandshakeContract` (SQLite + PG): before = short by the handshake, after = exactly the rule's bill; quota, server quota and traffic_daily equal.
- **APIs (ⓘ numbers, omitted while 0 → byte-identical JSON without handshake):** landing node JSON `handshakeUpBytes/DownBytes/BilledIn/BilledOut`; `/user/package` userInfo + `/user/list` items `handshakeIn/handshakeOut` (Σ the user's nodes in the user's current period, capped by inFlow/outFlow); admin server list `handshakeIn/Out`; landing monitor node + server `handshakeIn/Out`. Repo `UserHandshakeTotals(resetDays, now)` (one grouped query) is what plan 419's TG screens can call; no TG file touched.
- **Frontend:** `components/reality-handshake-tip.tsx` (HelpTip, label 「Reality 握手」, text 「其中 Reality 握手 ↑x ↓y（已计入）」 + one line why), rendered only when > 0: 主页 已用流量, admin 用户 list (table + card + 归零 dialog), 我的节点 node rows (desktop + phone), server traffic chip (not on a 流量池 bar), admin 全部用户 header, admin 节点详情, admin server ⋯ facts row, 监控 → 落地 node card/list/table + server 本期流量.
- **Scope:** native FLVX landings only. Boil Hinet 158 = landing server 7, source `shared` (mmwx Helper renders its Core and guards) → untouched, no FLVX guard there. Shared/mmwx-integrated landings would need the mmwx Helper to render per-node guards and report their counters → cross-project follow-up, not done.

