# 397 — 「手机本地」 default ON for all users + old-App safety gate (released in fork.206)

Task `release-fork206-395-396` (Claude high). Base: plan 396 branch `feature/3.0.27-396-phone-local-warm` @ ba77551a
(stacked on 395 @ feaef517, = fork.205 + 395 + 396). Branch `maintenance/3.0.27-fork.206-phone-local`
(worktree `flvxx-206`). Plan number 397 checked free (all origin branches, RELEASE-LEDGER, briefs/, 12-06).

## User decision (12-06 ~04:50 TW, voice, final: 「还是默认打开吧」)

- Master switch `phone_local_enabled` **default ON** (absent = on), allowlist default **所有用户** (was: off /
  仅管理员). Reason: panel not public yet, users don't have the App, so they cannot really trigger it.
- Admin keeps the overrides: switch "false" = fork.205-identical behaviour; narrow to 仅管理员 / 指定用户; exclude entries.

## Changes

- `repo.PhoneLocalOnTx`: absent row → on; only `"false"` (trimmed) → off (same rule as `sub_link_enabled`); a
  failed DB read → off (safe side).
- `phone_local_users`: `""` / `"all"` → every user (default); `"admins"` → admins only (stored explicitly now);
  `"1,5,9"` → list. admin/save `mode=admins` and an empty 指定用户 list store `"admins"`. admin/get reports `all`
  for the empty value.
- **Safety gate (hook b):** a 手机本地 (`entry_mode=local`) subscription rewrites FLVX forward nodes to
  `127.0.0.1:<phone port>` only when ALL of: module on, owner allowed, **owner has a registered phone**
  (`phone_local_device` row = the 1.0.13 App called `/phone-local/plan`; App ≤ 1.0.12 never does), and the forward's
  entry is ready (`phone_local_entry.state = ok` = a capable `phoneAccess=1` agent confirmed its listener, not
  excluded, not remote, IP host). Otherwise the node slice is returned unchanged (byte-identical render). Without a
  device no port book rows are written either (plView is not reached).
- Frontend: 系统设置 switch `defaultValue "true"`, settings card shown unless `"false"`, admin card radio default
  「所有用户（默认）」.
- Tests: switch-off-identical tests now set the switch explicitly (`"false"`, `" false "`); on/push test narrows to
  admins explicitly; new `TestPhoneLocalDefaultsOnForAllUsers` + `TestPhoneLocalSubNeedsRegisteredPhone`.

## Checklist

- [x] Default ON (backend + config page) and allowlist default = all users; admin override kept.
- [x] Safety gate: local-sub rewrite needs the owner's registered phone + ready entry; unit tests.
- [x] Gates: vet 0; go test SQLite ./... 30/30 ok; PG (`-timeout 60m`) handler 642 s / repo 901 s / contract 1029 s ok;
      go-gost x race phoneaccess/... + listener/tcp ok, socket + service ok; tsc 0; eslint 0 errors on the 3 changed files
      (2 prettier warnings at config.tsx:118/730, pre-existing lines); npm build ok.
- [x] Prod-copy proof (subs byte-identical vs fork.205, local-mode subs listed, hook (a) changes no existing port).
- [x] Released in fork.206 (plan 398 = release doc), panel swap 12-06 05:38:54–05:39:02 TW.

## Prod-copy proof

Prod DB copy 12-06 04:54 TW (sqlite online backup, quick_check ok). fork.205 = `/app/paneld` copied out of the running
prod container; fork.206 = this branch's `cmd/paneld`. Both started at the same time on separate copies inside
`unshare -n` (loopback only — no DDNS / TG / agent traffic can leave), same Host header, 7 client UAs (Shadowrocket,
clash-verge, ClashMetaForAndroid, v2rayN, NekoBox, sing-box, browser). Script `runs/release-fork206-395-396/work/subcmp-inner.sh`.

- **Who uses local mode:** 11 subscriptions, **all `entry_mode=main`, none local**, no `phone_local_*` vite_config keys.
  Pullers (last_pull_client): Clash Verge (usb2, ns-hajimi ×2, umrrr), v2rayN (ns-summer-ovo, liuchen), NekoBox (imolr
  利群汇聚, test-ns-fx), Shadowrocket (imolr khalilgao), Clash Meta (wings), ken never pulled. Nobody has App 1.0.13
  (no `phone_local_device` can exist before fork.206), so every puller lacks the capability.

| scenario | fork.206 DB state | renders | result |
|---|---|---|---|
| asis | prod copy as is (switch absent = ON, users = all) | 11 subs × 7 UAs = 77 | **77/77 byte-identical** |
| local | every sub forced to `entry_mode=local` in both copies | 77 | **77/77 byte-identical** |
| localready | + `phone_local_entry` state ok on all 9 entries carrying forwards (= after the OTA) | 77 | **77/77 byte-identical** (no registered phone) |
| localdevice (positive control) | + one `phone_local_device` for usb2 | 77 | 71 same; **only usb2's sub (6 UAs) differs**: its FLVX nodes → `127.0.0.1` |

- **Hook (a) / ports:** after both panels ran on the copies, every port column of the 27 tables that have one
  (forward_port, chain_tunnel, landing_node, landing_server, line_monitor_port, forward_chain_node, node_deployed_inbound,
  leikwan_rule, node …) is identical between fork.205 and fork.206 (asis and localready). No phone port exists until a
  capable agent + allowed user with a registered phone (plDesired needs tokens) — so no allocator changes at
  startup / redeploy; only NEW forward AUTO picks of an allowed user avoid that user's ports on other entries.
- **Schema:** fork.206 adds only `phone_local_entry`, `phone_local_device`, `phone_local_port` (+ their 6 indexes);
  every other table / index identical.
