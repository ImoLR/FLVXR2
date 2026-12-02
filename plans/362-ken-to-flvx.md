# 362 — mmwx user `ken` → FLVX (Boil Hinet 158)

User request 2026-12-02 (voice): move the 妙妙屋 user on 158 (`ken`) into the relay panel — create the
account with his expiry / quota, open his landing nodes; he doesn't seem to need tunnels; build every node
he uses, report problems. Same recipe as plan 320 (wings). Ops only, no code change, no release.

Run dirs: `/root/flvx-workers/runs/ken-to-flvx-inventory/` (read-only inventory, raw/ 0600),
`/root/flvx-workers/runs/ken-to-flvx/work/` (ops.log, nodetest.py, rollback.py, DB copy).
Secrets: `/root/flvx-workers/secrets/ken-flvx.pass` (login + sub URL).

## Inventory (read-only, 2026-12-02 17:00–17:15 TW)

- mmwx user `ken` (email mmw@ken.me, no TG), package 6 「Boil Hinet 158 @ken」 (description 「120m」, but
  speed_limit_mbps 0), assignment 39: 2026-11-15 00:00 → **2027-02-13 00:00 TW**, **600 GiB two-way**,
  30-day cycle (is_reset 0; resets seen 08-14 / 09-13 / 10-14 / 11-15), device_limit 100, no IP limit.
- Nodes = 3 official SS2022 (aes-128) inbounds on 158 (mmwx server 12), each multi-user (imolr + ken),
  all with 「禁止国内直连」 (source geoip:cn → block):
  - 10015 `shadowsocks2022-10015` — default (dual stack, egress v6 first) — **the only one in use**
    (~5–700 MB/day, 26.9 GB since 10-03)
  - 10016 `…-强制ipv4` (direct-ipv4) — last traffic 11-18, 0.08 GB total
  - 10017 `…-强制ipv6` (direct-ipv6) — last traffic 11-18 (26.9 GB in Oct)
- Current cycle (since 11-15) on server 12: up 63 794 627 B / down 1 466 857 699 B (≈ 1.53 GB).
- No relays anywhere: 0 FLVX forwards, 0 救命版 forwards to 158:10015–10017; no FLVX user before.
  He connects directly (CN sources are blocked, so from outside CN; Oct IP history 103.100.176.139).
- 0 live connections on 10015–10017 at check time.

## Decisions

- FLVX normal user `ken`, same limits as wings (plan 320): 600 GB, reset day 15 (closest to the
  11-15 cycle), expiry 2027-02-13 00:00 TW, 总连接数 150, 总 IP 数 5, rules 10, 利群 3, no rate limit.
- Landing = FLVX shared landing server 7 「Boil Hinet 158」 (hot add on the FLVX shared core, ports 30000–30999;
  official mmwx inbounds untouched). 3 SS2022 nodes mirroring his 3 inbounds; egress per node:
  - default node → node default action `direct` (system, dual stack) — the FLVX global default action is
    outbound 1 「直连-强制ipv4出站」, which would make it IPv4-only unlike his old 10015
  - 强制IPv4 → outbound 1; 强制IPv6 → new outbound 2 「直连-强制ipv6出站」 (direct, force_ipv6, user allowed)
- No tunnel grants (direct use only). One subscription with the 3 nodes.
- Used traffic = his mmwx cycle usage (the test bytes were overwritten).
- mmwx account / package 6 / inbounds stay until he has switched (user tells ken; we never contact him).

## Tasks

- [x] Read-only inventory (mmwx PG read-only, 158 `ss`/config read, FLVX + 救命版 DB `mode=ro`)
- [x] FLVX DB backup `flvx-gost.db.pre362-20261202T092238Z.zst` (integrity ok)
- [x] User 91 `ken` created (expTime 1802448000000 = 2027-02-13 00:00 TW)
- [x] Landing server 7 granted
- [x] Outbound 2 「直连-强制ipv6出站」 created
- [x] Nodes 258 「台灣 Hinet · SS」 :30004 (direct), 259 「… SS 強制IPv4」 :30005 (outbound:1),
      260 「… SS 強制IPv6」 :30006 (outbound:2); server 7 revision 86 → 95 applied; 158 xray / shared core /
      helper PIDs unchanged (524 / 518 / 519), official config mtime unchanged (11-28 00:25:55)
- [x] Real-client test from the dev box: 258 = v4 114.46.112.15 + v6 2001:b011:980a:79a6:… (CF trace v6,
      same as old 10015), 259 = v4 only, 260 = v6 only; ~40 Mbps each
- [x] Subscription 40 「ken · 台灣 Hinet」 (as ken): Clash 3 SS nodes, v2rayN 3 links, userinfo total 600 GiB,
      expire 1802448000; last_pull reset after the test fetch
- [x] User flow set to the mmwx cycle usage (in 63 794 627 / out 1 466 857 699)
- [ ] User sends ken the login + sub; ken switches
- [ ] After ken confirms: delete mmwx user ken (package 6; ken's clients on 10015–10017 — 158 xray restart → 02–06 TW
      window; the inbounds also carry imolr's key, keep or drop per user)

## Differences vs the old mmwx nodes (told to the user)

- FLVX global rules also block mainland destinations (屏蔽大陆 IP / 网站) and route google@cn / apple@cn via
  forced IPv4; the old inbounds only blocked mainland sources.
- Reset is monthly on day 15 instead of a rolling 30-day cycle.
- New ports / passwords (30004–30006); links change, so ken must re-import the subscription.

## Rollback

`python3 /root/flvx-workers/runs/ken-to-flvx/work/rollback.py [--outbound] --apply` (dry run without
`--apply`): sub 40, nodes 258–260, grant, user 91 (and outbound 2). mmwx side unchanged → nothing to restore.
