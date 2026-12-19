# 438 — Release fork.221 (COMPLETE 12-19 22:47 TW): plan 437 (auto entry IPs + 运营商 tags + Nobrand protocol ⚠) + post-release data fixes

Task `release-fork221-437` (Claude high, coordinator c7b19c62; owner 12-19: shots OK 「感觉没什么问题」, 「可以，没问题」 to
release + delete the vmsilo wrong extra IPs; owner DECLINED an extra 「出口 IP」 warning in the node form — not added).
Panel only, **no agent OTA, no App release**. DB auto-migrate: 2 additive `node` columns (`extra_ips_auto`, `entry_gate`,
default empty); rollback to fork.220 ignores them.

## Composition
- Branch `maintenance/3.0.27-fork.221-entry-ip-auto` = `feature/3.0.27-437-entry-ip-auto-protocol-note` @ 36ff5129
  (on tag `3.0.27-fork.220`) + merge of `maintenance/3.0.27-fork.220-tg-status-tiles` docs (40e99267, plan 436 complete)
  + this doc. Tag `3.0.27-fork.221` on its head.

## Checklist
- [x] fork.220 still prod, no newer tag; diff vs fork.220 = plan 437 code + plans only
- [x] Gates: go vet, targeted Go tests (entry IP / carrier / contract), tsc 0, `npm run build` ok
- [x] CI Build Check green on the branch
- [x] Tag `3.0.27-fork.221`, Images + release green, Latest, same asset set, compose/scripts pin fork.221
- [x] Pre-swap baseline: agents online, subs bytes, 5 busiest forwards diagnose, full node rows, tunnel / forward entry use of the IPs to change
- [x] Prod backup + rollback dir pre-fork221-* (→ fork.220), prune to one per kind
- [x] Swap (compose image sed + .env FLUX_VERSION only); migration adds the 2 columns
- [x] Data 1: entry gate `nobrand` on 53 / 54 / 67 (POST node/entry-gate); 服务器设置 ⚠ only there
- [x] Data 2: 附加 IP egress → 电信 entry: 53 87.86.22.15 → 114.28.144.71, 54 143.203.126.34 → 114.28.144.72, 67 87.86.87.125 → 114.28.144.69 (full rows before / after)
- [x] Data 3: vmsilo 50 / 51 manual 附加 IPv4 egress 103.167.64.98 / 156.245.192.253 deleted (entry use checked first)
- [x] Checks: agents online before = after; auto IPv6 nodes vs plan 437 prediction; no unexpected IPv4; tunnels / forwards untouched; subs identical; 运营商 tags on node cards / tunnel picker; logs 15 min 0 panic / 5xx
- [x] Prod screenshots → gallery :8791/entry-ip-437/ 「生产 · fork.221」
- [x] Memories updated (fork-release-and-deploy, open-items-1219, nobrand-iplc-nodes, vmsilo-hurijp-entry-ipv6-only); ledger
- [x] Plan marked complete

## Results
- Gates (`runs/release-fork221-437/work/`): go vet 0; `go test` carrierip ok, repo AutoExtra/MergeManual/PlanAuto ok,
  handler EntryIP/EntryGate/LandingRelaySources ok, contract EntryIP ok (SQLite; full SQLite + PG suites ran green in the
  build run on the same code d76eccb6); tsc 0; `npm run build` ok. Code vs 36ff5129 identical (merge adds plan 436 docs only).
- CI Build Check 50497818510 green (c695af2f; backend, PG contract, agent, frontend). Tag `3.0.27-fork.221` → c695af2f; Build and
  Push Images 50498027731 green; release Latest, not prerelease, same 10 assets as fork.220, compose pins
  `flvxr2-svc-*:3.0.27-fork.221`, scripts `PINNED_VERSION="3.0.27-fork.221"` + `REPO="ImoLR/FLVXR2"`, gost-amd64 sha256 OK.
- Pre-swap: the 5 IPs to change are referenced nowhere but `node.extra_ips` / `reported_ip_*` (full-DB text scan
  `work/ipuse.py`): no tunnel `in_ip`, forward_port `in_ip`, chain_tunnel `connect_ip`, landing table used them (vmsilo 51
  tunnels all enter on the CT IPv6). They stay relay sources through `reported_ip_v4` (EgressHistoryIPs).
- Swap 12-19 22:31:30–22:31:38 TW (`work/deploy-221.sh`); rollback
  `/opt/flvx-svc/rollback/pre-fork221-20261219T143130Z/rollback.sh` (→ fork.220; DB backup quick_check ok); pre-fork220 pruned.
- Auto 附加 IP right after the agents reconnected: exactly the 12 predicted nodes, one IPv6 each (12 Bestvm TW, 17 Bestvm US,
  18 Bestvm JP B, 25 Bestvm HK STD, 34 Dmit T1, 42 Bestvm HK 年付, 45 Fachost seednet 黑五, 47 AWS HK, 49 Dmit Nathan,
  56 Dmit Echo, 63 Boil HKT 99u, 64 PQS TW); no IPv4 anywhere. 53 / 67 got their NIC IPv6 for ~10 s until the gate was set
  (as the plan expected); setting the gate removed them at once.
- Data 1 (22:31:42 TW): `POST node/entry-gate {gate:"nobrand"}` 53 / 54 / 67 → node/list `entryGate=nobrand` (admin).
  No landing server sits on 53 / 54 / 67, so the 服务器设置 ⚠ has nowhere to show on prod today (appears when a landing is
  enabled there; lab shots); normal 服务器设置 (AWS HK) shows ⓘ per protocol, no ⚠.
- Data 2 + 3 (22:32:20 TW): `node/update` built from each node's DB row **without** `ddns` / `vendors` / `region` / `noDomain`
  keys (absent = keep; `work/extraip.py`) — tunnelsUpdated 0 / rulesUpdated 0 / entryAddressesUpdated 0 each. Side effect:
  `expiry_reminder_dismissed` 1 → 0 on 50 / 51 / 54 (UpdateNode always resets it) → restored via node/dismiss-expiry-reminder.
  Final full-row diff (node + node_ddns_record) vs before = `extra_ips` only: 53 → ["114.28.144.71"], 54 → ["114.28.144.72"],
  67 → ["114.28.144.69"], 50 / 51 → NULL. node/list ipCarriers: 53/54/67 移动 main + 电信 附加; 50/51 电信 IPv6.
- Checks: agents 33/36 before = after (+15 min same; offline 火山广州 / 火山上海 / Boil Hinet 马年 already before);
  tunnel / forward / forward_port / chain_tunnel / user_tunnel / leikwan_rule / user_subscription content hashes unchanged;
  subs 195/195 byte-identical via Cloudflare (last_pull restored); 5 busiest forwards same (90/717/156 3/3 ~26.5/27.8/33.2 ms,
  835/798 0/3 before and after = 马年 offline); logs 15 min (22:31–22:46 TW) 192 lines, 0 panic, 0 HTTP 5xx, 33 reconnect
  redeploys all failed=0, rss 98 MB / 109 goroutines. Landing servers 5 / 19 revision +2 after the swap (reconnect re-sync;
  no landing config field changed).
- Prod shots (read-only, mutating API calls blocked in the browser) → gallery :8791/entry-ip-437/#prod221 「生产 · fork.221」 (13).
- Ledger 437 → 已发布 (backup RELEASE-LEDGER.md.bak-438). Memories: fork-release-and-deploy, open-items-1219,
  nobrand-iplc-nodes, vmsilo-hurijp-entry-ipv6-only.
