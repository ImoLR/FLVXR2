# 411 — 主页流量条：「流量排行」口径 ⓘ + 「服务器流量」不限服务器也有进度条

Task `traffic-bars-411` (coordinator be5cab6a, 12-10). Branch `feature/3.0.27-411-dashboard-traffic-bars`
from `origin/maintenance/3.0.27-fork.210-landing-ipv6-entry` (= prod fork.210). **Build + screenshots only — no tag,
no release, no prod change** (the user approves the shots first; the later release also carries plan 403).

## Why
- Admin 「流量排行」: bar + % = 该行流量 / 本窗口列表合计. Correct, but nothing says it is a share, so it read as
  「用了额度的百分之几」.
- User 「服务器流量」: a bar only when the server has its own limit; on prod 106 of 120 quota rows are 「不限」, so most
  users see no bar at all.
- User 12-10: do both, and keep the panel tidy — explanatory small print goes into one ⓘ per card (tap/click to open),
  not inline.

## Design
- Reuse `src/components/help-tip.tsx` (`HelpTip` + `TipLines`), placed right after each card title.
- A. 「流量排行」: logic unchanged. Subtitle 「计费流量…UTC+8…」 and the servers-view paragraph move into the ⓘ, plus
  「条长和百分比 = 占本期合计的比例，各行相加 = 100%，不是额度用量」. Count line drops 「（不含管理员）」 (now in the ⓘ).
  % gets `title` / aria 「占合计 x%」. SplitModal footer note → ⓘ in its header.
- B. 「服务器流量」: limited rows unchanged. 不限 rows get a light teal bar on a neutral track (new `Meter` tone `soft`,
  never amber/red) = 本期已用 / 账号总流量 (`userInfo.flow` GB × 1024³, passed as a prop from `dashboard.tsx`);
  right side 「不限 · 占账号 x%」. Account unlimited (99999 / 0) → bar relative to the user's largest server this
  period, right side just 「不限」. Bottom paragraph + per-row pool sentence → card ⓘ; a pool row keeps a tiny 「池」
  pill. Header keeps 「本期 … 起，… 重置」; 「计费流量」 moves into the ⓘ.
- Frontend only; no API / schema change. No other dashboard card, font size or weight touched.

## Checklist
- [x] Worktree + branch from fork.210 maintenance branch; plan number 411 free
- [ ] A: 流量排行 ⓘ, inline captions removed, % title/aria 「占合计」, SplitModal ⓘ
- [ ] B: `Meter` soft tone; 不限 bar vs account flow (prop); relative mode when account unlimited; card ⓘ; 「池」 pill
- [ ] Gates: tsc 0, eslint 0, `npm run build` ok
- [ ] Lab panel on a COPY of the prod SQLite DB (no agents/DDNS/TG/share jobs), fork.210 build = 改前, branch build = 改后
- [ ] Screenshots: admin 今日用户 / 本月服务器 / ⓘ open; user (a) only 不限 servers, (b) limited + 不限 mix, ⓘ open;
      desktop + 390 px phone, DSF 1, before/after; gallery `/root/mmwx-preview/traffic-bars-411/`
- [ ] Delete the DB copy + lab processes
- [ ] Commit + push branch; summary `/root/flvx-workers/runs/traffic-bars-411/summary.md`
