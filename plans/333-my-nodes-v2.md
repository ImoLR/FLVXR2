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
- [ ] 6. go test ./... (SQLite) + PG for landingegress/handler; npm run build + lint/tsc on changed files.
- [x] 7. Label check against a read-only copy of the prod DB (old vs new paneld, isolated netns).
- [ ] 8. Lab + screenshots a–f (+ fork.180 before of a and c), gallery /root/mmwx-preview/my-nodes-v2/.
- [ ] 9. Push, CI green, ledger row 333 待用户看图, summary.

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
- CSS `flvx-mytree-section*`, `flvx-mytree-avatar`, `flvx-landing-tree-rows`, `flvx-landing-tree-divider`,
  `flvx-mytree-server-empty`.
