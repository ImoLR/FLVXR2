# Plan 357 — flow enforcement pile-up (panel goroutine / memory leak)

User 12-02 ~15:10 TW: 「这个内存问题……发布了哪个版本之后就出现了内存飞涨……查一下有什么问题，最好是赶紧把这个修复了。」
Prod backend (fork.192) grew to RSS+swap ≈ 3.1 GB in ~38 h (normal ~100 MB).

## Root cause (coordinator pprof on prod, confirmed in code)

- `/flow/upload` answers the agent and then starts **one goroutine per upload** (`go enforce()`); each one waits on
  `h.flowEnforceMu` and pins its whole flow batch. 1 413 of 1 500 goroutines sat in `flowEnforceMu.Lock()`.
- Every enforcement runs `reconcileLandingPolicy` (global). `repo.ReconcileLandingPolicy` returns **every**
  `landing_auto_paused` forward in `PauseForwardIDs` on **every** pass, so the two already-paused forwards (khalilgao
  · 沪台 → 10016 on Leikwanhost 沪台IPLC, khalilgao · Nathan → 10017 on Dmit Nathan) got PauseService +
  `TerminateConnections` node round trips on every upload of every node. A pass took longer than the gap between
  uploads → the queue never drained → goroutines + memory grew until restart/OOM.
- `TerminateConnections` is not an agent command (no agent version ever had it): it always failed with
  `未知命令类型`, logged ~3 500 lines/h, and made the batch pause API report a failure for every gost forward.
  The agent's PauseService already closes the service and kills the port's connections (tcpkill), which is what
  the extra command was meant to do.
- Not version-specific: starts whenever a landing-auto-paused forward exists.

## Fix

1. One enforcement runner fed by a merging queue (at most one goroutine; pending uploads collapse into one run with
   the union of their checks; one landing reconcile per run). The upload still answers before enforcement.
   Quota checks re-read the user's current quota view at run time.
2. Landing policy pauses are sent on the transition (status 1→0 this pass) and otherwise only for forwards whose
   last push failed or was never sent by this process, with a per-forward backoff (5 min). Failed resumes back off
   too (1 min doubling to 10 min). Reconnect re-pause (plan 236) unchanged.
3. Drop every `TerminateConnections` send (5 sites); PauseService already ends connections.
4. Pause/resume failure log lines rate-limited per forward.
5. A `runtime:` log line every 10 min (goroutines, heap in use, RSS) so a leak shows in `docker logs`.

## Tasks

- [x] Plan doc
- [x] Bounded merging enforcement queue (flow upload path + 利群 traffic path; `flow_enforce_queue.go`, runs ≥ 1 s apart while work is pending — one reconcile ≈ 14 ms on a prod DB copy)
- [x] Landing pause/resume push tracker (transition + backoff) + repo `PausedNowForwardIDs` (`landing_push.go`)
- [x] Drop TerminateConnections sends (jobs.go, mutations.go ×2, flow_policy.go ×2; batch pause no longer reports every gost forward as failed)
- [x] Rate-limited failure logs (first failure, then ≤ 1 line/h per forward, recovery line) + `runtime:` line every 10 min (`runtime_stats.go`)
- [x] Tests (`flow_enforce_queue_test.go`): 120 concurrent uploads while the node hangs → 1 enforcement goroutine (old
      code: 120), traffic-limit + user-quota pauses still happen, landing-paused forward pushed once, ≤ 3 runs;
      already-paused forward not re-sent on 5 passes; outside resume + re-block is pushed; failed push retried only
      after 5 min, then 10 min; backoff/log unit test; merge unit test. -race clean
- [x] Gates: go vet ./... ok, SQLite `go test ./...` 30/30 packages ok (incl. tests/contract), no failures to compare
- [x] Release fork.193 (plan 358): tag → 653d5796, CI 46836274544 + Images 46836278264 green, Latest, 10 assets, gost sha256 ok
- [x] Prod swap 12-02 16:05:11–16:05:50 TW (pprof debug image → fork.193), debug override + image removed, backups pruned (pre-fork193 + pre-pprof192 kept)
- [x] Post-swap checks: 32 redeploys failed=0, logs clean, forwards 174/679 still paused + ports not listening, RSS 74–101 MB / goroutines 103–106 for 60 min, `landing policy` lines 4 in total (were ~3 500/h)
- [x] Memories + ledger

## Status

DONE 12-02 16:05 TW: prod = 3.0.27-fork.193. Rollback: /opt/flvx-svc/rollback/pre-fork193-20261202T080510Z/rollback.sh (→ official fork.192).
