# Plan 354 — release fork.192 (plan 353, 利群汇聚 deferred collapse, option C)

User 11-30 ~23:xx TW after the gallery /leikwan-accordion-defer/: 「感觉好像没什么问题，发布吧。」 → release 353 exactly as
built (option C, `LK_CLOSE_PENDING_ON_SCROLL_STOP = true`). 落地 same fix still not answered → 落地 unchanged.

Branch `maintenance/3.0.27-fork.192-leikwan-defer` = fork.191 branch head 0b51801b fast-forwarded to
`feature/3.0.27-353-leikwan-accordion-defer` @ 9f49a504 (code b521000e). Frontend only (利群汇聚 5 files + new
lk-accordion.ts), no backend change, no DB change, no agent OTA, App unchanged. Prod before = fork.191.

## Tasks

- [x] Release branch = fork.191 head fast-forwarded to 353 head (0b51801b is an ancestor, verified; prod = fork.191 verified)
- [x] Gates: npm build ok, tsc 0, eslint 0 (changed files), go vet ok, SQLite ./... 30/30 packages ok (backend = fork.191). node_modules hard-linked from the 353 worktree (same package.json)
- [x] Push branch, tag 3.0.27-fork.192 (→ 3a50d9fb), branch CI 46447033261 + Images 46447035826 green (frontend ~17 min, no hang), Latest, 10 assets = fork.191 set, PINNED_VERSION/REPO ok, gost sha256 ok, v6 compose = fork.191 asset except the tag
- [x] Backup + rollback dir /opt/flvx-svc/rollback/pre-fork192-20261130T152745Z (→ fork.191), panel swap 23:27:46–23:28:23 TW (work/deploy-192.sh), prune → pre-fork191 + pre-fork192 kept (pre-fork190 + fork.189 images removed)
- [x] Light checks: nodes 33 (31 online) / servers 11 / landing nodes 35 / forwards 65 (60/5) identical (Boil Hinet 158 landing server online flag flaps; Tcscloud Seednet revision +2 = startup re-push); 32 redeploys failed=0; 15 min logs 0 panic / 0 error; probe identical (first read 33/38, re-read 38); subs 117/117 byte-identical via CF (last_pull restored on 9); 利群 config identical (rule in/out_flow, host counters/report, host_state, usage snapshot only); 6-forward light check = before (2 one-off diagnose spikes on Dmit Echo / vmsilo 沪美, re-measured 4× = baseline; Mkcloud 沪日ixp 440 forward 78 diagnose 0/3 before and after, RTT from 百度云广州 same)
- [x] Read-only prod UI check (container dist vs fork.191 dist, prod API via deny-by-default proxy, old/new back to back; work/ui192.cjs) 35/35: user case 沪日 open → near bottom → tap 福台 Δy 0 phone + desktop (fork.191: −46 / −167; 沪日 stays open as pending), room case 广台 open → 福台 Δy 0 and 广台 closed, nothing-open tap Δy 0; one 「专线」 button, picker / chips / 授权 row = fork.191; 转发 / 隧道 / 落地 / 订阅 / 服务器 + wings 利群 = fork.191; 0 page errors. Bundle compare: only leikwan.js differs (+ site.js version string). App mode not drivable on prod (no bridge)
- [x] Ledger 353 → 已发布 (fork.192), memories, plan 353 checklist, worktree cleanup

## Status

DONE 11-30 23:28 TW: prod = 3.0.27-fork.192. Rollback: /opt/flvx-svc/rollback/pre-fork192-20261130T152745Z/rollback.sh (→ fork.191, image swap, no DB).
Next free fork = 193, next free plan = 355.
