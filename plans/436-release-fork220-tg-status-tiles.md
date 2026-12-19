# 436 — Release fork.220: plan 435 TG 我的状态 tiles (r1–r3) + node region data change

Task `release-fork220-435` (Claude high, coordinator c7b19c62; owner OK 12-19 「435 那个 TG 没什么问题，你直接发布就可以了」).
Panel only, **frontend only** (TG Mini App pages), **no agent OTA, no App release, no schema change**, no install-script / compose / CI change.
Plan 434 (protocol notes + dual entry) does **not** ship — owner wants it redesigned.

## Composition
- Branch `maintenance/3.0.27-fork.220-tg-status-tiles` = `feature/3.0.27-435-tg-status-tiles` @ 67379002 (on tag `3.0.27-fork.219`)
  + merge of `feature/3.0.27-431-leikwan-phone-backup-via-entry` docs (f55197b8, plan 433 complete) + this doc. Tag `3.0.27-fork.220` on its head.

## Checklist
- [x] fork.219 still prod, no newer tag; diff vs fork.219 = vite-frontend/src/{components/tg,pages/tg-*,styles/globals.css} + plans only
- [x] Gates: tsc 0, eslint 0 on changed files, `npm run build` ok, go vet unchanged (no backend diff)
- [ ] CI Build Check green on the branch
- [ ] Tag `3.0.27-fork.220`, Images + release green, Latest, same asset set, compose/scripts pin fork.220
- [ ] Pre-swap baseline: agents online, subs bytes, 5 busiest forwards diagnose
- [ ] Prod backup + rollback dir pre-fork220-* (→ fork.219), prune to one per kind
- [ ] Swap (compose image sed + .env FLUX_VERSION only)
- [ ] Checks: agents online before = after; subs identical; logs 15 min 0 panic; prod TG Mini App screenshots (imolr) → gallery :8791/tg-status-435/ 「生产 · fork.220」
- [ ] Node region (owner 12-19 「地区按最终落地的地区显示」): 53 → JP, 54 → HK, 67 → JP (if not already) via normal node edit; before/after rows; no agent reload; 探针 flags
- [ ] Memories updated (fork-release-and-deploy, tg-miniapp-panel, open-items-1219, nobrand-iplc-nodes)
- [ ] Plan marked complete

## Results
- Gates (`runs/release-fork220-435/work/`): tsc 0, eslint 0 on the 8 changed .ts/.tsx files, `npm run build` ok;
  `git diff 3.0.27-fork.219 -- go-backend go-gost` empty → go vet / Go tests unchanged vs fork.219 (backend image rebuilt from the same code).
