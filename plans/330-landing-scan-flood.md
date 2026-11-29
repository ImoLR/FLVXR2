# 330 — 「禁止端口扫描」 第 4 项「单目标洪水」（先仅告警一周）— RELEASED fork.184 (11-29 13:07 TW) + fleet OTA done 11-30 02:01 TW (仅告警 observe week started)

Base: tag `3.0.27-fork.182` (branch started at fork.180, rebased onto fork.181, then onto fork.182 = plans 334/335 released meanwhile) · branch `feature/3.0.27-landing-scan-flood` · build only
(release = **fork.184** together with plan 337: fork.183 was taken by plan 334 r2; user approved 330 on 2026-11-29 ~04:10 TW on condition that every rule alert also reaches TG → plan 337). Brief: `/root/flvx-workers/runs/landing-scan-flood/brief.md`
(user 2026-11-28 ~22:15 TW 「可以，你把第一点做进去吧」). Core: mmwx `core-scan-flood` → Custom **v1.4.96** (not Latest),
Core f1311cd, contract `/root/flvx-workers/contracts/landing-scan-guard-v1.md` §10 (`scan_guard.flood.v1`).

## Design
- Check: one landing node dials ≥ `flood` (200) new TCP connections to the same IP:port within `flood_window_s` (10 s).
  Direct (freedom) egress only — chain proxy / WARP / blackhole never count (Core side, §10.2).
- Mode: 仅告警 (observe, default) | 直接禁用 (block) | 关闭 (off: an escape hatch, same as before the feature).
- Agent (`landing_scan_guard` 2): flood keys go to the Core only when it lists `scan_guard.flood.v1` and the panel set
  flood; `/v1/scan?after=…&peak=reset` on the existing 10 s tick only while flood is sent; observe hits → Status
  `scan_guard.notices` (never held, never block); block hits = plan-202 hits (held, panel disables, 解除禁用);
  `flood_peak` → per node per day (UTC+8) max in Status `scan_guard.flood_peaks` (today + yesterday, idempotent);
  Status `scan_guard.flood` = off | on | core_update.
- Panel: setting columns `scan_flood` / `scan_flood_window_s` / `scan_flood_mode`; payload flood keys only to agents
  ≥ 2 and mode ≠ off (older agents / shares: byte-identical payload + signature); observe notices → event rows
  (`observe` = true, 「单目标洪水·仅告警」), admin notice line, TG (≤ 1 per node per hour, ≤ 1 message per minute);
  peaks → `landing_scan_peak` (node, day) max-upsert, only when the peak rises (in-memory cache), pruned > 30 days;
  admin 内置 row: flood line + mode + 「最近 7 天最高」; users see the flood line only in 直接禁用.
- Shared mmwx servers: nothing new sent; flood row 「共享服务器暂不支持」. Boil Hinet 158 untouched.

## Checklist
- [x] Gate: core-scan-flood final.md = released v1.4.96 with hashes; contract §10 read
- [x] Rebase onto 3.0.27-fork.181 (released meanwhile)
- [x] Agent: Core pin v1.4.96 (previous = v1.4.83), capability `landing_scan_guard` 2
- [x] Agent: flood config / validation / feature / observe notices / peaks / status flood state
- [x] Agent unit tests (fake Core: flood off byte-identical, old Core no-op, observe never blocks, block hold + unblock,
      peaks by day, bounded) + Core-upgrade test proves `scan_guard.flood.v1`
- [x] Agent netns tests with the real Core (observe hit, block hit + 解除禁用, chain egress no hit, old Core no-op)
- [x] Panel: model columns + `landing_scan_peak` table, landingegress texts (reason / user message / labels)
- [x] Panel: settings get/save (flood, window, mode), payload + signature, status (notices, peaks, flood state)
- [x] Panel: events (observe rows, labels), admin notice, TG rate limit, peak view, user view only in block mode
- [x] Panel tests (handler + contract, SQLite + PostgreSQL): byte-identical payload for old agents / off / shares,
      observe never disables, block disables + unblock, peaks max + prune, TG rate limit
- [x] UI: 内置 row flood line + mode switch + peak line (admin), user locked view (block only), event list, node card
      reason, 「需要升级节点」 / 「共享服务器暂不支持」 / Core 需重启; desktop + H5
- [x] Gates: go build + vet (go-backend, go-gost, go-gost/x), go test (+ contract SQLite + PG), frontend tsc / build /
      lint vs base
- [x] Resource numbers (agent CPU / RSS at 200 and 2000 new conns/s, panel writes)
- [x] Screens gallery `/root/mmwx-preview/landing-scan-flood/` (:8791), desktop 1440 + H5 390, light + dark
- [x] Release notes `runs/landing-scan-flood/release-notes.md`, push, CI green
- [x] final.md + summary.md

## Results
- Commits: efb4006d (agent + Core pin), bb761b82 (panel), 7134ece2 (lab numbers), 3bbe148e (UI), + this doc.
- Agent: unit tests (fake Core) all pass; real-Core upgrade v1.4.83 → v1.4.96 passes; `TestScanFloodNetnsE2E` (own netns
  flvxsf-*): observe 300/300 served, 1 notice, peak 300, no repeat; block 199 reached, 200th refused, 解除禁用 back in
  347 ms; chain egress 400 dials → 0 counted; old Core v1.4.83: flood state core_update, flood passes, v1 vertical hit
  still caught. Plan-202 `TestScanGuardNetnsE2E` passes on the new Core.
- Resources (netns, 20 s per run, both orders): scan read per 10 s tick 0.6–6 ms; agent CPU 0.05–0.25 %; Core CPU at
  2000 new conns/s 123–129 % with or without flood (noise); 2000/s to one target in 仅告警: 40000/40000 served, 1 notice.
- Panel: handler flow test + contract tests SQLite + PostgreSQL pass. Old agents / 关闭 / shares: payload and revision
  byte-identical. Peaks written only when they rise.
- Gates on 3bbe148e: go-backend build + vet ok, `go test ./...` 29/30 packages ok — `TestUserAccessCleanupContract/postgres`
  failed once in the full run (tunnel-grant user names, untouched area) and passed 2/2 alone on the branch and 2/2 on the
  fork.181 base, and the whole contract package re-run passed (SQLite + PG) → flaky; go-gost/x + go-gost build / vet / test ok; frontend tsc ok, build ok, eslint on the changed files
  0 errors / 0 warnings (base 0 / 0). CI 46175666309 green.
- Screens: http://104.145.236.29:8791/landing-scan-flood/ (48 PNG, desktop 1440 + H5 390, light + dark, TG sample text),
  lab = branch paneld on a copy of the prod DB in a loopback-only netns, test user test-flood (lab only); 72/72 checks,
  0 page errors. DB copy deleted afterwards.
- Release notes: `/root/flvx-workers/runs/landing-scan-flood/release-notes.md`.

### Rebase onto fork.182 (plans 334 / 335, released while this was built)
- One conflict: `landingScanAdminView` (plan 335c renamed the share node counts to `liveNodes` for every server and shows
  「暂无节点」 for a native server without nodes). Resolved; `landingScanFloodState` takes the same node count and shows
  「暂无节点」 too (after the 需要升级节点 / Core 需重启 checks, like 335c), UI state `idle` (slate).
- Gates on the rebased head: go-backend build + vet ok; full `internal/http/handler` package ok; scan contract tests
  SQLite + PostgreSQL ok; go-gost/x `landing` + `socket` ok, build + vet ok; go-gost build ok; frontend tsc ok, eslint on
  the changed files ok, build ok. The full-suite runs above were on the pre-rebase head.
- Screens were taken on the fork.181 base: the only visible difference after the rebase is outside the flood block
  (plan 335: Tcscloud Seednet's v1 chip says 「暂无节点」 instead of 「等待同步」) — noted on the gallery page.

### Round 2 (2026-11-29, worker landing-scan-flood-r2) — user approval + plan 337
- User 11-29 ~04:10 TW: the 330 design (仅告警 a week, then block) is approved on condition that every rule alert / warning
  also reaches the admin on Telegram → plan 337 (`plans/337-rule-alerts-telegram.md`), same branch. 「关闭」 kept (coordinator).
- fork.183 was taken by plan 334 r2 (public-IP resend hotfix, tag → c7a13784) → this release is **fork.184**; the branch
  merged `feature/3.0.27-334-public-ip-whoami` @ c7a13784 (carries 7547c7fa).
- Released with plan 337 as fork.184 (panel 11-29 13:07 TW). All 10 native landings show 单目标洪水 生效中（仅告警） after the agent
  OTA + one Core restart each (NexKR canary 13:31; last host Mkcloud 沪日ixp 440 11-30 02:01). Observe week runs until ~12-06;
  then read 「最近 7 天最高」 and propose the threshold before switching to 直接禁用. Details: plans/337.

