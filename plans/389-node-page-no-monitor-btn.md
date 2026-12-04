# 389 — 服务器列表页去掉「线路监测」按钮 (BUILD ONLY)

Branch `feature/3.0.27-389-node-page-no-monitor-btn` from tag `3.0.27-fork.203`,
worktree `flvxx-389`.

User 12-04 ~19:20 TW: 线路监测 is its own menu entry since plan 321 (admins edit,
users read-only), so the green 「线路监测」 button in the 服务器列表 (node page)
toolbar from plan 255 is redundant — remove it. Ship with the next batch release,
no separate release.

## Tasks
- [x] remove the plan 255 「线路监测」 toolbar button from `pages/node.tsx`
      (`navigate` stays: still used by the node page's own route reset)
- [x] sidebar / H5 menu entry 「线路监测」 and `/node-monitor` route unchanged
- [x] gates: tsc 0, npm build ok; eslint on node.tsx = the same 7 old jsx-a11y errors as fork.203 (none from this change)
- [x] release with the next batch (not on its own) — RELEASED 3.0.27-fork.204 (plan 391) with 390, prod swap 12-04 21:13:46–21:13:53 TW
