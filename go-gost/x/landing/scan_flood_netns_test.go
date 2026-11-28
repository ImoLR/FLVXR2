package landing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestScanFloodNetnsE2E proves plan 330 (「单目标洪水」, contract §10) with
// real traffic through the pinned Core (v1.4.96, scan_guard.flood.v1) in
// three network namespaces of its own (flvxsf-*, so it never collides with
// the plan-202 lab): client (SOCKS → SS2022) → landing (Core + this agent
// code) → target (13.0.0.0/8 local there, plus a SOCKS upstream on
// 12.0.3.2:1080 standing in for a chain-proxy exit).
//
//   - observe: 300 connections to one IP:port within a few seconds through
//     node 1 → all 300 served, one notice (never a hit, never a block), the
//     node keeps working, the peak is reported per day; the same flood again
//     after the panel recorded it → no second notice (Core: 10 min per target).
//   - block: the same flood through node 2 → hit at the 200th dial, node 2
//     blocked by the Core and held by the agent, node 1 keeps working; the
//     panel records it, then 解除禁用 lifts it with the seq.
//   - chain egress: node 3 leaves through the SOCKS upstream (plan 177
//     「链式代理」), block mode, 400 connections to one target → no count,
//     no hit, no block, no peak.
//   - old Core (FLVX_LANDING_OLD_CORE = v1.4.83): the same desired with flood
//     set is accepted (the agent sends no flood keys), status flood =
//     core_update, the flood goes through untouched, the v1 guard still works.
//   - FLVX_SCAN_E2E_LOAD=1: agent / Core CPU + RSS at 200 and 2000 new
//     connections per second over 250 targets, guard v1 vs v1 + flood observe,
//     and 2000/s at one target (observe).
//
// Needs root, iproute2, FLVX_LANDING_TEST_BINARY (the pinned v1.4.96 asset)
// and FLVX_LANDING_NETNS_E2E=1. FLVX_SCAN_E2E_OUT writes the results as JSON.
func TestScanFloodNetnsE2E(t *testing.T) {
	if os.Getenv("FLVX_LANDING_NETNS_E2E") != "1" || os.Geteuid() != 0 {
		t.Skip("set FLVX_LANDING_NETNS_E2E=1 and run as root")
	}
	base := t.TempDir()
	dir := filepath.Join(base, "landing")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	core := realCore(t, dir)
	sh := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	nss := []string{"flvxsf-c", "flvxsf-l", "flvxsf-t"}
	cleanup := func() {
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
	sh("ip", "link", "add", "flvxsf-c0", "type", "veth", "peer", "name", "flvxsf-l0")
	sh("ip", "link", "set", "flvxsf-c0", "netns", "flvxsf-c")
	sh("ip", "link", "set", "flvxsf-l0", "netns", "flvxsf-l")
	sh("ip", "link", "add", "flvxsf-l1", "type", "veth", "peer", "name", "flvxsf-t0")
	sh("ip", "link", "set", "flvxsf-l1", "netns", "flvxsf-l")
	sh("ip", "link", "set", "flvxsf-t0", "netns", "flvxsf-t")
	sh("ip", "-n", "flvxsf-c", "addr", "add", "11.0.3.50/24", "dev", "flvxsf-c0")
	sh("ip", "-n", "flvxsf-l", "addr", "add", "11.0.3.1/24", "dev", "flvxsf-l0")
	sh("ip", "-n", "flvxsf-l", "addr", "add", "12.0.3.1/24", "dev", "flvxsf-l1")
	sh("ip", "-n", "flvxsf-t", "addr", "add", "12.0.3.2/24", "dev", "flvxsf-t0")
	for _, l := range [][2]string{{"flvxsf-c", "flvxsf-c0"}, {"flvxsf-l", "flvxsf-l0"}, {"flvxsf-l", "flvxsf-l1"}, {"flvxsf-t", "flvxsf-t0"}} {
		sh("ip", "-n", l[0], "link", "set", l[1], "up")
	}
	sh("ip", "-n", "flvxsf-l", "route", "add", "13.0.0.0/8", "via", "12.0.3.2")
	sh("ip", "-n", "flvxsf-t", "route", "add", "local", "13.0.0.0/8", "dev", "lo")
	for _, ns := range nss {
		_ = exec.Command("ip", "netns", "exec", ns, "sysctl", "-qw", "net.ipv4.ip_local_port_range=10000 65000", "net.ipv4.tcp_tw_reuse=1").Run()
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	helper := func(ns string, env ...string) *exec.Cmd {
		cmd := exec.Command("ip", "netns", "exec", ns, self, "-test.run=^TestScanLabHelper$", "-test.count=1")
		cmd.Env = append(os.Environ(), env...)
		return cmd
	}
	start := func(cmd *exec.Cmd, log string) {
		t.Helper()
		f, _ := os.Create(filepath.Join(base, log))
		cmd.Stdout, cmd.Stderr = f, f
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	}
	start(helper("flvxsf-t", "FLVX_SCAN_LAB_ROLE=server"), "server.log")
	// The chain-proxy exit: a plain SOCKS upstream (separate Core process).
	upCfg, _ := json.Marshal(map[string]any{"log": map[string]any{"loglevel": "error"},
		"inbounds":  []any{map[string]any{"tag": "up", "listen": "12.0.3.2", "port": 1080, "protocol": "socks", "settings": map[string]any{"auth": "noauth", "udp": false}}},
		"outbounds": []any{map[string]any{"tag": "direct", "protocol": "freedom"}}})
	_ = os.WriteFile(filepath.Join(base, "upstream.json"), upCfg, 0600)
	start(exec.Command("ip", "netns", "exec", "flvxsf-t", core, "run", "-config", filepath.Join(base, "upstream.json")), "upstream.log")

	wrapper := filepath.Join(base, "core-in-netns")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\nexec ip netns exec flvxsf-l "+core+" \"$@\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	m := NewManager(dir, true)
	m.execPath = wrapper
	m.detectLocal = func() localAddrs { return localAddrs{v4: netip.MustParseAddr("11.0.3.1")} }
	t.Cleanup(func() {
		if m.proc != nil {
			_ = m.proc.Kill()
		}
	})
	nodes := []Node{}
	tags := []string{}
	for i := int64(1); i <= 4; i++ {
		n := testNode(t, i)
		n.Port = 32000 + int(i)
		nodes = append(nodes, n)
		tags = append(tags, n.InboundTag)
	}
	// Node 3 leaves through the upstream (「链式代理」), the others direct.
	chain := &Egress{Version: 1, Outbounds: []EgressOutbound{{Tag: "flvxo-up", Type: "socks", IPVersion: "system", Server: "12.0.3.2", Port: 1080}},
		Rules: []EgressRule{{InboundTags: []string{nodes[2].InboundTag}, Outbound: "flvxo-up"}}}
	rev := int64(0)
	var seen int64
	flood, action := 200, "observe"
	desired := func() Desired {
		rev++
		ns := append([]Node(nil), nodes...)
		return Desired{Revision: rev, Enabled: true, CoreMemoryMB: 512, CoreCPUPercent: 200, Nodes: ns, Egress: chain,
			ScanGuard: &ScanGuard{Enabled: true, Identities: tags, Horizontal: 100, HorizontalWeb: 500, WebPorts: []int{80, 443}, WindowS: 60, Vertical: 30, Total: 1000, TotalWindowS: 300,
				Flood: flood, FloodWindowS: 10, FloodAction: action, Seen: seen}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	var mu sync.Mutex
	cur := desired()
	apply := func(d Desired) Status {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		cur = d
		st, err := m.Apply(ctx, d)
		if err != nil {
			t.Fatalf("apply rev %d: %v", d.Revision, err)
		}
		return st
	}
	tick := func() Status {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		st, err := m.Apply(ctx, cur)
		if err != nil {
			t.Fatalf("tick: %v", err)
		}
		return st
	}
	st := apply(cur)
	if st.ScanGuard == nil || st.ScanGuard.State != "on" || st.ScanGuard.Flood != "on" {
		t.Fatalf("guard / flood not on: %+v", st.ScanGuard)
	}
	if st.Egress == nil || st.Egress.State != "applied" {
		t.Fatalf("chain egress not applied: %+v", st.Egress)
	}

	var inbounds, outbounds, rules []any
	for i, n := range nodes {
		tag := strconv.Itoa(i + 1)
		inbounds = append(inbounds, map[string]any{"tag": "in-" + tag, "listen": "127.0.0.1", "port": 22001 + i, "protocol": "socks", "settings": map[string]any{"auth": "noauth", "udp": false}})
		outbounds = append(outbounds, map[string]any{"tag": "out-" + tag, "protocol": "shadowsocks", "settings": map[string]any{"servers": []any{map[string]any{"address": "11.0.3.1", "port": n.Port, "method": SS2022Method, "password": n.SS2022.ServerKey + ":" + n.SS2022.UserKey}}}})
		rules = append(rules, map[string]any{"type": "field", "inboundTag": []string{"in-" + tag}, "outboundTag": "out-" + tag})
	}
	clientCfg, _ := json.Marshal(map[string]any{"log": map[string]any{"loglevel": "error"}, "inbounds": inbounds, "outbounds": outbounds, "routing": map[string]any{"rules": rules}})
	_ = os.WriteFile(filepath.Join(base, "client.json"), clientCfg, 0600)
	start(exec.Command("ip", "netns", "exec", "flvxsf-c", core, "run", "-config", filepath.Join(base, "client.json")), "client.log")

	socks := func(node int) string { return "127.0.0.1:" + strconv.Itoa(22000+node) }
	run := func(job labJob) labResult {
		t.Helper()
		raw, _ := json.Marshal(job)
		out, err := helper("flvxsf-c", "FLVX_SCAN_LAB_ROLE=client", "FLVX_SCAN_LAB_JOB="+string(raw)).Output()
		if err != nil {
			t.Fatalf("client job: %v", err)
		}
		var res labResult
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(line, "RESULT ") {
				_ = json.Unmarshal([]byte(line[7:]), &res)
			}
		}
		return res
	}
	fetch := func(node int, target string) bool {
		t.Helper()
		for attempt := 0; attempt < 20; attempt++ {
			if run(labJob{Socks: socks(node), Rounds: []labRound{{Targets: []string{target}}}, Parallel: 1}).Reached == 1 {
				return true
			}
			time.Sleep(100 * time.Millisecond)
		}
		return false
	}
	repeat := func(target string, n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = target
		}
		return out
	}
	for i := range nodes {
		if !fetch(i+1, fmt.Sprintf("13.9.0.%d:443", i+1)) {
			t.Fatalf("node %d cannot reach the target before any flood", i+1)
		}
	}
	find := func(list []ScanHit, tag string) *ScanHit {
		for i := range list {
			if list[i].InboundTag == tag {
				return &list[i]
			}
		}
		return nil
	}
	peakOf := func(st Status, tag string) *FloodPeak {
		for i := range st.ScanGuard.FloodPeaks {
			if st.ScanGuard.FloodPeaks[i].InboundTag == tag {
				return &st.ScanGuard.FloodPeaks[i]
			}
		}
		return nil
	}
	results := map[string]any{}

	// 1. Observe: 300 to one target through node 1 → all served, one notice.
	o := run(labJob{Socks: socks(1), Rounds: []labRound{{Targets: repeat("13.20.0.1:443", 300)}}, Parallel: 32})
	st = tick()
	notice := find(st.ScanGuard.Notices, "flvxl-1")
	if o.Reached != 300 || notice == nil || notice.Type != "flood" || notice.Count != 200 || notice.Host != "13.20.0.1" || notice.Port != 443 || notice.ID != 1 || notice.WindowS != 10 {
		t.Fatalf("observe: run %+v notice %+v (status %+v)", o, notice, st.ScanGuard)
	}
	if len(st.ScanGuard.Hits) != 0 || len(st.ScanGuard.Blocked) != 0 || m.ScanSeq() != notice.Seq {
		t.Fatalf("observe notice became a hit / block: %+v", st.ScanGuard)
	}
	pk := peakOf(st, "flvxl-1")
	if pk == nil || pk.Count < 200 || pk.Host != "13.20.0.1" || pk.Port != 443 || pk.Day != time.Now().In(scanDayZone).Format("2006-01-02") {
		t.Fatalf("observe peak %+v", pk)
	}
	if !fetch(1, "13.9.0.11:443") {
		t.Fatal("node 1 stopped working after an observe notice")
	}
	results["observe"] = map[string]any{"run": o, "notice": notice, "peak": pk}
	// The panel records it; the same flood again → no second notice.
	seen = notice.Seq
	st = apply(desired())
	if len(st.ScanGuard.Notices) != 0 || m.ScanSeq() != 0 {
		t.Fatalf("recorded notice kept: %+v", st.ScanGuard.Notices)
	}
	o2 := run(labJob{Socks: socks(1), Rounds: []labRound{{Targets: repeat("13.20.0.1:443", 300)}}, Parallel: 32})
	if st = tick(); o2.Reached != 300 || len(st.ScanGuard.Notices) != 0 || len(st.ScanGuard.Hits) != 0 {
		t.Fatalf("second observe flood: run %+v status %+v", o2, st.ScanGuard)
	}
	results["observe_again_no_notice"] = o2

	// 2. Block mode: the same flood through node 2 → hit at the 200th dial.
	action = "block"
	apply(desired())
	b := run(labJob{Socks: socks(2), Rounds: []labRound{{Targets: repeat("13.21.0.1:443", 300)}}, Parallel: 32})
	st = tick()
	hit := find(st.ScanGuard.Hits, "flvxl-2")
	if hit == nil || hit.Type != "flood" || hit.Count != 200 || hit.Host != "13.21.0.1" || hit.Port != 443 || hit.ID != 2 || b.Reached > 199 {
		t.Fatalf("block: run %+v hit %+v (status %+v)", b, hit, st.ScanGuard)
	}
	if len(st.ScanGuard.Blocked) != 1 || st.ScanGuard.Blocked[0] != "flvxl-2" || len(st.ScanGuard.Notices) != 0 {
		t.Fatalf("block state %+v", st.ScanGuard)
	}
	if fetch(2, "13.9.0.12:443") {
		t.Fatal("blocked node 2 still reaches targets")
	}
	if !fetch(1, "13.9.0.13:443") {
		t.Fatal("node 1 broken by node 2's block")
	}
	results["block"] = map[string]any{"run": b, "hit": hit}
	// Recorded (node disabled), then 解除禁用.
	seen = hit.Seq
	nodes[1].Enabled = false
	apply(desired())
	nodes[1].Enabled = true
	unblockStart := time.Now()
	apply(desired())
	if !fetch(2, "13.9.0.14:443") {
		t.Fatal("node 2 not back after 解除禁用")
	}
	results["unblock_ms"] = time.Since(unblockStart).Milliseconds()
	if st = tick(); len(st.ScanGuard.Blocked) != 0 || len(st.ScanGuard.Hits) != 0 {
		t.Fatalf("still blocked after 解除禁用: %+v", st.ScanGuard)
	}

	// 3. Chain egress (block mode): node 3's dials go to the upstream → never
	//    counted.
	c := run(labJob{Socks: socks(3), Rounds: []labRound{{Targets: repeat("13.22.0.1:443", 400)}}, Parallel: 32})
	st = tick()
	if find(st.ScanGuard.Hits, "flvxl-3") != nil || find(st.ScanGuard.Notices, "flvxl-3") != nil || len(st.ScanGuard.Blocked) != 0 || peakOf(st, "flvxl-3") != nil {
		t.Fatalf("chain egress counted: run %+v status %+v", c, st.ScanGuard)
	}
	if c.Reached < 300 || !fetch(3, "13.9.0.15:443") {
		t.Fatalf("chain egress node not working: %+v", c)
	}
	results["chain_egress_block_mode"] = map[string]any{"run": c, "hit": nil}

	if os.Getenv("FLVX_SCAN_E2E_LOAD") == "1" {
		results["load"] = floodLoad(t, m, &mu, &cur, ctx, socks, func(f int, a string) Desired { flood, action = f, a; return desired() })
	}

	// 4. Old Core (v1.4.83): flood set on the panel side, nothing sent.
	if old := os.Getenv("FLVX_LANDING_OLD_CORE"); old != "" {
		raw, err := os.ReadFile(old)
		if err != nil {
			t.Fatal(err)
		}
		oldSum, _ := fileHash(old)
		saved := coreExpected
		defer func() { coreExpected = saved }()
		coreExpected = func() (string, bool) { return oldSum, true }
		mu.Lock()
		if m.proc != nil {
			_ = m.proc.Kill()
			m.proc = nil
		}
		_ = os.Remove(core)
		werr := os.WriteFile(core, raw, 0755)
		mu.Unlock()
		if werr != nil {
			t.Fatal(werr)
		}
		time.Sleep(300 * time.Millisecond)
		flood, action = 200, "observe"
		st = apply(desired())
		if st.ScanGuard == nil || st.ScanGuard.State != "on" || st.ScanGuard.Flood != "core_update" {
			t.Fatalf("old Core status %+v", st.ScanGuard)
		}
		of := run(labJob{Socks: socks(4), Rounds: []labRound{{Targets: repeat("13.23.0.1:443", 300)}}, Parallel: 32})
		st = tick()
		// Peaks of today read from the new Core stay (the panel keeps the
		// max); the old Core adds none.
		oldPeak := false
		for _, p := range st.ScanGuard.FloodPeaks {
			oldPeak = oldPeak || p.Host == "13.23.0.1"
		}
		oldNotice := false
		for _, n := range st.ScanGuard.Notices {
			oldNotice = oldNotice || n.Host == "13.23.0.1"
		}
		if of.Reached != 300 || oldNotice || len(st.ScanGuard.Hits) != 0 || oldPeak {
			t.Fatalf("old Core flood: run %+v status %+v", of, st.ScanGuard)
		}
		// The v1 guard still runs: a vertical scan through node 4.
		ports := []string{}
		for p := 1000; p < 1060; p++ {
			ports = append(ports, "13.24.0.1:"+strconv.Itoa(p))
		}
		run(labJob{Socks: socks(4), Rounds: []labRound{{Targets: ports}}, Parallel: 16})
		st = tick()
		if hv := find(st.ScanGuard.Hits, "flvxl-4"); hv == nil || hv.Type != "vertical" || hv.Count != 30 {
			t.Fatalf("old Core v1 hit %+v", st.ScanGuard)
		}
		results["old_core"] = map[string]any{"flood_run": of, "flood_state": "core_update", "v1_vertical_hit": true}
	}
	if out := os.Getenv("FLVX_SCAN_E2E_OUT"); out != "" {
		raw, _ := json.MarshalIndent(results, "", "  ")
		_ = os.WriteFile(out, raw, 0644)
	}
}

// floodLoad: Core / agent CPU + RSS per variant (node 1, direct), 20 s each.
func floodLoad(t *testing.T, m *Manager, mu *sync.Mutex, cur *Desired, ctx context.Context, socks func(int) string, set func(int, string) Desired) map[string]any {
	t.Helper()
	self, _ := os.Executable()
	load := func(job string) map[string]any {
		cmd := exec.Command("ip", "netns", "exec", "flvxsf-c", self, "-test.run=^TestScanLabHelper$", "-test.count=1")
		cmd.Env = append(os.Environ(), "FLVX_SCAN_LAB_ROLE=load", "FLVX_SCAN_LAB_JOB="+job)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		res := map[string]any{}
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(line, "RESULT ") {
				_ = json.Unmarshal([]byte(line[7:]), &res)
			}
		}
		return res
	}
	measure := func(label, job string) map[string]any {
		mu.Lock()
		corePid := m.proc.Pid
		mu.Unlock()
		mu.Lock()
		before0 := len(m.scan.notices)
		mu.Unlock()
		c0, _ := procSample(corePid)
		a0, _ := procSample(os.Getpid())
		ticks := 0
		var tickDur, readDur time.Duration
		stop, done := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(done)
			for {
				select {
				case <-stop:
					return
				case <-time.After(10 * time.Second):
					mu.Lock()
					// The scan part alone (features cached + one /v1/scan GET),
					// then the whole reconcile tick.
					t0 := time.Now()
					m.readScan(ctx)
					readDur += time.Since(t0)
					t0 = time.Now()
					_, _ = m.Apply(ctx, *cur)
					tickDur += time.Since(t0)
					ticks++
					mu.Unlock()
				}
			}
		}()
		res := load(job)
		close(stop)
		<-done
		c1, crss := procSample(corePid)
		a1, arss := procSample(os.Getpid())
		el, _ := res["elapsed_s"].(float64)
		res["core_cpu_pct"] = (c1 - c0) / el * 100
		res["core_rss_mib"] = crss
		res["agent_cpu_pct"] = (a1 - a0) / el * 100
		res["agent_rss_mib"] = arss
		if ticks > 0 {
			res["agent_tick_ms"] = float64(tickDur.Microseconds()) / float64(ticks) / 1000
			res["agent_scan_read_ms"] = float64(readDur.Microseconds()) / float64(ticks) / 1000
		}
		mu.Lock()
		_, _ = m.Apply(ctx, *cur)
		if st := m.scanStatus(); st != nil {
			res["new_notices"] = len(st.Notices) - before0
			for _, p := range st.FloodPeaks {
				if p.InboundTag == "flvxl-1" && p.Count > 0 {
					res["peak_today_node1"] = p.Count
				}
			}
		}
		mu.Unlock()
		t.Logf("%s: %v", label, res)
		return res
	}
	out := map[string]any{}
	use := func(flood int) {
		d := set(flood, "observe")
		mu.Lock()
		*cur = d
		_, err := m.Apply(ctx, d)
		mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
	}
	order := []int{0, 200}
	if os.Getenv("FLVX_SCAN_E2E_LOAD_ON_FIRST") == "1" {
		order = []int{200, 0} // the Core's RSS grows run by run
	}
	for _, rate := range []int{200, 2000} {
		for _, f := range order {
			use(f)
			label := fmt.Sprintf("rate%d_flood%d_pool250", rate, f)
			out[label] = measure(label, fmt.Sprintf(`{"socks":%q,"rate":%d,"seconds":20,"pool":250}`, socks(1), rate))
		}
	}
	use(200)
	out["rate2000_flood200_one_target"] = measure("rate2000_flood200_one_target", fmt.Sprintf(`{"socks":%q,"rate":2000,"seconds":20,"pool":1}`, socks(1)))
	return out
}
