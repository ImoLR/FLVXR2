package handler

import (
	"math"
	"net/http"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/landingcustom"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

// The UI labels data older than this with its age (「数据 N 分钟前」).
const landingMonitorAgeHintMs = int64(30 * 1000)

// Shared servers: Custom collects once a minute, so up to ~90 s is normal and
// must not show a ticking 「数据 N 秒前」. Allow two and a half collection cycles.
const landingMonitorSharedAgeHintMs = int64(150 * 1000)

type landingMonitorNodeView struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	UserID         int64  `json:"userId,omitempty"`
	UserName       string `json:"userName,omitempty"`
	Protocol       string `json:"protocol"`
	Port           int    `json:"port"`
	Status         string `json:"status"`
	PendingReason  string `json:"pendingReason,omitempty"`
	SyncError      string `json:"syncError,omitempty"`
	DeletePending  bool   `json:"deletePending,omitempty"`
	Connections    int    `json:"connections"`
	MaxConnections int    `json:"maxConnections"`
	// ConnMode (plan 141): how Connections and MaxConnections count — the
	// node's effective 计算方式, "total" (入站+出站) or "inbound" (仅入站).
	ConnMode string `json:"connMode"`
	// Plan 211: 入站 = live client connections (InboundKnown: the runtime
	// reports them), 总 = every socket of the port (入站+出站, incl.
	// TIME_WAIT/CLOSE_WAIT), the 节点总连接数 cap (0 = 不限) and the 入站 cap;
	// TotalPending = the cap is set but waits for an agent / 妙妙屋 upgrade.
	// TCP = the latest socket breakdown (nil = the runtime reports none).
	InboundConnections    int                      `json:"inboundConnections"`
	TotalConnections      int                      `json:"totalConnections"`
	InboundKnown          bool                     `json:"inboundKnown,omitempty"`
	MaxTotalConnections   int                      `json:"maxTotalConnections"`
	MaxInboundConnections int                      `json:"maxInboundConnections,omitempty"`
	TotalPending          bool                     `json:"totalPending,omitempty"`
	TCP                   *landingcustom.TCPCounts `json:"tcp,omitempty"`
	MaxOnlineIPs          int                      `json:"maxOnlineIps"`
	OnlineIPs             *int                     `json:"onlineIps"`
	UpRate                *float64                 `json:"upRate"`
	DownRate              *float64                 `json:"downRate"`
	SampleAt              int64                    `json:"sampleAt"`
	AgeHintMs             int64                    `json:"ageHintMs"`
	BilledBytes           int64                    `json:"billedBytes"`
	TrafficLimitBytes     int64                    `json:"trafficLimitBytes"`
	// Plan 422: the billed Reality handshake inside BilledBytes (ⓘ); omitted
	// while 0.
	HandshakeIn  int64 `json:"handshakeIn,omitempty"`
	HandshakeOut int64 `json:"handshakeOut,omitempty"`
}

type landingMonitorServerView struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Source          string `json:"source"`
	Status          string `json:"status"`
	Online          bool   `json:"online"`
	CoreState       string `json:"coreState,omitempty"`
	Notice          string `json:"notice,omitempty"`
	SyncError       string `json:"syncError,omitempty"`
	NodeCount       int    `json:"nodeCount"`
	ActiveNodeCount int    `json:"activeNodeCount"`
	Connections     int    `json:"connections"`
	MaxConnections  int    `json:"maxConnections"`
	// Plan 141: ConnectionsMode labels the node sum ("total" / "inbound" /
	// "mixed" = each node in its own mode), MaxConnectionsMode the limit.
	ConnectionsMode    string `json:"connectionsMode"`
	MaxConnectionsMode string `json:"maxConnectionsMode,omitempty"`
	// Plan 211: Σ 入站 and Σ 总 of the nodes (see the node fields); admin,
	// shared: the 妙妙屋 share cap (all FLVX nodes together, 入站+出站,
	// enforced by 妙妙屋).
	InboundConnections  int      `json:"inboundConnections"`
	TotalConnections    int      `json:"totalConnections"`
	InboundKnown        bool     `json:"inboundKnown"`
	ShareMaxConnections int      `json:"shareMaxConnections,omitempty"`
	UpRate              *float64 `json:"upRate"`
	DownRate            *float64 `json:"downRate"`
	SampleAt            int64    `json:"sampleAt"`
	AgeHintMs           int64    `json:"ageHintMs"`
	BilledBytes         int64    `json:"billedBytes"`
	// Plan 422: Σ the nodes' billed Reality handshake (inside BilledBytes).
	HandshakeIn  int64 `json:"handshakeIn,omitempty"`
	HandshakeOut int64 `json:"handshakeOut,omitempty"`
	// Admin, shared servers: the mmwx share's raw traffic used / limit.
	ShareUsedBytes  int64 `json:"shareUsedBytes,omitempty"`
	ShareLimitBytes int64 `json:"shareLimitBytes,omitempty"`
	// Normal users: their own per-server quota (用户 × 服务器 限额) this period.
	QuotaUsedBytes  int64                    `json:"quotaUsedBytes,omitempty"`
	QuotaLimitBytes int64                    `json:"quotaLimitBytes,omitempty"`
	QuotaPaused     bool                     `json:"quotaPaused,omitempty"`
	Nodes           []landingMonitorNodeView `json:"nodes"`
	// Machine: the whole-machine connections + 整机兜底 (shared: Custom's
	// status; native, plan 211: the agent's machine_conns metric); absent =
	// unknown.
	Machine *ws.MachineView `json:"machine,omitempty"`
}

type landingMonitorView struct {
	GeneratedAt  int64                      `json:"generatedAt"`
	Admin        bool                       `json:"admin"`
	AgeHintMs    int64                      `json:"ageHintMs"`
	StaleAfterMs int64                      `json:"staleAfterMs"`
	Servers      []landingMonitorServerView `json:"servers"`
}

type landingMonitorIPsView struct {
	OnlineIPs *int                     `json:"onlineIps"`
	IPs       []landingcustom.OnlineIP `json:"ips"`
	SampleAt  int64                    `json:"sampleAt"`
}

func (h *Handler) landingMonitorIPs(w http.ResponseWriter, r *http.Request) {
	scope, ok := h.resolveMonitorScope(w, r)
	if !ok {
		return
	}
	var req struct {
		NodeID int64 `json:"nodeId"`
	}
	if err := landingDecode(r, &req); err != nil || req.NodeID <= 0 {
		response.WriteJSON(w, response.Err(-1, "落地节点参数无效"))
		return
	}
	visible, err := h.repo.CanViewLandingMonitorNode(scope.userID, req.NodeID, scope.roleID == 0)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "落地监控数据读取失败"))
		return
	}
	if !visible {
		response.WriteJSON(w, response.Err(403, "无权访问该落地节点"))
		return
	}
	response.WriteJSON(w, response.OK(h.landingRateTracker().onlineIPs(req.NodeID, time.Now().UnixMilli())))
}

// landingMonitor serves the 监控 「落地」 tab: one request, a fixed number of
// queries, rates from memory. Same access gate as the other monitor endpoints;
// a normal user (同步 or 全部 mode alike) only ever gets their own nodes.
func (h *Handler) landingMonitor(w http.ResponseWriter, r *http.Request) {
	scope, ok := h.resolveMonitorScope(w, r)
	if !ok {
		return
	}
	admin := scope.roleID == 0
	now := time.Now()
	data, err := h.repo.LandingMonitorSnapshot(scope.userID, admin, now)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "落地监控数据读取失败"))
		return
	}
	view := buildLandingMonitorView(data, admin, h.landingRateTracker(), now, h.sharedHealth())
	// Whole-machine connections: shared from Custom's status (plan 118),
	// native from the agent's live machine metric (plan 211, already in memory).
	nativeNode := make(map[int64]int64, len(data.Servers))
	for _, s := range data.Servers {
		nativeNode[s.ID] = s.NodeID
	}
	for i := range view.Servers {
		if view.Servers[i].Source == "shared" {
			view.Servers[i].Machine = h.sharedMachineView(view.Servers[i].ID, admin, now)
		} else if nodeID := nativeNode[view.Servers[i].ID]; nodeID > 0 {
			view.Servers[i].Machine = h.machineView(nodeID, admin)
		}
	}
	response.WriteJSON(w, response.OK(view))
}

// landingNodeDisplayStatus is the status the 落地 page shows: shared nodes that
// Custom has not confirmed are 等待同步 (with the not-ready reason) or 节点异常.
func landingNodeDisplayStatus(n *model.LandingNode, s *model.LandingServer) (string, string) {
	// Plan 147: a native node whose inbound the agent could not add (port busy
	// on the machine) is 节点异常 with its reason in syncError.
	if s != nil && s.Source == "native" && n.Status == "active" && n.SyncError != "" {
		return "error", ""
	}
	if s == nil || s.Source != "shared" || n.Status != "active" {
		return n.Status, ""
	}
	if n.SyncError != "" || repo.LandingNodeWithheld(s, n) {
		return "error", ""
	}
	if n.RemoteState != "active" {
		return "pending", sharedCoreNotice(s, true)
	}
	return n.Status, ""
}

// landingNodeSyncError adds the plan-121 withheld explanation (an extra
// protocol the share stopped advertising) to the stored sync error.
func landingNodeSyncError(n *model.LandingNode, s *model.LandingServer) string {
	if n.SyncError == "" && repo.LandingNodeWithheld(s, n) {
		return repo.LandingWithheldReason(n.Protocol)
	}
	return n.SyncError
}

// Whole bytes per second are precise enough and keep large responses small.
func ratePtr(v float64) *float64 {
	v = math.Round(v)
	return &v
}

// health: plan-271 sync streaks of shared servers (nil in unit tests).
func buildLandingMonitorView(data *repo.LandingMonitorData, admin bool, tracker *landingRateTracker, now time.Time, health ...*sharedSyncHealth) landingMonitorView {
	var sh *sharedSyncHealth
	if len(health) > 0 {
		sh = health[0]
	}
	nowMs := now.UnixMilli()
	out := landingMonitorView{GeneratedAt: nowMs, Admin: admin, AgeHintMs: landingMonitorAgeHintMs, StaleAfterMs: landingRateStaleAfterMs, Servers: []landingMonitorServerView{}}
	if data == nil {
		return out
	}
	ids := make([]int64, 0, len(data.Nodes))
	byServer := make(map[int64][]model.LandingNode, len(data.Servers))
	for _, n := range data.Nodes {
		ids = append(ids, n.ID)
		byServer[n.LandingServerID] = append(byServer[n.LandingServerID], n)
	}
	rates := tracker.snapshotMany(ids, nowMs)
	for i := range data.Servers {
		s := &data.Servers[i]
		ageHint := landingMonitorAgeHintMs
		if s.Source == "shared" {
			ageHint = landingMonitorSharedAgeHintMs
		}
		view := landingMonitorServerView{ID: s.ID, Name: s.Name, Source: s.Source, Status: s.Status, AgeHintMs: ageHint, Nodes: []landingMonitorNodeView{}}
		nodes := byServer[s.ID]
		var upSum, downSum float64
		rated, enabled := false, false
		connSupported := repo.LandingConnModeSupported(s, data.NativeConnMode[s.NodeID])
		totalSupported := repo.LandingNodeTotalSupported(s, data.NativeConnMode[s.NodeID])
		view.InboundKnown = connSupported
		inboundNodes, totalNodes := 0, 0
		for j := range nodes {
			n := &nodes[j]
			status, reason := landingNodeDisplayStatus(n, s)
			mode := repo.LandingEffectiveConnMode(n, s, connSupported)
			if mode == repo.LandingConnInbound {
				inboundNodes++
			} else {
				totalNodes++
			}
			nv := landingMonitorNodeView{ID: n.ID, Name: n.Name, Protocol: n.Protocol, Port: n.Port, Status: status, PendingReason: reason, SyncError: landingNodeSyncError(n, s), DeletePending: n.DeletePending, Connections: repo.LandingModeConnections(n, mode), MaxConnections: n.MaxConnections, ConnMode: mode, MaxOnlineIPs: n.MaxOnlineIPs, BilledBytes: n.BilledIn + n.BilledOut, TrafficLimitBytes: n.TrafficLimitBytes, AgeHintMs: ageHint, HandshakeIn: n.HandshakeBilledIn, HandshakeOut: n.HandshakeBilledOut}
			nv.InboundConnections = repo.LandingModeConnections(n, repo.LandingConnInbound)
			nv.TotalConnections = repo.LandingLiveConnections(n)
			nv.InboundKnown = connSupported
			nv.MaxTotalConnections, nv.MaxInboundConnections = n.MaxTotalConnections, n.MaxConnections
			nv.TotalPending = repo.LandingSendLimits(n.MaxConnections, n.MaxTotalConnections, connSupported && repo.LandingNodeConnMode(n, s) == repo.LandingConnInbound, totalSupported).TotalPending
			if admin {
				nv.UserID = n.UserID
				nv.UserName = data.OwnerNames[n.UserID]
			}
			if rate, ok := rates[n.ID]; ok {
				nv.SampleAt = rate.SampleAt
				nv.OnlineIPs = rate.OnlineIPs
				nv.TCP = rate.TCP
				if rate.RateOK {
					nv.UpRate, nv.DownRate = ratePtr(rate.UpRate), ratePtr(rate.DownRate)
					upSum += rate.UpRate
					downSum += rate.DownRate
					rated = true
				}
			}
			if nv.SampleAt > view.SampleAt {
				view.SampleAt = nv.SampleAt
			}
			view.Connections += nv.Connections
			view.InboundConnections += nv.InboundConnections
			view.TotalConnections += nv.TotalConnections
			view.BilledBytes += nv.BilledBytes
			view.HandshakeIn += nv.HandshakeIn
			view.HandshakeOut += nv.HandshakeOut
			view.NodeCount++
			if n.Status == "active" && !n.DeletePending {
				view.ActiveNodeCount++
				enabled = true
			}
			view.Nodes = append(view.Nodes, nv)
		}
		view.ConnectionsMode = landingConnSumMode(inboundNodes, totalNodes)
		// No nodes here (e.g. a user only granted the server): nothing can flow,
		// so the honest numbers are 0, not 「-」 (which reads as missing data).
		if rated || len(nodes) == 0 {
			view.UpRate, view.DownRate = ratePtr(upSum), ratePtr(downSum)
		}
		if s.Source == "shared" {
			caps := repo.SharedLandingCaps(s)
			// Plan 271: same rule as the server card (3 min, per server).
			syncErr, stale := sharedSyncDisplayWith(sh, s, data.IntegrationSyncError, now)
			view.CoreState = caps.Core.State
			view.SyncError = syncErr
			view.Notice = sharedCoreNotice(s, enabled)
			view.Online = caps.Core.State == "running" && syncErr == "" && !stale
			if s.SharedCollectedAt > view.SampleAt {
				view.SampleAt = s.SharedCollectedAt
			}
			if admin {
				view.MaxConnectionsMode = repo.LandingConnTotal
				view.MaxConnections = minPositive(s.MaxConnections, caps.MaxConnections)
				view.ShareMaxConnections = caps.MaxConnections
				view.ShareUsedBytes = caps.TrafficUsed
				view.ShareLimitBytes = caps.TrafficLimit
			}
		} else {
			view.Online = data.NativeOnline[s.NodeID]
			if admin {
				view.MaxConnections = s.MaxConnections
				view.MaxConnectionsMode = repo.LandingServerTotalConnMode(s, connSupported)
			}
		}
		if !admin {
			q := data.Quotas[s.ID]
			view.QuotaUsedBytes, view.QuotaLimitBytes, view.QuotaPaused = q.UsedBytes, q.LimitBytes, q.Paused
		}
		out.Servers = append(out.Servers, view)
	}
	return out
}

func minPositive(a, b int) int {
	switch {
	case a <= 0:
		return max(b, 0)
	case b <= 0:
		return a
	default:
		return min(a, b)
	}
}
