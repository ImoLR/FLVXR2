# 400 — release fork.207 (plan 399 agent zombie fix + process-health guard)

Task `agent-zombie-fix-399` (Claude xhigh, 12-06). Branch `maintenance/3.0.27-fork.207-zombie-fix` = fork.206 tag
66bd8edb + plan 399. Tag `3.0.27-fork.207`.

## Checklist

- [x] Gates: go vet (backend), SQLite `go test ./...`, PG handler / repo / contract `-timeout 60m`, go-gost x race on
      touched pkgs (port, socket, landing, logsafe, dnscache, config/parsing/service) + service / config, agent build,
      tsc, eslint (changed files), npm build — all green (details in plan 399)
- [x] Tag 3.0.27-fork.207 → 22250b6e (15:54 TW); CI Build Check 47625148602 + Build and Push Images 47625150441 green
      first try; release Latest, not prerelease, 10 assets = fork.206 set, PINNED_VERSION / REPO=ImoLR/FLVXR2, gost
      amd64 + arm64 sha256 ok, compose images flvxr2-svc-*:3.0.27-fork.207
- [x] Pre-swap baseline (state, 利群 tables, schema 9d5cd7aeb28177ee, 143 subs via CF, 18-forward light check)
- [x] Panel swap fork.206 → fork.207 16:07:25–16:07:35 TW (`runs/agent-zombie-fix-399/work/deploy-207.sh`), rollback
      `/opt/flvx-svc/rollback/pre-fork207-20261206T080725Z/rollback.sh` (→ fork.206, image swap); pruned to 2 newest
      (pre-fork205 dir + fork.204 images removed)
- [x] Post-swap: nodes / landing nodes / forwards identical (landing servers revision +1..+6 = hot re-push at panel
      start + temp speed forwards' relay sources, no Core restart), schema identical, 143/143 subs byte-identical,
      last_pull restored on 11, 64 redeploy lines failed=0, 0 panic (only the 10-min `runtime:` stats line:
      110 goroutines, 96 MB rss), 18-forward diagnose = before (#659 0/3 before and after), first TG rule-alert pass quiet
- [x] Fleet OTA fork.207 idle-first (`work/roll.sh` → `host207.sh`), 12-06 16:08–20:56 TW, one host at a time, ≥ 5 min
      watch each: 31 agents (13 without forwards / landings first, canary Bestvm TW; then landing-only, exits, entries;
      Bestvm US + Boil Hinet 马年 after busy re-checks). Before/after: diagnose + RTT of ≤ 3 busiest forwards per host,
      one speed test per path, all within noise (no regression); landing Core / mmwx / 救命版 / 利群 client PIDs unchanged;
      0 zombies everywhere; pause/resume temp forward on 8 entries → 0 zombies + 0 tcpkill after 12 s; panel procHealth on
      31 nodes, max tasks 1.6 % (PQS TW), no ⚠. Gotchas: Mkcloud has no hairpin NAT (speed client → 127.0.0.1);
      线路机 tunnels need a Reality landing target for the test forward. Table: runs/agent-zombie-fix-399/summary.md
- [x] Night list `runs/agent-zombie-fix-399/night-hosts.txt` = Mkcloud 沪日ixp 440 预售版 only (12-07 02:00–06:00,
      chain ota-night-fork207); 火山上海 / 火山广州 offline on fork.143
- [x] RELEASE-LEDGER, memory (fork-release-and-deploy, agent-zombie-leak), temp forwards audit-207-* deleted (0 left),
      staged xray removed from 6 hosts + dev box, worktrees removed
