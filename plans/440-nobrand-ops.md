# 440 — Nobrand IPLC boxes: journald cap + scan-ban vs gateway 172.16.x.3

Task `nobrand-ops-440` (2026-12-20 TW, owner 「这个第五点赶紧处理一下」, open item B5).
Nodes: 53 Nobrand 5cm IPLC 沪日 (nbnet-2738, gw 172.16.2.3), 54 Nobrand IPLC 沪港 (newnb-416, gw 172.16.12.3),
67 Nobrand 1cm IPLC 沪日 (nbnet-2630, gw 172.16.3.3). SSH via `-o ProxyJump=fleet-aliyun-gz` (aliases nbnet / mmwx-nb17 / mmwx-kfc1).
Ops only — no code change, no release, no OTA, no agent restart.

## Checklist
- [x] Read fleet journald standard (阿里广州 `flvx-size.conf` 200M / KeepFree 500M / MaxFile 32M; newbox104 200M; aws-hk + tcsseednet none)
- [x] Per box: disk/RAM + current journal size, backup journald.conf (+ empty drop-in dir) → `/root/journald-backup-20261220/`
- [x] Add `/etc/systemd/journald.conf.d/90-flvx-cap.conf`, restart systemd-journald, verify (journald reports `max 200M`)
- [x] Code audit (fork.221): agent + panel paths that ban a source IP
- [x] Live read-only check: nft sets, fail2ban, agent logs for 172.16 bans on 53/54/67
- [x] Verdict + fix: phone-local `exclude = 53,54,67` (existing admin setting, no code)
- [x] Memory updates (nobrand-iplc-nodes, open-items-1219)
- [x] Summary (runs/nobrand-ops-440/summary.md)

## Part 1 — journald cap

| Node | Disk / | RAM avail | Journal before | Journal after | Agent PID |
|---|---|---|---|---|---|
| 53 | 1.6G/30G | 595 MiB | 8M (no cap) | 8M, max 200M | unchanged |
| 54 | 1.5G/30G | 368 MiB | 8M (no cap) | 8M, max 200M | unchanged |
| 67 | 1.5G/30G | 284 MiB | 16M (no cap) | 16M, max 200M | unchanged |

Drop-in (same values as the fleet `flvx-size.conf`):
```
[Journal]
SystemMaxUse=200M
SystemKeepFree=500M
SystemMaxFileSize=32M
```
Rollback: `rm /etc/systemd/journald.conf.d/90-flvx-cap.conf && systemctl restart systemd-journald`
(backup of the original config: `/root/journald-backup-20261220/` on each box).

## Part 2 — can anything ban the gateway 172.16.x.3?

Every inbound conn reaches these VMs from the provider gateway (53 172.16.2.3, 54 172.16.12.3, 67 172.16.3.3).

### Code (fork.221 = c695af2f; agent code identical in fork.207/218 for these paths)
- **Scan / 单目标洪水** (`go-gost/x/landing/scan_guard.go:80`, `go-backend/internal/http/handler/landing_scan.go:166-189`):
  keyed by landing inbound tag + *outbound target*; blocks the landing node / pauses its forwards. Never records or bans a source IP. No landings exist on 53/54/67.
- **Per-rule / per-user IP & conn caps** (`go-gost/x/service/service.go:251-287,417-421`, `go-gost/x/nftables/quota_linux.go:254-283,600-614`,
  `go-gost/x/landing/user_limits.go:210-303`): refuse new conns for *that user/rule* while over the cap; nothing is remembered,
  the gateway just counts as one IP per user. Not box-wide.
- **Machine protection** (`go-gost/x/machineprotect`): node-wide total-conn cap (default 1000), not keyed on IP.
- **gost admission / `$$` per-IP limiters**: present in the fork but the panel never generates them.
- **Install scripts / agent-written nft**: no fail2ban / ipset / ban rules; the agent's nft table `inet flvx` holds only WG masquerade.
- **The one real per-source-IP ban: phone-access (手机本地) listener** `go-gost/x/phoneaccess/server.go`:
  peer IP at `:373`, strike on every failed TLS/magic/token handshake `:487`, `failLocked` `:399-425` → **8 fails / 10 min → that IP banned 30 min**
  (`:42-44`), no private/RFC1918 exemption, in-memory. Scope = the phone-access port only (forwards untouched).
  On a Nobrand box the source would be the gateway → every phone user of that node locked out of 手机本地 for 30 min.
  The panel starts this listener on a node as soon as an allowed user with a registered phone has a forward there
  (`go-backend/internal/http/handler/phone_local_push.go:165-225`, switch default ON; prod: ON, mode all, exclude empty, 1 device).
  Also: phone-access is TLS, and the Nobrand gateway black-holes TLS first packets (plan 431) → 手机本地 can never work through these entries anyway.

### Live state (12-20 ~16:50 TW, read-only)
- fail2ban active on all three (fleet `zz-fleet-sshd.local`, jail sshd, port 22 only, nftables-multiport, bantime -1);
  **runtime ignoreip contains 172.16.0.0/12 (and 10/8, 192.168/16, 100.64/10)** on all three. 53: 1987 banned (scanners on the 1:1 exit 87.86.22.15), none in 172.16; 54: 0; 67: 0.
- nft: 53 `inet f2b-table addr-set-sshd` (1987, no 172.16), `inet flvx` (WG masquerade only), `inet flvx_acct`; 54/67: no sets. iptables-nft tables on 53/67 (WG/other panel) have no 172.16 rule.
- No forwards on 53/54/67 → no phone-access listener / entry rows yet. Agent logs 30 d: no ban/scan/block events.

### Verdict
The forwards / landings of these boxes cannot be blacked out by our ban logic: fail2ban ignores 172.16/12, scan/flood never bans a source IP,
caps are per user. The only path that could ban the gateway is the phone-access port (8 fails → 30 min), which is not running there yet
but would start with the first forward of a phone user.

### Fix applied (no code, no release)
- `POST /api/v1/phone-local/admin/save {"exclude":"53,54,67"}` (系统设置 → 手机本地 → 排除入口). Before/after snapshots:
  runs/nobrand-ops-440/work/pl-admin-before.json / -after.json — only `exclude` changed ('' → '53,54,67'); 7 existing entries (2/23/48/49/51/56/59) unchanged.
  Effect: these nodes never get a phone-access listener/port; the App never offers them (they could not work through the TLS-filtering gateway anyway).
- Rollback: same call with `{"exclude":""}`.
- No agent change → fork.223 not needed (439's fork.222 untouched).
