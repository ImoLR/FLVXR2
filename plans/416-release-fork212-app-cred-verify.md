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
- [ ] Push branch, branch CI green
- [ ] No other release/OTA worker running; tag `3.0.27-fork.212`, Images + CI green, release Latest, assets = fork.211 set,
      compose images `flvxr2-svc-*:3.0.27-fork.212`, PINNED/REPO ok, gost sha256 ok
- [ ] App: APK sha256 + apksigner cert = v1.0.14-panel; tag `v1.0.15-panel` → 60747be; private prerelease with APK + notes
- [ ] Panel baseline before swap (nodes online, 5 busiest forwards diag)
- [ ] Prod backup `/opt/flvx-svc/rollback/pre-fork212-*` + rollback images; prune (keep one)
- [ ] Swap (compose image sed only), version.json fork.212
- [ ] Light panel check after: same forwards diag, node/forward/landing states, redeploys, logs, login/主页/转发/利群汇聚 load
- [ ] Prod screenshots (390 px, DSF 1, read-only, mocked `window.panelApp`) → :8791/app-cred-verify-415/prod/
- [ ] RELEASE-LEDGER row, plan 415 release items, memory updates
- [ ] Cleanup (DB copies, lab leftovers, worktree node_modules/dist), summary
