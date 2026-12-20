# 441 — Mieru inbound: drop the leftover UDP listener (agent nft, Mieru only)

Owner 12-20 (after fork.222): 「按你推荐的做就行了。禁用 UDP 只是针对 MIERU 这个协议，其他的协议没有说要特别处理」.
Task mieru-udp-drop-441 (Claude xhigh, coordinator a23233b6). Base = fork.223 (b69c6061).

## Problem
fork.222 (plan 439) made Mieru TCP-only in the panel, links and subscriptions, but the pinned Core's
Mieru server still binds TCP **and UDP** on the inbound port (`Server.Network()` hard-codes both, no
config key). Memory `no-xray-protocol-patches`: no protocol patch → close the UDP side in the kernel.

## Design
- Agent landing manager owns a dedicated table `inet flvx_mieru_udp`:
  ```
  table inet flvx_mieru_udp {
    set ports { type inet_service; elements = { <mieru ports> } }
    chain input { type filter hook input priority filter; policy accept;
      meta l4proto udp udp dport @ports counter drop }
  }
  ```
  - `input` hook = only packets delivered to a local socket (post-DNAT); forwarded / DNATed
    traffic (nft forwards, docker) is never matched. A drop in one base chain is final; other
    tables' accepts do not matter and nothing else in them is touched.
  - Own table, not `inet flvx` (rebuilt on every WebSocket reconnect) and not
    `flvx_machine_protection` (overload guard). Same google/nftables library as those.
- Port set = enabled **public** (`Listen == ""`) Mieru nodes of the enabled desired state, minus
  - a port that any other (non-Mieru) desired node also uses (any listen address), and
  - a port where a UDP socket is bound by another uid than the landing Core's
    (`/proc/net/udp{,6}`, read only while the Mieru set is non-empty) → skipped + logged.
- Applied on every landing tick (10 s) and every Apply, **before** the Core reconcile (a port
  that moves from Mieru to SS2022 loses its drop before the Core rebinds it). Rebuilt only when
  the set changed or the table vanished; empty set → table deleted. Agent graceful stop deletes the
  table (rollback to an older agent leaves nothing); the next start re-adds it on its first tick.
  Core removal (RemoveCore) empties it.
- Nothing else changes: SS2022 / Snell / VLESS / AnyTLS / tunnels / forwards UDP untouched; user
  rate / machine protection keep listing the port as before.
- Panel: no code change; release still swaps the panel (OTA version = panel version).

## Checklist
- [ ] Wait for release-fork223-442 to finish; base = fork.223
- [x] Agent: port-set derivation (`landing/mieru_udp.go`) + nft apply (`mieru_udp_linux.go`, stub other)
- [x] Hook into Run tick / Apply / RemoveCore / agent Stop
- [x] Unit tests: Mieru-only, other protocols excluded, chain copies excluded, shared port skipped,
      foreign UDP owner skipped, add / remove / port change / disable
- [x] nft unit/netns test: table built, set follows changes, empty → table gone
- [x] Lab (netns): Mieru UDP blocked, Mieru TCP works, SS2022 UDP on the same box works
- [x] go vet + go test (landing, socket) vs base
- [ ] Commit, push, CI green

- [ ] Tag next fork (3.0.27-fork.224?), release assets verified
- [ ] Prod panel backup + swap + health
- [ ] OTA Dmit T1 (node 34, runs Mieru 168 :30000) + Dmit Lax T1 (node 66, Mieru enabled, no Mieru node) per window rule
- [ ] Per-node check: nft set = Mieru ports only, other UDP untouched, Mieru TCP node 168 unaffected, before/after table
- [ ] Memory + ledger updates, plan complete commit

## Test results (12-20)
- Unit (`mieru_udp_test.go`, 8 tests): Mieru-only set (SS2022 / VLESS / Snell / AnyTLS / VLESS-Enc excluded,
  chain copy + disabled Mieru excluded), shared port skipped, foreign UDP owner skipped (and re-added when
  it goes), /proc/net/udp{,6} parsing, add / port change / reuse by SS2022 / disable / RemoveCore / release,
  fail-safe on unreadable owners (only already-dropped ports stay), engine error retried.
- `TestMieruUDPDropNftNetns` (root, lab netns, no Core): UDP to the Mieru port dropped over IPv4 + IPv6,
  its TCP and every packet to the neighbour port pass; another table's `udp dport … accept` neither reopens
  it nor gets touched; unchanged set = no rebuild; port change, vanished table healed, empty set → table
  gone, leftover of an earlier process replaced / removed, release.
- `TestMieruUDPDropCoreNetnsE2E` (pinned Core v1.4.96 + mihomo, 47 s): rev 1 SS2022 :31401 + Mieru :31407 →
  set {31407}; SS2022 TCP + UDP(DNS) ok, Mieru client transport TCP: TCP + UDP-in-Mieru ok, transport UDP:
  TCP and DNS fail (12 packets dropped). rev 2 SS2022 #2 takes :31407 → table gone, SS2022 #2 TCP + UDP ok.
  rev 3 Mieru back → agent stop removes the table → new Manager (restart) re-adds it 110 ms after start,
  Mieru TCP ok, UDP transport blocked again.
- `go vet ./...` clean; `go test ./landing ./socket ./machineprotect ./nftables` ok (short TMPDIR: unix
  socket path limit). Full `./...`: phoneaccess `TestPhoneStreamReachesForwardService` + warmpool
  `TestAgeRetireAndReplace` failed once under full-suite load; both pass 3/3 alone on this branch and 2/2
  on base b69c6061; neither imports landing → load flake, not this change.
