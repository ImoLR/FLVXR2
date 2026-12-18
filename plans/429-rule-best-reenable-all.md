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
- [x] Frontend button + confirm + toast + event
- [x] Gates: tsc 0, eslint 0 changed files, build; go vet; SQLite go test; PG handler/repo/contract
- [x] Lab on a prod DB copy: shots desktop + 390 px (chip + button, confirm, after) → /root/mmwx-preview/rule-best-reenable-429/
- [x] Release → plan 430 (fork.218, 12-18 20:03 TW) — plan complete

## Results
- Commit aa37fb4c. tsc 0; eslint on the 2 changed files = base (forward.tsx 16 errors / 720 warnings before and after, none in new lines; api/index.ts 0); vite build ok. go vet 0; SQLite `go test ./...` ok; new test `TestRuleBestReenableAll` ok.
- Lab (11:1x UTC, fresh read-only prod copy, `unshare -n -m`, branch paneld + dist): prod had **0** auto-off rules at that time (all 18 were re-enabled one by one by an admin at 18:38–18:46 TW, before the fork.217 swap), so the 16 historic marks of the 12-16 DB backup were copied onto the copy where tunnel + targets are unchanged → **15** valid auto-off rules. Checks 15/15: chip 「转发最优已关闭 15 条」 + green 「全部重新开启」 (desktop + 390 px), exact confirm text, 取消 keeps all, OK → toast 「已重新开启 15 条」, chip / button / every per-rule badge gone, API 0 left, second call total 0; panel log `re-enable all by an admin: done=15 failed=0`. Shots: http://104.145.236.29:8791/rule-best-reenable-429/
- Prod-copy fork.217 vs fork.218 (unshare -n -m, fork.217 binary from the released image): subs 120/120 identical; API views identical except `bestPick.updatedAt` (13 lists), new keys none; tg/lines 27/27 ok; schema identical (no table/column diff).
