# 353 — 利群汇聚: tapped 专线 never moves, even near the page top (deferred collapse, option C)

User 11-30 ~21:30 TW (prod fork.191, phone): open 利群·沪日 (or 广台), scroll down near the bottom of it, tap the next 专线
(福台) → the tapped header still jumps up. Plan 351 compensates the collapse of the open group above by scrolling back, but
when the collapsing group is taller than the scroll offset (S < H_A) the page tops out at 0 and the row moves up by H_A − S.
User picked **option C**: in that case keep A open ("pending close"), open B; close A silently later at a scroll stop once
A's open content is entirely off-screen (same-frame compensation). Build + screenshots only; release as fork.192 after the
user OKs the gallery. Frontend only, 利群汇聚 page only (shared hooks / other pages unchanged). App unchanged.

Base: `maintenance/3.0.27-fork.191-leikwan-350-351` @ 0b51801b (prod fork.191). Branch
`feature/3.0.27-353-leikwan-accordion-defer`, worktree `/root/projects/flvxx/flvxx-353`.

## Tasks
- [x] 利群-local hook `useLkAccordion` (one-open list + pending closes, room check, scroll-stop close, option-B constant)
- [x] 专线 groups: desktop (`<main>` scroller) + phone/App (window) use it; 「专线」 button preselect = last tapped
- [x] LkExpandCard lists: 转发 cards (admin phone + user view), 授权, 入口机 (incl. 手机本地, 「去连接」 jump), 利群在线设备
- [x] tsc + build + eslint (changed files)
- [x] Lab on a prod-DB copy (isolated, 351 scripts), before = fork.191 build, after = this branch
- [x] Measurements: user case (沪日/广台 → 福台 near bottom), 351 clamp cases, scroll-stop close, scroll-up, desktop, regression
- [x] Recordings (before | after) + 3-shot sequences + table → gallery /leikwan-accordion-defer/
- [x] Commit, push, CI green, ledger row 353 (待发布)
- [x] Delete lab DB copy + secrets; summary
- [x] Released 11-30 23:28 TW as 3.0.27-fork.192 (user 「没什么问题，发布吧」; release doc plan 354)

## Notes
- Mechanism (`pages/leikwan/panel/lk-accordion.ts`, `useLkAccordion(keys?)`): state = `open` (the last tapped row) +
  `pending` (rows still shown open whose close was deferred). A tap renders first with every other open row kept open
  (nothing above the tapped row changes); a layout effect (before paint) then closes what can close without moving it:
  rows ABOVE while their total collapse ≤ the scroller's scroll offset (then the 351 same-frame scroll-back), rows BELOW
  while their total collapse ≤ the room below the viewport (else the browser would clamp the scroll and the row would move
  down). The rest stay pending. Rows not in the DOM (closed 专线, other tab) close at once. Exact collapse heights: the
  body (`[data-group-body]` / `[data-expand-body]`) minus what the closed row shows instead (desktop 专线 summary, kept as
  an invisible out-of-flow twin `[data-group-closed]` while open).
- Option C (`LK_CLOSE_PENDING_ON_SCROLL_STOP = true`): while something is pending — and only then — listeners on the
  scroller (desktop `<main>` / window): `scroll` (150 ms debounce), `scrollend` (+80 ms settle: wheel notches fire
  scrollend between notches), touchstart/end/cancel + mousedown/up (no close while a finger / button is down). At the stop:
  pending rows whose open part is entirely above the visible area close and the page scrolls back by the measured shift of
  the lowest closing row in the same task (`flushSync` + `scrollBy` instant, no paint between); rows entirely below close
  only if the page stays long enough. Option B = set the constant to false (no listeners; pending until the next tap).
- Explicit closes: tapping a pending row's own header closes it (351 keep-in-place, clamp allowed); tapping the open row
  closes it, and pending rows get the same room check. 「专线」 picker preselect = `open` (last tapped). 「去连接」 →
  `show(-1)`: only 手机本地 open, nothing pending (it scrolls into view itself).
- Scope: only 利群汇聚 files (admin-page, layout-parts LkExpandCard `onTap`, phone-entry PhoneHostRow, user-page,
  usage-parts devices). `useExpandOne` (components/expand-row), `use-keep-in-place`, `group-accordion` unchanged;
  LkExpandCard without `onTap` (套餐流量 single row) = 351 behaviour.

## Results (round 2, 11-30 22:20–22:45 TW)
Lab = round-1 scripts (`runs/leikwan-accordion-defer-353/lab`): lab paneld on a COPY of the prod DB in `unshare -n -m`
(no outbound), base = fork.191 dist (prod container copy), new = this branch (rebuilt from b521000e — round 1's dist-new
predated the last lk-accordion.ts edit). Phone 390×844 125 % App (mock bridge) + browser mode, 412×915, 100 %, desktop
1366×800. Δ = tapped header top, before tap → settled; every rAF frame sampled (max deviation also 0 for every `new` tap).
Checks: real 51/51, long (concept: 广台 +10 cloned forwards) 10/10, user (concept: wings owns 2 rules) 2/2, page errors 0.

| case | before Δ | after Δ |
|---|---|---|
| App: 沪日 open → near bottom → 福台 (user's case) | −46 | 0 (沪日 pending) |
| App: 广台 → 福台 / 沪日 + card → 福台 | −46 / −46 | 0 / 0 |
| browser mode: same three | −46 ×3 | 0 ×3 |
| 412×915: 沪日 → 福台 (near bottom / at bottom) | −108 / −57 | 0 / 0 |
| 100 %: 沪日 → 福台 / 广港 → 沪日 / 广台+card → 福台 | −76 / −95 / −16 | 0 / 0 / 0 |
| 351 clamp: 广港 → 沪日 / 广港+card → 沪日 (App + browser) | −65 / −245 | 0 / 0 |
| nested 转发 card → card at top / 入口机 手机本地 → next / 授权 1 → 2 | −60 / −313 / −163 | 0 / 0 / 0 |
| user view (concept) card → card | −128 | 0 |
| desktop: 广台 open, 福台 near screen bottom → 福台 | −13 | 0 |
| 351 room cases (s1–s5, s7, desktop s1/s2/s2c/s7, long desktop) | 0 | 0 |

Scroll after the tap: up 200 px → 沪日 stays open, max frame step 0; then 广台 → 福台 closes, 沪日 stays (page at top),
广台 Δ 0; tap 沪日 itself → closes, Δ 0. Down, real phone data → page too short for 沪日 to leave the screen → stays open
until the next tap (B-like). Down, desktop real (`<main>`) → 广台 closes 83–100 ms after the stop, on-screen row Δ 0
(scroll 1061 → 693 same frame). Down, phone concept → closes 83 ms after the stop, Δ 0; finger held → still open after
0.7 s, closes after release, Δ 0. Regression 转发 / 隧道 / 落地 (phone + desktop): same end position, glide vs still the
same; mid-glide samples jitter run to run (same base build twice: −166 vs −218 at 0.1 s). Bundle compare (chunk-hash
names normalised): only `leikwan.js` differs (+ `site.js` = version string). Gallery
http://104.145.236.29:8791/leikwan-accordion-defer/ (recordings before | after first). Lab DB copies + jwt.secret deleted.
