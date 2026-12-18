# 433 — Release fork.219: plan 431 手机本地 IXP 备线经主入口中转

Task `release-fork219-431` (Claude high, coordinator 240ece24; owner OK 12-18 evening 「可以，你安排发布吧」).
Panel only, **no agent OTA, no App release**, no install-script / compose / CI change.
DB auto-migrate (additive): `node.cloud_source_only` (default off) + table `leikwan_phone_relay`.
Plan number note: 431 = this feature; 432 reserved for the nobrand-iplc plan (other coordinator); 433 = this release doc.

## Composition
- `feature/3.0.27-431-leikwan-phone-backup-via-entry` = tag `3.0.27-fork.218` (2f2aae53) + 53fed3a7 (plan 431 code) + 4109ea6f (plan 431 docs) + this doc. Tag `3.0.27-fork.219` on its head.

## Checklist
- [x] fork.218 still prod, no newer tag; branch is fork.218 + 431 only
- [ ] Gates on the tag tree: go vet 0, SQLite internal + contract, PG handler / repo / contract, tsc + build
- [ ] CI Build Check green on the branch
- [ ] Tag `3.0.27-fork.219`, Images + release green, Latest, same asset set, compose pins fork.219
- [ ] Wait for parallel worker `flvx-w-nobrand-iplc-431` (no panel writes during swap)
- [ ] Pre-swap baseline: 5 busiest forwards diagnose, agents online, subs, 58/60 relay nft sha + LOGSWITCH_LINES + LeiKwan client PIDs
- [ ] Prod backup + rollback dir pre-fork219-* (→ fork.218), prune to one per kind
- [ ] Swap (compose image sed + .env FLUX_VERSION only); migrate ok
- [ ] Turn ON 「只收云厂商来源」 on nodes 2 / 22 / 23 (nothing else)
- [ ] Checks: phone plan 6 备线 = 106.13.17.23:192xx; 58/60 「手机中转」 差异 0; nft sha same, service active; LOGSWITCH_LINES + PIDs same; real SS2022 via one relay port → 204; diagnose before = after; agents online; subs identical; logs 15 min 0 panic; 火山 untouched
- [ ] Memories updated
- [ ] Plan marked complete

## Results
