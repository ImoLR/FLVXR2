# 371 — release fork.198 = fork.197 + plan 370 (利群固定入口域名), panel only

Task `leikwan-entry-domain-370` (coordinator 0761848e), Claude xhigh. User 12-02 ~00:10 TW:
「把它做成我们的一个固定的域名，作为利群汇聚的固定入口域名…把那个逻辑补全一下，然后实现它」 → build AND release.

Base: `maintenance/3.0.27-fork.197-grace-scroll-onedir` @ afa7cef3 (prod fork.197).
Feature: `feature/3.0.27-370-leikwan-entry-domain` (worktree `/root/projects/flvxx/flvxx-370`).
Release branch: `maintenance/3.0.27-fork.198-leikwan-entry-domain`.

DB: new table `leikwan_entry_domain`, new column `leikwan_grant.entry_dns_wait` (AutoMigrate, SQLite + PG,
default 0 — fork.197 ignores both, so a rollback needs no DB step). No agent OTA, App unchanged.

## Checklist
- [x] Gates: go vet ok, go test ./... SQLite 30/30 ok, new contract test ok, tsc 0, eslint 0 on changed files (84 errors elsewhere = untouched files, same rules as before), npm build ok
- [x] Real-CF check: flvxtest370-eb8744775b.imgamer.top created TTL 60 → auth 2.5 s; re-point → auth 5 s; CNAME→A via PUT → auth 4.6 s; deleted (API 404, zone 80 → 80)
- [x] Push branch, CI green 46927196929 (backend, agent, frontend, PG contract)
- [ ] Tag 3.0.27-fork.198; Images green; Latest; 10 assets = fork.197 set; PINNED/REPO; gost sha256
- [ ] Pre-swap baseline (states, subs, light check, nft, probe, 利群 tables); no grace running
- [ ] Swap (deploy-198.sh), rollback dir pre-fork198-*, prune to 2 newest
- [ ] Post: states identical, redeploy lines (failed=[1-9] / ListServices failed), 0 panic, probe identical
- [ ] imolr's name reserved → CNAME baidu-gz.imgamer.top, authoritative answer verified
- [ ] Subs byte-identical except sub 27 「利群汇聚」 (IP → name); last_pull restored
- [ ] Gallery (before/after) + ledger + memories + summary
