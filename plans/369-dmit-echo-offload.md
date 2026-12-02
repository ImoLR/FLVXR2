# 369 — Dmit Echo offload to Dmit Nathan (prep + pilot)

Ops task `dmit-echo-offload` (2026-12-02). Run dir: `/root/flvx-workers/runs/dmit-echo-offload/` (scripts, ROLLBACK.md,
RUNBOOK.md, summary.md). No code change, no release.

## Goal (user approved 12-02)
Dmit Echo has 195 GB DMIT traffic left, Dmit Nathan 392 GB, both reset 12-19. Use Echo first, Nathan takes the
overflow, users never change anything. Stage 1 = the `dmitecho.imgamer.top` group (forwards 624/625/627/631/709/713/714)
moves to a temp tunnel on Nathan with the same ports and `dmitecho.imgamer.top` → Nathan IP. Stage 2 = ns-windy (793) and
sunflorian (792) too. After 12-19 everything goes back. This plan = prep + pilot only.

## Checklist
- [x] Read-only inventory (nodes, tunnels 115/116/108, forwards, keep rows, user names, grants, subs, quotas, CF)
- [x] DB backup (online backup + quick_check) → run dir `backup/`
- [x] Echo own DDNS main record `dmit-echo.imgamer.top` (保持节点地址 on); `dmitecho.imgamer.top` no longer panel-managed;
      cf8qc34 (ns-windy) / tshbj3m (sunflorian) CNAMEs repointed by the panel; user views identical (25/25)
- [x] Temp tunnel 134 「临时 · Dmit Nathan → US(Echo 分流，12-19 后撤回)」 (copy of 108, in_ip dmitecho.imgamer.top)
- [x] Pilot forward 794 on tunnel 134 → landing 196, Nathan :36121, diagnose OK
- [x] A/B test 阿里广州 + 百度广州 (2 rounds 23:45 / 00:02 TW; Nathan +40–100 ms per new connection, same speed on 百度广州, 阿里广州 Nathan jittery; closed ports RST on both)
- [x] Chain-forward move rehearsal (admin forward 795 with a temp SS upstream on newbox104, Echo 116 → 134 → back: retarget < 1 s, chain port kept, gap < 0.5 s) + batch-change-tunnel rehearsal with pilot 794 (134 → 115 → 134: 0.4–0.6 s, port kept); 795 deleted, newbox104 cleaned
- [x] Stage scripts (offload.py + stage1.sh / stage2.sh / revert-after-1219.sh / rollback.sh, dry-run by default) + dry-runs (stage1, stage2, revert with simulated state)
- [x] Monitor `flvx-echo-offload.timer` (30 min, TG triggers + daily summary 10:00 TW, auto-off after 12-20); calibrated to node_metric 12-02 14:54:59 / 14:55:00 UTC
- [x] RUNBOOK.md, ROLLBACK.md, summary.md; vantage temp files removed (阿里广州, 百度广州, newbox104)

## Findings that shape stage 1/2
- The panel's DDNS drift check would rewrite `dmitecho.imgamer.top` back to Echo while it is a node-56 DDNS record →
  moved out of the panel DDNS first (done); stage 1 edits that CF record by hand (nothing in the panel touches it now).
- Moving a forward to another tunnel needs the OWNER's grant on the target tunnel (`ensureForwardOwnerTunnelAccess`) →
  stage scripts add a temp grant (limits/expiry copied, usage seeded) right before each move; revert adds the temp-grant
  usage back to the original grant, then removes the temp grant (only after the forward is back — removing a grant deletes
  the owner's forwards on that tunnel).
- 「保持原地址」 keep rows are per (node, forward): stage 1 pre-inserts node-49 rows so the moved forwards keep showing
  `dmitecho.imgamer.top:<port>` (batch-change-tunnel does not drop keep rows; forward/update does — chain forward 713).
- ns-hajimi's 2 subscriptions reference 627/709/713 with entry key `56|dmitecho.imgamer.top` (non-fixed names) → after a
  move the entry node changes (49) → the script rewrites those keys; node names change 「· Dmit Echo」→「· Dmit Nathan」
  (unavoidable without code).
- Chain forwards (713 / 792 / 793) can't use batch-change-tunnel; forward/update runs an async 「retarget」 chain op.
- Stage 2 needs a second temp tunnel with in_ip = Nathan's own address so windy/sunflorian keep seeing their own names
  (a raw `dmitecho.imgamer.top` in_ip is not a Nathan host → would not be rewritten).

## Result (12-03 00:15 TW)
Prep complete, nothing user-facing moved. Monitor at 00:00 TW (sum counting): Echo ~194 GB left at 17.4 GB/day (empty
~12-14), stage-1 line ~186 GB (windy 7-day rate dominates) — one stage-1 TG already went out 12-02 23:41 TW. With
single-direction counting stage 1 would not be due yet → DMIT counting needs the user's next readings.
