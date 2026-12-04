# 388 — Bestvm 7 台的价格 + 到期时间（厂商价格第三轮）

Ops task (no code change, no release). Worker `vendor-price-bestvm-388`, Claude high, 2026-12-04.
Same rules / write method as plans 384 + 387: read-only portal reads (services list + service detail only),
one request at a time ≥5 s apart, stop on 403/429/captcha; write only `expiry_time` (00:00 TW of
vendor due date) / `renewal_cycle` / `price_cents` / `price_currency` on prod `node`; CNY/USD only.
Login: bestvm.cloud, email happyli1@yeah.net (user 12-04 corrected password) — exactly ONE attempt.

## Checklist
- [x] Back up the 4 columns (CSV) to /opt/flvx-svc/rollback/
- [x] One login to bestvm.cloud (happyli1@yeah.net)
- [x] Services list + detail pages; match nodes 12/17/18/25/39/42/65 by IP / hostname; 救命版 rows read-only
- [x] Write prod rows (busy_timeout 30 s, no container touch)
- [x] Verify DB + public probe snapshot
- [x] Memory `vendor-portal-access` + secrets index; summary; clean scratch

## Result (2026-12-04 ~19:10 TW)
Login: ONE attempt, happyli1@yeah.net → OK (no captcha). Requests: login page, login POST, services list, 8 detail pages; 6 s apart; no 403/429.
Backup: /opt/flvx-svc/rollback/pre-388-prices-20261204T105711Z.csv (all 34 node rows).
Rollback: restore ids 12 17 18 25 39 42 65 from that CSV (before: price 0 / currency '' on all 7; node 12 cycle month + expiry 1798992000000 = 2027-01-04; node 65 expiry 1816646400000 = 2027-07-27 08:00 TW).

| node | Bestvm service | price | cycle | vendor due | panel expiry before → after |
|---|---|---|---|---|---|
| 12 Bestvm TW | #15637 台湾BGP-Lite-1T 188.253.6.237 | ¥150 | year (panel had month) | 2027-08-04 | 2027-01-04 → 2027-08-04 |
| 17 Bestvm US | #15435 美国Pro 155.254.127.160 | ¥5 | month | 2027-01-03 | unchanged |
| 18 Bestvm JP B | #14038 日本BGP-B-1T 188.253.118.132 | ¥11 | month | 2027-01-02 | unchanged |
| 25 Bestvm HK STD | #13973 香港BGP-Standard-1T 150.129.43.123 | ¥10 | month | 2027-01-01 | unchanged |
| 39 Bestvm sg 年付 | #15679 新加坡BGP-Lite-1T 185.36.192.124 | ¥135 | year | 2027-04-04 | unchanged |
| 42 Bestvm HK 年付 | #10033 香港BGP-Lite-1T 163.53.18.89 | ¥130 | year | 2027-11-25 | unchanged |
| 65 Bestvm DE 9929 | #17569 德国Pro-Special-1 82.139.221.88 | ¥344.40 | year | 2027-08-01 | 2027-07-27 08:00 → 2027-08-01 00:00 |

Read-only, not written: #3983 台湾BGP-Lite-1T 188.253.6.43 ¥105/年 due 2027-01-06 (not in the FLVX panel or ssh-inventory).
Cancelled rows ignored: #17064 #16589 #16001 #15729. Public probe snapshot verified (all 7 show ¥ price + cycle; TW 243 days).
