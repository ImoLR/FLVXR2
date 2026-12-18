package handler

// Plan 419 round 3: 「线路状态」, the second page of the Telegram Mini App.
//
// POST|GET /api/v1/tg/lines — the caller's OWN lines (forwards) as chains
// 入口 → 中转 → 落地 (a panel landing node, or the user's own target shown as
// 「自有落地 host:port」) with each hop's state and the hop latency the panel
// already keeps (the 60 s path-latency rounds; 出口 → 落地 from the same
// round's 「规则最优」 exit → target numbers, plan 427), plus the entry / landing
// servers those lines use: online, CPU, 内存 and current speed from the
// agents' latest reports (memory) and the 落地 monitor. Nothing is probed;
// the page asks again only while it is visible.
// Round 4: each server also carries the whole-machine 连接 / 整机兜底 the
// 监控 page shows (plan 118 / 211: the agent's machine metric, Custom's
// status for a shared server — both already in memory), as a normal user
// sees it there: the count, the cap while 整机兜底 is on, and whether it is
// refusing new connections. No TIME_WAIT / breakdown (admin detail).
//
// POST /api/v1/tg/lines/diagnose {id} — the EXISTING per-forward diagnose
// (same owner check as /forward/diagnose, same work items and timeouts),
// run on demand only: one run at a time per user and at most once per 10 s
// per line. The answer is mapped onto the chain (each hop reached or not,
// ms per link) with one plain sentence; raw probe messages / addresses are
// never returned (only the user's own target appears, as on the rule).

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/probe"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

const (
	tgLinesRefreshMs = 5000             // the page's refresh while visible
	tgDiagLineGap    = 10 * time.Second // per user and line
	tgSampleFresh    = 30 * time.Second // an agent report older than this = no numbers
	tgLinkSlowMs     = 500.0            // a link this slow (or lossy) = 🟡
	tgExitInx        = math.MinInt64    // the exits' stage (never a hop inx)
)

// Hop / link / line states.
const (
	tgOK      = "ok"
	tgWarn    = "warn"
	tgDown    = "down"
	tgUnknown = "unknown"
	tgPaused  = "paused"
)

type tgLineNodeView struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type tgLineHop struct {
	Role   string           `json:"role"`           // entry | relay | landing
	Kind   string           `json:"kind,omitempty"` // landing: panel | own
	Name   string           `json:"name"`           // landing name (own: 「自有落地 host:port」)
	Sub    string           `json:"sub,omitempty"`  // panel landing: the node's name
	Nodes  []tgLineNodeView `json:"nodes"`
	Status string           `json:"status"`
	Server int              `json:"server"` // index into servers (landing), -1 = none
}

type tgLineLink struct {
	Status string   `json:"status"`
	MS     *float64 `json:"ms,omitempty"`
	Loss   *float64 `json:"loss,omitempty"` // 诊断 only
}

type tgLine struct {
	ID     int64        `json:"id"`
	Name   string       `json:"name"`
	State  string       `json:"state"` // running | paused | abnormal
	Status string       `json:"status"`
	MS     *float64     `json:"ms,omitempty"` // the whole path, only when every link is known
	Note   string       `json:"note,omitempty"`
	Hops   []tgLineHop  `json:"hops"`
	Links  []tgLineLink `json:"links"`
	Diag   bool         `json:"diag"`
	// 诊断 answers only.
	Diagnosed bool  `json:"diagnosed,omitempty"`
	At        int64 `json:"at,omitempty"`
}

type tgLineServer struct {
	Key    string   `json:"key"`
	Name   string   `json:"name"`
	Role   string   `json:"role"` // entry | landing | both
	Online bool     `json:"online"`
	CPU    *float64 `json:"cpu"`
	Mem    *float64 `json:"mem"`
	Rx     *float64 `json:"rx"` // bytes/s in (↓)
	Tx     *float64 `json:"tx"` // bytes/s out (↑)
	// Round 4: whole machine (every user), nil = unknown; the 整机兜底 cap
	// (nil = none / off) and whether the cap refuses new connections now.
	Conns    *int64 `json:"conns"`
	ConnCap  *int64 `json:"connCap"`
	ConnFull bool   `json:"connFull,omitempty"`
	// where the 连接 come from (never sent): an FLVX node, or a shared
	// landing server's Custom status.
	nodeID   int64
	sharedID int64
}

type tgLinesView struct {
	GeneratedAt int64          `json:"generatedAt"`
	RefreshMs   int            `json:"refreshMs"`
	Lines       []tgLine       `json:"lines"`
	Servers     []tgLineServer `json:"servers"`
	// Round 4b: 「我的节点」 — every landing node of the caller (an admin: his
	// own), in the 落地 monitor's order (server, then id).
	Nodes []tgMyNode `json:"nodes"`
}

// tgMyNode: one of the caller's landing nodes as the panel sees it (round
// 4b). Status / reason from existing data only (server online, the shared
// Core, the node's own state); usage from the 落地 monitor (client
// connections, online IPs, rate); 本期流量 = the numbers 我的状态 shows.
type tgMyNode struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"` // label: SS2022 / VLESS Reality / AnyTLS …
	// RelayOnly 「仅中转」: a mainland client cannot connect directly (plan
	// 149 「禁止大陆直连」 covers the node).
	RelayOnly bool   `json:"relayOnly,omitempty"`
	Server    int    `json:"server"`           // index into servers
	Status    string `json:"status"`           // ok | warn | down | paused | unknown
	Reason    string `json:"reason,omitempty"` // one plain reason, "" = 正常
	// Usage (online servers only): 入站 = live client connections (nil = the
	// runtime does not report them), online IPs (nil = unknown), ↑+↓ bytes/s.
	InUse     bool     `json:"inUse"`
	Conns     *int     `json:"conns,omitempty"`
	OnlineIPs *int     `json:"onlineIps,omitempty"`
	Rate      *float64 `json:"rate,omitempty"`
	Used      int64    `json:"used"`  // 本期已用 (billed in + out)
	Limit     int64    `json:"limit"` // 0 = 不限
}

// tgLineStage: one hop before the landing — its nodes (ids kept here only).
type tgLineStage struct {
	role  string
	inx   int64
	nodes []repo.TGLineNode
}

// tgLinesCtx: what one /tg/lines answer reads once and every line shares.
type tgLinesCtx struct {
	uid      int64
	data     repo.TGLineData
	byTunnel map[int64][]repo.TGLineNode
	ports    map[int64][]repo.TGLineNode
	edges    map[[2]int64]probe.Edge
	samples  map[int64]probe.Sample
	landing  map[int64]landingMonitorServerView // landing server id → view
	lnodes   map[int64]landingMonitorNodeView   // landing node id → view
	// Round 4b: the snapshot's servers (by id) and the caller's own nodes on
	// them, in the snapshot's order (server, then id).
	lservers map[int64]*model.LandingServer
	own      []model.LandingNode
	servers  []tgLineServer
	srvIndex map[string]int
	now      time.Time
	// Plan 427: the 规则最优 exit → target numbers of the same round (memory).
	rb tgRuleBest
}

func (h *Handler) tgLinesCtxOf(u *model.User, now time.Time) (*tgLinesCtx, error) {
	data, err := h.repo.TGLineRows(u.ID)
	if err != nil {
		return nil, err
	}
	c := &tgLinesCtx{uid: u.ID, data: data, now: now, byTunnel: map[int64][]repo.TGLineNode{}, ports: map[int64][]repo.TGLineNode{},
		edges: map[[2]int64]probe.Edge{}, samples: map[int64]probe.Sample{}, landing: map[int64]landingMonitorServerView{},
		lnodes: map[int64]landingMonitorNodeView{}, lservers: map[int64]*model.LandingServer{}, srvIndex: map[string]int{}}
	for _, n := range data.Chain {
		c.byTunnel[n.TunnelID] = append(c.byTunnel[n.TunnelID], n)
	}
	for _, n := range data.Ports {
		c.ports[n.ForwardID] = append(c.ports[n.ForwardID], n)
	}
	// Landing servers / nodes: the 落地 page's own monitor of the user's
	// nodes (an admin: his own nodes only), as 我的状态 reads it — for the
	// lines' landings and (round 4b) 「我的节点」, so read even without lines.
	// Chain-only exits (plan 108, admin snapshot only) are never 我的节点.
	// A user without such lines and without nodes skips it (one probe).
	admin := u.RoleID == 0
	need := len(data.Landings) > 0
	if !need {
		if need, err = h.repo.TGUserHasLandingNode(u.ID); err != nil {
			return nil, err
		}
	}
	var snap *repo.LandingMonitorData
	if need {
		snap, _ = h.repo.LandingMonitorSnapshot(u.ID, admin, now) // unreadable = no landing state, as before
	}
	if snap != nil {
		for i := range snap.Servers {
			c.lservers[snap.Servers[i].ID] = &snap.Servers[i]
		}
		own := make([]model.LandingNode, 0, 8)
		for _, n := range snap.Nodes {
			if s := c.lservers[n.LandingServerID]; n.UserID == u.ID && s != nil && !s.ChainOnly {
				own = append(own, n)
			}
		}
		c.own = own
		if admin {
			snap.Nodes = own
		}
		view := buildLandingMonitorView(snap, false, h.landingRateTracker(), now, h.sharedHealth())
		for _, s := range view.Servers {
			c.landing[s.ID] = s
			for _, n := range s.Nodes {
				c.lnodes[n.ID] = n
			}
		}
	}
	if len(data.Forwards) == 0 && len(c.own) == 0 {
		return c, nil
	}
	// The panel's own memory: path-latency edges (60 s rounds, lines only)
	// and the agents' latest reports. Read once, under their locks, no copies
	// kept.
	p := h.probeInit()
	if len(data.Forwards) > 0 {
		for _, list := range p.latency.Latest(now, pathLatencyMaxAge) {
			for _, e := range list {
				c.edges[[2]int64{e.From, e.To}] = e
			}
		}
		c.rb = h.tgRuleBestOf(data.Forwards)
	}
	want := map[int64]bool{}
	for _, n := range data.Ports {
		want[n.NodeID] = true
	}
	for _, n := range data.Chain {
		if n.ChainType == "1" {
			want[n.NodeID] = true
		}
	}
	for _, l := range data.Landings {
		if l.ServerNodeID > 0 {
			want[l.ServerNodeID] = true
		}
	}
	for _, n := range c.own {
		if s := c.lservers[n.LandingServerID]; s.NodeID > 0 {
			want[s.NodeID] = true
		}
	}
	p.samplesMu.RLock()
	for id := range want {
		if s, ok := p.samples[id]; ok {
			c.samples[id] = s
		}
	}
	p.samplesMu.RUnlock()
	return c, nil
}

// sampleOf: the node's fresh agent report.
func (c *tgLinesCtx) sampleOf(nodeID int64) (probe.Sample, bool) {
	s, ok := c.samples[nodeID]
	if !ok || s.At <= 0 || c.now.UnixMilli()-s.At > tgSampleFresh.Milliseconds() {
		return probe.Sample{}, false
	}
	return s, true
}

func f64(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	v = math.Round(v*10) / 10
	return &v
}

// server: the card of an FLVX node (entries, native landing servers).
func (c *tgLinesCtx) nodeServer(nodeID int64, name, role string, online bool) int {
	key := "n" + strconv.FormatInt(nodeID, 10)
	if i, ok := c.srvIndex[key]; ok {
		if c.servers[i].Role != role {
			c.servers[i].Role = "both"
		}
		return i
	}
	// Online = the panel's node state (as the chain shows it); the numbers
	// only from a fresh agent report.
	s := tgLineServer{Key: key, Name: name, Role: role, Online: online, nodeID: nodeID}
	if smp, ok := c.sampleOf(nodeID); ok && online {
		s.CPU, s.Mem = f64(smp.CPU), f64(smp.Mem)
		s.Rx, s.Tx = f64(float64(smp.NetIn)), f64(float64(smp.NetOut))
	}
	c.servers = append(c.servers, s)
	c.srvIndex[key] = len(c.servers) - 1
	return len(c.servers) - 1
}

// landingServer: a 落地 server card (native → its node's report; shared →
// the 落地 monitor's online + rate, no CPU / 内存).
func (c *tgLinesCtx) landingServer(l repo.TGLineLanding) int {
	view, seen := c.landing[l.ServerID]
	if l.ServerNodeID > 0 {
		online := seen && view.Online
		if !seen {
			_, online = c.sampleOf(l.ServerNodeID)
		}
		return c.nodeServer(l.ServerNodeID, l.ServerName, "landing", online)
	}
	key := "l" + strconv.FormatInt(l.ServerID, 10)
	if i, ok := c.srvIndex[key]; ok {
		return i
	}
	s := tgLineServer{Key: key, Name: l.ServerName, Role: "landing", Online: seen && view.Online, sharedID: l.ServerID}
	if seen && view.Online {
		if view.UpRate != nil {
			s.Rx = f64(*view.UpRate)
		}
		if view.DownRate != nil {
			s.Tx = f64(*view.DownRate)
		}
	}
	c.servers = append(c.servers, s)
	c.srvIndex[key] = len(c.servers) - 1
	return len(c.servers) - 1
}

func nodeState(n repo.TGLineNode) string {
	if n.Status == 1 {
		return tgOK
	}
	return tgDown
}

// stagesOf: entry stage (the rule's listening entries, else the tunnel's) →
// relay hops by inx → exits (type 2 tunnels; shown as 中转 too).
func (c *tgLinesCtx) stagesOf(f repo.TGLineForward) []tgLineStage {
	chain := c.byTunnel[f.TunnelID]
	entry := tgLineStage{role: "entry"}
	if ps := c.ports[f.ID]; len(ps) > 0 {
		entry.nodes = append(entry.nodes, ps...)
	} else {
		for _, n := range chain {
			if n.ChainType == "1" {
				entry.nodes = append(entry.nodes, n)
			}
		}
	}
	stages := []tgLineStage{entry}
	if f.TunnelType != 2 {
		return stages
	}
	byInx := map[int64]int{}
	for _, n := range chain {
		if n.ChainType != "2" {
			continue
		}
		i, ok := byInx[n.Inx]
		if !ok {
			stages = append(stages, tgLineStage{role: "relay", inx: n.Inx})
			i = len(stages) - 1
			byInx[n.Inx] = i
		}
		stages[i].nodes = append(stages[i].nodes, n)
	}
	exits := tgLineStage{role: "relay", inx: tgExitInx}
	for _, n := range chain {
		if n.ChainType == "3" {
			exits.nodes = append(exits.nodes, n)
		}
	}
	if len(exits.nodes) > 0 {
		stages = append(stages, exits)
	}
	return stages
}

// landingHop: the last hop (panel landing node or the user's own target).
// A landing node of somebody else (never expected) shows no address.
func (c *tgLinesCtx) landingHop(f repo.TGLineForward) (tgLineHop, int64) {
	if l, ok := c.data.Landings[f.LandingNodeID]; ok && f.LandingNodeID > 0 {
		if l.UserID != c.uid {
			return tgLineHop{Role: "landing", Kind: "panel", Name: "落地", Status: tgUnknown, Server: -1,
				Nodes: []tgLineNodeView{{Name: "落地", Status: tgUnknown}}}, 0
		}
		hop := tgLineHop{Role: "landing", Kind: "panel", Name: l.ServerName, Sub: l.Name, Server: c.landingServer(l)}
		// The 落地 page's own reading: server online + the node's display
		// status (active = ok, 等待同步 = unknown, anything else = down).
		st := tgUnknown
		if view, seen := c.landing[l.ServerID]; seen {
			ns := l.Status
			if nv, ok := c.lnodes[l.ID]; ok {
				ns = nv.Status
			}
			switch {
			case !view.Online:
				st = tgDown
			case ns == "active":
				st = tgOK
			case ns == "pending":
				st = tgUnknown
			default:
				st = tgDown
			}
		} else if l.ServerNodeID > 0 {
			if _, fresh := c.sampleOf(l.ServerNodeID); fresh && l.Status == "active" {
				st = tgOK
			}
		}
		hop.Status = st
		hop.Nodes = []tgLineNodeView{{Name: l.Name, Status: st}}
		return hop, l.ServerNodeID
	}
	target := strings.TrimSpace(f.RemoteAddr)
	if up, ok := c.data.ChainUps[f.ID]; ok {
		target = joinHostPort(up.Host, up.Port)
	}
	if parts := strings.Split(target, ","); len(parts) > 1 {
		target = strings.TrimSpace(parts[0]) + " 等 " + strconv.Itoa(len(parts)) + " 个"
	}
	name := ownLandingPrefix + target
	return tgLineHop{Role: "landing", Kind: "own", Name: name, Status: tgUnknown, Server: -1,
		Nodes: []tgLineNodeView{{Name: name, Status: tgUnknown}}}, 0
}

func joinHostPort(host string, port int) string {
	host = strings.TrimSpace(host)
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return host + ":" + strconv.Itoa(port)
}

// linkFromEdges: the panel's latest node→node measurements between two
// stages (best of the pairs it has).
func (c *tgLinesCtx) linkFromEdges(from, to []int64) tgLineLink {
	known, best := false, math.Inf(1)
	for _, a := range from {
		for _, b := range to {
			e, ok := c.edges[[2]int64{a, b}]
			if !ok {
				continue
			}
			known = true
			if e.OK && e.MS >= 0 && e.MS < best {
				best = e.MS
			}
		}
	}
	switch {
	case !known:
		return tgLineLink{Status: tgUnknown}
	case math.IsInf(best, 1):
		return tgLineLink{Status: tgDown}
	case best >= tgLinkSlowMs:
		return tgLineLink{Status: tgWarn, MS: f64(best)}
	}
	return tgLineLink{Status: tgOK, MS: f64(best)}
}

func stageNodeIDs(s tgLineStage) []int64 {
	out := make([]int64, 0, len(s.nodes))
	for _, n := range s.nodes {
		out = append(out, n.NodeID)
	}
	return out
}

func hopRoleName(role string) string {
	switch role {
	case "entry":
		return "入口"
	case "relay":
		return "中转"
	}
	return "落地"
}

// stageStatus: every node ok → ok, some down → warn, all down → down.
func stageStatus(nodes []tgLineNodeView) string {
	if len(nodes) == 0 {
		return tgUnknown
	}
	ok, down, unknown := 0, 0, 0
	for _, n := range nodes {
		switch n.Status {
		case tgOK:
			ok++
		case tgDown:
			down++
		default:
			unknown++
		}
	}
	switch {
	case down == len(nodes):
		return tgDown
	case down > 0:
		return tgWarn
	case ok > 0:
		return tgOK
	}
	return tgUnknown
}

func joinNames(nodes []tgLineNodeView, status string) string {
	names := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if status == "" || n.Status == status {
			names = append(names, n.Name)
		}
	}
	return strings.Join(names, " / ")
}

// lineOf builds one line from the panel's data (no probe).
func (c *tgLinesCtx) lineOf(f repo.TGLineForward) (tgLine, []tgLineStage) {
	line := tgLine{ID: f.ID, Name: f.Name, State: "running", Diag: true}
	stages := c.stagesOf(f)
	for _, s := range stages {
		hop := tgLineHop{Role: s.role, Server: -1}
		for _, n := range s.nodes {
			name := strings.TrimSpace(n.Name)
			if name == "" {
				name = hopRoleName(s.role)
			}
			hop.Nodes = append(hop.Nodes, tgLineNodeView{Name: name, Status: nodeState(n)})
			if s.role == "entry" {
				c.nodeServer(n.NodeID, name, "entry", n.Status == 1)
			}
		}
		hop.Name = joinNames(hop.Nodes, "")
		hop.Status = stageStatus(hop.Nodes)
		line.Hops = append(line.Hops, hop)
	}
	land, landNode := c.landingHop(f)
	line.Hops = append(line.Hops, land)
	for i := 0; i+1 < len(stages); i++ {
		line.Links = append(line.Links, c.linkFromEdges(stageNodeIDs(stages[i]), stageNodeIDs(stages[i+1])))
	}
	// 出口 → 落地 (plan 427): the 规则最优 numbers of the round (the exit the
	// rule uses → its target); else, as before, an edge of the latency book
	// to the landing server's node when one happens to exist.
	last, ok := c.exitTargetLink(f, stageNodeIDs(stages[0]))
	if !ok {
		last = tgLineLink{Status: tgUnknown}
		if landNode > 0 && len(stages) > 0 {
			last = c.linkFromEdges(stageNodeIDs(stages[len(stages)-1]), []int64{landNode})
		}
	}
	line.Links = append(line.Links, last)
	switch {
	case f.Status == 0:
		line.State, line.Status, line.Diag = "paused", tgPaused, false
		line.Note = "已暂停"
		return line, stages
	case f.Status != 1:
		line.State, line.Status = "abnormal", tgDown
		line.Note = "规则异常，请联系管理员"
		return line, stages
	case f.TunnelStatus != 1:
		line.Status, line.Note = tgDown, "线路已停用，请联系管理员"
		return line, stages
	}
	line.Status, line.Note = summarize(line.Hops, line.Links, false)
	line.MS = totalMS(line.Links)
	return line, stages
}

// totalMS: the sum of the links, only when every link has a number.
func totalMS(links []tgLineLink) *float64 {
	if len(links) == 0 {
		return nil
	}
	sum := 0.0
	for _, l := range links {
		if l.MS == nil {
			return nil
		}
		sum += *l.MS
	}
	return f64(sum)
}

// summarize: the line's state and one plain sentence (none when fine).
func summarize(hops []tgLineHop, links []tgLineLink, diagnosed bool) (string, string) {
	status := tgOK
	note := ""
	worse := func(s, n string) {
		rank := map[string]int{tgOK: 0, tgUnknown: 0, tgWarn: 1, tgDown: 2}
		if rank[s] > rank[status] {
			status, note = s, n
		}
	}
	for i, hop := range hops {
		label := hopRoleName(hop.Role)
		switch hop.Status {
		case tgDown:
			if hop.Role == "landing" {
				if diagnosed {
					worse(tgDown, "落地 "+landingShort(hop)+" 连不上")
				} else {
					worse(tgDown, "落地 "+landingShort(hop)+" 离线")
				}
			} else if i == 0 || !diagnosed {
				worse(tgDown, label+" "+hop.Name+" 离线")
			} else {
				worse(tgDown, label+" "+hop.Name+" 连不上")
			}
		case tgWarn:
			if !diagnosed || i == 0 {
				worse(tgWarn, label+" "+joinNames(hop.Nodes, tgDown)+" 离线，其余正常")
			}
		}
	}
	for i, l := range links {
		if i+1 >= len(hops) {
			break
		}
		from, to := hops[i], hops[i+1]
		switch l.Status {
		case tgDown:
			if to.Role == "landing" {
				worse(tgDown, "落地 "+landingShort(to)+" 连不上")
			} else {
				worse(tgDown, hopRoleName(to.Role)+" "+to.Name+" 连不上")
			}
		case tgWarn:
			switch {
			case l.Loss != nil && *l.Loss > 0 && l.MS != nil:
				worse(tgWarn, "有丢包，可能会卡")
			case l.MS != nil && *l.MS >= tgLinkSlowMs:
				worse(tgWarn, hopRoleName(from.Role)+" → "+hopRoleName(to.Role)+" 较慢")
			default:
				worse(tgWarn, "部分线路不通，其余正常")
			}
		}
	}
	if status == tgOK {
		if diagnosed {
			note = "线路正常"
		} else {
			note = ""
		}
	}
	return status, note
}

// landingShort: the landing in a sentence (own target without 「自有落地」).
func landingShort(hop tgLineHop) string {
	return strings.TrimPrefix(hop.Name, ownLandingPrefix)
}

const ownLandingPrefix = "自有落地 "

// tgLinesOf: the whole page answer.
func (h *Handler) tgLinesOf(u *model.User, now time.Time) (tgLinesView, error) {
	v := tgLinesView{GeneratedAt: now.UnixMilli(), RefreshMs: tgLinesRefreshMs, Lines: []tgLine{}, Servers: []tgLineServer{}, Nodes: []tgMyNode{}}
	c, err := h.tgLinesCtxOf(u, now)
	if err != nil {
		return v, err
	}
	for _, f := range c.data.Forwards {
		line, _ := c.lineOf(f)
		v.Lines = append(v.Lines, line)
	}
	if len(c.own) > 0 {
		v.Nodes, err = h.tgMyNodes(c)
		if err != nil {
			return v, err
		}
	}
	if c.servers != nil {
		v.Servers = c.servers
	}
	for i := range v.Servers {
		h.tgServerConns(&v.Servers[i], now)
	}
	return v, nil
}

// tgServerConns: the 监控 page's 整机连接 / 整机兜底 of an online server
// (memory only: the agent's latest machine metric, ≤ 30 s, or the shared
// server's Custom status, ≤ 3 min; older = unknown).
func (h *Handler) tgServerConns(s *tgLineServer, now time.Time) {
	if !s.Online {
		return
	}
	switch {
	case s.nodeID > 0:
		tgApplyMachine(s, h.machineView(s.nodeID, false))
	case s.sharedID > 0:
		tgApplyMachine(s, h.sharedMachineView(s.sharedID, false, now))
	}
}

// tgApplyMachine: what the 监控 chip shows a normal user (MachineValue):
// total, the cap only while 整机兜底 is on, blocking = full.
func tgApplyMachine(s *tgLineServer, m *ws.MachineView) {
	if m == nil || m.Conns == nil {
		return
	}
	total := m.Conns.Total
	s.Conns = &total
	if p := m.Protect; p != nil {
		if p.Enabled && p.MaxTotal != nil && *p.MaxTotal > 0 {
			limit := *p.MaxTotal
			s.ConnCap = &limit
		}
		s.ConnFull = p.Blocking
	}
}

// tgLinesUser: the caller (JWT) as a user row.
func (h *Handler) tgLinesUser(w http.ResponseWriter, r *http.Request) (*model.User, bool) {
	callerID, _, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return nil, false
	}
	u, err := h.repo.GetUserByID(callerID)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取用户失败"))
		return nil, false
	}
	if u == nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return nil, false
	}
	return u, true
}

// tgLines: POST (or GET) /api/v1/tg/lines.
func (h *Handler) tgLines(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	u, ok := h.tgLinesUser(w, r)
	if !ok {
		return
	}
	v, err := h.tgLinesOf(u, time.Now())
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取线路失败"))
		return
	}
	response.WriteJSON(w, response.OK(v))
}

var errTGDiagBusy = errors.New("上一次诊断还没结束，请稍候")

// tgLineDiagnose: POST /api/v1/tg/lines/diagnose {id}.
func (h *Handler) tgLineDiagnose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	id := asInt64FromBodyKey(r, w, "id")
	if id <= 0 {
		return
	}
	u, ok := h.tgLinesUser(w, r)
	if !ok {
		return
	}
	line, err := h.tgDiagnoseLine(r.Context(), u, id)
	if err != nil {
		if errors.Is(err, errForwardNotFound) {
			response.WriteJSON(w, response.ErrDefault("线路不存在"))
			return
		}
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(line))
}

// tgDiagnoseLine runs the forward's existing diagnose and maps it onto the
// line. Only the caller's own lines (the page lists nothing else; an admin
// too: his own rules here, everything else stays on the full panel).
func (h *Handler) tgDiagnoseLine(ctx context.Context, u *model.User, id int64) (tgLine, error) {
	now := time.Now()
	fwd, err := h.ensureForwardAccessByActor(u.ID, 1, id) // owner only, like a user
	if err != nil {
		return tgLine{}, err
	}
	if fwd.Status != 1 {
		return tgLine{}, errors.New("线路已暂停，不用诊断")
	}
	key := "tgdiag:" + strconv.FormatInt(u.ID, 10) + ":" + strconv.FormatInt(id, 10)
	if _, busy := h.tgDiag.LoadOrStore(u.ID, struct{}{}); busy {
		return tgLine{}, errTGDiagBusy
	}
	defer h.tgDiag.Delete(u.ID)
	if !h.lkThrottle.allow(key, now, tgDiagLineGap) {
		return tgLine{}, errors.New("诊断太频繁，请 10 秒后再试")
	}
	c, err := h.tgLinesCtxOf(u, now)
	if err != nil {
		return tgLine{}, err
	}
	var f *repo.TGLineForward
	for i := range c.data.Forwards {
		if c.data.Forwards[i].ID == id {
			f = &c.data.Forwards[i]
		}
	}
	if f == nil {
		return tgLine{}, errForwardNotFound
	}
	line, stages := c.lineOf(*f)
	_, items, err := h.prepareForwardDiagnosis(fwd)
	if err != nil {
		return tgLine{}, err
	}
	items = tgKeepEntries(items, stages)
	rctx, cancel := context.WithTimeout(ctx, diagnosisRequestTimeout)
	defer cancel()
	results := h.runDiagnosisWorkItems(rctx, items, nil)
	return tgApplyDiagnosis(line, stages, f.TunnelType, items, results, time.Now()), nil
}

// tgKeepEntries: probe from the rule's own entries only (the tunnel may
// have more entries than the rule listens on).
func tgKeepEntries(items []diagnosisWorkItem, stages []tgLineStage) []diagnosisWorkItem {
	if len(stages) == 0 || len(stages[0].nodes) == 0 {
		return items
	}
	own := map[int64]bool{}
	for _, n := range stages[0].nodes {
		own[n.NodeID] = true
	}
	out := items[:0:0]
	for _, it := range items {
		if asInt(it.metadata["fromChainType"], 0) == 1 && !own[it.fromNodeID] {
			continue
		}
		out = append(out, it)
	}
	return out
}

// tgLinkIndex: which link of the chain a work item tests.
func tgLinkIndex(it diagnosisWorkItem, stages []tgLineStage, tunnelType int) int {
	last := len(stages) // links = stages (the last one ends at the landing)
	switch asInt(it.metadata["fromChainType"], 0) {
	case 1:
		if tunnelType == 2 {
			return 0
		}
		return last - 1
	case 2:
		inx := asInt64(it.metadata["fromInx"], -1)
		for i, s := range stages {
			if s.role == "relay" && s.inx == inx {
				return i
			}
		}
	case 3:
		return last - 1
	}
	return -1
}

type tgLinkAcc struct {
	n, ok, timeout int
	best, loss     float64
	reached        map[int64]bool // stage nodes reached (by toNode)
	udp            bool
}

// tgApplyDiagnosis: each link = its items (all ok → ok, some → warn, none
// → down; a lossy or very slow best = warn); each later hop = whether the
// link into it worked; one plain sentence.
func tgApplyDiagnosis(line tgLine, stages []tgLineStage, tunnelType int, items []diagnosisWorkItem, results []map[string]interface{}, now time.Time) tgLine {
	acc := make([]tgLinkAcc, len(line.Links))
	for i := range acc {
		acc[i].best = math.Inf(1)
		acc[i].reached = map[int64]bool{}
	}
	for i, it := range items {
		li := tgLinkIndex(it, stages, tunnelType)
		if li < 0 || li >= len(acc) || i >= len(results) || results[i] == nil {
			continue
		}
		if _, udp := it.metadata["chainUdpOnly"]; udp {
			acc[li].udp = true
			continue
		}
		res := results[i]
		a := &acc[li]
		a.n++
		if asBool(res["success"], false) {
			a.ok++
			if ms := asFloat(res["averageTime"], -1); ms >= 0 && ms < a.best {
				a.best = ms
				a.loss = asFloat(res["packetLoss"], 0)
			}
			if it.hasChainHop {
				a.reached[it.toNode.NodeID] = true
			}
		} else if strings.Contains(asString(res["message"]), "超时") {
			a.timeout++
		}
	}
	links := make([]tgLineLink, len(acc))
	allTimeout := true
	for i, a := range acc {
		switch {
		case a.n == 0:
			links[i] = tgLineLink{Status: tgUnknown}
			continue
		case a.ok == 0:
			links[i] = tgLineLink{Status: tgDown}
		default:
			l := tgLineLink{Status: tgOK, MS: f64(a.best), Loss: f64(a.loss)}
			if a.ok < a.n || a.loss > 0 || a.best >= tgLinkSlowMs {
				l.Status = tgWarn
			}
			links[i] = l
		}
		if a.timeout < a.n {
			allTimeout = false
		}
	}
	line.Links = links
	// Later hops: reached or not (a stage's own nodes by the hop probes).
	for k := 1; k < len(line.Hops); k++ {
		in := links[k-1]
		hop := &line.Hops[k]
		if hop.Role == "landing" || in.Status == tgUnknown {
			if in.Status != tgUnknown {
				hop.Status = map[string]string{tgOK: tgOK, tgWarn: tgOK, tgDown: tgDown}[in.Status]
				if in.Status == tgWarn && acc[k-1].ok < acc[k-1].n {
					hop.Status = tgWarn
				}
				for j := range hop.Nodes {
					hop.Nodes[j].Status = hop.Status
				}
			}
			continue
		}
		if k < len(stages) {
			for j := range hop.Nodes {
				if acc[k-1].reached[stages[k].nodes[j].NodeID] {
					hop.Nodes[j].Status = tgOK
				} else {
					hop.Nodes[j].Status = tgDown
				}
			}
			hop.Status = stageStatus(hop.Nodes)
		}
	}
	line.Status, line.Note = summarize(line.Hops, line.Links, true)
	if line.Status != tgOK && allTimeout && len(items) > 0 {
		line.Status, line.Note = tgUnknown, "诊断超时，请稍后再试"
	}
	line.MS = totalMS(line.Links)
	if line.Status == tgOK && line.MS != nil {
		line.Note = fmt.Sprintf("线路正常 · 共 %.0f ms", *line.MS)
	}
	line.Diagnosed, line.At = true, now.UnixMilli()
	return line
}
