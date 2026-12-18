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
- [ ] 1. Backend: read-only accessor for the latest round's exit → target numbers (`ruleBest.view` + exit of the walk), last link from it (fresh / stale / dead / capped / single-exit / nftables), old edge lookup as fallback; `TGLineRows` + forward mode (same query)
- [ ] 2. Backend tests: fresh (used exit, not the best), no decision → best exit, stale → 「—」, dead → 🔴 「落地 … 连不上」, single-exit → 「—」, own landing + panel native + shared landing, header total ms; the round's pair set unchanged + manager state untouched by /tg/lines
- [ ] 3. Frontend B: nested cards (outer muted section card, inner cards per line / node / server), all behaviour kept (fold, order, ↓ + tag, 诊断, fold-after-5, refresh while visible)
- [ ] 4. Read-only prod validation: per test user + fleet-wide, how many running lines would now show a total ms vs 「正常」 (prod rule list 「含落地」 + latency data, read-only)
- [ ] 5. Lab on a fresh read-only prod DB copy: in-memory books seeded from read-only prod numbers; endpoint ms before / after (same users)
- [ ] 6. Gallery A vs B (phone 390 light + dark full-length TG frame, desktop TG window, DSF 1; latency cases: full total ms / single-exit 「—」 / exit→landing down / 诊断)
- [ ] 7. Gates: go vet, go test SQLite + PG handler/repo/contract (`-timeout 60m`), tsc, eslint (changed), npm build
- [ ] 8. Push, CI green, clean lab copy, summary (runs/tg-lines-exit-latency-427/summary.md); NOT released

## Notes
