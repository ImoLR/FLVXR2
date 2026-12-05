# 396 — FLVX 转发「手机本地」+ 手机预热池 (hot-pluggable module: panel + agent + App)

Task `phone-local-warm-396` (Claude xhigh, BUILD ONLY — no release, no OTA, no prod change, no App publish).
Base: plan 395 branch `feature/3.0.27-395-leikwan-warm-ms` @ feaef517 (= fork.205 + 395). FLVX branch
`feature/3.0.27-396-phone-local-warm` (worktree `flvxx-396`). App branch `feature/panel-app-1.0.13` (vc7) from
`feature/panel-app-1.0.12`. Plan number 396 checked free (origin branches / briefs / RELEASE-LEDGER, 12-05).

## Why

Today: phone proxy client (NekoBox …) → entry node (cold TCP) → [server warm pool: entry → middles → landing].
New: client → `127.0.0.1:<port>` in our App → **phone warm pool** (pre-opened, authenticated conns) → the entry's
**phone-access port** → the forward's existing service → existing server warm path. Saves the phone → entry
connection setup. Shown as 395's tag `📱 预热 −N ms` with the phone hop first.

## Hot-plug (user's top requirement)

- Master switch `phone_local_enabled` (vite_config, default **off**, 系统设置 quick switch like `sub_link_enabled`).
  Off = no UI anywhere, no runtime effect, every hook returns its input unchanged; module tables may stay.
- Module code only in its own files:
  - backend `handler/phone_local*.go`, `repo/repository_phone_local*.go`, `model/phone_local.go` (own tables:
    `phone_local_entry`, `phone_local_device`, `phone_local_port`; TableName(), no jsonb/serial, no new columns on
    existing tables); settings in vite_config keys `phone_local_*`.
  - agent `go-gost/x/phoneaccess` (+ `phoneaccess/inject`), App `app/src/panel/.../Local*.java`, frontend
    `utils/phone-local.ts`, `pages/phone-local/*`.
- **Exactly three guarded hook points** into existing code (each a one-line call into the module, returning its input
  unchanged while the switch is off — tests compare with the hook bypassed):
  - **(a) ports** — `phoneLocalReservedPortsTx(tx, node)` inside the two line-monitor reservation readers (the
    reservation every port allocator and conflict check already consults, plan 255), and
    `h.phoneLocalPickForwardPort(user, tunnel, entries)` at the new-forward AUTO pick (also avoids this user's ports on
    OTHER entries, FLVX + 利群). Off → reserved = none, pick = `pickTunnelPort` (same call, same randomness).
  - **(b) subscription** — `nodes = h.phoneLocalSubNodes(s, nodes)` in `subRenderFor` for `entry_mode = local` subs:
    FLVX forward nodes of an allowed user on an enabled entry → `127.0.0.1:<phone port>`. Off → same slice.
  - **(c) agent push** — `h.phoneLocalReconcile()` in the warm-pool loop (already kicked by every forward / tunnel /
    pause mutation and every agent reconnect). Off → nothing sent (except ONE empty push to an agent that still
    listens, so a switch-off closes listeners at once).
- Plumbing that is not behaviour: route registration line, WS handshake capability `phoneAccess=1` (+ `pa=1` while
  listening), agent command `SetPhoneAccess`, the agent's tcp listener wrapper (below).
- Remove the module later = delete those files + the three hook lines + the plumbing lines + `DROP TABLE` the three
  tables + delete `phone_local_*` vite_config keys.

## Agent (go-gost/x/phoneaccess) — dormant until `SetPhoneAccess`

- `SetPhoneAccess` = the panel's full desired state (pattern of `SetWarmPools`): `{port, cert, key, users:{uid:{tokens:
  [sha256 hex], forwards:{fid: "<fid>_<uid>_<ut>_tcp"}, rateMbps}}, idleCap, hardCap, idleS}`. In memory only, applied
  live, no restart. Empty / port 0 = listener closed, every conn closed, zero goroutines.
- **Wire protocol FPA1** (agent, Go reference client, App):
  1. TCP to `entryIP:paPort`, TLS ≥1.2 (ALPN `fpa1`, no SNI); client pins the panel-made self-signed cert
     (SHA-256 of the leaf DER).
  2. client → `"FPA1" | len(1) | token`; server → `0x01` ok. Bad token → close, nothing written (no banner).
     TLS + auth must finish in 10 s. Per-IP auth failures ≥ 8 / 10 min → that IP is dropped at accept for 30 min.
  3. Idle: nothing on the wire (no keepalive, no probe). Client recycles at 90–110 s age, server drops idle at 130 s.
  4. Stream: client → `0x02 | forwardId(uint32 BE)` followed at once by the client's bytes (0 RTT); server checks the
     forward belongs to that user and its TCP service runs → `0x00` ack → hands the conn to the forward's service.
     Else close. Client waits for the ack with a timeout (dead pooled conn → direct cold dial + replay, below).
- **Hand-off**: the forward's tcp listener wraps its raw `net.TCPListener` (`inject.Wrap`, registered by service name).
  `inject.Inject(svc, conn)` queues the conn and sets a past accept deadline; the wrapper's Accept swallows that
  timeout and returns the queued conn. So the phone stream passes the service's own listener chain + Serve loop exactly
  like a direct client: admission, 连接数 / max_client_ips (quota group), traffic stats, protocol filter, handler +
  server warm pool — with `RemoteAddr` = the phone's real address. Off (nothing injected) the wrapper's Accept is
  one atomic load + the raw Accept: same conns, same order, same errors.
- Idle pooled phone conns live only in phoneaccess (never in a service) → not in 连接数 / 入站连接数 / scan
  detection / machine-protect business ports; they take no server-pool conn (the forward handler dials only after the
  stream starts).
- Caps: per user idle ≤ `idleCap` (panel: ceil × 2 = 16; oldest idle of that user closed), per entry idle ≤ `hardCap`
  (256), concurrent handshakes ≤ 64.
- Speed limit: entry 速率 is kernel tc on the forward's listen port (plan 168), which phone streams don't cross →
  phoneaccess applies the user's 速率 on this node (pushed `rateMbps`, 1 Mbps = 131072 B/s, both directions) with a
  per-user token bucket; non-tc agents keep the service's gost limiter (applies to injected conns as well).
- No log line per conn / stream (debug only); counters only.

## Panel

- Tables: `phone_local_entry` (node → phone-access port + cert/key/pin + state), `phone_local_device` (user devices;
  token = HMAC(panel secret, user|device|epoch), never stored), `phone_local_port` (port book: user × forward (`f`) /
  利群 rule (`k`, reserved) → local port).
- Who: allowlist `phone_local_users` ("" = admins only (default) | "all" | "1,5,9"), entry exclude
  `phone_local_exclude` (node ids), params `phone_local_params` (floor 2, ceil 8, idle sleep 300 s). An entry is
  enabled = capable agent (`phoneAccess=1`) + not excluded + ≥1 forward of an allowed user with a device.
- Phone-access port: picked with `PickNodePortTx` (first free), checked free on the host (agent TcpPing
  127.0.0.1:<port>, plan 304), bind failure on the agent → re-pick; reserved via hook (a) while the switch is on.
- Port book: local port = the forward's entry port; if this user already uses that port on the phone (another forward
  on another entry, or a 利群 rule port) → remap to the first free port of the phone range 42000–42999 (skips 53, 1080,
  1081, 2080, 5353, 7890, 7891, 8080, 8888, 9090, 10808, 10809, …). Stable once assigned. App bind busy → panel gives
  the next free one → plan + subs update → App 「请刷新订阅」.
- APIs `/api/v1/phone-local/`: `state` (module on for me?), `plan` (App device → plan), `port-busy`, `sub` (create /
  sync my 手机本地 sub), `admin/get`, `admin/save`.

## App (1.0.13-panel, vc7) — bridge additions (feature `phonelocal`)

- `setLocalPlan(PhoneLocalPlan)`; `setLocalWarm({on})` (per-device 「转发预热」, default on);
  `getState().local {on, running, entries[], forwards[]}`; `AppInfo.device.id` (stable install id).
- Per forward a 127.0.0.1 TCP listener (+ UDP relay straight to the entry port). Per entry one pool (pooled conns serve
  every forward on that entry; stream header names the forward). Pool miss → **direct** TCP to `entryIP:entryPort`
  (= today's path), so the worst case is today. 转发预热 off → every stream direct, no pool.
- Pool sizing = plan 264 adaptive logic with phone values: want = clamp(max(floor, ⌈1.5 × peak5s_1h⌉ + 2), floor,
  ceil), +2 per burst miss, −1 per 15 min without miss, ≤ 4 dials in flight; floor 2 / ceil 8 (panel-pushed); a pool
  wakes on a stream of any forward on its entry and sleeps (0 conns, no timer) after 5 min without streams or at
  screen-off; flushed + rebuilt on network change (Wi-Fi ↔ cellular). No idle keepalive / probe connections.
- Stats per forward = 395's WarmStats object; cold = TCP connect time of the pool's own refill dials + direct dials
  (median of the hour), warm = take time + lost time of dead conns + their redial.

## Checklist

- [ ] Step 0 env check → `runs/phone-local-warm-396/env-check.md`
- [ ] Agent: `phoneaccess/inject` + tcp listener wrap, `phoneaccess` server (FPA1, caps, rate, fail2ban-like), `SetPhoneAccess`, handshake `phoneAccess=1`, tests incl. race
- [ ] Go reference client + phone simulator (pool, adaptive, local listeners, stats)
- [ ] Backend: model + migration, repo, switch/settings, port book, hook (a), hook (b), hook (c) + capability, APIs, switch-off identity tests
- [ ] Frontend: 系统设置 switch + admin card, App-mode 转发 page + 📱 tag + 手机端口 hint + 手机本地订阅, bridge types
- [ ] App 1.0.13-panel: Local* engine, bridge, gear 「转发预热」 + status, tests, APK
- [ ] Lab e2e (prod DB copy panel + entry/landing agents in netns + phone simulator + netem 40 ms) with numbers
- [ ] Resource numbers (agent RSS / fd / goroutines off vs on, idle + 1 phone × 10 forwards)
- [ ] Gallery `/root/mmwx-preview/phone-local-warm-396/`
- [ ] Gates: go test (touched + contract, PG -timeout 60m), x race, tsc, eslint, build, App tests + assemble; push; CI green
- [ ] Summary (runs/phone-local-warm-396/summary.md), lab copies removed
