# 438 — Release fork.221: plan 437 (auto entry IPs + 运营商 tags + Nobrand protocol ⚠) + post-release data fixes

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
- [ ] CI Build Check green on the branch
- [ ] Tag `3.0.27-fork.221`, Images + release green, Latest, same asset set, compose/scripts pin fork.221
- [ ] Pre-swap baseline: agents online, subs bytes, 5 busiest forwards diagnose, full node rows, tunnel / forward entry use of the IPs to change
- [ ] Prod backup + rollback dir pre-fork221-* (→ fork.220), prune to one per kind
- [ ] Swap (compose image sed + .env FLUX_VERSION only); migration adds the 2 columns
- [ ] Data 1: entry gate `nobrand` on 53 / 54 / 67 (POST node/entry-gate); 服务器设置 ⚠ only there
- [ ] Data 2: 附加 IP egress → 电信 entry: 53 87.86.22.15 → 114.28.144.71, 54 143.203.126.34 → 114.28.144.72, 67 87.86.87.125 → 114.28.144.69 (full rows before / after)
- [ ] Data 3: vmsilo 50 / 51 manual 附加 IPv4 egress 103.167.64.98 / 156.245.192.253 deleted (entry use checked first)
- [ ] Checks: agents online before = after; auto IPv6 nodes vs plan 437 prediction; no unexpected IPv4; tunnels / forwards untouched; subs identical; 运营商 tags on node cards / tunnel picker; logs 15 min 0 panic / 5xx
- [ ] Prod screenshots → gallery :8791/entry-ip-437/ 「生产 · fork.221」
- [ ] Memories updated (fork-release-and-deploy, open-items-1219, nobrand-iplc-nodes, vmsilo-hurijp-entry-ipv6-only); ledger
- [ ] Plan marked complete

## Results
- Gates (`runs/release-fork221-437/work/`): go vet 0; `go test` carrierip ok, repo AutoExtra/MergeManual/PlanAuto ok,
  handler EntryIP/EntryGate/LandingRelaySources ok, contract EntryIP ok (SQLite; full SQLite + PG suites ran green in the
  build run on the same code d76eccb6); tsc 0; `npm run build` ok. Code vs 36ff5129 identical (merge adds plan 436 docs only).
