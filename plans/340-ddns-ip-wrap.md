# 340 — 编辑节点弹窗在手机上横向溢出（DDNS 当前 IP 不换行）

Branch `feature/3.0.27-340-ddns-ip-wrap` (worktree /root/projects/flvxx/flvxx-340) from tag 3.0.27-fork.185.
Frontend only, no backend / agent / DB change. Coordinator inline fix, no worker.

## Report (user, 2026-11-29)
On the phone: 服务器 → 「Leikwanhost 沪台IPLC」 → 编辑 — part of the dialog sticks out past the right edge of the
screen and can't be scrolled sideways.

## Cause
- The node dialog is a CSS grid (`w-[calc(100%-32px)]`, `p-6`, `overflow-hidden`); its body column is as wide as its
  widest unbreakable content.
- DDNS record status line 「当前 IP：<ip>」 renders the IP as one `font-mono` span with no break point. 沪台IPLC is the
  only node with AAAA (IPv6) DDNS records: `240e:b8f:b07:4004:ca:8aff:fec0:2813` = 314 px min-content.
- Room in the dialog: 308 px at 390 px wide, 293 px at 375, 278 px at 360 → content 6 / 21 / 36 px too wide, the right
  side (DDNS box border, inputs) clipped by the dialog.
- All other 32 nodes: no overflow (checked each edit dialog at 390 px on read-only prod).

## Fix
- `vite-frontend/src/pages/node/ddns-section.tsx`: 「当前 IP」 span → `min-w-0 break-all`; the 「节点上报的网卡地址…」
  line → `[overflow-wrap:anywhere]` (same long-IPv6 risk on narrow phones).

## Tasks
- [x] Reproduce on read-only prod (fork.185) at 390 / 375 / 360 px, find the widening element (min-content bisect).
- [x] Fix in ddns-section.tsx.
- [x] eslint (only 2 pre-existing prettier warnings) + `npm run build` OK.
- [x] Verify new dist against read-only prod data: min-content 314 → 257 px, fits at 360 / 375 / 390 (screens in
      the session scratchpad: cmp-before-375.png vs cmp-after-375.png).
- [x] Release with the next FLVX batch (ledger row added). → released in **3.0.27-fork.186** with plan 341 (release doc plan 342), panel swap 11-29 20:37:13–20:37:20 TW; prod check: Leikwanhost 沪台IPLC 编辑 fits at 360 / 375 / 390 px.
