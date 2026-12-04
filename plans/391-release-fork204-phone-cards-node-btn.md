# 391 — Release fork.204 = fork.203 + 389 (服务器列表去掉「线路监测」按钮) + 390 (手机本地四个小方块：光圈 + 商家账号)

Task `release-fork204-389-390` (Claude high). Panel only, frontend only, no DB change, no agent OTA, no App release.
User OK 12-04 evening TW (gallery :8791/phone-cards-390/): 390 as built (ring A), 389 as built, plus plan docs 384/387/388 (ops already done on prod, docs only).

Branch `maintenance/3.0.27-fork.204-phone-cards-node-btn` = fork.203 branch head 97fc534c
+ merge `feature/3.0.27-389-node-page-no-monitor-btn` @ 6b32858f
+ merge `feature/3.0.27-390-phone-cards-ring-cred` @ 596c079c (code 12beba4f)
+ merge `ops/388-vendor-price-bestvm` @ 5447fe2e (brings plans 384 / 387 / 388 docs only).

## Checklist
- [x] Coordination: no other worker mid-swap / OTA / data op (only this task's unit running); plan 391 = first free number (plans on all origin branches, ledger, briefs).
- [x] Worktree flvxx-204, merges without conflicts; diff vs fork.203 = node.tsx, onboarding-ring.tsx, phone-cards.tsx, phone-setup.tsx, globals.css, panel-app-bridge.md + plan docs.
- [x] OnboardingRing default path unchanged (strong defaults false: same class, same lap/rest, no observer; new CSS only under `--strong`).
- [x] Gates: go vet 0; go test ./... 30/30 (SQLite, contract 242 s); tsc 0; npm build ok; eslint on the 4 changed tsx = 7 errors, all pre-existing in fork.203 node.tsx (same 7 on the unmodified base; warnings 359 → 349).
- [ ] Push branch, tag 3.0.27-fork.204, CI + Images green, release Latest, 10 assets, PINNED/REPO, gost sha256.
- [ ] Baseline before (state / 利群 / subs / 5-forward diagnose + RTT).
- [ ] Panel swap fork.203 → fork.204 with rollback point pre-fork204-*; schema hash identical.
- [ ] After checks: redeploys failed=0, nodes/landings/forwards/利群 identical, subs byte-identical (last_pull restored), logs 15 min clean incl. `runtime:`.
- [ ] UI checks read-only: no 「线路监测」 button in 服务器列表 toolbar, menu entry still opens /node-monitor; served JS has strong ring; browser shows no phone cards; normal ring page unchanged. Shots → :8791/fork204/.
- [ ] Prune backups to 2 newest; remove worktrees flvxx-389 / flvxx-390 (flvxx-203 already removed by fork.203 task) after push check.
- [ ] Ledger (389 row added, 389 + 390 → 已发布 fork.204), memory, plan 389/390 checklists.

## Result
(filled in after release)
