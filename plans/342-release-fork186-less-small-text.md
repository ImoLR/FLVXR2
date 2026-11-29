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
- [ ] Push branch, tag 3.0.27-fork.186; branch CI + Images green; Release Latest, 10 assets, gost sha256
- [ ] Panel swap (outside 01:30–06:00 TW, other workers not mid-OTA), backup pre-fork186-*, prune to 2 newest
- [ ] After-swap checks: states identical, redeploys failed=0, logs 15 min clean, subs via CF identical, feature check read-only (admin + wings)
- [ ] Ledger 340 + 341 → 已发布 (fork.186); plans 340/341 done; memory; remove worktrees flvxx-340 / flvxx-341 / flvxx-386

## Results
- Gates: `npx tsc --noEmit` 0 errors, `npm run build` OK. eslint on the 9 changed .tsx: 0 errors in 8, forward.tsx 16 = same 16
  (jsx-a11y) as fork.185 → no new errors. Diff vs fork.185 touches no Go file.
- Read-only prod check (runs/release-fork186-less-small-text/work/prodcheck186.cjs; new dist served by front-prod.py, /api →
  prod backend, write-looking paths answered 403 — only `system/check-updates` was blocked): 28/28 ok — flow strip on
  wings 转发 + admin 隧道 (1440 / 390 / 360), no horizontal scroll, 编辑隧道 74 fits with 11 ⓘ, Leikwanhost 沪台IPLC 编辑 fits
  at 360 / 375 / 390 (dialog scrollWidth = clientWidth). Same script on current prod fork.185: 沪台IPLC dialog overflows
  (scrollWidth 362 > 326 / 341 / 356), no strip, no ⓘ — so the check sees both fixes.
