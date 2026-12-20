package repo

// Plan 121 (contract landing-protocols-v1): AnyTLS / Snell / Mieru landing
// nodes on mmwx-shared servers whose share advertises the protocol
// (Share.ProtocolCaps). They also run on native FLVX landings: AnyTLS since
// plan 274 (repository_landing_native_anytls.go), Snell / Mieru since plan 317
// (repository_landing_native_snell_mieru.go).

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/landingcustom"
	"go-backend/internal/store/model"
	"go-backend/internal/sublink"
	"gorm.io/gorm"
)

// LandingProtocolOpts are a node's non-secret protocol options, copied from
// the server defaults when the node is created (stored in ProtocolOpts).
type LandingProtocolOpts struct {
	SNI       string `json:"sni,omitempty"`
	Version   int    `json:"version,omitempty"`
	Obfs      string `json:"obfs,omitempty"`
	ObfsHost  string `json:"obfsHost,omitempty"`
	Transport string `json:"transport,omitempty"`
	// Mode (plan 253, vless_enc): the VLESS Encryption appearance
	// (native | xorpub | random) fixed at creation.
	Mode string `json:"mode,omitempty"`
}

// MieruTransportTCP is the only Mieru client transport (plan 439, owner
// 12-20: Mieru is TCP only; the UDP underlay option is gone).
const MieruTransportTCP = "TCP"

// errMieruTCPOnly answers an explicit non-TCP Mieru transport on save.
var errMieruTCPOnly = errors.New("Mieru 只支持 TCP")

// LandingNodeOpts decodes ProtocolOpts (empty for SS2022 / VLESS nodes). A
// Mieru node always reads as TCP (plan 439), whatever an old row stored, so
// links, Clash and subscriptions never hand out the UDP underlay.
func LandingNodeOpts(n *model.LandingNode) LandingProtocolOpts {
	var o LandingProtocolOpts
	_ = json.Unmarshal([]byte(n.ProtocolOpts), &o)
	if n.Protocol == landingcustom.ProtocolMieru {
		o.Transport = MieruTransportTCP
	}
	return o
}

func knownLandingProtocol(p string) bool {
	return p == "ss2022" || p == "vless_reality_vision" || landingcustom.IsCapProtocol(p)
}

// nativeLandingProtocol: protocols a native FLVX landing can run (plan 253
// adds VLESS Encryption, plan 274 AnyTLS, plan 317 Snell / Mieru = every
// protocol a share offers).
func nativeLandingProtocol(p string) bool {
	return p == "ss2022" || p == "vless_reality_vision" || isVLESSEnc(p) || isAnyTLS(p) || isSnell(p) || isMieru(p)
}

// validLandingHostname accepts a DNS name (not an IP literal) for SNI / obfs.
func validLandingHostname(h string) bool {
	if h == "" || len(h) > 253 || net.ParseIP(h) != nil {
		return false
	}
	labels := strings.Split(strings.TrimSuffix(h, "."), ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

// normalizeLandingProtocolDefaults fills empty values (older rows/frontends).
func normalizeLandingProtocolDefaults(s *model.LandingServer) {
	s.AnyTLSServerName = strings.ToLower(strings.TrimSpace(s.AnyTLSServerName))
	s.SnellObfs = strings.ToLower(strings.TrimSpace(s.SnellObfs))
	s.SnellObfsHost = strings.ToLower(strings.TrimSpace(s.SnellObfsHost))
	// Plan 439: Mieru is TCP only — an old stored "UDP" reads (and is saved
	// back) as TCP; an explicit UDP on save is refused by validateLandingServer.
	s.MieruTransport = MieruTransportTCP
	if s.SnellVersion == 0 {
		s.SnellVersion = 4
	}
	if s.SnellObfs == "" {
		s.SnellObfs = "none"
	}
	if s.SnellObfs == "none" {
		s.SnellObfsHost = ""
	}
}

// validateMieruTransportInput refuses an explicit non-TCP Mieru transport
// sent on save (plan 439); empty = TCP.
func validateMieruTransportInput(t string) error {
	if t = strings.ToUpper(strings.TrimSpace(t)); t != "" && t != MieruTransportTCP {
		return errMieruTCPOnly
	}
	return nil
}

func validateLandingProtocolDefaults(s *model.LandingServer) error {
	normalizeLandingProtocolDefaults(s)
	if s.AnyTLSServerName != "" && !validLandingHostname(s.AnyTLSServerName) {
		return errors.New("AnyTLS SNI 必须是域名（可留空）")
	}
	if s.SnellVersion != 4 && s.SnellVersion != 5 {
		return errors.New("Snell 版本只能是 v4 或 v5")
	}
	switch s.SnellObfs {
	case "none":
	case "http", "tls":
		if !validLandingHostname(s.SnellObfsHost) {
			return errors.New("Snell 混淆域名无效")
		}
	default:
		return errors.New("Snell 混淆方式无效")
	}
	return nil
}

// SharedProtocolCap returns the share's capability for an extra protocol.
func SharedProtocolCap(s *model.LandingServer, protocol string) (landingcustom.ProtocolCap, bool) {
	if s == nil || s.Source != "shared" {
		return landingcustom.ProtocolCap{}, false
	}
	caps := SharedLandingCaps(s)
	return caps.ProtocolCaps.Supports(protocol)
}

// SharedAllowedProtocols = Custom's v1 list plus the advertised extras.
func SharedAllowedProtocols(s *model.LandingServer) map[string]bool {
	out := map[string]bool{}
	c := SharedLandingCaps(s)
	for _, p := range c.Protocols {
		out[p] = true
	}
	for _, p := range landingcustom.CapProtocols {
		if _, ok := c.ProtocolCaps.Supports(p); ok {
			out[p] = true
		}
	}
	return out
}

// LandingNodeWithheld: a shared node of an extra protocol that the share no
// longer advertises (e.g. its Helper was replaced by an older one). It is left
// out of the desired state (Custom removes the inbound, fail closed) and of
// the egress plan, so the rest of the share keeps syncing; port, credentials
// and counters stay, and it comes back once the capability returns.
func LandingNodeWithheld(s *model.LandingServer, n *model.LandingNode) bool {
	if s == nil || n == nil || !landingcustom.IsCapProtocol(n.Protocol) {
		return false
	}
	return LandingWithheldFunc(s)(n)
}

// LandingWithheldFunc parses the server's caps once for loops over its nodes.
// A native vless_enc / AnyTLS node counts as applied here (views); what goes
// to the agent uses LandingWithheldAgentFunc with the agent's versions.
func LandingWithheldFunc(s *model.LandingServer) func(*model.LandingNode) bool {
	return LandingWithheldAgentFunc(s, allLandingProtocols)
}

// LandingWithheldAgentFunc: as LandingWithheldFunc, and a native vless_enc
// (plan 253) / AnyTLS (plan 274) node is withheld from an agent below
// LandingVLESSEncVersion / LandingAnyTLSVersion.
func LandingWithheldAgentFunc(s *model.LandingServer, agent LandingAgentProtocols) func(*model.LandingNode) bool {
	var supported map[string]bool
	return func(n *model.LandingNode) bool {
		if s == nil || n == nil || !landingcustom.IsCapProtocol(n.Protocol) {
			return false
		}
		if s.Source != "shared" {
			return !agent.nativeSends(n.Protocol) // below the agent's landing_<protocol>
		}
		if supported == nil {
			supported = map[string]bool{}
			caps := SharedLandingCaps(s)
			for _, p := range landingcustom.CapProtocols {
				_, supported[p] = caps.ProtocolCaps.Supports(p)
			}
		}
		return !supported[n.Protocol]
	}
}

// SharedBusyPortList decodes the stored busy_ports of a shared server.
func SharedBusyPortList(s *model.LandingServer) []int {
	var out []int
	if s != nil && s.SharedBusyPorts != "" {
		_ = json.Unmarshal([]byte(s.SharedBusyPorts), &out)
	}
	return out
}

// LandingWithheldReason is the user-visible explanation.
func LandingWithheldReason(protocol string) string {
	return "妙妙屋端暂不支持 " + LandingProtocolName(protocol) + "（该服务器 Helper 需升级），节点已暂停下发，端口和凭据保留"
}

// LandingProtocolName is the display name used in messages.
func LandingProtocolName(p string) string {
	switch p {
	case "ss2022":
		return "SS2022"
	case "vless_reality_vision":
		return "VLESS Reality Vision"
	case landingcustom.ProtocolAnyTLS:
		return "AnyTLS"
	case landingcustom.ProtocolSnell:
		return "Snell"
	case landingcustom.ProtocolMieru:
		return "Mieru"
	case landingcustom.ProtocolVLESSEnc:
		return "VLESS Encryption"
	}
	return p
}

// checkExtraProtocolCreate refuses a new node whose protocol or server
// defaults the share does not support right now (native AnyTLS / Snell /
// Mieru: plans 274 / 317, the agent is checked by checkNativeExtraCreate and
// the server defaults by validateLandingProtocolDefaults on save).
func checkExtraProtocolCreate(s *model.LandingServer, protocol string) error {
	if !landingcustom.IsExtraProtocol(protocol) {
		return nil
	}
	if s.Source != "shared" {
		if isAnyTLS(protocol) {
			return nil
		}
		if isSnell(protocol) || isMieru(protocol) {
			// Plan 317: the node copies the server's Snell / Mieru defaults;
			// an invalid stored default would make the agent reject the
			// server's whole desired state, so check them once more here.
			return validateLandingProtocolDefaults(s)
		}
		return errors.New("该协议暂不支持自有落地")
	}
	cp, ok := SharedProtocolCap(s, protocol)
	if !ok {
		return errors.New("妙妙屋端暂不支持 " + LandingProtocolName(protocol) + "（该服务器 Helper 需升级）")
	}
	normalizeLandingProtocolDefaults(s)
	if protocol == landingcustom.ProtocolSnell && (!cp.AllowsSnellVersion(s.SnellVersion) || !cp.AllowsObfs(s.SnellObfs)) {
		return errors.New("妙妙屋端不支持该服务器的 Snell 版本或混淆设置，请管理员调整落地服务器设置")
	}
	if protocol == landingcustom.ProtocolMieru && !cp.AllowsTransport(MieruTransportTCP) {
		return errors.New("妙妙屋端不支持 Mieru TCP 传输，请管理员调整落地服务器设置")
	}
	return nil
}

const landingAlnum = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func randomLandingString(n int, alphabet string) (string, error) {
	out := make([]byte, n)
	max := big.NewInt(int64(len(alphabet)))
	for i := range out {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = alphabet[v.Int64()]
	}
	return string(out), nil
}

// anytlsCertName: the SNI if set, else the public host (DNS name or IP).
func anytlsCertName(sni, publicHost string) string {
	if sni != "" {
		return sni
	}
	h := strings.Trim(strings.TrimSpace(publicHost), "[]")
	if h != "" {
		return h
	}
	return "flvx-landing"
}

// selfSignedLandingCert makes the AnyTLS server certificate: ECDSA P-256,
// 10 years, SAN = name (DNS or IP). Returns PEMs and the SHA-256 of the DER
// (lowercase hex) that clients pin.
func selfSignedLandingCert(name string, now time.Time) (string, string, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return "", "", "", err
	}
	tpl := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	if ip := net.ParseIP(name); ip != nil {
		tpl.IPAddresses = []net.IP{ip}
	} else {
		tpl.DNSNames = []string{name}
	}
	der, err := x509.CreateCertificate(rand.Reader, &tpl, &tpl, &key.PublicKey, key)
	if err != nil {
		return "", "", "", err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", "", "", err
	}
	sum := sha256.Sum256(der)
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	return certPEM, keyPEM, hex.EncodeToString(sum[:]), nil
}

// newExtraLandingCredentials fills an AnyTLS / Snell / Mieru node from the
// server defaults: random credentials, fixed options, AnyTLS certificate.
func newExtraLandingCredentials(n *model.LandingNode, s *model.LandingServer) error {
	normalizeLandingProtocolDefaults(s)
	var opts LandingProtocolOpts
	var err error
	switch n.Protocol {
	case landingcustom.ProtocolAnyTLS:
		if n.Password, err = randomLandingString(24, landingAlnum); err != nil {
			return err
		}
		opts.SNI = s.AnyTLSServerName
		if opts.SNI == "" {
			if host := strings.ToLower(strings.Trim(strings.TrimSpace(s.PublicHost), "[]")); validLandingHostname(host) {
				opts.SNI = host
			}
		}
		if opts.SNI == "" && s.Source == "native" {
			// Plan 274: like a plan-250 chain AnyTLS inbound, an IP-only native
			// server sends its first Reality server name, so the ClientHello
			// (e.g. on a 线路机 entry) carries a real site's name.
			opts.SNI = nativeAnyTLSDefaultSNI(s)
		}
		if n.TLSCertPEM, n.TLSKeyPEM, n.CertSHA256, err = selfSignedLandingCert(anytlsCertName(opts.SNI, s.PublicHost), time.Now()); err != nil {
			return err
		}
	case landingcustom.ProtocolSnell:
		if n.Password, err = randomLandingString(32, landingAlnum); err != nil {
			return err
		}
		opts.Version, opts.Obfs, opts.ObfsHost = s.SnellVersion, s.SnellObfs, s.SnellObfsHost
	case landingcustom.ProtocolMieru:
		if n.Username, err = randomLandingString(10, "abcdefghijklmnopqrstuvwxyz0123456789"); err != nil {
			return err
		}
		if n.Password, err = randomLandingString(24, landingAlnum); err != nil {
			return err
		}
		opts.Transport = MieruTransportTCP
	default:
		return errors.New("协议模板无效")
	}
	raw, _ := json.Marshal(opts)
	n.ProtocolOpts = string(raw)
	return nil
}

// fillSharedExtraProtocol adds the contract object of an extra-protocol node.
func fillSharedExtraProtocol(n model.LandingNode, d *landingcustom.Node) {
	o := LandingNodeOpts(&n)
	switch n.Protocol {
	case landingcustom.ProtocolAnyTLS:
		d.AnyTLS = &landingcustom.AnyTLS{Password: n.Password, Padding: "default", TLS: landingcustom.AnyTLSTLS{ServerName: o.SNI, CertificatePEM: n.TLSCertPEM, KeyPEM: n.TLSKeyPEM}}
	case landingcustom.ProtocolSnell:
		obfs := o.Obfs
		if obfs == "" {
			obfs = "none"
		}
		d.Snell = &landingcustom.Snell{PSK: n.Password, Version: o.Version, Obfs: obfs, ObfsHost: o.ObfsHost}
	case landingcustom.ProtocolMieru:
		d.Mieru = &landingcustom.Mieru{Username: n.Username, Password: n.Password}
	case landingcustom.ProtocolVLESSEnc:
		d.VLESSEnc = VLESSEncDesired(n)
	}
}

// sharedLandingHosts: the normalized addresses of a shared server.
func sharedLandingHosts(s model.LandingServer) map[string]bool {
	c := SharedLandingCaps(&s)
	out := map[string]bool{}
	for _, h := range []string{c.Hosts.IPv4, c.Hosts.IPv6, c.Hosts.Domain, s.PublicHost} {
		if h = normalizeLandingHost(h); h != "" {
			out[h] = true
		}
	}
	return out
}

// sharedMachineBusyPorts lists ports a new node on shared server s must avoid
// besides its own nodes: Custom's busy_ports (official inbounds, other panels
// such as x-ui) and ports FLVX itself uses on the same machine through an FLVX
// node with the same address (dual-installed machines). Literal address match
// only, no DNS.
func sharedMachineBusyPorts(tx *gorm.DB, s model.LandingServer) (map[int]bool, error) {
	used := map[int]bool{}
	for _, p := range SharedBusyPortList(&s) {
		used[p] = true
	}
	hosts := sharedLandingHosts(s)
	var nodes []model.Node
	if err := tx.Where("is_remote = 0").Find(&nodes).Error; err != nil {
		return nil, err
	}
	for _, n := range nodes {
		match := false
		for h := range landingNodeHosts(model.LandingServer{}, n) {
			match = match || hosts[h]
		}
		if !match {
			continue
		}
		for _, q := range []struct {
			m      interface{}
			column string
			where  string
		}{{&model.ForwardPort{}, "port", "node_id = ?"}, {&model.ChainTunnel{}, "port", "node_id = ? AND port IS NOT NULL"}, {&model.NodeDeployedInbound{}, "listen_port", "node_id = ?"}, {&model.NodeRuntimeResource{}, "port", "node_id = ? AND status <> 'released'"}, {&model.ForwardChainNode{}, "port", "node_id = ?"}, {&model.LineMonitorPort{}, "port", "node_id = ?"}} {
			var ports []int
			if err := tx.Model(q.m).Where(q.where, n.ID).Pluck(q.column, &ports).Error; err != nil {
				return nil, err
			}
			for _, p := range ports {
				used[p] = true
			}
		}
		// Plan 265: the machine's LeiKwan client ports (row already loaded; + plan 431 手机中转).
		lkReserved, err := leiKwanNodeReservedTx(tx, n.ID, n.LeiKwanForwards)
		if err != nil {
			return nil, err
		}
		for p := range lkReserved {
			used[p] = true
		}
	}
	return used, nil
}

// sharedLandingPortsOnNodeHost is the reverse direction: forward ports picked
// on an FLVX node must avoid shared landing nodes on the same machine.
func sharedLandingPortsOnNodeHost(tx *gorm.DB, nodeID int64) ([]int, error) {
	var servers []model.LandingServer
	if err := tx.Where("source = ?", "shared").Find(&servers).Error; err != nil || len(servers) == 0 {
		return nil, err
	}
	var node model.Node
	if err := tx.First(&node, nodeID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	own := landingNodeHosts(model.LandingServer{}, node)
	var ports []int
	for _, s := range servers {
		match := false
		for h := range sharedLandingHosts(s) {
			match = match || own[h]
		}
		if !match {
			continue
		}
		var p []int
		if err := tx.Model(&model.LandingNode{}).Where("landing_server_id = ?", s.ID).Pluck("port", &p).Error; err != nil {
			return nil, err
		}
		ports = append(ports, p...)
	}
	return ports, nil
}

// extraLandingURL: share links where a de facto standard exists.
//   - AnyTLS: anytls://<password>@host:port/?sni=..&insecure=1#name (the URI
//     scheme has no pinning parameter, so link importers must accept the
//     self-signed certificate; the Clash config pins it instead).
//   - Mieru:  mierus://user:pass@host?multiplexing=..&port=P&profile=..&protocol=TCP#name
//     (always TCP, plan 439)
//   - Snell:  none (empty string); Surge / Clash configs are given instead.
func extraLandingURL(n model.LandingNode, host string, port int) string {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	o := LandingNodeOpts(&n)
	switch n.Protocol {
	case landingcustom.ProtocolAnyTLS:
		q := url.Values{"insecure": {"1"}}
		if o.SNI != "" {
			q.Set("sni", o.SNI)
		}
		// Userinfo escaping also covers ':' '@' '/' '?' (PathEscape kept ':'
		// and '@', breaking links for such credentials, QA R8).
		return "anytls://" + url.User(n.Password).String() + "@" + net.JoinHostPort(host, strconv.Itoa(port)) + "/?" + q.Encode() + "#" + url.PathEscape(n.Name)
	case landingcustom.ProtocolMieru:
		h := host
		if strings.Contains(h, ":") {
			h = "[" + h + "]"
		}
		q := url.Values{"multiplexing": {"MULTIPLEXING_LOW"}, "port": {strconv.Itoa(port)}, "profile": {n.Name}, "protocol": {MieruTransportTCP}}
		return "mierus://" + url.UserPassword(n.Username, n.Password).String() + "@" + h + "?" + q.Encode() + "#" + url.PathEscape(n.Name)
	}
	return ""
}

// yamlString quotes a value as a YAML double-quoted scalar (JSON quoting is
// valid YAML), so names with spaces, colons or non-ASCII never break it.
func yamlString(v string) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// SnellSurgeNoTLSObfs explains why a Snell node has no Surge line: Surge's
// Snell v4 / v5 only know HTTP obfuscation (manual.nssurge.com, policies /
// Snell: "v4 and v5: http only"). Plan 193.
const SnellSurgeNoTLSObfs = "Surge 的 Snell v4/v5 不支持 TLS 混淆，这个节点没有 Surge 配置（Surfboard、Clash / mihomo 可以用）"

// LandingClientConfigs returns the Clash (mihomo) proxy entry and, for Snell,
// the Surge proxy line, or why there is none (surgeNote). udp follows the
// share's capability for the protocol.
func LandingClientConfigs(n model.LandingNode, host string, port int, udp bool) (clash, surge, surgeNote string) {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if isVLESSEnc(n.Protocol) {
		// Plan 253: mihomo's encryption field; Surge has no VLESS.
		return vlessEncClash(n, host, port, udp), "", ""
	}
	o := LandingNodeOpts(&n)
	var b strings.Builder
	line := func(format string, args ...interface{}) { b.WriteString(fmt.Sprintf(format, args...) + "\n") }
	line("- name: %s", yamlString(n.Name))
	switch n.Protocol {
	case landingcustom.ProtocolAnyTLS:
		line("  type: anytls")
		line("  server: %s", yamlString(host))
		line("  port: %d", port)
		line("  password: %s", yamlString(n.Password))
		if o.SNI != "" {
			line("  sni: %s", yamlString(o.SNI))
		}
		line("  fingerprint: %s", yamlString(n.CertSHA256))
		line("  client-fingerprint: chrome")
		line("  udp: %t", udp)
		// Plan 250: the Surge line (Surge has no VLESS; AnyTLS is its way in),
		// the same line the Surge subscription renders, certificate pinned.
		if s, ok := sublink.SurgeLine(sublink.Node{Name: n.Name, Extra: &sublink.Extra{Type: landingcustom.ProtocolAnyTLS, Server: host, Port: port, Password: n.Password, SNI: o.SNI, CertSHA256: n.CertSHA256, UDP: udp}}); ok {
			surge = s
		}
		return strings.TrimRight(b.String(), "\n"), surge, ""
	case landingcustom.ProtocolSnell:
		version := o.Version
		if version == 0 {
			version = 4
		}
		line("  type: snell")
		line("  server: %s", yamlString(host))
		line("  port: %d", port)
		line("  psk: %s", yamlString(n.Password))
		line("  version: %d", version)
		line("  udp: %t", udp)
		if o.Obfs == "http" || o.Obfs == "tls" {
			line("  obfs-opts:")
			line("    mode: %s", o.Obfs)
			line("    host: %s", yamlString(o.ObfsHost))
		}
		clash = strings.TrimRight(b.String(), "\n")
		if o.Obfs == "tls" && version >= 4 {
			return clash, "", SnellSurgeNoTLSObfs
		}
		name := strings.NewReplacer(",", " ", "=", " ", "\n", " ", "\r", " ").Replace(n.Name)
		surge = fmt.Sprintf("%s = snell, %s, %d, psk=%s, version=%d", strings.TrimSpace(name), host, port, n.Password, version)
		if o.Obfs == "http" {
			surge += ", obfs=http, obfs-host=" + o.ObfsHost
		}
		return clash, surge, ""
	case landingcustom.ProtocolMieru:
		line("  type: mieru")
		line("  server: %s", yamlString(host))
		line("  port: %d", port)
		line("  transport: %s", MieruTransportTCP)
		line("  username: %s", yamlString(n.Username))
		line("  password: %s", yamlString(n.Password))
		line("  multiplexing: MULTIPLEXING_LOW")
	default:
		return "", "", ""
	}
	return strings.TrimRight(b.String(), "\n"), "", ""
}
