# 423 — 「备用线路 · 沪台」 for usb + usb2 (ops, 2026-12-17)

Ops only (no code, no release, no OTA). Same recipe as plan 420 (umrrr / khalilgao).

## Why
- usb (user 96) reported the Dmit Nathan → TCS Seednet 备用线路 dropping on and off today (BOIL HiNet maintenance,
  extended to 12-18).
- Findings 21:3x TW: client ↔ Dmit Nathan leg = public internet peak loss (Aliyun GZ → Nathan ping 13 % / 10 %, later
  1.7 %; Baidu GZ 0 %; GZ → 沪台 entry 0 % at the same time). Nathan agent only logs client-side resets/timeouts for
  fwd 847 (~25 / day, Sichuan IPs). Nathan → AWS HK → TCS fine apart from the daily TCS IP change (04:07, ~1 min) and
  one 11 s probe miss at 18:21. TCS Core up 4.8 days, load ~0.
- usb and usb2 (user 60) share client IPs (101.204.249.252, 171.216.x) and one TG peer 「USB」 → same person.
- User: give both accounts the 沪台 backup, drop the old 沪台 → HiNet relay, keep only the backup 沪台 relay; then
  draft a TG notice for review.

## Tasks
- [x] Validated DB backup `gost.db.pre423-20261217T134016Z.zst` + rows-before.json (run dir).
- [x] TCS SS2022 landing nodes: 300 (usb, :30014), 301 (usb2, :30015), name 「备用线路 · TCS Seednet · SS」, flag auto.
- [x] Old 沪台 forwards paused + parked: 846 (usb) 28328 → 54196, 347 (usb2) 40778 → 47042.
- [x] New forwards 「备用线路 · 沪台 IPv4 BGP」 (tunnel 79): 856 usb :28328 → 300, 857 usb2 :40778 → 301
      (LeiKwan IPv4 port map unchanged, 10/10).
- [x] Subs 46 (usb) / 4 (usb2): old 沪台 item removed, new item `48|paid-v4.bgp1.leikwanhost.com` appended, other items
      unchanged.
- [x] Real traffic test (local mihomo): v4 + v6 entry for both → exit 123.204.7.85 (TCS), 3 MB download OK.
- [ ] TG notice to 「USB」 — draft shown to the user first.
- [ ] After maintenance (user decides): `python3 rollback.py --apply` in runs/backup-line-hutai-usb-1217.

## Rollback
`/root/flvx-workers/runs/backup-line-hutai-usb-1217/rollback.py [--apply]`: sub items back → delete 856/857 → old
forward back to its port → resume 846/347 → delete nodes 300/301.
