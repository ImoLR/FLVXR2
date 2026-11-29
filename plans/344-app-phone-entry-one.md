# 344 — App 利群汇聚: one entry picker, 手机本地 stays connected, retire 手机备线

Task `app-phone-entry-one` (Claude xhigh worker, 11-29 night TW). Build + screenshots + APK build only for A/B/C
(no tag, no panel release, no APK publish — the user approves the screenshots first). Part D (ops) approved.

## Scope
- FLVX branch `feature/3.0.27-344-app-phone-entry-one` from `maintenance/3.0.27-fork.187-my-nodes-v3` @ 69d3c4bd.
- App (ImoLR/leikwan-local-bridge) branch `feature/panel-app-1.0.11` @ 55b7712 (1.0.11-panel vc5, has PhoneForward.total).
- Release later together: panel fork.188 + APK private prerelease 1.0.11-panel.

## User feedback 11-29 night (binding)
1. 授权 has two entry pickers (「我的入口」 card + 换主入口). Only one picker; 手机本地 = an ordinary option.
2. Switching away from 手机本地 disconnects it (App setEntry("server") = ACTION_STOP). Must stay connected; only 「断开」 disconnects.
3. 阿里广州 shows 「N 条转发会少功能」 = only 「手机备线」 (old nft ports on 百度云广州 / 火山广州). Drop it everywhere + retire the ports.

## Checklist
### A — panel
- [x] A1 授权: remove MyEntryCard (desktop + H5); grant row only; 主入口 chip 「手机本地」 while this phone uses it; 换主入口 dialog = only switch
- [x] A2 入口机 → 手机本地: status pill (就绪 / 连接中 x/y / 未连接); details = first-run cards + connect bar + status + gear sheet + info
- [x] A3 换主入口 dialog, 手机本地 picked while not connected: one-line note + 「去连接」 (auto-connect on → connects at once)
- [x] A4 server entry from 手机本地: setPhoneEntry("server"), toasts without 「断开」 wording (+ 「手机本地保持连接…」 when connected)
- [x] A5 backend: 手机备线 (lkFilePhone) out of caps / whyAs / compare / ruleLimits / phone preview; CapPills; host drawer row hidden once retired; tests
- [x] A6 browser + normal user unchanged (one shot each) — round 2: a7-browser-* + a7-user / b7-user (lab user test-344)
- [x] Gates: tsc, build, eslint (changed files), go vet, go test handler + contract SQLite (+ PG -p 1 -timeout 60m), commit, push, CI green (details: round 2)

### B — App 1.0.11-panel
- [x] B1 setEntry("server") only stores the entry (no ACTION_STOP)
- [x] B2 自动连接 independent of entry: ON → connect on App open; picking 手机本地 connects at once if not connected
- [x] B3 getState unchanged; version 1.0.11-panel vc5 (> vc4) kept
- [x] B4 panel-flavor unit tests; signed APK + sha256 in runs/app-phone-entry-one/apk/ (no release)

### C — gallery (real data)
- [x] Lab panel on a prod-DB copy (unshare -n, no agents/DDNS/TG/share), App mode with the mocked bridge
- [x] Shots ①–⑦ (390 px, 100 % + 125 %, light + dark for main shots), before = prod fork.187 read-only
- [x] Gallery /root/mmwx-preview/app-phone-entry-one/ (Chinese captions); delete the DB copy

### D — ops: retire 手机备线 ports
- [x] Backups: host files/table/service (百度云广州, 火山广州 if reachable) + prod gost.db (.backup) under the run dir
- [x] Confirm nothing uses 19263–19282 (phone plan, 利群原版 App code, subs, other forwards)
- [x] Retire on 百度云广州 (+ 火山广州 if reachable); panel profile files.phone=false (no drift)
- [x] After: 1926x no DNAT; one real round trip per 利群 line via 百度云广州; host page no drift; ROLLBACK.md
- [x] Ledger row 「344 + App 1.0.11-panel」 (待发布) — updated in round 2

### Round 2 (task app-phone-entry-one-r2: finish gates, real APK, push + CI, lab 「之后」 shots + gallery)
- [x] PG handler `TestRuleAlertsEndToEnd` (round 1 PG run: `forwards: []`): pre-existing timing flake — the test
      is SQLite-only (newFlowTestEnv) and fails on the base tree 69d3c4bd too (`-count=40` ×2: base 5/80, 344 3/80 + 1/10,
      different lines 355/379/399/407/414, always an empty send list = the 2 s idle wait misses the send). Not plan 344.
- [x] PG contract `-p 1 -timeout 60m` (round 1's PG log stopped before contract): 769 s, all ok except
      `TestUserAccessCleanupContract/postgres` (user_access_cleanup_contract_test.go:284 「after the last grant: names
      active/,active/」) = pre-existing timing flake (plan 321 code, untouched by 344): reruns `-count` 5+5+15+15 per tree →
      344 3/40, base 69d3c4bd 1/40, same line; CI's 「Go Backend PostgreSQL Contract」 job passed on the branch.
- [x] App panel-flavor unit tests: 490 run, 14 failed = AppIconTest ×10 + BridgeNotificationTest ×4 (known, pre-existing);
      PanelStateTest.infoNamesTheAppTheCoreAndTheReservedHook passes (round 1's run predates the test fix in e937557).
- [x] Real signed APK with the native cores (libultra-client.so arm64-v8a + x86_64 = the 1.0.10 libs), same cert, vc5 > vc4:
      runs/app-phone-entry-one/apk/imgamer-panel-1.0.11-panel-vc5-release.apk 14,382,226 B, sha256 0743a619…d60555b,
      cert 6a78c0b2…0367 (= 1.0.10), versionCode 5 / 1.0.11-panel, v2+v3 + v4 idsig, check-apk-private --panel 0 hits.
      Same byte size as 1.0.10 (same libs, dex +64 B, signing block padded to 4 KiB); dex hash differs.
- [x] Frontend build (tsc) + eslint on changed files after host-drawer.tsx's last edit; lab dist rebuilt (eslint: 1 prettier warning in host-drawer.tsx fixed → 0)
- [x] Commit plan doc, push FLVX branch, CI green (no tag); App branch pushed (e937557 already on origin) — CI run ids in the summary
- [x] Gallery: 「完整流程」 steps 1–8 first (before = fork.187 front + App 1.0.10 mock, after = branch + App 1.0.11 mock,
      same lab DB copy, 125 % + 100 %), then ①–⑦ 「之后」 shots; every PNG checked; lab DB copies deleted.
      flow 120 PNG (lab/flow344.cjs + run-flow.sh, each pass on a fresh DB copy): before 19/19 ×2, after 21/21 ×2, 0 page errors;
      items (shots344.cjs PHASE=after via run-items.sh) 38/38; user shots after lab setup fix (阿里广州 「在线」 loop needs ~1 s).
- [x] Ledger row updated; run-dir tmp cleaned

## Notes
- Pill wording (入口机 → 手机本地 row, unchanged from plan 301): 就绪 (connected, all forwards up) / 连接中 x/y (amber) /
  未连接 (slate), plus 连接失败 (red) / 正在断开 — the server rows say 就绪 / 离线 / 未检测到.
- App feature "keep" (AppInfo.features, 1.0.11-panel) only picks the wording of the 换主入口 notes / toasts; getState unchanged.
- Part D 11-29 23:05–23:08 TW: 百度云广州 leikwan-phone-backup.service disabled + stopped (table deleted), nft file + unit
  moved to /root/flvxx-backup-20261129T145556Z-plan344-phone/retired/; panel 「采用主机现值」 (dry run on a lab DB copy
  first) → profile without files.phone / port map (+ stale override of deleted rule 540). 7 利群 lines round-trip OK
  before + after from 阿里广州; 1926x refused; diffCount 0, no drift. 火山广州 not reachable → untouched.
  Rollback: runs/app-phone-entry-one/ROLLBACK.md.
- Correction: the phone table's masquerade counter 0 did not prove 「never used」 — table ip leikwan_logswitch masquerades
  the same backup ports one priority earlier. Prerouting hits since 11-24 00:58 TW: 19263 2738 / 19264 415 / 19280 307 /
  19281 304 / 19282 256; 0 live and 0 new in 150 s before the change. The 利群原版 **lab** flavour has these ports as its
  built-in 备线 list (LabDestinations) and LogSwitchE2E0213Test (opt-in) dials 19263; pub and the im.gamer App never do.
- Prod right after part D (still fork.187): 换主入口 百度云广州 → 阿里广州 = 0 lost / 0 gained already; fork.187 now lists
  「无手机备线」 on every entry's caps (cosmetic) until fork.188 drops the pill.
- Round 2 (11-29 23:30 – 11-30 00:10 TW): the lab DB copy's 百度云广州 host snapshot is from 22:54 (before part D), so the
  lab 入口机 → 百度云广州 details still list 「手机备线 旧端口（不再使用）」; prod after D has none (ops/host-list-after.json:
  百度云广州 0, 火山广州 1 = 19047, untouched). The gallery caption says so.
- Gallery http://104.145.236.29:8791/app-phone-entry-one/ — 「完整流程」 1–8 (125 % open, 100 % folded) first, then ①–⑦.
  Lab scripts: runs/app-phone-entry-one/lab/{flow344.cjs, mockflow.js, run-flow.sh, run-items.sh, sheet.cjs, mksheets.py, gallery.py}.

## Released (11-30 00:46 TW)
- [x] Released as panel 3.0.27-fork.188 (release doc plan 345, branch maintenance/3.0.27-fork.188-phone-entry) + App private
  prerelease v1.0.11-panel (ImoLR/leikwan-local-bridge → e937557, APK sha256 0743a619…d60555b). Android build cache deleted.
