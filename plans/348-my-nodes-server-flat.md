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
- [ ] Lab (prod-DB copy, netns, read-only prod snapshot overlay): fork.188 | round 1 | round 2 A | B shots + checks
- [ ] Gallery 「第二轮」 section on top of /root/mmwx-preview/my-nodes-server-flat/
- [ ] Commit, push, CI green
- [ ] Delete lab DB copy; summary
