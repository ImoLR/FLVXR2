package socket

import (
	"context"
	"os/exec"
	"time"
)

// Plan 399: the agent's own process health, so a child-process leak (the
// tcpkill zombies of 11-30..12-02 that filled the unit's TasksMax) shows on
// the panel before fork/exec starts failing.
//
// Read at most once a minute inside the existing metric report (no extra
// loop, no connection); sent in the first metric of a session and then only
// when it changed. The panel decides what is too much (old agents simply
// leave the key out).
type ProcHealth struct {
	Zombies  int `json:"zombies"`   // own children not reaped (state Z)
	Children int `json:"children"`  // own children incl. zombies
	Tasks    int `json:"tasks"`     // tasks in the agent's cgroup (pids.current), else own threads + children
	TasksMax int `json:"tasks_max"` // smallest pids.max on the cgroup path (systemd TasksMax); 0 = none / unknown
}

const procHealthEvery = time.Minute

// procHealthReport returns the reading to send with this metric, or nil.
func (w *WebSocketReporter) procHealthReport() *ProcHealth {
	now := time.Now()
	if w.procsAt.IsZero() || now.Sub(w.procsAt) >= procHealthEvery {
		w.procsAt = now
		w.procsLast = readProcHealth()
	}
	cur := w.procsLast
	if cur == nil || (w.procsSent != nil && *w.procsSent == *cur) {
		return nil
	}
	v := *cur
	w.procsSent = &v
	return &v
}

// startReaped starts cmd and reaps it in the background: for children whose
// end the caller does not wait for (Start without Wait leaves a zombie).
func startReaped(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// cmdOutputWithin runs a helper command with a deadline (plan 399): panel
// commands run in their own goroutine; a wedged systemctl / sing-box / ip
// must not keep one forever. Children are always reaped (CombinedOutput
// waits); WaitDelay stops waiting on pipes a killed child's own children
// still hold.
func cmdOutputWithin(d time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 5 * time.Second
	return cmd.CombinedOutput()
}
