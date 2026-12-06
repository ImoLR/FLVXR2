# 406 — 「我的节点」名字前的国旗（landing node name flag）

Task `landing-name-flag-406` (coordinator 09d24391, 12-06). Build + screenshot preview only — **no tag, no release, no prod change**.
Branch `feature/3.0.27-406-landing-name-flag` from `maintenance/3.0.27-fork.208-scan-flood-notice` (6cdad2ef), worktree `/root/projects/flvxx/wt-406`.

## Why
ns-halifa (user 93) asked why his subscription nodes carry no country flag: the panel never adds one, names are the raw rule /
landing names. The user wants the flag on the **landing node (「我的节点」)**, not per subscription and not per rule, because people
often copy a single node link instead of the subscription.

## Decisions (agreed; do not widen)
- New column `landing_node.name_flag varchar(8) not null default ''`: `''` = off, `auto`, or an ISO 3166-1 alpha-2 code
  (upper case). API value `nameFlag` = `off` | `auto` | code. **Existing rows = off** → every existing link / subscription render
  stays byte-identical (clients remember the selected node by name). New nodes from the UI create dialog default to `auto`;
  API callers that omit `nameFlag` (old clients, scripts, other create paths) get off.
- **auto** = the landing server's region: native server (has a node) → its 「显示地区」 override if an admin set one, else the
  node's `region` (prod 12-06: no override set anywhere, so this is node.region on all 11 native servers); shared / no region →
  no flag. No geo lookup of IPs.
- Output = flag emoji + one space + name, computed at output time (stored name unchanged); skipped when the name already starts
  with a regional-indicator flag pair (prod has one: node 105 「🇨🇳 HiNet」).
- Where: the node's own links (直连 dialog, copy, QR, Clash / Surge / sing-box snippets, every share URI `#name`); the forward
  links shown for the node (same builder, also the 转发 page 「链接」 of a rule landing here); subscriptions: `landing_direct`
  items and `forward_link` items whose forward lands on the node (`🇹🇼 f.Name · entry`, also the 固定节点名 mode). Unchanged:
  line-chain forwards, external landings / 外部节点, sub sources, 利群 rules (their own names, not in scope).
- Edit: there is no node edit dialog for users today (`/landing/node/update` is admin-only, no UI calls it), so the edit path is a
  new small dialog 「节点国旗」 opened from a new 「国旗」 action button on each node (admin + users, desktop + H5), backed by
  a new owner-checked endpoint `POST /api/v1/landing/node/flag {id, nameFlag}` (one column write; no agent sync — the flag
  never reaches a Core).
- Validation: `nameFlag` must be off / auto / a code in REGION_CODES (Go mirror of `vite-frontend/src/utils/region.ts`); users
  only on their own nodes (`landingOwnedNode`).
- A rule inherits its landing node's flag region even when the node's own name already starts with a typed flag (each name is
  checked on its own: no double flag on any name).
- Not flagged (out of scope, unchanged): nodes made implicitly by a forward create with only `landingServerId`
  (`ReuseOrCreateLandingNode`, API path, stays off), 利群 rules landing on a panel node (their own names), line-chain forwards,
  外部节点 / external forwards, sub sources.
- Changing the flag purges the owner's cached subscription renders (like the plan 256 external-node rename), so the next pull
  shows the new names; the stored name and the Core config never change.
- Cost: list views get the server's node region from the existing server query (`LandingNodeListData` join, no extra query —
  the plan 139 query-count test stays at 9); subscriptions / links run one `node.region` query only when a node uses 自动.

## Files
- Backend: `model/landing.go` (column), `repo/repository_landing_flag.go` (new: normalize / auto / emoji / no-double / batched
  regions / set), `repo/repository_landing_links.go` (flagged copy of the node), `repo/repository_sub_link.go` (landing names +
  rule BaseName), `repo/repository_landing_target.go` (FlagAutos on the list query), `handler/landing.go` (create, views, user
  server list, route), `handler/landing_region.go` (server views `nameFlagAuto`), `handler/landing_flag.go` (new: view helper +
  `/landing/node/flag`).
- Frontend: `pages/landing/name-flag.tsx` (new: `NameFlagField`, picker, `NodeFlagDialog`, `flaggedName`),
  `pages/landing/create-node.tsx` (name input → `NameFlagField`, `nameFlag` sent), `pages/landing.tsx` (「国旗」 button, dialog,
  flag before the name), `api/landing.ts` (types + `setLandingNodeFlag`).
- Tests: `repo/repository_landing_flag_test.go`, `handler/landing_flag_test.go`, `tests/contract/landing_name_flag_contract_test.go`.

## Tasks
- [x] Backend model + repo helpers (normalize, auto region, effective region, FlagName, batched regions)
- [x] Links: `LandingNodeLinks` uses the flagged name (URL fragment + client configs)
- [x] Subscriptions: `SubPanelLinks` landing_direct + forward_link (BaseName → fixed names too)
- [x] Handler: create accepts `nameFlag`; node views `nameFlag` / `nameFlagAuto` / `nameFlagRegion`; server views `nameFlagAuto`;
      new `/landing/node/flag` endpoint
- [x] Backend tests (off byte-identical links + sub renders all formats; auto with / without region; manual; no double flag;
      forward_link inherits; invalid code rejected; other user's node rejected)
- [x] Frontend: flag control component (checkbox + flag button + inline picker), create dialog, 「节点国旗」 edit dialog + action
      button, flag before the name in 「我的节点」 (desktop card + H5 row)
- [x] Gates: vet 0; SQLite + PG (-timeout 60m) handler / repo / contract; tsc 0; eslint 0; build ok
- [x] Lab on a prod-DB copy + screenshots (desktop + 390 px, DSF 1) + gallery `/root/mmwx-preview/landing-flag-406/`
- [x] Merge check against 405 (`git merge-tree`), push branch (CI Build Check 47649419534 green), delete DB copy, summary

## Results
- Gates (run dir `/root/flvx-workers/runs/landing-name-flag-406/work`): tsc 0, eslint 0 (changed files), `npm run build` ok,
  `go vet ./...` 0, SQLite `go test ./...` all ok after one fix (the plan 132 admin field-set contract
  `TestLandingUserServerViewContract` lists every admin server-view key, so it needed `nameFlagAuto` — caused by this change,
  not pre-existing; contract package rerun 268 s ok), PG `-timeout 60m`: handler ok (1021 s), repo ok (1541 s), contract — same
  single field-set failure (compiled before the fix), rerun of it + the 406 / node-name contracts on SQLite + PG ok.
- Prod-DB copy (lab, `unshare -n`, prod data 12-06 19:46 TW): fork.208 binary (6cdad2ef, built fresh) vs 406 with every flag off —
  12 subs × 6 formats = 72 renders (all HTTP 200), 41 nodes' links, node / server lists (new keys stripped): **117/117
  byte-identical**. Then ns-halifa set 267 / 268 to 自动 in the UI: only his sub 42 and those two nodes' links changed, and only by
  「🇹🇼 」 before the names (Clash checked as YAML data: the emoji makes the encoder quote / escape the name); every other
  user's sub unchanged. Sub 42 names: 「🇹🇼 沪台iplc转发 · Leikwanhost 沪台IPLC」, 「🇹🇼 Dmit 转发 · Dmit Nathan」,
  「🇹🇼 Boil Hinet vless直连（直连）」.
- Screenshots (DSF 1, desktop 1440×900 + phone 390×844, real accounts): http://104.145.236.29:8791/landing-flag-406/ — 改前,
  existing nodes off, create default / picker / search / manual / unticked, server without region (shared 158, admin), edit
  dialog, list with flags, link dialog (lab-made node, no real secrets), sub 42 before / after (credentials masked).
- Round 2 of the UI: the theme styles every input as its own box, so the control moved from inside the input to its left.

## Merge points with 405 (feature/3.0.27-405-landing-ipv6-entry @ 796f67d3)
`git merge-tree` of this branch and 405: **no conflicts**. The merged tree (local only, not pushed) passes `go vet`, the 406 + 405
tests (`NameFlag|LandingFlag|IPv6|…` incl. the list query-count and sub tests), tsc and eslint. Spots both branches touch, kept
apart on purpose: `create-node.tsx` (406: name input → `NameFlagField`, `nameFlag` state / request field; 405: 入口 select after
the protocol, `entryFamily`), `landing.go` create (406: `nameFlag` field first in the request struct, flag set after create; 405:
`entryFamily`, `CreateLandingNodeEntry`), `landingServerList` user loop (406: one line before `out = append`), `api/landing.ts`
(type fields placed 3+ lines away from 405's), `repository_sub_link.go` (406 flags the landing names before the loops; 405
changes the 直连 host block), `repository_landing_links.go` (406 flags the node right after loading the server; 405 the direct
host), `model/landing.go` (406 field after `ChainExternalID`; 405 before `CreatedTime`). A release merging both: take both
sides; the 405 IPv6 直连 and the 406 flag compose (flag is only the name).

## Released
fork.209 on 12-06 21:44 TW (release doc plan 407). ns-halifa 267 / 268 set to 自动 right after the swap.
