# 383 — 公开探针电脑版：恢复 fork.200 原样式，只加皇冠 + 价格标签

Branch `feature/3.0.27-383-probe-desk-restore` (from `maintenance/3.0.27-fork.201-leikwan-switch-probe`).
BUILD ONLY — release is a separate task after the user approves the screens.

## Why
Plan 378 (fork.201) replaced the desktop 「表格」 with a CSS-grid row copied from
the phone mockup (bigger / heavier fonts, 650 weights, fractional px, no distro
icon, no 延迟 column, 52 px rows). The user only wanted the phone's special
designs carried over: the crown (+ gold row tint) and the 年付/月付 price pill.

## Scope (desktop ≥ 640 px only; phone list unchanged)
- 表格 = the fork.200 `<table>` + `CompactRow` again (same fonts, sizes,
  columns incl. 状态 / 延迟, paddings, hover), plus:
  - crown on the flag (`FlagCrown`, a size that fits a 14 px name line) and the
    faint gold row tint (`CROWN_ROW_DESK`) on crowned machines;
  - new 「价格」 column right after 到期 (only when some machine has a price or
    cycle), `PricePill` sized like the table's other pills (12 px, semibold,
    18 px line);
  - 到期 column = the fork.200 `ExpiryPill`; while the 价格 column shows (it
    carries 年付 / 月付), the pill drops its own 「年付 ·」 prefix so the cycle
    is not printed twice in one row (every prod machine has a cycle, so the
    价格 column shows on prod even without prices).
- 卡片 = fork.200 card (StatusPill + ExpiryPill stacked on the right) + crown
  + gold card tint + price pill as a third stacked pill (picked over 「price +
  days on one line」, which widened the right column and cut names more; the
  days pill drops its 年付 prefix next to a price pill, so the right column is
  narrower than fork.200's and names show more).
- Price column shown → cells use px-2.5 instead of px-3 so the table stays as
  wide as fork.200's (1440 px: 0 px sideways overflow; with px-3 it was 43 px).
- Toolbar / KPI / header on desktop = fork.200 styles; 378 functions kept
  (分组 order, 默认打开分组, sort, search, 卡片/表格).
- Remove DeskRow / DeskHeader / deskColumns / UsageBar (desktop-only 378 code).

## Checklist
- [x] tags.tsx: desk PricePill size (integer px), desk crown size, card tint
- [x] card.tsx: CompactRow back (+ price column, crown tint); ServerCard right column back + price pill
- [x] rows.tsx: drop desktop grid code, keep PhoneRow
- [x] probe-app.tsx: desktop table + fork.200 toolbar styles
- [x] gates: tsc 0, eslint 0 on changed files, npm build ok
- [x] lab panel on a copy of prod data (示例数据: crown on Dmit Nathan, a few prices)
- [x] screenshots at DSF 1 (1440×900, 1920×1080, light/dark) + DSF 1.25 set; 改前 fork.200 / 现在线上 fork.201 / 改后; phone 390 one shot
- [x] gallery /root/mmwx-preview/probe-desk-383/ (简体中文 captions)
- [x] push branch, CI green (d77005c2, CI Build Check 47311838307 success)
- [x] clean lab copies; summary

## Result (2026-12-04, BUILD ONLY — not released)
- Head d77005c2 on `feature/3.0.27-383-probe-desk-restore`; CI 47311838307 green.
- Gates: tsc 0, eslint 0 (src/probe), prettier clean, npm build ok.
- Lab (fork.201 paneld on a prod-DB copy, `unshare -n`; live numbers from a
  read-only prod public snapshot; 示例数据 = crown Dmit Nathan + 12 prices):
  table fonts new = 11/12/14 px, weights 400/500/600, row 53 px, columns =
  fork.200 + 价格 (fork.200: 11/12/14 px, 400/500/600, 53 px); sideways
  overflow at 1440 = 0 px; 3 identical WS frames → 0 DOM mutations in 39
  rows; phone 390 fork.201 vs new pixel-identical (0 px diff); 0 page errors.
- Gallery http://104.145.236.29:8791/probe-desk-383/ (DSF 1 at 1440/1920
  light+dark, DSF 1.25 set, 改前/现在线上/改后, crown crops, card options, phone).
- Release = separate task after the user approves the screens.
