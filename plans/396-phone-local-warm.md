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
  - **(a) ports** — `phoneLocalReservedPortsTx(tx, node)` appended in `landingPortsOnNode` (the "other listeners
    on this node" collector that `pickNodePortTx`, `GetUsedPortsOnNodeAsMap` (forward AUTO pick), the 检测端口
    picker and `HasOtherForwardOnNodePort[Tx]` (manual forward ports) all read), and
    `h.phoneLocalPickForwardPort(user, tunnel, entries)` at the new-forward AUTO pick (also avoids this user's ports on
    OTHER entries, FLVX + 利群). Off → reserved = none, pick = `pickTunnelPort` (same call, same randomness).
    Behaviour-neutral refactors for it: `landingPortsOnNodeBase` (the old body), `pickTunnelPortAvoid(entries, nil)`.
  - **(b) subscription** — `nodes = h.phoneLocalSubNodes(s, nodes)` in `subRenderFor` for `entry_mode = local` subs:
    FLVX forward nodes of an allowed user on an enabled entry → `127.0.0.1:<phone port>`. Off → same slice.
  - **(c) agent push** — `h.phoneLocalReconcile()` in the warm-pool loop (already kicked by every forward / tunnel /
    pause mutation and every agent reconnect). Off → nothing sent (except ONE empty push to an agent that still
    listens, so a switch-off closes listeners at once).
- Plumbing that is not behaviour: route registration line (`landing.go`), AutoMigrate list line, WS handshake
  capability `phoneAccess=1` (+ `pa=1` while listening, `ws/server.go` 2 fields + parse, `ws/phone_access.go`), agent
  command `SetPhoneAccess` + query part (`socket/phone_access.go`, 2 lines in `websocket_reporter.go`), the agent's tcp
  listener wrapper (1 line in `listener/tcp`), frontend nav lines (App mode only) and 3 `forwardId` props.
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

- [x] Step 0 env check → `runs/phone-local-warm-396/env-check.md` (prod DB copy + read-only SSH, 12-05 ~22:10 TW):
      20 users / 63 forwards / 9 entries confirmed, no same-user or 利群 port clash, no watch-list port; agents
      fork.184–188 (all 9 need an OTA); nodes 2 / 23 not reachable by SSH; the other panel's `flux_agent` holds ports
      inside our range on AWS HK 47 (10015–10018, 10021 → real candidate 10019; range only 10015–10051) and
      Datawave HK 2 15 (10000–10001 → 10002) → host check + bind-failure re-pick are needed (built).
- [x] Agent: `phoneaccess/inject` + tcp listener wrap, `phoneaccess` server (FPA1, caps, rate, fail2ban-like),
      `SetPhoneAccess`, handshake `phoneAccess=1` / `pa=1`, tests incl. race (c0b65b0f, 5366b8e1)
- [x] Go reference client + phone simulator (`phoneaccess/client`, `cmd/fpa1lab` serve / phone / panel) (420d0f41)
- [x] Backend: model + migration, repo, switch / settings, port book, hook (a), hook (b), hook (c) + capability,
      APIs, switch-off identity tests (e6412135, cbc1f19e, 5e01041e — DDNS IP for name-only entries such as Dmit
      Nathan / Echo, found by the admin card on the prod copy)
- [x] Frontend: 系统设置 switch + admin card, App-mode 转发 page + 📱 tag + 手机端口 hint + 手机本地订阅 + 「转发预热」
      switch (App gear sheet 手机本地设置 + 转发 card: the App's native settings page is not reachable in the panel
      App), bridge types + doc (f4f478a7, cbc1f19e, 5e01041e, 0c9a8fde)
- [x] App 1.0.13-panel (vc7): Local* engine (port of the Go client), bridge `setLocalPlan` / `setLocalWarm` /
      `getState().local`, foreground service, tests, APK — LeiKwan repo `feature/panel-app-1.0.13` 0072094; panel
      suite 527 tests, 14 fail = the same 14 as untouched 1.0.12 (AppIconTest 10, BridgeNotificationTest 4); interop
      with the Go server (JDK TLS + Conscrypt) 30 rounds each, 0 miss / 0 dead; APK sha256 15045b96…5252a, cert =
      1.0.12's (`runs/phone-local-warm-396/apk/`)
- [x] Lab e2e — `unshare -n -m` hub + netns E (entry agent) / X (exit agent) / P (phone simulator), tmpfs /run,
      overlays on /etc + /usr/local, fake systemctl; prod DB copy + lab user 9201 「lab396」, 10 forwards on E
      (tunnel E→X tls, server warm pool on); netem +40 ms on the phone leg. Results (`lab/out-e2e-run1/e2e.json`,
      `lab/out/recheck.json`):
      - switch off (396) vs the prod fork.205 binary on the same DB: subscriptions (local + main, Shadowrocket /
        clash-verge / sing-box) byte-identical, agent E / X configs after a full redeploy identical; no SetPhoneAccess
      - on, default 仅管理员: the lab user gets `enabled:false`, nothing pushed; 「所有用户」 → plan + SetPhoneAccess,
        phone-access port 30000 (first free) on E
      - bind clash (127.0.0.1:30001 held on the phone) → port-busy → forward 9401 remapped to 42000 → 手机本地 sub
        `127.0.0.1:42000`, other forwards `127.0.0.1:<entry port>`; main sub unchanged (10.96.0.2)
      - first-byte median: direct (today) 83.2 ms vs phone warm 43.4 ms (30 streams; wake stream 89.7 ms); tag
        −40.3 ms (现连 40.3 → 预热 0, hit 100 %, 33 warm); gallery run −42 ms incl. server hop −2 ms
      - idle pool: 2 conns on the phone-access port, forward services 0 conns; during a phone stream the forward's
        service has 1 conn and `forward/client-ips` = 10.96.0.9 (the phone); 120 MB counted on forward 9402
      - 速率 2 Mbps (tc node): 4 MB phone path 15.06 s, direct 15.24 s
      - switch off again: one empty push then none, phone-access port closed, phone falls back to direct
- [x] Resource numbers (entry agent E): off 105 goroutines / 54.7 MB RSS / 38 fds; listener + idle pool 112 / 57.0 /
      45; 1 phone streaming 118 / 56.8 / 51; 1 phone × 10 forwards used 120 / 57.0 / 53; off again 115 / 57.4 / 48
      (+10 = the tunnel's server warm pool woken by the test traffic, sleeps after 2 h). Goroutines in phoneaccess
      (stack grep, lab-only build tag): off 10 (= the 10 forward accept loops passing through the inject wrapper,
      no module goroutine), on idle 13 (+ accept loop + 2 idle conns), streaming 21, after off 10 → module back to 0
- [x] Gallery `/root/mmwx-preview/phone-local-warm-396/` → http://104.145.236.29:8791/phone-local-warm-396/ (DSF 1
      + 1.25, light / dark, desktop 1440; browser 转发 page fork.205 vs 396-off desktop pixel-identical, phone differs
      only in the animated hint ring frame; config page only in the version label)
- [x] Gates (12-06): go-gost `x/phoneaccess/...` + `listener/tcp` with `-race` ok; full `go-gost/x` 31/31 packages ok
      (`x/landing` needs a TMPDIR short enough for its unix sockets — failed with the lab's long TMPDIR, 108-byte limit,
      ok with a short one); `go-gost` build + vet ok. Backend: vet ok, `go test ./...` SQLite 30/30 ok; PostgreSQL
      (`-timeout 60m`) handler 622 s / repo 901 s / tests/contract 1029 s all ok. Frontend: tsc 0, eslint 0 on the new
      / changed files (forward.tsx / config.tsx keep their 16 / 0 errors and 720 / 2 warnings of the base), build ok.
      App: see above. FLVX CI green (47536763416 on 0c9a8fde); App branch pushed
- [x] Summary (`runs/phone-local-warm-396/summary.md`), lab report (`runs/phone-local-warm-396/lab-report.md`); lab
      DB copies, the copied fork.205 binary / dist and lab scratch removed

## Later (not in this task)

panel release with 395 (fork.206+; DB: 3 new tables only, switch default off → nothing changes until an admin turns
it on) → OTA of the entry agents that should offer it (02–06 TW window; the 9 entries run fork.184–188) → App
1.0.13-panel private prerelease (with 395's 1.0.12 changes). Any order works: an old agent never advertises
`phoneAccess`, an old App never gets a plan, an old panel never sends one.
