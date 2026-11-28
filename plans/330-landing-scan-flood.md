# 330 — 「禁止端口扫描」 第 4 项「单目标洪水」（先仅告警一周）— BUILD ONLY

Base: tag `3.0.27-fork.181` (branch started at fork.180, rebased) · branch `feature/3.0.27-landing-scan-flood` · build only
(release ≈ fork.182 after the user approves the screens). Brief: `/root/flvx-workers/runs/landing-scan-flood/brief.md`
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
- [ ] Agent: Core pin v1.4.96 (previous = v1.4.83), capability `landing_scan_guard` 2
- [ ] Agent: flood config / validation / feature / observe notices / peaks / status flood state
- [ ] Agent unit tests (fake Core: flood off byte-identical, old Core no-op, observe never blocks, block hold + unblock,
      peaks by day, bounded) + Core-upgrade test proves `scan_guard.flood.v1`
- [ ] Agent netns tests with the real Core (observe hit, block hit + 解除禁用, chain egress no hit, old Core no-op)
- [ ] Panel: model columns + `landing_scan_peak` table, landingegress texts (reason / user message / labels)
- [ ] Panel: settings get/save (flood, window, mode), payload + signature, status (notices, peaks, flood state)
- [ ] Panel: events (observe rows, labels), admin notice, TG rate limit, peak view, user view only in block mode
- [ ] Panel tests (handler + contract, SQLite + PostgreSQL): byte-identical payload for old agents / off / shares,
      observe never disables, block disables + unblock, peaks max + prune, TG rate limit
- [ ] UI: 内置 row flood line + mode switch + peak line (admin), user locked view (block only), event list, node card
      reason, 「需要升级节点」 / 「共享服务器暂不支持」 / Core 需重启; desktop + H5
- [ ] Gates: go build + vet (go-backend, go-gost, go-gost/x), go test (+ contract SQLite + PG), frontend tsc / build /
      lint vs base
- [ ] Resource numbers (agent CPU / RSS at 200 and 2000 new conns/s, panel writes)
- [ ] Screens gallery `/root/mmwx-preview/landing-scan-flood/` (:8791), desktop 1440 + H5 390, light + dark
- [ ] Release notes `runs/landing-scan-flood/release-notes.md`, push, CI green
- [ ] final.md + summary.md
