//go:build linux

package landing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vishvananda/netns"
)

// Plan 441 lab helpers: a landing namespace with UDP echo + TCP servers and
// a client namespace (IPv4 10.77.0.0/24, IPv6 fd77::/64).
const muServerPy = `import socket, sys, threading
def udp(port):
    s = socket.socket(socket.AF_INET6, socket.SOCK_DGRAM)
    s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)
    s.bind(("::", port))
    while True:
        b, a = s.recvfrom(2048)
        s.sendto(b"pong:" + b, a)
def tcp(port):
    s = socket.socket(socket.AF_INET6, socket.SOCK_STREAM)
    s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("::", port)); s.listen(16)
    while True:
        c, _ = s.accept(); c.sendall(b"hi"); c.close()
for p in sys.argv[1:]:
    threading.Thread(target=udp, args=(int(p),), daemon=True).start()
    threading.Thread(target=tcp, args=(int(p),), daemon=True).start()
threading.Event().wait()
`

const muClientPy = `import json, socket, sys
kind, host, port = sys.argv[1], sys.argv[2], int(sys.argv[3])
fam = socket.AF_INET6 if ":" in host else socket.AF_INET
try:
    if kind == "udp":
        s = socket.socket(fam, socket.SOCK_DGRAM); s.settimeout(1.0)
        s.sendto(b"ping", (host, port))
        b, _ = s.recvfrom(2048)
        print(json.dumps({"ok": b == b"pong:ping"}))
    else:
        s = socket.create_connection((host, port), timeout=2)
        print(json.dumps({"ok": s.recv(2) == b"hi"}))
except Exception as e:
    print(json.dumps({"ok": False, "error": str(e)}))
`

type muLab struct {
	t    *testing.T
	base string
	ns   []string
}

func (l *muLab) sh(args ...string) string {
	l.t.Helper()
	out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
	if err != nil {
		l.t.Fatalf("%v: %v %s", args, err, out)
	}
	return string(out)
}

func (l *muLab) cleanup() {
	for _, ns := range l.ns {
		if out, err := exec.Command("ip", "netns", "pids", ns).Output(); err == nil {
			for _, pid := range strings.Fields(string(out)) {
				_ = exec.Command("kill", "-9", pid).Run()
			}
		}
		_ = exec.Command("ip", "netns", "del", ns).Run()
	}
}

// newMuLab: namespaces <prefix>-l (landing) and <prefix>-c (client).
func newMuLab(t *testing.T, prefix string) *muLab {
	l := &muLab{t: t, base: t.TempDir(), ns: []string{prefix + "-c", prefix + "-l"}}
	l.cleanup()
	t.Cleanup(l.cleanup)
	for _, ns := range l.ns {
		l.sh("ip", "netns", "add", ns)
		l.sh("ip", "-n", ns, "link", "set", "lo", "up")
	}
	l.sh("ip", "link", "add", prefix+"c0", "type", "veth", "peer", "name", prefix+"l0")
	l.sh("ip", "link", "set", prefix+"c0", "netns", prefix+"-c")
	l.sh("ip", "link", "set", prefix+"l0", "netns", prefix+"-l")
	l.sh("ip", "-n", prefix+"-c", "addr", "add", "10.77.0.2/24", "dev", prefix+"c0")
	l.sh("ip", "-n", prefix+"-l", "addr", "add", "10.77.0.1/24", "dev", prefix+"l0")
	l.sh("ip", "-n", prefix+"-c", "addr", "add", "fd77::2/64", "dev", prefix+"c0", "nodad")
	l.sh("ip", "-n", prefix+"-l", "addr", "add", "fd77::1/64", "dev", prefix+"l0", "nodad")
	l.sh("ip", "-n", prefix+"-c", "link", "set", prefix+"c0", "up")
	l.sh("ip", "-n", prefix+"-l", "link", "set", prefix+"l0", "up")
	for name, body := range map[string]string{"server.py": muServerPy, "client.py": muClientPy} {
		if err := os.WriteFile(filepath.Join(l.base, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func (l *muLab) start(ns string, args ...string) *exec.Cmd {
	l.t.Helper()
	cmd := exec.Command("ip", append([]string{"netns", "exec", ns}, args...)...)
	if err := cmd.Start(); err != nil {
		l.t.Fatal(err)
	}
	l.t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	return cmd
}

func (l *muLab) probe(kind, host string, port int) bool {
	out, _ := exec.Command("ip", "netns", "exec", l.ns[0], "python3", filepath.Join(l.base, "client.py"), kind, host, strconv.Itoa(port)).Output()
	var v struct {
		OK bool `json:"ok"`
	}
	_ = json.Unmarshal(out, &v)
	return v.OK
}

// table returns the ports of inet flvx_mieru_udp in the landing namespace
// (nil = no table) and the rule's dropped packet count.
func (l *muLab) table() (ports []int, dropped int64, text string) {
	out, err := exec.Command("ip", "netns", "exec", l.ns[1], "nft", "-j", "list", "table", "inet", mieruUDPTable).Output()
	if err != nil {
		return nil, 0, ""
	}
	if b, err := exec.Command("ip", "netns", "exec", l.ns[1], "nft", "list", "table", "inet", mieruUDPTable).Output(); err == nil {
		text = string(b)
	}
	var doc struct {
		Nftables []map[string]json.RawMessage `json:"nftables"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		l.t.Fatal(err)
	}
	ports = []int{}
	for _, obj := range doc.Nftables {
		if raw, ok := obj["set"]; ok {
			var s struct {
				Elem []json.RawMessage `json:"elem"`
			}
			_ = json.Unmarshal(raw, &s)
			for _, e := range s.Elem {
				var p int
				if json.Unmarshal(e, &p) == nil {
					ports = append(ports, p)
				}
			}
		}
		if raw, ok := obj["rule"]; ok {
			var r struct {
				Expr []map[string]json.RawMessage `json:"expr"`
			}
			_ = json.Unmarshal(raw, &r)
			for _, e := range r.Expr {
				if c, ok := e["counter"]; ok {
					var cv struct {
						Packets int64 `json:"packets"`
					}
					_ = json.Unmarshal(c, &cv)
					dropped = cv.Packets
				}
			}
		}
	}
	return ports, dropped, text
}

func muNsFd(t *testing.T, name string) int {
	h, err := netns.GetFromName(name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return int(h)
}

// TestMieruUDPDropNftNetns (plan 441): the real table in a lab namespace.
// Mieru port 31000 (UDP echo + TCP), a "SS2022" port 31001 (UDP echo + TCP):
// UDP to 31000 is dropped over IPv4 and IPv6, its TCP and every packet to
// 31001 still pass, another table's accept on 31000 does not reopen it, a set
// change moves the drop, an empty set removes the table, a leftover table of
// an earlier process is replaced, release removes it. Needs root, nft,
// python3 and FLVX_MIERU_UDP_NETNS=1.
func TestMieruUDPDropNftNetns(t *testing.T) {
	if os.Getenv("FLVX_MIERU_UDP_NETNS") != "1" || os.Geteuid() != 0 {
		t.Skip("set FLVX_MIERU_UDP_NETNS=1 and run as root")
	}
	l := newMuLab(t, "flvxmu")
	l.start(l.ns[1], "python3", filepath.Join(l.base, "server.py"), "31000", "31001", "31002")
	// Another program's table that accepts UDP 31000 first: must not matter,
	// and must stay untouched.
	l.sh("ip", "netns", "exec", l.ns[1], "nft", "add table inet other; add chain inet other input { type filter hook input priority -10; policy accept; }; add rule inet other input udp dport 31000 accept")
	time.Sleep(500 * time.Millisecond)
	for _, host := range []string{"10.77.0.1", "fd77::1"} {
		for _, p := range []int{31000, 31001} {
			if !l.probe("udp", host, p) || !l.probe("tcp", host, p) {
				t.Fatalf("baseline %s:%d not reachable", host, p)
			}
		}
	}
	e := &nftMieruUDP{nsFd: muNsFd(t, l.ns[1])}
	if err := e.ensure([]int{31000}); err != nil {
		t.Fatal(err)
	}
	if ports, _, _ := l.table(); !reflect.DeepEqual(ports, []int{31000}) {
		t.Fatalf("set %v", ports)
	}
	for _, host := range []string{"10.77.0.1", "fd77::1"} {
		if l.probe("udp", host, 31000) {
			t.Fatalf("UDP %s:31000 still answers", host)
		}
		if !l.probe("tcp", host, 31000) {
			t.Fatalf("TCP %s:31000 broken", host)
		}
		if !l.probe("udp", host, 31001) || !l.probe("tcp", host, 31001) {
			t.Fatalf("%s:31001 (other protocol) broken", host)
		}
	}
	_, dropped, text := l.table()
	if dropped < 2 {
		t.Fatalf("counter %d:\n%s", dropped, text)
	}
	t.Logf("table:\n%s", text)
	if out := l.sh("ip", "netns", "exec", l.ns[1], "nft", "list", "table", "inet", "other"); !strings.Contains(out, "udp dport 31000 accept") {
		t.Fatalf("other table touched:\n%s", out)
	}
	// Unchanged → no rebuild (counter kept).
	if err := e.ensure([]int{31000}); err != nil {
		t.Fatal(err)
	}
	if _, d2, _ := l.table(); d2 != dropped {
		t.Fatalf("unchanged ensure rebuilt the table (%d → %d)", dropped, d2)
	}
	// Port change: 31000 → 31002.
	if err := e.ensure([]int{31002}); err != nil {
		t.Fatal(err)
	}
	if !l.probe("udp", "10.77.0.1", 31000) || l.probe("udp", "10.77.0.1", 31002) || !l.probe("tcp", "10.77.0.1", 31002) {
		t.Fatal("port change not followed")
	}
	// Table removed behind our back (nft flush ruleset): rebuilt.
	l.sh("ip", "netns", "exec", l.ns[1], "nft", "delete", "table", "inet", mieruUDPTable)
	if err := e.ensure([]int{31002}); err != nil {
		t.Fatal(err)
	}
	if ports, _, _ := l.table(); !reflect.DeepEqual(ports, []int{31002}) {
		t.Fatalf("not healed: %v", ports)
	}
	// Empty → table gone.
	if err := e.ensure(nil); err != nil {
		t.Fatal(err)
	}
	if ports, _, _ := l.table(); ports != nil || !l.probe("udp", "10.77.0.1", 31002) {
		t.Fatalf("empty set left %v", ports)
	}
	// Leftover of an earlier process (different ports) → replaced.
	if err := e.ensure([]int{31000, 31002}); err != nil {
		t.Fatal(err)
	}
	e2 := &nftMieruUDP{nsFd: muNsFd(t, l.ns[1])}
	if err := e2.ensure([]int{31000}); err != nil {
		t.Fatal(err)
	}
	if ports, _, _ := l.table(); !reflect.DeepEqual(ports, []int{31000}) || !l.probe("udp", "10.77.0.1", 31002) {
		t.Fatalf("leftover not replaced: %v", ports)
	}
	// A fresh process with nothing to drop removes a leftover on its first call.
	e3 := &nftMieruUDP{nsFd: muNsFd(t, l.ns[1])}
	if err := e3.ensure(nil); err != nil {
		t.Fatal(err)
	}
	if ports, _, _ := l.table(); ports != nil {
		t.Fatalf("leftover kept: %v", ports)
	}
	// release.
	if err := e2.ensure([]int{31000}); err != nil {
		t.Fatal(err)
	}
	if err := e2.release(); err != nil {
		t.Fatal(err)
	}
	if ports, _, _ := l.table(); ports != nil || !l.probe("udp", "10.77.0.1", 31000) {
		t.Fatalf("release left %v", ports)
	}
	if out := l.sh("ip", "netns", "exec", l.ns[1], "nft", "list", "tables"); !strings.Contains(out, "table inet other") {
		t.Fatalf("other table gone:\n%s", out)
	}
}

// TestMieruUDPDropCoreNetnsE2E (plan 441): the pinned Core through the
// Manager in a landing namespace, the real mihomo client in a client
// namespace (targets: TCP 12.0.1.2:9100, UDP DNS 12.0.1.2/12.0.1.3:53).
//   - rev 1: SS2022 :31401 + Mieru :31407 → table = {31407}; Mieru client
//     transport TCP: TCP + UDP-in-Mieru work; transport UDP: nothing; SS2022
//     TCP + UDP (DNS) work on the same box.
//   - rev 2: Mieru removed, SS2022 #2 takes :31407 → no table, SS2022 #2 UDP
//     works (no stale drop).
//   - rev 3: Mieru back on :31407 → agent stop (ReleaseRates) removes the
//     table; a new Manager (agent restart) re-adds it on its first tick.
//
// Needs root, iproute2, nft, python3, openssl, FLVX_LANDING_TEST_BINARY,
// FLVX_MIHOMO_BIN and FLVX_MIERU_UDP_E2E=1. FLVX_MU_OUT writes the results.
func TestMieruUDPDropCoreNetnsE2E(t *testing.T) {
	if os.Getenv("FLVX_MIERU_UDP_E2E") != "1" || os.Geteuid() != 0 {
		t.Skip("set FLVX_MIERU_UDP_E2E=1 and run as root")
	}
	mihomo := os.Getenv("FLVX_MIHOMO_BIN")
	if mihomo == "" {
		t.Skip("FLVX_MIHOMO_BIN not set")
	}
	base := t.TempDir()
	dir := filepath.Join(base, "landing")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	core := realCore(t, dir)
	l := &muLab{t: t, base: base, ns: []string{"flvxmue-c", "flvxmue-l", "flvxmue-t"}}
	l.cleanup()
	t.Cleanup(l.cleanup)
	for _, ns := range l.ns {
		l.sh("ip", "netns", "add", ns)
		l.sh("ip", "-n", ns, "link", "set", "lo", "up")
	}
	link := func(a, aDev, aIP, b, bDev, bIP string) {
		l.sh("ip", "link", "add", aDev, "type", "veth", "peer", "name", bDev)
		l.sh("ip", "link", "set", aDev, "netns", a)
		l.sh("ip", "link", "set", bDev, "netns", b)
		l.sh("ip", "-n", a, "addr", "add", aIP, "dev", aDev)
		l.sh("ip", "-n", b, "addr", "add", bIP, "dev", bDev)
		l.sh("ip", "-n", a, "link", "set", aDev, "up")
		l.sh("ip", "-n", b, "link", "set", bDev, "up")
	}
	link("flvxmue-c", "flvxmuec0", "11.0.1.50/24", "flvxmue-l", "flvxmuel0", "11.0.1.1/24")
	link("flvxmue-l", "flvxmuel1", "12.0.1.1/24", "flvxmue-t", "flvxmuet0", "12.0.1.2/24")
	l.sh("ip", "-n", "flvxmue-t", "addr", "add", "12.0.1.3/24", "dev", "flvxmuet0")
	l.sh("openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes", "-days", "2",
		"-subj", "/CN=www.flvx.test", "-addext", "subjectAltName=DNS:www.flvx.test",
		"-keyout", filepath.Join(base, "dest.key"), "-out", filepath.Join(base, "dest.crt"))
	for name, body := range map[string]string{"target.py": smTargetPy, "cli.py": smClientPy} {
		if err := os.WriteFile(filepath.Join(base, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	l.start("flvxmue-t", "python3", filepath.Join(base, "target.py"), base)
	// A process in the landing namespace: its /proc/<pid>/net/udp{,6} is the
	// namespace's socket table (what the agent reads on a real node).
	anchor := l.start("flvxmue-l", "sleep", "3600")
	owners := func() (map[int]map[int]bool, error) {
		out := map[int]map[int]bool{}
		all := map[int]bool{}
		for p := 1; p < 65536; p++ {
			all[p] = true
		}
		for _, f := range []string{"udp", "udp6"} {
			b, err := os.ReadFile(fmt.Sprintf("/proc/%d/net/%s", anchor.Process.Pid, f))
			if err != nil {
				return nil, err
			}
			parseProcNetUDP(b, all, out)
		}
		return out, nil
	}
	wrapper := filepath.Join(base, "core-in-netns")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\nexec ip netns exec flvxmue-l "+core+" \"$@\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	nsFd := muNsFd(t, "flvxmue-l")
	newM := func() *Manager {
		m := NewManager(dir, true)
		m.execPath = wrapper
		m.mieruUDP.engine = &nftMieruUDP{nsFd: nsFd}
		m.mieruUDP.owners = owners
		return m
	}
	m := newM()
	t.Cleanup(func() {
		if m.proc != nil {
			_ = m.proc.Kill()
		}
	})
	ss := testNode(t, 1)
	ss.Port = 31401
	mieru := publicMieruNode(t, 7)
	mieru.Port = 31407
	mieru.Mieru.Username = "lab07user"
	ss2 := testNode(t, 8)
	ss2.Port = 31407
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	apply := func(m *Manager, rev int64, nodes ...Node) {
		t.Helper()
		st, err := m.Apply(ctx, Desired{Revision: rev, Enabled: true, CoreMemoryMB: 256, CoreCPUPercent: 400, Nodes: nodes})
		if err != nil || len(st.NodeErrors) != 0 {
			t.Fatalf("apply rev %d: %v %+v", rev, err, st.NodeErrors)
		}
	}
	apply(m, 1, ss, mieru)

	land := "11.0.1.1"
	ssProxy := func(name string, n Node) string {
		return fmt.Sprintf("  - {name: %s, type: ss, server: %s, port: %d, cipher: %s, password: \"%s:%s\", udp: true}", name, land, n.Port, SS2022Method, n.SS2022.ServerKey, n.SS2022.UserKey)
	}
	mieruProxy := func(name, transport string) string {
		return fmt.Sprintf("  - {name: %s, type: mieru, server: %s, port: 31407, transport: %s, username: %s, password: %s, multiplexing: MULTIPLEXING_LOW, udp: true}", name, land, transport, mieru.Mieru.Username, mieru.Mieru.Password)
	}
	names := []string{"ss", "mierutcp", "mieruudp", "ss2"}
	yamls := []string{ssProxy("ss", ss), mieruProxy("mierutcp", "TCP"), mieruProxy("mieruudp", "UDP"), ssProxy("ss2", ss2)}
	var b strings.Builder
	b.WriteString("mode: rule\nlog-level: warning\nipv6: false\nallow-lan: false\nprofile: {store-selected: false, store-fake-ip: false}\nproxies:\n")
	for _, y := range yamls {
		b.WriteString(y + "\n")
	}
	b.WriteString("listeners:\n")
	portOf := map[string]int{}
	for i, n := range names {
		portOf[n] = 17100 + i
		b.WriteString(fmt.Sprintf("  - {name: in-%s, type: socks, listen: 127.0.0.1, port: %d, udp: true, proxy: %s}\n", n, portOf[n], n))
	}
	b.WriteString("rules:\n  - MATCH,DIRECT\n")
	mdir := filepath.Join(base, "mihomo")
	_ = os.MkdirAll(mdir, 0700)
	if err := os.WriteFile(filepath.Join(mdir, "config.yaml"), []byte(b.String()), 0600); err != nil {
		t.Fatal(err)
	}
	mh := exec.Command("ip", "netns", "exec", "flvxmue-c", mihomo, "-d", mdir)
	mlog, _ := os.Create(filepath.Join(base, "mihomo.log"))
	mh.Stdout, mh.Stderr = mlog, mlog
	if err := mh.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mh.Process.Kill(); _, _ = mh.Process.Wait() })
	time.Sleep(3 * time.Second)
	cli := func(kind, name string) bool {
		out, _ := exec.Command("ip", "netns", "exec", "flvxmue-c", "python3", filepath.Join(base, "cli.py"), kind, strconv.Itoa(portOf[name])).Output()
		var v struct {
			OK bool `json:"ok"`
		}
		_ = json.Unmarshal(out, &v)
		return v.OK
	}
	results := map[string]any{"core": CoreVersion}
	check := func(stage string, want map[string]bool) {
		t.Helper()
		got := map[string]bool{}
		for key, exp := range want {
			parts := strings.SplitN(key, "/", 2)
			ok := cli(parts[1], parts[0])
			got[key] = ok
			if ok != exp {
				t.Errorf("%s: %s = %v, want %v", stage, key, ok, exp)
			}
		}
		ports, dropped, text := l.table()
		results[stage] = map[string]any{"probes": got, "table_ports": ports, "dropped": dropped}
		t.Logf("%s: %v table %v dropped %d\n%s", stage, got, ports, dropped, text)
	}

	// rev 1.
	if ports, _, _ := l.table(); !reflect.DeepEqual(ports, []int{31407}) {
		t.Fatalf("rev 1 table %v", ports)
	}
	check("rev1_ss_mieru", map[string]bool{
		"ss/tcp": true, "ss/dns": true,
		"mierutcp/tcp": true, "mierutcp/dns": true,
		"mieruudp/tcp": false, "mieruudp/dns": false,
	})
	udp, _ := owners()
	results["rev1_udp_owners_31401_31407"] = []any{udp[31401], udp[31407]}

	// rev 2: SS2022 #2 takes the Mieru port.
	apply(m, 2, ss, ss2)
	if ports, _, _ := l.table(); ports != nil {
		t.Fatalf("rev 2 stale table %v", ports)
	}
	check("rev2_ss2_on_old_mieru_port", map[string]bool{"ss/dns": true, "ss2/tcp": true, "ss2/dns": true})

	// rev 3: Mieru back; then agent stop + restart.
	apply(m, 3, ss, mieru)
	if ports, _, _ := l.table(); !reflect.DeepEqual(ports, []int{31407}) {
		t.Fatalf("rev 3 table %v", ports)
	}
	m.ReleaseRates(5 * time.Second)
	if ports, _, _ := l.table(); ports != nil {
		t.Fatalf("stop left table %v", ports)
	}
	_ = m.proc.Kill()
	time.Sleep(time.Second)
	m2 := newM()
	m = m2
	rctx, rcancel := context.WithCancel(ctx)
	defer rcancel()
	start := time.Now()
	go m2.Run(rctx)
	deadline := time.Now().Add(2 * time.Minute)
	for {
		if ports, _, _ := l.table(); reflect.DeepEqual(ports, []int{31407}) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("restart: table not rebuilt")
		}
		time.Sleep(100 * time.Millisecond)
	}
	results["restart_table_after_ms"] = time.Since(start).Milliseconds()
	// Wait for the restarted Core to serve.
	for i := 0; i < 60 && !cli("tcp", "mierutcp"); i++ {
		time.Sleep(time.Second)
	}
	check("rev3_after_restart", map[string]bool{"ss/dns": true, "mierutcp/tcp": true, "mierutcp/dns": true, "mieruudp/dns": false})
	rcancel()
	m2.ReleaseRates(5 * time.Second)
	if out := os.Getenv("FLVX_MU_OUT"); out != "" {
		bb, _ := json.MarshalIndent(results, "", "  ")
		_ = os.WriteFile(out, bb, 0644)
	}
}
