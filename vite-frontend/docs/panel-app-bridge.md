# im.gamer App ↔ panel bridge (v1)

Same file in both repos: FLVX `vite-frontend/docs/panel-app-bridge.md` and leikwan-local-bridge
`docs/panel-app-bridge.md`. Change both together. FLVX plan 294 (v0, 2026-11-22), plan 297 (round 2, 2026-11-23),
plan 301 (1.0.10-panel, 2026-11-24: 手机本地 = the VPS stack — see the last section).

## What it is

The im.gamer Android App (flavor `panel`, applicationId `com.localbridge.leikwan.panel`, 1.0.10-panel / versionCode 4)
is a WebView of the owner's own FLVX panel plus the phone's own LeiKwan client (the shared connect engine of 重仓利群:
BridgeService, leases, warm pool, run log). The panel page drives the phone's local link through this bridge.

**Plan 297 rule: on 利群汇聚 the App and the browser behave the same (fork.162 is the standard). The only difference:
the App has one extra entry 「手机本地」** (admin only this round; normal users see the web page as is).

- **App vs browser** is decided only by the injected object `window.panelApp` — never by the User-Agent.
  Browsers (desktop or phone) never have it, so they never show 手机本地 (not in 入口机, not in 换主入口) or the App nav.
- In App mode the panel nav shows only 利群汇聚; login, 个人中心 and the 订阅 editor (from 生成订阅 「详细设置」) open too.
- The local link never depends on the panel: everything the core needs (客户端 ID, Agent Token, vendor leases, run
  log, the entry choice) lives on the phone. If the panel cannot be reached, the App shows a small native fallback page
  with the local status and 断开 / 重连.
- In App mode the panel registers **no service worker** and unregisters an old one (plan 299, `admin-main.tsx`): an
  offline load must fail so the fallback page shows (a cached shell would load with every API call failing).
- While the App is in the background the WebView is paused (`onPause` + `pauseTimers`), so the page does not keep
  polling the panel; it resumes when the App comes to the front (plan 299, 1.0.9-panel).

## Transport and security

- The App calls `WebViewCompat.addWebMessageListener(webView, "panelApp", rules, listener)` (androidx.webkit,
  feature `WEB_MESSAGE_LISTENER`). `rules` = exactly one origin: the saved panel origin (`https://host[:port]`).
  The object is injected only into documents of that origin; frames are never served (`isMainFrame` required).
- Every message is re-checked in the listener: `sourceOrigin` must equal the saved origin and `isMainFrame` must be
  true; anything else is dropped and run-logged (`DEST_REFUSED`, site `panel_bridge`). No `addJavascriptInterface`.
- If the WebView lacks `WEB_MESSAGE_LISTENER` (very old system WebView) the App shows the panel without the bridge
  (= browser behaviour) and a native notice 「系统 WebView 太旧，手机本地不可用」. There is no fallback interface.
- The panel origin is entered by the user on the first-run page (https only, no path, no userinfo). It is the only
  new destination: `Destinations.panel(url)` allows exactly that scheme/host/port. The WebView refuses every other
  network request it sees (`shouldInterceptRequest` → empty 403) and opens other-origin links in the system browser
  (service-worker fetches and WebSockets bypass `shouldInterceptRequest`; the page registers no service worker in App mode).
- Credentials never cross the bridge: the page can only ask the App to open its native credential dialog.

## Wire format

JSON strings both ways. `v` = protocol version (1). Unknown `v` → ignored.

```
page → App   {"v":1,"id":7,"method":"connect","params":{}}
App → page   {"v":1,"id":7,"ok":true,"result":{…}}
App → page   {"v":1,"id":7,"ok":false,"error":{"code":"credentials","message":"先填商家的客户端 ID 和 Agent Token"}}
App → page   {"v":1,"event":"state","data":PhoneState}            (push, no id)
```

The page sends with `window.panelApp.postMessage(json)` and listens with
`window.panelApp.addEventListener("message", e => e.data)` (or `onmessage`). Replies go to the frame that asked
(`replyProxy`); `state` events go to the last frame that called `getState`.

## Methods

| method | params | result | notes |
|---|---|---|---|
| `getInfo` | – | `AppInfo` | app/core versions, device name, origin, reserved calls |
| `getState` | – | `PhoneState` | also subscribes this page to `state` events |
| `getEntry` | – | `{entry}` | plan 297: this phone's entry, `"local"` (手机本地) or `"server"` (default) |
| `setEntry` | `{entry: "local" \| "server"}` | `PhoneState` | plan 297: picked in 授权 → 换主入口; see below. Anything else → `bad_request` |
| `connect` | – | `PhoneState` | manual 「连接」: no credentials → `credentials` error; **allowed with the battery not 无限制** (plan 297) |
| `disconnect` | – | `PhoneState` | = 停止 (all local ports close) |
| `setAutoConnect` | `{on: bool}` | `PhoneState` | 「打开 App 自动连接」, per phone, **default off** (plan 297) |
| `setWarm` | `{on: bool}` | `PhoneState` | 预热池 (same switch as 重仓利群's) |
| `getLog` | `{maxChars?: int}` | `{text, bytes, truncated}` | tail of the run log (≤ 64 k chars by default) |
| `copyLog` | – | `{copied: bool}` | whole run log (≤ 200 k chars) to the clipboard, natively |
| `shareLog` | – | `{shared: bool}` | Android share sheet (text) |
| `openBatterySettings` | – | `{opened: bool}` | the 无限制 request dialog / app settings |
| `editCredentials` | – | `{saved: bool}` (1.0.15: + `verified`, …) | native dialog: 客户端 ID + Agent Token (stored on the phone only); 1.0.15-panel: + the 转发管理 API 令牌, and its 「连接」 only checks the three keys (below) |
| `changePanel` | – | `{opened: true}` | back to the native first-run page (change the panel address) |
| `speedTest` | reserved | error `not_implemented` | 本机测速 hook, not built yet |

Error codes: `credentials` (没填客户端 ID / Agent Token), `busy`, `not_implemented`, `bad_request`, `failed` (message
says why). (`battery` is no longer returned: the battery gate applies to the automatic connect only.)

### Entry choice and connecting (plan 297)

- The entry is **phone-only**: stored in the App (`panel_app` prefs, key `entry`), never written to the server grant.
  The server 主入口 keeps serving the user's other devices; the web page always shows the server 主入口.
- `setEntry("local")`: saves it; if 「打开 App 自动连接」 is on, connects at once under the auto-connect rules (account
  saved, battery 无限制 — otherwise `autoConnectBlocked` says why). If it is off, the page shows 「连接」.
- `setEntry("server")`: saves it and disconnects 手机本地 (it is no longer the entry). **1.0.11-panel (plan 344,
  feature `keep`): only saves it — 手机本地 stays connected; only `disconnect` (the panel's 「断开」) disconnects.**
- App start (and coming back to the App while the last auto-connect was blocked): auto-connect runs only when the entry
  is `local`, auto-connect is on, the account is saved and the battery is 无限制. **1.0.11-panel: whatever the entry is**
  (auto-connect on + account + battery 无限制).
- Plan 344 (panel): connecting / 断开 / the first-run cards / the gear live in 入口机 → 手机本地 (its 「＋」 details);
  授权 has no 「我的入口」 card — the grant row's 换主入口 dialog is the only entry picker.
- Manual `connect` never waits for the battery: the connect panel's battery block turns red instead.
- Plan 390 (panel only, same calls, every bridge-v1 App): the 商家账号 first-run card opens a sheet that follows the
  `state` pushes (未填 / 未连接 / 连接中 + `stage` / 已连接 = `connected`, or `partial` with `ready > 0`).
  `editCredentials` → `{saved: true}` while not running → the page sends the same manual `connect` as the connect
  bar; `{saved: true}` while running → no `connect` (the App keeps the new account for the next connect and toasts
  「已保存，下次连接时生效」); `{saved: false}` → nothing. A `failed` state whose `error` is about the account
  (「认证或授权失败」 / 「还没有填写账号」 / 401 · 403 「请检查客户端 ID、令牌」) highlights 「修改账号」.
  **Replaced by plan 415** (below): the card follows the account check, the sheet never connects.

## Types

```ts
interface PhoneState {
  connection: "idle" | "connecting" | "connected" | "partial" | "failed" | "disconnecting";
  running: boolean;            // the service runs (断开 offered; also while it retries after a failure)
  stage?: string;              // 读取账号 / 连接商家 / 等待商家授权 / 启动入口
  ready: number; total: number;
  error?: string;              // Chinese: 「连接失败 · 原因」
  errorCode?: string;
  startedAt?: number; updatedAt: number;
  forwards: {
    forwardId: number; name?: string; route?: string;
    localPort: number;         // 127.0.0.1:<vendor port>, no offset
    state: "ready" | "connecting" | "failed" | "off";
    reason?: string;
    warm?: boolean | null;     // null = 预热 not supported for this forward
    udp?: boolean;
  }[];
  entry: "local" | "server";   // plan 297: this phone's entry (default server)
  autoConnect: boolean;        // default false (plan 297)
  autoConnectBlocked?: string; // why it did not run (电池 / 账号)
  warm: { on: boolean; supported: boolean };
  battery: { unrestricted: boolean };
  credentials: { set: boolean; clientIdHint?: string };   // hint = last 3 digits
  logBytes: number;            // ≤ 2 MiB
}

interface AppInfo {
  app: { name: string; version: string; versionCode: number; flavor: "panel" };
  core: { version: string; agentVersion?: string };       // agentVersion = what we report to the vendor
  device: { name: string };
  bridge: 1;
  origin: string;
  reserved?: string[];         // ["speedTest"]
}
```

## What the panel does with it (plan 297)

- **入口机**: exactly the web (fork.162) — the list, 「＋」 / tap = the details drawer, no selecting there. The App adds
  one row 「手机本地」 first; its drawer lists its modules in the same capability schema as a server entry (预热池 on,
  no 首包过滤 / 日志快切 / 快切触发 / 手机备线) plus the phone parts: per-专线 local port + state + reason, run log
  查看 / 复制 / 分享, App + core versions, 商家在线设备 x/y (from the panel's vendor usage view), credentials dialog,
  「打开 App 自动连接」.
- **Switching entry only in 授权 → 换主入口** (admin's own grant): the App's options gain 「手机本地」 with the
  per-forward preview (`POST leikwan/grant/preview {userId, local: true, phone: {warm, app}}`). Picking it =
  `setEntry("local")`, no server write. Picking a server entry = `setEntry("server")` + the normal fork.162 flow when
  it differs from the server 主入口 (if it equals it: no server write).
- While 手机本地 is the entry: the 授权 card shows 主入口 手机本地 (+ 「其他设备 <server 主入口>」) and the connect
  panel (state, 连接 / 断开, 「打开 App 自动连接」, the three tips 电池设为「无限制」 / 节点地址改成 127.0.0.1 /
  分应用代理里绕过, short notes). Own forward rows follow the phone: address `127.0.0.1:<vendor port>`, chips from the
  phone's capability (`leikwan-rule/list {phone}` → `phoneLimits`), grey 「手机本地未连接」 while not connected;
  复制链接 = `leikwan-rule/link {id, local: true}`.
- **Subscriptions** follow the entry they were made / updated under (`user_subscription.entry_mode` main | local):
  生成订阅 in the App while the entry is 手机本地 offers 「新建手机本地订阅」 / 「把这条改成手机本地」
  (`leikwan-rule/sub {entry: "local", action: "create" | "convert"}`); a 手机本地 sub's 利群 nodes are
  `127.0.0.1:<vendor port>` and it carries the 「手机本地」 badge (derived from entry_mode, never the name; client title
  「<name> · 手机本地」) in every list. 「改成跟主入口」 (App or browser, also the 订阅 editor's 「利群入口」 row) drops
  the badge and the nodes follow the server 主入口 again. No `?lk=` URL parameter any more.
- **Admin is not held by 「只开主入口」**: an admin's forwards are open on every 利群入口 (only vendor client limits
  apply). Normal users: unchanged.

## Vendor device slot

The vendor identity (AndroidKeyStore EC key + no_backup files) is per app installation and per applicationId, so the
im.gamer App is **one more vendor device** on the account, separate from 重仓利群 / 利群原版 on the same phone. The
drawer shows 商家在线设备 x/y and warns when the account is full. The three apps listen on the same vendor ports:
run only one of them at a time.

## Plan 301 (1.0.10-panel): 手机本地 runs what the VPS entries run

Until 1.0.9-panel the App's data plane was 重仓利群's (预热池 only). From 1.0.10-panel it is 利群原版's protection
engine (日志快切 v12 = the Baidu port, LogSwitchRelay; shared source `app/src/protect`) driven by a **phone plan** the
panel hands out: per forward 日志快切 on/off, the 备线 address, pool sizes and the return check, plus the global
trigger modes and the v12 pool rules — the same values the panel writes into 百度云广州's files. Still one bridge
version (`v: 1`); new calls are announced in `AppInfo.features` (1.0.9-panel has none → the panel shows the old caps).

```ts
interface AppInfo { …; features?: string[] }   // 1.0.10-panel: ["warm","logswitch","triggers","backup","plan","diag","tcpPing"]
                                                // 1.0.11-panel: + "keep" (plan 344: setEntry("server") keeps 手机本地 connected)
                                                // 1.0.12-panel: + "warmms" (plan 395: forwards[].warmStats, below)

interface PhonePlan {
  v: 1;
  ref: string;                 // the 利群入口 whose values these are, e.g. "百度云广州" (shown on the phone)
  updatedAt: number;           // ms; the App keeps the newest it was given
  global: {
    triggers: Record<string, "switch" | "record" | "off">;   // LogSwitch.TRIGGERS keys; missing key = App default
    holdS?: number; leaseSettleS?: number; returnCheckS?: number;
    warm: { standby: number; paceMs: number; bytes4: boolean; zeroFin: boolean; burst: false };
    coalesce: boolean;
  };
  forwards: {
    forwardId: number;
    port: number;              // the vendor port (= local port on 127.0.0.1)
    logswitch: boolean;        // 日志快切 to `backup`
    backup: string;            // "ip:port" of the 备线 forward's entry (IP literal only; "" = none)
    warm: number;              // main pool (0 = no 预热)
    backupWarm: number;        // backup pool (switched); idle standby = global.warm.standby
    returnCheck: boolean;
  }[];
  entries: { name: string; host: string }[];   // the 利群入口 IPs (tcpPing 本机 → 入口 only)
}
```

| method | params | result | notes |
|---|---|---|---|
| `setPlan` | `PhonePlan` | `{applied: bool, unchanged: bool, forwards: int, ref, refusedBackups: int}` | stored on the phone (prefs `panel_plan`), applied at once (`settingsChanged`: no reconnect, fronts swap). **Same content as the stored plan (`updatedAt` aside) → `{applied: true, unchanged: true}`, nothing stored, nothing re-applied** (the panel sends it on every page load). Different content with an older `updatedAt` → `applied: false`. Invalid → `bad_request` |
| `diag` | `{forwardId}` | `PhoneDiag` | 手机本地 诊断: ≤ 3 TCP handshakes (1.5 s each) to the relay ingress the core uses (else the fastest current lease entry) and to the 备线; 全程 from the core's status (latest_tcp / active_udp, like the VPS status file). No addresses in the reply. Off the UI thread, reply ≤ 10 s; one at a time (+ 4 waiting, more → `busy`) |
| `tcpPing` | `{host, port, count?≤5, timeoutMs?≤3000}` | `{ok, avgMs, loss, count}` | 本机 → 入口 for a server entry: only `host` ∈ plan.entries and `port` ∈ plan.forwards[].port; anything else (or no plan yet) → `bad_request` (fixed destinations rule). `count` clamped 1–5 (default 3), `timeoutMs` 200–3000 (default 1500) |

```ts
interface PhoneDiag {
  forwardId: number; found: boolean; state?: string;
  ingress?: { ok: boolean; avgMs: number; loss: number; inUse: boolean };     // 手机 → 专线入口
  total?: { source: "udp" | "tcp"; rttMs: number; ageS: number; loss?: number }; // 手机 → 落地 (the core)
  backup?: { ok: boolean; avgMs: number; loss: number };                       // 手机 → 备线入口
}
```

PhoneState additions (1.0.10-panel):

```ts
forwards[i].protect?: "logswitch" | "warm" | "off";   // what runs in front of the core on that port
forwards[i].switched?: boolean;                       // 日志快切: new connections go to the 备线 now
forwards[i].backup?: boolean;                         // a 备线 is set for it (from the plan)
plan?: { ref: string; updatedAt: number; forwards: number } | null;
```

Details as built (1.0.10-panel; App repo `app/src/panel/PanelPlan.java`, `PanelPlane.java`, `PanelDiag.java`):

- **Validation** (`bad_request` with a short Chinese reason): `v` = 1; `updatedAt` a whole number > 0; `forwards` an array
  of ≤ 64, each `forwardId` a whole number > 0 (no duplicates) and `port` 1–65535; a present trigger key must be
  `switch` / `record` / `off`; `holdS` 1–300, `leaseSettleS` 0–600, `returnCheckS` 0.1–30; booleans must be booleans;
  `ref` ≤ 32 characters. Clamped instead: `warm` / `backupWarm` / `warm.standby` to 0–16, `warm.paceMs` to 20–2000.
  Unknown keys are ignored; `burst` is never on (not part of the phone). Missing global values = the engine defaults
  (Baidu's: hold 30 s, settle 30 s, return check 2.5 s, standby 2, pace 100 ms, bytes4 / zeroFin on, coalesce off).
- **A 备线 the App will not dial** — a host name, a missing port, or a loopback / unspecified / multicast / link-local /
  broadcast address — is refused **for that forward only**: it runs as if `logswitch: false` (预热池 with its `warm`),
  `forwards[i].backup` is false, the reply counts it in `refusedBackups`, the run log gets `DEST_REFUSED · panel_plan`.
  The rest of the plan applies. An entry whose `host` is not an IP literal is dropped (it can't be pinged).
- **What runs per forward** (`forwards[i].protect`): `logswitch` = the plan says `logswitch` with a valid `backup` and the
  forward carries TCP; else `warm` = the 预热池 switch is on and the plan's `warm` > 0 (pool size = that `warm`); else
  `off` (the core on its own port). A forward the plan does not list (or no plan at all) = 1.0.9-panel: `warm` (4) while
  the switch is on. 预热池 switch off → `logswitch` keeps running with pools 0; `warm` forwards go `off`.
  `forwards[i].warm` = pools really run there. A use port another app holds → `state: "failed"` with the reason.
- **The plan is cleared** when the App's panel address is changed (换面板地址): the new panel sends its own.
- **Run log**: one `连接保护` line per applied plan (「已应用面板下发的手机方案（参照 ref） · N 条转发」, no addresses);
  日志快切 on / off / skip / … lines as 利群原版 (at most one a minute per forward and kind).
- **`diag`**: `state` = that forward's PhoneState state (`ready` / `connecting` / `failed` / `off`); `found` = the plan
  or the phone knows the forward. `ingress` is left out when there is no current lease entry (not connected);
  `inUse: false` = the core named no current entry, so the fastest one was measured (one handshake each, the rest on it).
  `total.source`: `udp` only with answered probes (`probe_sent` > 0 and `probe_received` > 0; then `loss`), else `tcp`;
  an rtt ≤ 0 or > 2000 ms is no measurement (no `total`); `ageS` = seconds since the core's `selected_at`, -1 unknown.
  `backup` only when the plan has a 备线 for it. A target that times out is not tried again (the rest count as lost).
  Errors: `bad_request` (no / bad `forwardId`), `busy`, `failed`.
- **`loss` is a percentage** (0–100, one decimal) in `diag` and `tcpPing`; `avgMs` has one decimal (0 when none
  answered); `tcpPing.count` = the handshakes asked for.

Destinations: a plan's `backup` and `entries` addresses are IP literals the owner's own panel designated; the App adds
exactly those `ip:port` pairs (backups) and `entry ip` + forward ports (tcpPing) to its allowlist and nothing else.
Names are refused (never resolved). The vendor host, lease entries and loopback are unchanged.

The panel pushes the plan (`POST leikwan/phone/plan`, admin) whenever 利群汇聚 opens in the App and when it changes.
Without a plan the App runs 预热池 only (as 1.0.9-panel). 首包过滤 is not a phone module and is never shown
(plan 301: hidden everywhere in the UI; on the phone only this phone's own apps reach the ports, so `eof1s` acts).

## 1.0.12-panel (versionCode 6, FLVX plan 395): the 预热池 saving per forward

`AppInfo.features` + `"warmms"`. `getState().forwards[i].warmStats` — only while connected and with the 预热池 on for
that forward (`warm: true`); absent otherwise and in older Apps (the page then keeps its 「预热」 / 「不预热」 chip):

```ts
interface WarmStats {          // the same object as the 利群 front's warm-ms.json per forward (FLVX plan 395)
  size: number;                // pool size now (0 = none)
  warmN: number;               // streams that took a pooled connection (last hour)
  missN: number;               // streams with first bytes that found none (empty / resting / paused)
  deadN: number;               // of warmN: the pooled connection was dead (no reply, ended within 3 s, client waiting)
  takeMs: number;              // sum: first bytes → pooled connection handed over
  lostMs: number;              // sum over deadN: first byte → that end
  coldN: number;               // 现连 readings in the hour (one per new TCP selection of the core)
  coldMs: number;              // their median: the core's latest_tcp.rtt_ms (> 2000 / ≤ 0 dropped)
  windowS: 3600;
}
```

The page shows 「📱 预热 −N ms」 (saved = coldMs − (takeMs + lostMs + deadN × coldMs) / warmN, ≥ 10 warm and ≥ 3
readings, else 「预热中 · 数据不足」), `vite-frontend/src/pages/leikwan/panel/warm-ms.ts`. Counted by both engines on
the streams they carry (WarmRelay for 预热池, LogSwitchRelay's primary path for 日志快切; the 备线 path is not
counted); 现连 samples come from the core statuses the plane already receives. Fixed size per forward (12 × 5 min +
32 readings), no timer, no thread, no connection; nothing in 重仓利群 / 利群原版 (no tally there).

## 1.0.13-panel (versionCode 7, FLVX plan 396): 手机本地 for FLVX forwards (module `phone_local_enabled`)

`AppInfo.features` + `"phonelocal"`, `AppInfo.device.id` (random 32-hex install id, stable). Wire protocol FPA1 and the
pool rules: FLVX `go-gost/x/phoneaccess/protocol.go` + the Go reference engine `go-gost/x/phoneaccess/client` (the App
ports it 1:1; the lab simulator `fpa1lab panel` runs the Go one).

```ts
interface PhoneLocalPlan {      // POST /api/v1/phone-local/plan {deviceId, deviceName} (the page fetches, then setLocalPlan)
  v: 1; enabled: boolean; updatedAt: number; token: string;          // token = this device's FPA1 credential
  params: { floor: 2; ceil: 8; idleSleepS: 300; ageMinS: 90; ageMaxS: 110; maxDials: 4 };   // panel-pushed
  entries: { nodeId: number; name: string; host: string /* IP literal */; port: number /* phone-access */; pin: string /* sha256 of the cert DER */ }[];
  forwards: { forwardId: number; name: string; nodeId: number; entryPort: number; localPort: number; remapped: boolean; udp: boolean }[];
  reserved: number[];           // 利群 ports of this user (the 利群 engine binds them; never bound here)
}
interface LocalState {          // getState().local (absent without a plan)
  on: boolean;                  // the device switch 「转发预热」 (gear page, default on)
  running: boolean;
  entries: { nodeId; name; connected: boolean; pool: number; dialing: number; want: number; sleep: boolean; coldMs?: number; lastError?: string }[];
  forwards: { forwardId; localPort; state: "ready" | "failed" | "off"; busy?: boolean; reason?: string; streams: number; warmStats?: WarmStats }[];
}
```

| method | params | result |
|---|---|---|
| `setLocalPlan` | `PhoneLocalPlan` | `{applied, unchanged, forwards, refused}`; same content as the stored plan → `unchanged: true` (the page sends it on every App start / 转发 page); `enabled: false` → stop + clear |
| `setLocalWarm` | `{on}` | `LocalState` |

- Per forward a TCP listener on `127.0.0.1:<localPort>` (+ UDP straight to `host:entryPort`); per entry one pool of FPA1
  conns (TLS, pinned, token; a stream names the forward). Miss / 转发预热 off / no phone-access port → direct TCP to
  `host:entryPort` = today's path. A pooled conn with no ack in clamp(3 × cold, 0.8–3 s) → replay on a direct dial.
- Pools wake on a stream, sleep after `idleSleepS` without streams and at screen-off (0 conns, no timer), flush on a
  network change; no keepalive / probe connection ever.
- `busy: true` (another app holds the port) → the page calls `POST /api/v1/phone-local/port-busy {deviceId, forwardId,
  port}` → next free port of 42000–42999 → new plan → `setLocalPlan` → 「请在代理客户端里刷新订阅」.
- `warmStats` = the plan 395 object (cold = TCP connect of refill / direct dials, median of the hour); the 转发 page
  (App nav gains 「转发」 while the module is on for the user) shows 「📱 预热 −N ms」 with the phone hop first.
- Destinations: exactly the plan's `host:port` (pool) and `host:entryPort` (direct TCP / UDP), IP literals only.

## 1.0.15-panel (versionCode 9, FLVX plan 415): 商家账号 「连接」 only checks the three keys + the whole panel in the App

`AppInfo.features` + `"credVerify"`, `"saveFile"`, `"windows"`.

**`credVerify`** (user 12-13: after 填写账号 the sheet sat on 连接中; ADDENDUM-1 12-13 ~20:40: all three vendor keys in
one dialog, only 「已认证」 shown). The native 商家账号 dialog holds **three keys**, all required, each with a one-line
where-to-copy hint: **客户端 ID** + **Agent Token** (商家「客户端」页, CredentialStore — what the real connect uses) and
the **转发管理 API 令牌** (商家「账户安全 → API 令牌」, stored encrypted in `ForwardApiStore` like the pub flavor's,
prefilled masked when saved; never sent to the panel, `getState()` only carries `apiTokenSaved`). Its main button is
**「连接」** and it only **checks the keys** — it never connects 手机本地 (no lease, no heartbeat, no core, no
BridgeService, no warm pool). 「正在认证…」 (button off, one check per tap, no retry loop). What one check sends (all to
`v3.leikwanhost.com`; the API 令牌 first: it enrolls nothing):

| 手机本地 | API 令牌 (v1 user API, `ForwardApi`, ApiBudget) | 客户端 ID + Agent Token (same `VendorProtocol` code / headers / identity as the real connect) |
|---|---|---|
| not running | `GET /api/v1/user/services` + `GET /api/v1/user/devices` | `POST /api/client/devices/challenge` + `POST /api/client/devices/identity/enroll` **only when this phone has no valid device session for this pair** (stored; the later real connect reuses it), then **one `GET /api/client/configs/pull`** |
| running, same pair, link healthy | the same two GETs | nothing (the live link checks the pair every round) |
| running, same pair, still connecting | nothing (`code: "connecting"`) | nothing |
| running, another pair, link healthy | the same two GETs | **one `POST /api/client/devices/challenge`** (no `X-Device-Session`, no enroll, nothing stored — an enroll of the same device id could replace the live link's session) |
| running, another pair, link not healthy | nothing (`code: "busy"`) | nothing |
| a `retry_after` / 429 / limit hold runs (client API and v1 user API each keep their own) | nothing until it ends (`code: "rate_limited"`) | nothing |

- 客户端 ID ↔ API 令牌 same account: **not checked**. `devices` carries `clients[].client_id` (+ `devices[].client_id`),
  but it is only known to list a client with online devices; a phone checking before its first connect is exactly a
  client that may be missing there, so a missing ID proves nothing. `services` has no client id.
- All keys pass → the dialog closes, toast 「已认证」 (running + other keys: 「已认证，下次连接时生效」).
- Not passed → the dialog stays open with **one** red reason **naming the key**: 「客户端 ID 不对…」 / 「Agent Token
  不对（HTTP 401 · …）」 / 「API 令牌不对（HTTP 401 · user_auth_failed）…」 (a format problem is caught before anything is
  sent, also 「API 令牌」 = Agent Token); network / 5xx / 426 / limits say 「…不是账号问题」 and the button turns 「重试」
  after 3 s. The keys stay saved (unverified). 取消 cancels a running check.
- `editCredentials` → `{saved: false}` (closed without 「连接」) | `{saved: true, verified: true, changed}` |
  `{saved: true, verified: false, code, message, changed}`; `code` ∈ `bad_client_id`, `bad_agent_token`,
  `bad_api_token` (the key to fix), `network`, `rate_limited`, `client_outdated`, `vendor_error`, `connecting`, `busy`,
  `cancelled`, `failed`; `changed` = other keys than before. No count in the reply. Opened by the page it never
  connects; opened by the App's own `connect` without an account (that call answered `credentials`) a pass starts
  the connect that was asked for.
- The mark lives on the phone (prefs: a SHA-256 over **all three keys**, the time, the pull's count — never a key): it is
  set **only by this dialog's check** (a real connect's control success sets nothing); saving other keys drops it at
  once (any key changed → 未认证); an account refusal (401 / 403 auth codes) at the real link's pull stage clears it; a
  network / limit failure of the same keys keeps it.
- `PhoneState.credentials` + `verified: bool`, `apiTokenSaved: bool`, `failure?: {code, message, at}` (the last check of
  these keys that did not pass; not for waits / cancels), `verifiedAt: ms` / `forwards: int` (internal; the page shows
  neither). `set` stays 「客户端 ID + Agent Token saved」 (what a connect needs).
- The 「打开 App 自动连接」 switch works as before on App start; the 1.0.9 「account saved → the waiting auto-connect
  goes on」 step is gone (a saved account only clears `autoConnectBlocked`).
- Panel (plan 415): the 商家账号 card is 未填 / 未认证 (amber ⚠) / **已认证** (green ✓) — it no longer follows the
  connection (连接中 / 已连接 are the connect bar's); the sheet never calls `connect` (with any App version): 未认证 →
  the red reason (or 「还差转发管理 API 令牌」 for keys saved by an older App) + 「修改」 + 「认证」 (= `editCredentials`
  again), 已认证 → **「✓ 已认证」 only** (no count, no time) + 「修改」 + 「我知道了」 (shatter); the ⚙ row says
  已认证 / 未认证 / 未填. Apps without `credVerify` (1.0.9–1.0.14, dialog button 保存, two keys): `{saved: true}` →
  「已保存」 ✓, no connect either. The connect bar's own quick-fix sheet (连接 without an account) still connects after
  a fill, unless the reply says `verified: false`.

**`saveFile`** `{name, mime, data}` → `{saved, bytes?}`: a panel export (the backup JSON) through the system
「保存到」 page (`ACTION_CREATE_DOCUMENT`, no storage permission). `name` ≤ 120 chars, no path / control characters;
`mime` ∈ application/json, text/plain, text/csv, image/png; `data` = base64 ≤ 48 M chars, decoded only after the
user picked a place. `{saved: false}` = backed out. Without the feature the page says 「请更新 App，或在电脑浏览器里
导出」.

**`windows`**: the WebView has a chrome client: JS `confirm` / `alert` use the system dialogs (before: silently
「取消」), `<input type=file>` opens the system picker (备份恢复 / 导入), `target=_blank` / `window.open` never make a
second WebView — a throwaway view (every request refused) only learns the URL: the panel's own pages load in the App,
other `http(s)` pages open in the system browser, anything else is refused (`panel_window`). A download link → a toast
(「请在电脑浏览器里打开面板下载」). Fixed destinations unchanged: the WebView loads only the panel origin.

**The whole panel (panel side)**: App mode shows the same menu / pages as a phone browser for that account (plan 294's
「only 利群汇聚」 filter and its redirect are gone); 利群汇聚 stays where the browser shows it (admins, users with a
grant) and leads the bottom nav (admin: 利群汇聚 仪表盘 转发 隧道 节点 + 更多). The App still opens `/leikwan`; a user
without 利群汇聚 goes on to 仪表盘. The plan-396 手机本地 bits stay on the normal 转发 page. Service worker stays off.
