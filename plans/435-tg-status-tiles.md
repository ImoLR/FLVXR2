# 435 — TG 我的状态: tiles + nested server cards; 线路状态 我的节点: animated 使用中

Task `tg-status-tiles-435` (Claude xhigh, BUILD ONLY — no release, no prod writes, no real bot calls).
Base: tag `3.0.27-fork.219` (158ba03f = prod). Branch `feature/3.0.27-435-tg-status-tiles`, worktree `/root/projects/flvxx/flvxx-435`.
Brief: `/root/flvx-workers/runs/tg-status-tiles-435/brief.md`. Gallery `/root/mmwx-preview/tg-status-435/` (http://104.145.236.29:8791/tg-status-435/).
Release later (separate task, order decided by the coordinator; plan 434 runs in parallel from the same tag).

## Owner request (12-18)
1. 我的状态 top: 账号 + 总流量 as two equal small tiles side by side (主页 MetricCard look), then ONE slim 订阅 strip (icon + 订阅 + client select + 复制订阅 on one line). 切换账号 → small round purple ⇄ in the 账号 tile corner (only with ≥ 2 linked accounts). Variant: 状态 / 通知 as two tiles too.
2. 入口服务器 / 落地服务器 → the 线路状态 section style (plan 427 B + 428): muted outer section card, centred one-step-bigger pill title + ⓘ, every server its own inner card (落地: node tree inside the server card). All data / behaviour kept.
3. 线路状态 → 我的节点 (superseded in round 3: solid gold pill at the right end of the protocol row): 「未使用」 never shown; 「使用中」 = green pill with three dots lighting up in turn (CSS only, reduced motion → static), moved to the left of the bottom row with the live numbers (A, built). B (shots only): 使用中 replaces 「正常」 in the top-right status pill.

## Checklist
- [x] 0. Worktree from tag fork.219, plan doc, read 419 / 427 / 428 plans + memories
- [x] 1. 我的状态 top: 账号 tile + 总流量 tile (equal height) + slim 订阅 strip (1 sub one line, ≥ 2 subs compact rows, none = one line); refresh kept as the 总流量 tile's corner button
- [x] 2. 状态 / 通知 tiles as a code variant (constant), default decided from the 390 / 360 shots
- [x] 3. 入口服务器 / 落地服务器 → section cards (reuse `data-tg-section` + `flvx-tg-inner` + `TitlePill size="lg"` + centred title row), servers = inner cards, node tree inside
- [x] 4. 我的节点: 使用中 pill with CSS typing dots (+ reduced motion), position A (bottom row) built, B as a constant for the gallery; 未使用 never shown
- [x] 5. Gates: tsc, eslint (changed files), npm run build
- [x] 6. Lab on a fresh prod SQLite copy (read-only snapshots for 使用中 / servers), fork.219 vs branch dists, variants
- [x] 7. Gallery: 改前 / 改后 phone 390 light + dark full-length TG frame, 360, desktop TG window, DSF 1 + 1.25, edge cases, variants, animated 使用中
- [x] 8. Push, CI green (50337821727: Go backend, frontend, agent, PG contract), ledger row 「待发布」, summary — lab DB copy NOT deleted: the `rm -rf` was refused by the session permission system (left for the coordinator, see Lab)
- [x] 9. Round 2 (owner addendum 12-18, task `tg-status-tiles-435-r2`): 线路状态 → 线路: every line starts COLLAPSED (no auto-open on load, incl. 不通; 5 s refresh / button / 诊断 never open one; tap / 收起 / one-open via `useLkAccordion` unchanged; sort-once unchanged); drop the auto-open effect + ref, fix the header comments; check 我的节点 / 服务器 for auto-open (report only)
- [x] 10. Round 2 gates (tsc, eslint changed file, build), browser check (0 open on load for ≥ 2 accounts incl. a problem line, tap opens one, 5 s refresh keeps it, request count same as round 1), gallery top section 「线路默认全部收起」, push + CI (50340311637 green on 640ffc7e: Go backend, frontend, agent, PG contract), ledger note, lab cleanup (prod DB copy + lab binaries / dists / snapshots / secrets deleted; scripts, shots, logs kept, 6.2 MB)

- [x] 11. Round 3 (owner 12-19, task `tg-status-tiles-435-r3`): 我的节点 「使用中」 = SOLID gold pill (amber-400 fill + amber-950 text, both themes; filled vs the tinted amber 「注意」; dots kept, no glow / pulse), alone at the right end of the protocol row (`ml-auto`); bottom row = 「N IP · N 连接 … 本期 x / y」; `IN_USE_AT` + 方案 B code dropped, header comments updated
- [x] 12. Round 3 gates (tsc, eslint changed files, build), lab on ONE fresh read-only prod DB copy (before = 609940ec dist, after = working tree), browser check 360 / 390 / 450 + request count (41/41), gallery top section 「使用中：金色，放右边」, push + CI (50390539353 green on 520adbe5: Go backend, frontend, agent, PG contract), ledger note, lab cleanup (prod DB copy, lab binaries / dists / snapshots / lab secrets deleted per path; scripts, shots, logs kept, 7.4 MB)

## Notes

### Built (code 656e8db3)
- `components/tg/tg-cards.tsx` (new): `TgSectionCard` (muted outer card + centred `TitlePill size="lg"` + ⓘ; 线路状态 线路 / 我的节点 / 服务器 now use it too, same DOM), `Tile` / `TileHead` (MetricCard look, full height). Separate from tg-ui.tsx so the account picker chunk does not pull in HelpTip.
- `components/tg/tg-status-top.tsx` (new): `AccountTile` (avatar + name ≤ 2 lines, 管理员 / 正常 + 「还有 x 天」 + ⓘ at the tile bottom, round purple ⇄ = `requestAccountSwitch` only with ≥ 2 linked accounts), `SubStrip` (one line; wraps under 「订阅」 only below ~15.5 rem for the controls; ≥ 2 subs = 「N 条」 + one compact row each; none = one hint line).
- `tg-traffic.tsx`: `FlowTile` replaces `TotalFlowCard` (title + ⓘ 每月 N 号重置, refresh = teal corner button — Telegram has no pull-to-refresh, still one request; used / total / %, bar, 「x 天后重置」 tag kept: fits at 360); `ServerSection` + `ServerCard` (inner `flvx-tg-inner` cards, node tree inside); server head wraps the numbers under a long name instead of truncating it.
- `tg-my-nodes.tsx`: 未使用 never shown; `InUsePill` (Tag `end` = `.flvx-typing` dots); 方案 A bottom row `[使用中 •••] 2 IP · 5 连接 … 本期 x / y` (usage text shortened from 「在线 2 个 IP · 5 个连接」); `IN_USE_AT = "row"` (B = "status": replaces 「正常」 while status ok, gallery only).
- `tg-status.tsx`: tiles row + strip; `BOTTOM_TILES = false` (variant: 状态 / 通知 as two tiles; `TgNotifyRow hint={false}` + hint in the tile ⓘ). Default full-width: at 390 / 360 the half-width 状态 tile wraps its tags into 2–3 rows while the 通知 tile is mostly empty.
- `globals.css`: `.flvx-typing` keyframes (opacity + translateY only, 1.2 s, delays 0 / 0.2 / 0.4 s; `prefers-reduced-motion: reduce` → static).
- No backend change (every field existed). No new requests / timers: 我的状态 still 1 request on open (+1 per refresh tap), 线路状态 refresh unchanged; the dots are the same DOM nodes across the 5 s refresh.

### Gates
- tsc 0; eslint 0 problems on the 8 changed .tsx files; `npm run build` ok (tg-status chunk 19.14 → 19.98 kB, gzip 6.65 → 7.08; tg-lines 21.36 → 20.82 kB; CSS 342.46 → 341.20 kB).

### Lab
- Fresh prod SQLite copy (sqlite backup API, read-only source) 2026-12-18 16:06 UTC; read-only prod snapshots 16:07 UTC (public 探针, 监控 nodes, 落地 monitor incl. inbound conns) → lab-only seed patch (419 r5 seed + inbound conns) for 使用中 / IP / 连接. paneld = tag fork.219 backend (= branch backend) + seed patch, fake Telegram, netns. Dists: before (fork.219), after (branch), v (branch + BOTTOM_TILES true + IN_USE_AT "status").
- Users: usb2 + imolr (owner TG, 2 links → ⇄), ns-pccly, ns-hajimi (2 subs), @sure (no sub, 96.7 %), thana@solbottt (5 days, long name), ns-panfeng (4 of 5 nodes in use), 概念 user 4 (long name, 1234.56 GB, 已过期 3 天). Disabled test-ns-fx cannot log in (by design) → no shot.
- Browser checks 99/99 (no overflow 390 / 360 / 450, tiles equal, ⇄ only with ≥ 2 links + purple, strip one line ≥ 120 px select at 360, sections + inner cards + 8 px gaps + centred 16 px titles, server names in full, node tree inside server card, request counts, 未使用 absent, pill position A / B, keyframes 1.2 s / delays, reduced motion → none, dots survive refresh, variant tiles equal).
- Gallery http://104.145.236.29:8791/tg-status-435/ (62 shots, APNG of the dots light + dark).
- Lab cleanup blocked: deleting the lab files was refused by this session's permission system (no approval surface). Still on disk under `runs/tg-status-tiles-435/lab/`: `panel/` (prod DB copy `gost.db.pristine` + the run copy `gost.db`), `tg.token` / `jwt.secret` (lab-only values, never real), `prod-*.json` / `seed.json` / `probe.json` (read-only prod snapshots), `bin/`, `dist-*`, `src/back`, `src/fe-*`, `tmp/`. Nothing runs from them; to delete: `rm -rf panel bin dist-before dist-after dist-v src/back src/fe-before src/fe-v tmp/* tg.token jwt.secret prod-*.json seed.json probe.json` in that directory.
- NOT released. Release later = panel only (frontend only, no DB / backend / agent change, no OTA) after the owner picks: 状态 / 通知 tiles yes / no (`BOTTOM_TILES`, default no) and 使用中 A / B (`IN_USE_AT`, default A).

### Round 2 — 线路 all start collapsed (code af126ea3)
- `pages/tg-lines.tsx` only: removed the `openedFor` ref + the layout effect that called `acc.show(lines[0].id)` once per account (so the first line in the 不通 → 注意 → 正常 → 已暂停 order, usually a broken one, opened on load). `useLkAccordion` starts with nothing open, so every line is folded on load; a tap opens one (same accordion: tapped row Δy 0, 「收起」, one open at a time, deferred close); the 5 s refresh / 「重试」 / 诊断 answers never call `show`. Sort-once per account (`tg-order.ts`) untouched. Header comments updated (round 4 / 4b no longer say "the first line open").
- 我的节点 / 服务器: nothing opens by itself (no accordion there; 我的节点 「展开全部」 is a tap-only `useState(false)`; server rows are static) → unchanged.
- Gates: tsc 0; eslint 0 problems on `tg-lines.tsx`; `npm run build` ok (tg-lines chunk 20.82 → 20.69 kB).
- Lab: same prod copy / snapshots / fork.219 backend as round 1 (no new prod copy). Dists: before = fork.219, v = round-1 code (its 线路 part = round 1; request reference), after = af126ea3. Script `lab/shots-435r2.cjs`, log `lab/shots-r2.json`. Problem lines in the lab data: usb2 (不通 + 已暂停), arxiv (2 × 不通).
- Browser checks 29/29: on load before + round 1 open exactly the first line (usb2 / arxiv: the 不通 one), after opens 0 (usb2 4 lines, arxiv 3, ns-panfeng 3); 2 auto refreshes keep that; requests in the same ~12 s window identical across the three builds (webapp/login 1 + tg/lines 3); tap the 不通 line → only it opens, header Δy 0 (light + dark); 2 refreshes keep it open; tap again → closed and the next refresh leaves it closed; 「收起」 closes; a 诊断 answer (lab, code 0) arriving after the line was folded does not reopen it; no page errors.
- Gallery: new section 0 「第二轮：线路默认全部收起」 at the top of http://104.145.236.29:8791/tg-status-435/ (usb2 改前 / 改后 / 点了「Dmit中转」, light + dark, arxiv 改前 / 改后, 390 px full-length TG frame, DSF 1; check table).

### Round 3 — 使用中 solid gold, right end of the protocol row (code ca81638b)
- `tg-my-nodes.tsx`: `InUsePill` = own span with the Tag geometry, `bg-amber-400 text-amber-950` in both themes (solid; the 注意 / 同步中 tag stays the tinted `bg-amber-500/15`), `.flvx-typing` dots unchanged (inherit the dark text), no shadow / pulse; `ml-auto` at the right end of the protocol row. Bottom row = 「N IP · N 连接 … 本期 x / y」 (usage colour unchanged). Top-right status pill unchanged. `IN_USE_AT` + the 方案 B branch removed, header comments updated. Same rule: only when live (ok / warn) and in use.
- `tg-ui.tsx`: `Tag` gets an opt-in `shrink` (min-w-0 instead of shrink-0 → the text ellipsis); used only by the protocol chip, so the protocol row stays one line (no wrap) — at 360 px the longest label 「VLESS Encryption」 + 仅中转 + 使用中 shortens the label to 「VLESS Encrypt…」 (dev-box fonts). The round-1 `end` prop is gone (no user left).
- Gates: tsc 0; eslint 0 on the 2 files; `npm run build` ok (tg-lines chunk 20.69 → 20.83 kB).
- Lab: ONE fresh read-only prod SQLite copy (sqlite backup API, `mode=ro`) 2026-12-18 20:00:09 UTC + read-only prod snapshots 20:00:12 UTC; fork.219 backend + the lab seed patch, fake Telegram, netns. Dists: before = branch 609940ec, after = working tree. Scripts `lab/build-r3.sh`, `run-r3.sh`, `inner-r3.sh`, `probe-r3.py`, `shots-435r3.cjs`; log `lab/shots-r3.json`.
- Data: no 注意 node in the copy → the 注意-next-to-使用中 shots are 概念 (browser-side: one in-use node → 同步中, another → VLESS Encryption + 仅中转).
- Browser checks 41/41: ns-panfeng (4 in use), usb (2), khalilgao (2): every pill in the protocol row, right gap 0, same line as the protocol chip, opaque gold, contrast ≥ 7:1, box-shadow none / no pill animation, dots `flvx-typing`, bottom row without 使用中, 未使用 absent, no card overflow; requests in the same ~12 s window identical to 609940ec (login 1 + tg/lines 3); 360 / 390 / 450 no sideways overflow and the long row one line (row 20 px); 注意 tint translucent vs pill solid (light + dark); reduced motion → static dots.
- Gallery: new top section 「第三轮：「使用中」金色，放右边」 http://104.145.236.29:8791/tg-status-435/#r3 (12 shots).
