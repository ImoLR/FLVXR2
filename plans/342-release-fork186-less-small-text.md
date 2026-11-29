# 342 — Release fork.186: plan 341 (少一点小字) + plan 340 (DDNS IP 换行)

Panel only, frontend only. No Go change, no DB change, no agent OTA.
User approved 11-29 ~19:50 TW after gallery /less-small-text/: 「可以，没问题。这个你安排一下发布就可以了」.
Plan 339 (my-nodes-v3) is NOT in this release; it goes out later as fork.187 on top of this branch.

- Base: `maintenance/3.0.27-fork.185-my-nodes-v2` @ 20591a00 (tag 3.0.27-fork.185 → 46aba339 + docs).
- Branch: `maintenance/3.0.27-fork.186-less-small-text`.
- Merged: `feature/3.0.27-341-less-small-text` @ a274a278 (fast-forward), `feature/3.0.27-340-ddns-ip-wrap` @ 8b0e8542 (merge bfe53abb, no conflict).

## Checklist
- [x] Worktree + branch from fork.185 branch head, merge 341 + 340 (no conflicts; diff touches no Go)
- [x] Gates: tsc + build; eslint changed files (no new errors vs fork.185)
- [x] Built dist vs read-only prod data: 转发 (wings), 编辑隧道 74 (admin), 沪台IPLC edit dialog 360/375/390 px no overflow
- [x] Push branch, tag 3.0.27-fork.186; branch CI + Images green; Release Latest, 10 assets, gost sha256
- [x] Panel swap (outside 01:30–06:00 TW, other workers not mid-OTA), backup pre-fork186-*, prune to 2 newest
- [x] After-swap checks: states identical, redeploys failed=0, logs 15 min clean, subs via CF identical, feature check read-only (admin + wings)
- [x] Ledger 340 + 341 → 已发布 (fork.186); plans 340/341 done; memory; remove worktrees flvxx-340 / flvxx-341 / flvxx-386

## Results
- Gates: `npx tsc --noEmit` 0 errors, `npm run build` OK. eslint on the 9 changed .tsx: 0 errors in 8, forward.tsx 16 = same 16
  (jsx-a11y) as fork.185 → no new errors. Diff vs fork.185 touches no Go file.
- Read-only prod check (runs/release-fork186-less-small-text/work/prodcheck186.cjs; new dist served by front-prod.py, /api →
  prod backend, write-looking paths answered 403 — only `system/check-updates` was blocked): 28/28 ok — flow strip on
  wings 转发 + admin 隧道 (1440 / 390 / 360), no horizontal scroll, 编辑隧道 74 fits with 11 ⓘ, Leikwanhost 沪台IPLC 编辑 fits
  at 360 / 375 / 390 (dialog scrollWidth = clientWidth). Same script on current prod fork.185: 沪台IPLC dialog overflows
  (scrollWidth 362 > 326 / 341 / 356), no strip, no ⓘ — so the check sees both fixes.
- Release: tag 3.0.27-fork.186 → a19757c4 (19:58 TW). Branch CI 46259859270 green; Images 46259860504 green (frontend job
  12 min, no hang); Release created, Latest, 10 assets (same names as fork.185), gost amd64/arm64 sha256 match.
- Panel swap 11-29 20:37:13–20:37:20 TW (work/deploy-186.sh). Both live workers were in sleep loops (landing-scan-flood-r2
  between re-samples — its 20:13–20:23 re-sample was left to finish first; public-ip-whoami waiting for 11-30); last OTA 17:17 TW.
  Rollback: /opt/flvx-svc/rollback/pre-fork186-20261129T123713Z/rollback.sh (→ fork.185, no DB change). Pruned to 2 newest
  (pre-fork185 + pre-fork186; pre-fork184 + fork.182 images removed).
- After checks: nodes 33 (31 online) / 11 servers / 42 landing nodes / 79 forwards identical; only diff Boil HKT 99u revision
  64 → 66 (startup re-push, seen on every swap). Column diff pre-swap DB backup vs now: only heartbeat / traffic counters
  (利群 host report + rule flows, landing_node counters, node reported_ip_history). 31 redeploys, failed=0, all unchanged.
  Probe identical (5 nodes reappeared a few seconds after start). Subs via Cloudflare 117/117 byte-identical (last_pull
  restored on 9 subs). 6 busiest forwards: same as before; #660 (ns-windy, Dmit Echo → US) target jitter 0.9 ms–5.4 s
  both before and after (diag 2/3 after; entry RTT unchanged), clot88 #78 target unreachable before and after. Logs 15 min:
  0 panic; only 火山上海 timeouts (offline before and after). Prod UI (live fork.186, read-only): 28/28 + ⓘ 9/9.
