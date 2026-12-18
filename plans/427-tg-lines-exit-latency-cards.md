# 427 — TG 线路状态: 出口→落地 latency from the existing 规则最优 data + nested-card UI (B)

Task `tg-lines-exit-latency-427` (Claude xhigh, BUILD ONLY — no release, no prod writes, no real bot calls).
Base: tag `3.0.27-fork.216` (beb348dd = prod). Branch `feature/3.0.27-427-tg-lines-exit-latency`, worktree `/root/projects/flvxx/flvxx-427`.
Brief: `/root/flvx-workers/runs/tg-lines-exit-latency-427/brief.md`. Gallery `/root/mmwx-preview/tg-lines-427/` (http://104.145.236.29:8791/tg-lines-427/).
Release later = fork.217 (separate task) after the owner picks A / B.

## Problem (owner report)
On 线路状态 the last link 出口 → 落地 is always 「—」, so the header never shows a total ms (「正常」 only); only 诊断 fills it.
Cause: `tglines.go` builds the last link with `linkFromEdges(exitStage, landNode)`, i.e. from the path-latency book (node→node edges INSIDE tunnels). Exit → landing is not in that book (shared landings and own landings have landNode = 0 and were never tried).
The same 60 s round already measures exit → rule target for 「规则最优」 (`attachRuleBestProbes`; tunnels whose exit layer is a 最优 layer with ≥ 2 exits and rule-best on). The results stay in memory as `ruleBestView.Dests[key].Exit` (exit → ms, answered only) + `Dead`, published per round by `storeViews` (whole map replaced, views immutable after publish).

## Decisions (owner: 方案甲)
- Read that existing data only. No change to probing (path-latency round, 规则最优 planning / pairs / caps / dead-retry backoff), 诊断, line monitor. Zero new probes / connections / goroutines / timers / DB queries per request.
- Last link = exit → target ms of the exit the rule currently uses (the same walk as the rule list's 「含落地」 ms: `walkRulePick`, rule-level decision; tunnel decision for an old agent); no usable walk (waiting / offline / nftables / used exit without a number) → the best fresh value among the line's exits.
- Fresh = view ≤ `pathLatencyMaxAge` (150 s); stale / missing / capped → unknown 「—」 as today. Destination dead (rule-best dead state and no answer this round) → link `down` → existing `summarize` = 🔴 「落地 … 连不上」.
- Old source (`linkFromEdges` to the landing server's node) stays as the fallback when 规则最优 has no number.
- Header rule unchanged: total ms only when every link has a number, else 「正常」 (frontend already shows 「正常 · xx ms」).
- 诊断 display unchanged (it replaces every link with its own numbers).
- UI 方案 B: each of 线路 / 我的节点 / 服务器 = outer section card on the slightly darker surface + title row + ⓘ; every line / node / server = its own inner card (normal surface, rounded, small gap) — like the 主页 「服务器流量」 card. 方案 A = fork.216 look (shots only).

## Checklist
- [x] 0. Plan doc, worktree from tag fork.216, read 419 plan / finals / memories
- [x] 1. Backend: read-only accessor for the latest round's exit → target numbers (`ruleBest.view` + exit of the walk), last link from it (fresh / stale / dead / capped / single-exit / nftables), old edge lookup as fallback; `TGLineRows` + forward mode (same query)
- [x] 2. Backend tests: fresh (used exit, not the best), no decision → best exit, stale → 「—」, dead → 🔴 「落地 … 连不上」, single-exit → 「—」, own landing + panel native + shared landing, header total ms; the round's pair set unchanged + manager state untouched by /tg/lines
- [x] 3. Frontend B: nested cards (outer muted section card, inner cards per line / node / server), all behaviour kept (fold, order, ↓ + tag, 诊断, fold-after-5, refresh while visible)
- [x] 4. Read-only prod validation: per test user + fleet-wide, how many running lines would now show a total ms vs 「正常」 (prod rule list 「含落地」 + latency data, read-only)
- [x] 5. Lab on a fresh read-only prod DB copy: in-memory books seeded from read-only prod numbers; endpoint ms before / after (same users)
- [x] 6. Gallery A vs B (phone 390 light + dark full-length TG frame, desktop TG window, DSF 1; latency cases: full total ms / single-exit 「—」 / exit→landing down / 诊断)
- [x] 7. Gates: go vet, go test SQLite + PG handler/repo/contract (`-timeout 60m`), tsc, eslint (changed), npm build
- [x] 8. Push, CI green, clean lab copy, summary (runs/tg-lines-exit-latency-427/summary.md); NOT released
- [x] 9. Owner 12-18: B chosen (+ section titles centred, a bit bigger — plan 428); design A archived as branch `archive/427-tg-lines-design-A` + tag `archive-427-design-A` (→ e83cf502); release fork.217 (plan 428)

## Notes

### Built
- Code: e83cf502 (backend), 23c216e5 (frontend B).
- Backend: `handler/tglines_exit.go` — `ruleBestManager.viewsOf` (one lock, the published views of the user's type-2 tunnels, nothing copied; views are replaced, never changed, after a round), `tgRuleBestOf` (views + the rule list's walk with a per-answer owner cache), `tgLinesCtx.exitTargetLink` (exit the rule uses → its target ms; no applied walk / nftables / no number for that exit → best exit's number; one number = that one, no walk; stale / not probed → unknown; every target of the rule dead with no answer → down). `tglines.go` lineOf: rule-best link first, the old latency-book edge to the landing server's node as fallback. `tunnel_rule_best_display.go`: `rulePickItem.exit` (unexported, never sent) = the exit the walk ended on; `rulePickOwners()` shared by the rule list and 线路状态. `repo.TGLineRows` + forward `mode` (same query).
- Frontend B: `[data-tg-section]` outer section cards (light #eef1f5 / dark #0b0f13) + `.flvx-tg-inner` inner cards (light #fff / dark #171d24, 16 px radius, soft shadow), `INNER_CARD_CLASS` in tg-ui.tsx; 线路 rows / 我的节点 rows / 服务器 rows → inner cards with an 8 px gap (`space-y-2`); 我的节点 keeps its teal tree line beside the cards; server stat tiles lose the 18 px indent (the card groups them). Only the 线路状态 page uses these (我的状态 / full panel untouched).
- Tests: `TestTGLinesExitLinkFromRuleBest` (SQLite + PG): no round → 「—」; round 1 = the exit the rule USES (DB order exit 4 → 90 ms, not the best exit's 10 ms) + header total 120; nftables → best exit; dead target → 🔴 「落地 d.example:443 连不上」; owner offline → best exit; round 2 own (two targets → the better), native + shared panel landings, single exit 「—」 / 「正常」; round 3 shared landing dead → 「落地 Boil Hinet 158 连不上」; stale (> 150 s) → 「—」; no addresses. `TestTGLinesExitLinkProbesNothing`: the round's pair set pinned (20 pairs) and identical before / after 5 answers; rule-best state (decisions, retry schedules, views, counters) untouched.

### Prod reality (read-only, DB copy 2026-12-18 08:52 UTC + the round's own planning on it)
- 78 forwards; 74 running lines. Rule-best probes exit → target for only **8 running rules** (tunnels 74 / 4 / 3; 16 probes per round). 18 running rules on multi-exit 最优 tunnels have 「规则最优」 **auto-off** (plan 180 r2: all retries failed) — 12-10 22:42 (8 Boil Hinet targets), 12-12 18:05–18:29 (4 TCS Seednet), 12-17 02:03 (2), 11-18 / 12-04 / 12-08 / 12-16 (1 each) — so their targets are no longer probed. 12 lines are single / fixed exit, 36 are type-1 (port forward) tunnels: never probed.
- Lines with a header total ms (fork.216 → this branch, same data): fleet **3 → 11** of 74. usb2 0 → 0 (both its multi-exit lines are auto-off), usb 0 → 1, imolr 1 → 2, ns-pccly 1 → 1, ns-robot 0 → 0, test (empty).
- The coordinator's earlier estimate (~52 of ~63 pairs measured) counted the auto-off rules; they are not measured now. Re-enabling 「规则最优」 on those rules (existing admin button) would bring their numbers back but also their rule-level exit switching — not done here (owner decision).
- Side note: the header total = the sum of the links, and the inner links are the best node pair per stage (419 design), so it can be lower than the rule list's 「含落地」 path ms when the rule's path is not the best pair (e.g. the test fixture: 40 vs 65 ms). Not changed (header rule unchanged per owner).

### Lab
- `runs/tg-lines-exit-latency-427/lab`: fresh read-only prod DB copy (sqlite backup API) 08:52 UTC; read-only prod snapshots of one minute: public 探针 ×2 (identical = same round) around the admin rule list (POST forward/list), 监控 nodes, 落地 monitor. Exit → target numbers = rule list 「含落地」 ms − the 探针 node→node ms of the picked path (only the exit each rule uses; 8 rules). paneld-new (branch + lab-only seed patches 419 r5 + 427 rule-best) and paneld-old (fork.216 + 419 seed patch), fake Telegram, netns; dists B (branch) / A (fork.216).
- Browser checks 23/23 (latency before / after, A / B same order, sections + inner cards + 8 px gaps, sort once + first open, 诊断 display unchanged, auto-off 「—」, single exit 「—」, 概念 dead target → 🔴 first + open, imolr 21 ms, empty state, fold Δy 0.00 ×2, 收起, 我的节点 5 → 16, refresh visible 16 s = 3 / hidden 16 s = 0 / back = 1).
- Cost (Go benchmark on the prod copy, books filled like one round, owners online so the walk runs, median of 3, fork.216 → branch): usb2 1.86 → 1.90 ms (3384 → 3419 allocs), usb 1.88 → 1.96 ms (3390 → 3426), ns-pccly 1.52 → 1.55 ms, ns-robot 0.25 → 0.31 ms (551 → 563), imolr 4.43 → 4.66 ms (11423 → 11482), empty 0.068 → 0.069 ms. No new probe / goroutine / timer / DB query.
- Gallery http://104.145.236.29:8791/tg-lines-427/ (30 shots).

### Gates (code head 23c216e5)
- go vet 0. SQLite `go test ./...`: every package ok except handler 1st pass `TestScanBlockNoticeNeverLost` 「marked rows = 0」 (the known scan-notice timing flake; scan code untouched): untouched fork.216 fails it 2/60 alone, this head 0/60 (and 1/30 while the PG contract loaded the box); the full handler package passed in the PG run right after (453 s, SQLite + PG tests).
- PG (`-timeout 60m`): handler ok 454 s, repo ok 539 s, contract ok 731 s. New tests pass on both dialects.
- tsc 0; eslint 0 on the 4 changed .tsx files; `npm run build` ok (/tg/lines chunk 21.11 → 21.20 kB, gzip 7.67 → 7.69).
- CI 50263107112 green (Go backend, frontend, agent, PG contract).
- Lab cleaned: DB copies, lab binaries / secrets / dists, prod snapshots (rule list, monitor) deleted; scripts, logs, counts, shots kept. Shared test PG: no schema of this task left (2 older `landing_contract_*` of other runs left alone).
- NOT released. Release = fork.217 (panel only, no OTA, no schema change) after the owner picks A / B.


### Released
- fork.217 (12-18 18:46 TW, release doc plan 428): B + centred section titles. Design A archived: branch `archive/427-tg-lines-design-A`, tag `archive-427-design-A` (→ e83cf502).
