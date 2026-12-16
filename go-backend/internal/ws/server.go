package ws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"go-backend/internal/authstate"
	"go-backend/internal/clientip"
	"go-backend/internal/http/middleware"
	"go-backend/internal/ratelimit"
	"go-backend/internal/security"
	"go-backend/internal/store/repo"
)

type encryptedMessage struct {
	Encrypted bool   `json:"encrypted"`
	Data      string `json:"data"`
	Timestamp int64  `json:"timestamp"`
}

type broadcastMessage struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
	Data string `json:"data"`
}

type connWrap struct {
	conn  *websocket.Conn
	mu    sync.Mutex // node sessions: serializes command writes and pings
	admin bool       // role 0: receives the machine protection fields of node metrics
	// keepaliveErr: the panel's keepalive ping could not be written and the
	// keepalive closed the connection (node sessions, plan 138).
	keepaliveErr atomic.Pointer[string]

	// Browser sessions (clients.go): one writer goroutine drains send.
	kind      clientKind
	userID    int64
	role      int
	tgUser    int64 // plan 417: Telegram user of a Mini App token (0 = none)
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
	scope     atomic.Pointer[NodeScope]
}

type nodeSession struct {
	panelIPFamily   string // empty for agents without panel IP family support
	machineProtect  int    // handshake capability; 0 = agent without machine protection
	runtimeRevs     int    // handshake capability; >0 = agent reports runtime revisions (plan 138)
	userRate        int    // handshake capability; >0 = agent applies metadata.userLimiter (plan 159)
	landingRate     int    // handshake capability; >0 = agent shapes user_rates on its landing nodes (plan 161)
	chainSwap       int    // handshake capability; >0 = UpdateChains swaps a chain without a gap (plan 165)
	destOrder       int    // handshake capability; >0 = chain hops honour metadata.destOrder (plan 180 规则最优)
	ipKey           int    // handshake capability; >0 = counts a client IPv6 /64 as one IP, keys sharedIps itself (plan 231)
	dnsCache        int    // handshake capability; >0 = reports dns_cache, runs DNSCacheEnsure (plan 240)
	warmPool        int    // handshake capability; >0 = takes SetWarmPools, reports warm_pool (plan 244)
	phoneAccess     int    // handshake capability; >0 = takes SetPhoneAccess (plan 396 手机本地)
	phoneAccessOn   bool   // handshake pa=1: its phone-access listener runs now (plan 396)
	monitorPort     int    // handshake capability; >0 = takes MonitorPort (检测端口) + TcpPing errorKind (plan 255)
	entryRateTc     int    // handshake capability; >0 = entry speed limits via SetEntryRates in the kernel (plan 168)
	entryRateTcErr  string // the agent's kernel cannot run the shaper (probe reason) → gost / nft fallback
	entryRateKey    string // last entry rate status recorded (read loop only)
	startedAt       time.Time
	version         string       // agent version from the handshake (plan 248: OTA result)
	via             string       // how the session reached the panel (Cloudflare colo / direct)
	lastMsgAt       atomic.Int64 // unix nanos of the last data message (read loop)
	replacedAt      atomic.Int64 // unix nanos when a newer connection of the node replaced this one
	statusCheckedAt atomic.Int64 // unix nanos of the last stored-status self-heal check (plan 248)
	leikwanStatus   string
	leikwanForwards string
	egressDetected  string
	ipv6RAStatus    string
	ipv6RARecorded  bool
	ipv6RADetail    string
	nodeID          int64
	secret          string
	conn            *connWrap
	crypto          *security.AESCrypto // 缓存的 AES 加密器，避免每条消息重建
	// Last metric forwarded to browser sessions (read loop only, no lock).
	lastBrowserMetric time.Time
	serviceName       string // last stored service_name (read loop only)
	// Node DDNS (plan 142).
	addrReport int    // handshake capability; >0 = agent reports its interface addresses
	clientIP   string // address the panel sees for this session (Cloudflare client IP)
	addrsKey   string // last address report handed to the hook (read loop only)
	// Protocol-filter counters of this session (plan 182, memory only).
	protocolBlocks atomic.Pointer[ProtocolBlocks]
	// Plan 240: last dns_cache report of this session (memory only).
	dnsCacheState atomic.Pointer[DNSCacheReport]
	// Plan 202: last landing_scan_seq handed to the hook (read loop only).
	landingScanSeq int64
}

// browserMetricInterval: browser views (node list, monitor, status page) get
// at most one metric per node per interval; agents report every second. The
// panel-side recording (machine sample, metrics ingestion) still sees every
// report. Tests may lower it.
var browserMetricInterval atomic.Int64

func init() { browserMetricInterval.Store(int64(1500 * time.Millisecond)) }

// browserMetricDue is called from the node's read loop only.
func (ns *nodeSession) browserMetricDue(now time.Time) bool {
	if !ns.lastBrowserMetric.IsZero() && now.Sub(ns.lastBrowserMetric) < time.Duration(browserMetricInterval.Load()) {
		return false
	}
	ns.lastBrowserMetric = now
	return true
}

type commandResponse struct {
	Type      string          `json:"type"`
	Success   bool            `json:"success"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data,omitempty"`
	RequestID string          `json:"requestId,omitempty"`
}

type pendingRequest struct {
	nodeID  int64
	session *nodeSession // the session the command was written to
	ch      chan CommandResult
}

const (
	wsPingPeriod = 15 * time.Second
	wsPongWait   = 45 * time.Second
	wsWriteWait  = 5 * time.Second
)

type CommandResult struct {
	Type    string                 `json:"type"`
	Success bool                   `json:"success"`
	Message string                 `json:"message"`
	Data    map[string]interface{} `json:"data,omitempty"`
}

type Server struct {
	repo          *repo.Repository
	jwtSecret     string
	upgrader      websocket.Upgrader
	onNodeOnline  func(nodeID int64)
	onLeiKwanHost func(nodeID int64, raw json.RawMessage) // plan 269
	onNodeOffline func(nodeID int64)
	onNodeMetric  func(nodeID int64, info SystemInfo)
	onLandingScan func(nodeID int64)                  // plan 202: new unrecorded scan hit
	onNodeAddrs   func(nodeID int64, addrs NodeAddrs) // plan 142
	onPublicIP    func(nodeID int64)                  // plan 307

	mu                    sync.RWMutex
	clients               clientRegistry
	userState             *authstate.Cache
	scopeFn               func(userID int64) (NodeScope, error)
	extraOrigins          []string
	publicView            func(nodeID int64) (int64, bool) // plan 187: public stream node mapping
	refusals              ratelimit.Refusals
	stats                 clientStats
	publicMu              sync.Mutex
	publicOn              bool
	publicAt              time.Time
	nodes                 map[int64]*nodeSession
	byConn                map[*websocket.Conn]*nodeSession
	pending               map[string]pendingRequest
	serviceConnections    map[int64]map[string]int           // nodeID -> serviceName -> connections
	serviceConnUpdateTime map[int64]int64                    // nodeID -> last update time
	forwardMetrics        map[int64]map[int64]*ForwardMetric // forwardID -> nodeID -> metric
	forwardMetricsMu      sync.RWMutex
	nodeOfflineTime       map[int64]int64 // nodeID -> offline timestamp (seconds)
	machineMu             sync.RWMutex
	machineStats          map[int64]*MachineSample // nodeID -> latest machine sample (memory only)
	procHealth            sync.Map                 // nodeID -> *procEntry, agent process health (plan 399, memory only)
	sessionLog            nodeSessionLogger        // node session close lines (plan 138)
	commandsSent          sync.Map                 // nodeID -> *atomic.Int64 commands written (reconnect cost)
	// Plan 248: node.status writes of one node are serialised (see node_status.go).
	statusLocksMu sync.Mutex
	statusLocks   map[int64]*sync.Mutex
	// Plan 248: UpgradeProgress reports of agents (OTA tracking in the handler).
	onUpgradeProgress func(nodeID int64, p UpgradeProgress)
}

type SystemInfo struct {
	LandingCapable         bool              `json:"landing_capable,omitempty"`
	LandingEgress          int               `json:"landing_egress,omitempty"`
	LandingChain           int               `json:"landing_chain,omitempty"`
	LandingGuard           int               `json:"landing_guard,omitempty"`
	LandingConnMode        int               `json:"landing_conn_mode,omitempty"`   // plan 141: applies 仅入站 limits + reports inbound counts
	LandingUserLimits      int               `json:"landing_user_limits,omitempty"` // plan 158: per-user landing Core groups + landing-user-* usage
	LandingScanGuard       int               `json:"landing_scan_guard,omitempty"`  // plan 202: 禁止端口扫描
	LandingScanSeq         int64             `json:"landing_scan_seq,omitempty"`    // plan 202: highest unrecorded scan hit seq
	LandingReality         int               `json:"landing_reality,omitempty"`     // plan 227: RealityProbe + reality_pins
	LandingVLESSEnc        int               `json:"landing_vless_enc,omitempty"`   // plan 253: VLESS Encryption inbound + outbounds
	LandingAnyTLS          int               `json:"landing_anytls,omitempty"`      // plan 274: public AnyTLS landing inbound
	LandingSnell           int               `json:"landing_snell,omitempty"`       // plan 317: public Snell landing inbound
	LandingMieru           int               `json:"landing_mieru,omitempty"`       // plan 317: public Mieru landing inbound
	LeiKwan                *leiKwanReport    `json:"leikwan,omitempty"`
	LeiKwanHost            json.RawMessage   `json:"leikwanHost,omitempty"` // plan 269, ≤ 1/min, handed to the handler hook
	EgressIPFamily         string            `json:"egress_ip_family,omitempty"`
	IPv6RAStatus           *string           `json:"ipv6_ra_status,omitempty"`
	IPv6RADetail           string            `json:"ipv6_ra_detail,omitempty"`
	Uptime                 uint64            `json:"uptime"`
	BytesReceived          uint64            `json:"bytes_received"`
	BytesTransmitted       uint64            `json:"bytes_transmitted"`
	PeriodBytesReceived    uint64            `json:"period_bytes_received"`
	PeriodBytesTransmitted uint64            `json:"period_bytes_transmitted"`
	BaselineRecordedAt     int64             `json:"baseline_recorded_at"`
	NextResetAt            int64             `json:"next_reset_at"`
	RenewalCycle           string            `json:"renewal_cycle,omitempty"`
	CPUUsage               float64           `json:"cpu_usage"`
	MemoryUsage            float64           `json:"memory_usage"`
	DiskUsage              float64           `json:"disk_usage"`
	Load1                  float64           `json:"load1"`
	Load5                  float64           `json:"load5"`
	Load15                 float64           `json:"load15"`
	TCPConns               int64             `json:"tcp_conns"`
	UDPConns               int64             `json:"udp_conns"`
	MachineConns           *MachineConns     `json:"machine_conns,omitempty"`
	MachineProtect         *MachineProtect   `json:"machine_protect,omitempty"`
	Addrs                  *NodeAddrs        `json:"addrs,omitempty"`           // only when changed (plan 142)
	EntryRate              *EntryRateReport  `json:"entry_rate,omitempty"`      // only when changed (plan 168)
	ProtocolBlocks         *ProtocolBlocks   `json:"protocol_blocks,omitempty"` // session start + on change (plan 182)
	DNSCache               *DNSCacheReport   `json:"dns_cache,omitempty"`       // plan 240, checked ≤ 1 / 10 min on the node
	Procs                  *ProcHealth       `json:"procs,omitempty"`           // plan 399, read ≤ 1 / min, session start + on change
	NetInSpeed             int64             `json:"net_in_speed"`
	NetOutSpeed            int64             `json:"net_out_speed"`
	ServiceName            string            `json:"service_name,omitempty"`
	ServiceConnections     map[string]int    `json:"serviceConnections"`
	ForwardMetrics         []ForwardMetric   `json:"forward_metrics,omitempty"`
	QuotaGroups            []QuotaGroupUsage `json:"quotaGroups,omitempty"`
	WarmPool               *WarmPoolReport   `json:"warm_pool,omitempty"` // plan 244, ≤ 1 / min
}

// WarmPoolReport (plan 244 预热池): the agent's pool counters since its
// previous report (deltas), once a minute while any pool is configured.
type WarmPoolReport struct {
	Cap    int                 `json:"cap"`
	Live   int                 `json:"live"`
	CapHit bool                `json:"capHit,omitempty"`
	Keys   []WarmPoolKeyReport `json:"keys"`
}

// WarmPoolKeyReport: one (owner, target) pool. Kind "c" = chain
// chains_<tunnel> (隧道转发, Addr = next hop), "s" = rule service (端口转发,
// Addr = rule target). Cold = full dials (refills + streams that found no
// pooled conn); warm = streams on a pooled conn, WarmMs = their extra delay.
type WarmPoolKeyReport struct {
	Kind    string  `json:"kind"`
	Owner   string  `json:"owner"`
	Addr    string  `json:"addr"`
	Target  bool    `json:"target,omitempty"`
	Idle    int     `json:"idle,omitempty"`
	ColdN   int64   `json:"coldN,omitempty"`
	ColdMs  float64 `json:"coldMs,omitempty"`
	MissN   int64   `json:"missN,omitempty"`
	MissMs  float64 `json:"missMs,omitempty"`
	WarmN   int64   `json:"warmN,omitempty"`
	WarmMs  float64 `json:"warmMs,omitempty"`
	DeadN   int64   `json:"deadN,omitempty"`
	PeerN   int64   `json:"peerN,omitempty"`
	YoungN  int64   `json:"youngN,omitempty"`
	FailN   int64   `json:"failN,omitempty"`
	State   string  `json:"state,omitempty"`
	AgeCapS int     `json:"ageCapS,omitempty"`
	// Sleep (plan 249): no stream for the idle-sleep time (6 h since plan
	// 264) — the key holds 0 conns until the next stream wakes it. Older
	// agents never send it (= awake).
	Sleep bool `json:"sleep,omitempty"`
	// Plan 264 (warmPool=2 agents): WakeN = misses (of MissN) while the key
	// was new / just woken and had no pooled conn yet; Want = conns it aims
	// for now (adaptive floor … ceiling); Peak5s = most streams in one 5 s
	// tick over the last hour. Older agents send none of them.
	WakeN  int64 `json:"wakeN,omitempty"`
	Want   int   `json:"want,omitempty"`
	Peak5s int   `json:"peak5s,omitempty"`
}

type QuotaGroupUsage struct {
	Group       string   `json:"group"`
	Connections int      `json:"connections"`
	ClientIps   []string `json:"clientIps"`
	// RelayConnections (plan 158, landing-user-* groups only): inbound
	// connections on the landing Core whose source is one of our FLVX nodes
	// (relayed by a forward rule). Connections / ClientIps exclude them.
	RelayConnections int `json:"relayConnections,omitempty"`
}

// ForwardMetric 转发规则指标
type ForwardMetric struct {
	ForwardID   int64  `json:"forward_id"`
	UserID      int64  `json:"user_id"`
	TunnelID    int64  `json:"tunnel_id"`
	NodeID      int64  `json:"node_id"` // 新增：节点 ID
	Port        int    `json:"port"`    // 新增：入口端口
	ServiceName string `json:"service_name"`
	InSpeed     uint64 `json:"in_speed"`
	OutSpeed    uint64 `json:"out_speed"`
	Connections int    `json:"connections"`
}

func (s *Server) SetNodeOnlineHook(fn func(nodeID int64)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onNodeOnline = fn
	s.mu.Unlock()
}

func (s *Server) SetNodeOfflineHook(fn func(nodeID int64)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onNodeOffline = fn
	s.mu.Unlock()
}

// SetLandingScanHook (plan 202) is called once per new landing_scan_seq of a
// node (a scan hit its landing Core caught that the panel has not recorded).
func (s *Server) SetLandingScanHook(fn func(nodeID int64)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onLandingScan = fn
	s.mu.Unlock()
}

// recordLandingScan hands a new landing_scan_seq to the hook (read loop only).
func (s *Server) recordLandingScan(ns *nodeSession, nodeID int64, seq int64) {
	if ns == nil || seq <= 0 || seq == ns.landingScanSeq {
		return
	}
	ns.landingScanSeq = seq
	s.mu.RLock()
	fn := s.onLandingScan
	s.mu.RUnlock()
	if fn != nil {
		fn(nodeID)
	}
}

// SetLeiKwanHostHook (plan 269) receives the 利群主机 report of an entry agent
// (sent with the system info only when due, ≤ 1/min).
func (s *Server) SetLeiKwanHostHook(fn func(nodeID int64, raw json.RawMessage)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onLeiKwanHost = fn
	s.mu.Unlock()
}

func (s *Server) recordLeiKwanHost(nodeID int64, raw json.RawMessage) {
	if len(raw) == 0 || len(raw) > 1<<20 {
		return
	}
	s.mu.RLock()
	fn := s.onLeiKwanHost
	s.mu.RUnlock()
	if fn != nil {
		go fn(nodeID, append(json.RawMessage(nil), raw...))
	}
}

func (s *Server) SetNodeMetricHook(fn func(nodeID int64, info SystemInfo)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onNodeMetric = fn
	s.mu.Unlock()
}

// GetServiceConnections 获取指定节点上所有服务的连接数
func (s *Server) GetServiceConnections(nodeID int64) map[string]int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if conns, ok := s.serviceConnections[nodeID]; ok {
		// 返回副本避免外部修改
		result := make(map[string]int, len(conns))
		for k, v := range conns {
			result[k] = v
		}
		return result
	}
	return nil
}

// GetForwardCurrentConnections 获取指定转发的当前连接数
// 服务名格式为 "{forwardID}_{userID}_{userTunnelID}_tcp" 或 "{forwardID}_{userID}_{userTunnelID}_udp"
func (s *Server) GetForwardCurrentConnections(nodeID int64, forwardID int64) int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	conns := s.serviceConnections[nodeID]
	if conns == nil {
		return 0
	}

	total := 0
	// 服务名格式：{forwardID}_{userID}_{userTunnelID}_tcp 或 _udp
	// 遍历所有连接数，匹配以 "{forwardID}_" 开头的服务
	prefix := fmt.Sprintf("%d_", forwardID)
	for serviceName, count := range conns {
		if strings.HasPrefix(serviceName, prefix) {
			total += count
		}
	}
	return total
}

// GetForwardMetric 获取指定 forward 的实时指标（汇总所有节点）
func (s *Server) GetForwardMetric(forwardID int64) *ForwardMetric {
	s.forwardMetricsMu.RLock()
	defer s.forwardMetricsMu.RUnlock()

	nodeMetrics, ok := s.forwardMetrics[forwardID]
	if !ok || len(nodeMetrics) == 0 {
		return nil
	}

	// 汇总所有节点的带宽
	var totalInSpeed, totalOutSpeed, totalConnections uint64
	var firstMetric *ForwardMetric
	for _, fm := range nodeMetrics {
		if firstMetric == nil {
			// 保存第一个指标的元数据
			firstMetric = &ForwardMetric{
				ForwardID:   fm.ForwardID,
				UserID:      fm.UserID,
				TunnelID:    fm.TunnelID,
				ServiceName: fm.ServiceName,
			}
		}
		totalInSpeed += fm.InSpeed
		totalOutSpeed += fm.OutSpeed
		totalConnections += uint64(fm.Connections)
	}

	if firstMetric == nil {
		return nil
	}

	return &ForwardMetric{
		ForwardID:   firstMetric.ForwardID,
		UserID:      firstMetric.UserID,
		TunnelID:    firstMetric.TunnelID,
		ServiceName: firstMetric.ServiceName,
		InSpeed:     totalInSpeed,
		OutSpeed:    totalOutSpeed,
		Connections: int(totalConnections),
	}
}

func NewServer(repo *repo.Repository, jwtSecret string) *Server {
	s := &Server{
		repo:      repo,
		jwtSecret: jwtSecret,
		upgrader: websocket.Upgrader{
			// Browser origins are checked in serveBrowser before upgrading;
			// agents (type=1) send no Origin.
			CheckOrigin: func(r *http.Request) bool { return true },
		},
		extraOrigins:          parseExtraOrigins(),
		refusals:              ratelimit.Refusals{Name: "websocket"},
		nodes:                 make(map[int64]*nodeSession),
		byConn:                make(map[*websocket.Conn]*nodeSession),
		pending:               make(map[string]pendingRequest),
		serviceConnections:    make(map[int64]map[string]int),
		serviceConnUpdateTime: make(map[int64]int64),
		forwardMetrics:        make(map[int64]map[int64]*ForwardMetric), // forwardID -> nodeID -> metric
		nodeOfflineTime:       make(map[int64]int64),                    // nodeID -> offline timestamp
		machineStats:          make(map[int64]*MachineSample),
	}
	// 启动后台清理任务（每 2 分钟清理一次过期数据）
	go s.cleanupStaleMetrics(2 * time.Minute)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	typeVal := query.Get("type")
	secret := query.Get("secret")

	if typeVal == "1" {
		node, err := s.repo.GetNodeBySecret(secret)
		if err != nil || node == nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		s.handleNode(w, r, node.ID, secret)
		return
	}

	if typeVal == "0" || typeVal == "2" {
		s.serveBrowser(w, r, typeVal, secret)
		return
	}

	http.Error(w, "bad request", http.StatusBadRequest)
}

func (s *Server) handleNode(w http.ResponseWriter, r *http.Request, nodeID int64, secret string) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	// The session close line below replaces the access-log line of the
	// hijacked request ("GET /system-info -> 200 (<lifetime>)").
	middleware.SuppressRequestLog(w)
	cw := &connWrap{conn: conn}
	_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})
	done := make(chan struct{})
	go startKeepalive(cw, done)

	version := r.URL.Query().Get("version")
	httpVal := parseIntDefault(r.URL.Query().Get("http"), 0)
	tlsVal := parseIntDefault(r.URL.Query().Get("tls"), 0)
	socksVal := parseIntDefault(r.URL.Query().Get("socks"), 0)
	blockOtherVal := parseIntDefault(r.URL.Query().Get("blockOther"), 0)

	s.mu.Lock()
	if old, ok := s.nodes[nodeID]; ok {
		old.replacedAt.Store(time.Now().UnixNano())
		_ = old.conn.conn.Close()
		delete(s.byConn, old.conn.conn)
	}
	// 初始化 AES 加密器并缓存（仅创建一次）
	var nodeCrypto *security.AESCrypto
	if strings.TrimSpace(secret) != "" {
		nodeCrypto, _ = security.NewAESCrypto(secret)
	}
	ns := &nodeSession{nodeID: nodeID, secret: secret, conn: cw, crypto: nodeCrypto, startedAt: time.Now(), version: version, via: nodeSessionVia(r)}
	if v, err := strconv.Atoi(r.URL.Query().Get("runtimeRevs")); err == nil && v > 0 {
		ns.runtimeRevs = v
	}
	if value := r.URL.Query().Get("panelIpFamily"); value != "" {
		ns.panelIPFamily, _ = repo.NormalizePanelIPFamily(value)
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("machineProtect")); err == nil && v > 0 {
		ns.machineProtect = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("addrReport")); err == nil && v > 0 {
		ns.addrReport = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("userRate")); err == nil && v > 0 {
		ns.userRate = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("landingRate")); err == nil && v > 0 {
		ns.landingRate = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("chainSwap")); err == nil && v > 0 {
		ns.chainSwap = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("destOrder")); err == nil && v > 0 {
		ns.destOrder = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("warmPool")); err == nil && v > 0 {
		ns.warmPool = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("phoneAccess")); err == nil && v > 0 { // plan 396
		ns.phoneAccess = v
		ns.phoneAccessOn = r.URL.Query().Get("pa") == "1"
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("monitorPort")); err == nil && v > 0 {
		ns.monitorPort = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("ipKey")); err == nil && v > 0 {
		ns.ipKey = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("dnsCache")); err == nil && v > 0 {
		ns.dnsCache = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("entryRateTc")); err == nil && v > 0 {
		ns.entryRateTc = v
		ns.entryRateTcErr = strings.TrimSpace(r.URL.Query().Get("entryRateTcErr"))
	}
	ns.clientIP = clientip.FromRequest(r)
	s.nodes[nodeID] = ns
	delete(s.serviceConnections, nodeID)
	delete(s.serviceConnUpdateTime, nodeID)
	s.byConn[conn] = ns
	// 节点重新上线，清除离线时间记录
	delete(s.nodeOfflineTime, nodeID)
	s.mu.Unlock()

	// Plan 248: written under the node's status lock, only while this is
	// still the node's current session (a newer one writes for itself).
	s.markNodeOnline(ns, func() error {
		return s.repo.UpdateNodeOnline(nodeID, 1, version, httpVal, tlsVal, socksVal, blockOtherVal)
	})
	// Plan 159: remembered for the admin view (offline nodes); one write per
	// session, only when the capability changed.
	_ = s.repo.SetNodeUserRateCapability(nodeID, ns.userRate)
	// Plan 161: read by the native landing sync (user_rates only for >= 1).
	_ = s.repo.SetNodeLandingRateCapability(nodeID, ns.landingRate)
	// Plan 168: 0 = older agent (gost / nft path), 1 = tc, 2 = the kernel
	// cannot (probe reason kept for the admin view).
	_ = s.repo.SetNodeEntryRateCapability(nodeID, entryRateMode(ns), ns.entryRateTcErr)

	s.mu.RLock()
	onlineHook := s.onNodeOnline
	s.mu.RUnlock()
	if onlineHook != nil {
		go onlineHook(nodeID)
	}

	defer func() {
		close(done)
		wasCurrent := false
		s.mu.Lock()
		current, ok := s.nodes[nodeID]
		if ok && current == ns {
			delete(s.nodes, nodeID)
			// 记录节点离线时间
			s.nodeOfflineTime[nodeID] = time.Now().Unix()
			wasCurrent = true
		}
		delete(s.byConn, conn)
		s.mu.Unlock()
		if wasCurrent {
			// Only this session's commands: a newer session that registered
			// meanwhile keeps its own (plan 248).
			s.failPendingForSession(ns, "节点连接已断开")
			// Plan 248: skipped when a newer session registered meanwhile —
			// it owns the node's status (and the online hooks) now.
			if s.markNodeOffline(nodeID) {
				s.mu.RLock()
				offlineHook := s.onNodeOffline
				s.mu.RUnlock()
				if offlineHook != nil {
					go offlineHook(nodeID)
				}
			}
		}
		_ = conn.Close()
	}()

	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			s.logNodeSessionEnd(ns, err)
			return
		}
		ns.lastMsgAt.Store(time.Now().UnixNano())

		msg := decryptIfNeeded(payload, ns.crypto, secret)
		if s.tryResolvePending(nodeID, msg) {
			// Command replies (TcpPing, landing sync, client IPs, ...) belong
			// to the waiting caller only; never broadcast them.
			continue
		}

		var parsed struct {
			Type string `json:"type"`
		}
		if json.Unmarshal([]byte(msg), &parsed) == nil && parsed.Type != "" {
			switch parsed.Type {
			case "metric":
				// Agent 新版指标消息：{type:"metric", data:{...}}
				var envelope struct {
					Data json.RawMessage `json:"data"`
				}
				if err := json.Unmarshal([]byte(msg), &envelope); err == nil && len(envelope.Data) > 0 {
					// 解析 SystemInfo 并调用 hook
					var sysInfo SystemInfo
					sysOK := json.Unmarshal(envelope.Data, &sysInfo) == nil
					if sysOK {
						s.maybeHealNodeOnline(ns, time.Now()) // plan 248
						s.recordEgressDetection(ns, sysInfo.EgressIPFamily)
						s.recordIPv6RA(ns, sysInfo.IPv6RAStatus, sysInfo.IPv6RADetail)
						s.recordLeiKwan(ns, sysInfo.LeiKwan)
						s.recordLeiKwanHost(nodeID, sysInfo.LeiKwanHost)
						s.recordMachine(nodeID, sysInfo, time.Now())
						s.recordAddrs(ns, sysInfo.Addrs)
						s.recordEntryRate(ns, sysInfo.EntryRate)
						s.recordProtocolBlocks(ns, sysInfo.ProtocolBlocks)
						s.recordDNSCache(ns, sysInfo.DNSCache)
						s.recordProcHealth(ns, sysInfo.Procs)
						_ = s.repo.SetNodeLandingCapabilities(nodeID, sysInfo.LandingCapable, sysInfo.LandingEgress, sysInfo.LandingChain, sysInfo.LandingGuard, sysInfo.LandingConnMode, sysInfo.LandingUserLimits, sysInfo.LandingScanGuard, sysInfo.LandingReality, sysInfo.LandingVLESSEnc, sysInfo.LandingAnyTLS, sysInfo.LandingSnell, sysInfo.LandingMieru)
						s.recordLandingScan(ns, nodeID, sysInfo.LandingScanSeq)
						// 缓存服务连接数
						s.mu.Lock()
						s.serviceConnections[nodeID] = sysInfo.ServiceConnections
						s.serviceConnUpdateTime[nodeID] = time.Now().Unix()
						// 更新 service_name
						// Once per session/change, not on every 1 s report.
						if sysInfo.ServiceName != "" && sysInfo.ServiceName != ns.serviceName {
							if s.repo.UpdateNodeServiceName(nodeID, sysInfo.ServiceName) == nil {
								ns.serviceName = sysInfo.ServiceName
							}
						}
						// 缓存 forward 指标
						if len(sysInfo.ForwardMetrics) > 0 {
							s.forwardMetricsMu.Lock()
							for _, fm := range sysInfo.ForwardMetrics {
								// 初始化 forwardID 的 map（如果不存在）
								if s.forwardMetrics[fm.ForwardID] == nil {
									s.forwardMetrics[fm.ForwardID] = make(map[int64]*ForwardMetric)
								}
								// 按 nodeID 存储
								s.forwardMetrics[fm.ForwardID][fm.NodeID] = &fm
							}
							s.forwardMetricsMu.Unlock()
						}
						s.mu.Unlock()

						s.mu.RLock()
						onMetric := s.onNodeMetric
						s.mu.RUnlock()
						if onMetric != nil {
							go onMetric(nodeID, sysInfo)
						}
					}
					// 配额组包含活跃客户端 IP，仅供面板内存聚合，不广播给前端。
					var fwd []ForwardMetric
					if sysOK {
						fwd = sysInfo.ForwardMetrics
					}
					if ns.browserMetricDue(time.Now()) {
						s.broadcastMetric(nodeID, envelope.Data, fwd)
					}
				}
				continue
			case "ReportPublicIP":
				// Plan 147: new agents report their public addresses here (the
				// encrypted session) instead of plain HTTP. Same fill-empty rule
				// as /api/v1/node/report-ip: never overwrites an address.
				var envelope struct {
					Data struct {
						PublicIP   string `json:"public_ip"`
						PublicIPV4 string `json:"public_ip_v4"`
						PublicIPV6 string `json:"public_ip_v6"`
					} `json:"data"`
				}
				if json.Unmarshal([]byte(msg), &envelope) == nil {
					v4, v6 := envelope.Data.PublicIPV4, envelope.Data.PublicIPV6
					if v4 == "" && v6 == "" {
						v4 = envelope.Data.PublicIP
						if repo.PublicIPReportAddr(v4, "v6") != "" {
							v4, v6 = "", envelope.Data.PublicIP
						}
					}
					s.applyPublicIPReport(nodeID, v4, v6)
				}
				continue
			case "UpgradeProgress":
				s.broadcastAdminTyped(nodeID, "upgrade_progress", msg)
				s.reportUpgradeProgress(nodeID, msg) // plan 248: OTA tracking
				continue
			default:
				// Broadcast is a whitelist (metric / status / upgrade
				// progress). Late command replies and unknown agent
				// messages are dropped.
				continue
			}
		}

		// 兼容旧版 Agent：无 type 字段的系统信息消息
		if looksLikeSystemInfoMessage(msg) {
			var sysInfo SystemInfo
			if err := json.Unmarshal([]byte(msg), &sysInfo); err == nil {
				s.recordEgressDetection(ns, sysInfo.EgressIPFamily)
				s.recordIPv6RA(ns, sysInfo.IPv6RAStatus, sysInfo.IPv6RADetail)
				s.recordLeiKwan(ns, sysInfo.LeiKwan)
				s.recordLeiKwanHost(nodeID, sysInfo.LeiKwanHost)
				s.recordMachine(nodeID, sysInfo, time.Now())
				s.recordDNSCache(ns, sysInfo.DNSCache)
				_ = s.repo.SetNodeLandingCapabilities(nodeID, sysInfo.LandingCapable, sysInfo.LandingEgress, sysInfo.LandingChain, sysInfo.LandingGuard, sysInfo.LandingConnMode, sysInfo.LandingUserLimits, sysInfo.LandingScanGuard, sysInfo.LandingReality, sysInfo.LandingVLESSEnc, sysInfo.LandingAnyTLS, sysInfo.LandingSnell, sysInfo.LandingMieru)
				s.recordLandingScan(ns, nodeID, sysInfo.LandingScanSeq)
				// 缓存服务连接数
				s.mu.Lock()
				s.serviceConnections[nodeID] = sysInfo.ServiceConnections
				s.serviceConnUpdateTime[nodeID] = time.Now().Unix()
				s.mu.Unlock()

				s.mu.RLock()
				onMetric := s.onNodeMetric
				s.mu.RUnlock()
				if onMetric != nil {
					go onMetric(nodeID, sysInfo)
				}
				if ns.browserMetricDue(time.Now()) {
					s.broadcastMetric(nodeID, []byte(msg), sysInfo.ForwardMetrics)
				}
				continue
			}
		}
		// Anything else (untyped, unknown) is dropped: never broadcast.
	}
}

// metricDataForBroadcast is the metric data for non-admin and public sessions.
func metricDataForBroadcast(raw []byte) string {
	_, other := metricBroadcastVariants(raw)
	return other
}

func looksLikeSystemInfoMessage(msg string) bool {
	// Keep this as a cheap heuristic so that arbitrary JSON objects don't get
	// misclassified as metrics (SystemInfo unmarshal would otherwise succeed with
	// all-zero values).
	if strings.TrimSpace(msg) == "" {
		return false
	}
	if !strings.Contains(msg, "{") {
		return false
	}

	keys := []string{
		"\"uptime\"",
		"\"cpu_usage\"",
		"\"memory_usage\"",
		"\"disk_usage\"",
		"\"bytes_received\"",
		"\"bytes_transmitted\"",
		"\"net_in_speed\"",
		"\"net_out_speed\"",
		"\"tcp_conns\"",
		"\"udp_conns\"",
		"\"load1\"",
		"\"load5\"",
		"\"load15\"",
	}
	matched := 0
	for _, k := range keys {
		if strings.Contains(msg, k) {
			matched++
			if matched >= 3 {
				return true
			}
		}
	}
	return false
}

func (s *Server) SendCommand(nodeID int64, cmdType string, data interface{}, timeout time.Duration) (CommandResult, error) {
	return s.SendCommandContext(context.Background(), nodeID, cmdType, data, timeout)
}

// SendCommandContext is SendCommand that also gives up when ctx ends (plan
// 248: the OTA tracker stops waiting once the agent is back on the target).
func (s *Server) SendCommandContext(ctx context.Context, nodeID int64, cmdType string, data interface{}, timeout time.Duration) (CommandResult, error) {
	if s == nil {
		return CommandResult{}, errors.New("server not initialized")
	}
	if strings.TrimSpace(cmdType) == "" {
		return CommandResult{}, errors.New("command type is empty")
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	s.mu.RLock()
	ns, ok := s.nodes[nodeID]
	s.mu.RUnlock()
	if !ok || ns == nil || ns.conn == nil || ns.conn.conn == nil {
		return CommandResult{}, errors.New("节点不在线")
	}

	requestID := fmt.Sprintf("%d_%d", nodeID, time.Now().UnixNano())
	ch := make(chan CommandResult, 1)

	s.mu.Lock()
	s.pending[requestID] = pendingRequest{nodeID: nodeID, session: ns, ch: ch}
	s.mu.Unlock()

	cleanup := func() {
		s.mu.Lock()
		if p, exists := s.pending[requestID]; exists {
			delete(s.pending, requestID)
			close(p.ch)
		}
		s.mu.Unlock()
	}

	cmdPayload := map[string]interface{}{
		"type":      cmdType,
		"data":      annotateRuntimeRevs(cmdType, data),
		"requestId": requestID,
	}
	rawCmd, err := json.Marshal(cmdPayload)
	if err != nil {
		cleanup()
		return CommandResult{}, err
	}

	messageData := rawCmd
	if ns.crypto != nil {
		encrypted, err := ns.crypto.Encrypt(rawCmd)
		if err != nil {
			cleanup()
			return CommandResult{}, err
		}
		wrapper := map[string]interface{}{
			"encrypted": true,
			"data":      encrypted,
			"timestamp": time.Now().UnixMilli(),
		}
		messageData, err = json.Marshal(wrapper)
		if err != nil {
			cleanup()
			return CommandResult{}, err
		}
	}

	counter, ok := s.commandsSent.Load(nodeID)
	if !ok {
		counter, _ = s.commandsSent.LoadOrStore(nodeID, new(atomic.Int64))
	}
	counter.(*atomic.Int64).Add(1)
	ns.conn.mu.Lock()
	_ = ns.conn.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
	err = ns.conn.conn.WriteMessage(websocket.TextMessage, messageData)
	_ = ns.conn.conn.SetWriteDeadline(time.Time{})
	ns.conn.mu.Unlock()
	if err != nil {
		cleanup()
		return CommandResult{}, err
	}

	select {
	case result, ok := <-ch:
		if !ok {
			return CommandResult{}, errors.New("命令通道已关闭")
		}
		if !result.Success {
			if strings.TrimSpace(result.Message) == "" {
				result.Message = "命令执行失败"
			}
			return result, errors.New(result.Message)
		}
		return result, nil
	case <-time.After(timeout):
		cleanup()
		return CommandResult{}, errors.New("等待节点响应超时")
	case <-ctx.Done():
		cleanup()
		return CommandResult{}, ctx.Err()
	}
}

// tryResolvePending hands a command reply to its waiter. It returns true for
// every message carrying a requestId (answered, late or mismatched): such a
// message is a reply and must not be processed or broadcast any further.
func (s *Server) tryResolvePending(nodeID int64, message string) bool {
	if s == nil || strings.TrimSpace(message) == "" {
		return false
	}

	// 快速短路：指标消息永远不含 requestId，跳过完整 JSON 解析
	if !strings.Contains(message, "\"requestId\"") {
		return false
	}

	var resp commandResponse
	if err := json.Unmarshal([]byte(message), &resp); err != nil {
		return false
	}
	if strings.TrimSpace(resp.RequestID) == "" {
		return false
	}

	s.mu.Lock()
	p, ok := s.pending[resp.RequestID]
	if ok {
		delete(s.pending, resp.RequestID)
	}
	s.mu.Unlock()
	if !ok {
		return true
	}
	if p.nodeID != nodeID {
		select {
		case p.ch <- CommandResult{Type: resp.Type, Success: false, Message: "节点响应与请求不匹配"}:
		default:
		}
		close(p.ch)
		return true
	}

	result := CommandResult{
		Type:    resp.Type,
		Success: resp.Success,
		Message: resp.Message,
	}
	if len(resp.Data) > 0 {
		var data map[string]interface{}
		if err := json.Unmarshal(resp.Data, &data); err == nil {
			result.Data = data
		}
	}

	select {
	case p.ch <- result:
	default:
	}
	close(p.ch)
	return true
}

// failPendingForSession fails the commands written to ns: their replies can no
// longer arrive on it. Commands of another (newer) session of the node stay.
func (s *Server) failPendingForSession(ns *nodeSession, message string) {
	if s == nil || ns == nil {
		return
	}

	type pair struct {
		id string
		pr pendingRequest
	}
	items := make([]pair, 0)

	s.mu.Lock()
	for id, pr := range s.pending {
		if pr.session != ns {
			continue
		}
		items = append(items, pair{id: id, pr: pr})
		delete(s.pending, id)
	}
	s.mu.Unlock()

	for _, item := range items {
		select {
		case item.pr.ch <- CommandResult{Success: false, Message: message}:
		default:
		}
		close(item.pr.ch)
	}
}

func decryptIfNeeded(payload []byte, crypto *security.AESCrypto, secret string) string {
	text := string(payload)
	var wrap encryptedMessage
	if err := json.Unmarshal(payload, &wrap); err != nil || !wrap.Encrypted || strings.TrimSpace(wrap.Data) == "" {
		return text
	}

	// 优先使用缓存的 crypto 实例
	c := crypto
	if c == nil && strings.TrimSpace(secret) != "" {
		c, _ = security.NewAESCrypto(secret)
	}
	if c == nil {
		return text
	}
	plain, err := c.Decrypt(wrap.Data)
	if err != nil {
		return text
	}
	return string(plain)
}

func parseIntDefault(v string, fallback int) int {
	x, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return x
}

func startKeepalive(cw *connWrap, done <-chan struct{}) {
	if cw == nil || cw.conn == nil {
		return
	}
	ticker := time.NewTicker(wsPingPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			cw.mu.Lock()
			_ = cw.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
			err := cw.conn.WriteMessage(websocket.PingMessage, nil)
			_ = cw.conn.SetWriteDeadline(time.Time{})
			cw.mu.Unlock()
			if err != nil {
				msg := err.Error()
				cw.keepaliveErr.Store(&msg)
				_ = cw.conn.Close()
				return
			}
		}
	}
}

// cleanupStaleMetrics 定期清理过期节点的指标数据（离线超过 10 分钟）
func (s *Server) cleanupStaleMetrics(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		s.pruneMachineStats(time.Now())
		s.mu.Lock()
		now := time.Now().Unix()
		offlineTimeout := int64(10 * 60) // 10 分钟

		// 清理离线超过 10 分钟的节点的 forwardMetrics
		for nodeID, offlineTime := range s.nodeOfflineTime {
			if now-offlineTime > offlineTimeout {
				// 清理该节点的所有 forward 指标
				s.forwardMetricsMu.Lock()
				for forwardID, nodeMetrics := range s.forwardMetrics {
					if _, exists := nodeMetrics[nodeID]; exists {
						delete(nodeMetrics, nodeID)
						// 如果该 forward 没有其他节点的指标了，删除整个 entry
						if len(nodeMetrics) == 0 {
							delete(s.forwardMetrics, forwardID)
						}
					}
				}
				s.forwardMetricsMu.Unlock()

				// 清理离线时间记录
				delete(s.nodeOfflineTime, nodeID)
			}
		}
		s.mu.Unlock()
		s.healStaleOnline(time.Now()) // plan 248
	}
}

// Called by the session read loop; unchanged telemetry never issues a DB update.
func (s *Server) recordEgressDetection(ns *nodeSession, family string) {
	if family != "v4" && family != "v6" && family != "dual" {
		return
	}
	if ns.egressDetected == family {
		return
	}
	if err := s.repo.UpdateNodeEgressDetected(ns.nodeID, family, time.Now().UnixMilli()); err != nil {
		log.Printf("node %d egress detection: %v", ns.nodeID, err)
		return
	}
	ns.egressDetected = family
}

func (s *Server) recordIPv6RA(ns *nodeSession, reported *string, detail string) {
	// Missing means an older agent; explicit empty clears a previous warning.
	if reported == nil {
		return
	}
	status := *reported
	if status != "" && status != "ok" && status != "warn" && status != "error" {
		return
	}
	if runes := []rune(detail); len(runes) > 300 {
		detail = string(runes[:300])
	}
	if ns.ipv6RARecorded && ns.ipv6RAStatus == status && ns.ipv6RADetail == detail {
		return
	}
	if err := s.repo.UpdateNodeIPv6RA(ns.nodeID, status, detail, time.Now().UnixMilli()); err != nil {
		log.Printf("node %d IPv6 RA detection: %v", ns.nodeID, err)
		return
	}
	ns.ipv6RAStatus, ns.ipv6RADetail = status, detail
	ns.ipv6RARecorded = true
}

// RuntimeRevsCapable reports whether the node's current agent session reports
// runtime revisions (ListServices `revs`), i.e. a reconnect may skip unchanged
// objects (plan 138).
func (s *Server) RuntimeRevsCapable(nodeID int64) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ns := s.nodes[nodeID]
	return ns != nil && ns.runtimeRevs > 0
}

// UserRateCapable reports whether the node's current agent session applies
// a forward service's metadata.userLimiter together with its own limiter
// (plan 159).
func (s *Server) UserRateCapable(nodeID int64) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ns := s.nodes[nodeID]
	return ns != nil && ns.userRate > 0
}

// ChainSwapCapable reports whether the node's current agent session swaps a
// chain on UpdateChains without a window (in-place node reorder or one atomic
// store, plan 165). Only such nodes get 最优 reorders and UpdateChains
// redeploys; others keep DeleteChains + AddChains and the static order.
func (s *Server) ChainSwapCapable(nodeID int64) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ns := s.nodes[nodeID]
	return ns != nil && ns.chainSwap > 0
}

// WarmPoolCapable reports whether the node's current agent session takes
// SetWarmPools and the per-rule warmPool handler key (plan 244).
func (s *Server) WarmPoolCapable(nodeID int64) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ns := s.nodes[nodeID]
	return ns != nil && ns.warmPool > 0
}

// WarmPoolVersion is the node's current agent warmPool handshake value (0 =
// not capable; 1 = plan 244/249 fixed sizes ≤ 4; 2 = plan 264 adaptive floor
// / ceiling + idleSleepS / cap).
func (s *Server) WarmPoolVersion(nodeID int64) int {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ns := s.nodes[nodeID]
	if ns == nil {
		return 0
	}
	return ns.warmPool
}

// MonitorPortCapable reports whether the node's current agent session takes
// MonitorPort (plan 255 检测端口, handshake monitorPort=1).
func (s *Server) MonitorPortCapable(nodeID int64) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ns := s.nodes[nodeID]
	return ns != nil && ns.monitorPort > 0
}

// WarmPoolNodes lists the connected nodes that are warm-pool capable.
func (s *Server) WarmPoolNodes() []int64 {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]int64, 0, len(s.nodes))
	for id, ns := range s.nodes {
		if ns != nil && ns.warmPool > 0 {
			out = append(out, id)
		}
	}
	return out
}

// DestOrderCapable reports whether the node's current agent session honours a
// per-destination node order on chain hops (plan 180, handshake destOrder=1;
// such agents also swap chains without a gap). Others keep the tunnel order.
func (s *Server) DestOrderCapable(nodeID int64) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ns := s.nodes[nodeID]
	return ns != nil && ns.destOrder > 0 && ns.chainSwap > 0
}

// IPKeyCapable reports whether the node's current agent session counts a
// client IPv6 /64 as one IP and keys sharedIps entries itself (plan 231,
// handshake ipKey=1). Older agents compare raw addresses: they get raw
// shared lists.
func (s *Server) IPKeyCapable(nodeID int64) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ns := s.nodes[nodeID]
	return ns != nil && ns.ipKey > 0
}

// NodeOnline reports whether the node has a live agent session.
func (s *Server) NodeOnline(nodeID int64) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.nodes[nodeID] != nil
}

// CommandsSent is the number of commands written to a node since the panel
// started (memory only; used to report the cost of a reconnect redeploy).
func (s *Server) CommandsSent(nodeID int64) int64 {
	if s == nil {
		return 0
	}
	if v, ok := s.commandsSent.Load(nodeID); ok {
		return v.(*atomic.Int64).Load()
	}
	return 0
}

// SessionStartedAt is when the node's current agent session began (zero when
// the node is not connected).
func (s *Server) SessionStartedAt(nodeID int64) time.Time {
	if s == nil {
		return time.Time{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if ns := s.nodes[nodeID]; ns != nil {
		return ns.startedAt
	}
	return time.Time{}
}
