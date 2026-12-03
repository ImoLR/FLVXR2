# 373 — release fork.199 = fork.198 + plan 372 (说明条 ⓘ / 我的节点去第二层框 / 利群折叠手感 → 我的节点) + 370 polish

Task `ui-tips-mytree-372` (coordinator 04c883a1), Claude xhigh. User 12-03 ~16:50 TW:
「这一边没问题的话，就是把这些一起就发布了吧」 → build, self-check with screenshots, release (no wait for approval).

Base: `maintenance/3.0.27-fork.198-leikwan-entry-domain` @ fd0e3a13 (prod fork.198).
Feature: `feature/3.0.27-372-ui-tips-mytree` (worktree `/root/projects/flvxx/flvxx-372`), includes the merge of
`feature/3.0.27-370-leikwan-entry-domain` (df3a2e70 H5 授权卡片字段「域名」).
Release branch: `maintenance/3.0.27-fork.199-ui-tips-mytree`.

Frontend only: go-backend / go-gost unchanged vs fork.198, no DB change, no agent OTA, App unchanged (it loads the web panel).

## Checklist
- [ ] Gates: tsc 0, eslint 0 on changed files, npm build ok (no backend change → no go test needed)
- [ ] Lab gallery :8791/ui-tips-mytree/ clean (real-data prod-DB copy), lab DB copy + secret deleted
- [ ] Branch CI green
- [ ] Release branch + tag 3.0.27-fork.199; Images green; Latest; 10 assets = fork.198 set; PINNED_VERSION/REPO; compose tag; gost sha256
- [ ] Pre-swap baseline (states, 利群 tables, probe, light check)
- [ ] Swap (deploy-199.sh) + rollback dir pre-fork199-*; prune to 2 newest after the swap
- [ ] Post: states identical, redeploys failed=0, logs clean 15 min, light check, prod read-only UI check of the three changes
- [ ] Ledger + memories + summary
