# 414 — usb: mmwx → FLVX (ops only, no release)

Date: 2026-12-11 19:17–19:35 TW. Branch `ops/414-usb-to-flvx`. Run dir `/root/flvx-workers/runs/usb-to-flvx-414/`.
Recipe: plans 410 (arxiv) / 409 (khalilgao) / 362 (ken) / 413 (backup line TCS). Prod stays fork.211; no code change, no OTA.

Scope: new FLVX user `usb` mirroring his mmwx package 22 (Boil Hinet 158 usb 3人车): direct VLESS Reality node on
Boil Hinet 158 (server 7) with his mmwx credentials, two forwards (Nathan t74, 沪台 t79), 沪台 IPv4 mapping,
one subscription. mmwx is read-only; usb2 (user 60) untouched; 158 hands-off except hot add of the new nodes.

## Checklist
- [x] Read mmwx usb package/node 104/cycle usage (read-only): package 22 1600 GiB, reset 12, end 2027-01-11 00:00 TW,
      device_limit 200; cycle since 11-12 = 58 446 101 617 up + 96 923 742 447 down = 155.37 GB (daily sums; snapshot delta agrees)
- [x] Inspect FLVX: user 60/95 defaults, server 7 nodes/ports (30000–30008 used), tunnels 74/79, sub shapes (sub 4 / 40)
- [x] Validated FLVX DB backup (online backup + integrity_check ok, zstd -t ok): `work/gost.db.pre414-20261211T112009Z.zst` + before snapshot
- [x] Create user `usb` = **96** (1600 GB, reset 12, exp 1799596800000, 200 conns / 5 IPs, num 10, leikwanNum 3) + monitor permission (all other users have it)
- [x] Grant landing server 7 + tunnel grants **578** (t74) / **579** (t79), flow 1600, exp = user, reset 12
- [x] Landing node **290** 「usb · 台灣 Hinet · Reality」 :30009 — uuid = his mmwx per-user client uuid (user_inbound_configs
      `usb vless`, the one in live 10020 clients; node 104's parsed uuid is the owner's), Reality private/public key + empty
      short-id + sni www.lovelive-anime.jp identical to mmwx 10020; dest www.lovelive-anime.jp:443 (as usb2 132);
      default action `outbound:1` 直连-强制ipv4 (= live 10020 routing rule → direct-ipv4); name flag auto (UI default)
- [x] Forwards **845** 「usb · Nathan → Hinet」 t74 :46587 → 290 (auto 专属域名 kdnfkv8.imgamer.top);
      **846** 「usb · 沪台 → Hinet」 t79 :28328 → **291**
  - Deviation: tunnel 79 blocks TLS-fingerprint landings (「此隧道屏蔽了 TLS 协议特征」), so Reality 290 is rejected there
    (that is why usb2 uses SS 133 on 79). Added node **291** 「usb · 台灣 Hinet · SS」 ss2022 :30010 with creds identical to
    his mmwx ss :10024 (server key + his per-user key), default `outbound:1` too (same pattern as plan 410's extra node)
- [x] 沪台 IPv4 mapping 28328 → 10.3.100.20:28328 tcp+udp (LeiKwan rule **1556**, now 10/10 FULL); TCP-checked from dev box + aws-hk; fac-tg-watch active after
- [x] Subscription **46** 「usb · 台灣 Hinet」 (format auto, cn_direct, default 8 分流 entries, entry main) = 290 direct +
      845 via kdnfkv8.imgamer.top + 846 via paid-v4.bgp1.leikwanhost.com; Clash + v2ray fetch list exactly these 3
- [x] rollback.py (dry-run default) + secrets `/root/flvx-workers/secrets/usb-flvx.pass` (600)
- [x] E2E real traffic, 11/11 OK, 5 MB each, exit4 = 125.231.85.25 (= boilhinet.imgamer.top, 158 HiNet), exit6 blocked (force IPv4):
      direct v4 + 158 IPv6 :30009, SS :30010, Nathan dmitnathan + kdnfkv8 :46587, 沪台 paid-v4 + 电信 v6 + 联通 v6 :28328, 3 sub-parsed nodes
- [x] Billing landed on usb (user 110.9 MB, nodes/forwards/grants/server quotas); then user/reset + forward reset, reset logs 76–79 deleted,
      used flow set to 155.37 GB (DB, as plan 410), user_quota / user_server_quota used → 0
- [x] Post checks: server 7 9 old nodes identical (id/port/status/creds hash), rev 104 → 112 applied; 158 Core/helper/xray
      PIDs 516/517/522 unchanged; agents 48/49 online fork.207; backend logs: no panic, only pre-existing node 17 Bestvm US
      flapping redeploy failures; mmwx usb traffic still growing (12-11: 888 → 899 MB)
- [x] Login as usb via real /api/v1/user/login: 2 nodes, 2 forwards, 1 sub (3 items), 155.37 GB / 1600 GB, exp 2027-01-11
- [x] Cleanup temp configs/creds, summary, commit + push plan

## Rollback
`cd /root/flvx-workers/runs/usb-to-flvx-414/work && python3 rollback.py` (dry run) / `--apply`: deletes sub 46, forwards
845/846, nodes 290/291, server 7 grant, grants 578/579, monitor permission, user 96. Mapping 28328 (rule 1556): see rollback.py header.
