# Plan 372 — 说明条 → ⓘ 气泡 + 我的节点去掉第二层细框 + 利群汇聚折叠手感 → 我的节点

User 12-03 ~16:50 TW, after using fork.198: 「这一边没问题的话，就是把这些一起就发布了吧」.
Frontend only (no DB, no backend, no OTA). Ships as fork.199 together with the 370 polish
df3a2e70 (H5 授权卡片字段「域名」) — release doc plan 373.

Base: `maintenance/3.0.27-fork.198-leikwan-entry-domain` @ fd0e3a13 (= prod fork.198).
Branch `feature/3.0.27-372-ui-tips-mytree`, worktree `/root/projects/flvxx/flvxx-372`.

## 1. 说明条 (FlowStrip) → ⓘ only
`components/flow-strip.tsx` (利群汇聚 user + admin, 转发, 隧道).
- Before: first visit = open strip (pills + sentence + 「收起 ⌃」), later visits closed
  「ⓘ 利群汇聚是什么？ ⌄」, open/closed stored in localStorage per page + account.
- Now: always the small 「ⓘ 利群汇聚是什么？」 (no ⌄); tap / click (desktop also hover) =
  a small bubble with the same pills + sentence (HelpTip, the same bubble as 预热 ⓘ).
  Never opens by itself, nothing stored (the old `flvx.flow-strip.v1.*` keys are left alone).
- HelpTip gets two optional props (trigger text, bubble width); every existing ⓘ is unchanged.

## 2. 我的节点: no second thin frame
`pages/landing.tsx` `SERVER_OUTLINE = "none"`; the CSS rule is scoped to boxes inside an
open 地区 / 用户 frame (the thick outer frame), so the server boxes / 外部节点 group inside it
have no outline. A server box that IS the outermost frame (flat 只看我的 list without the
地区 layer, 我的外部节点 top group, 全部用户 「以下服务器没有用户节点」 rows) keeps its outline —
otherwise it would have no frame at all.

## 3. 利群汇聚 折叠手感 → 我的节点 (and 服务器)
### Inventory (fork.198)
我的节点 (/landing):
| level | group | today |
|---|---|---|
| top | 地区 (只看我的, region layer) | useGroupOpenState accordion, sticky open header, 「收起 · 地区」 footer, no position correction (plan 289) |
| top | flat server boxes (只看我的 without region layer) | same |
| top | 我的外部节点 | same |
| top | 用户 (admin 全部用户) | same |
| mid | server boxes inside a 地区 / 用户 | own accordion (one open on the page), sticky open header, footer |
| mid | 外部节点 under a 用户 (全部用户) | same as server boxes |
| mid | 「以下服务器没有用户节点」 rows / empty servers | not collapsible (static header) |
| — | node card fold (desktop, open by default, per card) / ≤3 children fold | per-card toggles, not groups — unchanged |
| — | search (admin) | every matching group open, taps close one — unchanged (no accordion while searching) |

服务器 (/node): **no collapsible group list left.** Plan 324 replaced the 分组 accordion view
with group tabs (综合 / probe groups / 利群入口 / 其他); 落地服务器 region groups moved to
我的节点 (地区) in plan 327. What collapses there is single toggles, not groups: 出站与路由
「内置」 「展开 N 条」, rule layer 「展开详情」, 分组管理 dialog 「加机器」. Nothing to port; unchanged.

### Port
- `pages/leikwan/panel/lk-accordion.ts` → `utils/lk-accordion.ts` (git mv, 利群 imports updated;
  利群 behaviour unchanged). Two additive bits: opt-in `data-lk-acc-rest` on a row (its open
  part runs from the body to the row's bottom edge: 「收起」 footer, frame padding / border —
  我的节点 groups only), and stable `show` / `close` callbacks (identity only).
- 我的节点: top + mid levels = two `useLkAccordion` lists (deferred close per 353 option C,
  355 bottom filler, 365 one direction); jumps (`?focus=`, `?server=`, 设置 saved, ⚠ 查看) use
  `show` (open only that path, nothing pending); tree line, footer, no remembered state, no glide.
- 转发 / 隧道 untouched (settleGroupScroll glide).

## Tasks
- [x] Base + merge 370 polish (076f19b1)
- [ ] FlowStrip → HelpTip bubble (all 4 pages), no localStorage
- [ ] SERVER_OUTLINE none (scoped to inside the thick frame), light + dark
- [ ] lk-accordion → utils, 利群 imports, opt-in rest + stable show/close
- [ ] 我的节点 top + mid on useLkAccordion, filler, jumps
- [ ] Gates: tsc 0, eslint 0 on changed files, npm build
- [ ] Lab (prod DB copy) + gallery /ui-tips-mytree/ (before fork.198 / after), Δy numbers
- [ ] Commit + push, CI green
- [ ] Release fork.199 (plan 373)
