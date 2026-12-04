# 385 — Public probe phone list: fork.200 typography / density (BUILD ONLY)

Branch `feature/3.0.27-385-probe-phone-compact` (stacked on 383
`feature/3.0.27-383-probe-desk-restore`), worktree `flvxx-383`.

User 12-04 ~17:55 TW: the fork.201 phone list (plan 378) feels 「有点大、有点粗」.
They like the fork.200 表格's typography and density (14 px semibold names,
12 px pills, tight rows) — 「精致一点、紧凑一点、更整齐、更清晰」. Keep the 378
phone LIST layout; change only sizes / weights / spacing. Desktop (≥ 640 px) =
383 result, untouched. No backend / DB / agent / OTA. No release here.

## Tasks
- [x] branch from the pushed 383 branch; plan doc
- [x] A (fork.200 sizes): row (name 14px/600, padding, min-height, dot, flag/crown, chevron)
- [x] A: price + days pills 12px/600, 18 px high (= fork.200 table pills)
- [x] A: header title, icon buttons, KPI card, chips, scope line, list radius
- [x] detail sheet: check against the list, adjust only if clearly heavier (16 px / 600 title, 12 px rows — not heavier; unchanged)
- [x] B (one step bigger, name 15px) as a lab CSS override
- [x] gates: tsc 0, eslint 0 on changed files, npm build ok
- [x] lab on a COPY of prod data (示例数据: crown Dmit Nathan + prices); measure sizes
- [x] screenshots 390 + 360 at DSF 1, 390 at DSF 3 (shown 390 CSS px); fork.200 | fork.201 | A | B
- [x] gallery /root/mmwx-preview/probe-phone-385/ (简体中文, stacks < 800 px)
- [ ] push branch, CI green
- [ ] clean lab copies; summary
