# 410 — mmwx user arxiv → FLVX (ops, no release)

Task `arxiv-to-flvx-410` (2026-12-10 18:07–18:20 TW). mmwx is NOT touched (read-only; his mmwx account stays until
the user says so). No code change, no release, no OTA. Nobody contacted.
Run dir: `/root/flvx-workers/runs/arxiv-to-flvx-410/work` (scripts + logs, not committed).
Pattern: plan 362 (ken, SS on server 7), 409 (khalilgao, creds copy + relays), 320 (wings).

## Source (mmwx, read-only)
- User `arxiv`, package 26 「Boil Hinet 158 @arxiv」: 600 GiB two-way, reset day 23 (last reset 2026-11-23 00:00 TW),
  end 2027-01-23 00:00 TW, ip_limit 3, device_limit 100.
- In use: node 134 SS2022 `arxiv ss-10021` direct on 158 (boilhinet.imgamer.top:10021, 2022-blake3-aes-128-gcm,
  password = serverPSK:userPSK). Relays 135/137/138 were FLVX admin forwards 154/172/173 (deleted 12-10).
- Cycle usage since 11-23 00:00 TW (user_traffic − snapshot 2026-11-23 = daily sum): up 5 094 367 962 /
  down 21 655 088 803 B (≈ 26.75 GB) at 18:15 TW.

## Target (coordinator decisions)
- Existing FLVX user 49 `arxiv` (role 1, password kept): exp → 2027-01-23 00:00 TW (1800633600000), flow 600,
  reset 23, 100 conns, 3 IPs, num 10; used flow = mmwx cycle usage.
- Landing server 7 granted; tunnel grants 74 (Dmit Nathan) + 78 (利群沪台 v4), flow 600, exp = user exp.
- Landing node 「arxiv · 台灣 Hinet · SS」 ss2022 on server 7 (next free port), creds = mmwx node 134,
  node default action `direct` (dual stack), follow_user, no caps.
- Forwards as him: 「arxiv · 沪台 → Hinet」 t78 :18431, 「arxiv · Nathan → Hinet」 t74 random free port.
- 沪台 v4 mapping 18431 → 10.3.100.20:18431 tcp+udp re-added (→ 9/10).
- No subscription.

## Deviations found while executing
- Tunnel 74 (Dmit Nathan) is a 线路机 tunnel: `forward/create` refuses SS2022 landings for everyone
  (「线路机隧道只能使用 VLESS Reality Vision 或 AnyTLS 落地」, plan 108 design). Following plan 409 (khalilgao Nathan →
  VLESS) a second node **282 「arxiv · 台灣 Hinet · Reality」** (vless_reality_vision, :30008, new creds, default
  action direct) was created for the Nathan forward. Server 7 max_nodes_per_user = 3, so this fits.
- `leikwan-hutai-ct.imgamer.top` no longer exists (all mainland entry names deleted 12-04, plan 381 /
  cn-entry-no-domain) → his old 沪台 relay host cannot come back; the 沪台 forward works on paid-v4.bgp1 (v4) and
  the CT/CU IPv6 literals. Not recreated (policy).
- Dmit Nathan has 「用户专属域名」 on → panel reserved `ivsavv8.imgamer.top` → dmit-nathan.imgamer.top for him.

## Method
- Node create API picks the lowest free port + new creds; the update API refuses cred edits → one small DB
  transaction copied method/server_key/user_key from mmwx node 134 (+ port_moves=3), then `landing/node/rules/save
  {defaultAction: direct}` + `landing/node/update {status:active}` resynced. The 158 helper (mmwxc-helper
  flvx_runtime.go) removes/re-adds only the changed tag `flvxl-<id>` (rmi/adi on the isolated FLVX Core) — no
  Core restart, other inbounds untouched.

## Result
- User 49 `arxiv`: exp 1800547199999 (01-21 23:59:59) → **1800633600000 (2027-01-23 00:00 TW)**; flow 600, reset 23,
  num 10, 100 conns, 3 IPs unchanged; used flow 0 → in 5 094 367 962 / out 21 655 088 803 (mmwx cycle).
- landing_server_user (7, 49); user_tunnel **567** (t74) / **568** (t78): flow 600, num 10, exp 1800633600000, reset 23.
- Nodes **281** 「arxiv · 台灣 Hinet · SS」 :30007 (= mmwx 134 creds) and **282** 「arxiv · 台灣 Hinet · Reality」 :30008,
  both default action direct, follow_user, no caps. Server 7 revision 97 → 104, applied 104.
- Forwards **836** 「arxiv · 沪台 → Hinet」 (t78, node 48 :18431 → 281) and **837** 「arxiv · Nathan → Hinet」
  (t74, node 49 :38351 → 282), fifo.
- 沪台 LeiKwan mapping rule **1555** 18431 → 10.3.100.20:18431 tcp+udp (9/10 used).
- Links: `/root/flvx-workers/secrets/arxiv-flvx.pass` (600). No sub.

## Checklist
- [x] 1. Worktree `flvxx-410` + branch `ops/410-arxiv-to-flvx` (from main), run dir, plan doc
- [x] 2. Validated DB backup `work/gost.db.pre410-20261210T100713Z.zst` (sqlite online backup, integrity_check ok)
- [x] 3. Baseline: server 7 = 7 nodes (work/before.json), 158 PIDs core 518 / helper 519 / xray 524, nodes 48/49 online,
      30007 free on 158, 18431 free on 沪台; rollback.py (dry-run default)
- [x] 4. User 49 update (exp/limits) via user/update
- [x] 5. Grants: landing server 7 + tunnels 74/78 (567/568)
- [x] 6. Node 281 created as him, creds copied from mmwx 134, default action direct, resync; 158 applied rev 101
- [x] 7. Forwards 836 (沪台 t78 :18431); Nathan refused SS → node 282 Reality :30008 + fwd 837 (t74 :38351)
- [x] 8. 沪台 v4 mapping 18431 re-added (rule 1555, 9/10); TCP OK from aws-hk; fac-tg-watch active again
- [x] 9. Real traffic (local xray, 5 MB each), all exit 114.46.80.140: SS boilhinet :30007 (v6 exit 2001:b011:980a:3450::…
      = dual stack) 17 Mbps, SS [158 v6]:30007 17, Reality :30008 16, Nathan dmitnathan :38351 15, ivsavv8 :38351 15,
      沪台 paid-v4 :18431 15, 沪台 [240e CT v6]:18431 17
- [x] 10. Billing on arxiv (user 70.6 MB = node 281 40.5 + 282 30.1, two-way; fwd/grants moved) → user/reset type 1 +
      forward/batch-reset-traffic, reset logs 72–75 deleted, DB: user in/out = mmwx cycle, user_quota + user_server_quota 0
- [x] 11. After-check: server 7 other 7 nodes identical (ids/ports/status/cred+route hash), 158 PIDs 518/519/524
      unchanged (NRestarts 0), agents 48/49 online fork.207, backend log since 18:07 TW: 0 panic / 0 errors; his view
      (role token) = 2 nodes, 2 forwards, 2 tunnels, 0 subs, flow 26.75 GB / 600, exp 2027-01-23; mmwx 10021 counter
      still growing (12-10 1 775 629 702 → 1 778 940 314 B)
- [x] 12. Secrets file, temp cred files removed, commit plan, push, summary

## Rollback
`cd /root/flvx-workers/runs/arxiv-to-flvx-410/work && python3 rollback.py [--apply]` — deletes fwd 836/837, nodes
281/282 (hot remove), server 7 grant, grants 567/568; restores user 49 exp 1800547199999 + flow 0. Mapping 18431:
see the rollback.py docstring (rule 1555). Hard fallback: `gost.db.pre410-*.zst`.

## Pending (user)
- User tells arxiv the new links / makes his sub; after he switches the user says when to delete mmwx arxiv (package 26).
