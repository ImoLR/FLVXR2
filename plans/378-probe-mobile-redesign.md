# 378 — 公开探针：手机版列表 + 价格/皇冠 + 组内排序 + 默认分组 + 桌面同风格

Task `probe-mobile-378` (Claude xhigh). Spec = approved mockups 「定稿（第五版）」
(gallery :8791/probe-mobile/, v5-*.png; admin sort = 08-admin-sort*.png).
Branch `feature/3.0.27-378-probe-mobile` from fork.200 (c4d567e8), worktree
`/root/projects/flvxx/flvxx-378`. Release doc = plan 379 (fork.202, after 376's fork.201).

## Decisions

- **Node fields (additive):** `node.price_cents` (bigint, default 0), `node.price_currency`
  (varchar(8), `CNY`/`USD`, default ''), `node.crown` (bool, default false). Edited in the
  节点 edit dialog under 续费周期 / 续费基准时间 (new row, nothing restyled). Absent keys keep
  the stored value (same rule as 节点提示). Stripped from node/list for non-admin roles.
- **救命版-only machines** (6 shown on prod, no node row): price / currency / 皇冠 are edited
  on their row in 设置 → 公开探针页 (next to the region override) and stored in
  `probe_nodes` JSON (`old_prices {id: {c, cur}}`, `old_crowns [ids]`, additive).
- **Public snapshot (whitelist):** `price` (cents, omitted when 0), `cur` (「¥」/「$」, only
  with a price), `crown` (only when true). `cycle` is now also published when a price is
  set (it is part of 「¥800/年」), not only with `days`. Nothing else new per node.
- **Per-group machine order (probe only):** stored in `probe_groups` JSON as
  `order: [signed ids]` (FLVX id > 0, 救命版 < 0), only ids that are members; members missing
  from `order` follow in today's order. Snapshot: `groups[i].o = [node positions]` only when
  the group has an order (full shown member list). 节点 page group tabs unchanged; its save
  keeps the stored order (like `old`).
- **默认打开分组:** config `probe_default_group` = group id ('' = 全部). Admin save sends the
  group *name* (new groups have no id yet); panel resolves it after normalising. Snapshot
  `group_default` = index into `groups` (omitted when none / deleted / empty → 全部).
  First-time visitor → 分组 mode + that group; a picked chip is remembered in localStorage
  `flvx-probe-group` (same pattern as `flvx-probe-group-mode`).
- **Phone (< 640 px):** new list (header icons 搜索 / 排序 / 主题, summary 在线 | 总网速, one
  scrolling chip row, 「<group> · N 台」 + 分组|地区, one-card list, name one line, price +
  days pills, crown + gold row tint, offline 55 %). No 卡片/表格 toggle, no legend.
- **Desktop (≥ 640 px) 表格 → grid rows** (服务器 | 价格 | 剩余 | CPU | 内存 | 硬盘 | 负载 |
  网速 | 流量 | TCP | ›). 卡片 view unchanged except crown + price/days pills instead of the
  old 剩余天数 pill. Detail sheet unchanged.
- Days pill colours (probe only): green > 7, yellow 4–7, red ≤ 3 or expired; text 「N 天」 /
  「过期 N 天」. Price pill colours: 年付 violet, 月付 sky, 季付 teal, 半年付 indigo, no cycle
  neutral; no price → cycle word only.

## Tasks

- [x] Backend model + repo: node price/currency/crown columns, ListProbeNodes, node list
      fields (+ strip for non-admins), setter
- [x] Backend node create/update: accept + validate `priceCents` / `priceCurrency` / `crown`
- [x] Backend probe: NodeInput/Node fields, cycle with price, group order (`order` storage,
      `o` in snapshot), default group (`probe_default_group`, `group_default`), admin GET/SAVE,
      generic config validation, node-page save keeps order
- [x] Backend tests: probe unit tests + contract tests (snapshot whitelist, order, default
      group, node update price/crown, node-page save keeps order)
- [x] Frontend api types + mergeSnapshot SCALARS (days, cycle, price, cur, crown) + group sig
- [x] Frontend phone list (probe-app + new phone components)
- [x] Frontend desktop grid rows + card pills/crown
- [x] Frontend admin: 节点 dialog price/currency/crown; 探针分组 「机器排序」 (drag + ↑↓) +
      「默认打开分组」
- [ ] Gates: go vet, go test ./... (SQLite, compare vs base), contract tests, tsc, eslint
      (changed files), npm build
- [ ] Lab on prod-DB copy + screenshots vs v5 mockups → gallery /probe-mobile-build/
- [ ] Snapshot size / re-render check
- [ ] Commit + push, CI green
