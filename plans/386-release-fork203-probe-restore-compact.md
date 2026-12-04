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
- [ ] push branch, tag 3.0.27-fork.203, CI + Images green, release Latest, 10 assets, PINNED/REPO, gost sha256
- [ ] wait for no other worker mid-swap; baseline (nodes / landings / forwards / 利群 / subs / 5-forward diagnose + RTT)
- [ ] backup pre-fork203-*, swap panel to fork.203, prune to 2 newest
- [ ] after-checks: states identical, redeploys failed=0, logs clean 15 min (`runtime:`), subs byte-identical, light diagnose + RTT
- [ ] probe checks on prod (tzgo + /tz): phone 390 DSF 1/3, desktop 1440 DSF 1/1.25, light + dark, snapshot fields unchanged; gallery /probe-fork203/
- [ ] ledger + memory updates; remove worktrees flvxx-383 / flvxx-203
