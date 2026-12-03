package handler

import (
	"encoding/json"
	"log"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-backend/internal/store/model"
)

// Plan 376 — 换主入口 without a break: the old 主入口 winds down by traffic.
//
//	open      prev_entry_node_id: the old entry takes new + established
//	          connections. A grant whose clients dial the fixed entry name
//	          (plan 370) on an agent that can drain: at least 3 min after the
//	          name answers the new entry, then until the owner's ports on the
//	          old entry saw no new connection for 5 min (cap 2 h). IP-sub
//	          grants keep plans 272 / 364: 3 min or a sub pull.
//	draining  entry_drains: new connections refused, established ones keep
//	          flowing (agent `ct state new` drop) until none is left on the
//	          owner's ports there (agent conntrack count), cap 2 h. Named
//	          grants only — also an earlier old entry at a second switch.
//	closed    today's full drop (block).
//
// IP-sub grants (no handed-out entry name; user decision 12-03, r2) never
// drain: when their 3 min / sub pull grace ends, or at a second switch, the
// old entry is closed outright as before plan 376.
//
// Agents without drain support (LKHostState.Drain 0) keep the old rule:
// 3 min, then the full drop. Quota / expiry / 停用 (BlockReason) stay hard
// blocks. The agent counts `ct state new` per port before any drop, so the
// panel also sees clients still dialing a closed entry (red ⚠).
const (
	lkOpenMin      = lkEntryGrace     // open at least this long after the DNS confirm
	lkQuietFor     = 5 * time.Minute  // no new connection this long → draining
	lkOpenCap      = 2 * time.Hour    // open at most (from the DNS confirm)
	lkDrainCap     = 2 * time.Hour    // draining at most
	lkDrainMax     = 3                // draining old entries kept per grant
	lkObsKeep      = 11 * time.Minute // per-port history kept in memory
	lkObsFresh     = 3 * time.Minute  // a host sample older than this is stale
	lkAttemptWin   = 10 * time.Minute // red ⚠ window
	lkAttemptMin   = 5                // refused attempts on one port in the window
	lkTrafficWin   = 5 * time.Minute  // 「流量正在走」 window
	lkTrafficBytes = 1024             // less than this in the window = no traffic
)

// lkDrainItem: one old entry winding down (entry_drains JSON).
type lkDrainItem struct {
	Node  int64 `json:"n"`
	Since int64 `json:"s"` // ms, when draining began
}

func lkParseDrains(s string) []lkDrainItem {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []lkDrainItem
	if json.Unmarshal([]byte(s), &out) != nil {
		return nil
	}
	clean := out[:0]
	for _, it := range out {
		if it.Node > 0 {
			clean = append(clean, it)
		}
	}
	return clean
}

func lkDrainsString(items []lkDrainItem) string {
	if len(items) == 0 {
		return ""
	}
	raw, _ := json.Marshal(items)
	return string(raw)
}

// lkDrainsAdd puts node at the end (draining from `since`), drops main /
// prev / duplicates and keeps the newest lkDrainMax. Dropped = entries that
// fell off the end (they close now).
func lkDrainsAdd(items []lkDrainItem, node, since, main, prev int64) (out []lkDrainItem, dropped []int64) {
	for _, it := range items {
		if it.Node != node && it.Node != main && it.Node != prev {
			out = append(out, it)
		}
	}
	if node > 0 && node != main && node != prev {
		out = append(out, lkDrainItem{Node: node, Since: since})
	}
	for len(out) > lkDrainMax {
		dropped = append(dropped, out[0].Node)
		out = out[1:]
	}
	return out, dropped
}

// ---- in-memory observation of the 利群入口 hosts' counters ----

type lkObsSample struct{ at, n int64 }

type lkPortObs struct {
	since    int64 // first sample of this port in this epoch (ms)
	hasNew   bool  // the agent counts new connections on it
	newV     int64
	byteV    int64
	hasBytes bool
	closed   bool          // blocked / drained at the last sample
	lastNew  int64         // last sample where new connections came in while open
	attempts []lkObsSample // refused attempts (closed at both samples)
	bytes    []lkObsSample // up + down byte deltas
}

type lkHostObs struct {
	epoch   string
	at      int64
	drain   int
	live    map[int]int
	liveAt  int64
	liveErr string
	ports   map[int]*lkPortObs
}

type lkObsStore struct {
	mu    sync.Mutex
	hosts map[int64]*lkHostObs
}

var lkObsInit sync.Mutex

func (h *Handler) lkObsState() *lkObsStore {
	lkObsInit.Lock()
	defer lkObsInit.Unlock()
	if h.lkObs == nil {
		h.lkObs = &lkObsStore{hosts: map[int64]*lkHostObs{}}
	}
	return h.lkObs
}

func lkTrimSamples(s []lkObsSample, cutoff int64) []lkObsSample {
	i := 0
	for i < len(s) && s[i].at < cutoff {
		i++
	}
	if i == 0 {
		return s
	}
	return append(s[:0], s[i:]...)
}

// ingest stores one traffic report of a host (now = panel time, ms).
func (o *lkObsStore) ingest(nodeID int64, tr *lkTrafficView, drain int, now int64) {
	if o == nil || tr == nil || tr.Epoch == "" {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	h := o.hosts[nodeID]
	if h == nil || h.epoch != tr.Epoch {
		h = &lkHostObs{epoch: tr.Epoch, ports: map[int]*lkPortObs{}}
		o.hosts[nodeID] = h
	}
	h.at, h.drain = now, drain
	closed := map[int]bool{}
	for _, p := range tr.Blocked {
		closed[p] = true
	}
	for _, p := range tr.Drained {
		closed[p] = true
	}
	seen := map[int]bool{}
	keys := map[string]bool{}
	for k := range tr.New {
		keys[k] = true
	}
	for k := range tr.Ports {
		keys[k] = true
	}
	cutoff := now - lkObsKeep.Milliseconds()
	for k := range keys {
		port, err := strconv.Atoi(k)
		if err != nil || port <= 0 {
			continue
		}
		seen[port] = true
		nv, hasN := tr.New[k]
		bv, hasB := tr.Ports[k]
		p := h.ports[port]
		if p == nil || p.hasNew != hasN {
			p = &lkPortObs{since: now, hasNew: hasN}
			h.ports[port] = p
		} else {
			if hasN && nv > p.newV {
				d := nv - p.newV
				if closed[port] && p.closed {
					p.attempts = append(p.attempts, lkObsSample{now, d})
				} else {
					p.lastNew = now
				}
			}
			if hasB && p.hasBytes {
				if d := bv[0] + bv[1] - p.byteV; d > 0 {
					p.bytes = append(p.bytes, lkObsSample{now, d})
				}
			}
		}
		if hasN && nv < p.newV { // counter went back (table rewritten): new baseline
			p.since, p.lastNew, p.attempts = now, 0, nil
		}
		p.newV = nv
		if hasB {
			p.byteV = bv[0] + bv[1]
		}
		p.hasBytes, p.closed = hasB, closed[port]
		p.attempts, p.bytes = lkTrimSamples(p.attempts, cutoff), lkTrimSamples(p.bytes, cutoff)
	}
	for port := range h.ports {
		if !seen[port] {
			delete(h.ports, port)
		}
	}
	h.live, h.liveAt, h.liveErr = nil, 0, tr.LiveErr
	if tr.Live != nil {
		h.live = map[int]int{}
		for k, n := range tr.Live {
			if port, err := strconv.Atoi(k); err == nil {
				h.live[port] = n
			}
		}
		h.liveAt = now
	}
}

func (o *lkObsStore) host(nodeID int64) *lkHostObs {
	if o == nil {
		return nil
	}
	return o.hosts[nodeID]
}

// quiet: the ports on that host saw no new connection for d (and were
// watched at least that long, by a fresh sample).
func (o *lkObsStore) quiet(nodeID int64, ports []int, now int64, d time.Duration) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	h := o.host(nodeID)
	if h == nil || now-h.at > lkObsFresh.Milliseconds() || len(ports) == 0 {
		return false
	}
	edge := now - d.Milliseconds()
	for _, port := range ports {
		p := h.ports[port]
		if p == nil || !p.hasNew || p.since > edge || p.lastNew > edge {
			return false
		}
	}
	return true
}

// lastNew: the latest new connection on those ports (0 = none seen).
func (o *lkObsStore) lastNew(nodeID int64, ports []int) int64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	h := o.host(nodeID)
	if h == nil {
		return 0
	}
	var last int64
	for _, port := range ports {
		if p := h.ports[port]; p != nil && p.lastNew > last {
			last = p.lastNew
		}
	}
	return last
}

// live: established connections on those ports by a count taken after
// `after` (ok = every port counted).
func (o *lkObsStore) live(nodeID int64, ports []int, after int64) (int, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	h := o.host(nodeID)
	if h == nil || h.live == nil || h.liveAt <= after {
		return 0, false
	}
	n := 0
	for _, port := range ports {
		c, ok := h.live[port]
		if !ok {
			return 0, false
		}
		n += c
	}
	return n, true
}

// attempts: refused attempts in the window — the busiest port's count, the
// total and the last time one came in.
func (o *lkObsStore) attempts(nodeID int64, ports []int, now int64, win time.Duration) (busiest, total, last int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	h := o.host(nodeID)
	if h == nil {
		return
	}
	edge := now - win.Milliseconds()
	for _, port := range ports {
		p := h.ports[port]
		if p == nil {
			continue
		}
		var n int64
		for _, s := range p.attempts {
			if s.at > edge {
				n += s.n
				if s.at > last {
					last = s.at
				}
			}
		}
		total += n
		if n > busiest {
			busiest = n
		}
	}
	return
}

// bytes: up + down bytes on those ports in the window (known = the host
// counts bytes on at least one of them and its sample is fresh).
func (o *lkObsStore) bytes(nodeID int64, ports []int, now int64, win time.Duration) (total int64, known bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	h := o.host(nodeID)
	if h == nil || now-h.at > lkObsFresh.Milliseconds() {
		return 0, false
	}
	edge := now - win.Milliseconds()
	for _, port := range ports {
		p := h.ports[port]
		if p == nil || !p.hasBytes {
			continue
		}
		known = true
		for _, s := range p.bytes {
			if s.at > edge {
				total += s.n
			}
		}
	}
	return total, known
}

// leiKwanObsIngest: one host report into the observation (ws hook path).
func (h *Handler) leiKwanObsIngest(nodeID int64, rep *lkHostReport, now time.Time) {
	if rep == nil || rep.Traffic == nil {
		return
	}
	h.lkObsState().ingest(nodeID, rep.Traffic, rep.State.Drain, now.UnixMilli())
}

// IngestLeiKwanHostReportAt / LeiKwanLightPassAt: the ws hook and the 1-min
// pass with the panel clock set (contract tests of plan 376).
func (h *Handler) IngestLeiKwanHostReportAt(nodeID int64, raw json.RawMessage, at time.Time) {
	h.leiKwanHostIngestAt(nodeID, raw, at)
}

func (h *Handler) LeiKwanLightPassAt(at time.Time) bool {
	h.leiKwanReconcileBlocks()
	return h.leiKwanEntryPhasePass(at) > 0 // (no host push: tests have no agents)
}

// ---- which hosts can drain ----

// lkReportDrain: LKHostState.Drain of a stored host report (0 = old agent).
func lkReportDrain(raw string) int {
	if strings.TrimSpace(raw) == "" {
		return 0
	}
	var r struct {
		V     int `json:"v"`
		State struct {
			Drain int `json:"drain"`
		} `json:"state"`
	}
	if json.Unmarshal([]byte(raw), &r) != nil || r.V != 1 {
		return 0
	}
	return r.State.Drain
}

// leiKwanDrainCaps: 利群入口 hosts whose agent can drain (stored reports).
func (h *Handler) leiKwanDrainCaps() map[int64]bool {
	out := map[int64]bool{}
	hosts, err := h.repo.ListLeiKwanHosts()
	if err != nil {
		return out
	}
	for _, x := range hosts {
		if lkReportDrain(x.Report) >= 1 {
			out[x.NodeID] = true
		}
	}
	return out
}

// lkLockablePorts: the user's 利群 ports that 「只开主入口」 holds to the 主入口
// (not 「所有利群入口都可用」, not hard-blocked).
func lkLockablePorts(rules []model.LeiKwanRule, userID int64) []int {
	var out []int
	for _, x := range rules {
		if x.UserID == userID && x.ListenPort > 0 && x.AllEntries != 1 && x.BlockReason == "" {
			out = append(out, x.ListenPort)
		}
	}
	sort.Ints(out)
	return out
}

// lkUserPorts: all the user's open 利群 ports (「流量正在走」 counts every rule).
func lkUserPorts(rules []model.LeiKwanRule, userID int64) []int {
	var out []int
	for _, x := range rules {
		if x.UserID == userID && x.ListenPort > 0 && x.BlockReason == "" {
			out = append(out, x.ListenPort)
		}
	}
	sort.Ints(out)
	return out
}

// lkGraceByTraffic: the open phase ends by traffic (named grant on an agent
// that can drain), not by the plan-364 clock.
func (h *Handler) lkGraceByTraffic(g model.LeiKwanGrant, caps map[int64]bool) bool {
	if g.PrevEntryNodeID <= 0 || !caps[g.PrevEntryNodeID] {
		return false
	}
	d := h.lkEntryDomainOf(g.UserID)
	return d != nil && d.HandedOut()
}

// lkNodeOnline: the node's stored 在线 status (what the 利群 pages show;
// the panel flips it on agent connect / disconnect).
func (h *Handler) lkNodeOnline(nodeID int64, entries []leiKwanEntryNode) bool {
	if e := leiKwanEntryByID(entries, nodeID); e != nil {
		return e.Online
	}
	if n, err := h.repo.GetNodeRecord(nodeID); err == nil && n != nil {
		return n.Status == 1
	}
	return h.wsServer != nil && h.wsServer.NodeOnline(nodeID)
}

func lkEntryName(entries []leiKwanEntryNode, id int64) string {
	if e := leiKwanEntryByID(entries, id); e != nil && e.Name != "" {
		return e.Name
	}
	return "#" + strconv.FormatInt(id, 10)
}

// ---- the phase pass (1-min light pass + 5-min full pass) ----

// leiKwanEntryPhasePass moves every grant in transition one step (open →
// draining → closed) and returns how many grants changed (the caller pushes
// the 利群入口 hosts then). Idle cost: one indexed read that finds nothing.
func (h *Handler) leiKwanEntryPhasePass(now time.Time) int {
	if h == nil || h.repo == nil {
		return 0
	}
	grants, err := h.repo.ListLeiKwanGrantsInTransition()
	if err != nil || len(grants) == 0 {
		return 0
	}
	rules, err := h.repo.ListLeiKwanRules(0)
	if err != nil {
		return 0
	}
	var entries []leiKwanEntryNode
	if s, err := h.repo.GetLeiKwanSetting(); err == nil && s != nil {
		entries = h.leiKwanEntryNodes(s.EntryGroupID)
	}
	caps := h.leiKwanDrainCaps()
	obs := h.lkObsState()
	ms := now.UnixMilli()
	changed := 0
	for _, g := range grants {
		ports := lkLockablePorts(rules, g.UserID)
		prev := g.PrevEntryNodeID
		drains := lkParseDrains(g.EntryDrains)
		var logs []string
		name := func(id int64) string { return lkEntryName(entries, id) }
		// open → draining / closed
		if prev > 0 && (prev == g.MainEntryNodeID) {
			prev = 0
		} else if prev > 0 && g.EntryDNSWait != 1 {
			elapsed := time.Duration(ms-g.EntryChangedAt) * time.Millisecond
			toDrain, reason := false, ""
			switch {
			case elapsed < lkOpenMin:
			case len(ports) == 0:
				reason = "没有要保留的转发"
			case !caps[prev]:
				reason = "agent 是旧版，宽限 3 分钟后直接停用"
			case !h.lkNodeOnline(prev, entries):
				reason = "节点离线"
			case !h.lkGraceByTraffic(g, caps):
				// r2 (user 12-03): IP-sub grants never drain — cut as before 376
				reason = "已过 3 分钟（订阅里是 IP）"
			case elapsed >= lkOpenCap:
				toDrain, reason = true, "到 2 小时上限"
			case obs.quiet(prev, ports, ms, lkQuietFor):
				toDrain, reason = true, "5 分钟没有新连接"
			}
			if reason != "" {
				if toDrain {
					var dropped []int64
					drains, dropped = lkDrainsAdd(drains, prev, ms, g.MainEntryNodeID, 0)
					logs = append(logs, "旧主入口 "+name(prev)+" 改为只保留已有连接（"+reason+"）")
					for _, d := range dropped {
						logs = append(logs, "旧入口 "+name(d)+" 停用（同时收尾的旧入口超过 3 个）")
					}
				} else {
					logs = append(logs, "旧主入口 "+name(prev)+" 停用（"+reason+"）")
				}
				prev = 0
			}
		}
		// draining → closed
		keep := drains[:0:0]
		for _, it := range drains {
			reason := ""
			switch {
			case it.Node == g.MainEntryNodeID:
				reason = "-" // it is the 主入口 again: nothing to close
			case it.Node == prev:
				reason = "-"
			case len(ports) == 0:
				reason = "没有要保留的转发"
			case !caps[it.Node]:
				reason = "agent 不支持收尾"
			case !h.lkNodeOnline(it.Node, entries):
				reason = "节点离线"
			case ms-it.Since >= lkDrainCap.Milliseconds():
				reason = "到 2 小时上限"
			default:
				if n, ok := obs.live(it.Node, ports, it.Since); ok && n == 0 {
					reason = "已有连接都已结束"
				}
			}
			switch reason {
			case "":
				keep = append(keep, it)
			case "-":
			default:
				logs = append(logs, "旧入口 "+name(it.Node)+" 停用（"+reason+"）")
			}
		}
		newDrains := lkDrainsString(keep)
		if prev == g.PrevEntryNodeID && newDrains == g.EntryDrains {
			continue
		}
		ok, err := h.repo.SetLeiKwanGrantEntryPhase(g.ID, g.MainEntryNodeID, g.PrevEntryNodeID, g.EntryDrains, prev, newDrains)
		if err != nil || !ok {
			continue // changed meanwhile (a save): next pass
		}
		changed++
		for _, l := range logs {
			log.Printf("利群：用户 %d %s", g.UserID, l)
		}
	}
	return changed
}

// ---- views ----

// lkLiveView (plan 376): where the grant's traffic goes now, old entries
// winding down, clients still dialing a closed entry.
type lkLiveHost struct {
	NodeID int64  `json:"nodeId"`
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	Main   bool   `json:"main"`
}
type lkLiveOld struct {
	NodeID     int64  `json:"nodeId"`
	Name       string `json:"name"`
	Phase      string `json:"phase"` // open | draining
	Conns      int    `json:"conns"`
	ConnsKnown bool   `json:"connsKnown"`
	Since      int64  `json:"since"`
	// open by traffic: the last new connection seen there (0 = none).
	LastNew   int64 `json:"lastNew,omitempty"`
	ByTraffic bool  `json:"byTraffic,omitempty"`
	// CloseBy (r2): the latest moment the entry closes for this user (ms) —
	// open by traffic: open cap + drain cap; draining: start + drain cap.
	CloseBy int64 `json:"closeBy,omitempty"`
}
type lkLiveAttempt struct {
	NodeID int64  `json:"nodeId"`
	Name   string `json:"name"`
	Count  int64  `json:"count"`
	At     int64  `json:"at"`
}
type lkLiveView struct {
	// Known: the counters of the 主入口 are being read (else no tag).
	Known    bool            `json:"known"`
	Traffic  []lkLiveHost    `json:"traffic"`
	Old      []lkLiveOld     `json:"old,omitempty"`
	Attempts []lkLiveAttempt `json:"attempts,omitempty"`
}

// leiKwanGrantLive builds the live part of a grant view (memory reads only).
func (h *Handler) leiKwanGrantLive(g model.LeiKwanGrant, rules []model.LeiKwanRule, entries []leiKwanEntryNode, caps map[int64]bool, entryLock bool, now time.Time) *lkLiveView {
	obs := h.lkObsState()
	ms := now.UnixMilli()
	all := lkUserPorts(rules, g.UserID)
	lock := lkLockablePorts(rules, g.UserID)
	v := &lkLiveView{Traffic: []lkLiveHost{}}
	for _, e := range entries {
		b, known := obs.bytes(e.ID, all, ms, lkTrafficWin)
		if e.ID == g.MainEntryNodeID && known {
			v.Known = true
		}
		if known && b >= lkTrafficBytes {
			v.Traffic = append(v.Traffic, lkLiveHost{NodeID: e.ID, Name: e.Name, Bytes: b, Main: e.ID == g.MainEntryNodeID})
		}
	}
	sort.SliceStable(v.Traffic, func(i, j int) bool { return v.Traffic[i].Bytes > v.Traffic[j].Bytes })
	if !entryLock || len(lock) == 0 {
		return v
	}
	freshLive := ms - lkObsFresh.Milliseconds()
	closedFor := map[int64]bool{} // entries where the owner's ports refuse new connections
	if g.PrevEntryNodeID > 0 && g.PrevEntryNodeID != g.MainEntryNodeID {
		o := lkLiveOld{NodeID: g.PrevEntryNodeID, Name: lkEntryName(entries, g.PrevEntryNodeID), Phase: "open", Since: g.EntryChangedAt}
		o.Conns, o.ConnsKnown = obs.live(g.PrevEntryNodeID, lock, freshLive)
		if h.lkGraceByTraffic(g, caps) {
			o.ByTraffic, o.LastNew = true, obs.lastNew(g.PrevEntryNodeID, lock)
			o.CloseBy = g.EntryChangedAt + (lkOpenCap + lkDrainCap).Milliseconds()
		}
		v.Old = append(v.Old, o)
	}
	for _, it := range lkParseDrains(g.EntryDrains) {
		if it.Node == g.MainEntryNodeID || it.Node == g.PrevEntryNodeID {
			continue
		}
		o := lkLiveOld{NodeID: it.Node, Name: lkEntryName(entries, it.Node), Phase: "draining", Since: it.Since, CloseBy: it.Since + lkDrainCap.Milliseconds()}
		o.Conns, o.ConnsKnown = obs.live(it.Node, lock, freshLive)
		v.Old = append(v.Old, o)
		closedFor[it.Node] = true
	}
	for _, e := range entries {
		if e.ID == g.MainEntryNodeID || e.ID == g.PrevEntryNodeID {
			continue
		}
		closedFor[e.ID] = true
	}
	ids := make([]int64, 0, len(closedFor))
	for id := range closedFor {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		busiest, total, last := obs.attempts(id, lock, ms, lkAttemptWin)
		if busiest >= lkAttemptMin {
			v.Attempts = append(v.Attempts, lkLiveAttempt{NodeID: id, Name: lkEntryName(entries, id), Count: total, At: last})
		}
	}
	return v
}
