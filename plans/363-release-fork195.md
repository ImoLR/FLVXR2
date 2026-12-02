# Plan 363 — release fork.195 (plan 359, 利群「到落地」= 全程 + max(0, 落地 TCP − 端内))

User 12-02 evening after the gallery /leikwan-land-tcp/: 「可以发布的。」 → release 359 exactly as built (613ec2d0,
code 900e3898). The known 福台 relay-exit −5 ms limitation is accepted as is.

Branch `maintenance/3.0.27-fork.195-leikwan-land-tcp` = fork.194 branch head 3a41b6b8 fast-forwarded to
`feature/3.0.27-359-leikwan-land-tcp` @ 613ec2d0 (fork.194 merged in 391658b6). vs fork.194 only 359's 12 files
(backend leikwan_land / leikwan_rule_latency / leikwan_line / leikwan_diag + tests, frontend rule-latency / diagnose-modal /
api leikwan-line, plan 359). No DB change expected, no agent OTA, App unchanged. Prod before = fork.194.

Plan number: 361 = leikwan-seednet-tcs ops, 362 = ken-to-flvx ops → this release doc = 363.

## Tasks

- [x] Release branch = fork.194 head 3a41b6b8 fast-forwarded to 359 head 613ec2d0 (prod .env = fork.194, fork.194 branch has no new commits; worktree flvxx-195, node_modules hard-linked from flvxx-359 — same package.json)
- [x] Gates: npm build ok, tsc 0, eslint 0 (changed files), go vet ok, SQLite ./... 29/30 packages — the 1 miss = tests/contract TestForwardWarmTagContract (「部分节点不在线」 node ws timing, same flake as fork.194) passes 3/3 alone; handler 利群 tests (LeiKwan|RuleLatency|Landing.*Peer) with -race ok, 0 races
- [x] No AutoMigrate / model / store diff vs fork.194 (diff touches only handler + frontend files) → no DB change
- [ ] Push branch, tag 3.0.27-fork.195; CI + Images green, Latest, 10 assets, PINNED_VERSION/REPO, gost sha256
- [ ] Coordination: no other worker mid-swap / mid-OTA / on prod data
- [ ] Backup + rollback dir pre-fork195-*, panel swap, prune to the 2 newest
- [ ] Light checks: nodes / landing nodes / forwards / 利群 by column, redeploys failed=0, 15 min logs + `runtime:` RSS, probe, subs via CF byte-identical (restore last_pull)
- [ ] 359 checks: every 利群 rule row shows 到落地 within ~5 min (京德 150–160, Seednet rules on Tcscloud Seednet), tooltip 「出口 → 落地 X ms」, no exit ICMP ServiceMonitorCheck, LandingPeerRtt once/min per landing port without error spam, 诊断 「出口 IP ping … 参考」
- [ ] Read-only prod UI check (admin, phone 390 125 % + desktop)
- [ ] Ledger 359 → 已发布 (fork.195), memories, plan 359 checklist, worktree cleanup

## Status

In progress.
