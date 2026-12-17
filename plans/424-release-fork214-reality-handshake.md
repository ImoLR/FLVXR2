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
- [x] 5. Tag 3.0.27-fork.214; Images green; release Latest, assets = fork.213 set, PINNED/REPO, gost sha256
- [x] 6. Baseline before swap (5 busiest forwards diagnose, node/forward/landing states, landing server desired-state revisions, subs via CF)
- [x] 7. Prod backup + rollback dir pre-fork214-*, prune (KEEP=1), swap (compose image sed only)
- [x] 8. Panel check after swap: desired state / revisions of all landing servers unchanged 10 min (no Core API calls), diagnose before = after, agents online, states identical, subs via CF identical, logs 15 min 0 panic, pages load
- [x] 9. OTA impact analysis: does an agent restart drop landing Core conns / gost forwards on each host
- [x] 10. Canary OTA: Bestvm JP B, Dmit Lax T1 (guard ports, Core hot apply, counters)
- [ ] 10b. HOTFIX fork.215 (found during OTA): per-node guard switch reused the revision → agent refused ("landing revision reused with different content" on Boil Hinet 马年). Fix branch fix/3.0.27-424-guard-revision 5ad43d08: guard ports assigned before the revision, per-node assignment joins the revision signature (old agents unchanged). Regression assertions in TestLandingGuardPerNodePorts (fail before, pass after). Gates + prod-copy check + CI + tag 3.0.27-fork.215 + swap; then 马年 must apply its per-node guards hot
- [ ] 11. OTA rest one host at a time (idle now or 02–06 TW window): Bestvm US, Tcscloud Seednet, Dmit T1, Boil HKT 99u, Boil Hinet 马年 (skip if down/flapping); Boil Hinet 158 hands off
- [ ] 12. Post-upgrade node check table per OTA'd host
- [ ] 13. Node 196 「Test US」 handshake proof (owner's own node only) + ⓘ
- [ ] 14. After 30–60 min: per-node guard counters moving; ns-pccly rule 625 vs user total agree
- [ ] 15. RELEASE-LEDGER row, memory updates, summary

## Results
- 3. Code tree of the release branch == 0dff52e2 (gated by the 422 worker); branch CI 50069125109 green.
- 4. Prod-copy check 12-17 ~22:2x TW (`runs/release-fork214-422/work/subcmp-inner.sh`, `unshare -m -n`, paneld-213 from the image vs paneld-214 built from this branch, untouched prod-DB copies): subs 120/120 byte-identical; API 152/165 identical, 13 differ only in `bestPick.updatedAt`; no new keys; schema diff = landing_node +7 columns (handshake_up_bytes/down_bytes/billed_in/billed_out/tag/last_seen_up/last_seen_down, all 0/'' after migration); other table content diffs = timestamps only (node.updated_time, user_sub_source.last_fetch_at/updated_time, user_subscription.last_pull_at); 0 panic.
- 5. Tag 3.0.27-fork.214 → c4e9bede; Images 50069685680 green first try; release Latest, 10 assets (= fork.213 set), PINNED_VERSION/REPO ok, gost-amd64 sha256 ok.
- 6–8. Swap 22:11:52–22:12:00 TW (`work/deploy-214.sh`, compose image sed only); rollback `/opt/flvx-svc/rollback/pre-fork214-20261217T141152Z/rollback.sh` (→ 213). States identical (only PQS TW revision +2 = startup re-push); on all 7 Reality hosts desired/applied hashes + Core/agent PIDs identical at +1 and +15 min (no push, no Core API calls); 5 busiest forwards diag 3/3 before = after; 33/35 online same; 195 subs via CF identical (last_pull restored); 0 panic, 33 redeploys failed=0; 主页/用户/我的节点/监控→落地 load (pc + h5), 0 page errors.
- 9. OTA impact: landing Core = its own unit `flvx-landing-core.service` (own cgroup) → agent restart never touches Core conns. Agent itself carries user conns only on Bestvm US (gost exit, 24 estab / 9 listen) and Bestvm JP B (relay/exit, 90 estab / 22 listen) → those drop on OTA. Others: agent = panel WS only. Guard switch = hot re-apply (lab: 30/30 long conns survive).
- 10. Canary: Dmit Lax T1 22:31:51 TW (idle; back 6 s, Core PID unchanged, guard 39999 kept, counters arriving) + Dmit T1 22:37:10 TW (idle; back 8 s, Core PID unchanged, guards 39999/39998 kept, baseline recorded). 马年 busy at 22:41 (142 KB/s) → window. Bestvm JP B (busy relay forwards) → window.
- 11 (part). Boil HKT 99u 00:13:35 TW (idle at 00:00; back 7 s; Core PID + applied.json unchanged, guard 39999 kept, counters arriving; long-lived Core conns 6/27 vs control without OTA 7/24 and 5/20 = natural churn, nothing dropped). Boil Hinet 马年 00:23:11 TW (idle; up since 19:35 TW, stable; back 7 s; Core PID unchanged) — panel moved 4 guards in the DB (268→39999, 274→39997, 277→39996, 299→39995) but the push kept revision 217 → agent refused → Core stays on the old shared guard 39998 (traffic unaffected, no handshake billed there yet) → 10b. Bestvm US + Tcscloud Seednet (guard ports change) held until fork.215.
- 10b gates (fix tree 5ad43d08): vet 0; SQLite ./... all ok except known flake TestLandingRateTrackerMemoryFootprint (file + tested code identical to fork.213; alone 3/3 ok); PG handler ok 440 s; PG contract -run 'Reality|Landing|Guard' ok 158 s; branch CI green. Prod-copy fork.214 vs fork.215 (unshare -m -n): subs 120/120 identical, API 152/165 identical + 13 bestPick.updatedAt only, no schema change, 0 panic.
