package handler

// Plan 419: the 「流量」 part of 我的状态 (/tg) and of the bot's /me — one
// builder for both. Numbers are the ones the panel already shows the user:
//   - 入口服务器 / 落地服务器 = the 主页 「服务器流量」 rows (UserServerTraffic:
//     本期已用 / 限额 exactly as enforcement counts them, 流量池);
//   - 节点 = 我的节点 (the user's own landing nodes): 本期已用 = billed in+out,
//     the node's own limit (0 = 不限) — read from the 落地 monitor snapshot the
//     status call already loads (user scoped: only his own nodes).
// No new counters, no probes, nothing cached.

import (
	"sort"
	"strings"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

type tgTrafficNode struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Used  int64  `json:"used"`  // 本期已用 (billed in + out)
	Limit int64  `json:"limit"` // 0 = 不限
}

type tgTrafficRow struct {
	Kind      string `json:"kind"` // quota key: node | landing
	RefID     int64  `json:"refId"`
	Name      string `json:"name"`
	Entry     bool   `json:"entry,omitempty"`
	Landing   bool   `json:"landing,omitempty"`
	Used      int64  `json:"used"`  // 本期已用
	Limit     int64  `json:"limit"` // 0 = 不限
	Exhausted bool   `json:"exhausted,omitempty"`
	// The 共享流量池 the server is in (limit 0 = 不限).
	PoolName   string `json:"poolName,omitempty"`
	PoolLimit  int64  `json:"poolLimit,omitempty"`
	PoolUsed   int64  `json:"poolUsed,omitempty"`
	PoolPaused bool   `json:"poolPaused,omitempty"`
	// 落地 rows: the user's nodes there (我的节点), most used first.
	Nodes []tgTrafficNode `json:"nodes,omitempty"`
}

type tgTraffic struct {
	PeriodStart string         `json:"periodStart"` // YYYY-MM-DD, "" = never resets
	NextReset   string         `json:"nextReset"`   // YYYY-MM-DD, "" = never resets
	Entries     []tgTrafficRow `json:"entries"`     // 入口服务器, most used first
	Landings    []tgTrafficRow `json:"landings"`    // 落地服务器 (+ nodes), most used first
	NodeCount   int            `json:"nodeCount"`
	// Granted servers left out because they are 不限 and unused this period
	// (and hold none of his nodes): nothing to read there.
	HiddenEntries  int `json:"hiddenEntries,omitempty"`
	HiddenLandings int `json:"hiddenLandings,omitempty"`
}

type tgQuotaKey struct {
	kind string
	ref  int64
}

func sortTrafficNodes(nodes []tgTrafficNode) []tgTrafficNode {
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].Used != nodes[j].Used {
			return nodes[i].Used > nodes[j].Used
		}
		if c := strings.Compare(nodes[i].Name, nodes[j].Name); c != 0 {
			return c < 0
		}
		return nodes[i].ID < nodes[j].ID
	})
	return nodes
}

func sortTrafficRows(rows []tgTrafficRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Used != rows[j].Used {
			return rows[i].Used > rows[j].Used
		}
		return rows[i].Name < rows[j].Name
	})
}

// tgTrafficOf builds the 流量 part for one user. data = the user-scoped 落地
// monitor snapshot (nil = nodes unknown, quotas still shown).
func (h *Handler) tgTrafficOf(userID int64, data *repo.LandingMonitorData, now time.Time) (tgTraffic, error) {
	out := tgTraffic{Entries: []tgTrafficRow{}, Landings: []tgTrafficRow{}}
	view, err := h.repo.UserServerTraffic(userID, now)
	if err != nil {
		return out, err
	}
	out.PeriodStart, out.NextReset = view.PeriodStart, view.NextReset

	// 我的节点 grouped by the server's quota key (native = node:<agent id>,
	// shared = landing:<id>), in the snapshot's order.
	nodesBy := map[tgQuotaKey][]tgTrafficNode{}
	landingName := map[tgQuotaKey]string{}
	order := []tgQuotaKey{}
	if data != nil {
		servers := make(map[int64]*model.LandingServer, len(data.Servers))
		for i := range data.Servers {
			servers[data.Servers[i].ID] = &data.Servers[i]
		}
		for _, n := range data.Nodes {
			if n.UserID != userID || n.DeletePending {
				continue
			}
			s := servers[n.LandingServerID]
			if s == nil {
				continue
			}
			k := tgQuotaKey{"landing", s.ID}
			if s.Source == "native" {
				k = tgQuotaKey{"node", s.NodeID}
			}
			if _, ok := nodesBy[k]; !ok {
				order = append(order, k)
				landingName[k] = s.Name
			}
			nodesBy[k] = append(nodesBy[k], tgTrafficNode{ID: n.ID, Name: n.Name, Used: n.BilledIn + n.BilledOut, Limit: n.TrafficLimitBytes})
			out.NodeCount++
		}
	}

	seen := map[tgQuotaKey]bool{}
	for _, r := range view.Servers {
		k := tgQuotaKey{r.ServerKind, r.ServerRefID}
		row := tgTrafficRow{Kind: r.ServerKind, RefID: r.ServerRefID, Name: r.ServerName, Entry: r.Entry, Landing: r.Landing,
			Used: r.UsedIn + r.UsedOut, Limit: r.LimitBytes, Exhausted: r.Exhausted,
			PoolName: r.PoolName, PoolLimit: r.PoolLimitBytes, PoolUsed: r.PoolUsedIn + r.PoolUsedOut, PoolPaused: r.PoolPaused}
		nodes := nodesBy[k]
		if r.Landing || len(nodes) > 0 {
			seen[k] = true
			if n := landingName[k]; n != "" {
				row.Name = n // the name 我的节点 shows
			}
			if len(nodes) == 0 && row.Limit <= 0 && row.Used <= 0 && row.PoolName == "" {
				out.HiddenLandings++
				continue
			}
			row.Landing = true
			row.Nodes = sortTrafficNodes(nodes)
			out.Landings = append(out.Landings, row)
			continue
		}
		if row.Limit <= 0 && row.Used <= 0 && row.PoolName == "" {
			out.HiddenEntries++
			continue
		}
		out.Entries = append(out.Entries, row)
	}
	// Servers holding his nodes without a traffic row (admins have none): 本期
	// 已用 = the sum of his nodes there, as 我的节点 shows it; 不限.
	for _, k := range order {
		if seen[k] {
			continue
		}
		row := tgTrafficRow{Kind: k.kind, RefID: k.ref, Name: landingName[k], Landing: true, Nodes: sortTrafficNodes(nodesBy[k])}
		for _, n := range row.Nodes {
			row.Used += n.Used
		}
		out.Landings = append(out.Landings, row)
	}
	sortTrafficRows(out.Entries)
	sortTrafficRows(out.Landings)
	return out, nil
}
