# 335 — Three small fixes from audit 331

Same branch as plan 334 (`feature/3.0.27-334-public-ip-whoami`), separate commits.
Source: /root/flvx-workers/runs/user-node-audit-1128/audit-full.md items 2–4.

## a. Agent log noise: 「收到命令: LandingPeerRtt」
- Fachost seednet 黑五 journal: 180 lines / 6 h (≈ 700/day) of `🔔 收到命令: LandingPeerRtt`
  (利群「端内」 measurement every 2 min); also 马年 / 99u / Bestvm JP B.
- Fix: LandingPeerRtt joins `isRoutineCommand` (target "port=N"): no line per command; failures
  still logged (first + summary + recovery, routineLogs).

## b. Service byte counter underflow (2^64−1)
- rickzong's paused UDP service `63_13_211_udp` showed inputBytes 18446744073709551615 (audit
  work/gstats/2.json). `takeServiceTraffic` does Get then SubtractTraffic(read value): two takers on
  the same Stats (e.g. a service's final flush racing another observe loop) both read X and both
  subtract X → wraps to 2^64 − X (X = 1 byte here).
- Fix: `Stats.TakeTraffic()` = atomic Swap(0) per counter (concurrent adds kept, two takers get
  disjoint bytes); SubtractTraffic and negative Add (current conns) clamp at 0 (CAS loop).
  Unit tests: concurrent takers never wrap and never lose bytes; over-subtract clamps; current
  conns decrement below 0 stays 0.

## c. 「禁止端口扫描」 shows 「未生效」 on a native landing with 0 nodes
- Tcscloud Seednet (landing server 12, 0 nodes): state `pending` 「未生效：等待同步到落地服务器」
  because the panel only sends identities once a node exists.
- Fix: native server with 0 live nodes and otherwise pending → existing neutral state `idle`
  (slate chip 「暂无节点」, label 「暂无节点：新建节点后自动生效」, same as shares), on the card, the
  admin 内置 per-server list and the server's 路由规则 view (so the card / dialog states agree).
  Not an admin ⚠ (admin-attention only flags scan error / core).

## Tasks
- [x] a. LandingPeerRtt routine (no 「收到命令」) + test
- [x] b. TakeTraffic + clamps + tests
- [x] c. native 0-node idle state (card, admin list, rules view) + handler test
- [x] tests pass (with plan 334), released with plan 334

## Result
Released in fork.182 (11-29 02:17 TW) with plan 334. Agent parts (a, b) are on the 5 OTA'd dynamic-IP
nodes only; the rest of the fleet gets them with the 330 fleet OTA. (c) is panel-side and live now.
