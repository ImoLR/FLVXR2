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
- [x] A3. App unit tests (verify requests incl. "no lease/heartbeat ever", bridge, state) + docs/panel-app-bridge.md
- [x] B. Panel 商家账号 card + sheet (未填 / 未认证 / 已认证 / old App 已保存), no auto-connect
- [x] C. Panel App mode = whole panel (nav, home, guards, 转发 page), backup export in App mode
- [x] Bridge contract doc (FLVX copy) updated
- [x] Gates: tsc 0, eslint 0 on changed files, npm build ok; push; CI green
- [x] App gates: unit tests (batches), lint changed files, assembleRelease + zipalign + apksigner (same cert),
      check-apk-private.py clean, APK in runs/…/apk/, push branch (no prerelease)
- [x] Lab (prod-DB copy, mocked App) + gallery :8791/app-cred-verify-415/ (sequences 1–5, light + dark, DSF 1 + DSF 3)
- [x] Cleanup: Android build cache (keep signing/ + env.sh), lab copies
- [x] Summary (Chinese) → runs/app-cred-verify-all-pages-415/summary.md

## ADDENDUM-1 (user 12-13 ~20:40 TW, round 2 — overrides the decisions above where they differ)

1. Show only 「已认证」: no 「转发 N 条」, no count, no verified time on the card chip, the sheet or the ⚙ row
   (numbers may stay internal in `getState()`).
2. The App dialog asks for all three vendor keys: 客户端 ID, Agent Token, **转发管理 API 令牌** (账户安全 page; the token
   `ForwardApi` / `ForwardApiStore` use), all required, each with a one-line where-to-copy hint; the API 令牌 is stored
   encrypted on the phone only (`ForwardApiStore`), never sent to the panel — `getState()` only gets `apiTokenSaved`.
3. 「连接」 checks every key and nothing else: API 令牌 = `GET /api/v1/user/services` + `GET /api/v1/user/devices`
   (`ForwardApi`, ApiBudget, retry_after / 429 respected, once per tap); 客户端 ID + Agent Token = round 1's check.
   All OK → 已认证; any failure → one red message naming the key (Agent Token / API 令牌 / 客户端 ID); network / 5xx /
   426 / rate limit → 「连不上商家，不是账号问题」. Verified mark hash covers all three keys. A real connect success no
   longer sets 已认证 (round-1 control-success hook removed); an account refusal of the real link still clears it.
4. Old Apps ≤1.0.14 unchanged (保存 → 已保存, no auto-connect).

Checklist (round 2):

- [x] R2-A. App `PanelCredVerify`: three keys, API 令牌 check (services + devices), failure codes naming the key,
      mark hash over all three, separate retry_after holds (client API / v1 user API), control-success hook removed
- [x] R2-B. App dialog: three fields + one-line hints, API 令牌 prefilled masked, saved via `ForwardApiStore`;
      `getState().credentials.apiTokenSaved`
- [x] R2-C. App unit tests (wrong Agent Token / API 令牌 / 客户端 ID, network, 429 + retry_after, all OK, never a
      lease / heartbeat, API 令牌 never in getState / replies, mark cleared per key, connect success sets nothing)
- [x] R2-D. Panel: sheet / chip / ⚙ row show only 已认证; sheet failure text + 「修改」「认证」; API 令牌 missing hint
- [x] R2-E. Bridge docs (App + FLVX copy), App CHANGELOG
- [x] R2-F. Gates: panel tsc / eslint / build / push / CI; App tests (batches) / lint / signed APK / check-apk-private /
      push
- [x] R2-G. Gallery: sequences 1–3 redone (three-field dialog, only 已认证) + failure shots; 4–5 kept
- [x] R2-H. Cleanup + summary (runs/app-cred-verify-all-pages-415-r2/summary.md)

## Results (BUILT 2026-12-13 ~21:05 TW, not released)

- Panel: branch `feature/3.0.27-415-app-cred-verify-all-pages` @ f4d821b9 (code) on fork.211 d8e1fbf6; tsc 0, eslint 0
  on the 12 changed files, `npm run build` ok; CI Build Check 49112372572 green (frontend, Go backend, agent,
  PG contract). No backend / DB / agent change.
- App: `ImoLR/leikwan-local-bridge` branch `feature/panel-app-1.0.15` @ d230782 (on v1.0.14-panel e10be23),
  1.0.15-panel vc9; signed APK `runs/app-cred-verify-all-pages-415/apk/imgamer-panel-1.0.15-panel-vc9-release.apk`
  sha256 cff4c66c059f5504926994ac555da590036d67e430692a7e20aa7ac1b31bfd57 (14,763,154 B, cert 6a78…0367 = 1.0.14),
  check-apk-private.py `--panel` hits 0. No prerelease.
- App tests (panel flavor, 3 batches, 544 tests): all pass except 15 that fail identically on the unmodified base
  e10be23 (AppIconTest 10 + BridgeNotificationTest 4 = pub-flavor expectations run under panel; LocalForwardsTest
  `aChangedPlanKeepsUnchangedListenersAndClosesRemovedOnes` 1). New PanelCredVerifyTest 9/9 (scripted vendor: not
  running = challenge + enroll + ONE pull, second check = one pull, other account while running = one challenge
  without session; a lease / heartbeat request fails the test), PanelBridgeTest + saveFile, PanelStateTest +
  credentials fields / features. Lint panelRelease: 0 errors; the 4 warnings in changed files are on unchanged lines.
- Gallery http://104.145.236.29:8791/app-cred-verify-415/ — 76 shots DSF 1 + 7 DSF 3, 49/49 checks (lab: fork.211
  paneld on a prod-DB copy in `unshare -n`, mocked App 1.0.15 / 1.0.14). Bottom nav = option A (利群汇聚 主页 转发
  隧道 服务器 + 更多), option B shown for comparison only.
- Cleanup: /root/.cache/leikwan-android-build back to signing/ + env.sh, /root/.gradle (made by this build) and the
  worktree's app/build removed, lab DB copies / binaries / dists removed (scripts kept in runs/…/lab).

## Results round 2 (ADDENDUM-1, BUILT 2026-12-13 ~21:35 TW, not released)

- Panel: `feature/3.0.27-415-app-cred-verify-all-pages` @ 089407d6 (code + bridge doc) on f4d821b9; tsc 0, eslint 0 on
  all 9 changed src files, `npm run build` ok; CI Build Check 49115006758 green. Sheet 已认证 = 「✓ 已认证」 only; 1.0.15
  sheet text names the three keys; keys saved by ≤1.0.14 → 「还差转发管理 API 令牌，点「认证」补填」; ⚙ row 已认证 /
  未认证 / 未填 (old Apps 已填); `agoText` back to file-local in usage-parts (no diff vs fork.211 there).
- App: `feature/panel-app-1.0.15` @ 60747be (on d230782), still 1.0.15-panel vc9. Dialog = 客户端 ID + Agent Token +
  转发管理 API 令牌 (ForwardApiStore), hints = SettingsActivity.HINT_*; PanelCredVerify checks the API 令牌 first
  (GET /api/v1/user/services + GET /api/v1/user/devices via `ForwardManager.factory` — private → package-private, no new
  dial site; DestinationsTest's call-site audit unchanged) then round 1's device side; codes bad_client_id /
  bad_agent_token / bad_api_token; separate holds (client API / v1 user API); mark hash over all three, set only by
  the dialog, dropped on any key change (`keysSaved`); control-success hook removed from Edition / BridgeService /
  PanelEdition (controlRefused kept). 客户端 ID ↔ API 令牌 account match NOT checked: `devices.clients[]` is only known
  to list clients with online devices (one real read 11-20), so absence proves nothing; `services` has no client id.
- App tests (panel flavor, 3 batches, 552): all pass except AppIconTest 10 + BridgeNotificationTest 4 (round-1 baseline,
  same on v1.0.14-panel); LocalForwardsTest passed this time. DestinationsTest's call-site audit caught a first draft
  with a new `openConnection(` in ForwardApi → replaced by ForwardManager.factory; re-run of the 10 affected classes
  green. PanelCredVerifyTest 17/17. Lint panelRelease 0 errors (2 warnings on 11-22 lines).
- Signed APK `runs/app-cred-verify-all-pages-415/apk/imgamer-panel-1.0.15-panel-vc9-release.apk` sha256
  5b539ba11cf10fddcda0f6df4aeb9d3195a1e43bd9b9882c3676da53fd77ce22 (14,763,154 B; v2 + v3 + v4, cert 6a78…0367),
  .idsig 8906bdd5…, SHA256SUMS; round-1 APK cff4c66c… removed. check-apk-private `--panel` hits 0.
- Gallery http://104.145.236.29:8791/app-cred-verify-415/ — sequences 1–3 re-shot (three-field dialog mock, only
  「✓ 已认证」, failures: wrong Agent Token / API 令牌 / 客户端 ID / network, 1.0.14 upgrade without API 令牌), 4–5 kept
  from round 1; 86 DSF 1 + 7 DSF 3 shots; checks 41/41 (r2 DSF 1) + 6/6 (r2 DSF 3) + round-1 s4/s5.
- Cleanup: /root/.cache/leikwan-android-build back to signing/ + env.sh, /root/.gradle (re-made by this build), the
  worktree's app/build + .gradle, lab DB copies / paneld / dists removed.

## Release (plan 416)
- [x] RELEASED 12-13 22:01 TW as `3.0.27-fork.212` (tag → c418972b, branch maintenance/3.0.27-fork.212-app-cred-verify) with the
      coordinator nav change ecd8bf99 (App nav 主页 first, 利群汇聚 second); App private prerelease `v1.0.15-panel` → 60747be.
