# 381 — 国内入口：不用域名（紧急）

Task `cn-entry-no-domain-381` (Claude). Branch `feature/3.0.27-381-cn-entry-no-domain` from
`maintenance/3.0.27-fork.201-leikwan-switch-probe` @ a93e26b4 (prod fork.201). Release = fork.202
(release doc `plans/382-release-fork202-cn-entry-no-domain.md`).

## Why
2026-12-04 a friend got an SMS from Baidu Cloud: one of our domains pointed at his 百度云广州 IP
(node 58, 106.13.17.23); his account was frozen. Chinese clouds treat a non-ICP domain resolving to
their IP as a violation. User decision: **no domain at all for any mainland entry (IPv4 or IPv6)** —
every DNS record of ours that points at a mainland IP goes; overseas names stay.

## Step A — data op on prod (DONE 12-04 16:53–17:06 TW, details `runs/cn-entry-no-domain-381/step-a.md`)
- [x] Validated DB backup + JSON dump of the 21 CF records (`/opt/flvx-svc/rollback/stepA-381-20261204T085335Z/`)
- [x] Read ddns / user_subdomain / leikwan_entry_domain code (DDNS off = no record writes; 用户专属域名 off =
      panel deletes CNAMEs, subs fall back to the stored address; the 利群 name would turn into an A
      record → mainland IP when DDNS goes off → must be retired)
- [x] Nodes 48 / 51 / 59 → IP literals (node/update, dialog fields) + DDNS / 用户专属域名 off in the same
      save; tunnels 75/78/79, 92–102, 117/118, 126–132 in_ip → IPs; hops redeployed, 0 failures
- [x] DDNS + 用户专属域名 off on the other 8 mainland nodes; expiry reminders re-dismissed
- [x] 利群 name gxccuh7 retired in the DB (`reason=cn_no_domain`) after all 利群入口 lost DDNS → the
      panel deleted its record itself
- [x] 12 node records deleted from CF (9 CNAMEs + gxccuh7 already deleted by the panel); zone 81 → 60,
      no remaining A/AAAA in mainland China
- [x] Verified: forwards/tunnels unchanged, lab render of 100 subs + every user's lists: 0 deleted names
- [x] 救命版 DB (read-only) + App 备线 data: no references
- [x] step-a.md (users to refresh / manual users with new addresses, rollback)

## Step B — code (fork.202)
Design:
- `node.no_domain` (additive bool column) = 「国内入口：不用域名」. API `noDomain` in node list / create /
  update (absent = unchanged).
- When ON the panel never creates / updates DNS for the node: DDNS sync skips it, enabling DDNS or
  用户专属域名 is refused (API + UI disabled with a short reason), turning the flag on turns both off.
- Its own leftovers go: node DDNS records (only ours: comment `FLVX DDNS`) are deleted from Cloudflare
  when the flag goes on and once at startup; 用户专属域名 names pause (record deleted by the 303 pass);
  a 利群固定入口域名 whose grant's 主入口 is a flagged node pauses (`cn_no_domain`, record deleted, IP in
  subs/links — the plan 376 IP-sub path), no new name is reserved for such a grant.
- Dynamic IP without DNS: for a flagged node the stored DDNS record rows (kept, DDNS off) say which
  source each address follows (电信 240e / 联通 2408 / 固定 IP …). When the agent-reported address of
  that source changes and the old address is a literal in the node fields, the panel replaces the
  literal (server IPv4/IPv6/extra IPs) and runs the usual node-update sync (tunnel in_ip rewrite +
  hop redeploy + listen IPs) → subs carry the new IP.
- UI (add-only): one switch 「国内入口：不用域名」 + short hint in the node dialog DDNS area; DDNS /
  用户专属域名 switches disabled with the reason when it is on; node card tag 「不用域名」.

Tasks:
- [x] Model + migration (`no_domain`), repo setters, node view / create / update
- [x] DDNS: refuse enable, sync skip, cleanup of own records (flag on + startup)
- [x] 用户专属域名: refuse toggle, effective only without the flag
- [x] 利群固定入口域名: pause when 主入口 flagged, no reservation, no warn
- [x] IP follow for flagged nodes (agent report → node literals → tunnels/hops)
- [x] UI switch + tag + disabled reasons
- [x] Tests (unit + contract) — go vet, go test ./..., tsc, eslint (no new), build
      (handler `TestNoDomainNode48` / `TestNoDomainRefusesDomainAddress`, repo `TestReplaceNodeLiteral`,
      contract `TestCNEntryNoDomainContract` SQLite + PostgreSQL; full suite 30/30 ok, contract 747 s;
      go vet 0; tsc 0; eslint 0 new (node.tsx 7 pre-existing errors as on fork.201); build ok)
- [x] Lab on a prod-DB copy (flag on for the 14 nodes: subs unchanged vs step-A state, refusal, follow)
      — fork.201 vs branch on the same snapshot: 100/100 sub renders + 28/28 users' lists identical, 0
      deleted names; DDNS enable on a flagged node refused; node/list noDomain on the 14; rollback claim:
      fork.201 on the migrated + flagged DB renders the same 100/100
- [x] Screenshots → :8791/cn-entry-no-domain/ (13 PNGs, checks 25/25, 0 page errors)
- [x] Release fork.202 (plan 382), prod upgrade, flag ON for 11 mainland + 3 IXP nodes, checks (12-04 18:12 TW)

Notes:
- A flagged node keeps its DDNS record rows as config only (domain + source); a NEW mainland node gets no
  follow source unless the rows existed before the flag (the DDNS editor is hidden while it is off).
- The fake Cloudflare of the handler tests now allows DELETE only when a test opts in (`allowDelete`);
  every older test still fails on any DELETE (plan 142 invariant for normal nodes).
