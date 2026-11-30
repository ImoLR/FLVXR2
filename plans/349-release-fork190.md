# Plan 349 — release fork.190 (plan 348 我的节点 服务器样式, version C)

User 11-30 TW (gallery 「第二轮」 A / B / C): 「可以，这个 C 没什么问题。你安排一下发布吧。」
C = A (fork.188 green server look, thick open-left bar removed, thin server outline kept, 「以下服务器还没有节点」 text + line
removed) + outermost 地区 / 用户 frame 3 px in the same colour. 「以下服务器没有用户节点 · N 台」 (全部用户) kept as built.

Branch `maintenance/3.0.27-fork.190-my-nodes-flat` = fork.189 branch a6e5d7f9 + merge of
`feature/3.0.27-348-my-nodes-server-flat` @ dc86e9a7 (`OUTER_FRAME = "thick"`). Frontend only (landing.tsx + globals.css),
no backend change, no DB change, no agent OTA. Prod before = fork.189.

## Tasks

- [x] 348 branch: `OUTER_FRAME = "thick"` default (dc86e9a7), pushed
- [x] Release branch from fork.189 head + merge 348 (no conflict)
- [x] Gates: npm build + tsc + eslint (changed files), go vet + SQLite ./... — vet ok, SQLite 30/30 ok, build ok, tsc 0, eslint 0
- [x] Built frontend = r3 C shots (same build, runtime attribute → code default) — bundle carries `thick`; pre-swap read-only check (local dist vs fork.189 dist on prod API) 93/93
- [x] Push branch, tag 3.0.27-fork.190 (→ 0ebfd379), branch CI 46371317383 + Images 46372114588 green (frontend ~12 min, no hang), Latest, 10 assets = fork.189 set, PINNED_VERSION/REPO ok, gost sha256 ok
- [x] Backup + rollback dir /opt/flvx-svc/rollback/pre-fork190-20261130T072814Z (→ fork.189), panel swap 15:28:14–15:28:52 TW, prune → pre-fork189 + pre-fork190 kept (pre-fork188 + fork.187 images removed)
- [x] Light checks: nodes 33 (31 online) / servers 11 / landing nodes 35 / forwards 64 (59/5) identical (Boil Hinet 158 landing server back online + NexKR / 马年 revision +2 = startup re-push); 31 redeploys failed=0; 15 min logs 0 panic / 0 error; probe identical; subs 117/117 byte-identical via CF (last_pull restored on 9); 利群 config rows identical (only host / host_state / rule counters / usage snapshot); 6-forward light check = before (vmsilo 沪日首发 aws-hk connect median once 467 ms → recheck 197 ms = before 196; in-tunnel diagnose 32–34 ms unchanged)
- [x] Read-only prod UI check (container dist vs fork.189 dist, both on prod API via deny-by-default proxy): 93/93 — frame thick 3 px x4 same colour, padding 2.5 px; open server no left bar, thin outline + green header = fork.189; connector lines; no 「以下服务器还没有节点」; 「以下服务器没有用户节点」 unchanged; accordion = fork.189; wings no frame, same servers; no overflow 360/390/1440; 转发 / 隧道 / 服务器 / 利群汇聚 text + DOM = fork.189; 0 page errors
- [x] Ledger 348 → 已发布, memories, worktree cleanup

## Status

DONE 11-30 15:28 TW: prod = 3.0.27-fork.190. Rollback: /opt/flvx-svc/rollback/pre-fork190-20261130T072814Z/rollback.sh (→ fork.189, image swap, no DB).
Next free fork = 191, next free plan = 350.
