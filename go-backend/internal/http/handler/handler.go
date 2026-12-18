package handler

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/cnlanding"
	"go-backend/internal/health"
	"go-backend/internal/http/middleware"
	"go-backend/internal/http/response"
	"go-backend/internal/leikwan"
	"go-backend/internal/metrics"
	"go-backend/internal/probe"
	"go-backend/internal/security"
	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

type Handler struct {
	// Plan 147: per-node gate for agent public-IP reports.
	publicIPGateOnce sync.Once
	publicIPGate     *repo.PublicIPReportGate

	// Plan 286: GeoIP region of 落地服务器 public hosts (admin region groups).
	landingRegionOnce sync.Once
	landingRegionC    *landingRegionCache

	auth             authGuard
	leikwanPipeLocks [64]sync.Mutex
	leikwan          *leikwan.Client
	repo             *repo.Repository
	jwtSecret        string
	wsServer         *ws.Server
	metrics          *metrics.IngestionService
	healthCheck      *health.Checker
	bestPath         *bestPathManager
	ruleBest         *ruleBestManager // plan 180 「规则最优」 decisions (memory only)
	warm             *warmPoolManager // plan 244 预热池: last pushed state + 1 h stats (memory only)
	warmOnce         sync.Once
	// warmPoolCapableFn / warmPoolNodesFn / warmPoolVersionFn override the
	// warmPool handshake lookups in tests.
	warmPoolCapableFn func(int64) bool
	warmPoolNodesFn   func() []int64
	warmPoolVersionFn func(int64) int
	fluxVersion       string
	cnLandingChecker  *cnlanding.Checker
	quotaGroups       *quotaCoordinator

	captchaMu     sync.Mutex
	captchaTokens map[string]int64

	// Plan 196: Telegram 通知 bot (idle unless a token + bound chat).
	tg tgBotState
	// Plan 417: one 「发送通知」 at a time.
	tgBroadcast tgBroadcastState
	// Plan 419 r3: 「线路状态」 诊断 — one run at a time per user (user id →
	// struct{}); the per-line 10 s gap is lkThrottle "tgdiag:<uid>:<id>".
	tgDiag sync.Map

	jobsMu      sync.Mutex
	jobsCancel  context.CancelFunc
	jobsStarted bool
	jobsWG      sync.WaitGroup
	lkKick      chan struct{} // plan 269: 利群主机 sync loop kick
	lkThrottle  lkThrottle    // plan 272: sub-pull grace checks / 诊断 per user
	lkUsage     lkUsageState  // plan 273: 利群 vendor usage / device snapshots

	systemUpgradeMu sync.Mutex

	tunnelRuntimeLocks sync.Map
	nodeCommandSender  func(int64, string, interface{}, time.Duration) (ws.CommandResult, error)
	dnsCache           dnsCacheGuard // plan 240: one 「修复 DNS 缓存」 per node at a time, ≤ 1 / min
	// runtimeRevsCapable overrides the handshake capability check of the
	// reconnect diff (plan 138); tests replace it.
	runtimeRevsCapable func(int64) bool
	// recentPushes: runtime objects pushed to each node in the last minutes, so
	// a reconnect never removes an object another operation is still
	// dispatching (plan 138).
	recentPushes recentPushLog
	// userRatePushed: user rate limiters pushed per node session (plan 159).
	userRatePushed userRatePushLog
	// userRateCapableFn overrides the userRate handshake check; tests replace it.
	userRateCapableFn func(int64) bool
	// Plan 168: entry limits in the agent's kernel. entryRateTcFn overrides
	// the capability check (tests); entryRateMu serializes tree pushes.
	entryRateTcFn   func(int64) bool
	entryRateMu     sync.Mutex
	entryRatePushed entryRatePushLog
	entryRateDirty  entryRateDirty
	// chainSwapCapableFn / nodeOnlineFn override the chainSwap handshake check
	// and the agent session lookup (plan 165); tests replace them.
	chainSwapCapableFn func(int64) bool
	nodeOnlineFn       func(int64) bool
	// destOrderCapableFn overrides the destOrder handshake check (plan 180).
	destOrderCapableFn func(int64) bool
	// monitorPortCapableFn overrides the monitorPort handshake check (plan 255 检测端口).
	monitorPortCapableFn func(int64) bool
	nodeRedeployMu       sync.Mutex
	nodeRedeploy         *nodeRedeployScheduler
	redeployRetryMu      sync.Mutex
	redeployPending      map[tunnelNodeKey]*tunnelNodeRetry
	// Plan 248: agent OTA jobs (follow the agent's progress and reconnect).
	upgradeJobs agentUpgradeJobs
	// Plan 255 「线路监测」: scheduler, write buffer, live state (memory only).
	lineMonitor          lineMonitorRuntime
	lineMonitorCleanupWG sync.WaitGroup
	// Plan 310 r3: 利群 专线出口 → 落地 (1 ping / min per landing + exit) and
	// the 端内 samples of 线路监测 (memory only).
	lkLand lkLandRuntime

	nodeGroupHandler *NodeGroupHandler
	nodeTagHandler   *NodeTagHandler

	ddns    *ddnsManager    // node DDNS updater (plan 142), created on first use
	userSub *userSubManager // 用户专属域名 reconcile (plan 303), created on first use
	// lkDomain: 利群固定入口域名 pass (plan 370), created on first use.
	lkDomain *lkEntryDomainManager
	// lkObs: 利群入口 counters per host / port (plan 376, memory only).
	lkObs *lkObsStore

	nftablesDomainMu    sync.Mutex
	nftablesDomainCache map[int64]string

	flowUploads        *flowUploadDeduper
	flowEnforceMu      sync.Mutex
	landingTargetLocks [64]sync.Mutex  // legacy lookup through rule commit/rollback; bounded memory
	mutations          mutationLimiter // per-user rate limit on normal users' forward/landing mutations
	landingPolicyMu    sync.Mutex
	landingSyncMu      sync.Mutex
	sharedLandingMu    sync.Mutex
	sharedLanding      *sharedLandingState
	// Plan 243: shares held by the mass-vanish guard (landing_server id ->
	// message), published by the list round, read lock-free by the views.
	sharedHold sync.Map
	// Plan 271: per-request sync health (failure streaks, rate-limited log),
	// read by the views without sharedLandingMu.
	sharedHealthOnce sync.Once
	sharedHealthSt   *sharedSyncHealth
	// Plan 271: 备线 forward → 利群 rules (flow ingest bills the rule owner).
	lkBackups lkBackupIndex
	landingEgressMu  sync.Mutex // WARP registration
	egressDNSMu      sync.Mutex
	egressDNS        map[string]egressDNSEntry
	landingWarpAt    time.Time
	egressSyncWG     sync.WaitGroup  // background syncs after egress edits (tests wait)
	layerApply       layerApplyState // debounced push after global rule saves (plan 134)
	// Plan 402: 禁止端口扫描 / 单目标洪水 block notices (outbox + retry).
	scanBlockNote scanBlockNotifier
	// Plan 330: 单目标洪水 仅告警 notices (≤ 1 per node per hour, ≤ 1
	// message per minute) and the last written daily peak per node.
	landingFloodNote  landingScanNotifier
	landingFloodPeaks landingFloodPeakCache
	// Plan 337: rule alerts → admin Telegram (state passes + 解除禁用 lines).
	ruleAlertNote ruleAlertNotifier
	// landingRates keeps the last two committed counters per landing node for the
	// monitor's live rates (memory only); see landing_monitor_rates.go.
	landingRatesOnce sync.Once
	landingRates     *landingRateTracker
	// relaySources (plan 158): cached IPs of our own nodes (relay dedupe).
	relaySourcesOnce sync.Once
	relaySources     *relaySourceCache
	// sharedMachine keeps the latest whole-machine sample of each shared landing
	// server from Custom's status (plan 118, memory only).
	sharedMachineMu sync.Mutex
	sharedMachine   map[int64]sharedMachineSample
	// flowEnforceWG tracks the enforcement runner started after a /flow/upload answer (tests
	// wait on it); flowEnforceQ is its merging queue (plan 357).
	flowEnforceWG sync.WaitGroup
	flowEnforceQ  flowEnforceQueue
	// landingPush remembers landing policy pause/resume pushes (plan 357); guarded by landingPolicyMu.
	landingPush landingPushTracker
	pathLatencyMu sync.RWMutex
	pathLatency   map[int64]tunnelPathLatency
	// 线路机 chain rules (plan 108): single flight, rate limit, drivers; and
	// submit-key dedupe of normal rule creates.
	chains     chainGuard
	createIdem idemCache
	// chainHosts (plan 252): idle chain-only exit landings awaiting cleanup.
	chainHosts chainHostCleaner
	// Plan 177 「外部节点」 / 「链式代理」: subscription fetch cache + limits,
	// and the last compile's per-node chain notes per landing server.
	external externalState
	// subLink: plan 185 subscription links (caches and limits, memory only).
	subLink  subLinkState
	subLinkQ subLinkQueue // plan 261 规则集链接
	// probe: plan 187 公开探针 (latest reports, latency rings, snapshot hub;
	// memory only).
	probe probeState
	// whoami: plan 334 GET /api/v1/node/whoami (rate limit only).
	whoami whoamiState
}

// GetForwardConnections 获取指定转发的当前连接数
func (h *Handler) GetForwardConnections(nodeID int64, forwardID int64) int {
	if h.wsServer == nil {
		return 0
	}
	return h.wsServer.GetForwardCurrentConnections(nodeID, forwardID)
}

// GetFluxVersion 获取当前面板版本
func (h *Handler) GetFluxVersion() string {
	return h.fluxVersion
}

type loginRequest struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	CaptchaID string `json:"captchaId"`
}

type captchaVerifyRequest struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

type nameRequest struct {
	Name string `json:"name"`
}

type configSingleRequest struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type changePasswordRequest struct {
	NewUsername     string `json:"newUsername"`
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
	ConfirmPassword string `json:"confirmPassword"`
}

type flowItem struct {
	N string `json:"n"`
	U int64  `json:"u"`
	D int64  `json:"d"`
}

const (
	pngDataURLPrefix          = "data:image/png;base64,"
	jpegDataURLPrefix         = "data:image/jpeg;base64,"
	maxBrandAssetDataURLBytes = 1024 * 1024
	maxBackgroundDataURLBytes = 2 * 1024 * 1024
)

const (
	configKeyAppBackground       = "app_bg_image"
	configKeyGlobalAppBackground = "global_app_bg_image"
)

func New(repo *repo.Repository, jwtSecret string, fluxVersion string) *Handler {
	h := &Handler{
		lkKick:              make(chan struct{}, 1),
		leikwan:             leikwan.NewClient("", nil),
		repo:                repo,
		jwtSecret:           jwtSecret,
		wsServer:            ws.NewServer(repo, jwtSecret),
		metrics:             metrics.NewIngestionService(repo),
		healthCheck:         nil,
		bestPath:            newBestPathManager(),
		ruleBest:            newRuleBestManager(),
		warm:                newWarmPoolManager(),
		fluxVersion:         fluxVersion,
		cnLandingChecker:    cnlanding.New(nil),
		captchaTokens:       make(map[string]int64),
		nftablesDomainCache: make(map[int64]string),
		flowUploads:         newFlowUploadDeduper(flowUploadDedupeTTL, flowUploadDedupeMaxEntries),
	}
	// Plan 234: 最优 / 规则最优 read the 「自动切换门槛」 setting (repo cache).
	h.bestPath.margin = h.bestSwitchMargin
	h.ruleBest.margin = h.bestSwitchMargin
	h.auth = newAuthGuard(repo.GetUserAuthState)
	// Plan 417: a Telegram Mini App token needs its Telegram link.
	h.auth.state.SetTGLookup(repo.TGLinkTGIDs)
	h.wsServer.SetUserState(h.auth.state)
	h.wsServer.SetUserScopeResolver(h.wsUserScope)
	h.healthCheck = health.NewChecker(repo, h.wsServer)
	h.quotaGroups = newQuotaCoordinator(repo, func(nodeID int64, budgets []quotaGroupBudget) error {
		_, err := h.wsServer.SendCommand(nodeID, "SetQuotaGroups", budgets, 5*time.Second)
		return err
	})
	// Plan 231: agents announcing ipKey get key-form shared IP lists.
	h.quotaGroups.ipKeyed = h.wsServer.IPKeyCapable
	h.wsServer.SetNodeOnlineHook(h.onNodeOnline)
	h.wsServer.SetNodeOfflineHook(h.onNodeOffline)
	h.wsServer.SetUpgradeProgressHook(h.upgradeJobs.progress) // plan 248
	h.wsServer.SetLandingScanHook(h.onLandingScan)
	h.wsServer.SetLeiKwanHostHook(h.leiKwanHostIngest) // plan 269
	h.wsServer.SetNodeAddrsHook(h.onNodeAddrs)
	h.wsServer.SetPublicIPHook(h.onNodePublicIPReport) // plan 307
	h.wsServer.SetNodeMetricHook(func(nodeID int64, info ws.SystemInfo) {
		metricInfo := metrics.SystemInfo{
			Uptime:                 info.Uptime,
			BytesReceived:          info.BytesReceived,
			BytesTransmitted:       info.BytesTransmitted,
			PeriodBytesReceived:    info.PeriodBytesReceived,
			PeriodBytesTransmitted: info.PeriodBytesTransmitted,
			BaselineRecordedAt:     info.BaselineRecordedAt,
			NextResetAt:            info.NextResetAt,
			RenewalCycle:           info.RenewalCycle,
			CPUUsage:               info.CPUUsage,
			MemoryUsage:            info.MemoryUsage,
			DiskUsage:              info.DiskUsage,
			Load1:                  info.Load1,
			Load5:                  info.Load5,
			Load15:                 info.Load15,
			TCPConns:               info.TCPConns,
			UDPConns:               info.UDPConns,
			NetInSpeed:             info.NetInSpeed,
			NetOutSpeed:            info.NetOutSpeed,
		}
		h.metrics.RecordNodeMetric(nodeID, metricInfo)
		h.probeObserve(nodeID, probe.Sample{
			At: time.Now().UnixMilli(), CPU: info.CPUUsage, Mem: info.MemoryUsage, Disk: info.DiskUsage, Load1: info.Load1,
			NetIn: info.NetInSpeed, NetOut: info.NetOutSpeed, RxTotal: int64(info.BytesReceived), TxTotal: int64(info.BytesTransmitted),
			Uptime: int64(info.Uptime), TCP: info.TCPConns,
		})
		h.quotaGroups.Observe(nodeID, info.QuotaGroups)
		h.onWarmPoolReport(nodeID, info.WarmPool)
	})
	h.nodeGroupHandler = NewNodeGroupHandler(repo)
	h.nodeTagHandler = NewNodeTagHandler(repo)
	return h
}

func (h *Handler) WebSocketHandler() http.Handler {
	return h.wsServer
}

func (h *Handler) Register(mux *http.ServeMux) {
	h.registerLeiKwan(mux)
	h.registerLanding(mux)
	h.registerDDNS(mux)
	h.registerUserSubdomain(mux) // plan 303
	h.registerProbe(mux)
	h.registerNodePageGroups(mux) // plan 324
	h.registerTelegramBot(mux)
	h.registerTelegramPanel(mux)
	h.registerSwitchMargins(mux)
	mux.HandleFunc(StaleFrontendKickPath, h.staleFrontendKick)
	mux.HandleFunc("/api/v1/user/login", h.login)
	mux.HandleFunc("/api/v1/user/logout", h.logout)
	mux.HandleFunc("/api/v1/user/register", h.userRegister)
	mux.HandleFunc("/api/v1/user/list", h.userList)
	mux.HandleFunc("/api/v1/user/create", h.userCreate)
	mux.HandleFunc("/api/v1/user/update", h.userUpdate)
	mux.HandleFunc("/api/v1/user/delete", h.userDelete)
	mux.HandleFunc("/api/v1/user/batch-delete", h.userBatchDelete)
	mux.HandleFunc("/api/v1/user/reset", h.userResetFlow)
	mux.HandleFunc("/api/v1/user/batch-reset", h.userBatchResetFlow)
	mux.HandleFunc("/api/v1/user/quota/reset", h.userQuotaReset)
	mux.HandleFunc("/api/v1/user/quota/history", h.userQuotaHistory)
	mux.HandleFunc("/api/v1/user/quota/history/delete", h.userQuotaHistoryDelete)
	mux.HandleFunc("/api/v1/user/renewal-logs", h.userRenewalLogs)
	mux.HandleFunc("/api/v1/user/renewal-log/delete", h.deleteUserRenewalLog)
	mux.HandleFunc("/api/v1/user/toggle-auto-renew", h.userToggleAutoRenew)
	mux.HandleFunc("/api/v1/user/toggle-auto-buy-traffic", h.userToggleAutoBuyTraffic)
	mux.HandleFunc("/api/v1/user/update-order", h.userUpdateOrder)
	mux.HandleFunc("/api/v1/user/groups", h.userGroups)
	mux.HandleFunc("/api/v1/config/get", h.getConfigByName)
	mux.HandleFunc("/api/v1/config/list", h.getConfigs)
	mux.HandleFunc("/api/v1/config/update", h.updateConfigs)
	mux.HandleFunc("/api/v1/config/update-single", h.updateSingleConfig)
	mux.HandleFunc("/api/v1/system/version", h.systemVersion)
	mux.HandleFunc("/api/v1/system/check-updates", h.systemCheckUpdates)
	mux.HandleFunc("/api/v1/system/upgrade", h.systemUpgrade)
	mux.HandleFunc("/api/v1/backup/export", h.backupExport)
	mux.HandleFunc("/api/v1/backup/import", h.backupImport)
	mux.HandleFunc("/api/v1/backup/restore", h.backupImport)
	mux.HandleFunc("/api/v1/captcha/check", h.checkCaptcha)
	mux.HandleFunc("/api/v1/captcha/verify", h.captchaVerify)
	mux.HandleFunc("/api/v1/user/package", h.userPackage)
	// Plan 212: 主页 「服务器流量」 (own servers) and admin 「流量排行」.
	mux.HandleFunc("/api/v1/traffic/servers", h.trafficServers)
	mux.HandleFunc("/api/v1/traffic/landing-users", h.trafficLandingUsers)
	mux.HandleFunc("/api/v1/traffic/ranking", h.trafficRanking)
	mux.HandleFunc("/api/v1/traffic/ranking/user", h.trafficRankingUser)
	mux.HandleFunc("/api/v1/user/my-subscription", h.userMySubscription)
	mux.HandleFunc("/api/v1/user/updatePassword", h.updatePassword)
	mux.HandleFunc("/api/v1/node/list", h.nodeList)
	// Plan 255 「线路监测」 (admin only: /api/v1/node/ prefix + handler check).
	mux.HandleFunc("/api/v1/node/line-monitor/list", h.lineMonitorList)
	mux.HandleFunc("/api/v1/node/line-monitor/options", h.lineMonitorOptions)
	mux.HandleFunc("/api/v1/node/line-monitor/ports", h.lineMonitorPorts)
	mux.HandleFunc("/api/v1/node/line-monitor/chart/save", h.lineMonitorChartSave)
	mux.HandleFunc("/api/v1/node/line-monitor/chart/delete", h.lineMonitorChartDelete)
	mux.HandleFunc("/api/v1/node/line-monitor/chart/reorder", h.lineMonitorChartReorder)
	mux.HandleFunc("/api/v1/node/line-monitor/line/pause", h.lineMonitorLinePause)
	mux.HandleFunc("/api/v1/node/line-monitor/data", h.lineMonitorDataHandler)
	mux.HandleFunc("/api/v1/node/line-monitor/chart/user-visible", h.lineMonitorChartUserVisible) // plan 321
	// Plan 321: the read-only user view (any logged-in user).
	mux.HandleFunc("/api/v1/line-monitor/list", h.lineMonitorUserList)
	mux.HandleFunc("/api/v1/line-monitor/data", h.lineMonitorUserDataHandler)
	// Plan 255 part 2 检测端口 (admin only like the rest of /api/v1/node/).
	mux.HandleFunc("/api/v1/node/line-monitor/check-port/verify", h.lineMonitorCheckPortVerify)
	mux.HandleFunc("/api/v1/node/line-monitor/check-port/rotate", h.lineMonitorCheckPortRotate)
	mux.HandleFunc("/api/v1/node/line-monitor/check-port/command", h.lineMonitorCheckPortCommand)
	mux.HandleFunc("/api/v1/node/line-monitor/check-port/test", h.lineMonitorCheckPortTest)
	mux.HandleFunc("/api/v1/node/orphan-sweep", h.nodeOrphanSweep)
	mux.HandleFunc("/api/v1/node/detect-region", h.nodeDetectRegion)
	mux.HandleFunc("/api/v1/node/create", h.nodeCreate)
	mux.HandleFunc("/api/v1/node/update", h.nodeUpdate)
	mux.HandleFunc("/api/v1/node/vendor/options", h.nodeVendorOptions) // plan 318
	mux.HandleFunc("/api/v1/node/vendor/set", h.nodeVendorSet)         // plan 318 (backfill)
	mux.HandleFunc("/api/v1/node/delete", h.nodeDelete)
	mux.HandleFunc("/api/v1/node/install", h.nodeInstallDomestic)
	mux.HandleFunc("/api/v1/node/install-domestic", h.nodeInstallDomestic)
	mux.HandleFunc("/api/v1/node/install-overseas", h.nodeInstallOverseas)
	mux.HandleFunc("/api/v1/node/install-alternative", h.nodeInstallAlternative)
	mux.HandleFunc("/api/v1/node/install-offline", h.nodeInstallOffline)
	mux.HandleFunc("/api/v1/node/update-order", h.nodeUpdateOrder)
	mux.HandleFunc("/api/v1/node/dismiss-expiry-reminder", h.nodeDismissExpiryReminder)
	mux.HandleFunc("/api/v1/node/refresh-expiry-reminder", h.nodeRefreshExpiryReminder)
	mux.HandleFunc("/api/v1/node/batch-delete", h.nodeBatchDelete)
	mux.HandleFunc("/api/v1/node/check-status", h.nodeCheckStatus)
	mux.HandleFunc("/api/v1/node/upgrade", h.nodeUpgrade)
	mux.HandleFunc("/api/v1/node/dns-cache/ensure", h.nodeDNSCacheEnsure)
	mux.HandleFunc("/api/v1/node/batch-upgrade", h.nodeBatchUpgrade)
	mux.HandleFunc("/api/v1/node/upgrade/status", h.nodeUpgradeStatus) // plan 248
	mux.HandleFunc("/api/v1/node/releases", h.listReleases)
	mux.HandleFunc("/api/v1/node/batch-reset-traffic", h.nodeBatchResetTraffic)
	mux.HandleFunc("/api/v1/node/info", h.nodeInfo)
	mux.HandleFunc("/api/v1/node/report-ip", h.nodeReportIP)
	mux.HandleFunc("/api/v1/node/whoami", h.nodeWhoami) // plan 334
	mux.HandleFunc("/api/v1/node/tls-template/list", h.nodeTLSList)
	mux.HandleFunc("/api/v1/node/tls-template/save", h.nodeTLSSave)
	mux.HandleFunc("/api/v1/node/tls-template/delete", h.nodeTLSDelete)
	mux.HandleFunc("/api/v1/node/tls-template/reality-keypair", h.nodeTLSRealityKeypair)
	mux.HandleFunc("/api/v1/node/tls-template/reality-short-ids", h.nodeTLSRealityShortIDs)
	mux.HandleFunc("/api/v1/tls-template/list", h.nodeTLSList)
	mux.HandleFunc("/api/v1/tls-template/save", h.nodeTLSSave)
	mux.HandleFunc("/api/v1/tls-template/delete", h.nodeTLSDelete)
	mux.HandleFunc("/api/v1/tls-template/reality-keypair", h.nodeTLSRealityKeypair)
	mux.HandleFunc("/api/v1/tls-template/reality-short-ids", h.nodeTLSRealityShortIDs)
	mux.HandleFunc("/api/v1/node/deploy/detail", h.nodeDeployDetail)
	mux.HandleFunc("/api/v1/node/deploy/identity/regenerate", h.nodeIdentityRegenerate)
	mux.HandleFunc("/api/v1/node/deploy/inbound/save", h.nodeDeploySaveInbound)
	mux.HandleFunc("/api/v1/node/deploy/inbound/delete", h.nodeDeployDeleteInbound)
	mux.HandleFunc("/api/v1/node/deploy/apply", h.nodeDeployApply)
	mux.HandleFunc("/api/v1/node/deploy/rollback", h.nodeDeployRollback)
	mux.HandleFunc("/api/v1/node/wg/identity", h.wgIdentity)
	mux.HandleFunc("/api/v1/node/wg/identity/regenerate", h.wgIdentityRegenerate)
	mux.HandleFunc("/api/v1/path/list", h.pathList)
	mux.HandleFunc("/api/v1/path/detail", h.pathDetail)
	mux.HandleFunc("/api/v1/path/create", h.pathCreate)
	mux.HandleFunc("/api/v1/path/update", h.pathUpdate)
	mux.HandleFunc("/api/v1/path/apply", h.pathApply)
	mux.HandleFunc("/api/v1/path/remove", h.pathRemove)
	mux.HandleFunc("/api/v1/path/delete", h.pathDelete)
	mux.HandleFunc("/api/v1/path/status", h.pathStatus)
	mux.HandleFunc("/api/v1/path/probe", h.pathProbe)
	mux.HandleFunc("/api/v1/tunnel/list", h.tunnelList)
	mux.HandleFunc("/api/v1/tunnel/create", h.tunnelCreate)
	mux.HandleFunc("/api/v1/tunnel/get", h.tunnelGet)
	mux.HandleFunc("/api/v1/tunnel/update", h.tunnelUpdate)
	// Plan 184: 「显示地区」 only (DB write, no node push).
	mux.HandleFunc("/api/v1/tunnel/region", h.tunnelRegionUpdate)
	// Plan 244: 「预热池」 switch only (DB write + SetWarmPools, no redeploy).
	mux.HandleFunc("/api/v1/tunnel/warm-pool", h.tunnelWarmPoolUpdate)
	mux.HandleFunc("/api/v1/tunnel/delete", h.tunnelDelete)
	mux.HandleFunc("/api/v1/tunnel/delete-preview", h.tunnelDeletePreview)
	// Plan 224: tunnel edit warning before 屏蔽 TLS / HTTP is turned on.
	mux.HandleFunc("/api/v1/tunnel/filter-affected", h.tunnelFilterAffected)
	// Plan 225: ordered tunnel relay auth rollout / status (admin).
	mux.HandleFunc("/api/v1/tunnel/relay-auth", h.tunnelRelayAuth)
	mux.HandleFunc("/api/v1/tunnel/delete-with-forwards", h.tunnelDeleteWithForwards)
	mux.HandleFunc("/api/v1/tunnel/batch-delete-preview", h.tunnelBatchDeletePreview)
	mux.HandleFunc("/api/v1/tunnel/batch-delete-with-forwards", h.tunnelBatchDeleteWithForwards)
	mux.HandleFunc("/api/v1/tunnel/diagnose", h.tunnelDiagnose)
	mux.HandleFunc("/api/v1/tunnel/diagnose/stream", h.tunnelDiagnoseStream)
	mux.HandleFunc("/api/v1/tunnel/update-order", h.tunnelUpdateOrder)
	mux.HandleFunc("/api/v1/tunnel/batch-delete", h.tunnelBatchDelete)
	mux.HandleFunc("/api/v1/tunnel/batch-redeploy", h.tunnelBatchRedeploy)
	// Plan 155: admin maintenance — move one entry into its own tunnel and back.
	mux.HandleFunc("/api/v1/tunnel/split-entry", h.tunnelSplitEntry)
	mux.HandleFunc("/api/v1/tunnel/merge-entry", h.tunnelMergeEntry)
	mux.HandleFunc("/api/v1/tunnel/user/assign", h.userTunnelAssign)
	mux.HandleFunc("/api/v1/tunnel/user/batch-assign", h.userTunnelBatchAssign)
	mux.HandleFunc("/api/v1/tunnel/user/remove", h.userTunnelRemove)
	mux.HandleFunc("/api/v1/tunnel/user/update", h.userTunnelUpdate)
	mux.HandleFunc("/api/v1/tunnel/user/batch-update-status", h.userTunnelBatchUpdateStatus)
	h.registerLineChain(mux)
	h.registerForwardExternal(mux) // plan 284
	mux.HandleFunc("/api/v1/forward/list", h.forwardList)
	mux.HandleFunc("/api/v1/forward/client-ips", h.forwardClientIPs)
	mux.HandleFunc("/api/v1/forward/create", h.limitMutation(mutationForward, h.forwardCreate))
	mux.HandleFunc("/api/v1/forward/update", h.limitMutation(mutationForward, h.forwardUpdate))
	mux.HandleFunc("/api/v1/forward/delete", h.limitMutation(mutationForward, h.forwardDelete))
	mux.HandleFunc("/api/v1/forward/force-delete", h.limitMutation(mutationForward, h.forwardForceDelete))
	mux.HandleFunc("/api/v1/forward/pause", h.limitMutation(mutationForward, h.forwardPause))
	mux.HandleFunc("/api/v1/forward/resume", h.limitMutation(mutationForward, h.forwardResume))
	mux.HandleFunc("/api/v1/forward/diagnose", h.forwardDiagnose)
	mux.HandleFunc("/api/v1/forward/diagnose/stream", h.forwardDiagnoseStream)
	mux.HandleFunc("/api/v1/forward/update-order", h.forwardUpdateOrder)
	// Plan 164: admin 「已确认合规」 on a hand-typed 线路机 rule target.
	mux.HandleFunc("/api/v1/forward/line-compliance-ack", h.forwardLineComplianceAck)
	mux.HandleFunc("/api/v1/forward/rule-best-reenable", h.forwardRuleBestReenable)
	mux.HandleFunc("/api/v1/forward/rule-best/reenable-all", h.forwardRuleBestReenableAll)
	mux.HandleFunc("/api/v1/forward/batch-delete", h.limitMutation(mutationForward, h.forwardBatchDelete))
	mux.HandleFunc("/api/v1/forward/batch-pause", h.limitMutation(mutationForward, h.forwardBatchPause))
	mux.HandleFunc("/api/v1/forward/batch-resume", h.limitMutation(mutationForward, h.forwardBatchResume))
	mux.HandleFunc("/api/v1/forward/batch-redeploy", h.limitMutation(mutationForward, h.forwardBatchRedeploy))
	mux.HandleFunc("/api/v1/forward/batch-change-tunnel", h.limitMutation(mutationForward, h.forwardBatchChangeTunnel))
	mux.HandleFunc("/api/v1/forward/batch-reset-traffic", h.limitMutation(mutationForward, h.forwardBatchResetTraffic))
	mux.HandleFunc("/api/v1/forward/traffic-reset-logs", h.forwardTrafficResetLogs)
	mux.HandleFunc("/api/v1/forward/traffic-reset-log/delete", h.deleteForwardTrafficResetLog)
	mux.HandleFunc("/api/v1/node/record-offline-log", h.nodeRecordOfflineLog)
	mux.HandleFunc("/api/v1/node/traffic-reset-logs", h.nodeTrafficResetLogs)
	mux.HandleFunc("/api/v1/node/traffic-reset-log/delete", h.deleteNodeTrafficResetLog)
	mux.HandleFunc("/api/v1/traffic-history/list", h.trafficHistoryList)
	mux.HandleFunc("/api/v1/traffic-history/delete", h.trafficHistoryDelete)
	mux.HandleFunc("/api/v1/panel/upgrade/check", h.panelUpgradeCheck)
	mux.HandleFunc("/api/v1/panel/upgrade/releases", h.panelReleases)
	mux.HandleFunc("/api/v1/panel/upgrade", h.panelUpgrade)
	mux.HandleFunc("/api/v1/speed-limit/list", h.speedLimitList)
	mux.HandleFunc("/api/v1/speed-limit/detail", h.speedLimitDetail)
	mux.HandleFunc("/api/v1/speed-limit/options", h.speedLimitOptions)
	mux.HandleFunc("/api/v1/speed-limit/create", h.speedLimitCreate)
	mux.HandleFunc("/api/v1/speed-limit/update", h.speedLimitUpdate)
	mux.HandleFunc("/api/v1/speed-limit/delete", h.speedLimitDelete)
	mux.HandleFunc("/api/v1/tunnel/user/tunnel", h.userTunnelVisibleList)
	mux.HandleFunc("/api/v1/tunnel/user/latency", h.userTunnelLatency)
	mux.HandleFunc("/api/v1/tunnel/user/list", h.userTunnelList)
	mux.HandleFunc("/api/v1/group/tunnel/list", h.tunnelGroupList)
	mux.HandleFunc("/api/v1/group/tunnel/create", h.groupTunnelCreate)
	mux.HandleFunc("/api/v1/group/tunnel/update", h.groupTunnelUpdate)
	mux.HandleFunc("/api/v1/group/tunnel/delete", h.groupTunnelDelete)
	mux.HandleFunc("/api/v1/group/tunnel/assign", h.groupTunnelAssign)
	// Tunnel Group Management for Tunnel Page (New)
	mux.HandleFunc("/api/v1/tunnel-group-new/list", h.tunnelGroupNewList)
	mux.HandleFunc("/api/v1/tunnel-group-new/create", h.tunnelGroupNewCreate)
	mux.HandleFunc("/api/v1/tunnel-group-new/update", h.tunnelGroupNewUpdate)
	mux.HandleFunc("/api/v1/tunnel-group-new/delete", h.tunnelGroupNewDelete)
	mux.HandleFunc("/api/v1/tunnel-group-new/assign", h.tunnelGroupNewAssign)
	// Tunnel Group Management for Tunnel Page
	mux.HandleFunc("/api/v1/tunnel-group/list", h.tunnelGroupListNew)
	mux.HandleFunc("/api/v1/tunnel-group/create", h.createTunnelGroupNew)
	mux.HandleFunc("/api/v1/tunnel-group/update", h.updateTunnelGroupNew)
	mux.HandleFunc("/api/v1/tunnel-group/delete", h.deleteTunnelGroupNew)
	mux.HandleFunc("/api/v1/tunnel-group/assign", h.assignTunnelToGroupNew)
	// Tunnel List Grouping (display only, independent from tunnel_group)
	mux.HandleFunc("/api/v1/tunnel-list/list", h.tunnelListHandler)
	mux.HandleFunc("/api/v1/tunnel-list/create", h.tunnelListCreate)
	mux.HandleFunc("/api/v1/tunnel-list/update", h.tunnelListUpdate)
	mux.HandleFunc("/api/v1/tunnel-list/delete", h.tunnelListDelete)
	mux.HandleFunc("/api/v1/tunnel-list/assign", h.tunnelListAssign)
	mux.HandleFunc("/api/v1/tunnel-list/order", h.tunnelListOrder)
	mux.HandleFunc("/api/v1/tunnel-list/tunnel-order", h.tunnelListTunnelOrder)
	mux.HandleFunc("/api/v1/group/user/list", h.userGroupList)
	mux.HandleFunc("/api/v1/group/user/create", h.groupUserCreate)
	mux.HandleFunc("/api/v1/group/user/update", h.groupUserUpdate)
	mux.HandleFunc("/api/v1/group/user/delete", h.groupUserDelete)
	mux.HandleFunc("/api/v1/group/user/assign", h.groupUserAssign)
	mux.HandleFunc("/api/v1/group/permission/list", h.groupPermissionList)
	mux.HandleFunc("/api/v1/group/permission/assign", h.groupPermissionAssign)
	mux.HandleFunc("/api/v1/group/permission/remove", h.groupPermissionRemove)
	mux.HandleFunc("/api/v1/open_api/sub_store", h.openAPISubStore)
	mux.HandleFunc("/api/v1/federation/share/list", h.federationShareList)
	mux.HandleFunc("/api/v1/federation/share/create", h.federationShareCreate)
	mux.HandleFunc("/api/v1/federation/share/update", h.federationShareUpdate)
	mux.HandleFunc("/api/v1/federation/share/delete", h.federationShareDelete)
	mux.HandleFunc("/api/v1/federation/share/reset-flow", h.federationShareResetFlow)
	mux.HandleFunc("/api/v1/federation/share/remote-usage/list", h.federationRemoteUsageList)
	mux.HandleFunc("/api/v1/federation/connect", h.authPeer(h.federationConnect))
	mux.HandleFunc("/api/v1/federation/tunnel/create", h.authPeer(h.federationTunnelCreate))
	mux.HandleFunc("/api/v1/federation/runtime/reserve-port", h.authPeer(h.federationRuntimeReservePort))
	mux.HandleFunc("/api/v1/federation/runtime/apply-role", h.authPeer(h.federationRuntimeApplyRole))
	mux.HandleFunc("/api/v1/federation/runtime/release-role", h.authPeer(h.federationRuntimeReleaseRole))
	mux.HandleFunc("/api/v1/federation/runtime/diagnose", h.authPeer(h.federationRuntimeDiagnose))
	mux.HandleFunc("/api/v1/federation/runtime/command", h.authPeer(h.federationRuntimeCommand))
	mux.HandleFunc("/api/v1/federation/node/import", h.nodeImport)
	mux.HandleFunc("/api/v1/federation/node/delete-preview", h.federationRemoteNodeDeletePreview)
	mux.HandleFunc("/api/v1/federation/node/delete", h.federationRemoteNodeDelete)
	mux.HandleFunc("/api/v1/announcement/get", h.getAnnouncement)
	mux.HandleFunc("/api/v1/announcement/update", h.updateAnnouncement)

	mux.HandleFunc("/api/v1/monitor/access", h.monitorAccessHandler)
	mux.HandleFunc("/api/v1/monitor/public/nodes", h.monitorPublicNodeListHandler)
	mux.HandleFunc("/api/v1/monitor/public/nodes/metrics", h.monitorPublicNodeMetricsHandler)
	mux.HandleFunc("/api/v1/monitor/nodes/", h.monitorNodeMetricsHandler)
	mux.HandleFunc("/api/v1/monitor/nodes", h.monitorNodeListHandler)
	mux.HandleFunc("/api/v1/monitor/tunnels", h.monitorTunnelListHandler)
	mux.HandleFunc("/api/v1/monitor/tunnels/", h.monitorTunnelMetrics)
	mux.HandleFunc("/api/v1/monitor/services", h.monitorServiceListHandler)
	mux.HandleFunc("/api/v1/monitor/services/create", h.monitorServiceCreate)
	mux.HandleFunc("/api/v1/monitor/services/update", h.monitorServiceUpdate)
	mux.HandleFunc("/api/v1/monitor/services/delete", h.monitorServiceDelete)
	mux.HandleFunc("/api/v1/monitor/services/run", h.monitorServiceRun)
	mux.HandleFunc("/api/v1/monitor/services/latest-results", h.monitorServiceLatestResultsHandler)
	mux.HandleFunc("/api/v1/monitor/services/limits", h.monitorServiceLimitsHandler)
	mux.HandleFunc("/api/v1/monitor/services/", h.monitorServiceResultsHandler)
	mux.HandleFunc("/api/v1/monitor/permission/list", h.monitorPermissionList)
	mux.HandleFunc("/api/v1/monitor/permission/assign", h.monitorPermissionAssign)
	mux.HandleFunc("/api/v1/monitor/permission/remove", h.monitorPermissionRemove)
	mux.HandleFunc("/api/v1/monitor/permission/batch-assign", h.monitorPermissionBatchAssign)
	mux.HandleFunc("/api/v1/monitor/permission/batch-remove", h.monitorPermissionBatchRemove)

	// Node group and tag management
	mux.HandleFunc("/api/v1/node-group/list", h.nodeGroupHandler.list)
	mux.HandleFunc("/api/v1/node-group/create", h.nodeGroupHandler.create)
	mux.HandleFunc("/api/v1/node-group/update", h.nodeGroupHandler.update)
	mux.HandleFunc("/api/v1/node-group/delete", h.nodeGroupHandler.delete)
	mux.HandleFunc("/api/v1/node-group/assign", h.nodeGroupHandler.assign)
	mux.HandleFunc("/api/v1/node-tag/list", h.nodeTagHandler.list)
	mux.HandleFunc("/api/v1/node-tag/create", h.nodeTagHandler.create)
	mux.HandleFunc("/api/v1/node-tag/update", h.nodeTagHandler.update)
	mux.HandleFunc("/api/v1/node-tag/delete", h.nodeTagHandler.delete)
	mux.HandleFunc("/api/v1/node-tag/assign", h.nodeTagHandler.assign)

	// Package (套餐)
	mux.HandleFunc("/api/v1/package/list", h.listPackages)
	mux.HandleFunc("/api/v1/package/create", h.createPackage)
	mux.HandleFunc("/api/v1/package/update", h.updatePackage)
	mux.HandleFunc("/api/v1/package/delete", h.deletePackage)
	mux.HandleFunc("/api/v1/package/detail", h.getPackageDetail)
	mux.HandleFunc("/api/v1/package/order/create", h.createPackageOrder)
	mux.HandleFunc("/api/v1/package/assign", h.assignPackageToUser)
	mux.HandleFunc("/api/v1/package/store-status", h.getStoreStatus)
	mux.HandleFunc("/api/v1/package/store-status/save", h.setStoreStatus)
	mux.HandleFunc("/api/v1/package/toggle-auto-buy-traffic", h.togglePackageAutoBuyTraffic)
	mux.HandleFunc("/api/v1/package/auto-buy-traffic/list", h.listAutoBuyTrafficPackages)

	mux.HandleFunc("/api/v1/order/create", h.createOrder)
	mux.HandleFunc("/api/v1/order/list", h.listOrders)
	mux.HandleFunc("/api/v1/order/admin/list", h.listAllOrders)
	mux.HandleFunc("/api/v1/order/cancel", h.cancelOrder)
	mux.HandleFunc("/api/v1/order/status", h.getOrderStatus)
	mux.HandleFunc("/api/v1/order/admin/delete", h.adminDeleteOrder)
	mux.HandleFunc("/api/v1/order/admin/update", h.adminUpdateOrder)
	mux.HandleFunc("/api/v1/order/admin/refund", h.adminRefundOrder)

	mux.HandleFunc("/api/v1/payment/pay", h.payOrder)
	mux.HandleFunc("/api/v1/payment/callback/yipay", h.yipayCallback)
	mux.HandleFunc("/api/v1/payment/callback/usdt", h.usdtCallback)
	mux.HandleFunc("/api/v1/payment/stats", h.paymentStats)
	mux.HandleFunc("/api/v1/payment/config", h.getPaymentConfigs)
	mux.HandleFunc("/api/v1/payment/config/save", h.savePaymentConfig)
	mux.HandleFunc("/api/v1/payment/config/admin/list", h.listAllPaymentConfigs)
	mux.HandleFunc("/api/v1/payment/config/delete", h.deletePaymentConfig)

	// Billing
	mux.HandleFunc("/api/v1/billing/redeem/create", h.createRedeemCodes)
	mux.HandleFunc("/api/v1/billing/redeem/list", h.listRedeemCodes)
	mux.HandleFunc("/api/v1/billing/redeem/delete", h.deleteRedeemCode)
	mux.HandleFunc("/api/v1/billing/discount/create", h.createDiscountCode)
	mux.HandleFunc("/api/v1/billing/discount/list", h.listDiscountCodes)
	mux.HandleFunc("/api/v1/billing/discount/delete", h.deleteDiscountCode)
	mux.HandleFunc("/api/v1/billing/balance-log/list", h.listBalanceLogs)
	mux.HandleFunc("/api/v1/billing/balance-log/delete", h.adminDeleteBalanceLog)
	mux.HandleFunc("/api/v1/billing/balance-log/cleanup", h.adminCleanupBalanceLogs)
	mux.HandleFunc("/api/v1/billing/feature-status", h.getBillingFeatureStatus)
	mux.HandleFunc("/api/v1/billing/feature-status/save", h.setBillingFeatureStatus)

	mux.HandleFunc("/flow/test", h.flowTest)
	mux.HandleFunc("/flow/config", h.flowConfig)
	mux.HandleFunc("/flow/upload", h.flowUpload)
	mux.HandleFunc("/error", h.errorPage)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req loginRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.Err(500, "请求参数错误"))
		return
	}

	if strings.TrimSpace(req.Username) == "" {
		response.WriteJSON(w, response.Err(500, "用户名不能为空"))
		return
	}
	if strings.TrimSpace(req.Password) == "" {
		response.WriteJSON(w, response.Err(500, "密码不能为空"))
		return
	}

	captchaEnabled, err := h.captchaEnabled()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if captchaEnabled && !h.apiClientCaptchaBypassEnabled(r) {
		captchaID := strings.TrimSpace(req.CaptchaID)
		if captchaID == "" {
			response.WriteJSON(w, response.ErrDefault("验证码校验失败"))
			return
		}

		if !h.consumeCaptchaToken(captchaID) {
			secretCfg, err := h.repo.GetConfigByName("cloudflare_secret_key")
			if err != nil || secretCfg == nil || strings.TrimSpace(secretCfg.Value) == "" {
				response.WriteJSON(w, response.ErrDefault("验证码校验失败"))
				return
			}

			if !h.verifyCloudflareTurnstile(captchaID, strings.TrimSpace(secretCfg.Value)) {
				response.WriteJSON(w, response.ErrDefault("验证码校验失败"))
				return
			}
		}
	}

	ipKey, userKey, allowed := h.passwordAttempt(w, r, req.Username)
	if !allowed {
		writeLoginRefused(w)
		return
	}
	user, err := h.repo.GetUserByUsername(req.Username)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if user == nil {
		security.EqualizePasswordCheck(req.Password)
		response.WriteJSON(w, response.ErrDefault("账号或密码错误"))
		return
	}
	if !h.verifyUserPassword(user, req.Password) {
		response.WriteJSON(w, response.ErrDefault("账号或密码错误"))
		return
	}
	h.passwordAttemptSucceeded(ipKey, userKey, req.Username)
	if user.Status == 0 {
		response.WriteJSON(w, response.ErrDefault("账号被停用"))
		return
	}

	nowMillis := time.Now().UnixMilli()
	restricted := false
	if user.ExpTime > 0 && user.ExpTime < nowMillis {
		restricted = true
	}

	token, err := auth.GenerateToken(user.ID, user.User, user.RoleID, h.jwtSecret)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	setSessionCookie(w, r, token)

	requirePasswordChange := req.Username == "admin_user" || req.Password == "admin_user"
	response.WriteJSON(w, response.OK(map[string]interface{}{
		"user_id":               user.ID,
		"name":                  user.User,
		"role_id":               user.RoleID,
		"restricted":            restricted,
		"requirePasswordChange": requirePasswordChange,
	}))
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	clearSessionCookie(w, r)
	response.WriteJSON(w, response.OKEmpty())
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int((90 * 24 * time.Hour).Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(r),
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(r),
	})
}

func isHTTPSRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (h *Handler) getConfigByName(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req nameRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("配置名称不能为空"))
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		response.WriteJSON(w, response.ErrDefault("配置名称不能为空"))
		return
	}

	name := strings.TrimSpace(req.Name)
	if repo.IsHiddenConfigKey(name) || !configKeyVisible(name, h.configVisibility(r)) {
		// Same answer as a missing key: anonymous callers learn nothing.
		response.WriteJSON(w, response.ErrDefault("配置不存在"))
		return
	}
	if name == configKeyAppBackground {
		value := ""
		if cfg, err := h.repo.GetConfigByName(configKeyGlobalAppBackground); err == nil && cfg != nil {
			value = cfg.Value
		}
		if userID, ok := h.optionalUserIDFromRequest(r); ok && userID > 0 {
			setting, settingErr := h.repo.GetUserSetting(userID, configKeyAppBackground)
			if settingErr != nil {
				response.WriteJSON(w, response.Err(-2, settingErr.Error()))
				return
			}
			if setting != nil {
				value = setting.Value
			}
		}
		response.WriteJSON(w, response.OK(map[string]interface{}{
			"id":    0,
			"name":  configKeyAppBackground,
			"value": value,
			"time":  0,
		}))
		return
	}

	cfg, err := h.repo.GetConfigByName(name)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if cfg == nil {
		response.WriteJSON(w, response.ErrDefault("配置不存在"))
		return
	}

	response.WriteJSON(w, response.OK(cfg))
}

func (h *Handler) getConfigs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	cfgMap, err := h.repo.ListConfigs()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	level := h.configVisibility(r)
	for name := range cfgMap {
		// Plan 196: tg_bot_* (token, HMAC key) never leave the panel.
		// Plan 234: the switch counts are shown by their own card only.
		if repo.IsHiddenConfigKey(name) || name == repo.AutoSwitchCountsKey || (level < 2 && !configKeyVisible(name, level)) {
			delete(cfgMap, name)
		}
	}
	if globalValue, ok := cfgMap[configKeyGlobalAppBackground]; ok {
		if _, hasLegacy := cfgMap[configKeyAppBackground]; !hasLegacy {
			cfgMap[configKeyAppBackground] = globalValue
		}
	}
	if userID, ok := h.optionalUserIDFromRequest(r); ok && userID > 0 {
		setting, settingErr := h.repo.GetUserSetting(userID, configKeyAppBackground)
		if settingErr != nil {
			response.WriteJSON(w, response.Err(-2, settingErr.Error()))
			return
		}
		if setting != nil {
			cfgMap[configKeyAppBackground] = setting.Value
		}
	}
	response.WriteJSON(w, response.OK(cfgMap))
}

func (h *Handler) userList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		Current int    `json:"current"`
		Size    int    `json:"size"`
		Keyword string `json:"keyword"`
	}
	if err := decodeJSON(r.Body, &req); err != nil && err != io.EOF {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}

	users, err := h.repo.ListUsers()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if h.quotaGroups != nil {
		usageByUser := h.quotaGroups.LiveUsage()
		for _, item := range users {
			userID := asInt64(item["id"], 0)
			usage := usageByUser[userID]
			item["activeConnections"] = usage.Connections
			item["activeClientIps"] = usage.ClientIps
		}
	}

	// Plan 276: the delete dialog says how many 利群 rules go with the user.
	if counts, err := h.repo.CountLeiKwanRulesByUser(); err == nil {
		for _, item := range users {
			item["leikwanRuleCount"] = counts[asInt64(item["id"], 0)]
		}
	}

	keyword := strings.ToLower(strings.TrimSpace(req.Keyword))
	if keyword != "" {
		filtered := make([]map[string]interface{}, 0, len(users))
		for _, item := range users {
			username := strings.ToLower(strings.TrimSpace(fmt.Sprint(item["user"])))
			displayName := strings.ToLower(strings.TrimSpace(fmt.Sprint(item["name"])))
			if strings.Contains(username, keyword) || strings.Contains(displayName, keyword) {
				filtered = append(filtered, item)
			}
		}
		users = filtered
	}

	response.WriteJSON(w, response.OK(users))
}

func (h *Handler) nodeList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		GroupID *int64 `json:"groupId"`
		TagID   *int64 `json:"tagId"`
	}

	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}

	actorUserID, role, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	opts := &repo.ListNodesOptions{
		GroupID:     req.GroupID,
		TagID:       req.TagID,
		ActorUserID: actorUserID,
	}

	items, err := h.repo.ListNodes(opts)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	h.syncRemoteNodeStatuses(items)
	var ddnsViews map[int64]*ddnsNodeView
	var gatewayIssues map[int64][]repo.EntryGatewayIssue
	if role == 0 {
		ddnsViews, _ = h.ddnsNodeViews()
		// Plan 434: existing objects the node's 「入口协议限制」 would swallow (⚠).
		gatewayIssues, _ = h.repo.EntryGatewayIssues()
	}
	for _, item := range items {
		id := asInt64(item["id"], 0)
		if issues := gatewayIssues[id]; len(issues) > 0 {
			item["entryGatewayIssues"] = issues
		}
		item["machine"] = h.machineView(id, role == 0)
		item["machineProtectCapable"] = h.wsServer != nil && h.wsServer.MachineProtectCapable(id)
		if view := ddnsViews[id]; view != nil {
			item["ddns"] = view
		}
		// Plan 182: protocol-filter counters since agent start, admin only.
		if role == 0 && h.wsServer != nil {
			if p := h.wsServer.ProtocolBlocks(id); p != nil {
				item["protocolBlocks"] = p
			}
			// Plan 240: local DNS cache state (live session only; absent = offline / remote → 未知).
			if v := h.wsServer.DNSCache(id); v != nil {
				item["dnsCache"] = v
			}
			// Plan 399: agent process health of the live session (fork.207+ agents).
			if v, state := h.wsServer.ProcHealth(id); v != nil && state == ws.ProcHealthFresh {
				item["procHealth"] = v
			}
		}
	}
	if role != 0 {
		for _, item := range items {
			delete(item, "ipv6RaStatus")
			delete(item, "ipv6RaDetail")
			delete(item, "ipv6RaCheckedAt")
			delete(item, "leikwanStatus")
			delete(item, "leikwanForwards")
			delete(item, "leikwanCheckedAt")
			delete(item, "adminNotice")
			delete(item, "vendors")     // plan 318
			delete(item, "vendorOther") // plan 318
			delete(item, "priceCents")    // plan 378
			delete(item, "priceCurrency") // plan 378
			delete(item, "crown")         // plan 378
			delete(item, "noDomain")      // plan 381
			delete(item, "cloudSourceOnly") // plan 431
			delete(item, "entryProtocolAllow") // plan 434
			delete(item, "entryCarriers")      // plan 434
		}
	}

	response.WriteJSON(w, response.OK(items))
}

func (h *Handler) tunnelList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	items, err := h.repo.ListTunnels()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	// Plan 434: hops a node's entry gateway would swallow (admin ⚠) and the
	// 电信 / 联通 / 移动 tags of the entry addresses (in_ip).
	if issues, err := h.repo.TunnelHopGatewayIssues(); err == nil {
		for _, item := range items {
			if v := issues[asInt64(item["id"], 0)]; len(v) > 0 {
				item["gatewayHopIssues"] = v
			}
		}
	}
	h.attachEntryLabels(items, "inIp", "inIpLabels")
	h.attachBestPathStatesOrLog(items)
	h.attachWarmPoolStates(items)
	response.WriteJSON(w, response.OK(items))
}

func (h *Handler) forwardList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		Current int `json:"current"`
		Size    int `json:"size"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		req.Current = 1
		req.Size = 0
	}
	if req.Current < 1 {
		req.Current = 1
	}
	if req.Size < 1 {
		req.Size = 0
	}

	userID, roleID, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	var items []map[string]interface{}
	var total int64
	if req.Size > 0 {
		items, err = h.repo.ListForwardsPage(req.Current, req.Size)
		if err != nil {
			response.WriteJSON(w, response.Err(-2, err.Error()))
			return
		}
		total, err = h.repo.CountForwards()
		if err != nil {
			response.WriteJSON(w, response.Err(-2, err.Error()))
			return
		}
		if roleID != 0 {
			filtered := make([]map[string]interface{}, 0, len(items))
			for _, item := range items {
				if asInt64(item["userId"], 0) == userID && !strings.EqualFold(asString(item["mode"]), "wg_path") {
					filtered = append(filtered, item)
				}
			}
			items = filtered
		}
	} else {
		items, err = h.repo.ListForwards()
		if err != nil {
			response.WriteJSON(w, response.Err(-2, err.Error()))
			return
		}
		if roleID != 0 {
			filtered := make([]map[string]interface{}, 0, len(items))
			for _, item := range items {
				if asInt64(item["userId"], 0) == userID && !strings.EqualFold(asString(item["mode"]), "wg_path") {
					filtered = append(filtered, item)
				}
			}
			items = filtered
		}
		total = int64(len(items))
	}
	// Plan 152: {入口} tunnel names for this viewer + bound rules' entryKey.
	if err := h.repo.DecorateForwardItems(items, repo.TunnelNameViewer{Admin: roleID == 0, UserID: userID}); err != nil {
		log.Printf("[entry-bind] forward list decorate: %v", err)
	}

	// 补充当前连接数和实时带宽
	entryNodes := map[int64][]int64{} // plan 168: forward → entry nodes (rate fallback hint)
	for i := range items {
		forwardID := asInt64(items[i]["id"], 0)
		if forwardID > 0 {
			// 获取转发的入口节点
			ports, err := h.repo.ListForwardPorts(forwardID)
			if err == nil && len(ports) > 0 {
				nodeIDs := make([]int64, 0, len(ports))
				for _, port := range ports {
					nodeIDs = append(nodeIDs, port.NodeID)
				}
				entryNodes[forwardID] = nodeIDs
				items[i]["currentConnections"] = sumForwardConnections(nodeIDs, func(nodeID int64) int {
					return h.GetForwardConnections(nodeID, forwardID)
				})

				// 获取实时带宽数据
				if metric := h.wsServer.GetForwardMetric(forwardID); metric != nil {
					items[i]["inSpeed"] = metric.InSpeed
					items[i]["outSpeed"] = metric.OutSpeed
				} else {
					items[i]["inSpeed"] = 0
					items[i]["outSpeed"] = 0
				}
			} else {
				items[i]["currentConnections"] = 0
				items[i]["inSpeed"] = 0
				items[i]["outSpeed"] = 0
			}
		}
	}

	// Plan 180: the 最优 pick line of every rule (memory only).
	h.attachRuleBestPicksOrLog(items, entryNodes)
	// Plan 303: each rule's entry address uses its owner's 专属域名.
	h.userSubRewriteForwardItems(items, entryNodes, roleID == 0)
	// Plan 321: 电信 / 联通 / IPv6 tags of the entry addresses (after the
	// rewrite: a user's own names carry their record's tag).
	h.attachEntryLabels(items, "inIp", "entryLabels")
	// Plan 249: the 预热 tag of every rule (memory only; users: green only).
	h.attachForwardWarmPoolStatesOrLog(items, entryNodes, roleID == 0)

	payload := map[string]interface{}{
		"items": items,
		"total": total,
	}
	if nonCompliant := h.decorateForwardChains(items, roleID == 0); roleID == 0 {
		payload["lineNonCompliantCount"] = nonCompliant
		// Plan 180 r2: rules whose 「规则最优」 was turned off automatically.
		payload["ruleBestOffCount"] = h.decorateRuleBestOff(items)
	}
	// Plan 284: 「我的外部节点」 targets (after the chain info: chains skip it).
	h.decorateForwardExternals(items)
	response.WriteJSON(w, response.OK(payload))
}

func sumForwardConnections(nodeIDs []int64, getConnections func(int64) int) int {
	seen := make(map[int64]struct{}, len(nodeIDs))
	total := 0
	for _, nodeID := range nodeIDs {
		if _, ok := seen[nodeID]; ok {
			continue
		}
		seen[nodeID] = struct{}{}
		total += getConnections(nodeID)
	}
	return total
}

func (h *Handler) speedLimitList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	items, err := h.repo.ListSpeedLimits()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(items))
}

func (h *Handler) speedLimitDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	id := idFromBody(r, w)
	if id <= 0 {
		return
	}
	limit, err := h.repo.GetSpeedLimit(id)
	if err != nil {
		response.WriteJSON(w, response.ErrDefault("限速规则不存在"))
		return
	}
	bindings, err := h.repo.SpeedLimitBindingSnapshot(id)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	options, err := h.repo.SpeedLimitBindingOptions()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	var updatedTime interface{}
	if limit.UpdatedTime.Valid {
		updatedTime = limit.UpdatedTime.Int64
	}
	response.WriteJSON(w, response.OK(map[string]interface{}{
		"id": limit.ID, "name": limit.Name, "speed": limit.Speed,
		"status": limit.Status, "arenaMode": limit.ArenaMode,
		"createdTime": limit.CreatedTime,
		"updatedTime": updatedTime,
		"bindings":    bindings,
		"options":     options,
	}))
}

func (h *Handler) speedLimitOptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	options, err := h.repo.SpeedLimitBindingOptions()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(options))
}

func (h *Handler) openAPISubStore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	if h == nil || h.repo == nil {
		response.WriteJSON(w, response.Err(-2, "database unavailable"))
		return
	}

	username := strings.TrimSpace(r.URL.Query().Get("user"))
	password := strings.TrimSpace(r.URL.Query().Get("pwd"))
	tunnel := strings.TrimSpace(r.URL.Query().Get("tunnel"))
	if tunnel == "" {
		tunnel = "-1"
	}

	if username == "" {
		response.WriteJSON(w, response.ErrDefault("用户不能为空"))
		return
	}
	if password == "" {
		response.WriteJSON(w, response.ErrDefault("密码不能为空"))
		return
	}

	ipKey, userKey, allowed := h.passwordAttempt(w, r, username)
	if !allowed {
		writeLoginRefused(w)
		return
	}
	user, err := h.repo.GetUserByUsername(username)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if user == nil || !h.verifyUserPassword(user, password) {
		response.WriteJSON(w, response.ErrDefault("鉴权失败"))
		return
	}
	h.passwordAttemptSucceeded(ipKey, userKey, user.User)

	const giga = int64(1024 * 1024 * 1024)
	headerValue := ""

	if tunnel == "-1" {
		headerValue = buildSubscriptionHeader(user.OutFlow, user.InFlow, user.Flow*giga, user.ExpTime/1000)
	} else {
		tunnelID, parseErr := strconv.ParseInt(tunnel, 10, 64)
		if parseErr != nil || tunnelID <= 0 {
			response.WriteJSON(w, response.ErrDefault("隧道不存在"))
			return
		}

		ut, err := h.repo.GetUserTunnelByID(tunnelID)
		if err != nil {
			response.WriteJSON(w, response.Err(-2, err.Error()))
			return
		}
		if ut == nil {
			response.WriteJSON(w, response.ErrDefault("隧道不存在"))
			return
		}
		if ut.UserID != user.ID {
			response.WriteJSON(w, response.ErrDefault("隧道不存在"))
			return
		}

		headerValue = buildSubscriptionHeader(ut.OutFlow, ut.InFlow, ut.Flow*giga, ut.ExpTime/1000)
	}

	w.Header().Set("subscription-userinfo", headerValue)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(headerValue))
}

func (h *Handler) errorPage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=UTF-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte("<!DOCTYPE html><html lang='zh-CN'><head><meta charset='UTF-8'><meta name='viewport' content='width=device-width, initial-scale=1.0'><title>错误 404</title></head><body><div style='min-height:100vh;display:flex;align-items:center;justify-content:center;flex-direction:column;font-family:-apple-system,BlinkMacSystemFont,Segoe UI,Arial,sans-serif;'><div style='font-size:6rem;color:#333;font-weight:300;'>404</div><div style='font-size:1.2rem;color:#666;'>你推开了后端的大门，却发现里面只有寂寞。</div></div></body></html>"))
}

func buildSubscriptionHeader(upload, download, total, expire int64) string {
	return fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d", download, upload, total, expire)
}

func (h *Handler) userTunnelVisibleList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	userID, roleID, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	items := make([]map[string]interface{}, 0)
	if roleID == 0 {
		items, err = h.repo.ListEnabledTunnelSummariesWithGroups()
	} else {
		items, err = h.repo.ListUserAccessibleTunnelsWithGroups(userID)
	}
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	h.decorateTunnelLineInfo(items)
	response.WriteJSON(w, response.OK(items))
}

func (h *Handler) userTunnelList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		UserID int64 `json:"userId"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	if req.UserID <= 0 {
		response.WriteJSON(w, response.OK([]interface{}{}))
		return
	}

	tunnels, err := h.repo.GetUserPackageTunnels(req.UserID)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	// Admin-only view of a user's grants: {入口} with every entry (plan 152).
	if err := h.repo.RenderPackageTunnelNames(tunnels, nil, repo.TunnelNameViewer{Admin: true}); err != nil {
		log.Printf("[entry-bind] user tunnel names: %v", err)
	}

	out := make([]map[string]interface{}, 0, len(tunnels))
	for _, t := range tunnels {
		item := map[string]interface{}{
			"id":             t.ID,
			"userId":         t.UserID,
			"tunnelId":       t.TunnelID,
			"tunnelName":     t.TunnelName,
			"status":         t.Status,
			"flow":           t.Flow,
			"num":            t.Num,
			"expTime":        t.ExpTime,
			"flowResetTime":  t.FlowResetTime,
			"inFlow":         t.InFlow,
			"outFlow":        t.OutFlow,
			"tunnelFlow":     t.TunnelFlow,
			"trafficRatio":   t.TunnelTrafficRatio,
			"speedId":        nil,
			"speedLimitName": nil,
		}
		if t.SpeedID.Valid {
			item["speedId"] = t.SpeedID.Int64
		}
		if t.SpeedLimit.Valid {
			item["speedLimitName"] = t.SpeedLimit.String
		}
		out = append(out, item)
	}
	response.WriteJSON(w, response.OK(out))
}

func (h *Handler) tunnelGroupList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	items, err := h.repo.ListTunnelGroups()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(items))
}

func (h *Handler) userGroupList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	items, err := h.repo.ListUserGroups()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(items))
}

func (h *Handler) groupPermissionList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	items, err := h.repo.ListGroupPermissions()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(items))
}

func (h *Handler) checkCaptcha(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	enabled, err := h.captchaEnabled()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if enabled {
		response.WriteJSON(w, response.OK(1))
		return
	}
	response.WriteJSON(w, response.OK(0))
}

func (h *Handler) captchaVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req captchaVerifyRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		h.writeCaptchaVerifyResult(w, false, "")
		return
	}
	id := strings.TrimSpace(req.ID)
	data := strings.TrimSpace(req.Data)
	// Plan 399: the route needs no login — an id is kept 5 min in memory, so
	// its size is bounded (a token id is a short random string).
	if id == "" || data == "" || len(id) > captchaTokenMaxLen {
		h.writeCaptchaVerifyResult(w, false, "")
		return
	}

	verified := false
	secretCfg, err := h.repo.GetConfigByName("cloudflare_secret_key")
	if err == nil && secretCfg != nil && strings.TrimSpace(secretCfg.Value) != "" {
		verified = h.verifyCloudflareTurnstile(data, strings.TrimSpace(secretCfg.Value))
	} else {
		verified = data == "ok"
	}
	if !verified {
		h.writeCaptchaVerifyResult(w, false, "")
		return
	}

	h.markCaptchaToken(id)
	h.writeCaptchaVerifyResult(w, true, id)
}

func (h *Handler) flowTest(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("test"))
}

func (h *Handler) flowConfig(w http.ResponseWriter, r *http.Request) {
	secret := r.URL.Query().Get("secret")
	node, err := h.repo.GetNodeBySecret(secret)
	if err != nil || node == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
		return
	}

	rawData, err := readAndDecryptFlowBody(r.Body, secret)
	if err == nil && strings.TrimSpace(rawData) != "" {
		h.cleanNodeConfigs(node.ID, rawData)
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (h *Handler) updateConfigs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var payload map[string]string
	if err := decodeJSON(r.Body, &payload); err != nil {
		response.WriteJSON(w, response.ErrDefault("配置数据不能为空"))
		return
	}
	if len(payload) == 0 {
		response.WriteJSON(w, response.ErrDefault("配置数据不能为空"))
		return
	}

	now := time.Now().UnixMilli()
	for k, v := range payload {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}

		value, err := normalizeAndValidateConfigValue(key, v)
		if err == nil {
			err = probeDomainLockout(r, key, value)
		}
		if repo.IsHiddenConfigKey(key) {
			err = errTGBotConfigKey
		}
		if err != nil {
			response.WriteJSON(w, response.ErrDefault(err.Error()))
			return
		}

		if key == configKeyAppBackground {
			userID, err := userIDFromRequest(r)
			if err != nil || userID <= 0 {
				response.WriteJSON(w, response.ErrDefault("请先登录后再修改个人背景"))
				return
			}
			if err := h.repo.UpsertUserSetting(userID, key, value, now); err != nil {
				response.WriteJSON(w, response.Err(-2, err.Error()))
				return
			}
			continue
		}

		if err := h.repo.UpsertConfig(key, value, now); err != nil {
			response.WriteJSON(w, response.Err(-2, err.Error()))
			return
		}
		h.noteProbeConfigChange(key)
		if repo.IsSwitchMarginKey(key) {
			h.repo.InvalidateSwitchMargins()
		}
	}

	response.WriteJSON(w, response.OKEmpty())
}

func (h *Handler) updateSingleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req configSingleRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("配置名称不能为空"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		response.WriteJSON(w, response.ErrDefault("配置名称不能为空"))
		return
	}

	value, err := normalizeAndValidateConfigValue(name, req.Value)
	if err == nil {
		err = probeDomainLockout(r, name, value)
	}
	if repo.IsHiddenConfigKey(name) {
		err = errTGBotConfigKey
	}
	if err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}

	if value == "" && name != "app_logo" && name != "app_favicon" && name != "app_bg_image" && name != configKeyGlobalAppBackground && name != probeTitleKey && name != probeDomainKey {
		response.WriteJSON(w, response.ErrDefault("配置值不能为空"))
		return
	}

	if name == configKeyAppBackground {
		userID, err := userIDFromRequest(r)
		if err != nil || userID <= 0 {
			response.WriteJSON(w, response.ErrDefault("请先登录后再修改个人背景"))
			return
		}
		if err := h.repo.UpsertUserSetting(userID, name, value, time.Now().UnixMilli()); err != nil {
			response.WriteJSON(w, response.Err(-2, err.Error()))
			return
		}
		response.WriteJSON(w, response.OKEmpty())
		return
	}

	var prevMargins repo.SwitchMargins
	if repo.IsSwitchMarginKey(name) {
		prevMargins = h.repo.SwitchMargins()
	}
	if err := h.repo.UpsertConfig(name, value, time.Now().UnixMilli()); err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	h.noteProbeConfigChange(name)
	if repo.IsSwitchMarginKey(name) {
		h.repo.InvalidateSwitchMargins()
		h.applySwitchMarginChange(prevMargins, h.repo.SwitchMargins())
	}

	response.WriteJSON(w, response.OKEmpty())
}

func normalizeAndValidateConfigValue(key, value string) (string, error) {
	switch strings.TrimSpace(key) {
	case probeTitleKey, probeDomainKey, probeLatencyKey, probeNodesKey, probeGroupsKey, probeGroupModeKey, probeExpiryKey, probeDefaultGroupKey:
		return normalizeProbeConfigValue(strings.TrimSpace(key), value)
	case repo.SwitchMarginBestKey, repo.SwitchMarginRealityDomainKey, repo.SwitchMarginRealityIPKey:
		n, err := repo.ParseSwitchMargin(value)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(n), nil
	case repo.AutoSwitchCountsKey:
		return "", errAutoSwitchCountsKey
	case repo.LandingDefaultMaxNodesKey:
		n, err := repo.ParseLandingDefaultMaxNodes(value)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(n), nil
	case repo.LandingRuleMaxNodeKey:
		n, err := repo.ParseLandingRuleMaxNode(value)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(n), nil
	case repo.LandingRuleMaxTotalKey:
		n, err := repo.ParseLandingRuleMaxTotal(value)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(n), nil
	case "app_logo", "app_favicon":
		normalized := strings.TrimSpace(value)
		if normalized == "" {
			return "", nil
		}

		if !strings.HasPrefix(normalized, pngDataURLPrefix) {
			return "", fmt.Errorf("品牌图片必须通过上传生成 PNG 数据")
		}

		if len(normalized) > maxBrandAssetDataURLBytes {
			return "", fmt.Errorf("品牌图片过大，请上传更小图片")
		}

		payload := strings.TrimSpace(strings.TrimPrefix(normalized, pngDataURLPrefix))
		if payload == "" {
			return "", fmt.Errorf("品牌图片数据不能为空")
		}

		if _, err := base64.StdEncoding.DecodeString(payload); err != nil {
			return "", fmt.Errorf("品牌图片数据格式无效")
		}

		return pngDataURLPrefix + payload, nil
	case configKeyAppBackground, configKeyGlobalAppBackground:
		normalized := strings.TrimSpace(value)
		if normalized == "" {
			return "", nil
		}

		prefix := ""
		switch {
		case strings.HasPrefix(normalized, pngDataURLPrefix):
			prefix = pngDataURLPrefix
		case strings.HasPrefix(normalized, jpegDataURLPrefix):
			prefix = jpegDataURLPrefix
		default:
			return "", fmt.Errorf("背景图片必须通过上传生成图片数据")
		}

		if len(normalized) > maxBackgroundDataURLBytes {
			return "", fmt.Errorf("背景图片过大，请上传更小图片")
		}

		payload := strings.TrimSpace(strings.TrimPrefix(normalized, prefix))
		if payload == "" {
			return "", fmt.Errorf("背景图片数据不能为空")
		}

		if _, err := base64.StdEncoding.DecodeString(payload); err != nil {
			return "", fmt.Errorf("背景图片数据格式无效")
		}

		return prefix + payload, nil
	default:
		return value, nil
	}
}

func (h *Handler) userPackage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	claims, ok := r.Context().Value(middleware.ClaimsContextKey).(auth.Claims)
	if !ok {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	userID, err := parseUserID(claims.Sub)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	user, err := h.repo.GetUserByID(userID)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if user == nil {
		response.WriteJSON(w, response.ErrDefault("用户不存在"))
		return
	}

	tunnels, err := h.repo.GetUserPackageTunnels(userID)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	forwards, err := h.repo.GetUserPackageForwards(userID)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if err := h.repo.RenderPackageTunnelNames(tunnels, forwards, repo.TunnelNameViewer{Admin: user.RoleID == 0, UserID: userID}); err != nil {
		log.Printf("[entry-bind] package tunnel names: %v", err)
	}

	stats, err := h.repo.GetStatisticsFlows(userID, 24)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	sort.Slice(stats, func(i, j int) bool { return stats[i].ID < stats[j].ID })

	tunnelOut := make([]map[string]interface{}, 0, len(tunnels))
	for _, t := range tunnels {
		item := map[string]interface{}{
			"id":             t.ID,
			"userId":         t.UserID,
			"tunnelId":       t.TunnelID,
			"tunnelName":     t.TunnelName,
			"tunnelFlow":     t.TunnelFlow,
			"flow":           t.Flow,
			"inFlow":         t.InFlow,
			"outFlow":        t.OutFlow,
			"num":            t.Num,
			"flowResetTime":  t.FlowResetTime,
			"expTime":        t.ExpTime,
			"speedId":        nil,
			"speedLimitName": nil,
			"speed":          nil,
		}
		if t.SpeedID.Valid {
			item["speedId"] = t.SpeedID.Int64
		}
		if t.SpeedLimit.Valid {
			item["speedLimitName"] = t.SpeedLimit.String
		}
		if t.Speed.Valid {
			item["speed"] = t.Speed.Int64
		}
		tunnelOut = append(tunnelOut, item)
	}

	forwardOut := make([]map[string]interface{}, 0, len(forwards))
	pkgNames, _ := h.repo.LoadUserEntryNames([]int64{userID}) // plan 303
	for _, f := range forwards {
		var entryTags map[string]string
		var notices []repo.UserEntryNotice
		f.InIP, entryTags, notices = pkgNames.RewriteEntryList(userID, f.ID, nil, f.InIP)
		f.RemoteAddr, _, _ = pkgNames.RewriteEntryList(userID, 0, nil, f.RemoteAddr)
		item := map[string]interface{}{
			"id":              f.ID,
			"name":            f.Name,
			"tunnelId":        f.TunnelID,
			"tunnelName":      f.TunnelName,
			"inIp":            f.InIP,
			"inPort":          nil,
			"remoteAddr":      f.RemoteAddr,
			"cnBlocked":       f.CNBlocked,
			"cnBlockedReason": f.CNBlockedReason,
			"inFlow":          f.InFlow,
			"outFlow":         f.OutFlow,
			"status":          f.Status,
			"createdTime":     f.CreatedAt,
		}
		if f.InPort.Valid {
			item["inPort"] = f.InPort.Int64
		}
		// Plan 303 round 3: 「正在就绪」 next to a fresh name; withheld
		// entries (no address) with the reason.
		if tags := userSubVisibleTags(entryTags, false); len(tags) > 0 {
			item["entryNameTags"] = tags
		}
		if len(notices) > 0 {
			item["entryNotices"] = userSubVisibleNotices(notices, false)
		}
		forwardOut = append(forwardOut, item)
	}

	payload := map[string]interface{}{
		"userInfo": map[string]interface{}{
			"id":                      user.ID,
			"name":                    user.User,
			"user":                    user.User,
			"status":                  user.Status,
			"flow":                    user.Flow,
			"inFlow":                  user.InFlow,
			"outFlow":                 user.OutFlow,
			"num":                     user.Num,
			"leikwanNum":              user.LeiKwanNum,
			"leikwanGranted":          h.leiKwanUserGranted(user.ID),
			"leikwanRuleCount":        h.leiKwanUserRuleCount(user.ID),
			"expTime":                 user.ExpTime,
			"flowResetTime":           user.FlowResetTime,
			"createdTime":             user.CreatedTime,
			"updatedTime":             nullableNullInt64(user.UpdatedTime),
			"renewalAmount":           user.RenewalAmount,
			"balance":                 user.Balance,
			"autoRenew":               user.AutoRenew,
			"autoBuyTraffic":          user.AutoBuyTraffic,
			"buyTrafficAmount":        user.BuyTrafficAmount,
			"buyTrafficPrice":         user.BuyTrafficPrice,
			"autoBuyTrafficPackageId": user.AutoBuyTrafficPackageID,
			"baseFlow":                user.BaseFlow,
			"trafficFlow":             user.TrafficFlow,
			"maxConnections":          user.MaxConnections,
			"maxClientIps":            user.MaxClientIps,
		},
		"tunnelPermissions": tunnelOut,
		"forwards":          forwardOut,
		"statisticsFlows":   stats,
	}
	// Plan 422: the Reality handshake part of 已用流量 (ⓘ on 主页), only when
	// there is any.
	if hs, err := h.repo.UserHandshakeTotals(map[int64]int64{user.ID: user.FlowResetTime}, time.Now()); err == nil {
		if t := repo.CapHandshake(hs[user.ID], user.InFlow, user.OutFlow); t.In+t.Out > 0 {
			info := payload["userInfo"].(map[string]interface{})
			info["handshakeIn"], info["handshakeOut"] = t.In, t.Out
		}
	}
	// Plan 157: the user's 共享流量池, read-only (name, used, limit). One
	// indexed query; members are not shown to the user.
	if pools, err := h.repo.UserTrafficPools(userID, false, time.Now()); err == nil {
		payload["trafficPools"] = pools
	} else {
		log.Printf("[traffic-pool] user %d view: %v", userID, err)
	}

	response.WriteJSON(w, response.OK(payload))
}

func (h *Handler) updatePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	claims, ok := r.Context().Value(middleware.ClaimsContextKey).(auth.Claims)
	if !ok {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	userID, err := parseUserID(claims.Sub)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}

	var req changePasswordRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("修改账号密码时发生错误"))
		return
	}

	if strings.TrimSpace(req.NewUsername) == "" {
		response.WriteJSON(w, response.ErrDefault("新用户名不能为空"))
		return
	}
	if strings.TrimSpace(req.CurrentPassword) == "" {
		response.WriteJSON(w, response.ErrDefault("当前密码不能为空"))
		return
	}
	if strings.TrimSpace(req.NewPassword) == "" {
		response.WriteJSON(w, response.ErrDefault("新密码不能为空"))
		return
	}
	if strings.TrimSpace(req.ConfirmPassword) == "" {
		response.WriteJSON(w, response.ErrDefault("确认密码不能为空"))
		return
	}
	if req.NewPassword != req.ConfirmPassword {
		response.WriteJSON(w, response.ErrDefault("新密码和确认密码不匹配"))
		return
	}

	user, err := h.repo.GetUserByID(userID)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if user == nil {
		response.WriteJSON(w, response.ErrDefault("用户不存在"))
		return
	}

	ipKey, userKey, allowed := h.passwordAttempt(w, r, user.User)
	if !allowed {
		writeLoginRefused(w)
		return
	}
	if !h.verifyUserPassword(user, req.CurrentPassword) {
		response.WriteJSON(w, response.ErrDefault("当前密码错误"))
		return
	}
	h.passwordAttemptSucceeded(ipKey, userKey, user.User)

	exists, err := h.repo.UsernameExistsExceptID(req.NewUsername, userID)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if exists {
		response.WriteJSON(w, response.ErrDefault("用户名已存在"))
		return
	}

	newHash, err := security.HashPassword(req.NewPassword)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if err := h.repo.UpdateUserNameAndPassword(userID, req.NewUsername, newHash, time.Now().UnixMilli()); err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	response.WriteJSON(w, response.OKEmpty())
}

func (h *Handler) userMySubscription(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	userID, err := userIDFromRequest(r)
	if err != nil || userID <= 0 {
		response.WriteJSON(w, response.Err(401, "用户信息错误"))
		return
	}
	sub, pkg, err := h.repo.GetUserActiveSubscription(userID)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	if sub == nil {
		response.WriteJSON(w, response.OK(map[string]interface{}{
			"subscription": nil,
			"package":      nil,
		}))
		return
	}
	response.WriteJSON(w, response.OK(map[string]interface{}{
		"subscription": sub,
		"package":      pkg,
	}))
}

func (h *Handler) captchaEnabled() (bool, error) {
	cfg, err := h.repo.GetConfigByName("captcha_enabled")
	if err != nil {
		return false, err
	}
	if cfg == nil || !strings.EqualFold(strings.TrimSpace(cfg.Value), "true") {
		return false, nil
	}

	siteCfg, err := h.repo.GetConfigByName("cloudflare_site_key")
	if err != nil {
		return false, err
	}
	if siteCfg == nil || strings.TrimSpace(siteCfg.Value) == "" {
		return false, nil
	}

	secretCfg, err := h.repo.GetConfigByName("cloudflare_secret_key")
	if err != nil {
		return false, err
	}
	if secretCfg == nil || strings.TrimSpace(secretCfg.Value) == "" {
		return false, nil
	}

	return true, nil
}

func (h *Handler) apiClientCaptchaBypassEnabled(r *http.Request) bool {
	if r == nil {
		return false
	}

	client := strings.ToLower(strings.TrimSpace(r.Header.Get("X-FLVX-API-Client")))
	switch client {
	case "whmcs", "whmcs-module":
		return true
	default:
		return false
	}
}

func (h *Handler) markCaptchaToken(token string) {
	if h == nil {
		return
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return
	}
	now := time.Now().UnixMilli()
	exp := now + int64(5*time.Minute/time.Millisecond)

	h.captchaMu.Lock()
	defer h.captchaMu.Unlock()
	if h.captchaTokens == nil {
		h.captchaTokens = make(map[string]int64)
	}
	for k, v := range h.captchaTokens {
		if v <= now {
			delete(h.captchaTokens, k)
		}
	}
	// Plan 399: bounded — a flood of unauthenticated verifies evicts random
	// older ids instead of growing the map.
	for k := range h.captchaTokens {
		if len(h.captchaTokens) < captchaTokensMax {
			break
		}
		delete(h.captchaTokens, k)
	}
	h.captchaTokens[token] = exp
}

// Plan 399: limits of the unauthenticated captcha token map.
const (
	captchaTokenMaxLen = 512
	captchaTokensMax   = 10000
)

func (h *Handler) consumeCaptchaToken(token string) bool {
	if h == nil {
		return false
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	now := time.Now().UnixMilli()

	h.captchaMu.Lock()
	defer h.captchaMu.Unlock()
	if h.captchaTokens == nil {
		return false
	}
	for k, v := range h.captchaTokens {
		if v <= now {
			delete(h.captchaTokens, k)
		}
	}
	exp, ok := h.captchaTokens[token]
	if !ok {
		return false
	}
	delete(h.captchaTokens, token)
	return exp > now
}

func (h *Handler) writeCaptchaVerifyResult(w http.ResponseWriter, success bool, token string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	payload := map[string]interface{}{
		"success": success,
		"data": map[string]interface{}{
			"validToken": token,
		},
	}
	_ = json.NewEncoder(w).Encode(payload)
}

func decodeJSON(body io.ReadCloser, out interface{}) error {
	defer body.Close()
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(out)
}

func parseUserID(sub string) (int64, error) {
	id, err := strconv.ParseInt(sub, 10, 64)
	if err != nil || id <= 0 {
		return 0, strconv.ErrSyntax
	}
	return id, nil
}

func userIDFromRequest(r *http.Request) (int64, error) {
	claims, ok := r.Context().Value(middleware.ClaimsContextKey).(auth.Claims)
	if !ok {
		return 0, strconv.ErrSyntax
	}
	return parseUserID(claims.Sub)
}

func (h *Handler) optionalUserIDFromRequest(r *http.Request) (int64, bool) {
	_, userID, ok := h.optionalClaimsFromRequest(r)
	return userID, ok
}

// optionalClaimsFromRequest reads the caller's token on routes that skip the
// JWT middleware (anonymous allowed). A disabled or deleted user counts as
// anonymous.
func (h *Handler) optionalClaimsFromRequest(r *http.Request) (auth.Claims, int64, bool) {
	if r == nil {
		return auth.Claims{}, 0, false
	}
	if claims, ok := r.Context().Value(middleware.ClaimsContextKey).(auth.Claims); ok {
		if userID, err := parseUserID(claims.Sub); err == nil && userID > 0 {
			return claims, userID, true
		}
	}

	token := handlerBearerToken(strings.TrimSpace(r.Header.Get("Authorization")))
	if token == "" {
		if cookie, err := r.Cookie(middleware.SessionCookieName); err == nil {
			token = strings.TrimSpace(cookie.Value)
		}
	}
	if token == "" || strings.TrimSpace(h.jwtSecret) == "" {
		return auth.Claims{}, 0, false
	}

	claims, ok := auth.ValidateToken(token, h.jwtSecret)
	if !ok {
		return auth.Claims{}, 0, false
	}
	userID, err := parseUserID(claims.Sub)
	if err != nil || userID <= 0 {
		return auth.Claims{}, 0, false
	}
	if h.auth.state.Check(userID, claims.RoleID) != nil {
		return auth.Claims{}, 0, false
	}
	return claims, userID, true
}

func handlerBearerToken(value string) string {
	if strings.HasPrefix(strings.ToLower(value), "bearer ") {
		return strings.TrimSpace(value[7:])
	}
	return strings.TrimSpace(value)
}

func userRoleFromRequest(r *http.Request) (int64, int, error) {
	claims, ok := r.Context().Value(middleware.ClaimsContextKey).(auth.Claims)
	if !ok {
		return 0, 0, strconv.ErrSyntax
	}
	userID, err := parseUserID(claims.Sub)
	if err != nil {
		return 0, 0, err
	}
	return userID, claims.RoleID, nil
}

func nullableNullInt64(v sql.NullInt64) interface{} {
	if v.Valid {
		return v.Int64
	}
	return nil
}

// flowCryptoCache caches AES crypto instances by secret to avoid per-request SHA256+GCM init.
var flowCryptoCache sync.Map

func getOrCreateFlowCrypto(secret string) *security.AESCrypto {
	if v, ok := flowCryptoCache.Load(secret); ok {
		return v.(*security.AESCrypto)
	}
	c, err := security.NewAESCrypto(secret)
	if err != nil {
		return nil
	}
	flowCryptoCache.Store(secret, c)
	return c
}

func readAndDecryptFlowBody(body io.ReadCloser, secret string) (string, error) {
	defer body.Close()
	raw, err := io.ReadAll(body)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return "", nil
	}

	var wrap struct {
		Encrypted bool   `json:"encrypted"`
		Data      string `json:"data"`
		Timestamp int64  `json:"timestamp"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil || !wrap.Encrypted || strings.TrimSpace(wrap.Data) == "" {
		return text, nil
	}

	crypto := getOrCreateFlowCrypto(secret)
	if crypto == nil {
		return text, nil
	}
	plain, err := crypto.Decrypt(wrap.Data)
	if err != nil {
		return text, nil
	}
	return string(plain), nil
}

var turnstileClient = &http.Client{Timeout: 10 * time.Second}

func (h *Handler) verifyCloudflareTurnstile(token, secretKey string) bool {
	if token == "" || secretKey == "" {
		return false
	}
	// Plan 399b: bounded (http.PostForm = default client, no timeout).
	resp, err := turnstileClient.PostForm("https://challenges.cloudflare.com/turnstile/v0/siteverify", url.Values{
		"secret":   {secretKey},
		"response": {token},
	})
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var body struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return false
	}
	return body.Success
}

type backupExportRequest struct {
	Types []string `json:"types"`
	Mode  string   `json:"mode"` // "core" or "full"
}

func (h *Handler) backupExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req backupExportRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		req.Types = []string{}
		req.Mode = "full"
	}

	var backup interface{}
	var err error

	if len(req.Types) == 0 {
		backup, err = h.repo.ExportAll(req.Mode)
	} else {
		backup, err = h.repo.ExportPartial(req.Types)
	}

	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	w.Header().Set("Content-Disposition", "attachment; filename=backup.json")
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(backup); err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
}

type backupImportRequest struct {
	Types []string               `json:"types"`
	Data  map[string]interface{} `json:"-"`
	repo.BackupData
}

func (h *Handler) backupImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var rawJSON map[string]interface{}
	if err := decodeJSON(r.Body, &rawJSON); err != nil {
		response.WriteJSON(w, response.Err(500, "请求参数错误"))
		return
	}

	version, ok := rawJSON["version"].(string)
	if !ok || version == "" {
		response.WriteJSON(w, response.Err(500, "备份数据格式错误"))
		return
	}
	// Typed 1.x backups (ExportPartial, and full exports from before upstream
	// 1b4e0c0e) use keys like "users"/"configs" that ImportRaw cannot map to
	// tables: they used to "import" nothing and still report success.
	if isTypedBackupVersion(version) {
		response.WriteJSON(w, response.ErrDefault("这是旧版（1.x）按类型导出的备份，无法导入；当前只支持全量导出的 2.0 备份，请重新导出后再导入"))
		return
	}

	autoBackup, err := h.repo.ExportAll("full")
	if err != nil {
		response.WriteJSON(w, response.Err(-2, fmt.Sprintf("导入前自动备份失败：%v", err)))
		return
	}

	typesToImport := []string{}
	if typesVal, ok := rawJSON["types"]; ok {
		if typesArr, ok := typesVal.([]interface{}); ok {
			for _, t := range typesArr {
				if s, ok := t.(string); ok {
					typesToImport = append(typesToImport, s)
				}
			}
		}
	}

	if len(typesToImport) == 0 {
		for key := range rawJSON {
			if key != "version" && key != "exported_at" && key != "types" {
				typesToImport = append(typesToImport, key)
			}
		}
	}
	if err := h.checkForwardImportLanding(r.Context(), rawJSON, typesToImport); err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	if err := h.checkForwardImportLineMachine(rawJSON, typesToImport); err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	if err := checkTunnelImportBilling(rawJSON, typesToImport); err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	// Plan 282: a normal user's rule never comes back as nftables.
	nftConverted := h.normalizeForwardImportModes(rawJSON, typesToImport)
	normalizeForwardImportExternals(rawJSON, typesToImport) // plan 284

	result, err := h.repo.ImportRaw(rawJSON, typesToImport)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, fmt.Sprintf("导入失败：%v", err)))
		return
	}

	resultMap, ok := result.(map[string]interface{})
	if !ok {
		response.WriteJSON(w, response.Err(-2, "导入结果格式错误"))
		return
	}

	resultMap["auto_backup"] = autoBackup
	if len(nftConverted) > 0 {
		resultMap["nftables_to_gost"] = nftConverted
	}
	response.WriteJSON(w, response.OK(resultMap))
}

// isTypedBackupVersion reports a typed (per-type, version 1.x) backup payload;
// /backup/import only restores the raw table dump (version 2.0, ExportAll).
func isTypedBackupVersion(version string) bool {
	v := strings.TrimSpace(version)
	return v == "1" || strings.HasPrefix(v, "1.")
}

func (h *Handler) getAnnouncement(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	ann, err := h.repo.GetAnnouncement()
	if err != nil {
		response.WriteJSON(w, response.Err(-1, fmt.Sprintf("获取公告失败: %v", err)))
		return
	}

	if ann == nil {
		response.WriteJSON(w, response.OK(map[string]interface{}{
			"content": "",
			"enabled": 0,
		}))
		return
	}

	response.WriteJSON(w, response.OK(map[string]interface{}{
		"content": ann.Content,
		"enabled": ann.Enabled,
	}))
}

// ─── Tunnel Group Management for Tunnel Page ─────────────────────────────

func (h *Handler) tunnelGroupListNew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	groups, err := h.repo.ListTunnelGroupsNew()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	// Build response with tunnel count
	type GroupWithCount struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		Color       string `json:"color"`
		Description string `json:"description"`
		Inx         int    `json:"inx"`
		Status      int    `json:"status"`
		CreatedTime int64  `json:"createdTime"`
		UpdatedTime int64  `json:"updatedTime"`
		TunnelCount int64  `json:"tunnelCount"`
	}

	result := make([]GroupWithCount, 0, len(groups))
	for _, g := range groups {
		count, _ := h.repo.ListTunnelIDsByTunnelGroup(g.ID)
		result = append(result, GroupWithCount{
			ID:          g.ID,
			Name:        g.Name,
			Color:       g.Color,
			Description: g.Description,
			Inx:         g.Inx,
			Status:      g.Status,
			CreatedTime: g.CreatedTime,
			UpdatedTime: g.UpdatedTime,
			TunnelCount: int64(len(count)),
		})
	}

	response.WriteJSON(w, response.OK(result))
}

func (h *Handler) createTunnelGroupNew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		Name        string `json:"name"`
		Color       string `json:"color"`
		Description string `json:"description"`
		Inx         int    `json:"inx"`
		Status      int    `json:"status"`
	}

	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}

	if req.Name == "" {
		response.WriteJSON(w, response.ErrDefault("分组名称不能为空"))
		return
	}

	if req.Color == "" {
		req.Color = "#3b82f6"
	}

	now := time.Now().UnixMilli()
	group, err := h.repo.CreateTunnelGroupNew(req.Name, req.Color, req.Description, req.Inx, req.Status, now)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	response.WriteJSON(w, response.OK(group))
}

func (h *Handler) updateTunnelGroupNew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		Color       string `json:"color"`
		Description string `json:"description"`
		Inx         int    `json:"inx"`
		Status      int    `json:"status"`
	}

	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}

	if req.ID <= 0 {
		response.WriteJSON(w, response.ErrDefault("分组 ID 无效"))
		return
	}

	if req.Name == "" {
		response.WriteJSON(w, response.ErrDefault("分组名称不能为空"))
		return
	}

	if req.Color == "" {
		req.Color = "#3b82f6"
	}

	now := time.Now().UnixMilli()
	if err := h.repo.UpdateTunnelGroupNew(req.ID, req.Name, req.Color, req.Description, req.Inx, req.Status, now); err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	response.WriteJSON(w, response.OKEmpty())
}

func (h *Handler) deleteTunnelGroupNew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		ID int64 `json:"id"`
	}

	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}

	if req.ID <= 0 {
		response.WriteJSON(w, response.ErrDefault("分组 ID 无效"))
		return
	}

	if err := h.repo.DeleteTunnelGroupNew(req.ID); err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	response.WriteJSON(w, response.OKEmpty())
}

func (h *Handler) assignTunnelToGroupNew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		TunnelId int64   `json:"tunnelId"`
		GroupIds []int64 `json:"groupIds"`
	}

	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}

	if req.TunnelId <= 0 {
		response.WriteJSON(w, response.ErrDefault("隧道 ID 无效"))
		return
	}

	if err := h.repo.AssignTunnelToGroupNew(req.TunnelId, req.GroupIds); err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}

	response.WriteJSON(w, response.OKEmpty())
}

func (h *Handler) updateAnnouncement(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	var req struct {
		Content string `json:"content"`
		Enabled int    `json:"enabled"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.Err(500, "请求参数错误"))
		return
	}

	now := time.Now().UnixMilli()
	if err := h.repo.UpsertAnnouncement(req.Content, req.Enabled, now); err != nil {
		response.WriteJSON(w, response.Err(-1, fmt.Sprintf("更新公告失败：%v", err)))
		return
	}

	response.WriteJSON(w, response.OKEmpty())
}

// nodeInfo 获取当前节点信息（通过 secret 验证）
func (h *Handler) nodeInfo(w http.ResponseWriter, r *http.Request) {
	secret := r.Header.Get("Authorization")
	if secret == "" {
		response.WriteJSON(w, response.Err(401, "缺少认证信息"))
		return
	}

	node, err := h.repo.GetNodeBySecret(secret)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取节点失败"))
		return
	}
	if node == nil {
		// Unknown secret (QA F27: was a nil-pointer panic turned into a 500).
		response.WriteJSON(w, response.Err(401, "节点认证失败"))
		return
	}

	response.WriteJSON(w, response.OK(map[string]interface{}{
		"id":           node.ID,
		"name":         node.Name,
		"region":       node.Region,
		"regionCity":   node.RegionCity,
		"secret":       secret,
		"renewalCycle": node.RenewalCycle.String,
		"expiryTime":   node.ExpiryTime.Int64,
	}))
}

// nodeReportIP 节点上报公网 IP (old agents, plain HTTP with the node secret).
// Plan 147: authenticated by the node secret (the route skips the JWT check,
// like node/info), applied under the fill-empty rule (repo.NodePublicIPFill:
// a report never overwrites an address) and rate-limited per node. New agents
// send the same report over the encrypted WS session instead.
func (h *Handler) nodeReportIP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}

	secret := r.Header.Get("Authorization")
	if secret == "" {
		response.WriteJSON(w, response.Err(401, "缺少认证信息"))
		return
	}

	var req struct {
		PublicIP   string `json:"public_ip"`
		PublicIPV4 string `json:"public_ip_v4"`
		PublicIPV6 string `json:"public_ip_v6"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		response.WriteJSON(w, response.ErrDefault("无效的请求数据"))
		return
	}

	node, err := h.repo.GetNodeBySecret(secret)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取节点失败"))
		return
	}
	if node == nil {
		response.WriteJSON(w, response.Err(401, "节点认证失败"))
		return
	}
	v4, v6 := req.PublicIPV4, req.PublicIPV6
	if v4 == "" && v6 == "" {
		// Old format: one address of either family.
		if repo.PublicIPReportAddr(req.PublicIP, "v6") != "" {
			v6 = req.PublicIP
		} else {
			v4 = req.PublicIP
		}
	}
	if strings.TrimSpace(v4) == "" && strings.TrimSpace(v6) == "" {
		response.WriteJSON(w, response.ErrDefault("IP 地址不能为空"))
		return
	}
	filled := h.applyNodePublicIPReport(node.ID, v4, v6)
	response.WriteJSON(w, response.OK(map[string]interface{}{"node_id": node.ID, "filled": filled}))
}

// applyNodePublicIPReport writes a report only where the fill-empty rule
// allows it; one log line per filled node, nothing otherwise.
func (h *Handler) applyNodePublicIPReport(nodeID int64, ipv4, ipv6 string) []string {
	h.publicIPGateOnce.Do(func() { h.publicIPGate = repo.NewPublicIPReportGate() })
	if !h.publicIPGate.Allow(nodeID, ipv4, ipv6, time.Now()) {
		return []string{}
	}
	filled, err := h.repo.FillNodePublicIPs(nodeID, ipv4, ipv6)
	if err != nil {
		log.Printf("node %d public ip report not applied: %v", nodeID, err)
		return []string{}
	}
	h.onNodePublicIPReport(nodeID) // plan 307
	if len(filled) > 0 {
		log.Printf("node %d public ip report filled empty %s", nodeID, strings.Join(filled, ","))
	}
	if filled == nil {
		filled = []string{}
	}
	return filled
}
