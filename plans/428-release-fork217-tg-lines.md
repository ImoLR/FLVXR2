# 428 — Release fork.217 (COMPLETE 12-18 19:05 TW): plan 427 (TG 线路状态 出口→落地 延迟 + 方案 B 嵌套卡片) + centred section titles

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
- [x] Tweak: centred, bigger section titles (frontend only)
- [x] Gates: tsc, eslint (changed files), build; go vet; SQLite go test; PG handler / repo / contract
- [x] Push branch, CI Build Check green
- [x] Lab on a prod copy: after-shots 390 px light + dark (DSF 1) → gallery 「最终 · 标题居中」; copy deleted
- [x] Prod-copy check fork.216 vs fork.217 (unshare -n): subs identical, API identical except /tg/lines, schema diff none
- [x] Tag `3.0.27-fork.217`, Images + release green, assets = fork.216 set, PINNED/REPO ok
- [x] Prod backup + rollback dir pre-fork217-* (→ fork.216), prune to one per kind
- [x] Swap (compose image sed + .env FLUX_VERSION only)
- [x] Panel check: 5 busiest forwards diagnose before = after, agents online, subs byte-identical, logs 15 min 0 panic, pages load, path-latency round + 规则最优 counters same
- [x] TG /tg/lines as owner via web route, prod screenshot 390 px → gallery `prod/`
- [x] Plan 427 release items ticked; RELEASE-LEDGER row; memories updated
- [x] Plan marked complete

## Results
- Tweak commit a6d29c25. Gates (head a6d29c25): go vet 0; SQLite `go test ./...` all ok except the known flake
  `TestLandingRateTrackerMemoryFootprint` (heap-delta underflow; passes alone 3/3); PG handler 460 s / repo 542 s /
  contract 717 s ok; tsc 0; eslint 0 on the 3 changed files; vite build ok. CI Build Check 50272050139 green.
- Lab (fresh read-only prod copy 10:03 UTC, unshare -n, branch backend + lab seed, fork.217 UI): checks 4/4 — the 3
  section titles are 16 px / 600, title + ⓘ group centred in the card (offset 0 px; the title itself sits ~12 px left of
  centre because ⓘ is centred with it), page-header pill still 14 px. Shots at the top of
  http://104.145.236.29:8791/tg-lines-427/ 「最终 · 标题居中」 (usb2 + usb, 390 px light / dark, DSF 1). Copy + lab secrets deleted.
- Tag `3.0.27-fork.217` → d09c7c3c. Images 50277036377 green, CI 50277031922 green; release Latest, not prerelease,
  10 assets = fork.216 set, compose images `ghcr.io/imolr/flvxr2-svc-*:3.0.27-fork.217`, PINNED_VERSION + REPO ImoLR/FLVXR2
  in both scripts, gost-amd64 sha256 OK.
- Prod-copy (copy 10:45 UTC, unshare -n, released fork.216 vs fork.217 paneld binaries from the images): subs 120/120
  identical; API 152 same + 13 diffs all `bestPick.updatedAt`; tg/lines 27/27 code 0; schema none (content diffs only
  node.updated_time / user_subscription.last_pull_at = runtime writes). Copy deleted.
- Swap 18:46:32–18:46:40 TW (compose image sed + .env FLUX_VERSION). Rollback
  `/opt/flvx-svc/rollback/pre-fork217-20261218T104632Z/rollback.sh` (→ fork.216); prune KEEP=1 removed pre-fork216 + fork.215 images.
- After swap: 33/35 online (火山 2 as before); node / landing / forward states identical except Boil HKT 99u
  landing revision 180 → 182 at panel restart (same as at earlier swaps); 5 busiest forwards diagnose 3/3 each, ms same
  (#90 26.5/26.5, #717 27.7/27.6, #835 45.2/46.3, #798 45.7/44.6, #156 32.8/31.0); subs via Cloudflare 196/196
  byte-identical, last_pull restored on 15 subs; pages 主页 / 用户 / 落地 / 监控 load (pc + h5), 0 page errors, only the
  known `config/get 配置不存在`; path-latency round 40 nodes / 29 pairs, 规则最优 26 picks all applied = before.
- **Not from this release:** the 18 auto-off 规则最优 rules were turned back on via the admin-only
  `/forward/rule-best-reenable` endpoint between 18:38 TW (baseline: 18 off) and 18:46:32 TW (pre-swap backup: 0 off).
  That endpoint is the only code path that clears target + time; none of this task's scripts call it, and no Claude session
  wrote prod in that window → most likely the owner in 转发 → 「重新开启」. Effect: withTarget 8 → 18 (more exit→落地 numbers).
- Prod TG: /tg/lines as imolr via the web route (signed initData, no bot message): 200, B + centred titles, 7 lines with
  ms; shot http://104.145.236.29:8791/tg-lines-427/prod/lines-imolr.png (gallery 「生产 · fork.217」).
- Logs 15 min after the swap (18:46–19:02 TW): 0 panic, 0 HTTP 5xx, all agent reconnect redeploys failed=0; only the
  pre-existing 「landing reality server=7 daily probe failed」 line. RELEASE-LEDGER row + memories updated.
