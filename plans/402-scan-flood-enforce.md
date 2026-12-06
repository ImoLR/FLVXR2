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
- [x] Fix + unit tests (fail → retry → sent once; restart-safe; old / observe / lifted rows never sent) — 418f7947
- [x] Gates: go vet, full SQLite, handler/repo/contract PG — on the 206 tree (418f7947) and again on the
      fork.207-based merge `feature/3.0.27-402-on-207` (runs/scan-flood-enforce-402/gates/207-backend-{sqlite,pg}.log)
- [x] Hand-off result: fork.207 was tagged first (22250b6e, plan 399 only) → 402 rides **fork.208**
      (branch `feature/3.0.27-402-on-207` = tag 3.0.27-fork.207 + merge of 418f7947; ledger 待发布 row)
- [x] TG channel check on prod (panel `config/tgbot/test`, same bot / chat / send code as the block notice): sent=1
- [x] Prod settings: 12-06 ~16:00 TW flood 200 → **300 / 10 s**, mode stays **仅告警** (observe) until fork.208 is live
- [ ] After the fork.208 swap: `docker logs flvx-svc-backend 2>&1 | grep -c "landing-scan\] WARN"` → 0; floodMode → 直接禁用
- [ ] E2E on an admin test landing node on Fachost seednet 黑五 (runs/scan-flood-enforce-402/work/e2e.py:
      TG → disabled → ⚠ → event → 解除禁用), cleanup
- [x] Memory + MEMORY.md

## Data-plane gap (measured from code, not changed)
- The landing Core blocks the node the moment the count reaches 300 (forwarding stops at once, Core = mmwx).
- The agent reads the Core (`GET /v1/scan`) once per landing reconcile, ticker **10 s** (go-gost/x/landing/runtime.go
  → control.go `readScan`); the new seq rides the next system-info frame (every **1 s**, websocket_reporter.go);
  the panel hook syncs the server (agent RPC, ~1 s), records the block, then sends TG (**≤ 5 s** timeout) before
  pausing forwards.
- Result: **转发在落地 Core 上立即停，TG 通常约 2–12 秒后到，最坏约 16 秒**（10 + 1 + ~1 + 5 = Core 读间隔 + 上报 + 同步 + 发送超时）.
- Open question for the user (not done here): cheapest close = agent reads `/v1/scan` on its own 1–2 s ticker
  (agent-only change + OTA to the native landing nodes, no Core / panel change) → worst ≈ 8–9 s. Alternative: accept
  the gap (the flood is already stopped by the Core; TG still comes before any panel-side action).

