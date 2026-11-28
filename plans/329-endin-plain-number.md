# Plan 329 — 端内 legend pill: plain number, no 「平均」 wording

User 2026-11-28 (after fork.179): the 线路监测 「利群专线端内」 legend pill must not say 「平均」. Keep the value plan 323 introduced (range mean = the table's 平均), but show it like the old design: just the number.

## Change
- `vite-frontend/src/pages/node-monitor/chart-card.tsx` legend: 端内 pill text `平均 X ms` → `X ms`; tooltip back to the old one (live `reason` only, no 「所选时间段平均」 text); closed-state class like the live pill. Tone unchanged (live status colour, slate when stale).
- Table column 「平均」 and everything else unchanged.

## Tasks
- [x] Edit legend pill (frontend only)
- [x] tsc --noEmit + eslint on the file
- [x] Release (panel only, no DB, no OTA) — released as fork.181 2026-11-28 23:06 TW (release doc plan 332)
