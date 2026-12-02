# 364 — 利群换主入口宽限 24 h → 3 min + 订阅编辑页（手机 / App）整页滚动

Task `grace-sub-scroll-364` (coordinator 6dbf2d57, 12-02 TW), Claude xhigh, BUILD ONLY.
Base: `maintenance/3.0.27-fork.195-leikwan-land-tcp` @ 77c22269 (prod = fork.195).
Branch: `feature/3.0.27-364-grace-sub-scroll`, worktree `/root/projects/flvxx/flvxx-364`.
Release: fork.196 after the user OKs the screenshots (coordinator writes the release brief).

## A. 换主入口宽限 → fixed 3 minutes

User 12-02 ~19:20 TW: no admin setting, just short — 「两三分钟这样子它就自动换掉了」.

Before (plan 272/276): `lkEntryGrace = 24h`; the old 主入口 stays open until the owner pulls a
non-手机本地 sub with 利群 nodes or the grace runs out. The grace window itself is evaluated in
`newLKGen` (cutoff), but nothing pushes the 利群入口 hosts when it runs out except the 5-min full
loop, so the nft block of the old entry lands up to 5 min late; `ExpireLeiKwanGrantGrace`
(DB cleanup) only ran in the full loop.

Change:
- `lkEntryGrace = 3 * time.Minute` (fixed, no setting).
- 1-min light pass: after `leiKwanReconcileBlocks`, `leiKwanExpireGrace` — one cheap read
  (`HasExpiredLeiKwanGrantGrace`, LIMIT 1) per minute; only when a grace ran out: the UPDATE
  (`ExpireLeiKwanGrantGrace`), one log line, and every online 利群入口 host gets its sync now
  (shared `leiKwanPushEntryHosts`, same as the full loop). Worst case: old entry blocked
  ≈ 3–4 min after the change.
- Early end on a sub pull unchanged (手机本地 pulls still don't count).
- Wording: grant dialog 换主入口 notes, settings 「只开主入口」 help, backend log line,
  node-group 「宽限到」 label (time only), comments.

## B. 订阅编辑页 on phone / App: whole page scrolls

User 12-02 ~19:20 TW: the whole screen is fixed, only a thin strip at the bottom (节点列表)
scrolls. Wants the whole page to scroll; with the list in the middle of the screen it must be
big enough to pick nodes comfortably.

Before: H5 editor = full-screen modal (`overflow-hidden`), header + name + 客户端 + 利群入口 +
节点名 + tabs fixed at the top, list = `flex-1` own scroller → a thin strip on a phone.

Change (H5 / ≤768 px only; desktop wide modal unchanged):
- One scroll container for the whole editor body; only the tab bar (可选 / 已选 / 分流)
  sticks at the top and the 取消 / 保存 bar stays at the bottom; the title (返回 + 名称) and
  the settings scroll away (取消 at the bottom closes the editor too) — max room for the list.
- Lists (可选 / 已选 / 分流) render at natural height inside that one scroller — no nested
  scroll area, so a swipe anywhere moves the page (no Android WebView nested-scroll trap).
  Once scrolled, the list fills the whole screen between the sticky bars.
- Group headers in 可选 stay sticky (under the tab bar).
- Switching tabs while scrolled past the tab bar → the new tab's list starts at its top.
- Why natural height, not a ~70 dvh list box: a tall inner scroller under a page scroller is
  the nested-scroll trap (a swipe that starts on the list moves only the list; the page only
  moves from the strip above it). One scroller = every swipe moves the page.
- Files: `sub-link/editor.tsx` (H5 branch + list classes), `sub-link/routing.tsx`
  (RoutingPanel H5 list). Desktop (> 768 px) classes unchanged. 订阅源 / 外部节点 dialogs
  already use the modal's own inside-scroll — untouched.

## Results

- Lab (prod-DB copy, unshare -n, ports 19141–19143; admin's real sub 27 「利群汇聚」, 390×844):
  before the list strip was 362 px (App mode with 「利群入口」 row: 277 px) and a swipe on the
  upper half moved nothing; after, one 743 px scroller — a 160 px swipe on the settings moves
  the page, a 300 px swipe on the list fills the screen with the list (raw touch events).
  Desktop 1366 px editor pixel-identical (editor area). 720 px desktop window = H5 layout,
  mouse wheel scrolls the page.
- 换主入口 note (test user test-364 made via lab APIs): 「旧入口 百度云广州 保留到用户刷新任一订阅
  （最多 3 分钟），然后停用。」
- Gallery: http://104.145.236.29:8791/grace-sub-scroll/
- App repo (ImoLR/leikwan-local-bridge, panel flavor @ v1.0.11-panel e937557): no own copy of
  the 24 h grace text (only comments; the App shows the panel's web UI) — nothing to change.

## Checklist

- [x] A1 backend: `lkEntryGrace` 3 min, light-pass expiry + host push, log/comment wording
- [x] A2 frontend wording (grant-dialog, settings-modal, api comment)
- [x] A3 App repo grep for 24 小时 grace text
- [x] A4 tests: unit (light pass expiry, push, admin + 所有入口可用 unaffected) + contract (3 min)
- [x] B1 editor H5 one scroller (pool / selected / routing)
- [x] B2 lab panel on a prod DB copy + screenshots (before/after 390 px, App mode, desktop, 换主入口 text)
- [x] Gates: go vet, go test ./... (SQLite), PG contract if repo touched, tsc, eslint, build
- [x] Commit, push, CI green
- [x] RELEASE-LEDGER row (待发布), memories, summary

## Gates (12-02 20:12–20:49 TW)

- go vet ./... ok; SQLite `go test ./... -count=1` all ok (no flake this run);
  PostgreSQL (local 127.0.0.1:15471) `-p 1 -timeout 60m` handler 516 s / repo 592 s /
  contract 778 s ok.
- New unit tests: TestLeiKwanEntryGraceIsThreeMinutes, TestLeiKwanGraceLightPass,
  TestLeiKwanGraceSubPullEndsEarly; contract TestLeiKwanEntryLockSubContract (3 min),
  TestNodeGroupTabsContract (grace 30 s ago), TestLeiKwanPhoneLocalContract ok.
- Frontend: tsc 0, eslint 0 (changed files), build ok (31 s).
- CI 46878844592 on af0f79e6: Build Go Backend / PostgreSQL Contract / Frontend / Agent success.
- Code commit af0f79e6; ledger row 364 (待发布 → fork.196, panel only, no DB, no OTA, App unchanged).
- Release: fast-forward the fork.195 branch to this branch (base 77c22269). Plan 365 (other
  worker, same base) only touched lk-accordion.ts as of 20:15 TW — no overlapping files.

