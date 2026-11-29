# 337 — 规则告警全部发 Telegram（plan 330 第二轮，随 fork.184 发布）— DONE (released + fleet rolled 11-30 02:01 TW)

Branch `feature/3.0.27-landing-scan-flood` (worktree /root/projects/flvxx/flvxx-scan-flood) on top of plan 330.
Run dir `/root/flvx-workers/runs/landing-scan-flood-r2/`. Coordinator 8cb34f99, Claude xhigh.

User decision 2026-11-29 ~04:10 TW (binding): 330 的设计（先仅告警一周再处理）可以，但**规则上的每一个告警 / 警告都必须
发 TG 给管理员**，不只是页面上有提示。这一版只做「规则」这一类；全部 TG 通知的总目录（节点离线、到期、流量…）是以后
另一个计划 —— 这里只把发现的「非规则」⚠ 列出来。

fork.183 was taken meanwhile by plan 334 round 2 (public-IP hotfix) → this release = **fork.184**, built on fork.183.

## Inventory — rule alerts (admin-facing)

| # | Alert | Where shown | TG before | Change (337) |
|---|-------|-------------|-----------|--------------|
| 1 | 禁止端口扫描 hit → node disabled (水平 / 水平网站 / 垂直 / 总量, native + shares §9) | 服务器 card 禁用 chip, 内置 查看记录, user card | yes (plan 202, ≤1 msg/min, ≤10 lines) | keep |
| 2 | 单目标洪水 · 直接禁用 hit | same as 1 | yes (in the ban message, header 「禁止端口扫描」规则) | keep |
| 3 | 单目标洪水 · 仅告警 hit | 内置 查看记录 + admin notice line | yes (plan 330, ≤1 per node per hour) | keep |
| 4 | 解除禁用 (admin lifts a ban; event row on a deleted node) | node card / event list | **no** | **TG line 「已解除禁用」 + who** |
| 5 | 出站与路由应用失败 (Core rejected the rule set / render / push failure) — `egress-error` | 服务器 card ⚠ red | no | **TG** |
| 6 | N 个落地节点因出站与路由未生效已暂停 — `withheld` | card ⚠ red | no | **TG** |
| 7 | Reality 防盗 路由规则应用失败 — `guard-error` | card ⚠ red | no | **TG** |
| 8 | Reality 伪装目标在 Cloudflare — `reality-cf` (plan 290, native + shared) | card ⚠ red | no | **TG** |
| 9 | Reality 节点没有防盗 — `reality-guard-exposed` (plan 290) | card ⚠ amber | no | **TG** |
| 10 | 屏蔽本机厂商官网：厂商不在管理厂商列表 — `vendor-other` (plan 318) | card ⚠ red | no | **TG** |
| 11 | 屏蔽本机厂商官网：未设置厂商 — `vendor-unset` (plans 316/318) | card ⚠ amber | no | **TG** |
| 12 | 禁止端口扫描 / 单目标洪水 检测异常 (read error) — `scan-error` / `flood-error` | card ⚠ red | no | **TG** |
| 13 | 禁止端口扫描 / 单目标洪水 未生效：落地 Core 需重启 (incl. 「Core 待升级，…升级后才生效」) — `scan-core` / `flood-core` | card ⚠ amber | no | **TG** |
| 14 | 落地 Core 需要重启一次，内置防滥用规则（屏蔽大陆 / BT / 25 端口…）/ Reality 防盗 / 出站与路由 才会生效 — `core-restart` | card ⚠ amber | no | **TG** |
| 15 | 节点程序版本过旧，出站与路由 / Reality 防盗 / 禁止端口扫描 / 单目标洪水 未生效 — `agent` | card ⚠ amber | no | **TG** (rule features only) |
| 16 | 转发落地地址在中国大陆 → 自动暂停 (cn_blocked, 10-min job) | 转发 row ⚠ | no | **TG** (+ 已恢复 when cleared) |
| 17 | 线路机不合规 (forward on a 线路机 tunnel not targeting VLESS Reality / not confirmed) | 转发 page 「线路机不合规 N 条」 | no | **TG** |
| 18 | 屏蔽 TLS → QUIC block (plan 283) | node card counter only | — | nothing to send: no failure state exists (agents count QUIC drops; older agents just send no counter; all 屏蔽 TLS entries ≥ fork.152 since 11-20) |
| 19 | 内置 rule 「未生效：全局已关闭 / 本方案已关闭」 | 内置 rows | — | not an alert (admin's own choice) |

Rows 5–15 are exactly the rule reasons of the 服务器 card ⚠ helper (`vite-frontend/src/pages/landing/admin-attention.tsx`
`serverAdminAttention`), mirrored in Go (`landingServerRuleReasons`) from the same server view the page gets.

### Not rule-related admin ⚠ without TG (for the later 「全部 TG 通知」 plan — not built here)
- 落地 Core 待升级 with no rule waiting on it (plain `core-upgrade`), 节点连接数按入站计算 needs a newer agent (`agent` with
  only that item) — maintenance / limits, not rules.
- 共享服务器 mass-vanish hold (`shared-hold`, plan 243); 妙妙屋 share sync errors (「共享详情 · 异常」).
- 链式代理未生效 (landing node → the user's external node unusable; node traffic blocked, plan 177).
- 利群入口 host ⚠: 节点离线, 文件被手改（漂移）, 写入失败, 同步失败, 日志快切 unit 未重启 (plans 269/295).
- 入口域名 / 用户专属域名 failures (red ⚠ on forward entry tags, plan 303).
- 规则最优 turned off automatically (`ruleBestOffCount`, plan 180 r2).
- 节点提示 (admin note ⚠ on node cards, plan 154), node offline, expiry / 续费 (TG already for renewals, plan 196),
  traffic quota (quota-watch timer outside the panel), DDNS update failures, line monitor (线路监测) alarms.

## Design
- **Event alerts** (1–4) go out at once through the existing scan notifier path (≤ 1 message per minute, ≤ 10 lines,
  rest counted). New: 解除禁用 lines.
- **State alerts** (5–17): one goroutine (`runRuleAlertLoop`), first pass 3 min after start, then every 5 min. Each pass
  builds the admin server views once (same code as the 服务器 page; one node query for all servers) + one forward query
  (+ the 线路机 checks only when 线路机 tunnels exist) and derives a set of alerts keyed `ls:<server>:<reason>` /
  `fw:<forward>:<kind>`.
- Persisted in a new table `rule_alert_state` (one row per key: state pending | sent | cleared, first/last seen, last
  notice, label). Transition rules:
  - new key → pending; sent when still present ≥ 4 min later (two passes; panel restarts / reconnect races never
    page) and the key's last notice is ≥ 1 h old (≤ 1 per key per hour, a flapping key waits);
  - a sent key absent ≥ 4 min → one 「✅ 已恢复」 line (or 「已删除」 when the server / forward is gone);
  - a pending key that disappears is dropped silently; cleared rows are pruned after 24 h.
  - Panel restart: rows survive, so nothing already sent is sent again.
  - The very first pass after the upgrade sends what is already wrong as one 「首次汇总」 message.
- Texts: plain Chinese, server / node / user / forward names, what rule, what it means, what to do
  (「去「服务器」页 → X → 设置 …」). One message per pass (+ events), ≤ 10 items, 「…另有 N 项」.
- Same bot, same chats (`tgbot.Manager.SendNotice`); no bot / no chat = nothing sent, state still advances.
- Resource: no per-request work, no new external dependency; one pass every 5 min reading what the 服务器 page reads.
- Shared mmwx servers: only what the panel already knows (rows 5, 6, 8–11); nothing new on the mmwx side.

## Checklist
- [x] Inventory table + non-rule list (above)
- [x] Model `rule_alert_state` + repository (load / save / prune) + forward query
- [x] Go mirror of the rule reasons (`landingServerRuleReasons`) + comment in admin-attention.tsx to keep both in sync
- [x] Collector (landing servers, CN-blocked forwards, 线路机不合规) + evaluate (transitions, hold, 1 h gap, recovery, prune)
- [x] Notifier + texts (merge, ≤ 10, first-run summary) + 解除禁用 lines
- [x] Loop wiring (jobs.go) + log lines
- [x] Tests (fake TG): transition once, repeat suppressed, recovery, restart no re-flood, merge / cap, flapping gap,
      deleted subject, first-run summary, unblock line, each reason from a view map
- [x] Gates: go build / vet / test (all 30 packages incl. contract SQLite + PostgreSQL: ok), go-gost/x + go-gost build / vet / test; frontend = comment only (CI builds it)
- [x] Lab on a prod-DB copy (bot token + chats wiped, no network): real names, sample texts per alert type, pass time; gallery section
- [x] Merge fork.183 (plan 334 r2) into the branch; CI green
- [x] Release fork.184 (tag, CI, assets, sha256), panel backup + upgrade, prune backups
- [x] Agent OTA + Core restart: canary, idle nodes, business nodes in the 02:00–03:50 TW window; post-upgrade checks
- [x] Real TG test notice after the upgrade (done 14:27:33 TW, sent 1); 单目标洪水 生效中（仅告警）on every native landing
- [x] Ledger, memory, summary

## Results (build)
- Commit 30257a77 (plan 337), merges of `feature/3.0.27-334-public-ip-whoami` @ c7a13784 (71987eda) and @ 1c1e9de7 (2900e09c).
- Tests: `TestPlanRuleAlertsTransitions` (first pass records, second = 首次汇总, no repeat while present, recovery after two
  absent passes and only once, flapping waits the 1 h gap, one-pass blink silent, pending vanish silent, deleted subject
  「已删除」, prune after a day), `TestRuleAlertMessage` (order, ≤ 10 items + rest counted, length cap under the Telegram
  limit, 首次汇总 / recovery / event headers), `TestLandingServerRuleReasons` (23 view cases: every rule key; plain Core 待升级,
  连接数按入站-only and shared-hold stay out), `TestRuleAlertsEndToEnd` (real SQLite: scan error told once, panel restart =
  new handler sends nothing, recovery once, CN-paused + 线路机不合规 forwards merged, deleted server 「已删除」),
  `TestRuleAlertsTelegram` (fake Telegram via tgtest: 解除禁用 line and a state alert reach the bound chat through SendNotice).
- Lab (prod-DB copy 11-29 04:29 TW, fork.182 agents): 9 alerts today — every native landing 「节点程序版本过旧，单目标洪水未生效」
  (= the first-run summary right after the panel swap). One collection pass 50–75 ms. All 20 simulated alert types produced
  their message and their 「已恢复」; restart: 0 messages in 3 passes. Texts: gallery
  http://104.145.236.29:8791/landing-scan-flood/ section L (`runs/landing-scan-flood-r2/lab/tg-samples.txt`).
- Resource: one goroutine, one pass / 5 min (≈ 60 ms of DB reads the 服务器 page does anyway), writes only on transitions.

## Release + roll (2026-11-29 TW)
- Tag `3.0.27-fork.184` → 1c852c10 (branch `maintenance/3.0.27-fork.184-rule-alerts-tg`), 12:49; Images 46226448690 green;
  Latest, 10 assets (same set as fork.183), compose images + PINNED_VERSION fork.184, gost sha256 ok.
- Panel swap 13:07:18–13:07:26 (fork.182 → fork.184), rollback `/opt/flvx-svc/rollback/pre-fork184-20261129T050718Z/`
  (→ fork.182). Before/after: nodes, landing servers, landing nodes, forwards identical; 31 redeploys failed=0; landing
  revisions unchanged except Fachost +2 (known startup re-push). First pass 13:10 recorded 9 alerts; 13:15:20 sent the
  首次汇总 (9 × 「节点程序版本过旧，单目标洪水未生效」); recoveries 13:40 (3) and 13:55 (4) + a true new alert for Boil HKT 99u
  (Core restart deferred, live 利群 line). Real bot test 14:27:33 sent 1.
- 13:09 the admin (UI) enabled AWS HK as native landing server 19 and upgraded its agent to fork.184 (not this worker); it came
  up with 禁止端口扫描 + 单目标洪水 生效中（仅告警）.
- Day OTA (idle hosts, per-host backup /root/flvxx-backup-<ts>-pre-fork184/restore-agent.sh): NexKR canary 13:31 + Core
  restart; Tcscloud Seednet, Boil Hinet 马年, Dmit T1, Bestvm JP B, Fachost seednet 黑五 agent + Core restart (5 s each, all
  生效中（仅告警）, Tcscloud 暂无节点); Boil HKT 99u agent only; Bestvm TW, Lightlayer TW, Vmsilo TW, Mkcloud 深港ixp 2, Bestvm HK
  STD, Datawave TW 1, vmsilo 沪港, Bestvm sg 年付, 百度云广州, Datawave HK 2, Bestvm HK 年付, Dmit Nathan, vmsilo 沪美, 阿里广州
  agent only. Before/after host checks (diagnose ×3, entry / landing RTT): 0 regressions. Speed (20 paths, see below):
  4 upload dips on the first after-run, all back on re-test (Dmit T1 gigabit upload 554–773 vs 810 Mbps = noise).
- Speed method change: the 331 temp forwards to speed.cloudflare.com:443 now fail on every 屏蔽 TLS tunnel (entry closes the
  ClientHello, rc 35) — could not reproduce how 331 passed TLS there. Those 13 temp forwards now target region-matched temp
  SS landing nodes (SS passes 屏蔽 TLS, like user traffic) and the client speaks SS through xray. Numbers stay in the 331 range.
- Landing rules (dev box → temp SS nodes, same tests as 331): identical to 331 except test-target issues — www.bestvm.cloud
  (vendor control) times out from everywhere, apple.com.cn answered 429 once on 马年, Dmit T1 IPv4 to ports 6881–6889 is
  blocked by the provider network (host curl -4 fails, -6 works, no host nft rule) → the plain-HTTP BT control fails there.

## Evening / night roll (coordinator idle rule 11-29 16:45: idle = 10-min traffic avg < 20 KB/s and no burst > 200 KB/s)
- Panel moved on meanwhile (other workers, panel/App only, go-gost unchanged since fork.184): fork.185 14:48, fork.186 20:37,
  fork.187 21:58, fork.188 00:46 TW → node/upgrade hands out the panel's version, so the late hosts run fork.185 / 187 / 188
  agent builds of the same agent code.
- PQS TW 17:05 (agent + Core), Boil HKT 99u 17:07 (Core), Mkcloud 深港ixp 1 17:11, Leikwanhost 沪台IPLC 17:15, vmsilo 沪日首发
  17:18, Bestvm US 23:20 (agent + Core; MemAvailable 180 MB + 498 MB swap), Dmit Echo 23:22, Mkcloud 沪日ixp 440 11-30 02:01
  (busy ~80–110 KB/s all evening → window). Traffic numbers per decision: `runs/landing-scan-flood-r2/OTA-LOG.txt`.
- Every host: before/after host check (diagnose ×3, entry / landing RTT) + its speed paths → 0 regressions (dips re-tested:
  noise). Final round 02:13: 20/20 paths ok (two upload dips re-tested back in range); rules 02:2x: same as 331 except the
  known test-target issues (bestvm.cloud down, apple.com.cn 429, DMIT provider IPv4 block on 6881–6889).
- Result: 29 agents on fork.184 code (Nobrand ×2 left alone, 火山 ×2 offline); all 10 native landings incl. AWS HK
  禁止端口扫描 + 单目标洪水 生效中（仅告警）(Tcscloud 暂无节点); 0 open rule alerts. Temp audit objects deleted 02:2x; test tools
  removed from the 5 client hosts; no prod-DB copy left.
- Production evidence for restart handling: four later panel swaps (fork.185–188) sent nothing again.

