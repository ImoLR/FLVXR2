package socket

// Plan 334: the agent notices its own public-IP change within ~1–2 minutes.
//
// Until now the public addresses were looked up only when the panel WS
// connected (and at most every 10 minutes from the same local address). A NAT
// node never sees its public IPv4 on a NIC, and a WS that runs over IPv6 does
// not drop when the IPv4 changes, so the panel kept the old reported_ip_v4 —
// and the DDNS record that follows it — for hours (PQS TW, 11-27 / 11-28).
//
// The checker asks the panel itself "which address do you see me as" (GET
// /api/v1/node/whoami, no secret) over a forced tcp4 and a forced tcp6 dial,
// every ~60 s while the WS is up, whatever family the WS uses. A changed
// address goes to the panel over the WS (ReportPublicIP, AES as before) once
// it was seen twice in a row — or once from the panel and once from the old
// third-party lookup — so a single odd answer never moves a DNS record. When
// the panel cannot answer for a family (IP-literal panel address of the other
// family, family unreachable, panel without the endpoint) the old lookup
// (curl ip.sb, then ipify) is used for that family at most every 5 minutes.
//
// Cost: one goroutine; per round one short HTTPS request per family (no
// keep-alive, 5 s timeouts, 1 KiB body cap); nothing is logged per round —
// only a reported change, a family failing 3 rounds in a row (then at most
// every 6 h) and its recovery.

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/netip"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const whoamiPath = "/api/v1/node/whoami"

// Tunables are variables only so tests can shorten them.
var (
	publicIPCheckEvery    = 60 * time.Second
	publicIPCheckJitter   = 10 * time.Second
	publicIPFallbackEvery = 5 * time.Minute
	// The panel drops any report within a minute of the previous one
	// (repo.PublicIPReportGate.MinEvery), so reports are spaced a bit more.
	publicIPSendSpacing  = 65 * time.Second
	publicIPWhoamiWait   = 5 * time.Second
	publicIPMissingRetry = 10 * time.Minute // panel without whoami: ask again after
	publicIPErrLogAfter  = 3                // failed rounds in a row before the first line
	publicIPErrLogEvery  = 6 * time.Hour    // then one summary line at most this often
)

type ipFamily int

const (
	famV4 ipFamily = iota
	famV6
)

func (f ipFamily) String() string {
	if f == famV4 {
		return "IPv4"
	}
	return "IPv6"
}

func (f ipFamily) network() string {
	if f == famV4 {
		return "tcp4"
	}
	return "tcp6"
}

type ipSource uint8

const (
	srcPanel ipSource = 1 << iota
	srcFallback
)

func (s ipSource) text() string {
	switch s {
	case srcPanel:
		return "面板看到"
	case srcFallback:
		return "备用查询"
	case srcPanel | srcFallback:
		return "面板 + 备用查询"
	}
	return "?"
}

type ipCandidate struct {
	ip        string
	seen      int
	src       ipSource
	confirmed bool
}

// errWhoamiMissing: the panel has no whoami endpoint (older panel).
var errWhoamiMissing = errors.New("面板不支持 whoami（旧版面板）")

// errNoPanelPath: the panel address is an IP literal of the other family.
var errNoPanelPath = errors.New("面板地址是另一协议族的 IP")

type publicIPChecker struct {
	mu           sync.Mutex
	sent         [2]string // last value sent per family (this process)
	sentAt       time.Time
	cand         [2]ipCandidate
	fallbackAt   [2]time.Time
	missingUntil [2]time.Time
	fails        [2]int
	errLogAt     [2]time.Time
	errLogged    [2]bool
	kick         chan struct{}
	pendingDue   bool // a pending connect round reports even unchanged values (publicIPReportDue)
	resend       bool // the last report may have died with its session: resend at the next connect round

	// Hooks; tests replace them.
	now      func() time.Time
	whoami   func(ctx context.Context, f ipFamily) (string, error)
	fallback func(f ipFamily) string
	families func() (v4, v6 bool)
	send     func(v4, v6 string) bool
	online   func() bool
	// noPanelPath: the panel address is an IP literal of the other family,
	// so this family can never reach it — straight to the fallback, quietly
	// (7 nodes dial 104.145.236.29:63665 directly).
	noPanelPath func(f ipFamily) bool
	logf        func(format string, args ...any)
}

func newPublicIPChecker() *publicIPChecker {
	return &publicIPChecker{
		kick:     make(chan struct{}, 1),
		now:      time.Now,
		fallback: func(f ipFamily) string { return publicIPFallback(f) },
		families: localIPFamilies,
		logf:     func(format string, args ...any) { fmt.Printf(format+"\n", args...) },
	}
}

// publicIPCheck returns the reporter's checker, wired to its session.
func (w *WebSocketReporter) publicIPCheck() *publicIPChecker {
	w.publicIPOnce.Do(func() {
		c := newPublicIPChecker()
		c.whoami = w.panelWhoami
		c.send = w.sendPublicIPs
		c.noPanelPath = func(f ipFamily) bool {
			ip, err := netip.ParseAddr(parsePanelTarget(w.addr).host)
			return err == nil && ip.Unmap().Is4() != (f == famV4)
		}
		c.online = func() bool {
			w.connMutex.Lock()
			defer w.connMutex.Unlock()
			return w.conn != nil && w.connected
		}
		w.publicIP = c
	})
	return w.publicIP
}

// kickConnect asks for a connect round: every new session checks at once
// (a changed address is reported right away); due = the old on-connect report
// is due (publicIPReportDue), so unchanged values are sent too.
func (c *publicIPChecker) kickConnect(due bool) {
	c.mu.Lock()
	c.pendingDue = c.pendingDue || due
	c.mu.Unlock()
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// sessionStart is called for every new panel session with the time of the
// last frame the panel sent on the previous one (zero = none). A report sent
// after that frame may have gone into a connection that was already dead —
// PQS TW 11-29 04:03: the check saw the new IPv4 and wrote it into the old
// IPv4 WS 29 s before the pong timeout noticed the NAT had dropped it. Such a
// report is not trusted: the next connect round resends at once (no spacing).
func (c *publicIPChecker) sessionStart(prevRecv time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sentAt.IsZero() || prevRecv.After(c.sentAt) {
		return false
	}
	c.resend = true
	c.sentAt = time.Time{}
	return true
}

func publicIPCheckWait() time.Duration {
	j := time.Duration((rand.Float64()*2 - 1) * float64(publicIPCheckJitter))
	return publicIPCheckEvery + j
}

// run is the checker loop: a round every ~60 s while the session is up, and
// a connect round whenever kickConnect asked for one.
func (c *publicIPChecker) run(ctx context.Context) {
	t := time.NewTimer(publicIPCheckWait())
	defer t.Stop()
	for {
		connect, due := false, false
		select {
		case <-ctx.Done():
			return
		case <-c.kick:
			connect = true
			c.mu.Lock()
			due, c.pendingDue = c.pendingDue, false
			c.mu.Unlock()
		case <-t.C:
		}
		if c.online == nil || c.online() {
			c.round(ctx, connect, due)
		}
		if !t.Stop() {
			select {
			case <-t.C:
			default:
			}
		}
		t.Reset(publicIPCheckWait())
	}
}

// round asks for both families, debounces and reports a change. connect = a
// new session: what is seen is reported at once (the old on-connect report),
// the third-party lookup runs for a family the panel could not answer.
func (c *publicIPChecker) round(ctx context.Context, connect, due bool) {
	v4ok, v6ok := c.families()
	var seen [2]string
	var src [2]ipSource
	for _, f := range []ipFamily{famV4, famV6} {
		if (f == famV4 && !v4ok) || (f == famV6 && !v6ok) {
			continue
		}
		ip, err := c.askPanel(ctx, f)
		if err == nil {
			seen[f], src[f] = ip, srcPanel
			if !connect && c.firstSighting(f, ip) && c.fallbackDue(f) {
				// Cross-check a new value right away (budget permitting): both
				// sources agreeing confirms it in one round.
				if fb := publicIPOf(c.fallback(f), f); fb == ip {
					src[f] |= srcFallback
				}
			}
			continue
		}
		if ctx.Err() != nil {
			return
		}
		if due := c.fallbackDue(f); connect || due {
			if ip := publicIPOf(c.fallback(f), f); ip != "" {
				seen[f], src[f] = ip, srcFallback
			}
		}
	}
	c.decide(seen, src, connect, due)
}

// askPanel runs whoami unless the panel is known to lack it for a while, and
// books the failure / recovery logs.
func (c *publicIPChecker) askPanel(ctx context.Context, f ipFamily) (string, error) {
	if c.noPanelPath != nil && c.noPanelPath(f) {
		return "", errNoPanelPath // a fixed fact, not a failure: no count, no log
	}
	now := c.now()
	c.mu.Lock()
	skip := now.Before(c.missingUntil[f])
	c.mu.Unlock()
	if skip || c.whoami == nil {
		return "", errWhoamiMissing
	}
	ip, err := c.whoami(ctx, f)
	if err == nil {
		ip = publicIPOf(ip, f)
		if ip == "" {
			err = fmt.Errorf("面板返回的不是公网 %s 地址", f)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		if c.errLogged[f] {
			c.logf("✅ 公网 %s 检查已恢复（面板看到 %s）", f, ip)
		}
		c.fails[f], c.errLogged[f] = 0, false
		return ip, nil
	}
	if ctx.Err() != nil {
		return "", err
	}
	if errors.Is(err, errWhoamiMissing) {
		c.missingUntil[f] = now.Add(publicIPMissingRetry)
	}
	c.fails[f]++
	if c.fails[f] >= publicIPErrLogAfter && (!c.errLogged[f] || now.Sub(c.errLogAt[f]) >= publicIPErrLogEvery) {
		c.logf("⚠️ 公网 %s 检查连续 %d 次没有从面板拿到地址：%v；改用备用查询（最多每 %.0f 分钟一次）", f, c.fails[f], err, publicIPFallbackEvery.Minutes())
		c.errLogged[f], c.errLogAt[f] = true, now
	}
	return "", err
}

func (c *publicIPChecker) firstSighting(f ipFamily, ip string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return ip != c.sent[f] && c.cand[f].ip != ip
}

// fallbackDue books one third-party lookup of f when ≥ publicIPFallbackEvery
// passed since the previous one.
func (c *publicIPChecker) fallbackDue(f ipFamily) bool {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.fallbackAt[f].IsZero() && now.Sub(c.fallbackAt[f]) < publicIPFallbackEvery {
		return false
	}
	c.fallbackAt[f] = now
	return true
}

func (c *publicIPChecker) decide(seen [2]string, src [2]ipSource, connect, due bool) {
	now := c.now()
	c.mu.Lock()
	changed := false
	for f := range seen {
		ip := seen[f]
		if ip == "" {
			continue // nothing learned: a pending candidate stays as it is
		}
		if ip == c.sent[f] {
			c.cand[f] = ipCandidate{}
			continue
		}
		cd := &c.cand[f]
		if cd.ip == ip {
			cd.seen++
			cd.src |= src[f]
		} else {
			*cd = ipCandidate{ip: ip, seen: 1, src: src[f]}
		}
		if connect || cd.seen >= 2 || cd.src == srcPanel|srcFallback {
			cd.confirmed = true
		}
	}
	want := c.sent
	for f := range c.cand {
		if c.cand[f].confirmed {
			want[f], changed = c.cand[f].ip, true
		}
	}
	if connect && (seen[famV4] != "" || seen[famV6] != "") {
		// A new session reports what it sees when something changed, when the
		// old on-connect report is due, or when the last report may be lost.
		for f := range seen {
			if seen[f] != "" {
				want[f] = seen[f]
			}
		}
		if want == c.sent && !due && !c.resend {
			c.mu.Unlock()
			return
		}
	} else if !changed {
		c.mu.Unlock()
		return
	}
	if want[famV4] == "" && want[famV6] == "" {
		c.mu.Unlock()
		return
	}
	if !c.sentAt.IsZero() && now.Sub(c.sentAt) < publicIPSendSpacing {
		// The panel would drop it; a confirmed change stays for next round.
		c.mu.Unlock()
		return
	}
	prev, resend := c.sent, c.resend
	srcs := [2]ipSource{c.cand[famV4].src, c.cand[famV6].src}
	for f := range src {
		if srcs[f] == 0 {
			srcs[f] = src[f]
		}
	}
	c.mu.Unlock()

	if c.send == nil || !c.send(want[famV4], want[famV6]) {
		return // session down or write failed: the next round tries again
	}

	c.mu.Lock()
	c.sent, c.sentAt = want, now
	c.cand = [2]ipCandidate{}
	c.resend = false
	c.mu.Unlock()
	if resend && want == prev {
		c.logf("🌐 重新上报公网 IP（上次上报后连接就断了）：IPv4 %s / IPv6 %s", orDash(want[famV4]), orDash(want[famV6]))
	}
	for _, f := range []ipFamily{famV4, famV6} {
		if want[f] == "" || want[f] == prev[f] {
			continue
		}
		if prev[f] == "" {
			c.logf("🌐 公网 %s：%s（%s），已上报面板", f, want[f], srcs[f].text())
		} else {
			c.logf("🌐 公网 %s 变化：%s → %s（%s），已上报面板", f, prev[f], want[f], srcs[f].text())
		}
	}
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// panelWhoami asks the panel which address it sees for this node over a
// forced family. Same host and scheme as the WS (wss → https, ws → http); no
// secret is sent, no proxy, no keep-alive.
func (w *WebSocketReporter) panelWhoami(ctx context.Context, f ipFamily) (string, error) {
	target := parsePanelTarget(w.addr)
	if target.hostPort == "" {
		return "", errors.New("面板地址为空")
	}
	w.connMutex.Lock()
	scheme := w.session.scheme
	w.connMutex.Unlock()
	if scheme == "" && w.failover != nil {
		scheme = w.failover.effectivePrimary(target)
	}
	httpScheme := "https"
	if scheme == "ws" {
		httpScheme = "http"
	}
	ctx, cancel := context.WithTimeout(ctx, publicIPWhoamiWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, httpScheme+"://"+target.hostPort+whoamiPath, nil)
	if err != nil {
		return "", err
	}
	req.Close = true
	req.Header.Set("User-Agent", "FLVX-Agent-Whoami/1.0")
	resp, err := whoamiClient(f).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if resp.StatusCode == http.StatusNotFound {
		return "", errWhoamiMissing
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var env struct {
		Code int `json:"code"`
		Data struct {
			IP string `json:"ip"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return "", fmt.Errorf("面板回复无法解析")
	}
	if env.Code == 401 {
		return "", errWhoamiMissing // older panels: the JWT check refuses the path
	}
	if env.Code != 0 {
		return "", fmt.Errorf("面板回复 code=%d", env.Code)
	}
	return env.Data.IP, nil
}

var (
	whoamiClientsMu sync.Mutex
	whoamiClients   = map[ipFamily]*http.Client{}
)

// whoamiClient is one client per family whose dialer only uses that family.
func whoamiClient(f ipFamily) *http.Client {
	whoamiClientsMu.Lock()
	defer whoamiClientsMu.Unlock()
	if c := whoamiClients[f]; c != nil {
		return c
	}
	network := f.network()
	dialer := &net.Dialer{Timeout: publicIPWhoamiWait}
	var tlsCfg *tls.Config
	if panelTLSConfig != nil {
		tlsCfg = panelTLSConfig.Clone()
	}
	c := &http.Client{
		Timeout: publicIPWhoamiWait,
		Transport: &http.Transport{
			Proxy: nil, // the node's own egress, never a proxy's
			DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
				return dialer.DialContext(ctx, network, addr)
			},
			TLSClientConfig:        tlsCfg,
			DisableKeepAlives:      true,
			TLSHandshakeTimeout:    publicIPWhoamiWait,
			ResponseHeaderTimeout:  publicIPWhoamiWait,
			MaxResponseHeaderBytes: 16 << 10,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	whoamiClients[f] = c
	return c
}

// publicIPFallback is the old third-party lookup for one family, without its
// log lines and without the local-address fallback (a NAT box's own address
// is not its public one). Tests replace it.
var publicIPFallback = func(f ipFamily) string {
	flag, api := "-4", "https://api4.ipify.org?format=text"
	if f == famV6 {
		flag, api = "-6", "https://api6.ipify.org?format=text"
	}
	if out, err := exec.Command("curl", flag, "-s", "--connect-timeout", "3", "--max-time", "5", "ip.sb").Output(); err == nil {
		if ip := publicIPOf(string(out), f); ip != "" {
			return ip
		}
	}
	network := f.network()
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
	}}
	resp, err := client.Get(api)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	return publicIPOf(string(body), f)
}

// localIPFamilies: IPv4 is checked when the box has any non-loopback IPv4
// (NAT boxes only have a private one), IPv6 only with a global IPv6 on a NIC.
func localIPFamilies() (v4, v6 bool) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return true, false
	}
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		if !ok {
			continue
		}
		ip = ip.Unmap()
		switch {
		case ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified():
		case ip.Is4():
			v4 = true
		case ip.IsGlobalUnicast() && !ip.IsPrivate():
			v6 = true
		}
	}
	return v4, v6
}

var publicIPNonPublic = func() []netip.Prefix {
	out := []netip.Prefix{}
	for _, s := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32", "64:ff9b::/96", "2001::/32", "2002::/16"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// publicIPOf returns the canonical text of raw when it is a global public
// address of family f, else "". Same rule as the panel's
// repo.PublicIPReportAddr, so the agent never reports what the panel drops.
func publicIPOf(raw string, f ipFamily) string {
	addr, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(raw), "[]"))
	if err != nil || addr.Zone() != "" {
		return ""
	}
	addr = addr.Unmap()
	if (f == famV4) != addr.Is4() {
		return ""
	}
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() {
		return ""
	}
	for _, p := range publicIPNonPublic {
		if p.Contains(addr) {
			return ""
		}
	}
	return addr.String()
}
