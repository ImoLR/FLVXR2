# 444 — DDNS always follows the node's IP (fallback + 5-min consistency pass + TG alert)

Owner 12-21 ~17:20 TW: 「可以，就按你说的去做吧…不要再出现这一类问题」. Task ddns-follow-444 (Claude xhigh,
coordinator 45a531c7). Base = fork.224 branch head ca6733de (tag 3.0.27-fork.224 → cf8579d4). Release as fork.225,
panel only, no OTA, no schema change.

## Incident (12-21)
Node 62 「Boil Hinet 马年」 (NAT, dynamic HiNet IPv4 + SLAAC IPv6), record 5 `boilhinet2.imgamer.top` A, source
`panel`. 09:39:11 TW the agent reconnected over **IPv6**; 09:39:13 it reported its new egress IPv4 114.41.82.10
(node.reported_ip_v4). Source `panel` only reads the IP of the WS connection → `SelectAddress` found nothing →
status `noaddr`; `noaddr` waits for an event (no periodic retry, no TG) → A stayed on 111.253.252.243 for
~7 h 20 min until the record was switched to `reported` by hand at 17:00 TW.

## Design (agreed) and decisions
1. **A — fallback instead of `noaddr`.** Configured source first; if it yields nothing, the other dynamic IPv4
   sources in a fixed order: panel-seen IPv4 (live WS conn) → agent-reported egress IPv4 (node.reported_ip_v4)
   → first public IPv4 on a NIC. `static` never falls back.
2. **AAAA — same idea.** NIC report first (as now); if nothing: `auto` → panel-seen public IPv6;
   `ct/cu/cm/prefix` → panel-seen IPv6 only if it matches that carrier / prefix. `static` untouched.
3. **5-minute consistency pass** inside the existing DDNS loop (`runDDNSLoop`): one batched read (DDNS nodes +
   all records = 2 queries) + memory (WS sessions, last NIC report); a node is synced only when a record's desired
   address ≠ its current_ip, or it is noaddr/pending/upgrade/failed-and-due while an address is now known.
   0 Cloudflare calls when everything matches. The 60-min CF drift read stays as is.
4. **TG alert to admin** via the plan 337 rule-alert pass (rule_alert_state, ≤ 1/key/hour, 「已恢复」 once,
   restarts never re-send). Key `ddns:<record id>`, subject `dd:<record id>`.
5. `ddnsNoAddrText`: no more 「NAT 机器请选面板看到的出口 IPv4」; the text says what was tried.
6. Logs only on transitions.

Decisions (mine):
- **Fallback only while the node is online.** Offline nodes keep the old behaviour (configured source only:
  `static` and `reported` still work, `panel`/`iface`/AAAA keep the last state). Otherwise a stored, possibly
  stale reported_ip_v4 could replace a good `panel` address on a multi-IP box every time it disconnects.
- **No fallback while the configured source's input is still on its way**: a NIC-based source (`iface`, every
  AAAA source) on an agent that reports NIC addresses waits for this session's first NIC report (as today) instead
  of jumping to panel-seen / reported for a few seconds after every reconnect. An agent that cannot report NIC
  addresses (old agent, status `upgrade`) falls back at once.
- Deterministic order (configured first, then the fixed list), never "newest wins".
- `onNodePublicIPReport` now just queues the normal per-node sync (goroutine, like the NIC hook) for every node;
  the DB read that used to run inline in the WS read loop moved into that goroutine. ddnsSyncNode returns after one
  node read for a node without DDNS / 国内入口不用域名; the public-IP gate already limits reports to ≤ 1/min/node.
- `noDomainFollow` (plan 381, 国内入口不用域名 nodes, DDNS off) is **not** changed: those nodes follow only their
  configured source (Nobrand-type boxes reach the panel from an overseas egress — a fallback would put the wrong
  IP into node literals). The 5-min pass and the alert skip DDNS-off / no-domain nodes.
- `autoExtraOwned` (plan 437, which NIC IPs belong to DDNS) uses the same fallback-aware pick as the sync so the
  two never disagree about an address.
- Consistency pass bounds: ≤ 16 node syncs per pass (the rest next pass), one 90 s context per node sync, the CF
  client's own 15 s HTTP timeout per call; failed records keep the existing backoff (30 s doubling to 10 min,
  1 h for config/auth errors), so a CF outage never becomes a request storm.
- Alert conditions (online DDNS node, record of an enabled node): status failed (warn when DNS already holds the
  desired IP, error otherwise), no address after every fallback (noaddr / upgrade), or desired ≠ current_ip.
  Offline node / NIC report not yet in → `Keep` (an alert already sent neither recovers nor repeats). DDNS turned
  off or record deleted → 「已不再提醒」 line.
- `ddnsFail` logs on the transition into failed (or a changed error text), at most once per 10 min per record,
  instead of every 10 min while failing; a record that comes back from failed/noaddr logs one 「恢复」 line.

## Checklist
- [x] Worktree `flvxx-444` + branch `feature/3.0.27-444-ddns-always-follow` from fork.224 branch head
- [x] `internal/ddns`: fallback-aware `Pick` (A + AAAA, online/offline, wait-for-NIC-report)
- [x] `ddnsSyncNode` uses it; noaddr text lists what was tried; transition logs
- [x] `onNodePublicIPReport` → async sync for every node (no inline DB read in the WS read loop)
- [x] `autoExtraOwned` uses the same pick
- [x] 5-min consistency pass in `runDDNSLoop` (batched, capped, 0 CF calls when all match)
- [x] DDNS collector in the rule-alert pass (`collectDDNSAlerts`) + recovery text for `dd:` subjects
- [x] Tests: ddns fallback matrix; handler (a) incident (b) stale fix + 0 calls (c) alert once / 已恢复 once /
      no re-send after restart (d) offline → no alert (e) DDNS-off skipped
- [x] Efficiency measurement (~70 records, 100 passes): duration, allocs, goroutines, CF calls, log lines
- [x] Gates: go vet, go test ./... SQLite (vs base), PG handler/repo/contract
- [x] Commit, push, CI green
- [x] Prod-DB-copy dry run (desired vs current_ip for every record; first-pass alerts)
- [x] Tag 3.0.27-fork.225, CI + images green, release assets verified
- [x] Prod backup + panel swap + checks (agents, DDNS rows, dig, subs, logs, 3 passes)
- [x] Ledger + memory; plan complete commit; summary.md

## Test results (12-21, local)
- `internal/ddns` `TestPickAddressFallbackMatrix` (35 cases: A panel/reported/iface × which inputs exist, wait for
  the NIC report, old agent, offline, static; AAAA auto/ct/cu/cm/prefix(hex + CIDR) × NIC / panel-seen, documentation
  range refused, static) + `TestPickAddressDeterministicOrder` + `TestSameIP`: ok.
- Handler `ddns_follow_test.go` (SQLite lab, fake Cloudflare), 3 runs in a row ok:
  (a) `IncidentPanelSourceAgentOnIPv6`: source 面板看到的, agent back over IPv6 → record stays synced on the old IP
  (reported fallback), public-IP report → 1 PUT, record + CF = new IPv4 right after the event; nothing known → noaddr
  「找不到公网 IPv4（已试：面板看到的连接、节点上报的出口 IPv4、节点网卡）」; NIC IPv4 later → the 5-min pass syncs it.
  `PublicIPHookNonBlocking`: 50 hook calls < 200 ms, 0 CF calls for a non-DDNS node.
  (b) `ConsistencyPassFixesStaleOnly`: 100 idle passes = 0 node syncs / 0 CF calls; a lost NIC event → next pass
  fixes the AAAA; a record stuck in noaddr with a known address → synced.
  (c) `AlertOnceRecoverOnce`: CF refusing writes + CT address moved → held one pass, told once (「DNS 现值 … → 应为
  …，原因：同步失败：…」), nothing at +15/+20, panel restart (new handler, same DB) nothing at +25/+30/+35, CF back →
  retry synced → one 「✅ 已恢复」, then nothing. `AlertNoAddress`: noaddr alert text + recovery after the report.
  (d) `OfflineNoAlert`: 4 offline passes no message; told while online, offline again → no 「已恢复」, pass syncs 0.
  (e) `DisabledNodeSkipped`: DDNS off → pass syncs 0 / 0 calls, told alert ends with 「已不再提醒（DDNS 已关闭或记录
  已删除）」, then silence; 国内入口不用域名 node → not checked.
- Efficiency (`TestDDNSFollowIdlePassEfficiency`, 35 nodes × 2 = 70 records, all synced, SQLite): consistency pass
  0.85 ms, 6046 allocs, 191 KiB per pass (2 queries); alert collector 0.71 ms per pass; goroutines 14 → 14 after
  100 + 100 passes; Cloudflare calls 0; log lines 0.
- go vet ./... 0. SQLite `go test ./...`: 29/30 packages ok; tests/contract fails only
  `TestTelegramNoticeContract` + `TestTelegramPanelContract` ("timeout waiting for bound") — same 2 fail on the base
  ca6733de (fork.224), pre-existing.
- PG (local 127.0.0.1:15471, `-p 1`): handler ok 521 s, repo ok 725 s, contract 858 s — only the same 2 Telegram
  contract tests fail (sqlite + postgres subtests), identical on base ca6733de with PG → pre-existing.
- Branch CI 50771565759 (140cdbf3) green.
- Prod-DB-copy dry run (12-21 ~17:26 TW, released logic over a copy of the prod DB + the prod node/list session view):
  29 records of 21 DDNS nodes checked, **0 off, 0 would sync, 0 would alert**, 0 offline/wait; every desired address =
  current_ip (马年 A 114.41.82.10 via reported, AAAA via NIC; Tcscloud Seednet + NexKR via panel-seen; Dmit Echo via
  NIC; 18 static). 10 国内入口不用域名 rows (DDNS off) not checked, as designed.

## Release + prod swap (12-21)
- Tag `3.0.27-fork.225` → afaabc15 on `maintenance/3.0.27-fork.225-ddns-always-follow` (= feature branch; code
  140cdbf3). CI 50777539779 / 50777539732 + Images 50777543732 green; release Latest, not prerelease, 10 assets
  (same set as fork.224), compose images `ghcr.io/imolr/flvxr2-svc-*:3.0.27-fork.225`, PINNED_VERSION / REPO
  `ImoLR/FLVXR2` in both scripts, gost-amd64 sha256 matches.
- Second prod-copy dry run right before the swap (18:4x TW): again 29 records, 0 off / 0 sync / 0 alert (only change
  vs the first run: 沪台 CT IPv6 had rotated and the record had already followed).
- Swap 18:52:23–18:52:31 TW (`runs/ddns-follow-444/work/deploy-225.sh`, FORKN_NEW=225 FORKN_OLD=224). Rollback
  `/opt/flvx-svc/rollback/pre-fork225-20261221T105223Z/rollback.sh` (→ fork.224, image swap; `--restore-db` = pre-swap
  DB). `prune-backups.sh`: pre-fork224 + its tags + fork.223 images removed.
- Checks: agents online 34/36 before = after (same set; 火山广州 / 火山上海 offline as before). All 39 DDNS rows
  (current_ip, status, last_error, timestamps) identical before vs right after the restart (0 Cloudflare calls on
  reconnect). `dig @1.1.1.1` and `@8.8.8.8`: boilhinet2 A 114.41.82.10, boilhinet2-v6 AAAA 2001:b011:9805:15db:…:2032,
  tcsseednet A 112.104.26.96, nexkr A 218.50.130.172 = node IPs. Subs 195 (15 subs × 13 UAs): 182 identical; the 13
  of sub 44 (user 95) differ only by forward 863 「备用线路 · 沪台 IPv4 BGP」 created 18:50:24 TW by another session
  before the swap; last_pull restored.
- 3 consistency passes observed (18:53:52 → 19:08:21 TW): 9 of 39 records got a new last_check_at — exactly the 9 whose
  existing 60-min drift GET was due (4, 5, 30, 34, 35, 36, 40, 41, 42), no write; 0 other Cloudflare activity, 0
  `[ddns]` / `[rule-alert]` log lines, rule_alert_state still only the init row (0 DDNS alerts), 0 panic
  (107 backend log lines in 16 min).
