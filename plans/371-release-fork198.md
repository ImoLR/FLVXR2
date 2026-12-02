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
- [x] Tag 3.0.27-fork.198 → b64d87ca; Images 46928025659 green; Latest; 10 assets = fork.197 set; PINNED_VERSION/REPO ok; compose :3.0.27-fork.198; gost amd64/arm64 sha256 ok
- [x] Pre-swap baseline (states, subs 130, 6-forward light check, nft, probe, 利群 tables); no grace running (imolr prev entry 0)
- [x] Swap 00:57:00–00:57:10 TW (deploy-198.sh; first try stopped at a ghcr.io pull EOF before any change → pulls now retried); rollback /opt/flvx-svc/rollback/pre-fork198-20261202T165659Z; prune: pre-fork196 + fork.195 images removed
- [x] Post: states identical (Bestvm US revision +2 = startup re-push), 31 redeploys failed=0 (火山上海 ListServices timeout = before, no tunnels), 0 panic, probe identical after reconnect, nft identical, light check = before
- [x] imolr's name gxccuh7.imgamer.top reserved 00:58:05 → CNAME baidu-gz.imgamer.top 00:58:06 → both authoritative servers answer (TTL 60) 00:58:10 TW
- [x] Subs 130/130 byte-identical except sub 27 「利群汇聚」: 13 formats, only 106.13.17.23 → gxccuh7.imgamer.top (7 nodes); last_pull restored on 10
- [x] Gallery :8791/leikwan-entry-domain/ (8 PNGs, read-only prod) + ledger + memories + summary

## Release results (12-03 TW)
- Tag 3.0.27-fork.198 → b64d87ca. CI 46927196929, Images 46928025659.
- Swap 00:57:00–00:57:10 TW. Rollback: `/opt/flvx-svc/rollback/pre-fork198-20261202T165659Z/rollback.sh` (→ fork.197).
- imolr: gxccuh7.imgamer.top → CNAME baidu-gz.imgamer.top (百度云广州), TTL 60, ready 00:58:10 TW.
- Follow-up on the feature branch (not in fork.198): df3a2e70 H5 grant card field 「域名」 (cosmetic) → next fork.
