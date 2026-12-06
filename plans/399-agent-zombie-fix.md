# 399 — agent child-process (zombie) leak: fix + same-class audit + guard

Task `agent-zombie-fix-399` (12-06, user: 「僵尸进程……赶紧修一下，看看还有没有类似的问题，把它彻底修复了」).
Release doc: plan 400 (fork.207). Branch `maintenance/3.0.27-fork.207-zombie-fix` from the fork.206 tag (66bd8edb).

## Cause

`go-gost/x/internal/util/port/port.go` ForceClosePortConnections ran `tcpkill -i any port N`, a goroutine
`Kill()`ed it after 2 s, nobody `Wait()`ed → one zombie per pause / delete / resume of a service until the
agent restarted. 11-30..12-02 the plan-357 panel bug re-paused rules thousands of times per hour; Dmit Nathan
and Leikwanhost 沪台IPLC each had a paused admin test forward → 1101 / 1107 zombies = the unit's TasksMax
(systemd default 15 % of threads-max: 536–4618 on our hosts) → `fork/exec: resource temporarily unavailable`
for tc limits, conn kill and panel OTA. Forwarding itself kept working (no new processes needed). Zombies hold
no memory, no sockets and no TCP connections — only a PID slot each.

## Fleet survey (12-06 14:50 TW, read-only)

All 32 reachable agents: 0 zombie children, tasks 7–12 vs TasksMax 536–214645 (max 2.2 %, Bestvm US 12/546),
fds 10–152. The two hosts above were cleared by the fork.206 SSH OTA restart. Only other zombies: 2 each on
Leikwanhost 沪台IPLC and vmsilo 沪港, owned by the 救命版 `flux_agent` (other panel, not touched). Panel backend:
0 children, 15 threads, 49 fds. Table: `runs/agent-zombie-fix-399/work/survey-table.md`.

## Checklist

- [x] Fleet survey (zombies per parent, tasks vs limit, fds, uptime, version; panel container)
- [x] tcpkill: always reaped (CommandContext 2 s window + Wait), one per port at a time, calls during a run
      merged into one rerun, ≤ 1 start / 5 s per port, ≤ 32 at once on the host, idle ports pruned
- [x] `startAgentScript` (OTA / rollback `systemd-run`): Start + background Wait (was Start only)
- [x] Audit agent (`go-gost/x`) + backend for the same class (exec, goroutines, fds, maps) — findings below
- [x] Fixes from the audit (agent): AddService batch that fails part-way closes the listeners it parsed, and
      ParseService closes its bound listener on every later error (unknown handler, TLS, forwarder, handler init);
      landing systemctl / useradd with deadlines (reconcile holds m.mu with a never-ending ctx); timeouts on
      sing-box check / systemctl / wireguard ip,wg,nft,ping / startup daemon-reload; sing-box release query
      30 s; dnscache bash fallback WaitDelay; RoutineLogger keys bounded (4096, idle 24 h); dead public-IP
      helpers with an unclosed non-200 body removed
- [x] Fixes from the audit (backend): unauthenticated captcha token map bounded (id ≤ 512 B, ≤ 10000 ids)
- [x] Guard: agent `procs` {zombies, children, tasks, tasks_max} in the metric (read ≤ 1/min from
      /proc/self/task/*/children + cgroup pids, session start + on change; no new loop / conn) → panel memory
      → admin node card ⚠「进程」 (warning > 100 zombies or > 50 % of TasksMax, danger ≥ 80 %) + node-group
      tab attention + TG via the rule-alert pass (key nd:<id>:procs; offline / not yet reported = keep, no false
      「已恢复」; deleted node → 「已不再提醒（节点已删除）」)
- [x] Tests: port (zombie counter proves the old leak, 120 passes → 0 zombies, merge + rate limit, global cap,
      missing binary, prune), socket (proc health counts a real zombie, startReaped, cgroup v1/v2 parsing,
      report gating, failed batch / handler error frees ports — both fail on the old code), logsafe bound, ws
      thresholds + states,
      handler TG pass end-to-end, captcha bound
- [x] Gates: backend vet 0, SQLite `./...` 30/30 ok, PG (-timeout 60m) handler 941 s / repo 1486 s / contract 1565 s ok;
      x race: port, logsafe, dnscache, socket, landing, config/parsing/service ok (+ port ×3), service / config ok,
      agent build ok; frontend tsc 0, eslint 0 on new files (node.tsx 7 errors = same 7 on fork.206), build ok.
      Note: landing tests need a short TMPDIR (unix socket path ≤ 108 bytes) — a long run-dir TMPDIR fails 13 tests
      with `bind: invalid argument`, not a code issue.
- [x] Release fork.207 (plan 400), panel swap 16:07 TW, fleet OTA idle-first (29 agents by 20:23 TW), night list
- [x] Backend audit follow-up → plan 403 (tini as PID 1 in the panel image + outbound timeouts + health checker prune), branch
      fix/3.0.27-403-panel-init-timeouts, gates green, 待发布

## Audit findings not changed (and why)

- Agent `go w.routeCommand` per panel command has no cap: safe while every handler finishes; the hang paths
  found (systemctl, sing-box HTTP, wireguard exec) now have deadlines.
- Agent quota groups are never removed from the registry: one per user, bounded by the user count.
- Agent `service.execCmds` (gost pre-up/post-down hooks): unused by FLVX, upstream behaviour.
- Backend ws `forwardMetrics` keyed by the agent's NodeID (always 0): ~350 B per nft forward ever seen;
  fixing it changes multi-node totals → separate plan if wanted.
- Backend `tunnelRuntimeLocks` sync.Map never shrinks: ~120 B per tunnel id ever locked (tens per week).
- Backend health checker kept results of deleted monitors → fixed in plan 403. 利群 client refuses after 128 token
  changes since the last panel restart (every release restarts it); login per-user bucket key = full username (capped 10k).
- Backend container: paneld is PID 1 without an init → orphans (health-check wget killed by Docker) would stay zombie
  (0 in prod 12-06) → plan 403 adds tini.
