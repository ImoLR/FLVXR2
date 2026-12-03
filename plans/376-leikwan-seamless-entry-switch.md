# 376 — 利群换主入口真正无感（旧入口按流量收尾 + 「流量正在走」）

Task `leikwan-seamless-switch-376` (Claude xhigh). Branch `feature/3.0.27-376-leikwan-seamless-switch`
from fork.199 (`maintenance/3.0.27-fork.199-ui-tips-mytree` @ 632e1b87); merges plan 374
(`feature/3.0.27-374-leikwan-live-state`, the polling this plan extends). Release = fork.201
(release doc `plans/377-release-fork201.md`) after the user OKs the gallery — NOT in this round.

## Why
12-03 the friend (imolr's 利群 sub, NekoBox, nodes on gxccuh7.imgamer.top) saw a few pages break
at 换主入口: when the 3-min grace ends the old entry's nft `inet flvx_leikwan` drops the port in
`pre` + reply drop in `post` → **established flows are cut too**. And 3 min is too short for
mainland DNS / client caches (AliDNS answered the old target 12 min after a switch).

## Design (settled in the brief; details here)
Per grant, after the entry name answers the new 主入口 (plan 370 `entry_dns_wait` stays):

| phase | old entry (owner's ports) | ends |
|---|---|---|
| open (`prev_entry_node_id`) | new + established | named grant on a drain-capable agent: ≥ 3 min after DNS confirm AND no new conn on those ports for 5 min (counted before any drop), cap 2 h; IP-sub grant: 3 min or a sub pull (unchanged) |
| draining (`entry_drains` JSON list) | NEW conns dropped (`ct state new` drop), established flow both ways | 0 established conns on those ports (agent: /proc/net/nf_conntrack, non-local src) or cap 2 h → closed |
| closed | today's full drop | — |

- Old agent (no `state.drain`): unchanged — 3 min then hard block (no drain sent).
- Quota / expiry / 停用 (BlockReason) = hard block as today. allEntries / 只开主入口 unchanged.
- A second 换主入口 while the previous old entry is still open moves that one to draining
  (max 3 draining entries per grant) instead of cutting it.
- Agent counts `ct state new` per port (`n<port>` counters, in a `newc` chain jumped to only by
  new-state packets) **before** the block / drain drops → panel sees attempts on closed entries.
- Panel keeps an in-memory per host/port observation (new-conn deltas, byte deltas, live conns).
- UI (add-only): 「流量正在走 X」, amber 「旧入口 X 还有 N 个连接，用完自动关闭」 (open / draining),
  red ⚠ 「客户端还在连已停用的入口 X …」 (≥ 5 attempts / port / 10 min), ⓘ DNS-cache note;
  fixed 「到 HH:mm」 wording replaced; 374's polling extended to open / draining / attempts.

## Checklist
- [ ] Agent: sync `drain` / `watch`, `state.drain` capability, `n<port>` new-conn counters before drops,
      drain rule (`ct state new` drop), live conn count (conntrack, drain ∪ watch only), live-table
      self-check (ports int or `0x… [invalid type]`), layout version re-apply; unit tests
- [ ] Panel: model `entry_drains`; gen per host block / drain / watch (drain only to capable agents);
      in-memory observation store; phase pass (open → draining → closed, caps, logs); grant save +
      sub pull move the old entry to draining; grant view `live`; node uses text
- [ ] Panel tests: phase transitions by counters and caps, quota still hard, old-agent fallback,
      second switch keeps the first draining, API view
- [ ] Frontend: types, 流量正在走 / amber / red ⚠ / ⓘ on admin 授权 card (desktop + H5), grant dialog,
      user 利群 page; wording; 374 polling condition
- [ ] Gates: go vet + SQLite ./... (compare fails with base), go-gost/x vet + test, tsc 0,
      eslint 0 on changed files, npm build
- [ ] Live proof on a lab port on a 利群 entry host (not the friend's ports): long TCP stream
      survives draining, new conn refused, stream ends → closed; table restored
- [ ] Gallery /root/mmwx-preview/leikwan-seamless-switch/ (prod DB copy, lab panel; desktop + 390 px,
      light + dark; 正常 / open / draining / closed-with-attempts)
- [ ] Push branch, CI green; summary; STOP (no tag / deploy)
