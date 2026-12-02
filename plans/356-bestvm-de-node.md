# 356 — Bestvm DE pro 9929 → FLVX 线路机 + 落地, 利群京德 moved onto it (ops only)

Task `bestvm-de-node-356` (12-02 TW). No code change, no release, no OTA on other nodes.
Run dir: /root/flvx-workers/runs/bestvm-de-node-356/ (work/ROLLBACK.md, work/api356.log).

## Checklist
- [x] 0. Worktree + plan doc; prod DB backup before panel writes
- [x] 1. Base setup on DE box: swap 1 GB, journald/log caps, fail2ban (permanent), BBR + fq, conntrack max + ctmon, ssh-inventory row
- [x] 2. FLVX node 「Bestvm DE 9929」 (region DE) + agent via panel install command (/etc/flvxx), online, fork.192, v4 + v6
- [x] 3. DDNS name (panel DDNS, keep-address)
- [x] 4. 线路机 flag + type-1 tunnel 「Bestvm DE 9929 -> 端口转发(直连面板 Reality 落地)」 + 线路分组 「Bestvm DE 9929」 (no grants)
- [x] 5. Native landing server (Core, port picker, Reality 域名池 check)
- [x] 6. Admin landing node 「利群京德 DE」 (ss2022, own port)
- [x] 7. Rule 9 「🇩🇪 利群京德」 → DE landing via 利群 修改 flow; vendor fwd 672 target updated
- [x] 8. Verify: fwd 672 running on 百度云广州, e2e exit 82.139.221.88, 到落地/端内 tags, chart 3 京德 ≥5 points
- [x] 9. After 30 min stable: delete old landing node 232 on 99u (config in ROLLBACK.md)
- [x] 10. DE box health check (RAM/swap, agent/Core/flux_agent, journal, listeners)
- [x] 11. ROLLBACK.md, memory, summary, plan committed + pushed

## Result (12-02 TW, done)
| item | id |
|---|---|
| FLVX node 「Bestvm DE 9929」 (线路机 ON, agent `flvxx` fork.192 /etc/flvxx, v4 + v6 reported) | node 65 |
| DDNS (keep-address, static) | bestvm-de.imgamer.top (A) + bestvm-de-v6.imgamer.top (AAAA) |
| tunnel 「Bestvm DE 9929 -> 端口转发(直连面板 Reality 落地)」 (type 1, HTTP+SOCKS on / TLS off, warm pool on) | tunnel 133 |
| 线路分组 「Bestvm DE 9929」 (no user grants) | tunnel group 14 |
| native landing server (30000–39999, ss2022 + vless_reality_vision, Core 256 MB / 100 %) | landing server 20 |
| admin landing node 「利群京德 DE」 ss2022 | landing node 257 :30000 |
| 利群 rule 「🇩🇪 利群京德」 → 257 (vendor fwd 672 etag r2) | rule 9 |
| old landing node 「利群京德 99U」 (Boil HKT 99u :30001) | 232 deleted 15:48 TW |

Base setup on the box: swap 1 GB, journald 200M, logrotate (btmp/wtmp 50M), fail2ban fleet kit (permanent bans), BBR + fq,
nf_conntrack_max 65536 + flvx-ctmon. 救命版 flux_agent untouched.

京德 before → after: exit 58.152.255.186 (99u) → 82.139.221.88 (DE); 到落地 476.5 → 157–264 ms (vendor has two FRA
exits: 154.56.100.93 is 2.4 ms from DE, 38.57.237.x is 112 ms); 端内 ~110 → ~113–118 ms (same line, unchanged);
e2e from dev box via 百度云广州:30001 first byte p50 1491 → 1021–1304 ms, 10 MB 12.9 → 24 Mbps.
Chart 3 line 9: 1-min gap at 15:18 TW, then 12 consecutive points; gap rate 14.6 % before / 13.5 % after (unchanged).
Rollback: /root/flvx-workers/runs/bestvm-de-node-356/work/ROLLBACK.md.
