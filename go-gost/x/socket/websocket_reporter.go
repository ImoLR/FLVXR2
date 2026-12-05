package socket

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-gost/x/atomicfile"
	"github.com/go-gost/x/config"
	"github.com/go-gost/x/dnscache"
	"github.com/go-gost/x/internal/util/crypto"
	"github.com/go-gost/x/landing"
	"github.com/go-gost/x/logsafe"
	"github.com/go-gost/x/machineprotect"
	"github.com/go-gost/x/monitorport"
	"github.com/go-gost/x/nodeaddr"
	"github.com/go-gost/x/panelconn"
	"github.com/go-gost/x/registry"
	"github.com/go-gost/x/service"
	"github.com/go-gost/x/stats"
	"github.com/go-gost/x/traffic"
	"github.com/go-gost/x/warmpool"
	"github.com/gorilla/websocket"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/load"
	"github.com/shirou/gopsutil/v3/mem"
	psnet "github.com/shirou/gopsutil/v3/net"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// SystemInfo 系统信息结构体
type SystemInfo struct {
	LandingCapable         bool                      `json:"landing_capable"`
	LandingEgress          int                       `json:"landing_egress,omitempty"`
	LandingChain           int                       `json:"landing_chain,omitempty"`
	LandingGuard           int                       `json:"landing_guard,omitempty"`
	LandingConnMode        int                       `json:"landing_conn_mode,omitempty"`
	LandingUserLimits      int                       `json:"landing_user_limits,omitempty"`
	LandingScanGuard       int                       `json:"landing_scan_guard,omitempty"` // plan 202: 禁止端口扫描
	LandingScanSeq         int64                     `json:"landing_scan_seq,omitempty"`   // plan 202: highest unrecorded scan hit seq (panel syncs at once)
	LandingReality         int                       `json:"landing_reality,omitempty"`    // plan 227: RealityProbe + reality_pins
	LandingVLESSEnc        int                       `json:"landing_vless_enc,omitempty"`  // plan 253: VLESS Encryption inbound + outbounds
	LandingAnyTLS          int                       `json:"landing_anytls,omitempty"`     // plan 274: public AnyTLS landing inbound
	LandingSnell           int                       `json:"landing_snell,omitempty"`      // plan 317: public Snell landing inbound
	LandingMieru           int                       `json:"landing_mieru,omitempty"`      // plan 317: public Mieru landing inbound (TCP + UDP)
	LeiKwan                *LeiKwanReport            `json:"leikwan,omitempty"`
	LeiKwanHost            *LeiKwanHostReport        `json:"leikwanHost,omitempty"` // plan 269: only when due (≤ 1/min, ≥ every 5 min)
	EgressIPFamily         string                    `json:"egress_ip_family,omitempty"`
	IPv6RAStatus           string                    `json:"ipv6_ra_status"`
	IPv6RADetail           string                    `json:"ipv6_ra_detail,omitempty"`
	DNSCache               *dnscache.Status          `json:"dns_cache,omitempty"` // plan 240: local DNS cache check (≤ 1 / 10 min)
	Uptime                 uint64                    `json:"uptime"`
	BytesReceived          uint64                    `json:"bytes_received"`
	BytesTransmitted       uint64                    `json:"bytes_transmitted"`
	PeriodBytesReceived    uint64                    `json:"period_bytes_received"`    // 周期内接收流量
	PeriodBytesTransmitted uint64                    `json:"period_bytes_transmitted"` // 周期内发送流量
	BaselineRecordedAt     int64                     `json:"baseline_recorded_at"`     // 基线时间戳
	NextResetAt            int64                     `json:"next_reset_at"`            // 下次归零时间戳
	RenewalCycle           string                    `json:"renewal_cycle,omitempty"`  // 续费周期
	CPUUsage               float64                   `json:"cpu_usage"`
	MemoryUsage            float64                   `json:"memory_usage"`
	DiskUsage              float64                   `json:"disk_usage"`
	Load1                  float64                   `json:"load1"`
	Load5                  float64                   `json:"load5"`
	Load15                 float64                   `json:"load15"`
	TCPConns               int64                     `json:"tcp_conns"`
	UDPConns               int64                     `json:"udp_conns"`
	MachineConns           *machineprotect.Conns     `json:"machine_conns,omitempty"`   // 整机连接数（每 5 秒一次）
	MachineProtect         *machineprotect.Protect   `json:"machine_protect,omitempty"` // 整机连接保护状态
	Addrs                  *nodeaddr.Report          `json:"addrs,omitempty"`           // 网卡公网地址，仅变化时（plan 142）
	EntryRate              *landing.EntryRateStatus  `json:"entry_rate,omitempty"`      // 入口 tc 限速状态，仅变化时（plan 168）
	ProtocolBlocks         *ProtocolBlockReport      `json:"protocol_blocks,omitempty"` // 协议拦截计数，会话首条 + 变化时（plan 182）
	NetInSpeed             int64                     `json:"net_in_speed"`
	NetOutSpeed            int64                     `json:"net_out_speed"`
	ServiceName            string                    `json:"service_name,omitempty"` // 服务名
	ServiceConnections     map[string]int            `json:"serviceConnections"`
	ForwardMetrics         []ForwardMetric           `json:"forward_metrics,omitempty"` // 转发规则指标
	QuotaGroups            []service.QuotaGroupUsage `json:"quotaGroups,omitempty"`
	WarmPool               *warmpool.Report          `json:"warm_pool,omitempty"` // 预热池计数，每分钟一次（plan 244）
}

// ProtocolBlockReport (plan 182): connections the protocol filter closed since
// the agent started, per kind. Sent in the first metric of a session and then
// only when a counter changed (the panel keeps the latest in memory).
//
// Plan 283: QUIC = UDP sessions closed for a QUIC Initial (屏蔽 TLS). Always
// sent by agents that have the check, so the panel shows the number only for
// them (older agents leave the key out).
type ProtocolBlockReport struct {
	HTTP  uint64 `json:"http"`
	TLS   uint64 `json:"tls"`
	SOCKS uint64 `json:"socks"`
	Other uint64 `json:"other"`
	QUIC  uint64 `json:"quic"`
}

func (w *WebSocketReporter) protocolBlocksReport() *ProtocolBlockReport {
	h, t, s, o, q := service.ProtocolBlockCounts()
	cur := ProtocolBlockReport{HTTP: h, TLS: t, SOCKS: s, Other: o, QUIC: q}
	if w.blocksSent != nil && *w.blocksSent == cur {
		return nil
	}
	w.blocksSent = &cur
	return &cur
}

// ForwardMetric 转发规则指标（与 stats 包保持一致）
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

// NetworkStats 网络统计信息
type NetworkStats struct {
	BytesReceived    uint64 `json:"bytes_received"`
	BytesTransmitted uint64 `json:"bytes_transmitted"`
	BytesRecvDelta   uint64 `json:"bytes_recv_delta"`
	BytesSentDelta   uint64 `json:"bytes_sent_delta"`
}

// CPUInfo CPU信息
type CPUInfo struct {
	Usage float64 `json:"usage"`
}

// MemoryInfo 内存信息
type MemoryInfo struct {
	Usage float64 `json:"usage"`
}

// DiskInfo 磁盘信息
type DiskInfo struct {
	Usage float64 `json:"usage"`
}

// LoadInfo 负载信息
type LoadInfo struct {
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
}

// ConnectionInfo 连接信息
type ConnectionInfo struct {
	TCPConns int64 `json:"tcp_conns"`
	UDPConns int64 `json:"udp_conns"`
}

// CommandMessage 命令消息结构体
type CommandMessage struct {
	Type      string      `json:"type"`
	Data      interface{} `json:"data"`
	RequestId string      `json:"requestId,omitempty"`
}

// CommandResponse 命令响应结构体
type CommandResponse struct {
	Type      string      `json:"type"`
	Success   bool        `json:"success"`
	Message   string      `json:"message"`
	Data      interface{} `json:"data,omitempty"`
	RequestId string      `json:"requestId,omitempty"`
}

// TcpPingRequest TCP ping请求结构体
type TcpPingRequest struct {
	IP        string `json:"ip"`
	Port      int    `json:"port"`
	Count     int    `json:"count"`
	Timeout   int    `json:"timeout"` // 超时时间(毫秒)
	RequestId string `json:"requestId,omitempty"`
	// Graceful (plan 259): close each connected attempt only after the peer
	// closed it (bounded, see closeProbeConn) instead of an immediate RST.
	// The panel sets it for line-monitor custom targets (systemd Accept=yes
	// check ports cannot count a connection reset before it was accepted).
	// Older panels never send it; older agents ignore it.
	Graceful bool `json:"graceful,omitempty"`
}

// TcpPingResponse TCP ping响应结构体
type TcpPingResponse struct {
	IP           string  `json:"ip"`
	Port         int     `json:"port"`
	Success      bool    `json:"success"`
	AverageTime  float64 `json:"averageTime"` // 平均连接时间(ms)
	PacketLoss   float64 `json:"packetLoss"`  // 连接失败率(%)
	ErrorMessage string  `json:"errorMessage,omitempty"`
	// ErrorKind (plan 255): why every attempt failed — refused (reachable,
	// nothing listening), timeout, unreach or dns; "" when unknown or OK.
	// Older panels ignore it.
	ErrorKind string `json:"errorKind,omitempty"`
	RequestId string `json:"requestId,omitempty"`
}

// ServiceMonitorCheckRequest service monitor check request.
type ServiceMonitorCheckRequest struct {
	MonitorID  int64  `json:"monitorId"`
	Type       string `json:"type"` // tcp|icmp
	Target     string `json:"target"`
	TimeoutSec int    `json:"timeoutSec"`
}

// ServiceMonitorCheckResult node-executed check output.
// CommandResponse.Success indicates command execution status.
// Actual check success is represented by this struct.
type ServiceMonitorCheckResult struct {
	MonitorID    int64   `json:"monitorId"`
	Success      bool    `json:"success"`
	LatencyMs    float64 `json:"latencyMs"`
	StatusCode   int     `json:"statusCode,omitempty"`
	ErrorMessage string  `json:"errorMessage,omitempty"`
}

const (
	reporterReadWait  = 60 * time.Second
	reporterWriteWait = 5 * time.Second
	initialBackoff    = 2 * time.Second // 重连初始退避
	maxBackoff        = 2 * time.Minute // 重连最大退避
)

// wsPingInterval 独立 WebSocket ping 间隔（变量仅供测试缩短）
var wsPingInterval = 20 * time.Second

type WebSocketReporter struct {
	configPath         string
	sessionEnded       bool // guarded by connMutex; count a failed session at most once
	reconnectRequested bool // guarded by connMutex; reconnectPanel asked for a fresh session
	routineLogs        logsafe.RoutineLogger
	leikwan            leiKwanDetector
	lkHost             *lkHostManager // plan 269 利群主机接管 (nil off linux)
	egress             egressDetector
	ipv6RA             ipv6RADetector
	dnsCache           dnsCacheDetector
	url                string
	addr               string         // 保存服务器地址
	secret             string         // 保存密钥
	version            string         // 保存版本号
	nodeID             int64          // 节点 ID
	failover           *panelFailover // plan 122: candidate order, cooldowns, last healthy IP
	session            panelSessionInfo
	lastPongAt         atomic.Int64 // unix nanos of the last pong to our pings (current session)
	lastRecvAt         atomic.Int64 // unix nanos of the last frame received from the panel (current session)
	sessionCause       sessionCause // guarded by connMutex; first event that ended the current session (plan 138)
	conn               *websocket.Conn
	curBackoff         time.Duration // 当前重连退避间隔
	pingInterval       time.Duration
	configInterval     time.Duration
	ctx                context.Context
	cancel             context.CancelFunc
	connected          bool
	connecting         bool                     // 正在连接状态
	connMutex          sync.Mutex               // 连接状态锁
	aesCrypto          *crypto.AESCrypto        // AES 加密器
	publicIPReported   bool                     // 是否已上报公网 IP
	serviceName        string                   // 服务名
	nftablesMgr        NftablesManagerInterface // nftables manager (platform-specific)
	nftRef             atomic.Pointer[nftablesRef]
	protector          *machineprotect.Protector // the one machine protection loop (plan 118)
	machineSentSeq     uint64                    // last protection sample sent on this connection
	addrs              addrReporter              // interface addresses for node DDNS (plan 142)
	addrsSentSeq       uint64                    // last address report sent on this connection
	entryRateSentSeq   uint64                    // last entry rate status sent on this connection (plan 168)
	blocksSent         *ProtocolBlockReport      // last protocol-filter counters sent on this connection (plan 182)
	warmReportAt       time.Time                 // last warm_pool counters sent (plan 244)
	publicIPOnce       sync.Once
	publicIP           *publicIPChecker // plan 334: periodic public-IP check (public_ip_check.go)
}

var wsDial = func(ctx context.Context, dialer *websocket.Dialer, rawURL string) (*websocket.Conn, *http.Response, error) {
	return dialer.DialContext(ctx, rawURL, nil)
}

// NewWebSocketReporter 创建一个新的WebSocket报告器
func NewWebSocketReporter(serverURL string, secret string) *WebSocketReporter {
	ctx, cancel := context.WithCancel(context.Background())

	// 创建 AES 加密器
	aesCrypto, err := crypto.NewAESCrypto(secret)
	if err != nil {
		fmt.Printf("❌ 创建 AES 加密器失败: %v\n", err)
		aesCrypto = nil
	} else {
		fmt.Printf("🔐 AES 加密器创建成功\n")
	}

	return &WebSocketReporter{
		url:            serverURL,
		curBackoff:     initialBackoff,   // 当前退避间隔
		pingInterval:   1 * time.Second,  // 指标上报间隔（每秒采集）
		configInterval: 10 * time.Minute, // 配置上报间隔
		ctx:            ctx,
		cancel:         cancel,
		connected:      false,
		connecting:     false,
		aesCrypto:      aesCrypto,
		failover:       newPanelFailover(),
	}
}

// Start 启动WebSocket报告器
func (w *WebSocketReporter) Start() {
	if w.nodeID != 36 {
		// Plan 168: a machine that cannot (or must not) shape entry limits
		// drops a tree kept from an earlier run before the first tick.
		if entryRateProbeResult() != "" {
			landing.Default().DisableEntryRates()
		}
		go landing.Default().Run(w.ctx)
	}
	go w.egress.run(w.ctx, (&net.Dialer{}).DialContext)
	w.ipv6RA.onTick = w.addrs.refresh
	go w.ipv6RA.run(w.ctx)
	go w.dnsCache.run(w.ctx)
	go w.addrs.run(w.ctx)
	if w.lkHost == nil {
		stateDir := "/etc/flvx_agent"
		if w.configPath != "" {
			stateDir = filepath.Dir(w.configPath)
		}
		w.lkHost = newLKHostManager(stateDir)
	}
	go w.lkHost.runLoop(w.ctx)
	if w.protector != nil {
		go w.protector.Run(w.ctx)
	}
	go w.publicIPCheck().run(w.ctx) // plan 334
	go w.run()
}

// Stop 停止WebSocket报告器
func (w *WebSocketReporter) Stop() {
	w.cancel()
	w.connMutex.Lock()
	if w.conn != nil {
		w.conn.Close()
	}
	w.connMutex.Unlock()
	// Plan 161: no per-user landing 速率 objects outlive the agent (a rollback
	// to an older agent must not keep enforcing them); rebuilt at the next start.
	if w.nodeID != 36 {
		landing.Default().ReleaseRates(3 * time.Second)
	}
}

// backoffWithJitter 返回带随机抖动的退避时间（±25%）
func backoffWithJitter(base time.Duration) time.Duration {
	jitter := time.Duration(float64(base) * (0.75 + rand.Float64()*0.5))
	return jitter
}

// run 主运行循环
//
// One dial round at a time (connect), then one session (handleConnection). A
// session that never answered the hello ping, stalled or ended within
// panelHealthyAfter counts as a failed attempt: its candidate cools down and
// the backoff keeps growing, so the next round starts with another candidate.
func (w *WebSocketReporter) run() {
	for {
		select {
		case <-w.ctx.Done():
			return
		default:
		}
		// 检查连接状态，避免重复连接
		w.connMutex.Lock()
		needConnect := !w.connected && !w.connecting
		w.connMutex.Unlock()

		if needConnect {
			if err := w.connect(); err != nil {
				if w.ctx.Err() != nil {
					return
				}
				wait := backoffWithJitter(w.curBackoff)
				runtimeLogs.Logf("websocket-connect", networkErrorFingerprint("connect", err),
					"❌ WebSocket连接失败: %v；将按指数退避重试", err)
				w.growBackoff()
				if !w.sleepCtx(wait) {
					return
				}
				continue
			}
			// 连接成功：只在此前失败过时记录一次恢复。
			runtimeLogs.Recoverf("websocket-connect", "✅ WebSocket连接已恢复")
		}

		w.connMutex.Lock()
		connected := w.connected
		w.connMutex.Unlock()
		if !connected {
			if !w.sleepCtx(backoffWithJitter(w.curBackoff)) {
				return
			}
			continue
		}
		out := w.handleConnection()
		if w.ctx.Err() != nil {
			return
		}
		if !w.afterSession(out) {
			return
		}
	}
}

func (w *WebSocketReporter) growBackoff() {
	// 指数退避：翻倍当前退避间隔，上限 maxBackoff
	w.curBackoff *= 2
	if w.curBackoff > maxBackoff {
		w.curBackoff = maxBackoff
	}
	if w.curBackoff < initialBackoff {
		w.curBackoff = initialBackoff
	}
}

// sleepCtx waits d unless the reporter stops first (false).
func (w *WebSocketReporter) sleepCtx(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-w.ctx.Done():
		return false
	}
}

// afterSession books a finished session; false when the reporter is stopping.
func (w *WebSocketReporter) afterSession(out sessionOutcome) bool {
	s := out.session
	switch {
	case out.reason == sessionStopped:
		return false
	case out.reason == sessionRequested:
		// Deliberate reconnect (e.g. panel IP family changed): no penalty.
		return true
	case out.reason == sessionSwitch:
		// The primary scheme answered the probe: reconnect now, primary first.
		return true
	case out.healthy:
		w.failover.healthy(s.scheme, s.target.hostPort, s.target.host, s.ip)
		w.curBackoff = initialBackoff
		runtimeLogs.Reset("panel-session")
		return true
	}
	w.failover.fail(s.scheme, s.target.hostPort, s.ip)
	wait := backoffWithJitter(w.curBackoff)
	w.growBackoff()
	runtimeLogs.Logf("panel-session", string(out.reason)+"|"+s.scheme+"|"+s.ip.String(),
		"⚠️ 面板会话不可用（%s，持续 %.0f 秒，%s @%s），%.0f 秒后换下一个地址重连",
		out.reason.text(), out.duration.Seconds(), strings.ToUpper(s.scheme), s.ip, wait.Seconds())
	return w.sleepCtx(wait)
}

// connect 建立WebSocket连接（一轮拨号，见 panel_failover.go）
func (w *WebSocketReporter) connect() error {
	w.connMutex.Lock()
	// 如果已经在连接中或已连接，直接返回
	if w.connecting || w.connected {
		w.connMutex.Unlock()
		return nil
	}
	// 设置连接中状态
	w.connecting = true

	// 重新读取 config.json 获取最新的协议配置
	type LocalConfig struct {
		PanelIPFamily string `json:"panel_ip_family"`
		Addr          string `json:"addr"`
		Secret        string `json:"secret"`
		Http          int    `json:"http"`
		Tls           int    `json:"tls"`
		Socks         int    `json:"socks"`
		BlockOther    int    `json:"block_other"`
		ServiceName   string `json:"service_name"`
	}

	var cfg LocalConfig
	// 先尝试从当前工作目录读取，再尝试默认路径
	var cfgErr error
	for _, path := range agentConfigPaths() {
		if b, err := os.ReadFile(path); err == nil {
			if err := json.Unmarshal(b, &cfg); err != nil {
				cfgErr = err
				break
			}
			w.configPath = path
			if cfg.ServiceName != "" {
				w.serviceName = cfg.ServiceName
			}
			break
		}
	}
	w.connMutex.Unlock()
	defer func() {
		w.connMutex.Lock()
		w.connecting = false
		w.connMutex.Unlock()
	}()
	if cfgErr != nil {
		return cfgErr
	}

	if _, err := panelconn.Default.SetMode(cfg.PanelIPFamily); err != nil {
		return err
	}
	target := parsePanelTarget(w.addr)
	query := buildWebSocketQuery(w.secret, w.version, cfg.Http, cfg.Tls, cfg.Socks, cfg.BlockOther) + entryRateQuery(w.nodeID) + phoneAccessQuery()

	// The dial runs without connMutex: writers of the previous session fail
	// fast ("连接未建立") instead of waiting for a slow round, and Stop()
	// cancels the round through w.ctx.
	res, err := w.dialPanelRound(w.ctx, *websocket.DefaultDialer, target, query)
	if err != nil {
		return err
	}
	conn := res.conn

	w.connMutex.Lock()
	defer w.connMutex.Unlock()
	if w.ctx.Err() != nil {
		conn.Close()
		return w.ctx.Err()
	}
	// 如果在连接过程中已经有连接了，关闭新连接
	if w.conn != nil && w.connected {
		conn.Close()
		return nil
	}

	w.conn = conn
	w.connected = true
	w.sessionEnded = false
	w.reconnectRequested = false
	w.machineSentSeq = 0 // the first metric of a new session carries the latest sample
	w.addrsSentSeq = 0   // ... and the current address report
	w.entryRateSentSeq = 0
	w.blocksSent = nil
	w.session = panelSessionInfo{target: target, scheme: res.scheme, ip: res.ip, startedAt: time.Now()}
	// Plan 334: the previous session's last panel frame tells whether its last
	// public-IP report can have arrived (read before the reset below).
	prevRecv := w.lastRecvAt.Load()
	w.lastPongAt.Store(0)
	w.lastRecvAt.Store(0)
	w.sessionCause = sessionCause{}
	_ = conn.SetReadDeadline(time.Now().Add(reporterReadWait))
	conn.SetPingHandler(func(appData string) error {
		w.lastRecvAt.Store(time.Now().UnixNano())
		_ = conn.SetReadDeadline(time.Now().Add(reporterReadWait))
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(reporterWriteWait))
	})
	conn.SetPongHandler(func(string) error {
		now := time.Now().UnixNano()
		w.lastPongAt.Store(now)
		w.lastRecvAt.Store(now)
		return conn.SetReadDeadline(time.Now().Add(reporterReadWait))
	})

	// 设置关闭处理器来检测连接状态
	w.conn.SetCloseHandler(func(code int, text string) error {
		w.connMutex.Lock()
		w.noteSessionCauseLocked(conn, causeCloseFrame, &websocket.CloseError{Code: code, Text: text})
		w.connected = false
		w.sessionEnded = true // a received close frame is a deliberate server close
		w.connMutex.Unlock()
		return nil
	})

	extra := ""
	if n := w.failover.attemptCount(); n > 1 {
		extra = fmt.Sprintf(", attempts=%d", n)
	}
	fmt.Printf("✅ WebSocket 连接建立成功 (%s, remote=%s %s, http=%d, tls=%d, socks=%d%s)\n", sanitizeWebSocketURL(res.url), panelconn.Family(conn.RemoteAddr()), conn.RemoteAddr(), cfg.Http, cfg.Tls, cfg.Socks, extra)

	// 如果 node_id 未配置，尝试从面板获取并初始化基线管理器
	if w.nodeID <= 0 {
		w.fetchAndSaveNodeID()
	}

	// Initialize nftables manager (Linux-only)
	w.initNftablesManager()
	w.ipv6RA.detect()

	// Do not hold up the WS reader/keepalive on public IP discovery. Every new
	// session runs one plan 334 check (public_ip_check.go): a changed address,
	// or a report that may have died with the previous session, is sent at
	// once; unchanged values only when the old on-connect report is due (plan
	// 138: after publicIPReportEvery or from another local address).
	var prevAt time.Time
	if prevRecv > 0 {
		prevAt = time.Unix(0, prevRecv)
	}
	w.publicIPCheck().sessionStart(prevAt)
	go reportPublicIPsOnConnect(w, publicIPReportDue(conn.LocalAddr(), time.Now()))

	return nil
}

const publicIPReportEvery = 10 * time.Minute

var publicIPReportMu sync.Mutex
var publicIPLastReport time.Time
var publicIPLastLocal string

func localHost(a net.Addr) string {
	if a == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(a.String())
	if err != nil {
		return a.String()
	}
	return host
}

func publicIPReportDue(local net.Addr, now time.Time) bool {
	publicIPReportMu.Lock()
	defer publicIPReportMu.Unlock()
	host := localHost(local)
	if !publicIPLastReport.IsZero() && now.Sub(publicIPLastReport) < publicIPReportEvery && host == publicIPLastLocal {
		return false
	}
	publicIPLastReport, publicIPLastLocal = now, host
	return true
}

// reportPublicIPsOnConnect runs once per session: the plan 334 checker runs a
// connect round (panel whoami per family, the third-party lookup only for a
// family the panel could not answer). Tests replace it.
var reportPublicIPsOnConnect = func(w *WebSocketReporter, due bool) {
	w.publicIPCheck().kickConnect(due)
}

// publicIPMessage is the WS report (plan 147). It carries only the v4/v6
// fields: panels up to fork.88 read just "public_ip" from this message type
// and overwrote server_ip with it, so they ignore this one; newer panels fill
// empty address fields only (never overwrite).
func publicIPMessage(ipv4, ipv6 string) []byte {
	b, _ := json.Marshal(map[string]any{"type": "ReportPublicIP", "data": map[string]string{"public_ip_v4": ipv4, "public_ip_v6": ipv6}})
	return b
}

// sendPublicIPs reports the public addresses over the session — AES with the
// node secret inside wss — instead of the old plain-HTTP POST that carried the
// node secret in a header. One message per report (a due session, or a change
// the plan 334 checker confirmed, ≥ 65 s apart). false = not sent (no session
// or the write failed): the checker tries again next round.
func (w *WebSocketReporter) sendPublicIPs(ipv4, ipv6 string) bool {
	if ipv4 == "" && ipv6 == "" {
		return false
	}
	data := w.encryptPayload(publicIPMessage(ipv4, ipv6))
	w.connMutex.Lock()
	defer w.connMutex.Unlock()
	if w.conn == nil || !w.connected {
		return false
	}
	w.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := w.conn.WriteMessage(websocket.TextMessage, data); err != nil {
		w.sessionErrorLocked(w.conn, causeWrite, err)
		return false
	}
	return true
}

// getConfigDir 根据 serviceName 获取配置目录
func getConfigDir(serviceName string) string {
	if serviceName != "" {
		return "/etc/" + serviceName
	}
	return "/etc/flvx_agent"
}

// fetchAndSaveNodeID 从面板获取节点 ID 并保存到 config.json，然后初始化基线管理器
func (w *WebSocketReporter) fetchAndSaveNodeID() {
	// 构建 HTTP API URL（使用 ws 地址转换为 http）
	httpURL := "http://" + w.addr + "/api/v1/node/info"

	// 使用 secret 作为 Authorization header
	req, err := http.NewRequest("GET", httpURL, nil)
	if err != nil {
		fmt.Printf("⚠️ 创建获取节点信息请求失败：%s\n", logsafe.Text(logsafe.Error(err), w.secret))
		return
	}
	req.Header.Set("Authorization", w.secret)

	client := &http.Client{Timeout: 5 * time.Second, Transport: panelconn.Default}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("⚠️ 获取节点信息失败：%s\n", logsafe.Text(logsafe.Error(err), w.secret))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("⚠️ 获取节点信息失败：HTTP %d\n", resp.StatusCode)
		return
	}

	var result struct {
		Code int `json:"code"`
		Data struct {
			ID           int64  `json:"id"`
			RenewalCycle string `json:"renewalCycle"`
			ExpiryTime   int64  `json:"expiryTime"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		fmt.Printf("⚠️ 解析节点信息失败：%v\n", err)
		return
	}

	if result.Code != 0 || result.Data.ID <= 0 {
		fmt.Printf("⚠️ 节点信息无效：code=%d, id=%d\n", result.Code, result.Data.ID)
		return
	}

	// 保存 node_id 到 config.json
	w.nodeID = result.Data.ID

	// 根据 serviceName 获取配置目录
	configDir := getConfigDir(w.serviceName)
	configPath := configDir + "/config.json"
	var config map[string]interface{}
	if data, err := os.ReadFile(configPath); err == nil {
		json.Unmarshal(data, &config)
	} else {
		config = make(map[string]interface{})
	}

	// 添加 node_id
	config["node_id"] = w.nodeID

	// 写回 config.json
	data, _ := json.MarshalIndent(config, "", "  ")
	if err := atomicfile.WriteFile(configPath, data, 0600); err != nil {
		fmt.Printf("⚠️ 保存 node_id 失败：%v\n", err)
		return
	}

	fmt.Printf("✅ 获取并保存 node_id: %d\n", w.nodeID)

	// 更新基线管理器的 renewal_cycle
	if bm := traffic.GetManager(); bm != nil && result.Data.RenewalCycle != "" {
		if err := bm.UpdateRenewalCycle(result.Data.RenewalCycle); err != nil {
			fmt.Printf("⚠️ 更新基线续费周期失败：%v\n", err)
		} else {
			fmt.Printf("✅ 基线续费周期已更新：%s\n", result.Data.RenewalCycle)
		}
	}

	// 初始化基线管理器
	baselinePath := configDir + "/traffic_baseline.json"
	if _, err := traffic.InitBaselineManager(w.nodeID, baselinePath); err != nil {
		fmt.Printf("⚠️ 初始化基线管理器失败：%v\n", err)
	} else {
		fmt.Printf("✅ 基线管理器初始化成功\n")

		// 创建初始基线（使用当前网卡流量，这样后续显示的流量是从安装时刻开始的增量）
		if bm := traffic.GetManager(); bm != nil {
			networkStats := getNetworkStats()
			if _, err := bm.CreateInitialBaseline(networkStats.BytesReceived, networkStats.BytesTransmitted, ""); err != nil {
				fmt.Printf("⚠️ 创建初始基线失败：%v\n", err)
			} else {
				fmt.Printf("✅ 初始流量基线已创建（上行：%d, 下行：%d）\n", networkStats.BytesReceived, networkStats.BytesTransmitted)
			}
		}
	}
}

// getPublicIPv4 获取 IPv4 公网地址
func getPublicIPv4() string {
	// 优先：curl -4 -s ip.sb
	cmd := exec.Command("curl", "-4", "-s", "--connect-timeout", "3", "--max-time", "5", "ip.sb")
	out, err := cmd.Output()
	if err == nil {
		ip := strings.TrimSpace(string(out))
		if net.ParseIP(ip) != nil && strings.Contains(ip, ".") {
			fmt.Printf("🌐 获取到 IPv4 公网 IP (curl): %s\n", ip)
			return ip
		}
	}

	// 备选：Go HTTP client
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("https://api4.ipify.org?format=text")
	if err == nil && resp.StatusCode == 200 {
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		ip := strings.TrimSpace(string(body))
		if net.ParseIP(ip) != nil {
			fmt.Printf("🌐 获取到 IPv4 公网 IP (HTTP): %s\n", ip)
			return ip
		}
	}

	// 回退：本地默认路由 IPv4
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err == nil {
		defer conn.Close()
		localAddr := conn.LocalAddr().(*net.UDPAddr)
		if localAddr.IP != nil {
			ip := localAddr.IP.String()
			fmt.Printf("🌐 使用本地 IPv4 地址： %s\n", ip)
			return ip
		}
	}

	return ""
}

// getPublicIPv6 获取 IPv6 公网地址
func getPublicIPv6() string {
	// 优先：curl -6 -s ip.sb
	cmd := exec.Command("curl", "-6", "-s", "--connect-timeout", "3", "--max-time", "5", "ip.sb")
	out, err := cmd.Output()
	if err == nil {
		ip := strings.TrimSpace(string(out))
		if net.ParseIP(ip) != nil && strings.Contains(ip, ":") {
			fmt.Printf("🌐 获取到 IPv6 公网 IP (curl): %s\n", ip)
			return ip
		}
	}

	// 备选：Go HTTP client
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("https://api6.ipify.org?format=text")
	if err == nil && resp.StatusCode == 200 {
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		ip := strings.TrimSpace(string(body))
		if net.ParseIP(ip) != nil {
			fmt.Printf("🌐 获取到 IPv6 公网 IP (HTTP): %s\n", ip)
			return ip
		}
	}

	// 回退：本地默认路由 IPv6
	conn, err := net.Dial("udp6", "[2001:4860:4860::8888]:80")
	if err == nil {
		defer conn.Close()
		localAddr := conn.LocalAddr().(*net.UDPAddr)
		if localAddr.IP != nil && localAddr.IP.To4() == nil {
			ip := localAddr.IP.String()
			fmt.Printf("🌐 使用本地 IPv6 地址： %s\n", ip)
			return ip
		}
	}

	return ""
}

// getPublicIP 获取服务器公网 IP（优先 IPv6）
// Deprecated: 使用 getPublicIPv4() 和 getPublicIPv6() 替代
func getPublicIP() string {
	ipv6 := getPublicIPv6()
	if ipv6 != "" {
		return ipv6
	}
	return getPublicIPv4()
}

// getDefaultRouteIP 获取默认路由的网卡 IP
func getDefaultRouteIP() string {
	// 尝试 IPv6
	conn, err := net.Dial("udp6", "[2001:4860:4860::8888]:80")
	if err == nil {
		defer conn.Close()
		localAddr := conn.LocalAddr().(*net.UDPAddr)
		if localAddr.IP != nil && localAddr.IP.To4() == nil {
			return localAddr.IP.String()
		}
	}

	// 尝试 IPv4
	conn, err = net.Dial("udp", "8.8.8.8:80")
	if err == nil {
		defer conn.Close()
		localAddr := conn.LocalAddr().(*net.UDPAddr)
		return localAddr.IP.String()
	}

	return ""
}

// buildWebSocketQuery is the handshake path + query (capabilities included).
func buildWebSocketQuery(secret string, version string, http int, tls int, socks int, blockOther int) string {
	return "/system-info?type=1&secret=" + url.QueryEscape(secret) + "&version=" + url.QueryEscape(version) +
		"&http=" + strconv.Itoa(http) + "&tls=" + strconv.Itoa(tls) + "&socks=" + strconv.Itoa(socks) +
		"&blockOther=" + strconv.Itoa(blockOther) + "&panelIpFamily=" + url.QueryEscape(panelconn.Default.Mode()) +
		"&machineProtect=" + strconv.Itoa(machineProtectVersion) +
		"&runtimeRevs=" + strconv.Itoa(runtimeRevsVersion) +
		"&addrReport=" + strconv.Itoa(addrReportVersion) +
		"&userRate=" + strconv.Itoa(userRateVersion) +
		// Plan 165: UpdateChains swaps chains without a gap (最优 reorder).
		"&chainSwap=" + strconv.Itoa(chainSwapVersion) +
		// Plan 180: chain hops honour a per-destination node order (规则最优).
		"&destOrder=" + strconv.Itoa(destOrderVersion) +
		// Plan 161: per-user 速率 on this machine's landing nodes (kernel).
		"&landingRate=" + strconv.Itoa(landing.LandingRateVersion) +
		// Plan 231: client IPs count by key (IPv6 = its /64) and sharedIps
		// entries are keyed on receipt; clientIps reports stay raw.
		"&ipKey=" + strconv.Itoa(ipKeyVersion) +
		// Plan 240: reports dns_cache and runs DNSCacheEnsure.
		"&dnsCache=" + strconv.Itoa(dnscache.CapVersion) +
		// Plan 244: takes SetWarmPools and reports warm_pool (预热池).
		"&warmPool=" + strconv.Itoa(warmpool.CapVersion) +
		// Plan 255: takes MonitorPort (检测端口) and reports TcpPing errorKind.
		"&monitorPort=" + strconv.Itoa(monitorport.CapVersion)
}

// buildWebSocketCandidates returns the primary and the fallback scheme URL of
// the panel address (dial order per round comes from panelFailover).
func buildWebSocketCandidates(addr string, secret string, version string, http int, tls int, socks int, blockOther int) []string {
	t := parsePanelTarget(addr)
	query := buildWebSocketQuery(secret, version, http, tls, socks, blockOther)
	return []string{
		t.primary + "://" + t.hostPort + query,
		t.fallback + "://" + t.hostPort + query,
	}
}

func normalizeReporterAddress(addr string) (string, string) {
	raw := strings.TrimSpace(addr)
	if raw == "" {
		return "", ""
	}

	scheme := ""
	if idx := strings.Index(raw, "://"); idx > 0 {
		scheme = strings.ToLower(strings.TrimSpace(raw[:idx]))
		if parsed, err := url.Parse(raw); err == nil {
			if host := strings.TrimSpace(parsed.Host); host != "" {
				return host, scheme
			}
		}
		raw = raw[idx+3:]
	}

	if idx := strings.IndexAny(raw, "/?#"); idx >= 0 {
		raw = raw[:idx]
	}
	return strings.TrimSpace(raw), scheme
}

func mapToWebSocketScheme(scheme string) string {
	switch strings.ToLower(strings.TrimSpace(scheme)) {
	case "wss", "https":
		return "wss"
	case "ws", "http":
		return "ws"
	default:
		return ""
	}
}

func sanitizeWebSocketURL(rawURL string) string {
	return logsafe.URL(rawURL)
}

func formatWebSocketDialError(err error, resp *http.Response) string {
	if err == nil {
		return ""
	}
	msg := logsafe.Error(err)
	if resp != nil {
		msg += fmt.Sprintf(" (HTTP %d)", resp.StatusCode)
	}
	// Response bodies can echo the request URL or entire agent configuration.
	return msg
}

// handleConnection 处理WebSocket连接
//
// Besides metrics and keepalive pings it watches the session (plan 122): the
// hello ping must be answered within panelHelloTimeout and our pings must keep
// getting pongs (panelPongStallTimeout); otherwise the path is truncated and
// the session ends as a failed attempt. While the session runs on a fallback
// scheme, the primary is probed every panelFailoverTTL (one request, never
// while on the primary) and the session ends to switch back once it answers.
func (w *WebSocketReporter) handleConnection() (out sessionOutcome) {
	readerDone := make(chan struct{})
	w.connMutex.Lock()
	conn := w.conn
	out.session = w.session
	w.connMutex.Unlock()
	start := out.session.startedAt
	if start.IsZero() {
		start = time.Now()
	}
	defer func() {
		// Kernel TCP state of the ended session, read before the socket closes.
		tcpInfo := tcpInfoSummary(conn)
		w.connMutex.Lock()
		w.sessionEnded = true
		if w.conn != nil {
			w.conn.Close()
			w.conn = nil
		}
		w.connected = false
		if w.reconnectRequested && out.reason == "" {
			out.reason = sessionRequested
		}
		w.reconnectRequested = false
		cause := w.sessionCause
		w.connMutex.Unlock()
		<-readerDone
		out.duration = time.Since(start)
		lastPong := w.lastPongAt.Load()
		out.helloOK = lastPong > 0
		// Healthy = pongs kept coming for panelHealthyAfter (a stall right after
		// the hello, or a panel kill at 45 s, is not).
		out.healthy = out.helloOK && time.Unix(0, lastPong).Sub(start) >= panelHealthyAfter
		if w.ctx.Err() != nil {
			out.reason = sessionStopped
		}
		if cause.source == "" || out.reason == sessionStopped {
			switch out.reason {
			case sessionStopped:
				cause = sessionCause{source: causeStopped, at: time.Now()}
			case sessionRequested:
				cause = sessionCause{source: causeRequested, at: time.Now()}
			case sessionSwitch:
				cause = sessionCause{source: causeSwitch, at: time.Now()}
			}
		}
		var lastRecv time.Time
		if n := w.lastRecvAt.Load(); n > 0 {
			lastRecv = time.Unix(0, n)
		}
		w.logSessionClose(out, cause, conn, tcpInfo, lastRecv)
	}()

	// 启动消息接收goroutine
	go func() { defer close(readerDone); w.receiveMessages() }()

	// hello: a ping right away; its pong proves both directions end to end.
	helloSent := time.Now()
	if conn != nil {
		if err := conn.WriteControl(websocket.PingMessage, []byte(panelHelloPayload), time.Now().Add(reporterWriteWait)); err != nil {
			w.connMutex.Lock()
			w.sessionErrorLocked(conn, causeHello, err)
			w.connMutex.Unlock()
			return
		}
	}
	endUnhealthy := func(reason sessionReason) {
		out.reason = reason
		source := causeStall
		if reason == sessionNoHello {
			source = causeNoHello
		}
		w.connMutex.Lock()
		w.sessionErrorLocked(conn, source, errPanelNoReply)
		w.connMutex.Unlock()
	}

	primary := w.failover.effectivePrimary(out.session.target)
	degraded := out.session.scheme != "" && out.session.scheme != primary
	var probeAt time.Time
	if degraded {
		probeAt = start.Add(backoffWithJitter(panelFailoverTTL))
	}
	probeResult := make(chan error, 1) // buffered: a late probe never blocks
	probing := false

	// 指标上报 ticker
	metricTicker := time.NewTicker(w.pingInterval)
	defer metricTicker.Stop()

	// 独立 WebSocket keepalive ping ticker
	pingTicker := time.NewTicker(wsPingInterval)
	defer pingTicker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			out.reason = sessionStopped
			return

		case <-pingTicker.C:
			// 发送 WebSocket ping 保活，独立于指标上报
			w.connMutex.Lock()
			conn := w.conn
			isConnected := w.connected
			w.connMutex.Unlock()
			if !isConnected || conn == nil {
				return
			}
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(reporterWriteWait)); err != nil {
				w.connMutex.Lock()
				w.sessionErrorLocked(conn, causePing, err)
				w.connMutex.Unlock()
				w.routineLogs.Record("Heartbeat", sanitizeWebSocketURL(w.url), logsafe.Text(logsafe.Error(err), w.secret))
				return
			}

			w.routineLogs.Record("Heartbeat", sanitizeWebSocketURL(w.url), "")

		case err := <-probeResult:
			probing = false
			if err == nil {
				fmt.Printf("↩️ 面板主线路 %s 已恢复，从 %s 切回\n", strings.ToUpper(primary), strings.ToUpper(out.session.scheme))
				w.failover.clearScheme(primary, out.session.target.hostPort)
				out.reason = sessionSwitch
				return
			}
			probeAt = time.Now().Add(backoffWithJitter(panelFailoverTTL))

		case <-metricTicker.C:
			// 检查连接状态
			w.connMutex.Lock()
			isConnected := w.connected
			w.connMutex.Unlock()

			if !isConnected {
				return
			}

			now := time.Now()
			lastPong := w.lastPongAt.Load()
			if lastPong == 0 && now.Sub(helloSent) > panelHelloTimeout {
				endUnhealthy(sessionNoHello)
				return
			}
			ref := helloSent
			if lastPong > 0 {
				ref = time.Unix(0, lastPong)
			}
			if now.Sub(ref) > panelPongStallTimeout {
				endUnhealthy(sessionStalled)
				return
			}
			if degraded && !probing && !now.Before(probeAt) {
				probing = true
				target := out.session.target
				go func() { probeResult <- probePrimary(w.ctx, target, primary) }()
			}

			// 轮询 nftables 内核计数器并注入流量统计
			w.pollNftablesCounters()

			// 获取系统信息并发送
			sysInfo := w.collectSystemInfo()
			if err := w.sendSystemInfo(sysInfo); err != nil {
				w.routineLogs.Record("Metrics", sanitizeWebSocketURL(w.url), logsafe.Text(logsafe.Error(err), w.secret))
				return
			}
			w.routineLogs.Record("Metrics", sanitizeWebSocketURL(w.url), "")
		}
	}
}

var lastNetBytesReceived uint64
var lastNetBytesTransmitted uint64
var lastNetTime int64

var connInfoCached ConnectionInfo
var connInfoCachedAt int64
var connInfoCachedMu sync.Mutex

// collectSystemInfo 收集系统信息
func (w *WebSocketReporter) collectSystemInfo() SystemInfo {
	networkStats := getNetworkStats()
	cpuInfo := getCPUInfo()
	memoryInfo := getMemoryInfo()
	diskInfo := getDiskInfo()
	loadInfo := getLoadInfo()
	connInfo := getConnectionInfo()

	now := time.Now().UnixMilli()
	var netInSpeed, netOutSpeed int64
	if lastNetTime > 0 {
		deltaMs := now - lastNetTime
		if deltaMs > 0 {
			netInSpeed = int64(float64(networkStats.BytesRecvDelta) * 1000 / float64(deltaMs))
			netOutSpeed = int64(float64(networkStats.BytesSentDelta) * 1000 / float64(deltaMs))
		}
	}
	lastNetBytesReceived = networkStats.BytesReceived
	lastNetBytesTransmitted = networkStats.BytesTransmitted
	lastNetTime = now

	// 计算周期流量
	var periodRX, periodTX uint64
	var baselineRecordedAt, nextResetAt int64
	var renewalCycle string

	if bm := traffic.GetManager(); bm != nil {
		// 检查并执行自动归零
		bm.CheckAndAutoReset(networkStats.BytesReceived, networkStats.BytesTransmitted)

		// 计算周期流量
		periodRX, periodTX = bm.CalculatePeriodTraffic(networkStats.BytesReceived, networkStats.BytesTransmitted)

		// 获取基线信息
		if baseline := bm.GetCurrentBaseline(); baseline != nil {
			baselineRecordedAt = baseline.RecordedAt.UnixMilli()
			nextResetAt = baseline.NextResetAt.UnixMilli()
			renewalCycle = baseline.RenewalCycle
		}
	} else {
		// 基线管理器未初始化，使用原始流量
		periodRX = networkStats.BytesReceived
		periodTX = networkStats.BytesTransmitted
	}

	raStatus, raDetail := w.ipv6RA.result()
	machineConns, machineProtect := w.machineReport()
	return SystemInfo{
		LandingCapable:         true,
		LandingEgress:          landing.EgressVersion,
		LandingChain:           landing.ChainVersion,
		LandingGuard:           landing.GuardVersion,
		LandingConnMode:        landing.ConnModeVersion,
		LandingUserLimits:      landing.UserLimitsVersion,
		LandingScanGuard:       landing.ScanGuardVersion,
		LandingScanSeq:         landing.Default().ScanSeq(),
		LandingReality:         landing.RealityVersion,
		LandingVLESSEnc:        landing.VLESSEncVersion,
		LandingAnyTLS:          landing.AnyTLSVersion,
		LandingSnell:           landing.SnellVersion,
		LandingMieru:           landing.MieruVersion,
		LeiKwan:                w.leikwan.result(),
		LeiKwanHost:            w.lkHost.takeReport(),
		EgressIPFamily:         w.egress.family(),
		IPv6RAStatus:           raStatus,
		IPv6RADetail:           raDetail,
		DNSCache:               w.dnsCache.result(),
		Uptime:                 getUptime(),
		BytesReceived:          networkStats.BytesReceived,
		BytesTransmitted:       networkStats.BytesTransmitted,
		PeriodBytesReceived:    periodRX,
		PeriodBytesTransmitted: periodTX,
		BaselineRecordedAt:     baselineRecordedAt,
		NextResetAt:            nextResetAt,
		RenewalCycle:           renewalCycle,
		CPUUsage:               cpuInfo.Usage,
		MemoryUsage:            memoryInfo.Usage,
		DiskUsage:              diskInfo.Usage,
		Load1:                  loadInfo.Load1,
		Load5:                  loadInfo.Load5,
		Load15:                 loadInfo.Load15,
		TCPConns:               connInfo.TCPConns,
		UDPConns:               connInfo.UDPConns,
		MachineConns:           machineConns,
		MachineProtect:         machineProtect,
		Addrs:                  w.addrsReport(),
		EntryRate:              w.entryRateReport(),
		ProtocolBlocks:         w.protocolBlocksReport(),
		NetInSpeed:             netInSpeed,
		NetOutSpeed:            netOutSpeed,
		ServiceName:            w.serviceName,
		ServiceConnections:     w.collectServiceConnections(),
		ForwardMetrics:         collectForwardMetrics(),
		QuotaGroups:            quotaGroupUsages(),
		WarmPool:               w.warmPoolReport(),
	}
}

// warmPoolReport (plan 244): the warm pool counters once a minute, nothing
// when no pool is configured.
func (w *WebSocketReporter) warmPoolReport() *warmpool.Report {
	now := time.Now()
	if !w.warmReportAt.IsZero() && now.Sub(w.warmReportAt) < warmpool.ReportEvery {
		return nil
	}
	r := warmpool.Default.Report()
	if r == nil {
		return nil
	}
	w.warmReportAt = now
	return r
}

// pollNftablesCounters 读取 nftables 转发自上次以来的上下行流量，注入实时速率与流量上报。
// 上传 = 客户端发出的字节（conntrack 原方向），下载 = 客户端收到的字节（回复方向）。
func (w *WebSocketReporter) pollNftablesCounters() {
	if w.nftablesMgr == nil {
		return
	}
	for _, d := range w.nftablesMgr.CollectTraffic() {
		if d.UploadBytes == 0 && d.DownloadBytes == 0 {
			continue
		}
		// ForwardStatsManager → BandwidthCalculator 计算实时 InSpeed/OutSpeed
		stats.AddForwardTraffic(d.ForwardID, d.UserID, 0, "", 0, d.Port, true, d.UploadBytes)
		stats.AddForwardTraffic(d.ForwardID, d.UserID, 0, "", 0, d.Port, false, d.DownloadBytes)

		// GlobalTrafficManager → HTTP batch /flow/upload → 更新 DB in_flow/out_flow
		// 与 gost 服务一致：U = 发往客户端（下载），D = 来自客户端（上传）
		serviceName := fmt.Sprintf("%d_%d_%d_%s", d.ForwardID, d.UserID, d.UserTunnelID, d.Protocol)
		service.GetGlobalTrafficManager().AddTraffic(serviceName, int64(d.DownloadBytes), int64(d.UploadBytes))
	}
}

// collectForwardMetrics 收集所有转发规则的实时指标
func collectForwardMetrics() []ForwardMetric {
	manager := stats.GetForwardStatsManager()
	if manager == nil {
		return []ForwardMetric{}
	}

	internalMetrics := manager.GetForwardMetrics()
	// 即使没有指标也返回空数组，而不是 nil（保持 Panel 端缓存）
	if len(internalMetrics) == 0 {
		return []ForwardMetric{}
	}

	// 转换为 socket 包的 ForwardMetric 类型
	metrics := make([]ForwardMetric, 0, len(internalMetrics))
	for _, m := range internalMetrics {
		metrics = append(metrics, ForwardMetric{
			ForwardID:   m.ForwardID,
			UserID:      m.UserID,
			TunnelID:    m.TunnelID,
			ServiceName: m.ServiceName,
			InSpeed:     m.InSpeed,
			OutSpeed:    m.OutSpeed,
			Connections: m.Connections,
		})
	}

	return metrics
}

// collectServiceConnections 收集每个服务的当前连接数
func (w *WebSocketReporter) collectServiceConnections() map[string]int {
	result := make(map[string]int)
	svcReg := registry.ServiceRegistry()
	if svcReg == nil {
		return result
	}
	allServices := svcReg.GetAll()
	for name, svc := range allServices {
		if ds, ok := svc.(interface{ CurrentConns() int }); ok {
			result[name] = ds.CurrentConns()
		}
	}
	if w.nftablesMgr != nil {
		for id, count := range w.nftablesMgr.GetForwardConnectionCounts() {
			result[fmt.Sprintf("%d_nft", id)] = count
		}
	}
	return result
}

// encryptPayload 加密 JSON 数据，返回加密后的消息字节（若加密失败则回退到原始数据）
func (w *WebSocketReporter) encryptPayload(jsonData []byte) []byte {
	if w.aesCrypto == nil {
		return jsonData
	}

	encryptedData, err := w.aesCrypto.Encrypt(jsonData)
	if err != nil {
		w.routineLogs.Record("EncryptPayload", sanitizeWebSocketURL(w.url), "加密失败，发送原始数据: "+logsafe.Error(err))
		return jsonData
	}

	encryptedMessage := map[string]interface{}{
		"encrypted": true,
		"data":      encryptedData,
		"timestamp": time.Now().Unix(),
	}
	messageData, err := json.Marshal(encryptedMessage)
	if err != nil {
		w.routineLogs.Record("EncryptPayload", sanitizeWebSocketURL(w.url), "序列化失败，发送原始数据: "+logsafe.Error(err))
		return jsonData
	}
	w.routineLogs.Record("EncryptPayload", sanitizeWebSocketURL(w.url), "")
	return messageData
}

// metricEnvelope wraps SystemInfo with a type field for fast identification on the panel side.
type metricEnvelope struct {
	Type string     `json:"type"`
	Data SystemInfo `json:"data"`
}

// sendSystemInfo 发送系统信息
func (w *WebSocketReporter) sendSystemInfo(sysInfo SystemInfo) error {
	w.connMutex.Lock()
	defer w.connMutex.Unlock()

	if w.conn == nil || !w.connected {
		return fmt.Errorf("连接未建立")
	}

	// 使用 type:"metric" 信封包装，Panel 可通过 type 字段直接识别指标消息
	envelope := metricEnvelope{Type: "metric", Data: sysInfo}
	jsonData, err := json.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("序列化系统信息失败: %v", err)
	}

	messageData := w.encryptPayload(jsonData)

	w.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))

	if err := w.conn.WriteMessage(websocket.TextMessage, messageData); err != nil {
		w.sessionErrorLocked(w.conn, causeWrite, err)
		return fmt.Errorf("写入消息失败: %v", err)
	}

	return nil
}

// receiveMessages 接收服务端发送的消息
func (w *WebSocketReporter) receiveMessages() {
	// 获取连接引用一次即可，连接生命周期由 handleConnection 管理
	w.connMutex.Lock()
	conn := w.conn
	w.connMutex.Unlock()
	if conn == nil {
		return
	}

	for {
		select {
		case <-w.ctx.Done():
			return
		default:
			messageType, message, err := conn.ReadMessage()
			if err != nil {
				// The reason is part of the session close line (plan 138).
				w.connMutex.Lock()
				w.sessionErrorLocked(conn, causeRead, err)
				w.connMutex.Unlock()
				return
			}
			w.lastRecvAt.Store(time.Now().UnixNano())

			// 处理接收到的消息
			w.handleReceivedMessage(messageType, message)
		}
	}
}

// handleReceivedMessage 处理接收到的消息
func (w *WebSocketReporter) handleReceivedMessage(messageType int, message []byte) {
	switch messageType {
	case websocket.TextMessage:
		// 先检查是否是加密消息
		var encryptedWrapper struct {
			Encrypted bool   `json:"encrypted"`
			Data      string `json:"data"`
			Timestamp int64  `json:"timestamp"`
		}

		// 尝试解析为加密消息格式
		if err := json.Unmarshal(message, &encryptedWrapper); err == nil && encryptedWrapper.Encrypted {
			if w.aesCrypto != nil {
				// 解密数据
				decryptedData, err := w.aesCrypto.Decrypt(encryptedWrapper.Data)
				if err != nil {
					fmt.Printf("❌ 解密失败: %v\n", err)
					w.sendErrorResponse("DecryptError", fmt.Sprintf("解密失败: %v", err))
					return
				}
				message = decryptedData
			} else {
				fmt.Printf("❌ 收到加密消息但没有加密器\n")
				w.sendErrorResponse("NoDecryptor", "没有可用的解密器")
				return
			}
		}
		// 先尝试解析是否是压缩消息
		var compressedMsg struct {
			Type       string          `json:"type"`
			Compressed bool            `json:"compressed"`
			Data       json.RawMessage `json:"data"`
			RequestId  string          `json:"requestId,omitempty"`
		}

		if err := json.Unmarshal(message, &compressedMsg); err == nil && compressedMsg.Compressed {
			// 处理压缩消息
			if !isRoutineCommand(compressedMsg.Type) {
				fmt.Printf("📥 收到压缩消息，正在解压...\n")
			}

			// 解压数据
			gzipReader, err := gzip.NewReader(bytes.NewReader(compressedMsg.Data))
			if err != nil {
				fmt.Printf("❌ 创建解压读取器失败: %v\n", err)
				w.sendErrorResponse("DecompressError", fmt.Sprintf("解压失败: %v", err))
				return
			}
			defer gzipReader.Close()

			var decompressedData bytes.Buffer
			if _, err := decompressedData.ReadFrom(gzipReader); err != nil {
				fmt.Printf("❌ 解压数据失败: %v\n", err)
				w.sendErrorResponse("DecompressError", fmt.Sprintf("解压失败: %v", err))
				return
			}

			// 使用解压后的数据继续处理
			message = decompressedData.Bytes()

			// 构建解压后的命令消息
			var cmdMsg CommandMessage
			cmdMsg.Type = compressedMsg.Type
			cmdMsg.RequestId = compressedMsg.RequestId
			if err := json.Unmarshal(message, &cmdMsg.Data); err != nil {
				fmt.Printf("❌ 解析解压后的命令数据失败: %v\n", err)
				w.sendErrorResponse("ParseError", fmt.Sprintf("解析命令失败: %v", err))
				return
			}

			if cmdMsg.Type != "call" {
				// 所有命令统一异步执行，避免阻塞消息接收循环
				go w.routeCommand(cmdMsg)
			}
		} else {
			// 处理普通消息
			var cmdMsg CommandMessage
			if err := json.Unmarshal(message, &cmdMsg); err != nil {
				fmt.Printf("❌ 解析命令消息失败: %v\n", err)
				w.sendErrorResponse("ParseError", fmt.Sprintf("解析命令失败: %v", err))
				return
			}
			if cmdMsg.Type != "call" {
				// 所有命令统一异步执行，避免阻塞消息接收循环
				go w.routeCommand(cmdMsg)
			}
		}

	default:
		fmt.Printf("📨 收到未知类型消息: %d\n", messageType)
	}
}

// routeCommand 路由命令到对应的处理函数
func (w *WebSocketReporter) routeCommand(cmd CommandMessage) {
	// Periodic read-only probes are expected background traffic. Logging every
	// request and every successful attempt can produce thousands of lines per
	// hour, so keep command logging for state-changing and interactive commands.
	quiet := cmd.Type == "SetMachineProtection" && w.machineProtectionUnchanged(cmd.Data)
	if !isRoutineCommand(cmd.Type) && !quiet {
		_, errs := json.Marshal(cmd)
		if errs != nil {
			fmt.Println("Error marshaling JSON:", errs)
			return
		}
		fmt.Printf("🔔 收到命令: %s (data redacted)\n", cmd.Type)
	}
	var err error
	var response CommandResponse
	var reconnect bool
	var needSaveConfig bool // 标记是否需要保存配置（只有状态变更命令才需要）

	// 传递 requestId
	response.RequestId = cmd.RequestId

	switch cmd.Type {
	// Service 相关命令
	case "ListServices":
		response.Data, err = w.listServices()
		response.Type = "ListServicesResponse"
	case "AddService":
		err = w.handleAddService(cmd.Data)
		response.Type = "AddServiceResponse"
		needSaveConfig = true
	case "UpdateService":
		err = w.handleUpdateService(cmd.Data)
		response.Type = "UpdateServiceResponse"
		needSaveConfig = true
	case "DeleteService":
		err = w.handleDeleteService(cmd.Data)
		response.Type = "DeleteServiceResponse"
		needSaveConfig = true
	case "PauseService":
		err = w.handlePauseService(cmd.Data)
		response.Type = "PauseServiceResponse"
		needSaveConfig = true
	case "ResumeService":
		err = w.handleResumeService(cmd.Data)
		response.Type = "ResumeServiceResponse"
		needSaveConfig = true
	case "SetServiceMaxConnections":
		err = w.handleSetServiceMaxConnections(cmd.Data)
		response.Type = "SetServiceMaxConnectionsResponse"
	case "SetWarmPools":
		response.Data, err = handleSetWarmPools(cmd.Data)
		response.Type = "SetWarmPoolsResponse"
	case "SetPhoneAccess": // plan 396 手机本地
		response.Data, err = handleSetPhoneAccess(cmd.Data)
		response.Type = "SetPhoneAccessResponse"
	case "MonitorPort": // plan 255 检测端口 (accept-and-close listeners)
		response.Data, err = w.handleMonitorPort(cmd.Data)
		response.Type = "MonitorPortResponse"
	case "SetQuotaGroups":
		err = w.handleSetQuotaGroups(cmd.Data)
		response.Type = "SetQuotaGroupsResponse"
	case "GetServiceClientIPs":
		response.Data, err = w.handleGetServiceClientIPs(cmd.Data)
		response.Type = "GetServiceClientIPsResponse"

	// Traffic 相关命令
	case "ResetTraffic":
		err = w.handleResetTraffic(cmd.Data)
		response.Type = "ResetTrafficResponse"

	// Chain 相关命令
	case "AddChains":
		err = w.handleAddChain(cmd.Data)
		response.Type = "AddChainsResponse"
		needSaveConfig = true
	case "UpdateChains":
		err = w.handleUpdateChain(cmd.Data)
		response.Type = "UpdateChainsResponse"
		needSaveConfig = true
	case "DeleteChains":
		err = w.handleDeleteChain(cmd.Data)
		response.Type = "DeleteChainsResponse"
		needSaveConfig = true

	// Limiter 相关命令
	case "AddLimiters":
		err = w.handleAddLimiter(cmd.Data)
		response.Type = "AddLimitersResponse"
		needSaveConfig = true
	case "UpdateLimiters":
		err = w.handleUpdateLimiter(cmd.Data)
		response.Type = "UpdateLimitersResponse"
		needSaveConfig = true
	case "DeleteLimiters":
		err = w.handleDeleteLimiter(cmd.Data)
		response.Type = "DeleteLimitersResponse"
		needSaveConfig = true

	// TCP Ping 诊断命令（只读，不需要保存配置）
	case "TcpPing":
		var tcpPingResult TcpPingResponse
		tcpPingResult, err = w.handleTcpPing(cmd.Data)
		response.Type = "TcpPingResponse"
		response.Data = tcpPingResult
		// needSaveConfig = false (默认值)

	case "PipePing":
		var pipeResult TcpPingResponse
		pipeResult, err = w.handlePipePing(cmd.Data)
		response.Type = "PipePingResponse"
		response.Data = pipeResult

	// Service monitor check (read-only)
	case "ServiceMonitorCheck":
		var checkResult ServiceMonitorCheckResult
		checkResult, err = w.handleServiceMonitorCheck(cmd.Data)
		response.Type = "ServiceMonitorCheckResponse"
		response.Data = checkResult

	// Protocol blocking switches
	case "SetPanelIPFamily":
		reconnect, err = w.handleSetPanelIPFamily(cmd.Data)
		response.Type = "SetPanelIPFamilyResponse"
	case "SetProtocol":
		err = w.handleSetProtocol(cmd.Data)
		response.Type = "SetProtocolResponse"
		needSaveConfig = true
	case "SetMachineProtection":
		err = w.handleSetMachineProtection(cmd.Data)
		response.Type = "SetMachineProtectionResponse"
	case "ApplyLandingDesired":
		response.Data, err = w.handleApplyLandingDesired(cmd.Data)
		response.Type = "ApplyLandingDesiredResponse"
	case "RemoveLandingCore":
		response.Data, err = w.handleRemoveLandingCore(cmd.Data)
		response.Type = "RemoveLandingCoreResponse"
	case "SetEntryRates":
		response.Data, err = w.handleSetEntryRates(cmd.Data)
		response.Type = "SetEntryRatesResponse"
	case "RealityProbe":
		response.Data, err = w.handleRealityProbe(cmd.Data)
		response.Type = "RealityProbeResponse"
	case "DNSCacheEnsure":
		response.Data, err = w.dnsCache.handleEnsure(w.ctx, cmd.Data)
		response.Type = "DNSCacheEnsureResponse"
	case "LeiKwanHostSync": // plan 269 利群主机接管 / 流量 / 屏蔽
		response.Data, err = w.lkHost.handleSync(w.ctx, cmd.Data)
		response.Type = "LeiKwanHostSyncResponse"
	case "LeiKwanDiag": // plan 272 利群规则诊断 (one-shot, read-only + ≤ 5 handshakes per ingress)
		response.Data, err = w.lkHost.handleDiag(w.ctx, cmd.Data)
		response.Type = "LeiKwanDiagResponse"
	case "LandingPeerRtt": // plan 301 利群诊断 专线出口 → 落地 (one-shot sock_diag, read-only)
		response.Data, err = handleLandingPeerRtt(cmd.Data)
		response.Type = "LandingPeerRttResponse"
	case "GetLandingStatus":
		_ = landing.Default().Counters()
		response.Data = landing.Default().Status()
		response.Type = "GetLandingStatusResponse"
	case "ApplyCoreConfig":
		err = w.handleApplyCoreConfig(cmd.Data)
		response.Type = "ApplyCoreConfigResponse"
	case "GetCoreConfig":
		var coreConfig map[string]interface{}
		coreConfig, err = w.handleGetCoreConfig(cmd.Data)
		response.Type = "GetCoreConfigResponse"
		response.Data = coreConfig
	case "RestartCore":
		err = w.handleRestartCore(cmd.Data)
		response.Type = "RestartCoreResponse"

	case "CheckWireGuardSupport":
		var support map[string]interface{}
		support, err = w.handleCheckWireGuardSupport(cmd.Data)
		response.Type = "CheckWireGuardSupportResponse"
		response.Data = support
	case "ApplyWireGuardPath":
		var result map[string]interface{}
		result, err = w.handleApplyWireGuardPath(cmd.Data)
		response.Type = "ApplyWireGuardPathResponse"
		response.Data = result
	case "RemoveWireGuardPath":
		var result map[string]interface{}
		result, err = w.handleRemoveWireGuardPath(cmd.Data)
		response.Type = "RemoveWireGuardPathResponse"
		response.Data = result
	case "GetWireGuardPathStatus":
		var result map[string]interface{}
		result, err = w.handleGetWireGuardPathStatus(cmd.Data)
		response.Type = "GetWireGuardPathStatusResponse"
		response.Data = result
	case "ProbeWireGuardPath":
		var result map[string]interface{}
		result, err = w.handleProbeWireGuardPath(cmd.Data)
		response.Type = "ProbeWireGuardPathResponse"
		response.Data = result

	// 升级 Agent 命令（异步执行，不需要保存配置）
	case "UpgradeAgent":
		err = w.handleUpgradeAgent(cmd.Data)
		response.Type = "UpgradeAgentResponse"
		// needSaveConfig = false (默认值)

	// 回退 Agent 到旧版本
	case "RollbackAgent":
		err = w.handleRollbackAgent(cmd.Data)
		response.Type = "RollbackAgentResponse"
		// needSaveConfig = false (默认值)

	// Nftables
	case "AddNftablesRules":
		rawData, _ := json.Marshal(cmd.Data)
		err = w.handleAddNftablesRules(rawData)
		response.Type = "AddNftablesRulesResponse"
	case "UpdateNftablesRules":
		rawData, _ := json.Marshal(cmd.Data)
		err = w.handleUpdateNftablesRules(rawData)
		response.Type = "UpdateNftablesRulesResponse"
	case "DeleteNftablesRules":
		rawData, _ := json.Marshal(cmd.Data)
		err = w.handleDeleteNftablesRules(rawData)
		response.Type = "DeleteNftablesRulesResponse"
	case "GetNftablesCounters":
		rawData, _ := json.Marshal(cmd.Data)
		err = w.handleGetNftablesCounters(rawData)
		response.Type = "GetNftablesCountersResponse"
	case "ResetNftablesCounters":
		rawData, _ := json.Marshal(cmd.Data)
		err = w.handleResetNftablesCounters(rawData)
		response.Type = "ResetNftablesCountersResponse"
	case "ApplyWGForwardRule":
		var result map[string]interface{}
		result, err = w.handleApplyWGForwardRule(cmd.Data)
		response.Data = result
		response.Type = "ApplyWGForwardRuleResponse"
	case "RemoveWGForwardRule":
		var result map[string]interface{}
		result, err = w.handleRemoveWGForwardRule(cmd.Data)
		response.Data = result
		response.Type = "RemoveWGForwardRuleResponse"
	case "GetWGForwardRuleStatus":
		var result map[string]interface{}
		result, err = w.handleGetWGForwardRuleStatus(cmd.Data)
		response.Data = result
		response.Type = "GetWGForwardRuleStatusResponse"

	default:
		err = fmt.Errorf("未知命令类型: %s", cmd.Type)
		response.Type = "UnknownCommandResponse"
	}
	// Plan 138: remember (or forget) the panel revision of the touched objects.
	recordRuntimeRevs(cmd.Type, cmd.Data, err)

	// 只有状态变更命令才保存配置
	if needSaveConfig {
		if saveErr := saveConfig(); saveErr != nil {
			fmt.Printf("❌ 保存配置失败: %v\n", saveErr)
			if err == nil {
				err = fmt.Errorf("保存配置失败: %v", saveErr)
			} else {
				err = fmt.Errorf("%v; 保存配置失败: %v", err, saveErr)
			}
		} else {
			fmt.Println("✅ 配置已保存到 gost.json")
		}
	}

	// 发送响应
	if err != nil {
		response.Success = false
		response.Message = err.Error()
	} else {
		response.Success = true
		response.Message = "OK"
	}

	if isRoutineCommand(cmd.Type) {
		w.logRoutineResult(cmd, response, w.writeResponse(response))
	} else {
		w.sendResponse(response)
	}
	if reconnect && err == nil {
		w.reconnectPanel()
	}
}

// Service 命令处理函数
func (w *WebSocketReporter) handleAddService(data interface{}) error {
	// 将 interface{} 转换为 JSON 再解析为具体类型
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	// 预处理：将字符串格式的 duration 转换为纳秒数
	processedData, err := w.preprocessDurationFields(jsonData)
	if err != nil {
		return fmt.Errorf("预处理duration字段失败: %v", err)
	}

	var services []config.ServiceConfig
	if err := json.Unmarshal(processedData, &services); err != nil {
		return fmt.Errorf("解析服务配置失败: %v", err)
	}

	req := createServicesRequest{Data: services}
	return createServices(req)
}

func (w *WebSocketReporter) handleUpdateService(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	// 预处理：将字符串格式的 duration 转换为纳秒数
	processedData, err := w.preprocessDurationFields(jsonData)
	if err != nil {
		return fmt.Errorf("预处理duration字段失败: %v", err)
	}

	var services []config.ServiceConfig
	if err := json.Unmarshal(processedData, &services); err != nil {
		return fmt.Errorf("解析服务配置失败: %v", err)
	}

	req := updateServicesRequest{Data: services}
	return updateServices(req)
}

func (w *WebSocketReporter) handleDeleteService(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	var req deleteServicesRequest
	if err := json.Unmarshal(jsonData, &req); err != nil {
		return fmt.Errorf("解析删除请求失败: %v", err)
	}

	return deleteServices(req)
}

func (w *WebSocketReporter) handlePauseService(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	var req pauseServicesRequest
	if err := json.Unmarshal(jsonData, &req); err != nil {
		return fmt.Errorf("解析暂停请求失败: %v", err)
	}

	return pauseServices(req)
}

func (w *WebSocketReporter) handleResumeService(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	var req resumeServicesRequest
	if err := json.Unmarshal(jsonData, &req); err != nil {
		return fmt.Errorf("解析恢复请求失败: %v", err)
	}

	return resumeServices(req)
}

func (w *WebSocketReporter) handleApplyCoreConfig(data interface{}) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	var req struct {
		CoreType   string `json:"coreType"`
		ConfigJSON string `json:"configJson"`
		Checksum   string `json:"checksum"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return err
	}
	if strings.TrimSpace(req.CoreType) == "" {
		req.CoreType = "sing-box"
	}
	if strings.TrimSpace(req.ConfigJSON) == "" {
		return fmt.Errorf("core config is empty")
	}
	sum := sha256.Sum256([]byte(req.ConfigJSON))
	if req.Checksum != "" && !strings.EqualFold(req.Checksum, hex.EncodeToString(sum[:])) {
		return fmt.Errorf("core config checksum mismatch")
	}
	var parsed interface{}
	if err := json.Unmarshal([]byte(req.ConfigJSON), &parsed); err != nil {
		return fmt.Errorf("core config must be valid JSON: %v", err)
	}
	if err := os.MkdirAll(coreConfigDir(), 0700); err != nil {
		return fmt.Errorf("create core config dir failed: %v", err)
	}
	target := coreConfigPath(req.CoreType)
	tmp := target + ".tmp"
	backup := fmt.Sprintf("%s.bak.%d", target, time.Now().Unix())
	if err := os.WriteFile(tmp, []byte(req.ConfigJSON), 0600); err != nil {
		return fmt.Errorf("write temp core config failed: %v", err)
	}
	if err := validateCoreConfig(req.CoreType, tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if _, err := os.Stat(target); err == nil {
		if err := copyFile(target, backup); err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("backup old core config failed: %v", err)
		}
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace core config failed: %v", err)
	}
	if err := restartCore(req.CoreType, target); err != nil {
		if _, statErr := os.Stat(backup); statErr == nil {
			_ = copyFile(backup, target)
		}
		return err
	}
	return nil
}

func (w *WebSocketReporter) handleGetCoreConfig(data interface{}) (map[string]interface{}, error) {
	coreType := "sing-box"
	if raw, err := json.Marshal(data); err == nil {
		var req map[string]string
		if json.Unmarshal(raw, &req) == nil && strings.TrimSpace(req["coreType"]) != "" {
			coreType = strings.TrimSpace(req["coreType"])
		}
	}
	path := coreConfigPath(coreType)
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"coreType": coreType, "path": path, "configJson": string(content)}, nil
}

func (w *WebSocketReporter) handleRestartCore(data interface{}) error {
	coreType := "sing-box"
	if raw, err := json.Marshal(data); err == nil {
		var req map[string]string
		if json.Unmarshal(raw, &req) == nil && strings.TrimSpace(req["coreType"]) != "" {
			coreType = strings.TrimSpace(req["coreType"])
		}
	}
	return restartCore(coreType, coreConfigPath(coreType))
}

func coreConfigDir() string {
	if runtime.GOOS == "windows" {
		return ".flvxt2"
	}
	return "/etc/flvxt2"
}

func coreConfigPath(coreType string) string {
	name := "sing-box.json"
	switch strings.ToLower(strings.TrimSpace(coreType)) {
	case "gost":
		name = "gost.json"
	case "xray":
		name = "xray.json"
	}
	return coreConfigDir() + string(os.PathSeparator) + name
}

func validateCoreConfig(coreType, path string) error {
	if strings.EqualFold(coreType, "sing-box") {
		if err := ensureSingBoxInstalled(); err != nil {
			return err
		}
		if _, err := exec.Command("sing-box", "check", "-c", path).CombinedOutput(); err != nil {
			return fmt.Errorf("sing-box config check failed: %v (diagnostic output redacted)", err)
		}
	}
	return nil
}

func ensureSingBoxInstalled() error {
	if _, err := exec.LookPath("sing-box"); err == nil {
		return nil
	}
	if runtime.GOOS != "linux" {
		return fmt.Errorf("sing-box executable not found on this node")
	}
	if err := installSingBoxFromGitHub(); err != nil {
		return fmt.Errorf("sing-box executable not found and auto install failed: %v", err)
	}
	if _, err := exec.LookPath("sing-box"); err != nil {
		return fmt.Errorf("sing-box auto install finished but executable is still unavailable: %v", err)
	}
	return nil
}

func installSingBoxFromGitHub() error {
	arch := runtime.GOARCH
	switch arch {
	case "amd64", "arm64", "armv7":
	default:
		return fmt.Errorf("unsupported sing-box architecture: %s", arch)
	}
	apiURL := "https://api.github.com/repos/SagerNet/sing-box/releases/latest"
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "flvxt2-agent")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("query sing-box release failed: HTTP %d", resp.StatusCode)
	}
	var release struct {
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return err
	}
	want := fmt.Sprintf("linux-%s.tar.gz", arch)
	downloadURL := ""
	for _, asset := range release.Assets {
		name := strings.ToLower(asset.Name)
		if strings.Contains(name, want) && !strings.Contains(name, ".asc") && !strings.Contains(name, ".sha") {
			downloadURL = asset.URL
			break
		}
	}
	if downloadURL == "" {
		return fmt.Errorf("sing-box release asset for %s not found", want)
	}
	tmp, err := os.CreateTemp("", "sing-box-*.tar.gz")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	defer tmp.Close()
	if err := downloadToFile(downloadURL, tmp); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return extractSingBoxBinary(tmp, "/usr/local/bin/sing-box")
}

func downloadToFile(url string, out *os.File) error {
	_, err := downloadWithLimits(url, out, upgradeSourceStallTimeout, upgradeSourceTimeout, nil)
	return err
}

func extractSingBoxBinary(src io.Reader, target string) error {
	gz, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	tmpTarget := target + ".tmp"
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if header.FileInfo().IsDir() || filepath.Base(header.Name) != "sing-box" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		out, err := os.OpenFile(tmpTarget, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, tr)
		closeErr := out.Close()
		if copyErr != nil {
			_ = os.Remove(tmpTarget)
			return copyErr
		}
		if closeErr != nil {
			_ = os.Remove(tmpTarget)
			return closeErr
		}
		if err := os.Rename(tmpTarget, target); err != nil {
			_ = os.Remove(tmpTarget)
			return err
		}
		return os.Chmod(target, 0755)
	}
	return fmt.Errorf("sing-box binary not found in archive")
}

func restartCore(coreType, path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	normalizedCore := strings.ToLower(strings.TrimSpace(coreType))
	if normalizedCore == "" {
		normalizedCore = "sing-box"
	}
	executable := normalizedCore
	if normalizedCore == "sing-box" {
		executable = "sing-box"
		if err := ensureSingBoxInstalled(); err != nil {
			return err
		}
	}
	execPath, err := exec.LookPath(executable)
	if err != nil {
		return fmt.Errorf("%s executable not found on this node; offline deployment will not download it", executable)
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return fmt.Errorf("systemctl not found; config was written but %s cannot be managed automatically", normalizedCore)
	}
	serviceName := "flvxt2-" + normalizedCore
	if err := ensureCoreSystemdService(serviceName, normalizedCore, execPath, path); err != nil {
		return err
	}
	if out, err := exec.Command("systemctl", "restart", serviceName).CombinedOutput(); err != nil {
		return fmt.Errorf("restart %s failed: %v: %s", serviceName, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func ensureCoreSystemdService(serviceName, coreType, execPath, configPath string) error {
	if coreType != "sing-box" {
		return nil
	}
	unitPath := "/etc/systemd/system/" + serviceName + ".service"
	unit := fmt.Sprintf(`[Unit]
Description=flvxt2 managed %s core
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=%s run -c %s
Restart=on-failure
RestartSec=5s
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
`, coreType, execPath, configPath)
	if err := atomicfile.WriteFile(unitPath, []byte(unit), 0644); err != nil {
		return fmt.Errorf("write %s failed: %v", unitPath, err)
	}
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("systemd daemon-reload failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("systemctl", "enable", serviceName).CombinedOutput(); err != nil {
		return fmt.Errorf("enable %s failed: %v: %s", serviceName, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func (w *WebSocketReporter) handleSetServiceMaxConnections(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	var req struct {
		ServiceName string `json:"serviceName"`
		MaxConns    int    `json:"maxConnections"`
	}
	if err := json.Unmarshal(jsonData, &req); err != nil {
		return fmt.Errorf("解析请求失败: %v", err)
	}
	if req.ServiceName == "" {
		return fmt.Errorf("服务名不能为空")
	}

	svc := registry.ServiceRegistry().Get(req.ServiceName)
	if svc == nil {
		return fmt.Errorf("服务 %s 不存在", req.ServiceName)
	}
	if ds, ok := svc.(interface{ SetMaxConns(int) }); ok {
		ds.SetMaxConns(req.MaxConns)
	}

	return nil
}

// quotaGroupBudgetWire is one SetQuotaGroups entry. Plan 158: landing-user-*
// groups (per-user landing Core groups) carry two more fields and go to the
// landing manager; every other group feeds the service registry as before.
type quotaGroupBudgetWire struct {
	Group                string `json:"group"`
	MaxConnections       int    `json:"maxConnections"`
	MaxClientIPs         int    `json:"maxClientIps"`
	ServerMaxConnections *int   `json:"serverMaxConnections,omitempty"`
	RelayIPs             int    `json:"relayIps,omitempty"`
	// SharedIPs (forward groups): the user's IPs counted elsewhere.
	SharedIPs []string `json:"sharedIps,omitempty"`
}

func (w *WebSocketReporter) handleSetQuotaGroups(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化配额组失败: %v", err)
	}
	var wire []quotaGroupBudgetWire
	if err := json.Unmarshal(jsonData, &wire); err != nil {
		return fmt.Errorf("解析配额组失败: %v", err)
	}
	// An empty list resets the landing groups (the panel sends it only to
	// agents reporting landing_user_limits, after their last landing group
	// went away); forward groups are unchanged by it.
	budgets := make([]service.QuotaGroupBudget, 0, len(wire))
	landingBudgets := []landing.GroupBudget{}
	for _, b := range wire {
		if strings.HasPrefix(strings.TrimSpace(b.Group), landing.UserGroupPrefix) {
			server := int64(-1)
			if b.ServerMaxConnections != nil {
				server = int64(*b.ServerMaxConnections)
			}
			landingBudgets = append(landingBudgets, landing.GroupBudget{Group: strings.TrimSpace(b.Group), MaxConnections: int64(b.MaxConnections), MaxClientIPs: b.MaxClientIPs, ServerMaxConnections: server, RelayIPs: b.RelayIPs})
			continue
		}
		budgets = append(budgets, service.QuotaGroupBudget{Group: b.Group, MaxConnections: b.MaxConnections, MaxClientIPs: b.MaxClientIPs, SharedIPs: b.SharedIPs})
	}
	if err := landing.Default().SetGroupBudgets(landingBudgets); err != nil {
		return err
	}
	if len(budgets) == 0 {
		return nil
	}
	if err := service.SetQuotaGroupBudgets(budgets); err != nil {
		return err
	}
	if w.nftablesMgr != nil {
		return w.nftablesMgr.ReconcileQuota()
	}
	return nil
}

// quotaGroupUsages = the forward quota groups plus, since plan 158, the
// per-user landing groups (last Core snapshot, no extra call).
func quotaGroupUsages() []service.QuotaGroupUsage {
	usages := service.QuotaGroupUsages()
	for _, g := range landing.Default().GroupUsages() {
		usages = append(usages, service.QuotaGroupUsage{Group: g.Group, Connections: g.Connections, ClientIPs: g.ClientIPs, RelayConnections: g.RelayConnections})
	}
	return usages
}

func (w *WebSocketReporter) handleResetTraffic(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败：%v", err)
	}

	var req struct {
		Reason string `json:"reason"`
		NodeID int64  `json:"nodeId"` // 面板传入的节点 ID
	}
	if err := json.Unmarshal(jsonData, &req); err != nil {
		return fmt.Errorf("解析请求失败：%v", err)
	}

	bm := traffic.GetManager()

	// 如果基线管理器未初始化，使用传入的 nodeId 初始化
	if bm == nil && req.NodeID > 0 {
		configDir := getConfigDir(w.serviceName)
		baselinePath := configDir + "/traffic_baseline.json"
		if _, err := traffic.InitBaselineManager(req.NodeID, baselinePath); err != nil {
			return fmt.Errorf("初始化基线管理器失败：%v", err)
		}
		bm = traffic.GetManager()

		// 保存 node_id 到 config.json
		w.nodeID = req.NodeID
		configPath := configDir + "/config.json"
		var config map[string]interface{}
		if data, err := os.ReadFile(configPath); err == nil {
			json.Unmarshal(data, &config)
		} else {
			config = make(map[string]interface{})
		}
		config["node_id"] = w.nodeID
		data, _ := json.MarshalIndent(config, "", "  ")
		if err := atomicfile.WriteFile(configPath, data, 0600); err != nil {
			fmt.Printf("⚠️ 保存 node_id 失败：%v\n", err)
		}

		fmt.Printf("✅ 基线管理器初始化成功，node_id: %d\n", w.nodeID)

		// 创建初始基线（使用当前网卡流量，这样后续显示的流量是从安装时刻开始的增量）
		networkStats := getNetworkStats()
		if _, err := bm.CreateInitialBaseline(networkStats.BytesReceived, networkStats.BytesTransmitted, ""); err != nil {
			fmt.Printf("⚠️ 创建初始基线失败：%v\n", err)
		} else {
			fmt.Printf("✅ 初始流量基线已创建（上行：%d, 下行：%d）\n", networkStats.BytesReceived, networkStats.BytesTransmitted)
		}
	}

	if bm == nil {
		return fmt.Errorf("基线管理器未初始化")
	}

	// 获取当前网卡流量
	networkStats := getNetworkStats()

	// 创建手动归零基线（归档当前周期，创建新周期）
	_, err = bm.CreateManualBaseline(networkStats.BytesReceived, networkStats.BytesTransmitted, req.Reason)
	if err != nil {
		return fmt.Errorf("创建基线失败：%v", err)
	}

	fmt.Printf("✅ 流量已归零：%s\n", req.Reason)
	return nil
}

func (w *WebSocketReporter) handleAddChain(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	var chainConfig config.ChainConfig
	if err := json.Unmarshal(jsonData, &chainConfig); err != nil {
		return fmt.Errorf("解析链配置失败: %v", err)
	}

	req := createChainRequest{Data: chainConfig}
	return createChain(req)
}

func (w *WebSocketReporter) handleUpdateChain(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	// 对于更新操作，Java端发送的格式可能是: {"chain": "name", "data": {...}}
	var updateReq struct {
		Chain string             `json:"chain"`
		Data  config.ChainConfig `json:"data"`
	}

	// 尝试解析为更新请求格式。A plain ChainConfig also decodes into the envelope
	// without an error (unknown fields are ignored), so an envelope without
	// chain data falls back to the plain form too.
	if err := json.Unmarshal(jsonData, &updateReq); err != nil || (strings.TrimSpace(updateReq.Data.Name) == "" && len(updateReq.Data.Hops) == 0) {
		// 如果失败，可能是直接的ChainConfig，从name字段获取chain名称
		var chainConfig config.ChainConfig
		if err := json.Unmarshal(jsonData, &chainConfig); err != nil {
			return fmt.Errorf("解析链配置失败: %v", err)
		}
		updateReq.Chain = chainConfig.Name
		updateReq.Data = chainConfig
	}

	req := updateChainRequest{
		Chain: updateReq.Chain,
		Data:  updateReq.Data,
	}
	return updateChain(req)
}

func (w *WebSocketReporter) handleDeleteChain(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	// 删除操作可能是: {"chain": "name"} 或者直接是链名称字符串
	var deleteReq deleteChainRequest

	// 尝试解析为删除请求格式
	if err := json.Unmarshal(jsonData, &deleteReq); err != nil {
		// 如果失败，可能是字符串格式的名称
		var chainName string
		if err := json.Unmarshal(jsonData, &chainName); err != nil {
			return fmt.Errorf("解析链删除请求失败: %v", err)
		}
		deleteReq.Chain = chainName
	}

	return deleteChain(deleteReq)
}

// Limiter 命令处理函数
func (w *WebSocketReporter) handleAddLimiter(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	var limiterConfig config.LimiterConfig
	if err := json.Unmarshal(jsonData, &limiterConfig); err != nil {
		return fmt.Errorf("解析限流器配置失败: %v", err)
	}

	req := createLimiterRequest{Data: limiterConfig}
	return createLimiter(req)
}

func (w *WebSocketReporter) handleUpdateLimiter(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	// 对于更新操作，Java端发送的格式可能是: {"limiter": "name", "data": {...}}
	var updateReq struct {
		Limiter string               `json:"limiter"`
		Data    config.LimiterConfig `json:"data"`
	}

	// 尝试解析为更新请求格式
	if err := json.Unmarshal(jsonData, &updateReq); err != nil {
		// 如果失败，可能是直接的LimiterConfig，从name字段获取limiter名称
		var limiterConfig config.LimiterConfig
		if err := json.Unmarshal(jsonData, &limiterConfig); err != nil {
			return fmt.Errorf("解析限流器配置失败: %v", err)
		}
		updateReq.Limiter = limiterConfig.Name
		updateReq.Data = limiterConfig
	}

	req := updateLimiterRequest{
		Limiter: updateReq.Limiter,
		Data:    updateReq.Data,
	}
	return updateLimiter(req)
}

func (w *WebSocketReporter) handleDeleteLimiter(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败: %v", err)
	}

	// 删除操作可能是: {"limiter": "name"} 或者直接是限流器名称字符串
	var deleteReq deleteLimiterRequest

	// 尝试解析为删除请求格式
	if err := json.Unmarshal(jsonData, &deleteReq); err != nil {
		// 如果失败，可能是字符串格式的名称
		var limiterName string
		if err := json.Unmarshal(jsonData, &limiterName); err != nil {
			return fmt.Errorf("解析限流器删除请求失败: %v", err)
		}
		deleteReq.Limiter = limiterName
	}

	return deleteLimiter(deleteReq)
}

// handleSetProtocol 处理设置屏蔽协议的命令
func (w *WebSocketReporter) handleSetProtocol(data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化协议设置失败: %v", err)
	}

	// 支持 {"http":0/1, "tls":0/1, "socks":0/1, "blockOther":0/1}
	var req struct {
		HTTP       *int `json:"http"`
		TLS        *int `json:"tls"`
		SOCKS      *int `json:"socks"`
		BlockOther *int `json:"blockOther"`
	}
	if err := json.Unmarshal(jsonData, &req); err != nil {
		return fmt.Errorf("解析协议设置失败: %v", err)
	}

	// 读取当前值作为默认
	httpVal, tlsVal, socksVal, blockOtherVal := 0, 0, 0, 0

	if req.HTTP != nil {
		if *req.HTTP != 0 && *req.HTTP != 1 {
			return fmt.Errorf("http 取值必须为0或1")
		}
		httpVal = *req.HTTP
	}
	if req.TLS != nil {
		if *req.TLS != 0 && *req.TLS != 1 {
			return fmt.Errorf("tls 取值必须为0或1")
		}
		tlsVal = *req.TLS
	}
	if req.SOCKS != nil {
		if *req.SOCKS != 0 && *req.SOCKS != 1 {
			return fmt.Errorf("socks 取值必须为0或1")
		}
		socksVal = *req.SOCKS
	}
	if req.BlockOther != nil {
		if *req.BlockOther != 0 && *req.BlockOther != 1 {
			return fmt.Errorf("blockOther 取值必须为0或1")
		}
		blockOtherVal = *req.BlockOther
	}

	// 设置至 service，全量传递（未提供的值沿用0）
	service.SetProtocolBlock(httpVal, tlsVal, socksVal, blockOtherVal)

	// 同步写入本地 config.json
	if err := w.updateLocalConfigJSON(httpVal, tlsVal, socksVal, blockOtherVal); err != nil {
		return fmt.Errorf("写入 config.json 失败：%v", err)
	}
	return nil
}

// sendUpgradeProgress 通过 WS 发送升级进度消息
func (w *WebSocketReporter) sendUpgradeProgress(stage string, percent int, message string) {
	if upgradeProgressObserver != nil {
		upgradeProgressObserver(stage, percent, message)
	}
	response := CommandResponse{
		Type:    "UpgradeProgress",
		Success: true,
		Message: message,
		Data: map[string]interface{}{
			"stage":   stage,
			"percent": percent,
		},
	}
	w.sendResponse(response)
}

func (w *WebSocketReporter) handleUpgradeAgent(data interface{}) (err error) {
	defer func() {
		if err != nil {
			// Ends the panel's progress bar; the command response carries the reason too.
			w.sendUpgradeProgress("failed", 100, "升级失败："+err.Error())
		}
	}()
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化数据失败：%v", err)
	}

	var req struct {
		DownloadURLs []string `json:"downloadUrls"`
		ChecksumURLs []string `json:"checksumUrls"`
		Version      string   `json:"version"`
	}
	if err := json.Unmarshal(jsonData, &req); err != nil {
		return fmt.Errorf("解析升级参数失败：%v", err)
	}
	if len(req.DownloadURLs) == 0 {
		return fmt.Errorf("下载地址不能为空")
	}

	// Resolve and check the target before downloading anything.
	install := resolveAgentInstall(w.serviceName)
	if err := install.check(); err != nil {
		return err
	}
	if install.Source == "executable" {
		fmt.Printf("ℹ️ config.json 没有 service_name，按运行中的程序升级 %s (%s)\n", install.Binary, install.Unit)
	}

	w.sendUpgradeProgress("downloading", 0, "开始下载升级包...")

	binaryName := install.Name
	binaryPath := install.Binary
	tmpPath := binaryPath + ".new"
	backupPath := binaryPath + ".old"
	source, downloaded, digest, err := downloadUpgradeSources(req.DownloadURLs, tmpPath,
		upgradeSourceStallTimeout, upgradeSourceTimeout, w.sendUpgradeProgress)
	if err != nil {
		return err
	}
	checksumURL := ""
	if source < len(req.ChecksumURLs) {
		checksumURL = strings.ReplaceAll(req.ChecksumURLs[source], "{ARCH}", runtime.GOARCH)
	}

	w.sendUpgradeProgress("downloading", 100, fmt.Sprintf("下载完成 (%d bytes)", downloaded))

	// Checksum 校验
	if checksumURL != "" {
		w.sendUpgradeProgress("verifying", 0, "校验文件完整性...")
		checksumClient := &http.Client{Timeout: upgradeSourceStallTimeout}
		checksumResp, err := checksumClient.Get(checksumURL)
		if err == nil {
			defer checksumResp.Body.Close()
			if checksumResp.StatusCode == http.StatusOK {
				checksumBody, err := io.ReadAll(checksumResp.Body)
				if err == nil {
					// 格式："<hash>  <filename>" 或 "<hash>"
					expectedHash := strings.TrimSpace(strings.Split(string(checksumBody), " ")[0])
					actualHash := hex.EncodeToString(digest)
					if !strings.EqualFold(expectedHash, actualHash) {

						os.Remove(tmpPath)
						return fmt.Errorf("校验失败: 期望 %s, 实际 %s", expectedHash, actualHash)
					}
					fmt.Printf("✅ Checksum 校验通过: %s\n", actualHash)
				}
			}
		}
		w.sendUpgradeProgress("verifying", 100, "校验通过")
	}

	if err := os.Chmod(tmpPath, 0755); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("设置执行权限失败: %v", err)
	}

	// 备份旧版本
	w.sendUpgradeProgress("installing", 50, "备份旧版本...")
	if _, err := os.Stat(binaryPath); err == nil {
		// 复制旧文件作为备份（不用 rename，因为可能正在运行）
		oldData, err := os.ReadFile(binaryPath)
		if err == nil {
			_ = os.WriteFile(backupPath, oldData, 0755)
			fmt.Println("📦 旧版本已备份到", backupPath)
		}
	}

	w.sendUpgradeProgress("installing", 80, "准备重启...")
	fmt.Printf("✅ 升级包下载完成 (%d bytes), 准备重启...\n", downloaded)

	// 执行重启脚本
	// 使用 systemd-run 在独立的 transient unit 中运行重启脚本，
	// 避免 systemctl stop 杀死 cgroup 内所有进程（包括此脚本自身）导致 mv 未执行。
	svcFile := install.Unit

	var script string
	if install.Source == "service_name" && strings.HasPrefix(install.Name, legacyAgentPrefix) {
		// OTA 升级时自动迁移 flux_agent* → flvx_agent* (支持多实例后缀)
		suffix := strings.TrimPrefix(w.serviceName, "flux_agent")
		newName := "flvx_agent" + suffix
		newConfigDir := "/etc/" + newName
		newBinaryPath := newConfigDir + "/" + newName
		newSvcFile := "/etc/systemd/system/" + newName + ".service"
		oldConfigDir := "/etc/" + w.serviceName
		script = fmt.Sprintf(
			"sleep 1 && "+
				"systemctl stop %[1]s && "+
				"systemctl disable %[1]s && "+
				"mkdir -p %[5]s && "+
				"cp -r %[7]s/* %[5]s/ && "+
				`sed -i 's/"service_name"[[:space:]]*:[[:space:]]*"[^"]*"/"service_name": "%[2]s"/' `+"%[5]s/config.json && "+
				"cp /etc/systemd/system/%[1]s.service %[6]s && "+
				`sed -i 's/%[1]s/%[2]s/g' %[6]s && `+
				`sed -i 's|%[7]s|%[5]s|g' %[6]s && `+
				"rm /etc/systemd/system/%[1]s.service && "+
				"systemctl daemon-reload && "+
				"mv %[3]s %[4]s && "+
				"sed -i 's/^StandardOutput=null$/StandardOutput=journal/' %[6]s && "+
				"sed -i 's/^StandardError=null$/StandardError=journal/' %[6]s && "+
				"systemctl daemon-reload && "+
				"systemctl start %[2]s",
			w.serviceName, newName, tmpPath, newBinaryPath, newConfigDir, newSvcFile, oldConfigDir,
		)
	} else {
		script = fmt.Sprintf("sleep 1 && systemctl stop %s && mv %s %s && sed -i 's/^StandardOutput=null$/StandardOutput=journal/' %s && sed -i 's/^StandardError=null$/StandardError=journal/' %s && systemctl daemon-reload && systemctl start %s", binaryName, tmpPath, binaryPath, svcFile, svcFile, binaryName)
	}

	if err := startAgentScript(script); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("启动重启脚本失败: %v", err)
	}

	w.sendUpgradeProgress("installing", 100, "重启中...")
	fmt.Println("🔄 重启脚本已启动, Agent 将在 1 秒后重启...")
	return nil
}

func (w *WebSocketReporter) handleRollbackAgent(data interface{}) (err error) {
	defer func() {
		if err != nil {
			w.sendUpgradeProgress("failed", 100, "回退失败："+err.Error())
		}
	}()
	install := resolveAgentInstall(w.serviceName)
	binaryName := install.Name
	binaryPath := install.Binary
	backupPath := binaryPath + ".old"

	// 检查备份文件是否存在
	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		return fmt.Errorf("没有可用的备份文件，无法回退")
	}
	if err := install.check(); err != nil {
		return err
	}

	fmt.Println("🔄 开始回退到旧版本...")

	// 推送进度：准备中
	w.sendUpgradeProgress("rollback", 0, "准备回退...")

	// 执行回退脚本（同升级逻辑，使用 systemd-run 避免 cgroup 问题）
	svcFile := install.Unit
	script := fmt.Sprintf("sleep 1 && systemctl stop %s && cp %s %s && sed -i 's/^StandardOutput=null$/StandardOutput=journal/' %s && sed -i 's/^StandardError=null$/StandardError=journal/' %s && systemctl daemon-reload && systemctl start %s", binaryName, backupPath, binaryPath, svcFile, svcFile, binaryName)
	if err := startAgentScript(script); err != nil {
		return fmt.Errorf("启动回退脚本失败：%v", err)
	}

	// 推送进度：回退中
	w.sendUpgradeProgress("rollback", 50, "回退中...")

	fmt.Println("🔄 回退脚本已启动，Agent 将在 1 秒后重启...")

	// 推送进度：完成
	w.sendUpgradeProgress("rollback", 100, "回退完成")

	return nil
}

// updateLocalConfigJSON 将 http/tls/socks/blockOther 写入工作目录下的 config.json
func (w *WebSocketReporter) updateLocalConfigJSON(httpVal int, tlsVal int, socksVal int, blockOtherVal int) error {
	configDir := getConfigDir(w.serviceName)
	path := configDir + "/config.json"
	return updateProtocolSettings(path, httpVal, tlsVal, socksVal, blockOtherVal)
}

func updateProtocolSettings(path string, httpVal int, tlsVal int, socksVal int, blockOtherVal int) error {
	return updateAgentSettings(path, map[string]interface{}{
		"http": httpVal, "tls": tlsVal, "socks": socksVal, "block_other": blockOtherVal,
	})
}

func updateAgentSettings(path string, values map[string]interface{}) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cfg := make(map[string]json.RawMessage)
	if err := json.Unmarshal(b, &cfg); err != nil {
		return err
	}

	for key, value := range values {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		cfg[key] = raw
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(path, data, info.Mode().Perm())
}

// handleCall 处理服务端的call回调消息
func (w *WebSocketReporter) handleCall(data interface{}) error {
	// 解析call数据
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化call数据失败: %v", err)
	}

	// 可以根据call的具体内容进行不同的处理
	var callData map[string]interface{}
	if err := json.Unmarshal(jsonData, &callData); err != nil {
		return fmt.Errorf("解析call数据失败: %v", err)
	}

	fmt.Printf("🔔 收到服务端call回调: %v\n", callData)

	// 根据call的类型执行不同的操作
	if callType, exists := callData["type"]; exists {
		switch callType {
		case "ping":
			fmt.Printf("📡 收到ping，发送pong回应\n")
			// 可以在这里发送pong响应
		case "info_request":
			fmt.Printf("📊 服务端请求额外信息\n")
			// 可以在这里发送额外的系统信息
		case "command":
			fmt.Printf("⚡ 服务端发送执行命令\n")
			// 可以在这里执行特定命令
		default:
			fmt.Printf("❓ 未知的call类型: %v\n", callType)
		}
	}

	// 简单返回成功，表示call已被处理
	return nil
}

// sendResponse 发送响应消息到服务端
func (w *WebSocketReporter) sendResponse(response CommandResponse) {
	if err := w.writeResponse(response); err != nil {
		fmt.Printf("❌ 发送响应失败: %s\n", logsafe.Text(logsafe.Error(err), w.secret))
	}
}

func (w *WebSocketReporter) writeResponse(response CommandResponse) error {
	w.connMutex.Lock()
	defer w.connMutex.Unlock()

	if w.conn == nil || !w.connected {
		return fmt.Errorf("连接未建立")
	}

	jsonData, err := json.Marshal(response)
	if err != nil {
		return fmt.Errorf("序列化响应失败: %w", err)
	}

	messageData := w.encryptPayload(jsonData)

	// 检查消息大小，如果超过10MB则记录警告
	if len(messageData) > 10*1024*1024 && !isRoutineCommand(strings.TrimSuffix(response.Type, "Response")) {
		fmt.Printf("⚠️ 响应消息过大 (%.2f MB)，可能会被拒绝\n", float64(len(messageData))/(1024*1024))
	}

	// 设置较长的写入超时，以应对大消息
	timeout := 5 * time.Second
	if len(messageData) > 1024*1024 {
		timeout = 30 * time.Second
	}

	w.conn.SetWriteDeadline(time.Now().Add(timeout))
	if err := w.conn.WriteMessage(websocket.TextMessage, messageData); err != nil {
		w.sessionErrorLocked(w.conn, causeResponse, err)
		return err
	}
	return nil
}

// sendErrorResponse 发送错误响应
func (w *WebSocketReporter) sendErrorResponse(responseType, message string) {
	response := CommandResponse{
		Type:    responseType,
		Success: false,
		Message: message,
	}
	w.sendResponse(response)
}

// getUptime 获取系统开机时间（秒）
func getUptime() uint64 {
	uptime, err := host.Uptime()
	if err != nil {
		return 0
	}
	return uptime
}

// getNetworkStats 获取网络统计信息
func getNetworkStats() NetworkStats {
	var stats NetworkStats

	ioCounters, err := psnet.IOCounters(true)
	if err != nil {
		runtimeLogs.Logf("network-stats", err.Error(), "获取网络统计失败: %v", err)
		return stats
	}
	runtimeLogs.Recoverf("network-stats", "✅ 网络统计读取已恢复")

	for _, io := range ioCounters {
		if io.Name == "lo" || strings.HasPrefix(io.Name, "lo") {
			continue
		}
		stats.BytesReceived += io.BytesRecv
		stats.BytesTransmitted += io.BytesSent
	}

	if lastNetBytesReceived > 0 && stats.BytesReceived >= lastNetBytesReceived {
		stats.BytesRecvDelta = stats.BytesReceived - lastNetBytesReceived
	}
	if lastNetBytesTransmitted > 0 && stats.BytesTransmitted >= lastNetBytesTransmitted {
		stats.BytesSentDelta = stats.BytesTransmitted - lastNetBytesTransmitted
	}

	return stats
}

// getCPUInfo 获取CPU信息
func getCPUInfo() CPUInfo {
	var cpuInfo CPUInfo

	// 获取CPU使用率 (non-blocking)
	percentages, err := cpu.Percent(0, false)
	if err == nil && len(percentages) > 0 {
		cpuInfo.Usage = percentages[0]
	}

	return cpuInfo
}

// getMemoryInfo 获取内存信息
func getMemoryInfo() MemoryInfo {
	var memInfo MemoryInfo

	vmStat, err := mem.VirtualMemory()
	if err != nil {
		return memInfo
	}

	memInfo.Usage = vmStat.UsedPercent

	return memInfo
}

// getDiskInfo 获取磁盘信息
func getDiskInfo() DiskInfo {
	var diskInfo DiskInfo

	usage, err := disk.Usage("/")
	if err != nil {
		return diskInfo
	}

	diskInfo.Usage = usage.UsedPercent

	return diskInfo
}

// getLoadInfo 获取负载信息
func getLoadInfo() LoadInfo {
	var loadInfo LoadInfo

	avg, err := load.Avg()
	if err != nil {
		return loadInfo
	}

	loadInfo.Load1 = avg.Load1
	loadInfo.Load5 = avg.Load5
	loadInfo.Load15 = avg.Load15

	return loadInfo
}

// getConnectionInfo 获取连接信息
func getConnectionInfo() ConnectionInfo {
	now := time.Now().UnixMilli()
	const refreshEveryMs = int64((15 * time.Second) / time.Millisecond)

	connInfoCachedMu.Lock()
	if connInfoCachedAt > 0 && now-connInfoCachedAt < refreshEveryMs {
		v := connInfoCached
		connInfoCachedMu.Unlock()
		return v
	}
	connInfoCachedMu.Unlock()

	var connInfo ConnectionInfo

	connStats, err := psnet.Connections("tcp")
	if err == nil {
		connInfo.TCPConns = int64(len(connStats))
		// Plan 244: this agent's own idle warm-pool conns are not user
		// connections (the next hop still sees them as inbound).
		if idle := int64(warmpool.Default.Idle()); idle > 0 && idle <= connInfo.TCPConns {
			connInfo.TCPConns -= idle
		}
	}

	udpStats, err := psnet.Connections("udp")
	if err == nil {
		connInfo.UDPConns = int64(len(udpStats))
	}

	connInfoCachedMu.Lock()
	connInfoCached = connInfo
	connInfoCachedAt = now
	connInfoCachedMu.Unlock()

	return connInfo
}

const (
	serviceLogRateLimitInterval = "30s"
	serviceLogRateLimitBurst    = "200"
)

func hardenServiceUnitLogging(before string) string {
	before = strings.ReplaceAll(before, "StandardOutput=null", "StandardOutput=journal")
	before = strings.ReplaceAll(before, "StandardError=null", "StandardError=journal")

	lines := strings.Split(before, "\n")
	serviceStart, serviceEnd := -1, len(lines)
	hasInterval, hasBurst := false, false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "[Service]" {
			serviceStart = i
			continue
		}
		if serviceStart >= 0 && i > serviceStart && strings.HasPrefix(trimmed, "[") {
			serviceEnd = i
			break
		}
		if serviceStart >= 0 {
			hasInterval = hasInterval || strings.HasPrefix(trimmed, "LogRateLimitIntervalSec=")
			hasBurst = hasBurst || strings.HasPrefix(trimmed, "LogRateLimitBurst=")
		}
	}
	if serviceStart < 0 || hasInterval && hasBurst {
		return before
	}

	missing := make([]string, 0, 2)
	if !hasInterval {
		missing = append(missing, "LogRateLimitIntervalSec="+serviceLogRateLimitInterval)
	}
	if !hasBurst {
		missing = append(missing, "LogRateLimitBurst="+serviceLogRateLimitBurst)
	}
	lines = append(lines[:serviceEnd], append(missing, lines[serviceEnd:]...)...)
	return strings.Join(lines, "\n")
}

// fixServiceFile repairs legacy output suppression and adds a per-unit safety
// net. Program-level deduplication remains the primary protection.
func fixServiceFile(serviceName string) {
	serviceFile := "/etc/systemd/system/" + serviceName + ".service"
	data, err := os.ReadFile(serviceFile)
	if err != nil {
		return
	}
	before := string(data)
	after := hardenServiceUnitLogging(before)
	if after == before {
		return
	}
	if err := atomicfile.WriteFile(serviceFile, []byte(after), 0644); err != nil {
		fmt.Printf("⚠️ 修复 service 文件失败: %v\n", err)
		return
	}
	fmt.Println("🔧 已加固 service 日志配置 (journal + rate limit)")
	exec.Command("systemctl", "daemon-reload").Run()
}

// StartWebSocketReporterWithConfig 使用配置字段启动WebSocket报告器
func StartWebSocketReporterWithConfig(addr string, secret string, http int, tls int, socks int, blockOther int, version string, nodeID int64) *WebSocketReporter {

	// 先读取 config.json 获取 service_name
	type LocalConfig struct {
		ServiceName string `json:"service_name"`
	}
	var cfg LocalConfig
	configPath := ""
	for _, path := range agentConfigPaths() {
		if b, err := os.ReadFile(path); err == nil {
			json.Unmarshal(b, &cfg)
			configPath = path
			break
		}
	}
	configDir := getConfigDir(cfg.ServiceName)

	// 修复旧版 service 日志配置
	serviceName := cfg.ServiceName
	if serviceName == "" {
		serviceName = "flvx_agent"
	}
	fixServiceFile(serviceName)

	// 构建初始 WebSocket URL
	candidates := buildWebSocketCandidates(addr, secret, version, http, tls, socks, blockOther)
	fullURL := candidates[0]

	fmt.Printf("🔗 WebSocket 连接 URL: %s\n", sanitizeWebSocketURL(fullURL))

	reporter := NewWebSocketReporter(fullURL, secret)
	// 保存 addr, secret, version 供重连时使用
	reporter.addr = addr
	reporter.secret = secret
	reporter.version = version
	reporter.nodeID = nodeID
	reporter.serviceName = cfg.ServiceName
	reporter.initMachineProtection(configDir, configPath)
	reporter.initMonitorPorts(configDir, configPath)
	reporter.lkHost = newLKHostManager(configDir) // plan 269: state next to the agent config

	// 如果 config.json 中有 node_id，初始化基线管理器
	if nodeID > 0 {
		fmt.Printf("📋 检测到 node_id: %d，初始化基线管理器...\n", nodeID)
		baselinePath := configDir + "/traffic_baseline.json"
		if _, err := traffic.InitBaselineManager(nodeID, baselinePath); err != nil {
			fmt.Printf("⚠️ 初始化基线管理器失败：%v\n", err)
		} else {
			fmt.Printf("✅ 基线管理器初始化成功\n")

			// 首次启动时创建初始基线
			if bm := traffic.GetManager(); bm != nil {
				fmt.Printf("📊 检查当前基线状态...\n")
				if bm.GetCurrentBaseline() == nil {
					fmt.Printf("📝 当前没有基线，创建初始基线...\n")
					networkStats := getNetworkStats()
					// 续费周期从面板获取，这里先传空，后续通过命令更新
					if _, err := bm.CreateInitialBaseline(networkStats.BytesReceived, networkStats.BytesTransmitted, ""); err != nil {
						fmt.Printf("⚠️ 创建初始基线失败：%v\n", err)
					} else {
						fmt.Printf("✅ 初始流量基线已创建（上行：%d, 下行：%d）\n", networkStats.BytesReceived, networkStats.BytesTransmitted)
					}
				} else {
					fmt.Printf("ℹ️ 已存在基线，跳过创建\n")
				}
			}
		}
	} else {
		fmt.Printf("ℹ️ node_id 未配置，等待首次连接时从面板获取\n")
	}

	reporter.Start()
	return reporter
}

// handleTcpPing 处理TCP ping诊断命令
func (w *WebSocketReporter) handleTcpPing(data interface{}) (TcpPingResponse, error) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return TcpPingResponse{}, fmt.Errorf("序列化TCP ping数据失败: %v", err)
	}

	var req TcpPingRequest
	if err := json.Unmarshal(jsonData, &req); err != nil {
		return TcpPingResponse{}, fmt.Errorf("解析TCP ping请求失败: %v", err)
	}

	// 验证IP地址格式
	if net.ParseIP(req.IP) == nil && !isValidHostname(req.IP) {
		return TcpPingResponse{
			IP:           req.IP,
			Port:         req.Port,
			Success:      false,
			ErrorMessage: "无效的IP地址或主机名",
			RequestId:    req.RequestId,
		}, nil
	}

	// 验证端口范围
	if req.Port <= 0 || req.Port > 65535 {
		return TcpPingResponse{
			IP:           req.IP,
			Port:         req.Port,
			Success:      false,
			ErrorMessage: "无效的端口号，范围应为1-65535",
			RequestId:    req.RequestId,
		}, nil
	}

	// 设置默认值
	if req.Count <= 0 {
		req.Count = 4
	}
	if req.Timeout <= 0 {
		req.Timeout = 5000 // 默认5秒超时
	}

	// 执行TCP ping操作
	avgTime, packetLoss, kind, err := tcpPingHostClose(req.IP, req.Port, req.Count, req.Timeout, req.Graceful)

	response := TcpPingResponse{
		IP:        req.IP,
		Port:      req.Port,
		RequestId: req.RequestId,
	}

	if err != nil {
		response.Success = false
		response.ErrorMessage = err.Error()
		response.ErrorKind = kind
	} else {
		response.Success = true
		response.AverageTime = avgTime
		response.PacketLoss = packetLoss
	}

	return response, nil
}

// handleServiceMonitorCheck executes a service monitor check on this node.
// It always returns a result (command execution is considered successful even if the check fails).
func (w *WebSocketReporter) handleServiceMonitorCheck(data interface{}) (ServiceMonitorCheckResult, error) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return ServiceMonitorCheckResult{}, fmt.Errorf("序列化检查数据失败: %v", err)
	}

	var req ServiceMonitorCheckRequest
	if err := json.Unmarshal(jsonData, &req); err != nil {
		return ServiceMonitorCheckResult{}, fmt.Errorf("解析检查请求失败: %v", err)
	}

	checkType := strings.ToLower(strings.TrimSpace(req.Type))
	target := strings.TrimSpace(req.Target)
	res := ServiceMonitorCheckResult{MonitorID: req.MonitorID}

	if checkType != "tcp" && checkType != "icmp" {
		res.Success = false
		res.ErrorMessage = "不支持的检查类型"
		return res, nil
	}
	if target == "" {
		res.Success = false
		res.ErrorMessage = "检查目标为空"
		return res, nil
	}

	timeoutSec := req.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = 5
	}
	timeout := time.Duration(timeoutSec) * time.Second

	start := time.Now()

	switch checkType {
	case "tcp":
		// Validate and normalize host:port.
		_, _, splitErr := net.SplitHostPort(target)
		if splitErr != nil {
			res.Success = false
			res.ErrorMessage = "无效的TCP目标"
			res.LatencyMs = float64(time.Since(start).Milliseconds())
			return res, nil
		}
		conn, dialErr := net.DialTimeout("tcp", target, timeout)
		res.LatencyMs = float64(time.Since(start).Milliseconds())
		if dialErr != nil {
			res.Success = false
			res.ErrorMessage = dialErr.Error()
			return res, nil
		}
		_ = conn.Close()
		res.Success = true
		return res, nil

	case "icmp":
		rtt, pingErr := icmpPing(target, timeout)
		res.LatencyMs = float64(rtt.Milliseconds())
		if pingErr != nil {
			res.Success = false
			res.ErrorMessage = pingErr.Error()
			return res, nil
		}
		res.Success = true
		return res, nil
	}

	res.Success = false
	res.ErrorMessage = "未知错误"
	res.LatencyMs = float64(time.Since(start).Milliseconds())
	return res, nil
}

func icmpPing(target string, timeout time.Duration) (time.Duration, error) {
	start := time.Now()

	target = strings.TrimSpace(target)
	if target == "" {
		return time.Since(start), fmt.Errorf("无效的ICMP目标")
	}
	// Avoid accepting URL-like targets.
	if strings.Contains(target, "://") {
		return time.Since(start), fmt.Errorf("无效的ICMP目标")
	}
	if strings.HasPrefix(target, "[") && strings.HasSuffix(target, "]") {
		target = strings.TrimSuffix(strings.TrimPrefix(target, "["), "]")
	}

	ipAddr, err := net.ResolveIPAddr("ip", target)
	if err != nil || ipAddr == nil || ipAddr.IP == nil {
		if err == nil {
			err = fmt.Errorf("unknown address")
		}
		return time.Since(start), fmt.Errorf("解析目标失败: %v", err)
	}

	isV4 := ipAddr.IP.To4() != nil
	listenAddr := "0.0.0.0"
	proto := 1
	var echoType icmp.Type = ipv4.ICMPTypeEcho
	var echoReplyType icmp.Type = ipv4.ICMPTypeEchoReply
	networks := []string{"udp4", "ip4:icmp"}
	if !isV4 {
		listenAddr = "::"
		proto = 58
		echoType = ipv6.ICMPTypeEchoRequest
		echoReplyType = ipv6.ICMPTypeEchoReply
		networks = []string{"udp6", "ip6:ipv6-icmp"}
	}

	var conn *icmp.PacketConn
	selectedNetwork := ""
	var lastErr error
	for _, nw := range networks {
		c, err := icmp.ListenPacket(nw, listenAddr)
		if err == nil {
			conn = c
			selectedNetwork = nw
			break
		}
		lastErr = err
	}
	if conn == nil {
		if lastErr != nil {
			return time.Since(start), fmt.Errorf("创建ICMP连接失败: %v", lastErr)
		}
		return time.Since(start), fmt.Errorf("创建ICMP连接失败")
	}
	defer conn.Close()

	id := os.Getpid() & 0xffff
	seq := 1

	wm := icmp.Message{
		Type: echoType,
		Code: 0,
		Body: &icmp.Echo{
			ID:   id,
			Seq:  seq,
			Data: []byte("FLVX-PING"),
		},
	}
	wb, err := wm.Marshal(nil)
	if err != nil {
		return time.Since(start), err
	}

	_ = conn.SetDeadline(time.Now().Add(timeout))

	var dst net.Addr
	if strings.HasPrefix(selectedNetwork, "udp") {
		dst = &net.UDPAddr{IP: ipAddr.IP, Zone: ipAddr.Zone}
	} else {
		dst = &net.IPAddr{IP: ipAddr.IP, Zone: ipAddr.Zone}
	}

	if _, err := conn.WriteTo(wb, dst); err != nil {
		return time.Since(start), err
	}

	addrIP := func(a net.Addr) net.IP {
		switch v := a.(type) {
		case *net.IPAddr:
			return v.IP
		case *net.UDPAddr:
			return v.IP
		default:
			return nil
		}
	}

	rb := make([]byte, 1500)
	for {
		n, peer, err := conn.ReadFrom(rb)
		if err != nil {
			return time.Since(start), err
		}
		if p := addrIP(peer); p != nil && !p.Equal(ipAddr.IP) {
			continue
		}
		rm, err := icmp.ParseMessage(proto, rb[:n])
		if err != nil {
			continue
		}
		if rm.Type != echoReplyType {
			continue
		}
		echo, ok := rm.Body.(*icmp.Echo)
		if !ok {
			continue
		}
		if echo.Seq != seq {
			continue
		}
		// For non-privileged endpoints, the kernel may choose the ID.
		if !strings.HasPrefix(selectedNetwork, "udp") && echo.ID != id {
			continue
		}
		return time.Since(start), nil
	}
}

// tcpPingHost 执行TCP连接测试，返回平均连接时间和失败率
func tcpPingHost(ip string, port int, count int, timeoutMs int) (float64, float64, error) {
	avg, loss, _, err := tcpPingHostKind(ip, port, count, timeoutMs)
	return avg, loss, err
}

// tcpPingHostKind is tcpPingHost plus the kind of the last failure when every
// attempt failed.
func tcpPingHostKind(ip string, port int, count int, timeoutMs int) (float64, float64, string, error) {
	return tcpPingHostClose(ip, port, count, timeoutMs, false)
}

// tcpPingHostClose is tcpPingHostKind with the close mode of connected
// attempts (graceful: plan 259, see closeProbeConn; false = RST as before).
func tcpPingHostClose(ip string, port int, count int, timeoutMs int, graceful bool) (float64, float64, string, error) {
	var totalTime float64
	var successCount int
	var lastErr error

	timeout := time.Duration(timeoutMs) * time.Millisecond

	// 使用net.JoinHostPort来正确处理IPv4、IPv6和域名
	// 它会自动为IPv6地址添加方括号
	target := net.JoinHostPort(ip, fmt.Sprintf("%d", port))

	// 如果是域名，先解析一次DNS，避免每次连接都重新解析导致延迟累加
	if net.ParseIP(ip) == nil {
		// Resolve once so repeated attempts do not multiply DNS traffic.
		addrs, err := net.LookupHost(ip)
		if err != nil {
			return 0, 100.0, pingKindDNS, fmt.Errorf("DNS解析失败: %v", err)
		}
		if len(addrs) == 0 {
			return 0, 100.0, pingKindDNS, fmt.Errorf("DNS解析未返回任何IP地址")
		}

		// 使用第一个解析到的IP进行测试
		target = net.JoinHostPort(addrs[0], fmt.Sprintf("%d", port))
	}

	for i := 0; i < count; i++ {
		start := time.Now()

		// 创建带超时的TCP连接
		conn, err := net.DialTimeout("tcp", target, timeout)

		elapsed := time.Since(start)

		if err == nil {
			closeProbeConn(conn, graceful)
			totalTime += elapsed.Seconds() * 1000 // 转换为毫秒
			successCount++
		} else {
			lastErr = err
		}

		// 如果不是最后一次，等待一下再进行下次测试
		if i < count-1 {
			time.Sleep(100 * time.Millisecond)
		}
	}

	if successCount == 0 {
		kind := dialErrorKind(lastErr)
		if kind == pingKindRefused {
			return 0, 100.0, kind, fmt.Errorf("所有TCP连接尝试都失败（连接被拒绝：目标端口没有监听）")
		}
		return 0, 100.0, kind, fmt.Errorf("所有TCP连接尝试都失败")
	}

	avgTime := totalTime / float64(successCount)
	packetLoss := float64(count-successCount) / float64(count) * 100

	return avgTime, packetLoss, "", nil
}

// isValidHostname 验证主机名格式
func isValidHostname(hostname string) bool {
	if len(hostname) == 0 || len(hostname) > 253 {
		return false
	}

	// 简单的主机名验证
	for _, r := range hostname {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '.') {
			return false
		}
	}

	return true
}

// preprocessDurationFields 预处理 JSON 数据中的 duration 字段
func (w *WebSocketReporter) preprocessDurationFields(jsonData []byte) ([]byte, error) {
	var rawData interface{}
	if err := json.Unmarshal(jsonData, &rawData); err != nil {
		return nil, err
	}

	// 递归处理 duration 字段
	processed := w.processDurationInData(rawData)

	return json.Marshal(processed)
}

// processDurationInData 递归处理数据中的 duration 字段
func (w *WebSocketReporter) processDurationInData(data interface{}) interface{} {
	switch v := data.(type) {
	case []interface{}:
		// 处理数组
		for i, item := range v {
			v[i] = w.processDurationInData(item)
		}
		return v
	case map[string]interface{}:
		// 处理对象
		for key, value := range v {
			if key == "selector" {
				// 处理 selector 对象中的 failTimeout
				if selectorObj, ok := value.(map[string]interface{}); ok {
					if failTimeoutVal, exists := selectorObj["failTimeout"]; exists {
						if failTimeoutStr, ok := failTimeoutVal.(string); ok {
							// 将字符串格式的 duration 转换为纳秒数
							if duration, err := time.ParseDuration(failTimeoutStr); err == nil {
								selectorObj["failTimeout"] = int64(duration)
							}
						}
					}
				}
			}
			v[key] = w.processDurationInData(value)
		}
		return v
	default:
		return v
	}
}
