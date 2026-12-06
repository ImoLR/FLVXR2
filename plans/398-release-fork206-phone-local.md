# 398 — release fork.206 (395 利群预热省 ms + 396 手机本地 + 397 default ON) + App 1.0.13-panel + OTA

Task `release-fork206-395-396` (Claude high). Branch `maintenance/3.0.27-fork.206-phone-local` (worktree `flvxx-206`) =
`feature/3.0.27-396-phone-local-warm` @ ba77551a (on 395 @ feaef517, on fork.205) + plan 397 (3f9e4492, docs 66bd8edb).
Tag `3.0.27-fork.206` → 66bd8edb.

User 12-06 ~04:50 TW: release now; 手机本地 default ON for all users; 395 exactly as built; after the release test the
business nodes (latency + speed must not change), then upgrade what needs upgrading.

## Checklist

- [x] Plan 397: default ON / all users + registered-phone safety gate (+ tests), prod-copy proof (subs 77/77 × 3
      scenarios byte-identical, ports unchanged, schema +3 tables only).
- [x] Gates: vet, SQLite 30/30, PG handler/repo/contract, go-gost x race, tsc 0, eslint 0, build.
- [x] Branch pushed, tag 3.0.27-fork.206 pushed.
- [x] Baseline before the swap: 18 busiest forwards on the 9 entries × 3 diagnose + TCP RTT (aws-hk / fleet-baidu-gz);
      one speed case per entry host (client on the entry itself, 127.0.0.1:<forward port>, admin forwards `audit-206-*`
      → admin SS / VLESS landings; Nathan / Echo via the admin's own forwards 794 / 624).
- [x] CI 47571332214 + Images 47571339374 green first try, Latest, 10 assets = fork.205 set, PINNED/REPO ok, gost sha256 ok.
- [x] Panel swap fork.205 → fork.206 12-06 05:38:54–05:39:02 TW (work/deploy-206.sh), rollback
      /opt/flvx-svc/rollback/pre-fork206-20261205T213853Z/rollback.sh (→ 205) + pre-fork205-* ; pre-fork204 + fork.203 images pruned.
- [x] After-swap checks: schema = +3 tables + 6 indexes only; nodes / landings / forwards identical by column (Bestvm US
      revision +2 = startup re-push); 利群 only host / host_state / usage_snapshot (reports); subs via CF 143/143
      byte-identical (last_pull restored on 11); 32 redeploys failed=0, 0 panic; runtime line steady (goroutines 107–109,
      RSS ~98 MB); 18 forwards diag 3/3 = before; speed 9/9 within noise.
- [x] 利群入口: 百度云广州 05:55 + 阿里广州 05:57 TW agent → fork.206 (back in 9–10 s, every 利群 service PID unchanged)
      + 395 前置 -warmms (backups /root/backup-20261206-055645-warm-ms, /root/backup-20261206-055807-warm-ms; only the test
      front restarted); warm stats in the host reports (7 / 4 forwards).
- [x] 9 business entries → fork.206 agent, idle-first, one at a time, before/after per host — 8/9 done 06:12–07:32 TW.
- [ ] **Mkcloud 沪日ixp 440 预售版 still fork.188**: busy at all 13 idle re-checks 07:34–12:01 TW (avg 24–141 KB/s) →
      12-07 02:00–06:00 TW window (panel OTA works there: 0 tcpkill zombies, tasks 10; recipe work/host206.sh 23 —
      re-create its `audit-206-e23` speed forward on tunnel 39 → L211 + xray first, both were removed at the clean stop).
- [x] App 1.0.13-panel private prerelease (ImoLR/leikwan-local-bridge v1.0.13-panel → 0072094, APK sha256 15045b96…5252a
      verified after upload); /root/.cache/leikwan-android-build + android / front source worktrees removed (pushed).
- [x] E2E proof with the admin's own forward (phone simulator fpa1lab, admin device): 8 capable entries opened their phone
      port (Datawave HK 2 10002, AWS HK 10020, others 10000; state ok); 127.0.0.1:31712 → Datawave HK 2 → admin SS landing:
      first byte median 515 ms vs direct 748 ms from the dev box (US); simulator stopped, device row deleted → all phone
      listeners closed again by 07:42 TW.
- [x] All temp `audit-206-*` forwards deleted (verify: none left); xray client + case files removed from every host / the run dir.
- [x] Ledger / memory (fork-release-and-deploy, new phone-local-warm, leikwan-diagnose, MEMORY.md) / worktrees flvxx-395/396/205 removed; prod DB copies deleted.

## Business-entry results (latency ms, download Mbps)

| 节点 | diag before → after swap → after OTA | TCP RTT before → after OTA | speed before → after swap → after OTA | result |
|---|---|---|---|---|
| vmsilo 沪美 | 145.2/29.9 → 145.3/30.0 → 146.3/29.8 | 201.3 → 202.7 | 9.1 → 39.6 → 53.6 | ok (canary 06:12) |
| Dmit Nathan | 45.2/45.4 → 47.0/45.1 → 44.6/45.1 | 1.7 → 1.7 | 71.8 → 99.5 → 98.1 | ok (SSH OTA 06:37, see below) |
| Leikwanhost 沪台IPLC | 33.1/32.2 → 32.1/32.0 → 32.4/33.6 | 192.2 → 193.4 | 51.3 → 51.3 → 51.3 | ok (SSH OTA 06:45) |
| Datawave HK 2 | 25.4 → 24.8 → 25.6 | 2.3 → 2.3 | 108.9 → 187.5 → 188.5 | ok (06:53) |
| Mkcloud 深港ixp 新春版1 | 2.6/7.9 → 2.6/7.3 → 2.5/7.6 | 3.6 → 3.9 | 184.8 → 181.7 → 186.5 | ok (07:01) |
| vmsilo 沪日首发 | 36.3/32.3 → 36.3/33.7 → 36.2/32.2 | 191.7 → 191.0 | 391.5 → 278.1 → 265.3; retest 372.8 / 344.9 | ok (07:10; dip = noise) |
| Dmit Echo | 1.1/1.7 → 1.1/1.8 → 1.1/1.6 | 162.5 → 154.8 | 455.6 → 451.0 → 460.0 | ok (07:19) |
| AWS HK | 19.9/19.4 → 20.1/19.4 → 18.9/19.0 | 197.2 → 194.7 | 162.4 → 173.7 → 180.9 | ok (07:27; landing Core + mmwx PIDs unchanged) |
| Mkcloud 沪日ixp 440 预售版 | 26.5/27.6/26.4 → 26.5/27.5/26.5 → — | 32.5 → — | 323.2 → 329.7 → — | busy, still fork.188 |

## Finding: tcpkill zombies (pre-existing agent bug)

Panel OTA of Dmit Nathan failed (`fork/exec /usr/bin/systemd-run: resource temporarily unavailable`). Cause: 1101
zombie `tcpkill` children of the agent (Leikwanhost 沪台IPLC: 1107) filled the unit's TasksMax (1109 / 1115) —
`x/internal/util/port/port.go` ForceClosePortConnections kills tcpkill after 2 s but never Waits. Every PauseService /
service delete spawns one; on 11-30 → 12-02 the panel re-paused the two paused admin forwards (174 on 沪台, 679 on
Nathan) ~5000×/h (plan 357 bug, fixed fork.193), so both agents hit the limit within hours and could not fork since
(pids.events max 214001 on Nathan: tc / tcpkill / systemd-run all failed). Every other host had 0 zombies. Fix today:
SSH OTA (release asset gost-amd64, sha256 checked, `systemctl restart`) — the restart reaped them (tasks 1109 → 8).
Pause cadence is now a few per day, so no near-term recurrence. **Follow-up (not in fork.206):** add `cmd.Wait()` after
the kill in port.go (one line + test).
