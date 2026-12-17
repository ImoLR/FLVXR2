# 426 — Release fork.216: plan 419 (TG 线路状态 redesign) + plan 425 (monthly flow reset skip fix)

Task `release-fork215-419-425` (Claude high, coordinator 7d74260b). Owner 12-17 ~23:00 TW: 419 screens approved
(round 4c one-card) → 「按你推荐的做…安排一下发布吧」; 425 fix approved (「那个要改就一起改了吧」).
fork.214 + fork.215 were taken by plan 422 + hotfix 424, so this ships as **3.0.27-fork.216**. Panel only, no agent OTA.

## Composition
- Base: tag `3.0.27-fork.215` (cfd471a4) + fork.215 branch docs 9b2cf185 (plan 424 complete).
- Merge `feature/3.0.27-419-tg-status-redesign` @ 4bb96ce9 (rounds r1–r6; tgbot + handler tglines/tgstatus + frontend TG pages).
- Merge `fix/3.0.27-425-flow-reset-skip` @ 8caf6cb3 (ResetUserMonthlyFlow: local day + real purchase today only).
- Branch `maintenance/3.0.27-fork.216-tg-lines-reset-fix`. Both merges clean (handler.go auto-merged).
- Scope: go-backend + vite-frontend + plans only; no go-gost / install scripts / compose / CI; no model/schema change.
- 422's `handshakeIn/handshakeOut` in `/user/package` kept as is; no UI added for it.

## Checklist
- [x] Release branch from fork.215, merge fork.215 docs, 419, 425 (no conflicts)
- [x] Scope check: only go-backend / vite-frontend / plans; no model changes
- [x] Gates on merged tree: go vet, SQLite go test, PG handler / repo / contract, tsc, eslint (touched files), build
- [x] Push branch, CI Build Check green
- [x] Prod-copy check (unshare -n, fork.215 vs fork.216 on copies of prod DB): subs identical, API views identical except 419 TG endpoints, schema diff none
- [x] 425 dry run on prod copy: who the next 00:00:05 run would / would not reset; nothing changes on swap
- [ ] Tag `3.0.27-fork.216`, Images + release green, assets = fork.215 set, PINNED/REPO ok
- [ ] Prod backup + rollback dir pre-fork216-* (→ fork.215), prune to one per kind
- [ ] Swap (compose image sed + .env FLUX_VERSION only)
- [ ] Panel check: 5 busiest forwards diagnose before = after, agents online, states identical, subs via CF byte-identical (last_pull restored), logs 15 min 0 panic, pages load
- [ ] Reality handshake counters (422) still arriving
- [ ] TG /tg/lines as owner via web route, prod screenshot 390 px → /root/mmwx-preview/tg-status-419/prod/ + gallery link
- [ ] 419 / 425 plan release items ticked; RELEASE-LEDGER row; memories updated
- [ ] Plan marked complete

## Results (round 2, 12-18 ~04:40 TW)
- Gates on merged tree: go vet 0; SQLite all packages ok except two flakes that pass alone:
  `TestLandingRateTrackerMemoryFootprint` (known) and `TestChainUserPolicyPausesWithoutDeleting` (pre-existing: fails
  on untouched fork.215 too — 21/200 with GOMAXPROCS=1; node 4's chain entry dropped by a second
  ApplyLandingDesired race in the test env; 419/425 touch no chain code); PG handler / repo / contract ok
  (458 s / 549 s / 713 s); tsc + vite build ok; eslint 0 problems on the 13 touched frontend files.
- CI Build Check on the branch: success (run 50137395400).
- Prod-copy (fresh copy 04:32 TW, unshare -n, fork.215 vs fork.216): subs 120/120 identical; API 152 same, 13 diffs
  all `bestPick.updatedAt` (timestamp); tg/lines code 0 for all 27 users; schema diff none; no panic.
- 425 dry run: old rule skipped 49 arxiv (11-23), 80 ns-pccly (12-17), 93 ns-halifa (12-06), 96 usb (12-12);
  next run 12-19 00:00:05 TW: nobody skipped (due: 3 aminuouz2246885). 425 has no backfill: the reset job runs
  only on the daily 00:00:05 timer, never at startup, so the swap resets nobody.
