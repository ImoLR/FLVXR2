# 382 — Release fork.202: 国内入口不用域名 (plan 381)

Branch `maintenance/3.0.27-fork.202-cn-entry-no-domain` = fork.201 branch @ a93e26b4 + plan 381
(`feature/3.0.27-381-cn-entry-no-domain`). Panel only (no agent change, no OTA).

## Checklist
- [x] Gates on the branch: go vet, go test ./... (SQLite + PostgreSQL contract), tsc, eslint (no new), npm build
- [x] Lab on a prod-DB copy (after step A): flag the 14 nodes through node/update → every user's subs /
      lists / links identical to the step-A render; DDNS enable refused; node list carries noDomain
- [x] Screenshots → :8791/cn-entry-no-domain/ (release does not wait — user approved the emergency fix)
- [x] Rollback claim: fork.201 paneld on a fork.202-migrated DB copy starts and serves (new column ignored)
- [x] Commit, push branch, tag `3.0.27-fork.202`, CI + Images green, release assets = fork.201 set,
      PINNED_VERSION / REPO ok, gost sha256 ok
- [x] Prod: rollback dir pre-fork202-*, prune to 2 backups, image swap (compose tags only), health
- [x] Prod: flag ON for the 11 mainland nodes + 3 IXP (node/update, re-dismiss expiry reminders)
- [x] Prod checks: CF zone has no record → mainland IP, startup cleanup settled the record rows, subs clean,
      forwards / tunnels / 利群 states unchanged, redeploys 0 failed, 15-min logs 0 panic
- [x] Memory + plan docs marked complete

## Rollback
`/opt/flvx-svc/rollback/pre-fork202-<TS>/rollback.sh` (→ fork.201, image swap only; `node.no_domain` stays
in the DB and is ignored by fork.201). The flags do nothing on fork.201: DDNS / 用户专属域名 stay off
(step A), so no record comes back unless an admin turns DDNS on again.

## Result (12-04)
- Gates: go vet 0; go test ./... 30/30 ok (contract 747 s, SQLite + PostgreSQL); tsc 0; eslint 0 new
  (node.tsx 7 pre-existing errors, same on fork.201); npm build ok. gofmt: only pre-existing files flagged.
- Lab (prod-DB copy after step A, unshare -n): fork.201 vs branch after flagging the 14 nodes → 100/100 sub
  renders + 28/28 users' lists identical, 0 deleted names; DDNS enable on a flagged node refused; rollback
  claim: fork.201 on the migrated + flagged DB renders the same 100/100. Screenshots 25/25 checks →
  :8791/cn-entry-no-domain/.
- Tag 3.0.27-fork.202 → 57b69d8a (branch maintenance/3.0.27-fork.202-cn-entry-no-domain), CI Build Check
  47310924925 + Build and Push Images 47310929669 green, Latest, 10 assets = fork.201 set, PINNED_VERSION /
  REPO ok, gost-amd64 sha256 ok.
- Swap 18:10:46–18:10:54 TW (work/deploy-202.sh = deploy-201 pattern). Rollback
  `/opt/flvx-svc/rollback/pre-fork202-20261204T101046Z/rollback.sh` (→ fork.201) + pre-fork201-* kept;
  pre-fork200 + fork.199 images pruned. Step-A DB backup `stepA-381-20261204T085335Z` kept separately.
- Startup: 32 redeploys failed=0, 0 panic, forwards / tunnels / nodes states identical to before the swap.
- Flags ON 18:11:58–18:12:05 TW (work/flag-nodes.py, node dialog fields, expiry reminders re-dismissed):
  11 mainland (20 48 50 51 52 53 54 58 59 60 61) + 3 IXP (2 22 23). The 12 record rows were settled
  (Cloudflare 404 → ids cleared, note 「记录已删除」); DDNS / 用户专属域名 off on all 14.
- After: CF zone 60 records, unchanged, none in mainland China; prod-state render of all 100 subs identical
  to the pre-release render, 0 deleted names; 8 forwards diagnose ok (沪美, 沪美→沪日首发 hop, 沪台 ×3,
  沪日首发 ×2); 利群 grants / rules identical; read-only prod UI 24/24.
