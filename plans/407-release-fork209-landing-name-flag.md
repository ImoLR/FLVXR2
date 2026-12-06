# 407 — Release fork.209: plan 406 「我的节点」国旗 (panel only)

User 12-06 ~20:40 TW after the gallery (:8791/landing-flag-406/): 「可以，没问题，先上线看看效果」 → release 406 as built.
Task `release-406-flag` (Claude high). Panel-only: no agent change, no OTA. Schema: + column `landing_node.name_flag`
(default '' = off, every existing node stays off).

Branch `maintenance/3.0.27-fork.209-landing-flag` = `feature/3.0.27-406-landing-name-flag` @ 9a1207a3
(on fork.208 6cdad2ef) + this doc. 405 (IPv6 entry) not released yet → not merged here (405 rebases on whatever prod runs).

## Checklist
- [ ] Wait: fork.208 swapped in prod (worker release-fork208-402-r2 done), no other release/OTA worker in its release step
- [x] Gates on the final code: go vet, SQLite `go test ./...`, PG `-timeout 60m` handler / repo / contract, tsc, eslint, build
- [x] Subs-identical: fresh prod-DB copy, fork.208 binary vs fork.209 (flags off) — every sub × 6 formats + landing links + lists
- [ ] Push branch, annotated tag `3.0.27-fork.209`, CI Build Check + Build and Push Images green, release assets verified
- [ ] Prod backup (rollback dir + DB + image tags) + prune to 2 newest
- [ ] Light check baseline before the swap (5 busiest forwards diagnose + RTT)
- [ ] Swap fork.208 → fork.209, health, schema diff = only `name_flag`, logs clean
- [ ] Light check after + login / 我的节点 / 订阅 pages load
- [ ] ns-halifa (93) nodes 267 + 268 → 自动 via API; sub 42 Clash + base64 show 🇹🇼; links carry 🇹🇼; nobody else changed
- [ ] Prod screenshots (desktop + 390 px, DSF 1) create dialog + 我的节点 → /root/mmwx-preview/landing-flag-406/prod/ + index
- [ ] RELEASE-LEDGER row, memory update, delete DB copies, plan complete

## Results
- Gates (run dir `/root/flvx-workers/runs/release-406-flag/work`): `go vet ./...` 0; tsc 0; eslint 0 (changed files); `npm run build`
  ok; SQLite `go test ./...` all ok except `TestScanBlockNoticeNeverLost` (fork.208 / plan 402 test, 406 does not touch it): flaky
  on the base too — `-count=40` ×2: fork.208 tree 4/80 fail, this tree 7/80. Cause = test race: `WaitCalls` returns when the fake
  Telegram server records the 3rd request, the retry goroutine marks `notice_at` only after the response → the DB check right after
  can lose. Not in CI (ci-build runs only two PG contracts); left as is (suggest a polling wait in that test later).
  PG `-timeout 60m`: handler ok (879 s), repo ok (1302 s), contract: only `TestLeiKwanEndInContract/postgres` 「no sample」 —
  rerun `-count=3` on PG: fork.208 tree 0/3 fail, this tree 0/3 fail (sampling-timing flake, 406 does not touch 利群).
- Subs-identical (lab `unshare -n`, prod-DB copy 12-06 20:48 TW = fork.207 data): fork.208 binary (6cdad2ef) vs this branch, all
  flags off — 12 subs × 6 formats (72 × HTTP 200) + 41 nodes' links + node / server lists (new keys stripped): **117/117
  byte-identical**. Same copy with ns-halifa's 267 + 268 → 自动 (owner token, `/landing/node/flag`): only `links267/268` and
  sub 42 (clash, singbox, base64, surge, loon, qx) differ; sub 42 names 「🇹🇼 沪台iplc转发 · Leikwanhost 沪台IPLC」,
  「🇹🇼 Dmit 转发 · Dmit Nathan」, 「🇹🇼 Boil Hinet vless直连（直连）」. DB copy + renders deleted after.
