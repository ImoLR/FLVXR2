# 333 — 我的节点 round 3: 地区层、精简服务器行、真实出站标签

User 2026-11-28 ~23:00 TW, after using fork.180 (plan 327) as admin and as user wings:
server rows say 「出站：按规则分流」 (meaningless, expected 「强制 IPv4」), many servers need a
地区 layer, admin 全部用户 should be 用户 → 服务器 → 节点, the server block is too wordy.

Branch `feature/3.0.27-333-my-nodes-v2` from `maintenance/3.0.27-fork.181-endin-plain` @ 39413169
(= fork.180 code + plan 329). Build + screenshots only — no release, no prod change.

## Checklist

- [ ] 1. Backend 出站 label: a rule whose action = the effective default of that server/node does not
      count as routing; 「按规则分流」 is never a label (default outbound name instead); admin keeps the
      "rules route elsewhere" fact as a separate boolean. Unit tests (google-allow = default → 强制 IPv4,
      real split → default name + routed, chained → 链式代理).
- [ ] 2. Tree: 地区 → 服务器 → 节点 → 转发 for users / admin 只看我的 (region layer only when ≥ 4 servers
      AND ≥ 2 regions, one constant); servers with nodes first, then 「以下服务器还没有节点」 + one-line
      empty rows.
- [ ] 3. Admin 全部用户: 用户 → 服务器 → 节点 → 转发 (admin first, then by name); each user's 外部节点 =
      last sub-group under that user; search opens matches.
- [ ] 4. Visual redesign: region = section header; server = one-line card row with only informative chips;
      removed facts reachable for admin (ⓘ popover); page header without the long sub-text; node card
      one header line + one chip line + slim usage bar; 出站 chip only when it differs.
- [ ] 5. Focus jump `?focus=forward:<id>` (and node / server / external) opens region/user → server → node.
- [ ] 6. go test ./... (SQLite) + PG for landingegress/handler; npm run build + lint/tsc on changed files.
- [ ] 7. Label check against a read-only copy of the prod DB (old vs new paneld, isolated netns).
- [ ] 8. Lab + screenshots a–f (+ fork.180 before of a and c), gallery /root/mmwx-preview/my-nodes-v2/.
- [ ] 9. Push, CI green, ledger row 333 待用户看图, summary.
