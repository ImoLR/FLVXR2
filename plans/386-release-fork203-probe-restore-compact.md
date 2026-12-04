# 386 — Release fork.203: probe desktop restore (383) + phone compact A (385)

Task `release-fork203-probe-383-385` (Claude high). User 12-04 ~18:25 TW, after
gallery /probe-phone-385/: 「样式没有问题了…就可以直接发布了」.

- Phone = 385 variant A exactly as built (B was lab CSS only, not in code).
- Desktop = 383 as built (价格 column after 到期, 到期 drops 「年付 ·」 when the
  价格 column is shown, cards = three vertical pills). No font weight/size change.
- Base = fork.202 branch `maintenance/3.0.27-fork.202-cn-entry-no-domain` @ 5f45b95d.
- Branch `maintenance/3.0.27-fork.203-probe-restore-compact`, tag `3.0.27-fork.203`.
- Panel only, frontend only, no DB change, no agent OTA, no prod data writes.

## Tasks
- [x] branch from fork.202 head + merge 385 (brings 383) — no conflicts; diff vs fork.202 = src/probe/{card,probe-app,rows,tags}.tsx + plans 383/385
- [x] gates: go vet 0; go test ./... 29/30 first run (TestRuleAlertsEndToEnd known flake + TestLandingRateTrackerMemoryFootprint heap-delta underflow under load) → both pass 3× alone; go-backend identical to fork.202; tsc 0, eslint src/probe 0, npm build ok
- [x] push branch, tag 3.0.27-fork.203 (→ 981052f2), CI 47316710053 + Images 47316713744 green (~18 min), release Latest, not prerelease, 10 assets = fork.202 set, PINNED/REPO ok, gost sha256 ok
- [x] no other worker mid-swap (381 worker finished); baseline before: 34 nodes (33 online), 12 landing servers, 37 landing nodes, 65 forwards, 利群 tables, 10 subs × 13 clients, 5-forward diagnose 3/3 each + RTT
- [x] backup /opt/flvx-svc/rollback/pre-fork203-20261204T104943Z, swap 18:49:44–18:49:51 TW (work/deploy-203.sh), prune → kept pre-fork203 + pre-fork202 (pre-fork201 + fork.200 images removed)
- [x] after-checks: schema hash identical (no AutoMigrate diff); nodes / landing servers / landing nodes / forwards identical (only counters/timestamps; PQS TW revision +2 = startup re-push; 火山上海 dropped before the swap); 利群 grants/lines identical, hosts/rules counters only; 32 redeploys failed=0, 0 panic; 15 min logs clean (one landing-pause retry recovered by itself), `runtime:` rss 97 MB; subs 130/130 byte-identical via CF, last_pull restored on 10; 5 forwards diagnose 3/3 before = after, medians ±2 ms, RTT same or better
- [x] probe checks on prod (tzgo + /tz, work/prodshot.cjs): phone 390 DSF 1/3 light/dark = A (name 14px/600, rows 50 px, pills 12px/600, crown Dmit Nathan); desktop 1440 DSF 1/1.25 light/dark = table cols 服务器/状态/到期/价格/CPU/…/延迟 + crown row, cards OK; 默认 = 线路机; 0 page errors (only the pre-existing 404s /api/v1/config/get on tzgo and /api/v1/probe/host on the panel domain, same as fork.202); snapshot structure + key set identical; gallery http://104.145.236.29:8791/probe-fork203/
- [x] ledger (383 + 385 → 已发布 fork.203, header; fork.202 row backfilled) + memory (fork-release-and-deploy, probe-page, MEMORY.md); worktrees flvxx-383 / flvxx-203 removed after push

## Result
Released 2026-12-04 18:49 TW as 3.0.27-fork.203. Rollback: /opt/flvx-svc/rollback/pre-fork203-20261204T104943Z/rollback.sh (→ fork.202, image swap only). Next free fork 204, next free plan 388 (387 = vendor-price-expiry r2).
