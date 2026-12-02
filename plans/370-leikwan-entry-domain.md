# Plan 370 — 利群汇聚固定入口域名 (one fixed entry domain per 利群 user)

User 12-02 23:30–00:10 TW (live test with a friend): NekoBox keeps the 分流 rule bound
to the old node object after a sub update, so every 换主入口 forced the friend to re-pick
nodes. Fix: every user with a 利群 grant (admins too) gets ONE fixed name
`<random>.imgamer.top`; subs / links carry the name; 换主入口 only re-points DNS.

## Design (as decided by the user / coordinator)
- Name: random 7-char label (usersub.NewLabel, unique across `user_subdomain` and the new
  table, never reused), same Cloudflare zone as the entries' DDNS records, comment
  `flvx-user leikwan-entry` (the panel only ever touches records it created).
- Record: CNAME → current 主入口's DDNS main domain (baidu-gz / aliyun-gz / volc-sh /
  volc-gz .imgamer.top); fallback A = the entry's IPv4. TTL 60, DNS only.
- 换主入口: record re-pointed by a fast pass kicked in the same request; the grant holds
  its grace (`leikwan_grant.entry_dns_wait = 1`) until the zone's authoritative servers
  answer the new target, then the 3-min grace starts (entry_changed_at = confirm time).
  Failure → retry with backoff + admin ⚠ on the grant; the old entry stays open meanwhile.
- A sub pull no longer ends the grace when the sub carried the name (owners without a
  ready name keep the plan 272/364 behaviour).
- Everywhere the 利群 entry address goes out for that user: name instead of IP (subs, all
  formats; rule 复制链接; landing 复制链接; 订阅 editor; rule rows; 诊断 path). Not 手机本地.
  Name not ready → IP as today. Nodes whose TLS SNI / ws Host would follow the server
  field keep the IP (wire bytes unchanged besides the DNS lookup; all prod rules are SS2022).
- Lifecycle (plan 303 semantics): grant 停用 / user 停用 / 到期 → record deleted, name kept,
  same name recreated on re-enable / renew; grant deleted or user deleted → record
  deleted, name retired. Zone cap / creation failing → ⚠ 「入口域名名额已满/创建失败」, IP kept.

## Why a separate table (not a `user_subdomain` row)
`user_subdomain` rows are planned by `usersub.Compute` from node usage (non-admin users,
CNAME only, TTL 120, toggle per node) and read by ~15 queries of a live system. A 利群 name
follows the grant (admins included), may be an A record, TTL 60, and gates the grace.
So: table `leikwan_entry_domain`, but everything else is reused — label generator, label
uniqueness (both tables), the 303 zone cache (`userSubCheckZone`: quota/room, auth servers,
listing), CF client, error texts / backoff, authoritative check (extended to read the answer).

## Tasks
- [x] Model `LeiKwanEntryDomain` (`leikwan_entry_domain`, TableName, portable columns) +
      `LeiKwanGrant.EntryDNSWait`; AutoMigrate.
- [x] ddns: `AuthoritativeAnswer` (CNAME / A rdata) + entry record create/update/delete
      (TTL 60, own comment, read-back delete guard).
- [x] Repo: entry-domain CRUD, label taken across both tables, grace queries honour
      `entry_dns_wait`, release / restart helpers.
- [x] Handler: loop (kick + 10-min pass; idle = 1 COUNT), reserve, CF sync (create / re-point /
      delete, cap), authoritative confirm, grace release, admin ⚠, views.
- [x] Hooks: grant save (re-point + wait), grant delete / user delete (retire), user
      停用 / 到期 / renew (pause / resume via pass), sub pull (no grace end when named),
      303 zone listing counts our records as ours.
- [x] Addresses: lkEntry.Domain → subs, rule link, landing links, rule rows, diag, sub editor.
- [x] Frontend: grant dialog + admin grant rows + user page 「入口域名」 pill/state;
      换主入口 text for named owners; GraceNotice while DNS re-points.
- [x] Tests: reserve, re-point on 换主入口, grace held until confirm then 3 min, sub pull does
      not end a named grace, sub output (all formats) name vs IP, lifecycle; SQLite contract.
- [x] Gates: vet, go test ./..., SQLite contract, tsc, eslint, build.
- [x] Real-CF check: one test record (create / re-point / delete, authoritative) — listed in
      the summary.
- [x] Release fork.198 (plan 371), prod migration (imolr gxccuh7.imgamer.top → baidu-gz), checks.

## Result
Released as fork.198 (12-03 00:57 TW), see plan 371. Real-CF test record `flvxtest370-eb8744775b.imgamer.top`
was created and deleted (TTL 60 accepted; re-point and CNAME→A via PUT both work; authoritative answers in 2.5–5 s).
Polish after the release: df3a2e70 (H5 grant card field 「域名」) → next fork.
