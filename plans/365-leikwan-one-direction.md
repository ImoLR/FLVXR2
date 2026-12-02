# 365 — 利群汇聚 accordion: one tap = one direction (nothing above moves)

Base: `maintenance/3.0.27-fork.195-leikwan-land-tcp` (prod fork.195). Branch `feature/3.0.27-365-leikwan-one-direction`.
Build only — ships with 364 as fork.196 after the user OKs.

## Problem (user 12-02 ~19:30 TW, phone)
Row A (above) open → scroll down → tap B (opens) → scroll a little → tap B (closes). On the close tap B's body goes
(content below moves UP) **and** pending A above collapses with the same-frame scroll-back, so A's visible body
vanishes and everything above B's header slides DOWN. B's header has Δy 0, but two directions at once feel like a
page shift. Same on the open tap when A's body is still on screen.

## Cause
`closableNow` (tap path of `lk-accordion.ts`) closed a pending row above whenever its height fit in the scroll
offset (room to scroll back), and a pending row below whenever the page stayed long enough — even when that row's
open part was partly or fully on screen.

## Fix
In `closableNow`, a pending row closes on a tap only when its open part is **entirely off-screen**:
above → body bottom ≤ view top (plus the existing room check); below → body top ≥ view bottom (plus the existing
page-length check). Gone / unmounted rows still close at once. Anything visible stays pending and closes later via
option C (scroll stop, once off-screen — that path already used the off-screen rule) or a later tap.
Unchanged: tapping a pending row's own header closes it; 「去连接」 `show`; 355 bottom filler; other pages.

## Checklist
- [x] Worktree + branch from fork.195 maintenance branch
- [x] `closableNow`: off-screen rule for above + below; header comment (plan 365)
- [x] Confirm option-C scroll-stop path already uses the off-screen rule (`r.bottom <= view.top`, `r.top >= view.bottom`)
- [x] Gates: tsc 0; eslint on the changed file 0 (whole `src` 84 errors = identical on base, pre-existing); build ok
- [x] Lab (copy of prod SQLite, netns, prod fork.195 paneld): before (prod dist) vs after recordings phone 390 + desktop
- [x] Measurements: tapped header Δy = 0, above-moved = 0 after (non-zero before); A off-screen case; 353/355 regressions
- [x] Gallery `/root/mmwx-preview/leikwan-one-direction/`
- [x] Delete lab DB copy + secret
- [x] Commit + push, CI green (code bd29e3cf, CI Build Check 46885192529 success)
- [x] RELEASE-LEDGER row (待发布, frontend only, no DB, no OTA; ships with 364 as fork.196)
- [x] Memory `leikwan-accordion-defer-353` updated

## Results (lab, real prod-copy data; concept = page made longer where real data is too short)
Per tap: tapped header Δy / anything above it on screen moved (fork.195 → plan 365). Checks 43/43.
- Phone App, user sequence (A=广港 open → scroll → tap 福台 open): Δy 0 / above moved 108 px, 5 elements gone → Δy 0 / 0.
  Close tap: Δy 0 / 0 both (on fork.195 A was already closed by the open tap).
- Phone web: same as App (108 px → 0). Desktop (A=广港 → tap 广台): 162 px, 21 gone → 0.
- Concept long row (广台 12 forwards): 18 elements gone → 0.
- A entirely off-screen above: phone 0 → 0 (A closes silently). Desktop: left column 0, right column (entry / devices
  cards share the same scroller) shifts 162 px — identical on fork.195 (162 → 162), not changed here; left for the user.
- Option C scroll stop: A kept pending on the tap, closes 83 ms after the scroll stops, jump 0.
- Regression 353 (no room near top): Δy 0 both; desktop above 242 px → 0. 355 (close near bottom): Δy 0; above 108 → 0.
- Pending row below still visible: stays open on the tap (Δy 0 both).
Gallery: http://104.145.236.29:8791/leikwan-one-direction/ . Lab DB copy, jwt secret, lab dists/binary deleted.
