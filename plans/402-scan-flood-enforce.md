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
- On a new block (first version, superseded 12-06 ~17:00 TW — see the user correction above): the panel sent the
  notice synchronously (≤ 5 s) before the forward-pause pass; on success marks `notice_at`.
- Failure → warn log `[landing-scan] WARN admin Telegram notice not sent …`, retries 15 s → 30 s → 1 m → 2 m → 5 m
  (cap), and the 5-min rule-alert pass re-checks too (covers panel restarts and a bot bound later). Only open
  blocks of the last 24 h are (re)sent; a late send is marked 「（补发）」.
- No bot / no chat → warn log each pass (not silent).

## User correction 2026-12-06 ~17:00 TW — block first, then TG
User: 「我讲错了……你那边肯定是优先处理了，然后后面要通知一下 TG」 → handle first (node disabled + forwards
paused at once), then tell the admin on TG. TG must still arrive reliably but must NOT delay the block. No agent
change (the agent's 10 s landing loop stays as is; the 1–2 s scan-read idea is dropped).
- `recordNativeScan`: the node is disabled in the same DB transaction as the event row (unchanged), the agent gets
  the seen mark with this sync (no 5 s wait any more), the forward-pause pass starts at once; the TG notice goes
  out right after that pass finishes, or after `scanNoticePauseWait` (10 s) if the pass is slow / stuck.
- Outbox, WARN on failure, retries 15 s → 5 min, 5-min rule-alert sweep, 「补发」, no backfill of old / observe /
  lifted rows: all unchanged.
- Test: `TestLandingScanFloodFlow` holds the policy lock → node disabled at once, no TG before the pause pass,
  TG still sent after `scanNoticePauseWait`; then exactly one notice, event marked.

## Checklist
- [x] Code check of the 直接禁用 path (above)
- [x] Fix + unit tests (fail → retry → sent once; restart-safe; old / observe / lifted rows never sent) — 418f7947
- [x] Gates: go vet, full SQLite, handler/repo/contract PG — on the 206 tree (418f7947) and again on the
      fork.207-based merge `feature/3.0.27-402-on-207` (runs/scan-flood-enforce-402/gates/207-backend-{sqlite,pg}.log)
- [x] Hand-off result: fork.207 was tagged first (22250b6e, plan 399 only) → 402 rides **fork.208**
      (branch `feature/3.0.27-402-on-207` = tag 3.0.27-fork.207 + merge of 418f7947; ledger 待发布 row)
- [x] TG channel check on prod (panel `config/tgbot/test`, same bot / chat / send code as the block notice): sent=1
- [x] Prod settings: 12-06 ~16:00 TW flood 200 → **300 / 10 s**, mode stays **仅告警** (observe) until fork.208 is live
- [x] Order reversed per user correction (block first, TG after the pause pass, ≤ 10 s cap) + test
- [x] After the fork.208 swap: `docker logs flvx-svc-backend 2>&1 | grep -c "landing-scan\] WARN"` → 0; floodMode → 直接禁用
      (fork.208 live 12-06 21:04:57 TW; WARN 0; floodMode observe → block 21:20:35 TW, 300 / 10 s unchanged;
      snapshots runs/release-fork208-402/work/scan-before-flip.json / scan-after-flip.json)
- [x] E2E on an admin test landing node on Fachost seednet 黑五 (runs/scan-flood-enforce-402/work/e2e.py:
      TG → disabled → ⚠ → event → 解除禁用), cleanup — 12-06 21:21 TW (runs/release-fork208-402-r2/e2e/):
      burst 400 dials → Core block 21:21:15.013 (count 300) → panel disabled 21:21:17.623 → TG sent 21:21:17.957
      (+0.33 s after the block, +2.9 s after Core); red 「因单目标洪水已禁用」 + ⚠; event row notice_at set;
      解除禁用 → dial works again after 1.61 s; test node / listener / xray removed
- [x] Memory + MEMORY.md

## Data-plane gap (measured from code, not changed)
- The landing Core blocks the node the moment the count reaches 300 (forwarding stops at once, Core = mmwx).
- The agent reads the Core (`GET /v1/scan`) once per landing reconcile, ticker **10 s** (go-gost/x/landing/runtime.go
  → control.go `readScan`); the new seq rides the next system-info frame (every **1 s**, websocket_reporter.go);
  the panel hook syncs the server (agent RPC, ~1 s), records the block (node disabled), pauses the forwards, then
  sends TG (after the pause pass, ≤ 10 s cap).
- Result: **转发在落地 Core 上立即停，面板随即禁用节点、暂停转发，TG 在这之后到，通常约 2–13 秒，最坏约 20 秒**
  （Core 读间隔 10 + 上报 1 + 同步 ~1 + 暂停 ≤ 10 封顶 + 发送）。
- 12-06 ~17:00 TW user: no agent change — keep the 10 s loop (the 1–2 s scan-read idea is dropped).

