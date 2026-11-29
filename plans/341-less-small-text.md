# 341 — 隧道 / 转发：少一点小字 + 一张「转发怎么走」的小图（预览构建，只截图不发布）

Branch `feature/3.0.27-341-less-small-text` (worktree /root/projects/flvxx/flvxx-341) from
`maintenance/3.0.27-fork.185-my-nodes-v2` @ 20591a00 (= prod fork.185). Frontend only. **Build + screenshots only — no tag,
no release, no prod writes.** Run dir `/root/flvx-workers/runs/less-small-text/`. Claude xhigh.

## Why (user, 2026-11-29 evening TW)
A friend (former 妙妙屋 user) looked at the panel: (1) did not get what 隧道 and 转发 are and how they fit (妙妙屋 hides
the chain; in FLVX the admin builds + grants a 隧道 and the user creates a 转发 on it that points to a 落地); (2) found
the panel full of small grey explanation texts (「小字」), tiring to read. User: 「你试着做一个修改，看看那个 UI 是什么样子的」.

## Scope
隧道 list page (admin only — `/tunnel` is `adminOnly`), 新建/编辑隧道 dialog (admin), 授权 dialog = 用户页
「管理用户 X 的隧道权限」 + 「编辑隧道权限」 (the only user_tunnel grant UI; there is no grant dialog on the 隧道 page),
转发 list page, 新建/编辑/复制转发 dialog incl. the 目标 picker (`pages/landing/rule-target.tsx`, `external-target.tsx`,
`chain-target.tsx`). Admin + user, desktop + H5. Other pages untouched.

## Rules kept
No behaviour / field / validation / API / field-order / colour / layout change beyond removing or moving text and adding
the strip. ⚠ markers (admin-attention) unchanged. Admin-only hints stay admin-only. UI from `shadcn-bridge/heroui/*`;
new ⓘ uses the same bridge-dropdown idea as `ServerInfoButton` (我的节点 ⓘ) — there is no Popover / Tooltip primitive.

## Inventory (fork.185, file:line on 20591a00)
Class: **a** = keep (needed to fill right / warns about a consequence), shortened to ≤ 1 short line · **b** = move into ⓘ
next to the label · **c** = delete (repeats the label / placeholder / obvious). Statuses, data values, error texts,
placeholders, ⚠ markers and texts already inside a popover are not counted.

### 转发 dialog (`pages/forward.tsx`) — user + admin unless noted
| # | file:line | text (fork.185) | shows when | class | after |
|---|---|---|---|---|---|
| F1 | forward.tsx:6704 | 修改现有转发 / 添加新的转发 (header subtitle) | always | c | — |
| F2 | forward.tsx:6726 | 指定入口端口，留空自动分配 (允许范围: a-b) | tunnel has a port range | a | 可用 a–b |
| F3 | forward.tsx:6727 | 指定入口端口，留空则从节点可用端口中自动分配 | no range | c | — (placeholder 留空则自动分配可用端口) |
| F4 | forward.tsx:6788 | 更改隧道将释放原端口并在新隧道分配端口 | edit | a | 换隧道会重新分配入口端口 |
| F5 | forward.tsx:6789 | 根据地区、倍率和备注选择隧道 | create | c | — |
| F6 | forward.tsx:6796 | 只在入口 X 上开放 (green) | entry-bound tunnel | a | unchanged (state, 1 line) |
| F7 | forward.tsx:6797 | 当前在全部入口开放，选择分组里的隧道可改为只开该入口 | multi-entry, not bound | b | ⓘ 选择隧道 |
| F8 | forward.tsx:6826 | 出口节点未设置地区，可在服务器页设置 (inside the list) | admin, region "" | a | unchanged (admin action) |
| F9 | forward.tsx:6856 | NFtables 模式仅管理员自己的转发可用；普通用户的转发只能用 Gost 模式（协议过滤只在 Gost 模式生效） | admin, user's rule | b | ⓘ 转发模式 |
| F10 | forward.tsx:6858 | 内核转发，不能在 IPv4 和 IPv6 之间转换；入口和目标类型不一致时会自动改用 gost；协议过滤不生效 | admin, nftables | a | 协议过滤不生效，不跨 IPv4 / IPv6 (+ ⓘ) |
| F11 | forward.tsx:6859 | WG 隧道用于承载出入口和内网转发 | admin, gost | b | ⓘ 转发模式 |
| F12 | forward.tsx:7001 | 格式: IP:端口 或 域名:端口，支持多个地址（每行一个） | 手动填写 | b | ⓘ 落地地址 (placeholder keeps the examples) |
| F13 | forward.tsx:7039 | LINE_ACK_HELP (2 lines) | admin, 线路机 + 手填 | a | 确认手填目标是 VLESS Reality Vision；改目标或隧道会自动取消 (+ ⓘ) |
| F14 | forward.tsx:7045 | 多个落地地址的负载均衡策略 | ≥ 2 addresses | c | — |
| F15 | forward.tsx:8693 | gost 与 nftables 均适用；留空表示不限制 | admin 高级 | b | ⓘ 连接数限制 |
| F16 | forward.tsx:8736 | gost 与 nftables 均适用；nftables 约每秒更新；留空表示不限制 | admin 高级 | b | ⓘ 接入IP数限制 |
| F17 | forward.tsx:8779 | 按双向计算：(上传+下载)×倍率×2；留空表示不限制，单位：GB | admin 高级 | a | 单位 GB (formula → ⓘ) |
| F18 | forward.tsx:7130 | 多入口隧道不支持自定义监听IP，使用各节点默认IP | admin 高级, multi-entry | c | — (disabled + placeholder says it) |
| F19 | forward.tsx:7131 | 从入口节点IP中选择，留空使用默认 | admin 高级 | c | — (option 默认入口IP) |
| F20 | forward.tsx:8802 | 留空表示永不过期 | admin 高级, date set | b | ⓘ 有效期 |
| F21 | forward.tsx:7234 | 可以关闭弹窗，系统会在后台继续，完成后转发会出现在列表中。 | chain saving | a | 可以关闭弹窗，后台会继续完成 |

### 目标 picker (`pages/landing/rule-target.tsx`, `external-target.tsx`, `chain-target.tsx`)
| # | file:line | text (fork.185) | shows when | class | after |
|---|---|---|---|---|---|
| T1 | rule-target.tsx:168 | 线路机隧道只能转发到 VLESS Reality Vision 或 AnyTLS 落地，或经隧道出口连接你自己的节点 | 线路机 | b | ⓘ 落地（目标） |
| T2 | rule-target.tsx:204 | 「我的外部节点」暂不可用：… | 线路机, unavailable | a | unchanged |
| T3 | rule-target.tsx:223 | 只能选择转发所属用户自己的节点 | 我的面板节点 | b | ⓘ 我的面板节点 |
| T4 | rule-target.tsx:270 | 此隧道屏蔽了 X 协议特征 | blocked features | a | unchanged (explains the grey rows) |
| T5 | rule-target.tsx:277 | 暂无可用的落地节点，可先新建一个。 | no usable node | a | unchanged |
| T6 | rule-target.tsx:290 | 删除转发不会删除落地节点；一个节点可同时直连和被多条转发使用。本人落地不重复计入用户总流量，按隧道与落地较贵的费率计费。此转发只使用一个落地目标。 (2 lines) | 我的面板节点 | a | 按隧道和落地中较贵的倍率计费 (rest → ⓘ 我的面板节点) |
| T7 | rule-target.tsx:320 | 当前节点：X（不选就保持当前节点，转发链接不变） | 线路机 edit | a | 当前节点：X（不选则不变） |
| T8 | rule-target.tsx:336 | 保存后会在隧道出口为你准备专属节点（首次可能需要几十秒），完成后在转发行点「复制链接」导入客户端。按普通转发计费。 | 线路机 | a | 保存后（首次约几十秒）在转发行点「复制链接」导入 (rest → ⓘ) |
| E1 | external-target.tsx:134 | 经隧道出口连接你的节点；只显示这条转发所属用户的外部节点 | 线路机 外部节点 | b | ⓘ 我的外部节点 |
| E2 | external-target.tsx:135 | 只显示这条转发所属用户的外部节点 | 外部节点 | b | ⓘ 我的外部节点 |
| E3 | external-target.tsx:171 | 此隧道屏蔽了 …，灰色的节点不能用 | blocked filters | a | unchanged |
| E4 | external-target.tsx:185 | 跟随外部节点，不能改 | node picked | c | — |
| E5 | external-target.tsx:200 | 外部节点已满 N 个，先在订阅页「外部节点」里删掉不用的 | list full | a | unchanged |
| E6 | external-target.tsx:206 | 这是端口转发：流量原样转到你的节点，设置路由管不到。复制链接 / 订阅里的地址会自动换成入口地址。 (2 lines) | 外部节点 | a | 端口转发：流量原样转到你的节点，路由设置管不到 (rest → ⓘ) |
| C1 | chain-target.tsx:86 | Surge 等不支持 VLESS 的客户端请选 AnyTLS | 线路机 | b | ⓘ 连接协议 |
| C2 | chain-target.tsx:90 | AnyTLS 暂不可用：… | AnyTLS off | a | unchanged |
| C3 | chain-target.tsx:95 | 更换协议后你的转发链接会变化，保存后请重新「复制链接」导入客户端 (amber) | protocol changed | a | 换协议后链接会变，保存后请重新「复制链接」 |
| C4 | chain-target.tsx:169 | 如需更换节点，粘贴新的链接；留空保持当前节点，你的转发链接不变 | paste box, edit | a | 留空 = 保持当前节点，链接不变 |
| C5 | chain-target.tsx:170 | 支持 ss://（含 SS2022）、vless://… | paste box, new | b | ⓘ 我的节点链接 |
| C6 | chain-target.tsx:200 | UDP 协议的节点无法预先检测连通性，保存后请用客户端实际测试 | UDP link | a | UDP 节点无法预先检测，保存后请实测 |
| C7 | chain-target.tsx:206 | = T8 | paste box | a | = T8 |

### 新建/编辑隧道 dialog (`pages/tunnel.tsx`, admin only)
| # | file:line | text (fork.185) | shows when | class | after |
|---|---|---|---|---|---|
| D1 | tunnel.tsx:4486 | 修改节点配置会中断现有连接，隧道类型不可修改 (header) | edit | a | 改节点会中断现有连接 |
| D2 | tunnel.tsx:4519 | 利群管道 Alert, 3 sentences | 利群管道 edit | a | 保存会同步平台目标并重建连接 (rest → ⓘ in the title) |
| D3 | tunnel.tsx:4586 | 编辑时无法修改隧道类型 | edit | c | — (select disabled) |
| D4 | tunnel.tsx:4609 | 单向：(上传+下载)×倍率；双向：(上传+下载)×倍率×2 | always | b | ⓘ 流量计算 |
| D5 | tunnel.tsx:4653 | 用户选隧道时按这个地区分组；不影响实际线路 | always | b | ⓘ 显示地区 |
| D6 | tunnel.tsx:4701 | 预热池 paragraph (2 lines) | always | b | ⓘ 预热池 |
| D7 | tunnel.tsx:4722 | 已检测到运行利群客户端的节点优先显示。也可手动选择尚未上报的节点。 | 利群管道 | b | ⓘ 入口配置 |
| D8 | entry-ip-picker.tsx:41 | 选择入口 IP（勾选后写入上面的入口地址） | entry has extra IPs | c | 选择入口 IP (parenthetical → ⓘ) |
| D8b | entry-ip-picker.tsx:71 | 只决定用户看到和复制的入口地址；转发仍在节点所有地址上监听（单独设置了监听IP的除外），都不勾选时使用默认入口地址 | entry IP picker | b | ⓘ 选择入口 IP (found by the gallery metric) |
| D9 | tunnel.tsx:5144, 5491 | 不懂的就默认，不要选！ (×2: 转发链 hop + 出口) | always | b | ⓘ 传输层协议 |
| D10 | tunnel.tsx:5205, 5634 | 最优：每分钟按入口到出口延迟自动选最快的，断线自动切备用 (×2) | strategy 最优 | b | ⓘ 负载策略 |
| D11 | tunnel.tsx:5211, 5675 | 指定…被上一级连接的端口，多节点可用逗号分隔，按选择节点顺序匹配，留空按节点端口范围自动分配 (×2) | always | b | ⓘ 连接端口 |
| D12 | tunnel.tsx:5335 | 还没有转发链 点击按钮开始添加 | no hop | c | — (button 添加一跳 right above) |
| D13 | tunnel.tsx:5651 | 开启后，转发会把出口到落地的延迟也算进最优选路 | exit 最优 | b | ⓘ 转发最优 |
| D13' | tunnel.tsx:5655 | （出口至少 2 个节点时生效） | < 2 exits | a | 出口至少 2 个节点时生效 |
| D14 | tunnel.tsx:1422 | 上一跳未标记 IPv4 出站，请确认其可通过 IPv4 出网 | unmarked family | a | unchanged (1 line warning) |
| D15 | tunnel.tsx:1423 | 上一跳连接此节点使用的地址 | always | b | ⓘ 连接 IP 类型 |
| D16 | tunnel.tsx:1470 | 填写 IPv4 或 IPv6 地址，将覆盖连接 IP 类型；端口保持不变 | single node | b | ⓘ 自定义连接 IP |
| D17 | tunnel.tsx:5776 | 仅放行第 1 行未勾选的协议，其余全部拦截 | always | b | ⓘ 协议过滤 |
| D18 | tunnel.tsx:5780 | 仅对 GOST 模式生效；屏蔽 TLS 同时屏蔽 UDP 上的 QUIC（hy2 / TUIC / HTTP3 等）；SS 等 UDP 不受影响。nftables 模式转发不会过滤，普通用户转发只能用 Gost 模式。 (amber, 3 lines) | always | a | 仅 Gost 模式生效；屏蔽 TLS 也会挡 QUIC（hy2 / TUIC / HTTP3） (rest → ⓘ) |
| D19 | tunnel.tsx:5816 | 屏蔽协议会在入口节点生效，用于拦截对应协议的流量。 (red Alert) | always | b | ⓘ 协议过滤 |
| — | tunnel.tsx:5788 | ⚠ 开启后此隧道上 N 条转发将无法连接… | affected rules | ⚠ | unchanged (not small text) |

### 列表页 + 授权 dialog
| # | file:line | text | shows when | class | after |
|---|---|---|---|---|---|
| L1 | tunnel.tsx:3698 | 出口节点未设置地区，可在服务器页设置 (region header) | admin, region "" | a | unchanged |
| L2 | forward.tsx:6030, 6208 | same, inside the tunnel filter list | admin, region "" | a | unchanged |
| L3 | tunnel.tsx:4234 | 此模式不支持拖拽排序 | admin, 按入口/地区 view | a | unchanged (1 short line, mode notice) |
| — | tunnel.tsx:2918 | region-override popover text | tap only | — | already behind a tap |
| — | user.tsx:3361–3908 | 隧道权限 / 编辑隧道权限 dialogs | — | — | no helper small text (table + 状态 select only; 「请选择隧道（勾选后配置）」 is the picker's placeholder) |

**Counts:** 66 rows (69 places — D9 / D10 / D11 are in the dialog twice) → **a 30 kept (18 shortened to one short line,
12 unchanged) · b 26 into ⓘ (full original text) · c 10 deleted**.

**Measured** in the gallery screens (grey helper text inside the dialogs, automatic, labels / placeholders excluded):
138 places / 3738 characters on fork.185 → 19 places / 299 characters (−86 % places, −92 % characters). Per screen e.g.
编辑转发 719: 6 / 205 → 2 / 26; 新建隧道: 10 / 287 → 1 / 13; 编辑隧道 74: 15 / 396 → 1 / 10; 新建转发 (手动填写): 4 / 72 → 0.

## Design
- `src/components/help-tip.tsx`: `HelpTip` (ⓘ button + bubble) and `TipLabel` (label text + ⓘ). Radix dropdown primitive
  (same family as the bridge `Dropdown` used by 我的节点 ⓘ), non-modal, controlled: mouse hover opens (no focus steal),
  click pins / unpins, touch tap toggles (no open on scroll), Enter / Space toggles, Esc / outside tap closes. Bubble
  max width `min(18rem, 100vw − 2rem)`, text-xs, foreground colours (AA). Fields with a ⓘ label get an explicit
  `aria-label` so their accessible name stays the plain label.
- `src/components/flow-strip.tsx`: `FlowStrip` — `你的设备 → 入口 隧道入口机 → 隧道 中转 / 出口 → 落地 你的节点` pills
  with small icons (user sentence 「隧道 = 管理员给你的线路；转发 = 你在线路上接自己的落地。」; admin on 转发:
  「隧道 = 你建好、授权给用户的线路；转发 = 在线路上接一个落地。」; 隧道 page: 用户设备 → 入口 → 中转 可选 → 出口 →
  落地 用户的节点 + 「隧道 = 你建的线路，授权给用户；用户在上面建转发、接自己的落地。」), blue = 隧道
  part (from the admin), green = 落地 (yours), one sentence; `收起` / `这是什么？` toggle. Open on the first visit,
  collapsed afterwards; the user's own toggle is remembered (localStorage `flvx.flow-strip.v1.<page>.<uid>`, try/catch).
  Admin wording on the 隧道 page (入口 / 中转 / 出口, 授权给用户). Wraps to ≤ 2 lines at 360 px, no h-scroll.
- 目标 section: label 「目标类型」 → 「落地（目标）」 with ⓘ (what a 落地 is + the 线路机 rule).

## Tasks
- [x] Worktree + branch from 20591a00; node_modules hard-linked (gitignored)
- [x] Inventory (above)
- [x] `HelpTip` / `TipLabel` component
- [x] `FlowStrip` component + 转发 page + 隧道 page
- [x] 转发 dialog + 目标 picker texts (F, T, E, C)
- [x] 隧道 dialog texts (D)
- [x] Gates: tsc + build + eslint on changed files (tsc 0; build ok; eslint: new files 0/0, touched files 0 new errors, non-prettier warnings = base (forward 73, tunnel 14, rule-target 10, external 5); the only added warnings are prettier indentation inside blocks that were already mis-indented)
- [x] Lab (prod DB copy, netns) + before (read-only prod) / after shots, phone first, light + dark, 360 px dialog
- [x] Gallery /less-small-text/ with captions 「删了 N 条 / 收进 ⓘ N 条 / 保留 N 条」
- [x] Commit, push, CI green (011ce514 → CI 46255490155 ✓; 8ba0b5af → CI 46258197436 ✓: agent, backend, PG contract, frontend)
- [x] Clean up lab (DB copy, recorded prod responses, lab secret, lab binary, dist, worktree node_modules deleted; scripts + checks kept in the run dir), summary `/root/flvx-workers/runs/less-small-text/summary.md`

## Results
- Gallery http://104.145.236.29:8791/less-small-text/ (69 PNGs, phone 390 first, desktop 1440, dark, 360). Lab = branch
  paneld + dist on a sqlite-backup copy of the prod DB inside `unshare -n -m` (lab log: Cloudflare / DNS unreachable =
  isolated); 「before」 = read-only prod browsing (only list / get calls, recorded), 「after」 = lab with those recorded
  responses replayed (180 replayed, 19 to the lab paneld) so both sides show the same live data.
- Automatic checks 37/37: strip collapses on the 2nd visit and reopens; no h-scroll at 390 / 1440 / 360; flow ≤ 2 lines
  at 360; ⓘ opens by tap (phone) and hover (desktop); WCAG contrast ≥ 4.5 for every kept grey hint (lowest 4.83 light),
  strip sentence / pills / 收起, ⓘ bubble text; ⓘ icon ≥ 3; no page errors.
- Review fixes during the gallery pass: `TipLabel` inline (the ⓘ follows the last word of a wrapped label); strip
  sub-labels without full-width brackets + arrow after each pill (360 px: 3 → 2 lines); shorter 隧道-page sentence;
  出口 icon `LogOut`; the 入口 IP note (D8b) that the first inventory missed.
- Overlap with plan 339: none in the same lines. 339 touches `forward.tsx` only at the 「复制一条」→「复制」 labels
  (~1449 / 1806 / 5721 on 20591a00); this plan touches the page top (+3 lines) and the dialog (6700+). No change in
  `globals.css`, `pill.tsx`, `landing.tsx`, `tree-group.tsx`.

## Not done here (next rounds, worst first by helper-text volume, static count)
落地服务器设置 `landing/server-settings.tsx` (~19 places / 730 chars) · 节点页 `node.tsx` (~20 / 610) · 屏蔽本机厂商官网
`landing/vendor-block.tsx` · 出口规则 / 全局出口 / 出站编辑 (`egress-rule-editor`, `egress-global`, `egress-outbound-editor`) ·
订阅路由 `sub-link/routing.tsx` · 用户页 `user.tsx` · 节点 DDNS `node/ddns-section.tsx` · 落地用户设置 `landing/user-settings.tsx` ·
利群汇聚 panels (`host-manage`, `grant-dialog`, `rule-actions`) · 域名池 `landing/reality-domains.tsx`. `HelpTip` / `TipLabel`
are reusable there as-is.

## Release
User OK 11-29 ~19:50 TW (「可以，没问题。这个你安排一下发布就可以了」). **Released in 3.0.27-fork.186** together with plan 340
(not with 339 — 339 my-nodes-v3 goes out later as fork.187 on top of the fork.186 branch). Release doc: plan 342. Panel only, no
DB column, no agent OTA; panel swap 11-29 20:37:13–20:37:20 TW. Prod read-only check: flow strip on 转发 (wings) and 隧道
(admin), ⓘ open on 转发编辑 (wings) and 编辑隧道 74 (admin), no horizontal scroll at 1440 / 390 / 360.
