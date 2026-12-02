package handler

// Plan 310 r3 / plan 359 — two per-minute 利群 values, kept in memory only:
//
//  1. 专线出口 → 落地 for the rule rows' 「到落地」 (= 全程 + this). Plan 359
//     (user 12-02): this is X = max(0, C − 端内). C = the landing's kernel TCP
//     min_rtt of the 利群 vendor connections on the rule's own landing port
//     (LandingPeerRtt: a passive sock_diag read on the landing, every pass =
//     once a minute per (landing node, port), no packets); 端内 = the rule's
//     own reading on the row's entry (UDP 全程 − 入口段 of the same report, so
//     全程 + C − 端内 = 入口段 + C exactly), else the 专线 header's value
//     (below). The TCP on the landing always ends at the vendor
//     relay right behind the 专线入口, so C = 端内 + exit → landing whatever
//     exit IP the vendor uses — the exit's ICMP ping (plan 310 r3) counted
//     端内 twice when the exit is a front that answers ping from behind the
//     专线 (利群京德 38.57.237.x: ping 112 ≈ 端内). No C or no 端内 → no value
//     (never an ICMP fallback). A failed / empty read keeps the last C ≤ 5 min.
//  2. 端内 = 全程 (UDP) − 入口段 per 专线 from the 利群入口 reports (agent
//     plan 310 r3: rttUdp + seg). The 专线 header shows the auto pick and
//     线路监测 「利群专线端内」 lines get one sample a minute from it (no
//     probe at all).
//
// Writes: only the 线路监测 samples of the 端内 lines an admin created
// (batched by the line monitor's flush). Logs: real errors only, ≤ 1 per
// 10 min. Idle panels (no 利群 rule) do one rule query a minute.

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-backend/internal/geoip"
	"go-backend/internal/store/model"
)

const (
	lkLandEvery       = time.Minute
	lkLandHold        = 5 * time.Minute  // a failed / empty LandingPeerRtt read keeps the last C this long
	lkLandStale       = 3 * time.Minute  // a 端内 pass older than this → nothing shown
	lkLandTargetEvery = 10 * time.Minute // landing node → (FLVX node, port) cache
	lkLandForget      = 30 * time.Minute // drop state nobody wanted for this long
	lkLandWorkers     = 4                // LandingPeerRtt reads at a time
	lkLandReadTimeout = 12 * time.Second
	lkLandMaxConnMs   = 2000.0 // sanity cap of a connection rtt
)

// Reasons a row has no 出口 → 落地 (API latencyNote; the row shows no tag).
const (
	lkLandManual   = "手动落地，没有落地延迟"
	lkLandExternal = "外部节点，没有落地延迟"
	lkLandShared   = "共享落地机上不测出口"
	lkLandOffline  = "落地机离线"
	lkLandNoExit   = "落地机上现在没有专线出口的连接"
	lkLandPending  = "落地延迟还没测到"
	lkLandNoEndIn  = "这条专线现在没有端内读数，算不出出口 → 落地"
)

// Where the 端内 of 出口 → 落地 comes from (lkLandValue.EndInSrc).
const (
	lkEndInOwn  = "own"  // the rule's own forward on the row's entry
	lkEndInLine = "line" // the 专线 header's reading (another forward / entry)
)

type lkLandKey struct {
	Node int64
	Port int
}

// lkLandPort: the last LandingPeerRtt reads of one (landing node, port).
type lkLandPort struct {
	seenAt, okAt time.Time // okAt = last read with a vendor connection
	connMs       float64   // C of the okAt read
	exits        int       // vendor sources in the okAt read
	empty        bool      // the last answered read had no vendor connection
}

type lkLandTarget struct {
	key lkLandKey
	why string // "" = measurable
	at  time.Time
}

// lkLandValue: 专线出口 → 落地 of one rule's landing (plan 359).
type lkLandValue struct {
	Ms       float64 `json:"ms"`       // max(0, ConnMs − EndInMs)
	ConnMs   float64 `json:"connMs"`   // C: landing TCP min_rtt of the vendor connections
	EndInMs  float64 `json:"endInMs"`  // 端内 used (EndInSrc)
	EndInSrc string  `json:"endInSrc"` // lkEndInOwn / lkEndInLine
	AgeS     int64   `json:"ageS"`     // age of the C read
}

// lkEndInCand: one 端内 reading (a forward of the 专线 on one 利群入口).
type lkEndInCand struct {
	NodeID    int64
	NodeName  string
	ForwardID int64
	RuleName  string
	TotalMs   float64 // 全程 (UDP)
	SegMs     float64 // 入口段
	Ingress   string
	AgeS      int64 // 全程 age as of the tick (report age + client age)
}

func (c lkEndInCand) endIn() float64 { return math.Max(0, c.TotalMs-c.SegMs) }

type lkStickyKey struct{ line, node int64 }

type lkLandRuntime struct {
	mu        sync.Mutex
	ports     map[lkLandKey]*lkLandPort
	targets   map[int64]lkLandTarget
	nodeIPs   map[string]bool
	nodeIPsAt time.Time
	endIn     map[int64][]lkEndInCand // 专线 → readings of the last tick
	sticky    map[lkStickyKey][2]int64
	auto      map[int64]lkEndInCand // 专线 → the auto pick of the last tick
	tickAt    time.Time
	errAt     atomic.Int64
	peerReads atomic.Int64 // LandingPeerRtt reads sent (plan doc numbers)
}

func (rt *lkLandRuntime) init() {
	if rt.ports == nil {
		rt.ports, rt.targets = map[lkLandKey]*lkLandPort{}, map[int64]lkLandTarget{}
		rt.endIn, rt.sticky, rt.auto = map[int64][]lkEndInCand{}, map[lkStickyKey][2]int64{}, map[int64]lkEndInCand{}
	}
}

func (h *Handler) lkLandErr(format string, args ...interface{}) {
	now := time.Now().Unix()
	if last := h.lkLand.errAt.Load(); now-last < 600 || !h.lkLand.errAt.CompareAndSwap(last, now) {
		return
	}
	log.Printf("[leikwan-land] "+format+" (logged at most every 10 min)", args...)
}

// runLeiKwanLandLoop: one pass a minute, a few seconds after the minute (the
// 线路监测 sample of that minute).
func (h *Handler) runLeiKwanLandLoop(ctx context.Context) {
	defer h.jobsWG.Done()
	for {
		now := time.Now()
		next := now.Truncate(lkLandEvery).Add(5 * time.Second)
		if !next.After(now) {
			next = next.Add(lkLandEvery)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
		h.leiKwanLandTick(ctx, time.Now())
	}
}

// leiKwanLandTick is one pass (tests call it directly).
func (h *Handler) leiKwanLandTick(ctx context.Context, now time.Time) {
	if h == nil || h.repo == nil {
		return
	}
	rules, err := h.repo.ListLeiKwanRules(0)
	if err != nil {
		h.lkLandErr("rules: %v", err)
		return
	}
	h.lkLandConns(ctx, rules, now)
	cands := h.lkEndInCands(rules, now)
	rt := &h.lkLand
	rt.mu.Lock()
	rt.init()
	rt.endIn, rt.tickAt = cands, now
	auto := map[int64]lkEndInCand{}
	for line, list := range cands {
		if c, ok := rt.pickLocked(line, 0, list); ok {
			auto[line] = c
		}
	}
	rt.auto = auto
	rt.mu.Unlock()
	h.lkEndInSamples(now)
}

// ---- 专线出口 → 落地 ----

func (h *Handler) lkLandOnline(nodeID int64) bool {
	switch {
	case leiKwanLabCommand != nil:
		return true
	case h.nodeOnlineFn != nil:
		return h.nodeOnlineFn(nodeID)
	case h.nodeCommandSender != nil:
		return true
	case h.wsServer != nil:
		return h.wsServer.NodeOnline(nodeID)
	}
	return false
}

// lkLandTargetFor: the FLVX node + port of a native landing node (cached).
func (h *Handler) lkLandTargetFor(landingNodeID int64, now time.Time) lkLandTarget {
	rt := &h.lkLand
	rt.mu.Lock()
	rt.init()
	t, ok := rt.targets[landingNodeID]
	rt.mu.Unlock()
	if ok && now.Sub(t.at) < lkLandTargetEvery {
		return t
	}
	t = lkLandTarget{at: now, why: lkLandPending}
	if n, s, err := h.repo.LeiKwanLandingTarget(landingNodeID); err == nil && n != nil && s != nil {
		switch {
		case s.Source == "shared" || s.NodeID <= 0:
			t.why = lkLandShared
		case n.Port <= 0:
			t.why = lkLandPending
		default:
			t.key, t.why = lkLandKey{Node: s.NodeID, Port: n.Port}, ""
		}
	}
	rt.mu.Lock()
	rt.targets[landingNodeID] = t
	rt.mu.Unlock()
	return t
}

func (h *Handler) lkLandSkipIPs(now time.Time) map[string]bool {
	rt := &h.lkLand
	rt.mu.Lock()
	if rt.nodeIPs != nil && now.Sub(rt.nodeIPsAt) < lkLandTargetEvery {
		out := rt.nodeIPs
		rt.mu.Unlock()
		return out
	}
	rt.mu.Unlock()
	out := map[string]bool{}
	hosts, err := h.repo.NodeGuardHosts()
	if err != nil {
		h.lkLandErr("node addresses: %v", err)
	}
	for _, raw := range hosts {
		if a, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(raw), "[]")); err == nil {
			out[a.Unmap().String()] = true
		}
	}
	rt.mu.Lock()
	rt.nodeIPs, rt.nodeIPsAt = out, now
	rt.mu.Unlock()
	return out
}

// lkLandPeers: LandingPeerRtt on the landing port (passive read there).
func (h *Handler) lkLandPeers(k lkLandKey) ([]lkLandingPeer, bool) {
	h.lkLand.peerReads.Add(1)
	res, err := h.sendNodeCommandWithTimeout(k.Node, "LandingPeerRtt", map[string]interface{}{"port": k.Port, "max": 16}, lkLandReadTimeout, false, false)
	if err != nil || !res.Success || res.Data == nil {
		return nil, false
	}
	var d struct {
		V     int             `json:"v"`
		Peers []lkLandingPeer `json:"peers"`
	}
	raw, _ := json.Marshal(res.Data)
	if json.Unmarshal(raw, &d) != nil || d.V != 1 {
		return nil, false
	}
	return d.Peers, true
}

// lkVendorConn: C of a landing port = the median kernel min_rtt (the smoothed
// rtt when the kernel has no min) of the 利群 vendor sources. Sources =
// lkExitCands (public, not an FLVX node address → 备线 tunnel exits and other
// forwards out); mainland addresses only when nothing else is there (every
// 利群 exit is outside the mainland; a mainland source is a direct client),
// like 诊断's lkPickExit. Median: the vendor's exits all end at the same relay
// (京德's two FRA exits agree within a few ms), one odd source does not move it,
// and the warm pool's connection count says nothing about the path. n = sources.
func lkVendorConn(peers []lkLandingPeer, skip map[string]bool) (float64, int) {
	var abroad, mainland []float64
	for _, p := range lkExitCands(peers, skip) {
		v := p.MinRttMs
		if v <= 0 {
			v = p.RttMs
		}
		if v <= 0 || v > lkLandMaxConnMs {
			continue
		}
		if a, err := netip.ParseAddr(p.IP); err == nil && geoip.Lookup(a.Unmap()) == "CN" {
			mainland = append(mainland, v)
			continue
		}
		abroad = append(abroad, v)
	}
	vals := abroad
	if len(vals) == 0 {
		vals = mainland
	}
	if len(vals) == 0 {
		return 0, 0
	}
	sort.Float64s(vals)
	n := len(vals)
	if n%2 == 1 {
		return vals[n/2], n
	}
	return (vals[n/2-1] + vals[n/2]) / 2, n
}

// lkLandConns: one LandingPeerRtt read per (landing node, port) of the 利群
// rules with a native landing, ≤ lkLandWorkers at a time.
func (h *Handler) lkLandConns(ctx context.Context, rules []model.LeiKwanRule, now time.Time) {
	keys := map[lkLandKey]bool{}
	for _, x := range rules {
		if x.LandingNodeID <= 0 || x.ExternalNodeID > 0 {
			continue
		}
		if t := h.lkLandTargetFor(x.LandingNodeID, now); t.why == "" {
			keys[t.key] = true
		}
	}
	rt := &h.lkLand
	if len(keys) > 0 {
		skip := h.lkLandSkipIPs(now)
		ordered := make([]lkLandKey, 0, len(keys))
		for k := range keys {
			ordered = append(ordered, k)
		}
		sort.Slice(ordered, func(i, j int) bool {
			return ordered[i].Node < ordered[j].Node || ordered[i].Node == ordered[j].Node && ordered[i].Port < ordered[j].Port
		})
		var wg sync.WaitGroup
		sem := make(chan struct{}, lkLandWorkers)
		for _, k := range ordered {
			if ctx.Err() != nil {
				break
			}
			rt.mu.Lock()
			rt.init()
			p := rt.ports[k]
			if p == nil {
				p = &lkLandPort{}
				rt.ports[k] = p
			}
			p.seenAt = now
			rt.mu.Unlock()
			if !h.lkLandOnline(k.Node) {
				continue
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(k lkLandKey, p *lkLandPort) {
				defer wg.Done()
				defer func() { <-sem }()
				peers, ok := h.lkLandPeers(k)
				if !ok {
					return // keep the last C (≤ lkLandHold)
				}
				c, n := lkVendorConn(peers, skip)
				rt.mu.Lock()
				p.empty = n == 0
				if n > 0 {
					p.okAt, p.connMs, p.exits = now, c, n
				}
				rt.mu.Unlock()
			}(k, p)
		}
		wg.Wait()
	}
	rt.mu.Lock()
	rt.init()
	for k, p := range rt.ports {
		if now.Sub(p.seenAt) > lkLandForget {
			delete(rt.ports, k)
		}
	}
	for k, t := range rt.targets {
		if now.Sub(t.at) > lkLandForget {
			delete(rt.targets, k)
		}
	}
	rt.mu.Unlock()
}

// lkLandFor: 专线出口 → 落地 of a rule now (max(0, C − 端内)), or why there is
// none. ownEndIn = the rule's own 端内 on the row's entry (lkOwnEndIn, < 0 =
// none → the 专线 header's).
func (h *Handler) lkLandFor(x model.LeiKwanRule, ownEndIn float64, now time.Time) (*lkLandValue, string) {
	switch {
	case x.ExternalNodeID > 0:
		return nil, lkLandExternal
	case x.LandingNodeID <= 0:
		return nil, lkLandManual
	}
	rt := &h.lkLand
	rt.mu.Lock()
	rt.init()
	t, ok := rt.targets[x.LandingNodeID]
	if !ok {
		rt.mu.Unlock()
		return nil, lkLandPending
	}
	if t.why != "" {
		rt.mu.Unlock()
		return nil, t.why
	}
	var p lkLandPort
	have := rt.ports[t.key] != nil
	if have {
		p = *rt.ports[t.key]
	}
	e, haveEndIn := rt.endInLocked(x.LineID, now)
	rt.mu.Unlock()
	if !h.lkLandOnline(t.key.Node) {
		return nil, lkLandOffline
	}
	if !have || p.okAt.IsZero() || now.Sub(p.okAt) > lkLandHold {
		if have && p.empty {
			return nil, lkLandNoExit
		}
		return nil, lkLandPending
	}
	endIn, src := lkRound(ownEndIn), lkEndInOwn
	if ownEndIn < 0 {
		if !haveEndIn {
			return nil, lkLandNoEndIn
		}
		endIn, src = lkRound(e.endIn()), lkEndInLine
	}
	age := int64(now.Sub(p.okAt).Seconds())
	if age < 0 {
		age = 0
	}
	conn := lkRound(p.connMs)
	return &lkLandValue{Ms: lkRound(math.Max(0, conn-endIn)), ConnMs: conn, EndInMs: endIn, EndInSrc: src, AgeS: age}, ""
}

// ---- 端内 ----

// lkEndInCands: every 端内 reading of this minute, per 专线 (only 利群入口
// online, with a fresh plan-310-r3 report, a UDP 全程 and a connection to
// the UDP ingress).
func (h *Handler) lkEndInCands(rules []model.LeiKwanRule, now time.Time) map[int64][]lkEndInCand {
	out := map[int64][]lkEndInCand{}
	if len(rules) == 0 {
		return out
	}
	setting, err := h.repo.GetLeiKwanSetting()
	if err != nil || setting == nil {
		return out
	}
	entries := h.leiKwanEntryNodes(setting.EntryGroupID)
	ids := map[int64]bool{}
	for _, e := range entries {
		if e.Online {
			ids[e.ID] = true
		}
	}
	reps := h.leiKwanHostRtts(ids)
	for _, e := range entries {
		hr := reps[e.ID]
		if !e.Online || hr == nil || hr.rtt < lkHostSegVersion || now.Sub(time.UnixMilli(hr.reportedAt)) > hr.fresh {
			continue
		}
		repAge := int64(now.Sub(time.UnixMilli(hr.reportedAt)).Seconds())
		if repAge < 0 {
			repAge = 0
		}
		for _, x := range rules {
			f := hr.forwards[x.ForwardID]
			c, ok := lkFwdEndIn(f)
			if !ok {
				continue
			}
			age := repAge
			if c.AgeS > 0 {
				age += c.AgeS
			}
			out[x.LineID] = append(out[x.LineID], lkEndInCand{NodeID: e.ID, NodeName: e.Name, ForwardID: x.ForwardID, RuleName: x.Name,
				TotalMs: c.RttMs, SegMs: f.Seg.Ms, Ingress: f.Seg.Endpoint, AgeS: age})
		}
	}
	return out
}

// lkFwdEndIn: a forward's 端内 reading in a plan-310-r3 report — the
// client's UDP 全程 (lkClientPick) and an 入口段 with a live connection. The
// caller checks the entry (online) and the report (version, freshness).
func lkFwdEndIn(f *lkForwardView) (*lkAgentClient, bool) {
	if f == nil || f.Seg == nil || f.Seg.Err != "" || f.Seg.Conns <= 0 || f.Seg.Ms <= 0 {
		return nil, false
	}
	src, c := lkClientPick(f.RttUDP, f.RttTCP)
	if src != "udp" || c == nil {
		return nil, false
	}
	return c, true
}

// lkOwnEndIn: 端内 of the rule's own forward on the row's entry (same report
// and gates as the 专线 header's readings), −1 = none. Plan 359: with the
// row's 全程 from the same report, 全程 + C − this = 入口段 + C exactly; the
// header's reading may be another forward's whose 全程 differs by several ms
// (prod 12-02: 福台 Hinet 全程 35 vs 福台 Seednet 27 on 百度云广州).
func lkOwnEndIn(e *leiKwanEntryNode, hr *lkHostRtt, forwardID int64, now time.Time) float64 {
	if e == nil || !e.Online || hr == nil || hr.rtt < lkHostSegVersion || forwardID <= 0 || now.Sub(time.UnixMilli(hr.reportedAt)) > hr.fresh {
		return -1
	}
	f := hr.forwards[forwardID]
	c, ok := lkFwdEndIn(f)
	if !ok {
		return -1
	}
	return math.Max(0, c.RttMs-f.Seg.Ms)
}

// pickLocked: the reading a 专线 shows (node 0 = any 利群入口): the one of
// the last pick while it is still there (no jumps between hosts / forwards),
// else the freshest 全程.
func (rt *lkLandRuntime) pickLocked(line, node int64, list []lkEndInCand) (lkEndInCand, bool) {
	key := lkStickyKey{line, node}
	cands := list
	if node > 0 {
		cands = nil
		for _, c := range list {
			if c.NodeID == node {
				cands = append(cands, c)
			}
		}
	}
	if len(cands) == 0 {
		delete(rt.sticky, key)
		return lkEndInCand{}, false
	}
	if prev, ok := rt.sticky[key]; ok {
		for _, c := range cands {
			if c.NodeID == prev[0] && c.ForwardID == prev[1] {
				return c, true
			}
		}
	}
	best := cands[0]
	for _, c := range cands[1:] {
		if c.AgeS < best.AgeS || c.AgeS == best.AgeS && (c.NodeID < best.NodeID || c.NodeID == best.NodeID && c.ForwardID < best.ForwardID) {
			best = c
		}
	}
	rt.sticky[key] = [2]int64{best.NodeID, best.ForwardID}
	return best, true
}

// lkEndInView: the 专线 header tag (admin list).
type lkEndInView struct {
	Ms        float64 `json:"ms"`
	TotalMs   float64 `json:"totalMs"`
	SegMs     float64 `json:"segMs"`
	NodeName  string  `json:"nodeName"`
	RuleName  string  `json:"ruleName,omitempty"`
	ForwardID int64   `json:"forwardId,omitempty"`
	Ingress   string  `json:"ingress,omitempty"` // 「腾讯云 · 广州」 label
	AgeS      int64   `json:"ageS"`
	Readings  int     `json:"readings"` // readings of this 专线 this minute
}

// endInLocked: the 专线 header's 端内 reading — the auto pick of the last pass
// while that pass is ≤ lkLandStale old (also 到落地's 端内, plan 359). Callers
// hold rt.mu.
func (rt *lkLandRuntime) endInLocked(line int64, now time.Time) (lkEndInCand, bool) {
	c, ok := rt.auto[line]
	if !ok || now.Sub(rt.tickAt) > lkLandStale {
		return lkEndInCand{}, false
	}
	return c, true
}

func (h *Handler) lkLineEndIn(lineID int64, admin bool, now time.Time) *lkEndInView {
	rt := &h.lkLand
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.init()
	c, ok := rt.endInLocked(lineID, now)
	if !ok {
		return nil
	}
	age := c.AgeS + int64(now.Sub(rt.tickAt).Seconds())
	v := &lkEndInView{Ms: lkRound(c.endIn()), TotalMs: lkRound(c.TotalMs), SegMs: lkRound(c.SegMs), NodeName: c.NodeName,
		AgeS: age, Readings: len(rt.endIn[lineID])}
	if admin {
		v.RuleName, v.ForwardID = c.RuleName, c.ForwardID
		v.Ingress = strings.Trim(lkIngressLabel(c.Ingress)+" · "+lkEndpointHost(c.Ingress), " ·")
	}
	return v
}

// lkEndInSamples: one 线路监测 sample a minute per 「利群专线端内」 line.
func (h *Handler) lkEndInSamples(now time.Time) {
	lines, err := h.repo.ListLineMonitorLines()
	if err != nil {
		h.lkLandErr("line monitor lines: %v", err)
		return
	}
	ts := now.Truncate(time.Minute).Unix()
	found := false
	for _, l := range lines {
		if l.Kind != model.LineKindLeiKwanEndIn || l.Paused == 1 {
			continue
		}
		found = true
		rt := &h.lkLand
		rt.mu.Lock()
		c, ok := rt.pickLocked(l.LeiKwanLineID, l.SourceNodeID, rt.endIn[l.LeiKwanLineID])
		rt.mu.Unlock()
		if !ok {
			why := "没有可用的利群入口读数"
			if l.SourceNodeID > 0 {
				why = "这台利群入口现在没有读数"
			}
			h.lineMonitorPassiveGap(l.ID, ts, why)
			continue
		}
		h.lineMonitorPassive(l.ID, ts, c)
	}
	if found {
		h.lineMonitorFlush(false)
	}
}

// RunLeiKwanLandPass runs one per-minute 利群 pass now (contract tests).
func (h *Handler) RunLeiKwanLandPass() { h.leiKwanLandTick(context.Background(), time.Now()) }
