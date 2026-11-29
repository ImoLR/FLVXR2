#!/usr/bin/env python3
"""Public-IP change E2E (plan 334): a PQS-TW-like NAT node.

Three disposable network namespaces:

  fxpipn (agent)  eth0 10.77.0.2/24 + 2a0c:9:0:1::2/64 (private IPv4 only, like PQS TW eth0)
     |
  fxpipr (router) SNAT 10.77.0.0/24 -> 45.88.0.10 (later 45.88.0.20); IPv6 routed, not NATed
     |
  fxpipp (panel)  45.88.0.1/24 + 2a0c:9:0:2::1/64: real paneld (temporary SQLite), fake
                  Cloudflare API (../ddns-e2e/cffake.py), fake ip.sb (ipsbfake.py, :80)

The agent dials panel.e2e (A + AAAA in the node's /etc/hosts) with 面板连接 IPv6 only (PQS TW
had auto and got IPv6; in this lab Happy Eyeballs picks IPv4), so its WS runs over IPv6 and
never drops when the router's IPv4 changes. The whoami check still dials both families. The node has DDNS 保持节点地址 +
one A record with source 「节点上报的出口 IPv4」 (reported).

  base agent (optional): reports 45.88.0.10 at connect (via the fake ip.sb), then misses the
    change to 45.88.0.20 for --base-wait seconds (the 11-27 / 11-28 PQS TW bug);
  new agent: reports at connect, follows the change (reported_ip_v4 + Cloudflare PUT) within
    ~2 min without a WS reconnect; idle = no reports, no Cloudflare calls, ~2 whoami SYNs/min;
    agent CPU / RSS / fds against the base agent.

Usage (root): python3 e2e.py --panel BIN --agent BIN [--base-agent BIN] --scratch DIR
              [--idle 300] [--measure 120] [--base-wait 180] [--keep]
"""
import argparse
import json
import os
import pathlib
import re
import signal
import sqlite3
import subprocess
import sys
import time
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "landing-acceptance"))
from flvxapi import Panel  # noqa: E402

NS_NODE, NS_RTR, NS_PAN = "fxpipn", "fxpipr", "fxpipp"
NODE_V4, NODE_V6 = "10.77.0.2", "2a0c:9:0:1::2"
RTR_IN_V4, RTR_IN_V6 = "10.77.0.1", "2a0c:9:0:1::1"
RTR_OUT_V4, RTR_OUT_V6 = "45.88.0.254", "2a0c:9:0:2::254"
PAN_V4, PAN_V6 = "45.88.0.1", "2a0c:9:0:2::1"
SNAT_OLD, SNAT_NEW, SNAT_3 = "45.88.0.10", "45.88.0.20", "45.88.0.30"
PANEL_PORT, CF_PORT, IPSB_PORT = 26700, 26701, 80
DOMAIN = "e2e-pqs-tw.imgamer.top"
CF_TOKEN = "e2e-fake-token"
ETC_NODE = pathlib.Path("/etc/netns") / NS_NODE


def sh(*args, check=True):
    r = subprocess.run([str(a) for a in args], capture_output=True, text=True)
    if check and r.returncode != 0:
        raise RuntimeError(f"{' '.join(map(str, args))}: {r.stderr.strip()}")
    return r


def nsx(ns, *args, check=True):
    return sh("ip", "netns", "exec", ns, *args, check=check)


class Lab:
    def __init__(self, a):
        self.a = a
        self.scratch = pathlib.Path(a.scratch)
        self.procs = []
        self.result = {}

    def log(self, msg):
        line = time.strftime("%H:%M:%S ") + msg
        print(line, flush=True)
        with open(self.scratch / "e2e.log", "a") as f:
            f.write(line + "\n")

    def start(self, name, argv, env=None, ns=None, cwd=None):
        out = open(self.scratch / f"{name}.log", "ab")
        argv = (["ip", "netns", "exec", ns] if ns else []) + [str(x) for x in argv]
        p = subprocess.Popen(argv, env=env, cwd=cwd, stdout=out, stderr=subprocess.STDOUT, start_new_session=True)
        self.procs.append((name, p))
        return p

    def stop(self, p):
        if p.poll() is None:
            os.killpg(p.pid, signal.SIGTERM)
            try:
                p.wait(timeout=10)
            except subprocess.TimeoutExpired:
                os.killpg(p.pid, signal.SIGKILL)

    def cleanup(self):
        for _, p in reversed(self.procs):
            try:
                self.stop(p)
            except ProcessLookupError:
                pass
        listed = sh("ip", "netns", "list", check=False).stdout
        for ns in (NS_NODE, NS_RTR, NS_PAN):
            if re.search(rf"^{ns}\b", listed, re.M):
                for pid in sh("ip", "netns", "pids", ns, check=False).stdout.split():
                    if int(pid) != os.getpid():  # the driver itself lives in the panel ns
                        sh("kill", "-9", pid, check=False)
                sh("ip", "netns", "del", ns, check=False)
        for f in ("hosts", "resolv.conf"):
            (ETC_NODE / f).unlink(missing_ok=True)
        if ETC_NODE.exists():
            ETC_NODE.rmdir()

    # ---- setup ----
    def network(self):
        for ns in (NS_NODE, NS_RTR, NS_PAN):
            sh("ip", "netns", "add", ns)
            nsx(ns, "ip", "link", "set", "lo", "up")
        sh("ip", "link", "add", "fxpipn0", "netns", NS_NODE, "type", "veth", "peer", "name", "fxpipr0", "netns", NS_RTR)
        sh("ip", "link", "add", "fxpipr1", "netns", NS_RTR, "type", "veth", "peer", "name", "fxpipp0", "netns", NS_PAN)
        nsx(NS_NODE, "ip", "addr", "add", NODE_V4 + "/24", "dev", "fxpipn0")
        nsx(NS_NODE, "ip", "-6", "addr", "add", NODE_V6 + "/64", "dev", "fxpipn0", "nodad")
        nsx(NS_NODE, "ip", "link", "set", "fxpipn0", "up")
        nsx(NS_NODE, "ip", "route", "add", "default", "via", RTR_IN_V4)
        nsx(NS_NODE, "ip", "-6", "route", "add", "default", "via", RTR_IN_V6)
        nsx(NS_RTR, "ip", "addr", "add", RTR_IN_V4 + "/24", "dev", "fxpipr0")
        nsx(NS_RTR, "ip", "-6", "addr", "add", RTR_IN_V6 + "/64", "dev", "fxpipr0", "nodad")
        nsx(NS_RTR, "ip", "addr", "add", RTR_OUT_V4 + "/24", "dev", "fxpipr1")
        for ip in (SNAT_OLD, SNAT_NEW, SNAT_3):
            nsx(NS_RTR, "ip", "addr", "add", ip + "/32", "dev", "fxpipr1")
        nsx(NS_RTR, "ip", "-6", "addr", "add", RTR_OUT_V6 + "/64", "dev", "fxpipr1", "nodad")
        nsx(NS_RTR, "ip", "link", "set", "fxpipr0", "up")
        nsx(NS_RTR, "ip", "link", "set", "fxpipr1", "up")
        nsx(NS_RTR, "sysctl", "-qw", "net.ipv4.ip_forward=1")
        nsx(NS_RTR, "sysctl", "-qw", "net.ipv6.conf.all.forwarding=1")
        nsx(NS_PAN, "ip", "addr", "add", PAN_V4 + "/24", "dev", "fxpipp0")
        nsx(NS_PAN, "ip", "-6", "addr", "add", PAN_V6 + "/64", "dev", "fxpipp0", "nodad")
        nsx(NS_PAN, "ip", "link", "set", "fxpipp0", "up")
        nsx(NS_PAN, "ip", "-6", "route", "add", "2a0c:9:0:1::/64", "via", RTR_OUT_V6)
        rules = f"""
table ip e2enat {{
  chain post {{ type nat hook postrouting priority 100; policy accept;
    oifname "fxpipr1" ip saddr 10.77.0.0/24 snat to {SNAT_OLD}
  }}
}}
table inet e2ecount {{
  counter syn4 {{ }}
  counter syn6 {{ }}
  chain synfwd {{ type filter hook forward priority 0; policy accept;
    iifname "fxpipr0" meta nfproto ipv4 tcp dport {PANEL_PORT} tcp flags & (syn|ack) == syn counter name syn4
    iifname "fxpipr0" meta nfproto ipv6 tcp dport {PANEL_PORT} tcp flags & (syn|ack) == syn counter name syn6
  }}
}}
"""
        (self.scratch / "router.nft").write_text(rules)
        nsx(NS_RTR, "nft", "-f", self.scratch / "router.nft")
        ETC_NODE.mkdir(parents=True, exist_ok=True)
        # IPv6 first: Go keeps /etc/hosts order (real DNS answers are RFC 6724-sorted,
        # global IPv6 before a NATed IPv4 — how PQS TW's WS ended up on IPv6).
        (ETC_NODE / "hosts").write_text(f"127.0.0.1 localhost\n::1 localhost\n{PAN_V6} panel.e2e ip.sb\n{PAN_V4} panel.e2e ip.sb\n")
        (ETC_NODE / "resolv.conf").write_text("nameserver 127.0.0.1\noptions timeout:1 attempts:1\n")
        # Warm the neighbour caches: a cold IPv6 path loses the agent's first SYN
        # to neighbour discovery and Happy Eyeballs then picks IPv4 after 300 ms.
        nsx(NS_NODE, "ping", "-6", "-c", "2", "-i", "0.2", "-W", "1", PAN_V6, check=False)
        nsx(NS_NODE, "ping", "-4", "-c", "2", "-i", "0.2", "-W", "1", PAN_V4, check=False)

    def snat(self, ip):
        nsx(NS_RTR, "nft", "flush", "chain", "ip", "e2enat", "post")
        nsx(NS_RTR, "nft", "add", "rule", "ip", "e2enat", "post", "oifname", "fxpipr1", "ip", "saddr", "10.77.0.0/24", "snat", "to", ip)

    def syn_counts(self):
        out = nsx(NS_RTR, "nft", "-j", "list", "counters", "table", "inet", "e2ecount").stdout
        got = {}
        for item in json.loads(out)["nftables"]:
            c = item.get("counter")
            if c:
                got[c["name"]] = c["packets"]
        return got.get("syn4", 0), got.get("syn6", 0)

    def enter_panel_ns(self):
        fd = os.open(f"/run/netns/{NS_PAN}", os.O_RDONLY)
        os.setns(fd, os.CLONE_NEWNET)
        os.close(fd)

    def panel(self):
        self.calls_log = self.scratch / "cf-calls.jsonl"
        self.calls_log.write_text("")
        self.start("cffake", [sys.executable, HERE.parent / "ddns-e2e" / "cffake.py", CF_PORT, CF_TOKEN, self.calls_log], ns=NS_PAN)
        self.start("ipsbfake", [sys.executable, HERE / "ipsbfake.py", IPSB_PORT], ns=NS_PAN)
        secret = "pip-e2e-" + str(int(time.time()))
        env = dict(os.environ, SERVER_ADDR=f":{PANEL_PORT}", DB_TYPE="sqlite", DB_PATH=str(self.scratch / "panel.db"),
                   JWT_SECRET=secret, LOG_DIR=str(self.scratch / "panel-logs"), FLUX_VERSION="3.0.27-pip-e2e",
                   GOMAXPROCS="2", FLVX_DDNS_CF_API=f"http://127.0.0.1:{CF_PORT}")
        (self.scratch / "panel-logs").mkdir(exist_ok=True)
        self.start("panel", [self.a.panel], env=env, ns=NS_PAN, cwd=str(self.scratch))
        self.enter_panel_ns()  # this driver talks to the panel / fake CF from here on
        self.api = Panel(f"http://{PAN_V4}:{PANEL_PORT}", secret)
        deadline = time.time() + 60
        while time.time() < deadline:
            try:
                urllib.request.urlopen(f"http://{PAN_V4}:{PANEL_PORT}/flow/test", timeout=2)
                return
            except Exception:
                time.sleep(0.5)
        raise RuntimeError("panel not healthy")

    def db(self, sql, args=(), write=False):
        c = sqlite3.connect(str(self.scratch / "panel.db"), timeout=15)
        try:
            cur = c.execute(sql, args)
            rows = cur.fetchall()
            if write:
                c.commit()
            return rows
        finally:
            c.close()

    def cf_calls(self):
        return [json.loads(x) for x in self.calls_log.read_text().splitlines() if x.strip()]

    def cf_record(self):
        req = urllib.request.Request(f"http://127.0.0.1:{CF_PORT}/zones/zone-e2e/dns_records?name={DOMAIN}",
                                     headers={"Authorization": "Bearer " + CF_TOKEN, "X-E2E": "1"})
        with urllib.request.urlopen(req, timeout=5) as r:
            res = json.load(r)["result"]
        return res[0]["content"] if res else ""

    def node_row(self):
        return self.db("SELECT reported_ip_v4, reported_ip_v6, status, server_ip FROM node WHERE id = ?", (self.node_id,))[0]

    def wait(self, what, fn, timeout=40, step=0.25):
        deadline = time.time() + timeout
        while time.time() < deadline:
            v = fn()
            if v:
                return v
            time.sleep(step)
        raise AssertionError("timeout waiting for " + what)

    # ---- agent ----
    def run_agent(self, binary, tag, family="ipv6_only"):
        d = self.scratch / f"agent-{tag}"
        d.mkdir(exist_ok=True)
        (d / "config.json").write_text(json.dumps({"addr": f"http://panel.e2e:{PANEL_PORT}", "secret": self.secret, "node_id": self.node_id,
                                                   "panel_ip_family": family, "http": 0, "tls": 0, "socks": 0, "block_other": 0}))
        if not (d / "gost.json").exists():
            (d / "gost.json").write_text("{}")
        env = dict(os.environ, GOMAXPROCS="2", TMPDIR=str(self.scratch))
        p = self.start("agent-" + tag, [binary], env=env, ns=NS_NODE, cwd=str(d))
        self.wait("agent online", lambda: self.node_row()[2] == 1, timeout=60)
        return p

    def agent_log(self, tag):
        return (self.scratch / f"agent-{tag}.log").read_text(errors="replace")

    def usage(self, pid):
        stat = pathlib.Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()
        ticks = int(stat[11]) + int(stat[12])
        status = pathlib.Path(f"/proc/{pid}/status").read_text()
        rss = int([l for l in status.splitlines() if l.startswith("VmRSS:")][0].split()[1])
        threads = int([l for l in status.splitlines() if l.startswith("Threads:")][0].split()[1])
        fds = len(os.listdir(f"/proc/{pid}/fd"))
        return {"cpu_s": ticks / os.sysconf("SC_CLK_TCK"), "rss_kb": rss, "threads": threads, "fds": fds}

    def measure(self, p, seconds):
        a = self.usage(p.pid)
        s4, s6 = self.syn_counts()
        time.sleep(seconds)
        b = self.usage(p.pid)
        e4, e6 = self.syn_counts()
        return {"window_s": seconds, "cpu_s": round(b["cpu_s"] - a["cpu_s"], 2),
                "cpu_pct": round(100 * (b["cpu_s"] - a["cpu_s"]) / seconds, 3),
                "rss_kb": b["rss_kb"], "threads": b["threads"], "fds": b["fds"],
                "panel_syn_v4_per_min": round((e4 - s4) * 60 / seconds, 2), "panel_syn_v6_per_min": round((e6 - s6) * 60 / seconds, 2)}

    def ws_sessions(self, tag):
        return self.agent_log(tag).count("WebSocket 连接建立成功")

    def ws_family(self, tag):
        m = re.findall(r"WebSocket 连接建立成功 \([^)]*remote=(IPv[46])", self.agent_log(tag))
        return m[-1] if m else "?"

    # ---- the PQS TW 11-29 04:03 race (plan 334 r2) ----
    def silent_v4(self, binary, tag):
        """WS over IPv4; the router silently drops the WS flow (the NAT forgot it) at the same
        moment the egress IPv4 changes. The check sees the new IP first in ~75 % of runs and writes
        the report into the dead WS; the next session must resend it."""
        self.db("UPDATE node SET panel_ip_family = 'ipv4_only' WHERE id = ?", (self.node_id,), write=True)
        self.snat(SNAT_NEW)
        time.sleep(65)  # the panel drops any report within a minute of the previous one
        agent = self.run_agent(binary, tag, family="ipv4_only")
        self.wait("connect report", lambda: SNAT_NEW in self.agent_log(tag) and self.node_row()[0] == SNAT_NEW, timeout=90)
        self.wait("record", lambda: self.cf_record() == SNAT_NEW, timeout=30)
        assert self.ws_family(tag) == "IPv4", self.ws_family(tag)
        out = nsx(NS_NODE, "ss", "-Htn", "state", "established", "dst", f"{PAN_V4}:{PANEL_PORT}").stdout.split()
        port = [x for x in out if x.startswith(NODE_V4 + ":")][0].split(":")[1]
        # Hit the race on purpose: wait for a periodic check (the agent's whoami SYN over IPv4 at the
        # router), then drop the WS and change the IP 45 s later. The next check comes 50-70 s after
        # the previous one; the dead WS is noticed only 45 s after its last pong (pongs every 20 s),
        # i.e. 70-90 s after that check -> the check sees the new IP while the WS is already dead.
        # Other agent requests to the panel come right after connect: only a SYN >= 40 s after the
        # connect report counts as the first periodic check (those start 50-70 s after connect).
        t_conn, seen = time.time(), [self.syn_counts()[0]]

        def periodic():
            cur = self.syn_counts()[0]
            if cur > seen[0] and time.time() - t_conn >= 40:
                return True
            seen[0] = cur
            return False
        self.wait("a periodic check", periodic, timeout=110, step=0.2)
        time.sleep(45)
        t0 = time.time()
        nsx(NS_RTR, "nft", "insert", "rule", "inet", "e2ecount", "synfwd", "tcp", "sport", port, "ip", "saddr", NODE_V4, "drop")
        nsx(NS_RTR, "nft", "insert", "rule", "inet", "e2ecount", "synfwd", "tcp", "dport", port, "ip", "daddr", NODE_V4, "drop")
        self.snat(SNAT_3)
        ok = True
        try:
            self.wait("reported_ip_v4 follows", lambda: self.node_row()[0] == SNAT_3, timeout=240, step=0.5)
            self.wait("record follows", lambda: self.cf_record() == SNAT_3, timeout=30, step=0.2)
        except AssertionError:
            ok = False
        dt = round(time.time() - t0, 1)
        log = [l for l in self.agent_log(tag).splitlines() if re.search(r"公网|WebSocket 连接建立成功|WebSocket连接已关闭", l)]
        changed = next((i for i, l in enumerate(log) if "公网 IPv4 变化" in l and SNAT_3 in l), None)
        closed = next((i for i, l in enumerate(log) if "WebSocket连接已关闭" in l), None)
        race = changed is not None and closed is not None and changed < closed
        res = {"ok": ok, "seconds": dt, "race_hit": race, "reported": self.node_row()[0], "cf": self.cf_record(),
               "agent_lines": [re.sub(r"\?[^ ]*", "", l)[:160] for l in log[-6:]]}
        self.stop(agent)
        self.wait("node offline", lambda: self.node_row()[2] == 0, timeout=40)
        for d in ("sport", "dport"):  # remove only the two drop rules (the SYN counters stay)
            h = nsx(NS_RTR, "nft", "-a", "list", "chain", "inet", "e2ecount", "synfwd").stdout
            for line in h.splitlines():
                if f"tcp {d} {port}" in line and "drop" in line:
                    nsx(NS_RTR, "nft", "delete", "rule", "inet", "e2ecount", "synfwd", "handle", line.rsplit("handle", 1)[1].strip())
        return res

    # ---- scenario ----
    def run(self):
        a = self.a
        self.cleanup()
        self.network()
        self.panel()
        p = self.api.call("node/ddns/provider/create", {"name": "Cloudflare imgamer.top (fake)", "providerType": "cloudflare", "token": CF_TOKEN})
        self.provider_id = p["id"]
        self.api.call("node/create", {"name": "e2e PQS TW", "serverIpV4": "pqs-tw-e2e.example", "serverIpV6": "",
                                      "port": "10000-29999", "tcpListenAddr": "[::]", "udpListenAddr": "[::]", "vendors": ["dmit"]})
        self.node_id, self.secret = self.db("SELECT id, secret FROM node ORDER BY id DESC LIMIT 1")[0]
        body = {"id": self.node_id, "name": "e2e PQS TW", "serverIpV4": "pqs-tw-e2e.example", "serverIpV6": "", "intranetIp": "",
                "extraIPs": "", "port": "10000-29999", "tcpListenAddr": "[::]", "udpListenAddr": "[::]", "vendors": ["dmit"],
                "ddns": {"enabled": True, "providerId": self.provider_id, "keepAddress": True, "records": [
                    {"domain": DOMAIN, "type": "A", "role": "main", "source": "reported"}]}}
        self.api.call("node/update", body)
        # The WS must stay on IPv6 across the IPv4 change (PQS TW: auto picked
        # IPv6 there; in this lab Happy Eyeballs picks IPv4, so pin it).
        self.db("UPDATE node SET panel_ip_family = 'ipv6_only' WHERE id = ?", (self.node_id,), write=True)
        self.log(f"node {self.node_id}: DDNS {DOMAIN} A source=reported keepAddress, 面板连接 IPv6 only")

        if a.silent:
            for i in range(a.silent):
                for tag, binary in (("fix", a.agent),) + ((("old182", a.old182),) if a.old182 else ()):
                    r = self.silent_v4(binary, f"{tag}{i}")
                    self.result.setdefault("silent_v4", []).append({"agent": tag, **r})
                    self.log(f"silent-v4 {tag} run {i}: {r}")
            (self.scratch / "result.json").write_text(json.dumps(self.result, indent=2, ensure_ascii=False))
            self.log("SILENT DONE")
            return

        if a.base_agent:
            self.snat(SNAT_OLD)
            base = self.run_agent(a.base_agent, "base")
            self.wait("base connect report", lambda: self.node_row()[0] == SNAT_OLD, timeout=60)
            self.wait("record created", lambda: self.cf_record() == SNAT_OLD, timeout=30)
            self.log(f"base agent: WS over {self.ws_family('base')}, reported {self.node_row()[0]}, record {self.cf_record()}")
            self.result["agent_base"] = self.measure(base, a.measure)
            self.log(f"base agent idle: {self.result['agent_base']}")
            t0 = time.time()
            self.snat(SNAT_NEW)
            time.sleep(a.base_wait)
            row = self.node_row()
            self.result["base_after_change"] = {"waited_s": a.base_wait, "reported_ip_v4": row[0], "cf_record": self.cf_record(),
                                                "ws_sessions": self.ws_sessions("base"), "ws_family": self.ws_family("base")}
            self.log(f"base agent {round(time.time() - t0)} s after the change: {self.result['base_after_change']}")
            assert row[0] == SNAT_OLD, "base agent unexpectedly followed the change"
            self.stop(base)
            self.wait("node offline", lambda: self.node_row()[2] == 0, timeout=40)
            self.snat(SNAT_OLD)
            # The panel keeps the base agent's (still correct again) report; its
            # gate drops the new agent's identical connect report, so that one
            # is checked in the agent's own log below.

        calls0 = len(self.cf_calls())
        agent = self.run_agent(a.agent, "new")
        self.wait("connect report", lambda: f"公网 IPv4：{SNAT_OLD}（面板看到），已上报面板" in self.agent_log("new"), timeout=60)
        self.wait("reported_ip_v4 at connect", lambda: self.node_row()[0] == SNAT_OLD, timeout=30)
        self.wait("record at connect", lambda: self.cf_record() == SNAT_OLD, timeout=30)
        row = self.node_row()
        fam = self.ws_family("new")
        self.result["new_connect"] = {"reported_ip_v4": row[0], "reported_ip_v6": row[1], "cf_record": self.cf_record(), "ws_family": fam}
        self.log(f"new agent connect: {self.result['new_connect']}")
        assert fam == "IPv6", "WS must run over IPv6 for this test: " + fam
        assert row[1] == NODE_V6, row

        # The PQS TW 04:00 case: the IPv4 changes, the IPv6 WS stays up.
        time.sleep(5)
        calls1 = len(self.cf_calls())
        t0 = time.time()
        self.snat(SNAT_NEW)
        self.wait("reported_ip_v4 follows", lambda: self.node_row()[0] == SNAT_NEW, timeout=200, step=0.5)
        t_rep = time.time() - t0
        self.wait("record follows", lambda: self.cf_record() == SNAT_NEW, timeout=30, step=0.2)
        t_cf = time.time() - t0
        calls = self.cf_calls()[calls1:]
        log = self.agent_log("new")
        self.result["new_change"] = {"seconds_to_reported": round(t_rep, 1), "seconds_to_cf_record": round(t_cf, 1),
                                     "cf_calls": [c["method"] for c in calls], "ws_sessions": self.ws_sessions("new"),
                                     "change_log_lines": [l for l in log.splitlines() if "公网 IPv4" in l]}
        self.log(f"new agent change: {self.result['new_change']}")
        assert t_rep <= 150, t_rep
        assert self.ws_sessions("new") == 1, "the WS reconnected"
        assert [c["method"] for c in calls] == ["PUT"], calls

        # Idle: no reports, no Cloudflare calls, ~2 whoami SYNs per minute, steady agent.
        time.sleep(3)
        calls2 = len(self.cf_calls())
        reports0 = log.count("已上报面板")
        self.result["agent_new"] = self.measure(agent, a.measure)
        if a.idle > a.measure:
            time.sleep(a.idle - a.measure)
        log = self.agent_log("new")
        self.result["idle"] = {"seconds": max(a.idle, a.measure), "cf_calls": len(self.cf_calls()) - calls2,
                               "reports": log.count("已上报面板") - reports0, "ws_sessions": self.ws_sessions("new"),
                               "agent_log_lines_total": len(log.splitlines())}
        self.log(f"new agent idle: {self.result['agent_new']}; {self.result['idle']}")
        assert self.result["idle"]["cf_calls"] == 0 and self.result["idle"]["reports"] == 0
        deletes = [c for c in self.cf_calls() if c["method"] == "DELETE"]
        assert not deletes, deletes
        panel_log = (self.scratch / "panel.log").read_text(errors="replace")
        self.result["panel_ddns_log_lines"] = [l[20:] for l in panel_log.splitlines() if "[ddns]" in l]
        self.result["panel_whoami_log_lines"] = sum(1 for l in panel_log.splitlines() if "whoami" in l)
        self.result["cf_calls_total_new_agent"] = len(self.cf_calls()) - calls0
        (self.scratch / "result.json").write_text(json.dumps(self.result, indent=2, ensure_ascii=False))
        self.log("PASS")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--panel", required=True)
    ap.add_argument("--agent", required=True)
    ap.add_argument("--base-agent")
    ap.add_argument("--scratch", required=True)
    ap.add_argument("--measure", type=int, default=120)
    ap.add_argument("--idle", type=int, default=300)
    ap.add_argument("--base-wait", type=int, default=180)
    ap.add_argument("--keep", action="store_true")
    ap.add_argument("--silent", type=int, default=0, help="only the IPv4 silent-drop race, N runs per agent")
    ap.add_argument("--old182", help="fork.182 agent for the silent-drop comparison")
    a = ap.parse_args()
    pathlib.Path(a.scratch).mkdir(parents=True, exist_ok=True)
    lab = Lab(a)
    try:
        lab.run()
    except BaseException:
        import traceback
        lab.log("FAIL\n" + traceback.format_exc())
        raise
    finally:
        if not a.keep:
            lab.cleanup()


if __name__ == "__main__":
    main()
