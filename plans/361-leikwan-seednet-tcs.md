# 361 — 利群 Seednet rules: Fachost Seednet 黑五 → Tcscloud Seednet (ops)

Task `leikwan-seednet-tcs` (coordinator ae9978c6, 12-02 TW). Ops only: no code, no release, no OTA, no panel restart.
User 12-02 ~16:55 TW: 「把利群汇聚里面所有用到 Seednet 的全部换成 TCS 那一台，预热也全部改到那边，备线也全部改到那边去」.

Scope: 利群 rule 5 「🇹🇼 利群广台 Seednet」 (vendor fwd 281, 备线 599 linked) and rule 8 「🇹🇼 利群福台 Seednet」
(vendor fwd 615, 备线 711 auto). Old landing server 16 「Fachost seednet 黑五」 (node 45; also runs 妙妙屋 + 救命版 —
touch only FLVX landing nodes 223/228). New landing server 12 「Tcscloud Seednet」 (node 57).

Run dir: /root/flvx-workers/runs/leikwan-seednet-tcs/ (work/api361.log = every panel write, work/ROLLBACK.md).

## Checklist
- [x] Wait for release worker `release-fork194-leikwan-355` to finish (no panel writes before; read-only prep only)
- [x] Backup: validated gost.db copy + rule/landing/备线 rows (0600)
- [x] Create admin ss2022 landing nodes on server 12: 「利群广台 Seednet TCS」, 「利群福台 Seednet TCS」
- [x] Rule 5 changeTarget → TCS node; check 备线 599 follows
- [x] Rule 8 changeTarget → TCS node; check 备线 711 follows
- [x] Rule 5 warm override cleared (`accel {}`) → line default; warm conns on TCS ports, 0 on Fachost
- [x] Confirm vendor target survives TCS IP change (DDNS host)
- [x] e2e per rule via 百度云广州 主入口 (exit = TCS IP), 到落地 / 诊断 OK
- [x] ≥30 min stable → delete landing nodes 223 / 228; Fachost :30000/:30001 closed; mmwx/flux_agent untouched
- [x] ROLLBACK.md, memory updates, summary, plan committed + pushed

## Results
All times TW 12-02. Prod = fork.194 (release worker finished 17:35; no panel write before that).
Backup: runs/leikwan-seednet-tcs/work/gost.db.pre361-20261202T093543Z (integrity ok) + rows-before.json (0600). Rollback: work/ROLLBACK.md.

| rule | old landing:port | new landing:port | 备线 before → after | warm before → after | e2e exit (主入口 百度云广州) | 到落地 before → after |
|---|---|---|---|---|---|---|
| 5 🇹🇼 利群广台 Seednet (vendor 281, etag r2→r3, 17:36:52) | 223 「利群281 Fachost」 facseednet.imgamer.top:30000 | 261 「利群广台 Seednet TCS」 tcsseednet.imgamer.top:30000 | 599 備線·281 (linked) facseednet:30000 → tcsseednet:30000 (landing 261) | override warmMain 0 / returnCheck off → line default warm 4 / returnCheck on; TCS :30000 = 4 vendor-exit conns + 2–3 备线 (AWS HK) | 175.182.36.122 (Fachost) → 106.104.71.130 (TCS); first byte p50 2790 → 760–970 ms | 32.5 → 30.5 ms |
| 8 🇹🇼 利群福台 Seednet (vendor 615, etag r2→r3, 17:39:01) | 228 「利群福台 Seednet Fachost」 facseednet.imgamer.top:30001 | 262 「利群福台 Seednet TCS」 tcsseednet.imgamer.top:30001 | 711 備線·615 (auto) facseednet:30001 → tcsseednet:30001 (landing 262) | line default warm 4 (unchanged); Fachost :30001 had 4+1 → TCS :30001 = 4 vendor-exit conns + 2 备线 | 175.182.36.122 → 106.104.71.130; p50 846 → 760–800 ms | 38.5 → 36.5 ms |

- 备线 real test from 百度云广州 straight into the 备线 entry ports (163.53.52.189:52405 / :48927, Mkcloud 深港ixp1 tunnel 4): 5/5 each, exit 106.104.71.130, ~104 ms first byte, 125–140 Mbps. No forced failover.
- 诊断 (both rules): all rows green incl. the 备线 row (75 / 51 ms); 到落地 rows back (exit 45.43.36.199 / 165.101.153.33 at the time; exits rotate).
- IP change: the vendor target is the DDNS name tcsseednet.imgamer.top (= landing server 12 publicHost), kept by FLVX panel DDNS record 4 (source panel = agent-reported IP, TTL 120; boil changes the IP daily 04:00). Same mechanism class as before (facseednet.imgamer.top was a DNS name too, its A record kept outside the FLVX DDNS table).
- Stable 17:39–18:13: 3 rounds × 2 rules e2e 6/6 OK, Fachost :30000/:30001 0 conns.
- 18:14 landing nodes 223 / 228 deleted; Fachost :30000/:30001 closed; xray / mmw-agent / mmwxc-helper / flux_agent active (untouched). Landing server 16 (Fachost) stays enabled with 0 nodes.
- Admin links of rules 5/8 changed (new SS keys) → admin sub 27 changed; client must re-import.
