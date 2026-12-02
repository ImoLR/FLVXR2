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
- [ ] 1. Backend: drop `lkGen.admins` + admin skip in `entryLocked`; drop `AdminUserIDs` repo method
- [ ] 2. Backend: drop `ownerAdmin` from grant view + rule view; `entryClosed` without admin skip
- [ ] 3. Backend: grant save / grace end on sub pull — confirm no admin skip (comment 297 refs)
- [ ] 4. Frontend: drop `ownerAdmin` (api types, AllEntriesPill, grant-dialog notes); admin own grant shows
      the amber 换主入口 notice (GraceNotice) like the user page
- [ ] 5. Tests: plan 297 "admin not locked" → "admin locked like users"; all_entries still exempts; 手机本地 unaffected
- [ ] 6. Gates: go build, vet, handler tests, SQLite contract; tsc, eslint, npm run build
- [ ] 7. Commit + push branch
