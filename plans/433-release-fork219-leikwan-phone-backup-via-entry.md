# 433 — Release fork.219: plan 431 手机本地 IXP 备线经主入口中转

Task `release-fork219-431` (Claude high, coordinator 240ece24; owner OK 12-18 evening 「可以，你安排发布吧」).
Panel only, **no agent OTA, no App release**, no install-script / compose / CI change.
DB auto-migrate (additive): `node.cloud_source_only` (default off) + table `leikwan_phone_relay`.
Plan number note: 431 = this feature; 432 reserved for the nobrand-iplc plan (other coordinator); 433 = this release doc.

## Composition
- `feature/3.0.27-431-leikwan-phone-backup-via-entry` = tag `3.0.27-fork.218` (2f2aae53) + 53fed3a7 (plan 431 code) + 4109ea6f (plan 431 docs) + this doc. Tag `3.0.27-fork.219` on its head.

## Checklist
- [x] fork.218 still prod, no newer tag; branch is fork.218 + 431 only
- [x] Gates on the tag tree: go vet 0, SQLite internal + contract, PG handler / repo / contract, tsc + build
- [x] CI Build Check green on the branch
- [x] Tag `3.0.27-fork.219`, Images + release green, Latest, same asset set, compose pins fork.219
- [x] Wait for parallel worker `flvx-w-nobrand-iplc-431` (no panel writes during swap)
- [x] Pre-swap baseline: 5 busiest forwards diagnose, agents online, subs, 58/60 relay nft sha + LOGSWITCH_LINES + LeiKwan client PIDs
- [x] Prod backup + rollback dir pre-fork219-* (→ fork.218), prune to one per kind
- [x] Swap (compose image sed + .env FLUX_VERSION only); migrate ok
- [x] Turn ON 「只收云厂商来源」 on nodes 2 / 22 / 23 (nothing else)
- [x] Checks: phone plan 6 备线 = 106.13.17.23:192xx; 58/60 「手机中转」 差异 0; nft sha same, service active; LOGSWITCH_LINES + PIDs same; real SS2022 via one relay port → 204; diagnose before = after; agents online; subs identical; logs 15 min 0 panic; 火山 untouched
- [x] Memories updated (fork-release-and-deploy, app-phone-entry-one, leikwan phone-backup-ixp1-cn-only)
- [x] Plan marked complete

## Results
- Gates (tree = 53fed3a7 code + docs; `runs/release-fork219-431/work/gates.log`): go vet 0; SQLite internal: 1 failure
  `TestLandingRateTrackerMemoryFootprint` (heap delta underflow under parallel GC — known flake, recorded at fork.210;
  untouched code; isolated rerun 5/5 ok); SQLite contract ok; tsc 0 + `npm run build` ok; PG handler 476 s ok, PG repo
  562 s ok, PG contract: `TestLeiKwanEndInContract/sqlite` failed once ("no sample", minute-bucket timing; passed in the
  plan 431 build run and in the SQLite contract run above), rerun SQLite 10/10 + PG 3/3 ok.
- CI Build Check 50299318700 green (158ba03f). Tag `3.0.27-fork.219` → 158ba03f; Build and Push Images 50301754298 green;
  release Latest, not prerelease, same 10 assets as fork.218, compose pins `flvxr2-svc-*:3.0.27-fork.219`, both scripts
  `PINNED_VERSION="3.0.27-fork.219"` + `REPO="ImoLR/FLVXR2"`, gost-amd64 sha256 OK.
- Parallel worker `flvx-w-nobrand-iplc-431` (created node 67 at 13:04 UTC) went inactive 14:11:59 UTC; 0 write calls in the
  backend log in the 5 min before the swap; note left in runs/nobrand-iplc-431/NOTE-panel-swap-fork219.txt.
- Swap 12-18 22:15:48–22:15:56 TW (`runs/release-fork219-431/work/deploy-219.sh`); rollback
  `/opt/flvx-svc/rollback/pre-fork219-20261218T141548Z/rollback.sh` (→ fork.218; DB backup quick_check ok); pre-fork218 pruned.
  Auto-migrate ok: `node.cloud_source_only`, table `leikwan_phone_relay` (12 rows: 58/60 × 148/587/595/599/711/718).
- Flags: 22:16:01–22:16:10 TW, real node-dialog save (headless Chromium) on 23, 22, 2 → `cloudSourceOnly` true; responses
  tunnelsUpdated 0 / rulesUpdated 0 / failures []; no other node field changed (only live `machine.conns` telemetry).
- Phone plan (admin): 263/264/280/281/282/615 = `106.13.17.23:19263/19264/19280/19281/19282/19615` via 百度云广州 (672 empty as before).
- 58 / 60: host/list `phone` file 手机中转端口 managed + same, diffCount 0; drawer 「手机中转 19263 · 19264 · 19280 · 19281 ·
  19282 · 19615」 + 「差异 0 项」, no 「旧端口」. Unit active+enabled, nft table 6 DNAT identical, LOGSWITCH_LINES sha same,
  LeiKwan PIDs same. **File sha changed**: the panel took the file over — rev 40/33 at 22:15:55–59 (before the flags: relay
  rules empty for ~14–17 s; no phone used them, fork.218 pointed phones straight at ixp1) and rev 41/34 at 22:16:12–13 wrote
  them back; body byte-identical to the plan 431 bootstrap, only the header comment differs (「由 FLVX 面板生成…」).
- Real SS2022 (dev box, LA) → 106.13.17.23:19282 (备线 718 / 利群 282, 福台 Hinet 马年 keys): 204/204/204, median 533 ms;
  config + keys deleted.
- 5 busiest forwards (90, 717, 835, 798, 156) diagnose 3/3 before and after, latency same (26.4/27.5/46.2/47.6/32.2 →
  26.6/27.5/45.0/45.3/32.4 ms); nodes 34/36 online before = after (offline: 火山广州 52, 火山上海 61), versions same;
  subs via Cloudflare 195/195 byte-identical (last_pull restored).
- 火山广州 / 火山上海: rev 3 / 6 unchanged, diff unchanged, untouched.
- Logs 22:15:45–22:31 TW: 0 panic / fatal; 34 reconnect redeploys all failed=0; only error = 22:21 landing reality server 7
  daily probe 「妙妙屋测速失败：Helper did not start the probe」 (mmwx helper side, unrelated to this release).

**Status: COMPLETE (12-18 22:31 TW).**
