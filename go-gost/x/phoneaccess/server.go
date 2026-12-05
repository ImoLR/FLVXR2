// Package phoneaccess is the entry side of plan 396 (手机本地 for FLVX
// forwards): ONE extra TLS port per enabled entry where the im.gamer App keeps
// a few authenticated idle connections (its 手机预热池). A stream names the
// forward; the connection is then handed to that forward's running TCP
// service (package inject), which counts and limits it like a direct client
// with the phone's real address. Idle pooled connections live only here:
// they are not in any service (连接数 / 入站连接数 / scan detection / machine
// protect business ports) and hold no server warm-pool connection.
//
// Dormant until the panel pushes SetPhoneAccess (in memory, applied live, no
// restart, nothing persisted); an empty push closes the listener and every
// connection — no goroutine stays.
package phoneaccess

import (
	"container/list"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/go-gost/x/phoneaccess/inject"
)

const (
	DefaultIdleCap  = 16
	DefaultHardCap  = 256
	MaxHardCap      = 2048
	maxHandshakes   = 64
	banFails        = 8
	banWindow       = 10 * time.Minute
	banFor          = 30 * time.Minute
	banMaxIPs       = 4096
	maxUsers        = 1000
	maxForwardsUser = 2000
)

// Config is the panel's full desired state of this agent (SetPhoneAccess).
type Config struct {
	Port    int             `json:"port"`
	Cert    string          `json:"cert"`
	Key     string          `json:"key"`
	Users   map[string]User `json:"users"`
	IdleCap int             `json:"idleCap,omitempty"`
	HardCap int             `json:"hardCap,omitempty"`
	IdleS   int             `json:"idleS,omitempty"`
}

// User: device token hashes, forward id → TCP service name, 速率 (FLVX Mbps,
// 0 = none; only sent for tc nodes, whose kernel limit phone streams skip).
type User struct {
	Tokens   []string          `json:"tokens"`
	Forwards map[string]string `json:"forwards"`
	RateMbps int               `json:"rateMbps,omitempty"`
}

// Status is the reply to SetPhoneAccess.
type Status struct {
	Listening bool   `json:"listening"`
	Port      int    `json:"port,omitempty"`
	Error     string `json:"error,omitempty"`
	Busy      bool   `json:"busy,omitempty"` // the port is taken on this machine
	Users     int    `json:"users"`
	Idle      int    `json:"idle"`
	Active    int    `json:"active"`
}

type userState struct {
	id       int64
	forwards map[uint32]string
	rate     *rateLimit // nil = no limit
	idle     *list.List // *sconn, oldest first
}

const (
	stHandshake = iota
	stIdle
	stActive
	stClosed
)

type sconn struct {
	raw    net.Conn
	tc     *tls.Conn
	ip     string
	uid    int64
	tok    [32]byte
	state  int
	userEl *list.Element
	allEl  *list.Element
}

// Manager owns the listener and every phone-access connection.
type Manager struct {
	cfgMu     sync.Mutex // one SetConfig at a time
	mu        sync.Mutex
	ln        net.Listener
	port      int
	certSum   [32]byte
	tlsCfg    *tls.Config
	idleCap   int
	hardCap   int
	idleS     int
	tokens    map[[32]byte]int64
	users     map[int64]*userState
	all       *list.List // idle conns of every user, oldest first
	conns     map[*sconn]struct{}
	hsSlots   chan struct{}
	bans      map[string]*banEntry
	acceptWG  sync.WaitGroup
	lastErr   string
	streams   atomic.Int64
	refused   atomic.Int64
	authFails atomic.Int64
	now       func() time.Time
	listen    func(port int) (net.Listener, error)
}

type banEntry struct {
	first time.Time
	n     int
	until time.Time
}

// Default is the agent's manager.
var Default = New()

// New returns a dormant manager.
func New() *Manager {
	return &Manager{
		users:   map[int64]*userState{},
		tokens:  map[[32]byte]int64{},
		all:     list.New(),
		conns:   map[*sconn]struct{}{},
		hsSlots: make(chan struct{}, maxHandshakes),
		bans:    map[string]*banEntry{},
		now:     time.Now,
		listen: func(port int) (net.Listener, error) {
			return net.Listen("tcp", ":"+strconv.Itoa(port))
		},
	}
}

// Active reports whether the listener runs (handshake `pa=1`).
func (m *Manager) Active() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ln != nil
}

// SetConfig applies the panel's state. An empty config (port 0) turns the
// module off: listener closed, every connection closed.
func (m *Manager) SetConfig(c Config) (Status, error) {
	m.cfgMu.Lock()
	defer m.cfgMu.Unlock()
	if c.Port <= 0 || c.Port > 65535 || strings.TrimSpace(c.Cert) == "" || strings.TrimSpace(c.Key) == "" {
		m.stop("")
		return m.Status(), nil
	}
	cert, err := tls.X509KeyPair([]byte(c.Cert), []byte(c.Key))
	if err != nil || len(cert.Certificate) == 0 {
		m.stop("")
		m.setErr("证书无效")
		return m.Status(), fmt.Errorf("phone access: invalid certificate")
	}
	certSum := sha256.Sum256(cert.Certificate[0])
	idleCap := clampInt(c.IdleCap, 1, 256, DefaultIdleCap)
	hardCap := clampInt(c.HardCap, 1, MaxHardCap, DefaultHardCap)
	idleS := clampInt(c.IdleS, 30, 600, DefaultIdleS)

	tokens := map[[32]byte]int64{}
	users := map[int64]*userState{}
	n := 0
	for k, u := range c.Users {
		uid, err := strconv.ParseInt(k, 10, 64)
		if err != nil || uid <= 0 || n >= maxUsers {
			continue
		}
		n++
		us := &userState{id: uid, forwards: map[uint32]string{}}
		for fk, svc := range u.Forwards {
			fid, err := strconv.ParseUint(fk, 10, 32)
			if err != nil || fid == 0 || svc == "" || len(us.forwards) >= maxForwardsUser {
				continue
			}
			us.forwards[uint32(fid)] = svc
		}
		if u.RateMbps > 0 {
			us.rate = newRateLimit(int64(u.RateMbps) * 131072)
		}
		for _, h := range u.Tokens {
			b, err := hex.DecodeString(strings.TrimSpace(h))
			if err != nil || len(b) != 32 {
				continue
			}
			var key [32]byte
			copy(key[:], b)
			tokens[key] = uid
		}
		users[uid] = us
	}

	m.mu.Lock()
	restart := m.ln == nil || m.port != c.Port || m.certSum != certSum
	m.mu.Unlock()
	if restart {
		m.stop("")
		ln, err := m.listen(c.Port)
		if err != nil {
			busy := errors.Is(err, syscall.EADDRINUSE)
			msg := "端口打不开"
			if busy {
				msg = "端口已被本机其他程序占用"
			}
			m.setErr(msg)
			st := m.Status()
			st.Busy = busy
			st.Port = c.Port
			return st, fmt.Errorf("phone access: listen :%d: %w", c.Port, err)
		}
		m.mu.Lock()
		m.ln, m.port, m.certSum = ln, c.Port, certSum
		m.tlsCfg = &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
			NextProtos:   []string{ALPN},
		}
		m.lastErr = ""
		m.acceptWG.Add(1)
		m.mu.Unlock()
		go m.acceptLoop(ln)
	}

	m.mu.Lock()
	m.idleCap, m.hardCap, m.idleS = idleCap, hardCap, idleS
	m.tokens = tokens
	// Keep idle lists of users that stay; conns of users / tokens that are
	// gone close now (active streams of a removed user too).
	var drop []*sconn
	for sc := range m.conns {
		if sc.state != stIdle && sc.state != stActive {
			continue
		}
		if uid, ok := tokens[sc.tok]; !ok || uid != sc.uid {
			drop = append(drop, sc)
		}
	}
	for uid, us := range users {
		if old := m.users[uid]; old != nil {
			us.idle = old.idle
			if us.rate != nil && old.rate != nil && old.rate.bps == us.rate.bps {
				us.rate = old.rate // keep the bucket (and active streams on it)
			}
		}
		if us.idle == nil {
			us.idle = list.New()
		}
	}
	m.users = users
	for _, sc := range drop {
		m.closeLocked(sc)
	}
	m.enforceCapsLocked()
	m.mu.Unlock()
	return m.Status(), nil
}

// Status is the current state (reply of SetPhoneAccess).
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := Status{Listening: m.ln != nil, Port: m.port, Error: m.lastErr, Users: len(m.users), Idle: m.all.Len()}
	for sc := range m.conns {
		if sc.state == stActive {
			st.Active++
		}
	}
	if m.ln == nil {
		st.Port = 0
	}
	return st
}

func (m *Manager) setErr(s string) {
	m.mu.Lock()
	m.lastErr = s
	m.mu.Unlock()
}

// stop closes the listener and every connection and waits for the accept
// loop; connection goroutines end right after (their conns are closed).
func (m *Manager) stop(errMsg string) {
	m.mu.Lock()
	ln := m.ln
	m.ln, m.port, m.certSum, m.tlsCfg = nil, 0, [32]byte{}, nil
	for sc := range m.conns {
		m.closeLocked(sc)
	}
	m.users = map[int64]*userState{}
	m.tokens = map[[32]byte]int64{}
	m.bans = map[string]*banEntry{}
	m.lastErr = errMsg
	m.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	m.acceptWG.Wait()
}

// Close turns the module off (agent shutdown / tests).
func (m *Manager) Close() {
	m.cfgMu.Lock()
	defer m.cfgMu.Unlock()
	m.stop("")
}

func (m *Manager) acceptLoop(ln net.Listener) {
	defer m.acceptWG.Done()
	var tempDelay time.Duration
	for {
		c, err := ln.Accept()
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			// EMFILE and friends: back off, never spin.
			if tempDelay == 0 {
				tempDelay = 50 * time.Millisecond
			} else if tempDelay *= 2; tempDelay > time.Second {
				tempDelay = time.Second
			}
			time.Sleep(tempDelay)
			m.mu.Lock()
			stopped := m.ln != ln
			m.mu.Unlock()
			if stopped {
				return
			}
			continue
		}
		tempDelay = 0
		m.handle(c)
	}
}

func remoteIP(c net.Conn) string {
	if a, ok := c.RemoteAddr().(*net.TCPAddr); ok {
		return a.IP.String()
	}
	h, _, _ := net.SplitHostPort(c.RemoteAddr().String())
	return h
}

// handle admits one accepted conn (ban + handshake slot) and starts its
// goroutine; refused conns are closed without a byte.
func (m *Manager) handle(c net.Conn) {
	ip := remoteIP(c)
	m.mu.Lock()
	if m.bannedLocked(ip) || m.tlsCfg == nil {
		m.mu.Unlock()
		_ = c.Close()
		return
	}
	select {
	case m.hsSlots <- struct{}{}:
	default:
		m.mu.Unlock()
		_ = c.Close()
		return
	}
	sc := &sconn{raw: c, ip: ip, state: stHandshake}
	sc.tc = tls.Server(c, m.tlsCfg)
	m.conns[sc] = struct{}{}
	m.mu.Unlock()
	go m.serve(sc)
}

func (m *Manager) bannedLocked(ip string) bool {
	b := m.bans[ip]
	return b != nil && m.now().Before(b.until)
}

func (m *Manager) failLocked(ip string) {
	m.authFails.Add(1)
	now := m.now()
	b := m.bans[ip]
	if b == nil {
		if len(m.bans) >= banMaxIPs {
			for k, v := range m.bans {
				if now.After(v.until) && now.Sub(v.first) > banWindow {
					delete(m.bans, k)
				}
			}
			if len(m.bans) >= banMaxIPs {
				return
			}
		}
		b = &banEntry{first: now}
		m.bans[ip] = b
	}
	if now.Sub(b.first) > banWindow {
		b.first, b.n = now, 0
	}
	b.n++
	if b.n >= banFails {
		b.until = now.Add(banFor)
		b.first, b.n = now, 0
	}
}

func (m *Manager) serve(sc *sconn) {
	ok := m.handshake(sc)
	<-m.hsSlots
	if !ok {
		return
	}
	// Idle: wait for a stream header (no keepalive; the client recycles).
	m.mu.Lock()
	idleS := m.idleS
	m.mu.Unlock()
	_ = sc.raw.SetReadDeadline(time.Now().Add(time.Duration(idleS) * time.Second))
	var hdr [5]byte
	if _, err := io.ReadFull(sc.tc, hdr[:]); err != nil || hdr[0] != StreamOpen {
		m.close(sc)
		return
	}
	_ = sc.raw.SetReadDeadline(time.Time{})
	fid := binary.BigEndian.Uint32(hdr[1:])

	m.mu.Lock()
	if sc.state != stIdle {
		m.mu.Unlock()
		m.close(sc)
		return
	}
	m.unlinkIdleLocked(sc)
	us := m.users[sc.uid]
	svc := ""
	if us != nil {
		svc = us.forwards[fid]
	}
	if svc == "" || !inject.Has(svc) {
		m.mu.Unlock()
		m.refused.Add(1)
		m.close(sc)
		return
	}
	sc.state = stActive
	rate := us.rate
	m.mu.Unlock()

	if _, err := sc.tc.Write([]byte{StreamAck}); err != nil {
		m.close(sc)
		return
	}
	sconnOut := &streamConn{Conn: sc.tc, m: m, sc: sc, local: inject.Addr(svc), rate: rate}
	if !inject.Inject(svc, sconnOut) {
		m.refused.Add(1)
		m.close(sc)
		return
	}
	m.streams.Add(1)
}

// handshake: TLS + Magic | len | token → AuthOK. false = closed.
func (m *Manager) handshake(sc *sconn) bool {
	_ = sc.raw.SetDeadline(time.Now().Add(HandshakeTimeout))
	fail := func() bool {
		m.mu.Lock()
		if sc.state == stHandshake { // not closed by us (stop / caps)
			m.failLocked(sc.ip)
		}
		m.closeLocked(sc)
		m.mu.Unlock()
		return false
	}
	if err := sc.tc.Handshake(); err != nil {
		return fail()
	}
	var head [5]byte
	if _, err := io.ReadFull(sc.tc, head[:]); err != nil || string(head[:4]) != Magic {
		return fail()
	}
	n := int(head[4])
	if n == 0 || n > MaxTokenLen {
		return fail()
	}
	tok := make([]byte, n)
	if _, err := io.ReadFull(sc.tc, tok); err != nil {
		return fail()
	}
	sum := sha256.Sum256(tok)
	m.mu.Lock()
	uid, ok := m.lookupLocked(sum)
	if !ok || m.users[uid] == nil {
		m.mu.Unlock()
		return fail()
	}
	if sc.state != stHandshake {
		m.mu.Unlock()
		m.close(sc)
		return false
	}
	sc.uid, sc.tok, sc.state = uid, sum, stIdle
	us := m.users[uid]
	sc.userEl = us.idle.PushBack(sc)
	sc.allEl = m.all.PushBack(sc)
	m.enforceCapsLocked()
	alive := sc.state == stIdle
	m.mu.Unlock()
	if !alive {
		return false
	}
	_ = sc.raw.SetDeadline(time.Time{})
	if _, err := sc.tc.Write([]byte{AuthOK}); err != nil {
		m.close(sc)
		return false
	}
	return true
}

// lookupLocked compares in constant time per token (a handful per agent).
func (m *Manager) lookupLocked(sum [32]byte) (int64, bool) {
	var found int64
	for k, uid := range m.tokens {
		if subtle.ConstantTimeCompare(k[:], sum[:]) == 1 {
			found = uid
		}
	}
	return found, found > 0
}

// enforceCapsLocked closes the oldest idle conns over the per-user and the
// per-entry caps.
func (m *Manager) enforceCapsLocked() {
	for _, us := range m.users {
		for us.idle != nil && us.idle.Len() > m.idleCap {
			m.closeLocked(us.idle.Front().Value.(*sconn))
		}
	}
	for m.all.Len() > m.hardCap {
		m.closeLocked(m.all.Front().Value.(*sconn))
	}
}

func (m *Manager) unlinkIdleLocked(sc *sconn) {
	if sc.userEl != nil {
		if us := m.users[sc.uid]; us != nil && us.idle != nil {
			us.idle.Remove(sc.userEl)
		}
		sc.userEl = nil
	}
	if sc.allEl != nil {
		m.all.Remove(sc.allEl)
		sc.allEl = nil
	}
}

func (m *Manager) closeLocked(sc *sconn) {
	if sc.state == stClosed {
		return
	}
	m.unlinkIdleLocked(sc)
	sc.state = stClosed
	delete(m.conns, sc)
	_ = sc.raw.Close()
}

func (m *Manager) close(sc *sconn) {
	m.mu.Lock()
	m.closeLocked(sc)
	m.mu.Unlock()
}

// Counters for diagnostics / tests.
func (m *Manager) Counters() (streams, refused, authFails int64) {
	return m.streams.Load(), m.refused.Load(), m.authFails.Load()
}

// IdleByUser: idle conns per user (tests / status).
func (m *Manager) IdleByUser() map[int64]int {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[int64]int{}
	ids := make([]int64, 0, len(m.users))
	for id := range m.users {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if n := m.users[id].idle.Len(); n > 0 {
			out[id] = n
		}
	}
	return out
}

// streamConn is the conn handed to the forward's service: the phone's real
// address, the service's own listen address, the user's 速率 (tc nodes).
type streamConn struct {
	net.Conn
	m     *Manager
	sc    *sconn
	local net.Addr
	rate  *rateLimit
	once  sync.Once
}

func (c *streamConn) LocalAddr() net.Addr {
	if c.local != nil {
		return c.local
	}
	return c.Conn.LocalAddr()
}

func (c *streamConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if n > 0 && c.rate != nil {
		c.rate.waitUp(n)
	}
	return n, err
}

func (c *streamConn) Write(b []byte) (int, error) {
	if c.rate == nil {
		return c.Conn.Write(b)
	}
	written := 0
	for written < len(b) {
		chunk := len(b) - written
		if chunk > rateChunk {
			chunk = rateChunk
		}
		c.rate.waitDown(chunk)
		n, err := c.Conn.Write(b[written : written+chunk])
		written += n
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

func (c *streamConn) Close() error {
	c.once.Do(func() { c.m.close(c.sc) })
	return nil
}

func clampInt(v, lo, hi, def int) int {
	if v <= 0 {
		return def
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
