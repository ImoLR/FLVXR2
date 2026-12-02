# 367 — release fork.196 (plan 366 admin entry lock), panel only

Task `admin-entry-lock-366` (Claude high). fork.196 = fork.195 branch (77c22269) + plan 366, branch
`maintenance/3.0.27-fork.196-admin-entry-lock`. Backend + frontend, no DB / model change, no OTA, App unchanged.
Note: plans 364 + 365 (session ea93e978, build only) must merge fork.196 before their release → fork.197.

## Checklist
- [x] 1. Branch maintenance/3.0.27-fork.196-admin-entry-lock pushed; tag 3.0.27-fork.196
- [x] 2. CI Build Check + Build and Push Images green; release Latest, assets = fork.195 set, PINNED/REPO, gost sha256
- [x] 3. Pre-swap baseline (state, 利群 tables, subs via CF, probe, entry-host nft); no other worker deploying
- [x] 4. Backup + rollback dir pre-fork196-*, swap, prune to 2 newest backups
- [x] 5. After: states identical, redeploys failed=0, logs 0 panic, subs byte-identical (last_pull restored), probe
- [x] 6. 利群: entry-host nft after the light pass (5/8/9 only on 阿里广州; 1/2/4/6 everywhere); admin UI read-only
- [x] 7. Gallery /root/mmwx-preview/admin-entry-lock/; ledger rows 366/367; memory updated

## Results (12-02 TW)
- Tag 3.0.27-fork.196 → 20534b70 (branch maintenance/3.0.27-fork.196-admin-entry-lock). CI Build Check 46887416116 +
  Build and Push Images 46887419000 green; release Latest, not prerelease, 10 assets = fork.195 set, PINNED_VERSION
  3.0.27-fork.196 + REPO ImoLR/FLVXR2 in both scripts, compose images :3.0.27-fork.196, gost amd64/arm64 sha256 ok.
- Coordination: only this worker's unit running, no SWAP-IN-PROGRESS markers (364/365 = build only).
- Swap 21:16:42–21:16:49 TW (work/deploy-196.sh = deploy-195 pattern, pulls OLD images). Rollback
  /opt/flvx-svc/rollback/pre-fork196-20261202T131641Z/rollback.sh (→ fork.195) + pre-fork195-* (→ fork.194);
  prune-backups.sh removed pre-fork194-* + fork.193 images.
- Checks: nodes / servers / landing nodes / forwards identical by column (Fachost seednet 黑五 revision 74→76 = startup
  re-push); 31 redeploys failed=0; logs 0 panic; probe identical (after the external probe agents reconnected); subs
  130/130 byte-identical via CF, last_pull restored on 10; light check 6 forwards (90, 625, 627, 616, 659, 78) = before;
  利群 tables: only leikwan_host / leikwan_host_state changed (sync).
- 利群 entry hosts right after the swap (and again 21:23 TW): 百度云广州 drops 10016 (广台 Seednet), 30000 (福台 Seednet),
  30001 (京德); 阿里广州 (主入口) no drop rule. 火山广州 / 火山上海 offline (last report ~10 days old) — they get the same
  set when they come back. Rules 1/2/4/6 (所有入口可用) open everywhere.
- API: no `ownerAdmin` in rule / grant views. Admin UI (read-only, fork.196 dist on prod data): desktop 7/7 rows —
  广港 / 沪日 / 广台 Hinet / 福台 Hinet 「所有入口可用」, 广台 Seednet / 福台 Seednet / 京德 「仅主入口」 (fork.195: no pill on any
  admin row); phone rows (expanded) same. Gallery /root/mmwx-preview/admin-entry-lock/.
