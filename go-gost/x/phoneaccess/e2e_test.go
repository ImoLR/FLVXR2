package phoneaccess_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-gost/core/handler"
	"github.com/go-gost/core/listener"
	"github.com/go-gost/core/metadata"
	"github.com/go-gost/core/service"
	tcpl "github.com/go-gost/x/listener/tcp"
	xlogger "github.com/go-gost/x/logger"
	"github.com/go-gost/x/phoneaccess"
	"github.com/go-gost/x/phoneaccess/client"
	xservice "github.com/go-gost/x/service"
)

func selfSigned(t testing.TB) (certPEM, keyPEM, pin string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "x"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kd, _ := x509.MarshalECPrivateKey(key)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd})), phoneaccess.CertPin(der)
}

func freePort(t testing.TB) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return p
}

// echoHandler stands in for the forward's tcp handler: it records the client
// address the service saw and echoes.
type echoHandler struct {
	mu    sync.Mutex
	addrs []string
}

func (h *echoHandler) Init(metadata.Metadata) error { return nil }
func (h *echoHandler) Handle(ctx context.Context, c net.Conn, _ ...handler.HandleOption) error {
	h.mu.Lock()
	h.addrs = append(h.addrs, c.RemoteAddr().String())
	h.mu.Unlock()
	defer c.Close()
	_, err := io.Copy(c, c)
	return err
}

type forward struct {
	svc  service.Service
	port int
	h    *echoHandler
}

func startForward(t testing.TB, name string) *forward {
	t.Helper()
	port := freePort(t)
	log := xlogger.NewLogger(xlogger.LevelOption("error"), xlogger.OutputOption(io.Discard))
	ln := tcpl.NewListener(listener.AddrOption("127.0.0.1:"+strconv.Itoa(port)), listener.ServiceOption(name), listener.LoggerOption(log))
	if err := ln.Init(nil); err != nil {
		t.Fatal(err)
	}
	h := &echoHandler{}
	s := xservice.NewService(name, ln, h, xservice.LoggerOption(log))
	go s.Serve()
	return &forward{svc: s, port: port, h: h}
}

func roundTrip(t testing.TB, addr string, msg []byte) time.Duration {
	t.Helper()
	t0 := time.Now()
	c, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.Write(msg); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(msg))
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(got, msg) {
		t.Fatal("echo mismatch")
	}
	return time.Since(t0)
}

type lab struct {
	m     *phoneaccess.Manager
	fwd   *forward
	paP   int
	cert  string
	key   string
	pin   string
	token string
	cfg   phoneaccess.Config
}

func newLab(t testing.TB) *lab {
	t.Helper()
	l := &lab{m: phoneaccess.New(), fwd: startForward(t, "9_5_0_tcp"), paP: freePort(t), token: "tok-device-1"}
	l.cert, l.key, l.pin = selfSigned(t)
	l.cfg = phoneaccess.Config{Port: l.paP, Cert: l.cert, Key: l.key, IdleCap: 4,
		Users: map[string]phoneaccess.User{"5": {Tokens: []string{phoneaccess.TokenHash(l.token)}, Forwards: map[string]string{"9": "9_5_0_tcp"}}}}
	if st, err := l.m.SetConfig(l.cfg); err != nil || !st.Listening {
		t.Fatalf("SetConfig: %+v %v", st, err)
	}
	t.Cleanup(func() { l.m.Close(); l.fwd.svc.Close() })
	return l
}

func (l *lab) plan(local int) client.Plan {
	return client.Plan{V: 1, Enabled: true, UpdatedAt: 1, Token: l.token,
		Params:   client.Params{Floor: 2, Ceil: 8, IdleSleepS: 300},
		Entries:  []client.Entry{{NodeID: 3, Name: "lab", Host: "127.0.0.1", Port: l.paP, Pin: l.pin}},
		Forwards: []client.Forward{{ForwardID: 9, NodeID: 3, EntryPort: l.fwd.port, LocalPort: local}}}
}

func waitFor(t testing.TB, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

func TestPhoneStreamReachesForwardService(t *testing.T) {
	l := newLab(t)
	local := freePort(t)
	c := client.New(client.Options{Warm: true})
	defer c.Close()
	c.Apply(l.plan(local))
	addr := "127.0.0.1:" + strconv.Itoa(local)

	// First stream wakes the pool (direct), then pooled conns are ready.
	roundTrip(t, addr, []byte("wake"))
	waitFor(t, "pool filled", func() bool { return c.State().Entries[0].Pool >= 2 })
	if idle := l.m.IdleByUser()[5]; idle < 2 {
		t.Fatalf("server idle for user 5 = %d", idle)
	}
	// Idle pooled conns are not service conns.
	if n := l.fwd.svc.(interface{ CurrentConns() int }).CurrentConns(); n != 0 {
		t.Fatalf("idle pool counted as %d service conns", n)
	}
	for i := 0; i < 5; i++ {
		waitFor(t, "pool refilled", func() bool { return c.State().Entries[0].Pool >= 2 })
		roundTrip(t, addr, []byte(strings.Repeat("p", 1000+i)))
	}
	st := c.State().Forwards[0]
	if st.WarmStats == nil || st.WarmStats.WarmN != 5 || st.WarmStats.MissN != 0 || st.WarmStats.DeadN != 0 {
		t.Fatalf("warm stats %+v", st.WarmStats)
	}
	streams, refused, fails := l.m.Counters()
	if streams < 4 || refused != 0 || fails != 0 {
		t.Fatalf("server counters %d %d %d", streams, refused, fails)
	}
	// Finished streams leave phoneaccess's books (the service closed them).
	waitFor(t, "active streams released", func() bool { return l.m.Status().Active == 0 })
	// The service saw the phone's address (the TCP peer of the phone-access
	// conn — here loopback), never the phone-access listener itself.
	l.fwd.h.mu.Lock()
	for _, a := range l.fwd.h.addrs {
		if !strings.HasPrefix(a, "127.0.0.1:") {
			t.Fatalf("service saw %s", a)
		}
	}
	l.fwd.h.mu.Unlock()
}

func TestUnknownTokenClosedWithoutBanner(t *testing.T) {
	l := newLab(t)
	for i := 0; i < 9; i++ {
		raw, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(l.paP))
		if err != nil {
			if i >= 8 {
				break // banned at accept
			}
			t.Fatal(err)
		}
		tc := tls.Client(raw, phoneaccess.PinnedTLS(l.pin))
		tc.SetDeadline(time.Now().Add(3 * time.Second))
		if err := tc.Handshake(); err != nil {
			raw.Close()
			if i >= 8 {
				break
			}
			t.Fatalf("handshake %d: %v", i, err)
		}
		tc.Write(append([]byte(phoneaccess.Magic), append([]byte{3}, "bad"...)...))
		b := make([]byte, 1)
		n, _ := tc.Read(b)
		if n != 0 {
			t.Fatalf("server wrote %d bytes to a bad token", n)
		}
		raw.Close()
	}
	_, _, fails := l.m.Counters()
	if fails < 8 {
		t.Fatalf("auth fails %d", fails)
	}
	// Banned now: a TLS handshake from this IP never completes.
	raw, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(l.paP))
	if err == nil {
		tc := tls.Client(raw, phoneaccess.PinnedTLS(l.pin))
		tc.SetDeadline(time.Now().Add(2 * time.Second))
		if tc.Handshake() == nil {
			t.Fatal("banned IP completed a handshake")
		}
		raw.Close()
	}
}

func TestForeignForwardRefused(t *testing.T) {
	l := newLab(t)
	other := startForward(t, "10_6_0_tcp")
	defer other.svc.Close()
	local := freePort(t)
	c := client.New(client.Options{Warm: true})
	defer c.Close()
	p := l.plan(local)
	p.Forwards[0].ForwardID = 10 // user 5 asks for user 6's forward
	p.Forwards[0].EntryPort = 1  // and its direct fallback goes nowhere
	c.Apply(p)
	addr := "127.0.0.1:" + strconv.Itoa(local)
	conn, _ := net.Dial("tcp", addr) // wake (direct to :1 fails → closed)
	if conn != nil {
		conn.Close()
	}
	waitFor(t, "pool filled", func() bool { return c.State().Entries[0].Pool >= 2 })
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(6 * time.Second))
	conn.Write([]byte("hi"))
	b := make([]byte, 2)
	if n, _ := io.ReadFull(conn, b); n != 0 {
		t.Fatal("foreign forward answered")
	}
	conn.Close()
	waitFor(t, "refused counted", func() bool { _, r, _ := l.m.Counters(); return r >= 1 })
	if n := len(other.h.addrs); n != 0 {
		t.Fatalf("other user's forward got %d conns", n)
	}
}

// blackhole: once armed, writes vanish and reads block (a NAT that dropped
// the mapping) — the stream must replay on a direct dial.
type blackhole struct {
	net.Conn
	armed *atomic.Bool
}

func (b *blackhole) Write(p []byte) (int, error) {
	if b.armed.Load() {
		return len(p), nil
	}
	return b.Conn.Write(p)
}

func TestDeadPooledConnReplaysDirect(t *testing.T) {
	l := newLab(t)
	local := freePort(t)
	var armed atomic.Bool
	paAddr := "127.0.0.1:" + strconv.Itoa(l.paP)
	d := &net.Dialer{}
	c := client.New(client.Options{Warm: true, Dial: func(ctx context.Context, n, a string) (net.Conn, error) {
		conn, err := d.DialContext(ctx, n, a)
		if err != nil || a != paAddr {
			return conn, err
		}
		return &blackhole{Conn: conn, armed: &armed}, nil
	}})
	defer c.Close()
	c.Apply(l.plan(local))
	addr := "127.0.0.1:" + strconv.Itoa(local)
	roundTrip(t, addr, []byte("wake"))
	waitFor(t, "pool filled", func() bool { return c.State().Entries[0].Pool >= 2 })
	armed.Store(true)
	took := roundTrip(t, addr, []byte("after-nat-drop"))
	ws := c.State().Forwards[0].WarmStats
	if ws.DeadN != 1 {
		t.Fatalf("deadN = %d (%+v)", ws.DeadN, ws)
	}
	if took < 700*time.Millisecond || took > 4*time.Second {
		t.Fatalf("dead conn cost %v (ack timeout window)", took)
	}
}

func TestSwitchOffClosesEverything(t *testing.T) {
	before := runtime.NumGoroutine()
	l := newLab(t)
	local := freePort(t)
	c := client.New(client.Options{Warm: true})
	c.Apply(l.plan(local))
	addr := "127.0.0.1:" + strconv.Itoa(local)
	roundTrip(t, addr, []byte("wake"))
	waitFor(t, "pool filled", func() bool { return c.State().Entries[0].Pool >= 2 })
	st, err := l.m.SetConfig(phoneaccess.Config{})
	if err != nil || st.Listening || st.Idle != 0 {
		t.Fatalf("off: %+v %v", st, err)
	}
	if l.m.Active() {
		t.Fatal("still active")
	}
	// The phone's pooled conns see the close and drop out.
	waitFor(t, "client pool drained", func() bool { return c.State().Entries[0].Pool == 0 })
	c.Close()
	if _, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(l.paP), time.Second); err == nil {
		t.Fatal("phone-access port still open")
	}
	l.fwd.svc.Close()
	waitFor(t, "goroutines back", func() bool { return runtime.NumGoroutine() <= before+2 })
}

func TestIdleCapPerUser(t *testing.T) {
	l := newLab(t) // idleCap 4
	local := freePort(t)
	c := client.New(client.Options{Warm: true})
	defer c.Close()
	p := l.plan(local)
	p.Params = client.Params{Floor: 8, Ceil: 8, IdleSleepS: 300}
	c.Apply(p)
	roundTrip(t, "127.0.0.1:"+strconv.Itoa(local), []byte("wake"))
	time.Sleep(1500 * time.Millisecond)
	if n := l.m.IdleByUser()[5]; n > 4 {
		t.Fatalf("user idle %d > cap 4", n)
	}
}

func TestRateLimitPerUser(t *testing.T) {
	l := newLab(t)
	cfg := l.cfg
	u := cfg.Users["5"]
	u.RateMbps = 1 // 131072 B/s, burst 64 KiB
	cfg.Users = map[string]phoneaccess.User{"5": u}
	if _, err := l.m.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	local := freePort(t)
	c := client.New(client.Options{Warm: true})
	defer c.Close()
	c.Apply(l.plan(local))
	addr := "127.0.0.1:" + strconv.Itoa(local)
	roundTrip(t, addr, []byte("wake"))
	waitFor(t, "pool filled", func() bool { return c.State().Entries[0].Pool >= 1 })
	took := roundTrip(t, addr, bytes.Repeat([]byte("r"), 320<<10))
	// 320 KiB up and down at 128 KiB/s with a 64 KiB burst ≥ ~1.9 s.
	if took < 1500*time.Millisecond {
		t.Fatalf("320 KiB echoed in %v: no rate limit", took)
	}
}

func TestSleepAndNetworkChange(t *testing.T) {
	l := newLab(t)
	local := freePort(t)
	c := client.New(client.Options{Warm: true})
	defer c.Close()
	c.Apply(l.plan(local))
	addr := "127.0.0.1:" + strconv.Itoa(local)
	roundTrip(t, addr, []byte("wake"))
	waitFor(t, "pool filled", func() bool { return c.State().Entries[0].Pool >= 2 })
	c.Sleep()
	if e := c.State().Entries[0]; e.Pool != 0 || !e.Sleep {
		t.Fatalf("after Sleep: %+v", e)
	}
	waitFor(t, "server idle drained", func() bool { return l.m.IdleByUser()[5] == 0 })
	c.Wake()
	waitFor(t, "refilled on wake", func() bool { return c.State().Entries[0].Pool >= 2 })
	c.NetworkChanged()
	waitFor(t, "rebuilt after network change", func() bool { return c.State().Entries[0].Pool >= 2 })
	c.SetWarm(false)
	if e := c.State().Entries[0]; e.Pool != 0 {
		t.Fatalf("warm off kept %d conns", e.Pool)
	}
	roundTrip(t, addr, []byte("direct-when-off"))
}
