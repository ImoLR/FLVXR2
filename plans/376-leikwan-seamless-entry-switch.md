# 376 — 利群换主入口真正无感（旧入口按流量收尾 + 「流量正在走」）

Task `leikwan-seamless-switch-376` (Claude xhigh). Branch `feature/3.0.27-376-leikwan-seamless-switch`
from fork.199 (`maintenance/3.0.27-fork.199-ui-tips-mytree` @ 632e1b87) + merge of plan 374 and then of
`maintenance/3.0.27-fork.200-leikwan-live-state` (prod fork.200, clean merge) → the branch = fork.200 + 376.
Release = fork.201 (release doc `plans/377-release-fork201.md`) after the user OKs the gallery — NOT in
this round (no tag, no deploy, no OTA).

## Why
12-03 the friend (imolr's 利群 sub, NekoBox, nodes on gxccuh7.imgamer.top) saw a few pages break
at 换主入口: when the 3-min grace ends the old entry's nft `inet flvx_leikwan` drops the port in
`pre` + reply drop in `post` → **established flows are cut too**. And 3 min is too short for
mainland DNS / client caches (AliDNS answered the old target 12 min after a switch).

## Design (as built)
Per grant, after the entry name answers the new 主入口 (plan 370 `entry_dns_wait` unchanged):

| phase | stored as | old entry (owner's held ports) | ends |
|---|---|---|---|
| open | `prev_entry_node_id` (as before) | new + established; agent `watch` (new / live counts) | named grant on a drain agent: ≥ 3 min after the DNS confirm AND no new connection on those ports for 5 min, cap 2 h; IP-sub grant: 3 min or a sub pull (plans 272/364 unchanged) |
| draining | `leikwan_grant.entry_drains` JSON `[{"n":node,"s":ms}]` (≤ 3) | NEW conns dropped (`ct state new` drop), established flow both ways | 0 established conns on those ports (agent count taken after the drain began) or cap 2 h or node offline → closed |
| closed | — | today's full drop (block) | — |

- **Old agent** (report `state.drain` 0): unchanged — 3 min, then hard block; the panel never sends
  drain / watch to it (blocks instead).
- **Quota / expiry / 停用** (BlockReason) = hard block on every host as before (never drained / watched).
  allEntries + 只开主入口 semantics unchanged; admins = users (366).
- **IP-sub users** (name not handed out): chose the trivial unification — the open phase keeps the
  plan 272/364 clock (3 min or a sub pull), then **draining** instead of a cut on drain agents.
- **Second 换主入口 while the old entry is still open**: that entry moves to draining (kept until its
  connections end) instead of being cut; switching back onto a draining entry drops it from the list.
- Phases move in the 1-min light pass (`leiKwanEntryPhasePass`, compare-and-set update, one log line per
  step per grant); idle cost = one indexed read that finds nothing. The pass ends clock graces too, so
  `lkGraceOpen` = an old entry is set (views no longer close it by the clock on their own).
- Agent (`go-gost/x/socket/leikwan_drain_linux.go`, table layout 2): `ct state new jump newc` → per-port
  `n<port>` counters **before** the block / drain drops (attempts on a closed entry are visible), then
  block, then drain (`ct state new` drop), then the u/d byte counters (billing unchanged). Live conns
  from /proc/net/nf_conntrack (TCP ESTABLISHED, answered UDP, remote sources only — the warm pool's
  127.0.0.1 and own addresses excluded), read **only while** drain / watch ports exist. Live-table
  self-check reads the drop rules back (nft 1.0.x prints `0x271f [invalid type]`; 1.1.x numbers;
  one-element sets print as scalars) and rewrites on drift; an unreadable drop = no verdict (no loop).
  A pre-376 table is rewritten once (named counters keep their values).
- Panel memory observation (`lkObsStore`): per host/port new-conn and byte deltas (11 min), live
  counts; refused attempts count only between two samples where the port was closed.
- UI (add-only): 「流量正在走 X」 (green = 主入口, amber = not; 5 min bytes ≥ 1 KB; grey 「最近 5 分钟没有
  流量」), amber 「旧入口 X 保留中 · N 个连接」 / 「收尾中 · 还有 N 个连接」 + banners, red ⚠ 「客户端还在连
  已停用的 X」 (≥ 5 refused attempts on one port in 10 min; also ⚠ on the 授权 tab), ⓘ DNS-cache note;
  fixed 「到 HH:mm」 gone where the end is by traffic (kept for clock graces); dialog wording follows the
  current 主入口's agent (`entryNodes[].drain`); plan 374's polling follows open / draining / attempts.

## Checklist
- [x] Agent: sync `drain` / `watch`, `state.drain` capability, `n<port>` new-conn counters before drops,
      drain rule, live conn count (drain ∪ watch only), live-table self-check (hex), layout re-apply; unit tests
- [x] Panel: model `entry_drains`; gen per host block / drain / watch (drain only to capable agents);
      in-memory observation; phase pass (open → draining → closed, caps, logs); grant save + sub pull move the
      old entry to draining; grant view `live` + `grace.byTraffic/capAt/drainNext`; node uses text; entry
      nodes `drain` flag (line + grant lists)
- [x] Panel tests: unit `leikwan_drain_test.go` (by traffic, caps, old-agent + IP-sub fallbacks, quota hard,
      second switch, live view / attempts, sync JSON keys); contract `TestLeiKwanSeamlessSwitchContract`
      (SQLite + PostgreSQL); updated grace tests for the pass-owned close
- [x] Frontend: types, live-switch.tsx, GraceNotice, admin desktop + H5 card, grant dialog, user page, 374 polling
- [x] Gates: go vet (backend, go-gost/x), backend `go test ./...` SQLite + PG (only known flake, see below),
      go-gost/x/socket tests, agent binary builds, tsc 0, eslint 0 on changed files, npm build ok
- [x] Live proof on 阿里广州 (nft 1.0.6, kernel 6.1) + 百度云广州 (nft 1.1.3, kernel 6.12) + dev box, in
      throwaway netns (lab port 39376; host table hash before = after; files removed): 40 s stream 40/40 s
      full through the drain, new conn refused while draining and closed, attempts counted, hex listing parsed
- [x] Gallery http://104.145.236.29:8791/leikwan-seamless-switch/ (42 PNGs; prod DB copy in an isolated lab
      panel, leikwanlab-only report hook; counters + the wings concept grant labelled; 36/36 checks)
- [x] Push branch, CI green (run 47097187572: backend, agent, frontend, PG contract); summary; STOP here
      (no tag / deploy) — release round = fork.201 + OTA of the 利群 entries after the user OKs the gallery

## Results
- Live proof logs: `/root/flvx-workers/runs/leikwan-seamless-switch-376/work/live-proof-*.log`.
- Known flake (not this plan): `TestRuleAlertsEndToEnd` fails ~1 in 5 on the unmodified fork.199 base too
  (same message, timer-based).
- Resource: agent reads conntrack only during a switch (hosts have ~300–530 conntrack lines today); one
  extra nft rule per port in a chain entered only by new-state packets; panel observation < 50 KB.

## Release notes for fork.201 (next round)
- Panel: AutoMigrate adds `leikwan_grant.entry_drains` (text, default ''); fork.200 ignores it → rollback
  needs no DB step (a draining entry then gets the old hard block at the next push).
- Agents: OTA the 利群入口 hosts (百度云广州 58, 阿里广州 60 online; 火山广州 52 / 火山上海 61 offline on
  fork.143 — old-agent fallback until they are upgraded). The agent rewrites `inet flvx_leikwan` once
  (layout 2, counters kept). Check the agent restart does not restart ultra-forward units.
