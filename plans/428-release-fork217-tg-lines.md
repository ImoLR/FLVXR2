# 428 — Release fork.217: plan 427 (TG 线路状态 出口→落地 延迟 + 方案 B 嵌套卡片) + centred section titles

Task `release-fork217-427` (Claude high, coordinator 5e3d53ab). Owner 12-18 after the 427 gallery: **use B**
(nested cards), keep design A on GitHub, one tweak (section titles 线路 / 我的节点 / 服务器 centred + a bit bigger),
then release without another look (「基本上就没什么问题了，就可以发布了」). Panel only, no agent OTA, no schema change.

## Composition
- Base: `feature/3.0.27-427-tg-lines-exit-latency` @ 99ea17c7 (= tag 3.0.27-fork.216 + e83cf502 backend + 23c216e5 frontend B + plan doc).
- Tweak (this plan): `TitlePill` gets `size="lg"` (text-sm → text-base, icon 16 → 18 px, px-3); the three section header
  rows on /tg/lines become `justify-center` so title + ⓘ are centred together. Those rows have no counts / right-side
  controls, so nothing else had to move. 我的状态 / page header pills keep size "md".
- Branch `maintenance/3.0.27-fork.217-tg-lines-exit-latency`.
- **Design A archived:** branch `archive/427-tg-lines-design-A` + annotated tag `archive-427-design-A` → e83cf502
  (latency fix + the fork.216 one-card look; `git diff 3.0.27-fork.216 e83cf502 -- vite-frontend` is empty).
  Message 「TG 线路状态 设计 A（一张卡片+细线分行），owner 12-18 选用 B，A 保留备查」.
- Not done (owner decides separately): re-enabling 规则最优 on the 18 auto-off rules.

## Checklist
- [x] Archive branch + tag for design A pushed (verified: backend fix in, frontend = fork.216)
- [ ] Tweak: centred, bigger section titles (frontend only)
- [ ] Gates: tsc, eslint (changed files), build; go vet; SQLite go test; PG handler / repo / contract
- [ ] Push branch, CI Build Check green
- [ ] Lab on a prod copy: after-shots 390 px light + dark (DSF 1) → gallery 「最终 · 标题居中」; copy deleted
- [ ] Prod-copy check fork.216 vs fork.217 (unshare -n): subs identical, API identical except /tg/lines, schema diff none
- [ ] Tag `3.0.27-fork.217`, Images + release green, assets = fork.216 set, PINNED/REPO ok
- [ ] Prod backup + rollback dir pre-fork217-* (→ fork.216), prune to one per kind
- [ ] Swap (compose image sed + .env FLUX_VERSION only)
- [ ] Panel check: 5 busiest forwards diagnose before = after, agents online, subs byte-identical, logs 15 min 0 panic, pages load, path-latency round + 规则最优 counters same
- [ ] TG /tg/lines as owner via web route, prod screenshot 390 px → gallery `prod/`
- [ ] Plan 427 release items ticked; RELEASE-LEDGER row; memories updated
- [ ] Plan marked complete

## Results
