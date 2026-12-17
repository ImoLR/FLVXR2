# 425 — 每月用户流量归零被「前一天改过用户」悄悄跳过

Owner 12-17: 「那个要改就一起改了吧」. Build only (ships with 419 as fork.215, on top of fork.214).
Branch `fix/3.0.27-425-flow-reset-skip` (base tag `3.0.27-fork.213`), worktree `/root/projects/flvxx/flvxx-425`.

## Bug
`ResetUserMonthlyFlow` (daily job 00:00:05 Asia/Shanghai) skipped every user with
`updated_time >= time.Now().Truncate(24*time.Hour)`. `Truncate` works in UTC, so at 00:00:05 TW the
cut-off was 08:00 TW of the previous day: any admin edit (续费, 限速, IP 数, 改名 …) in the ~16 h
before a user's 流量归零日 silently cancelled that month's reset.

Origin b07af040 (2026-05-29) "ResetUserMonthlyFlow excludes today's new purchases": at that time a
package purchase set the reset day to the purchase day, and the author did not want the purchase day's
reset run to wipe a purchase made that same day.

## Rule after the fix
A user due today is reset unless he had a real purchase / renewal **on the reset day itself (panel
local day, from 00:00 up to the job time)**:
- `user_traffic_buy_log.buy_time` (自动购买流量)
- `user_renewal_log.renewal_time` (余额续费)
- `package_subscription.created_at` (套餐开通: store order or admin 发放)
- `order` with `status = 1` and `pay_time` (seconds) in the window (商店付款: 套餐 / 流量包 / 余额)
`updated_time` (admin edits) is no longer looked at. The local day comes from the job's `now`
(its `Location()`), never from UTC truncation.

## Checklist
- [x] Worktree + branch from `3.0.27-fork.213`
- [x] Fix `ResetUserMonthlyFlow` (signature takes `now time.Time`), update caller in jobs.go
- [x] Check `ResetUserTunnelMonthlyFlow` + other reset/expiry paths for the same pattern
- [x] Tests SQLite + PG: edited 16:00 TW day before → reset; bought/renewed today → kept; day 31 in a 30-day month; explicit Asia/Shanghai
- [x] Prod-copy dry run (read-only copy, `unshare -n`): old vs new rule on each user's last reset day
- [x] Gates: go vet, go test SQLite, PG handler/repo/contract `-timeout 60m`
- [x] Push branch, CI green
- [x] Summary + merge notes for fork.215

## Notes
- `ResetUserTunnelMonthlyFlow`, node traffic reset, expiry jobs: no updated_time / UTC-day cut-off.
  The only `Truncate(24*time.Hour)` in go-backend non-test code was this one.
- Prod-copy dry run (prod is SQLite; copy via the sqlite backup API, read-only, script run under
  `unshare -n`; `runs/flow-reset-skip-425/work/dryrun.py`): prod has 0 rows in
  user_traffic_buy_log / user_renewal_log / package_subscription / order, so the new rule resets
  every due user. Old rule skipped on the last reset day (no 自动周期归零 history row):
  - 80 ns-pccly, day 17, missed 12-17 (hourly totals 240.9 GB flat across midnight; 81 same day
    dropped to 0) — still carrying last month's traffic.
  - 49 arxiv, day 23, missed 11-23 (admin manual reset 12-10).
  - 93 ns-halifa, day 6, missed 12-06 (created 12-05 22:57; admin manual reset 12-06 17:15).
  - 96 usb, day 12, missed 12-12 (created 12-11 19:20; manual reset 12-11 19:27).

## Results
- go vet 0; `go test ./...` SQLite ok; PG (`FLVX_POSTGRES_TEST_DSN`, `-timeout 60m`): handler 487 s,
  repo 578 s, contract 675 s — all ok, no flake.
- CI Build Check 50077194839 green on 06e76fda.
- Merges cleanly onto `3.0.27-fork.214` and onto `feature/3.0.27-419-tg-status-redesign`
  (`git merge-tree`); the only caller of `ResetUserMonthlyFlow` is jobs.go in both.
- Release: none from this branch; ships in fork.215 = fork.214 + 419 + 425.

## Release
- [x] RELEASED in **3.0.27-fork.216** (12-18 04:51 TW, plan 426, panel only). No backfill: users skipped earlier (49 arxiv 11-23, 80 ns-pccly 12-17, 93 ns-halifa 12-06, 96 usb 12-12) reset again on their next reset day unless the owner resets them by hand.
