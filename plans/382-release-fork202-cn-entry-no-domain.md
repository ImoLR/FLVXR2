# 382 — Release fork.202: 国内入口不用域名 (plan 381)

Branch `maintenance/3.0.27-fork.202-cn-entry-no-domain` = fork.201 branch @ a93e26b4 + plan 381
(`feature/3.0.27-381-cn-entry-no-domain`). Panel only (no agent change, no OTA).

## Checklist
- [ ] Gates on the branch: go vet, go test ./... (SQLite + PostgreSQL contract), tsc, eslint (no new), npm build
- [ ] Lab on a prod-DB copy (after step A): flag the 14 nodes through node/update → every user's subs /
      lists / links identical to the step-A render; DDNS enable refused; node list carries noDomain
- [ ] Screenshots → :8791/cn-entry-no-domain/ (release does not wait — user approved the emergency fix)
- [ ] Rollback claim: fork.201 paneld on a fork.202-migrated DB copy starts and serves (new column ignored)
- [ ] Commit, push branch, tag `3.0.27-fork.202`, CI + Images green, release assets = fork.201 set,
      PINNED_VERSION / REPO ok, gost sha256 ok
- [ ] Prod: rollback dir pre-fork202-*, prune to 2 backups, image swap (compose tags only), health
- [ ] Prod: flag ON for the 11 mainland nodes + 3 IXP (node/update, re-dismiss expiry reminders)
- [ ] Prod checks: CF zone has no record → mainland IP, startup cleanup settled the record rows, subs clean,
      forwards / tunnels / 利群 states unchanged, redeploys 0 failed, 15-min logs 0 panic
- [ ] Memory + plan docs marked complete

## Rollback
`/opt/flvx-svc/rollback/pre-fork202-<TS>/rollback.sh` (→ fork.201, image swap only; `node.no_domain` stays
in the DB and is ignored by fork.201). The flags do nothing on fork.201: DDNS / 用户专属域名 stay off
(step A), so no record comes back unless an admin turns DDNS on again.
