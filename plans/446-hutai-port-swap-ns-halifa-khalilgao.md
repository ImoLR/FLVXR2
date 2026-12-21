# 446 — 沪台 IPv4 port 10401: ns-halifa → khalilgao 备用线路 (ops, no release)

Owner request 2026-12-21. 沪台 (node 48 Leikwanhost 沪台IPLC) IPv4 entry
`paid-v4.bgp1.leikwanhost.com` has all 10 LeiKwan port mappings in use. ns-halifa
(user 93) used only ~11 MB on 沪台 in 15 days → free his port **10401** (fwd 819) and
reuse it for a new khalilgao (user 95) 沪台 relay to his 备用线路 (TCS Seednet).
LeiKwan mapping 10401 → 10.3.100.20:10401 is user-agnostic → **no mapping change**.
No TG notice to ns-halifa; khalilgao notice = draft only (owner sends).

Scope: prod panel data via the panel API only (no code, no release, no OTA, no raw DB writes).
Run dir: `/root/flvx-workers/runs/hutai-port-swap-446/` (recipe from
`runs/backup-line-hutai-khalilgao-1220/`).

Untouched: ns-halifa fwd 818 (Dmit Nathan) + 843, landing nodes 267/268; khalilgao main 沪台
fwd 834 (:12821 → 马年 10016), Nathan fwd 835/844 (landing_auto_paused, Nathan cap), TG bot /
fac-tg-watch, LeiKwan mappings, 158.

## Checklist
- [x] Branch `ops/446-hutai-port-swap` + this plan
- [x] Validated SQLite backup of prod gost.db (zstd) + JSON snapshot of touched rows
- [x] Sub output snapshot (all subs) before
- [x] Delete fwd 819 (as user 93, like the UI); drop the sub 42 item that references 819 (keep others)
- [x] Port 10401 free on node 48 (DB + agent listener gone)
- [x] TCS SS2022 landing node for user 95 on landing server 12 (「备用线路 · TCS Seednet · SS」, nameFlag auto)
- [x] New fwd 「备用线路 · 沪台 IPv4 BGP」 user 95, tunnel 78, node 48 :10401 → that node
- [x] Sub 44: append the new item (IPv4 entry), keep all existing items
- [x] Sub output after: only subs 42 / 44 changed
- [x] e2e from the dev box: SS2022 via paid-v4.bgp1.leikwanhost.com:10401 → exit TCS Seednet; main 834 :12821 → 马年
- [x] khalilgao per-server quota on TCS / 沪台 checked (report only)
- [x] rollback.py (dry-run default) written + dry-run OK
- [x] TG draft for khalilgao (not sent)
- [x] Memory updated (hutai-v4-port-map, khalilgao-to-flvx, open-items-1219)
- [x] Plan marked complete + pushed

## Result
Done 2026-12-21 18:48–18:55 TW (all writes via the panel API as the owning user; no code, release or OTA).
- DB backup `runs/hutai-port-swap-446/gost.db.pre446-20261221T104810Z.db.zst` (integrity ok); rows-before/after.json.
- Sub 42 (ns-halifa): 819 item removed — it had a stale IPv6-literal entry and already rendered nothing
  (counts missing 1 → 0, output still 3 nodes). Fwd 819 deleted; :10401 gone from DB and from the node 48 listener.
- TCS SS2022 node **305** :30012 (user 95, server 12, nameFlag auto); fwd **863** 「备用线路 · 沪台 IPv4 BGP」
  t78 node 48 :10401 → tcsseednet.imgamer.top:30012; sub 44 item appended (5 → 6 nodes).
- Stored sub rows: only 42 and 44 changed (15 subs total).
- e2e (dev box, mihomo, 1 MB): 863 v4 :10401 exit 112.104.26.96 (TCS Seednet); 834 v4 :12821 exit 114.41.82.10 (马年).
- Quota user 95: 沪台 node 48 43.4/200 GiB, TCS node 57 no cap (67 GiB used), Nathan 49 100.33/100 paused (unchanged).
- `rollback.py` dry-run OK. TG draft for khalilgao written, not sent.
