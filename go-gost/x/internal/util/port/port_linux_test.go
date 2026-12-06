//go:build linux

package port

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// children counts this process's children by state from /proc ("Z" = zombie).
func children(t *testing.T) (live, zombies int) {
	t.Helper()
	me := strconv.Itoa(os.Getpid())
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, f := range stats {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		s := string(b)
		i := strings.LastIndexByte(s, ')')
		if i < 0 {
			continue
		}
		fields := strings.Fields(s[i+1:]) // state ppid ...
		if len(fields) < 2 || fields[1] != me {
			continue
		}
		if fields[0] == "Z" {
			zombies++
		} else {
			live++
		}
	}
	return
}

// sleeper stands in for tcpkill: it never exits by itself, the window ends it.
func sleeper(ctx context.Context, _ int) *exec.Cmd {
	return exec.CommandContext(ctx, "sleep", "30")
}

func waitIdle(t *testing.T, k *killer, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		k.mu.Lock()
		busy := 0
		for _, st := range k.ports {
			if st.running {
				busy++
			}
		}
		k.mu.Unlock()
		if busy == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("killer still busy after %s", within)
}

// The zombie counter itself: the old pattern (Kill without Wait) leaves one.
func TestChildrenCounterSeesOldLeak(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skip("no sleep binary:", err)
	}
	_ = cmd.Process.Kill()
	time.Sleep(200 * time.Millisecond)
	if _, z := children(t); z < 1 {
		t.Fatalf("Kill without Wait: want ≥1 zombie, got %d", z)
	}
	_ = cmd.Wait()
	if _, z := children(t); z != 0 {
		t.Fatalf("after Wait: want 0 zombies, got %d", z)
	}
}

// N kill passes on N ports (and repeats) leave no zombie and no live child.
func TestKillerReapsEveryChild(t *testing.T) {
	var starts atomic.Int64
	k := newKiller(sleeper, 150*time.Millisecond, 0, 64)
	k.starts = func(int) { starts.Add(1) }
	for round := 0; round < 3; round++ {
		for p := 20000; p < 20040; p++ {
			k.request(p)
		}
		waitIdle(t, k, 10*time.Second)
	}
	time.Sleep(100 * time.Millisecond)
	live, z := children(t)
	if z != 0 || live != 0 {
		t.Fatalf("after 120 passes: live=%d zombies=%d, want 0/0", live, z)
	}
	if got := starts.Load(); got != 120 {
		t.Fatalf("starts = %d, want 120", got)
	}
}

// A pause storm on one port: one tcpkill at a time, calls merged into one
// rerun, at most one start per gap.
func TestKillerMergesAndRateLimitsOnePort(t *testing.T) {
	var starts atomic.Int64
	k := newKiller(sleeper, 100*time.Millisecond, 400*time.Millisecond, 64)
	k.starts = func(int) { starts.Add(1) }
	maxLive := 0
	stop := time.Now().Add(2 * time.Second)
	for time.Now().Before(stop) {
		k.request(30000)
		if live, _ := children(t); live > maxLive {
			maxLive = live
		}
		time.Sleep(5 * time.Millisecond)
	}
	waitIdle(t, k, 5*time.Second)
	// 2 s of calls every 5 ms (~350) → ≤ 2 s / 400 ms + 2 starts.
	if got := starts.Load(); got < 2 || got > 7 {
		t.Fatalf("starts = %d for ~350 calls in 2 s, want 2..7", got)
	}
	if maxLive > 1 {
		t.Fatalf("max live tcpkill on one port = %d, want 1", maxLive)
	}
	time.Sleep(100 * time.Millisecond)
	if live, z := children(t); z != 0 || live != 0 {
		t.Fatalf("live=%d zombies=%d, want 0/0", live, z)
	}
}

// A request while tcpkill runs is not lost: it gets one more pass.
func TestKillerRerunsRequestDuringRun(t *testing.T) {
	var starts atomic.Int64
	k := newKiller(sleeper, 200*time.Millisecond, 0, 64)
	k.starts = func(int) { starts.Add(1) }
	if !k.request(30001) {
		t.Fatal("first request must start a pass")
	}
	time.Sleep(80 * time.Millisecond)
	if k.request(30001) {
		t.Fatal("request during a run must merge")
	}
	k.request(30001)
	waitIdle(t, k, 5*time.Second)
	if got := starts.Load(); got != 2 {
		t.Fatalf("starts = %d, want 2 (run + one merged rerun)", got)
	}
}

// Many ports at once: never more than max tcpkills alive.
func TestKillerGlobalCap(t *testing.T) {
	var starts atomic.Int64
	k := newKiller(sleeper, 150*time.Millisecond, 0, 3)
	k.starts = func(int) { starts.Add(1) }
	for p := 31000; p < 31012; p++ {
		k.request(p)
	}
	maxLive := 0
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if live, _ := children(t); live > maxLive {
			maxLive = live
		}
		k.mu.Lock()
		busy := 0
		for _, st := range k.ports {
			if st.running {
				busy++
			}
		}
		k.mu.Unlock()
		if busy == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if maxLive > 3 {
		t.Fatalf("max live = %d, want ≤ 3", maxLive)
	}
	if got := starts.Load(); got != 12 {
		t.Fatalf("starts = %d, want 12", got)
	}
	time.Sleep(100 * time.Millisecond)
	if live, z := children(t); z != 0 || live != 0 {
		t.Fatalf("live=%d zombies=%d, want 0/0", live, z)
	}
}

// A missing tcpkill binary: no process, no panic, no stuck port.
func TestKillerMissingBinary(t *testing.T) {
	k := newKiller(func(ctx context.Context, p int) *exec.Cmd {
		return exec.CommandContext(ctx, "/nonexistent/tcpkill-399")
	}, 100*time.Millisecond, 0, 4)
	k.request(32000)
	waitIdle(t, k, 2*time.Second)
	if !k.request(32000) {
		t.Fatal("port stuck after a failed start")
	}
	waitIdle(t, k, 2*time.Second)
}

func TestForceClosePortConnectionsBadInput(t *testing.T) {
	for _, a := range []string{"", "nohost", ":0", ":70000", ":abc"} {
		if err := ForceClosePortConnections(a); err != nil {
			t.Fatalf("%q: %v", a, err)
		}
	}
	defaultKiller.mu.Lock()
	n := len(defaultKiller.ports)
	defaultKiller.mu.Unlock()
	if n != 0 {
		t.Fatalf("bad input reached the killer: %d ports", n)
	}
}

func TestKillerPrunesIdlePorts(t *testing.T) {
	k := newKiller(sleeper, time.Millisecond, 0, 4)
	old := time.Now().Add(-2 * idleDrop)
	for p := 1; p <= pruneAt; p++ {
		k.ports[p] = &portState{last: old}
	}
	k.ports[pruneAt+1] = &portState{running: true, last: old} // a busy port is kept
	k.request(40000)
	time.Sleep(100 * time.Millisecond)
	k.mu.Lock()
	n := len(k.ports)
	k.ports[pruneAt+1].running = false
	k.mu.Unlock()
	if n != 2 { // the running one + the new one
		t.Fatalf("ports after prune = %d, want 2", n)
	}
}
