# 333 — 我的节点 round 3: 地区层、精简服务器行、真实出站标签

User 2026-11-28 ~23:00 TW, after using fork.180 (plan 327) as admin and as user wings:
server rows say 「出站：按规则分流」 (meaningless, expected 「强制 IPv4」), many servers need a
地区 layer, admin 全部用户 should be 用户 → 服务器 → 节点, the server block is too wordy.

Branch `feature/3.0.27-333-my-nodes-v2` from `maintenance/3.0.27-fork.181-endin-plain` @ 39413169
(= fork.180 code + plan 329). Build + screenshots only — no release, no prod change.

## Checklist

- [x] 1. Backend 出站 label: a rule whose action = the effective default of that server/node does not
      count as routing; 「按规则分流」 is never a label (default outbound name instead); admin keeps the
      "rules route elsewhere" fact as a separate boolean. Unit tests (google-allow = default → 强制 IPv4,
      real split → default name + routed, chained → 链式代理).
- [x] 2. Tree: 地区 → 服务器 → 节点 → 转发 for users / admin 只看我的 (region layer only when ≥ 4 servers
      AND ≥ 2 regions, one constant); servers with nodes first, then 「以下服务器还没有节点」 + one-line
      empty rows.
- [x] 3. Admin 全部用户: 用户 → 服务器 → 节点 → 转发 (admin first, then by name); each user's 外部节点 =
      last sub-group under that user; search opens matches.
- [x] 4. Visual redesign: region = section header; server = one-line card row with only informative chips;
      removed facts reachable for admin (ⓘ popover); page header without the long sub-text; node card
      one header line + one chip line + slim usage bar; 出站 chip only when it differs.
- [x] 5. Focus jump `?focus=forward:<id>` (and node / server / external) opens region/user → server → node.
- [x] 6. go test ./... (SQLite) + PG for landingegress/handler; npm run build + lint/tsc on changed files.
- [x] 7. Label check against a read-only copy of the prod DB (old vs new paneld, isolated netns).
- [x] 8. Lab + screenshots a–f (+ fork.180 before of a and c), gallery /root/mmwx-preview/my-nodes-v2/
      (round 2: real data — see "Addenda" below; the first fake-data gallery was replaced).
- [x] 9. Push, CI green (46172737760), ledger row 333 待用户看图, summary.

## Addenda (user 11-28 23:30 – 11-29 00:05 TW)

- [x] A1. Phone expanded node card: 「协议」 = protocol pill (like the header), 「出站」 = real outbound pill
      (强制 IPv4 via the backend fix; 链式代理 node keeps the orange chip). Desktop card: protocol is already
      a pill, 出站 chip only when it differs from the server's. Admin 节点详情 dialog: every row is plain
      text (no pills next to them) — left as is.
- [x] A2. 改名 for the owner (and admin): `POST /landing/node/rename` (name only; `landingOwnedNode`;
      non-empty, ≤ 100 bytes, unique per user trimmed + case-insensitive: 「你已有叫「X」的节点，换个名字」);
      create refuses a duplicate too; the forward form's automatic node (新建落地, named after the forward)
      gets 「 2」 「 3」 … instead of failing the forward. Rename purges the owner's subscription cache and
      syncs the server like the admin edit (shared servers carry the name in the 妙妙屋 desired state).
      Follows the name: direct link fragment (#name), subscription direct entry 「X（直连）」, links dialog
      title, 全部用户 / admin lists. Not changed: port, keys, inbound tag, forward names (forwards have their
      own names; forward links use forward name · entry node name), 专属域名. UI: ✎改名 pill next to the
      name on the desktop card, 「改名」 button in the phone expanded card; create dialog placeholder
      「起个你认得出的名字，如 台湾家宽-游戏」. Contract test `TestLandingNodeRenameContract`. Existing data
      untouched (prod: 0 duplicate names per user). 3 shared-landing contract fixtures created two nodes
      named 「shared-node」 for one user → numbered names.
- [x] A3. fork.179 look back: servers without nodes = the fork.179 card (status pill, one chip line, ≤ 4 facts
      — 还可创建 / 节点 (admin), 计费 only when not 双向 · 1×, 可用至 only when a real date — solid full-width
      「创建节点」 + 设置 / 共享详情 for admin) in a md:2 grid; servers with nodes = same header typography +
      status pill + labelled 「＋ 创建节点」 (phones too, never icon-only); 地区 and 全部用户 用户 headers = the
      fork.179 region group header (tinted, accent edge, sticky when open; an open server header inside sticks
      just below it). The 「以下服务器还没有节点」 divider only when servers with nodes are above it.
- [x] A4. Screenshots from real data: branch paneld + dist on a backup-API copy of the prod SQLite DB, inside
      `unshare -n -m` (loopback only — agents, DDNS/Cloudflare, TG, 妙妙屋 share sync unreachable; a bind-mounted
      hosts file gives the 6 landing host names their current IPs since the netns has no DNS). Test user
      test-v2 created through the lab's own APIs (user, 7 grants in 5 regions, 9 tunnel grants, 4 nodes,
      8 forwards, an external node, duplicate-name create + rename refused, a rename). Not producible offline
      (they probe live nodes): 链式代理 for test-v2, 线路机加速, 端口转发 to a Trojan external (every TLS-allowing
      tunnel is a 线路机 tunnel) — real accounts show them (ns-hajimi 链式代理 + 线路机, liuchen 端口转发).
      Online / live numbers / node states overlaid from a read-only prod snapshot (list calls); labels always
      from the branch backend. test-v2's new 专属域名 rows set to synced in the copy (Cloudflare unreachable).
      「Before」 = read-only prod shots (fork.181 = fork.180 UI, every write-like request aborted: 0) for imolr,
      wings, ns-hajimi; fork.179 「before」 = fork.179 dist on fork.181 paneld on the same copy. khalilgao has
      no FLVX account (his sub 33 belongs to imolr) → ns-hajimi as the third real account.

## What changed

Backend (no DB migration):
- `landingegress.EffectiveDefault`: `rules` = some enabled, non-block rule whose action differs from the
  effective default of that server/node (`routesElsewhere` + `sameAction`, "" = direct). Root cause on prod:
  global default `outbound:1` (直连-强制ipv4出站) + forced 「放行谷歌/苹果」 → `outbound:1` (exempts them from
  屏蔽大陆网站); the old `routesTraffic` counted it → 「按规则分流」 on all 14 servers / 40 nodes.
- `EffectiveLabel` = default outbound name (or 链式代理), never 「按规则分流」; `EffectiveOutbound` /
  `EffectiveRouted` keep the fact. `Label(profile)` = profile default name.
- Admin only: server view `egressRouted`, egress block `routed` (设置 dialog: 「（部分流量按规则走其他出站）」,
  ⓘ popover). Users never get the key (contract key lists updated).

Frontend:
- `pages/landing/my-tree-server.tsx`: `REGION_LAYER = {minServers: 4, minRegions: 2}`, region / user grouping,
  `ServerStatusMark`, `serverRowChips` (problems pinned, 可用至 ≤ 30 天, 出站 ≠ 直连, 单向 / 倍率 ≠ 1×,
  妙妙屋共享, 链式 · N), `ServerInfoButton` (ⓘ facts), `createBlockReason`.
- `pages/landing.tsx`: open state per level (top = 地区 / 用户 / flat servers + 我的外部节点, mid = servers +
  a user's 外部节点), search opens every match, focus paths (`pathOfNode` / `pathOfServer` / `pathOfExternal`),
  section header (地区 / 用户), one-line server row, empty server rows + divider, node card (one header line,
  one chip line, slim usage bar), page header = count line, phone toolbar fits 390 px.
- `admin-groups.tsx` LandingCardTree: `cols="rows"`, per-item className (divider / empty leaf).
- CSS `flvx-mytree-section`, `flvx-mytree-avatar`, `flvx-landing-tree-rows` (+ `-leaf-cards`),
  `flvx-landing-tree-divider`, nested sticky offset (addendum 3 replaced the round-1 section / empty-row styles).

## Results

- Go: `go vet ./...` ok; SQLite `go test ./...` all packages ok (after the fixture fix; the 3 shared-landing
  failures were the new unique-name rule meeting fixtures that named two nodes 「shared-node」); PG (local
  15471) landingegress / handler / repo / contract ok; new tests: landingegress label cases, handler
  `TestLandingLabelIgnoresRuleToDefault` (fails on the old code with 「按规则分流」), contract
  `TestLandingNodeRenameContract` (SQLite + PG).
- Frontend: tsc clean, eslint clean on changed files, `npm run build` ok.
- Prod-DB copy check (old vs new paneld, netns): servers 14/14 「按规则分流」 → 「强制 IPv4」 (routed false),
  nodes 40 「按规则分流」 → 「强制 IPv4」, 1 链式代理 unchanged.
- Real-data lab: 14 + 2 checks ok, 0 page errors; read-only prod before shots: 0 write requests, 0 page errors.
  Gallery http://104.145.236.29:8791/my-nodes-v2/ (55 shots, admin only). DB copies, prod snapshot and lab
  secrets deleted afterwards.
- CI 46172737760 (feature branch @ f45d4776): frontend, backend, PG contract, agent green.

## Release needs

Panel only (backend + frontend), no DB migration, no OTA. (Round 2: no new endpoint — the round-1 `POST /api/v1/landing/node/rename` was removed before any release.)
Waits for the user's OK on the screenshots. Data notes seen in the real-data shots: Boil Hinet 158 has no
显示地区 → its own 「未设置地区」 group (admin 只看我的); native Dmit T1 has no override (GeoIP says HK, so it
sits under 香港); the 4 old 妙妙屋共享 copies (Boil HKT 99u / Boil Hinet 马年 / PQS TW / Dmit T1) are 离线
and show as cards under 「以下服务器还没有节点」 / 「以下服务器没有用户节点」.

## Round 2 (user 11-29 ~04:30–05:00 TW) — keep the round-1 server UI; button, 出站 chip, empty card; no rename

User 04:30: wanted every server back as the fork.179 card. **CANCELLED at ~05:00** after seeing old vs new side by
side (/old-server-card/): 「服务器那个 UI 可以不用改，就是这样吧」 — round-1 server rows / cards stay. Instead:

- [x] ~~R1–R3. fork.179 server card for every server~~ — cancelled by the user (see above); nothing of it was built.
- [x] A. 「＋ 创建节点」 on a server that has nodes = the row's main action: solid green (green-700) with white text,
      labelled on phones too; same solid style on the empty card's full-width button. Blocked (已停用 / 共享暂不可用 /
      扫描禁用 / 已达上限) = muted grey 「🔒 不能创建 · <why>」, tap / hover = the full reason (toast), no dialog.
- [x] B. 出站 chip = one solid blue pill (blue-600, white text, 🌐 icon) everywhere it shows: server header (still
      only when not plain 直连), empty-server card (always), node card when it differs (「出站：X」), phone node
      detail. WARP / 直连 / 强制 IPv6 use the same pill. Not green (在线), orange (链式代理), pink (协议), purple (双向).
      Measured WCAG contrast light + dark.
- [x] C. Empty-server card: round-1 frame + full-width button, filled with a region-tinted header strip (flag + name +
      status + ⓘ), chip line (出站 always, 妙妙屋共享 / problems), 「可选协议」 = the create dialog's protocol list as
      pink pills (> 4 → 4 + 「+N 种」 menu), 2-column fact grid 计费 · 还可创建 (admin: 全部用户节点) · 可用至 (date /
      永久) · 地区. No traffic / connections (confirmed: neither the round-1 card nor this one shows them; they only
      appear on node cards).
- [x] D. No rename: ✎改名 (desktop + phone), rename dialog, `POST /landing/node/rename` route + handler,
      `RenameLandingNode`, `renameLandingNode` removed. Create keeps the per-user duplicate check + the forward form's
      「 2」 suffix (`TestLandingNodeNameContract`, SQLite + PG; also asserts node/rename no longer answers and
      node/update stays admin-only). Every node shows `node.name` as typed.
- [x] E. Gates: go vet + go test (handler / repo / contract, SQLite; PG landing contract); tsc, eslint on changed
      files, npm run build.
- [x] F. Real-data lab (copy of the prod DB, netns, test-v2) → gallery section 「第二轮」 at the top (headers, blocked
      button, empty cards user + admin, light + dark, phone, round-1 vs round-2 crops); rename shots removed; DB
      copy deleted.
- [x] G. Push, CI green, notes here + summary.

### Round 2 results

- Colours (measured in the lab, computed style → sRGB, light and dark identical): 「＋ 创建节点」 bg green-700
  `#008236`, white text, 4.95:1; 出站 pill bg blue-600 `#155dfc`, white text, 5.25:1 (WCAG AA ≥ 4.5). Blocked button
  = slate-200 / slate-600 (dark slate-700 / slate-300) 「🔒 不能创建 · 已达上限 | 已停用 | 扫描禁用 | 共享暂不可用」.
- Files: `pages/landing.tsx` (create button, empty card, node / phone 出站 pill, rename removed),
  `landing/my-tree-server.tsx` (`serverRowChips` facts mode always has 出站, `serverCardFacts` 4 cells,
  `ServerProtocolPills`, `createBlockShort`), `landing/pill.tsx` (`EgressPill`), `styles/globals.css`
  (`.flvx-mytree-empty-head`), `api/landing.ts` (rename helper removed); backend `handler/landing.go`,
  `repo/repository_landing.go`, contract `landing_node_name_contract_test.go`.
- Names: every node shows `node.name` as typed (tree card, phone row + expanded card, links dialog title
  「直连链接 · name」, delete dialog, admin 全部用户). Not a node: the pasted-线路机 virtual card under 我的外部节点
  stays 「转发名 #id」 (round 2 of plan 327).
- Gates: go vet ok; SQLite `go test` handler / repo / contract ok; PG (15471) `TestLanding*` contract incl.
  `TestLandingNodeNameContract/postgres` ok; tsc clean; eslint clean on changed files; `npm run build` ok
  (globals.css prettier warnings are pre-existing in the base file; the new block is formatted).
- Lab: prod SQLite copy (backup API, read-only source) + branch paneld in `unshare -n -m`, read-only prod list
  snapshot for online state; test-v2 (7 grants, 6 nodes — Tcscloud Seednet 3/3 for the blocked state — 8
  forwards, duplicate create refused). Checks 35/35 + round-1 crop run 1/1, 0 page errors. Gallery section
  「第二轮」 on top of http://104.145.236.29:8791/my-nodes-v2/ (48 new shots incl. round-1 vs round-2 crops at 2×);
  the 3 rename shots deleted; round-1 shots kept below with a note that ✎改名 is gone.
- CI 46227628954 (feature branch @ d2ef886f): frontend, backend, PG contract, agent green. Lab DB copy, prod
  snapshot and lab secret deleted. Release: panel only, no DB migration, no OTA; waits for the user's OK on the
  round-2 shots (no fork number claimed).

## Release — fork.185 (11-29 14:48 TW, task release-fork185-my-nodes-v2, plan 338)
- [x] User 11-29 ~13:35 TW after the 「第二轮」 gallery: 「可以，这个没问题，安排发布」.
- [x] Merged onto fork.184 (branch maintenance/3.0.27-fork.185-my-nodes-v2, merge 63660c17): no textual conflict;
      `NodeStatusText` now says 「因单目标洪水已禁用」 for a plan 330 flood block.
- [x] Released with plan 338 as tag 3.0.27-fork.185; prod panel swapped 14:48:35–14:48:43 TW; checks + prod UI read-only
      check (admin / wings / clot88, desktop + phone): no 改名 anywhere, `/landing/node/rename` → 404. Details in plan 338.
