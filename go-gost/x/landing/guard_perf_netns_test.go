package landing

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestGuardPerfNetnsLab (plan 422) measures a shared Reality guard (one per
// dest, today) against one guard per node on the pinned Core, with the real
// Manager in three network namespaces (client Core → landing Core → target):
//   - connection setup: a new connection through a Reality node until the
//     first echo (client speaks first, like TLS/HTTP: client Reality
//     handshake + the landing's dest handshake through the guard + VLESS +
//     target dial + one round trip), sequential, p50/p95/p99;
//   - throughput: iperf3 through the node, 1 and 8 streams;
//   - landing Core CPU seconds, RSS, fds, listeners, sockets; the agent's
//     per-tick collect() time and statsquery size;
//   - switch-over shared → per node (and back) with live connections held
//     through the moving node and an unaffected node, and a prober opening a
//     new connection every 20 ms during the Apply;
//   - the moving node's own guard counters (authenticated + unauthenticated).
//
// Phases alternate shared / per-node twice so the noise is visible. Needs
// root, iproute2, python3, openssl, iperf3, FLVX_LANDING_TEST_BINARY (pinned
// Core), FLVX_LANDING_NETNS_E2E=1 and FLVX_GUARD_PERF=1; FLVX_GUARD_PERF_OUT
// writes the numbers as JSON. Sizes: FLVX_GUARD_PERF_NODES (8),
// FLVX_GUARD_PERF_CONNS (600), FLVX_GUARD_PERF_SECS (30).
func TestGuardPerfNetnsLab(t *testing.T) {
	if os.Getenv("FLVX_LANDING_NETNS_E2E") != "1" || os.Getenv("FLVX_GUARD_PERF") != "1" || os.Geteuid() != 0 {
		t.Skip("set FLVX_LANDING_NETNS_E2E=1 FLVX_GUARD_PERF=1 and run as root")
	}
	pinned := os.Getenv("FLVX_LANDING_TEST_BINARY")
	if pinned == "" {
		t.Skip("pinned Core integration binary not supplied")
	}
	if hash, err := fileHash(pinned); err != nil || hash != CoreSHA256["amd64"] {
		t.Fatal("pinned binary checksum mismatch", err)
	}
	envInt := func(name string, def int) int {
		if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
			return v
		}
		return def
	}
	nodes, conns, secs := envInt("FLVX_GUARD_PERF_NODES", 8), envInt("FLVX_GUARD_PERF_CONNS", 600), envInt("FLVX_GUARD_PERF_SECS", 30)

	base, err := os.MkdirTemp("", "gperf-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	dir := filepath.Join(base, "landing")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(pinned)
	if err != nil {
		t.Fatal(err)
	}
	core := filepath.Join(dir, "flvx-landing-core")
	if err := os.WriteFile(core, b, 0755); err != nil {
		t.Fatal(err)
	}
	sum, _ := fileHash(core)
	saved := coreExpected
	coreExpected = func() (string, bool) { return sum, true }
	t.Cleanup(func() { coreExpected = saved })
	sh := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	nss := []string{"flvxgp-c", "flvxgp-l", "flvxgp-t"}
	var procs []*exec.Cmd
	cleanup := func() {
		for _, p := range procs {
			_ = p.Process.Kill()
			_, _ = p.Process.Wait()
		}
		for _, ns := range nss {
			if out, err := exec.Command("ip", "netns", "pids", ns).Output(); err == nil {
				for _, pid := range strings.Fields(string(out)) {
					_ = exec.Command("kill", "-9", pid).Run()
				}
			}
			_ = exec.Command("ip", "netns", "del", ns).Run()
		}
	}
	cleanup()
	t.Cleanup(cleanup)
	for _, ns := range nss {
		sh("ip", "netns", "add", ns)
		sh("ip", "-n", ns, "link", "set", "lo", "up")
	}
	sh("ip", "link", "add", "flvxgp-c0", "type", "veth", "peer", "name", "flvxgp-l0")
	sh("ip", "link", "set", "flvxgp-c0", "netns", "flvxgp-c")
	sh("ip", "link", "set", "flvxgp-l0", "netns", "flvxgp-l")
	sh("ip", "link", "add", "flvxgp-l1", "type", "veth", "peer", "name", "flvxgp-t0")
	sh("ip", "link", "set", "flvxgp-l1", "netns", "flvxgp-l")
	sh("ip", "link", "set", "flvxgp-t0", "netns", "flvxgp-t")
	sh("ip", "-n", "flvxgp-c", "addr", "add", "11.0.3.70/24", "dev", "flvxgp-c0")
	sh("ip", "-n", "flvxgp-l", "addr", "add", "11.0.3.1/24", "dev", "flvxgp-l0")
	sh("ip", "-n", "flvxgp-l", "addr", "add", "12.0.3.1/24", "dev", "flvxgp-l1")
	sh("ip", "-n", "flvxgp-t", "addr", "add", "12.0.3.2/24", "dev", "flvxgp-t0")
	for _, l := range [][2]string{{"flvxgp-c", "flvxgp-c0"}, {"flvxgp-l", "flvxgp-l0"}, {"flvxgp-l", "flvxgp-l1"}, {"flvxgp-t", "flvxgp-t0"}} {
		sh("ip", "-n", l[0], "link", "set", l[1], "up")
	}
	bg := func(ns, name string, args ...string) {
		t.Helper()
		cmd := exec.Command("ip", append([]string{"netns", "exec", ns}, args...)...)
		out, _ := os.Create(filepath.Join(base, name+".log"))
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		procs = append(procs, cmd)
	}

	// Target: the Reality dest (TLS 1.3 + ALPN), an echo server that greets,
	// and iperf3.
	sh("openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes", "-days", "2",
		"-subj", "/CN=www.flvx.test", "-addext", "subjectAltName=DNS:www.flvx.test", "-keyout", filepath.Join(base, "dest.key"), "-out", filepath.Join(base, "dest.crt"))
	target := `import socket, ssl, sys, threading
base = sys.argv[1]
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); ctx.load_cert_chain(base + "/dest.crt", base + "/dest.key")
ctx.set_alpn_protocols(["h2", "http/1.1"])
def serve(port, handler):
    s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("0.0.0.0", port)); s.listen(4096)
    while True:
        c, a = s.accept()
        threading.Thread(target=handler, args=(c,), daemon=True).start()
def tls(c):
    c.settimeout(10)
    try:
        t = ctx.wrap_socket(c, server_side=True)
        t.sendall(b"HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
        t.recv(1)
        t.close()
    except Exception:
        c.close()
def echo(c):
    try:
        while True:
            d = c.recv(4096)
            if not d:
                break
            c.sendall(d)
    except Exception:
        pass
    c.close()
threading.Thread(target=serve, args=(9100, echo), daemon=True).start()
serve(8443, tls)
`
	if err := os.WriteFile(filepath.Join(base, "target.py"), []byte(target), 0644); err != nil {
		t.Fatal(err)
	}
	bg("flvxgp-t", "target", "python3", filepath.Join(base, "target.py"), base)
	bg("flvxgp-t", "iperf3", "iperf3", "-s", "-p", "5201")

	// Landing: the real Manager on the pinned Core in its namespace; every
	// Core CLI call is logged (API calls per change).
	calls := filepath.Join(base, "calls.log")
	wrapper := filepath.Join(base, "core-in-netns")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\n[ \"$1\" = api ] && echo \"$(date +%s.%N) $2\" >> "+calls+"\nexec ip netns exec flvxgp-l "+core+" \"$@\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	m := NewManager(dir, true)
	m.execPath = wrapper
	t.Cleanup(func() {
		if m.proc != nil {
			_ = m.proc.Kill()
		}
	})
	const uuid = "8a8e3c4d-1f2b-4c3d-9e8f-0a1b2c3d4e5f"
	revision := int64(0)
	desired := func(perNode bool, count int) Desired {
		var list []Node
		var tags []string
		for i := 1; i <= count; i++ {
			guard := 39998
			if perNode {
				guard = 39999 - i
			}
			tag := fmt.Sprintf("flvxl-%d", i)
			tags = append(tags, tag)
			list = append(list, Node{ID: int64(i), InboundTag: tag, Protocol: "vless_reality_vision", Port: 31000 + i, Enabled: true, GuardPort: guard,
				VLESS: &VLESS{UUID: uuid, Flow: "xtls-rprx-vision", Reality: Reality{Dest: "12.0.3.2:8443", ServerNames: []string{"www.flvx.test"}, PrivateKey: goldenChainPrivate, ShortIDs: []string{"a1b2c3d4"}}}})
		}
		revision++
		// The production defaults: BT blocked on every node.
		plan := &Egress{Version: 1, Rules: []EgressRule{{Name: "默认：屏蔽 BT", InboundTags: tags, Protocol: []string{"bittorrent"}, Outbound: "block", Builtin: builtinAbuse}}}
		return Desired{Revision: revision, Enabled: true, CoreMemoryMB: 512, CoreCPUPercent: 100, Nodes: list, Egress: plan}
	}
	apply := func(d Desired) (time.Duration, []string) {
		t.Helper()
		_ = os.Remove(calls)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		start := time.Now()
		status, err := m.Apply(ctx, d)
		took := time.Since(start)
		if err != nil || status.Egress.State != "applied" || status.Egress.Guard != "on" || status.Egress.GuardNodes != len(d.Nodes) {
			t.Fatalf("apply: %v %+v", err, status.Egress)
		}
		raw, _ := os.ReadFile(calls)
		var list []string
		for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if f := strings.Fields(l); len(f) == 2 {
				list = append(list, f[1])
			}
		}
		return took, list
	}
	apply(desired(false, nodes))

	// Client: the same Core as Reality client; in1/in2 → node 2 (moves to
	// its own guard), in3 → node 1 (keeps the shared port).
	pub := ""
	for _, line := range strings.Split(sh(core, "x25519", "-i", goldenChainPrivate), "\n") {
		if strings.HasPrefix(line, "Password (PublicKey): ") || strings.HasPrefix(line, "Public key: ") {
			pub = strings.TrimSpace(line[strings.Index(line, ":")+1:])
		}
	}
	outbound := func(tag string, port int) map[string]any {
		return map[string]any{"tag": tag, "protocol": "vless", "settings": map[string]any{"vnext": []any{map[string]any{"address": "11.0.3.1", "port": port, "users": []any{map[string]any{"id": uuid, "flow": "xtls-rprx-vision", "encryption": "none"}}}}},
			"streamSettings": map[string]any{"network": "tcp", "security": "reality", "realitySettings": map[string]any{"serverName": "www.flvx.test", "publicKey": pub, "shortId": "a1b2c3d4", "fingerprint": "chrome"}}}
	}
	inbound := func(tag string, port, target int) map[string]any {
		return map[string]any{"tag": tag, "listen": "127.0.0.1", "port": port, "protocol": "dokodemo-door", "settings": map[string]any{"address": "12.0.3.2", "port": target, "network": "tcp"}}
	}
	clientCfg, _ := json.Marshal(map[string]any{"log": map[string]any{"loglevel": "warning"},
		"inbounds":  []any{inbound("in1", 21001, 9100), inbound("in2", 21002, 5201), inbound("in3", 21003, 9100)},
		"outbounds": []any{outbound("n2", 31002), outbound("n1", 31001)},
		"routing": map[string]any{"rules": []any{
			map[string]any{"type": "field", "inboundTag": []string{"in1", "in2"}, "outboundTag": "n2"},
			map[string]any{"type": "field", "inboundTag": []string{"in3"}, "outboundTag": "n1"}}}})
	if err := os.WriteFile(filepath.Join(base, "client.json"), clientCfg, 0600); err != nil {
		t.Fatal(err)
	}
	bg("flvxgp-c", "client", core, "run", "-config", filepath.Join(base, "client.json"))
	time.Sleep(1500 * time.Millisecond)

	lab := `import json, socket, ssl, sys, time
cmd = sys.argv[1]
# An HTTP request: the landing's sniffing (BT block / vendor rules) names it
# at once, like a real client's TLS or HTTP; an unknown payload would wait
# for the Core's 200 ms sniffing window instead.
REQ = b"GET / HTTP/1.1\r\nHost: t\r\n\r\n"
def greet(port, timeout=5):
    # Client speaks first (like TLS / HTTP clients): the time to the echo is
    # the whole connection setup through the Reality node.
    t0 = time.perf_counter()
    s = socket.create_connection(("127.0.0.1", port), timeout=timeout); s.settimeout(timeout)
    s.sendall(REQ); buf = b""
    while len(buf) < len(REQ):
        d = s.recv(len(REQ) - len(buf))
        if not d: break
        buf += d
    if buf != REQ:
        s.close(); raise Exception("no echo")
    return s, (time.perf_counter() - t0) * 1000
def pct(v, p):
    v = sorted(v); return v[min(len(v) - 1, int(round(p / 100.0 * (len(v) - 1))))] if v else None
if cmd == "lat":
    port, n = int(sys.argv[2]), int(sys.argv[3]); ms, fail = [], 0
    for i in range(n):
        try:
            s, d = greet(port); s.close(); ms.append(d)
        except Exception:
            fail += 1
    print(json.dumps({"n": n, "fail": fail, "p50": pct(ms, 50), "p95": pct(ms, 95), "p99": pct(ms, 99), "mean": sum(ms) / len(ms) if ms else None, "max": max(ms) if ms else None}), flush=True)
elif cmd == "unauth":
    ok = 0
    for i in range(int(sys.argv[3])):
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT); ctx.check_hostname = False; ctx.verify_mode = ssl.CERT_NONE
        try:
            c = socket.create_connection(("11.0.3.1", int(sys.argv[2])), timeout=5); c.settimeout(5)
            t = ctx.wrap_socket(c, server_hostname="www.flvx.test"); t.close(); ok += 1
        except Exception:
            pass
    print(json.dumps({"ok": ok}), flush=True)
elif cmd == "hold":
    held = []
    for spec in sys.argv[2:]:
        port, k = spec.split(":")
        for i in range(int(k)):
            s, _ = greet(int(port)); held.append((port, s))
    print(json.dumps({"held": len(held)}), flush=True)
    sys.stdin.readline()
    res = {}
    for port, s in held:
        ok = False
        try:
            s.sendall(b"ping"); buf = b""
            while len(buf) < 4:
                d = s.recv(4 - len(buf))
                if not d: break
                buf += d
            ok = buf == b"ping"
        except Exception:
            pass
        r = res.setdefault(port, [0, 0]); r[0 if ok else 1] += 1
        s.close()
    print(json.dumps({"alive_dead_by_port": res}), flush=True)
elif cmd == "probe":
    port, dur, every = int(sys.argv[2]), float(sys.argv[3]), float(sys.argv[4]) / 1000
    start = time.time(); out = []
    while time.time() - start < dur:
        t = time.time()
        try:
            s, d = greet(port, 3); s.close(); out.append([round(t - start, 3), True, round(d, 2)])
        except Exception:
            out.append([round(t - start, 3), False, None])
        time.sleep(max(0, every - (time.time() - t)))
    print(json.dumps({"start": start, "samples": out}), flush=True)
`
	if err := os.WriteFile(filepath.Join(base, "lab.py"), []byte(lab), 0644); err != nil {
		t.Fatal(err)
	}
	inClient := func(args ...string) string {
		return lastLine(sh(append([]string{"ip", "netns", "exec", "flvxgp-c"}, args...)...))
	}
	count := func(ns string, args ...string) int {
		out := sh(append([]string{"ip", "netns", "exec", ns}, args...)...)
		if out == "" {
			return 0
		}
		return len(strings.Split(out, "\n"))
	}
	resources := func() map[string]any {
		st := procStats(m)
		return map[string]any{"core_rss_mib": st["rss_mib"], "core_threads": st["threads"], "core_fds": st["fds"], "core_cpu_s": st["cpu_s"],
			"listeners": count("flvxgp-l", "ss", "-Hltn"), "loopback_guard_listeners": count("flvxgp-l", "sh", "-c", "ss -Hltn | grep '127.0.0.1:399' || true"),
			"tcp_sockets": count("flvxgp-l", "ss", "-Htan")}
	}
	agentCost := func() map[string]any {
		ctx := context.Background()
		const runs = 20
		var total time.Duration
		for i := 0; i < runs; i++ {
			start := time.Now()
			if err := m.collect(ctx); err != nil {
				t.Fatal(err)
			}
			total += time.Since(start)
		}
		raw, err := m.api(ctx, "statsquery", "-pattern", "inbound>>>")
		if err != nil {
			t.Fatal(err)
		}
		upload, _ := json.Marshal(m.counters)
		return map[string]any{"collect_ms_avg": float64(total.Microseconds()) / runs / 1000, "statsquery_bytes": len(raw), "upload_counters_json_bytes": len(upload)}
	}
	iperf := func(streams int) float64 {
		raw := sh("ip", "netns", "exec", "flvxgp-c", "iperf3", "-c", "127.0.0.1", "-p", "21002", "-t", strconv.Itoa(secs), "-P", strconv.Itoa(streams), "-J")
		var r struct {
			End struct {
				SumReceived struct {
					Bps float64 `json:"bits_per_second"`
				} `json:"sum_received"`
			} `json:"end"`
		}
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			t.Fatalf("iperf3: %v %s", err, raw)
		}
		return r.End.SumReceived.Bps / 1e6
	}
	guardOf := func(id int64) map[string]any {
		for _, c := range m.counters {
			if c.ID == id {
				return map[string]any{"guard_tag": c.GuardTag, "guard_up": c.GuardUpBytes, "guard_down": c.GuardDownBytes, "node_up": c.UpBytes, "node_down": c.DownBytes}
			}
		}
		return nil
	}
	phase := func(name string) map[string]any {
		time.Sleep(2 * time.Second)
		out := map[string]any{"idle": resources()}
		_ = m.collect(context.Background())
		before := guardOf(2)
		var lat map[string]any
		_ = json.Unmarshal([]byte(inClient("python3", filepath.Join(base, "lab.py"), "lat", "21001", strconv.Itoa(conns))), &lat)
		out["setup_ms"] = lat
		_ = m.collect(context.Background())
		out["node2_guard_before_after_setup"] = []any{before, guardOf(2)}
		afterLat := resources()
		cpu0 := procStats(m)["cpu_s"]
		out["iperf_1_mbps"] = iperf(1)
		cpu1 := procStats(m)["cpu_s"]
		out["iperf_8_mbps"] = iperf(8)
		cpu2 := procStats(m)["cpu_s"]
		out["core_cpu_s"] = map[string]any{"setup": afterLat["core_cpu_s"].(float64) - out["idle"].(map[string]any)["core_cpu_s"].(float64), "iperf_1": cpu1 - cpu0, "iperf_8": cpu2 - cpu1}
		out["after_load"] = resources()
		out["agent"] = agentCost()
		t.Logf("%s: setup %v iperf1 %.0f iperf8 %.0f Mbit/s", name, lat, out["iperf_1_mbps"], out["iperf_8_mbps"])
		return out
	}
	switchOver := func(name string, d Desired) map[string]any {
		hold := exec.Command("ip", "netns", "exec", "flvxgp-c", "python3", filepath.Join(base, "lab.py"), "hold", "21001:20", "21003:10")
		stdin, _ := hold.StdinPipe()
		stdout, _ := hold.StdoutPipe()
		if err := hold.Start(); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(stdout)
		if line, err := reader.ReadString('\n'); err != nil || !strings.Contains(line, `"held": 30`) {
			t.Fatalf("hold: %v %s", err, line)
		}
		probe := exec.Command("ip", "netns", "exec", "flvxgp-c", "python3", filepath.Join(base, "lab.py"), "probe", "21001", "6", "20")
		probeOut, _ := probe.StdoutPipe()
		if err := probe.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		applyAt := time.Now()
		took, apiCalls := apply(d)
		probeRaw, _ := io.ReadAll(probeOut)
		_ = probe.Wait()
		_, _ = io.WriteString(stdin, "check\n")
		line, _ := reader.ReadString('\n')
		_ = stdin.Close()
		_ = hold.Wait()
		var held map[string]any
		_ = json.Unmarshal([]byte(line), &held)
		var pr struct {
			Start   float64 `json:"start"`
			Samples [][]any `json:"samples"`
		}
		_ = json.Unmarshal([]byte(lastLine(string(probeRaw))), &pr)
		applyRel := float64(applyAt.UnixNano())/1e9 - pr.Start
		var failed []float64
		maxMs, okCount := 0.0, 0
		for _, s := range pr.Samples {
			if ok, _ := s[1].(bool); ok {
				okCount++
				if v, _ := s[2].(float64); v > maxMs {
					maxMs = v
				}
			} else if v, ok := s[0].(float64); ok {
				failed = append(failed, v-applyRel)
			}
		}
		calls := map[string]int{}
		for _, c := range apiCalls {
			calls[c]++
		}
		out := map[string]any{"apply_ms": took.Milliseconds(), "core_api_calls": calls, "held_after_switch": held,
			"probe": map[string]any{"samples": len(pr.Samples), "ok": okCount, "failed_at_s_after_apply_start": failed, "max_ok_ms": maxMs}}
		t.Logf("switch %s: %v", name, out)
		return out
	}

	results := map[string]any{"core": strings.SplitN(sh(core, "version"), "\n", 2)[0], "nodes": nodes, "conns": conns, "iperf_secs": secs}
	fdTypes := func() map[string]int {
		out := map[string]int{}
		pid := m.proc.Pid
		ents, _ := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
		for _, e := range ents {
			l, _ := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", pid, e.Name()))
			if i := strings.IndexAny(l, ":["); i > 0 {
				l = l[:i]
			}
			out[l]++
		}
		for _, st := range []string{"listening", "established", "time-wait", "close-wait", "fin-wait-2", "syn-recv"} {
			out["tcp_"+st] = count("flvxgp-l", "ss", "-Htan", "state", st)
		}
		return out
	}
	// FLVX_GUARD_PERF_SCALE_ONLY=1: only the 32-node idle cost, sampled over
	// a minute after each switch (fd types, socket states).
	if os.Getenv("FLVX_GUARD_PERF_SCALE_ONLY") == "1" {
		scale := []any{}
		for i, perNode := range []bool{false, true, false, true} {
			took, apiCalls := apply(desired(perNode, 32))
			entry := map[string]any{"step": i, "per_node": perNode, "apply_ms": took.Milliseconds(), "api_calls": len(apiCalls)}
			for _, wait := range []int{2, 15, 60} {
				time.Sleep(time.Duration(wait-map[int]int{2: 0, 15: 2, 60: 15}[wait]) * time.Second)
				st := procStats(m)
				entry[fmt.Sprintf("at_%ds", wait)] = map[string]any{"fds": st["fds"], "rss_mib": st["rss_mib"], "types": fdTypes()}
			}
			scale = append(scale, entry)
			t.Logf("scale step %d: %v", i, entry)
		}
		results["scale_only"] = scale
		raw, _ := json.MarshalIndent(results, "", "  ")
		if out := os.Getenv("FLVX_GUARD_PERF_OUT"); out != "" {
			_ = os.WriteFile(out, raw, 0644)
		}
		return
	}
	results["shared_1"] = phase("shared_1")
	results["switch_shared_to_pernode"] = switchOver("shared→pernode", desired(true, nodes))
	results["pernode_1"] = phase("pernode_1")
	// Unauthenticated (fallback) handshakes through node 2's own guard.
	_ = m.collect(context.Background())
	before := guardOf(2)
	var unauth map[string]any
	_ = json.Unmarshal([]byte(inClient("python3", filepath.Join(base, "lab.py"), "unauth", "31002", "50")), &unauth)
	time.Sleep(time.Second)
	_ = m.collect(context.Background())
	results["unauth_50_node2_guard"] = map[string]any{"probes": unauth, "before": before, "after": guardOf(2), "node3_guard": guardOf(3)}
	results["switch_pernode_to_shared"] = switchOver("pernode→shared", desired(false, nodes))
	results["shared_2"] = phase("shared_2")
	_, _ = apply(desired(true, nodes))
	results["pernode_2"] = phase("pernode_2")
	// Scale: 32 nodes, idle cost of 1 vs 32 guards, Apply cost.
	scale := map[string]any{}
	for _, perNode := range []bool{false, true} {
		took, apiCalls := apply(desired(perNode, 32))
		time.Sleep(2 * time.Second)
		start := time.Now()
		_, steadyCalls := apply(desired(perNode, 32))
		steady := time.Since(start)
		key := map[bool]string{false: "shared_32", true: "pernode_32"}[perNode]
		scale[key] = map[string]any{"apply_ms": took.Milliseconds(), "api_calls": len(apiCalls), "steady_apply_ms": steady.Milliseconds(), "steady_api_calls": steadyCalls, "idle": resources(), "agent": agentCost()}
	}
	results["scale"] = scale
	raw, _ := json.MarshalIndent(results, "", "  ")
	if out := os.Getenv("FLVX_GUARD_PERF_OUT"); out != "" {
		_ = os.WriteFile(out, raw, 0644)
	}
	// Sanity checks (numbers are judged in the plan doc).
	p1 := results["pernode_1"].(map[string]any)["node2_guard_before_after_setup"].([]any)
	if a, ok := p1[1].(map[string]any); !ok || a["guard_tag"] != "flvxg-39997" || a["guard_down"].(int64) <= 0 {
		t.Errorf("per-node guard counters missing: %v", p1)
	}
	s1 := results["shared_1"].(map[string]any)["node2_guard_before_after_setup"].([]any)
	if a, ok := s1[1].(map[string]any); !ok || a["guard_tag"] != "" {
		t.Errorf("shared guard attributed to a node: %v", s1)
	}
}
