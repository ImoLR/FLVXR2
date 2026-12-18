# 431 — 手机本地: IXP 备线 via the 主入口 (入口机中转)

Task `leikwan-phone-backup-via-entry` (Claude xhigh worker, 12-18 TW, coordinator 240ece24). **BUILD ONLY** — no tag,
no release, no OTA; the owner OKs the release. Branch `feature/3.0.27-431-leikwan-phone-backup-via-entry` (worktree
`flvxx-431`), base = tag `3.0.27-fork.218` (developed on fork.217, rebased once fork.218 was tagged).

## Problem
- 手机本地 (im.gamer App ≥ 1.0.10-panel) gets its 备线 from `leikwan/phone/plan`: the 备线 forward's own entry, dialled
  by the phone. Every 利群 备线 (fwd 148 / 595 / 587 / 599 / 718 / 711) enters at Mkcloud 深港ixp1 163.53.52.189.
- IXP entries only accept connections from cloud-vendor machines (owner 12-18) → the phone can never reach them →
  福台 / 广台 备线 「不通」 in the App. Server side healthy (VPS 日志快切 dials ixp1 from the cloud boxes — unchanged).
- Plan 344 part D (11-29) retired the Baidu phone DNAT ports believing the phone dials the 备线 directly — wrong for IXP.

## Model (owner rule 12-18)
- **IXP-type = node flag** `node.cloud_source_only` (admin, node dialog: 「只收云厂商来源」 + ⓘ). Explicit, lives with the
  node, no name guessing; ON for the Mkcloud IXP nodes (2, + 22 / 23 if they also refuse non-cloud sources).
- **Relay = the existing 利群 host file 「phone」** (`/etc/leikwan-phone-backup.nft`, own table `ip leikwan_phone_backup`,
  oneshot unit `leikwan-phone-backup.service`): the agent (plan 269, fork.207 on 58/60) already reads, renders
  (DNAT + `ct status dnat` masquerade) and applies it under 接管 with semantic diff → **no agent change, no OTA**.
  A host relays once the file exists there (one-time bootstrap by ops: empty file + unit).
- **Ports in DB**: table `leikwan_phone_relay` (node, 备线 forward, port), stable per (entry host, 备线 forward);
  preferred 19000 + LeiKwan forward id (the old 1926x scheme), else next free from 19000; skips FLVX / LeiKwan / phone-local
  ports; FLVX pickers skip relay ports (利群 reserved set). Rows follow the 备线 (re-target keeps the row, delete / 重试备线 /
  rebuild drop or replace it); rendered on every 利群入口 host that has the file and is online with the full stack.
- **Phone plan**: IXP 备线 → `<relay host IP>:<port>` — the user's 主入口 if it relays (online, full 利群入口, rule live
  on the host), else the first such host by node id (prod: 百度云广州); non-IXP 备线 unchanged (phone direct).
- **App**: plan-driven allowlist (PanelPlan.parse / PanelDestinations on feature/panel-app-1.0.15) accepts any IP
  literal 备线 → no App change.

## Checklist
- [x] A1 node flag `cloud_source_only`: model + node list/create/update (admin only, stripped for others) + kick 利群 hosts on change
- [x] A2 table `leikwan_phone_relay` + repo (list, sync in one tx) + relay ports in the 利群 reserved set (pickers / typed ports)
- [x] A3 lkGen: relay rows + backup entry IXP flag + host phone-file presence; desired 「phone」 = learned pins ∪ relay rules; learn ignores relay ports
- [x] A4 relay sync (allocate / drop) in the 利群 host loop + on phone plan + when a host gains / loses the file (kick); host drawer row 「手机中转」
- [x] A5 phone plan: IXP 备线 via 主入口 relay (live first, fallback first relay host by id); plan `via` (App ignores it); rule list `phoneVia` (admin, App)
- [x] A6 诊断 手机本地 备线 row: 手机 → 入口机 (App) → 入口机 → 备线入口 (server) → 备线; titles (admin names / users generic)
- [x] A7 UI: node dialog switch + ⓘ (+ node card tag 「只收云厂商」); diag section desc; admin 备线 chip 「· 经百度云广州」 in 手机本地; host drawer 「手机中转」
- [ ] A8 tests (handler + repo, SQLite + PG for touched code), go vet 0, tsc + eslint (changed files)
- [x] B1 IXP check: nodes 2 / 22 / 23 from dev box (non-cloud) vs 百度云广州 (cloud) — 12-18 ~19:40 TW: dev box →
      2:35046 / 22:22 / 23:22313 「Network is unreachable」, Tcscloud Seednet (TW) → all 3 TIMEOUT; 百度云广州 → 2 OK 7 ms,
      22 OK 7 ms (:22; :35046 refused = reachable, closed), 23 OK 32–36 ms. Control dev box → 百度云广州:22 OK. → flag ON for 2, 22, 23.
- [ ] B2 Lab on a prod-DB copy: flag 2 (+22/23) → relay rows / desired diff / phone plan / diag output; delete the copy
- [x] C1 百度云广州 (12-18 19:45 TW): backup /root/backup-20261218-194500-plan431-phone-relay (ruleset, iptables, logswitch
      env + running LOGSWITCH_LINES, LeiKwan PIDs, listeners, remove.sh, RESTORE.txt) → /etc/leikwan-phone-backup.nft +
      leikwan-phone-backup.service (enabled) = what the panel renders (19263→:35046 148, 19264→:40304 595, 19280→:31070 587,
      19281→:52405 599, 19282→:22977 718, 19615→:48927 711). Real SS2022 (xray, dev box = non-cloud) via relay: 6/6 × 3 = 204
      (483–531 ms, 281 1361 ms; dev box ↔ GZ TCP ≈ 220 ms); dev box → ixp1 direct: 6/6 FAIL (unreachable / timeout).
- [x] C2 阿里广州 (19:47 TW): same bootstrap, backup /root/backup-20261218-194738-plan431-phone-relay. From 百度云广州 (xray via
      gh-proxy as sstest-core, removed after): Aliyun relay 6/6 × 5 = 204, median 54–98 ms vs Baidu → ixp1 direct 22–70 ms.
      Both hosts after: LOGSWITCH_LINES diff 0, logswitch unit env diff 0, LeiKwan PIDs unchanged, 6 DNAT rules, unit enabled;
      test configs / keys deleted (dev box + Baidu).
- [ ] D1 rebase on 3.0.27-fork.218, push branch, CI green; RELEASE-LEDGER row
- [ ] D2 memory: leikwan `phone-backup-ixp1-cn-only`, flvxx `app-phone-entry-one`; summary.md

## Release (later, owner OK) — what it would contain
- Panel only (backend + frontend), DB: +1 column `node.cloud_source_only`, +1 table `leikwan_phone_relay` (AutoMigrate).
- No agent change, no OTA. After deploy: set 「只收云厂商来源」 on the IXP nodes → relay rows → 58/60 phone file written
  (接管 on) → phone plan points IXP 备线 at the 主入口.
