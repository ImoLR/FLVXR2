# 419 — TG Mini App 「我的状态」 redesign + account picker fix + layered bot messages

Task `tg-status-redesign-419` (Claude xhigh, BUILD ONLY — no release, no prod, no real Telegram calls).
Base: tag `3.0.27-fork.213` (54dbcda1). Branch `feature/3.0.27-419-tg-status-redesign`, worktree `/root/projects/flvxx/flvxx-419`.
Brief: `/root/flvx-workers/runs/tg-status-redesign-419/brief.md`. Gallery `/root/mmwx-preview/tg-status-419/` (http://104.145.236.29:8791/tg-status-419/).
Release later = fork.214 after the owner OKs the screens.

## Owner feedback (12-16 night, real Telegram with imolr + usb2 bound)
- A. With 2 accounts bound the picker never showed (remembered `flvx:tg-last-uid` was sent as userId → straight login).
- B. 「我的状态」 looks plain/grey, 「切换账号」 not noticed → redesign in the panel's 主页 look, new order:
  账号 header (+ small 到期) → 订阅 (copy) → 流量: 总流量 → 入口服务器 → 落地服务器 → 节点 (我的节点, sorted by used) → 状态 / 通知 / 管理 / 打开完整面板.
- C. Bot messages read flat → parse_mode HTML with icons, bold titles, status markers, text bars, `<code>`, expandable blockquotes, icon buttons; /me = same order/data as 我的状态.

## Decisions
- Picker rule: ≥2 linked accounts AND this boot is a fresh Telegram launch (launch hash `#tgWebAppData=` present) at the root (`/` = menu button / `/?tgapp=1`) → always the picker (no userId sent), last-used first with 「上次使用」. Deep links (`/dashboard?tgapp=1`, `/tg?tgapp=1` from /me) and in-app reloads (no launch hash) keep the last pick. 「切换账号」 → picker (as before). One account → straight in.
- `GET|POST /api/v1/tg/status` gains `traffic` (one builder, also used by the bot's /me): period (start / next reset), 入口服务器 rows (= the 主页 「服务器流量」 rows with the entry role), 落地服务器 rows (landing role / servers holding the user's nodes) each with its 我的节点 (name, 本期已用 = billed in+out, node limit), all from data the panel already has (UserServerTraffic + the 落地 monitor snapshot already read by this endpoint). No new counters, no probes, no polling.
- Bot texts: `parse_mode=HTML`, every dynamic value html-escaped; visible length capped (tags closed on cut); a Telegram 400 「can't parse entities」 → resend once as plain text (tags stripped). Relay to admins and admin-typed broadcast bodies stay plain (unchanged).

## Checklist
- [x] 0. Plan doc, worktree check (clean, = tag fork.213), deps
- [x] 1. Backend: status traffic builder (entries / landings + nodes, sorted), tg/status `traffic`, user-scoped; /me Summary from the same builder
- [x] 2. Backend: tgbot HTML toolkit (escape, bar, cap with tag closing, strip fallback), SendMessage/EditMessage HTML + plain fallback
- [x] 3. Backend: bot texts → HTML (welcome, start, help, notify, me, sub, unbind ask/done/cancel, unbound guide, code errors, too many, no admin) + icon buttons (📊 我的状态 · 📱 打开完整面板 · 📎 订阅 · 🔔 通知)
- [x] 4. Go tests: hostile names escaped, cap with entities, fallback path, /me usb2-like content, status traffic builder (user scoped, sorting, admin)
- [x] 5. Frontend: picker rule (fresh launch at root → picker, last used first + 「上次使用」), picker restyle
- [x] 6. Frontend: 「我的状态」 redesign (header + small 到期, 订阅, 流量 总/入口/落地→节点 方案 A tree, 状态/通知/管理/打开完整面板), eye-catching 切换账号
- [x] 7. Lab on a COPY of the prod DB (netns, fake TG), accounts usb2 60 / imolr 1 (+60 linked) / ns-robot 79 / ns-pccly 80; 改前 shots from the fork.213 build
- [x] 8. Mockups: 方案 B (stacked share bar + 按服务器/按节点) as a lab-only build (not committed), no 方案 C (none clearly better); bot message bubbles 改前 / 改后 (light + dark)
- [x] 9. Gallery `/root/mmwx-preview/tg-status-419/` (简体 captions, DSF 1 + one DSF 1.25 set, light + dark, picker before/after, desktop TG ~450 px)
- [x] 10. Gates: vet, go test SQLite + PG handler/repo/contract, tsc, eslint (changed files), build
- [x] 11. Push branch, CI green, clean lab copy + secrets, summary (runs/tg-status-redesign-419/summary.md); NOT released

## Notes

### What was built
- Backend: `handler/tgstatus_traffic.go` (`tgTrafficOf`: UserServerTraffic rows split into 入口 / 落地, the user's own landing nodes from the 落地 monitor snapshot attached to their server by quota key — native = node:<agent id>, shared = landing:<id> — most used first; 不限 + unused + no node rows hidden with a count; admins: own nodes only, server used = sum of the nodes), `handler/tgstatus.go` (`tgStatusCoreOf` shared by `tg/status` and the bot's `/me`; admins read the admin snapshot filtered to their own nodes), `handler/tgpanel.go` (Summary from the core; pick accounts carry `expTime`), `repo`: unused `TGUserCounts` removed.
- Bot: `tgbot/html.go` (Esc, Bold, Code, TextBar, CapHTML with tag closing, VisibleLen, StripHTML, `Client.SendHTML` / `EditHTML` = parse_mode HTML + one plain resend on 400 「can't parse entities」), `tgbot/panel_text.go` (all user-facing texts), `panel.go` (reply = HTML + cap; icon buttons; quick buttons `tgp:me` / `tgp:sub` / `tgp:notify`; /sub copy hint once). Relay to admins and admin broadcast bodies unchanged (plain).
- Frontend: `utils/tg-webapp.ts` (`isMenuLaunch`: launch hash at boot + path `/`), `components/tg/telegram-gate.tsx` (picker rule + restyle), `components/tg/tg-ui.tsx` (tinted Tag / IconTile / Section / Bar / Avatar / dates), `components/tg/tg-traffic.tsx` (总流量, ServerRow = 主页 服务器流量 row, 落地 → 节点 tree on the teal tree line, top 5 nodes / 6 servers + 展开全部), `pages/tg-status.tsx` (new order). /tg chunk 21.1 kB (7.1 kB gz; was 11.9 / 4.3).

### Lab (prod-DB copy, netns, fake Telegram)
- Real accounts: usb2 60 (entries Dmit Nathan + 沪台IPLC 100 G, Boil Hinet 158 1000 G with nodes vless 直连 / ss 禁直连, Tcscloud Seednet 备用线路), imolr 1 (9 landing servers, 16 nodes), ns-robot 79 (no sub, entry only), ns-pccly 80 (exp 12-17, no reset). The owner's Telegram 5746613245 already links 1 + 60 in the copy.
- 9/9 browser checks: picker shows on menu open with a remembered account (usb2 first), pick → usb2 page, deep link /tg keeps the pick, 切换账号 → picker, single account → straight in, imolr list folds after 6, HTML fallback.
- Gallery http://104.145.236.29:8791/tg-status-419/ (52 shots).

### Gates
- vet 0 (06aa7265 and final head). tsc 0, eslint 0 on the 6 changed frontend files, `npm run build` ok.
- SQLite `go test ./...`: 29 packages ok; tests/contract failed only on the two TG contract pins of the old welcome text (「绑定好了：」, compiled before 6b3fb1b8 updated them) → tests/contract + tgbot re-run on the final head: ok (250 s).
- PG (FLVX_POSTGRES_TEST_DSN, `-timeout 60m`): handler ok 983 s, repo ok 2096 s, contract 1951 s: all ok except `TestLeiKwanEndInContract/postgres` 「no sample」 (line monitor bucket; code not touched here) — passes 3/3 alone on the base fork.213 and 3/3 on this head; the full run was under heavy parallel load (lab + SQLite contract).
- tgbot `-race` ×2 ok. New tests: `TestTGStatusTraffic` (SQLite + PG), `TestHTMLEscapesHostileNames`, `TestCapHTMLKeepsMarkupValid`, `TestTextBar`, `TestMeTextUsb2`, `TestMeCommandHTML`, `TestHTMLFallbackToPlain`, `TestLongMessageCapped`.
- CI 49844619854 green (6b3fb1b8). Status call in the lab: 5–16 ms per open (fork.213 2–8 ms), measured while PG tests loaded the box.
- NOT released. Release later = fork.214 (panel only, no OTA, no schema change).


## Round 2 (owner 12-17)
Task `tg-status-redesign-419-r2` (Claude xhigh, BUILD ONLY). Owner: 方案 A OK, rest of the page + bot fine, but the 流量 area is too busy (too many small bits, weak hierarchy).
Decisions: 流量 → three cards (总流量 / 🚪 入口服务器 / 🛬 落地服务器, title = tinted pill, one accent per card); 总流量 = used / total + bar + % only, reset = one tag 「18 天后重置」 + ⓘ 「每月 4 号重置」 (no reset → no tag); 本期起 / 剩余 / ↑↓ removed; server rows = bold name + used / limit (不限) + bar, divider between servers, nodes indented + lighter (no 占 %, no boxes); 到期 = tinted 📅 tag next to the status tag (amber ≤ 7 天, red expired), > 10 years → 「长期有效」; bot /me drops the same fields, reset 「18 天后重置（每月 4 号）」. Defaults kept: 方案 A only, top 5 nodes / 6 servers, bot lists folded, no online/offline on node rows.

- [x] R2-1. Frontend: 流量 split into 总流量 / 入口服务器 / 落地服务器 cards; clutter removed; reset tag + ⓘ
- [x] R2-2. Frontend: server/node hierarchy (bold server + bar, dividers, lighter indented nodes); header 📅 到期 tag next to status, 长期有效
- [x] R2-3. Backend: bot /me drops 剩余 / ↑↓ / per-row 剩, reset 「x 天后重置（每月 N 号）」, 长期有效; tests updated
- [x] R2-4. Lab on a fresh read-only prod copy (r2 head vs r1 75647b8c), checks, delete copy afterwards
- [x] R2-5. Gallery: 第二轮 on top (usb2 r1 vs r2, imolr + picker, ns-robot, ns-pccly, light + dark, DSF 1 + 1.25, ⓘ open, desktop TG, /me before/after); round 1 kept as r1.html
- [x] R2-6. Gates: tsc, eslint (changed), build, vet, go test SQLite + PG handler/repo/contract
- [x] R2-7. Push, CI green, summary (runs/tg-status-redesign-419-r2/summary.md); NOT released

### Round 2 notes
- Code 004ac467: `components/tg/tg-traffic.tsx` (TotalFlowCard / EntryCard / LandingCard; PillCard title = TitlePill; ServerHead = bold name + used / limit + bar; light NodeRow on a Tailwind tree line; 「另有 n 台」 → ⓘ), `tg-ui.tsx` (TitlePill, Bar size thin, expiryInfo sky / amber / red + 「长期有效」 > 3650 天), `pages/tg-status.tsx` (header: 管理员 only for admins, state + 📅 到期 tag, no 「此 TG 绑定 n 个账号」 / @tg tags; 流量 = 3 cards, 刷新 on 总流量), `tgbot/panel_text.go` (resetText, usageLine without 剩, MeText without 剩余 / ↑↓ / 不自动重置, expiryText 长期有效) + tests (TestMeTextUsb2 pins, TestMeTextResetAndLongTerm). /tg chunk 19.57 kB (6.76 kB gz; round 1 21.12 / 7.13). No API / schema change, no new requests or timers.
- Lab (runs/tg-status-redesign-419-r2/lab): fresh read-only prod copy (backup API) 12-16 20:43 UTC, netns + fake Telegram, r2 head (paneld + dist-r2) vs r1 75647b8c (paneld-r1 + dist-r1) on the same data; 21/21 checks, 25 shots; copy, binaries and lab secrets deleted afterwards.
- Gallery: http://104.145.236.29:8791/tg-status-419/ = 第二轮 on top; round 1 moved to r1.html (images unchanged in img/), round 2 images in img/r2/.
- Seen, not changed: ns-pccly entry Dmit Echo 本期 339.63 GB > account 229.93 GB (same server-period numbers as the 主页 「服务器流量」).
- Gates (head 33070744): vet 0; tsc 0; eslint 0 on the 3 changed frontend files; `npm run build` ok. SQLite `go test ./...` ok (30 packages; the first pass at 004ac467 caught one missed /me pin in `handler/tgstatus_traffic_test.go`, fixed in 33070744). PG (`-timeout 60m`): repo ok 2963 s; handler 1st pass 1189 s failed only `TestRuleAlertsEndToEnd` 「recovery: []」 (SQLite-backed, wall-clock flush timing, rule-alert code identical to fork.213) → 5/5 alone and the full PG handler rerun ok 424 s; contract 1st pass hit the 60 m cap with no failure (the shared test PG held 13 stale schemas from killed runs since 11-26, ~6000 tables slowing every AutoMigrate) → stale schemas dropped (list in runs/…-r2/lab/pg-leftover-schemas.txt) → contract ok 647 s.
- CI 49906198805 green (33070744) after two re-runs: the PG job first failed pulling `postgres:17` from Docker Hub (「authentication required」, same on other branches at that time), no test reached.
- NOT released. Release later = fork.214 (panel only, no OTA, no schema change).

## Round 3 (owner 12-17)
Task `tg-status-redesign-419-r3` (Claude xhigh, BUILD ONLY). Owner: 到期 = one tag 「还有 x 天」 (no date; ⓘ shows it); the bot repeats too much — short texts + buttons; NEW second Mini App page 「线路状态」 (each line as a vertical chain 入口 → 中转 → 落地 with status / latency, on-demand 诊断 via the existing per-forward diagnose, compact server monitor from data the panel already collects, refresh only while visible).

- [x] R3-1. Header 到期 tag: 「还有 48 天」 green / amber ≤ 7 天 / red 「已过期 3 天」 + ⓘ 「2027-02-02 到期」; 「长期有效」 > 10 years; bot /me same wording
- [x] R3-2. Bot: /start (bound), /me, welcome = ≤ 4 short lines + buttons 📊 流量与订阅 · 🛰 线路状态 · 📎 订阅 · 📱 完整面板; no per-server / per-node lists; /sub /help /notify trimmed; tests updated
- [x] R3-3. Permission check: can a normal user run the existing per-forward diagnose today? (stop + report if not)
- [x] R3-4. Backend `GET|POST /api/v1/tg/lines`: the user's own lines (entry → relays → 落地 / 自有落地 IP:port), hop status + known latency, entry / landing servers with online + CPU / 内存 / 速率 from existing data; user-scoped, no N+1, no new jobs; tests (scope, own-landing, no leak)
- [x] R3-5. Diagnose from 线路状态: existing endpoint, per-user rate limit (1 run / 10 s per line), result mapped onto the chain + one plain sentence
- [x] R3-6. Frontend: page switcher (我的状态 / 线路状态), `/tg/lines` deep link, chain + 诊断 + 服务器 cards, refresh only while visible (stop on hidden / unmount), empty state
- [x] R3-7. Lab on a fresh read-only prod copy; accounts usb2 / ns-pccly / imolr (+ picker) / ns-robot; diagnose + live speed = 概念 seeded from read-only prod snapshots; network log proves no polling while hidden; endpoint ms / allocs measured
- [x] R3-8. Gallery 第三轮 on top (r2 → r2.html): phone DSF 1 (+1.25) light + dark, desktop TG window, page switcher, diagnose running / ok / failed, bot chat 改前 vs 改后, chain layout A / B
- [x] R3-9. Gates: tsc, eslint (changed), build, vet, go test SQLite + PG handler/repo/contract
- [x] R3-10. Push, CI green, summary (runs/tg-status-redesign-419-r3/summary.md); NOT released

### Round 3 notes
- Decisions: 到期 = one tag 「还有 48 天」 (green / amber ≤ 7 天 / red 「已过期 3 天」, teal 「长期有效」 > 10 years) + ⓘ 「2027-02-02 到期」; the red 「已过期」 state tag is dropped when the 到期 tag already says it (header + picker). Bot /start, /me, welcome = 2 lines per account (👤 name · 🟢 正常 · 还有 x 天 / 📊 已用 used / total) + buttons 📊 流量与订阅 (→ /tg) · 🛰 线路状态 (→ /tg/lines) · 📎 订阅 (callback = /sub) · 📱 完整面板; the welcome lists the account just bound first; /help /notify /sub trimmed; old 🔔 / 📊 callback buttons of earlier messages still answer. `tgbot.Summary` = account + FlowGB + used (the user row only; no traffic builder per message). Page switcher = bottom tab bar 我的状态 · 线路状态 · 完整面板 (replaces the 「打开完整面板」 bar). Chain layout = 方案 A (vertical, built); 方案 B (one row of chips) = lab-only mockup.
- Permission check (R3-3): normal users can already diagnose their OWN forwards in the full panel (`/api/v1/forward/diagnose[/stream]` → `ensureForwardAccessByActor`, owner only, wg_path hidden, plan 225 redaction); nothing widened. 线路状态 uses `/api/v1/tg/lines/diagnose` = the same work items / runner / timeouts, owner only (admins too: their own rules here), probes only from the rule's own entries (forward_port), one run at a time per user (`Handler.tgDiag`), once per 10 s per line (`lkThrottle` "tgdiag:<uid>:<id>"); answers are mapped onto the chain (link ok / warn / down + best ms + loss, later hops reached or not) + one sentence; raw messages (may hold IPs) never returned. The full panel's forward diagnose is unchanged (it still has no rate limit).
- `/api/v1/tg/lines` (`handler/tglines.go`, `repo.TGLineRows` = 5 queries for any number of rules): lines = the caller's own forwards (wg_path left out) → entry stage (forward_port nodes, else tunnel entries) → type-2 relay hops by inx → exits (shown as 中转) → 落地 (panel landing node of the same user: server name + node name, status from the 落地 monitor view = server online + node display status; else 「自有落地 host:port」 from remote_addr / chain upstream, ⚪ until 诊断). Link ms = best of the panel's path-latency edges (memory, 150 s max age); the whole-line ms only when every link has one. Servers = entry nodes + landing servers: online (node table / 落地 monitor), CPU / 内存 / rx / tx from the agents' latest in-memory reports (≤ 30 s old; shared landing: the 落地 monitor's rate, no CPU / 内存). No probe, no background job, no agent change.
- Bug caught in the lab: /me first used `model.User.Name` (= the admin's 用户备注) — fixed to the login name `User` (8c4676e3) and pinned in TestTGStatusTraffic.
- Lab (runs/tg-status-redesign-419-r3/lab): fresh read-only prod DB copy 12-17 08:43 UTC; netns + fake Telegram; r3 paneld + a lab-only seed patch (not committed) that feeds the in-memory agent state from prod's public 探针 snapshot (read-only GET: online / CPU / 内存 / speed / node→node ms) and 概念 诊断 answers; r2 (e63b362d) paneld + dist for 改前. Real: Boil Hinet 158 (shared core 'error', BOIL 12-17 maintenance) and Boil Hinet 马年 offline. ns-robot has 2 real lines (own IP:port = the 自有落地 case); empty state = user test (4). 47/47 checks incl. the network log (visible 16 s = 3 requests, hidden 20 s = 0, back → 1 at once, Telegram deactivated 16 s = 0, activated → 1, left the page 16 s = 0). Copies, binaries and lab secrets deleted afterwards.
- Cost (Go benchmark on the prod copy): usb2 2.19 ms / 421 KB / 2860 allocs per call, ns-pccly 1.82 ms / 354 KB, ns-robot 0.25 ms / 36 KB, empty 0.06 ms, admin imolr 4.77 ms / 1.69 MB (mostly the reused 落地 monitor snapshot); lab requests 1–6 ms. Chunks: /tg/lines 12.3 kB (gzip 4.7), /tg 19.1 kB (gzip 6.7).
- Gates (code head 158ae40b; run at e1c2ccce = + plan docs): go vet 0; SQLite `go test ./...` ok (30 packages); PG (`-timeout 60m`) handler ok 431 s, repo ok 458 s, contract ok 689 s (no stale schemas in the shared test PG this time); tsc 0; eslint 0 on the 9 changed frontend files; `npm run build` ok. CI 50018527443 green (Go backend, frontend, agent, PG contract). NOT released; release later = fork.214 (panel only, no OTA, no schema change; the bot's 🛰 button needs the /tg/lines page of the same release).

## Round 4 (owner 12-17)
Task `tg-status-redesign-419-r4` (Claude xhigh, BUILD ONLY). Owner on round 3: vertical chain (方案 A) OK, overall OK. Changes only on 「线路状态」 (我的状态 + bot stay as round 3): a clear ↓ arrow between hops with the hop latency as a small tag next to it; each line folds like 我的节点 (shared `utils/lk-accordion.ts`, first line open); server cards + 连接 X / 上限 (整机连接 / 整机兜底, the 监控 data).

- [x] R4-1. Chain: ↓ arrow between hops + latency tag beside it (green / amber ≥ 500 ms or loss / red 不通 / grey 「—」), same tag carries the 诊断 ms / 丢包 x% / 不通; running = violet; two relays side by side unchanged; data = the panel's existing per-minute node→node numbers (no new probes)
- [x] R4-2. Fold: each line = a foldable row (lk-accordion: one open, tapped row never moves, pending close at scroll stop, bottom filler; 我的节点 look: tinted sticky header, chevron, 「收起 · 线路名」); default first line open; collapsed header = name + status pill; 诊断 + chain in the body; a running / finished 诊断 survives fold / reopen (until × or reload); 我的节点 and lk-accordion unchanged
- [x] R4-3. Backend: `/tg/lines` servers + `conns` / `connCap` / `connFull` from the same in-memory data as 监控 (native: agent machine metric = `machineView`; shared: Custom's status = `sharedMachineView`; non-admin view: cap only when 整机兜底 is on; no TIME_WAIT / breakdown); tests; endpoint cost before / after
- [x] R4-4. Frontend server cards: 4th number 连接 X / 上限 coloured like 监控 (`connLevel`, blocking = red; no cap → 「连接 X」, no data → 「—」) + ⓘ 「整台机器的连接数（所有用户）/ 整机上限，到上限新连接会被拒」
- [x] R4-5. Lab on a fresh read-only prod copy (r4 vs r3 ee58ad7b): usb2 / ns-pccly / ns-robot / empty; fold default + open another line (Δy 0, recording); arrow + tag states; 连接 levels (概念); polling stops when hidden; copies deleted after
- [x] R4-6. Gallery 第四轮 on top (r3 → r3.html): phone full-length TG frame light + dark, desktop TG small window, captions 简体
- [x] R4-7. Gates: tsc, eslint (changed), build, vet, go test SQLite + PG handler/repo/contract
- [x] R4-8. Push, CI green, summary (runs/tg-status-redesign-419-r4/summary.md); NOT released

### Round 4 notes
- Code: e5b67e01 (backend), 0c7ec416 (frontend), 2b96bdd5 (连接 tile width). Backend: `tgLineServer` gains `conns` / `connCap` / `connFull` (+ unexported nodeID / sharedID) filled by `tgServerConns` after the lines are built: online servers only, `machineView(node, false)` (agent machine metric, ≤ 30 s) or `sharedMachineView(server, false, now)` (Custom status, ≤ 3 min) = exactly what the 监控 `MachineValue` reads, normal-user view (cap only while 整机兜底 is on, blocking = full); TIME_WAIT / breakdown / owner / settings never sent. `ws.InjectMachineForTest` (test hook, same pattern as InjectProcHealthForTest). TestTGLines pins: no report → nothing; native 820/1000; 整机兜底 off → no cap; stale (> 30 s) → none; shared 158 = mmwx cap 1210/1200 full; no TIME_WAIT keys in the JSON.
- Frontend: `ChainVertical` link row = `LinkArrow` (14×26 SVG shaft + head, coloured by link state, violet pulse while testing) + `LinkTag` (tinted Tag: 「38 ms」 / 「38 ms · 丢包 5%」 / 「不通」 / 「—」 / 「测试中…」; paused = slate). `LineRow` = treeGroupWrapperClass + `flvx-mytree-box` + TreeGroupHeader (chevron, name, LinePill — 「诊断中」 while running) + body (`data-group-body`, dot column on `--flvx-tree-x` so the open header's tree line runs into the entry dot; NoteBox + 诊断 in one row) + TreeGroupFooter; rows carry `data-lk-acc*` + `data-lk-acc-rest`; `useLkAccordion<number>(lineIds)`, first line `show`n once (layout effect), `lkFillerRef` filler at the page end, `trimLkFiller` every render. 诊断 state stays in the page map (survives fold / reopen). ServerRow 4th tile 连接 (`connLevel` from pages/landing/conn-mode: green < 80 %, amber ≥ 80 %, red at cap / blocking; no cap = plain; offline / no report = —) with one ⓘ per server. lk-accordion.ts, tree-group.tsx, 我的节点 untouched.
- Lab (runs/tg-status-redesign-419-r4/lab): fresh read-only prod DB copy 12-17 10:12 UTC + read-only prod snapshots (public 探针 + admin 监控 整机连接 of 32 nodes; shared 158 had no machine report = real 「—」), r4 paneld + lab seed patch vs r3 ee58ad7b on the same data, netns + fake Telegram. 39/39 checks: default first open (usb2 / ns-pccly / ns-robot), one ↓ + tag per link, tap another line Δy 0.00 (previous line still on screen stays open), scroll-off close at scroll stop Δy 0.00, close near the bottom Δy 0.00, desktop click Δy 0, 诊断 kept across fold / reopen (also folded while running → 「诊断中」 in the header), slow (概念) amber, loss amber, fail red 「不通」, 连接 levels ok / warn / full / none / —, ⓘ text, no TIME_WAIT / panel addresses, polling visible 16 s = 3, hidden 20 s = 0, back → 1, TG deactivated 16 s = 0, activated → 1, left page 16 s = 0, refresh keeps the open line. Fold sequence = APNG of 14 real screenshots (Playwright's WebM could not be verified headless).
- Cost (Go benchmark on the prod copy, median of 3, wsServer with 整机 samples for every node): usb2 1.98 → 1.99 ms, 2860 → 2881 allocs (+1.5 KB); ns-pccly 1.40 → 1.47 ms; imolr 4.64 → 4.95 ms (noise; parallel worker); empty unchanged. Response usb2 2222 → 2331 B. /tg/lines chunk 15.1 kB (gzip 5.7; r3 12.3 / 4.7). Bundle vs r3 (hash-normalised): tg-lines + index.css + chunk-boundary shifts only (lucide Plug icon split out of the shared conn-mode chunk, 376 B; preload lists) — no full-panel source change.
- Gates (code head 2b96bdd5): go vet 0; SQLite `go test ./...` ok (30 packages); PG (`-timeout 60m`) handler ok 448 s, repo ok 510 s, contract ok 715 s; tsc 0; eslint 0 on the 3 changed frontend files; `npm run build` ok. CI 50037986863 (2b96bdd5) + 50038263785 (d3bf8825) green (Go backend, frontend, agent, PG contract). Seen, not changed: `tests/contract/landing_contract_test.go` leaves one `landing_contract_<ns>` schema per PG run in the shared test PG (2 found, both from finished runs of this branch, dropped). NOT released; release later = fork.214 (panel only, no OTA, no schema change).

## Round 4b (owner addenda 12-17)
Task `tg-status-redesign-419-r5` (Claude xhigh, BUILD ONLY). The two addenda the owner appended to the round-4 brief after that worker had started (brief `/root/flvx-workers/briefs/tg-status-redesign-419-r4.md`, ADDENDUM 1 + 2). Round-4 arrow / tag / fold / 连接 tile stay as built.

- [ ] R4b-1. Line order on load / account switch only: 不通 → 注意 → 正常 → 已暂停 (stable inside a group); default open = the first line in that order; the 5 s refresh and 诊断 never reorder (order kept in a ref by line id; new lines go to the end, removed ones drop out)
- [ ] R4b-2. Backend `/tg/lines` + `nodes`: ALL the caller's own landing nodes (admin: own only) from the 落地 monitor snapshot already read (now also without lines); status from existing data only (server online, shared Core state, node status / sync error / delete pending) → one plain reason; 「仅中转」 = an enabled 封锁 rule for source geoip:cn covering the node's protocol (plan 149 「禁止大陆直连」, 全局 / 路由方案 / node rules); usage = 入站 conns / online IPs / rate from the monitor data; 本期流量 = billed in+out / node limit (as 我的状态); their servers join the 服务器 cards (deduped); no new endpoint, no N+1, no probe
- [ ] R4b-3. Backend tests (SQLite + PG): own nodes only (other user + admin), each status reason, 仅中转 flag, usage, quota numbers, no forbidden keys / addresses / TIME_WAIT
- [ ] R4b-4. Frontend 「我的节点」 section between the lines and 服务器: grouped by server, problems first on load (same sort-once rule), compact rows (name + protocol chip + 仅中转 chip + status pill; 使用中 · 在线 N 个 IP · N 个连接 / 未使用; 本期流量 used / limit), fold after 5 rows with 展开全部, one ⓘ on the header
- [ ] R4b-5. Cost: Go benchmark on the prod copy (median of 3) before / after, response size
- [ ] R4b-6. Lab on a fresh read-only prod copy: usb2 / ns-pccly / ns-robot / empty; line-order concept case (不通 in the middle → first + open; refresh state changes → Δy 0); 我的节点 real data + a 概念 row per state; 展开全部; ⓘ; polling stops when hidden; copies deleted after
- [ ] R4b-7. Gallery: 「第四轮 · 补充」 on top, round-4 index → r4.html
- [ ] R4b-8. Gates: tsc, eslint (changed), build, vet, go test SQLite + PG handler/repo/contract
- [ ] R4b-9. Push, CI green, summary (runs/tg-status-redesign-419-r5/summary.md); NOT released
