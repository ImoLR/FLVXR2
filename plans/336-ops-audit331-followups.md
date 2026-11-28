# 336 — ops follow-ups from audit 331 (no code, no release)

User 2026-11-29 ~01:15 TW: 「其他建议就按你推荐来做」. Ops only. Run dir: /root/flvx-workers/runs/ops-audit331-followups/ (summary.md = full before/after + undo).

## Tasks
- [x] 1. Bestvm US: 512 MB swapfile (not zram: ~125 MB available RAM, 3.1 GB free disk), fstab + `vm.swappiness = 10` (/etc/sysctl.d/99-flvx-swap.conf); PIDs unchanged, landing ports 30002/30003/30010 connect before+after
- [x] 2. BBR + fq on AWS HK and Tcscloud Seednet: fleet drop-ins 90-flvx-bbr.conf + modules-load flvx-bbr.conf, `sysctl -p` on that file; root qdisc → fq (AWS HK default mq handle 0 can't be deleted → `tc qdisc replace dev ens5 root handle 1: mq`); 6 forwards via AWS HK diagnose before/after equal (max +1.2 ms). Undo: AWS HK /root/flvx-bbr-backup-20261128T171840Z/restore.sh, Tcscloud /root/flvx-bbr-backup-20261128T171835Z/restore.sh
- [ ] 3. Delete 4 old shared landing rows — NOT DONE: the panel has no landing-server delete API/UI (shared rows only get revoked via mmwx sync); brief forbids raw SQL. All 4 are revoked/offline/0 nodes/0 forwards; Dmit T1 shared row still has clot88 grant (also on native), all 4 have traffic_daily history, 3 have old scan events. Options for the user: leave / add a delete action in a later fork / raw delete after backup
- [x] 4. Summary (Chinese) to runs/ops-audit331-followups/summary.md
