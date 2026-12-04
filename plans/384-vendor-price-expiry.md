# 384 — 每台机器的真实价格 + 到期时间（厂商对齐）

Ops task (no code change, no release). Worker `vendor-price-expiry-384`, Claude high, 2026-12-04.

Goal: read each machine's renewal price / billing cycle / next due date from the vendor
portals we can already access (read-only, ≥3–5 s between requests, one site at a time) and
write `price_cents`, `price_currency`, `renewal_cycle`, `expiry_time` on prod `node` rows.
Convention (checked): `expiry_time` = 00:00 Asia/Taipei of the vendor due date (probe 194
counts UTC+8 calendar days; `RefreshNodeExpiryReminder` rolls it forward by cycle).
Allowed cycles: month / quarter / halfyear / year. Only CNY / USD prices are written.

## Checklist
- [x] Back up prod gost.db (sqlite backup API) + CSV of the 4 columns
- [x] Collect portal access per vendor (memories, secrets, newbox104 buyer sessions)
- [x] Vmsilo portal (20, 50, 51, 59 + 救命版 Vmsilo rows)
- [x] LeiKwan (48; 52/61 火山 resold)
- [x] Fachost (45) via fac-autobuy session, read-only
- [x] Boil (62, 63) via boil-autobuy session over boil-egress, read-only
- [x] DMIT (34, 49, 56) only with an existing session via dmit-egress
- [x] AWS (47)
- [x] Other vendors: bestvm, mkcloud, datawave, lightlayer, nobrand, nexkr, tcscloud, pqs, aliyun, baiducloud
- [x] Write the 4 columns on prod (busy_timeout 30 s)
- [x] Verify public probe snapshot
- [x] Memory `vendor-portal-access` + MEMORY.md line; summary; clean scratch

## Result (2026-12-04 ~17:40 TW)
Backup: /opt/flvx-svc/rollback/pre-384-prices-20261204T092530Z.db (+ .csv of id/name/expiry_time/renewal_cycle/price_cents/price_currency).
Rollback = restore those 4 columns from the CSV for ids 45 47 51 55 59 62 63.

| node | vendor source | price | cycle | vendor due | panel before → after |
|---|---|---|---|---|---|
| 45 Fachost seednet 黑五 | fachost.cloud (buyer profile copy) | $258.99 | year | 2027-11-22 | unchanged |
| 51 vmsilo 沪日首发 | portal.vmsilo.com #360 | ¥60 | month | 2027-01-12 | 2026-12-12 → 2027-01-12 |
| 59 vmsilo 沪美 | portal.vmsilo.com #826 | ¥28 | month | 2027-01-03 | 08:00 → 00:00 same day |
| 62 Boil Hinet 马年 | cloud.boil.network #4048 | $248 | year | 2027-04-29 | 2027-04-27 → 2027-04-29 |
| 63 Boil HKT 99u | cloud.boil.network #3067 | $99 | year (was month) | 2027-02-22 | 2026-12-07 → 2027-02-22 |
| 47 AWS HK | Lightsail micro bundle list price (estimate) | $7 | month | — | unchanged |
| 55 NexKR | order record 10-16 (gross, coupon was first month only) | $4.30 | month | — | unchanged |

Not readable (user): DMIT (no creds, ban risk), LeiKwan VPS 48 (buy site hCaptcha; v3 = Bridge only, Bridge #947 expires 2027-12-21),
vmsilo 20/50 + 救命版 元旦款 rows (not in imolr@163.com account), bestvm, mkcloud, datawave, lightlayer, nobrand, tcscloud, pqs, aliyun, baidu (friend).
Probe snapshot verified (days/cycle/price match).
