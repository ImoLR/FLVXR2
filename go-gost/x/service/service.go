package service

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-gost/core/admission"
	"github.com/go-gost/core/handler"
	"github.com/go-gost/core/listener"
	"github.com/go-gost/core/logger"
	"github.com/go-gost/core/metrics"
	"github.com/go-gost/core/observer"
	"github.com/go-gost/core/observer/stats"
	"github.com/go-gost/core/recorder"
	"github.com/go-gost/core/service"
	ctxvalue "github.com/go-gost/x/ctx"
	xnet "github.com/go-gost/x/internal/net"
	"github.com/go-gost/x/internal/util/ipkey"
	"github.com/go-gost/x/logsafe"
	xmetrics "github.com/go-gost/x/metrics"
	xstats "github.com/go-gost/x/observer/stats"
	"github.com/rs/xid"
)

type options struct {
	admission      admission.Admission
	recorders      []recorder.RecorderObject
	preUp          []string
	postUp         []string
	preDown        []string
	postDown       []string
	stats          stats.Stats
	observer       observer.Observer
	observerPeriod time.Duration
	logger         logger.Logger
	protocolFilter *protocolBlockFlags
}

var isTls = 0

var isHttp = 0

var isSocks = 0

var isBlockOther = 0

type protocolBlockFlags struct {
	http       int
	tls        int
	socks      int
	blockOther int
}

func (f protocolBlockFlags) needsWrap() bool {
	return f.http+f.tls+f.socks+f.blockOther > 0
}

func globalProtocolBlockFlags() protocolBlockFlags {
	return protocolBlockFlags{
		http:       isHttp,
		tls:        isTls,
		socks:      isSocks,
		blockOther: isBlockOther,
	}
}

// SetProtocolBlock updates the legacy process-global protocol switches.
func SetProtocolBlock(httpOn int, tlsOn int, socksOn int, blockOtherOn int) {
	isHttp = httpOn
	isTls = tlsOn
	isSocks = socksOn
	isBlockOther = blockOtherOn
}

type Option func(opts *options)

func init() {
	// NOTE: This package can be imported by tests/tools that don't have a local
	// config.json. Missing config should not crash the process.
	_, _ = LoadConfig("config.json")
}

func AdmissionOption(admission admission.Admission) Option {
	return func(opts *options) {
		opts.admission = admission
	}
}

func RecordersOption(recorders ...recorder.RecorderObject) Option {
	return func(opts *options) {
		opts.recorders = recorders
	}
}

func PreUpOption(cmds []string) Option {
	return func(opts *options) {
		opts.preUp = cmds
	}
}

func PreDownOption(cmds []string) Option {
	return func(opts *options) {
		opts.preDown = cmds
	}
}

func PostUpOption(cmds []string) Option {
	return func(opts *options) {
		opts.postUp = cmds
	}
}

func PostDownOption(cmds []string) Option {
	return func(opts *options) {
		opts.postDown = cmds
	}
}

func StatsOption(stats stats.Stats) Option {
	return func(opts *options) {
		opts.stats = stats
	}
}

func ObserverOption(observer observer.Observer) Option {
	return func(opts *options) {
		opts.observer = observer
	}
}

func ObserverPeriodOption(period time.Duration) Option {
	return func(opts *options) {
		opts.observerPeriod = period
	}
}

func LoggerOption(logger logger.Logger) Option {
	return func(opts *options) {
		opts.logger = logger
	}
}

// ProtocolFilterOption pins protocol blocking to this service. Providing all
// zero values explicitly disables detection for the service and prevents the
// legacy process-global setting from leaking into it.
func ProtocolFilterOption(httpOn int, tlsOn int, socksOn int, blockOtherOn int) Option {
	return func(opts *options) {
		opts.protocolFilter = &protocolBlockFlags{
			http:       httpOn,
			tls:        tlsOn,
			socks:      socksOn,
			blockOther: blockOtherOn,
		}
	}
}

func MaxConnsOption(maxConns int) Option {
	return func(opts *options) {
		// We store maxConns on the service struct, not options.
		// This is handled in NewService.
	}
}

type defaultService struct {
	name            string
	listener        listener.Listener
	handler         handler.Handler
	status          *Status
	options         options
	maxConns        atomic.Int64
	maxClientIPs    atomic.Int64
	conns           atomic.Int64
	quotaMu         sync.Mutex
	clientIPs       map[string]int
	quotaGroup      *quotaGroup
	quotaDetachOnce sync.Once
}

func NewService(name string, ln listener.Listener, h handler.Handler, opts ...Option) service.Service {
	var options options
	for _, opt := range opts {
		opt(&options)
	}
	s := &defaultService{
		name:     name,
		listener: ln,
		handler:  h,
		options:  options,
		status: &Status{
			createTime: time.Now(),
			events:     make([]Event, 0, MaxEventSize),
			stats:      options.stats,
		},
	}
	s.setState(StateRunning)

	s.execCmds("pre-up", s.options.preUp)

	return s
}

// SetMaxConns sets the max connections limit for a running service.
func (s *defaultService) SetMaxConns(n int) {
	s.maxConns.Store(int64(n))
}

// SetMaxClientIPs sets the per-service active client-IP limit. Zero disables
// the rule-level limit.
func (s *defaultService) SetMaxClientIPs(n int) {
	s.maxClientIPs.Store(int64(n))
}

// SetQuotaGroup attaches this service to a node-wide quota group. Group budget
// values use -1 for unlimited and 0 for full.
func (s *defaultService) SetQuotaGroup(group string, maxConnections, maxClientIPs int) {
	s.quotaGroup = attachQuotaGroup(group, maxConnections, maxClientIPs)
}

// CurrentConns returns the current number of active connections.
func (s *defaultService) CurrentConns() int {
	return int(s.conns.Load())
}

// ClientIPCounts returns the active connection counts per client IP key
// (plan 231: IPv6 = "<net>/64") for this service.
func (s *defaultService) ClientIPCounts() map[string]int {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	counts := make(map[string]int, len(s.clientIPs))
	for ip, count := range s.clientIPs {
		counts[ip] = count
	}
	return counts
}

// acquireConnection applies the rule and group limits to one connection.
// Plan 231: client IPs count by key (ipkey.Of: IPv6 = its /64, like the
// 妙妙屋 Core), so privacy addresses rotating inside one /64 are one IP.
func (s *defaultService) acquireConnection(clientIP string) (release func(), reason string, limit int, ok bool) {
	maxConns := int(s.maxConns.Load())
	maxClientIPs := int(s.maxClientIPs.Load())
	group := s.quotaGroup
	key := ipkey.Of(clientIP)
	s.quotaMu.Lock()
	if maxConns > 0 && int(s.conns.Load()) >= maxConns {
		s.quotaMu.Unlock()
		return nil, "rule connections", maxConns, false
	}
	if maxClientIPs > 0 && s.clientIPs[key] == 0 && len(s.clientIPs) >= maxClientIPs {
		s.quotaMu.Unlock()
		return nil, "rule client IPs", maxClientIPs, false
	}
	if reason, limit, ok := group.acquire(key, clientIP); !ok {
		s.quotaMu.Unlock()
		return nil, reason, limit, false
	}
	if s.clientIPs == nil {
		s.clientIPs = make(map[string]int)
	}
	s.clientIPs[key]++
	s.conns.Add(1)
	s.quotaMu.Unlock()

	return func() {
		s.quotaMu.Lock()
		if count := s.clientIPs[key]; count <= 1 {
			delete(s.clientIPs, key)
		} else {
			s.clientIPs[key] = count - 1
		}
		s.conns.Add(-1)
		group.release(key, clientIP)
		s.quotaMu.Unlock()
	}, "", 0, true
}

func (s *defaultService) wrapProtocolDetection(conn net.Conn) net.Conn {
	// Plan 283: a datagram listener's per-client session (forward _udp
	// services) is never wrapped in the TCP first-read detector; it gets the
	// per-datagram QUIC check when TLS is blocked, else stays as it is.
	if us, ok := conn.(quicSession); ok {
		flags := globalProtocolBlockFlags()
		if s.options.protocolFilter != nil {
			flags = *s.options.protocolFilter
		}
		return wrapUDPSession(us, flags, s.name)
	}
	if s.options.protocolFilter != nil {
		if !s.options.protocolFilter.needsWrap() {
			return conn
		}
		return wrapConnPDetectionWithFlags(conn, *s.options.protocolFilter)
	}
	if !globalProtocolBlockFlags().needsWrap() {
		return conn
	}
	return wrapConnPDetection(conn)
}

func (s *defaultService) Addr() net.Addr {
	return s.listener.Addr()
}

func (s *defaultService) Serve() error {

	s.execCmds("post-up", s.options.postUp)
	s.setState(StateReady)
	s.status.addEvent(Event{
		Time:    time.Now(),
		Message: fmt.Sprintf("service %s is listening on %s", s.name, s.listener.Addr()),
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if s.status.Stats() != nil {
		go s.observeStats(ctx)
	}

	if v := xmetrics.GetGauge(
		xmetrics.MetricServicesGauge,
		metrics.Labels{}); v != nil {
		v.Inc()
		defer v.Dec()
	}

	var wg sync.WaitGroup
	defer wg.Wait()

	var tempDelay time.Duration
	// Temporary accept errors (e.g. EMFILE) are retried every ≤5 s: log the first one, a
	// summary at most every ten minutes and the recovery, not one line per retry.
	acceptLogs := logsafe.NewRoutineLogger(func(msg string) { s.options.logger.Warn(msg) })
	for {
		conn, e := s.listener.Accept()
		if e != nil {

			// TODO: remove Temporary checking
			if ne, ok := e.(net.Error); ok && ne.Temporary() {
				if tempDelay == 0 {
					tempDelay = 1 * time.Second
				} else {
					tempDelay *= 2
				}
				if max := 5 * time.Second; tempDelay > max {
					tempDelay = max
				}

				s.setState(StateFailed)

				acceptLogs.Record("accept", s.name, fmt.Sprintf("%v, retrying in %v", e, tempDelay))
				time.Sleep(tempDelay)
				continue
			}
			s.setState(StateClosed)

			if !errors.Is(e, net.ErrClosed) {
				s.options.logger.Errorf("accept: %v", e)
			}

			return e
		}

		if tempDelay > 0 {
			tempDelay = 0
			s.setState(StateReady)
			acceptLogs.Record("accept", s.name, "")
		}

		clientAddr := conn.RemoteAddr().String()
		if ca, ok := conn.(xnet.ClientAddr); ok {
			if addr := ca.ClientAddr(); addr != nil {
				clientAddr = addr.String()
			}
		}
		clientIP := clientAddr
		if h, _, _ := net.SplitHostPort(clientAddr); h != "" {
			clientIP = h
		}

		sid := xid.New().String()
		ctx := ctxvalue.ContextWithSid(ctx, ctxvalue.Sid(sid))
		ctx = ctxvalue.ContextWithClientAddr(ctx, ctxvalue.ClientAddr(clientAddr))
		ctx = ctxvalue.ContextWithHash(ctx, &ctxvalue.Hash{Source: clientIP})

		log := s.options.logger.WithFields(map[string]any{
			"sid": sid,
		})

		for _, rec := range s.options.recorders {
			if rec.Record == recorder.RecorderServiceClientAddress {
				if err := rec.Recorder.Record(ctx, []byte(clientIP)); err != nil {
					log.Errorf("record %s: %v", rec.Record, err)
				}
				break
			}
		}
		if s.options.admission != nil &&
			!s.options.admission.Admit(ctx, clientAddr) {
			conn.Close()
			log.Debugf("admission: %s is denied", clientAddr)
			continue
		}

		releaseQuota, quotaReason, quotaLimit, admitted := s.acquireConnection(clientIP)
		if !admitted {
			conn.Close()
			log.Debugf("%s reached (%d), rejecting %s", quotaReason, quotaLimit, clientAddr)
			continue
		}

		wg.Add(1)

		go func() {
			defer wg.Done()
			defer releaseQuota()

			if v := xmetrics.GetCounter(xmetrics.MetricServiceRequestsCounter,
				metrics.Labels{"service": s.name, "client": clientIP}); v != nil {
				v.Inc()
			}

			if v := xmetrics.GetGauge(xmetrics.MetricServiceRequestsInFlightGauge,
				metrics.Labels{"service": s.name, "client": clientIP}); v != nil {
				v.Inc()
				defer v.Dec()
			}

			start := time.Now()
			if v := xmetrics.GetObserver(xmetrics.MetricServiceRequestsDurationObserver,
				metrics.Labels{"service": s.name}); v != nil {
				defer func() {
					v.Observe(float64(time.Since(start).Seconds()))
				}()
			}

			conn = s.wrapProtocolDetection(conn)

			if err := s.handler.Handle(ctx, conn); err != nil {
				if !errors.Is(err, net.ErrClosed) {
					recordHandlerError(s.name, err, func(line string) { log.Error(line) })
				}
				if v := xmetrics.GetCounter(xmetrics.MetricServiceHandlerErrorsCounter,
					metrics.Labels{"service": s.name, "client": clientIP}); v != nil {
					v.Inc()
				}
				if sts := s.status.stats; sts != nil {
					sts.Add(stats.KindTotalErrs, 1)
				}
			}
		}()
	}
}

func (s *defaultService) Status() *Status {
	return s.status
}

func (s *defaultService) Close() error {
	s.execCmds("pre-down", s.options.preDown)
	defer s.execCmds("post-down", s.options.postDown)

	if closer, ok := s.handler.(io.Closer); ok {
		closer.Close()
	}
	s.quotaDetachOnce.Do(func() { detachQuotaGroup(s.quotaGroup) })
	return s.listener.Close()
}

func (s *defaultService) execCmds(phase string, cmds []string) {
	for _, cmd := range cmds {
		cmd := strings.TrimSpace(cmd)
		if cmd == "" {
			continue
		}
		s.options.logger.Info(cmd)

		if err := exec.Command("/bin/sh", "-c", cmd).Run(); err != nil {
			s.options.logger.Warnf("[%s] %s: %v", phase, cmd, err)
		}
	}
}

func (s *defaultService) setState(state State) {
	s.status.setState(state)

	msg := fmt.Sprintf("service %s is %s", s.name, state)
	s.status.addEvent(Event{
		Time:    time.Now(),
		Message: msg,
	})

	if obs := s.options.observer; obs != nil {
		obs.Observe(context.Background(), []observer.Event{ServiceEvent{
			Kind:    "service",
			Service: s.name,
			State:   state,
			Msg:     msg,
		}})
	}
}

func (s *defaultService) observeStats(ctx context.Context) {
	if s.options.observer == nil {
		return
	}

	d := s.options.observerPeriod
	if d == 0 {
		d = 5 * time.Second
	}
	if d < time.Second {
		d = 1 * time.Second
	}

	var events []observer.Event

	ticker := time.NewTicker(d)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:

			// First, try to send any pending events
			if len(events) > 0 {
				if err := s.options.observer.Observe(ctx, events); err == nil {
					events = nil
				}
				continue
			}

			st := s.status.Stats()
			if st == nil {
				continue
			}

			isUpdated := st.IsUpdated()
			if isUpdated {
				inputBytes, outputBytes := takeServiceTraffic(st)

				evs := []observer.Event{
					xstats.StatsEvent{
						Kind:         "service",
						Service:      s.name,
						TotalConns:   st.Get(stats.KindTotalConns),
						CurrentConns: st.Get(stats.KindCurrentConns),
						InputBytes:   inputBytes,
						OutputBytes:  outputBytes,
						TotalErrs:    st.Get(stats.KindTotalErrs),
					},
				}

				// 将流量累积到全局管理器，而不是立即上报
				// (U = output = to the client, D = input = from the client)
				if outputBytes > 0 || inputBytes > 0 {
					GetGlobalTrafficManager().AddTraffic(s.name, int64(outputBytes), int64(inputBytes))
				}

				if err := s.options.observer.Observe(ctx, evs); err != nil {
					fmt.Printf("发送观察器事件失败: %v", err)
					events = evs
				}
			}

		case <-ctx.Done():
			// Serve cancels ctx only after the service's connections finished: hand over what
			// they counted since the last tick instead of dropping it with the service.
			s.flushServiceTraffic()
			return
		}
	}
}

// flushServiceTraffic moves the bytes counted since the last report into the traffic manager.
func (s *defaultService) flushServiceTraffic() {
	st := s.status.Stats()
	if st == nil {
		return
	}
	inputBytes, outputBytes := takeServiceTraffic(st)
	if outputBytes > 0 || inputBytes > 0 {
		GetGlobalTrafficManager().AddTraffic(s.name, int64(outputBytes), int64(inputBytes))
	}
}

// takeServiceTraffic returns the input/output bytes counted since the last call and removes
// exactly those bytes from the counters, so traffic counted concurrently is kept for the next
// call instead of being lost (and never counted twice). Counters it cannot drain are not reported: re-reporting their
// running totals every period would bill the same bytes again and again.
func takeServiceTraffic(st stats.Stats) (inputBytes, outputBytes uint64) {
	xs, ok := st.(*xstats.Stats)
	if !ok || xs == nil {
		return 0, 0
	}
	// One atomic take per counter (plan 335): a second taker of the same
	// counters (e.g. a closing service's final flush) gets only new bytes.
	return xs.TakeTraffic()
}

type ServiceEvent struct {
	Kind    string
	Service string
	State   State
	Msg     string
}

func (ServiceEvent) Type() observer.EventType {
	return observer.EventStatus
}

func wrapConnPDetection(conn net.Conn) net.Conn {
	return &detectConn{
		Conn:   conn,
		reader: bufio.NewReader(conn),
	}
}

func wrapConnPDetectionWithFlags(conn net.Conn, flags protocolBlockFlags) net.Conn {
	return &detectConn{
		Conn:           conn,
		reader:         bufio.NewReader(conn),
		protocolFilter: &flags,
	}
}

type detectConn struct {
	net.Conn
	reader         *bufio.Reader
	detected       bool
	skipDetection  bool // skip detection on next reads (used to skip relay header)
	protocolFilter *protocolBlockFlags
}

func (c *detectConn) Read(b []byte) (int, error) {
	n, err := c.reader.Read(b)
	if n > 0 && !c.detected && !c.skipDetection {
		c.detected = true
		flags := globalProtocolBlockFlags()
		if c.protocolFilter != nil {
			flags = *c.protocolFilter
		}
		if detectProtocol(b[:n], c.Conn, flags) {
			c.Conn.Close()
			return 0, errConnectionBlocked
		}
	}
	return n, err
}

func SkipDetection(conn net.Conn) {
	if dc, ok := conn.(*detectConn); ok {
		dc.skipDetection = true
	}
}

func ResetDetection(conn net.Conn) {
	if dc, ok := conn.(*detectConn); ok {
		dc.detected = false
		dc.skipDetection = false
	}
}

func detectProtocol(data []byte, conn net.Conn, flags protocolBlockFlags) (blocked bool) {
	if conn != nil && (conn.RemoteAddr().Network() == "udp" || conn.RemoteAddr().Network() == "udp4" || conn.RemoteAddr().Network() == "udp6") {
		return false
	}
	return isProtocolBlocked(data, flags)
}

func IsProtocolBlocked(data []byte) bool {
	return isProtocolBlocked(data, globalProtocolBlockFlags())
}

// blockLogs: one line for the first blocked connection of each kind, then a
// count at most every ten minutes (plan 137, QA F13: this ran for every
// connection, and allowed TLS printed a line each time).
var blockLogs = logsafe.NewEventSummary(nil)

// errConnectionBlocked: a protocol filter closed the connection (blockLogs
// already counted it).
var errConnectionBlocked = errors.New("connection blocked")

// handlerErrLogs (plan 167): a failed connection wrote one error line each —
// client resets, target timeouts, scanners on relay ports (node 47: ~1400/day
// 「relay: unknown command」). Now the first error of each service × class is
// written at once and later ones as one count per ten minutes.
var handlerErrLogs = logsafe.NewEventSummary(nil)

// recordHandlerError logs a connection's handler error through emit (the
// connection's logger), summarized per service and error class.
func recordHandlerError(service string, err error, emit func(string)) {
	class := handlerErrorClass(err)
	if class == "blocked" {
		return
	}
	msg := err.Error()
	if strings.HasSuffix(class, ":other") {
		// Unknown causes are keyed by their text without addresses / numbers,
		// so a new kind of error is still written at once.
		class += ":" + handlerErrorShape(msg)
	}
	handlerErrLogs.RecordWith(service+"|"+class, msg, emit)
}

// handlerErrorVariable matches the per-connection parts of an error text:
// tokens with a digit (addresses, ports, ids) and bracketed IPv6 addresses.
var handlerErrorVariable = regexp.MustCompile(`\[[0-9a-fA-F:.%]*\]|[0-9A-Za-z_.:/%-]*[0-9][0-9A-Za-z_.:/%-]*`)

func handlerErrorShape(msg string) string {
	shape := handlerErrorVariable.ReplaceAllString(strings.ToLower(msg), "#")
	if len(shape) > 96 {
		shape = shape[:96]
	}
	return shape
}

// handlerErrorClass maps a handler error to "<operation>:<cause>" from a small
// fixed set, so addresses and ports never make new keys.
func handlerErrorClass(err error) string {
	if errors.Is(err, errConnectionBlocked) {
		return "blocked"
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "connection blocked") {
		return "blocked"
	}
	op := "other"
	if i := strings.IndexAny(msg, " :"); i > 0 {
		switch first := msg[:i]; first {
		case "readfrom", "writeto", "dial", "read", "write", "relay", "socks5", "socks4", "tls", "http", "accept", "handshake":
			op = first
		}
	}
	cause := "other"
	for _, c := range [...]struct{ match, class string }{
		{"unknown command", "unknown-command"},
		{"bad version", "bad-version"},
		{"connection reset", "reset"},
		{"broken pipe", "broken-pipe"},
		{"i/o timeout", "timeout"},
		{"timed out", "timeout"},
		{"connection refused", "refused"},
		{"unreachable", "unreachable"},
		{"no route to host", "unreachable"},
		{"eof", "eof"},
		{"use of closed", "closed"},
		{"no such host", "dns"},
		{"permission denied", "permission"},
		{"x509", "certificate"},
		{"certificate", "certificate"},
		{"handshake", "handshake"},
		{"auth", "auth"},
	} {
		if strings.Contains(msg, c.match) {
			cause = c.class
			break
		}
	}
	return op + ":" + cause
}

// Connections closed by the protocol filter since the agent started, per kind
// (plan 182). Atomic adds on a block only; the metric report carries them.
// Plan 283 adds quic: UDP sessions closed because a client sent a QUIC
// Initial into a forward whose tunnel blocks TLS.
const (
	blockKindHTTP = iota
	blockKindTLS
	blockKindSOCKS
	blockKindOther
	blockKindQUIC
	blockKinds
)

var blockCounts [blockKinds]atomic.Uint64

// ProtocolBlockCounts returns the blocked-connection counters since start.
func ProtocolBlockCounts() (http, tls, socks, other, quic uint64) {
	return blockCounts[blockKindHTTP].Load(), blockCounts[blockKindTLS].Load(),
		blockCounts[blockKindSOCKS].Load(), blockCounts[blockKindOther].Load(),
		blockCounts[blockKindQUIC].Load()
}

func isProtocolBlocked(data []byte, flags protocolBlockFlags) bool {
	if detectHTTP(data) {
		if flags.http == 1 {
			blockCounts[blockKindHTTP].Add(1)
			blockLogs.Record("http", "🚫 BLOCK HTTP")
			return true
		}
		return false
	}
	if detectTLS(data) {
		if flags.tls == 1 {
			blockCounts[blockKindTLS].Add(1)
			blockLogs.Record("tls", "🚫 BLOCK TLS/Reality/AnyTLS")
			return true
		}
		return false
	}
	if detectSOCKS(data) {
		if flags.socks == 1 {
			blockCounts[blockKindSOCKS].Add(1)
			blockLogs.Record("socks", "🚫 BLOCK SOCKS")
			return true
		}
		return false
	}
	if flags.blockOther == 1 {
		blockCounts[blockKindOther].Add(1)
		blockLogs.Record("other", "🚫 BLOCK OTHER (unknown protocol)")
		return true
	}
	return false
}

func GetProtocolBlockFlags() (http, tls, socks, blockOther int) {
	return isHttp, isTls, isSocks, isBlockOther
}

func detectHTTP(data []byte) bool {
	if len(data) < 3 {
		return false
	}
	switch {
	case len(data) >= 3 && data[0] == 'G' && data[1] == 'E' && data[2] == 'T':
		return true
	case len(data) >= 4 && data[0] == 'P' && data[1] == 'O' && data[2] == 'S' && data[3] == 'T':
		return true
	case len(data) >= 3 && data[0] == 'P' && data[1] == 'U' && data[2] == 'T':
		return true
	case len(data) >= 6 && data[0] == 'D' && data[1] == 'E' && data[2] == 'L' &&
		data[3] == 'E' && data[4] == 'T' && data[5] == 'E':
		return true
	case len(data) >= 4 && data[0] == 'H' && data[1] == 'E' && data[2] == 'A' && data[3] == 'D':
		return true
	case len(data) >= 7 && data[0] == 'O' && data[1] == 'P' && data[2] == 'T' &&
		data[3] == 'I' && data[4] == 'O' && data[5] == 'N' && data[6] == 'S':
		return true
	case len(data) >= 5 && data[0] == 'P' && data[1] == 'A' && data[2] == 'T' &&
		data[3] == 'C' && data[4] == 'H':
		return true
	case len(data) >= 7 && data[0] == 'C' && data[1] == 'O' && data[2] == 'N' &&
		data[3] == 'N' && data[4] == 'E' && data[5] == 'C' && data[6] == 'T': // HTTPS proxy
		return true
	default:
		return false
	}
}

func detectTLS(data []byte) bool {
	if len(data) < 5 {
		return false
	}
	if data[0] == 0x16 && data[1] == 0x03 && data[2] >= 0x01 && data[2] <= 0x04 {
		return true
	}
	return false
}

// SOCKS detection (plan 182). A SOCKS client sends its greeting alone and
// waits for the server's answer — captured from curl (--socks5/-hostname/
// --socks4/--socks4a/user:pass), Go x/net/proxy, PySocks, Xray, sing-box and
// Chromium: none sends anything more before a reply — so the first read of a
// real SOCKS connection is exactly one greeting. The old check took any first
// read starting with 0x05 that had a 0x00/0x02 among the next data[1] bytes,
// which random Shadowsocks / SS2022 / VMess first packets matched about once
// in 450–6000 connections. Same single read, no buffering, no allocation.
const (
	socks5MaxMethods = 10  // assigned codes 0x00–0x09 once each; real clients send 1–3
	socks4MaxField   = 255 // longest SOCKS4 userid / SOCKS4a hostname accepted
)

func detectSOCKS(data []byte) bool {
	if len(data) < 3 {
		return false
	}
	switch data[0] {
	case 0x05:
		return isSOCKS5Greeting(data)
	case 0x04:
		return isSOCKS4Request(data)
	}
	return false
}

// isSOCKS5Greeting: exactly 05 n m1..mn (1 ≤ n ≤ socks5MaxMethods, nothing
// after), every method an assigned (0x00–0x09) or private (0x80–0xFE) code,
// and no-auth (0x00) or username/password (0x02) offered.
func isSOCKS5Greeting(data []byte) bool {
	n := int(data[1])
	if n < 1 || n > socks5MaxMethods || len(data) != 2+n {
		return false
	}
	usable := false
	for _, m := range data[2:] {
		switch {
		case m == 0x00 || m == 0x02:
			usable = true
		case m <= 0x09 || (m >= 0x80 && m != 0xFF):
		default:
			return false
		}
	}
	return usable
}

// isSOCKS4Request: exactly 04 cmd port(2) ip(4) userid 00 — SOCKS4a (ip
// 0.0.0.x, x ≠ 0) adds hostname 00 — with cmd CONNECT/BIND, userid and
// hostname printable ASCII of at most socks4MaxField bytes (hostname not
// empty), and the last NUL as the last byte.
func isSOCKS4Request(data []byte) bool {
	if len(data) < 9 || (data[1] != 0x01 && data[1] != 0x02) {
		return false
	}
	rest, ok := cutSOCKS4Field(data[8:], false)
	if !ok {
		return false
	}
	if data[4] == 0 && data[5] == 0 && data[6] == 0 && data[7] != 0 {
		if rest, ok = cutSOCKS4Field(rest, true); !ok {
			return false
		}
	}
	return len(rest) == 0
}

// cutSOCKS4Field splits one NUL-terminated printable field off b.
func cutSOCKS4Field(b []byte, nonEmpty bool) ([]byte, bool) {
	for i, c := range b {
		switch {
		case c == 0:
			if nonEmpty && i == 0 {
				return nil, false
			}
			return b[i+1:], true
		case i >= socks4MaxField || c < 0x20 || c > 0x7e:
			return nil, false
		}
	}
	return nil, false
}

// Config 配置结构体
type Config struct {
	Addr       string `json:"addr"`
	Secret     string `json:"secret"`
	Http       int    `json:"http"`
	Tls        int    `json:"tls"`
	Socks      int    `json:"socks"`
	BlockOther int    `json:"block_other"`
}

func LoadConfig(configPath string) (string, error) {
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return "", fmt.Errorf("配置文件不存在: %s", configPath)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return "", fmt.Errorf("读取配置文件失败: %v", err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return "", fmt.Errorf("解析配置文件失败: %v", err)
	}

	isTls = config.Tls
	isSocks = config.Socks
	isHttp = config.Http
	isBlockOther = config.BlockOther

	return "", nil

}
