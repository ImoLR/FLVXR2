# Plan 415 — App 商家账号「连接」只认证（已认证）+ App 放出面板全部功能

Status: BUILD ONLY (screens first, no release). Release later = fork.212 panel + App v1.0.15-panel private prerelease
after the user OKs the gallery.

- Panel: worktree `/root/projects/flvxx/flvxx-415`, branch `feature/3.0.27-415-app-cred-verify-all-pages`
  from `3.0.27-fork.211` (maintenance/3.0.27-fork.211-traffic-bars-403 d8e1fbf6 = prod).
- App: ImoLR/leikwan-local-bridge, branch `feature/panel-app-1.0.15` from `v1.0.14-panel` (e10be23),
  worktree `/root/flvx-workers/runs/app-cred-verify-all-pages-415/android-wt`, version **1.0.15-panel vc9**.
- No backend / DB / agent / OTA change.

## Why (user 12-13 ~20:15 TW, App v1.0.14-panel on prod fork.211)

1. 利群汇聚 → 入口机 → 手机本地 → 商家账号 card: 填写账号 → App dialog → 保存 → the page connects 手机本地 at once and
   the sheet sits on 连接中 (「它就固定在那里了，这就不太方便」). Wanted: the dialog's 「连接」 only **checks the
   account** (客户端 ID + Agent Token), shows how many 转发 it read and **「已认证」**; connecting stays the outer
   连接 bar's job.
2. 「除了利群汇聚之外，就把其他的功能也都放上去吧」: the App shows the whole panel, not only 利群汇聚.

## Decisions

- **What the check sends** (App `PanelCredVerify`, background thread, one check per tap, no retry loop):
  - 手机本地 not running → exactly what the real connect starts with, same code path (`VendorProtocol.pull()`:
    same headers, REPORTED_VERSION 0.2.66, same device identity / stored device session):
    `POST /api/client/devices/challenge` + `POST /api/client/devices/identity/enroll` **only when this phone has no
    valid device session for these credentials yet**, then **one `GET /api/client/configs/pull`** → forward count.
    No lease, no heartbeat, no core, no BridgeService, no warm pool.
  - 手机本地 running with the **same** account → **no request** (the live session checks the account every ~30 s;
    its last control success already set the mark).
  - running with **another** account → **only `POST /api/client/devices/challenge`** (validates ID + token; no enroll —
    an enroll of the same device id next to the live session could replace that session), forward count unknown
    (−1) until the next real connect. The running session is never touched.
  - retry_after / 429 / rate-limit / temporary ban → no request until the hold ends (kept on the phone).
- **Verified mark** on the phone (prefs): `{credsHash, verifiedAt, forwards}`; credentials change → not verified
  (hash differs); a successful real connect (control success) sets it (forward count from that pull); a real
  connect refused at the pull stage with an account error (401/403 auth codes) clears it.
- Bridge: `editCredentials` reply `{saved, verified?, forwards?, changed?, code?, message?}`;
  `getState().credentials` + `verified`, `verifiedAt`, `forwards`, `failure`; `getInfo().features` + `credVerify`.
- Panel 商家账号 card: 未填 / 未认证 (amber ⚠) / 已认证 (green ✓); old Apps (no `credVerify`): 已保存 ✓. The sheet never
  calls `connect` and never shows 连接中. The connect bar's own quick-fix sheet still connects after a fill (that is
  the outer 连接).
- App = whole panel: App mode shows the browser's menu/pages for that account (+ 利群汇聚 where the browser shows it,
  + the plan-396 手机本地 bits on 转发). App home: admin / users with 利群汇聚 → 利群汇聚; others → 仪表盘.

## Checklist

- [x] Plan doc, worktrees (panel + App), base = fork.211 / v1.0.14-panel
- [x] A. App: verify (PanelCredVerify), dialog 「连接」→「正在认证…」, mark + hooks (control success / refusal),
      state/info fields, feature `credVerify`, version 1.0.15-panel vc9
- [x] A2. App WebView for the whole panel: WebChromeClient (confirm/alert, file chooser, target=_blank / window.open →
      system browser or same WebView), `saveFile` bridge (backup export via the system 「保存到」 picker)
- [ ] A3. App unit tests (verify requests incl. "no lease/heartbeat ever", bridge, state) + docs/panel-app-bridge.md
- [x] B. Panel 商家账号 card + sheet (未填 / 未认证 / 已认证 / old App 已保存), no auto-connect
- [x] C. Panel App mode = whole panel (nav, home, guards, 转发 page), backup export in App mode
- [x] Bridge contract doc (FLVX copy) updated
- [ ] Gates: tsc 0, eslint 0 on changed files, npm build ok; push; CI green
- [ ] App gates: unit tests (batches), lint changed files, assembleRelease + zipalign + apksigner (same cert),
      check-apk-private.py clean, APK in runs/…/apk/, push branch (no prerelease)
- [x] Lab (prod-DB copy, mocked App) + gallery :8791/app-cred-verify-415/ (sequences 1–5, light + dark, DSF 1 + DSF 3)
- [ ] Cleanup: Android build cache (keep signing/ + env.sh), lab copies
- [ ] Summary (Chinese) → runs/app-cred-verify-all-pages-415/summary.md
