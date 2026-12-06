package port

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// ForceClosePortConnections ends the TCP connections on addr's port the way
// it always did: `tcpkill -i any port N` runs for killWindow, then it is
// killed. It returns at once (callers pause / delete / resume services).
//
// Plan 399 (zombie leak): the old code Kill()ed tcpkill but never Wait()ed,
// so every call left a zombie until the agent restarted. A pause storm
// (11-30..12-02, plan 357) stacked ~1100 on two hosts, the agent hit its
// systemd TasksMax and every later fork/exec failed (tc limits, conn kill,
// panel OTA). Now every tcpkill is reaped, and:
//   - one port has at most one tcpkill at a time; calls while it runs are
//     merged into ONE rerun after it ends (so a pause right after a resume
//     still gets its kill);
//   - a port starts tcpkill at most once per minGap (a pause/resume loop
//     can't spawn a process on every call);
//   - at most maxRunning tcpkills run at once on the host (a mass pause of
//     many ports queues instead of forking dozens of sniffers at once).
//
// Live processes are bounded by maxRunning; the per-port map is bounded by
// the port space and idle entries are dropped (on request, no timer).
func ForceClosePortConnections(addr string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("⚠️ ForceClosePortConnections panic recovered: %v\n", r)
			err = nil // 永远返回 nil
		}
	}()

	if addr == "" {
		fmt.Println("⚠️ 地址为空")
		return nil
	}

	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Printf("⚠️ 地址解析失败: %v\n", err)
		return nil
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		fmt.Printf("⚠️ 端口非法: %q\n", portStr)
		return nil
	}

	if defaultKiller.request(port) {
		fmt.Printf("✅ 正在断开端口 %d 上的所有连接...\n", port)
	}
	return nil
}

const (
	killWindow = 2 * time.Second  // how long tcpkill sniffs (unchanged)
	minGap     = 5 * time.Second  // per-port gap between two tcpkill starts
	maxRunning = 32               // tcpkill processes at once on the host
	idleDrop   = 10 * time.Minute // forget a port's last run after this
	pruneAt    = 256              // prune idle ports once the map is this big
)

// killer serializes tcpkill per port. Tests build their own with a fake
// command.
type killer struct {
	mu    sync.Mutex
	ports map[int]*portState
	sem   chan struct{}
	// command builds the process for one port; ctx ends it after window.
	command func(ctx context.Context, port int) *exec.Cmd
	window  time.Duration
	gap     time.Duration
	starts  func(port int) // test hook: called before each start
}

type portState struct {
	running bool      // a worker goroutine owns this port
	pending bool      // a request arrived while it ran: run once more
	last    time.Time // when the last tcpkill on this port ended
}

var defaultKiller = newKiller(func(ctx context.Context, port int) *exec.Cmd {
	return exec.CommandContext(ctx, "tcpkill", "-i", "any", "port", strconv.Itoa(port))
}, killWindow, minGap, maxRunning)

func newKiller(cmd func(context.Context, int) *exec.Cmd, window, gap time.Duration, max int) *killer {
	return &killer{
		ports:   map[int]*portState{},
		sem:     make(chan struct{}, max),
		command: cmd,
		window:  window,
		gap:     gap,
	}
}

// request asks for one kill pass on port. false = merged into the pass that
// is already running / waiting for this port.
func (k *killer) request(port int) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.ports) >= pruneAt {
		now := time.Now()
		for p, st := range k.ports {
			if !st.running && now.Sub(st.last) > idleDrop {
				delete(k.ports, p)
			}
		}
	}
	st := k.ports[port]
	if st == nil {
		st = &portState{}
		k.ports[port] = st
	}
	if st.running {
		st.pending = true
		return false
	}
	st.running = true
	go k.work(port, st)
	return true
}

func (k *killer) work(port int, st *portState) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("⚠️ tcpkill goroutine panic recovered: %v\n", r)
			k.mu.Lock()
			st.running, st.pending = false, false
			st.last = time.Now()
			k.mu.Unlock()
		}
	}()
	for {
		k.mu.Lock()
		var wait time.Duration
		if !st.last.IsZero() {
			wait = k.gap - time.Since(st.last)
		}
		k.mu.Unlock()
		if wait > 0 {
			time.Sleep(wait)
		}
		k.runOnce(port, st)
		// Requests that came in while tcpkill ran get one more pass; the
		// running flag is cleared under the same lock, so none is lost.
		k.mu.Lock()
		st.last = time.Now()
		again := st.pending
		if !again {
			st.running = false
		}
		k.mu.Unlock()
		if !again {
			return
		}
	}
}

// runOnce runs one tcpkill for the window and always reaps it.
func (k *killer) runOnce(port int, st *portState) {
	k.sem <- struct{}{}
	defer func() { <-k.sem }()
	// Requests up to this moment are covered by this pass.
	k.mu.Lock()
	st.pending = false
	k.mu.Unlock()
	if k.starts != nil {
		k.starts(port)
	}
	ctx, cancel := context.WithTimeout(context.Background(), k.window)
	defer cancel()
	cmd := k.command(ctx, port)
	// No pipes: stdout/stderr stay nil (= /dev/null), nothing to drain.
	if err := cmd.Start(); err != nil {
		fmt.Printf("⚠️ 启动 tcpkill 失败: %v\n", err)
		return
	}
	// The context kills tcpkill after the window; Wait reaps it (also when
	// it exits early, e.g. no capture permission).
	_ = cmd.Wait()
}
