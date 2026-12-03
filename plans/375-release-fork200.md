# 375 — release fork.200 = fork.199 + plan 374 (利群提示自动刷新)

Task `leikwan-live-state-374`, Claude high. User 12-03 ~18:05 TW: after 换主入口 the yellow hints
(正在改指 / 正在就绪 / 旧入口保留中) should change by themselves without a page reload → approved
「auto refresh only, no new visuals」, then release.

Base: `maintenance/3.0.27-fork.199-ui-tips-mytree` @ 5c3fc38a (prod fork.199, released 12-03 18:08 TW by 372).
Feature: `feature/3.0.27-374-leikwan-live-state` @ 44ddb939 (built on fork.198 fd0e3a13; worktree flvxx-374).
Release branch: `maintenance/3.0.27-fork.200-leikwan-live-state` = fork.199 + merge 374 (85e97e38, no conflict;
372 only moved lk-accordion imports in the shared files).

Frontend only: go-backend / go-gost unchanged vs fork.199, no DB change, no agent OTA, App unchanged (loads the web panel).

## Checklist
- [x] Gates on the merge: tsc 0, eslint 0 on changed files, npm build ok (no backend change → no go test)
- [x] Lab re-run on the merged dist: 26/26 (gallery http://104.145.236.29:8791/leikwan-live-state/)
- [ ] Branch CI green
- [ ] Tag 3.0.27-fork.200; Images green; Latest; 10 assets = fork.199 set; PINNED_VERSION/REPO ok; gost sha256 ok
- [ ] Pre-swap baseline (states, 利群 tables, light forward check)
- [ ] Swap (deploy-200.sh) + rollback dir pre-fork200-*; prune to 2 newest
- [ ] Post: redeploys failed=0, logs clean 15 min, states / 利群 identical, prod read-only UI (admin + user)
- [ ] Ledger + memories + summary
