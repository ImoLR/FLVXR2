# 395 — 利群汇聚「预热」chip shows how many ms the pool saves (server entries + 手机本地), shared 📱 tag

Task `leikwan-warm-ms-395` (Claude xhigh, BUILD ONLY — no release, no OTA, no host install, no App release).
Base: tag `3.0.27-fork.205` (c78750b4). FLVX branch `feature/3.0.27-395-leikwan-warm-ms` (worktree `flvxx-395`).
Plan 396 (`phone-local-warm-396`) builds on this branch and on App branch `feature/panel-app-1.0.12`.

## Why

FLVX tunnels / forwards show 「预热 −283 ms」 (plans 244 / 249 / 285). 利群汇聚 only showed 「预热 4」 (server
entries) or 「预热」/「不预热」 (手机本地). User 12-05: 「还是要显示上」 — one 预热 tag with the saving, the same
dropdown as FLVX, a small phone icon for 手机本地.

## Measurement (exact definition)

FLVX plan 244: `cold` = the pool's own refill dials + streams that found no pooled conn (connect-to-ready of a fresh
TCP+TLS dial to the next hop), `warm` = streams that took a pooled conn (their extra wait, incl. the redial when the
taken conn was dead); saved = mean(cold) − mean(warm extra), 1 h window, ≥ 10 warm streams.

The 利群 front (and the App's 利群 engine) pool sits **in front of the vendor client on 127.0.0.1**: its own refill
dial is a loopback connect (~0.1 ms, the kernel finishes it before the client even calls accept); the vendor client
builds its connection to the 利群 relay after accepting, invisible to the front. So the front's dial time cannot be
the cold baseline. The real streams' first-response time (`wait_ms`, already logged per stream) cannot either: it
is dominated by the destination — Baidu 11-17 → 11-19 export (raw/before, 263): warm p50 100 ms / mean 140 (2475)
vs cold (all `rest`) p50 61 ms / mean 119 (49) → a naive comparison would show 「预热 +39 ms」, which is wrong
(the controlled GZ 11-08 probe test measured 263 51 → 35 ms, i.e. −16 ms). Real misses are also too rare (≈ 1/h on
263, 0 since bytes4) to be a baseline.

Chosen (same idea as 244, adapted):

- **现连 (cold)** = the vendor client's own reading of a fresh TCP connection over this forward's path:
  `latest_tcp.rtt_ms` in `/run/ultra/forward-<id>.status.json` (same field 诊断 / plan 310 read). It is
  re-measured by the client at each TCP path selection (every few minutes while the forward is used; key
  `selection_ref` + `selected_at`). Each new selection = one sample; samples > 2000 ms or ≤ 0 are dropped (plan 310
  sanity cap); 现连 = **median** of the samples of the last hour (≈ 6–15 samples/h on a used forward; the median
  because one 600 ms reading in 10 would move a mean by 60 ms). Needs ≥ 3 samples. No connection is made for it —
  the client measures it anyway. (Cross-check: plan-310 TCP medians 263 13–21 / 280 32–43 / 282 56–58 / 264 92 ms vs
  the GZ 11-08 controlled cold→warm savings 16 / 39 / 58 / 81 ms.)
- **预热 (warm extra)** = mean over the window's warm streams (streams that took a pooled conn) of
  `take time` (first client bytes → pooled conn handed over, µs) `+ lost time` (a taken conn that turned out dead:
  no reply byte and the upstream ended within the 3 s zero window while the client still waited — first byte → that
  end) `+ 现连` for each such dead conn (the redial). Same as FLVX's "extra incl. failed attempt + cold redial".
- **省下 (saved)** = 现连 − 预热. **命中** = warm / (warm + miss); miss = a stream of a pooled forward that sent its
  first bytes but found no usable pooled conn (pool empty / resting / paused by 日志快切). Silent (server-first)
  streams, closed-before-sending streams, ssfilter-blocked junk and 备线-path streams are not counted.
- Window: 1 h rolling, in memory, 12 × 5 min buckets per forward (fixed size), kept by the engine (front / App).
- States (as FLVX): green −ms (saved ≥ 0), red +ms (< 0; 「常被对方断开」 when dead ≥ 5 % of warm), light grey
  「预热中 · 数据不足」 (< 10 warm streams in the hour, or < 3 现连 samples), grey 不预热 / 预热 · 入口不支持 as
  today (plans 295 / 350). No stats (old front / old agent / old App) → today's chips unchanged.
- NO new probe or test connection anywhere (user rule no-test-probe-conns): counters on streams the engine already
  carries + a file the vendor client already writes.

## Data path

1. **利群 front** (LeiKwan repo `scripts/vps-front-relay`, branch `feat/warm-ms-stats` from `live/warm-bytes4`
   4d37354 = the build live on 百度云广州 / 阿里广州): per pooled forward counters (O(1) per stream, fixed ring),
   once a minute (existing 1 s reconcile loop, no new goroutine) reads the client status of pooled forwards and
   rewrites `/run/leikwan-front-test/warm-ms.json` (tmpfs, `LEIKWAN_FRONT_WARM_MS_FILE` overrides). No new log line.
2. **FLVX agent** (go-gost/x/socket 利群 host loop, 1 min): reads that file (≤ 64 KB, ignored when `at` is > 3 min
   old), puts `warm` on each `LKForward` of the host report, `state.warmMs = 1` (capability). The report key ignores
   `warm` (rides along like the plan-310 rtt; no extra report).
3. **Panel**: the 利群 rule list (admin) adds `warmState` (WarmPoolState shape, `kind: "leikwan"`) from the shown
   entry's latest stored report (fresh 3 / 7 min like plan 310). No new DB write, no new poll.
4. **App 1.0.12-panel**: same counters in WarmRelay / LogSwitchRelay (hook, no-op in pub / lab), 现连 samples from
   the core statuses PanelPlane already receives; `getState().forwards[].warmStats` (same shape as the front's
   per-forward object); feature `"warmms"`. The page computes the view client-side (same rules,
   `pages/leikwan/panel/warm-ms.ts` ↔ `leikwan_warm_ms.go`).

### Engine stats object (front file per forward, App `warmStats`) — v1

```json
{ "size": 10, "warmN": 120, "missN": 2, "deadN": 1, "takeMs": 0.4, "lostMs": 812.0,
  "coldN": 9, "coldMs": 24.0, "windowS": 3600 }
```
Front file: `{"v":1,"build":"…","at":<unix s>,"windowS":3600,"forwards":{"263":{…}}}`.

## Shared tag contract (for plan 396)

`vite-frontend/src/pages/tunnel/warm-pool-tag.tsx`:

```ts
<WarmPoolTag state={WarmPoolState} size?: "chip" | "pick" className?: string phone?: boolean />
```
- `phone` → lucide `Smartphone` icon in the icon slot instead of `Zap` (「📱 预热 −52 ms ▾」); aria-label starts
  with 「手机本地 」.
- `WarmPoolState` new optional fields: `kind: "leikwan"` (besides tunnel / forward); `poolSize` (预热条数 — present →
  the detail line reads 「预热条数 N · 命中 x% · 现连 a ms → 预热 b ms · 近 1 小时」 and the 利群 footnote);
  `note` (why 预热中 · 数据不足, e.g. 现连读数不足).
- `WarmPoolHop` new optional fields: `phone` (Smartphone icon before `from`, e.g. 「手机本地 → 百度云广州」),
  `lk` (hop measured by a 利群 front / the App: 命中 / 现连 → 预热 wording), `poolSize`.
- 396: put the phone hop FIRST in `hops` with `phone: true, lk: true` and pass `phone` to the tag; the summary
  numbers stay the caller's (FLVX rule view + phone hop). Without any new field the tag renders exactly as fork.205
  (checked by pixel diff, gallery).
- View helper for engine stats: `lkWarmView(stats, {from, to, phone, poolSize})` in
  `pages/leikwan/panel/warm-ms.ts` (TS) / `lkWarmViewOf` in `go-backend/internal/http/handler/leikwan_warm_ms.go`.

## Checklist

- [x] Plan number checked (origin branches / briefs / ledger: 395 free), worktree + branch from fork.205
- [x] Measurement analysed (front loopback dial, real-stream wait confound, latest_tcp samples) and fixed above
- [x] Front: counters + 现连 sampler + stats file (`warm_ms.go`), hooks in relay / main, unit tests, staged binary
      + sha256 + install / rollback notes (run dir), lab RSS before / after — LeiKwan `feat/warm-ms-stats` aea5d6e,
      binary f829c27c (base ab4b7795 rebuilds bit-identical), `go test` ok (+ race subset), netns run with the built
      binary ok (263 warmN 8 / missN 3 / deadN 1 / 现连 41.5), kit `runs/leikwan-warm-ms-395/stage/front-warmms/`
- [x] Agent: read stats file → `LKForward.Warm`, `state.warmMs`, report key ignores it, tests (d3dda673; socket pkg ok)
- [x] Backend: `leikwan_warm_ms.go` view + `warmState` on admin 利群 rule rows, tests (fd976c01)
- [x] Frontend: WarmPoolTag `phone` / `poolSize` / hop fields; `warm-ms.ts`; WarmChip / PhoneWarmChip use it with
      fallback; `PhoneForward.warmStats` type; tsc 0, eslint 0 (changed files), build ok (485a92b0)
- [x] App 1.0.12-panel (vc6): WarmMs tally, hooks, PanelPlane samples, PanelState `warmStats`, feature `warmms`,
      `docs/panel-app-bridge.md`, unit tests, assemble APK (sha256) — `feature/panel-app-1.0.12` 676d1c3; panel unit
      tests 495, 14 fail = the same 14 as untouched 1.0.11 (AppIconTest, BridgeNotificationTest); APK sha 0bc25d72…
- [x] Lab: prod DB copy panel + fake vendor client + staged front + lab agent → real counters end to end; mock bridge
      for App rows; shots (390×844 DSF 1 + 1.25, light + dark, desktop 1440) before / after; FLVX tags pixel-identical
      — `unshare -n -m`: real staged front + fake client (setup 38/90/45/52 ms) + client netns over veth, the agent's
      real read() (warmmslab harness) → the panel's real ingest on a prod DB copy → paneld-new vs prod paneld-205.
      百度云广州 rows: 广港 −40 ms (front waits p50 warm 31 / cold 72 ms), 福台 Hinet −55, 广台 Hinet +183 · 常被对方断开
      (20 % dead pooled streams), 沪日 数据不足, 281 / 615 「预热 4」 (no pool on the front), 京德 不预热 (lab config);
      主入口 阿里广州 (old agent) = fork.205 chips, 火山上海 = 入口不支持. FLVX tunnel / rule tags + dropdowns: 30 / 30
      crops identical (3 full-page views differ only at the sidebar version label / a 2 px pager strip)
- [x] Gallery `/root/mmwx-preview/leikwan-warm-ms-395/` (captions 简体中文) → http://104.145.236.29:8791/leikwan-warm-ms-395/
- [x] Gates: go test (handler / contract touching leikwan + warm), go-gost x socket tests, tsc, eslint, build, gradle
      — backend `go test ./...` (SQLite) 29/30 packages ok incl. tests/contract; handler: only
      TestLandingRateTrackerMemoryFootprint (known heap-delta flake under load, 3/3 alone); vet 0; go-gost build + vet ok,
      x/socket ok; tsc 0, eslint 0 (changed files), build ok; front go test + race subset + netns ok; App see above
- [x] Push FLVX + front + App branches, FLVX CI green; lab DB copies removed — front RSS same traffic 8 min: base
      10.5 MB / peak 12.1 / 10 threads / 32 fds vs -warmms 10.6 / 12.1 / 9 / 36; agent report 4,583 → 5,055 B (4 forwards)
- [x] Summary (runs/leikwan-warm-ms-395/summary.md, 简体中文)

## Later deploy (not in this task)

panel release (fork.206+) → OTA of the 利群入口 agents (百度云广州 58 / 阿里广州 60; 02:00–06:00 TW) → front
install on 百度 / 阿里 (backup, panel 利群接管 off → install → 采用主机现值 → on, as warm-bytes4-live; binary swap
only, no unit / file change) → App 1.0.12-panel prerelease. Any order works: each missing piece = today's chip.
火山广州 (old front build) / 火山上海 (no pool) keep today's chips.
