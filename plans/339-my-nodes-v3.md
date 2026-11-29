# 339 — 我的节点 v3: flat region layer, one server card, info vs warnings

User 2026-11-29 evening TW, after comparing V0 fork.179 / V1 fork.180–181 / V2 round 1 / V3 fork.185
(gallery :8791/my-nodes-compare/): region → server without indent / lines, one server card style for servers
with and without nodes, chips = information only, warnings behind ONE ⚠ per server, fewer small icon boxes,
a smaller 「＋ 节点」, 强制 IPv4 not blue; addendum (item 10): every server card has the same 4 rows — header /
info chips / 「出口：…」 / 「N 个节点 · 已用 X GB」; 11 转发页 「复制一条」 → 「复制」; 12 订阅 bar on 我的节点;
13 QR on every forward / chain child row (split pill 「复制链接 | ▦」).

Branch `feature/3.0.27-339-my-nodes-v3` from `maintenance/3.0.27-fork.185-my-nodes-v2` @ 20591a00 (= prod
fork.185). Build + screenshots only — no release, no tag, no prod write. User approves the screenshots first.

## Checklist

- [ ] 1. Region (and admin 全部用户 用户) → server: no indent, no connector lines, no line from the region
      chevron; region header / accordion / 「收起 · 地区」 footer unchanged. Server → node → forward keeps its
      tree line.
- [ ] 2. One server card for servers with and without nodes (same frame, same 4 rows). Empty server: row 4
      「还没有节点」, no chevron (a spacer keeps names aligned), not expandable. Order kept (with nodes first);
      「以下服务器还没有节点」 divider decision recorded in the report.
- [ ] 3. Row 4 = ONE small text line 「N 个节点 · 已用 X GB」 (the viewer's own nodes on that server, billed). A
      user with a traffic cap on that server (POST /traffic/servers, users only) gets 「已用 U / L GB」 instead.
      Explain V1 「已用」 vs 「计费流量」 in the report.
- [ ] 4. Row 2 chips = info only: 妙妙屋共享 (admin, shared only) / 链式 · N (admin, chain-only), 「双向 · 1×」
      (always), 「协议 · N ⌄」 (one count chip, tap lists them; 1 protocol = its name).
- [ ] 5. 出站 pill not blue: one colour family (WCAG AA light + dark) for 强制 IPv4 / 强制 IPv6 / WARP / 代理 …;
      直连 = the quiet member of the same family. Every EgressPill on the page follows.
- [ ] 10. Row 3 = own line 「出口：<pill>」 on every server card (直连 too), server's real default outbound; all
      of the viewer's nodes there chained to the same 外部节点 → 「出口：链式代理 → X」 (orange, failed red).
      Node card keeps its own 「出口：X」 / 「链式代理 → X」 when it differs.
- [ ] 6. Warnings out of the chip line: ONE ⚠ per server right of the status pill → popover listing every
      warning (admin attention reasons, Core 待升级 waiting, 妙妙屋 sync / notice / 共享暂不可用, node problems,
      server 可用至 soon, user traffic cap ≥ 90 %, 扫描禁用 create block) with its text and jump/action (去设置 /
      共享详情 / 查看节点). No ⚠ after the name, no ⚠ corner on 设置. Region / user header: one aggregated ⚠
      with count, nothing else. Admin-only warnings stay admin-only.
- [ ] 7. At most one small icon box per server: one 「⋯」 menu = server facts (详情) + 设置 / 共享详情 / 删除 (admin).
- [ ] 8. 「＋ 节点」 = compact solid green pill top-right of the header (clearly above the node row's light round ＋);
      blocked = grey 🔒 + short reason that fits a 360 px phone (fixes the fork.185 「不能创建 · 共享暂不可用」
      overflow); tap = full reason.
- [ ] 11. 转发 page: 「复制一条」 → 「复制」 (desktop, phone, card view); tooltip 「复制（新建一条相同设置的转发）」.
- [ ] 12. 订阅 bar under the 我的节点 title (users + admin 只看我的; hidden in 全部用户 and when 订阅 is off):
      has subs → 「推荐用订阅…」 + 复制订阅 + 二维码 (several → picker); none → 「创建订阅 ›」 → /sub. Reuses
      /sub/list + the sub page QR dialog look; no backend change.
- [ ] 13. Forward / 线路机加速 / 端口转发 child rows: split pill 「复制链接 | ▦」; ▦ opens the node-link dialog
      titled 「二维码 · 名称」 with the QR open. Same on phone. 转发 page rows unchanged.
- [ ] 9. Everything else of fork.185 unchanged (node cards, forwards, chain rows, focus ring, admin 删除, search,
      只看我的 / 全部用户, no rename).
- [ ] G1. Gates: tsc, eslint on changed files, npm run build; backend untouched unless needed.
- [ ] G2. Lab on a copy of the prod DB (netns, no agents) + read-only prod overlay; shots phone 390 first, desktop,
      light + dark: ① regions collapsed ② region open, servers collapsed (with + without nodes) ③ server expanded
      ④ ⚠ popover ⑤ 协议 · N popover ⑥ ⋯ menu ⑦ create normal + blocked ⑧ 订阅 bar (with / without)
      ⑨ forward child QR ⑩ 转发页 「复制」; fork.185 vs new crops; 360 px long name.
      Gallery /root/mmwx-preview/my-nodes-v3/. Lab DB copy deleted.
- [ ] G3. Commit, push, CI green; summary /root/flvx-workers/runs/my-nodes-v3/summary.md.
