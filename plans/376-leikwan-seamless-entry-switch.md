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

## Round 3 — variant B, 主入口 chip while switching, users switch their own entry (task `leikwan-seamless-switch-376-r3`, build + gallery, STOP before release)
User feedback on the r2 gallery (12-03 night):
1. Flow chips: **variant B only** — one 「»»» X」 chip per entry carrying traffic; variant A and the build flag
   `VITE_LK_FLOW_SEPARATE` go. 「加速」 stays the folded chip name.
2. 主入口 chip shows the switch: right after 换主入口 the 主入口 chip (admin grant card + user header) is amber with
   an arrow 「主入口 百度云广州 ➜ 阿里广州」 until the entry name answers the new entry (`grace.dnsWait` /
   `entryDomain.repointing`), then the normal 「主入口 阿里广州」. The 入口域名 pointer chip keeps r2's behaviour
   (amber while re-pointing) and is now shown to users too (names only).
3. No IPs for ordinary users on their 利群 pages / dialogs: names + the user's own entry domain. Backend trims the
   user views (grant `mainEntryHost` = the domain or absent, rule `entry.host` = the domain when handed out, 诊断
   `entryAddress` without the IP); IP-sub users see 「入口名 :端口」, the copy button still copies the address.
4. Users switch their own entry: the admin grants a set of allowed entries (new column
   `leikwan_grant.allowed_entries`, text JSON of node ids, '' = only the current 主入口 → existing grants
   unchanged; `backup_entry_node_id` stays reserved — it is one id for the parked 备用入口 idea, a set is a
   different thing). Admin grant dialog: multi-select, the 主入口 always in it. User API
   `POST /api/v1/leikwan-rule/entry-switch {mainEntryNodeId}` = the caller's own grant only: active, not expired,
   target in the set + in the entry group + online, not while the entry name is still re-pointing
   (`entry_dns_wait`), not within 30 s of the last change; same switch code as the admin's (grace → open → drain →
   close, same log line + 「（用户自己换）」). Host gen unchanged (only the 主入口 opens; allEntries as before).
5. User page = the admin layout: header chips (主入口 + 换入口 button when > 1 allowed entry, 备线, 入口域名 + B flow
   chips, **利群流量 used / granted**, **到期 = earlier of the grant's and the account's expiry**, labelled
   「跟授权 / 跟账号」), the admin's 「专线 · 转发」 tree (shared components, admin-only parts off) on desktop and
   the admin's 专线 accordion + rule cards on H5; the 换入口 dialog = the admin's grant dialog in a user mode.
   Grant-level 利群流量 / 到期 come back (ignored since plan 268): admin dialog fields 利群流量 GB (0 = 不限) and
   到期 (empty = 跟账号), enforced as block reasons 「利群流量已用完」 / 「利群授权已到期」 (whichever comes first);
   prod grant has 0 / 0 → nothing changes. 利群流量 used = the user's 利群 rules' billed bytes since his reset.

### Round 3 checklist
- [x] Backend: `allowed_entries` column + helpers; shared `lkSwitchEntry` (admin save + user switch); grant save
      takes `allowedEntryNodeIds`, `flowLimitGb`, `expireAt`; user `entry-switch`; grant views (admin: set + limits;
      user: allowed entries by name, 利群流量, 到期, pointer by name, no IPs); block reasons for grant limits
- [x] Backend tests: unit (block reasons, allowed set parse / normalise, switch rules) + contract
      `TestLeiKwanUserEntrySwitchContract` (own set only, other entries / other user's grant / pending re-point /
      cooldown rejected, admin-only fields absent, log line)
- [x] Frontend: variant B only (flag + A code removed); 主入口 chip amber ➜ while switching; shared 专线 tree /
      rule row / rule card for admin + user; user header (换入口, 利群流量, 到期); grant dialog: allowed-entries
      multi-select + 利群流量 / 到期 (admin), user mode (allowed entries, names only, no preview / 备线 / caps);
      no IPs on user pages; 374 live refresh after a user switch
- [x] Gates: go vet, backend `go test ./...` SQLite, tsc 0, eslint 0 on changed files, npm build ok
- [x] Lab (prod-DB copy, isolated) + real-API user switch end to end incl. a rejected pick; gallery r3
      (r2-B vs r3, desktop + 390 px, light + dark) at http://104.145.236.29:8791/leikwan-seamless-switch/r3/
- [x] Push (5484d324 backend, ca19e893 frontend, f65af19e plan), CI 47143728383 green (backend, agent, frontend,
      PG contract); summary runs/leikwan-seamless-switch-376-r3/summary.md; STOPPED (no tag / deploy / OTA) —
      release = fork.201 + OTA of the 利群入口 after the user OKs r3

Round 3 results:
- Backend: new `leikwan_entry_choice.go` (allowed set helpers, shared `lkSwitchEntry`, `lkUserSwitchCheck`, user
  `entry-switch`, grant limits view); grant/save takes `allowedEntryNodeIds` / `flowLimitGb` / `expireAt` (nil = keep;
  legacy `num` / `flowGb` / `expTime` still ignored); block reasons 「利群授权已到期」 / 「利群流量已用完」 (account
  limits named first); `leiKwanGrantUsable` also refuses an expired grant (rule create, 生成订阅, switch). User views:
  grant `mainEntryHost` = the entry name or absent, `allowedEntries` by name (+ drain flag for the dialog wording),
  `canSwitch`, entry-domain `pointsTo` by name (target / record type / error stay admin-only), 诊断 `entryAddress`
  「入口名 :端口」 for IP subs. Rule `entry.host` stays the IP in JSON (plan 370: the App's tcpPing; the entry name
  resolves to it anyway) — never rendered on the user page.
- Frontend: `rule-tree.tsx` (LineGroupBlock / RuleRow / RuleCard / PhoneLineBlock shared by admin + user; the address
  column now `minmax(184px,216px)` for entry names, user action column 236 px); `MainEntryPill` + `lkSwitchingFrom`
  (amber 「主入口 X ➜ Y」 while the name re-points); `AllowedEntriesPill`, `GrantLimitPills`; grant dialog: allowed
  multi-select (主入口 locked), 利群流量 GB + 到期 (presets 1 / 3 / 6 / 12 月 / 跟账号), `self` mode; user page on
  the admin layout; variant A code + `VITE_LK_FLOW_SEPARATE` removed. The user dialog gets the grant as it was when
  opened (a live re-read must not reset the pick — found by the lab).
- Tests: unit `TestLeiKwanAllowedSet`, `TestLeiKwanExpiryEarlier`, `TestLeiKwanGrantLimitBlocks`,
  `TestLeiKwanUserSwitchCheck`; contract `TestLeiKwanUserEntrySwitchContract` (SQLite local, PG in CI); plan-370 contract
  updated (users now get `pointsTo` by name). Backend vet ok, `go test ./...` 30/30 packages; tsc 0, eslint 0 on changed
  files, `npm run build` ok.
- Lab (prod-DB copy in `unshare -n -m`, paneld leikwanlab :19371, dists r3 :19372 / r2-B :19373; wings = concept user):
  104/104 checks — no entry IP anywhere on the user pages / dialog (HTML incl. titles), 1 allowed entry → no 换入口, the
  admin dialog saves the set + limits through the real API, the user switch through the real API (log line
  「…（用户自己换）」), rejected: 火山上海 (not allowed), re-pick while re-pointing, a user id in the body; amber 主入口
  chip while re-pointing → normal after the confirm; Δy 0 on the user's 专线 taps (desktop + H5). Gallery 62 PNGs.

## Round 4 — tidy layouts (task `leikwan-seamless-switch-376-r4`, build + gallery, STOP before release)
User feedback on the r3 gallery (12-03 night):
1. Admin desktop 授权 cards = the phone card: header (avatar + name + 主入口 chip), then label / value rows
   主入口 · 限额 · 域名 · 备线 · 转发 · 旧入口 · 流量, then 换主入口 / 取消授权. One shared component for desktop
   (always open, no ＋/−) and H5 (＋/− row); every grant state (switching, open / draining, closed-attempts, IP sub).
   Narrow column: labels left, values wrap inside their own row.
2. User 利群汇聚 = the admin's structure, own content:
   - no chip heap on top: a collapsed 「流量」 card (the admin's 「套餐流量 x / y ＋」 pattern) 「流量 332 MB / 不限」;
     open = 已用 (+ bar when capped), 总量 (不限 when 0), 到期 (the earlier of grant / account — date only, the source
     in the hover text), 周期 (每月 N 号重置, when the account resets; backend adds `flowResetDay` to the grant view);
   - H5 tabs 「转发 N」 / 「入口」 (like the admin's 转发 / 授权 / 入口机): 转发 = the shared 专线 accordion; 入口 = the
     user's entry card with the admin card's rows (主入口 + 换入口 when > 1 allowed, 域名 ➜ X, 备线, 旧入口, 流量 »»»),
     no IPs; desktop = the admin's grid: left 专线 · 转发, right column 流量 card + 入口 card;
   - the live notice banners stay (GraceNotice) on both.
3. 专线 headers: 「我的 N 条」 → a bare count pill 「N」 (admin and user, desktop like H5); empty 专线: no closed
   summary line (the 「0」 says it), open = 「还没有转发」 + 「添加转发」; short labels (备线 「开」, details in hover).

### Round 4 checklist
- [x] Backend: `flowResetDay` on the grant view (+ contract assertion)
- [x] Shared grant card (`grant-card.tsx`): fields rows + buttons; admin desktop + H5 use it; `LkExpandCard fixed`
- [x] User page: 流量 card (collapsed / open), H5 tabs 转发 / 入口, desktop grid (tree | 流量 + 入口), entry card
      (主入口 + 换入口, 域名, 备线, 旧入口, 流量), banners kept, no IPs
- [x] rule-tree: count pill 「N」, no empty closed summary, short empty-line text
- [x] Found in the lab: at 1280 px windows the tree is ~610 px once the right column is there — the rows (admin
      today, the user page worse) were crushed → the tree card is a size container; below 760 px the buttons get
      their own line under the row
- [x] Gates: tsc 0, eslint 0 on changed files, npm build ok; backend vet + `go test ./...` (SQLite) 30/30
- [x] Lab (prod-DB copy, isolated) + gallery r4 (r3 vs r4, desktop + 390 px, light + dark; admin grant cards in
      every state, user 转发 / 入口 tabs, 流量 collapsed / open, user switching, 1 allowed entry) — checks: no IP in
      the user HTML, Δy 0, no horizontal scroll at 390 px
- [x] Push (5360e922 backend, a3caa0a2 frontend, 60fc998d plan), CI 47158946612 green (frontend, agent, backend,
      PG contract); summary runs/leikwan-seamless-switch-376-r4/summary.md; STOPPED (no tag / deploy / OTA) —
      release = fork.201 + OTA of the 利群入口 after the user OKs r4

Round 4 results:
- Backend: grant view `flowResetDay` (the account's reset day, 0 = never; `lkGrantLimitsView`); contract
  `TestLeiKwanUserEntrySwitchContract` asserts it (SQLite local; PG in CI).
- Frontend: new `grant-card.tsx` — `AdminGrantCard` (desktop `fixed`, H5 accordion row; rows 主入口 · 限额 · 域名 ·
  备线 · 转发 · 旧入口 · 流量; `EntryChip` / `GracePill` moved here from admin-page), `UserEntryCard` (主入口 +
  换入口, 域名, 备线, 旧入口, 流量; names only), `UserFlowCard` (closed 「x / y」, open 已用 · 总量 · 到期 date ·
  周期). `LkExpandCard fixed` (always open, header wraps the chip under the name in a narrow column);
  `LkField` values `break-words` (a time stays whole). `SwitchPills` `bare` / `self`; `GrantLimitPills` wraps,
  「流量」 label, no `always` mode. User page: H5 tabs 转发 / 入口 under 流量 + 生成订阅; desktop = the admin
  grid. rule-tree: bare count pill (admin + user), no closed summary for an empty 专线, 「还没有转发」 +
  「添加转发」; `RULE_TREE_CONTAINER` + container-query grids.
- Lab (prod-DB copy in `unshare -n -m`, paneld leikwanlab :19391, dists r4 :19392 / r3 :19393; wings = concept user,
  his account expiry 2027-03-23 + reset day 25 are real): 227/227 checks — no entry IP in any user page / dialog,
  no horizontal scroll at 390 px, Δy 0 (专线 taps desktop + H5, rule card, 流量 card), every chip inside its card /
  none cut off / user name on one line (admin desktop + H5 cards, user cards, all states), user switch through the
  real API. Gallery 83 PNGs http://104.145.236.29:8791/leikwan-seamless-switch/r4/

## Round 5 — two admin-card fixes, then release fork.201 (task `leikwan-seamless-switch-376-r5`)
User feedback on the r4 gallery (12-04 ~04:45 TW):
1. Card header: drop the 主入口 pill right of the user name (the 主入口 row shows it); the 「管理员」 badge goes
   there instead (out of the 转发 row), not blue — orange tint (rules-page palette; teal = entries, purple =
   counts, amber = in progress). Non-admin grants: avatar + name only. Same header on the phone card (keeps −).
2. 主入口 row (desktop): the IP on the same line as the entry pill, slightly larger (13 px like the row text),
   never wrapped; a long entry name is cut with an ellipsis (title = full name), never the IP. While switching
   (「A ➜ B」) the IP may drop below — only in that transitional state.
Everything else from r4 stays; r4 open choices keep their defaults. Release = plan 380 (fork.201 = fork.200 +
376 r1–r5 + 378).

### Round 5 checklist
- [x] Header: 「管理员」 badge (orange) in the header, no entry pill (desktop + H5); 转发 row without the badge
      (+ red ⚠ after the name when the admin must act — the collapsed H5 row lost its red 「离线」 chip)
- [x] 主入口 row: entry pill + IP on one line (nowrap, IP 13 px mono, name truncates); switching may wrap
- [x] Right column / label width so an IPv4 + a 5-char name fit at 1280 / 1440 / 1920; 760-px tree rule holds
      (side column 288 → 320 px admin + user, `LK_SIDE_GRID`; compact label column 40 px; worst IPv4 15 chars +
      5-char name = one line, 9 px spare; tree 578 / 738 / 1218 px → buttons stacked at 1280 and now 1440)
- [x] Gates: tsc 0, eslint 0 on changed files, npm build ok
- [x] Lab + gallery r5 (r4 vs r5, admin desktop + phone grant cards, every state, light + dark, 1280 / 1440);
      checks: IP on one line with the pill, no IP in user HTML, no horizontal scroll at 390 px, Δy 0 — 599/599,
      112 PNGs http://104.145.236.29:8791/leikwan-seamless-switch/r5/
- [x] Push (603d913f), CI 47203418843 green; released in fork.201 (plan 380, tag → fc5fcdda, prod 12-04 05:44 TW)

Round 5 results:
- `grant-card.tsx`: header = avatar + name (+ red ⚠ when the admin must act: 主入口 offline / entry name needs the
  admin / clients dialing a closed entry; hover = the reason) + orange 「管理员」 (`LK.admin`, new `orange` tone) on the
  signed-in admin's own grant; no 主入口 chip in the header (desktop + H5, H5 keeps −); 转发 row without the badge.
  `MainEntryLine`: 「[entry] IP」 nowrap, IP 13 px mono, the chip shrinks with 「…」 (hover = full name + IP); while
  switching (「A ➜ B」) the line may wrap. `MainEntryPill` hover text leads with the entry name.
- `layout-parts.tsx`: `LkField compact` (40-px label column, gap 8) for the 授权 / 入口 / 流量 cards; `LK_SIDE_GRID`
  (side column 288 → 320 px) for the admin and the user page. Worst case (15-char IPv4 + 5-char name) fits with 9 px
  spare at 1280 / 1440 / 1920. Side effect: at 1440 the tree is 738 px (< 760) → each rule's buttons on their own line
  (r4: only at 1280); 1920 unchanged.
- Lab (prod-DB copy, isolated; r4 :19393 vs r5 :19392): 599/599 on the feature and on the merged fork.201 build;
  112 PNGs + prod section http://104.145.236.29:8791/leikwan-seamless-switch/r5/

## Release notes for fork.201 (next round)
- r3: AutoMigrate adds `leikwan_grant.allowed_entries` (text, default ''); fork.200 ignores it. The grant's
  `flow_gb` / `exp_time` are enforced again (block reasons) — prod's only grant has 0 / 0, so nothing changes; a
  rollback to fork.200 just ignores them again.
- Panel: AutoMigrate adds `leikwan_grant.entry_drains` (text, default ''); fork.200 ignores it → rollback
  needs no DB step (a draining entry then gets the old hard block at the next push).
- Agents: OTA the 利群入口 hosts (百度云广州 58, 阿里广州 60 online; 火山广州 52 / 火山上海 61 offline on
  fork.143 — old-agent fallback until they are upgraded). The agent rewrites `inet flvx_leikwan` once
  (layout 2, counters kept). Check the agent restart does not restart ultra-forward units.
