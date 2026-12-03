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
- **IP-sub users** (name not handed out): round 1 drained them too; **r2 (user decision 12-03): no
  draining** — the plan 272/364 clock (3 min or a sub pull), then the old entry is cut as before 376.
- **Second 换主入口 while the old entry is still open**: named grants — that entry moves to draining (kept
  until its connections end, capped) and then closes; IP-sub grants (r2) — cut as before 376; switching
  back onto a draining entry drops it from the list.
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

## Round 2 — 利群汇聚 tidy-up (task `leikwan-seamless-switch-376-r2`, build + gallery, STOP before release)
User feedback on the round-1 gallery (12-03 evening): 专线 rows carry too many list-like chips; 「当前指向」
should read as a pointer; 「流量正在走」 duplicates it → an icon. Rule of thumb: 「状态」 outside,
「目录型 / 列表型」 folded behind a tap. Frontend only (no backend, no agent).

Design:
- 专线 row (desktop header line 2 + H5 opened card): `备线 开 ▾` (tap → 备线隧道 name, type, path +
  前置→备线入口 latency, auto / linked counts; red ⚠ = admin must act: 备线未建好 / 要按新备线重建) or plain
  `备线 不建`; `加速 全开 ▾` (tap → 预热池 主·备·待命, 日志快切, 切回前复查, each with its value; amber ⚠
  on the chip and the item when one is off or a rule's 主入口 cannot run it) — 「加速」 = the 专线 dialog's
  「利群加速」 section; state chips stay outside (route, tcp+udp, N 条, 单向 ×1 — now on H5 too).
- 授权 card: 「当前指向 X」 → arrow tag right after the entry name `gxccuh7.imgamer.top [➜ 阿里广州]`
  (teal = the 主入口, amber = still the old one while re-pointing); 「流量正在走 X」 → a three-chevron
  flow mark »»» (green = 主入口, amber = not; gentle left-to-right pulse, static with
  prefers-reduced-motion; screen-reader text + title keep the full wording).
  Variant A (recommended, default): the mark rides on the chip that already names that entry (the arrow
  tag, 「旧入口 X 保留中 / 收尾中」); only entries without such a chip get their own `»»» X` chip.
  Variant B (`VITE_LK_FLOW_SEPARATE=1` build, gallery only): the arrow tag stays plain, every entry with
  traffic gets its own `»»» X` chip. 376 wording (保留中 / 收尾中 · N 个连接 / red ⚠ / ⓘ) unchanged.

### Round 2 checklist
- [x] Line pills: `line-pills.tsx` (备线 detail + 加速 dropdown, ⚠ levels), desktop header + H5 card;
      clicks / keys inside never toggle the 专线 accordion
- [x] Pointer tag + flow mark (`live-switch.tsx`, `entry-state.tsx`, CSS keyframes + reduced motion);
      admin desktop card, H5 card, grant dialog, user page; variant switch
- [x] Gates: tsc 0, eslint 0 on changed files, npm build ok
- [x] Lab on a prod-DB copy (round-1 lab recipe) + round-2 shots: before vs after, desktop + 390 px,
      light + dark; dropdowns open; ⚠ cases; grant card 正常 / 改指中 / 保留中 / 收尾中 / closed-attempts;
      variant A vs B; Δy 0 when a chip is tapped inside an open / closed 专线
- [x] Gallery http://104.145.236.29:8791/leikwan-seamless-switch/r2/
- [x] First push 7ffb0dab, CI 47104249849 green
- [x] Addendum (user decision, arrived during r2): IP-sub grants never drain (phase pass, sub pull, second
      switch → cut as before 376; grace view `drainNext` false for them; node-group note no longer says
      「之后只保留已有连接」); chained switches of named grants keep draining (capped) then close
- [x] Addendum wording: the old entry always closes — `closeBy` (grace + live.old) → 「保留中 · N 个连接 · 最晚
      HH:mm 关闭」, 「收尾中 · 还有 N 个连接 · 用完或最晚 HH:mm 关闭」, banners / GraceNotice / tip / dialog /
      node-group note; IP-sub dialog wording back to 「然后停用」
- [x] Addendum tests: unit (IP-sub 3 min + pull → closed, IP-sub second switch → earlier entry closed,
      grace view, closeBy), backend `go test ./...`, lab re-run + gallery update (IP-sub concept shots)
- [x] Push branch (09584238), CI 47108364063 green (backend, agent, frontend, PG contract); summary
      runs/leikwan-seamless-switch-376-r2/summary.md; STOPPED (no tag / deploy / OTA) — release = fork.201 after the user OKs r2

Addendum results: backend `go vet` + `go test ./...` (SQLite) all 30 packages ok; new / changed unit tests
`TestLeiKwanDrainFallbacks` (IP sub: 3 min and sub pull → closed, grace view drainNext false),
`TestLeiKwanDrainSecondSwitchIPSub`, `TestLeiKwanLiveViewCloseBy`; lab re-run 76/76 (+ IP-sub concept shots,
「最晚 HH:mm 关闭」 wording checks). Node-group 利群 note: 「之后只保留已有连接」 for IP subs removed, drain notes
carry 「用完或最晚 HH:mm 停用」.

Round 2 results: lab (prod-DB copy in `unshare -n -m`, round-1 recipe, dists before = 552713fc / A / B side by side)
71/71 checks — chip taps and Enter never toggle a 专线 (Δy 0 desktop open + closed, H5 open card), ⚠ only where
due, one »»» per entry in A (the arrow tag wins while re-pointing), none on the arrow tag in B. Real ⚠ material on
prod data: 火山上海 runs the 稳定版 client (no 预热池 / 快切触发). Fix found by the shots: a plain `<span>` chip
wrapper stretched its flex row (京德 chips taller) → all chip wrappers `inline-flex` (also round-1's).

## Release notes for fork.201 (next round)
- Panel: AutoMigrate adds `leikwan_grant.entry_drains` (text, default ''); fork.200 ignores it → rollback
  needs no DB step (a draining entry then gets the old hard block at the next push).
- Agents: OTA the 利群入口 hosts (百度云广州 58, 阿里广州 60 online; 火山广州 52 / 火山上海 61 offline on
  fork.143 — old-agent fallback until they are upgraded). The agent rewrites `inet flvx_leikwan` once
  (layout 2, counters kept). Check the agent restart does not restart ultra-forward units.
