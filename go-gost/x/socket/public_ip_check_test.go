package socket

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPublicIPOf(t *testing.T) {
	for _, c := range []struct {
		raw  string
		f    ipFamily
		want string
	}{
		{"36.232.11.181", famV4, "36.232.11.181"},
		{" 36.232.11.181\n", famV4, "36.232.11.181"},
		{"::ffff:36.232.11.181", famV4, "36.232.11.181"},
		{"36.232.11.181", famV6, ""},
		{"10.82.7.44", famV4, ""},     // PQS TW eth0
		{"198.18.2.103", famV4, ""},   // Tcscloud eth0 (benchmark range)
		{"100.64.1.2", famV4, ""},     // CGNAT
		{"192.168.11.212", famV4, ""}, // Fachost LAN
		{"127.0.0.1", famV4, ""},
		{"203.0.113.5", famV4, ""}, // documentation
		{"0.0.0.0", famV4, ""},
		{"2001:b030:a81d:a00::82:744", famV6, "2001:b030:a81d:a00::82:744"},
		{"[2001:b030:a81d:a00::82:744]", famV6, "2001:b030:a81d:a00::82:744"},
		{"2001:b030:a81d:a00::82:744", famV4, ""},
		{"fd00::1", famV6, ""},
		{"fe80::1", famV6, ""},
		{"fe80::1%eth0", famV6, ""},
		{"2001:db8::1", famV6, ""},
		{"::1", famV6, ""},
		{"", famV4, ""},
		{"not-an-ip", famV4, ""},
	} {
		if got := publicIPOf(c.raw, c.f); got != c.want {
			t.Errorf("publicIPOf(%q, %s) = %q, want %q", c.raw, c.f, got, c.want)
		}
	}
}

// fakeIPLab drives a checker with a fake clock, panel, fallback and session.
type fakeIPLab struct {
	t        *testing.T
	c        *publicIPChecker
	now      time.Time
	panel    [2]string // "" with panelErr = failure
	panelErr [2]error
	fb       [2]string
	asks     [2]int
	fbCalls  [2]int
	sends    [][2]string
	sendOK   bool
	logs     []string
	v4, v6   bool
}

func newFakeIPLab(t *testing.T) *fakeIPLab {
	l := &fakeIPLab{t: t, now: time.Date(2026, 11, 29, 4, 0, 0, 0, time.UTC), sendOK: true, v4: true, v6: true}
	c := newPublicIPChecker()
	c.now = func() time.Time { return l.now }
	c.whoami = func(_ context.Context, f ipFamily) (string, error) {
		l.asks[f]++
		if l.panelErr[f] != nil {
			return "", l.panelErr[f]
		}
		return l.panel[f], nil
	}
	c.fallback = func(f ipFamily) string { l.fbCalls[f]++; return l.fb[f] }
	c.families = func() (bool, bool) { return l.v4, l.v6 }
	c.send = func(v4, v6 string) bool {
		if !l.sendOK {
			return false
		}
		l.sends = append(l.sends, [2]string{v4, v6})
		return true
	}
	c.logf = func(format string, args ...any) { l.logs = append(l.logs, fmt.Sprintf(format, args...)) }
	l.c = c
	return l
}

// tick advances the clock by one check interval and runs a round.
func (l *fakeIPLab) tick() {
	l.now = l.now.Add(60 * time.Second)
	l.c.round(context.Background(), false, false)
}

// connect is a new session whose on-connect report is due (the first one).
func (l *fakeIPLab) connect() { l.connectDue(true) }

func (l *fakeIPLab) connectDue(due bool) {
	l.now = l.now.Add(time.Second)
	l.c.round(context.Background(), true, due)
}

func (l *fakeIPLab) wantSends(stage string, want ...[2]string) {
	l.t.Helper()
	if fmt.Sprint(l.sends) != fmt.Sprint(want) {
		l.t.Fatalf("%s: sends = %v, want %v", stage, l.sends, want)
	}
}

func TestPublicIPCheckerConnectThenDebounce(t *testing.T) {
	l := newFakeIPLab(t)
	const a, b, x = "36.232.11.181", "118.170.65.53", "2001:b030:a81d:a00::82:744"
	l.panel = [2]string{a, x}
	l.connect()
	l.wantSends("connect", [2]string{a, x})
	if l.fbCalls != [2]int{} {
		t.Fatalf("connect with a working panel used the fallback: %v", l.fbCalls)
	}
	for i := 0; i < 5; i++ {
		l.tick()
	}
	l.wantSends("unchanged", [2]string{a, x})
	if n := len(l.logs); n != 2 {
		t.Fatalf("logs = %q (want the two first-report lines only)", l.logs)
	}

	// One odd answer (b) between good ones never moves anything; the fallback
	// is asked once to cross-check the first sighting and disagrees.
	l.fb[famV4] = a
	l.panel[famV4] = b
	l.tick()
	l.panel[famV4] = a
	l.tick()
	l.tick()
	l.wantSends("flaky", [2]string{a, x})
	if l.fbCalls[famV4] != 1 {
		t.Fatalf("fallback calls = %v", l.fbCalls)
	}

	// A real change: seen twice in a row → reported with the unchanged IPv6.
	l.panel[famV4] = b
	l.fb[famV4] = "" // fallback budget spent anyway (< 5 min since the last one)
	l.tick()
	l.wantSends("first sighting", [2]string{a, x})
	l.tick()
	l.wantSends("second sighting", [2]string{a, x}, [2]string{b, x})
	last := l.logs[len(l.logs)-1]
	if !strings.Contains(last, a+" → "+b) || !strings.Contains(last, "面板看到") {
		t.Fatalf("change log = %q", last)
	}
	l.tick()
	l.tick()
	l.wantSends("after", [2]string{a, x}, [2]string{b, x})
}

func TestPublicIPCheckerPanelAndFallbackAgreeConfirmAtOnce(t *testing.T) {
	l := newFakeIPLab(t)
	const a, b = "123.204.19.31", "123.204.25.103"
	l.v6 = false
	l.panel[famV4] = a
	l.connect()
	l.now = l.now.Add(10 * time.Minute)
	l.panel[famV4], l.fb[famV4] = b, b
	l.tick()
	l.wantSends("agree", [2]string{a, ""}, [2]string{b, ""})
	if !strings.Contains(l.logs[len(l.logs)-1], "面板 + 备用查询") {
		t.Fatalf("log = %q", l.logs)
	}
	if l.asks[famV6] != 0 || l.fbCalls[famV6] != 0 {
		t.Fatalf("IPv6 checked on a box without IPv6: asks %v fallback %v", l.asks, l.fbCalls)
	}
}

func TestPublicIPCheckerSpacingAndFailedSend(t *testing.T) {
	l := newFakeIPLab(t)
	const a, b, c = "114.41.195.66", "114.41.200.1", "114.41.200.2"
	l.v6 = false
	l.panel[famV4] = a
	l.connect()
	// The change is confirmed 40 s after the connect report: the panel would
	// drop a report within its 1-minute gate, so it waits for the next round.
	l.panel[famV4] = b
	l.now = l.now.Add(-40 * time.Second) // tick adds 60 → 20 s after connect
	l.tick()
	l.now = l.now.Add(-40 * time.Second) // 40 s after connect: confirmed, held
	l.tick()
	l.wantSends("held", [2]string{a, ""})
	l.tick() // 100 s after connect
	l.wantSends("sent after spacing", [2]string{a, ""}, [2]string{b, ""})

	// A failed send (session down) keeps the confirmed change for later.
	l.panel[famV4] = c
	l.tick()
	l.sendOK = false
	l.tick()
	l.tick()
	l.sendOK = true
	l.tick()
	l.wantSends("retried", [2]string{a, ""}, [2]string{b, ""}, [2]string{c, ""})
}

func TestPublicIPCheckerFallbackRateAndMissingPanel(t *testing.T) {
	l := newFakeIPLab(t)
	const a, b = "175.182.112.48", "175.182.120.9"
	l.v6 = false
	// An older panel: no whoami endpoint.
	l.panelErr[famV4] = errWhoamiMissing
	l.fb[famV4] = a
	l.connect()
	l.wantSends("connect via fallback", [2]string{a, ""})
	if l.asks[famV4] != 1 || l.fbCalls[famV4] != 1 {
		t.Fatalf("connect: asks %v fallback %v", l.asks, l.fbCalls)
	}
	for i := 0; i < 20; i++ { // 20 minutes
		l.tick()
	}
	// whoami retried every 10 min; fallback at most every 5 min.
	if l.asks[famV4] != 3 || l.fbCalls[famV4] != 5 {
		t.Fatalf("20 min: asks %d (want 3), fallback %d (want 5)", l.asks[famV4], l.fbCalls[famV4])
	}
	// The fallback alone needs two sightings (10 min apart at its rate).
	l.fb[famV4] = b
	for i := 0; i < 5; i++ {
		l.tick()
	}
	l.wantSends("one fallback sighting", [2]string{a, ""})
	for i := 0; i < 5; i++ {
		l.tick()
	}
	l.wantSends("two fallback sightings", [2]string{a, ""}, [2]string{b, ""})
}

func TestPublicIPCheckerErrorLogsRateLimited(t *testing.T) {
	l := newFakeIPLab(t)
	const a, x = "58.152.255.186", "2404:c804:2456:9301:be24:11ff:fee7:e2cc"
	l.panel = [2]string{a, x}
	l.connect()
	base := len(l.logs)
	l.panelErr[famV6] = errors.New("dial tcp6: connect: network is unreachable")
	for i := 0; i < 2; i++ {
		l.tick()
	}
	if len(l.logs) != base {
		t.Fatalf("logged before 3 failures: %q", l.logs[base:])
	}
	for i := 0; i < 50; i++ {
		l.tick()
	}
	errLines := 0
	for _, s := range l.logs[base:] {
		if strings.Contains(s, "公网 IPv6 检查连续") {
			errLines++
		}
	}
	if errLines != 1 {
		t.Fatalf("error lines in 52 min = %d: %q", errLines, l.logs[base:])
	}
	for i := 0; i < 6*60; i++ {
		l.tick() // past 6 h: the summary line repeats once
	}
	l.panelErr[famV6] = nil
	l.tick()
	l.tick()
	var got []string
	for _, s := range l.logs[base:] {
		if strings.Contains(s, "IPv6") {
			got = append(got, s)
		}
	}
	if len(got) != 3 || !strings.Contains(got[2], "已恢复") {
		t.Fatalf("IPv6 lines = %q", got)
	}
	// Same address as before the outage: nothing new reported.
	l.wantSends("no change", [2]string{a, x})
}

func TestPublicIPCheckerIgnoresBadPanelAnswers(t *testing.T) {
	l := newFakeIPLab(t)
	const a = "36.232.11.181"
	l.v6 = false
	l.panel[famV4] = a
	l.connect()
	for _, bad := range []string{"10.82.7.44", "2001:b030::1", "", "garbage"} {
		l.panel[famV4] = bad
		l.tick()
		l.tick()
	}
	l.wantSends("bad answers", [2]string{a, ""})
}

func TestPublicIPCheckerRunLoop(t *testing.T) {
	oldEvery, oldJitter := publicIPCheckEvery, publicIPCheckJitter
	publicIPCheckEvery, publicIPCheckJitter = 30*time.Millisecond, 5*time.Millisecond
	defer func() { publicIPCheckEvery, publicIPCheckJitter = oldEvery, oldJitter }()
	var mu sync.Mutex
	var connects, rounds int
	online := false
	c := newPublicIPChecker()
	c.families = func() (bool, bool) { return true, false }
	c.whoami = func(ctx context.Context, f ipFamily) (string, error) {
		mu.Lock()
		rounds++
		mu.Unlock()
		return "36.232.11.181", nil
	}
	c.fallback = func(ipFamily) string { return "" }
	c.send = func(string, string) bool { mu.Lock(); connects++; mu.Unlock(); return true }
	c.online = func() bool { mu.Lock(); defer mu.Unlock(); return online }
	c.logf = func(string, ...any) {}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.run(ctx); close(done) }()
	time.Sleep(120 * time.Millisecond)
	mu.Lock()
	if rounds != 0 {
		mu.Unlock()
		t.Fatalf("rounds while offline = %d", rounds)
	}
	online = true
	mu.Unlock()
	c.kickConnect(true)
	time.Sleep(150 * time.Millisecond)
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if connects != 1 || rounds < 3 {
		t.Fatalf("connect sends %d (want 1), rounds %d (want ≥3)", connects, rounds)
	}
}

// panelWhoami against a fake HTTPS panel on 127.0.0.1 and [::1] (same
// port, name "localhost"): each family dials only its own address, nothing
// secret is sent, old panels are recognised.
func TestPanelWhoamiForcedFamily(t *testing.T) {
	serverTLS, clientTLS := whoamiTestTLS(t)
	oldTLS := panelTLSConfig
	panelTLSConfig = clientTLS
	whoamiClientsMu.Lock()
	whoamiClients = map[ipFamily]*http.Client{}
	whoamiClientsMu.Unlock()
	defer func() {
		panelTLSConfig = oldTLS
		whoamiClientsMu.Lock()
		whoamiClients = map[ipFamily]*http.Client{}
		whoamiClientsMu.Unlock()
	}()
	v4, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := v4.Addr().(*net.TCPAddr).Port
	v6, err := net.Listen("tcp6", "[::1]:"+strconv.Itoa(port))
	if err != nil {
		v4.Close()
		t.Skipf("no IPv6 loopback: %v", err)
	}
	var mode string
	var mu sync.Mutex
	var leaked []string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if r.Header.Get("Authorization") != "" || strings.Contains(r.URL.RawQuery, "secret") || r.Header.Get("Cookie") != "" {
			leaked = append(leaked, r.URL.String())
		}
		m := mode
		mu.Unlock()
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		switch {
		case r.URL.Path != whoamiPath:
			http.NotFound(w, r)
		case m == "old":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 401, "msg": "未登录或token已过期"})
		case m == "gone":
			http.NotFound(w, r)
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "操作成功", "data": map[string]string{"ip": host}})
		}
	})
	srv := &http.Server{Handler: h, TLSConfig: serverTLS}
	go srv.Serve(tls.NewListener(v4, serverTLS))
	go srv.Serve(tls.NewListener(v6, serverTLS))
	defer srv.Close()

	w := NewWebSocketReporter("unused", "plan334-secret")
	ctx := context.Background()
	p := strconv.Itoa(port)
	// (A name with both A and AAAA is covered by scripts/public-ip-e2e; this
	// host's /etc/hosts has no IPv6 "localhost".)
	for _, c := range []struct {
		addr string
		f    ipFamily
		want string // "" = must fail (the checker then uses the fallback)
	}{
		{"localhost:" + p, famV4, "127.0.0.1"},
		{"127.0.0.1:" + p, famV4, "127.0.0.1"},
		{"[::1]:" + p, famV6, "::1"},
		{"127.0.0.1:" + p, famV6, ""}, // IPv4-literal panel: no IPv6 path
		{"[::1]:" + p, famV4, ""},
	} {
		w.addr = c.addr
		got, err := w.panelWhoami(ctx, c.f)
		if (c.want == "") != (err != nil) || got != c.want {
			t.Fatalf("%s %s: %q %v", c.addr, c.f, got, err)
		}
	}
	w.addr = "127.0.0.1:" + p
	for _, m := range []string{"old", "gone"} {
		mu.Lock()
		mode = m
		mu.Unlock()
		if _, err := w.panelWhoami(ctx, famV4); !errors.Is(err, errWhoamiMissing) {
			t.Fatalf("%s panel: %v", m, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(leaked) > 0 {
		t.Fatalf("credentials sent: %v", leaked)
	}
}

func whoamiTestTLS(t *testing.T) (server, client *tls.Config) {
	t.Helper()
	roots, cert := e2eCerts(t)
	client = roots.Clone()
	client.ServerName = "panel.test" // the cert's name; the test dials localhost
	return &tls.Config{Certificates: []tls.Certificate{cert}}, client
}

// An IPv4-literal panel address (7 nodes dial 104.145.236.29:63665): IPv6 is
// never asked from the panel and never logged as a failure; the fallback
// covers it at most every 5 minutes and a change still needs two sightings.
func TestPublicIPCheckerLiteralPanelOtherFamily(t *testing.T) {
	l := newFakeIPLab(t)
	const a, x, y = "185.36.192.124", "2407:cdc0:d003:2c06:badb:71b:f533:104d", "2407:cdc0:d003:2c06::99"
	l.c.noPanelPath = func(f ipFamily) bool { return f == famV6 }
	l.panel[famV4], l.fb[famV6] = a, x
	l.connect()
	l.wantSends("connect", [2]string{a, x})
	base := len(l.logs)
	for i := 0; i < 60; i++ {
		l.tick()
	}
	if l.asks[famV6] != 0 || l.fbCalls[famV6] != 13 || len(l.logs) != base {
		t.Fatalf("60 min: v6 asks %d, v6 fallback %d (want 13 = connect + every 5 min), logs %q", l.asks[famV6], l.fbCalls[famV6], l.logs[base:])
	}
	l.fb[famV6] = y
	for i := 0; i < 10; i++ {
		l.tick()
	}
	l.wantSends("v6 change via fallback", [2]string{a, x}, [2]string{a, y})
	if l.asks[famV4] < 70 {
		t.Fatalf("IPv4 still asked every round: %d", l.asks[famV4])
	}
}

// PQS TW 11-29 04:03: the check saw the new IPv4 and wrote the report into the
// old IPv4 WS, which was already dead (the pong timeout noticed 29 s later);
// the new session then held the same value back (spacing) and the panel never
// got it. A report sent after the panel's last frame on its session is resent
// by the next session at once.
func TestPublicIPCheckerResendsReportLostWithItsSession(t *testing.T) {
	l := newFakeIPLab(t)
	const a, b = "36.232.11.181", "36.232.29.146"
	l.v6 = false
	l.panel[famV4] = a
	l.connect()
	lastPanelFrame := l.now.Add(30 * time.Minute)
	l.now = lastPanelFrame.Add(15 * time.Second) // the old WS is dead from here
	l.panel[famV4], l.fb[famV4] = b, b
	l.tick() // confirmed (panel + fallback) and written into the dead WS
	l.wantSends("written", [2]string{a, ""}, [2]string{b, ""})
	l.now = l.now.Add(29 * time.Second) // pong timeout, reconnect
	if !l.c.sessionStart(lastPanelFrame) {
		t.Fatal("a report sent after the last panel frame must be resent")
	}
	l.connectDue(false) // not due by the 10-minute rule, same value as sent
	l.wantSends("resent at once", [2]string{a, ""}, [2]string{b, ""}, [2]string{b, ""})
	if last := l.logs[len(l.logs)-1]; !strings.Contains(last, "重新上报") {
		t.Fatalf("resend log = %q", last)
	}
	// A report the panel answered after: a later session does not resend.
	l.now = l.now.Add(5 * time.Minute)
	if l.c.sessionStart(l.now.Add(-time.Second)) {
		t.Fatal("delivered report resent")
	}
	l.connectDue(false)
	l.wantSends("not resent", [2]string{a, ""}, [2]string{b, ""}, [2]string{b, ""})
	// No report yet at all (first session): nothing to resend.
	l2 := newFakeIPLab(t)
	if l2.c.sessionStart(time.Time{}) {
		t.Fatal("resend without any report")
	}
}

// Every new session checks: a changed address is reported at once even when
// the old on-connect report is not due; an unchanged one is not.
func TestPublicIPCheckerEverySessionReportsAChange(t *testing.T) {
	l := newFakeIPLab(t)
	const a, b = "123.204.19.31", "123.204.25.134"
	l.v6 = false
	l.panel[famV4] = a
	l.connect()
	l.now = l.now.Add(3 * time.Minute)
	l.connectDue(false)
	l.wantSends("unchanged, not due", [2]string{a, ""})
	l.panel[famV4] = b
	l.connectDue(false)
	l.wantSends("changed", [2]string{a, ""}, [2]string{b, ""})
	if l.fbCalls[famV4] != 0 {
		t.Fatalf("a connect round with a working panel used the fallback: %v", l.fbCalls)
	}
}
