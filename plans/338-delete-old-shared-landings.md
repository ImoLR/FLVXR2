# 338 — 删除已收回、没人用的妙妙屋共享服务器 + fork.185 发布（plan 333 我的节点 v2）

Branch `maintenance/3.0.27-fork.185-my-nodes-v2` (worktree /root/projects/flvxx/flvxx-385) = fork.184 branch head
1c852c10 + merge of `feature/3.0.27-333-my-nodes-v2` @ 17f24d51 + this plan. Release tag **3.0.27-fork.185**, panel only
(no agent OTA, no DB column). Run dir `/root/flvx-workers/runs/release-fork185-my-nodes-v2/`. Coordinator c597afae,
Claude xhigh.

## User decisions (2026-11-29)
- ~13:35 TW, after the gallery /my-nodes-v2/ 「第二轮」: 「可以，这个没问题，安排发布」 → release plan 333 (rounds 1 + 2).
- ~12:45 TW: the 4 old 妙妙屋 shared landing rows whose hosts moved to native FLVX landings have no users →
  「找个版本把它删掉」: Boil Hinet 马年 (id 3), Dmit T1 (4), PQS TW (6), Boil HKT 99u (11). **Boil Hinet 158 (id 7) is
  live business — never touched, never deleted.**

## Merge (333 onto fork.184)
- No textual conflict (333 was branched at fork.181 39413169; fork.184 = 182 334/335 + 183 334 r2 + 184 330/337).
- One semantic fix: 333's new `NodeStatusText` (node card status at the right) said only 「因端口扫描已禁用」; it now says
  「因单目标洪水已禁用」 for a flood block, like `NodeStatusPill` / `NodeStatusDot` (plan 330).
- Checked kept: 330 单目标洪水 server-card state (`floodState`), 337 TG mirror note in admin-attention, 335c 「暂无节点」
  (backend `idle`), 334 whoami (backend only), 333 `egressRouted` + per-user unique node names; no node rename route.

## Design — plan 338
- **Who may be deleted:** `source = shared` AND share status `revoked` (妙妙屋 revoked it or it vanished from the share
  list; revocation is terminal in FLVX) AND 0 `landing_node` rows of the server (any state, also 删除中 — forwards and 利群
  rules point at nodes, so 0 nodes = no forward / 利群 use) AND 0 `forward_chain_node` rows. Hard refusal for the live
  business share: public host `boilhinet.imgamer.top` or name 「Boil Hinet 158」, whatever its state.
- **What goes:** the `landing_server` row, `landing_server_user` (direct grants), `landing_server_user_group`,
  `user_server_quota` + `user_traffic_pool_member` of kind landing, `landing_warp_account`, `rule_alert_state` subject
  `ls:<id>` (so no 「已恢复」 TG for a server that no longer exists).
- **What stays:** `landing_scan_event`, `landing_scan_peak`, `traffic_daily` (history; the event list shows an empty server
  name for them).
- **No resurrection:** a share list that still carries the share as `revoked` no longer creates a fresh row
  (`applySharedShareTx`: fresh + revoked → skip); an active share would, but active shares are never deletable.
- API `POST /api/v1/landing/server/delete {id, confirm: true}` — admin only (`ensureAdminAccess` → 403), mutation limit,
  repository method `DeleteUnusedSharedLandingServer` (row lock, re-checks, one transaction); refusals:
  「只能删除妙妙屋共享服务器」「这台共享服务器在跑业务，不能删除」「妙妙屋那边的共享还在（未收回），不能删除」
  「服务器上还有落地节点，先删除节点」「仍有链式转发用到这台服务器」「落地服务器不存在」「请确认删除」.
- Admin server list: `deletable: true` + `deleteGrants {users, groups}` only on eligible rows; users never get the keys.
- UI (add-only): red flat 「删除」 on eligible shared rows only — on the empty-server card it sits on its own line under
  the button row (the row itself unchanged; 4 buttons in one row clipped the blocked 创建 button on a phone), in a server
  group header next to 设置 / 共享详情 (never reached in practice: a deletable server has no node); confirm dialog 「删除共享服务器」 names the server, the grants (N 个用户、M 个用户组), the per-server limits, and
  what stays (流量统计和扫描记录). Every other row unchanged.

## Checklist
- [x] Worktree flvxx-385 from fork.184 branch head 1c852c10, merge 333 @ 17f24d51 (no conflict) + NodeStatusText flood fix
- [x] Repo `DeleteUnusedSharedLandingServer` / `SharedLandingDeleteBlock` / `LandingServerGrantCounts` + no fresh revoked row
- [x] Handler `server/delete` (admin, confirm) + `deletable` / `deleteGrants` in the admin view
- [x] UI `pages/landing/shared-delete.tsx` + wiring in `pages/landing.tsx`, `api/landing.ts`
- [x] Contract test `TestLandingSharedDeleteContract` (SQLite + PG): eligible delete ok (grants/quota/alert gone, scan
      event kept, 158 grant of the same user kept), node left refused, live share refused, protected 158 refused (live
      and revoked), native refused, unknown id, no confirm, non-admin 403, stale revoked list does not re-create
- [x] Gates: go vet ok; go test SQLite ./... 30/30 ok; PG (127.0.0.1:15471) handler ok 422 s, repo ok 518 s, contract ok
      648 s (first run hit the default 10 min `go test` timeout → rerun with `-timeout 60m`); npm build (tsc + vite) ok;
      eslint clean on changed files
- [x] Lab on a prod-DB copy (`unshare -n`, lab/run.sh): test-v2 made through the lab APIs, shots185.cjs 19/19 before +
      7/7 after; clot88 saw the offline old Dmit T1 share before and not after; 删除 only on 马年 / Dmit T1 / PQS TW / 99u,
      none on 158 or any other row; UI delete of Dmit T1 + API delete of the other 3 ok; clot88 403; 158 / native / gone
      refused; 禁止端口扫描 row shows 单目标洪水; admin ⚠ markers render; lab DB: 4 rows + clot88 grant gone, scan events kept
- [x] Gallery /my-nodes-v2/ section 「fork.185」 (19 shots, lab/make-index185.py)
- Known, not changed (333 round 2): on a phone the blocked 「不能创建 · 共享暂不可用」 label overflows its button (only on a
  paused/revoked share card)
- [x] Commit, push, tag 3.0.27-fork.185 → 46aba339; branch CI 46233897742 + Images 46233899032 green (frontend job no
      hang), Latest, 10 assets (same set as fork.184), compose images `ghcr.io/imolr/flvxr2-svc-*:3.0.27-fork.185`,
      PINNED_VERSION + REPO ImoLR/FLVXR2 in both scripts, gost amd64/arm64 sha256 ok
- [x] Prod backup /opt/flvx-svc/rollback/pre-fork185-20261129T064834Z (compose + .env + validated DB + image tags +
      rollback.sh → fork.184); swap 14:48:35–14:48:43 TW (work/deploy-185.sh) while worker landing-scan-flood-r2 sat in a
      10-min wait (last OTA 14:16 TW, marker PANEL-SWAP-*); prune → kept pre-fork184 + pre-fork185
- [x] Light checks: nodes / landing nodes / forwards identical (31/33 online before and after), 2 landing servers
      revision +2 at startup (Dmit T1, Bestvm US — startup re-push, seen on earlier swaps), 单目标洪水 scanGuard states
      identical, 利群 tables identical except heartbeat / counter columns, probe identical, 31 redeploys failed=0, no
      panic / error in the logs, subs through CF 117/117 byte-identical (last_pull restored), 6 forwards diagnose + RTT
      same as before (#660 spikes and clot88 #78 target unreachable — both before too); prod UI read-only check 15/15
      (admin: 删除 only on 马年 / Dmit T1 / PQS TW / 99u; wings: 158 shown; clot88: old share still shown; no 改名),
      `/landing/node/rename` 404, wings → server/delete 403
- [x] Prod data op 14:55:21–14:55:24 TW (work/prod-delete.py; DB backup
      pre-fork185-20261129T064834Z/gost.db.pre338-delete, quick_check ok): Boil Hinet 马年 (3), Dmit T1 (4, + clot88's
      grant), PQS TW (6), Boil HKT 99u (11) deleted via the API; 158 row + its 2 grants unchanged, every native landing,
      landing node and forward unchanged, scan events kept; clot88's 我的节点 shows only his own Dmit T1; prod UI check
      after 15/15
- [x] Ledger 333 + 338 → 已发布, memories, worktrees removed
