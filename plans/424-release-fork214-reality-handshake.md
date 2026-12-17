# 424 — Release fork.214: plan 422 「Reality 握手计入全部总量 + ⓘ」 (panel) + targeted agent OTA of the 7 native Reality landing hosts

Owner 12-17 ~21:55 TW: design + screens approved as built (branch `feature/3.0.27-422-reality-handshake-billing` @ 0dff52e2),
no notice to ns-pccly, release now. Steps that can blip live connections → 02–06 TW window unless the host is idle by
live traffic (< ~20 KB/s avg over ~10 min). 422 ships first as fork.214; plan 419 (TG 线路状态) follows later as fork.215.

Release branch `maintenance/3.0.27-fork.214-reality-handshake` = 422 @ 0dff52e2 + ops plan docs 420/421/423 (copied, docs only)
+ this doc. Tag `3.0.27-fork.214`. Task `release-fork214-422`, run dir `/root/flvx-workers/runs/release-fork214-422/`.

## Checklist
- [x] 0. Read briefs/summaries/plan 422 + memories; `flvx-w-*` = this task + 419 build worker only (does not release)
- [x] 1. Scope check: diff vs fork.213 = go-backend / go-gost/x/landing / vite-frontend / plans only (no install scripts, compose, CI, go.mod, package.json)
- [x] 2. Release branch + plan doc 424 (+ ops plan docs 420/421/423)
- [x] 3. Gates: code tree == 0dff52e2 (gated by the 422 worker: vet, SQLite, PG handler/repo/contract, tsc, eslint, build) → CI green on the branch
- [x] 4. Prod-copy check (unshare -n, fork.213 vs fork.214 paneld on copies of the prod DB): subs identical, API views identical except volatile fields, schema diff = +7 landing_node columns only
- [ ] 5. Tag 3.0.27-fork.214; Images green; release Latest, assets = fork.213 set, PINNED/REPO, gost sha256
- [ ] 6. Baseline before swap (5 busiest forwards diagnose, node/forward/landing states, landing server desired-state revisions, subs via CF)
- [ ] 7. Prod backup + rollback dir pre-fork214-*, prune (KEEP=1), swap (compose image sed only)
- [ ] 8. Panel check after swap: desired state / revisions of all landing servers unchanged 10 min (no Core API calls), diagnose before = after, agents online, states identical, subs via CF identical, logs 15 min 0 panic, pages load
- [ ] 9. OTA impact analysis: does an agent restart drop landing Core conns / gost forwards on each host
- [ ] 10. Canary OTA: Bestvm JP B, Dmit Lax T1 (guard ports, Core hot apply, counters)
- [ ] 11. OTA rest one host at a time (idle now or 02–06 TW window): Bestvm US, Tcscloud Seednet, Dmit T1, Boil HKT 99u, Boil Hinet 马年 (skip if down/flapping); Boil Hinet 158 hands off
- [ ] 12. Post-upgrade node check table per OTA'd host
- [ ] 13. Node 196 「Test US」 handshake proof (owner's own node only) + ⓘ
- [ ] 14. After 30–60 min: per-node guard counters moving; ns-pccly rule 625 vs user total agree
- [ ] 15. RELEASE-LEDGER row, memory updates, summary

## Results
- 3. Code tree of the release branch == 0dff52e2 (gated by the 422 worker); branch CI 50069125109 green.
- 4. Prod-copy check 12-17 ~22:2x TW (`runs/release-fork214-422/work/subcmp-inner.sh`, `unshare -m -n`, paneld-213 from the image vs paneld-214 built from this branch, untouched prod-DB copies): subs 120/120 byte-identical; API 152/165 identical, 13 differ only in `bestPick.updatedAt`; no new keys; schema diff = landing_node +7 columns (handshake_up_bytes/down_bytes/billed_in/billed_out/tag/last_seen_up/last_seen_down, all 0/'' after migration); other table content diffs = timestamps only (node.updated_time, user_sub_source.last_fetch_at/updated_time, user_subscription.last_pull_at); 0 panic.
