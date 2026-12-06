package ws

import (
	"fmt"
	"strings"
	"time"
)

// Plan 399: the agent's own process health (fork.207+ agents). A child that
// is never reaped stays a zombie and counts against the agent unit's
// TasksMax; at the limit every fork/exec fails (tc speed limits, conn kill,
// panel OTA) while forwarding itself keeps working — that is what ~1100
// tcpkill zombies did on two hosts (11-30..12-02). Agents read it at most
// once a minute and send it in the first metric of a session + on change;
// the panel keeps the latest per node in memory (no DB write) for the admin
// node card ⚠ and the rule-alert TG pass.
type ProcHealth struct {
	Zombies  int `json:"zombies"`
	Children int `json:"children"`
	Tasks    int `json:"tasks"`
	TasksMax int `json:"tasks_max"` // 0 = no limit / unknown
}

// Thresholds (the user's brief): > 100 zombies or > 50 % of the task limit.
const (
	ProcZombieWarn   = 100
	ProcTasksWarnPct = 50
	ProcTasksErrPct  = 80
)

type procEntry struct {
	ns *nodeSession
	h  ProcHealth
	at time.Time
}

// ProcHealthView is what the admin node list / alert pass get.
type ProcHealthView struct {
	Zombies  int    `json:"zombies"`
	Children int    `json:"children"`
	Tasks    int    `json:"tasks"`
	TasksMax int    `json:"tasksMax"`
	At       int64  `json:"at"`              // ms of the reading
	Level    string `json:"level,omitempty"` // "" | "warning" | "danger"
	Text     string `json:"text,omitempty"`  // short reason for the ⚠
}

// ProcHealthAttention: "" when fine, else level + one short reason line.
func ProcHealthAttention(h ProcHealth) (level, text string) {
	var parts []string
	if h.Zombies > ProcZombieWarn {
		parts = append(parts, fmt.Sprintf("agent 有 %d 个未回收的子进程（僵尸）", h.Zombies))
		level = "warning"
	}
	if h.TasksMax > 0 && h.Tasks*100 > h.TasksMax*ProcTasksWarnPct {
		parts = append(parts, fmt.Sprintf("agent 进程数 %d/%d（上限的 %d%%）", h.Tasks, h.TasksMax, h.Tasks*100/h.TasksMax))
		level = "warning"
		if h.Tasks*100 >= h.TasksMax*ProcTasksErrPct {
			level = "danger"
		}
	}
	return level, strings.Join(parts, "；")
}

func (s *Server) recordProcHealth(ns *nodeSession, p *ProcHealth) {
	if s == nil || ns == nil || p == nil {
		return
	}
	s.procHealth.Store(ns.nodeID, &procEntry{ns: ns, h: *p, at: time.Now()})
}

// Reading states of ProcHealth.
const (
	ProcHealthNone  = 0 // never reported (older agent) since the panel started
	ProcHealthFresh = 1 // reported by the node's current session
	ProcHealthStale = 2 // from an earlier session: the node is offline, or it
	// reconnected and has not reported yet (a restarted agent reaped its
	// children, so the old numbers no longer hold)
)

// ProcHealth returns the node's latest reading and its state.
func (s *Server) ProcHealth(nodeID int64) (*ProcHealthView, int) {
	if s == nil {
		return nil, ProcHealthNone
	}
	v, ok := s.procHealth.Load(nodeID)
	if !ok {
		return nil, ProcHealthNone
	}
	e := v.(*procEntry)
	s.mu.RLock()
	cur := s.nodes[nodeID]
	s.mu.RUnlock()
	state := ProcHealthStale
	if cur != nil && cur == e.ns {
		state = ProcHealthFresh
	}
	level, text := ProcHealthAttention(e.h)
	return &ProcHealthView{Zombies: e.h.Zombies, Children: e.h.Children, Tasks: e.h.Tasks, TasksMax: e.h.TasksMax,
		At: e.at.UnixMilli(), Level: level, Text: text}, state
}

// ProcHealthNodeIDs: nodes with a reading (for the alert pass).
func (s *Server) ProcHealthNodeIDs() []int64 {
	if s == nil {
		return nil
	}
	var out []int64
	s.procHealth.Range(func(k, _ any) bool {
		out = append(out, k.(int64))
		return true
	})
	return out
}

// ForgetProcHealth drops a deleted node's reading.
func (s *Server) ForgetProcHealth(nodeID int64) {
	if s != nil {
		s.procHealth.Delete(nodeID)
	}
}

// InjectProcHealthForTest (tests of other packages only): a reading for
// nodeID; online=true also registers a bare live session for it, false
// leaves the node offline (stale reading).
func (s *Server) InjectProcHealthForTest(nodeID int64, h ProcHealth, online bool) {
	ns := &nodeSession{nodeID: nodeID}
	s.procHealth.Store(nodeID, &procEntry{ns: ns, h: h, at: time.Now()})
	s.mu.Lock()
	if s.nodes == nil {
		s.nodes = map[int64]*nodeSession{}
	}
	if online {
		s.nodes[nodeID] = ns
	} else {
		delete(s.nodes, nodeID)
	}
	s.mu.Unlock()
}
