package handler

// Plan 187 公开「探针」页: the public, read-only server status page at /tz.
//
// Safe by construction: every probe route only reads the in-memory snapshot
// (latest agent reports + path-latency rounds) or averaged node_metric rows,
// through the whitelist structs of internal/probe. Nothing here sends node
// commands, runs diagnostics, touches files or writes the database. Requests
// are not logged one by one; refusals are counted (one summary line a minute).

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gorilla/websocket"

	"go-backend/internal/clientip"
	"go-backend/internal/http/middleware"
	"go-backend/internal/http/response"
	"go-backend/internal/oldpanel"
	"go-backend/internal/probe"
	"go-backend/internal/ratelimit"
	"go-backend/internal/store/repo"
)

const (
	probeSwitchKey       = "login_monitor_link" // 公开探针页 (was 登录页显示监控链接)
	probeTitleKey        = "probe_title"
	probeDomainKey       = "probe_domain"
	probeLatencyKey      = "probe_latency"
	probeNodesKey        = "probe_nodes"
	probeGroupsKey       = "probe_groups"        // plan 189: [{id,name,nodes:[ids]}] in order
	probeGroupModeKey    = "probe_group_mode"    // plan 189: region (default) | group
	probeExpiryKey       = "probe_expiry"        // plan 194: 显示到期天数, default on
	probeDefaultGroupKey = "probe_default_group" // plan 378: 默认打开分组 (group id, '' = 全部)
	probeAppNameKey      = "app_name"
	probeGroupsMax       = 30
	probeGroupNameMax    = 20
	probeTitleMax        = 40
	probeNameMax         = 30
	probeSettingsTTL     = 5 * time.Second
	probeNodesTTL        = 15 * time.Second
	probeSeriesTTL       = 30 * time.Second
	probeEdgeMaxAge      = 3 * time.Minute
	probeWSReadLimit     = 512
	probeWSPing          = 25 * time.Second
	probeWSPongWait      = 60 * time.Second
	probeWSWriteWait     = 10 * time.Second
	// Close code sent when the admin switches the probe off.
	probeCloseOff = 4404
)

// Probe paths: the only ones that answer on the 探针专用域名.
const (
	probePathSnapshot = "/api/v1/probe/snapshot"
	probePathWS       = "/api/v1/probe/ws"
	probePathSeries   = "/api/v1/probe/series"
	probePathHost     = "/api/v1/probe/host"
)

var probeHostPaths = map[string]bool{probePathSnapshot: true, probePathWS: true, probePathSeries: true, probePathHost: true}

// ProbePublicPath reports whether path is one of the anonymous probe routes
// (the auth middleware skips them).
func ProbePublicPath(path string) bool { return probeHostPaths[path] }

type probeSettings struct {
	Enabled bool
	Title   string
	Domain  string
	Latency bool
	Hidden  map[int64]bool
	Names   map[int64]string
	// Plan 189 custom groups (member ids as stored; the snapshot and the
	// admin view drop deleted / hidden ones).
	Groups    []probeGroup
	GroupMode string
	// Plan 194: publish 「剩余天数」 (default on).
	Expiry bool
	// Plan 378: 「默认打开分组」 = a probe group id (0 = 全部).
	DefaultGroup int64
	// Plan 195: 救命版-only machines are hidden unless ticked (old ids).
	OldShown map[int64]bool
	OldNames map[int64]string
	// 救命版 has no region column: GeoIP by default, admin may override.
	OldRegions map[int64]string
	// Plan 378: price / currency / 皇冠 of 救命版-only machines (FLVX nodes
	// keep theirs on the node row).
	OldPrices map[int64]repo.NodePrice
}

// probeNodesConfig is the probe_nodes row. Plan 195 adds the 救命版 fields
// (additive: an older binary ignores them).
type probeNodesConfig struct {
	Hidden     []int64           `json:"hidden"`
	Names      map[string]string `json:"names"`
	OldShown   []int64           `json:"old_shown,omitempty"`
	OldNames   map[string]string `json:"old_names,omitempty"`
	OldRegions map[string]string `json:"old_regions,omitempty"`
	// Plan 378 (additive): 救命版 machines' price and 皇冠.
	OldPrices map[string]probeOldPrice `json:"old_prices,omitempty"`
	OldCrowns []int64                  `json:"old_crowns,omitempty"`
}

// probeOldPrice: one 救命版 machine's price (cents > 0) and currency code.
type probeOldPrice struct {
	C   int64  `json:"c"`
	Cur string `json:"cur"`
}

// probeGroup is one stored custom group (probe_groups row, admin only).
// Nodes = FLVX node ids, Old = 救命版 node ids (plan 195, additive). The
// admin API instead carries one list with 救命版 machines as negative ids.
type probeGroup struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Nodes []int64 `json:"nodes"`
	Old   []int64 `json:"old,omitempty"`
	// Plan 378 「机器排序」: the probe order of the members (FLVX ids > 0,
	// 救命版 ids < 0; members missing here follow in the default order).
	// Probe only: the 节点 page tabs ignore it (and keep it on save).
	Order []int64 `json:"order,omitempty"`
}

type probeSeriesKey struct {
	id     int64
	rng    string
	points int
}

type probeSeriesEntry struct {
	at   time.Time
	body []byte
}

type probeState struct {
	once    sync.Once
	keyer   *probe.Keyer
	hub     *probe.Hub
	latency probe.LatencyBook
	// Plan 195: read-only 救命版 source (off unless FLVX_OLDPANEL_DB is set).
	old oldPanelState

	samplesMu sync.RWMutex
	samples   map[int64]probe.Sample

	settingsMu sync.Mutex
	settings   atomic.Pointer[probeSettings]
	settingsAt atomic.Int64 // unix nano

	nodesMu  sync.Mutex
	nodes    []repo.ProbeNodeRow
	lastSeen map[int64]int64
	nodesAt  time.Time
	// Parsed addresses of the FLVX nodes (plan 195 matching; only filled
	// while the 救命版 source is on).
	nodeAddrs map[int64]oldpanel.Addrs

	seriesMu    sync.Mutex
	seriesCache map[probeSeriesKey]probeSeriesEntry

	getRL    *ratelimit.Bucket
	seriesRL *ratelimit.Bucket
	// seriesSem: at most 2 history queries at a time, whatever the number
	// of client addresses (protects the SQLite writer).
	seriesSem chan struct{}
	wsRL      *ratelimit.Bucket
	refusals  ratelimit.Refusals
	upgrader  websocket.Upgrader
	// online overrides the agent session check (tests only).
	online func(nodeID int64) bool
}

func (h *Handler) probeInit() *probeState {
	p := &h.probe
	p.once.Do(func() {
		p.keyer = probe.NewKeyer(h.jwtSecret)
		p.old.init()
		p.samples = make(map[int64]probe.Sample)
		p.lastSeen = make(map[int64]int64)
		p.seriesCache = make(map[probeSeriesKey]probeSeriesEntry)
		p.seriesSem = make(chan struct{}, 2)
		// 60 per minute per address (burst 60): the page needs one GET on load,
		// one per tab return, and 12/min only while the stream is down.
		p.getRL = &ratelimit.Bucket{Burst: 60, Every: time.Second, MaxKeys: 4096}
		p.seriesRL = &ratelimit.Bucket{Burst: 30, Every: 2 * time.Second, MaxKeys: 4096}
		p.wsRL = &ratelimit.Bucket{Burst: 20, Every: 3 * time.Second, MaxKeys: 4096}
		p.refusals = ratelimit.Refusals{Name: "probe"}
		p.upgrader = websocket.Upgrader{
			ReadBufferSize:  probeWSReadLimit,
			WriteBufferSize: 4096,
			// Origin is checked before the upgrade with the /system-info rule.
			CheckOrigin: func(*http.Request) bool { return true },
		}
		p.hub = probe.NewHub(probe.HubConfig{
			Interval: 2 * time.Second,
			MaxPerIP: 5,
			MaxTotal: 200,
			Queue:    4,
			Build:    h.buildProbeFrame,
			Enabled:  func() bool { return h.probeSettings().Enabled },
		})
	})
	return p
}

// probeObserve keeps the newest report of a node (metric hook, 1 s): memory
// only, one small struct per node.
func (h *Handler) probeObserve(nodeID int64, s probe.Sample) {
	p := h.probeInit()
	p.samplesMu.Lock()
	p.samples[nodeID] = s
	p.samplesMu.Unlock()
}

// probeRecordLatency takes the node→node edges of a finished path round.
func (h *Handler) probeRecordLatency(plans []pathLatencyPlan, results map[pathProbeKey]pathProbeResult, now time.Time) {
	edges := make([]probe.Edge, 0)
	for _, plan := range plans {
		for _, layer := range plan.Layers {
			for _, e := range layer {
				res, ok := results[e.Key]
				if !ok {
					continue
				}
				edges = append(edges, probe.Edge{From: e.From, To: e.To, MS: res.LatencyMS, OK: res.OK})
			}
		}
	}
	h.probeInit().latency.Record(edges, now)
}

func (h *Handler) probeSettings() probeSettings {
	p := h.probeInit()
	now := time.Now().UnixNano()
	if cur := p.settings.Load(); cur != nil && now-p.settingsAt.Load() < probeSettingsTTL.Nanoseconds() {
		return *cur
	}
	p.settingsMu.Lock()
	defer p.settingsMu.Unlock()
	if cur := p.settings.Load(); cur != nil && time.Now().UnixNano()-p.settingsAt.Load() < probeSettingsTTL.Nanoseconds() {
		return *cur
	}
	st := h.loadProbeSettings()
	p.settings.Store(&st)
	p.settingsAt.Store(time.Now().UnixNano())
	return st
}

func (h *Handler) resetProbeSettings() {
	p := h.probeInit()
	p.settingsAt.Store(0)
	p.nodesMu.Lock()
	p.nodesAt = time.Time{}
	p.nodesMu.Unlock()
	p.seriesMu.Lock()
	p.seriesCache = make(map[probeSeriesKey]probeSeriesEntry)
	p.seriesMu.Unlock()
	p.hub.Invalidate()
}

// noteProbeConfigChange: the probe follows a saved switch / app name at once
// (and the old public stream within its own 10 s cache).
func (h *Handler) noteProbeConfigChange(key string) {
	switch key {
	case probeSwitchKey, probeAppNameKey, probeTitleKey, probeDomainKey, probeLatencyKey, probeNodesKey, probeGroupsKey, probeGroupModeKey, probeExpiryKey, probeDefaultGroupKey:
		h.resetProbeSettings()
		if key == probeSwitchKey {
			h.wsServer.ResetPublicSwitch()
		}
	}
}

func (h *Handler) loadProbeSettings() probeSettings {
	st := probeSettings{Latency: true, Expiry: true, Hidden: map[int64]bool{}, Names: map[int64]string{}, GroupMode: probe.GroupModeRegion,
		OldShown: map[int64]bool{}, OldNames: map[int64]string{}, OldRegions: map[int64]string{}, OldPrices: map[int64]repo.NodePrice{}}
	if h.repo == nil {
		return st
	}
	cfg, err := h.repo.GetConfigsByNames([]string{probeSwitchKey, probeTitleKey, probeDomainKey, probeLatencyKey, probeNodesKey, probeAppNameKey, probeGroupsKey, probeGroupModeKey, probeExpiryKey, probeDefaultGroupKey})
	if err != nil {
		// Fail closed: a DB hiccup must not open the page.
		return st
	}
	st.Enabled = cfg[probeSwitchKey] == "true"
	st.Title = strings.TrimSpace(cfg[probeTitleKey])
	if st.Title == "" {
		if app := strings.TrimSpace(cfg[probeAppNameKey]); app != "" {
			st.Title = truncateRunes(app+" 探针", probeTitleMax)
		} else {
			st.Title = "im.gamer 探针" // plan 292 brand
		}
	}
	st.Domain = strings.TrimSpace(cfg[probeDomainKey])
	st.Latency = cfg[probeLatencyKey] != "false"
	st.Expiry = cfg[probeExpiryKey] != "false"
	if raw := strings.TrimSpace(cfg[probeNodesKey]); raw != "" {
		var nc probeNodesConfig
		if json.Unmarshal([]byte(raw), &nc) == nil {
			for _, id := range nc.Hidden {
				st.Hidden[id] = true
			}
			for k, v := range nc.Names {
				if id, err := strconv.ParseInt(k, 10, 64); err == nil && strings.TrimSpace(v) != "" {
					st.Names[id] = strings.TrimSpace(v)
				}
			}
			for _, id := range nc.OldShown {
				if id > 0 {
					st.OldShown[id] = true
				}
			}
			for k, v := range nc.OldNames {
				if id, err := strconv.ParseInt(k, 10, 64); err == nil && id > 0 && strings.TrimSpace(v) != "" {
					st.OldNames[id] = strings.TrimSpace(v)
				}
			}
			for k, v := range nc.OldRegions {
				if id, err := strconv.ParseInt(k, 10, 64); err == nil && id > 0 && probe.CleanRegion(v) != "" {
					st.OldRegions[id] = probe.CleanRegion(v)
				}
			}
			for k, v := range nc.OldPrices {
				if id, err := strconv.ParseInt(k, 10, 64); err == nil && id > 0 && v.C > 0 && v.C <= nodePriceMaxCents {
					if cur, err := normalizeNodePriceCurrency(v.Cur, v.C); err == nil {
						p := st.OldPrices[id]
						p.Cents, p.Currency = v.C, cur
						st.OldPrices[id] = p
					}
				}
			}
			for _, id := range nc.OldCrowns {
				if id > 0 {
					p := st.OldPrices[id]
					p.Crown = true
					st.OldPrices[id] = p
				}
			}
		}
	}
	if raw := strings.TrimSpace(cfg[probeGroupsKey]); raw != "" {
		// A stored row that no longer validates (hand-edited) publishes no
		// groups rather than something half-checked.
		if groups, err := parseProbeGroups(raw); err == nil {
			st.Groups = groups
		}
	}
	if cfg[probeGroupModeKey] == probe.GroupModeGroup {
		st.GroupMode = probe.GroupModeGroup
	}
	// A deleted group's id simply matches nothing (→ 全部).
	if id, err := strconv.ParseInt(strings.TrimSpace(cfg[probeDefaultGroupKey]), 10, 64); err == nil && id > 0 {
		st.DefaultGroup = id
	}
	return st
}

// parseProbeGroups decodes and validates a probe_groups value (no node
// existence check: deleted nodes are dropped where the groups are read).
func parseProbeGroups(raw string) ([]probeGroup, error) {
	var groups []probeGroup
	if err := json.Unmarshal([]byte(raw), &groups); err != nil {
		return nil, errors.New("探针分组格式不正确")
	}
	return normalizeProbeGroups(groups, nil, nil)
}

// normalizeProbeGroups validates custom groups: ≤ 30, names trimmed 1–20
// characters without control characters and unique (case-insensitive),
// member ids deduplicated (and, when known / knownOld is given, existing
// nodes only). Storage form: Nodes = FLVX ids, Old = 救命版 ids, both > 0.
// Ids stay stable when valid; new / clashing ones get the next free number.
func normalizeProbeGroups(groups []probeGroup, known, knownOld map[int64]bool) ([]probeGroup, error) {
	if len(groups) > probeGroupsMax {
		return nil, errors.New("探针分组最多 30 个")
	}
	out := make([]probeGroup, 0, len(groups))
	names := make(map[string]bool, len(groups))
	ids := make(map[int64]bool, len(groups))
	var maxID int64
	for _, g := range groups {
		if g.ID > maxID && g.ID < 1<<40 {
			maxID = g.ID
		}
	}
	for _, g := range groups {
		name, err := cleanProbeGroupName(g.Name)
		if err != nil {
			return nil, err
		}
		lower := strings.ToLower(name)
		if names[lower] {
			return nil, errors.New("分组名「" + name + "」重复了")
		}
		names[lower] = true
		id := g.ID
		if id <= 0 || id >= 1<<40 || ids[id] {
			maxID++
			id = maxID
		}
		ids[id] = true
		if len(g.Nodes)+len(g.Old) > 4096 || len(g.Order) > 8192 {
			return nil, errors.New("分组里的服务器过多")
		}
		members, err := probeGroupMembers(g.Nodes, known, name)
		if err != nil {
			return nil, err
		}
		var old []int64
		if len(g.Old) > 0 {
			if old, err = probeGroupMembers(g.Old, knownOld, name); err != nil {
				return nil, err
			}
		}
		out = append(out, probeGroup{ID: id, Name: name, Nodes: members, Old: old, Order: probeGroupOrder(g.Order, members, old)})
	}
	return out, nil
}

// probeGroupOrder keeps the members of an order list once each (FLVX ids
// > 0, 救命版 ids < 0 with old holding them positive); nil when nothing is
// left.
func probeGroupOrder(order, members, old []int64) []int64 {
	if len(order) == 0 {
		return nil
	}
	in := make(map[int64]bool, len(members)+len(old))
	for _, id := range members {
		in[id] = true
	}
	for _, id := range old {
		in[-id] = true
	}
	out := make([]int64, 0, len(order))
	for _, id := range order {
		if in[id] {
			delete(in, id)
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// cleanProbeGroupName: a group name trimmed, 1–20 characters, no control
// characters (plan 324: the 节点 page's 利群入口 name follows the same rule).
func cleanProbeGroupName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", errors.New("分组名不能为空")
	}
	if n := utf8.RuneCountInString(name); n > probeGroupNameMax || !utf8.ValidString(name) {
		return "", errors.New("分组名最多 20 个字")
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", errors.New("分组名不能包含控制字符")
		}
	}
	return name, nil
}

func probeGroupMembers(ids []int64, known map[int64]bool, group string) ([]int64, error) {
	members := make([]int64, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for _, nid := range ids {
		if seen[nid] {
			continue
		}
		if nid <= 0 || (known != nil && !known[nid]) {
			return nil, errors.New("分组「" + group + "」里有不存在的服务器，请刷新后再试")
		}
		seen[nid] = true
		members = append(members, nid)
	}
	return members, nil
}

// probeGroupsFromAPI: the admin API lists 救命版 machines as negative ids in
// one member list; storage keeps them apart (Old).
func probeGroupsFromAPI(groups []probeGroup) []probeGroup {
	out := make([]probeGroup, 0, len(groups))
	for _, g := range groups {
		ng := probeGroup{ID: g.ID, Name: g.Name, Nodes: make([]int64, 0, len(g.Nodes)), Order: g.Order}
		for _, id := range g.Nodes {
			if id < 0 {
				ng.Old = append(ng.Old, -id)
			} else {
				ng.Nodes = append(ng.Nodes, id)
			}
		}
		ng.Old = append(ng.Old, g.Old...)
		out = append(out, ng)
	}
	return out
}

// probeGroupInputs: the stored groups as the snapshot builder takes them
// (openID = 「默认打开分组」, 0 = none).
func probeGroupInputs(groups []probeGroup, openID int64) []probe.GroupInput {
	if len(groups) == 0 {
		return nil
	}
	out := make([]probe.GroupInput, 0, len(groups))
	for _, g := range groups {
		nodes := g.Nodes
		if len(g.Old) > 0 { // 救命版 members are negative ids inside the probe
			nodes = make([]int64, 0, len(g.Nodes)+len(g.Old))
			nodes = append(nodes, g.Nodes...)
			for _, id := range g.Old {
				nodes = append(nodes, -id)
			}
		}
		out = append(out, probe.GroupInput{Name: g.Name, Nodes: nodes, Order: g.Order, Open: openID > 0 && g.ID == openID})
	}
	return out
}

// probeNodeRows: local nodes, cached 15 s (only refreshed while somebody
// looks). Offline nodes without a report since the panel started get their
// 「最后在线」 from one index seek each.
func (h *Handler) probeNodeRows(now time.Time) ([]repo.ProbeNodeRow, map[int64]int64, map[int64]oldpanel.Addrs) {
	p := h.probeInit()
	p.nodesMu.Lock()
	defer p.nodesMu.Unlock()
	if !p.nodesAt.IsZero() && now.Sub(p.nodesAt) < probeNodesTTL {
		return p.nodes, p.lastSeen, p.nodeAddrs
	}
	rows, err := h.repo.ListProbeNodes()
	if err != nil {
		return p.nodes, p.lastSeen, p.nodeAddrs
	}
	// Deleted nodes leave the in-memory sample map with the next refresh.
	alive := make(map[int64]bool, len(rows))
	for _, n := range rows {
		alive[n.ID] = true
	}
	p.samplesMu.Lock()
	for id := range p.samples {
		if !alive[id] {
			delete(p.samples, id)
		}
	}
	p.samplesMu.Unlock()
	p.samplesMu.RLock()
	seen := make(map[int64]int64, len(rows))
	missing := make([]int64, 0)
	for _, n := range rows {
		if s, ok := p.samples[n.ID]; ok {
			seen[n.ID] = s.At
		} else if old, ok := p.lastSeen[n.ID]; ok {
			seen[n.ID] = old
		} else {
			missing = append(missing, n.ID)
		}
	}
	p.samplesMu.RUnlock()
	for _, id := range missing {
		ts, _ := h.repo.LatestNodeMetricTime(id)
		seen[id] = ts
	}
	p.nodes, p.lastSeen, p.nodesAt = rows, seen, now
	if p.old.reader != nil {
		addrs := make(map[int64]oldpanel.Addrs, len(rows))
		for _, n := range rows {
			addrs[n.ID] = oldpanel.ParseAddrs(n.ServerIP, n.ServerIPV4, n.ServerIPV6, n.ExtraIPs)
		}
		p.nodeAddrs = addrs
	}
	return rows, seen, p.nodeAddrs
}

// probeShown resolves the shown machines with their display names: FLVX
// nodes, then the ticked 救命版-only machines (plan 195, negative ids).
func (h *Handler) probeShown(now time.Time, st probeSettings) []probe.NodeInput {
	rows, seen, addrs := h.probeNodeRows(now)
	h.oldPanelTick(now)
	m := h.oldPanelMerge(rows, addrs)
	out := make([]probe.NodeInput, 0, len(rows)+len(st.OldShown))
	for _, n := range rows {
		if st.Hidden[n.ID] {
			continue
		}
		name := n.Name
		if v := st.Names[n.ID]; v != "" {
			name = v
		}
		in := probe.NodeInput{ID: n.ID, Name: name, Region: n.Region, Version: n.Version, LastSeen: seen[n.ID], ExpiryTime: n.ExpiryTime, RenewalCycle: n.RenewalCycle,
			PriceCents: n.PriceCents, PriceCurrency: n.PriceCurrency, Crown: n.Crown}
		if in.ExpiryTime <= 0 {
			if exp, cycle, ok := oldPanelExpiry(m, n.ID); ok {
				in.ExpiryTime, in.RenewalCycle = exp, cycle
			}
		}
		out = append(out, in)
	}
	return append(out, h.oldPanelInputs(m, st)...)
}

func (h *Handler) buildProbeFrame(now time.Time) ([]byte, error) {
	p := h.probeInit()
	st := h.probeSettings()
	nodes := h.probeShown(now, st)
	p.samplesMu.RLock()
	samples := make(map[int64]probe.Sample, len(nodes))
	hasOld := false
	for _, n := range nodes {
		if n.ID < 0 {
			hasOld = true
		} else if s, ok := p.samples[n.ID]; ok {
			samples[n.ID] = s
		}
	}
	p.samplesMu.RUnlock()
	if hasOld {
		v := h.oldPanelView()
		for _, n := range nodes {
			if n.ID >= 0 {
				continue
			}
			if s, ok := v.samples[-n.ID]; ok {
				samples[n.ID] = s
			}
		}
	}
	var edges map[int64][]probe.Edge
	if st.Latency {
		edges = p.latency.Latest(now, probeEdgeMaxAge)
	}
	snap := probe.BuildSnapshot(probe.BuildInput{
		Title:     st.Title,
		LatencyOn: st.Latency,
		Now:       now,
		Nodes:     nodes,
		Samples:   samples,
		Online:    h.probeOnline,
		Edges:     edges,
		Key:       p.keyer.Key,
		Groups:    probeGroupInputs(st.Groups, st.DefaultGroup),
		GroupMode: st.GroupMode,
		ExpiryOn:  st.Expiry,
	})
	return json.Marshal(response.R{Code: 0, Msg: "ok", TS: now.UnixMilli(), Data: snap})
}

func (h *Handler) probeOnline(nodeID int64) bool {
	if nodeID < 0 { // 救命版 machine: fresh row in its database
		return h.oldPanelOnline(-nodeID, time.Now())
	}
	if fn := h.probe.online; fn != nil {
		return fn(nodeID)
	}
	return h.wsServer.NodeOnline(nodeID)
}

// probePublicNode is the old public stream / endpoints view of a node:
// opaque number, hidden nodes dropped.
func (h *Handler) probePublicNode(nodeID int64) (int64, bool) {
	if h.probeSettings().Hidden[nodeID] {
		return 0, false
	}
	return h.probeInit().keyer.PublicID(nodeID), true
}

// publicOSArch is the old endpoints' version field: only 「(distro/arch)」,
// which their distro icon parser reads; the agent version is not shown.
func publicOSArch(version string) string {
	osName, arch := probe.ParseOSArch(version)
	if osName == "" && arch == "" {
		return ""
	}
	return "(" + osName + "/" + arch + ")"
}

// ─── host gate ──────────────────────────────────────────────────────

func requestHost(raw string) string {
	h := strings.TrimSpace(raw)
	if h == "" {
		return ""
	}
	if u, err := url.Parse("//" + h); err == nil && u.Hostname() != "" {
		return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	}
	return strings.TrimSuffix(strings.ToLower(h), ".")
}

func (h *Handler) isProbeHost(r *http.Request, st probeSettings) bool {
	if st.Domain == "" {
		return false
	}
	if requestHost(r.Host) == st.Domain {
		return true
	}
	if xfh := r.Header.Get("X-Forwarded-Host"); xfh != "" && requestHost(strings.Split(xfh, ",")[0]) == st.Domain {
		return true
	}
	return false
}

// ProbeHostGate: on the 探针专用域名 only the probe routes exist; every other
// path (admin/user API, /system-info, /flow, /s) is a plain 404 there.
func (h *Handler) ProbeHostGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st := h.probeSettings()
		if st.Domain != "" && h.isProbeHost(r, st) && !probeHostPaths[r.URL.Path] {
			h.probeInit().refusals.Note("probe_host_other_path")
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ─── public endpoints ───────────────────────────────────────────────

func probeJSON(w http.ResponseWriter, status int, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	raw, _ := json.Marshal(response.R{Code: code, Msg: msg, TS: time.Now().UnixMilli()})
	_, _ = w.Write(raw)
}

func probeOff(w http.ResponseWriter) {
	probeJSON(w, http.StatusNotFound, 404, "探针未开启")
}

func (h *Handler) probeAllowed(w http.ResponseWriter, r *http.Request, rl *ratelimit.Bucket, reason string) bool {
	middleware.SuppressRequestLog(w)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		probeJSON(w, http.StatusMethodNotAllowed, 405, "请求失败")
		return false
	}
	if !h.probeSettings().Enabled {
		probeOff(w)
		return false
	}
	if rl != nil && !rl.Take(clientip.LimitKey(r)) {
		h.probeInit().refusals.Note(reason)
		w.Header().Set("Retry-After", "5")
		probeJSON(w, http.StatusTooManyRequests, 429, "请求太频繁，请稍后再试")
		return false
	}
	return true
}

func (h *Handler) probeSnapshot(w http.ResponseWriter, r *http.Request) {
	p := h.probeInit()
	if !h.probeAllowed(w, r, p.getRL, "get_rate") {
		return
	}
	f, err := p.hub.Frame()
	if err != nil {
		probeJSON(w, http.StatusServiceUnavailable, -1, "暂时不可用")
		return
	}
	hdr := w.Header()
	hdr.Set("Content-Type", "application/json; charset=utf-8")
	hdr.Set("Cache-Control", "no-cache")
	hdr.Set("ETag", f.ETag)
	hdr.Add("Vary", "Accept-Encoding")
	hdr.Set("X-Content-Type-Options", "nosniff")
	if inm := r.Header.Get("If-None-Match"); inm != "" && inm == f.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := f.Raw
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		hdr.Set("Content-Encoding", "gzip")
		body = f.Gzip
	}
	hdr.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func (h *Handler) probeHost(w http.ResponseWriter, r *http.Request) {
	middleware.SuppressRequestLog(w)
	if !h.isProbeHost(r, h.probeSettings()) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"probeOnly":true}}`))
}

func (h *Handler) probeWS(w http.ResponseWriter, r *http.Request) {
	middleware.SuppressRequestLog(w)
	p := h.probeInit()
	if r.Method != http.MethodGet {
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	if !h.probeSettings().Enabled {
		http.NotFound(w, r)
		return
	}
	if !h.wsServer.OriginAllowed(r) {
		p.refusals.Note("ws_origin")
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}
	ip := clientip.LimitKey(r)
	if !p.wsRL.Take(ip) {
		p.refusals.Note("ws_rate")
		http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
		return
	}
	gz := r.URL.Query().Get("gzip") == "1"
	client, err := p.hub.Join(ip, gz)
	if err != nil {
		if errors.Is(err, probe.ErrTotal) {
			p.refusals.Note("ws_total")
			http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
			return
		}
		p.refusals.Note("ws_per_ip")
		http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
		return
	}
	defer p.hub.Leave(client)
	conn, err := p.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(probeWSReadLimit)
	_ = conn.SetReadDeadline(time.Now().Add(probeWSPongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(probeWSPongWait))
	})
	// Reader: anything a client sends is read and thrown away (512 B max).
	go func() {
		defer p.hub.Leave(client)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
	if f, err := p.hub.Frame(); err == nil {
		p.hub.Offer(client, f)
	}
	ping := time.NewTicker(probeWSPing)
	defer ping.Stop()
	for {
		select {
		case <-client.Done:
			if client.Reason() == probe.KickOff {
				_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(probeCloseOff, "off"), time.Now().Add(time.Second))
			}
			return
		case f := <-client.Send:
			_ = conn.SetWriteDeadline(time.Now().Add(probeWSWriteWait))
			var werr error
			if client.Gzip {
				werr = conn.WriteMessage(websocket.BinaryMessage, f.Gzip)
			} else {
				werr = conn.WriteMessage(websocket.TextMessage, f.Raw)
			}
			if werr != nil {
				return
			}
		case <-ping.C:
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(probeWSWriteWait)); err != nil {
				return
			}
		}
	}
}

func (h *Handler) probeSeries(w http.ResponseWriter, r *http.Request) {
	p := h.probeInit()
	if !h.probeAllowed(w, r, p.seriesRL, "series_rate") {
		return
	}
	q := r.URL.Query()
	rng := q.Get("range")
	if rng == "" {
		rng = "1h"
	}
	dur, ok := probe.ParseRange(rng)
	if !ok {
		probeJSON(w, http.StatusBadRequest, 400, "参数错误")
		return
	}
	now := time.Now()
	st := h.probeSettings()
	key := strings.TrimSpace(q.Get("k"))
	var id int64
	shown := h.probeShown(now, st)
	keys := make(map[int64]string, len(shown))
	for _, n := range shown {
		k := p.keyer.Key(n.ID)
		keys[n.ID] = k
		if key != "" && k == key {
			id = n.ID
		}
	}
	if id == 0 {
		probeJSON(w, http.StatusNotFound, 404, "未找到")
		return
	}
	points, _ := strconv.Atoi(q.Get("points"))
	points = probe.ClampPoints(points)
	ck := probeSeriesKey{id: id, rng: rng, points: points}
	p.seriesMu.Lock()
	if e, ok := p.seriesCache[ck]; ok && now.Sub(e.at) < probeSeriesTTL {
		p.seriesMu.Unlock()
		writeProbeBody(w, e.body)
		return
	}
	p.seriesMu.Unlock()

	select {
	case p.seriesSem <- struct{}{}:
	case <-time.After(2 * time.Second):
		p.refusals.Note("series_busy")
		probeJSON(w, http.StatusServiceUnavailable, -1, "暂时不可用")
		return
	}
	step := probe.StepFor(dur, points)
	rows, err := func() ([]repo.NodeMetricBucket, error) {
		defer func() { <-p.seriesSem }()
		if id < 0 { // 救命版 machine (plan 195): its own database, read-only
			old, err := h.oldPanelSeries(-id, now.Add(-dur).UnixMilli(), now.UnixMilli(), step, points)
			out := make([]repo.NodeMetricBucket, 0, len(old))
			for _, b := range old {
				out = append(out, repo.NodeMetricBucket{Timestamp: b.At, CPUUsage: b.CPU, MemUsage: b.Mem, NetInSpeed: b.NetInSpeed, NetOutSpeed: b.NetOutSpeed, TCPConns: b.TCP})
			}
			return out, err
		}
		return h.repo.NodeMetricBuckets(id, now.Add(-dur).UnixMilli(), now.UnixMilli(), step, points)
	}()
	if err != nil {
		probeJSON(w, http.StatusServiceUnavailable, -1, "暂时不可用")
		return
	}
	series := probe.Series{K: key, Range: rng, Step: step, Points: make([][6]float64, 0, len(rows))}
	for _, b := range rows {
		series.Points = append(series.Points, [6]float64{
			float64(b.Timestamp), probe.Round1(b.CPUUsage), probe.Round1(b.MemUsage),
			float64(int64(b.NetInSpeed)), float64(int64(b.NetOutSpeed)), float64(int64(b.TCPConns + 0.5)),
		})
	}
	if st.Latency && id > 0 {
		for to, pts := range p.latency.History(id) {
			k, ok := keys[to]
			if !ok || to == id {
				continue
			}
			series.Latency = append(series.Latency, probe.LatencySeries{To: k, Points: pts})
		}
		sortLatencySeries(series.Latency, shown, keys)
	}
	body, err := json.Marshal(response.R{Code: 0, Msg: "ok", TS: now.UnixMilli(), Data: series})
	if err != nil {
		probeJSON(w, http.StatusServiceUnavailable, -1, "暂时不可用")
		return
	}
	p.seriesMu.Lock()
	if len(p.seriesCache) >= 512 {
		for k, e := range p.seriesCache {
			if now.Sub(e.at) >= probeSeriesTTL {
				delete(p.seriesCache, k)
			}
		}
		if len(p.seriesCache) >= 512 {
			p.seriesCache = make(map[probeSeriesKey]probeSeriesEntry)
		}
	}
	p.seriesCache[ck] = probeSeriesEntry{at: now, body: body}
	p.seriesMu.Unlock()
	writeProbeBody(w, body)
}

func sortLatencySeries(list []probe.LatencySeries, shown []probe.NodeInput, keys map[int64]string) {
	order := make(map[string]int, len(shown))
	for i, n := range shown {
		order[keys[n.ID]] = i
	}
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && order[list[j].To] < order[list[j-1].To]; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

func writeProbeBody(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(body)
}

// ─── admin settings (设置 → 公开探针页) ─────────────────────────────

// probeAdminNode: one machine of the 设置 list. Plan 195: Source "old" =
// 救命版-only machine, its ID is the negative 救命版 node id; OldMatch = the
// 救命版 name of an FLVX node that also runs there (admin only).
type probeAdminNode struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	ProbeName string `json:"probeName"`
	Hidden    bool   `json:"hidden"`
	Region    string `json:"region"`
	Online    bool   `json:"online"`
	Source    string `json:"source"`
	OldMatch  string `json:"oldMatch,omitempty"`
	// 救命版 rows: GeoIP region and the admin's override ("" = automatic).
	RegionAuto     string `json:"regionAuto,omitempty"`
	RegionOverride string `json:"regionOverride,omitempty"`
	// Plan 378, 救命版 rows only: price (cents) / currency / 皇冠 (FLVX nodes
	// edit theirs in the 节点 dialog).
	PriceCents    int64  `json:"priceCents,omitempty"`
	PriceCurrency string `json:"priceCurrency,omitempty"`
	Crown         bool   `json:"crown,omitempty"`
}

type probeAdminSettings struct {
	Enabled bool             `json:"enabled"`
	Title   string           `json:"title"`
	Domain  string           `json:"domain"`
	Latency bool             `json:"latency"`
	Nodes   []probeAdminNode `json:"nodes"`
	// Shown in the card: what anonymous viewers get.
	DefaultTitle string `json:"defaultTitle"`
	// Plan 189: custom groups (deleted nodes pruned) + default mode.
	Groups    []probeGroup `json:"groups"`
	GroupMode string       `json:"groupMode"`
	// Plan 194: 显示到期天数.
	Expiry bool `json:"expiry"`
	// Plan 195: 救命版 source — "" (not configured), "ok", "error".
	OldPanel string `json:"oldPanel"`
	// Plan 378: 「默认打开分组」 group id (0 = 全部, also when the stored
	// group is gone).
	DefaultGroup int64 `json:"defaultGroup"`
}

type probeAdminSave struct {
	Title   string `json:"title"`
	Domain  string `json:"domain"`
	Latency *bool  `json:"latency"`
	Nodes   []struct {
		ID        int64  `json:"id"`
		ProbeName string `json:"probeName"`
		Hidden    bool   `json:"hidden"`
		// Plan 195, 救命版 rows only: region override ("" = automatic).
		Region *string `json:"region"`
		// Plan 378, 救命版 rows only (nil = keep): price / currency / 皇冠.
		PriceCents    interface{} `json:"priceCents"`
		PriceCurrency *string     `json:"priceCurrency"`
		Crown         *bool       `json:"crown"`
	} `json:"nodes"`
	// Plan 189. Groups nil = leave the stored groups as they are (an older
	// open card); an empty list clears them.
	Groups    *[]probeGroup `json:"groups"`
	GroupMode string        `json:"groupMode"`
	// Plan 194. nil = leave the stored switch as it is (an older open card).
	Expiry *bool `json:"expiry"`
	// Plan 378 「默认打开分组」 by name (a new group has no id yet); "" =
	// 全部, nil = leave as stored. Only read together with Groups.
	DefaultGroupName *string `json:"defaultGroupName"`
}

func (h *Handler) probeAdminGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	if !h.ensureAdminAccess(w, r) {
		return
	}
	cfg, err := h.repo.GetConfigsByNames([]string{probeTitleKey, probeAppNameKey})
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取设置失败"))
		return
	}
	h.resetProbeSettings()
	st := h.probeSettings()
	rows, err := h.repo.ListProbeNodes()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取节点失败"))
		return
	}
	out := probeAdminSettings{Enabled: st.Enabled, Title: strings.TrimSpace(cfg[probeTitleKey]), Domain: st.Domain, Latency: st.Latency, Nodes: make([]probeAdminNode, 0, len(rows))}
	out.DefaultTitle = "im.gamer 探针" // plan 292 brand
	if app := strings.TrimSpace(cfg[probeAppNameKey]); app != "" {
		out.DefaultTitle = truncateRunes(app+" 探针", probeTitleMax)
	}
	m, knownOld := h.oldPanelAdminMerge(rows)
	known := make(map[int64]bool, len(rows))
	for _, n := range rows {
		known[n.ID] = true
		row := probeAdminNode{ID: n.ID, Name: n.Name, ProbeName: st.Names[n.ID], Hidden: st.Hidden[n.ID], Region: probe.CleanRegion(n.Region), Online: h.probeOnline(n.ID), Source: "flvx"}
		if ids := m.byFLVX[n.ID]; len(ids) > 0 {
			for _, on := range m.view.nodes {
				if on.ID == ids[0] {
					row.OldMatch = on.Name
				}
			}
		}
		out.Nodes = append(out.Nodes, row)
	}
	// Plan 195: 救命版-only machines after the FLVX nodes (default hidden).
	if m.view.on && m.view.ok {
		now := time.Now()
		regions := h.oldPanelRegions(m)
		for _, n := range m.view.nodes {
			if _, ok := m.matched[n.ID]; ok {
				continue
			}
			auto := regions[n.ID]
			region := auto
			if v := st.OldRegions[n.ID]; v != "" {
				region = v
			}
			price := st.OldPrices[n.ID]
			out.Nodes = append(out.Nodes, probeAdminNode{ID: -n.ID, Name: n.Name, ProbeName: st.OldNames[n.ID], Hidden: !st.OldShown[n.ID],
				Region: region, RegionAuto: auto, RegionOverride: st.OldRegions[n.ID], Online: h.oldPanelOnline(n.ID, now), Source: "old",
				PriceCents: price.Cents, PriceCurrency: price.Currency, Crown: price.Crown})
		}
	}
	out.Groups = make([]probeGroup, 0, len(st.Groups))
	for _, g := range st.Groups {
		members := make([]int64, 0, len(g.Nodes)+len(g.Old))
		for _, id := range g.Nodes {
			if known[id] {
				members = append(members, id)
			}
		}
		// 救命版 members travel as negative ids; kept as stored while the
		// 救命版 cannot be read (nothing is lost by a save in that state).
		for _, id := range g.Old {
			if knownOld == nil || knownOld[id] {
				members = append(members, -id)
			}
		}
		out.Groups = append(out.Groups, probeGroup{ID: g.ID, Name: g.Name, Nodes: members, Order: probeGroupOrder(g.Order, members, nil)})
		if g.ID == st.DefaultGroup {
			out.DefaultGroup = g.ID
		}
	}
	out.GroupMode = st.GroupMode
	out.Expiry = st.Expiry
	out.OldPanel = h.oldPanelStatus()
	response.WriteJSON(w, response.OK(out))
}

var probeDomainRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

// normalizeProbeDomain: a bare host name (scheme / path / port stripped).
func normalizeProbeDomain(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return "", nil
	}
	if strings.Contains(v, "://") {
		u, err := url.Parse(v)
		if err != nil || u.Hostname() == "" {
			return "", errors.New("探针专用域名格式不正确")
		}
		v = u.Hostname()
	}
	v = strings.TrimSuffix(strings.SplitN(v, "/", 2)[0], ".")
	if len(v) > 253 || !probeDomainRe.MatchString(v) {
		return "", errors.New("探针专用域名格式不正确（例如 status.example.com）")
	}
	return v, nil
}

// normalizeProbeConfigValue validates probe_* rows written through the
// generic config API (the 设置 card uses /config/probe/save).
func normalizeProbeConfigValue(key, value string) (string, error) {
	switch key {
	case probeTitleKey:
		v := strings.TrimSpace(value)
		if utf8.RuneCountInString(v) > probeTitleMax {
			return "", errors.New("探针标题最多 40 个字")
		}
		return v, nil
	case probeDomainKey:
		return normalizeProbeDomain(value)
	case probeLatencyKey:
		if v := strings.TrimSpace(value); v == "true" || v == "false" {
			return v, nil
		}
		return "", errors.New("显示延迟只能是 true 或 false")
	case probeExpiryKey:
		if v := strings.TrimSpace(value); v == "true" || v == "false" {
			return v, nil
		}
		return "", errors.New("显示到期天数只能是 true 或 false")
	case probeNodesKey:
		var nc probeNodesConfig
		if err := json.Unmarshal([]byte(value), &nc); err != nil {
			return "", errors.New("探针节点设置格式不正确")
		}
		if len(nc.Hidden) > 4096 || len(nc.Names) > 4096 || len(nc.OldShown) > 4096 || len(nc.OldNames) > 4096 || len(nc.OldRegions) > 4096 {
			return "", errors.New("探针节点设置过多")
		}
		for k, v := range nc.Names {
			if _, err := strconv.ParseInt(k, 10, 64); err != nil || utf8.RuneCountInString(strings.TrimSpace(v)) > probeNameMax {
				return "", errors.New("探针显示名最多 30 个字")
			}
		}
		for k, v := range nc.OldNames {
			if id, err := strconv.ParseInt(k, 10, 64); err != nil || id <= 0 || utf8.RuneCountInString(strings.TrimSpace(v)) > probeNameMax {
				return "", errors.New("探针显示名最多 30 个字")
			}
		}
		for _, id := range nc.OldShown {
			if id <= 0 {
				return "", errors.New("探针节点设置格式不正确")
			}
		}
		for k, v := range nc.OldRegions {
			if id, err := strconv.ParseInt(k, 10, 64); err != nil || id <= 0 || probe.CleanRegion(v) == "" {
				return "", errors.New("地区格式不正确")
			}
			nc.OldRegions[k] = probe.CleanRegion(v)
		}
		if len(nc.OldPrices) > 4096 || len(nc.OldCrowns) > 4096 {
			return "", errors.New("探针节点设置过多")
		}
		for k, v := range nc.OldPrices {
			id, err := strconv.ParseInt(k, 10, 64)
			if err != nil || id <= 0 || v.C <= 0 || v.C > nodePriceMaxCents {
				return "", errors.New("价格格式不正确")
			}
			cur, err := normalizeNodePriceCurrency(v.Cur, v.C)
			if err != nil {
				return "", err
			}
			nc.OldPrices[k] = probeOldPrice{C: v.C, Cur: cur}
		}
		for _, id := range nc.OldCrowns {
			if id <= 0 {
				return "", errors.New("探针节点设置格式不正确")
			}
		}
		if nc.Hidden == nil {
			nc.Hidden = []int64{}
		}
		if nc.Names == nil {
			nc.Names = map[string]string{}
		}
		raw, _ := json.Marshal(nc)
		return string(raw), nil
	case probeGroupsKey:
		groups, err := parseProbeGroups(value)
		if err != nil {
			return "", err
		}
		raw, _ := json.Marshal(groups)
		return string(raw), nil
	case probeGroupModeKey:
		if v := strings.TrimSpace(value); v == probe.GroupModeRegion || v == probe.GroupModeGroup {
			return v, nil
		}
		return "", errors.New("默认分组方式只能是 region 或 group")
	case probeDefaultGroupKey:
		v := strings.TrimSpace(value)
		if v == "" {
			return "", nil
		}
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			return strconv.FormatInt(id, 10), nil
		}
		return "", errors.New("默认打开分组格式不正确")
	}
	return value, nil
}

// probeDomainLockout refuses the domain the admin is using right now.
func probeDomainLockout(r *http.Request, key, domain string) error {
	if key != probeDomainKey || domain == "" {
		return nil
	}
	if requestHost(r.Host) == domain || requestHost(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]) == domain {
		return errors.New("不能设为当前正在使用的面板域名（设置后这个域名只剩探针页）")
	}
	return nil
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func (h *Handler) probeAdminSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	if !h.ensureAdminAccess(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req probeAdminSave
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	title := strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(title) > probeTitleMax {
		response.WriteJSON(w, response.ErrDefault("探针标题最多 40 个字"))
		return
	}
	domain, err := normalizeProbeDomain(req.Domain)
	if err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	// Lock-out guard: the probe domain answers only probe routes, so it can
	// never be the address the admin is using right now.
	if err := probeDomainLockout(r, probeDomainKey, domain); err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	rows, err := h.repo.ListProbeNodes()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取节点失败"))
		return
	}
	known := make(map[int64]bool, len(rows))
	for _, n := range rows {
		known[n.ID] = true
	}
	// Plan 195: 救命版 machines (negative ids). Picks of machines the request
	// does not mention are kept; machines gone from the 救命版 are dropped
	// (only when it can be read right now).
	knownOld := h.oldPanelKnownIDs()
	cur := h.probeSettings()
	oldShown := make(map[int64]bool, len(cur.OldShown))
	oldNames := make(map[int64]string, len(cur.OldNames))
	oldRegions := make(map[int64]string, len(cur.OldRegions))
	oldPrices := make(map[int64]repo.NodePrice, len(cur.OldPrices))
	for id, v := range cur.OldPrices {
		if knownOld == nil || knownOld[id] {
			oldPrices[id] = v
		}
	}
	for id, v := range cur.OldRegions {
		if knownOld == nil || knownOld[id] {
			oldRegions[id] = v
		}
	}
	for id, on := range cur.OldShown {
		if knownOld == nil || knownOld[id] {
			oldShown[id] = on
		}
	}
	for id, v := range cur.OldNames {
		if knownOld == nil || knownOld[id] {
			oldNames[id] = v
		}
	}
	nc := probeNodesConfig{Hidden: []int64{}, Names: map[string]string{}}
	for _, n := range req.Nodes {
		name := strings.TrimSpace(n.ProbeName)
		if utf8.RuneCountInString(name) > probeNameMax {
			response.WriteJSON(w, response.ErrDefault("探针显示名最多 30 个字"))
			return
		}
		if n.ID < 0 {
			oid := -n.ID
			if knownOld == nil || !knownOld[oid] {
				continue
			}
			oldShown[oid] = !n.Hidden
			delete(oldNames, oid)
			if name != "" {
				oldNames[oid] = name
			}
			if n.Region != nil {
				code := strings.TrimSpace(*n.Region)
				if code != "" && probe.CleanRegion(code) == "" {
					response.WriteJSON(w, response.ErrDefault("地区格式不正确"))
					return
				}
				delete(oldRegions, oid)
				if code != "" {
					oldRegions[oid] = probe.CleanRegion(code)
				}
			}
			// Plan 378: price / currency / 皇冠 (absent keys keep them).
			pr := map[string]interface{}{}
			if n.PriceCents != nil {
				pr["priceCents"] = n.PriceCents
			}
			if n.PriceCurrency != nil {
				pr["priceCurrency"] = *n.PriceCurrency
			}
			if n.Crown != nil {
				pr["crown"] = *n.Crown
			}
			price, _, err := nodePriceFromRequest(pr, oldPrices[oid])
			if err != nil {
				response.WriteJSON(w, response.ErrDefault(err.Error()))
				return
			}
			delete(oldPrices, oid)
			if price.Cents > 0 || price.Crown {
				oldPrices[oid] = price
			}
			continue
		}
		if !known[n.ID] {
			continue
		}
		if n.Hidden {
			nc.Hidden = append(nc.Hidden, n.ID)
		}
		if name != "" {
			nc.Names[strconv.FormatInt(n.ID, 10)] = name
		}
	}
	nc.OldShown = sortedOldIDs(oldShown)
	if len(oldNames) > 0 {
		nc.OldNames = make(map[string]string, len(oldNames))
		for id, v := range oldNames {
			nc.OldNames[strconv.FormatInt(id, 10)] = v
		}
	}
	if len(oldRegions) > 0 {
		nc.OldRegions = make(map[string]string, len(oldRegions))
		for id, v := range oldRegions {
			nc.OldRegions[strconv.FormatInt(id, 10)] = v
		}
	}
	for id, v := range oldPrices {
		if v.Cents > 0 {
			if nc.OldPrices == nil {
				nc.OldPrices = make(map[string]probeOldPrice, len(oldPrices))
			}
			nc.OldPrices[strconv.FormatInt(id, 10)] = probeOldPrice{C: v.Cents, Cur: v.Currency}
		}
		if v.Crown {
			nc.OldCrowns = append(nc.OldCrowns, id)
		}
	}
	sort.Slice(nc.OldCrowns, func(i, j int) bool { return nc.OldCrowns[i] < nc.OldCrowns[j] })
	nodesJSON, _ := json.Marshal(nc)
	latency := "true"
	if req.Latency != nil && !*req.Latency {
		latency = "false"
	}
	writes := [][2]string{{probeTitleKey, title}, {probeDomainKey, domain}, {probeLatencyKey, latency}, {probeNodesKey, string(nodesJSON)}}
	// Plan 189 custom groups: validated in full before anything is written.
	if req.Groups != nil {
		groups, err := normalizeProbeGroups(probeGroupsFromAPI(*req.Groups), known, knownOld)
		if err != nil {
			response.WriteJSON(w, response.ErrDefault(err.Error()))
			return
		}
		groupsJSON, _ := json.Marshal(groups)
		writes = append(writes, [2]string{probeGroupsKey, string(groupsJSON)})
		// Plan 378 「默认打开分组」: resolved by name after the new groups got
		// their ids; an unknown name is refused (nothing written).
		if req.DefaultGroupName != nil {
			def := ""
			if want := strings.ToLower(strings.TrimSpace(*req.DefaultGroupName)); want != "" {
				for _, g := range groups {
					if strings.ToLower(g.Name) == want {
						def = strconv.FormatInt(g.ID, 10)
					}
				}
				if def == "" {
					response.WriteJSON(w, response.ErrDefault("默认打开分组不存在，请刷新后再试"))
					return
				}
			}
			writes = append(writes, [2]string{probeDefaultGroupKey, def})
		}
	}
	if req.Expiry != nil {
		expiry := "true"
		if !*req.Expiry {
			expiry = "false"
		}
		writes = append(writes, [2]string{probeExpiryKey, expiry})
	}
	switch req.GroupMode {
	case "":
	case probe.GroupModeRegion, probe.GroupModeGroup:
		writes = append(writes, [2]string{probeGroupModeKey, req.GroupMode})
	default:
		response.WriteJSON(w, response.ErrDefault("默认分组方式只能是 按地区 或 按自定义分组"))
		return
	}
	now := time.Now().UnixMilli()
	for _, kv := range writes {
		if err := h.repo.UpsertConfig(kv[0], kv[1], now); err != nil {
			response.WriteJSON(w, response.Err(-2, "保存失败"))
			return
		}
	}
	h.resetProbeSettings()
	response.WriteJSON(w, response.OKEmpty())
}

func (h *Handler) registerProbe(mux *http.ServeMux) {
	mux.HandleFunc(probePathSnapshot, h.probeSnapshot)
	mux.HandleFunc(probePathWS, h.probeWS)
	mux.HandleFunc(probePathSeries, h.probeSeries)
	mux.HandleFunc(probePathHost, h.probeHost)
	mux.HandleFunc("/api/v1/config/probe", h.probeAdminGet)
	mux.HandleFunc("/api/v1/config/probe/save", h.probeAdminSave)
	h.wsServer.SetPublicNodeView(h.probePublicNode)
}

// ProbeStats is for the demo / tests (resource numbers).
func (h *Handler) ProbeStats() (probe.HubStats, int) {
	p := h.probeInit()
	return p.hub.Stats(), p.latency.Pairs()
}
