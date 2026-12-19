# 436 — Release fork.220 (COMPLETE 12-19 17:54 TW): plan 435 TG 我的状态 tiles (r1–r3) + node region data change

Task `release-fork220-435` (Claude high, coordinator c7b19c62; owner OK 12-19 「435 那个 TG 没什么问题，你直接发布就可以了」).
Panel only, **frontend only** (TG Mini App pages), **no agent OTA, no App release, no schema change**, no install-script / compose / CI change.
Plan 434 (protocol notes + dual entry) does **not** ship — owner wants it redesigned.

## Composition
- Branch `maintenance/3.0.27-fork.220-tg-status-tiles` = `feature/3.0.27-435-tg-status-tiles` @ 67379002 (on tag `3.0.27-fork.219`)
  + merge of `feature/3.0.27-431-leikwan-phone-backup-via-entry` docs (f55197b8, plan 433 complete) + this doc. Tag `3.0.27-fork.220` on its head.

## Checklist
- [x] fork.219 still prod, no newer tag; diff vs fork.219 = vite-frontend/src/{components/tg,pages/tg-*,styles/globals.css} + plans only
- [x] Gates: tsc 0, eslint 0 on changed files, `npm run build` ok, go vet unchanged (no backend diff)
- [x] CI Build Check green on the branch
- [x] Tag `3.0.27-fork.220`, Images + release green, Latest, same asset set, compose/scripts pin fork.220
- [x] Pre-swap baseline: agents online, subs bytes, 5 busiest forwards diagnose
- [x] Prod backup + rollback dir pre-fork220-* (→ fork.219), prune to one per kind
- [x] Swap (compose image sed + .env FLUX_VERSION only)
- [x] Checks: agents online before = after; subs identical; logs 15 min 0 panic; prod TG Mini App screenshots (imolr) → gallery :8791/tg-status-435/ 「生产 · fork.220」
- [x] Node region (owner 12-19 「地区按最终落地的地区显示」): 53 → JP, 54 → HK, 67 → JP (if not already) via normal node edit; before/after rows; no agent reload; 探针 flags
- [x] Memories updated (fork-release-and-deploy, tg-miniapp-panel, open-items-1219, nobrand-iplc-nodes)
- [x] Plan marked complete

## Results
- Gates (`runs/release-fork220-435/work/`): tsc 0, eslint 0 on the 8 changed .ts/.tsx files, `npm run build` ok;
  `git diff 3.0.27-fork.219 -- go-backend go-gost` empty → go vet / Go tests unchanged vs fork.219 (backend image rebuilt from the same code).
- CI Build Check 50470469792 green (f116e8cc). Tag `3.0.27-fork.220` → f116e8cc; Build and Push Images 50470687836 green;
  release Latest, not prerelease, same 10 assets as fork.219, compose pins `flvxr2-svc-*:3.0.27-fork.220`, both scripts
  `PINNED_VERSION="3.0.27-fork.220"` + `REPO="ImoLR/FLVXR2"`, gost-amd64 sha256 OK.
- Swap 12-19 17:38:49–17:38:57 TW (`runs/release-fork220-435/work/deploy-220.sh`); rollback
  `/opt/flvx-svc/rollback/pre-fork220-20261219T093849Z/rollback.sh` (→ fork.219; DB backup quick_check ok); pre-fork219 pruned.
- Checks: agents online 33/36 before = after (offline: 火山广州, 火山上海, Boil Hinet 马年 — all already offline before), versions
  identical; subs 195/195 byte-identical (via Cloudflare, last_pull restored); 5 busiest forwards diagnose/RTT before = after
  (90/717/156 3/3 ~26/28/32 ms; 835/798 0/3 both before and after — chain ends at the offline 马年 landing); logs 15 min (17:38:45–17:54 TW): 181 lines,
  0 panic, 0 HTTP 5xx, 33 reconnect redeploys all failed=0; agents unchanged at +15 min.
- Prod TG Mini App (imolr, initData signed locally with the prod bot token, nothing sent): 10/10 checks — 我的状态 账号 + 总流量
  tiles + 订阅 strip; 线路状态 7 lines, 0 open (fork.219: 1 open); 我的节点 no 未使用, 使用中 solid gold at the right end of the
  protocol row; no overflow / page errors. Gallery :8791/tg-status-435/#prod220 「生产 · fork.220」.
- Node region (17:44 TW, node dialog save via headless Chromium): 53 CN → JP, 54 CN → HK, 67 already JP (untouched).
  Responses tunnelsUpdated 0 / rulesUpdated 0. The dialog save also reset fields it always resets (pre-existing dialog behaviour):
  54 `expiry_reminder_dismissed` 1 → 0 (restored via POST node/dismiss-expiry-reminder), 53/54 `ddns_provider_id` 1 → 0 +
  `ddns_keep_address` 1 → 0 and records 24/25 `zone_id` cleared (DDNS disabled / 国内入口不用域名; restored by a direct DB write
  to the old values). Final full-row diff vs before = `region` + `updated_time` only (`work/noderows-*.json`). No agent
  reconnect / redeploy, agents unchanged; 探针 shows 🇯🇵 日本 / 🇭🇰 香港 / 🇯🇵 日本; subs 195/195 unchanged (no landing server
  sits on 53/54/67, so no auto-flag landing names change).
- Ledger: 435 (+ the forgotten 431 row) moved to 已发布. Memories: fork-release-and-deploy, tg-miniapp-panel, open-items-1219, nobrand-iplc-nodes.
