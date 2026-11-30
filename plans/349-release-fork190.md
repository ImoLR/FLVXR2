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
- [ ] Gates: npm build + tsc + eslint (changed files), go vet + SQLite ./...
- [ ] Built frontend = r3 C shots (same build, runtime attribute → code default) — check the bundle carries `thick`
- [ ] Push branch, tag 3.0.27-fork.190, CI + Images green, Latest, 10 assets, gost sha256
- [ ] Backup + rollback dir pre-fork190-*, panel swap, prune to 2 newest
- [ ] Light checks: nodes / landing / forwards / 利群 state, redeploys failed=0, 15 min logs, subs via CF
- [ ] Read-only prod UI check (imolr 只看我的 + 全部用户, wings; 390 / 360 / desktop; light + dark)
- [ ] Ledger 348 → 已发布, memories, worktree cleanup
