# 437 — Entry IPs found automatically (附加 IP 自动 + 运营商标签) + protocol note for the Nobrand boxes

Task `entry-ip-auto-protocol-note-437` (Claude xhigh worker, coordinator c7b19c62, 12-19 TW). **BUILD ONLY** —
branch `feature/3.0.27-437-entry-ip-auto-protocol-note` (worktree `flvxx-437`), base = tag `3.0.27-fork.220` (prod,
f116e8cc). No tag, no release, no prod data change, no OTA, no change on any real node; screenshots → owner approval
first. Gallery: http://104.145.236.29:8791/entry-ip-437/

Supersedes plan 434 (branch `feature/3.0.27-434-protocol-notes-dual-entry`, never released): the owner (12-19) found
the per-node 「入口协议限制」 field, picker greying and typed 运营商 labels too complex. Reused from 434: the client
support matrix (`utils/protocol-clients.ts`) and the per-protocol ⓘ (`ProtocolClientTip`).

## Agreed design (owner OK 12-19 「就按你推荐的这么做」)
### A. Protocol note for the Nobrand boxes (display only)
- Server settings (服务器设置 → 协议模板 / 扩展协议) of a box flagged by us lists only the protocols that pass the
  vendor gateway (Snell v4/v5, Mieru TCP/UDP; protocols already on stay listed so they can be removed) and shows ONE ⚠
  next to the machine name:
  - 当入口用：用户只能用 Snell / Mieru 的落地（网关按客户端第一个包拦 TLS / SS / Reality / AnyTLS / Hy2 / TUIC …）。
  - 被别的机器连进来（中间跳 / 出口）：隧道协议只能选「TCP」。
- Other machines unchanged. The flag is data we set (admin only, not in node create / edit, stripped for users);
  set for 53 / 54 / 67 only in the post-release step.
### B. Entry IPs found automatically
- Agent reports the public IPv4 / IPv6 bound to its NICs (already there since plan 142 = fork.82: start, netlink change
  with 2 s debounce, 10-minute tick; private / CGNAT / link-local / ULA / loopback / docker / veth / tun / wg /
  tailscale / temporary IPv6 excluded). The whoami egress IP (plan 334) is never an entry.
- Panel adds NIC public IPs other than the main IP to 附加 IP, marked auto; manual ones are never touched; an auto IP
  that disappears is removed after a grace (replacement paired so a ticked tunnel entry follows a new IPv6 prefix);
  addresses owned by DDNS records are left alone. Extra IPs stay only *selectable* as tunnel entries.
- NAT box (no public IPv4 on a NIC): nothing added, hint 「NAT 机器：入口 IP 请按商家后台手动填写到附加 IP」.
- 运营商 tag on every main / extra IP from offline CIDR lists (china-operator-ip: chinanet / cmcc / unicom, v4 + v6,
  embedded): 电信 / 移动 / 联通, else 未识别. No per-IP third-party calls.
- Node create unchanged (main IPv4 or IPv6 still typed).

## Part 0 — TLS out of a Nobrand entry (to fill in)

## Design (as built) (to fill in)

## Proposed prod data change (post-release step, NOT applied)
Carried over from plan 434 (vendor portal, 12-18): the current 附加 IP of the three boxes are their EGRESS IPs (wrong
as entries; 54 / 67 egress refuse inbound) → replace with the vendor's 电信 entry, keep 移动 as the main IP.
| Node | 主 IP (移动, unchanged) | 附加 IP: now → new (电信) | flag |
|---|---|---|---|
| 53 Nobrand 5cm IPLC 沪日 | 120.253.251.132 | 87.86.22.15 → 114.28.144.71 | nobrand |
| 54 Nobrand IPLC 沪港 | 120.253.251.146 | 143.203.126.34 → 114.28.144.72 | nobrand |
| 67 Nobrand 1cm IPLC 沪日 | 120.253.251.133 | 87.86.87.125 → 114.28.144.69 | nobrand |
(IX entries 114.111.176.x = SHIXP, unreachable from everywhere we tried → not added.)

## Checklist
- [ ] P0 Part 0: FLVX tunnel TLS / MTLS / WSS out of 54 (+ 53 or 67) to a lab listener; cleanup proof
- [ ] D design written down
- [ ] B1 backend: carrier CIDR package (generator + embedded data + lookup + tests)
- [ ] B2 backend: auto extra IPs (column, merge on agent report, grace removal + replacement pairing, DDNS-owned skip,
      manual save keeps auto, NAT state) + node list fields (ipCarriers, extraIPsAuto, nat) admin / user views
- [ ] B3 backend: entry gate flag column (admin only, stripped, not in node dialog) + landing server view field
- [ ] B4 backend: EntryLabels carrier fallback for literal IPs (display only)
- [ ] A agent: detection filter unit tests extended (table-driven fixtures); no behaviour change needed
- [ ] F frontend: node dialog 入口 IP block (tags, 自动, NAT hint), node card tags, tunnel entry picker / connect-IP
      chips tags, server settings ⚠ + protocol filter + ⓘ per protocol
- [ ] T tests: unit + contract (SQLite + PG), agent tests, tsc / eslint / build
- [ ] L lab (prod DB copy + lab panel + lab agent with fixture NICs) + gallery `:8791/entry-ip-437/`
- [ ] C commits, push, CI green, summary, memory updates
