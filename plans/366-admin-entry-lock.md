# 366 — 管理员也受「只开主入口」限制（撤销 plan 297 的管理员豁免）

Task `admin-entry-lock-366` (Claude high, coordinator 2f170922, 12-02 TW). Base: fork.195
(`maintenance/3.0.27-fork.195-leikwan-land-tcp` 77c22269), branch `feature/3.0.27-366-admin-entry-lock`.
Release = fork.196 (release doc plan 367), panel only, no DB, no OTA, App unchanged.

User 12-02 20:40 TW: 「把管理员也跟用户一样：换了订阅之后旧订阅就用不了了，把管理员的权限也改成这样，方便我朋友去测试。」

## Scope
- Admin-owned 利群 rules are held to the owner's 主入口 exactly like a user's (other 利群入口 close the port;
  换主入口 keeps the old entry only for the normal grace: sub pull with ≥1 利群 node, or 24 h).
- Keep: per-rule 「所有利群入口都可用」 (`all_entries`) exempts any owner; 手机本地 (App) never nft-locked;
  admin-only views (诊断 extras, 备线, other users' rows, plan 301 viewer-entry rows).

## Checklist
- [x] 1. Backend: drop `lkGen.admins` + admin skip in `entryLocked`; drop `AdminUserIDs` repo method
- [x] 2. Backend: drop `ownerAdmin` from grant view + rule view; `entryClosed` without admin skip
- [x] 3. Backend: grant save / grace end on sub pull — confirm no admin skip (comment 297 refs)
- [x] 4. Frontend: drop `ownerAdmin` (api types, AllEntriesPill, grant-dialog notes); admin own grant shows
      the amber 换主入口 notice (GraceNotice) like the user page
- [x] 5. Tests: plan 297 "admin not locked" → "admin locked like users"; all_entries still exempts; 手机本地 unaffected
- [x] 6. Gates: go build, vet, handler tests, SQLite contract; tsc, eslint, npm run build
- [x] 7. Commit + push branch

## Results
- Code commit 6549ea4f (12 files). Backend: `lkGen.admins`, `Repository.AdminUserIDs`, `ownerAdmin` (grant + rule
  views) removed; `entryLocked` / `entryClosed` no admin skip. Grant save and the sub-pull grace end had no admin skip
  (unchanged). Frontend: `ownerAdmin` gone; admin rows get the normal 所有入口可用 / 仅主入口 pill; grant dialog grace note
  as for users; `GraceNotice` moved to entry-state.tsx and shown on the admin page (desktop + H5) for the admin's own grant.
- Gates: go build + vet ok; `go test ./internal/...` ok; SQLite contract `./tests/contract/...` ok (225 s, no flake this
  run); plan 297 tests flipped (phone-local: admin held, all_entries exempts, admin 换主入口 grace ended by a sub pull;
  diagnose: admin rule open only on its 主入口 58). tsc 0, eslint 0 (leikwan + api), `npm run build` ok.
  CI Build Check 46886612999 green (frontend, backend, agent, PG contract).
- Read-only preview of the new dist on prod data (fork.195 backend): desktop admin rows 广港/沪日/广台 Hinet/福台 Hinet
  「所有入口可用」, 广台 Seednet/福台 Seednet/京德 「仅主入口」; fork.195 dist showed no pill on any admin row.
