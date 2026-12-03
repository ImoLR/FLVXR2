//go:build linux

package socket

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Plan 376 live proof (opt-in, root, on a real host): the agent's own
// trafficTick drives the real nft + conntrack inside a throwaway network
// namespace (server side) while a client runs in a second namespace (a veth
// pair between them — the host's interfaces, its flvx_leikwan table and every
// real 利群 port stay untouched). Sequence: open (watch) → a long TCP stream
// starts → drain → a new connection is refused while the stream keeps
// flowing both ways → the stream ends → live 0 → block → refused.
//
//	ip netns add lk376a; ip netns add lk376b; … (see work/live-proof.sh)
//	LK376_LIVE=1 LK376_CLIENT_NS=lk376a LK376_SERVER=10.76.0.2:39376 \
//	  ip netns exec lk376b ./socket.test -test.run TestLeiKwanDrainLive -test.v
func TestLeiKwanDrainLive(t *testing.T) {
	if os.Getenv("LK376_LIVE") != "1" {
		t.Skip("LK376_LIVE not set (live proof only)")
	}
	server := os.Getenv("LK376_SERVER")
	_, portS, err := net.SplitHostPort(server)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(portS)
	ns := os.Getenv("LK376_CLIENT_NS")
	ln, err := net.Listen("tcp", server)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }() // echo
		}
	}()
	m := newLKHostManager(t.TempDir())
	m.root = t.TempDir()
	ctx := context.Background()
	want := &LeiKwanHostSync{V: 1, Traffic: true, Ports: []int{port}, Watch: []int{port}}
	tick := func(stage string) *LKTraffic {
		t.Helper()
		tr := m.trafficTick(ctx, want)
		if tr == nil || tr.Error != "" {
			t.Fatalf("%s: traffic %+v", stage, tr)
		}
		t.Logf("%-28s new=%v live=%v drained=%v blocked=%v bytes=%v liveErr=%q", stage, tr.New, tr.Live, tr.Drained, tr.Blocked, tr.Ports, tr.LiveErr)
		return tr
	}
	client := func(mode string, secs int) *exec.Cmd {
		self, _ := os.Executable()
		cmd := exec.Command("ip", "netns", "exec", ns, self, "-test.run", "TestLeiKwanDrainLiveClient", "-test.v")
		cmd.Env = append(os.Environ(), "LK376_CLIENT_MODE="+mode, "LK376_CLIENT_SECS="+strconv.Itoa(secs), "LK376_LIVE=")
		return cmd
	}
	dial := func(stage string) string {
		t.Helper()
		out, _ := client("dial", 3).CombinedOutput()
		res := "?"
		for _, l := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(l, "DIAL ") {
				res = l
			}
		}
		t.Logf("%-28s %s", stage, res)
		return res
	}
	defer func() { _, _ = m.run(ctx, nil, "/usr/sbin/nft", "delete", "table", "inet", lkTable) }()

	// 1. open: counted, watched, fully open.
	tick("open (watch)")
	if r := dial("open: new connection"); !strings.HasPrefix(r, "DIAL OK") {
		t.Fatalf("open: %s", r)
	}
	// 2. a long stream starts (40 s, 1 KB every 200 ms, echoed back).
	stream := client("stream", 40)
	out, _ := stream.StdoutPipe()
	stream.Stderr = stream.Stdout
	if err := stream.Start(); err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 256)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	time.Sleep(4 * time.Second)
	tr := tick("open, stream running")
	if tr.Live[portS] != 1 {
		t.Fatalf("live while streaming: %v", tr.Live)
	}
	// 3. drain: new connections refused, the stream keeps going.
	want.Watch, want.Drain = nil, []int{port}
	drainAt := time.Now()
	tr = tick("draining")
	if len(tr.Drained) != 1 || tr.Live[portS] != 1 {
		t.Fatalf("draining: %+v", tr)
	}
	raw, _ := m.run(ctx, nil, "/usr/sbin/nft", "list", "chain", "inet", lkTable, "pre")
	t.Logf("live pre chain:\n%s", raw)
	jraw, _ := m.run(ctx, nil, "/usr/sbin/nft", "-j", "list", "table", "inet", lkTable)
	if b, d, ok := lkLiveTable(jraw); !ok || len(b) != 0 || len(d) != 1 || d[0] != port {
		t.Fatalf("live table parse: block %v drain %v ok %v", b, d, ok)
	}
	before := tr.New[portS]
	if r := dial("draining: new connection"); !strings.HasPrefix(r, "DIAL FAIL") {
		t.Fatalf("draining accepted a new connection: %s", r)
	}
	tr = tick("draining, after the refused")
	if tr.New[portS] <= before {
		t.Fatalf("refused attempt not counted: %d → %d", before, tr.New[portS])
	}
	// 4. the stream ends by itself; it must have flowed through the drain.
	// Every second of the 40 must carry the full 5 × 1 KB echo — before,
	// during and after the drain (it began ~4 s in).
	var done string
	full, secs := 0, 0
	for l := range lines {
		if strings.HasPrefix(l, "SEC ") {
			var sec, rx int
			_, _ = fmt.Sscanf(l, "SEC %d rx %d", &sec, &rx)
			secs++
			if rx == 5*1024 {
				full++
			}
		}
		if strings.HasPrefix(l, "STREAM ") {
			done = l
		}
	}
	_ = stream.Wait()
	if !strings.HasPrefix(done, "STREAM DONE") || !strings.Contains(done, "errors 0") || secs != 40 || full != 40 {
		t.Fatalf("stream did not survive the drain: %q (%d/%d full seconds)", done, full, secs)
	}
	t.Logf("stream through the drain: %s, %d/%d seconds full (drain began %.1f s before it ended)", done, full, secs, time.Since(drainAt).Seconds())
	time.Sleep(2 * time.Second)
	tr = tick("draining, stream ended")
	if tr.Live[portS] != 0 {
		t.Fatalf("live after the stream: %v", tr.Live)
	}
	// 5. the panel closes it: full block; attempts still counted.
	want.Drain, want.Block = nil, []int{port}
	tr = tick("closed (block)")
	before = tr.New[portS]
	if r := dial("closed: new connection"); !strings.HasPrefix(r, "DIAL FAIL") {
		t.Fatalf("closed accepted: %s", r)
	}
	tr = tick("closed, after the refused")
	if tr.New[portS] <= before {
		t.Fatalf("attempt on the closed port not counted")
	}
}

// The client half (run by TestLeiKwanDrainLive inside the client namespace).
func TestLeiKwanDrainLiveClient(t *testing.T) {
	mode := os.Getenv("LK376_CLIENT_MODE")
	if mode == "" {
		t.Skip("client mode only")
	}
	server := os.Getenv("LK376_SERVER")
	secs, _ := strconv.Atoi(os.Getenv("LK376_CLIENT_SECS"))
	c, err := net.DialTimeout("tcp", server, 3*time.Second)
	if err != nil {
		fmt.Printf("DIAL FAIL %v\n", err)
		return
	}
	if mode == "dial" {
		fmt.Println("DIAL OK")
		c.Close()
		return
	}
	defer c.Close()
	buf := make([]byte, 1024)
	in := make([]byte, 1024)
	errors, total := 0, 0
	start := time.Now()
	for sec := 0; sec < secs; sec++ {
		rx := 0
		for i := 0; i < 5; i++ {
			_ = c.SetDeadline(time.Now().Add(3 * time.Second))
			if _, err := c.Write(buf); err != nil {
				errors++
				continue
			}
			n, err := io.ReadFull(c, in)
			if err != nil {
				errors++
			}
			rx += n
			time.Sleep(200 * time.Millisecond)
		}
		total += rx
		fmt.Printf("SEC %d rx %d\n", sec, rx)
	}
	fmt.Printf("STREAM DONE rx %d errors %d in %.1f s\n", total, errors, time.Since(start).Seconds())
}
