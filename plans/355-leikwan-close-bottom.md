# 355 — 利群汇聚: closing an open row near the page bottom must not move it either (bottom filler)

User 12-02 (prod fork.192, phone): plan 353 「效果非常好」. New case: 「点当前这个折叠框，点完之后移动一下，然后再回来再点这个
折叠框把它收起来，又会发生位移… 能不能点回原本那个折叠框收回去的时候也同样定住在那个位置」.
Suspected cause (coordinator, from fork.192 `lk-accordion.ts`): closing a row by its own header (the open one, or a pending
one) removes its body BELOW the header → the page gets shorter; near the page bottom the new max scroll < current scroll →
the browser clamps → the tapped header jumps DOWN (bottom twin of 353's top clamp; keepElementAt cannot scroll past max).
Fix: 「页面底部补一段（同背景）」— a temporary, fully transparent extra bit at the end of the 利群 page (the page background
simply continues) that keeps the page long enough, shrinking as the user scrolls up.
Build + recordings only; release after the user OKs the gallery — as **fork.194** (12-02: fork.193 is taken by plan
357/358 flow-enforce-leak; merge this branch on top of fork.193 before that release). Frontend only, 利群汇聚 page only.
App unchanged.

Base: `maintenance/3.0.27-fork.192-leikwan-defer` @ 296ec333 (prod fork.192). Branch
`feature/3.0.27-355-leikwan-close-bottom`, worktree `/root/projects/flvxx/flvxx-355`.

## Tasks
- [x] Lab on a prod-DB copy (isolated, 353 scripts); reproduce the user's sequence on the fork.192 build, confirm the cause
- [x] Bottom filler in `lk-accordion.ts` (reserve before a close, post-commit clamp fallback, trim below the screen on
      scroll / resize / re-render, drop on tab switch + unmount), wired into every one-open list + single LkExpandCard rows
- [x] tsc + build + eslint (changed files)
- [x] Measurements: user sequence (open row again / pending row header), plain close near bottom (专线, 转发 card, 授权,
      入口机 tab), filler shrink while scrolling up (no on-screen movement, ends at 0), 353 cases re-run, desktop + phone + App
- [x] Regression 转发 / 隧道 / 落地 (bundle diff: only the 利群 chunk differs)
- [x] Recordings (before | after) case 1 + 3, table → gallery /leikwan-close-bottom/
- [x] Commit, push, CI green, ledger row 355 (待发布)
- [x] Delete lab DB copy + secrets; summary

### Round 2 (user addendum 12-02: 补的那段就用当前的背景图，看起来是页面接着往下)
- [x] Check the background really continues under 补的一段 and does not jump/rescale/seam at the tap: phone App + browser
      390×844 125 %, desktop 1366×800, light + dark, custom background off (prod: none) + on (「概念」 image), fork.192 vs branch
- [x] Fix inside 利群 scope only if it jumps / seams → not needed (proof below), no code change
- [x] Wording: 「页面底部补一段（同背景）」 / 「补的一段」 everywhere — code comments (leikwan.tsx, layout-parts.tsx, lk-accordion.ts), this doc, gallery,
      ledger row, summary
- [x] Gallery: clean before | after recordings of case 1 (no overlay) at the top + 同背景 screenshots (light / dark, phone App
      + desktop, custom background on / off) + pixel-compare table; round-1 measurement recordings moved below (v-c3 / v-dc3
      re-recorded with the new caption wording)
- [x] Merge `maintenance/3.0.27-fork.193-flow-enforce` (653d5796, fork.193 = prod) into this branch (no rebase / force-push),
      tsc + build + eslint, push, CI green; ledger row → base fork.193, release as fork.194 after the user OKs
- [x] User 12-02 「可以，你先发布上去吧」 → RELEASED as **3.0.27-fork.194** 12-02 17:13 TW (plan 360, task
      release-fork194-leikwan-355; prod read-only UI: user case Δy 0, was +130 phone / +266 desktop on fork.193)

## Notes
- Cause confirmed on the fork.192 build (lab, phone App 390×844 125 %, real data): 沪日 open → near bottom → 福台
  (沪日 pending) → down to the end → back 40 px → tap 福台 again: 福台's body (166 px) goes, max 288 → 122 < scroll 248,
  the browser clamps to 122 (then 353 closes the pending 沪日 with its scroll-back → 14): 福台 header **+126 px**
  (down). Tapping the pending 沪日's header there: **+68**. Plain: 京德 open → page end → tap 京德: **+86**. The body below the header goes, the page gets shorter than the scroll position, the browser clamps.
- Mechanism (`lk-accordion.ts`, module-level, one filler per page): `<LkBottomFiller/>` (layout-parts) = a transparent div
  (no background / border / text) at the end of the 利群 page (`pages/leikwan.tsx`, outside any space-y container → 0 px, no layout change at height 0).
  `roomBelow(head, h)` runs in the tap handler right before a row closes by its own header (the open row, a pending
  row, a single LkExpandCard like 套餐流量): need = h − (max − scroll) of the row's scroller (window on phone / App,
  `<main>` on desktop, conservative viewport = viewOf); if > 0 the filler grows by it before the render → no clamp.
  `holdAt` (replaces keepElementAt in the accordion's layout effects + the single-card keep hook `useLkKeep`) is the
  safety net: if the header still drifted down and the scroller has no room, the filler grows and the same-frame
  scroll restores it. `trimLkFiller` drops only the filler part below the visible area (and never more than max −
  scroll): on scroll (window capture listener, passive), resize, after every accordion render and every admin / user
  view render (data reload); at scroll 0 it drops all. `dropLkFiller` on a tab switch; the ref callback drops it on
  unmount (route change). Listeners only while the filler > 0. Pending-row rules of 353 unchanged (the filler counts
  as room for "below" closes, like real content). Works the same for LK_CLOSE_PENDING_ON_SCROLL_STOP true / false.
- Desktop real data never hits it: the right column (授权 / 入口机 …) makes `<main>` ~2.6k px tall, the 专线 list is in
  the upper part, so at the page end no 专线 header is on screen. Desktop cases use a concept (right column hidden).
- Bundle: local base build (296ec333) vs this branch, hashes stripped and preload lists order-insensitive → only the
  利群 page chunk differs (index / dashboard differ only in `__vite__mapDeps` index order). The prod dist (CI build) is
  the "before" for behaviour; chunk names differ from local builds because of the dependency tree.
- Short pages held up by a min-height (授权 tab on 390×844, user view, 412×915): the filler can be larger than the old
  jump (e.g. 155 px where fork.192 did not move at all), but it only lies where the page has no content anyway and the page
  cannot scroll past the old position (checked: max − scroll ≤ 1 after every close with a filler). A post-render
  "settle" was tried and dropped: max − scroll cannot see the min-height slack, so it never cut anything.
- Trim is strict (only the part below the visible area, per the brief): after opening another row with a filler
  present, the rest of the filler stays at the very end until the user scrolls up past it (lab: 126 → 112 px left,
  then 0 on the way up). At the top of the page it goes completely (nothing after it but the layout's bottom padding).

## Results (12-02 15:52–16:11 TW)
Lab = 353 scripts (`runs/leikwan-close-bottom-355/lab`, `s355.cjs` new scenarios, `shots.cjs` = the 353 suite): the
fork.192 prod binary on a COPY of the prod DB in `unshare -n -m` (no outbound), before = fork.192 dist (prod container
copy), after = this branch (local build of 12cac4ff). Δ = tapped header top before tap → settled (+ = down); every rAF
frame sampled, max deviation 0 for every new tap. Checks: 355 real 88/88, user (concept) 3/3, option B build 27/27;
353 suite re-run real 51/51, long (concept) 10/10, user (concept) 2/2; page errors 0.

| case | fork.192 Δ | 355 Δ | 补的一段 px |
|---|---|---|---|
| App 390×844 125 %: 福台 open → end → back 40 → tap 福台 (user's case) | +126 | 0 | 126 |
| same, tap the pending 沪日's header | +68 | 0 | 68 |
| browser mode: same two | +126 / +68 | 0 / 0 | 126 / 68 |
| 412×915: same two | +126 / +68 | 0 / 0 | 126 / 68 |
| 100 %: same two | +104 / +46 | 0 / 0 | 104 / 46 |
| 375×667 (SE): user's case | +126 | 0 | 126 |
| end of page: 京德 (390 / 412 / 375 / browser) | +86 / +21 / +86 / +86 | 0 | 86 |
| 转发 card (福台's last) at the end (App / browser / 375) | +279 | 0 | 279 |
| 专线 福台 with an open card | +445 (100 %: +377) | 0 | 445 (401) |
| 授权 last user (390: page shorter than the screen / 375) | 0 / +132 | 0 / 0 | 155 / 155 |
| 入口机 tab, last 利群在线设备 row (390 / 375) | +159 | 0 | 159 |
| 入口机 tab, last 入口机 near the top (not the page end) | 0 | 0 | 0 |
| single card 套餐流量 | +63 | 0 | 63 |
| user view (concept: wings 2 rules), last card | +107 | 0 | 243 |
| desktop 1366×800 (concept: right column hidden): 福台 / 京德 | +301 / +131 | 0 / 0 | 301 / 131 |

Scrolling up after the user's case (wheel steps, every frame): content position inside the page drift 0, 0 trims that
clamp the scroll (MutationObserver on the filler vs the scroll position at that scroll event), 补的一段 only shrinks,
126 → 0 (phone, App + browser) / 301 → 0 in 20 steps (desktop); then down to the end again: filler 0, scroll = max =
fork.192's natural end (858 px page). Opening another row after the close: Δ 0, 补的一段 126 → 112 at once. Tab switch:
126 → 0. Option B (constant false, separate build): same Δ 0 everywhere. Regression 转发 / 隧道 / 落地: same end
positions, same glide/still (353 suite reg checks); bundle: only the 利群 page chunk differs.
Gallery: http://104.145.236.29:8791/leikwan-close-bottom/ (recordings v-u1, v-u2, v-c3, v-dc3; 3-shot taps; tables).

## Round 2 results (12-02 16:15–16:40 TW): 补的一段 = 同背景
Lab = `runs/leikwan-close-bottom-355-r2/lab` (fork.193 prod binary on a new read-only COPY of the prod DB, `unshare -n`;
before = fork.192 dist, after = this branch; `bg355.cjs`). Prod has no custom background (`vite_config.app_bg_image`
unset) → the custom-background runs use a made-up picture (「概念」). Method: the user's case 1 up to the second 福台 tap;
screenshots before and after the tap, each as shown and "background only" (every child of the layout shell
`visibility:hidden`; the shell's own background and its ::before/::after stay). Checks 62/62, page errors 0.

| layout (light + dark, custom bg off + on) | fork.192 Δ | 355 Δ | 补的一段 | background before → after the tap (max channel diff /255, px > 2) | hide 补的一段 → pixels changed |
|---|---|---|---|---|---|
| phone App 390×844 125 % | +126 | 0 | 126 | 1, 0 px | 0 |
| phone browser 390×844 125 % | +126 | 0 | 126 | 1, 0 px | 0 |
| desktop 1366×800 (concept: right column hidden) | +280 | 0 | 280 | 0, 0 px | 0 |

- Background behind the tapped row: max 1 (phone) / 0 (desktop). Background where 补的一段 now is vs the same screen
  area before the tap: max 1 / 0. Old page-end line ± 6 px: 0 → no seam. 补的一段 computed style: transparent, no
  border / shadow / text / children; hiding it changes 0 pixels → it paints nothing, the page background shows through.
- Why it cannot jump: phone (H5 layout) shell = `.flvx-mobile-shell`, its background = two `position: fixed` layers
  (viewport-sized gradients + grid, independent of page height) + a faint top→bottom gradient on the shell itself (the
  only height-dependent part: ≤ 1/255 for +126 px). The brief's suspected rule `.flvx-has-custom-bg .flvx-h5-shell`
  (`background-size: cover` by the shell height) targets a class no component renders any more (dead CSS). Desktop:
  shell `h-screen` with `background-attachment: fixed`, content scrolls in `<main>`; 补的一段 only lengthens `<main>`'s
  scroll range → 0 change.
- So no code change (brief: "if no jump/seam exists, change nothing and show the proof"). Comment-only edits; the build is
  byte-identical to round 1 except the build id → round-1 355 / 353 / regression results still apply.
- Side finding (not in scope, not changed): on phones the custom background image is never shown — later
  `.flvx-mobile-shell::before/::after` rules in globals.css (one with `!important`) replace the image layer with
  gradients. Same on fork.192, every page; desktop shows it.
- Merge of fork.193 (`maintenance/3.0.27-fork.193-flow-enforce` @ 653d5796): clean, no conflicts; diff vs fork.193 =
  only the 355 files (plan doc + 5 利群 frontend files).
- CI after the merge + round-2 commit (037fb43b): 46842859659 green (Go backend, PostgreSQL contract, agent, frontend).
- Gallery: http://104.145.236.29:8791/leikwan-close-bottom/ — top: clean recordings (phone App light / dark, desktop with
  a concept background), 同背景 screenshots with an outside bracket marking 补的一段, the pixel table and proof images.
