# 430 — Release fork.218: plan 429 转发页「全部重新开启」转发最优

Task `rule-best-reenable-all-429` (Claude high, coordinator 5e3d53ab). Panel only, no agent OTA, no schema change, no install-script / compose / CI change.

## Composition
- `feature/3.0.27-429-rule-best-reenable-all` = tag `3.0.27-fork.217` (d09c7c3c) + aa37fb4c (plan 429) + plan docs 429/430. Tag `3.0.27-fork.218` on its head.

## Checklist
- [x] Gates (see plan 429): tsc, eslint, build, vet, SQLite
- [x] PG handler / repo / contract
- [x] Prod-copy check fork.217 vs fork.218 (subs, API, schema)
- [x] CI Build Check green on the branch
- [ ] Tag `3.0.27-fork.218`, Images + release green, Latest, assets
- [ ] Prod backup + rollback dir pre-fork218-* (→ fork.217), prune to one per kind
- [ ] Swap (compose image sed + .env FLUX_VERSION only)
- [ ] Panel check: 5 busiest forwards diagnose before = after, agents online, subs byte-identical, logs 15 min 0 panic, 主页/转发/TG 线路状态 load, 规则最优 counters same
- [ ] Prod 转发 page shot (button NOT pressed) → gallery `prod/`
- [ ] RELEASE-LEDGER row; memories updated
- [ ] Plan marked complete

## Results
- Gates (tree = aa37fb4c): go vet 0; SQLite `go test ./...` all ok (known flakes did not fire); PG handler 495 s / repo 548 s / contract 774 s ok. CI Build Check 50284579227 green.
