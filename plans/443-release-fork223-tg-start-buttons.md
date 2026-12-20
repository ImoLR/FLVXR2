# 443 — Release fork.223: plan 442 TG /start = greeting + buttons only

Owner approval 12-20: 「整个截图没什么问题」 (r1) + round 2 「💬 联系管理员」 button (buttons 1/2/2).

- Base: prod = 3.0.27-fork.222 (plan 439 Mieru TCP only); branch `maintenance/3.0.27-fork.223-tg-start-buttons`
  = `maintenance/3.0.27-fork.222-mieru-tcp-only` @ 41b4c4b5 + merge `feature/3.0.27-442-tg-start-buttons` @ 3fc22d8c (clean).
- Scope: go-backend/internal/tgbot only (6 files) + plan docs. Panel only: no agent OTA, no App, no schema change.

## Checklist
- [x] Prod is fork.222 (flvx-svc-backend/frontend :3.0.27-fork.222), 439 summary read
- [x] Maintenance branch from fork.222 branch + merge 442 (no conflicts)
- [x] Gates: go vet 0; go test ./internal/tgbot/... ok, ./internal/http/handler/... ok (SQLite, 284 s); vite-frontend/go-gost/scripts/compose/.github identical to fork.222 (frontend build = CI)
- [x] Push branch, tag 3.0.27-fork.223, CI + Images green, release assets verified (Build Check 50609327479 ✓, Images 50609329539 ✓ backend+frontend, release 10 assets = fork.222 set; GOST binaries step skipped = no agent change)
- [x] Baseline before swap (re-taken 12-20 17:5x TW): agents online 34/36, 195 subs (13 UAs × 15 subs, 200/403) = round-1 baseline, bot polling (no webhook, pending 0), Mini App switch ON, menu button web_app
- [x] Prod backup + swap 12-20 18:01:20–18:01:28 TW; rollback dir /opt/flvx-svc/rollback/pre-fork223-20261220T100120Z (DB quick_check ok, images local/flvxx-*:pre-fork223-20261220T100120Z); older pre-fork222 pruned
- [x] After swap: version.json build 3.0.27-fork.223; agents online 34/36, same nodes + versions; 195/195 subs byte-identical (last_pull restored on 14 subs); backend logs 15 min 0 panic; bot polling (webhook empty, pending 0), switch ON, menu button + default/private commands identical
- [x] Regenerate 442 texts from released code (tag = b69c6061) vs fresh prod DB copy (imolr + usb2) = approved shots /tg-start-442/: /start 「👋 你好，imolr · usb2」+「点下面的按钮查看 👇」+ rows 1/2/2; contact hint 3 lines; /me numbers unchanged; DB copy + zz_shots442 scratch deleted
- [x] Memory + RELEASE-LEDGER updated; plan marked complete

**COMPLETE** — prod = 3.0.27-fork.223 since 12-20 18:01 TW. Rollback: /opt/flvx-svc/rollback/pre-fork223-20261220T100120Z/rollback.sh (→ fork.222).
