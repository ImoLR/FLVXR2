# 403 — panel follow-up to plan 399: reap orphans in the container + bound outbound calls

From the plan-399 backend audit (12-06). Branch `fix/3.0.27-403-panel-init-timeouts` from tag 3.0.27-fork.207. Backend only, no schema change, no agent change.
Rides the next panel release → RELEASED in fork.211 (12-11 01:19 TW, release doc plan 412).

## Why
- paneld is PID 1 in the backend container with no init: anything orphaned inside the container (a health-check
  `wget` left behind when Docker kills its `sh` after the 10 s timeout; a docker CLI plugin child) is re-parented to
  paneld, which never reaps foreign children → zombies until the container is recreated. Prod 12-06: 0 zombies (the
  container is recreated by every release), so this is preventive.
- A few outbound calls had no timeout: Turnstile verify (http.PostForm), payment gateways (http.DefaultClient), the
  system-upgrade page's docker CLI calls (request context only, no WaitDelay).
- The service-monitor checker kept results of deleted / disabled monitors forever (and served them).

## Checklist
- [x] Dockerfile: `tini` installed, ENTRYPOINT `/usr/bin/tini -- /app/paneld` (SIGTERM forwarded as before;
      verified /usr/bin/tini 0.19.0 in debian:bookworm-slim)
- [x] Turnstile verify: client with 10 s timeout
- [x] Payment gateways (gmpay, nowpayments): client with 20 s timeout
- [x] System-upgrade docker CLI: own deadline (20 s / 60 s for `docker run -d`) + WaitDelay 2 s
- [x] Health checker forgets deleted / disabled monitors (in-flight checks finish first) + test
- [x] Gates: vet 0, SQLite ./... 30/30 ok, PG handler 944 s / repo 1446 s / contract 1495 s ok (12-06 ~17:15 TW);
      ledger row 待发布 (next panel release)
- [x] After the fork.211 swap (12-11 01:19 TW): `docker top flvx-svc-backend` = `/usr/bin/tini -- /app/paneld` (parent =
      containerd shim, i.e. PID 1 in the container) with `/app/paneld` as its child; image ENTRYPOINT
      `["/usr/bin/tini","--","/app/paneld"]`, `tini --version` 0.19.0

## Not changed (recorded)
- ws `forwardMetrics` keyed by the agent's NodeID (always 0): fixing it changes multi-entry totals → own plan.
- 利群 client overview cache refuses after 128 keys since the last panel restart → own plan if it ever triggers.
- Dead code upgrade.go executePanelUpgrade / runDockerCompose* (no callers).
