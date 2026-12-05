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
- [ ] Gates: vet, go test SQLite ./..., PG handler/repo/contract (-timeout 60m), go-gost x (race phoneaccess +
      listener/tcp), tsc 0, eslint 0 on changed files, npm build.
- [ ] Prod-copy proof (subs byte-identical vs fork.205, local-mode subs listed, hook (a) changes no existing port).
- [ ] Released in fork.206 (plan 398 = release doc).

## Prod-copy proof

(filled in below during the release)
