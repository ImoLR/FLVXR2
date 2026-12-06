# 401 — 单目标洪水 (plan 330) observe-week review → final threshold — REPORT ONLY

Task `scan-flood-threshold-401` (Claude high, coordinator a7fe4029). User 2026-12-06 ~14:45 TW 「按你推荐的做」 = review now.
Read-only: one copy of the prod SQLite DB (`docker cp flvx-svc-backend:/app/data/gost.db{,-wal}`, deleted afterwards) +
backend log grep. No setting changed, no mode flip, no prod write, no release. Boil Hinet 158 / mmwx untouched.

## Checklist
- [x] Find the data source: prod = SQLite; tables `landing_scan_peak` (per landing node per day, UTC+8, max),
      `landing_scan_event` (`observe` rows = 仅告警 hits), `rule_alert_state`; settings `landing_egress_setting`
- [x] Copy the prod DB once (integrity ok), read peaks / events / alert state / per-server flood state
- [x] Judge the top peaks (target owner via one PTR / ipinfo lookup each, spaced)
- [x] Propose threshold, per-server overrides, flip yes/no, margin
- [x] Describe what 直接禁用 does for user / admin and how to undo
- [x] Delete the DB copy; write summary (runs/scan-flood-threshold-401/summary.md); docs-only commit + push

## Data
- Settings now: all flood columns unset = defaults 200 dials / 10 s, mode 仅告警 (global only — the code has no
  per-server override).
- Days: 11-29 (from the 13:07 TW release; fleet OTA finished 11-30 02:01, so partial) … 12-06 (until ~14:50 TW, partial)
  = **6 full days (11-30 – 12-05) + 2 partial**, 114 peak rows, 36 landing nodes.
- Flood alerts in the week: **0**. `landing_scan_event` has no `observe` row (its 8 rows are the plan-202 test hits of
  11-04); `rule_alert_state` has only the first-pass row → no 「单目标洪水检测异常」/「Core 待升级」 alert ever fired;
  backend log (since the fork.206 restart) has no scan/flood line.
- Peak = highest number of new direct (freedom) TCP dials from ONE landing node (= one user) to one IP:port in 10 s.
  The agent reports only counts > 0, so an empty day = no counted dial that day (traffic via WARP / chain, or idle).

Per server, daily max over its nodes (11-29* · 11-30 · 12-01 · 12-02 · 12-03 · 12-04 · 12-05 · 12-06*):

| 服务器 | 每天峰值 | top pattern |
|---|---|---|
| Bestvm US | 18 · 25 · 25 · 105 · 36 · 87 · 120 · 55 | 120 = thana@solbottt → 45.79.9.117:443 (Linode/Akamai cloud host, API/bot polling); 105 / 87 = ns-pccly → 1.1.1.1:53 (DNS over TCP, one conn per query) |
| PQS TW | 32 · 40 · 48 · 94 · 21 · 60 · 41 · 34 | @jiuwei 「🇨🇳 HiNet」 → 160.79.104.10:443 = Anthropic API, every day (Claude Code parallel requests) |
| Boil HKT 99u | 25 · 15 · 20 · 20 · 15 · 30 · 30 · 15 | imolr 利群263 → Telegram DC (2001:b28:f23f:f005::a :443) |
| Boil Hinet 马年 | 5 · 12 · – · 2 · 4 · 16 · 29 · 25 | umrrr → Cloudflare 172.64.155.209:443 |
| Bestvm DE 9929 | – · – · – · 25 · 2 · – · 2 · – | imolr 利群京德 → Google IPv6 :443 |
| Bestvm JP B | 17 · 4 · – · 3 · 11 · – · 2 · 4 | liuchen → Cloudflare :443 |
| Tcscloud Seednet | – · – · – · 3 · 11 · – · 2 · – | low |
| NexKR | 3 · 2 · – · – · – · – · 1 · 4 | low |
| Dmit T1 | 5 · 5 · – · – · – · – · 2 · – | low |
| Fachost seednet 黑五 | 4 · 4 · – · 2 · – · – · – · – | now 0 landing nodes (flood state empty) |
| AWS HK | never | only node AWS-SS2022 (sunflorian) exits via chain proxy → never counted, by design |
| Boil Hinet 158 | n/a | shared mmwx server, 暂不支持 (untouched) |

Other notable: a since-deleted user's node on Bestvm US → 96.9.101.38:24449 (Canadian ISP, high port) max 44;
ns-pccly → 38.80.190.77:30265 (Cogent LA, likely his own relay) 55; 172.82.0.14:80 = Microsoft Connected Cache
(Windows Update) 21. All single-target, normal ports or the user's own servers, no attack pattern.

## Proposal
- **Threshold 300 / 10 s, window 10 s, global** (no per-server override: none exists in code and none is needed —
  every node is one user, the busiest server peaks at 120).
- Margin: highest legit peak 120 → 300 = **2.5×** (200 would be only 1.67×, Bestvm US went 105 / 87 / 120 in the last
  4 days, and the lab's "client retrying a dead port" case reached 250 because Freedom retries each refused dial ×5).
  A real flood (CC / connection flood) is hundreds+ per second = thousands per 10 s, still caught at once at 300.
- **Flip to 直接禁用 now** with 300 (recommended). Conservative alternative: keep 仅告警 at 300 one more week.
- No extension needed for the quiet servers: the threshold risk sits with the busy ones (Bestvm US, PQS TW, 99u),
  which reported every day.

## 直接禁用 — what happens
- Core: the dial that reaches 300 is refused, the whole landing node (that one user's node) is blocked at once — open
  connections closed, new ones refused. Other users / nodes on the same server are not affected.
- Panel: node marked disabled (scan block), admin ⚠ on the 落地 node card + event list 「单目标洪水」, TG to admin
  「⚠️ 落地节点因「禁止端口扫描」规则已被禁用 … 在面板「落地」页的节点卡片上点「解除禁用」可恢复」.
- User: sees 「该落地节点因检测到对同一目标的大量连接（10 秒内 N 次，目标 IP:端口）已被禁用，如有疑问请联系管理员」,
  cannot create a new landing node until lifted; the locked 内置 view shows the 单目标洪水 line (only in 直接禁用).
- Undo: per node 「解除禁用」 on the node card (back within ~1 s). Switching the mode back to 仅告警 / 关闭 in
  落地 → 规则 → 内置 stops new blocks but does NOT lift existing ones (each needs 解除禁用). Changing any flood field
  resets only the flood counters/peaks; no Core restart needed.

## Results
- DB copy deleted after reading. Summary: `/root/flvx-workers/runs/scan-flood-threshold-401/summary.md`.
- Open for the user: flip now (yes/no) and threshold (300 recommended). Reminders carried: TG notification catalog
  plan; 妙妙屋 shared servers still lack 单目标洪水.
