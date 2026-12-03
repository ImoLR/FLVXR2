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
  - while transitional (or up to 30 s after a grant save = kick): one silent re-read every 5 s
    (setTimeout chain, never two requests at once), slowed to 30 s if the same state lasts > 5 min;
    the kick (30 s) ends as soon as the transition shows, so a settled page stops right away;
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
- [x] Lab proof (copy of prod SQLite, faked transition): hint → 已就绪 / pill gone without reload,
      desktop + 390 px; network log: polling stops when settled, pauses when hidden
- [x] Gallery /root/mmwx-preview/leikwan-live-state/
- [x] Commit + push feature branch, CI green (47083827210 + push 2)
- [x] Release fork.200 after fork.199 is live (plan 375): live 12-03 18:47 TW, tag 3.0.27-fork.200 → 2ca229df

## Lab result (12-03, lab dir /root/flvx-workers/runs/leikwan-live-state-374/lab)
prod fork.198 paneld on a COPY of the prod SQLite inside `unshare -n -m` (no agents / DDNS / Cloudflare / TG);
new dist vs prod fork.198 dist side by side. 26/26 checks:
- A desktop, real 换主入口 via the dialog (lab grant/save): 「等入口域名改指」 0.2 s after save, 3 reads in
  10 s (kick); name answers (DB) → 已就绪 + 「到 HH:mm」 in 2.2 s; pill gone 1.6 s after grace end; 0 reads in
  the next 20 s; fork.198 stays stale throughout.
- B phone 390: 正在就绪 → hidden 15 s = 0 reads → visible = 1 read → 已就绪, then 0 reads; grace sequence
  same as A; the open card stays open.
- C user page (wings lab grant = concept) phone + desktop: notice 正在改指 → 已指向新入口 … 最晚 HH:mm → gone
  1.2–1.6 s after the end; 0 reads after.
- D open 换主入口 dialog: 入口域名 line flips to 已就绪 in 2.8 s, dialog stays open.
Gallery http://104.145.236.29:8791/leikwan-live-state/

Merged into fork.199 for release (plan 375): no conflict, gates + lab 26/26 again on the merged dist.
