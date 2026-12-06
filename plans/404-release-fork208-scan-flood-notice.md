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
- [x] Swap window: after `runs/agent-zombie-fix-399/final.md` exists and before 01:30 TW (else after the night OTA)
      (final.md 20:58 TW, no SWAP-IN-PROGRESS markers)
- [x] Pre-swap baseline (state, 利群 tables, schema, subs via CF, 5-forward diagnose) — 18 forwards, 21:0x TW
- [x] Panel swap fork.207 → fork.208 (`runs/release-fork208-402/work/deploy-208.sh`), rollback dir pre-fork208-*,
      prune to the 2 newest (21:04:49–21:04:57 TW; pre-fork208-20261206T130447Z + pre-fork207-20261206T080725Z kept)
- [x] Post-swap: columns identical, schema diff = notice_at only, subs byte-identical + last_pull restored,
      redeploys failed=0, 15 min logs clean (panic / `runtime:`), `landing-scan] WARN` = 0
      (schema: only `notice_at`; subs 156/156 identical, last_pull restored on 12; 32 redeploys failed=0; 0 panic,
      runtime 109 goroutines / 45 MB heap; 18-forward diagnose = before; offline = 火山上海 / 火山广州 only)
- [x] 单目标洪水 → 直接禁用 (300 / 10 s unchanged), before/after snapshots (21:20:35 TW)
- [x] E2E on Fachost seednet 黑五 (admin test node): node disabled at once, TG text + delay, ⚠, event row,
      解除禁用 ≈ 1 s, cleanup (TG +0.33 s after the panel block, +2.9 s after Core; 解除禁用 1.61 s; see plan 402)
- [x] RELEASE-LEDGER, plan 402 ticked, memory, worktrees removed

## Result (12-06, task release-fork208-402 r2)

- Prod `FLUX_VERSION=3.0.27-fork.208` since 21:04:57 TW; 单目标洪水 = 直接禁用 (300 / 10 s) since 21:20:35 TW.
- E2E TG text (Fachost seednet 黑五 test node, sent 21:21:17.957 TW):

```
⚠️ 落地节点因「禁止端口扫描」规则已被禁用
· test-402-flood（用户 imolr，服务器 Fachost seednet 黑五）
  同一目标 104.145.236.29:45402 在 10 秒内被连接了 300 次，2026-12-06 21:21:15
在面板「落地」页的节点卡片上点「解除禁用」可恢复。
```

- Rollback: `/opt/flvx-svc/rollback/pre-fork208-20261206T130447Z/rollback.sh` (→ fork.207 image swap; fork.207
  ignores `notice_at`), and 落地 → 规则 → 内置 单目标洪水 → 仅告警; blocked nodes → 「解除禁用」 per node.
