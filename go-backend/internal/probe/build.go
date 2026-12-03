package probe

import (
	"sort"
	"time"

	"go-backend/internal/renewal"
)

// NodeInput is a shown node as the caller resolved it (hidden nodes are
// simply not passed in). Name is the probe display name.
type NodeInput struct {
	ID       int64
	Name     string
	Region   string
	Version  string
	LastSeen int64 // ms of the newest stored metric (fallback for 「最后在线」), 0 unknown
	// Plan 194: stored next due date (ms, 0 = none) + raw renewal cycle;
	// only the derived day count / cycle token are published.
	ExpiryTime   int64
	RenewalCycle string
	// Plan 378: price (cents, 0 = none) + currency code (CNY / USD) and
	// 「皇冠」; only the price, a currency sign and the flag are published.
	PriceCents    int64
	PriceCurrency string
	Crown         bool
	// SampleMaxAge: how old the newest sample may be to count as live data
	// (0 = 30 s). Plan 195: 救命版 machines report in batches → 45 s.
	SampleMaxAge time.Duration
}

// Sample is the newest agent report of a node, kept in memory (1 s reports).
type Sample struct {
	At      int64 // ms
	CPU     float64
	Mem     float64
	Disk    float64
	Load1   float64
	NetIn   int64
	NetOut  int64
	RxTotal int64
	TxTotal int64
	Uptime  int64
	TCP     int64
}

type BuildInput struct {
	Title     string
	LatencyOn bool
	Now       time.Time
	Nodes     []NodeInput
	Samples   map[int64]Sample
	Online    func(id int64) bool
	Edges     map[int64][]Edge // from node id → newest edges
	Key       func(id int64) string
	// Plan 189: admin groups in order (member ids may include hidden or
	// deleted nodes; only shown ones count) and the default mode.
	Groups    []GroupInput
	GroupMode string
	// ExpiryOn: publish 「剩余天数」 (plan 194 switch probe_expiry).
	ExpiryOn bool
}

// GroupInput is one admin-defined custom group.
type GroupInput struct {
	Name  string
	Nodes []int64
	// Plan 378: the admin's machine order (member ids; members missing here
	// follow in the shown order). Empty = no order published.
	Order []int64
	// Plan 378: 「默认打开分组」 (at most one group has it).
	Open bool
}

const (
	// A sample older than this is not shown as live data.
	sampleMaxAge = 30 * time.Second
	// At most this many latency rows per card.
	maxLatencyRows = 12
)

// BuildSnapshot is pure: same input, same output.
func BuildSnapshot(in BuildInput) Snapshot {
	now := in.Now.UnixMilli()
	shown := make(map[int64]int, len(in.Nodes))
	for i, n := range in.Nodes {
		shown[n.ID] = i
	}
	out := Snapshot{Title: in.Title, TS: now, LatencyOn: in.LatencyOn, Nodes: make([]Node, 0, len(in.Nodes))}
	for _, n := range in.Nodes {
		osName, arch := ParseOSArch(n.Version)
		node := Node{K: in.Key(n.ID), Name: n.Name, Region: CleanRegion(n.Region), OS: osName, Arch: arch, Seen: n.LastSeen}
		s, has := in.Samples[n.ID]
		if has && s.At > node.Seen {
			node.Seen = s.At
		}
		node.Online = in.Online != nil && in.Online(n.ID)
		if in.ExpiryOn {
			if days, cycle, ok := ExpiryDays(n.ExpiryTime, n.RenewalCycle, in.Now); ok {
				d := days
				node.Days, node.Cycle = &d, cycle
			}
		}
		if sign := currencySign(n.PriceCurrency); n.PriceCents > 0 && sign != "" {
			node.Price, node.Cur = n.PriceCents, sign
			if node.Cycle == "" {
				node.Cycle = renewal.NormalizeCycle(n.RenewalCycle)
			}
		}
		node.Crown = n.Crown
		maxAge := sampleMaxAge
		if n.SampleMaxAge > 0 {
			maxAge = n.SampleMaxAge
		}
		if node.Online && has && now-s.At <= maxAge.Milliseconds() {
			node.CPU = Round1(s.CPU)
			node.Mem = Round1(s.Mem)
			node.Disk = Round1(s.Disk)
			node.Load1 = float64(int64(s.Load1*100+0.5)) / 100
			node.NetIn, node.NetOut = nonNeg(s.NetIn), nonNeg(s.NetOut)
			node.TrafficIn, node.TrafficOut = nonNeg(s.RxTotal), nonNeg(s.TxTotal)
			node.Uptime, node.TCP = nonNeg(s.Uptime), nonNeg(s.TCP)
		}
		if in.LatencyOn {
			type ranked struct {
				idx int
				e   Edge
			}
			rows := make([]ranked, 0, len(in.Edges[n.ID]))
			for _, e := range in.Edges[n.ID] {
				idx, ok := shown[e.To]
				if !ok || e.To == n.ID {
					continue // hidden or unknown targets never appear
				}
				rows = append(rows, ranked{idx: idx, e: e})
			}
			sort.SliceStable(rows, func(i, j int) bool { return rows[i].idx < rows[j].idx })
			if len(rows) > maxLatencyRows {
				rows = rows[:maxLatencyRows]
			}
			for _, r := range rows {
				row := Latency{To: in.Key(r.e.To), OK: r.e.OK}
				if r.e.OK {
					row.MS = Round1(r.e.MS)
				}
				node.Latency = append(node.Latency, row)
			}
		}
		out.Nodes = append(out.Nodes, node)
	}
	applyGroups(&out, in.Groups, in.GroupMode, shown)
	return out
}

// applyGroups publishes the groups that still hold a shown node. Indexes are
// assigned after dropping the empty ones, so a hidden-only group leaves no
// gap and no trace.
func applyGroups(out *Snapshot, groups []GroupInput, mode string, shown map[int64]int) {
	for _, g := range groups {
		idx := len(out.Groups)
		used := false
		for _, id := range g.Nodes {
			pos, ok := shown[id]
			if !ok {
				continue // hidden or deleted
			}
			n := &out.Nodes[pos]
			if len(n.G) > 0 && n.G[len(n.G)-1] == idx {
				continue // duplicate member id
			}
			n.G = append(n.G, idx)
			used = true
		}
		if used {
			out.Groups = append(out.Groups, Group{Name: g.Name, O: groupOrder(g, shown)})
			if g.Open && out.GroupDefault == nil {
				d := idx
				out.GroupDefault = &d
			}
		}
	}
	if len(out.Groups) == 0 {
		return
	}
	out.GroupMode = GroupModeRegion
	if mode == GroupModeGroup {
		out.GroupMode = GroupModeGroup
	}
}

// groupOrder: positions in Snapshot.Nodes of the shown members, the admin's
// order first, then the remaining members in the shown order. nil when the
// group has no order.
func groupOrder(g GroupInput, shown map[int64]int) []int {
	if len(g.Order) == 0 {
		return nil
	}
	member := make(map[int64]bool, len(g.Nodes))
	for _, id := range g.Nodes {
		if _, ok := shown[id]; ok {
			member[id] = true
		}
	}
	out := make([]int, 0, len(member))
	done := make(map[int64]bool, len(member))
	for _, id := range g.Order {
		if member[id] && !done[id] {
			done[id] = true
			out = append(out, shown[id])
		}
	}
	if len(out) == 0 {
		return nil
	}
	rest := make([]int, 0, len(member)-len(out))
	for id := range member {
		if !done[id] {
			rest = append(rest, shown[id])
		}
	}
	sort.Ints(rest)
	return append(out, rest...)
}

// currencySign: the public sign of a stored currency code ("" = unknown).
func currencySign(code string) string {
	switch code {
	case "CNY":
		return "¥"
	case "USD":
		return "$"
	}
	return ""
}

func nonNeg(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}
