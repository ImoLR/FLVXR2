# 434 — Protocol client-support notes + per-node gateway protocol limits + labelled 移动 / 电信 entries

Task `protocol-notes-dual-entry-434` (Claude xhigh worker, 12-18/19 TW). **BUILD ONLY** — branch
`feature/3.0.27-434-protocol-notes-dual-entry` (worktree `wt-434`), base = tag `3.0.27-fork.219` (prod). No tag, no
release, no prod data change; screenshots → owner approval first. Gallery: http://104.145.236.29:8791/protocol-notes-434/

## Background (owner 12-18, voice)
Nobrand IPLC nodes 53 「Nobrand 5cm IPLC 沪日」, 54 「Nobrand IPLC 沪港」, 67 「Nobrand 1cm IPLC 沪日」 sit behind a vendor
user-space gateway that judges the FIRST packet (plan 431 nobrand-iplc): pass = Snell v4/v5, Mieru TCP/UDP, SSH,
WireGuard, FLVX tunnel 「TCP」; blocked = Reality, VLESS-Enc, Trojan, AnyTLS, ShadowTLS, SS-2022/AEAD, Hy2, TUIC, FLVX
tunnel 「TLS」/MTLS/WSS/MWSS. Each box has two usable entries with the same port block: 移动 (CM, province whitelist) and
电信 (CT). 「国内入口：不用域名」 is ON for all three.

## Part 0 — ops checks (12-18 ~23:30–23:50 TW)

### 0.1 Snell v4 / v5 on 54 after the MTU fix (eth0 1420)
Client = fleet-aliyun-gz (mihomo v1.19.35), servers = temp systemd-run units under `/root/nb434-test` on 54
(ports 1084–1087), target = VM-local HTTP, ≤ 25 MB down / 10 MB up (15 s cap), one run at a time. Removed afterwards
(54: no files / units / listeners left; aliyun-gz: same). Raw: `runs/protocol-notes-dual-entry-434/work/results.txt`.

| Server | Entry | Down Mbit/s | Up Mbit/s |
|---|---|---|---|
| official snell-server v4.1.1 | 移动 120.253.251.146 | 149 / 152 / 158 / 147 / 143 | **5.3** / 107 / **12.6** / 108 / **5.3** |
| official snell-server v5.0.1 | 移动 | 142 | 112 |
| FLVX Core v1.4.96 Snell v4 inbound | 移动 | 156 / 158 / 160 / 148 / 148 | 109 / 110 / 111 / 106 / 109 |
| FLVX Core v1.4.96 Snell v5 inbound | 移动 | 160 | 114 |
| official snell-server v4.1.1 | 电信 114.28.144.72 | 162 | 114 |
| official snell-server v5.0.1 | 电信 | 160 | 108 |
| FLVX Core Snell v4 / v5 | 电信 | 158 / 153 | 103 / 107 |

Result: the slow upload is a quirk of the **official snell-server v4.1.1 binary** through the 移动 entry (3 of 5 runs),
not of the MTU and not of FLVX. FLVX native landings do not run snell-server: they run the pinned Core
(`mmwxc-core` v1.4.96 = Xray fork, `proxy/snell`, one v4/v5 wire format, accepts v4 and v5 clients) → **FLVX Snell v4
and v5 are both fine on 54** (5/5 runs ~110 Mbit/s up). The client was the same in all runs (mihomo; its `version: 5`
= v4 wire, see 0.2), so the difference is purely the server binary.

### 0.2 mihomo and Snell (plan 431 claim re-checked)
- Local loopback test (dev box, mihomo v1.19.35 × snell-server v4.1.1 / v5.0.1 / FLVX Core v4 / v5): client
  `version: 4` and `version: 5` → 200 OK against **all four servers**; `version: 1/2/3` → connection reset
  (server log 「Decryption failed」).
- Source (mihomo v1.19.35 `adapter/outbound/snell.go`): `if option.Version == snell.Version5 { // Snell v5 servers are
  backward-compatible with v4 clients. option.Version = snell.Version4 }`; the switch accepts 1/2/3/4/6. Snell v4/v5
  arrived in mihomo v1.19.26 (2026-05-31, PR #2817), v6 in v1.19.34 (2026-11-11). Docs listing v1–v3 only are stale.
- So 「Clash Meta OK」 from plan 431 is right for mihomo ≥ 1.19.26, with v5 = v4 wire (no QUIC Proxy Mode).

### 0.3 Client-support matrix (primary sources, checked 2026-12-18) — the UI text (`vite-frontend/src/utils/protocol-clients.ts`)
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

### 0.4 Node region CN vs JP (report only, nothing changed)
- **Nothing functional** depends on `node.region`: the mainland-landing refusal is IP based (`cnlanding` geoip on forward
  targets), 「国内入口：不用域名」 is its own flag, limits / routing never read the region.
- **Display only, but user-visible:** (a) plan 406 自动国旗 — a landing on 53 / 54 is named 「🇨🇳 …」 in links and
  subscriptions (lab: 「🇨🇳 沪港 Snell」) although it exits in Tokyo / HK; (b) 我的节点 groups such a server under
  「🇨🇳 中国大陆」 (plan 286); (c) the tunnel page groups a tunnel whose exit is 54 under 「🇨🇳 中国大陆」 and the forward
  picker's exit-region groups follow it; (d) public 探针 flags / groups (53/54 🇨🇳, 67 🇯🇵); (e) the tunnel entry picker
  shows the entry's region name (CN is right there: users dial Shanghai).
- Suggestion (owner decides): keep node region = CN for all three (entry side, consistent; 67 is JP today) and, when a
  landing server is enabled on one, set its 「显示地区」 (server settings, `landing_server.region_override`) to JP / HK
  so the flag and grouping follow the exit.

## Design (as built)
1. **Protocol notes** (frontend only): `utils/protocol-clients.ts` (the matrix above, short Chinese lines) +
   `components/protocol-client-tip.tsx` (`ProtocolClientTip` = HelpTip ⓘ per protocol; with `warn` it becomes the amber
   ⚠ and the gateway reason comes first; `GatewayBlockedTip` = one ⚠ listing what a picker greys out). Placed at: create
   dialog 「协议模板」 (selected protocol), server settings 协议模板 + 扩展协议 (one per protocol), 直连链接 dialog
   title, node details 「协议 / 端口」. `HelpTip` got an optional `icon` prop (additive).
2. **入口协议限制** = `node.entry_protocol_allow` (TEXT JSON allow-list, '' = off, admin only, stripped for users).
   Items: landing ss2022 / vless_reality_vision / vless_enc / anytls / snell / mieru + transport tcp / mtcp / tls / mtls
   / wss / mwss. Preset 「Nobrand 网关：仅 Snell / Mieru / TCP」 (MTCP passes but ~15 Mbit/s → custom only).
   - Refused (new choices only): landing node create with a blocked protocol (in the create tx); server save newly
     enabling a blocked protocol (one already on stays); rule target (landing node / new landing) through a tunnel
     whose entry node blocks its protocol — all rule modes (the gateway sits before gost / nftables), only when the target
     changes; tunnel create / update with a relay / exit hop entering a limited node on a blocked transport, unless that
     (node, transport) pair was already stored.
   - Pickers: create dialog + rule target + tunnel hop selects grey blocked items, label suffix 「（入口网关会拦截）」
     (native selects show no descriptions), ⚠ next to the label with the reasons; server settings checkboxes ⚠.
   - Landing enable on a limited node starts with the allowed protocols its agent runs (snell + mieru).
   - Admin ⚠ (never auto-changed): node card chip 「仅 Snell / Mieru / TCP」 + ⚠ list (node/list `entryGatewayIssues`:
     servers with blocked protocols on, landing nodes using them, tunnel hops, rules); landing server attention
     (`serverAdminAttention` → 落地设置 corner ⚠ + server ⚠); tunnel card / row ⚠ (`gatewayHopIssues`).
3. **入口运营商标签** = `node.entry_carriers` (TEXT JSON {address: ct|cu|cm}, admin only). Plan 321 tags came only
   from DDNS records (no_domain nodes have none) → node-level tags are merged into the same `LoadEntryLabels`
   (a DDNS carrier for the same host still wins). Shown wherever plan 321 tags show (forward 入口, sub editor pool,
   利群 entries) + new: tunnel list `inIpLabels`, 选择入口 IP chips. Handed out: a landing whose server host is one of
   the tagged entries gives one 直连 per entry (直连链接 cards tagged 移动 / 电信; names 「X 移动」/「X 电信」;
   subscription 「X（直连 移动）」 key `l:<id>` (unchanged) + 「X（直连 电信）」 key `l:<id>:<host>`); rules entering
   through several tagged entries of one node are named 「… · 节点 移动 / 电信」 instead of ①② in subscriptions.
   沪台 48 (DDNS tags) is unchanged on purpose. 我的节点 server ⓘ shows 「入口：移动 … · 电信 …」.
   Node dialog: 「入口运营商标签」 rows for each IP literal (main + 附加 IP) when there are ≥ 2 (or one is tagged).
- **Panel only** — no agent change, no OTA. DB: 2 additive columns on `node` (GORM AutoMigrate, default '').
  Rollback to fork.219 just ignores them.

## extraIPs on 53 / 54 / 67 today (egress IPs) — what reads them
- Default tunnel `in_ip` never includes 附加 IP; they are only handed out when an admin ticks them in 「选择入口 IP」
  (the chip is offered as 「附加 IPv4」 — a trap: 54 / 67 egress refuse inbound). No tunnel / forward uses 53 / 54 / 67
  today (prod snapshot 12-18: 0 chain rows) → nothing handed out wrong yet.
- Other readers: chain-upstream guard `NodeGuardHosts` (also reads `reported_ip_v4/v6` = the same egress IPs, so
  removing them from extraIPs changes nothing), landing-target host matching, probe / 救命版 address matching (old
  panel matches 54 by 120.253.251.146), warm-pool host mapping, node sync (address change → tunnel in_ip rewrite; none).

## Proposed prod data change (post-release step, NOT applied) — via the real node dialog (as in the lab)
| Node | 附加 IP: now → new | 入口运营商标签 | 入口协议限制 |
|---|---|---|---|
| 53 Nobrand 5cm IPLC 沪日 | 87.86.22.15 → 114.28.144.71 | 120.253.251.132 移动 · 114.28.144.71 电信 | Nobrand preset |
| 54 Nobrand IPLC 沪港 | 143.203.126.34 → 114.28.144.72 | 120.253.251.146 移动 · 114.28.144.72 电信 | Nobrand preset |
| 67 Nobrand 1cm IPLC 沪日 | 87.86.87.125 → 114.28.144.69 | 120.253.251.133 移动 · 114.28.144.69 电信 | Nobrand preset |
Egress stays known as the agent-reported `reported_ip_v4` (= the same addresses today). Expected effect: no tunnel /
forward rewrite (none use these nodes), no agent push beyond the usual node save. Optional: landing server 「显示地区」
(0.4).

## Lab (12-18 16:25–16:44 UTC)
Prod DB copy (15:47 UTC), branch paneld + dist in `unshare -n -m` (no agents / DNS / TG; mmwx integration token blanked in
the copy so 启用落地 works offline). Before shots = the fork.219 dist (copied read-only from the prod frontend container)
on the same copy. Seeded through the lab API / UI: landing on 54 with the old defaults + one SS2022 node, tunnel
「阿里广州 → 沪港（TLS）」 (exit 54 TLS), port-forward tunnel 「沪港 IPLC 入口」; then the 53 / 54 / 67 dialogs saved for
real (table above), Snell + Mieru enabled in server settings, 「沪港 Snell」 created, 电信 entry ticked in the tunnel,
rule 「沪港入口 → 测试」. Checks: create select = SS2022 / Reality greyed + Snell / Mieru; hop select = only TCP;
rule-target list greys every SS / Reality / AnyTLS node with 「隧道入口「Nobrand IPLC 沪港」的网关会拦截 …」; sub pool
「沪港 Snell（直连 移动）」 l:304 + 「（直连 电信）」 l:304:114.28.144.72; forward 861 entryLabels 移动 / 电信; 0 page
errors. DB copy deleted after the shots.

## Checklist
- [x] P0.1 Snell v4/v5 re-test on 54 (CM + CT, snell-server and FLVX Core), cleanup proof
- [x] P0.2 mihomo Snell v4/v5 verified by test + source
- [x] P0.3 client matrix from primary sources
- [x] P0.4 region CN/JP functional impact (report only)
- [x] D design (above)
- [x] B backend: model cols, node create/update + list (admin only), repo gateway / carriers / issues, refusals (landing
      create in tx, server save, rule target pre/after, tunnel hop in tx), views (entryBlocked, labelledEntries,
      entryGatewayIssues, gatewayBlocked, gatewayHopIssues, inIpLabels), per-entry 直连 links + sub, sub rule names
- [x] F frontend: protocol-clients + ProtocolClientTip / GatewayBlockedTip, node dialog fields + card chip ⚠, create /
      settings / extra / links / details / my-tree facts, rule-target, tunnel hop selects + ⚠ + entry chips
- [x] T tests: unit `repository_entry_gateway_test.go` (normalize, Blocks / messages, carriers, direct entries, DDNS
      label precedence); contract `entry_gateway_contract_test.go` (SQLite + PG: node dialog validation / storage /
      admin-only list, enable defaults, entryBlocked / labelledEntries / issues views, landing create refusal, per-entry
      直连 links, server save refusal, tunnel hop refusal + legacy edit allowed, gatewayHopIssues + inIpLabels, user
      tunnel gatewayBlocked, rule refusals (landing node + new landing; typed target OK), node ⚠ issues, forward
      entryLabels, sub pool 直连 移动 / 电信 keys + rule names). Final run 12-19 20:35–21:16 UTC on 50c84042:
      go vet 0; SQLite `./internal/...` ok, `./tests/contract/...` ok; PG (lab pg :15471) handler ok 487 s, repo ok
      576 s, contract ok 811 s; `npm run build` (tsc + vite) ok. First run (2f35d0b2) failed only
      `TestSubPullQueries` (cold render 18 statements > budget 16, SQLite + PG) — fixed in 50c84042 (rule entries take
      the tag from the node rows already loaded; 直连 path queries only when some node has tags). eslint changed files:
      errors = base (forward.tsx 16, node.tsx 7, pre-existing); new / small files 0 findings; node.tsx +24 and
      tunnel.tsx +45 prettier-style warnings on new lines in files that already carry 349 / 1357 (not reformatted).
- [x] L lab + gallery `:8791/protocol-notes-434/` (34 shots, 1×, desktop + H5, 改前 / 改后)
- [x] C commits 2f35d0b2 (code) + 45cff59e (plan) + 50c84042 (statement-budget fix) + docs; branch pushed; CI Build
      Check 50374782992 (45cff59e) + 50383129992 (50c84042) green (agent, backend, frontend, PG contract); ledger row
      434 「待发布」; summary runs/protocol-notes-dual-entry-434/summary.md
