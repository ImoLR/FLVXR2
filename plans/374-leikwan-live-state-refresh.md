# 374 — 利群页面「正在改指 / 旧入口保留中」自动刷新

User 12-03 ~18:05 TW: after 换主入口 on 利群汇聚 the yellow hints (入口域名 「正在改指到新入口」 /
「正在就绪」, 「旧入口 X 保留中 · 等入口域名改指 / 到 HH:mm / 最晚 …」, the amber grace notice)
stay until the page is reloaded. Approved: **auto refresh only, no new visuals**, then release
(fork.200, after 372's fork.199).

## Cause
The 利群 pages read grants / rules once (mount + pull-to-refresh). The backend flips the state
within seconds (re-point → DNS answers → `entry_dns_wait` 0; grace ends 3 min later), but nothing
re-reads it. Only timer on the page: the 2-min 套餐流量 card.

## Design (frontend only)
- New hook `useLkLiveRefresh` (`vite-frontend/src/pages/leikwan/panel/live-state.ts`):
  - transitional = any grant with `grace`, or `entryDomain.state` `pending` / ready+`repointing`;
  - while transitional (or 60 s after a grant save = kick): one silent re-read every 5 s
    (setTimeout chain, never two requests at once), slowed to 30 s if the same state lasts > 5 min;
  - one exact re-read 1.5 s after the earliest `grace.until`;
  - stops when settled; paused while the tab is hidden, one read on visible.
- Admin 利群汇聚: re-reads `leikwan/grant/list` only (DB/panel memory, no vendor call) → grant
  cards, 授权 tab desktop + H5, the admin's own grace notice; the open grant dialog shows the live
  grant's 入口域名 line (its form state is not reset).
- User page: re-reads `leikwan-rule/list` (own rules; the only call carrying the user's grant).
- No loading flag, no toast, no re-mount (same keys) → lk-accordion Δy rules unchanged.

## Tasks
- [x] Investigate (cause, which calls carry `grace` / `entryDomain`, cost)
- [x] Hook `live-state.ts`
- [x] Admin page wiring (grants re-read, kick after save, dialog live grant)
- [x] User page wiring
- [x] Gates: tsc 0, eslint 0 on changed files, npm build ok
- [ ] Lab proof (copy of prod SQLite, faked transition): hint → 已就绪 / pill gone without reload,
      desktop + 390 px; network log: polling stops when settled, pauses when hidden
- [ ] Gallery /root/mmwx-preview/leikwan-live-state/
- [ ] Commit + push feature branch, CI green
- [ ] Release fork.200 after fork.199 is live (plan 375)
