# 373 — release fork.199 = fork.198 + plan 372 (说明条 ⓘ / 我的节点去第二层框 / 利群折叠手感 → 我的节点) + 370 polish

Task `ui-tips-mytree-372` (coordinator 04c883a1), Claude xhigh. User 12-03 ~16:50 TW:
「这一边没问题的话，就是把这些一起就发布了吧」 → build, self-check with screenshots, release (no wait for approval).

Base: `maintenance/3.0.27-fork.198-leikwan-entry-domain` @ fd0e3a13 (prod fork.198).
Feature: `feature/3.0.27-372-ui-tips-mytree` (worktree `/root/projects/flvxx/flvxx-372`), includes the merge of
`feature/3.0.27-370-leikwan-entry-domain` (df3a2e70 H5 授权卡片字段「域名」).
Release branch: `maintenance/3.0.27-fork.199-ui-tips-mytree`.

Frontend only: go-backend / go-gost unchanged vs fork.198, no DB change, no agent OTA, App unchanged (it loads the web panel).

## Checklist
- [x] Gates: tsc 0, eslint 0 on changed files, npm build ok (no backend change → no go test needed; go-backend/go-gost diff vs fork.198 empty)
- [x] Lab gallery :8791/ui-tips-mytree/ clean (real-data prod-DB copy, 193/193), lab DB copy + secret deleted
- [x] Branch CI green (feature 47075094995 / 47076249945 / 47079826247, release branch 47079845669)
- [x] Release branch + tag 3.0.27-fork.199 → 632e1b87; Images 47079864118 green; Latest; 10 assets = fork.198 set; PINNED_VERSION/REPO ok; compose :3.0.27-fork.199; gost amd64/arm64 sha256 ok
- [x] Pre-swap baseline (states, 利群 tables, probe, 6-forward light check FIDS 90,625,627,616,659,78)
- [x] Swap 18:08:30–18:08:38 TW (deploy-199.sh) + rollback /opt/flvx-svc/rollback/pre-fork199-20261203T100829Z; prune: pre-fork197 + fork.196 images removed (kept 199 + 198)
- [x] Post: 32 redeploys failed=0, 0 panic / fatal in 15 min, states identical (Fachost seednet 黑五 revision +2 = startup re-push; 火山上海 came online by itself), 利群 config identical vs the pre-swap DB copy, probe identical after reconnect, light check = before, prod read-only UI 127/127 + 370 「域名」 field
- [x] Ledger + memories + summary

## Release results (12-03 TW)
- Tag 3.0.27-fork.199 → 632e1b87. Images 47079864118.
- Swap 18:08:30–18:08:38 TW. Rollback: `/opt/flvx-svc/rollback/pre-fork199-20261203T100829Z/rollback.sh` (→ fork.198, image swap only).
- Prod read-only (imolr / wings, writes blocked by the proxy): 说明条 = one 「ⓘ 问题」 line (20 px) on 利群汇聚 / 转发 / 隧道,
  bubble inside a 390 px screen, nothing stored; 我的节点 boxes inside the thick frame border 0, wings' outermost boxes 1 px;
  every measured tap Δy 0 with nothing above moving (地区, 服务器, 全部用户, bottom close); ?focus=forward:624 opens 美国 →
  Bestvm US and shows the row; 利群汇聚 cases Δy 0 (desktop right column 232 px when A is entirely off-screen = fork.198).

