# Plan 358 — release fork.193 (plan 357, flow enforcement pile-up fix)

User 12-02 ~15:10 TW: memory keeps climbing, fix it fast. Root cause + fix: plan 357.

Branch `maintenance/3.0.27-fork.193-flow-enforce` = fork.192 branch head 296ec333 + plan 357 (backend only).
No frontend change (image rebuilt for the version string), no DB change, no agent OTA (go-gost unchanged).
Prod before = fork.192 source + pprof debug image (`local/flvxx-backend:fork192-pprof` via `/opt/flvx-svc/debug-pprof.yml`,
coordinator 12-02 15:16 TW). Fork number: plan 355 (利群 close-near-bottom) moves to fork.194 and must be rebased on fork.193.

## Tasks

- [x] Gates: go vet ok, SQLite `go test ./...` 30/30 packages ok (no failures), new plan 357 tests ok (+ -race)
- [x] Push branch, tag 3.0.27-fork.193 (→ 653d5796), branch CI 46836274544 + Images 46836278264 green (~10 min), Latest, 10 assets = fork.192 set, PINNED_VERSION/REPO ok, gost sha256 ok, v6 compose = fork.192 asset except the tag
- [x] Backup + rollback dir /opt/flvx-svc/rollback/pre-fork193-20261202T080510Z (validated DB, → official fork.192 images), swap 16:05:11–16:05:50 TW with plain compose (work/deploy-193.sh). First run stopped before any change: the ghcr fork.192 backend image had been pruned by another worker's notify (prod ran the pprof image) → re-pulled, rerun
- [x] debug-pprof.yml moved to the run dir, `local/flvxx-backend:fork192-pprof` removed, prune → pre-fork193 + pre-pprof192 kept (pre-fork192 + fork.191 images removed)
- [x] Checks: 32 redeploys failed=0; 15 min logs 0 panic / 0 error; forwards 174/679 still status 0 + landing_auto_paused, ports 12821
      (Leikwanhost 沪台IPLC) / 24775 (Dmit Nathan) not listening; `landing policy` lines: 2 at +1 s (节点不在线, agents not
      reconnected yet) + 2 「ok after 1 failed attempts」 at +5 min, then none (fork.192: ~3 500/h); light check 6 forwards = before
      (Mkcloud 沪日ixp 440 forward 78 diagnose 0/3 before and after); RSS 95–101 MB then 74–77 MB (+16 MB swap, host pressure),
      goroutines 103–106, flow_enforce ~1 670 uploads / 10 min, running=false pending=0 at every `runtime:` line (60 min).
      Nodes: Nobrand 5cm IPLC 沪日 went offline 16:08:32 (pong timeout over its Cloudflare IPv6 path, 2m45s after reconnecting;
      no FLVX tunnel/forward on it; SSH jump 火山广州 already offline before the swap) — reported to the user
- [x] Ledger + memories (prod = fork.193, next fork 194 / plan 359; 355 → fork.194)

## Status

DONE 12-02 16:05 TW: prod = 3.0.27-fork.193. Rollback: /opt/flvx-svc/rollback/pre-fork193-20261202T080510Z/rollback.sh (→ official fork.192, image swap, no DB).
Next free fork = 194 (plan 355), next free plan = 359.
