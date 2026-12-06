package handler

import (
	"strings"
	"testing"
	"time"

	"go-backend/internal/ws"
)

// TestNodeProcAlerts (plan 399): an agent near its task limit is told on TG
// after two passes, an offline node keeps its alert (no false 「已恢复」),
// the restarted agent's healthy reading brings one 「已恢复」, and nodes
// without a reading never alert.
func TestNodeProcAlerts(t *testing.T) {
	e := newRuleAlertTestEnv(t)
	e.addNode(3, "zombie-secret")
	e.exec("UPDATE node SET name = 'Dmit Nathan' WHERE id = 3")
	srv := ws.NewServer(e.r, "test")
	e.h.wsServer = srv
	defer func() { e.h.wsServer = nil }()
	t0 := time.Now()
	at := func(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }

	// First pass ever (init row) + healthy readings: nothing.
	srv.InjectProcHealthForTest(3, ws.ProcHealth{Tasks: 9, TasksMax: 1109}, true)
	for _, m := range []int{0, 5} {
		if got := e.pass(e.h, at(m)); len(got) != 0 {
			t.Fatalf("healthy +%d: %q", m, got)
		}
	}
	// The tcpkill storm: 1101 zombies, 1109/1109 tasks.
	srv.InjectProcHealthForTest(3, ws.ProcHealth{Zombies: 1101, Children: 1101, Tasks: 1109, TasksMax: 1109}, true)
	if got := e.pass(e.h, at(10)); len(got) != 0 {
		t.Fatalf("held one pass: %q", got)
	}
	got := e.passWait(e.h, at(15), 1)
	if len(got) != 1 || !strings.Contains(got[0], "🔴 节点「Dmit Nathan」：agent 进程数异常") ||
		!strings.Contains(got[0], "agent 有 1101 个未回收的子进程（僵尸）；agent 进程数 1109/1109（上限的 100%）") ||
		!strings.Contains(got[0], "systemctl restart flvxx") {
		t.Fatalf("new alert: %q", got)
	}
	// The node drops offline: unknown, the alert is kept (no 「已恢复」).
	srv.InjectProcHealthForTest(3, ws.ProcHealth{Zombies: 1101, Children: 1101, Tasks: 1109, TasksMax: 1109}, false)
	for _, m := range []int{20, 25, 30} {
		if got := e.pass(e.h, at(m)); len(got) != 0 {
			t.Fatalf("offline +%d: %q", m, got)
		}
	}
	// Panel restart while offline (no reading at all): still kept.
	srv2 := ws.NewServer(e.r, "test")
	h2 := &Handler{repo: e.r, wsServer: srv2}
	e.setSend(h2)
	for _, m := range []int{35, 40} {
		if got := e.pass(h2, at(m)); len(got) != 0 {
			t.Fatalf("panel restart, node offline +%d: %q", m, got)
		}
	}
	// The agent restarted (children reaped): one 「已恢复」 after two passes.
	srv2.InjectProcHealthForTest(3, ws.ProcHealth{Tasks: 8, TasksMax: 1109}, true)
	if got := e.pass(h2, at(45)); len(got) != 0 {
		t.Fatalf("recovery held: %q", got)
	}
	got = e.passWait(h2, at(50), 1)
	if len(got) != 1 || !strings.Contains(got[0], "✅ 已恢复：节点「Dmit Nathan」：agent 进程数异常") {
		t.Fatalf("recovery: %q", got)
	}
	// Half the limit only (no zombies) is a 🟠 warning.
	srv2.InjectProcHealthForTest(3, ws.ProcHealth{Tasks: 600, TasksMax: 1109}, true)
	e.pass(h2, at(115))
	got = e.passWait(h2, at(120), 1)
	if len(got) != 1 || !strings.Contains(got[0], "🟠 节点「Dmit Nathan」：agent 进程数异常") || !strings.Contains(got[0], "600/1109（上限的 54%）") {
		t.Fatalf("warning: %q", got)
	}
	// Deleted node: 「已不再提醒（节点已删除）」 and its reading is dropped.
	e.exec("DELETE FROM node WHERE id = 3")
	e.pass(h2, at(125))
	got = e.passWait(h2, at(130), 1)
	if len(got) != 1 || !strings.Contains(got[0], "✅ 已不再提醒（节点已删除）：节点「Dmit Nathan」") {
		t.Fatalf("deleted: %q", got)
	}
	if ids := srv2.ProcHealthNodeIDs(); len(ids) != 0 {
		t.Fatalf("deleted node reading kept: %v", ids)
	}
}

// passWait: pass + wait (≤ 1 s) for want messages — the flush clears its
// timer just before it sends, so pass alone can return a moment early.
func (e *ruleAlertTestEnv) passWait(h *Handler, at time.Time, want int) []string {
	e.t.Helper()
	e.mu.Lock()
	before := len(e.sent)
	e.mu.Unlock()
	e.pass(h, at)
	deadline := time.Now().Add(time.Second)
	for {
		e.mu.Lock()
		got := append([]string(nil), e.sent[before:]...)
		e.mu.Unlock()
		if len(got) >= want || time.Now().After(deadline) {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
}
