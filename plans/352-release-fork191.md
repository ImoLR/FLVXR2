# Plan 352 — release fork.191 (plans 350 + 351, 利群汇聚)

User 11-30 evening TW after both galleries (/leikwan-chips-entry/ and /leikwan-accordion-line/):
「可以发布试一下吧，发布吧。然后我让我朋友试一试。」 → release 350 + 351 exactly as built. The open 351 questions
(落地 page same fix? clamp case near the top OK?) were not answered → no change, 落地 stays as is.

Branch `maintenance/3.0.27-fork.191-leikwan-350-351` = fork.190 branch head 13d3599b fast-forwarded to
`feature/3.0.27-351-leikwan-accordion-line` @ 3a94db5b (350 @ bfedd2d8 + 351). Frontend only, no backend change,
no DB change, no agent OTA, App 1.0.11-panel unchanged. Prod before = fork.190.

## Tasks

- [x] Release branch = fork.190 head fast-forwarded to 351 head (13d3599b is an ancestor, verified)
- [x] Gates: npm build ok, tsc 0, eslint 0 (changed files), go vet ok, SQLite ./... 29/30 — only TestRuleAlertsEndToEnd (known flake; 3/3 alone; backend code = fork.190). Worktree has no package-lock → `npm install --legacy-peer-deps`
- [x] Push branch, tag 3.0.27-fork.191 (→ 4529cfca), branch CI 46419278340 + Images 46423118396 green (frontend ~10 min, no hang), Latest, 10 assets = fork.190 set, PINNED_VERSION/REPO ok, gost sha256 ok
- [x] Backup + rollback dir /opt/flvx-svc/rollback/pre-fork191-20261130T130513Z (→ fork.190), panel swap 21:05:14–21:05:51 TW, prune → pre-fork190 + pre-fork191 kept (pre-fork189 + fork.188 images removed)
- [x] Light checks: nodes 33 (31 online) / servers 11 / landing nodes 35 / forwards 64 (59/5) identical (Boil Hinet 158 landing server online flag flaps; AWS HK revision +2 = startup re-push); 31 redeploys failed=0; 15 min logs 0 panic / 0 error; probe identical (first read 33/38, re-read 38); subs 117/117 byte-identical via CF (last_pull restored on 9); 利群 config identical (host / host_state / rule counters / usage snapshot only); 6-forward light check = before
- [x] Read-only prod UI check (container dist vs fork.190 dist, prod API via deny-by-default proxy; work/ui191.cjs) 44/46 + /landing re-checked interleaved = identical (misses = Boil Hinet 158 「离线 1」 flipping between runs). 授权 row = 换主入口 + 取消授权 (修改 gone); one 「专线」 + picker 新建 + 5 lines; 0 编辑专线; 换主入口 dropdown 4/4 entries visible (fork.190: 3/4), 390×430 shows 「下面还有 1 个入口」; tap Δy 0 px phone + desktop (fork.190 glided 173–435 px); 蓝 人和账号 chips; 转发 / 隧道 / 落地 / 订阅 / 服务器 = fork.190; 0 page errors. App mode not drivable on prod (no bridge) → 4-cards check left to the phone
- [x] Ledger 350 + 351 → 已发布 (fork.191), memories, plans 350/351 checklists, worktree cleanup

## Status

DONE 11-30 21:05 TW: prod = 3.0.27-fork.191. Rollback: /opt/flvx-svc/rollback/pre-fork191-20261130T130513Z/rollback.sh (→ fork.190, image swap, no DB).
Next free fork = 192, next free plan = 353.
