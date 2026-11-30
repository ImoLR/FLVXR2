# Plan 348 — 我的节点: server layer flat (no frame, no green open state, connector lines only)

Branch `feature/3.0.27-348-my-nodes-server-flat` from `maintenance/3.0.27-fork.188-phone-entry` (prod = fork.188, 34d6f364).
Worktree `/root/projects/flvxx/flvxx-348`. **Build + screenshots only — no release, no tag, no prod writes, no OTA**
(user 11-30: 「可以不用先发布」, ships later with a batch).

## User feedback 11-30 TW (binding)

Page 我的节点, both views (只看我的 = 地区 → 服务器 → 节点; admin 全部用户 = 用户 → 服务器 → 节点).
「一层一层套下来的就有点乱」:

1. Outer layer (地区 frame / 用户 frame) stays exactly as now.
2. Server layer: no border / card box / card background (with and without nodes, incl. `flvx-mytree-server-empty`), both views.
3. No green when a server opens (open header / wrapper tint / accent bar gone). Open = closed look except the chevron + nodes below.
4. Hierarchy = connector lines: the server's nodes hang off the server with the teal tree line (`flvx-rule-tree-*` family).
   Region/user → server unchanged (no indent, no line). Node cards + forward children unchanged.
5. Sibling servers separated by spacing + name weight; optional ONE hairline between siblings (show both, recommend one).
6. Everything else on the server row unchanged (chips, pips / 已满, traffic bar, ⚠, ⋯, ＋节点, whole-row tap, accordion,
   「收起 · 名称」 footer — borderless too, no remembered open state, focus glow ring).
7. Light + dark; desktop + 390 px + 360 px.

Out of scope: 服务器 page (/node), 转发 / 隧道 / 利群汇聚, node card design, backend.

## Tasks

- [x] Worktree + branch + plan doc
- [x] Baseline dist (fork.188 code) built for 「之前」 shots
- [x] Code: server group wrapper / header / footer flat (landing.tsx + tree-group.tsx footer variant + globals.css)
- [x] Code: connector line server → node cards (teal), no line region → server
- [x] Code: sibling separation (spacing; hairline variant for the gallery)
- [x] Gates: tsc, build, eslint on changed files
- [x] Lab (prod-DB copy, netns, read-only prod snapshot overlay) + screenshots 之前/之后 ①–⑧ + checks
- [x] Gallery /root/mmwx-preview/my-nodes-server-flat/
- [x] Commit, push, CI green (code a7e0e849 → CI 46311837516 green: frontend, agent, backend, PG contract)
- [x] Ledger row 348, summary, delete lab DB copy

## What changed

- `pages/landing.tsx`: server rows (`renderServerGroup`, `renderServerEmpty`) no longer use `treeGroupWrapperClass` /
  `treeGroupHeaderClass` (box `rounded-lg border bg-content1` → glass card in the luminous theme; open = teal border,
  3 px teal accent bar, solid sticky `#effaf8` / `#0f2830` header, tinted footer). New `flatGroupClass` →
  `flvx-mytree-flat` (+ `flvx-mytree-flat-open`), `flatHeadClass` → `flvx-mytree-server-head flvx-mytree-flat-head`
  (+ `flvx-mytree-flat-head-open`), same paddings (`px-4 py-2.5`, phones `px-2`). Footer `TreeGroupFooter variant="flat"`.
  全部用户: the 「外部节点」 group under a user sits among the servers → same flat look (`level === "mid"`); 只看我的
  「我的外部节点」 (top level, sibling of the region frames) unchanged.
- Server list: `data-mytree-sep` (`SERVER_SEPARATOR = "space"`) + `data-mytree-item="server" | "divider"`; gap from
  `gap-3` (12 px) to CSS `row-gap: 10px` (+ the header's own 10 px padding on both sides ≈ 30 px between servers).
- Server name: desktop 15 px (was 14, smaller than the 15 px node names); phones stay 14 px so names wrap as before.
- `components/tree-group.tsx`: footer variant `"flat"` = `flvx-tree-flat-footer` (no border, no tint).
- `styles/globals.css`: `flvx-mytree-flat*` block — tree vars (`--flvx-tree-line` teal `rgba(13,148,136,.45)` /
  dark `rgba(45,212,191,.5)`, 外部节点 indigo `rgba(79,70,229,.4)` / `rgba(129,140,248,.5)`; `--flvx-tree-x` 30 / 22 px),
  line from under the chevron (`::after`, top 42 px, ends flush — no darker overlap), node trunk gap = grid gap 12 px
  (the translucent line no longer doubles between node cards), neutral footer pill (`rgba(100,116,139,.12)` / `#475569`,
  dark `rgba(148,163,184,.14)` / `#cbd5e1`), `row-gap` + the hairline variant (`[data-mytree-sep="line"]`, 1 px
  `rgba(100,116,139,.2)`, never next to the 「以下服务器还没有节点」 divider). The collapsed 外部节点 indigo header tint is
  skipped on the flat group (`:not(.flvx-mytree-flat)`).
- Region / user frame (`flvx-mytree-section-open`, `flvx-landing-region-head*`): untouched — lab check compares the computed
  frame + header style with fork.188 (identical in light/dark, phone/desktop).

## Decisions

- Open server header is no longer sticky: a sticky header needs a fill (rows would show through it); the region / user
  header above stays sticky.
- No hover fill on the flat row (a hover box would bring the frame back on desktop); the chevron + cursor show it opens.
- Hairline: **recommend spacing only** (shipped). The page already has the text divider 「以下服务器还没有节点」 — a second
  kind of line next to it reads like the same divider. Both shown in the gallery ⑥; switch = `SERVER_SEPARATOR = "line"`.
- 服务器 page (/node) not touched (out of scope).

## Tests

- tsc 0; `npm run build` ok; eslint 0 on landing.tsx + tree-group.tsx; prettier clean on both TSX files and on the new
  CSS (globals.css has older prettier warnings elsewhere — same on fork.188).
- Lab (runs/my-nodes-server-flat/lab: fork.188 backend on a prod-DB copy in `unshare -n`, read-only prod snapshot
  overlay, lab-only user test-v2): before 25/25, after 45/45, hairline variant 13/13 — server layer has no border / bg /
  shadow / accent (open, closed, empty; phone + desktop, light + dark), line from the chevron + node leaf lines, footer
  borderless, whole-row tap (traffic row) opens, accordion (opening Dmit T1 closes Boil HKT 99u), region frame identical
  to fork.188, focus glow ring on the row, no row overflow at 390 / 360 px, no page errors.
- Gallery http://104.145.236.29:8791/my-nodes-server-flat/ (之前 fork.188 | 之后, ①–⑧).
- CI 46311837516 (a7e0e849) green. Merge check vs the fork.189 branch (a6e5d7f9): `git merge-tree` clean, fork.189 did
  not touch these three files.
- Lab DB copy, prod snapshot, lab JWT secret and paneld binary deleted after the shots.

## Status

Built, not released (user 11-30: ship later with other changes). Not tagged, nothing written to prod, no OTA.

---

# Round 2 (user feedback 11-30 TW on round 1)

「服务器本身那个绿色的背景就没有了，这样服务器跟下面的节点层次感就不强了，看起来像一坨挤在一团」 — round 1 went too far.
Build + screenshots only (no release, no tag, no prod writes, no OTA).

1. Bring the fork.188 server look back (card, green open header / border / 「收起 · 名称」 footer, sticky open header, hover tint),
   light + dark. Reference = branch maintenance/3.0.27-fork.188-phone-entry.
2. Remove only the thick bar on the far left of an open server (3 px `::before` accent). A (main) = fork.188 minus that bar,
   thin outline kept; B = same without the thin outline. Both in the gallery, recommend one.
3. Remove the 「以下服务器还没有节点」 divider (text + line) in 我的节点; empty servers simply follow, servers with nodes first.
4. Keep: 地区 / 用户 frames unchanged, node line from the chevron (teal), 全部用户 外部节点 group treated like a server.
5. Light + dark; 390 + 360 px phone + desktop.

## Round 2 tasks

- [x] Plan section + restore landing.tsx / tree-group.tsx / globals.css to fork.188 (34d6f364)
- [x] Code: no left accent bar on 我的节点 server / 外部节点 boxes; divider text gone; outline variant switch (A/B)
- [x] Gates: tsc, build, eslint + prettier on changed files
- [x] Lab (prod-DB copy, netns, read-only prod snapshot overlay): fork.188 | round 1 | round 2 A | B shots + checks
- [x] Gallery 「第二轮」 section on top of /root/mmwx-preview/my-nodes-server-flat/
- [x] Commit, push, CI green (code 3eda8dba → CI 46315674035 green: frontend, agent, backend, PG contract)
- [x] Delete lab DB copy; summary

## Round 2 — what changed

- `pages/landing.tsx`, `components/tree-group.tsx`, `styles/globals.css` restored to fork.188 (34d6f364) — round 1's
  `flvx-mytree-flat*` classes, the hairline variant (`SERVER_SEPARATOR`, `data-mytree-sep` / `data-mytree-item`), the
  `"flat"` footer variant and the desktop 15 px server name are gone. Back: card `rounded-lg border bg-content1` (luminous
  glass card), closed header `bg-default-100/50 hover:bg-default-200/50` (hover tint; empty server without hover as before),
  open = teal border `rgba(13,148,136,.5)` / dark `rgba(45,212,191,.42)`, sticky solid header `#effaf8` / dark `#0f2830`
  (pins below the region / user header as in fork.188), tinted 「收起 · 名称」 footer, teal line from under the chevron.
- New `flvx-mytree-box` on every server box (with / without nodes) and on both 外部节点 groups (全部用户 under a user and
  只看我的 「我的外部节点」): `.flvx-rule-group.flvx-mytree-box.flvx-rule-group-open::before { display: none }` = no 3 px
  accent bar (teal `#14b8a6` / `#2dd4bf`, indigo `#6366f1` / `#818cf8` on 外部节点). Rules / 隧道 groups keep theirs.
- `.flvx-mytree-box .flvx-landing-tree-one { --flvx-tree-gap: 12px }`: a node's trunk reaches up exactly the grid gap, so the
  translucent line no longer shows the darker 4 px overlap fork.188 had between two node cards.
- 「以下服务器还没有节点」 divider removed: `serverItems(withNodes, empty, level, label = "")` draws a divider only when a
  label is given; servers with nodes stay first, empty servers follow. The 全部用户 list of servers outside every user frame
  keeps its label 「以下服务器没有用户节点 · N 台」 (it is the only thing saying why those servers sit outside the user frames).
- `SERVER_OUTLINE = "thin"` → `data-mytree-outline` on `[data-mytree]`; `"none"` = variant B
  (`[data-mytree-outline="none"] .flvx-mytree-box.border { border-width: 0 }`: fill, green open header / footer, shadow stay).

## Round 2 — decisions

- A (thin outline kept = fork.188 minus the thick bar) shipped and recommended. B removes the outline: closed servers look
  almost the same (the outline is faint), but the open server loses its green frame — in light mode the green fill runs into
  the region tint and the header / footer separator lines end in the open. Switch = `SERVER_OUTLINE = "none"`.
- 外部节点 groups keep their fork.188 indigo (not green) — it marks external vs own nodes (plan 339); same treatment as a server
  otherwise (no thick bar). 只看我的 「我的外部节点」 also loses the bar so every box on the page looks the same.
- 「绿色标题」 = fork.188's green header bar (title text stays the normal foreground colour as in fork.188).
- Server name back to 14 px on desktop (round 1's 15 px only existed because the box was gone).

## Round 2 — tests

- tsc 0; `npm run build` ok; eslint 0 (landing.tsx, tree-group.tsx); prettier clean on both TSX files and on the new CSS block
  (globals.css as a whole has the same older prettier warnings as fork.188).
- Lab (runs/my-nodes-server-flat-r2/lab: branch paneld on a prod-DB copy in `unshare -n -m`, read-only prod snapshot overlay
  (list calls only), three static fronts: fork.188 dist / round 1 dist / round 2 dist; B = attribute flip on round 2):
  80 shots, **197/197 checks**: A = fork.188 computed look of every server / 外部节点 box (border, fill, header, sticky top,
  footer, pill, line, leaf count) except the accent bar (`display: none`, fork.188 `block` 3 px); region / user frame identical
  to fork.188; no 「以下服务器还没有节点」 (fork.188 control had it); open header sticky and pins at the same offset as fork.188;
  closed header hover tint same as fork.188 (desktop); B = border 0 on every box with fill / header / footer / line = A;
  no row overflow at 390 / 360 px; no page errors. Pixel zoom: fork.188's darker line overlap between node cards gone.
- Gallery http://104.145.236.29:8791/my-nodes-server-flat/ — 「第二轮」 on top (fork.188 | 第一轮 | 第二轮 A | 第二轮 B),
  round 1 page kept below (also index-r1.html).
- Merge check vs the fork.189 branch (a6e5d7f9): `git merge-tree` clean; fork.189 did not touch these three files.
- Lab DB copy, prod snapshot, lab JWT secret and paneld binary deleted after the shots.

## Round 2 — status

Built, not released (ships later with a batch). Not tagged, nothing written to prod, no OTA.

# 第二轮 C (round 3, user 11-30 TW — ADDENDUM 1 of round 2, missed there)

C = A (green server look, no thick left bar, thin server outline) **plus a clearly thicker outermost frame**: the open
地区 frame (只看我的) and the open 用户 frame (全部用户) — `.flvx-mytree-section-open` — 1.5 px → 3 px, same region / user
colour. Nothing else differs from A. Code default stays A; C is one constant (`OUTER_FRAME`). Build + screenshots only.

## 第二轮 C tasks

- [x] Code: `OUTER_FRAME: "normal" | "thick"` → `data-mytree-frame` on `[data-mytree]`; C CSS scoped to 我的节点
- [x] Gates: tsc, build, eslint + prettier on changed files
- [x] Lab (prod-DB copy, netns, read-only prod snapshot overlay): fork.188 | round 1 | A | B | C shots + checks (A re-run)
- [x] Gallery: C column in every 「第二轮」 shot (index.html backed up first)
- [x] Commit, push, CI green (code e360f604 → CI 46319190734 green: frontend, agent, backend, PG contract)
- [x] Ledger line 348 (backup first); delete lab DB copy + snapshot + tokens; summary

## 第二轮 C — what changed

- `pages/landing.tsx`: `const OUTER_FRAME: "normal" | "thick" = "normal"` → `data-mytree-frame` on `[data-mytree]`
  (next to `data-mytree-outline`). Code default stays A (`"normal"`); C = flip that one constant.
- `styles/globals.css`: `[data-mytree-frame="thick"] .flvx-mytree-section-open { border-width: 3px; padding: 2.5px }`.
  `.flvx-mytree-section-open` = the open 地区 frame (只看我的) and the open 用户 frame (全部用户); same colour as A
  (light `rgb(region / .5)`, dark `rgb(region / .55)` — e.g. 香港 amber, liuchen violet, me lime, admins blue), same fill,
  radius, margin. Only inside 我的节点 (`[data-mytree]` exists only there); 转发 / 隧道 / 服务器 pages untouched.
- Today's frame is declared 1.5 px but Chromium draws it 1 px (border widths snap down to whole px), so A's border +
  padding = 1 + 4.5 = 5.5 px. C keeps that sum (3 + 2.5): the line grows inwards, the outer edge stays where it is, so
  nothing inside moves, the frame takes no extra width (360 / 390 px) and no sticky offset changes (none needed a fix).
- Collapsed 地区 / 用户 pills are headers, not frames — unchanged in C. wings (normal user, flat layout) has no outermost
  frame, so C = A for him.

## 第二轮 C — tests

- tsc 0; `npm run build` ok; eslint 0 on landing.tsx; prettier clean on landing.tsx and on the new CSS block.
- Lab (runs/my-nodes-server-flat-r3/lab: branch paneld on a prod-DB copy in `unshare -n -m`, read-only prod snapshot
  overlay; fronts: fork.188 dist / round 1 dist / round 3 dist (A; B and C = attribute flips) / round 2 dist (A0 control)),
  all six looks in one run from the same data: 120 shots, **447/447 checks**:
  - round-2 checks re-run (A = fork.188 except the accent bar, no empty-server divider, sticky / hover as fork.188, B = A
    without outline) — all pass;
  - A unchanged: round-3 build = round-2 build for every measured box, rect, line, frame, sticky pin, hover, overflow (56);
  - C: frame border 3 px on all 4 sides (A 1 px drawn), colour / fill / radius / margin / outer box = A, padding 2.5 px;
    every server / 外部节点 box, header, footer, pill, connector lines and rects = A; 地区 / 用户 header + 「收起」 footer
    + server grid = A; sticky server and 地区 / 用户 headers pin exactly where A's do (只看我的 + 全部用户, phone +
    desktop); hover = A; no overflow at 360 / 390 / 1440 (rows, page scroll width, frame inside the viewport); wings: no
    frame, C = A; no console errors except the panel's by-design `404 /api/v1/probe/host` (same on fork.188).
- Pixel diff (work/tools/pixdiff.cjs): A vs C — every changed pixel lies in the outermost frame band (0 outside, 16 shots),
  wings 0 changed pixels; A (round-3 build) vs A0 (round-2 build) — 19/20 shots pixel-identical, 1 shot 230 pixels in the
  crop's top 2 rows (outside the frame) off by 1/255 (render noise).
- Gallery http://104.145.236.29:8791/my-nodes-server-flat/ — 「第二轮」 rows now fork.188 | 第一轮 | A | B | C; all five
  re-shot from one snapshot so they compare 1:1 (previous page + round-2 PNGs in runs/my-nodes-server-flat-r3/gallery-bak/).
- Merge check vs the fork.189 branch (a6e5d7f9): `git merge-tree` clean.
- Lab DB copy, prod snapshot, lab JWT secret and paneld binary deleted after the shots.

## 第二轮 C — decisions / open

- Recommend C (outer layer thick, server thin, node white card = three layers apart; in dark mode A's 1 px region frame
  is barely visible). Code default stays A until the user picks; switch = `OUTER_FRAME = "thick"`.
- Open: B / C pick; the 全部用户 「以下服务器没有用户节点 · N 台」 line (kept on purpose in round 2).

## 第二轮 C — status

Built, not released (ships later with a batch). Not tagged, nothing written to prod, no OTA, no panel swap.

## Release — version C (fork.190)

User 11-30 TW after the gallery 「第二轮」: 「可以，这个 C 没什么问题。你安排一下发布吧。」 → ship **C**.
The 全部用户 「以下服务器没有用户节点 · N 台」 line was not answered → kept as built. Release doc = plan 349.

- [x] `OUTER_FRAME = "thick"` as the code default (C); `SERVER_OUTLINE` stays "thin"; nothing else
- [x] tsc + eslint + build on the switch commit
- [x] Merged into `maintenance/3.0.27-fork.190-my-nodes-flat` and released as 3.0.27-fork.190 (plan 349), prod swap 11-30 15:28 TW
