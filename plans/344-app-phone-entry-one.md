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
- [ ] A1 授权: remove MyEntryCard (desktop + H5); grant row only; 主入口 chip 「手机本地」 while this phone uses it; 换主入口 dialog = only switch
- [ ] A2 入口机 → 手机本地: status pill (就绪 / 连接中 x/y / 未连接); details = first-run cards + connect bar + status + gear sheet + info
- [ ] A3 换主入口 dialog, 手机本地 picked while not connected: one-line note + 「去连接」 (auto-connect on → connects at once)
- [ ] A4 server entry from 手机本地: setPhoneEntry("server"), toasts without 「断开」 wording (+ 「手机本地保持连接…」 when connected)
- [ ] A5 backend: 手机备线 (lkFilePhone) out of caps / whyAs / compare / ruleLimits / phone preview; CapPills; host drawer row hidden once retired; tests
- [ ] A6 browser + normal user unchanged (one shot each)
- [ ] Gates: tsc, build, eslint (changed files), go vet, go test handler + contract SQLite (+ PG -p 1 -timeout 60m), commit, push, CI green

### B — App 1.0.11-panel
- [x] B1 setEntry("server") only stores the entry (no ACTION_STOP)
- [x] B2 自动连接 independent of entry: ON → connect on App open; picking 手机本地 connects at once if not connected
- [x] B3 getState unchanged; version 1.0.11-panel vc5 (> vc4) kept
- [x] B4 panel-flavor unit tests; signed APK + sha256 in runs/app-phone-entry-one/apk/ (no release)

### C — gallery (real data)
- [ ] Lab panel on a prod-DB copy (unshare -n, no agents/DDNS/TG/share), App mode with the mocked bridge
- [ ] Shots ①–⑦ (390 px, 100 % + 125 %, light + dark for main shots), before = prod fork.187 read-only
- [ ] Gallery /root/mmwx-preview/app-phone-entry-one/ (Chinese captions); delete the DB copy

### D — ops: retire 手机备线 ports
- [ ] Backups: host files/table/service (百度云广州, 火山广州 if reachable) + prod gost.db (.backup) under the run dir
- [ ] Confirm nothing uses 19263–19282 (phone plan, 利群原版 App code, subs, other forwards)
- [ ] Retire on 百度云广州 (+ 火山广州 if reachable); panel profile files.phone=false (no drift)
- [ ] After: 1926x no DNAT; one real round trip per 利群 line via 百度云广州; host page no drift; ROLLBACK.md
- [ ] Ledger row 「344 + App 1.0.11-panel」 (待发布)

## Notes
