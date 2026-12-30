# 451 — 线路机不合规 误报：暂停规则的落地节点已被自动删除（build + release 3.0.27-fork.229）

Coordinator 99e8ebc9, 12-31 TW. Owner approved 「按你推荐的改」.

## What happened
- 12-31 00:09:55 TW TG `转发「dmit」：线路机不合规` (rule_alert_state fw:714:line, first_seen 00:04:54).
- Forward 714 (user 88 thana@solbottt, tunnel 116 「Dmit Echo -> US」, entry Dmit Echo node 56 = 线路机) targets
  landing node 225 (his own vless_reality_vision node) → compliant when created 11-24.
- User expired 12-23 → node 225 paused_expired, forward 714 status 0 / landing_auto_paused 1. After the 7-day
  `landingGracePeriod` the lifecycle deleted landing node 225; forward 714 still carries landing_node_id 225.
- `decorateForwardChains` → `forwardLineCompliant`: `LandingNodeProtocols` has no entry for 225 → "not a Reality
  landing node" → 不合规. Same function feeds the 转发 page 「线路机不合规 N 条」 and `collectForwardRuleAlerts` → TG.
- Same shape: forward 641 (user 86, tunnel 101, landing 207 gone) — tunnel 101 is not a 线路机 tunnel, never alerted.

## Rule (handler only)
On a 线路机 tunnel, a forward that is **paused** (status != 1) AND whose `landing_node_id > 0` is **absent from a
successful** `LandingNodeProtocols` lookup is not 不合规 (no `lineNonCompliant`, not counted, no TG alert). If the
lookup errors, behaviour is unchanged. Active forwards on a missing node, hand-typed targets, non-Reality landing nodes
and chain rules are flagged exactly as before. No data change, no lifecycle change, no schema, no agent, no App.

Code: `go-backend/internal/http/handler/line_machine.go` (`pausedOnDeletedLanding` + skip in `decorateForwardChains`;
item key `status` = forward list item key), `rule_alerts.go` (`collectForwardRuleAlerts` items carry `status`).
Missing `status` key → treated as active (1) = old behaviour.

Base: `maintenance/3.0.27-fork.228-tg-rebind-text` (= tag 3.0.27-fork.228 + plan-450 docs, prod).
Branch: `feature/3.0.27-451-line-dangling` → `maintenance/3.0.27-fork.229-line-dangling`, tag `3.0.27-fork.229`.

## Checklist
- [x] Worktree /root/projects/flvxx/wt-451 + branch from fork.228 maintenance branch
- [x] Handler fix (line_machine.go + rule_alerts.go)
- [x] Unit tests `handler/line_dangling_landing_test.go`: paused + missing → not flagged; active + missing → flagged;
  paused + existing SS node → flagged; paused hand-typed → flagged; active Reality → compliant; list count + TG
  alert collector agree; resume → flagged again. Test fails with the skip disabled (verified), passes with it.
- [x] Gates: go vet, handler package, contract suite (base comparison)
  - go vet ./... 0. `internal/http/handler` full package: only `TestLandingRateTrackerMemoryFootprint` failed once
    (heap delta underflow = known GC flake, fork.219 note) → 3/3 PASS alone; new tests + `TestLineComplianceAck` PASS.
  - Contract suite (SQLite, 261 s): only `TestTelegramNoticeContract` (:183 「timeout waiting for bound alive」) +
    `TestTelegramPanelContract` (:160 「timeout waiting for bound」) FAIL — identical on untouched tag 3.0.27-fork.228
    (pre-existing). All forward / line_protocol / chain / landing contract tests PASS.
- [x] Commit + push branch, CI Build Check green — e99850cf, CI 52805425669 (incl. PostgreSQL contract) green
- [x] Maintenance branch + annotated tag 3.0.27-fork.229, Images green, release assets verified
  - Tag → 05335fe2. CI 52807666531 / 52807669809 green, Images 52807673458 green (1st attempt, ~18 min). Latest, not
    prerelease, 10 assets = fork.228 set, compose images `:3.0.27-fork.229`, PINNED_VERSION / REPO=ImoLR/FLVXR2 in
    both scripts, gost-amd64 sha256 OK.
- [x] Prod: confirm fork.228, snapshots before (agents, subs, DDNS, 线路机不合规 set) — .env/compose = fork.228;
  34/36 online; 195 subs; DDNS rows + dig; admin forward/list `lineNonCompliantCount` 1, flagged {714}
- [x] Prod backup + rollback dir pre-fork229-*, prune (keep one) — /opt/flvx-svc/rollback/pre-fork229-20261230T181717Z
  (DB quick_check ok, images local/flvxx-*:pre-fork229-20261230T181717Z); prune removed pre-fork228 + fork.227 images
- [x] Swap to fork.229, checks after (version, agents, subs, DDNS, logs 15 min, 不合规 set, fw:714 resolved)
  - Swap 02:17:18–02:17:25 TW (12-31); version.json `3.0.27-fork.229-myafwxic`, backend healthy, 0 restarts.
  - Agents 34/36 before = after = +15 min (same nodes/versions); DDNS rows + dig identical, 0 ddns alerts; subs
    195/195 byte-identical (last_pull restored on 14); logs 15 min: 56 lines, 0 panic, 0 error.
  - 线路机不合规: before count 1 {714} → after count 0 {}; nothing else changed (0 acked before/after).
  - `[rule-alert] ✅ 已恢复：转发「dmit」：线路机不合规` at 02:25:19 TW (one admin TG resolve, normal path);
    rule_alert_state id 14 fw:714:line `sent` → `cleared`. No user message, no data change.
- [x] Memory + ledger updates, plan marked complete

## Rollback
`/opt/flvx-svc/rollback/pre-fork229-20261230T181717Z/rollback.sh` (→ fork.228 images; `--restore-db` not needed, no DB change).
