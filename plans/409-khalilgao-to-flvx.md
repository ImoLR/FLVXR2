# 409 — mmwx user khalilgao → FLVX normal user (ops, no release)

Task `khalilgao-to-flvx-409` (2026-12-09 20:01–20:15 TW). mmwx is NOT touched (his mmwx account stays until the user
says so). No code change, no release, no OTA. Nobody contacted.
Run dir: `/root/flvx-workers/runs/khalilgao-to-flvx-409/work` (scripts + logs, not committed).
Pattern: plan 291 (马年 import), 296 (khalilgao relays), 362 (ken → FLVX).

## Target
- User `khalilgao` role 1: flow 1200 GB, reset day 9, expiry 2027-03-09 00:00 TW, num 10, 150 conns, 5 client IPs.
- Landing server 14 (马年) granted; tunnel grants 74 Dmit Nathan, 78 利群沪台 v4, 79 利群沪台 v6 (flow 1200, exp = user exp).
- His landing nodes on server 14 with the old creds of 213/216: SS2022 :10016, VLESS Reality (no flow) :10017.
- His forwards: 沪台 → 10016 (tunnel 78, port 12821), Nathan → 10017 (tunnel 74, port 24775).
- His sub 「khalilgao · 马年」 with the old token, 4 items like old sub 33. **Superseded by the user update below: no sub.**

## User update 12-09 (arrived mid-task, overrides)
- No subscription (the user makes it himself and sends it) → sub 43 deleted; his account has 0 subs.
- Exactly two relays (沪台 t78 :12821, Nathan t74 :24775); tunnel grants only 74 + 78 → grant 566 (t79) removed.
- Audit admin (user 1) for khalilgao leftovers → none (12-07 cleanup complete).

## Method (from the fork.210 code)
- Landing node create API (`landing/node/create`, as him) picks the lowest free port (10016 / 10017 were the lowest
  free) and new creds. The update API refuses port/protocol/cred edits → one small DB transaction per node copies the
  old 213/216 credential columns (method, server_key, user_key, uuid, flow, private/public key, short_id, dest,
  server_names, password, username, protocol_opts) + port_moves=3, then a normal `landing/node/update {status:active}`
  runs `syncLandingServer`. The agent diff (go-gost/x/landing/control.go) removes and re-adds only the changed tag
  `flvxl-<id>`; other inbounds untouched, no Core restart.
- Forward create as him with `inPort` + `landingNodeId` (accepted for any role).
- Sub create as him, then DB update of the token (no API sets a token), last_pull_* cleared.

## Result
- User **95** `khalilgao` (login + password + sub URL: `/root/flvx-workers/secrets/khalilgao-flvx.pass`, 600).
- landing_server_user (14, 95); user_tunnel 564 (74) / 565 (78) (566 for 79 created, then removed per user update): flow 1200, num 10, exp 1804521600000, reset 9.
- Landing nodes **279** 「khalilgao · SS2022 10016」 (flvxl-279) and **280** 「khalilgao · VLESS 10017」 (flvxl-280,
  Reality guard 127.0.0.1:39999 = same as old 216); expiry_mode follow_user, route default global, no caps.
- Forwards **834** 「khalilgao · 沪台 → 10016」 (tunnel 78, node 48 :12821) and **835** 「khalilgao · Nathan → 10017」
  (tunnel 74, node 49 :24775), fifo, landing_node_id 279 / 280.
- Sub 43 「khalilgao · 马年」 (old token) was created + tested, then **deleted** per the user update (old token now dead).
- Difference vs old: plan 303/305 「用户专属域名」 is on for node 62 (马年) and node 49 (Nathan), so the panel reserved
  his own CNAMEs: `xrtdfzs.imgamer.top` → boilhinet2, `fj8rwen.imgamer.top` → boilhinet2-v6, `bw5uuf5.imgamer.top` →
  dmit-nathan. The sub hands out those names (design: a user never gets the main domain); the 沪台 vendor host
  paid-v4.bgp1.leikwanhost.com is unchanged. Ports + credentials are identical; his old links with
  boilhinet2.imgamer.top / dmitnathan.imgamer.top keep working (same IPs, tested).

## Checklist
- [x] 1. Worktree + branch ops/409-khalilgao-to-flvx, run dir, plan doc
- [x] 2. Validated DB backup `work/gost.db.pre409-20261209T120136Z` (sqlite online backup, integrity_check ok) +
      `work/rollback.py` (dry-run default, `--apply` deletes sub 43, forwards 834/835, nodes 279/280, server grant,
      tunnel grants 564–566, user 95 via the API)
- [x] 3. Baseline: server 14 = 12 nodes (id/port/status/cred hash in work/before.json), node 62 online, Core PID 80245
      (since 11-29), entries: node 48 extra_ips + tunnel 78 in_ip still carry paid-v4.bgp1.leikwanhost.com, node 49 =
      dmitnathan.imgamer.top
- [x] 4. Create user (user/create) + password in secrets/khalilgao-flvx.pass
- [x] 5. Grants: landing server 14 + tunnels 74/78/79
- [x] 6. Landing nodes 279/280 created as him, creds copied from 213/216, resync; 马年 applied.json flvxl-279 =
      old method + both keys, flvxl-280 = old uuid / private key / sid '' / server names, flow ''; 10016 + 10017 listening
- [x] 7. Forwards 834 (12821, tunnel 78) / 835 (24775, tunnel 74)
- [x] 8. Subscription 43 with old token, 4 items (Nathan entry normalised to his 专属域名 bw5uuf5)
- [x] 9. Sub render (Shadowrocket + mihomo UA, 127.0.0.1:63665/s/… and https://flvxx.imgamer.top/s/…): 4 nodes each,
      ports 10016/10017/12821/24775, method/keys/uuid/pbk/sid/sni/flow all equal to old 213/216
- [x] 10. Real traffic (local xray, 5 MB each): boilhinet2 :10016 SS, :10017 VLESS, xrtdfzs :10016/:10017,
      dmitnathan + bw5uuf5 :24775, paid-v4.bgp1 :12821 — all 7 OK, exit 114.26.132.96 (马年 HiNet)
- [x] 11. Billing landed on him (user 70.4 MB = node 279 30.3 MB + node 280 40.1 MB; fwd 834/835 + grants 564/565
      moved); reset via user/reset type 1 + forward/batch-reset-traffic + DB daily_used_bytes 0; sub last_pull reset
- [x] 12. After-check: server 14 other 12 nodes identical (ids/ports/status/cred hash), revision 156 → 162, Core PID
      80245 NRestarts 0, node 62 online; backend log since 19:50 TW: no panic, nothing for node 62 / tunnels 74/78/79
      (only the pre-existing dprk.uk redeploy-retry of forward 102, 45× earlier today); his login OK (wrong pwd refused),
      his lists = 2 nodes, 2 forwards, 1 sub, 3 tunnels (before the update; now 0 subs, 2 tunnels)
- [x] 13. User update applied: sub 43 deleted (as him), grant 566 (t79) removed (no forwards on 79); rows backed up in
      work/deleted-update-rows.json; test-made forward reset logs 68–71 deleted; admin audit (names / ports 10016/10017/
      12821/24775 / remote :10016/:10017 / sub items 213/216/174/679): nothing of khalilgao's left on user 1 (only
      history rows 15/20/52/57 in forward_traffic_reset_log for the deleted fwd 174/679, kept). Re-check: server 14
      others identical, Core PID 80245, his user flow 0
- [x] 14. Commit plan, push branch, summary (runs/khalilgao-to-flvx-409/summary.md)

## Pending (user)
- User tells khalilgao the login / sub; after he switches the user says when to delete the mmwx account (package 11).
