# 367 — release fork.196 (plan 366 admin entry lock), panel only

Task `admin-entry-lock-366` (Claude high). fork.196 = fork.195 branch (77c22269) + plan 366, branch
`maintenance/3.0.27-fork.196-admin-entry-lock`. Backend + frontend, no DB / model change, no OTA, App unchanged.
Note: plans 364 + 365 (session ea93e978, build only) must merge fork.196 before their release → fork.197.

## Checklist
- [x] 1. Branch maintenance/3.0.27-fork.196-admin-entry-lock pushed; tag 3.0.27-fork.196
- [ ] 2. CI Build Check + Build and Push Images green; release Latest, assets = fork.195 set, PINNED/REPO, gost sha256
- [ ] 3. Pre-swap baseline (state, 利群 tables, subs via CF, probe, entry-host nft); no other worker deploying
- [ ] 4. Backup + rollback dir pre-fork196-*, swap, prune to 2 newest backups
- [ ] 5. After: states identical, redeploys failed=0, logs 0 panic, subs byte-identical (last_pull restored), probe
- [ ] 6. 利群: entry-host nft after the light pass (5/8/9 only on 阿里广州; 1/2/4/6 everywhere); admin UI read-only
- [ ] 7. Gallery /root/mmwx-preview/admin-entry-lock/; ledger rows 366/367; memory updated
