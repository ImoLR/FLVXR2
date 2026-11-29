# 337 — 规则告警全部发 Telegram（plan 330 第二轮，随 fork.184 发布）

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
- [ ] Model `rule_alert_state` + repository (load / save / prune) + forward query
- [ ] Go mirror of the rule reasons (`landingServerRuleReasons`) + comment in admin-attention.tsx to keep both in sync
- [ ] Collector (landing servers, CN-blocked forwards, 线路机不合规) + evaluate (transitions, hold, 1 h gap, recovery, prune)
- [ ] Notifier + texts (merge, ≤ 10, first-run summary) + 解除禁用 lines
- [ ] Loop wiring (jobs.go) + log lines
- [ ] Tests (fake TG): transition once, repeat suppressed, recovery, restart no re-flood, merge / cap, flapping gap,
      deleted subject, first-run summary, unblock line, each reason from a view map
- [ ] Gates: go build / vet / test (handler, contract SQLite + PG), frontend tsc / build (comment only)
- [ ] Lab on a prod-DB copy (fake TG): real names, sample texts per alert type, pass time; gallery section
- [ ] Merge fork.183 (plan 334 r2) into the branch; CI green
- [ ] Release fork.184 (tag, CI, assets, sha256), panel backup + upgrade, prune backups
- [ ] Agent OTA + Core restart: canary, idle nodes, business nodes in the 02:00–03:50 TW window; post-upgrade checks
- [ ] Real TG test notice after the upgrade; 单目标洪水 生效中（仅告警）on every native landing
- [ ] Ledger, memory, summary
