# 400 — release fork.207 (plan 399 agent zombie fix + process-health guard)

Task `agent-zombie-fix-399` (Claude xhigh, 12-06). Branch `maintenance/3.0.27-fork.207-zombie-fix` = fork.206 tag
66bd8edb + plan 399. Tag `3.0.27-fork.207`.

## Checklist

- [ ] Gates: go vet (backend), SQLite `go test ./...`, PG handler / repo / contract `-timeout 60m`, go-gost x race on
      touched pkgs (port, socket, landing, logsafe, dnscache) + service / config, agent build, tsc, eslint (changed
      files), npm build
- [ ] Tag + CI Build Check + Build and Push Images green; release Latest, 10 assets, PINNED_VERSION / REPO, gost sha256
- [ ] Pre-swap baseline (state, 利群 tables, schema, subs via CF, 18-forward light check)
- [ ] Panel swap fork.206 → fork.207 (`runs/agent-zombie-fix-399/work/deploy-207.sh`), rollback dir pre-fork207-*,
      prune to the 2 newest
- [ ] Post-swap: columns identical, schema identical, subs byte-identical + last_pull restored, redeploys failed=0,
      15 min logs clean (panic / `runtime:`)
- [ ] Fleet OTA fork.207 idle-first (`work/roll.sh` → `host207.sh`): before/after per host, Core / mmwx PIDs
      unchanged, 0 zombies, pause/resume temp forward → 0 zombies, panel procHealth present
- [ ] Night list `runs/agent-zombie-fix-399/night-hosts.txt` (busy hosts + Mkcloud 沪日ixp 440 预售版)
- [ ] RELEASE-LEDGER, memory, temp objects + staged xray removed, worktree removed
