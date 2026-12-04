# 393 — 新落地服务器「节点总连接数」默认 0（不限）

User 12-04 ~22:20 TW：所有落地的「节点总连接数」都关掉，只留整机兜底（整机保护 1000；158 = 1200、Fachost 黑五 = 1500 由 mmwx 管）；改成 TG 提醒（flvx-conn-watch，超过 600 / 回落）。
生产数据 22:24 TW 已用 admin API 全部改成 0；代码里新加的落地服务器还会拿到 400（plan 211 的 `LandingDefaultNodeTotal = 400`）。本计划把新服务器的默认值改成 0。

## 改动
- `go-backend/internal/store/repo/repository_landing_nodetotal.go`
  - `LandingDefaultNodeTotal` 400 → **0**：新开的自有落地（`EnableLandingServerNote`）和新导入的共享落地（share sync `fresh`）的「新节点默认 节点总连接数」= 0，所以它们的新节点 `max_total_connections` = 0。
  - 新常量 `LandingMigrationNodeTotal = 400`：只给 plan 211 的一次性迁移用，迁移行为完全不变。
- 迁移保护：`landingNodeTotalMigration` 只在 `landing_node.max_total_connections` 这一列还不存在时跑（`repository.go` `nodeTotalMigration := HasTable && !HasColumn`）。生产库早有这一列 → 永远不会再跑，不会把生产的 0 改回 400。
- 0 = 不限：`LandingSendLimits(…, total=0, …)` 不发总数；`landing_runtime.go` 只有 `MaxTotalConnections > 0` 才拼 `;nt=`，所以 0 的节点 agent 签名里没有 `nt=`。
- 前端：服务器表单只显示服务器自己的 `defaultMaxTotalConnections`（没有 400 预填），无需改动。
- 不动整机兜底（1000 / 158 1200 / Fachost 1500）的逻辑；不动任何生产数据。

## Tasks
- [x] 拆常量：新默认 0，迁移用历史值 400
- [x] 确认迁移只在缺列时跑（生产不会再跑）
- [x] 确认前端没有 400 预填、0 = 不限（无 `nt=`）
- [x] 测试：迁移测试改用 `LandingMigrationNodeTotal`；共享测试改成新 share 默认 0（再手动设 400 验证原来的下发逻辑）；新增 `TestNewLandingServerNodeTotalDefaultZero`（新自有落地 + 新共享落地 + 它们的新节点 = 0，share 再同步仍是 0），SQLite + PostgreSQL 全过
- [x] 随 fork.205 发布（12-05 01:38 TW，plan 394）；发布后生产 12 个落地服务器默认 = 0、38 个落地节点 = 0、没有 `nt=` 签名、日志没有 `[landing-node-total]`（迁移没跑），表结构哈希不变
