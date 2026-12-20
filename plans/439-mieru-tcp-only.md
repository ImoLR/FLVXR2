# 439 — Mieru 只支持 TCP（去掉 UDP 底层传输选项），发版 fork.222

Owner 12-20: 「MIERU 以后就只支持 TCP，不支持 UDP，UDP 用这个协议好像完全跑不起来。以后这个协议只支持 TCP，不要搞 UDP 了。」
Closes the open issue `mieru-udp-underlay-open` (UDP underlay overcounts ~2×, rate 10 → 4.2 Mbps, disable doesn't cut) — no Core fix, the option goes away.

Base: fork.221 (`maintenance/3.0.27-fork.221-entry-ip-auto` @ b643c9ec). Branch `feature/3.0.27-439-mieru-tcp-only`.

## Prod facts (read-only, 12-20)
- `landing_server.mieru_transport`: 13 rows, all `TCP` (Mieru enabled on Dmit T1 18, Dmit Lax T1 21, Boil Hinet 158 shared 7).
- Mieru nodes: 1 — node 168 「1」 (user 7 clot88) on Dmit T1 :30000, `{"transport":"TCP"}`.
- → no data migration needed.

## Finding: server side UDP socket
The pinned Core's Mieru inbound hard-codes both networks (`proxy/mieru/server.go` `Network()` = TCP + UDP); the inbound has no config key to drop UDP, and the agent (`go-gost/x/landing`) only lists the UDP port for machine protection / per-user tc rate. Closing the UDP socket would need either a Core code change (owner: no Core fix) or a new agent nftables drop rule + OTA of Dmit T1 / Dmit Lax T1 (Dmit T1 carries live users). **Not done in this plan:** the panel no longer hands out any UDP config (server settings, node links, Clash / subscriptions all TCP), so no FLVX client uses the UDP underlay; the open socket stays as it was (still rate-shaped / machine-protected by the agent). Follow-up if wanted: agent nft `udp dport <mieru port> drop` + OTA in a quiet slot.

## Tasks
- [x] Part 0: read memories, worktree, prod read-only data check
- [x] Backend: repo normalise = always TCP; validate / handler reject explicit UDP (「Mieru 只支持 TCP」); node opts / links / Clash / sub always TCP; shared (landingcustom) check uses TCP only; comments updated
- [x] Frontend: remove TCP/UDP picker + MIERU_UDP_HINT / isMieruUdp; read-only 「TCP」 line; summary text; save no longer sends `mieruTransport`
- [x] Tests: unit + contract updated; `go test ./...` (compare failures with base); tsc + eslint + build
- [x] Screenshots before (prod read-only) / after (lab) desktop + H5 → gallery :8791/mieru-tcp-only-439/
- [x] Commit + push branch, CI green
- [x] Release: tag 3.0.27-fork.222, CI + images green, assets check
- [x] Prod: backup + rollback dir pre-fork222-*, prune, swap, health, agents online before = after, subs byte-identical, node 168 counters, logs 15 min
- [x] Ledger row 439, memories, plan marked complete

## Results
- Backend: `repository_landing_protocols.go` (MieruTransportTCP; normalise = TCP; `validateMieruTransportInput` → 「Mieru 只支持 TCP」; `LandingNodeOpts` reads Mieru as TCP; link / Clash always `TCP`; share check = TCP), `repository_landing.go` (save check), `repository_landing_shared.go`, `repository_sub_link.go`, `sublink/node.go` + `clash.go` (no Transport field, Mieru = TCP), `handler/landing.go` (stored value not carried over; absent = TCP), `landingcustom/client.go` comments.
- Frontend: `api/landing.ts` (MIERU_UDP_HINT / isMieruUdp removed, summary 「TCP 传输」, save no longer sends mieruTransport), `pages/landing/extra-protocols.tsx` (picker → read-only 「Mieru 客户端传输：TCP」), `create-node.tsx`, `pages/landing.tsx` (3 UDP hints removed).
- Tests: go vet ./... ok; `go test -count=1 ./...` all ok (0 failures); tsc / eslint / build ok. Lab (prod DB copy, offline netns): UDP save refused + row unchanged; save without field ok; legacy UDP node → links/Clash TCP; legacy UDP server row healed to TCP on next save. (clot88 has no subscription → sub check structural: sublink has no transport field.)
- Gallery: http://104.145.236.29:8791/mieru-tcp-only-439/
- Release: commit d0e9b572; branch CI 50605319175 green; tag `3.0.27-fork.222` → d0e9b572 on `maintenance/3.0.27-fork.222-mieru-tcp-only` (CI 50605666432 + Images 50605669336 green); Latest, not prerelease, same 10 assets as fork.221, compose pins fork.222, PINNED_VERSION / REPO ok in both scripts, gost-amd64 sha256 OK.
- Prod: swap fork.221 → fork.222 at 17:20:23–17:20:31 TW (deploy-222.sh); rollback `/opt/flvx-svc/rollback/pre-fork222-20261220T092023Z/rollback.sh` (DB backup quick_check ok); prune removed pre-fork221 + fork.220 images (keep one).
- Checks: /flow/test 200; agents 33/36 → 34/36 (only Boil Hinet 马年 came back online; 火山广州 / 火山上海 offline before and after); landing/leikwan tables: only traffic counters, 158 shared caps sync and routine revision bumps (15/17/19, also moving before the swap); Dmit T1 18 / Dmit Lax T1 21 revision + mieru_transport unchanged; subs 195/195 byte-identical (15 × 13 UAs, last_pull restored); node 168 no sync error, links TCP, idle (0 conns, same bytes) before and after; 5-forward diagnose 3/3 before = after (aws-hk RTT to 沪台 48 IPv6 timed out after, path issue — 48 user traffic per minute normal through the swap).
- 15 min after swap (to 17:35 TW): backend 0 panic / 0 5xx, frontend 0 5xx; post-restart redeploys all unchanged, 0 failed; one 「节点不在线」 retry for forward 641 at 17:20:26 (reconnect race) ok at 17:25:27; agents 34/36 same as right after the swap.
- Ledger row 439 (fork.222); memories updated (mieru-udp-underlay-open CLOSED, fork-release-and-deploy prod = fork.222, open-items Mieru done). Lab DB copy deleted.

**Status: COMPLETE — prod = fork.222 since 2026-12-20 17:20 TW.**
