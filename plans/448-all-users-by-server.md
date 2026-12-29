# Plan 448 — 我的节点「全部用户」加「按服务器」排列（BUILD ONLY）

Owner 12-29 (voice): admin 「我的节点」 → 「全部用户」 today = 用户 → 服务器 → 节点.
Add a second arrangement **按服务器** = 服务器 → 该服务器上的用户 → 他在这台服务器上的节点,
switched by a 「按用户 | 按服务器」 toggle. Admin only, 全部用户 only; 只看我的 and normal
users unchanged. Frontend only, built from data the page already loads (no API, no extra
requests, no polling). ADD only — 按用户 stays pixel-identical except the new toggle.

Branch `feature/3.0.27-448-all-users-by-server` from `maintenance/3.0.27-fork.226-admin-user-view`
(= prod fork.226 @ 7dd7532e). Worktree /root/projects/flvxx/wt-448. Build + gallery only;
release waits for the owner's OK on the shots.

## Design

- Toggle 「按用户 | 按服务器」 (segmented, icons 👥 / 🖥) only in 全部用户: desktop next to
  只看我的/全部用户, phone on its own full-width row under the toolbar. Default 按用户; choice
  kept per browser (`localStorage` `flvx.mytree.allArrange`, try/catch). 只看我的 stays the
  default on every visit.
- 按服务器 tree (two existing lk-accordion levels, one open per level, no glide):
  - top = server boxes (same box + server header as today: flag · name · status · ⚠ · 「⋯」,
    info chips, 出口 chip), sorted 地区 → name (only 2 accordion levels exist → flat list,
    the 地区 shows as the flag on the row, no 地区 layer). The user rows sit right under the
    open box header (no indent, no line from the box chevron — like a 用户 frame holds its
    servers in 按用户), so phones keep the 按用户 width for node rows. The owner-specific parts move to the
    user rows: no 「＋节点」 on the server row; row ④ = a summary chip
    「N 个用户 · M 个节点 · 已用 X GB」 + red 「N 人已用完」 when any. ⚠ = the server's own
    reasons + every user's node problems + one line per user at ≥ 80 % of their quota
    (「查看节点」 jumps to that user's node).
  - mid = user rows inside an open server (user-tone header like the 全部用户 user row:
    avatar · name · 「N 个节点」 · 管理员 · ⚠ · red 「已用完」 · slots / 「＋节点」 for the
    signed-in admin) + that user's traffic chip on THIS server (caps
    `userId:kind:refId`, same 「已用 U / 总 L GB」 + colours as 按用户). Desktop = one line
    (chip right of the name, chips aligned); phones = chip on a 2nd line and no 「N 个节点」
    text when the slots pill is there (the pips show it; keeps the name readable at 360 px). Sort: red problems
    (incl. 已用完) first, then amber, then like 按用户 (me → admins → name).
  - open user → the same node cards / phone rows as 按用户 (children, fold, copy, actions).
  - 外部节点 (not on any landing server): one indigo 「外部节点」 group at the end → 用户 →
    cards (「管理」 only on the signed-in admin's own).
  - servers nobody has a node on (incl. chain-only exits): one-line rows below, same as 按用户
    (「以下服务器没有用户节点 · N 台」).
- Search, `?focus=`, `?server=`, ⚠ 查看, glow, 设置-saved reopen work in both arrangements
  (按服务器 focus = open server → user → ring node / forward).

## Tasks

- [x] 1. `groupTreeByServer` + keys in `pages/landing/my-tree-server.tsx`
- [x] 2. landing.tsx: arrangement state + toggle (desktop inline, phone row), localStorage
- [x] 3. landing.tsx: 按服务器 render (server box variant, user rows, 外部节点 group, bare rows)
- [x] 4. landing.tsx: focus / search / ⚠ / 设置-saved paths for 按服务器
- [x] 5. CSS (additive, scoped to new classes) for the user rows
- [x] 6. Gates: tsc 0, eslint 0 on changed files, npm build ok
- [x] 7. Lab panel on a fresh copy of the prod DB (no agents/DDNS/TG/share jobs), shots
      desktop + H5 390 light, one dark, one 360; 改前 vs 改后 按用户 pixel compare
- [x] 8. Gallery /root/mmwx-preview/all-users-by-server-448/ (captions 简体, newest on top)
- [x] 9. Commit, push, CI green (52470557678); ledger row 448 「待发布」
- [x] 10. Delete lab + DB copy (reviewer removed the leftover lab dir 12-29); summary.md

## Results (round 1)

- Gates: tsc 0, eslint 0 (landing.tsx, my-tree-server.tsx), `npm run build` ok.
- Lab: fork.226 paneld (from the prod image) + fork.226 dist (改前) + branch dist (改后) on a
  read-only copy of the prod SQLite DB, inside `unshare -n` (no network). Lab-only data: umrrr's
  马年 limit 230 GB (已用完), ns-halifa 175 GB (84 %), set through the lab API.
- 按用户 改前 vs 改后: desktop list 0 px diff (collapsed + ken opened); phone 0 px diff with the new
  toggle row hidden (with it shown, the list sits 44 px lower over the gradient background).
- Gallery: /root/mmwx-preview/all-users-by-server-448/ (39 shots).

## Notes

- Release later = panel only (frontend), no DB change, no OTA.
