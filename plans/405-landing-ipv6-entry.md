# 405 — 落地节点 IPv6 入口（创建时选 IPv4 / IPv6）+ 马年 AAAA DDNS

Task `landing-ipv6-entry-405` (Claude xhigh, coordinator cd00162c). User 2026-12-06:
「直接把这个加进去，顺便把马年的 V6 地址加进 DDNS，创建好，放进去，改动都弄好」. Design agreed in talk
(memory `landing-ipv6-entry-design`): the choice exists only when the landing server's node has IPv6;
choice only at creation (no edit field — to switch, delete and recreate); no subscription-level change.

## Design
- **Trigger** = native landing server whose node has an IPv6 entry address (`repo.LandingIPv6EntryOf`):
  1. an AAAA DDNS record of the node (DDNS on, not 「国内入口：不用域名」, record synced, current IP is IPv6)
     whose name has no A record anywhere (AAAA-only) → that **domain** (main record first, then extra by order);
  2. else `node.server_ip_v6` when it is an IPv6 literal → the **literal**;
  3. else the current IPv6 of a synced AAAA DDNS record whose name is dual-stack → that **literal**;
  4. else a hand-typed hostname in `server_ip_v6` → that **domain** (admin ⚠ when it also has an A record:
     known from DDNS rows, else one cached DNS lookup in the admin list).
  No IPv6 → no new key in any API answer, no option, links / subs byte-identical.
- **Stored**: `landing_node.entry_family` varchar(8) NOT NULL DEFAULT 'v4' (`json:"-"`, views add
  `entryFamily: "v6"` only for v6 nodes). Create request field `entryFamily: "v6"` (admin + user, one
  endpoint `/landing/node/create`); refused when the server has no IPv6 / is not native. No update path.
- **Links** (`LandingNodeLinks` 直连 + Clash/Surge snippets, copy, QR): v6 node → the IPv6 host
  (bracketed literal in URLs); plan 303 专属域名: `ResolveLanding` with the v6 host → the user's name for
  the AAAA record (targets carry V6Only); the 直连 link gets the existing `entryLabel {ipv6}` chip.
- **Subscriptions** (`SubPanelLinks` landing 直连): same host choice, nothing else. An AAAA-only DDNS name
  (no user name) uses the existing plan-302 path exactly like a forward entry on such a name: node built on
  the current IPv6 literal + `EntryDomain` → mihomo / Stash / sing-box get the domain with `AAAAOnly`
  (→ Clash `dns.ipv6: true`), NekoBox / Surge / Base64 keep the literal. A user name → `AAAAOnly` as plan 303.
- **Fallback**: v6 node whose node lost IPv6 → IPv4 PublicHost (as today) + admin ⚠ 「IPv6 入口已失效」 on the
  server card (plan 218 `serverAdminAttention`, not a rule reason → no TG mirror). v6 host = domain that
  also has an A record → admin ⚠ too.
- **Not in scope**: routing rules (禁止大陆直连 = geoip:cn already has v6), agent / Core (listens `*:port`),
  forwards / tunnels (FLVX hops keep the IPv4 PublicHost), shared / external landings, no edit field.

## 马年 DDNS (node 62, landing server 14)
- Node 62 has 用户专属域名 ON with 3 users' names (92/93/94) CNAME → main `boilhinet2.imgamer.top` (A).
  `UserSubdomainMainOf` takes the **AAAA** record as main when A and AAAA mains have different names → a
  **main** AAAA `boilhinet2-v6` would re-point those 3 existing names to a v6-only record (their IPv4
  links / subs break). So the record is added with role **附加入口 (extra)**, like Bestvm DE 9929
  (`bestvm-de` A main + `bestvm-de-v6` AAAA extra). The trigger above accepts AAAA extra records.
- Effects checked on a prod-DB copy before applying: node 62 has no tunnels / chain hops; extra_ips gains
  the domain (keep_address off); panel_ip_family stays prefer_ipv4; the 3 users each get one more name
  (CNAME → boilhinet2-v6) by the plan-305 rule; their existing links / subs stay identical.

## Checklist
- [x] Plan doc + worktree `wt-405`, branch `feature/3.0.27-405-landing-ipv6-entry` from fork.208
- [x] Backend: model column + `LandingIPv6EntryOf` + create option + links + subs + views + ⚠ data
- [x] Frontend: create dialog choice (desktop + H5), v6 tag on node rows, ⚠ reasons, types
- [x] Backend tests: no-v6 server unchanged, v6 link host (literal / AAAA domain / 专属域名), fallback,
      sub AAAAOnly + EntryDomain, create refused without IPv6, API keys absent for v4
- [x] Gates (f1ff38b6 + 70221426): vet 0; SQLite `go test ./...` 30/30 ok; PG `-timeout 60m` repo 1395 s ok,
      contract 1457 s ok, handler: all ok except `TestScanBlockNoticeNeverLost` (plan-402 TG test; DB mark races the
      fake Telegram's call record under parallel load) — passes 5/5 alone on this branch AND on the unmodified fork.208
      tree (pre-existing flake, code untouched here); tsc 0, eslint 0 (changed files), `npm run build` ok
- [x] Lab panel on a prod-DB copy: screenshots desktop + 390 px (create with / without v6, link dialog)
      → :8791/landing-ipv6-405/ (17 files); subs-identical check fork.208 vs 405 on the copy (`work/subcmp-inner.sh`):
      asis 96/96 renders SAME, API 71/71 SAME (only new key: admin `ipv6Entry` on Bestvm DE 9929); with the 马年 AAAA
      simulated: 96/96 SAME, 71/71 SAME (new keys only on servers 14 / 20). Node-62 edit payload captured from the UI
      and replayed on the copy: only `updated_time` changes
- [x] Release order: fork.208 went live 21:04 TW, then release-406-flag shipped plan 406 as fork.209 (21:44 TW). 405 merged
      onto `maintenance/3.0.27-fork.209-landing-flag` @ 50ef872e → branch `maintenance/3.0.27-fork.210-landing-ipv6-entry`
      (clean merge; code tree = the gated 405+406 merge). Gates on that tree: tsc 0, eslint 0, build ok, vet 0, PG handler /
      repo / contract ok; SQLite 29/30 — handler `TestLandingRateTrackerMemoryFootprint` + `TestScanBlockNoticeNeverLost`
      (known flakes, both pass 3/3 alone). Prod-copy fork.209 vs fork.210: 96/96 sub renders + 71/71 API answers SAME (asis
      and with the 马年 AAAA simulated)
- [x] Tag 3.0.27-fork.210 → d3fa874e; CI Build Check 47657797138 + Build and Push Images 47657799626 green first try;
      release Latest, 10 assets = fork.209 set, PINNED_VERSION / REPO ok, compose images fork.210, gost sha256 ok
- [x] Prod swap 22:14:10–22:14:18 TW (`work/deploy-405.sh`, FORKN 209 → 210), rollback
      `/opt/flvx-svc/rollback/pre-fork210-20261206T141410Z/rollback.sh` (→ fork.209) + pre-fork209-*; prune kept 2.
      After: schema diff = `landing_node.entry_family` only (41 rows v4), 0 panic, 32 redeploys failed=0, nodes / landings /
      forwards identical (Tcscloud Seednet revision +2 = startup re-push), 利群 only report tables, subs via CF 156/156
      byte-identical (last_pull restored on 12), 18 forwards diag same as before (#659 0/3 before and after), admin
      server list: only Bestvm DE 9929 gets `ipv6Entry` (bestvm-de-v6), no node view has a new key
- [x] 马年 DDNS 22:23:20 TW (`work/ddns62.py`: node-edit payload captured from the prod UI with every write aborted,
      + AAAA 附加入口 `boilhinet2-v6.imgamer.top`, source 自动): synced in 2 s, CF AAAA 2001:b011:9801:10b2:be24:11ff:fed1:2032
      (TTL 120, unproxied, comment FLVX DDNS; no A record), authoritative + 1.1.1.1 + 8.8.8.8 answer the live v6. Node 62:
      only extra_ips + updated_time changed (panel_ip_family prefer_ipv4, server_ip / v4 / v6 unchanged); A record only sync
      timestamps. Existing names rm2yg3j / sttrdgn / pmvcg5f unchanged (→ boilhinet2); plan 305 added ztcqqvr (92),
      tqufqxs (93), uidwxzs (94) → boilhinet2-v6, ready. Server 14 revision 121 → 121, Core PID 80245 + agent PID
      unchanged, 10 ports listening, 12 马年 node links identical, subs via CF 156/156 identical, 12311 / 10018 / 30000
      open over v4 and v6. Prod (read-only, user 94): create dialog offers IPv6 = uidwxzs.imgamer.top (shots in gallery)
- [x] ~~Real v6 node + E2E~~ — coordinator note 12-06: the user creates the IPv6 node himself; no landing node
      is created on 马年 by this task (ops = release + AAAA DDNS + existing 马年 links / subs unchanged)
- [x] RELEASE-LEDGER, memory, plan complete
