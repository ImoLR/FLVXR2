# 351 — 利群汇聚: no glide, accordion keeps the tapped row still, one 「专线」 button

User 11-30 evening TW (App + browser, 利群汇聚 专线 · 转发 list). Build + screenshots only; release batched with plan 350
as fork.191 after the user OKs both. Base: plan 350 branch `feature/3.0.27-350-leikwan-chips-entry` @ bfedd2d8.
Branch `feature/3.0.27-351-leikwan-accordion-line`, worktree `/root/projects/flvxx/flvxx-351`. Frontend only.

## Items
1. No glide on 利群汇聚: the slow glide-to-top after opening a 专线 (useGroupScrollSettle, plan 287) is removed there only
   (转发 / 隧道 / 订阅 keep it; 落地 already had none since plan 289). Explicit jumps (「去连接」 → 入口机 → 手机本地, deep links) stay.
2. Accordion keeps the tapped row still: one group open at a time stays; when an open group ABOVE collapses, the tapped header
   stays at the same screen y (JS, instant, in a layout effect before paint). Same for every one-open ＋/− row list on the page
   (转发 cards inside a 专线, 授权, 入口机, 利群在线设备, user view).
3. One 「专线」 button: top 「新建专线」 → 「专线」; per-row 「编辑专线」 removed (desktop header + phone inner row). The dialog starts
   with a picker 「＋ 新建专线 / every line」; default = the open group's line, else 新建.

## Tasks
- [x] Hook `useKeepInPlace` (hooks/use-keep-in-place.ts): mark(el) before the state change → layout effect scrolls by the drift
- [x] admin-page: desktop + phone 专线 headers use it instead of useGroupScrollSettle (no glide)
- [x] LkExpandCard (layout-parts): row tap / ＋ keep the tapped row still (covers every one-open list on the page)
- [x] line-dialog: picker first field, title follows pick, unsaved-edit confirm, 新建 disabled without 利群账号
- [x] admin-page: 「专线」 button (desktop + phone) with the open line preselected; remove per-row 编辑专线
- [x] tsc + build + eslint (changed files)
- [x] Lab on a prod-DB copy (netns, no agents / DDNS / TG), measurements Δy (phone 390 px 125 % + desktop; short + long A)
- [x] Gallery /leikwan-accordion-line/ (before = plan 350 build, after = 351), App mode + browser mode
- [x] Commit, push, CI green, ledger row 351 (待发布, with 350 as fork.191)
- [x] Delete lab DB copy + secrets; summary
- [x] Released with plan 350 as **fork.191** 11-30 21:05 TW (plan 352: tag 3.0.27-fork.191 → 4529cfca, panel only, read-only prod UI check passed)

## Notes
- Mechanism: `useKeepInPlace()` records the tapped header's `getBoundingClientRect().top` in the tap handler; the state change and a
  seq bump render together; a layout effect (after all DOM changes, before paint) does `scrollBy({top: drift, behavior: "instant"})`
  on the nearest scrolling ancestor (desktop `<main>`) or the window (phone / App WebView). No scroll listeners, one measurement per tap.
  利群汇聚 has no height animation and its open headers are not sticky, so one-frame compensation is exact.
- Clamp: when the page has scrolled down less than the height that collapses above (open group still partly on screen near the
  top, or a short page), the page can only go back to scroll 0; the tapped row then moves up by exactly the missing part, in one
  instant step (no glide). Near the bottom there is no clamp: collapsing A removes H_A, opening B adds h_B ≥ 0, so the target
  scroll S − H_A ≤ new max always.
- 「收起 · 名称」 footer: 利群汇聚 never had one (plan 287 only added the settle there); not added (not asked). A group is closed by its
  header; tapping the open header itself has drift 0 (no scroll).
- 落地 (我的节点 / 服务器 lists, plan 289): accordion with no correction → the same 「往上顶」 jump when an open group above collapses
  (plan 289 note). Not changed here; the same hook could be applied there if the user wants.
- Picker: `listboxVariant="grouped"` Select (name + route chip, 已停用 chip). Default = open 专线's line (listed lines only), else 新建
  (without a 利群 account: the first line; 新建 option disabled with a hint, 「建好专线」 disabled). Unsaved edits: switching asks inline
  (「…的改动还没保存，切到「X」会丢掉。」 放弃改动，切换 / 留在这里), no window.confirm (App WebView). Data reloads no longer reset
  the form while the dialog is open. Title 新建专线 / 编辑专线 · 名称, save button 建好专线 / 保存; route locked when the line has forwards.
- No other entry points to the line dialog existed (host drawer / ⚠ links never opened it).

## Results (11-30 ~20:25 TW)
- Code: 301a2a12 (items 1–3), 2c697a19 (no 利群 account → dialog starts on the first line, 建好专线 disabled), 4412d606 (unsaved bar:
  text on its own line, buttons below — was squeezed at 390 px / 125 %). Files: hooks/use-keep-in-place.ts (new),
  pages/leikwan/panel/{admin-page,layout-parts,line-dialog}.tsx.
- Gates: tsc 0, `npm run build` ok, eslint 0 on the 4 files; CI 46414345828 (2c697a19) + 46416202907 (4412d606) green.
- Lab: branch paneld on a read-only `.backup()` copy of the prod SQLite DB inside `unshare -n -m` (no agents / DDNS / TG — TG poll
  failed DNS in the log), ports 19021–19023; before = plan 350 build (bfedd2d8), after = this branch; App mode = plan 344 mock
  bridge; phone 390 × 844 @2x with 125 % text, desktop 1366 × 800. Variants: real (+ wings grant via the lab API), long (concept:
  利群·广台 +10 cloned rules), user (concept: 2 rules re-owned to wings). 43/43 checks, page errors 0. DB copies, JWT secret, lab
  binary and dists deleted afterwards; scripts in /root/flvx-workers/runs/leikwan-accordion-line-351/lab.
- Measured header y (before → after, Δ), new build: every case with room to scroll back = Δ 0 px, 0 moving frames — phone App
  125 %: item 1 (507→507), short A (573→573), long A (573→573), nested cards (600→600), page bottom (639→639), 入口机 手机本地 →
  next (401→401); browser mode same 4/4; desktop item 1 / short A / first→second / bottom-of-screen / long A concept all Δ 0.
  Clamp (page scrolled less than what collapses): first 专线 → second near the top Δ −65 (base −194 with glide), long first 专线
  Δ −245 (base −374), 授权 (2 users, short page) Δ −163 (base −171), 100 % text long A Δ −16 (base −168), user view (2 rules)
  Δ −128 (base −243) — one instant step each, page ends at scroll 0. Base (350): groups glide −173 (phone) / −346…−666 (desktop),
  nested cards jump −301, 入口机 jumps −646.
- Gallery http://104.145.236.29:8791/leikwan-accordion-line/ (3-shot sequences + 2 recordings + item 3 pairs + measurement table).
- Ledger row 351 (待发布, release with 350 as fork.191 after the user OKs both).
- **Released 11-30 21:05 TW as fork.191** together with plan 350 (release doc plan 352).
