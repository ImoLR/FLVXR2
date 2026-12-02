# Plan 363 — release fork.195 (plan 359, 利群「到落地」= 全程 + max(0, 落地 TCP − 端内))

User 12-02 evening after the gallery /leikwan-land-tcp/: 「可以发布的。」 → release 359 exactly as built (613ec2d0,
code 900e3898). The known 福台 relay-exit −5 ms limitation is accepted as is.

Branch `maintenance/3.0.27-fork.195-leikwan-land-tcp` = fork.194 branch head 3a41b6b8 fast-forwarded to
`feature/3.0.27-359-leikwan-land-tcp` @ 613ec2d0 (fork.194 merged in 391658b6). vs fork.194 only 359's 12 files
(backend leikwan_land / leikwan_rule_latency / leikwan_line / leikwan_diag + tests, frontend rule-latency / diagnose-modal /
api leikwan-line, plan 359). No DB change expected, no agent OTA, App unchanged. Prod before = fork.194.

Plan number: 361 = leikwan-seednet-tcs ops, 362 = ken-to-flvx ops → this release doc = 363.

## Tasks

- [x] Release branch = fork.194 head 3a41b6b8 fast-forwarded to 359 head 613ec2d0 (prod .env = fork.194, fork.194 branch has no new commits; worktree flvxx-195, node_modules hard-linked from flvxx-359 — same package.json)
- [x] Gates: npm build ok, tsc 0, eslint 0 (changed files), go vet ok, SQLite ./... 29/30 packages — the 1 miss = tests/contract TestForwardWarmTagContract (「部分节点不在线」 node ws timing, same flake as fork.194) passes 3/3 alone; handler 利群 tests (LeiKwan|RuleLatency|Landing.*Peer) with -race ok, 0 races
- [x] No AutoMigrate / model / store diff vs fork.194 (diff touches only handler + frontend files) → no DB change
- [x] Push branch, tag 3.0.27-fork.195 → c251b591; branch CI 46863568091 + Images 46863572817 green (frontend ~13 min, no hang), Latest, 10 assets = fork.194 set, PINNED_VERSION/REPO ok (v4 + v6 compose = fork.195), gost sha256 ok
- [x] Coordination: only this worker unit running, no SWAP-IN-PROGRESS markers, ken-to-flvx (362) idle, prod API log showed only user reads before the swap
- [x] Backup + rollback dir /opt/flvx-svc/rollback/pre-fork195-20261202T105440Z (validated DB copy, .env, compose, local image tags, rollback.sh → fork.194); swap 18:54:40–18:54:48 TW (work/deploy-195.sh, pulls OLD images too); prune → pre-fork195 + pre-fork194 kept (pre-fork193 dir + tags and ghcr fork.192 images removed)
- [x] Light checks: nodes 34 (31 online) / servers 12 / landing nodes 38 / forwards 64 (59/5) identical by column (PQS TW server revision +2 = startup re-push); 33 redeploys failed=0 (火山上海 ListServices timeout = before); 20 min logs 0 panic, 0 `[leikwan-land]` lines; `runtime:` rss 96→97 MB, goroutines 115→107 (fork.194 before 70 MB / 106); probe identical once the external probe agents reconnected (~1 min); subs 130/130 via CF byte-identical except sub 27 (利群汇聚, admin) = the user's own sub/update at 18:58:02 / 18:59:37 / 19:00:24 TW (entry 手机本地 → 主入口), last_pull restored on 10 (sub 27 / 32 pulled again later by real clients); 利群 tables: only in/out_flow + host counters/report; 6-forward light check (90, 625, 627, 616, 659, 78) = before
- [x] 359 checks: all 7 利群 rows show 到落地 by +6 min (广港 11–12, 沪日 63, 广台 Hinet 26–27, 广台 Seednet 25, 福台 Hinet 27–33, 福台 Seednet 27–29 (Tcscloud Seednet landing), 京德 161 on exit 38.57 = 全程 161 + 0 — 259.5 right before the swap); landAge 30–40 s every sample (LandingPeerRtt each minute), 0 backend `[leikwan-land]` errors; exit ICMP echo gone (/proc/net/snmp OutEchos per 125 s: Tcscloud Seednet 2→0, Bestvm DE 4→0); 诊断 京德 「出口 IP ping 112.5 ms（参考，不代表实际延迟）」 + 「落地机上利群连接 112.4 ms − 端内 117.2 ms」. A row briefly shows no tag when its 专线 has no 端内/全程 reading (福台 Hinet once, 沪日 once) — by design. 京德 exit 154.56 not seen during the check window
- [x] Read-only prod UI check (container dist + prod API via deny-by-default proxy, work/ui195.cjs, each 专线 opened): phone 390 @125 % + desktop 1440 — 7/7 到落地 tags, every title 「… + 出口 → 落地 X ms（落地机上利群连接 C ms − 端内 E ms，每分钟）」, phone ⓘ same text, 0 page errors (the script's own "< 160" check flagged 京德 161 = its UDP 全程 alone). App mode not drivable on prod (no bridge)
- [x] Ledger 359 → 已发布 (fork.195) + header, memories (fork-release-and-deploy, leikwan-rule-latency, MEMORY.md), plan 359 status, worktrees flvxx-359 + flvxx-195 removed

## Status

DONE 12-02 18:54 TW: prod = 3.0.27-fork.195. Rollback: /opt/flvx-svc/rollback/pre-fork195-20261202T105440Z/rollback.sh (→ fork.194, image swap, no DB).
Next free fork = 196, next free plan = 364.
