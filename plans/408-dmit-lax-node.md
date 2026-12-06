# 408 — Dmit Lax T1 → FLVX node + native landing server (ops, no code, no release)

Task `dmit-lax-node-408` (Claude high), 12-06 TW. Recipe = plan 356 (Bestvm DE) minus 线路机 / tunnel / 利群; landing settings
copied from Dmit T1 native landing server 18. Run dir `/root/flvx-workers/runs/dmit-lax-node-408/`.

Box: 救命版 node 80 「Dmit Lax T1」 174.136.207.13 / 2605:52c0:3:19a:be24:11ff:fedc:6a6 (SLAAC EUI-64), Debian 13,
1 vCPU / 967 MB / 1 GB swap. 救命版 flux_agent stays untouched.

## Checklist
- [x] Backups: prod DB copy, ssh inventory + ~/.ssh/config, host config backup on the box
- [x] SSH alias `fleet-dmit-lax` + ssh-inventory row
- [x] Base setup: swappiness 10, journald 200M, logrotate btmp/wtmp 50M, fail2ban fleet kit, BBR + fq, conntrack + flvx-ctmon, ignoreip master
- [x] CF pre-check: dmit-lax-t1 / dmit-lax-t1-v6 free (API only)
- [x] FLVX node 「Dmit Lax T1」 created (US / Los Angeles, vendor DMIT, group like Dmit T1, price 36.9 USD 年付, expiry, DDNS A main + AAAA 附加入口)
- [x] Agent installed (/etc/flvxx, migration prompt n), online, fork.210 agent (prod install cmd), IPv4 + IPv6 reported
- [x] DDNS records synced (panel + CF)
- [x] dmit.io dnsmasq lines (if flvx-dnscache dnsmasq is used)
- [x] Native landing server (like Dmit T1 server 18; 30000–39999), Reality probe OK, 节点总连接数 0, IPv6 entry offered
- [x] Probe group + price pill on public snapshot
- [x] Real-client test v4 + v6 entry via temporary admin landing node; temp node deleted
- [x] Health check on the box
- [x] ROLLBACK.md, memory, summary

## Result (12-06 23:10 TW)
| item | value |
|---|---|
| FLVX node | **66 「Dmit Lax T1」** — US / Los Angeles, vendor DMIT, old group 4 落地, agent `flvxx` 3.0.27-fork.210 (/etc/flvxx), v4 + v6 reported, DNS cache dnsmasq (+ dmit.io → 0.0.0.0 / ::), rule ports 10000-29999,40000-65535 |
| price / expiry | 36.9 USD 年付 (priceCents 3690); expiry 2027-07-09 from 救命版 node 80 |
| DDNS | record 41 `dmit-lax-t1.imgamer.top` A static 174.136.207.13 (main) + record 42 `dmit-lax-t1-v6.imgamer.top` AAAA static (附加入口); 保持节点地址, 用户专属域名 ON; CF both `FLVX DDNS`, unproxied |
| landing server | **21** — publicHost dmit-lax-t1.imgamer.top, 30000–39999, ss2022 + vless_reality_vision + mieru, Core 256 MB / 100 %, 默认 · 强制 IPv4, Reality auto (probe 56 usable, 0 CF), 节点总连接数 0, ipv6Entry = dmit-lax-t1-v6.imgamer.top |
| probe | group 8 「落地」 (+66); public snapshot: US, $36.9 / 年, 215 天 |
| e2e | temp admin nodes 272 (v4, link dmit-lax-t1:30000) + 273 (v6, link dmit-lax-t1-v6:30001), SS2022 xray: dev box v4 5/5 p50 212 ms 92 Mbps; newbox104 v6 name 5/5 p50 27 ms 512 Mbps + v6 literal 5/5 640 Mbps; exit 174.136.207.13 everywhere; both deleted |

Base setup: swappiness 15 → 10 (99-zz-flvx-swap.conf, after the vendor 99-bbr-network.conf), journald 200M, logrotate btmp + wtmp maxsize 50M,
fail2ban fleet kit (12 seeded, permanent, user IP not banned), BBR + fq already from the vendor image, conntrack 8192 → 65536 + flvx-ctmon
(ctmon/hosts.txt), LAX IPs appended to the ignoreip master on newbox104 (no fleet re-push).

Found on the box: the 05:30 PST cloud-init dist-upgrade failed on grub-pc (debconf install_devices empty) and a later `apt install -y dsniff`
(06:44 PST, orphaned, its pts gone) sat in the grub-pc whiptail dialog holding the dpkg lock. Fixed: backed up MBR/1 MiB + /boot/grub,
killed the stuck chain, preseeded install_devices=/dev/vda, `dpkg --configure -a` → grub-install /dev/vda OK, all packages ii.
Kernel 6.12.118 is installed but not booted (running 6.12.95) — no reboot done. cloud-init units stay 「failed」 from 05:32 (cosmetic).

Agent first went in as `flvx_agent` (installer default; the command has no `-n`) → removed and reinstalled with `-n flvxx` like Bestvm DE / Dmit T1.
Rollback: /root/flvx-workers/runs/dmit-lax-node-408/work/ROLLBACK.md.
