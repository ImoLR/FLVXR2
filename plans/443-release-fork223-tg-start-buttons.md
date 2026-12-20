# 443 — Release fork.223: plan 442 TG /start = greeting + buttons only

Owner approval 12-20: 「整个截图没什么问题」 (r1) + round 2 「💬 联系管理员」 button (buttons 1/2/2).

- Base: prod = 3.0.27-fork.222 (plan 439 Mieru TCP only); branch `maintenance/3.0.27-fork.223-tg-start-buttons`
  = `maintenance/3.0.27-fork.222-mieru-tcp-only` @ 41b4c4b5 + merge `feature/3.0.27-442-tg-start-buttons` @ 3fc22d8c (clean).
- Scope: go-backend/internal/tgbot only (6 files) + plan docs. Panel only: no agent OTA, no App, no schema change.

## Checklist
- [x] Prod is fork.222 (flvx-svc-backend/frontend :3.0.27-fork.222), 439 summary read
- [x] Maintenance branch from fork.222 branch + merge 442 (no conflicts)
- [x] Gates: go vet 0; go test ./internal/tgbot/... ok, ./internal/http/handler/... ok (SQLite, 284 s); vite-frontend/go-gost/scripts/compose/.github identical to fork.222 (frontend build = CI)
- [ ] Push branch, tag 3.0.27-fork.223, CI + Images green, release assets verified
- [ ] Baseline before swap: agents online, subs bytes, bot polling + Mini App switch
- [ ] Prod backup (rollback dir pre-fork223-*), prune to one, swap
- [ ] After swap: agents online same, subs byte-identical, logs 15 min 0 panic, bot polling, switch ON, menu button/commands unchanged
- [ ] Regenerate 442 texts from released code vs fresh prod DB copy (imolr + usb2) = approved shots; delete copy
- [ ] Memory + RELEASE-LEDGER updated; plan marked complete
