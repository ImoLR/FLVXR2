# 421 — khalilgao 马年 VLESS: blocked :10017 → new node with Vision + port watch (ops, no release)

User 2026-12-17 ~04:30 TW. Findings (read-only, 03:45–04:30 TW):
- 马年 showed 900+ connections = ~740 SYN-RECV from one China Mobile IP to :10017 (khalilgao VLESS Reality, node 280).
- :10017 is GFW-blocked from the mainland (阿里广州 connect times out, 10024/10025 fine, outside + Nathan → 10017 fine).
- Node 280 is the only FLVX VLESS landing node without Vision (flow '', 1 of 25) — copied byte-identical from mmwx.
- His Nathan relay (fwd 835 → 10017) still works (real traffic test 04:3x TW, exit HiNet). Bulk of his traffic is his
  own relay → SS 10016 (not touched).

Decision (user): new port + Vision in one go, delete the old port, watch new port / Nathan entry / old 10017 and TG on
change, then message him (text confirmed by the user first).

Panel rule: protocol/port of a landing node cannot be edited → new node + re-point the forward (supported path).

## Tasks
- [x] backup — gost.db .backup + integrity + zstd; rows-before.json (node 280, fwd 835 + port, sub 44)
- [x] node — create VLESS Reality on 马年 as khalilgao (panel picks free port, new uuid/keys, flow vision, nameFlag auto); rename 「khalilgao · VLESS <port>」
- [x] forward — fwd 835 → new node (same Nathan port 24775), rename 「khalilgao · Nathan → <port>」
- [x] sub — sub 44: the 280 direct item → new node direct item (same position; routing unchanged)
- [x] verify — TCP outside / 阿里广州 / Nathan → new port; real traffic direct + Nathan via rendered sub (xray, vision)
- [x] delete — delete node 280 (frees 10017)
- [x] watch — flvx-khalil-port-watch.timer (30 min, 30 days): new port / old 10017 (closed: refused = 解封) / Nathan 24775 from 阿里广州 with outside control; SYN-RECV ≥ 200 on 马年 ports; TG on change (2 runs) + final summary
- [x] notify — TG to khalilgao (newbox104 session, stop/start fac-tg-watch, name check) with the user-approved text
- [ ] memory + ledger

Scripts: /root/flvx-workers/runs/khalilgao-vision-421/{run.py,rollback.py,nodetest.py}, watcher /root/flvx-workers/khalil-port-watch.py.
Rollback: rollback.py --apply before `delete`; after `delete`, restore 280 from the backup (409 copycreds pattern) — 10017 is blocked anyway.

## Result (12-17 04:38–04:45 TW)
- Backup gost.db.pre421-20261216T203821Z.zst (integrity ok) + rows-before.json.
- New node **299 「khalilgao · VLESS 10028」** (flow xtls-rprx-vision, new uuid/keys, nameFlag auto).
- fwd 835 → 299, renamed 「khalilgao · Nathan → 10028」, Nathan port 24775 unchanged. Sub 44: 280 direct → 299 direct (same slot, routing unchanged); rendered sub shows flow vision on both.
- Verify: TCP 10028 OK from outside / 阿里广州 / Nathan; real traffic direct 10028 + Nathan 24775 both exit HiNet 114.26.132.54, 5 MB @ 15–16 Mbps.
- Node 280 deleted 04:39 TW; :10017 no longer listens (outside → refused, 阿里广州 → timeout = still blocked).
- Watch flvx-khalil-port-watch.timer on (30 min, until 2027-01-16); first run new ok / old blocked / Nathan ok; start TG sent.
- TG to khalilgao 「Khaili Gao」 msg 28445 (user-approved text), fac-tg-watch active after.
- Backup lines unchanged: 备用线路 Nathan → TCS VLESS 289 already vision; 沪台 IPv4/IPv6 → TCS SS 298; no direct items for backup lines.
