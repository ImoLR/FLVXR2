# Plan 359 — 利群「到落地」 = 全程 + (landing TCP rtt − 端内), no exit ICMP echo

User 12-02 ~16:40 TW: 「按你推荐的改」. 端内 stays exactly as is (it is accurate). Only the rule rows' 「到落地」 changes;
出口 → 落地 may appear in the tooltip / on tap, not as a new visible field. BUILD ONLY (no release, no tag, no prod
change, no OTA here). fork.194 went out 12-02 17:13 TW with plan 355 alone → 359 ships as **fork.195** after the
user's OK; the branch already merges `maintenance/3.0.27-fork.194-leikwan-close-bottom` @ 3a41b6b8 (no conflict, the
diff against it is only this plan's 12 files; tsc / eslint / npm build / go build + vet re-run on the merged tree).

## Root cause (measured 12-02, memories `bestvm-de-node` CORRECTION + `leikwan-exit-per-line`)

Plan 310 r3 (`leikwan_land.go`): 到落地 = UDP 全程 + ONE ICMP echo a minute from the landing to the 利群 exit IP.
利群京德 (rule 9, vendor fwd 672, landing node 257 「利群京德 DE」 on Bestvm DE 9929 :30000) rotates between two
Cogent FRA exits:

- 154.56.100.x answers ping in FRA (2.6 ms from DE); landing TCP minrtt of its connection 116.7 ms.
- 38.57.237.x is a pure front: ping 112 ms from everywhere (the echo travels the whole 专线 back to the vendor
  relay); landing TCP minrtt 112.4 ms.

TCP on the landing always ends at the vendor relay right behind the 专线入口, so the landing's TCP rtt C = 端内 +
exit → landing for both exits; real traffic is identical. With the front exit the tag counted 端内 twice
(157 ↔ 264). Plan 306 already found real ≈ 入口段 + C.

## New formula

- 到落地 (rule rows) = 全程 (UDP, unchanged source) + X, **X = max(0, C − 端内)**.
  For the entry whose reading the 端内 is, this is exactly max(全程, 入口段 + C).
- C = the landing kernel TCP **min_rtt** of the 利群 vendor connections on that rule's own landing port
  (LandingPeerRtt, passive sock_diag on the landing). Peers = `lkExitCands` (public, not an FLVX node address →
  备线 tunnel exits excluded; on prod 89.43.141.189 (Mkcloud 深港ixp1 egress) and 43.199.143.188 (AWS HK) are in
  the node address list) and **mainland addresses only when nothing else is there** (same rule as 诊断's
  `lkPickExit`: every 利群 exit is outside the mainland, a mainland source is a direct client). Several vendor peers
  → **median** of their min_rtt: a line's exits all end at the same vendor relay (prod 12-02: 广港 3–4 exits
  5.8–8.2 ms, 福台 Hinet 3 exits 8.8–10.6 ms), the median ignores one odd source (a stray scanner connection),
  and connection counts only say how big the warm pool is, not which path is right.
- 端内 = **the rule's own reading** on the row's entry (the same report as the row's 全程: UDP 全程 − 入口段 of
  that forward, same gates as the header: plan-310-r3 report, fresh, UDP pick, 入口段 with a live connection), else
  the 专线 header's value (same auto pick + 3-min gate). Why not always the header's: prod 12-02 08:51 UTC the 福台
  header came from 福台 Hinet (全程 35) and was applied to 福台 Seednet (全程 27) → 8 ms too low; only a 端内 from
  the same reading as the 全程 makes 全程 + C − 端内 = 入口段 + C exactly. The tooltip says which one
  (「端内」 / 「专线端内」).
- No C or no 端内 → no tag (grey 「— ms」 with the reason in latencyNote), never an ICMP fallback.
- App 手机本地 rows: the web page inside the App computes phone 全程 + `landLatency.ms` (`rule-latency.tsx`
  rowValue); the App only reports `PhoneForward.total` (PanelDiag.java) → no App change.
- LandingPeerRtt is read every pass (1 min) per (landing node, port), ≤ 4 at a time, 12 s timeout; a failed or
  empty read keeps the last C ≤ 5 min. Idle panel (no 利群 rule with a native landing) = one rule query a minute.
- The per-minute ICMP exit echo is removed. 诊断 keeps its on-demand exit ping (3 echoes) as a reference only:
  its 「专线出口 → 落地」 row becomes C − 端内 too (端内 = 诊断's own, unchanged), the ping shows as
  「出口 IP ping X ms（参考，不代表实际延迟）」, so 诊断 到落地 = 入口段 + 端内 + (C − 端内) agrees with the row.

## Known limit (relay exits)

When the vendor's TCP ends at the exit itself (福台 in plan 306: C ≈ ping), the true value is 全程 + C, and
max(0, C − 端内) is low by up to min(C, 端内). There is no passive way to tell the two kinds apart (a pure front
like 京德 38.57.237.x also has ping ≈ C). Measured 12-02 through the real lines (table below): today's 福台 values
are ~5 ms too high, the new ones ~5 ms too low; 京德's old value jumped to 202.5 in one round (exit ping 48.5).

## Tasks

- [x] Plan doc
- [x] Backend `leikwan_land.go`: per-minute LandingPeerRtt → C (median of vendor min_rtt), drop pings/echo state
- [x] Backend `lkLandFor` / `lkRuleLatencyFor`: X = max(0, C − 端内) (own reading, else header); fields connMs / endInMs / endInSrc; no approx
- [x] Backend 诊断 (`leikwan_diag.go`): 出口 → 落地 = C − 端内, exit ping as reference text; summary `landingConn`
- [x] Frontend tooltip / ⓘ (`rule-latency.tsx`) + 诊断 到落地 pill title (`diagnose-modal.tsx`), API types
- [x] Unit tests: front exit, normal exit, relay exit (福台, C ≈ ping), C < 端内 clamp, missing C (备线 only / failed reads past the hold), missing 端内, own vs header 端内, 备线 peer excluded, mainland peer, median, 1-min reads, hold, offline, no echo sent
- [x] Gates: go vet ok; SQLite `go test ./...` 30/30; PG (`FLVX_POSTGRES_TEST_DSN` local 127.0.0.1:15471) handler 546 s / repo 794 s / contract 935 s ok; `-race` on the new tests ok; npm build ok; tsc 0; eslint 0 on the 3 changed files
- [x] Live read-only check: old vs new per 利群 rule from prod (`ss -ti` on the landings = what LandingPeerRtt reads, panel rule/line lists, 利群入口 reports) + a real round trip through each line (table below)
- [x] Screenshots (lab panel on a prod DB copy, prod readings replayed) → gallery http://104.145.236.29:8791/leikwan-land-tcp/
- [x] Merge the fork.194 branch (355 + plan 360 doc) — fork.195 base
- [x] Push branch, CI green — 900e3898 CI 46857996874 success; merged head 17f83ff7 CI 46858350392 success (Go backend, frontend, agent, PG contract)
- [x] RELEASE-LEDGER row 359 (待发布 → fork.195, panel only, no DB change, no OTA, App unchanged), memory `leikwan-rule-latency` updated
- [x] Released as fork.195 (user 12-02 evening 「可以发布的。」; release doc plan 363): swap 18:54:40–18:54:48 TW; after: all 7 利群 rows show 到落地 (京德 161 on exit 38.57, was 259.5), exit ICMP echo gone, 诊断 「出口 IP ping … 参考」

**Status: RELEASED 12-02 18:54 TW as fork.195 (plan 363).** Built 12-02 ~18:35 TW. Release = fork.195 on the fork.194 branch after the user's OK:
backend + frontend swap only, no DB migration, no agent OTA (LandingPeerRtt exists on every 利群 landing since fork.165).

## Resource efficiency

- Passive read only (sock_diag on the landing, no packets on the wire); ICMP echoes removed (−1 echo / rule / min).
- Reads per minute = number of distinct (landing node, port) of 利群 rules with a native landing (prod: 6).
- No DB writes, no new tables, logs rate-limited (≤ 1 per 10 min); agent logs LandingPeerRtt as a routine command.

## Live check (old vs new), 12-02 16:51–18:01 TW, read-only

Method (work dir `runs/leikwan-land-tcp-359/work`, `snap.sh` + `consolidate.py`): per round the prod rule + line lists
(old 到落地, 全程, exit ping), the 利群入口 reports in the DB (per-forward 全程 / 入口段), `ss -tin` on every landing port
(min_rtt per source = what LandingPeerRtt returns; 备线 exits 89.43.141.189 / 43.199.143.188 left out), and a real
round trip: SS2022 client on 阿里广州 → 百度云广州 (主入口) listen port → 利群专线 → landing → 1.1.1.1:80, 10 keep-alive
GETs on one stream, min, minus 阿里广州 → 百度云广州 TCP connect and the landing's own HTTP rtt to 1.1.1.1. The real
value still holds the vendor relays' / landing Core's processing, so it reads 2–5 ms above both formulas. New =
全程 + max(0, C − own 端内). Round 100152: 京德 had both exits on the port (38.57.237.10 112.4 / 154.56.100.229 116.7)
and the old tag pinged the front → 268.5 (real 157.2, new 156.4). 福台 Seednet missing in that round: Fachost seednet
黑五 changed its public IP at 18:00:31 TW (the IP-change job, not this task) and the forward had no connection yet.

| 规则 | 时间 (UTC) | 全程 | 端内 | C (落地 TCP) | 出口 ping | 旧 到落地 | 新 到落地 | 实测往返 |
|---|---|---|---|---|---|---|---|---|
| 🇭🇰 利群广港 | 085142 | 12 | 6.3 | 6.1 | 3.5 | 15.5 | 12 | 12.6 |
| 🇭🇰 利群广港 | 085415 | 12 | 8.3 | 6.75 | 3.5 | 15.5 | 12 | 12.4 |
| 🇭🇰 利群广港 | 085550 | 12 | 8.8 | 7.6 | 4.5 | 16.5 | 12 | 15.0 |
| 🇭🇰 利群广港 | 085845 | None | 59993.9 | 8.2 | None | None | None | 16.4 |
| 🇭🇰 利群广港 | 090141 | 14 | 8.6 | 8.0 | 2.5 | 16.5 | 14 | 14.5 |
| 🇭🇰 利群广港 | 100152 | 11 | 7.9 | 6.3 | 3.5 | 14.5 | 11 | 13.7 |
| 🇯🇵 利群沪日 | 085142 | 62 | 29.4 | 29.85 | 1.5 | 63.5 | 62.5 | 66.8 |
| 🇯🇵 利群沪日 | 085415 | 62 | 30.6 | 29.3 | 1.5 | 63.5 | 62 | 72.2 |
| 🇯🇵 利群沪日 | 085550 | 58 | None | 29.75 | 1.5 | 59.5 | None | 68.0 |
| 🇯🇵 利群沪日 | 085845 | 62 | 29.6 | 29.6 | 2.5 | 64.5 | 62 | 65.2 |
| 🇯🇵 利群沪日 | 090141 | 62 | 31.6 | 30.1 | 2.5 | 64.5 | 62 | 67.4 |
| 🇯🇵 利群沪日 | 100152 | 66 | 33.7 | 29.6 | 2.5 | 68.5 | 66 | 70.5 |
| 🇹🇼 利群广台 Hinet | 085142 | 23 | 18.7 | 23.05 | 6.5 | 29.5 | 27.4 | 28.5 |
| 🇹🇼 利群广台 Hinet | 085415 | 23 | 19.2 | 23.049999999999997 | 6.5 | 29.5 | 26.8 | 33.5 |
| 🇹🇼 利群广台 Hinet | 085550 | 23 | 19.7 | 22.1 | 6.5 | 29.5 | 25.4 | 27.7 |
| 🇹🇼 利群广台 Hinet | 085845 | 23 | 19.2 | 22.85 | 18.5 | 41.5 | 26.6 | 26.2 |
| 🇹🇼 利群广台 Hinet | 090141 | 22 | 18.9 | 22.85 | 6.5 | 28.5 | 26.0 | 25.4 |
| 🇹🇼 利群广台 Hinet | 100152 | 22 | 18.2 | 23.25 | 6.5 | 28.5 | 27.1 | 28.2 |
| 🇹🇼 利群福台 Hinet | 085142 | 35 | 10.2 | 9.3 | 10.5 | 45.5 | 35 | 33.5 |
| 🇹🇼 利群福台 Hinet | 085415 | 25 | 8.1 | 9.5 | 10.5 | 35.5 | 26.4 | 33.7 |
| 🇹🇼 利群福台 Hinet | 085550 | 25 | 7.3 | 9.4 | 10.5 | 35.5 | 27.1 | 29.8 |
| 🇹🇼 利群福台 Hinet | 085845 | 25 | 7.2 | 9.2 | 13.5 | 38.5 | 27.0 | 30.4 |
| 🇹🇼 利群福台 Hinet | 090141 | 25 | 7.7 | 9.4 | 9.5 | 34.5 | 26.7 | 31.2 |
| 🇹🇼 利群福台 Hinet | 100152 | 35 | 9.3 | 8.850000000000001 | 9.5 | 44.5 | 35 | 41.0 |
| 🇹🇼 利群福台 Seednet | 085142 | 27 | 10.2 | 10.7 | 12.5 | 39.5 | 27.5 | 37.1 |
| 🇹🇼 利群福台 Seednet | 085415 | 27 | 7.4 | 11.2 | 12.5 | 39.5 | 30.8 | 34.1 |
| 🇹🇼 利群福台 Seednet | 085550 | 27 | 8.3 | 10.6 | 12.5 | 39.5 | 29.3 | 34.9 |
| 🇹🇼 利群福台 Seednet | 085845 | 27 | 8.7 | 10.7 | 12.5 | 39.5 | 29.0 | 34.6 |
| 🇹🇼 利群福台 Seednet | 090141 | 27 | 8.2 | 10.8 | 11.5 | 38.5 | 29.6 | 33.3 |
| 🇹🇼 利群福台 Seednet | 100152 | 28 | 7.3 | None | 10.5 | 38.5 | None | None |
| 🇩🇪 利群京德 | 085142 | 150 | 112.2 | 112.3 | 2.5 | 152.5 | 150.1 | 154.7 |
| 🇩🇪 利群京德 | 085415 | 150 | 112.0 | 116.0 | 4.5 | 154.5 | 153.9 | 159.1 |
| 🇩🇪 利群京德 | 085550 | 154 | 113.7 | 116.0 | 48.5 | 202.5 | 156.3 | 162.1 |
| 🇩🇪 利群京德 | 085845 | 154 | 114.9 | 116.0 | 2.5 | 156.5 | 155.1 | 162.6 |
| 🇩🇪 利群京德 | 090141 | 160 | 121.0 | 116.3 | 2.5 | 162.5 | 160 | 155.5 |
| 🇩🇪 利群京德 | 100152 | 156 | 116.2 | 116.6 | 112.5 | 268.5 | 156.4 | 157.2 |

| 规则 | 旧 到落地 (中位) | 新 到落地 (中位) | 实测往返 (中位) | 旧−实测 | 新−实测 |
|---|---|---|---|---|---|
| 🇭🇰 利群广港 | 15.5 | 12 | 14.1 | 1.4 | -2.1 |
| 🇯🇵 利群沪日 | 64.0 | 62 | 67.7 | -3.7 | -5.7 |
| 🇹🇼 利群广台 Hinet | 29.5 | 26.7 | 27.9 | 1.6 | -1.2 |
| 🇹🇼 利群福台 Hinet | 37.0 | 27.1 | 32.4 | 4.6 | -5.3 |
| 🇹🇼 利群福台 Seednet | 39.5 | 29.3 | 34.6 | 4.9 | -5.3 |
| 🇩🇪 利群京德 | 159.5 | 155.7 | 158.1 | 1.4 | -2.4 |

