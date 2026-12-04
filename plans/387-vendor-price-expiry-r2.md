# 387 — 厂商价格 + 到期时间 第二轮（用户 12-04 给的新后台密码）

Ops task (no code change, no release). Worker `vendor-price-expiry-387`, Claude high, 2026-12-04.
Same rules / write method as plan 384: read-only portal reads (services list + detail only),
one request per site ≥5 s apart, stop on 403/429/captcha; write only `expiry_time` (00:00 TW of
vendor due date) / `renewal_cycle` / `price_cents` / `price_currency` on prod `node`; CNY/USD only.
Login attempts: at most 2 per vendor (imolr@163.com, then happyli1@yeah.net), ≥60 s apart.

## Checklist
- [x] Back up the 4 columns (CSV) to /opt/flvx-svc/rollback/
- [x] Verify client-area URLs from public homepages (bestvm, datawave, nobrand)
- [x] Vmsilo 2nd account happyli1@yeah.net (20, 50 + 救命版 元旦款 read-only)
- [x] Bestvm (12, 17, 18, 25, 39, 42, 65)
- [x] Datawave (15, 26)
- [x] Nobrand (53, 54)
- [x] Write prod rows (busy_timeout 30 s, not during the fork.203 swap)
- [x] Verify public probe snapshot
- [x] Memory `vendor-portal-access` + secrets index email=; summary; clean scratch

## Result (2026-12-04 ~18:50 TW)
Backup: /opt/flvx-svc/rollback/pre-387-prices-20261204T103118Z.csv (all 34 node rows: id/name/expiry_time/renewal_cycle/price_cents/price_currency).
Rollback = set price_cents=0, price_currency='' for ids 15 20 26 50 (only columns changed; expiry/cycle untouched).

| node | vendor source | login | price | cycle | vendor due | panel expiry |
|---|---|---|---|---|---|---|
| 20 Vmsilo TW (福台 元旦款) | portal.vmsilo.com #701 | happyli1@yeah.net ✅ | ¥16 | month | 2027-01-03 | unchanged 2027-01-03 |
| 50 vmsilo 沪港 | portal.vmsilo.com #821 | happyli1@yeah.net ✅ | ¥12 | month | 2027-01-03 | unchanged 2027-01-03 |
| 15 Datawave HK 2 | datawave.sh console (HK STD 1T) | happyli1@yeah.net ✅ (imolr@163.com: 用户不存在) | ¥10 | month | 2027-01-02 | unchanged 2027-01-02 |
| 26 Datawave TW 1 | datawave.sh console (TW STD 1T) | happyli1@yeah.net ✅ | ¥10 | month | 2027-01-02 | unchanged 2027-01-02 |
| Bestvm 12/17/18/25/39/42/65 | bestvm.cloud WHMCS | both emails 「账户或密码错误」 | — | — | — | not written |
| Nobrand 53/54 | nnb.ltd (NewNB Cloud) | captcha required (1 try) | — | — | — | not written |

Read-only (救命版, not written): Vmsilo #712 sh-kr ¥58/月 due 2027-01-03, #825 sh-jp ¥24/月 due 2027-01-03, #901 sh-de ¥62/月 due 2027-01-02.
Tcscloud Seednet 57: not logged in; panel = $19/年 with expiry 2026-12-07 23:59 (probe shows 3 days) — user to confirm real due date.
Datawave price = product list price from instanceInfo (renew quote not opened). Probe snapshot verified for all 4.
