# 420 — 「备用线路 · 沪台」 for umrrr + khalilgao (ops, 2026-12-17 TW)

Ops only: no code change, no release, no OTA, no Core restart.

## Why
BOIL HiNet maintenance 12/17 08:00–17:00 TW (158 + 马年 down). umrrr (92) and khalilgao (95) would move to their
「备用线路」 (plan 413: Dmit Nathan tunnel 74 → TCS) and blow their Dmit Nathan per-server cap. User decision: put each
user's OWN 沪台 (node 48) port onto a new forward 沪台 → TCS Seednet (SS2022), pause the old 沪台 forward. The LeiKwan
IPv4 port map (same port → 10.3.100.20) stays as it is, so the port number must stay the same.

## Approach
- All writes via the panel API (`runs/backup-line-hutai-1217/run_hutai.py`), as the owning user where the UI would.
- A paused forward still holds its `forward_port` row → the old forward is paused, then moved (admin edit, only
  `inPort`) to a free node-48 port; the panel re-sends it paused (`markServicesPaused` + PauseService).
- New forward on the old tunnel (umrrr t79, khalilgao t78) bound to a new per-user TCS SS2022 node (tunnels 78/79 block
  TLS, so Reality is refused there), port = the old port.
- Subscription: old 沪台 item removed, the new forward's IPv4 entry appended at the end (`48|paid-v4.bgp1.leikwanhost.com`).
  IPv6 item not added: all node-48 entries render the same entry name 「Leikwanhost 沪台IPLC」, so a v4 + v6 pair
  would only be told apart by ①/② (the users never had the v6 entry in their subs either).

## Checklist
- [x] Validated DB backup + row snapshot + BEFORE sub fetches (UA of the last client)
- [x] umrrr: TCS SS2022 node created (active, port listening, Core PID unchanged)
- [x] umrrr: fwd 799 paused + moved off 31312
- [x] umrrr: new fwd 「备用线路 · 沪台」 t79 :31312 → TCS SS node
- [x] umrrr: sub 41 item swapped
- [x] khalilgao: TCS SS2022 node created
- [x] khalilgao: fwd 834 paused + moved off 12821
- [x] khalilgao: new fwd 「备用线路 · 沪台」 t78 :12821 → TCS SS node
- [x] khalilgao: sub 44 item swapped
- [x] E2E from dev box (paid-v4 entry) → exit = TCS IP, 1–5 MB download, both users
- [x] Sub diff BEFORE/AFTER: only the 沪台 entry changed
- [x] Untouched check (798/835/842/844, landing nodes, other users), backend log clean
- [x] ROLLBACK.md + rollback.py (dry-run default) written
- [x] summary.md

## Result (2026-12-17 00:36–00:42 TW)
| user | new TCS SS node | old fwd (paused, port moved) | new fwd 「备用线路 · 沪台」 | sub |
|---|---|---|---|---|
| umrrr 92 | 297 :30012 | 799 31312 → 33375 | 852 t79 :31312 | 41: 799 out, 852 (paid-v4) in |
| khalilgao 95 | 298 :30013 | 834 12821 → 56988 | 853 t78 :12821 | 44: 834 out, 853 (paid-v4) in |

- E2E (dev box mihomo, SS2022): paid-v4 :31312 / :12821 and leikwan-hutai-cu (IPv6) → exit 123.204.13.46 = TCS, 3 MB OK each.
- Sub diff (Clash Verge / Shadowrocket UA): only the old 沪台 node gone, new node added at the end
  (41: 「🇹🇼 备用线路 · 沪台 · Leikwanhost 沪台IPLC」, 44: 「🇹🇼 备用线路 · 沪台」); all other nodes byte-identical.
- 798/835/842/844, landing nodes 263/264/279/280/287/289, grants, other users: unchanged. TCS Core PID unchanged.
- Run dir, rollback (`rollback.py`, dry-run default), DB backup: `/root/flvx-workers/runs/backup-line-hutai-1217/`.

## Follow-up (coordinator, 2026-12-17 00:48–01:06 TW)
- [x] User option A: IPv4 BGP + IPv6 电信 as two named entries. fwd 852/853 renamed 「备用线路 · 沪台 IPv4 BGP」; new fwd 854 (umrrr t79 :44844) / 855 (khalilgao t78 :29246) 「备用线路 · 沪台 IPv6 电信」 → TCS 297/298, sub entry `48|leikwan-hutai-ct.imgamer.top` after the IPv4 item (subs 41/44). Shadowrocket gets the current IPv6 literal (plan 302 rule; user: leave as is).
- [x] e2e all 4 entries exit 123.204.13.46 (TCS), 3 MB OK. rollback.py also deletes 854/855.
- [x] TG notice sent from the user's account (newbox104 session): umrrr 「yan xiao」 msg 28428, khalilgao 「Khaili Gao」 msg 28430 (01:05–01:06 TW); fac-tg-watch active again.
