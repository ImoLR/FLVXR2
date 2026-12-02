# Plan 360 — release fork.194 (plan 355, 利群汇聚 close near the bottom without a jump)

User 12-02 after the gallery /leikwan-close-bottom/: 「可以，你先发布上去吧，看看是什么样情况再说。」 → release 355 exactly as
built (ef30f746). 落地 same fix and the phone background-image finding are not approved → untouched.

Branch `maintenance/3.0.27-fork.194-leikwan-close-bottom` = fork.193 branch head 653d5796 fast-forwarded to
`feature/3.0.27-355-leikwan-close-bottom` @ ef30f746 (code 12cac4ff, fork.193 merged in e80c6ce0). Frontend only (利群汇聚 5
files), no backend change vs fork.193, no DB change, no agent OTA, App unchanged. Prod before = fork.193.

fork.194 = 355 only. Plan 359 (到落地 TCP, other session) was meant to ride fork.194 → moves to fork.195 on top of the fork.194 branch.

## Tasks

- [x] Release branch = fork.193 head fast-forwarded to 355 head (653d5796 is an ancestor, verified; prod = fork.193 verified)
- [x] Gates: npm build ok, tsc 0, eslint 0 (changed files), go vet ok, SQLite ./... 29/30 packages ok — the 1 miss = TestForwardWarmTagContract (「部分节点不在线」 node ws timing) passes 3/3 alone; backend diff vs fork.193 = 0 lines. node_modules hard-linked from the 355 worktree (same package.json)
- [x] Pre-swap read-only UI check (fork.194 local build vs fork.193 prod dist, prod API via deny-by-default proxy; work/ui194.cjs) 41/41: 355 user case 沪日 → near bottom → 福台 → bottom → back → tap 福台 again: fork.193 +130 phone / +266 desktop → fork.194 Δy 0; close pending 沪日 near bottom fork.193 +68 phone → 0; filler transparent (rgba(0,0,0,0), no image/border/shadow), only shrinks while scrolling up, page position constant, 0 at the top; 353 cases Δy 0; other pages = fork.193
- [x] Push branch, tag 3.0.27-fork.194 → 7c38417b; branch CI 46846272074 + Images 46846276016 green (frontend ~13 min, no hang), Latest, 10 assets = fork.193 set, PINNED_VERSION/REPO ok (v4 + v6 compose = fork.194), gost sha256 ok
- [x] Waited for flow-enforce-leak-357 worker to end (17:08:34 TW); no SWAP-IN-PROGRESS markers; 359 = build only, leikwan-seednet-tcs waits for this unit before any panel write
- [x] Backup + rollback dir /opt/flvx-svc/rollback/pre-fork194-20261202T091314Z (validated DB copy, .env, compose, local image tags, rollback.sh → fork.193); panel swap 17:13:15–17:13:24 TW (work/deploy-194.sh, also pulls the OLD images); prune → pre-fork194 + pre-fork193 kept (pre-pprof192 removed; fork.193 + fork.192 images kept)
- [x] Light checks: nodes 34 (31 online) / servers 12 / landing nodes 35 / forwards 64 (59/5) identical by column (Dmit T1 server revision +2 = startup re-push); 32 redeploys failed=0 (火山上海 ListServices timeout = same before); 20 min logs 0 panic / 0 error; `runtime:` rss 66→68 MB, goroutines 107–111 (fork.193 before swap 74 MB / 103–106); probe identical; subs 117/117 byte-identical via CF (last_pull restored on 9); 利群 tables: only in/out_flow, host counters/report, host_state data; 6-forward light check (90, 625, 627, 616, 659, 78) = before (forward 78 diagnose 0/3 before and after, RTT from 百度云广州 same)
- [x] Read-only prod UI check (container dist vs fork.193 dist, prod API via deny-by-default proxy, old/new back to back; work/ui194.cjs) 41/41: 355 user case Δy 0 phone + desktop (fork.193 +130 / +266), close pending 沪日 Δy 0 (fork.193 +68 phone), filler transparent, shrinks only, 0 at the top, page position constant; 353 cases Δy 0; 转发 / 隧道 / 落地 / 订阅 / 节点 + wings 利群 = fork.193; 0 page errors. Bundle compare (hash-normalised): only leikwan.js differs (+ site.js version string). App mode not drivable on prod (no bridge)
- [x] Ledger 355 → 已发布 (fork.194) + 359 row (→ fork.195 on the fork.194 branch), memories, plan 355 checklist, worktree cleanup

## Status

DONE 12-02 17:13 TW: prod = 3.0.27-fork.194. Rollback: /opt/flvx-svc/rollback/pre-fork194-20261202T091314Z/rollback.sh (→ fork.193, image swap, no DB).
Next free fork = 195 (plan 359), next free plan = 362 (361 = leikwan-seednet-tcs ops).
