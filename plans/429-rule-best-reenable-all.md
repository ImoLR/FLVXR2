# Plan 429 — 转发页「全部重新开启」转发最优

Owner request 12-18: on the admin 转发 page, next to the chip 「转发最优已关闭 N 条」, one button 「全部重新开启」 that re-enables 转发最优 for every auto-off rule at once (same as N single 「重新开启转发最优」 clicks). Plan 180 r2 auto-off itself stays exactly as it is (no auto re-enable, no TG notice, no new probes, no new page).

Base: tag `3.0.27-fork.217`, branch `feature/3.0.27-429-rule-best-reenable-all`. Panel only, no agent OTA, no schema change.

## Design
- Backend: `POST /api/v1/forward/rule-best/reenable-all` (admin only via `requireAdminRequest`, non-admin → code 403). Repository `ForwardRuleBestOffIDs()` reads only rows with a mark (`rule_best_off_sig <> ''`) and keeps the valid ones (same `RuleBestOff()` check the chip/badge use). For each id the existing `reenableRuleBest` runs (mark cleared, retry schedules of its destinations on its tunnel dropped → next 60 s round probes them as new). Answer `{total, done, failed}`. One log line per batch (+ the existing per-rule line).
- Frontend: `reenableAllRuleBest()` in `api/index.ts`; in `pages/forward.tsx` a success-tinted flat pill 「全部重新开启」 right after the chip (admin, N > 0), one confirm modal 「重新开启全部 N 条转发最优？下一轮探测（约 1 分钟内）开始；落地仍连不上的会按原规则（1/3/10/60 分钟重试后）再次自动关闭。」, toast 「已重新开启 X 条」 (+ failed count if any), then `RULE_BEST_OFF_CHANGED` → list refresh → chip + badges gone.
- Resource: one indexed-free scan of marked rows only on a manual click; no new probes, no polling.

## Checklist
- [x] Repository `ForwardRuleBestOffIDs` + handler `forwardRuleBestReenableAll` + route
- [x] Handler test `TestRuleBestReenableAll` (empty = 0, non-admin 403 no change, valid marks cleared, stale mark / unmarked untouched, schedules dropped, list count 0, second call 0)
- [ ] Frontend button + confirm + toast + event
- [ ] Gates: tsc 0, eslint 0 changed files, build; go vet; SQLite go test; PG handler/repo/contract
- [ ] Lab on a prod DB copy: shots desktop + 390 px (chip + button, confirm, after) → /root/mmwx-preview/rule-best-reenable-429/
- [ ] Release → plan 430
