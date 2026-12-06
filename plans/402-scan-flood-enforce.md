# 402 — 单目标洪水 → 300 / 10 s + 直接禁用, admin TG notice never lost

Task `scan-flood-enforce-402` (Claude high, coordinator a7fe4029). User 2026-12-06 evening: 「阈值按你推荐的做」
(= 300 dials / 10 s, global, plan 401) + 「直接禁用也可以，但是 TG 上必须要先通知管理员」.

## Code check (fork.206) — what happened on a block hit
1. The landing Core blocks the node itself the moment the count reaches the threshold (data plane, needed so a
   flood stops at once; Core = mmwx project, not changed here). The agent holds the block until the panel has it.
2. The agent reads the Core every 10 s tick and reports at once (ws hook `onLandingScan`) → panel
   `recordNativeScan` → DB: node disabled + event row (one transaction).
3. TG: `notifyLandingScan` only queued the lines in memory; `time.AfterFunc` sent them (≤ 1 message / minute).
   **One attempt**: a send error was logged and dropped, a panel restart within the wait lost it, and with no
   bot / chat it was silent. Content was fine (节点 / 用户 / 服务器 / 目标 IP:端口 / 次数 / 窗口 / 时间 / 「解除禁用」).
   The page ⚠ (node card + event list) always stays.

## Fix (backend only)
- `landing_scan_event.notice_at` (new column, 0 = admin not told yet). Block events are the outbox.
- On a new block: the panel sends the notice **synchronously, bounded 5 s**, before the forward-pause pass and
  before the agent gets the seen mark; on success marks `notice_at`.
- Failure → warn log `[landing-scan] WARN admin Telegram notice not sent …`, retries 15 s → 30 s → 1 m → 2 m → 5 m
  (cap), and the 5-min rule-alert pass re-checks too (covers panel restarts and a bot bound later). Only open
  blocks of the last 24 h are (re)sent; a late send is marked 「（补发）」.
- No bot / no chat → warn log each pass (not silent).

## Checklist
- [x] Code check of the 直接禁用 path (above)
- [ ] Fix + unit tests (fail → retry → sent once; restart-safe; old / observe / lifted rows never sent)
- [ ] Gates: go vet, handler/repo/contract SQLite + PG
- [ ] Hand-off to fork.207 (runs/scan-flood-enforce-402/for-207.md + runs/agent-zombie-fix-399/steer-402.md)
- [ ] TG channel check on prod (same bot / chat as the flood notice)
- [ ] Prod settings: 300 / 10 s now; 直接禁用 only when the fix is live
- [ ] E2E on an admin test landing node (TG → disabled → ⚠ → event → 解除禁用), cleanup
- [ ] Memory + MEMORY.md
