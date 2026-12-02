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
- [ ] Push branch, tag 3.0.27-fork.194, CI + Images green, Latest, 10 assets, PINNED_VERSION/REPO, gost sha256
- [ ] Wait for flow-enforce-leak-357 worker to end (no swap while it runs), no other swap/OTA in progress
- [ ] Backup + rollback dir /opt/flvx-svc/rollback/pre-fork194-*, panel swap, prune to 2 newest
- [ ] Light checks: states, redeploys, 15 min logs + runtime line, probe, subs via CF, 利群 config, light forward check
- [ ] Read-only prod UI check of 利群汇聚 (user case, 353 case, filler transparent, filler gone at top), bundle compare
- [ ] Ledger 355 → 已发布 (fork.194) + 359 note, memories, plan 355 checklist, worktree cleanup

## Status

In progress.
