# 416 — release fork.212: plan 415 (App 商家账号 只认证 + App = whole panel) + App v1.0.15-panel

Task `release-fork212-415` (Claude high). Panel only — frontend + docs; no agent change, no OTA, no schema change.
User 12-13 ~21:45 TW (after gallery :8791/app-cred-verify-415/): 「我觉得没什么问题，就直接发布吧」, plus one change:
App bottom nav = 主页 first, 利群汇聚 second (coordinator commit ecd8bf99). App start page after login stays 利群汇聚.

Branch `maintenance/3.0.27-fork.212-app-cred-verify` = feature/3.0.27-415-app-cred-verify-all-pages @ ecd8bf99
(on fork.211 branch head d8e1fbf6) + ops plan docs 413 / 414 (copied from ops/413-backup-line-tcs, ops/414-usb-to-flvx) + this doc.
Diff vs 3.0.27-fork.211: vite-frontend (App.tsx, api, layouts admin/h5, config, leikwan phone-cards/phone-setup,
utils app-bridge/phone-local, docs/panel-app-bridge.md) + plans only — nothing in go-backend / go-gost / compose / scripts / CI.

App: ImoLR/leikwan-local-bridge `feature/panel-app-1.0.15` @ 60747be, 1.0.15-panel vc9 → private prerelease `v1.0.15-panel`.

## Checklist
- [x] Release branch + plan docs 413/414/416
- [x] Gates on the final tree: tsc 0, eslint 0 on the 9 touched src files, `npm run build` ok (no Go change → no go gates)
- [x] Push branch, branch CI green (run 49117114954: backend, PG contract, agent, frontend)
- [x] No other release/OTA worker running (only this one); tag `3.0.27-fork.212` (→ c418972b), Images 49117306238 green first try
      (release job ok, no HTTP 500); Latest, not prerelease, 10 assets = fork.211 set, compose images `flvxr2-svc-*:3.0.27-fork.212`,
      PINNED_VERSION / REPO=ImoLR/FLVXR2 ok, gost amd64/arm64 sha256 ok
- [x] App: APK sha256 5b539ba11cf10fddcda0f6df4aeb9d3195a1e43bd9b9882c3676da53fd77ce22; v2 + v3 signatures and content digests
      verified (no apksigner/Java on the box after the build-cache cleanup → python `cryptography` check), cert SHA-256
      6a78c0b2…455020367 = v1.0.14-panel; manifest 1.0.15-panel / com.localbridge.leikwan.panel; tag `v1.0.15-panel` → 60747be;
      private prerelease https://github.com/ImoLR/leikwan-local-bridge/releases/tag/v1.0.15-panel (APK + .idsig + SHA256SUMS,
      notes 简体中文); downloaded APK sha256 = same; repo Latest stays v1.0.8 (pub/lab untouched)
- [x] Panel baseline before swap: 33/35 nodes online (offline 火山广州 / 火山上海 = known), 72 forwards all active;
      forwards 90 / 625 / 717 / 617 / 627 diag 3/3; browser nav (390 px) 「主页 转发 隧道 服务器 更多」
- [x] Prod backup `/opt/flvx-svc/rollback/pre-fork212-20261213T140113Z/` (compose + .env, gost.db.validated quick_check ok,
      counts, local/flvxx-*:pre-fork212-* = fork.211 images, rollback.sh); prune (KEEP=1) → kept pre-fork212 only
- [x] Swap 12-13 22:01:13–22:01:21 TW (work/deploy-212.sh, compose image sed only), backend healthy, version.json fork.212
- [x] Light panel check after: 33/35 online by 22:01:32; same 5 forwards diag 3/3, latency same (90 26.4→26.4 ms, 617 36.1→36.2,
      625 1.2→1.1); node / forward / landing-node states identical (AWS HK server revision +2 = startup re-push);
      66 redeploy lines failed=0; 0 panic / error lines; login / 主页 / 利群汇聚 load without page errors
- [x] Prod screenshots (9, 390 px, DSF 1, read-only minted JWT, mocked `window.panelApp` only in the screenshot browser,
      writes aborted — 3× /phone-local/plan blocked, nothing else write-like) → :8791/app-cred-verify-415/prod/ (linked from the
      gallery index): App start /leikwan, nav 主页 利群汇聚 转发 隧道 服务器 更多, 主页, 更多, 商家账号 未认证 / ✓ 已认证;
      browser nav unchanged (same as fork.211)
- [x] RELEASE-LEDGER row (+ status line), plan 415 release note, memory (fork-release-and-deploy, app-cred-verify-all-pages,
      panel-app-leikwan-align, MEMORY.md)
- [x] Cleanup: 415 lab DB wal/shm remnants, worktree node_modules + dist; no DB copies in the run dir; summary
