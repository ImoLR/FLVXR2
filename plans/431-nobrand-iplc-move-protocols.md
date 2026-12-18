# 431 — Nobrand IPLC boxes: protocol matrix + add 1cm to FLVX

Task `nobrand-iplc-431` (2026-12-18, ops only, no release).
Boxes: 5cm 沪日 (node 53, 120.253.251.132), 沪港 (node 54, 120.253.251.146), KFC 1cm (not in FLVX yet, 120.253.251.133).
Report: `/root/flvx-workers/runs/nobrand-iplc-431/report.md`.

## Checklist

### Prep
- [x] Read memory, inventory the 3 VMs (RAM, ports, services) via `ProxyJump=fleet-aliyun-gz`
- [x] Confirm gateway source whitelist (one TCP connect each from dev box / aws-hk)
- [x] Find 1cm mapped port range
- [x] Download + verify binaries (sing-box, xray, mita, snell-server) on dev box

### Part A — protocol matrix
- [x] Controls: each config works bypassing the gateway (loopback on the VM / overseas public IP)
- [x] 5cm 沪日 matrix through 120.253.251.132
- [x] 沪港 matrix through 120.253.251.146
- [x] 1cm matrix through 120.253.251.133
- [x] 3-minute idle-then-use check for best protocols
- [x] Optional repeat of best 2–3 from fleet-aliyun-sz
- [x] Extra entries (CT 114.28.144.71/.72/.69; IX skipped — unreachable)
- [x] Cleanup: no test processes/files on 3 VMs + aliyun-gz/sz + dev box work dir

### Part B — 1cm into FLVX
- [x] Check 53/54 no_domain ON, DDNS off (read only)
- [x] Back up 1cm (`/root/flvxx-backup-*`), create node 「Nobrand 1cm IPLC <route>」
- [x] Install agent with panel install command; node online
- [x] Standard kit (BBR+fq, journald cap) only if missing
- [x] Add node to probe group 「IPLC」 via API

### Wrap-up
- [x] report.md + summary.md
- [x] Commit this plan (docs only, no push)

## Result (2026-12-18)
- Gateway (all 3 boxes, CM + CT entries, mainland sources only) judges the client's **first packet**: TLS / HTTP / SOCKS / QUIC / fully-encrypted
  random first packets are silently black-holed; anything after a passing first packet flows. Stricter than the 10-14 test (TLS no longer passes).
- PASS: Snell v4/v5, Mieru TCP/UDP, SSH, WireGuard (UDP), gost relay over plain TCP (FLVX tunnel 「TCP」), relay+mtcp (~15 Mbit/s only), gost sshd.
- BLOCKED: SS-2022, SS-AEAD, VLESS-Reality-Vision, VLESS Encryption (random/native/xorpub), Trojan, AnyTLS, ShadowTLS v3, Hysteria2, TUIC v5,
  FLVX hops TLS (default) / MTLS / WSS / MWSS.
- Speeds via 阿里广州: 5cm ≈125/100, 沪港 ≈155/115, 1cm ≈87/75 Mbit/s; VM CPU Snell 4–7 %, Mieru 8–13 %, SSH 8–12 %, WG 25–49 %. 3-min idle OK.
- Recommendation: Snell v5 first, Mieru TCP second; FLVX hops into these boxes must use 「TCP」.
- 沪港 (54) egress has a PMTU black hole (path MTU 1448, eth0 1500) — fix proposed, not applied.
- Node 67 「Nobrand 1cm IPLC 沪日」 created + agent fork.218 (flux_agent migration skipped) + probe group IPLC [48,54,53,67].
- Note: plan number 431 is also used by `431-leikwan-phone-backup-via-entry.md` on another branch.
- Full report: `/root/flvx-workers/runs/nobrand-iplc-431/report.md`.
