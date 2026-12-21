# 445 — 主页流量排行 总额 + 额度明细, admin read-only view of a user's TG pages

Owner 12-21 ~17:45 TW (design 「A + B 只读查看」, 「先看截图」): today the admin opens each user
in 用户管理 one by one to see total / entry-server / landing-server quota; only the user's own
TG 「我的状态」 shows it. Real case: khalilgao's Dmit Nathan per-server quota 100 G hit 100.3 G at
12-21 02:35 → his 2 Nathan forwards auto-paused, nowhere visible at a glance.
BUILD ONLY from `3.0.27-fork.224` (= prod), branch `feature/3.0.27-445-admin-user-view`;
no release, no prod writes, no bot calls. The fork number is picked at release (after fork.225).

## Design
### A. 主页 「流量排行」 (用户 view, ADD only)
- Ranking payload gets `quotas` (user id → account total + count of used-up server quotas)
  for every ranked user, from ONE batched read (`Repository.UserQuotaBriefs`: users + quota
  keys + pool keys + `serverTrafficOf`, a fixed number of queries for any number of users;
  candidates with a used-up quota are re-checked against the user's related servers so the
  marker never disagrees with the TG page).
- Row: after the window traffic a tinted pill 「总额 已用 / 总量」 (不限 when unlimited;
  amber ≥ 80 %, red ≥ 100 % + 已用完) and, when some server quota is used up, a red pill
  「N 台已用完」. Desktop: one fixed column at the row end. H5: its own line under the name
  (the slot server rows use for their role pills).
- Opening a user row: the per-server split stays as is; below it a 「额度」 block = the TG
  我的状态 data (总流量 used/total + 「x 天后重置」, 🚪 入口服务器, 🛬 落地服务器 each used/limit,
  red 「已用完」 + 「转发已暂停」) from one request (admin view status, the TG builder) and
  a button 「查看他的状态页」.

### B. Admin read-only view of a user's TG pages
- Backend (admin only, role 0; others 403): `POST /api/v1/tg/admin/view/status {userId}`,
  `POST /api/v1/tg/admin/view/lines {userId}`, `POST /api/v1/tg/admin/view/users`.
  Status/lines reuse `tgStatusCoreOf` / `tgLinesOf`; no JWT minted, nothing written, no TG
  link/pref touched, every line `diag=false` (诊断 never offered), no admin block.
- Frontend: `/tg?view=<id>` and `/tg/lines?view=<id>` render the same pages for that user
  with a top banner 「正在查看 <用户名>（只读）」 + 退出; hidden in view mode: 接收通知 switch,
  去绑定, 切换账号, 管理, 完整面板, 诊断 (复制订阅 stays). Tabs keep `?view=`.
- Entry points: TG Mini App admin tab 「查看用户」 → `/tg/users` (search, 最近查看 first, then
  by last activity; name + 总额 pill + red dot when a quota is used up); web: 主页 A2 button,
  用户管理 row button 「状态页」 (desktop) / row 「状态页」 (H5 card). Normal users: no new entry.
- Out of scope: full-panel impersonation / 以该用户身份登录.

## Tasks
- [x] repo: `UserQuotaBriefs` (batched) + `UserLastActiveDays`; ranking payload `quotas`
- [x] handler: /tg/admin/view/status|lines|users (admin only, read-only, diag off)
- [x] tests: admin-only 403, no writes / diag off, quota brief = TG builder numbers, batched
      (handler `TestTGAdminView` + contract `TestTelegramAdminViewContract`, SQLite + PG)
- [x] frontend A: ranking row pills (desktop + H5) + 额度 block + 查看他的状态页
- [x] frontend B: view mode on /tg + /tg/lines (banner, hidden actions, tab param), /tg/users picker,
      admin tab 「查看用户」, 用户管理 entry
- [x] gates: tsc 0, eslint 0 on changed files (user.tsx: same 7 errors / 12 warnings as fork.224),
      npm build, go vet, handler + repo + contract SQLite + PG (only pre-existing failures:
      TestTelegramPanelContract / TestTelegramNoticeContract fail identically on fork.224 —
      their expected bind greeting is stale since plan 442; CI does not run them)
- [x] lab on a prod DB copy: batched-query timing, screenshots → gallery /admin-user-view-445/
      (UserQuotaBriefs 26 users median 1.44 ms; TrafficRanking 5.86 ms; 60/60 browser checks)
- [x] push branch, CI green (code e06d0c68, CI 50785688780: agent / backend / frontend / PG contract
      all green), ledger row 445 「待发布」, summary.md (runs/admin-user-view-445/summary.md)

## Status
BUILT 12-21 (r1). Owner OK 12-21 ~21:15 TW with one change (r2, below); released as fork.226
(release doc plan 447). Panel only, no OTA, no DB change.

## r2 (owner 12-21 ~21:15 TW, rule h5-expand-row)
- [x] H5 ranking row: no extra 总额 line (row height = fork.225); tiny red dot after the name
  when 总额 or ≥ 1 server is used up (nothing for ≥ 80 %); the 总额 + 「N 台服务器已用完」
  tags at the top of the opened row's dialog (H5 only). Desktop unchanged. (09c24456)
- [x] lab shots 360 / 390 / desktop, 19/19 checks (list height 1488 px before = after) →
  gallery 「r2 手机」.

## Decisions on open details
- Row tags also show a red 「N 台服务器已用完」 (the owner's real case was a per-server quota,
  invisible in the account total); desktop: one fixed column at the row end (a row with both
  tags takes two lines), H5 (r2): no line, a tiny red dot; tags in the opened row.
- Picker order: 最近查看 (this device, ≤ 6) on top; then latest day with traffic, the same day
  used-up first, then most used. Red dot = total or any server used up.
- View mode keeps 复制订阅 and the 总流量 refresh; 通知 shows his state read-only (no switch).
- Entry in 用户管理: desktop row button 「状态页」 (amber), H5 card row 「状态页 只读查看 ›」.
- A used-up quota left on a server the user no longer has is not counted (matches his page):
  only users with a used-up candidate get their related servers read.
