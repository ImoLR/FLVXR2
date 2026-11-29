# 339 — 我的节点 v3: flat region layer, one server card, info vs warnings

User 2026-11-29 evening TW, after comparing V0 fork.179 / V1 fork.180–181 / V2 round 1 / V3 fork.185
(gallery :8791/my-nodes-compare/): region → server without indent / lines, one server card style for servers
with and without nodes, chips = information only, warnings behind ONE ⚠ per server, fewer small icon boxes,
a smaller 「＋ 节点」, 强制 IPv4 not blue; addendum (item 10): every server card has the same 4 rows — header /
info chips / 「出口：…」 / 「N 个节点 · 已用 X GB」; 11 转发页 「复制一条」 → 「复制」; 12 订阅 bar on 我的节点;
13 QR on every forward / chain child row (split pill 「复制链接 | ▦」).

Branch `feature/3.0.27-339-my-nodes-v3` from `maintenance/3.0.27-fork.185-my-nodes-v2` @ 20591a00 (= prod
fork.185). Build + screenshots only — no release, no tag, no prod write. User approves the screenshots first.

## Checklist

- [x] 1. Region (and admin 全部用户 用户) → server: no indent, no connector lines, no line from the region
      chevron; region header / accordion / 「收起 · 地区」 footer unchanged. Server → node → forward keeps its
      tree line.
- [x] 2. One server card for servers with and without nodes (same frame, same 4 rows). Empty server: row 4
      「还没有节点」, no chevron (a spacer keeps names aligned), not expandable. Order kept (with nodes first);
      「以下服务器还没有节点」 divider decision recorded in the report.
- [x] 3. Row 4 = ONE small text line 「N 个节点 · 已用 X GB」 (the viewer's own nodes on that server, billed). A
      user with a traffic cap on that server (POST /traffic/servers, users only) gets 「已用 U / L GB」 instead.
      Explain V1 「已用」 vs 「计费流量」 in the report.
- [x] 4. Row 2 chips = info only: 妙妙屋共享 (admin, shared only) / 链式 · N (admin, chain-only), 「双向 · 1×」
      (always), 「协议 · N ⌄」 (one count chip, tap lists them; 1 protocol = its name).
- [x] 5. 出站 pill not blue: one colour family (WCAG AA light + dark) for 强制 IPv4 / 强制 IPv6 / WARP / 代理 …;
      直连 = the quiet member of the same family. Every EgressPill on the page follows.
- [x] 10. Row 3 = own line 「出口：<pill>」 on every server card (直连 too), server's real default outbound; all
      of the viewer's nodes there chained to the same 外部节点 → 「出口：链式代理 → X」 (orange, failed red).
      Node card keeps its own 「出口：X」 / 「链式代理 → X」 when it differs.
- [x] 6. Warnings out of the chip line: ONE ⚠ per server right of the status pill → popover listing every
      warning (admin attention reasons, Core 待升级 waiting, 妙妙屋 sync / notice / 共享暂不可用, node problems,
      server 可用至 soon, user traffic cap ≥ 90 %, 扫描禁用 create block) with its text and jump/action (去设置 /
      共享详情 / 查看节点). No ⚠ after the name, no ⚠ corner on 设置. Region / user header: one aggregated ⚠
      with count, nothing else. Admin-only warnings stay admin-only.
- [x] 7. At most one small icon box per server: one 「⋯」 menu = server facts (详情) + 设置 / 共享详情 / 删除 (admin).
- [x] 8. 「＋ 节点」 = compact solid green pill top-right of the header (clearly above the node row's light round ＋);
      blocked = grey 🔒 + short reason that fits a 360 px phone (fixes the fork.185 「不能创建 · 共享暂不可用」
      overflow); tap = full reason.
- [x] 11. 转发 page: 「复制一条」 → 「复制」 (desktop, phone, card view); tooltip 「复制（新建一条相同设置的转发）」.
- [x] 12. 订阅 bar under the 我的节点 title (users + admin 只看我的; hidden in 全部用户 and when 订阅 is off):
      has subs → 「推荐用订阅…」 + 复制订阅 + 二维码 (several → picker); none → 「创建订阅 ›」 → /sub. Reuses
      /sub/list + the sub page QR dialog look; no backend change.
- [x] 13. Forward / 线路机加速 / 端口转发 child rows: split pill 「复制链接 | ▦」; ▦ opens the node-link dialog
      titled 「二维码 · 名称」 with the QR open. Same on phone. 转发 page rows unchanged.
- [x] 9. Everything else of fork.185 unchanged (node cards, forwards, chain rows, focus ring, admin 删除, search,
      只看我的 / 全部用户, no rename).
- [x] G1. Gates: tsc, eslint on changed files, npm run build; backend untouched unless needed.
- [x] G2. Lab on a copy of the prod DB (netns, no agents) + read-only prod overlay; shots phone 390 first, desktop,
      light + dark: ① regions collapsed ② region open, servers collapsed (with + without nodes) ③ server expanded
      ④ ⚠ popover ⑤ 协议 · N popover ⑥ ⋯ menu ⑦ create normal + blocked ⑧ 订阅 bar (with / without)
      ⑨ forward child QR ⑩ 转发页 「复制」; fork.185 vs new crops; 360 px long name.
      Gallery /root/mmwx-preview/my-nodes-v3/. Lab DB copy deleted.
- [x] G3. Commit, push, CI green; summary /root/flvx-workers/runs/my-nodes-v3/summary.md.

### Round 2 (addendum 1, user ~17:40 TW)

- [x] 14. Whole card = tap target: anywhere on a server card (rows 1–4) toggles it; node card (desktop) / node
      row (phone) anywhere toggles its existing fold; region + 全部用户 user headers whole bar. Own-action
      elements opt out (协议 · N, ⚠ + popover, ⋯ + items, ＋ 节点 / 🔒 reason, 复制链接 | ▦, node ＋, QR dialog,
      links, text selection, portals). One onClick on the card root, Enter/Space on the focusable toggle,
      aria-expanded, pointer cursor; empty servers stay static; the open children area never toggles the server.
- [x] R2-G. Gates (tsc, eslint changed files, build), lab shots (tap rows / node lower part / popover no-bubble
      / desktop pair) + automated tap check, gallery index, commit, push, CI green, summary
      /root/flvx-workers/runs/my-nodes-v3-r2/summary.md.

### Round 3 (user feedback 11-29 night TW: 「整体就不要老有那些小字出来」 — chips / controls only)

- [x] 15. 「＋ 节点」 carries the viewer's slots on this server (used / per-user cap; pips ≤ 5, else 「n/m」);
      full = striking solid amber 「已满 n/n」 (tap = 🔒 reason); 停用 / 扫描禁用 / 共享暂停 / 已到期 = a
      deliberate rose look with 🔒 + reason (not grey); total-cap full = 「总数已满」. 全部用户: other users'
      cards show that user's slots read-only (the button creates for the admin, so only on the admin's own).
      Gallery: option A (pips in the button) vs option B (split 「＋ 节点 | 1/3」), recommend one.
- [x] 16. Row ④ small text gone; node count = slots, traffic = the bar; empty card = 0 used slots + no chevron.
- [x] 17. 出口 = ONE chip, icon first: 「[icon] 出口：强制 IPv4」 (直连 / WARP / 指定 IP / 链式代理 → X orange,
      failed red); own row on phones, identical rows on every card.
- [x] 18. Traffic element 「已用 X GB / 总 Y GB」 + thin bar (normal → amber ≥ 80 % → red ≥ 95 %, quota-watch
      steps), fixed size; cap = the counter enforcement uses (user_server_quota per-server limit / 每人默认限额,
      or the 流量池 when it binds tighter, labelled 「流量池」); no cap → 「已用 X GB · 不限」 + empty track.
      Users: /traffic/servers (+ pool fields); admin 全部用户: per user's numbers (new admin read).
      ⚠ thresholds follow the bar (≥ 80 % warn, ≥ 95 % error).
- [x] 19. Open region / user section = one rounded frame in the region colour (header + cards + 「收起」
      footer), light tint; collapsed keeps the pill; dark mode contrast.
- [x] 20. Rounds 1–2 kept (⚠ popover, ⋯, 协议 · N, 订阅 bar, 复制链接 | ▦, whole-card tap, 转发页 「复制」).
- [x] R3-G. Gates: tsc, eslint changed files, build; go test (repo + handler) + contract; lab on a prod DB
      copy (rare states forced in the copy, labelled); gallery section 「第三轮」 (①–⑧ + r2 ↔ r3 crop);
      lab copy deleted; commit, push, CI green; summary /root/flvx-workers/runs/my-nodes-v3-r3/summary.md.

### Round 4 (user 11-29 night TW: 「可以，差不多了」 — last polish, release approved after this round)

- [x] 21. Swap chip colours: 出口 family (强制 IPv4 / IPv6 / 指定 IP / WARP / 代理) = solid purple #8200db,
      white text (7.07:1 light + dark); 直连 = quiet tinted purple + ring (#6e11b0 ink, dark #e9d4ff);
      双向 / 单向 · N× = new tone 「petrol」 = tinted #007595 family (#005f78 ink ≈ 5.7:1 on the card, dark
      #a2f4fd on cyan-400/15 ≈ 9.3:1). 链式代理 orange / failed red unchanged. Same classes everywhere
      (EgressPill: server card, node card override, phone node detail; ServerInfoChips: all views).
- [x] 22. Slot pips → a vertical meter (battery look) at the right edge inside 「＋ 节点」: one short bar per
      slot, column-reverse (filled from the bottom = used), outline = free, faint = held by the total cap;
      ≤ 3 slots 10×3 px bars (phone 8×3), 4–5 slots 2 px bars; button stays 28 px. > 5 slots → 「n/m」.
      Full = amber 「🔒 已满 3/3」 as round 3 (no column, keeps the width). 全部用户 read-only tag = same meter.
- [x] 23. Option B removed (VITE_SLOT_STYLE flag + code); vertical meter is the only form.
- [x] R4-G. Gates: tsc, eslint changed files, build; lab on a prod DB copy (checks 48/48), gallery section
      「第四轮」; lab copy deleted; commit, push, CI green; summary /root/flvx-workers/runs/my-nodes-v3-r4/summary.md.

## Result (build only, 2026-11-29 TW)

- Code: `my-tree-card.tsx` (4-row card parts: warnings + ⚠ popover, 「⋯」 menu, info chips, 出口 line),
  `sub-bar.tsx` (订阅 bar), `landing.tsx` (one card for every server, flat region / user lists, caps from
  /traffic/servers), `chain-links.tsx` (split 「复制链接 | ▦」), `pill.tsx` (出口 family), `my-tree-server.tsx`
  (old chip / fact / ⓘ helpers removed), `globals.css`, `forward.tsx` (复制). No backend change, no DB change.
- 出口 colour: solid `#007595` (Tailwind v4 cyan-700), white text 5.28:1 light + dark; 直连 = tinted
  cyan-800 / cyan-200 ink; 封锁 red; 链式代理 orange (unchanged). 「＋ 节点」 green-700 `#008236`, 4.95:1.
- 计费流量 (fork.180 V1): `server.usedBytes` = billed bytes of EVERY user's nodes on that server (admin
  only); 「已用」 = only the viewer's own nodes. PQS TW 0.42 vs 11.72 GB = imolr's nodes vs all users (jiuwei).
  Now the card shows only the viewer's number; the ⋯ menu keeps the all-users figure as 「全部用户已用」.
  A user with a traffic cap on the server (user_server_quota; native = `node:<node id>`, shared =
  `landing:<id>`) sees 「已用 U / L GB」 (what the cap counts) + a ⚠ at ≥ 90 %.
- Divider 「以下服务器还没有节点」 kept (explains why those cards have no chevron).
- 订阅 bar wording: subscriptions do NOT add new panel nodes by themselves (refs are picked one by one), so
  the bar says 「多个节点一个链接导入，换 IP / 换入口后更新订阅就同步」 instead of 「新增节点自动同步」.
  Compact (name + buttons only) after the first copy, per browser + account.
- User header in 全部用户: ⚠ counts only that user's node problems (server-wide admin reasons stay on the
  server card's ⚠). Region headers count every server with a warning; 「离线 N」 pill kept (status).
- Phones: long names wrap (≤ 3 lines, break at spaces) instead of 「Boil …」; 360 px shot checked.
- Gates: tsc clean; eslint clean on changed files (forward.tsx: 16 errors / 688 warnings before AND after —
  pre-existing, untouched); `npm run build` OK; CI Build Check green.
- Lab: branch paneld + dist on a copy of the prod DB in `unshare -n -m` + read-only prod list snapshot;
  test-v2 via lab APIs + lab-only 50 GB cap; full shot run 111/113 checks (the 2 misses = the script did not
  open the collapsed 转发 groups; fixed, re-run 5/5), later re-runs 41/41, 50/50, 4/4; sub tokens masked,
  QR shots on lab-only credentials. DB copy, snapshot and binary deleted afterwards. Gallery:
  http://104.145.236.29:8791/my-nodes-v3/

## Round 2 result (item 14, build only, 2026-11-29 TW)

- Wiring: `isCardTap(event)` in `components/tree-group.tsx` = the click landed on the card itself — not on a
  control with its own action (`button, a[href], input, textarea, select, label, [role=button|menuitem|menu|
  dialog|listbox|option], [data-no-toggle]`; the card's own toggle carries `data-card-toggle`), not inside a
  portal (React bubbles popovers / dialogs through the tree, the DOM node is outside the card), not the end of
  a text selection inside the card. `TreeGroupHeader guardTaps` opts in (server cards, region + 全部用户 user
  headers, 外部节点 group); other pages keep the old header unchanged.
- Server card: one onClick on the header root that holds rows ①–④ (fork.185 had a stop wrapper on row ④ —
  that was the user's 「整个区间没有覆盖到」; round 1 already removed it, round 2 adds the guard). Opened
  node list is outside the header → never toggles the server. Empty servers stay static (no pointer).
- Phone node row: onClick on the row root (header + open details); the header stays the focusable toggle
  (Enter / Space, `aria-expanded`); buttons inside the details keep their own action.
- Desktop node card (had no toggle): with child rows the whole card folds / unfolds them, open by default
  (fork.185 look unchanged); folded = one 「展开 N 条」 row; an arrival (glow) on a row of a folded node
  reopens it; `role=button` + `tabIndex` + `aria-expanded` + Enter / Space on the card.
- Lab check (shots.cjs `ONLY=tap`, phone + desktop): 57/57 — rows ①–④ each flip `aria-expanded`, region and
  user headers, Enter / Space; 协议 · N / ⚠ / ⋯ / ＋ 节点 / 🔒 (+ clicks inside their popover or dialog),
  复制链接 / ▦ (+ inside the QR dialog), forward-row taps and node buttons do not.
- Gates: tsc clean, eslint clean on the 3 changed files, `npm run build` OK, CI 46250803730 green.

- Full lab regression (all round-1 sections + tap) on the round-2 build: 169/169. Lab DB copy, prod snapshot
  and lab paneld deleted afterwards. Gallery: section 「第 14 项（第二轮）」 at the top (r2-*.png), round-1
  shots unchanged.

## Round 3 result (build only, 2026-11-29 TW)

- 15 slots: 「＋ 节点」 carries one pip per slot (filled = used, ring = free, faint = held back by the user's
  total cap; > 5 slots → 「n/m」). Full = solid amber `#b45309` 「🔒 已满 n/n」 (white 5.02:1) / 「总数已满」;
  已停用 / 已到期 (new: server past 可用至 — the backend already refused) / 共享暂停 / 扫描禁用 = rose
  `#be123c` on `#fff1f2` (5.72:1) with a rose ring. Tap = reason toast. The per-server cap is ≥ 1 for
  everyone (admins too: the backend counts the admin's own nodes per server), so there is no 「不限」 case;
  the admin's real 「已满 7/3」 on Boil Hinet 马年 is true. 全部用户: another user's card shows that user's
  slots read only (soft green / amber chip); the admin's own section keeps the button. Option B
  (VITE_SLOT_STYLE=count, 「＋ 节点 2/3」) built for the gallery only; option A recommended (narrower).
- 16: row ④ small text removed; node count = slots, traffic = the bar; same rows on empty cards (phone 144 px,
  desktop 120 px, measured).
- 17: 「[icon] 出口：…」 = one chip (EgressPill prefix; ChainPill `prefix` → 「出口：链式代理 → X」, failed red
  「出口：链式代理 → X · 未生效」 with an Unlink icon). Phones: its own row; desktop: end of the chip row.
- 18: traffic chip 「已用 X GB / 总 Y GB」 + 4 px bar, green `#16a34a` → amber `#d97706` ≥ 80 % → red `#dc2626`
  ≥ 95 % (dark: `#4ade80` / `#fbbf24` / `#f87171`), % on the right; 不限 = 「已用 X GB · 不限」 over a dashed
  track (same size). Number = the counter the cap is enforced on (user_server_quota 本期 billed = 主页
  「服务器流量」); the 流量池 is shown (tag 「流量池」) when it is closer to its limit than the server's own
  limit. ⚠ follows the bar (≥ 80 % warn, ≥ 95 % error, ≥ 100 % 「已用完」). Backend: ServerTrafficRow +
  poolLimitBytes / poolUsedIn / poolUsedOut / poolPaused (shared helper `serverTrafficOf`); admin-only
  POST /api/v1/traffic/landing-users = every non-admin owner's row per landing server they have nodes on
  (`LandingOwnersTraffic`, 5 queries). Admin accounts have no limits → their own cards: node sum · 不限.
- 19: open region / 全部用户 user = one frame: 1.5 px border rgb(region / 0.5) (dark 0.55), tint 0.045 (dark
  0.07), radius 15 px, grows outwards (−6 px) so the header does not move; collapsed = the old pill.
- Phones: names wrap with `text-wrap: balance` (no lone 「B」); 99u fits one line at 390 px.
- Gates: tsc clean; eslint 0 on the 5 changed TS files; `npm run build` OK (A + B); go test ./... all ok
  (handler TestRuleAlertsEndToEnd failed once in the full run, passed on re-run and alone on base + branch —
  simulated-time flake, unrelated); new repo test TestLandingOwnersTrafficMatchesUserCard + contract step 4.
- Lab: branch paneld + dist on a prod DB copy (netns), read-only prod snapshot; lab-only test-v2 caps / pool /
  grants and overlays (共享暂停 / 停用 / 已到期 / 10 slots / 直连 / WARP / chain failed) — labelled in the
  gallery. Checks A 83/83, B 47/47. Gallery section 「第三轮」 at the top of :8791/my-nodes-v3/. Lab DB copy,
  prod snapshot, lab paneld and dists deleted afterwards. Code commit f549caf9, CI 46259349048 green (incl.
  Go Backend PostgreSQL Contract).

## Round 4 result (build only, 2026-11-29 TW)

- 21: 出口 = solid #8200db white (7.07:1 light/dark), 直连 = tinted purple + ring (#6e11b0 / dark #e9d4ff);
  双向 / 单向 = `petrol` tone, tinted #007595 (/12) with #005f78 ink (5.7:1 measured on the framed card),
  dark cyan-400/15 + #a2f4fd (9.3:1). rule-layers dot table got the `petrol` key.
- 22: `.flvx-slot-pips` = column-reverse bar meter (10×3 px desktop, 8×3 px phone; 4–5 slots 2 px), white
  bars inside the green button, green bars on the read-only 全部用户 tag; button 28 px on 390 / 360 px.
- 23: `SLOT_STYLE` / `VITE_SLOT_STYLE` removed.
- Gates: tsc clean, eslint 0 on the 4 changed TS files, `npm run build` OK. Lab (prod DB copy, netns, read-only
  snapshot) checks 48/48; gallery 「第四轮」 at the top of :8791/my-nodes-v3/; lab copy deleted. Code commit
  ee53ae0d, CI 46262257011 green (incl. Go Backend PostgreSQL Contract). No tag, no prod (release = fork.187).

### Release (fork.187, plan 343)
- [x] Released 11-29 21:58:33–21:58:44 TW as `3.0.27-fork.187` (tag → 64a8da4f) on top of fork.186 (341 less-small-text +
  340 DDNS wrap), branch `maintenance/3.0.27-fork.187-my-nodes-v3`. Merge baa8a338 had no conflict; forward.tsx keeps
  341's 流程条 / ⓘ and this plan's 「复制」. Prod read-only check 34/34 (admin 只看我的 / 全部用户, wings, sunflorian,
  ⚠ popover, 转发 「复制」 + 流程条, landing-users code 403 for normal users). Details: plans/343-release-fork187-my-nodes-v3.md.
