# 404 — release fork.208 (plan 402: 单目标洪水 / 禁止端口扫描 block first, then admin TG — never lost)

Task `release-fork208-402` (Claude high, 12-06). Branch `maintenance/3.0.27-fork.208-scan-flood-notice` = tag
3.0.27-fork.207 (22250b6e) + merge of `feature/3.0.27-402-on-207` (plan 402 incl. the user's 12-06 ~17:00 TW
correction: block first, TG after). Tag `3.0.27-fork.208`. Panel only — no OTA (agent code = fork.207), no agent
change (the agent's 10 s landing loop stays). Plan 403 (panel tini + timeouts) is NOT in this release (not in the
brief, gates still running at tag time) → next panel release.

Schema: only +1 column `landing_scan_event.notice_at` (bigint, default 0, AutoMigrate).

## Checklist

- [x] Order fix on the 402 branch (block / pause first, TG after the pause pass, ≤ 10 s cap) + test
- [x] Gates: go vet, SQLite `go test ./...`, PG handler / repo / contract `-timeout 60m`
      (12-06 17:45 TW: vet 0; SQLite 30/30 ok; PG handler 907 s / repo 1404 s / contract 1474 s ok — no flake;
      logs runs/release-fork208-402/gates/)
- [x] Tag + CI Build Check + Build and Push Images green; release Latest, 10 assets, PINNED_VERSION / REPO, gost sha256
      (tag → 4150077a; CI 47634827035 + Images 47634828955 green first try 18:04 TW; Latest; 10 assets = fork.207 set;
      PINNED 3.0.27-fork.208, REPO ImoLR/FLVXR2; gost amd64/arm64 sha256 ok)
- [ ] Swap window: after `runs/agent-zombie-fix-399/final.md` exists and before 01:30 TW (else after the night OTA)
- [ ] Pre-swap baseline (state, 利群 tables, schema, subs via CF, 5-forward diagnose)
- [ ] Panel swap fork.207 → fork.208 (`runs/release-fork208-402/work/deploy-208.sh`), rollback dir pre-fork208-*,
      prune to the 2 newest
- [ ] Post-swap: columns identical, schema diff = notice_at only, subs byte-identical + last_pull restored,
      redeploys failed=0, 15 min logs clean (panic / `runtime:`), `landing-scan] WARN` = 0
- [ ] 单目标洪水 → 直接禁用 (300 / 10 s unchanged), before/after snapshots
- [ ] E2E on Fachost seednet 黑五 (admin test node): node disabled at once, TG text + delay, ⚠, event row,
      解除禁用 ≈ 1 s, cleanup
- [ ] RELEASE-LEDGER, plan 402 ticked, memory, worktrees removed
