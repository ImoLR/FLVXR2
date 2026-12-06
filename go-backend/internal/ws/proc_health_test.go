package ws

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProcHealthAttentionThresholds(t *testing.T) {
	cases := []struct {
		h     ProcHealth
		level string
		has   string
	}{
		{ProcHealth{Zombies: 0, Tasks: 9, TasksMax: 546}, "", ""},
		{ProcHealth{Zombies: 100, Tasks: 110, TasksMax: 546}, "", ""},
		{ProcHealth{Zombies: 101, Tasks: 111, TasksMax: 4609}, "warning", "101 个未回收的子进程"},
		{ProcHealth{Zombies: 0, Tasks: 274, TasksMax: 546}, "warning", "274/546"},
		{ProcHealth{Zombies: 0, Tasks: 273, TasksMax: 546}, "", ""},
		{ProcHealth{Zombies: 1101, Tasks: 1109, TasksMax: 1109}, "danger", "1109/1109（上限的 100%）"},
		{ProcHealth{Zombies: 5, Tasks: 9000, TasksMax: 0}, "", ""}, // no limit known
	}
	for _, c := range cases {
		level, text := ProcHealthAttention(c.h)
		if level != c.level || (c.has != "" && !strings.Contains(text, c.has)) || (c.has == "" && text != "") {
			t.Fatalf("%+v → %q %q, want %q containing %q", c.h, level, text, c.level, c.has)
		}
	}
}

func TestProcHealthStates(t *testing.T) {
	s := &Server{nodes: map[int64]*nodeSession{}}
	if v, st := s.ProcHealth(7); v != nil || st != ProcHealthNone {
		t.Fatalf("none: %v %d", v, st)
	}
	a := &nodeSession{nodeID: 7}
	s.nodes[7] = a
	s.recordProcHealth(a, &ProcHealth{Zombies: 1101, Children: 1101, Tasks: 1109, TasksMax: 1109})
	v, st := s.ProcHealth(7)
	if st != ProcHealthFresh || v.Zombies != 1101 || v.TasksMax != 1109 || v.Level != "danger" || v.At == 0 {
		t.Fatalf("fresh: %+v %d", v, st)
	}
	delete(s.nodes, 7) // WS drop: last known stays, marked stale
	if v, st := s.ProcHealth(7); st != ProcHealthStale || v.Zombies != 1101 {
		t.Fatalf("offline: %+v %d", v, st)
	}
	b := &nodeSession{nodeID: 7} // reconnected, not reported yet
	s.nodes[7] = b
	if _, st := s.ProcHealth(7); st != ProcHealthStale {
		t.Fatalf("new session before its report: %d", st)
	}
	s.recordProcHealth(b, &ProcHealth{Tasks: 8, TasksMax: 1109})
	if v, st := s.ProcHealth(7); st != ProcHealthFresh || v.Level != "" || v.Text != "" {
		t.Fatalf("after restart: %+v %d", v, st)
	}
	s.recordProcHealth(b, nil) // metric without procs: unchanged
	if v, _ := s.ProcHealth(7); v.Tasks != 8 {
		t.Fatalf("nil report changed the reading: %+v", v)
	}
	if ids := s.ProcHealthNodeIDs(); len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("ids %v", ids)
	}
	s.ForgetProcHealth(7)
	if _, st := s.ProcHealth(7); st != ProcHealthNone {
		t.Fatalf("forgotten: %d", st)
	}
}

// The agent's JSON (go-gost x/socket ProcHealth) decodes into SystemInfo.
func TestSystemInfoDecodesProcs(t *testing.T) {
	var si SystemInfo
	if err := json.Unmarshal([]byte(`{"uptime":1,"procs":{"zombies":3,"children":4,"tasks":12,"tasks_max":546}}`), &si); err != nil {
		t.Fatal(err)
	}
	if si.Procs == nil || *si.Procs != (ProcHealth{Zombies: 3, Children: 4, Tasks: 12, TasksMax: 546}) {
		t.Fatalf("procs %+v", si.Procs)
	}
	var old SystemInfo
	_ = json.Unmarshal([]byte(`{"uptime":1}`), &old)
	if old.Procs != nil {
		t.Fatal("older agent must decode to nil")
	}
}
