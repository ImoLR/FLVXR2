# 327 — 我的节点 tree (落地 → 我的节点, 节点 → 服务器)

User 2026-11-28: a friend coming from 妙妙屋 finds 落地 / 转发 / 我的节点 / 节点 confusing,
and 复制链接 lives in two places. Agreed restructure (build + screenshots only, no release):

- Menu: 「节点」(/node, admin) → 「服务器」; 「落地」(/landing) → 「我的节点」 (paths unchanged).
- 服务器 page gets 妙妙屋接入设置, 出站与路由, 落地全局设置 and the landing attention banners.
- 我的节点 page = one tree: server groups (header = the old server card facts) → node cards →
  children (转发 · name / 链式出口 → 外部节点), last group 我的外部节点 → children
  (线路机加速 · 线路 / 端口转发 · name). Up to 3 children, more folded.
- Forward page: 手动填写 → 「复制地址」; 面板节点 / 外部节点 → 「复制链接 ›」 (jumps to the
  tree, ring on the child row + its 复制链接), 「复制」 → 「复制一条」.

Branch `feature/3.0.27-327-my-nodes-tree` (from fork.179 branch @ 0c3b70d8). Panel only.

## Checklist

- [x] Backend: `POST /api/v1/landing/tree` (external nodes of the caller — admin `all` = every user —
      + plan-108 chain forward → external node map), Repository method, contract test (user isolation)
- [x] Menu labels admin + H5 (服务器 / 我的节点) + navigation texts (节点页 → 服务器页, 落地页 → 我的节点)
- [x] 服务器 page: view switch 服务器 | 出站与路由 | 妙妙屋接入, 落地全局设置 button, attention + scan banners
      (查看 → 我的节点 focus), ⚠ on 「落地设置」
- [x] 我的节点 page: server-group tree (header facts, ＋创建节点, 设置 / 共享详情), empty granted servers,
      node cards + child rows with connector lines + fold, 链式出口 child
- [x] 我的外部节点 group (cards, children, 被 N 个面板节点用作链式出口, 管理 = existing manager,
      unlisted pasted chain targets)
- [x] Admin: 只看我的 / 全部用户 switch, owner chips, search; chain-only servers only in 全部用户
- [x] `?focus=forward:<id>` / `node:<id>` / `server:<id>` / `external:<id>` arrival: open group, unfold,
      scroll, gold outline on the row + ring on 复制链接 (15 s or next click/tap)
- [x] Forward page: 复制地址 / 复制链接 › / 复制一条 (table, compact table, cards)
- [x] go test ./... + contract tests, npm run build (tsc + vite) + eslint on changed files
- [x] Lab + screenshots (desktop 1440 + 390 phone, light + dark) a–i, gallery /root/mmwx-preview/my-nodes-tree/
- [x] Push, CI green (CI 46142416717: frontend, backend, PG contract, agent all green), ledger row 327 待用户看图, summary

## What changed

Backend (additive, no DB migration):
- `repo.LandingTreeData(owner, all)` (repository_landing_tree.go): external nodes of one owner (or all
  + owner names) and every plan-108 chain forward → the external node it was made from. A chain keeps a
  copy of the node, not its id: match within the same owner on the node data (credentials included, tag /
  IP version ignored), else the only node of that owner with the same protocol + address; a pasted link
  not in the list stays 0. Three queries.
- `POST /api/v1/landing/tree` (handler landing_external.go): users always their own; admins their own,
  or every user's with `{"all": true}`. No credentials in the response.
- Contract test `TestLandingTreeContract` (sqlite; postgres when FLVX_POSTGRES_TEST_DSN is set): matching
  rules, user isolation (user asking all, another user, admin own / all), no credentials, 401.

Frontend:
- `pages/landing.tsx` rewritten as the tree (tabs 落地服务器 / 可用落地 / 全部节点 / 出站与路由 gone);
  `pages/landing/my-tree.tsx` child rows / fold / 外部节点 card; `api/landing-tree.ts`.
- Node card: same content and actions; 「链接 / 二维码」 → 「直连链接 / 二维码」, dialog shows the direct
  link (+ 利群 links) only, a line says where the forward links are now.
- `pages/node/landing-panels.tsx` + node.tsx: switch, notices, 出站与路由 / 妙妙屋接入 views, 落地全局设置;
  `LandingAttentionContext` gives 「落地设置」 its ⚠ (enable-button.tsx).
- `pages/forward/link-actions.tsx`: 复制链接 › / 复制地址; forward.tsx rows + cards use it; 复制一条.
- `ChainLinkButton` gets `ring` / `onPressed` (arrival).
- CSS `flvx-landing-tree-one`, `flvx-mytree-*` (violet child line, cyan for 外部节点 children, indigo
  外部节点 group, gold outline glow — outline because the luminous theme pins card shadows).
- Texts: 节点页 → 服务器页, 「节点」页 → 「服务器」页, 「落地」页 → 「我的节点」页, 落地页「全局设置」 →
  服务器页「落地全局设置」.

## Decisions ("your call" items)

- 服务器 page layout: one segmented switch 「服务器 | 出站与路由 | 妙妙屋接入」 above the toolbar (grey
  segmented control, unlike the coloured group pills), 「落地全局设置」 as a header button on the right,
  the two notices under it (shown in every view). Open view not remembered (always 服务器).
- Chain-only (线路机 exit) servers: a server group only in admin 全部用户 (with 链式 · N and 设置); never
  for users; their chain copies show only as 线路机加速 children of the 外部节点.
- Admin 只看我的: every non-chain-only server is listed (empty ones under 「还没有我的节点的服务器」), so
  every server's 设置 / 共享详情 stays one tap away. Users: granted servers without nodes under
  「可以创建节点的服务器」.
- Pasted 线路机 links that are not in the 外部节点 list get their own card 「未加入外部节点列表」, so every
  复制链接 › has somewhere to land.
- Glow ends after 15 s or at the next click / tap anywhere (not only on the row).
- 「管理」 in the 外部节点 group opens the signed-in account's own manager (also in 全部用户).
- Forward page: 复制链接 › shows where 复制链接 showed before (chain rules only when active); 复制地址 on
  手动填写 forwards with an entry address (not on wg_path).

## Results

- go test ./... (go-backend): all 30 packages ok; TestLandingTreeContract sqlite PASS (postgres skipped
  locally, no DSN).
- npm run build (tsc + vite): ok. eslint on changed files: new files clean; node.tsx / forward.tsx error
  counts identical to the base (pre-existing a11y errors only).
- Lab (synthetic data, isolated netns, real paneld + branch dist): 35 + 1 checks ok, 0 page errors.
  Gallery http://104.145.236.29:8791/my-nodes-tree/ (60 shots).

## Release needs

Panel only (backend binary + frontend), no DB migration, no agent / OTA. Waits for the user's OK on the
screenshots.

## Follow-up: shots of the 未加入外部节点列表 case (shot4, 2026-11-28)

- [x] Lab seed: pasted-link 线路机 forward 「朋友的香港节点」 (VLESS Reality, not in the 外部节点 list).
- [x] Shots j-virtual-external-* / j-virtual-arrival-* (light + dark, 1440 + 390) and
      k-user-no-chain-server-desktop-light (stitched: one group opens at a time); 15 lab checks ok.
- [x] Fix: the virtual card showed host:port twice (name = address, then the address again);
      my-tree.tsx now skips the address when the name already is it.
- [x] Gallery sections j / k added after d.

## 第二轮 (round 2, user approved the screens 2026-11-28 ~21:00 TW: 「补全一下这个逻辑就发布吧」)

Code facts checked first (plan 177): 链式代理 is a catch-all routing rule on the node's inbound tag
(`landingegress.appendChainRules`), after every block rule. A forward that targets the node connects to
that same inbound, so the node's direct link AND every forward to the node exit via the external node.
Fail closed: unusable external node / no outbound room → block rule on the inbound; egress plan not in
effect → the agent withholds the node (`coveredLandingTags` includes chained nodes); old agent → node off.

- [x] 1. Virtual 外部节点 card name = forward name + 「 #id」 (several forwards on one pasted link →
      first forward's name + 「等 N 条」); grey pill + address line stay
- [x] 2a. Node card: 「链式代理 → <外部节点名>」 chip (warm orange-red, bold, link icon) replaces the 出站 chip
      (desktop card, H5 card, admin views); syncing amber, failed red ⚠
- [x] 2b. 链式出口 child row always last, never folded (outside the 3-row fold), ⤷ + orange tone,
      「全部流量从「X」出去（本节点 + 上面 N 条转发）›」 / 0 forwards 「本节点的流量从「X」出去 ›」; click → external card glow
- [x] 2c. Chain proxy dialog: inline note above 保存 (走我的外部节点 / back to 直连, with N forwards)
- [x] 2d. Failed: chip red ⚠ + child row red 「链式代理未生效：本节点和 N 条转发都不通」 (reason in title)
- [x] 3. requiresAdmin: /api/v1/node-tag/, /api/v1/tunnel-group-new/ (+ same-table alias /api/v1/tunnel-group/
      and /api/v1/tunnel-list/ whose list had no check); contract test user 403 on every route, admin OK
- [x] go test ./... (SQLite) + contract, npm run build, eslint on changed files
- [x] Lab + screenshots: re-shoot j (new card name), new section l 链式代理节点 (chip, last row, fold with
      5 forwards, failed red, dialog note on/off; 1440 + 390, light + dark), captions
- [x] Push, CI green → release fork.180 (plan 328)

### Round 2 results

- Code: c6fa9122 (my-tree.tsx ChainExitRow + pinned row outside the fold, chain-proxy.tsx ChainPill / dialog note /
  ChainNote without a doubled prefix, landing.tsx virtual name + forwardCount, globals.css `flvx-mytree-kid-chain*`,
  middleware requiresAdmin + tests/contract/tag_folder_admin_guard_contract_test.go).
- Decided beyond the brief: `/api/v1/tunnel-group/*` (older alias, same tunnel_group_new table, same missing check)
  and `/api/v1/tunnel-list/*` (its list returned every tunnel name to users) are admin-only too; no frontend / H5 /
  App code calls any of the four prefixes. The 外部节点 card's 「被 N 个面板节点用作链式出口」 tag is orange now
  (same colour as the chain chip / row). H5 rows stay name + protocol (the chip shows in the expanded 「出站」 line;
  the orange row is always visible under the row).
- Tests: go vet ok; SQLite `go test ./...` 30 packages ok; PG (local 15471) handler / repo / contract ok; the new
  contract test fails on the old middleware (user got node-tag/list) and passes with it; tsc + eslint clean on the
  changed files (landing.tsx identical to the base); npm run build ok; CI 46150297209 (feature) + 46151995741
  (release branch) green incl. PG contract.
- Lab: 62/62 checks, 0 page errors, 94 shots (all sections re-shot with the round-2 build; new section l, j re-shot
  with 「朋友的香港节点 #18」). Lab seed: HK-家宽 + 1 forward (3), new node 110 「TW 家宽 链式」 with 5 forwards.
- Released as fork.180 (plan 328).
