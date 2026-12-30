# 450 — TG 面板文案：重新绑定可以自助（build + release 3.0.27-fork.228）

Owner 12-30 「把你说那个也改了吧」. Since plan 417 r2 a user can generate his own 授权码 in the web panel
个人中心 → Telegram (`/api/v1/tg/link/code` without userId), and binding with a new code replaces his old TG link
(`Repository.TGBindWithCode`). Several bot texts still said only the admin can give a new code.

Scope: texts only — no logic, no DB, no agent, no App, no new buttons/flows. Panel-only release.

Base: `maintenance/3.0.27-fork.227-all-users-by-server` (= tag 3.0.27-fork.227, prod).
Branch: `feature/3.0.27-450-tg-rebind-text` → `maintenance/3.0.27-fork.228-tg-rebind-text`, tag `3.0.27-fork.228`.

## Text changes

| Where | Before | After |
|---|---|---|
| `tgbot/panel_text.go` `UnbindAskText` (/unbind 确认) | 解除后要找管理员重新要授权码。 | 解除后可以在网页面板「个人中心 → Telegram」重新生成授权码，或找管理员要。 |
| `tgbot/panel.go` `TextUnbindDone` | 以后要用请找管理员重新要授权码。 | 以后要用：在网页面板「个人中心 → Telegram」生成授权码发给我，或找管理员要一个。 |
| `tgbot/panel.go` `TextBadCode` | 请核对后再发，或找管理员重新要一个。 | 请核对后再发，或在网页面板「个人中心 → Telegram」重新生成一个（也可以找管理员要）。 |
| `tgbot/panel.go` `TextUnbound` (未绑定 /start 等) | 把管理员给你的 授权码 直接发过来，或者点管理员给的绑定链接。 | 把 授权码 直接发过来（在网页面板「个人中心 → Telegram」自己生成，或找管理员要），或者点绑定链接。 |
| `handler/tgpanel.go` Mini App login 40410 | 这个 Telegram 还没绑定面板账号，请找管理员要绑定链接 | 这个 Telegram 还没绑定面板账号：在网页面板「个人中心 → Telegram」生成授权码发给 bot，或找管理员要绑定链接 |

`HelpText` (bound user) has no admin-only idea → unchanged. Mini App gate shows the backend 40410 msg as-is → no
frontend change. Pinned strings updated: `tgbot/notice_test.go` (TextUnbound strip), contract
`tg_panel_contract_test.go` (40410).

## Checklist
- [x] Worktree + branch from fork.227 maintenance branch
- [x] Text edits (5 strings) + pinned test strings
- [x] Gates: go vet 0; tgbot + handler unit tests; TG panel contract test (base comparison for known flakes)
  - go vet ./... 0; `internal/tgbot` ok; `internal/http/handler` ok (278 s).
  - Contract `TestTelegram*` (SQLite): AdminView + Bot PASS; Panel (`:160 timeout waiting for bound`) + Notice
    (`:183 timeout waiting for bound alive`) FAIL — identical on untouched tag 3.0.27-fork.227 (pre-existing, fails
    before the changed 40410 assertion at :185; CI does not run these). The 40410 path was exercised by a temporary
    copy of the test (setup → unbound login, not committed): PASS with the new message.
- [x] Commit + push branch, CI Build Check green (703da321, CI 52693519810)
- [ ] Maintenance branch + annotated tag 3.0.27-fork.228, Images green, release assets verified
- [ ] Prod: confirm running fork.227, snapshots before (agents, subs, DDNS)
- [ ] Prod backup + rollback dir pre-fork228-*, prune (keep one)
- [ ] Swap to fork.228, checks after (version, agents, subs, DDNS, logs 15 min, bot polling / Mini App / menu)
- [ ] New texts verified from the released code (unit level, no real bot messages)
- [ ] Memory + ledger updates, plan marked complete
