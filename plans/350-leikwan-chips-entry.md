# Plan 350 — 利群汇聚: meaningful chip colours, drop 「修改」, 换主入口 dropdown shows more

User 2026-11-30 ~18:20 TW (looking at the App 1.0.11-panel flow screenshots):
1. 「小标签…总是用一些灰色…这个灰色毫无意义…一行前面三个是一个颜色，后面这一个是灰色」 — chip colours must mean something.
2. 「修改」 and 「换主入口」 open the same dialog → 「修改就不需要了」.
3. 换主入口 dropdown on the phone: the 手机本地 option fills the list — 「我不往上翻，我甚至都不知道下面还有其他选项」.
4. (ADDENDUM 1, user 11-30 ~18:40 TW, round 2) 入口机 → 手机本地 「＋」: the four first-run cards —
   「那四个小方块连接的时候…就每次都显示吧，然后试一下这个效果，每次都显示吧。」

**Build + screenshots only.** No tag, no release, no prod writes. Goes into the next batch release after the user OKs the
screenshots (「改完之后暂时跟其他的到时一起发布」). Frontend only; App 1.0.11-panel needs no new build (the page is the WebView).

Base: fork.190 (`origin/maintenance/3.0.27-fork.190-my-nodes-flat` @ 13d3599b). Branch `feature/3.0.27-350-leikwan-chips-entry`,
worktree `/root/projects/flvxx/flvxx-350`. Gallery: http://104.145.236.29:8791/leikwan-chips-entry/

## Checklist
- [x] Read memory + AGENTS.md; worktree from fork.190; plan doc
- [x] Inventory every chip on 利群汇聚 (all tabs, drawers, dialogs, App 手机本地 parts) → table below
- [x] Palette rule (`LK` in `pages/leikwan/panel/shared.tsx`) and apply it everywhere on the page
- [x] Remove 「修改」 (desktop + H5 grant rows) after checking it can change nothing 换主入口 can't
- [x] 换主入口 dropdown: compact two-line options, list opens inside the dialog (taller), 「下面还有 N 个入口 ↓」 fade
- [x] Gates: tsc 0, `npm run build` ok, eslint 0 errors (changed files: no new warnings vs base)
- [x] Lab on a COPY of the prod DB (netns, no agents / DDNS / TG / share) + read-only prod shots → gallery with legend
- [x] Commit, push, CI green
- [x] Ledger row 350 (待发布), summary, delete the DB copy

### Item 4 checklist (round 2)
- [x] `phone-cards.tsx`: no localStorage (old `flvx_phone_card_done_*` / `_seen_*` keys removed once, not read); all 4 cards on
      every mount; dismiss = this view only; battery / account ✓ state (green 已设置 / 已填) stays, tap still works
- [x] Ring: one card at a time, skips ✓ cards; header comment = the new rule
- [x] `phone-setup.tsx`: connect bar above the cards (连接 first), header comment
- [x] Gates: tsc 0, build ok, eslint 0 errors on changed files
- [x] Lab (prod DB copy, ports 19011–19013) → gallery section 「手机本地 关掉再打开 → 4 张卡片又出现」 (not connected + connected,
      390 px 125 % first then 100 %, light + dark main shot) + re-shoot 3a–3f; checks: 4 cards after reopen and after reload, 0 errors
- [x] Commit, push, CI green; ledger row 350 updated; summary; delete the DB copy
- [x] Released with plan 351 as **fork.191** 11-30 21:05 TW (plan 352: tag 3.0.27-fork.191 → 4529cfca, panel only, read-only prod UI check passed)

## Colour rule (coordinator decision, `LK` in shared.tsx)
Grey only says off / none / not running. Same kind of information = same colour on every tab, drawer and dialog; within a
row a chip of another colour is another kind of thing. Latency numbers keep the latency scale (<100 green, 100–180 amber,
>180 red — MsTag / `latencyTone`, like 到落地).

| key | colour | means | examples |
|---|---|---|---|
| `LK.ok` | green | 正常 / 开 / 有这个功能 | 就绪 在线 已连接 开 预热 10 预热池 功能齐全 |
| `LK.wait` | amber | 进行中 / 要留意 | 连接中 3/7 正在断开 测试中 测试 已满 有差异 旧入口保留中 必看 |
| `LK.bad` | red | 坏了 / 不能用 | 离线 连接失败 读取失败 名额读取失败 已到期 已暂停 |
| `LK.off` | slate | 没有 / 关 / 没在跑 | 未连接 关 不预热 无 预热池 · 快切触发 已停用 未检测到 |
| `LK.count` | purple | 数量和流量 | 7 条 转发 7 专线 5 名额 7/8 ↑↓ 备线 87 MB 利群计费 5.2 GB 套餐 9.6 GB / 1000 GB 单向 ×1 |
| `LK.place` | teal | 入口、专线、分组、订阅的名字 | 主入口 百度云广州 其他设备 百度云广州 CAN→HKG 利群专线 当前主入口 分组「利群入口」 |
| `LK.phone` | violet | 手机本地 only | 手机本地 只在这台手机 |
| `LK.client` | cyan | 利群客户端和版本 | 稳定版 测试版 手机 App App 1.0.11 核心 … agent … 选路 auto Android Linux 触发来源 |
| `LK.person` | blue (new tone) | 人和账号 | imolr（转发主人）管理员 账号 服务 39；授权行头像圆圈 |
| `LK.proto` | pink | 协议 / 落地类型 | tcp+udp SS2022 手动 |

`blue` is a new `LandingTone` (pill.tsx + the rule-layers dot map); no other page uses it, so they look the same.
Not changed (shared with other pages): `EntryLabelPills` (电信 cyan / 联通 violet / 移动 teal / IPv6 slate — carrier name tags,
also on 订阅 / 落地 / 节点 pages; they only show under the 换主入口 select for a picked entry with a DDNS label).

## Chip changes (code inventory, 60 kinds)
| # | 哪里 | 文字 | 之前 | 之后 | 为什么 |
|---|---|---|---|---|---|
| 1 | 页头 / 分配隧道组 / 添加转发 | 名额读取失败 | 橙 | 红 | 读取失败 = 坏了（同套餐流量「读取失败」） |
| 2 | 设置 / 编辑专线 · 日志快切触发 | 前端信号 / 状态文件 / 其他来源 | 青绿 / 橙 / 紫（三种） | 青 | 都是利群客户端的信号来源，同一种信息一种颜色 |
| 3 | 设置 / 编辑专线 · 日志快切触发 | 恢复：… | 橙 | 绿 | 恢复正常的条件，不是警告 |
| 4 | 换主入口选项 / 选中入口那一行 / 入口机详情 支持功能 | 稳定版 | 灰 | 青 | 利群客户端版本（同 App / 核心 版本色） |
| 5 | 换主入口选项 / 选中入口那一行 / 入口机详情 支持功能 | 测试版 | 橙 | 青 | 同上；测试版不是警告，字已经说明是哪一版 |
| 6 | 手机本地 状态（入口机行 / 选项 / 详情） | 正在断开 | 灰 | 橙 | 进行中（同 连接中） |
| 7 | 转发行（主入口 = 手机本地） | 预热 | 橙 | 绿 | 预热开着 = 功能开着（同 预热池 开） |
| 8 | 授权 主入口（App 里选了手机本地） | 其他设备 百度云广州 | 灰 | 青绿 | 入口机名字（同 主入口 百度云广州） |
| 9 | 入口机 → 手机本地 ＋ 详情 · 利群客户端 | 手机 App | 灰 | 青 | 客户端种类 |
| 10 | 入口机 → 手机本地 ＋ 详情 · 版本 | App 1.0.11-panel / 核心 … / 上报 … | 灰 ×3 | 青 ×3 | 版本 |
| 11 | 入口机 → 手机本地 ＋ 详情 · 支持功能 | 手机 App | 灰 | 去掉 | 和上面「利群客户端」那行重复 |
| 12 | 入口机 → 手机本地 ＋ 详情 · 日志快切 | 7 条转发 | 灰 | 紫 | 数量 |
| 13 | 转发行（电脑 + 手机） | 预热 10 | 橙 | 绿 | 预热开着 = 功能开着；橙只留给「进行中 / 要留意」 |
| 14 | 专线头（电脑 + 手机） | 预热 主10 · 备4 · 待2 / 预热 10/4/2 | 橙 | 绿 | 同上（同一行的 备线隧道 / 日志快切 开 / 切回复查 开 都是绿） |
| 15 | 转发行 落地（电脑） | 手动 | 灰 | 粉 | 落地类型（同 SS2022 协议那格） |
| 16 | 转发卡 标签（手机） | 手动落地 | 灰 | 粉 | 同上 |
| 17 | 转发行 / 转发卡（管理员看） | imolr（转发的主人） | 灰 | 蓝 | 人 |
| 18 | 授权（电脑） | 备线流量 1.2 GB | 绿 | 紫 | 流量 = 数量色；绿只表示「开 / 正常」 |
| 19 | 授权（手机） | 备线流量 1.2 GB（单独一行「备线流量」） | 绿 | 紫「已用 1.2 GB」放进「备线」行 | 流量；原来「备线流量」4 个字在 125 % 下折成两行 |
| 20 | 授权（手机） | 数量 / 到期跟账号 | 灰 | ⓘ（转发 7 条 后面） | 这是说明不是数据 |
| 21 | 授权（电脑 + 手机） | 管理员 | 紫 | 蓝 | 人（紫 = 数量，管理员不是数量） |
| 22 | 授权（电脑 + 手机） | 用户头像圆圈 | 紫 | 蓝 | 人（同 管理员） |
| 23 | 页头（电脑） | 账号 服务 39 | 灰 | 蓝 | 账号 |
| 24 | 页头（电脑 + 手机） | 专线 5 | 青绿 | 紫 | 数量（同 转发 7 / 授权 1 人） |
| 25 | 旧管道卡（只有旧管道时出现） | 利群 #123 | 紫 | 等宽字（不是标签） | 编号是名字，不是数量 |
| 26 | 旧管道卡 | 隧道「…」N 条转发 / 管道没绑隧道 | 灰 / 灰 | 青绿 / 灰 | 隧道名 = 名字；没绑 = 没有 |
| 27 | 转发行 / 转发卡 | 备线 87.6 MB（这条转发的备线流量） | 绿 | 紫 | 流量 |
| 28 | 转发行 / 转发卡 / 用户页 | 利群计费 5.2 GB | 青 | 紫 | 流量（三种流量 ↑↓ / 备线 / 利群计费 同色，字说明是哪种） |
| 29 | 套餐流量（手机行） | 9.5 GB / 1000 GB（正常时） | 青 | 紫 | 流量；≥90 % 红、读取失败红、数据旧了橙 不变 |
| 30 | 套餐流量 / 在线设备（数据旧了 / 读取失败时） | 更新于 00:30 | 灰标签 | 灰色小字 | 时间不是「关」，不用标签 |
| 31 | 利群在线设备（电脑 + 手机） | Linux（我们的入口机） / Android（手机） | 青绿 / 紫 | 青 | 客户端平台（青绿 = 名字、紫 = 数量都不对） |
| 32 | 入口机详情（弹窗 / 手机 ＋） | 还没有快照 | 橙 | 灰 | 没有 |
| 33 | 入口机详情 · 利群客户端 | 选路 … | 灰 | 青 | 客户端自己的设置值 |
| 34 | 入口机详情 · 厂商版本 | agent … / 核心 … | 绿（以 2026.11 开头）/ 灰 | 青 | 版本；原来的「2026.11」判断到 12-01 会把所有版本变灰 |
| 35 | 入口机详情 · 前端通道 | 测试版 / 稳定版 | 橙 / 灰 | 青 | 客户端版本（没有值才灰） |
| 36 | 入口机详情 · 前端通道 | 快切 v4 测试版 / 稳定版 / 关 | 橙 / 灰 / 灰 | 青 / 青 / 灰 | 同上；「关」才灰 |
| 37 | 入口机弹窗标题 | 主入口 2 人 | 青绿 | 紫 | 数量 |
| 38 | 入口机详情 · 面板接管 | 已采用主机现值 | 青绿 | 绿 | 状态正常（青绿 = 名字） |
| 39 | 入口机详情 · agent 实时 | 核心 … | 灰 | 青 | 版本 |
| 40 | 用户页 · 转发落地 | 手动 | 灰 | 粉 | 落地类型 |
| 41 | 用户页 · 可用专线 | N 条 | 青绿 | 紫 | 数量（同 我的利群转发 N 条） |
| 42 | 用户页 · 顶部 | 备线流量 … | 绿 | 紫 | 流量 |
| 43 | 设置 · 利群账号 | 服务 39 | 灰 | 蓝 | 账号 |
| 44 | 设置 · 分组 | 隧道组「利群汇聚」 | 灰 | 青绿 | 分组名字（同 入口机分组「利群入口」） |
| 45 | 设置 · 分组 | 只开主入口 开 | 橙 | 绿 | 开 = 绿（关 仍灰） |
| 46 | 编辑专线 · 利群加速 | 默认值 | 橙标签 | 去掉，放进 ⓘ | 是说明不是数据（这里的值是这条专线的默认值） |
| 47 | 生成订阅 | 利群转发 N 条 | 紫罗兰 | 紫 | 数量（紫罗兰只给手机本地） |
| 48 | 生成订阅 | 订阅共 N 个节点 | 灰 | 紫 | 数量 |
| 49 | 生成订阅 | 订阅名字 | 灰 | 青绿 | 名字 |
| 50 | 打开的专线（电脑 + 手机） | 端内 9.4 ms | 橙（固定） | 按延迟上色（<100 绿 / 100–180 橙 / >180 红） | 延迟统一用延迟色（同 到落地 19 ms） |
| 51 | 诊断 · 利群专线入口 → 专线出口 | 端内 X ms | 橙（固定） | 按延迟上色 | 同上 |
| 52 | 诊断 · 顶部 | 全程 X ms | 紫罗兰 | 按延迟上色 | 同上（紫罗兰只给手机本地） |
| 53 | 诊断 · 可收起的分段标题 | N（条数） | 灰 | 紫 | 数量 |
| 54 | 入口机 → 手机本地 · 首次卡片 | 必看（节点 127.0.0.1 / 分应用代理） | 蓝 / 青绿（两张不同色） | 橙 | 同一个意思一种颜色（= 要留意，同 未设置 / 未填）；卡片图标圆圈保持原色 |
| 55 | 诊断 · 每一段 | 测试中 | 灰 | 橙 | 进行中（同 连接中）；测完变延迟色，「— ms」没有值仍灰 |
| 56 | 换主入口 · 预览 | N 条多了功能 | 青绿 | 绿 | 变好 = 绿（同 功能不变） |
| 57 | 换主入口 · 选项（服务器） | 在线 / 离线（右边） | 绿 / 红 | 移到第二行开头，颜色不变 | 右边那格占宽，名字被挤成两行 |
| 58 | 换主入口 · 选项（服务器） | 稳定版 / 测试版 + 预热池 + 快切触发（2–3 个标签） | 灰或橙 + 绿/灰 | 一个标签：功能齐全（绿）或 无 预热池 · 快切触发（灰） | 选项只留选择要用的；全部标签仍在选好后下面那行 |
| 59 | 换主入口 · 选项（服务器） | （利群客户端未检测到） | 写在名字里但从来没显示 | 灰「客户端未检测到」 | 原来的字被下拉框吃掉了 |
| 60 | 换主入口 · 选项（手机本地） | 未连接（右边）+ 当前入口 + 只在这台手机 + 手机 App + 预热池 + 日志快切 + 快切触发 | 7 个标签 3–4 行 | 状态 + 当前入口 + 只在这台手机 + 功能齐全（2 行） | 同上 |

Kept as is (already meaningful): status sets (就绪 / 离线 / 未检测到, 已连接 / 连接中 / 连接失败 / 未连接), 备线 #148 green /
未建好 amber, 已暂停 red, 所有入口可用 amber / 仅主入口 slate, 待切换 amber, 名额 purple / 已满 amber, 自动更新 关 green / 开 amber,
和主机一致 green / 有差异 amber, 等夜间窗口 amber, 计数中 green, 已屏蔽 red, N/M 在线 green / 满 amber, 设备 在线 green / 离线 slate,
Token 已配置 green / 未配置 amber, 主机写入 只在夜间 amber / 随时 slate, line-dialog 隧道类型 (未选 slate, ✓ 利群专线 teal),
grey 「—」/「读取中」/「等第一次读取」/「能力未知」/「快照时 运行中」(offline host) / 旧端口（不再使用）.

Measured on the gallery screenshots (lab/chip-diff.json): 36 screens, chips 682 → 620; 180 recoloured, 90 removed or merged,
28 new (the merged 「功能齐全」 / 「无 …」 option chips, 「已用 1.2 GB」).

## 「修改」 removal check
- 修改 = `openGrantDialog(g)` (mode `grant`), 换主入口 = `openGrantDialog(g, "entry")` — the same `LeiKwanGrantDialog`, the same
  `saveLeiKwanGrant({userId, mainEntryNodeId, backupLine})`, the same 主入口 select (incl. 手机本地 in the App) and 备线 switch.
- Grant mode with an existing grant only adds two read-only lines: the 隧道组 「利群汇聚」 strip and the 利群名额 pill (also in
  the page header). No user field (the user is fixed), nothing else. → nothing unique to move.
- Removed: the 修改 button (desktop grant card + H5 授权 row) and the now-dead `onEditGrant` prop of `AdminPhone`.
  Kept: grant mode for new grants (授权用户 / 分配隧道组) and the host drawer 「设为主入口…」 (entry mode with a user pick).
- Button rows: desktop 换主入口 + 取消授权; H5 two equal `flex-1` buttons.

## 换主入口 dropdown
Cause found: the grouped list is an overlay clipped to the dialog box; since plan 346 moved the dialog's long notes into ⓘ the
dialog is short, so at 390 px / 125 % the list got ~177–199 px — one 手机本地 option (180 px, 7 chips on 3–4 lines) filled it.
- Options are two lines: `name · address`, then status (在线 / 离线 / 未连接 / 就绪, moved from the right edge so the name keeps
  one line), 当前主入口 / 当前入口 / 其他设备在用, 只在这台手机 (phone), and ONE capability chip (`CapSummary`: green 功能齐全 or
  grey 「无 预热池 · 快切触发」). The client chip + full CapPills + 电信/联通 tags stay in the row under the select for the picked
  entry. The old 「（利群客户端未检测到）」 suffix never rendered (the bridge shows textValue) → grey 「客户端未检测到」 on line 2.
- The list opens inside the dialog (`classNames.listbox: "static !max-h-[min(62vh,30rem)]"`) so the dialog grows.
- Select bridge: opt-in `moreHint` (grouped lists only) — bottom fade + 「下面还有 N 个入口 ↓」 while options sit below the
  visible part; zero-height sticky anchor, pointer-events none, gone at the end. No other picker passes it (unchanged).
- Result (lab, App, 390 px): 125 % → all 5 options fully visible (list 337 px; before 1 option); 100 % → 5 (before 2).
  Concept shot with the list capped at 220 px shows the hint (「下面还有 2 个入口 ↓」). Same select in grant mode and in the host
  drawer 「设为主入口…」 path (desktop shot 1g). 344/346 behaviour kept: offline not pickable, 手机本地 「去连接」 line, preview.

## Item 4 — 手机本地 first-run cards every time (round 2, user 11-30 ~18:40 TW)
Before (fork.190): `PhoneFirstRun` kept `flvx_phone_card_done_*` / `flvx_phone_card_seen_*` in the WebView's localStorage — a card
read once (我知道了) never came back, and 电池 / 商家账号 retired unseen as soon as they were 无限制 / saved (or shattered when they
became so on screen). On the user's phone all four were long gone.

Now (`phone-cards.tsx`, `phone-setup.tsx`; frontend only, App 1.0.11-panel unchanged):
- No storage at all. All four cards on every mount; the H5 「＋」 row renders its body only while open and the desktop drawer is a
  Radix dialog (unmounts when closed), so each open of 手机本地 starts fresh. 我知道了 / shatter hides a card for this view only;
  reopen or reload → four again, in 未连接 / 连接中 / 就绪 alike. The old flags are removed once per page (never read).
- 电池 / 商家账号 done → the card stays with a green ✓ 已设置 / 已填 chip (amber ⚠ 未设置 / 未填 otherwise; 必看 stays amber).
  Tap still works: battery → its sheet (now with a green 「✓ 已经是「无限制」，不用再改」 line when set; 去设置 still there),
  account → the App's account dialog. The battery sheet's 我知道了 puts the card away (this view) only once it is 无限制; while
  未设置 it just closes the sheet. 商家账号 has no 我知道了 (tap = the App dialog), so it is never put away. Turning 无限制 / saving the
  account while the cards are on screen flips the chip to ✓ (no shatter any more).
- Ring (decision): one card at a time = the first card not tapped in this view that is not ✓. With battery + account done
  (the user's phone) it starts on 节点 127.0.0.1, then 分应用代理; with both unset it starts on 电池.
- Connect bar (decision): moved ABOVE the cards — order is 127.0.0.1 line + gear → connect bar (连接 / 断开) → device-limit line →
  4 cards → status (steps / forwards) → info. Before, the bar sat under the cards and glided up as they retired; with the cards
  always there it would sit ~200 px lower, so 连接 is now the first thing to tap. Cards stay above the status so they are in view
  without scrolling at 390 px / 125 % (the bar already carries the state word: 未连接 / 连接中… / 已连接).
- prefers-reduced-motion path unchanged (fade, no shatter / glide). Header comments rewritten (plan 350 item 4, user 11-30).

Gallery section 0 (new, 20 pairs): 未连接 and 已连接 sequences open → dismiss 127.0.0.1 → close → reopen → reload (390 px 125 %
light; dark + 100 % for the reopen/reload shots), 连接中, and the ✓ states (unset amber → battery turns 无限制 on screen → tap the ✓
card). Section 3 (3a–3f) re-shot. 「Before」 = fork.190 dist copied from the prod frontend container with a phone that never read
the cards (otherwise fork.190 shows none at all). Lab = branch paneld on a read-only COPY of the prod DB in `unshare -n`, ports
19011–19013, App = plan 344 mock bridge; script `lab/shots-r2.cjs` + `run-shots-r2.sh`, checks `lab/checks-r2-new.json`:
**56/56, page errors 0** (4 cards after reopen and after reload in both states and all variants, ✓ chips, bar above cards, ring
skips ✓, no old flags left). Base build for comparison: after reopen / reload 1 card (分应用代理) left, battery / account never shown.

### Item 4 gates
- `npx tsc --noEmit` 0 errors; `npm run build` ok; eslint on phone-cards.tsx + phone-setup.tsx: 0 errors, 0 warnings.
- Code commit 681c1b8a; CI Build Check 46408201638 green first try (Go backend, agent, PostgreSQL contract, frontend).

## Gates
- `npx tsc --noEmit` 0; `npm run build` ok; eslint on the 19 changed files: 0 errors; warnings = base (select.tsx 31 pre-existing).
- Gallery checks (lab, new build): 9/9 (≥ 2 options fully visible at 125 % / 100 %, hint shown when the list is capped, gone at
  the end) + prod read-only set 3/3 (no 修改 on 授权 p125 / dark / p100). Page errors 0.
- Prod read-only proxy log: 162 PASS reads, blocked only probe/host, package/store-status, system/check-updates (all reads).
- CI Build Check 46404125986 on 1c51937e: green (Go backend, agent, PostgreSQL contract, frontend). The first frontend attempt
  failed in `npm install`: rollup 4.69.1 was published 10:51:07Z and its tarball still 404'd on the registry at 10:53Z (no
  lock file; nothing in this change touches packages) → re-ran the failed job, green.

## Done (11-30 ~19:30 TW)
- Code 1c51937e (19 frontend files), branch `feature/3.0.27-350-leikwan-chips-entry`; not tagged, not released, no prod writes.
- Gallery http://104.145.236.29:8791/leikwan-chips-entry/ (41 pairs + legend); lab scripts / checks in
  `/root/flvx-workers/runs/leikwan-chips-entry-350/lab`. Lab DB copy, JWT secret, paneld, dists and the worktree node_modules
  copy deleted. Ledger row 350 → 待发布 (batch with the next release after the user OKs the screenshots).

## Done round 2 (11-30 ~19:30 TW, item 4)
- Code 681c1b8a (phone-cards.tsx, phone-setup.tsx) on `feature/3.0.27-350-leikwan-chips-entry`; CI 46408201638 green. Still not
  tagged / released, no prod writes (prod read only: the fork.190 dist via `docker cp` and a read-only `sqlite3` backup of the DB).
- Gallery http://104.145.236.29:8791/leikwan-chips-entry/ — new section 0 (20 pairs), section 3 re-shot; 55 pairs in total.
  Lab DB copy, JWT secret, lab paneld, both dists and the worktree node_modules / dist deleted again. Summary:
  `/root/flvx-workers/runs/leikwan-chips-entry-350-r2/summary.md`. Ledger row 350 updated (backup `RELEASE-LEDGER.md.bak-350-r2`).
- **Released 11-30 21:05 TW as fork.191** together with plan 351 (release doc plan 352).
