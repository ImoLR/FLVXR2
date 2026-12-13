# 413 — 「备用线路」 for Hinet users: Dmit Nathan HKIX → TCS Seednet (ops, no code / release)

User 2026-12-11 TW: BOIL HiNet host lost power (158 = landing server 7, 马年 = server 14 down until afternoon).
Every FLVX user on 158 / 马年 gets a backup line: own landing node on **TCS Seednet (landing server 12)**,
forward through **tunnel 74 「Dmit Nathan -> TW」**, added to their subscription. TG: read-only peer match only
(user amendment 17:50 TW — nothing sent; the coordinator sends after the user looks).

Run dir: `/root/flvx-workers/runs/tcs-grant-1211` (actions.log, rows-before-backup-line.json, ROLLBACK.md,
rollback_backupline.py, created-backupline.json, gost.db.pre-backupline-*.zst, tg-match.md);
summary `/root/flvx-workers/runs/backup-line-tcs-1211b/summary.md`.

## Decisions
- All writes via the admin / user API (node + forward + sub created as the owning user, like the UI).
- Protocol = same as the user's existing Nathan forward (VLESS Reality Vision).
- **ken (Surge)**: 线路机 tunnel 74 only accepts VLESS Reality / AnyTLS (plan 108/250, user decision 11-12:
  SS2022 forbidden on 线路机) and Surge has no VLESS → **AnyTLS** (the plan-250 Surge path). `anytls` added to
  server 12 protocols (native Core hot-adds inbounds — TCS Core PID 4187132 unchanged).
- ken grant tunnel 74 = flow/num/speed like wings' grant (600 GB / 10), exp/reset = ken's own account.
- Name: node 「备用线路 · TCS Seednet」, forward 「备用线路」; name_flag = same as the user's Nathan landing node
  (auto for ns-halifa / khalilgao, off for the rest).
- Sub: append one `forward_link`, entry = the user's 专属域名 on Nathan offered by the panel (= the Nathan forward's
  entry, except usb2 whose old item uses the shared `dmitnathan` host — the panel gave the new forward his new
  专属域名 `bwiusn4`; ken got `zfsw3gg`). Existing items/order kept.
- arxiv: no sub (link handed to the coordinator); ns-panfeng: nothing created (fwd 833 is his backup line).

## Result
| user | TCS node (proto, port) | forward (Nathan port, entry) | sub |
|---|---|---|---|
| arxiv 49 | 283 Reality :30004 | 838 :45285 ivsavv8 | — |
| usb2 60 | 284 Reality :30005 | 839 :19984 bwiusn4 | 4 (4→5) |
| wings 90 | 285 Reality :30006 | 840 :54952 ih97u5i | 39 (4→5) |
| ken 91 | 286 AnyTLS :30007 | 841 :51003 zfsw3gg | 40 (3→4) |
| umrrr 92 | 287 Reality :30008 | 842 :46242 fhdbdzk | 41 (3→4) |
| ns-halifa 93 | 288 Reality :30009 | 843 :62916 p65rkpb | 42 (3→4) |
| khalilgao 95 | 289 Reality :30010 | 844 :16212 bw5uuf5 | 44 (4→5) |

E2E (local mihomo, 1 MB each): all 7 exit 123.204.11.130 (TCS), HTTP 200.

## Checklist
- [x] Snapshot rows + DB copy + pre-change sub fetches (sub 4/39/40/41/42/44)
- [x] ROLLBACK.md + rollback_backupline.py (dry run checked)
- [x] Server 12: enable AnyTLS (ken) — Core PID unchanged
- [x] ken: tunnel 74 grant (user_tunnel 569)
- [x] Landing nodes on server 12 (283–289)
- [x] Forwards via tunnel 74 (838–844)
- [x] Subscriptions updated (4, 39, 40, 41, 42, 44)
- [x] Verify: node sync/listen on TCS, forward status, e2e via Nathan → TCS, sub diffs, old rows/ports unchanged
- [x] TG: read-only peer match → tg-match.md (nothing sent, fac-tg-watch active)
- [x] summary.md
