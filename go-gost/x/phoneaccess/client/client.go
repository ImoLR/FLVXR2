// Package client is the reference implementation of the phone side of plan
// 396 (手机本地 for FLVX forwards): per forward a 127.0.0.1 listener, per
// entry one warm pool of authenticated FPA1 connections (package
// phoneaccess). The App (LocalForwards / LocalPool, Java) follows the same
// rules; the lab phone simulator (cmd/phonesim) runs this package.
//
// Rules (plan 396):
//   - A stream takes the youngest idle pooled conn of the forward's entry,
//     writes the stream header + the client's bytes at once (0 RTT) and
//     waits for the server's ack; no ack within the ack timeout (or EOF) =
//     dead conn → the stream is replayed on a direct dial.
//   - No pooled conn (miss), 转发预热 off, or the entry has no phone-access
//     port → direct TCP to entry:forward port = exactly today's path.
//   - Pool size (plan 264, phone values pushed by the panel): want =
//     clamp(max(floor, ⌈1.5 × peak5s_1h⌉ + 2), floor, ceil), +2 per burst
//     miss, −1 per 15 min without miss; ≤ maxDials in flight (1 after a
//     failure). A pool wakes on a stream and sleeps (0 conns, no timer) after
//     idleSleep without streams or on Sleep() (screen off); NetworkChanged()
//     flushes and rebuilds awake pools. Pooled conns are recycled at
//     ageMin…ageMax; nothing is sent while idle (no keepalive, no probe).
//   - UDP: 127.0.0.1:port ↔ entry:forward port directly (no pool).
package client

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/go-gost/x/phoneaccess"
)

// Plan is what the panel gives a device (POST /api/v1/phone-local/plan; the
// App gets it over the bridge as setLocalPlan).
type Plan struct {
	V         int       `json:"v"`
	Enabled   bool      `json:"enabled"`
	UpdatedAt int64     `json:"updatedAt"`
	Token     string    `json:"token"`
	Params    Params    `json:"params"`
	Entries   []Entry   `json:"entries"`
	Forwards  []Forward `json:"forwards"`
	Reserved  []int     `json:"reserved"`
}

type Params struct {
	Floor      int `json:"floor"`
	Ceil       int `json:"ceil"`
	IdleSleepS int `json:"idleSleepS"`
	AgeMinS    int `json:"ageMinS"`
	AgeMaxS    int `json:"ageMaxS"`
	MaxDials   int `json:"maxDials"`
}

type Entry struct {
	NodeID int64  `json:"nodeId"`
	Name   string `json:"name"`
	Host   string `json:"host"` // IP literal (never resolved)
	Port   int    `json:"port"` // phone-access port (0 = none → direct only)
	Pin    string `json:"pin"`
}

type Forward struct {
	ForwardID int64  `json:"forwardId"`
	Name      string `json:"name"`
	NodeID    int64  `json:"nodeId"`
	EntryPort int    `json:"entryPort"`
	LocalPort int    `json:"localPort"`
	Remapped  bool   `json:"remapped"`
	UDP       bool   `json:"udp"`
}

// Options of a client (tests replace the dialer / clock).
type Options struct {
	ListenHost string // default 127.0.0.1
	Warm       bool   // the device switch 「转发预热」
	Dial       func(ctx context.Context, network, addr string) (net.Conn, error)
	Now        func() time.Time
	Tick       time.Duration // default 5 s
}

const (
	shrinkEvery    = 15 * time.Minute
	growPerMiss    = 2
	peakSlotLen    = 5 * time.Minute
	peakSlots      = 12
	dialTimeout    = 5 * time.Second
	authTimeout    = 10 * time.Second
	maxReplay      = 64 << 10
	ackMin         = 800 * time.Millisecond
	ackMax         = 3 * time.Second
	ackDefault     = 1500 * time.Millisecond
	maxBackoff     = time.Minute
	udpIdle        = 60 * time.Second
	udpMaxSessions = 256
)

// Client runs the listeners and pools of one plan.
type Client struct {
	opts     Options
	mu       sync.Mutex
	plan     Plan
	p        Params
	warm     bool
	pools    map[int64]*entryPool
	fwds     map[int64]*fwdRun
	tickStop chan struct{}
	active   map[*stream]struct{}
	closed   bool
	wg       sync.WaitGroup
}

type fwdRun struct {
	f       Forward
	ln      net.Listener
	udp     *udpRelay
	stats   fwdStats
	busy    bool
	reason  string
	streams int64
}

// New returns an idle client; Apply starts it.
func New(o Options) *Client {
	if o.ListenHost == "" {
		o.ListenHost = "127.0.0.1"
	}
	if o.Dial == nil {
		d := &net.Dialer{}
		o.Dial = d.DialContext
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Tick <= 0 {
		o.Tick = 5 * time.Second
	}
	return &Client{opts: o, warm: o.Warm, pools: map[int64]*entryPool{}, fwds: map[int64]*fwdRun{}, active: map[*stream]struct{}{}}
}

func normParams(p Params) Params {
	clamp := func(v, lo, hi, def int) int {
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
	p.Floor = clamp(p.Floor, 1, 16, 2)
	p.Ceil = clamp(p.Ceil, p.Floor, 32, 8)
	p.IdleSleepS = clamp(p.IdleSleepS, 30, 7200, 300)
	p.AgeMinS = clamp(p.AgeMinS, 20, 600, int(phoneaccess.ClientAgeMin/time.Second))
	p.AgeMaxS = clamp(p.AgeMaxS, p.AgeMinS, 900, int(phoneaccess.ClientAgeMax/time.Second))
	p.MaxDials = clamp(p.MaxDials, 1, 8, 4)
	return p
}

// Apply (re)configures the client: listeners of unchanged forwards stay,
// pools of changed entries are flushed. A disabled / empty plan stops all.
func (c *Client) Apply(plan Plan) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if !plan.Enabled {
		plan.Forwards = nil
	}
	c.plan, c.p = plan, normParams(plan.Params)
	entries := map[int64]Entry{}
	for _, e := range plan.Entries {
		entries[e.NodeID] = e
	}
	// Pools: drop entries that are gone or changed.
	for id, p := range c.pools {
		if e, ok := entries[id]; !ok || e != p.e {
			p.flushLocked()
			delete(c.pools, id)
		}
	}
	for id, e := range entries {
		if c.pools[id] == nil {
			c.pools[id] = &entryPool{c: c, e: e, size: c.p.Floor, sleeping: true}
		}
	}
	for _, p := range c.pools {
		if p.size < c.p.Floor {
			p.size = c.p.Floor
		}
		if p.size > c.p.Ceil {
			p.size = c.p.Ceil
		}
	}
	// Listeners.
	keep := map[int64]Forward{}
	reserved := map[int]bool{}
	for _, r := range plan.Reserved {
		reserved[r] = true
	}
	for _, f := range plan.Forwards {
		if f.ForwardID > 0 && f.LocalPort > 0 && f.LocalPort <= 65535 && !reserved[f.LocalPort] {
			keep[f.ForwardID] = f
		}
	}
	var closing []*fwdRun
	for id, r := range c.fwds {
		if f, ok := keep[id]; !ok || f.LocalPort != r.f.LocalPort || f.UDP != r.f.UDP {
			closing = append(closing, r)
			delete(c.fwds, id)
		} else {
			r.f = f // name / entry / port changes apply to the next stream
		}
	}
	var opening []*fwdRun
	for id, f := range keep {
		if c.fwds[id] == nil {
			r := &fwdRun{f: f}
			c.fwds[id] = r
			opening = append(opening, r)
		}
	}
	c.mu.Unlock()
	for _, r := range closing {
		r.close()
	}
	for _, r := range opening {
		c.bind(r)
	}
}

// SetWarm is the device switch 「转发预热」: off = every stream direct.
func (c *Client) SetWarm(on bool) {
	c.mu.Lock()
	c.warm = on
	if !on {
		for _, p := range c.pools {
			p.flushLocked()
			p.sleeping = true
		}
	}
	c.mu.Unlock()
}

// Sleep (screen off): every pool to 0, no timer.
func (c *Client) Sleep() {
	c.mu.Lock()
	for _, p := range c.pools {
		p.flushLocked()
		p.sleeping = true
	}
	c.stopTickLocked()
	c.mu.Unlock()
}

// Wake (screen on): pools used within the idle-sleep time wake again.
func (c *Client) Wake() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.warm {
		return
	}
	now := c.opts.Now()
	for _, p := range c.pools {
		if p.e.Port > 0 && !p.lastStream.IsZero() && now.Sub(p.lastStream) < time.Duration(c.p.IdleSleepS)*time.Second {
			p.sleeping = false
			p.want = p.size
			p.refillLocked()
		}
	}
	c.ensureTickLocked()
}

// NetworkChanged (Wi-Fi ↔ cellular): flush, forget the old network's cold
// readings, rebuild the awake pools.
func (c *Client) NetworkChanged() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, p := range c.pools {
		awake := !p.sleeping
		p.flushLocked()
		p.cold = coldRing{}
		p.dialFails, p.nextDialAt, p.lastErr = 0, time.Time{}, ""
		if awake && c.warm && p.e.Port > 0 {
			p.sleeping = false
			p.want = p.size
			p.refillLocked()
		}
	}
}

// Close stops everything.
func (c *Client) Close() {
	c.mu.Lock()
	c.closed = true
	for _, p := range c.pools {
		p.flushLocked()
	}
	c.stopTickLocked()
	runs := make([]*fwdRun, 0, len(c.fwds))
	for _, r := range c.fwds {
		runs = append(runs, r)
	}
	c.fwds = map[int64]*fwdRun{}
	streams := make([]*stream, 0, len(c.active))
	for st := range c.active {
		streams = append(streams, st)
	}
	c.mu.Unlock()
	for _, r := range runs {
		r.close()
	}
	for _, st := range streams {
		st.closeAll()
	}
	c.wg.Wait()
}

func (r *fwdRun) close() {
	if r.ln != nil {
		_ = r.ln.Close()
	}
	if r.udp != nil {
		r.udp.close()
	}
}

// bind opens the forward's local listeners; a port another app holds →
// busy (the panel then gives another port).
func (c *Client) bind(r *fwdRun) {
	addr := net.JoinHostPort(c.opts.ListenHost, strconv.Itoa(r.f.LocalPort))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		c.mu.Lock()
		r.busy = isAddrInUse(err)
		r.reason = "端口被占用"
		if !r.busy {
			r.reason = "端口打不开"
		}
		c.mu.Unlock()
		return
	}
	var u *udpRelay
	if r.f.UDP {
		u, _ = c.newUDPRelay(r, addr) // UDP busy: TCP still works
	}
	c.mu.Lock()
	if c.closed || c.fwds[r.f.ForwardID] != r {
		c.mu.Unlock()
		_ = ln.Close()
		if u != nil {
			u.close()
		}
		return
	}
	r.ln, r.udp, r.busy, r.reason = ln, u, false, ""
	c.mu.Unlock()
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		for {
			lc, err := ln.Accept()
			if err != nil {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					continue
				}
				return
			}
			go c.stream(r, lc)
		}
	}()
}

func isAddrInUse(err error) bool {
	var se interface{ Error() string }
	if errors.As(err, &se) {
		s := se.Error()
		return contains(s, "address already in use") || contains(s, "Only one usage")
	}
	return false
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

// ---- state -----------------------------------------------------------------

// EntryState / ForwardState are getState().local of the App.
type EntryState struct {
	NodeID    int64   `json:"nodeId"`
	Name      string  `json:"name"`
	Connected bool    `json:"connected"` // ≥ 1 pooled conn now, or the last dial worked
	Pool      int     `json:"pool"`
	Dialing   int     `json:"dialing"`
	Want      int     `json:"want"`
	Sleep     bool    `json:"sleep"`
	ColdMs    float64 `json:"coldMs,omitempty"`
	LastError string  `json:"lastError,omitempty"`
}

type ForwardState struct {
	ForwardID int64      `json:"forwardId"`
	LocalPort int        `json:"localPort"`
	State     string     `json:"state"` // ready | failed | off
	Busy      bool       `json:"busy,omitempty"`
	Reason    string     `json:"reason,omitempty"`
	Streams   int64      `json:"streams"`
	WarmStats *WarmStats `json:"warmStats,omitempty"`
}

type State struct {
	On       bool           `json:"on"`
	Running  bool           `json:"running"`
	Entries  []EntryState   `json:"entries"`
	Forwards []ForwardState `json:"forwards"`
}

// State snapshot (stats of the last hour).
func (c *Client) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.opts.Now()
	st := State{On: c.warm, Running: len(c.fwds) > 0, Entries: []EntryState{}, Forwards: []ForwardState{}}
	for _, e := range c.plan.Entries {
		p := c.pools[e.NodeID]
		if p == nil {
			continue
		}
		cold, _ := p.cold.median(now)
		st.Entries = append(st.Entries, EntryState{NodeID: e.NodeID, Name: e.Name, Connected: len(p.idle) > 0 || p.okAt.After(p.errAt),
			Pool: len(p.idle), Dialing: p.dialing, Want: p.want, Sleep: p.sleeping, ColdMs: math.Round(cold*10) / 10, LastError: p.lastErr})
	}
	for _, f := range c.plan.Forwards {
		r := c.fwds[f.ForwardID]
		if r == nil {
			continue
		}
		fs := ForwardState{ForwardID: f.ForwardID, LocalPort: f.LocalPort, State: "ready", Busy: r.busy, Reason: r.reason, Streams: r.streams}
		if r.ln == nil {
			fs.State = "failed"
		}
		if p := c.pools[r.f.NodeID]; p != nil && p.e.Port > 0 && c.warm {
			ws := r.stats.sum(now)
			ws.Size = len(p.idle)
			ws.ColdMs, ws.ColdN = p.cold.median(now)
			ws.ColdMs = math.Round(ws.ColdMs*10) / 10
			fs.WarmStats = &ws
		}
		st.Forwards = append(st.Forwards, fs)
	}
	return st
}

// ---- ticker ------------------------------------------------------------------

func (c *Client) ensureTickLocked() {
	if c.tickStop != nil || c.closed {
		return
	}
	stop := make(chan struct{})
	c.tickStop = stop
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		t := time.NewTicker(c.opts.Tick)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if !c.tick() {
					return
				}
			}
		}
	}()
}

func (c *Client) stopTickLocked() {
	if c.tickStop != nil {
		close(c.tickStop)
		c.tickStop = nil
	}
}

// tick runs every 5 s while some pool is awake; false = all asleep (the
// ticker goroutine ends: no wakeups while asleep).
func (c *Client) tick() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.opts.Now()
	awake := false
	for _, p := range c.pools {
		if p.sleeping {
			p.tickN = 0
			continue
		}
		p.adaptLocked(now)
		if now.Sub(p.lastStream) >= time.Duration(c.p.IdleSleepS)*time.Second {
			p.flushLocked()
			p.sleeping = true
			continue
		}
		awake = true
		// Recycle aged conns (no keepalive: a fresh one replaces it).
		kept := p.idle[:0]
		for _, pc := range p.idle {
			if now.After(pc.expire) {
				pc.closeIdle()
				continue
			}
			kept = append(kept, pc)
		}
		p.idle = kept
		p.want = p.size
		p.refillLocked()
	}
	if !awake {
		c.tickStop = nil
		return false
	}
	return true
}

// ---- helpers -----------------------------------------------------------------

func (c *Client) ackTimeout(p *entryPool) time.Duration {
	m, n := p.cold.median(c.opts.Now())
	if n == 0 {
		return ackDefault
	}
	d := time.Duration(3 * m * float64(time.Millisecond))
	if d < ackMin {
		d = ackMin
	}
	if d > ackMax {
		d = ackMax
	}
	return d
}

func streamHeader(fid int64) []byte {
	var h [5]byte
	h[0] = phoneaccess.StreamOpen
	binary.BigEndian.PutUint32(h[1:], uint32(fid))
	return h[:]
}

func authFrame(token string) []byte {
	b := make([]byte, 0, 5+len(token))
	b = append(b, phoneaccess.Magic...)
	b = append(b, byte(len(token)))
	return append(b, token...)
}

// dialFPA1: TCP (timed: the cold sample) + TLS (pinned) + auth.
func (c *Client) dialFPA1(ctx context.Context, e Entry, token string) (*tls.Conn, time.Duration, error) {
	t0 := c.opts.Now()
	dctx, cancel := context.WithTimeout(ctx, dialTimeout)
	raw, err := c.opts.Dial(dctx, "tcp", net.JoinHostPort(e.Host, strconv.Itoa(e.Port)))
	cancel()
	if err != nil {
		return nil, 0, fmt.Errorf("连不上入口: %w", err)
	}
	connect := c.opts.Now().Sub(t0)
	_ = raw.SetDeadline(time.Now().Add(authTimeout))
	tc := tls.Client(raw, phoneaccess.PinnedTLS(e.Pin))
	if err := tc.Handshake(); err != nil {
		_ = raw.Close()
		return nil, connect, fmt.Errorf("TLS 失败: %w", err)
	}
	if len(token) == 0 || len(token) > phoneaccess.MaxTokenLen {
		_ = raw.Close()
		return nil, connect, errors.New("没有设备凭证")
	}
	if _, err := tc.Write(authFrame(token)); err != nil {
		_ = raw.Close()
		return nil, connect, err
	}
	var b [1]byte
	if _, err := io.ReadFull(tc, b[:]); err != nil || b[0] != phoneaccess.AuthOK {
		_ = raw.Close()
		return nil, connect, errors.New("认证失败")
	}
	_ = raw.SetDeadline(time.Time{})
	return tc, connect, nil
}

func randAge(p Params) time.Duration {
	lo, hi := p.AgeMinS, p.AgeMaxS
	if hi <= lo {
		return time.Duration(lo) * time.Second
	}
	return time.Duration(lo)*time.Second + time.Duration(rand.Int63n(int64(hi-lo)*int64(time.Second)))
}
