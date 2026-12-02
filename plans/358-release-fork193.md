# Plan 358 — release fork.193 (plan 357, flow enforcement pile-up fix)

User 12-02 ~15:10 TW: memory keeps climbing, fix it fast. Root cause + fix: plan 357.

Branch `maintenance/3.0.27-fork.193-flow-enforce` = fork.192 branch head 296ec333 + plan 357 (backend only).
No frontend change (image rebuilt for the version string), no DB change, no agent OTA (go-gost unchanged).
Prod before = fork.192 source + pprof debug image (`local/flvxx-backend:fork192-pprof` via `/opt/flvx-svc/debug-pprof.yml`,
coordinator 12-02 15:16 TW). Fork number: plan 355 (利群 close-near-bottom) moves to fork.194 and must be rebased on fork.193.

## Tasks

- [x] Gates: go vet ok, SQLite `go test ./...` 30/30 packages ok (no failures), new plan 357 tests ok (+ -race)
- [ ] Push branch, tag 3.0.27-fork.193, branch CI + Images green, Latest, 10 assets = fork.192 set, PINNED_VERSION/REPO, gost sha256
- [ ] Backup + rollback dir pre-fork193-* (→ official fork.192 images), swap with plain compose (no debug override)
- [ ] Remove debug-pprof.yml + `local/flvxx-backend:fork192-pprof`, prune backups to the 2 newest
- [ ] Checks: nodes online, redeploys failed=0, 15 min logs clean, forwards 174/679 still status 0 + ports not listening,
      `landing policy pause` lines ≈ 0, RSS + goroutines flat for ≥ 60 min
- [ ] Ledger + memories (prod = fork.193, next fork 194 / plan 359; 355 → fork.194)
