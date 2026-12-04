# 390 — 手机本地 四个小方块：光圈从左上开始 + 更明显；商家账号卡片「已连接 → 我知道了」 (BUILD ONLY)

Branch `feature/3.0.27-390-phone-cards-ring-cred` from tag `3.0.27-fork.203`
(branch `maintenance/3.0.27-fork.203-probe-restore-compact` @ 97fc534c),
worktree `flvxx-390`. Frontend only (App-only view: 利群汇聚 → 入口机 → 手机本地);
no backend / DB / agent / OTA, no Android App change. Release later as fork.204
together with 389 after the user OKs the screens.

User 12-04 evening (App 1.0.11-panel on prod fork.203):
1. The ring skips ✓ cards (电池 无限制 + 账号 saved), so it starts on 左下
   127.0.0.1 and the two top cards never get one → start on 左上 电池 and go
   through the cards in order; make it more visible.
2. 商家账号 card opens the App's dialog (保存 / 取消) and can never be put
   away → like the battery card: a sheet with the live connection status;
   已连接 → 「我知道了」 → shatter; first run 填写 → 保存 → App connects by
   itself → 已连接 + 我知道了 (button changes by itself).

## Tasks
- [x] A. ring order: first shown card (电池, 商家账号, 127.0.0.1, 分应用代理) not
      tapped in this view — ✓ no longer skips; never while a sheet is open /
      cards leave / reflow; nothing stored (`phone-cards.tsx` `ringOn`)
- [x] B. `OnboardingRing` opt-in `strong` variant (phone cards only): 3 px band,
      deeper amber (#f08c00 light / #fcc419 dark) at 45 %, 1 px outline + soft
      glow (static box-shadow), endless 1.8 s lap at constant opacity (transform
      only), paused off-screen (one IntersectionObserver, strong ring only); no
      15 s cut (the cards move it); reduced motion = band 85 % + glow, no comet.
      Plain ring computed style identical to fork.203 (lab check, light + dark)
- [x] C. 商家账号 card: chip 未填 / 未连接 (amber ⚠) / 连接中 (blue spinner) /
      已连接 (green ✓), face 「商家账号」 once connected; tap → sheet `cred`:
      未填 → 填写账号 → App dialog → saved → the connect bar's own `doConnect`
      (passed down, not duplicated) → 连接中 · stage (no 「未连接」 flash: a
      fresh save / our connect call count as 连接中 until the App's next state,
      ≤ 6 s) → 已连接 + 我知道了 by itself → shatter (`leave(key, 200)`);
      idle / failed → 修改 + 连接 (account error → 「修改账号」 warning colour);
      连接中 → 修改 + disabled 连接中…; 修改 while running → no reconnect +
      「新账号在下次连接时生效」. `editCredentials` in phone-setup now returns the
      real `saved` flag (the quick-fix sheet keeps 「saved or already set」)
- [x] App 1.0.9 / 1.0.10 / 1.0.11-panel bridge checked read-only (tags in
      runs/app-1011/android-wt): `editCredentials` → `{saved}` (reply before the
      state push), `connect` with no account → `credentials` error + its own
      dialog, failure = `failed` + `error` 「认证或授权失败：…」 (no errorCode
      sent) → no App change
- [x] bridge doc `vite-frontend/docs/panel-app-bridge.md`: one note on how the
      商家账号 sheet uses `editCredentials` + `connect` (no contract change)
- [x] gates: tsc 0, eslint 0 errors / 0 warnings on the 3 changed tsx files,
      npm build ok (node_modules hard-linked from flvxx-389, same package.json)
- [x] lab on a COPY of the prod DB (python sqlite backup, read-only) + prod
      paneld (fork.203 = branch backend) + fork.203 dist vs branch dist,
      `unshare -n`, mock App 1.0.11-panel (`runs/phone-cards-ring-cred-390/lab`):
      sequences 1–4 + web check, light + dark, DSF 1 (+ DSF 3 set) — checks
      84/84 (DSF 1) + 27/27 (DSF 3)
- [x] gallery `/root/mmwx-preview/phone-cards-390/` →
      http://104.145.236.29:8791/phone-cards-390/ (简体中文 captions, WebM of the
      ring moving card to card, ring A built / B lab-only)
- [x] push branch, CI green (47329565476 on fbaccb97: frontend / backend /
      agent / PG contract all success); lab DB copy + jwt secret + paneld +
      dist copies deleted (scripts kept in runs/phone-cards-ring-cred-390/lab)
- [x] release with 389 as fork.204 after the user OKs the screens (not here) — user OK 12-04 eve (ring A); RELEASED 3.0.27-fork.204 (plan 391), prod swap 12-04 21:13:46–21:13:53 TW

## Notes
- From the 商家账号 sheet the account save connects even when the battery is
  not 「无限制」 (the App allows a manual connect; the battery card keeps its ⚠
  and the ring starts on it) — the connect bar's quick-fix sheet is not shown
  on top of the open sheet.
- 连接中 is blue on this card only (brief); the connect bar / status keep
  amber for 连接中 as before.
