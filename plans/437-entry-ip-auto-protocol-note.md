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

## Part 0 — TLS out of a Nobrand entry (12-19 11:02–11:05 UTC, raw: `runs/…-437/work/part0/results.md`)
Question: with a Nobrand box as tunnel ENTRY, the leg entry → next hop leaves through the box's overseas exit — does a
FLVX hop 「TLS」 / MTLS / WSS (`relay+tls|mtls|wss`, the panel's connector + dialer) work there?
- Lab listener on the dev box (`relay+tls/mtls/wss/tcp` on 43701–43704, target HTTP on 127.0.0.1), lab-only gost
  binaries built from this branch's x/ (plain `-L/-F` main, no WS reporter / nft / machine protection), client in a
  transient unit (MemoryMax 64M) under `/root/nb437-test` on the box; one run at a time, ≤ 150 MB per box.
- **Result: works.** 54 沪港 and 67 1cm 沪日: TLS / MTLS / WSS 14/14 runs OK, 0 handshake timeouts, 0 resets; speed
  = the 「TCP」 baseline (54: 19–38 Mbit/s down / 10–19 up; 67: 6–33 / 12–19 incl. path jitter). Source seen = the
  boxes' egress (143.203.126.34 / 87.86.87.125). The gateway judges only INBOUND first packets → the ⚠ keeps its two
  lines (no 「TLS out does not work」 line needed). 53 not tested (scp via the jump too slow; same vendor gateway).
- Cleanup proven: boxes — `/root/nb437-test` gone, no `nb437*` units, no gost437 process (flvxx / flvx_agent /
  flux_agent untouched and active); dev box — `nb437-lab-*` units stopped, ports closed, test files deleted.
- Side finding (lab only): a command-line `-L` without query parameters panics in
  `x/config/parsing/service/parse.go:142` (nil metadata); agents use JSON config, production unaffected.

## Design (as built)
### A. Protocol note (display only, panel only)
- `node.entry_gate` (varchar(32), '' = none, `nobrand` = Nobrand IPLC preset). Admin data: own endpoint
  `POST /api/v1/node/entry-gate {id, gate}` (admin-only like all `/api/v1/node/*`), stripped from node/list for other
  roles, never part of the node dialog (a dialog save does not touch it). The admin landing server view of a native
  server carries `entryGate` (users never see it).
- Frontend preset `utils/entry-gate.ts`: `nobrand` → protocols snell + mieru and the two ⚠ lines. 服务器设置:
  header 「落地服务器设置 · <name>」 gets one amber ⚠ (`EntryGateTip`, click / hover → the lines); 协议模板 hides SS2022 /
  VLESS Reality Vision / VLESS Encryption and 扩展协议 hides AnyTLS on such a server unless one is already on (so it can
  be removed). Nothing is refused by the backend; other servers are unchanged.
- ⓘ per protocol (`ProtocolClientTip`, matrix below) next to every protocol checkbox in 服务器设置 (all servers).
### B. Entry IPs found automatically
- **Agent: no change needed.** Every agent since fork.82 (plan 142, `x/nodeaddr`) already reports the public IPv4 /
  IPv6 on its NICs in the metric message — at start, after a kernel address event (netlink, 2 s debounce) and on the
  10-minute RA tick; only when the set changed and once per panel session. It already skips private / CGNAT /
  link-local / ULA / loopback / 6to4 / NAT64 / documentation ranges, temporary (privacy), deprecated and tentative IPv6
  and docker / veth / tun / wg / tailscale / zt / lxc / gost-tun … interfaces. Plan 437 only hardens the name filter
  (case-insensitive; WARP `WARP` / `CloudflareWARP`, podman, sit / ip6tnl / gre / ipip / vti, nebula) and adds fixture
  tests; the panel also drops WARP client IPv6 2606:4700:110::/48 itself, so old agents need no OTA.
- The whoami egress (plan 334, `node.reported_ip_v4/v6`) is never a source: only NIC-bound addresses become entries.
- **Panel** (`handler/entry_ip_auto.go`, `repo/node_extra_ips_auto.go`): on every changed report (WS hook
  `onNodeAddrs`, async, serialized with DDNS / 国内入口不用域名 and node saves by the node's DDNS lock):
  - candidates = NIC addresses that are not the main address (server_ip / v4 / v6 / intranet), not a manual 附加 IP,
    not owned by a live DDNS record (current IP or what its source selects now; DDNS on or 国内入口不用域名) and not WARP;
  - new ones are appended to `extra_ips` and listed in `node.extra_ips_auto` (TEXT JSON, subset of extra_ips) right
    away (cap 16 incl. manual; manual first);
  - an auto IP missing from the report is kept for **10 minutes** (`repo.AutoExtraGrace`; blips such as a networkd
    restart do nothing), then removed; a one-shot timer per node re-checks when due (no polling). If an auto IP of the
    same family appeared while it was missing (new SLAAC / DHCP prefix), it is the replacement: tunnel `in_ip` /
    forward listen addresses that used the old one are rewritten to the new one by the normal node-sync path, else the
    old address is dropped from them (same as an admin deleting a 附加 IP);
  - an auto IP that became a main address leaves the list; one that a DDNS record now owns becomes manual (literal
    mode) or is dropped (DDNS domain mode: the domain stands for it).
  - offline / no report → nothing changes. Memory: one small map entry per node only while something is pending.
- Node dialog save: the textarea holds the **manual** 附加 IP only; the backend merges the auto ones back
  (`repo.MergeManualExtraIPs`; an old cached dialog that sends the whole list keeps them auto too).
- NAT hint: node/list `entryNat` = the live NIC report has no public IPv4 while the node is reached / leaves over IPv4
  (egress v4 known, WS client IP v4, or an IPv4 main address). Shown as 「NAT 机器：入口 IP 请按商家后台手动填写到附加 IP」
  in the node dialog and as the 附加 IP row of the node card.
- **运营商 tag**: `internal/carrierip` embeds the china-operator-ip BGP lists (chinanet / cmcc / unicom, v4 + v6,
  6 687 prefixes, 128 KB text; generator `internal/carrierip/gen`, refresh with `go generate` — never at runtime).
  Parsed once on first use into per-length sorted slices (~60 KB), lookup ~100 ns, most specific prefix wins, a prefix
  listed for two carriers = unknown. node/list `ipCarriers` = {ip: ct|cm|cu|""} for every literal main / 附加 IP;
  shown as 电信 / 移动 / 联通 / 未识别 tags on the node card (IPv4 / IPv6 rows + new 附加 IP row with ⓘ), the node
  dialog 「入口 IP」 block (tag, IP, 主 / 附加 · 自动 / 手动, NAT hint) and the tunnel 「选择入口 IP」 + 「快速填入」 chips.
  The plan 321 entry labels (forward 入口, 订阅编辑器, 直连链接, 利群入口) now also tag literal IPs of the three
  carriers (display only; no address, link name or subscription changes).
- Node create unchanged (main IPv4 or IPv6 typed as today).

### Client-support matrix (from plan 434, primary sources checked 2026-12-18) — the ⓘ text in `vite-frontend/src/utils/protocol-clients.ts`
| Client (version) | Snell v4 | Snell v5 | Mieru | AnyTLS | VLESS Reality Vision | VLESS Encryption | SS2022 (aes-128-gcm = FLVX) |
|---|---|---|---|---|---|---|---|
| Surge iOS/Mac | yes [3] | yes, only client with QUIC Proxy Mode [1][3] | no | yes iOS 5.17 / Mac 6.4.3 [4] | yes iOS 6.0 / Mac 6.12 [5] | yes (same) [5] | yes (aes only) [6] |
| Shadowrocket 2.2.93 | listed, versions unpublished (unverified) [7] | unverified | yes 2.2.82+ [7][9] | yes 2.2.65+ [8] | yes [7] | yes 2.2.79+ [7] | unverified cipher list |
| Stash 5.1.0 | yes [10] | yes (v4/v5/v6 since 3.6.1) [11] | yes [10] | yes [11] | yes [11] | yes 3.6.1+ [11] | yes (aes) [10] |
| Loon 3.5.4 | yes 3.5.4+ [12] | `version=5` accepted, no QUIC mode [12] | yes, TCP only [12] | yes 3.4+ [13] | yes 3.3.1+ [13] | yes [12] | yes (aes) [12] |
| Quantumult X 1.9.1 | no [14][15] | no | yes 1.9.1+ [14][15] | yes 1.7+ [15] | yes [14][15] | no (sample config) | yes 1.5.2+ [15] |
| mihomo 1.19.35 (Clash Verge Rev 2.6.0, CMFA 2.11.38) | yes 1.19.26+ [16][17] | partial: = v4 wire [16] | yes 1.19.0+ [17][18] | yes 1.19.3+ [17] | yes [18] | yes 1.19.13+ [17][18] | yes [18] |
| FlClash 0.9.6 (Concord core) | yes [21] | yes, QUIC mode unknown [21] | yes [21] | yes [21] | yes [21] | yes [21] | yes [21] |
| sing-box 1.14.10 (SFI/SFA/SFM) | yes 1.14.0+ [23][24] | partial: set v4 [23] | no [26] | yes 1.12+ [25] | yes [26] | no [26] | yes [26] |
| NekoBox 1.4.2 | no [28] | no | plugin (mieru-plugin) [28] | yes [28] | yes [28] | no [28] | yes [28] |
| v2rayN 7.25.6 | custom config only [29] | same | custom config [29] | yes (sing-box core) [29] | yes [29] | yes (Xray core) [29][32] | yes [29] |
| Hiddify 5.9.15 | yes [30] | v5 read as v4 (newest builds) [30] | yes 5.5.5+ [30] | yes [30] | yes [30] | yes 5.5.5+ [30] | yes [30] |
| v2rayNG 2.3.15 | no [31] | no | no | no [31] | yes [31] | yes [31][32] | yes [31] |

Snell server: newest stable v5.0.1, v6.0.0 beta [1][2]. KB: 「The Snell v5 server is backward compatible with v4
clients」 [1]. v4 server ← v5 client: not stated officially; our loopback test shows mihomo `version: 5` (= v4 wire)
works against v4.1.1. FLVX offers v4 / v5 only (agent `landing/types.go`: v6 not offered).

Sources (fetched 2026-12-18): [1] kb.nssurge.com/surge-knowledge-base/release-notes/snell · [2] nssurge.com/blog/snell-v6
· [3] manual.nssurge.com/policies/snell.html · [4] …/policies/anytls.html · [5] …/policies/vless.html · [6]
…/policies/shadowsocks.html · [7] apps.apple.com/us/app/shadowrocket/id932747118 · [8] github.com/anytls/anytls-go
(第三方兼容软件) · [9] github.com/enfein/mieru (third-party clients) · [10] stash.wiki/en/proxy-protocols/proxy-types ·
[11] apps.apple.com/us/app/stash-rule-based-proxy/id1596063349 · [12] nsloon.app/docs/Node/ · [13]
apps.apple.com/us/app/loon/id1373567447 · [14] github.com/crossutility/Quantumult-X/blob/master/sample.conf · [15]
apps.apple.com/us/app/quantumult-x/id1443988620 · [16] github.com/MetaCubeX/mihomo/blob/v1.19.35/adapter/outbound/snell.go
· [17] github.com/MetaCubeX/mihomo/releases · [18] wiki.metacubex.one/config/proxies/ · [19]
github.com/clash-verge-rev/clash-verge-rev/releases/tag/v2.6.0 · [20] github.com/MetaCubeX/ClashMetaForAndroid/tree/v2.11.38
· [21] github.com/concord-net/FlClash/blob/v0.9.6/CHANGELOG.md + github.com/concord-net/concord · [23]
sing-box.sagernet.org/en/docs/configuration/outbound/snell/ · [24] github.com/SagerNet/sing-box/releases/tag/v1.14.0 ·
[25] …/releases/tag/v1.12.0 · [26] sing-box.sagernet.org/en/docs/configuration/outbound/ · [28]
github.com/MatsuriDayo/NekoBoxForAndroid · [29] github.com/2dust/v2rayN (tag 7.25.6) · [30]
github.com/hiddify/hiddify-app + hiddify/ray2sing · [31] github.com/2dust/v2rayNG (tag 2.3.15) · [32]
github.com/XTLS/Xray-core/releases/tag/v25.9.5.



## Release-day effect (read-only NIC survey 12-19, 30 of 33 online nodes, `runs/…-437/work/nic-survey/`)
- No node has a public IPv4 on a NIC other than its main IP.
- 12 nodes gain one auto IPv6 each (not typed in the panel yet; only selectable as tunnel entries, nothing existing
  changes): 12 Bestvm TW, 17 Bestvm US, 18 Bestvm JP B, 25 Bestvm HK STD, 34 Dmit T1, 42 Bestvm HK 年付,
  45 Fachost seednet 黑五 (home broadband, prefix may change → auto replace), 47 AWS HK (DHCPv6), 49 Dmit Nathan,
  56 Dmit Echo, 63 Boil HKT 99u (home broadband), 64 PQS TW. None is owned by a DDNS record (their records are A only).
- Not added: 15 / 26 Datawave (only a deprecated IPv6 — the agent never reports deprecated), 53 / 67 Nobrand (the IPv6
  on the NIC is the Tokyo box's own uplink, not the IPLC entry → excluded once `entry_gate` is set; if the panel adds
  it in the minutes before the post-release step, setting the flag removes it at once), 57 Tcscloud (198.18.2.103 is a
  benchmark range — filtered by the agent and the panel). 2 / 22 / 23 Mkcloud: no SSH route (via 火山), not surveyed.
- NAT hint (no public IPv4 on the NIC, node reached / leaving over IPv4): 20, 45, 47, 48, 50, 51, 53, 54, 57, 58, 59,
  60, 63, 64, 67 (vmsilo 50 / 51 also hold their EGRESS IPv4 as a manual 附加 IP today — same trap as Nobrand, owner's
  call; the panel does not touch manual entries).

## What the release needs
- **Panel only.** Two additive `node` columns (`extra_ips_auto` TEXT default '', `entry_gate` varchar(32) default '');
  rollback to fork.220 just ignores them (the auto IPs then look like manual 附加 IP — harmless, removable by hand).
- **No OTA needed**: every agent since fork.82 already sends the NIC report. The agent filter hardening in this branch
  (case-insensitive names, WARP / podman / kernel tunnel devices) rides along with the next normal agent release; the
  panel drops WARP client IPv6 itself.
- Rebase / merge on the then-current prod tag (built on fork.220).
- Post-release steps (in this order, right after the swap): (1) `POST /api/v1/node/entry-gate {id, gate:"nobrand"}` for
  53, 54, 67 (admin token; endpoint, not the node dialog — no side effects on other fields); (2) the data change below
  through the node dialog (附加 IP now holds only the manual list); check full rows before / after every dialog save
  (memory: a dialog save resets expiry_reminder_dismissed and, on DDNS-off nodes, ddns_provider_id / keep_address /
  record zone ids — restore as in the fork.220 release). (3) Confirm node/list shows 53 / 54 / 67 with `entryGate` and
  no auto entries, and the 12 nodes above with one auto IPv6 each.

## Proposed prod data change (post-release step, NOT applied)
Carried over from plan 434 (vendor portal, 12-18): the current 附加 IP of the three boxes are their EGRESS IPs (wrong
as entries; 54 / 67 egress refuse inbound) → replace with the vendor's 电信 entry, keep 移动 as the main IP.
| Node | 主 IP (移动, unchanged) | 附加 IP: now → new (电信) | flag |
|---|---|---|---|
| 53 Nobrand 5cm IPLC 沪日 | 120.253.251.132 | 87.86.22.15 → 114.28.144.71 | nobrand |
| 54 Nobrand IPLC 沪港 | 120.253.251.146 | 143.203.126.34 → 114.28.144.72 | nobrand |
| 67 Nobrand 1cm IPLC 沪日 | 120.253.251.133 | 87.86.87.125 → 114.28.144.69 | nobrand |
(IX entries 114.111.176.x = SHIXP, unreachable from everywhere we tried → not added.)

## Lab (12-19 10:53–11:05 UTC) — gallery http://104.145.236.29:8791/entry-ip-437/ (34 shots, 1×, desktop 1366 + phone 390)
- Prod SQLite copy (`copy.utc` 10:14 UTC, read-only backup), branch paneld + dist inside `unshare -n -m` (no internet:
  no real agents / DNS / TG / Cloudflare); 妙妙屋 integration token blanked in the copy so 「启用落地」 works offline.
- **Real detection path**: 3 lab agents (this branch's build) each in its own netns + mount ns (veth to the panel,
  private /etc, stub systemctl), fixture NICs: 54 沪港 = 172.16.2.10 only (NAT, like the real box); 50 vmsilo 沪港 =
  private v4 + its own 电信 IPv6 (like the real box); lab node 990 「实验 · 多线机（模拟网卡）」 = 电信 main + 移动 /
  国外 IPv4 + 联通 / 移动 IPv6 + docker0 + wgcf (WARP) dummies. Panel result: 990 got 4 auto 附加 IP (docker0 / WARP
  skipped), 54 / 50 nothing + NAT hint; tags 电信 / 移动 / 联通 / 未识别 as expected.
- Seeded through the lab API / UI: landing on 54 (old defaults SS2022 + Reality), `entry-gate` nobrand on 54, tunnel
  「实验 · 多线入口」 entering 990 + 54; the 54 post-release data step done through the real node dialog (附加 IP
  143.203.126.34 → 114.28.144.72 → tagged 电信); server 22 switched to Snell + Mieru in 服务器设置.
- 改前 = the fork.220 dist (copied read-only from the prod frontend container) on the same data. 0 page errors, 0 panics.
- DB copy, lab agent configs (node secrets), lab JWT key, binaries and dists deleted after the shots; host
  /etc/flvx_agent untouched (lab agents had a private /etc).

## Checklist
- [x] P0 Part 0: FLVX tunnel TLS / MTLS / WSS out of 54 + 67 to a lab listener — works (14/14); cleanup proven
- [x] D design written down (above)
- [x] B1 backend: `internal/carrierip` (generator `gen/`, embedded `data/carrier_cidrs.txt` 6 687 prefixes, lazy lookup,
      tests incl. footprint < 512 KiB and the Nobrand / cloud / IX addresses)
- [x] B2 backend: auto 附加 IP (`node.extra_ips_auto`; reconcile on the WS NIC report, 10-min grace + one-shot timer,
      replacement pairing → node-sync rewrite, DDNS-owned skip, WARP range skip, cap 16, dialog save merge) + node/list
      `ipCarriers` / `extraIPsAuto` / `entryNat` / `nicIps` (admin)
- [x] B3 backend: `node.entry_gate` + `POST /api/v1/node/entry-gate` (admin; kicks a reconcile: gated boxes keep no auto
      entries) + admin landing server view `entryGate`; stripped for other roles; a dialog save never touches it
- [x] B4 backend: plan 321 `EntryLabels.Of` tags literal IPs of 电信 / 移动 / 联通 (display only); landing host
      inventory (relay sources → landings / 妙妙屋 Custom) excludes auto entries so it stays exactly as before
- [x] A agent: detection filter hardened (case-insensitive; WARP / podman / sit / ip6tnl / gre / ipip / vti / nebula)
      + table-driven fixture tests (NAT box, multi-IP, Vmsilo-like, containers / VPN / WARP, special ranges); no
      behaviour change needed for the feature (no OTA)
- [x] F frontend: `utils/entry-gate.ts`, `components/protocol-client-tip.tsx` (ProtocolClientTip + EntryGateTip),
      `utils/protocol-clients.ts` (from 434), HelpTip `icon` prop (from 434), 服务器设置 ⚠ + gate filter + ⓘ per
      protocol, `pages/node/entry-ips.tsx` (card tags + 附加 IP row + dialog 「入口 IP」 block + NAT hint), node form edits
      the manual list, `CarrierTag`, tunnel 「选择入口 IP」 / 「快速填入」 chip tags
- [x] T tests: unit `carrierip_test.go`, `repo/node_extra_ips_auto_test.go` (PlanAutoExtras 15 cases + blip / cap,
      MergeManualExtraIPs), handler `entry_ip_auto_test.go` (report → tags → prefix rotation moves a ticked tunnel entry →
      dialog save → NAT; DDNS-owned addresses never added; entry gate admin + gated box drops auto), contract
      `entry_ip_auto_contract_test.go` (full router, SQLite + PG: list fields, NAT, old-style dialog save, gate endpoint
      403 for users, landing server `entryGate` admin-only), agent `nodeaddr` fixtures.
      Gates r1 (e02c3157): only `TestLandingRelaySourcesSurviveOffline219` failed (SQLite + PG) — the old IPv6 stayed a
      relay source for the 10-min grace → fixed in d76eccb6 (inventory excludes auto entries). Gates r2 (d76eccb6,
      12-19 11:03–11:50 UTC): go vet 0; SQLite `./internal/...` ok, `./tests/contract/...` ok; PG (lab pg :15471)
      handler ok 562 s, repo ok 735 s, contract ok 852 s; agent `x/nodeaddr` + `x/socket` vet + test ok, `go build` ok;
      `npm run build` ok. tsc 0; eslint on 13 changed files = fork.220 baseline (node.tsx 7 errors / 349 warnings
      pre-existing) except tunnel.tsx +2 prettier warnings inside an already-unformatted block; new files 0 findings.
- [x] L lab + gallery `:8791/entry-ip-437/` (34 shots, 1×, desktop + phone, 改前 / 改后, real agents with fixture NICs)
- [x] C commits e02c3157 (code) + d76eccb6 (gated / inventory fix) + docs; branch pushed; CI Build Check 50479536253
      (d76eccb6) green (backend, PG contract, agent, frontend); ledger row 437 「待发布 · 待用户 OK」, 434 row 「作废」;
      summary runs/entry-ip-auto-protocol-note-437/summary.md; memory open-items-1219 / fork-release-and-deploy /
      nobrand-iplc-nodes updated
