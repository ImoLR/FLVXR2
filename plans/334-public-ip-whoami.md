# 334 — Agent notices its own public-IP change within ~1–2 min (panel whoami)

User 2026-11-29 ~01:15 TW approved the coordinator's design 「在面板那里修」/「按你推荐来做」.
Run dir: /root/flvx-workers/runs/public-ip-whoami/ · branch `feature/3.0.27-334-public-ip-whoami`
(from `maintenance/3.0.27-fork.181-endin-plain` @ 3aeb74ac, contains 63dd0d4e + 9deb6c7d).

## Problem
`reportPublicIPsOnConnect` (go-gost/x/socket/websocket_reporter.go) runs only when the panel WS
connects, and `publicIPReportDue` skips repeats within 10 min from the same local address. Behind
NAT the NIC never shows the new IPv4 (PQS TW eth0 10.82.7.44, Tcscloud 198.18.2.103), and a WS on
IPv6 never drops at an IPv4 change → no report → DDNS source 「节点上报的出口 IPv4」
(node.reported_ip_v4) stays on the old IP. PQS TW lost @jiuwei 「TW」 04:04–06:40 TW on 11-27 + 11-28.
Stop-gap (kept): PQS TW + Fachost seednet 黑五 → 面板连接「优先 IPv4」.

## Findings (before coding)
- Panel address on every node = vite_config `ip` = `flvxxht.imgamer.top` (Cloudflare proxied,
  A + AAAA) → cloudflared → backend :63665. Checked Fachost config.json: addr flvxxht.imgamer.top.
- Panel client-IP logic already exists: `internal/clientip.FromRequest` (Cf-Connecting-Ip only when
  the peer / X-Real-IP is a local or private proxy, else RemoteAddr). Same as the WS session's
  `ns.clientIP` (DDNS 「面板看到的出口」).
- Panel side of a report: WS `ReportPublicIP` → `applyPublicIPReport` → gate (MinEvery 1 min, same
  values 30 min) → `FillNodePublicIPs` writes reported_ip_v4/v6 + history → hook
  `onNodePublicIPReport` → `ddnsSyncAsync` at once for nodes with a `reported` record. So the DDNS
  sync is already immediate (no loop wait) — no panel DDNS change needed (test
  TestNodeDDNSReportedSourceKeepAddress already covers report → CF PUT).
- Gate MinEvery 1 min drops ANY report within 60 s of the previous one → the agent must space its
  reports ≥ 65 s apart or a changed value can be lost.
- `getPublicIPv4` falls back to the local default-route address (private on NAT boxes) and prints a
  line per call → the checker validates "global public" itself and uses a quiet variant.

## Design (as agreed)
1. Panel `GET /api/v1/node/whoami` → `{code:0,data:{ip}}` = clientip.FromRequest; no secret, no DB,
   `Cache-Control: no-store`, no access-log line, per-address token bucket (ratelimit.Bucket, burst
   20, 1 per 3 s) with the one-line-per-minute refusal summary. JWT skip like node/info.
2. Agent `publicIPChecker` (new file go-gost/x/socket/public_ip_check.go): one goroutine, every
   60 s ±10 s while the WS is up, plus one round right after a (due) connect:
   - per family: HTTPS (scheme from the session's primary: wss → https, ws → http) GET
     `<panel>/api/v1/node/whoami` over a forced `tcp4` / `tcp6` dial, no proxy, keep-alive off,
     5 s timeouts, 1 KiB body cap; IPv6 only when the box has a global IPv6 on a NIC; IPv4 when it
     has any non-loopback IPv4.
   - answer must be a global public address of the dialed family (same exclusions as the panel's
     PublicIPReportAddr: private, CGNAT, 198.18/15, documentation, …).
   - whoami unavailable for a family (IP-literal panel of the other family, unreachable, 404 on an
     old panel) → quiet ip.sb / ipify helper for that family at most every 5 min.
   - debounce: a value ≠ last sent is reported only after it is seen twice in a row (any source),
     or once from the panel + once from the fallback (the first panel sighting is cross-checked
     with the fallback right away when the 5-min fallback budget allows) → one flaky answer never
     flips DDNS. Connect round = report what was seen (today's behaviour).
   - send over the WS (`ReportPublicIP`, AES) both current values; ≥ 65 s between sends (panel
     gate); a failed send keeps the change pending for the next round.
   - logs: one line per reported change; errors only after 3 failed rounds in a row, then at most
     hourly; one recovery line. Nothing per round.
   - the WS 面板连接 setting is untouched (checker dials its own short connections).
3. On-connect report: whoami first (consistent with the periodic check — also stops the
   ip.sb-vs-panel flip on multi-egress NAT nodes), fallback helpers only for a family whose whoami
   failed.
4. No boil change.

## Tasks
- [x] Panel endpoint `/api/v1/node/whoami` + JWT skip + rate limit + quiet log + handler tests
- [x] Agent checker (whoami tcp4/tcp6, fallback ≤ every 5 min, debounce, spacing, quiet logs)
- [x] On-connect report via the checker; `sendPublicIPs` returns success
- [x] Agent unit tests: fake panel over tcp4/tcp6, debounce (flaky answer ignored), fallback rate,
      no change = no report, spacing, failed send retried, invalid / wrong-family answers ignored
- [x] Netns E2E (scripts/public-ip-e2e): real panel + real agent, NAT router netns, WS on IPv6,
      SNAT IPv4 change → reported_ip_v4 + fake-CF PUT within ~2 min, WS not reconnected;
      base agent comparison + RSS/CPU/fd numbers
- [x] go vet + go test (go-backend SQLite ./..., PG handler/repo/contract; go-gost/x socket etc.)
      vs baseline failures
- [x] Ledger row (build finished)
- [x] Release (next free fork) + panel upgrade + checks
- [x] OTA only the dynamic-IP nodes: PQS TW, Fachost seednet 黑五, Boil Hinet 马年, Boil HKT 99u,
      Tcscloud Seednet (idle → now; busy → 02–06 TW / quiet moment; never 03:45–04:25 TW);
      post-upgrade node checks
- [x] Live proof: Tcscloud Seednet has no IPv6 (no IPv6-WS test possible) → boil's 04:00 TW IP change
      on PQS TW / Fachost / 马年 / Tcscloud with the new agent (journal + panel DDNS + CF API read)
- [x] Ledger → 已发布, memory notes, summary

## Release (11-29 TW)
- fork.182: tag → 17e37ecc, branch maintenance/3.0.27-fork.182-public-ip-whoami, Images 46173987704,
  Latest, 10 assets, gost-amd64 sha256 ok (binary contains the whoami path). Panel swap
  02:17:59–02:18:07 TW; rollback /opt/flvx-svc/rollback/pre-fork182-20261128T181759Z/rollback.sh.
  Live: `curl -4/-6 https://flvxxht.imgamer.top/api/v1/node/whoami` → dev box v4 / v6 correct.
  Checks: nodes / landing nodes / forwards identical, 31 redeploys failed=0, Fachost landing revision
  +2 at startup (benign, seen on earlier swaps), probe 38 nodes on the 2nd read.
- Agent OTA (panel node/upgrade, backup + restore-agent.sh on each host first), all inside 02–06 TW:
  Tcscloud Seednet 02:19 (10 s), Boil HKT 99u 02:20 (6 s), Fachost seednet 黑五 02:21 (7 s),
  PQS TW 02:22 (8 s), Boil Hinet 马年 02:23 (7 s); landing Core PID unchanged on all five; each logged
  one connect report 「公网 IPv4/IPv6：…（面板看到），已上报面板」. 99u's WS runs over IPv6 (auto) —
  exactly the case the checker covers.
- Post-upgrade check (8 forwards ending at these hosts: TW, Soga, 備線·281 / 615 / 280 / 263,
  khalilgao 沪台 / Nathan): panel diagnose 3/3 OK before and after, last hop p50 within ±3 ms;
  TCP RTT from AWS HK p50 within ±0.5 ms. No speed test: an agent OTA does not restart the landing
  Core (the data path, PID unchanged), and a speed run through a user's landing node would take one
  of his IP slots / quota. Tcscloud: 0 forwards, 0 landing nodes.

## Nodes that hit the fallback
None of the five: from each host `curl -4/-6 https://flvxxht.imgamer.top/api/v1/node/whoami` answered
the node's own IPv4 and IPv6 (Tcscloud Seednet has no IPv6 → the agent checks IPv4 only). All five use
addr flvxxht.imgamer.top (CF, A + AAAA). The rest of the fleet: check at the 330 fleet OTA
(work/whoami-check.sh ALIAS…).

Fleet sweep 11-29 ~02:45 TW (read-only, `curl -4/-6 …/whoami` from each host, work/whoami-fleet.txt):
- Panel addr = IPv4 literal **104.145.236.29:63665** (direct, not via CF): Bestvm sg 年付, Bestvm JP B,
  Bestvm US, Bestvm HK STD, Datawave HK 2, Lightlayer TW (no IPv6), Vmsilo TW → IPv4 via whoami works
  (direct peer address), IPv6 can never reach an IPv4 literal → **IPv6 via the ip.sb fallback (≤ every
  5 min)**. Follow-up commit 7547c7fa (not released, rides the 330 fleet release): such a family is
  skipped quietly (no failure count, no log) instead of failing every round + hourly warning.
- Leikwanhost 沪台IPLC: global IPv6 on the NIC but `curl -6` to CF fails → IPv6 via fallback; IPv4 via
  CF answers 114.35.6.24 (one of its two egress IPv4s; reported_ip_v4 was 103.246.219.39 from ip.sb) →
  after its OTA reported_ip_v4 moves once to the panel's view and then stays (no more ip.sb flip).
  Repeated-failure summary now every 6 h (7547c7fa).
- No IPv6 on the NIC (IPv4 only, no fallback): Tcscloud Seednet, NexKR, 百度云广州, 阿里广州, Lightlayer TW.
- All others: both families answered by the panel via CF. 火山广州 / 火山上海 unreachable by ssh (offline,
  known).

## Test log (11-29 ~02:05 TW)
- go-gost/x `go test ./...`: all ok (landing package needs a short TMPDIR: unix socket path > 108 chars
  with the run-dir TMPDIR → `bind: invalid argument`, environment only; re-run with TMPDIR=/root/t334 ok).
- go-backend vet ./... clean; `go test ./...` (SQLite) all ok; whoami contract + landing scan tests ok.
- vite-frontend eslint (scan-guard.tsx, landing-egress.ts) clean; `npm run build` ok.
- GitHub CI Build Check on the feature branch: success (46172511103).
- E2E smoke (new agent only): connect report 1 s after start (whoami, IPv4 + IPv6); SNAT
  45.88.0.10 → 45.88.0.20 → reported_ip_v4 + fake-CF PUT after 62 s (panel + ip.sb agreed in one
  round), WS not reconnected. Lab note: in the netns Happy Eyeballs put the WS on IPv4, so the lab
  pins 面板连接 IPv6 only (the check itself still dials both families).
- Full E2E (18:05–18:17 UTC, result in run dir work/e2e-result.json): **base agent (fork.181 code)**: WS
  IPv6, connect report 45.88.0.10, SNAT → .20, **180 s later still 45.88.0.10** (bug reproduced).
  **New agent**: connect report 45.88.0.10 + IPv6; change → reported_ip_v4 45.88.0.20 and fake-CF PUT
  at **99.6 s**, exactly 1 PUT, WS sessions 1 (no reconnect), log 「公网 IPv4 变化：45.88.0.10 →
  45.88.0.20（面板 + 备用查询）」. Idle 300 s: 0 reports, 0 CF calls, panel SYNs 1.0/min IPv4 +
  1.0/min IPv6 (base agent 0 / 0.5 — other agent HTTP). Agent idle 120 s: new CPU 0.275 % RSS 53.5 MB
  8 threads 10 fds vs base 0.292 % 54.5 MB 8 / 10. Panel log: 0 whoami lines.

## Incident 11-29 04:03 TW and round 2 (fork.183)
- boil changed PQS TW's IPv4 ~04:02–04:03 (36.232.11.181 → 36.232.29.146). The fork.182 check saw it at
  04:03:20 (panel + ip.sb agreed) and wrote the report into the old IPv4 WS — the NAT had already
  dropped that connection, the pong timeout only noticed at 04:03:49. The new session (04:03:50) saw the
  same value as "sent" and the 65 s spacing held it back; the 10-minute on-connect rule made no further
  attempt. pqstw / pqs-tw stayed on the old IP; @jiuwei 「TW」 down ~04:03–04:09 (the old reconnect
  path would have fixed it at 04:03:50, so ~4–5 min worse than fork.177).
- 04:08 rolled back the agent on PQS TW (fork.177) and Fachost seednet 黑五 (fork.176) (same exposure:
  优先 IPv4 WS + 「上报出口 IPv4」 record); DDNS updated 04:07:59, 「TW」 diagnose OK 04:09:24 (entry DNS
  cache 120 s). TG alert sent. restore-agent.sh fixed on all 5 hosts (cp onto a running binary =
  "Text file busy" → copy + rename).
- Fachost the same night: WS got an RST at 04:00:23 first → reconnect → report 04:00:25 → DDNS 04:00:26
  (2–3 s). Tcscloud: WS pong timeout 04:04:12 → report + DDNS 04:04:13 (DDNS source 面板看到).
- Fix (7697bd0b): a report sent after the panel's last frame on its session is not trusted — the next
  session resends at once (no spacing, log 「重新上报公网 IP」); every new session runs a check (a changed
  address is reported at once; unchanged values only when the 10-minute report is due). Unit tests
  TestPublicIPCheckerResendsReportLostWithItsSession / EverySessionReportsAChange; E2E `--silent N`
  (IPv4 WS silently dropped by the router + SNAT change, fixed vs fork.182 agent).
- [x] fork.183 release: tag → c7a13784, Images 46185483551 success, Latest, 10 assets, gost-amd64
      sha256 ok. Agent-only (fork.182 → 183 changes no panel code) → **no panel swap**; the fork.182
      panel only OTAs its own version, so the verified release binary was installed directly
      (work/install-183.sh: scp + sha256 check on the host + backup/restore-agent.sh + copy-and-rename +
      restart flvxx only).
- [x] Race proof (E2E `--silent`, 11-29 ~12:20 TW, drop the IPv4 WS 45 s after a periodic check):
      2 runs per agent, race hit in all 4: fixed agent (「公网 IPv4 变化…已上报」 before 「WebSocket连接已关闭」,
      then 「重新上报公网 IP」 at reconnect) → reported + CF after 39.7 s / 46.3 s; fork.182 agent stayed on
      the old IP for the full 240 s both times (work/e2e-silent-result.json).
- [x] fork.183 on all five, 11-29 12:32–12:34 TW: Tcscloud Seednet (182→183), Boil HKT 99u (182→183),
      Boil Hinet 马年 (182→183), Fachost seednet 黑五 (176→183), PQS TW (177→183); landing Core PIDs
      unchanged; 8 forwards 3/3 before and after, latency within ±3 ms. Backups
      /root/flvxx-backup-20261129T0432*–0434*-pre-fork183/restore-agent.sh on each host.
- Extra live data 11-29: 马年 04:25:48 WS RST → report + DNS 04:25:49–50; 05:58 new session → DNS
  05:58:37; its IPv6 prefix change was found by the periodic check at 05:59:43 (panel + ip.sb) while the
  WS stayed on IPv4.

## 11-30 04:00 TW live result (all five on fork.184 / PQS TW fork.185 = fork.183 agent code)
- PQS TW: IPv4 changed ~04:05:10 (last panel frame 04:05:13) → WS pong timeout 04:05:49 → reconnect →
  report 04:05:51 (36.232.29.146 → 36.232.12.84) → pqstw + pqs-tw updated 04:05:51 (~40 s end to end);
  「TW」 / Soga diagnose 3/3 at 04:2x (33 / 31 ms).
- Tcscloud Seednet: change ~04:05:3x → WS down 04:06:08 → report + DNS 04:06:15; a second change ~04:33
  then no panel reachability for 11 min (19 dial attempts, vendor side) → report + DNS 04:45:12, 1 s after
  the reconnect.
- Fachost seednet 黑五: boil redial ProviderFailed both rounds (IP unchanged). Boil Hinet 马年: boil's
  getIP got HTTP 400 from the Boil API (no change; boil-side issue, reported). Boil HKT 99u: not in boil.
- Plan 334 DONE.
