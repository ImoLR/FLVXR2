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
- [ ] Gates: vet 0; SQLite + PG (-timeout 60m) handler / repo / contract; tsc 0; eslint 0; build ok
- [ ] Lab on a prod-DB copy + screenshots (desktop + 390 px, DSF 1) + gallery `/root/mmwx-preview/landing-flag-406/`
- [ ] Merge check against 405 (`git merge-tree`), push branch, delete DB copy, summary

## Merge points with 405 (feature/3.0.27-405-landing-ipv6-entry)
(filled in after the merge check)
