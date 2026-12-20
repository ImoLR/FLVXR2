// Package landingcustom implements only the Custom FLVX v1 tenant contract.
package landingcustom

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/landingegress"
)

const DefaultBaseURL = "https://mmwxc.imgamer.top"
const Prefix = "/api/custom/flvx/v1"

type Hosts struct {
	IPv4   string `json:"ipv4"`
	IPv6   string `json:"ipv6"`
	Domain string `json:"domain"`
}
type Core struct {
	State   string `json:"state"`
	Version string `json:"version"`
	Epoch   string `json:"epoch"`
}
type Share struct {
	ID             int64    `json:"server_id"`
	Name           string   `json:"name"`
	Hosts          Hosts    `json:"hosts"`
	Status         string   `json:"status"`
	PortMin        int      `json:"port_min"`
	PortMax        int      `json:"port_max"`
	TrafficLimit   int64    `json:"traffic_limit_bytes"`
	TrafficUsed    int64    `json:"traffic_used_bytes"`
	ResetDay       int      `json:"reset_day"`
	MaxConnections int      `json:"max_connections"`
	Connections    int      `json:"connections"`
	ShareUntil     *int64   `json:"share_until"`
	Core           Core     `json:"core"`
	Protocols      []string `json:"protocols"`
	DualInstall    bool     `json:"dual_install"`
	// Egress is Custom's landing-egress capability; absent on Custom versions
	// without outbound/routing support (contract landing-egress-v1).
	Egress *ShareEgress `json:"egress,omitempty"`
	// Contract landing-protocols-v1. ProtocolCaps advertises AnyTLS / Snell /
	// Mieru for this share (absent = not supported: FLVX hides them; Protocols
	// above stays the v1 list so older FLVX versions are unaffected).
	// ServerMode is the official server mode, shown as information only.
	// BusyPorts are ports inside the share range already taken on the machine
	// (official inbounds, other panels); FLVX never picks them for new nodes.
	ProtocolCaps *ProtocolCaps `json:"protocol_caps,omitempty"`
	ServerMode   string        `json:"server_mode,omitempty"`
	BusyPorts    []int         `json:"busy_ports,omitempty"`
	// Contract landing-conn-mode-v1: the share's Helper applies a node's
	// 仅入站 limit (Node.ConnMode "inbound" → Core max_inbound_connections)
	// and reports NodeStatus.InboundConnections. Absent = every node limit is
	// 入站+出站 (max_total_connections), as before.
	ConnModes *ShareConnModes `json:"conn_modes,omitempty"`
	// Contract landing-reality-guard-v1 (plan 129): present only while this
	// share's Helper renders the Reality guard; absent = FLVX sends no
	// reality_guard field and the share behaves exactly as before.
	RealityGuard *ShareRealityGuard `json:"reality_guard,omitempty"`
	// Contract landing-user-limits-v1 (plan 158): present only while this
	// share's Helper groups the FLVX Core instance's nodes per user (Core
	// management groups), applies node limits as 入站 (conn_mode "inbound")
	// and reports per-user inbound usage. Absent = FLVX sends nothing new and
	// does not count this share in user totals (today's behaviour).
	UserLimits *ShareUserLimits `json:"user_limits,omitempty"`
	// Contract landing-scan-guard-v1 §9 (plan 205): present only while this
	// share's Helper and FLVX Core run 禁止端口扫描. Absent = FLVX sends no
	// scan_guard and shows 「共享服务器暂不支持」 (today's behaviour).
	ScanGuard *ShareScanGuard `json:"scan_guard,omitempty"`
	// Contract landing-node-total-v1 (plan 211): present only while this
	// share's Helper applies Node.MaxTotalConnections (Core port
	// max_total_connections) next to an inbound limit and reports
	// NodeStatus.TCP. Absent = FLVX sends a node total only the old way
	// (max_connections without conn_mode, when the node has no 入站 limit).
	NodeTotal *ShareNodeTotal `json:"node_total,omitempty"`
	// Contract reality-pick-v1 (plan 227): the share's Helper runs 测速
	// (POST /shares/{id}/reality-probe) / pins Reality dests to the fastest IP
	// and reports them in status. Absent = 「需要妙妙屋升级后才能测速」.
	RealityProbe *ShareVersions `json:"reality_probe,omitempty"`
	RealityPin   *ShareVersions `json:"reality_pin,omitempty"`
}

// NodeTotalVersion is the landing-node-total contract version FLVX speaks.
const NodeTotalVersion = 1

// ShareNodeTotal is the share list's node_total capability object.
type ShareNodeTotal struct {
	Versions []int `json:"versions"`
}

// Supports reports whether the share accepts node-total contract version v.
func (n *ShareNodeTotal) Supports(v int) bool {
	return n != nil && containsInt(n.Versions, v)
}

// ScanGuardVersion is the landing-scan-guard contract version FLVX speaks.
const ScanGuardVersion = 1

// ShareScanGuard is the share list's scan_guard capability object.
type ShareScanGuard struct {
	Versions []int `json:"versions"`
}

// Supports reports whether the share accepts scan-guard contract version v.
func (g *ShareScanGuard) Supports(v int) bool {
	return g != nil && containsInt(g.Versions, v)
}

// ScanGuardReport is the share's 禁止端口扫描 report relayed by Custom (the
// native agent's Status.scan_guard): state off | on | core_update | error,
// the Core hits FLVX has not recorded (seq > seen, oldest first) and the tags
// the shared Core blocks right now. A malformed object decodes to the zero
// value (Valid = false) so it never fails the status poll (billing).
type ScanGuardReport struct {
	State   string         `json:"state"`
	Error   string         `json:"error,omitempty"`
	Hits    []ScanGuardHit `json:"hits"`
	Blocked []string       `json:"blocked"`
}

// ScanGuardHit is one Core hit. ID is the FLVX node id (a string in this API;
// a number is accepted too); InboundTag = "flvxl-" + ID.
type ScanGuardHit struct {
	ID         ScanHitID `json:"id"`
	InboundTag string    `json:"inbound_tag"`
	Type       string    `json:"type"`
	Count      int       `json:"count"`
	Port       int       `json:"port"`
	Host       string    `json:"host"`
	WindowS    int       `json:"window_s"`
	At         time.Time `json:"at"`
	Seq        int64     `json:"seq"`
}

// ScanHitID accepts the node id as a JSON string or number; anything else
// decodes to "" (that hit is then dropped, never the whole report).
type ScanHitID string

func (id *ScanHitID) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*id = ScanHitID(s)
		return nil
	}
	var n json.Number
	if json.Unmarshal(b, &n) == nil {
		*id = ScanHitID(n.String())
		return nil
	}
	*id = ""
	return nil
}

// Report bounds (contract §9.3: ≤ 256 hits; seq ≤ 2^53−1).
const (
	scanGuardMaxHits = 256
	scanGuardMaxSeq  = 9007199254740991
)

func (g *ScanGuardReport) UnmarshalJSON(b []byte) error {
	var raw struct {
		State   string            `json:"state"`
		Error   string            `json:"error"`
		Hits    []json.RawMessage `json:"hits"`
		Blocked []string          `json:"blocked"`
	}
	if json.Unmarshal(b, &raw) != nil {
		*g = ScanGuardReport{}
		return nil
	}
	*g = ScanGuardReport{State: raw.State, Error: raw.Error, Hits: []ScanGuardHit{}, Blocked: raw.Blocked}
	// One hit with a wrong type is dropped on its own (sanitize drops the
	// incomplete ones), never the whole report.
	for _, h := range raw.Hits {
		var hit ScanGuardHit
		if json.Unmarshal(h, &hit) == nil {
			g.Hits = append(g.Hits, hit)
		}
	}
	return nil
}

// Valid reports a known state.
func (g *ScanGuardReport) Valid() bool {
	if g == nil {
		return false
	}
	switch g.State {
	case "off", "on", "core_update", "error":
		return true
	}
	return false
}

// sanitize keeps at most 256 well-formed hits (tag "flvxl-<id>", seq in
// 1..2^53−1) and bounds the texts; the tag is derived from id when absent.
func (g *ScanGuardReport) sanitize() {
	if len(g.Error) > 200 {
		g.Error = g.Error[:200]
	}
	hits := make([]ScanGuardHit, 0, min(len(g.Hits), scanGuardMaxHits))
	for _, h := range g.Hits {
		if len(hits) >= scanGuardMaxHits {
			break
		}
		if h.InboundTag == "" && h.ID != "" {
			h.InboundTag = "flvxl-" + string(h.ID)
		}
		id, err := strconv.ParseInt(strings.TrimPrefix(h.InboundTag, "flvxl-"), 10, 64)
		if err != nil || id <= 0 || h.InboundTag != "flvxl-"+strconv.FormatInt(id, 10) || h.Seq <= 0 || h.Seq > scanGuardMaxSeq {
			continue
		}
		hits = append(hits, h)
	}
	g.Hits = hits
	if len(g.Blocked) > 1000 {
		g.Blocked = g.Blocked[:1000]
	}
}

// UserLimitsVersion is the landing-user-limits contract version FLVX speaks.
const UserLimitsVersion = 1

// UserLimitsRateVersion (plan 159, contract §7): the share also applies a
// per-user 速率 (`users[].max_rate_mbps`). Advertised as an extra version
// next to 1 ({"versions":[1,2]}).
const UserLimitsRateVersion = 2

// ShareUserLimits is the share list's user_limits capability object.
type ShareUserLimits struct {
	Versions []int `json:"versions"`
}

// Supports reports whether the share accepts user-limits contract version v.
func (u *ShareUserLimits) Supports(v int) bool {
	return u != nil && containsInt(u.Versions, v)
}

// RealityGuardVersion is the landing-reality-guard contract version FLVX speaks.
const RealityGuardVersion = 1

// ShareRealityGuard is the share list's reality_guard capability object.
type ShareRealityGuard struct {
	Versions []int `json:"versions"`
}

// Supports reports whether the share accepts guard contract version v.
func (g *ShareRealityGuard) Supports(v int) bool {
	return g != nil && containsInt(g.Versions, v)
}

// RealityGuardStatus is the Helper's guard report relayed by Custom: state
// on | restart_required | error and the number of guarded nodes. Absent =
// the guard is not asked for, or the share has no VLESS Reality node.
type RealityGuardStatus struct {
	State string `json:"state"`
	Nodes int    `json:"nodes"`
}

// ConnModeVersion is the landing-conn-mode contract version FLVX speaks.
const ConnModeVersion = 1

// ConnModeInbound is the only non-default Node.ConnMode value: the node's
// max_connections counts accepted client connections only.
const ConnModeInbound = "inbound"

// ShareConnModes is the share list's conn_modes object.
type ShareConnModes struct {
	Versions []int `json:"versions"`
}

// Supports reports whether the share accepts conn-mode contract version v.
func (c *ShareConnModes) Supports(v int) bool {
	return c != nil && containsInt(c.Versions, v)
}

// Extra landing protocols of contract landing-protocols-v1.
const (
	ProtocolAnyTLS = "anytls"
	ProtocolSnell  = "snell"
	ProtocolMieru  = "mieru"
)

// ExtraProtocols lists them in display order.
var ExtraProtocols = []string{ProtocolAnyTLS, ProtocolSnell, ProtocolMieru}

// IsExtraProtocol reports whether p is one of the contract's extra protocols.
func IsExtraProtocol(p string) bool {
	return p == ProtocolAnyTLS || p == ProtocolSnell || p == ProtocolMieru
}

// ProtocolVLESSEnc (plan 253) is VLESS Encryption (mlkem768x25519plus, raw
// TCP, no TLS). Unlike the extras it also runs on native FLVX landings; on a
// share it is advertised through the same ProtocolCaps.
const ProtocolVLESSEnc = "vless_enc"

// CapProtocols: every protocol a share must advertise in ProtocolCaps.
var CapProtocols = []string{ProtocolAnyTLS, ProtocolSnell, ProtocolMieru, ProtocolVLESSEnc}

// IsCapProtocol reports whether a share needs a ProtocolCaps entry for p.
func IsCapProtocol(p string) bool { return IsExtraProtocol(p) || p == ProtocolVLESSEnc }

// ProtocolCaps: Versions are the contract versions the share accepts (FLVX
// requires 1); Protocols holds one entry per protocol the share's Helper and
// FLVX Core can render AND account for.
type ProtocolCaps struct {
	Versions  []int                  `json:"versions"`
	Protocols map[string]ProtocolCap `json:"protocols"`
}

// ProtocolCap: UDP = UDP relay of that protocol works on the share's Core
// (client configs enable UDP only then). Versions / Obfs (Snell) and
// Transports (Mieru) restrict the per-node options; empty = contract default
// (Snell versions 4 and 5, obfs none/http/tls; Mieru TCP and UDP). FLVX
// itself uses Mieru over TCP only (plan 439): a share must allow TCP.
type ProtocolCap struct {
	UDP        bool     `json:"udp"`
	Versions   []int    `json:"versions,omitempty"`
	Obfs       []string `json:"obfs,omitempty"`
	Transports []string `json:"transports,omitempty"`
}

// Supports returns the capability of protocol p, if advertised under v1.
func (c *ProtocolCaps) Supports(p string) (ProtocolCap, bool) {
	if c == nil || !IsCapProtocol(p) {
		return ProtocolCap{}, false
	}
	ok := false
	for _, v := range c.Versions {
		ok = ok || v == 1
	}
	if !ok {
		return ProtocolCap{}, false
	}
	cp, found := c.Protocols[p]
	return cp, found
}

// AllowsSnellVersion / AllowsObfs / AllowsTransport apply the contract
// defaults when the list is empty.
func (c ProtocolCap) AllowsSnellVersion(v int) bool {
	if v != 4 && v != 5 {
		return false
	}
	return len(c.Versions) == 0 || containsInt(c.Versions, v)
}
func (c ProtocolCap) AllowsObfs(mode string) bool {
	if mode != "none" && mode != "http" && mode != "tls" {
		return false
	}
	return len(c.Obfs) == 0 || containsString(c.Obfs, mode)
}
func (c ProtocolCap) AllowsTransport(t string) bool {
	if t != "TCP" && t != "UDP" {
		return false
	}
	return len(c.Transports) == 0 || containsString(c.Transports, t)
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Sanitize bounds the optional landing-protocols-v1 fields of a share read
// from Custom: unknown protocols and option values are dropped, busy ports are
// kept only inside the share's port range (deduplicated, at most 4096), and an
// unexpected server mode is cleared. A malformed optional field never fails
// the share list (the v1 fields keep their strict checks).
func (s *Share) Sanitize() {
	if s.ProtocolCaps != nil {
		caps := &ProtocolCaps{Versions: []int{}, Protocols: map[string]ProtocolCap{}}
		for _, v := range s.ProtocolCaps.Versions {
			if v > 0 && v < 1000 && !containsInt(caps.Versions, v) && len(caps.Versions) < 8 {
				caps.Versions = append(caps.Versions, v)
			}
		}
		for _, p := range CapProtocols {
			cp, ok := s.ProtocolCaps.Protocols[p]
			if !ok {
				continue
			}
			clean := ProtocolCap{UDP: cp.UDP}
			if p == ProtocolVLESSEnc {
				// Plan 253: versions = the vless_enc object versions the Helper
				// renders; empty = 1. A list without 1 is nothing FLVX can send.
				if len(cp.Versions) > 0 && !containsInt(cp.Versions, VLESSEncVersion) {
					continue
				}
				if len(cp.Versions) > 0 {
					clean.Versions = []int{VLESSEncVersion}
				}
			}
			if p == ProtocolSnell {
				for _, v := range cp.Versions {
					if (v == 4 || v == 5) && !containsInt(clean.Versions, v) {
						clean.Versions = append(clean.Versions, v)
					}
				}
				for _, o := range cp.Obfs {
					if (o == "none" || o == "http" || o == "tls") && !containsString(clean.Obfs, o) {
						clean.Obfs = append(clean.Obfs, o)
					}
				}
				// An explicit list without any known value supports nothing usable.
				if (len(cp.Versions) > 0 && len(clean.Versions) == 0) || (len(cp.Obfs) > 0 && len(clean.Obfs) == 0) {
					continue
				}
			}
			if p == ProtocolMieru {
				for _, t := range cp.Transports {
					if (t == "TCP" || t == "UDP") && !containsString(clean.Transports, t) {
						clean.Transports = append(clean.Transports, t)
					}
				}
				if len(cp.Transports) > 0 && len(clean.Transports) == 0 {
					continue
				}
			}
			caps.Protocols[p] = clean
		}
		s.ProtocolCaps = caps
		if len(caps.Protocols) == 0 || !containsInt(caps.Versions, 1) {
			s.ProtocolCaps = nil
		}
	}
	if len(s.BusyPorts) > 0 {
		seen := map[int]bool{}
		ports := make([]int, 0, len(s.BusyPorts))
		for _, p := range s.BusyPorts {
			if p >= s.PortMin && p <= s.PortMax && !seen[p] && len(ports) < 4096 {
				seen[p] = true
				ports = append(ports, p)
			}
		}
		s.BusyPorts = ports
		if len(ports) == 0 {
			s.BusyPorts = nil
		}
	}
	switch s.ServerMode {
	case "", "embedded", "external":
	default:
		s.ServerMode = ""
	}
	if s.ConnModes != nil {
		versions := []int{}
		for _, v := range s.ConnModes.Versions {
			if v > 0 && v < 1000 && !containsInt(versions, v) && len(versions) < 8 {
				versions = append(versions, v)
			}
		}
		s.ConnModes = &ShareConnModes{Versions: versions}
		if len(versions) == 0 {
			s.ConnModes = nil
		}
	}
	if s.RealityGuard != nil {
		versions := []int{}
		for _, v := range s.RealityGuard.Versions {
			if v > 0 && v < 1000 && !containsInt(versions, v) && len(versions) < 8 {
				versions = append(versions, v)
			}
		}
		s.RealityGuard = &ShareRealityGuard{Versions: versions}
		if len(versions) == 0 {
			s.RealityGuard = nil
		}
	}
	if s.UserLimits != nil {
		versions := []int{}
		for _, v := range s.UserLimits.Versions {
			if v > 0 && v < 1000 && !containsInt(versions, v) && len(versions) < 8 {
				versions = append(versions, v)
			}
		}
		s.UserLimits = &ShareUserLimits{Versions: versions}
		if len(versions) == 0 {
			s.UserLimits = nil
		}
	}
	if s.NodeTotal != nil {
		versions := []int{}
		for _, v := range s.NodeTotal.Versions {
			if v > 0 && v < 1000 && !containsInt(versions, v) && len(versions) < 8 {
				versions = append(versions, v)
			}
		}
		s.NodeTotal = &ShareNodeTotal{Versions: versions}
		if len(versions) == 0 {
			s.NodeTotal = nil
		}
	}
	s.RealityProbe, s.RealityPin = sanitizeVersions(s.RealityProbe), sanitizeVersions(s.RealityPin)
	if s.ScanGuard != nil {
		versions := []int{}
		for _, v := range s.ScanGuard.Versions {
			if v > 0 && v < 1000 && !containsInt(versions, v) && len(versions) < 8 {
				versions = append(versions, v)
			}
		}
		s.ScanGuard = &ShareScanGuard{Versions: versions}
		if len(versions) == 0 {
			s.ScanGuard = nil
		}
	}
}

type ShareEgress struct {
	Versions []int `json:"versions"`
	Allowed  bool  `json:"allowed"`
	GeoIP    bool  `json:"geoip"`
	GeoSite  bool  `json:"geosite"`
}

// Supports reports whether the share accepts egress plan version v.
func (e *ShareEgress) Supports(v int) bool {
	if e == nil {
		return false
	}
	for _, x := range e.Versions {
		if x == v {
			return true
		}
	}
	return false
}

type Owner struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type SS2022 struct {
	Method    string `json:"method"`
	ServerKey string `json:"server_key"`
	UserKey   string `json:"user_key"`
}
type Reality struct {
	Dest        string   `json:"dest"`
	ServerNames []string `json:"server_names"`
	PrivateKey  string   `json:"private_key"`
	ShortIDs    []string `json:"short_ids"`
}
type VLESS struct {
	UUID    string  `json:"uuid"`
	Flow    string  `json:"flow"`
	Reality Reality `json:"reality"`
}
type Node struct {
	ID             string `json:"id"`
	Owner          Owner  `json:"owner"`
	Name           string `json:"name"`
	Protocol       string `json:"protocol"`
	Port           int    `json:"port"`
	Enabled        bool   `json:"enabled"`
	MaxConnections int    `json:"max_connections"`
	MaxOnlineIPs   int    `json:"max_online_ips"`
	ExpiresAt      *int64 `json:"expires_at"`
	// landing-conn-mode-v1: "inbound" = max_connections counts client
	// connections only; omitted = 入站+出站 (byte-identical for older Custom).
	// Sent only to shares whose ConnModes advertise version 1.
	ConnMode string `json:"conn_mode,omitempty"`
	// landing-node-total-v1 (plan 211): 节点总连接数 = every TCP socket of the
	// node's port in any state (Core port max_total_connections), applied
	// next to an inbound max_connections. Omitted when 0 (byte-identical
	// payload); sent only to shares advertising node_total v1.
	MaxTotalConnections int     `json:"max_total_connections,omitempty"`
	SS2022              *SS2022 `json:"ss2022,omitempty"`
	VLESS               *VLESS  `json:"vless,omitempty"`
	// landing-protocols-v1: exactly one object, matching Protocol. Only sent
	// to shares whose ProtocolCaps advertise the protocol.
	AnyTLS *AnyTLS `json:"anytls,omitempty"`
	Snell  *Snell  `json:"snell,omitempty"`
	Mieru  *Mieru  `json:"mieru,omitempty"`
	// Plan 253: VLESS Encryption, only to shares advertising vless_enc.
	VLESSEnc *VLESSEnc `json:"vless_enc,omitempty"`
}

// VLESSEncVersion is the vless_enc object version FLVX sends (plan 253).
const VLESSEncVersion = 1

// VLESSEnc is a VLESS Encryption inbound (plan 253): one client UUID, flow
// xtls-rprx-vision (or empty), and the full Xray server "decryption" string
// (mlkem768x25519plus.<mode>.<ticket>.<keys>); raw TCP, no TLS. The same
// object goes to native agents.
type VLESSEnc struct {
	UUID       string `json:"uuid"`
	Flow       string `json:"flow"`
	Decryption string `json:"decryption"`
}

// AnyTLS over TLS with an FLVX-generated self-signed ECDSA P-256 certificate
// (clients pin its SHA-256). Padding "default" = the AnyTLS standard scheme.
type AnyTLS struct {
	Password string    `json:"password"`
	Padding  string    `json:"padding"`
	TLS      AnyTLSTLS `json:"tls"`
}
type AnyTLSTLS struct {
	ServerName     string `json:"server_name"`
	CertificatePEM string `json:"certificate_pem"`
	KeyPEM         string `json:"key_pem"`
}

// Snell v4/v5; Obfs none|http|tls (ObfsHost required unless none). TCP
// inbound; UDP is Snell's UDP-over-TCP.
type Snell struct {
	PSK      string `json:"psk"`
	Version  int    `json:"version"`
	Obfs     string `json:"obfs"`
	ObfsHost string `json:"obfs_host"`
}

// Mieru: one inbound on the port (the contract's Core also answers UDP
// underlay clients there); FLVX hands out TCP client configs only (plan 439).
type Mieru struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
type Desired struct {
	Revision int64               `json:"revision"`
	Nodes    []Node              `json:"nodes"`
	Egress   *landingegress.Plan `json:"egress,omitempty"`
	// RealityGuard (landing-reality-guard-v1) is the server's 防盗 switch,
	// sent only to shares advertising the capability; absent = off there.
	RealityGuard *bool `json:"reality_guard,omitempty"`
	// ScanGuard (landing-scan-guard-v1 §9.2) is exactly the native agent's
	// Desired.scan_guard (enabled, identities, thresholds, seen), sent only
	// to shares advertising the capability; absent = none of it there.
	ScanGuard map[string]interface{} `json:"scan_guard,omitempty"`
	// RealityPinMarginMs (plan 234, reality_pin v2): the 「Reality 目标 IP」
	// switch margin, sent only when it differs from the default 20 ms.
	RealityPinMarginMs *int `json:"reality_pin_margin_ms,omitempty"`
}
type NodeStatus struct {
	ID            string     `json:"id"`
	State         string     `json:"state"`
	Error         string     `json:"error"`
	UpBytes       int64      `json:"up_bytes"`
	DownBytes     int64      `json:"down_bytes"`
	Connections   int        `json:"connections"`
	OnlineIPCount *int       `json:"online_ip_count,omitempty"`
	OnlineIPs     []OnlineIP `json:"online_ips,omitempty"`
	// landing-conn-mode-v1: live inbound (client) connections of the node's
	// inbound (Core inbound_current); absent = unknown (older Helper).
	InboundConnections *int `json:"inbound_connections,omitempty"`
	// landing-node-total-v1: the node's sockets by direction and state (same
	// keys as the native agent's counter tcp object); absent = unknown.
	TCP *TCPCounts `json:"tcp,omitempty"`
}

// TCPCounts: inbound (client side) and outbound sockets of a landing node's
// port in any state, and how many of all of them are ESTABLISHED / TIME_WAIT
// / CLOSE_WAIT (native agent counter tcp, landing-node-total-v1 status).
type TCPCounts struct {
	Inbound     int64 `json:"inbound"`
	Outbound    int64 `json:"outbound"`
	Established int64 `json:"established"`
	TimeWait    int64 `json:"time_wait"`
	CloseWait   int64 `json:"close_wait"`
}

// Valid: no negative counts, states within the sockets counted.
func (c *TCPCounts) Valid() bool {
	return c != nil && c.Inbound >= 0 && c.Outbound >= 0 && c.Established >= 0 && c.TimeWait >= 0 && c.CloseWait >= 0 &&
		c.Established+c.TimeWait+c.CloseWait <= c.Inbound+c.Outbound
}

type OnlineIP struct {
	IP          string `json:"ip"`
	Connections int    `json:"connections"`
}
type Status struct {
	AppliedRevision int64         `json:"applied_revision"`
	Core            Core          `json:"core"`
	Nodes           []NodeStatus  `json:"nodes"`
	TrafficUsed     int64         `json:"share_traffic_used_bytes"`
	CollectedAt     int64         `json:"collected_at"`
	Egress          *EgressStatus `json:"egress,omitempty"`
	// Machine is the shared server's whole-machine connection state (contract
	// machine-protect-v1); absent (older Custom/Helper) = unknown.
	Machine *Machine `json:"machine,omitempty"`
	// RealityGuard (landing-reality-guard-v1); a malformed or unknown report
	// is dropped (Client.Status) instead of failing the poll.
	RealityGuard *RealityGuardStatus `json:"reality_guard,omitempty"`
	// ScanGuard (landing-scan-guard-v1 §9.3); a malformed or unknown report
	// is dropped (Client.Status) instead of failing the poll.
	ScanGuard *ScanGuardReport `json:"scan_guard,omitempty"`
	// RealityPins (reality-pick-v1 §3), tolerant decode.
	RealityPins RealityPins `json:"reality_pins,omitempty"`
}

// UnmarshalJSON never fails: a malformed optional guard object must not stop
// the status poll (billing); Valid then rejects it.
func (g *RealityGuardStatus) UnmarshalJSON(b []byte) error {
	type plain RealityGuardStatus
	var v plain
	if json.Unmarshal(b, &v) != nil {
		*g = RealityGuardStatus{}
		return nil
	}
	*g = RealityGuardStatus(v)
	return nil
}

// Valid reports a known state with a bounded node count.
func (g *RealityGuardStatus) Valid() bool {
	return g != nil && (g.State == "on" || g.State == "restart_required" || g.State == "error") && g.Nodes >= 0 && g.Nodes <= 1000
}

// MachineConns: every TCP+UDP socket row of the server (all states), the number
// the mmwx server card shows; same keys as the FLVX agent's machine_conns.
type MachineConns struct {
	Total       int64 `json:"total"`
	TCP         int64 `json:"tcp"`
	UDP         int64 `json:"udp"`
	Established int64 `json:"established"`
	TimeWait    int64 `json:"time_wait"`
	CloseWait   int64 `json:"close_wait"`
	OtherTCP    int64 `json:"other_tcp"`
}

// MachineProtect: the server's machine protection; same keys as the FLVX agent's
// machine_protect. Null numbers = not set.
type MachineProtect struct {
	Owner            string `json:"owner"`
	Enabled          bool   `json:"enabled"`
	MaxTotal         *int64 `json:"max_total"`
	TWBuckets        *int64 `json:"tw_buckets"`
	CloseWaitSeconds *int64 `json:"close_wait_seconds"`
	Blocking         bool   `json:"blocking"`
	DroppedTotal     int64  `json:"dropped_total"`
}

// Machine is {"conns": {...}, "protect": {...}, "updated_at": RFC3339}; the
// spellings "machine_conns" / "machine_protect" are accepted as well.
type Machine struct {
	Conns     *MachineConns   `json:"conns,omitempty"`
	Protect   *MachineProtect `json:"protect,omitempty"`
	UpdatedAt string          `json:"updated_at,omitempty"`
}

func (m *Machine) UnmarshalJSON(b []byte) error {
	var raw struct {
		Conns          *MachineConns   `json:"conns"`
		Protect        *MachineProtect `json:"protect"`
		MachineConns   *MachineConns   `json:"machine_conns"`
		MachineProtect *MachineProtect `json:"machine_protect"`
		UpdatedAt      string          `json:"updated_at"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		// A malformed optional object must never fail the status poll (billing).
		*m = Machine{}
		return nil
	}
	*m = Machine{Conns: raw.Conns, Protect: raw.Protect, UpdatedAt: raw.UpdatedAt}
	if m.Conns == nil {
		m.Conns = raw.MachineConns
	}
	if m.Protect == nil {
		m.Protect = raw.MachineProtect
	}
	return nil
}

// EgressStatus is Custom's report of the applied egress plan.
type EgressStatus struct {
	State           string   `json:"state"` // none | applied | error
	Error           string   `json:"error,omitempty"`
	AppliedRevision int64    `json:"applied_revision"`
	Warnings        []string `json:"warnings,omitempty"`
}
type LandingHosts struct {
	Native []string `json:"native_landing_hosts"`
	Nodes  []string `json:"flvx_node_hosts"`
}
type ValidationError struct {
	NodeID  string `json:"node_id"`
	Field   string `json:"field"`
	Message string `json:"message"`
}
type APIError struct {
	Status   int
	Code     string
	Problems []ValidationError
}

// Known Custom error codes map to specific, actionable text. Only the code is
// used (never the remote message), so nothing remote is echoed into the UI.
var apiErrorText = map[string]string{
	"native_landing":         "妙妙屋拒绝：该服务器已启用 FLVX 自有落地，不能同时共享",
	"host_resolution":        "妙妙屋暂时无法解析/核验该服务器或 FLVX 节点地址（DNS），恢复后自动重试",
	"official_ports_unknown": "妙妙屋端暂时读取不到该服务器的官方入站端口（官方面板/Helper 未上报），恢复后自动重试",
	"share_inactive":         "妙妙屋端该共享已暂停或撤销，不接受节点配置",
	"share_revoked":          "妙妙屋端该共享已撤销",
	"revision_conflict":      "妙妙屋拒绝：配置版本冲突（妙妙屋端已有同号或更新的版本），请联系管理员检查",
	"invalid_hosts":          "妙妙屋无法解析 FLVX 节点地址，请检查节点的域名/IP 设置",
	"helper_outdated":        "妙妙屋端尚未就绪：该服务器的 Helper 需升级",
	"unsupported":            "妙妙屋端尚未就绪：该服务器的 Helper 不支持 FLVX 共享，需升级",
	"helper_unsupported":     "妙妙屋端尚未就绪：该服务器的 Helper 不支持 FLVX 共享，需升级",
	"unavailable":            "妙妙屋端存储或服务器清单暂不可用",
	"not_found":              "妙妙屋端找不到该共享（可能已删除）",
	"unauthorized":           "妙妙屋接入令牌无效或已撤销",
}

// IsNotFound: Custom answered 404 with its own `not_found` code (its share row
// for that server is gone). A bare 404 (proxy, wrong base URL) does not count.
func IsNotFound(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusNotFound && e.Code == "not_found"
}

func (e *APIError) Error() string {
	if text, ok := apiErrorText[e.Code]; ok {
		return text
	}
	code := ""
	if e.Code != "" && len(e.Code) <= 40 && strings.Trim(e.Code, "abcdefghijklmnopqrstuvwxyz0123456789_") == "" {
		code = "，" + e.Code
	}
	switch e.Status {
	case 401, 403:
		return "妙妙屋接入令牌无效或已撤销"
	case 422:
		if code == "" {
			return "妙妙屋拒绝节点配置，请检查节点错误"
		}
		return fmt.Sprintf("妙妙屋拒绝配置（HTTP 422%s）", code)
	case 409:
		if code == "" {
			return "妙妙屋暂未接受配置（共享状态、地址解析或版本冲突）"
		}
		return fmt.Sprintf("妙妙屋暂未接受配置（HTTP 409%s）", code)
	default:
		return fmt.Sprintf("妙妙屋同步异常（HTTP %d%s）", e.Status, code)
	}
}

// Base URLs cannot carry credentials, query strings or fragments. Local HTTP is
// useful for the isolated contract lab; deployments use HTTPS.
func NormalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		raw = DefaultBaseURL
	}
	raw = strings.TrimSuffix(raw, Prefix)
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("妙妙屋地址必须是无凭据的 HTTP(S) 基础地址")
	}
	if u.Scheme == "http" {
		ip := net.ParseIP(u.Hostname())
		if u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", errors.New("妙妙屋非本机地址必须使用 HTTPS")
		}
	}
	return u.String(), nil
}

type Client struct {
	base, token string
	http        *http.Client
}

func New(base, token string) (*Client, error) {
	base, err := NormalizeBaseURL(base)
	if err != nil {
		return nil, err
	}
	if token == "" || len(token) > 240 || strings.ContainsAny(token, "\r\n \t") {
		return nil, errors.New("请配置妙妙屋接入令牌")
	}
	return &Client{base: base, token: token, http: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *Client) request(ctx context.Context, method, path string, body, out any) error {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return errors.New("妙妙屋请求编码失败")
		}
	}
	if len(data) > 2<<20 {
		return errors.New("妙妙屋期望状态超过 2 MiB 上限")
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+Prefix+path, bytes.NewReader(data))
	if err != nil {
		return errors.New("妙妙屋请求无效")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	// Never expose URL errors, headers, response bodies or structured credentials:
	// the error carries only its class (plan 271: distinct text per class).
	if err != nil {
		return &TransportError{Class: classifyTransport(err), cause: err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil {
		class := classifyTransport(err)
		if class == ClassNet {
			class = ClassRead
		}
		return &TransportError{Class: class, cause: err}
	}
	if len(raw) > 4<<20 {
		return errors.New("妙妙屋响应读取失败")
	}
	if resp.StatusCode != http.StatusOK {
		e := &APIError{Status: resp.StatusCode}
		var v struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
			Errors []ValidationError `json:"errors"`
		}
		if json.Unmarshal(raw, &v) == nil {
			e.Code = v.Error.Code
			// Field-specific messages are generated locally: a remote echo must not leak
			// the integration token, SS keys, UUID or Reality private key into the UI/log.
			for _, p := range v.Errors {
				field := validationFieldLabel(p.Field)
				e.Problems = append(e.Problems, ValidationError{NodeID: p.NodeID, Field: field, Message: "妙妙屋校验失败：" + field + "不符合共享约束"})
			}
		}
		return e
	}
	if out != nil && json.Unmarshal(raw, out) != nil {
		return &TransportError{Class: ClassDecode}
	}
	return nil
}

// validationFieldLabel maps a Custom 422 field path to the local label shown
// in the UI (the remote message itself is never shown).
func validationFieldLabel(name string) string {
	switch name {
	case "port":
		return "端口"
	case "protocol":
		return "协议"
	case "max_connections":
		return "连接上限"
	case "max_online_ips":
		return "在线 IP 上限"
	case "expires_at":
		return "有效期"
	case "name":
		return "名称"
	case "owner":
		return "用户"
	case "ss2022", "vless":
		return "协议凭据"
	}
	// landing-protocols-v1 reports e.g. "snell.version", "anytls.tls".
	for _, proto := range CapProtocols {
		if name == proto || strings.HasPrefix(name, proto+".") {
			return "协议凭据"
		}
	}
	return "配置"
}
func (c *Client) Shares(ctx context.Context) ([]Share, error) {
	var out struct {
		Shares *[]Share `json:"shares"`
	}
	err := c.request(ctx, http.MethodGet, "/shares", nil, &out)
	if err == nil && out.Shares == nil {
		err = errors.New("妙妙屋共享列表格式错误")
	}
	if err != nil {
		return nil, err
	}
	return *out.Shares, nil
}
func (c *Client) PutDesired(ctx context.Context, id int64, d Desired) error {
	var out struct {
		Revision int64 `json:"accepted_revision"`
	}
	err := c.request(ctx, http.MethodPut, fmt.Sprintf("/shares/%d/desired", id), d, &out)
	if err == nil && out.Revision != d.Revision {
		return errors.New("妙妙屋未确认期望状态版本")
	}
	return err
}
func (c *Client) Status(ctx context.Context, id int64) (Status, error) {
	var out Status
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("/shares/%d/status", id), nil, &out)
	if err == nil && (out.CollectedAt < 0 || out.AppliedRevision < 0 || out.TrafficUsed < 0) {
		err = errors.New("妙妙屋节点状态格式错误")
	}
	// Custom reports an unknown core as stopped; keep booking counters anyway.
	if err == nil && strings.TrimSpace(out.Core.State) == "" {
		out.Core.State = "stopped"
	}
	if out.RealityGuard != nil && !out.RealityGuard.Valid() {
		out.RealityGuard = nil
	}
	if out.ScanGuard != nil {
		if out.ScanGuard.Valid() {
			out.ScanGuard.sanitize()
		} else {
			out.ScanGuard = nil
		}
	}
	return out, err
}
func (c *Client) PutHosts(ctx context.Context, hosts LandingHosts) error {
	return c.request(ctx, http.MethodPut, "/landing-hosts", hosts, nil)
}

// Contract landing-user-limits-v1 (plan 158): per-user budgets for the FLVX
// Core instance of one share, exchanged outside the signed desired state (no
// revision change). null = unlimited, 0 = full, N >= 1 = limit.
type UserLimitsRequest struct {
	Version  int   `json:"version"`
	Sequence int64 `json:"sequence"`
	// Users is authoritative: a user not listed has no per-user limit.
	Users []UserLimitBudget `json:"users"`
}

// UserLimitBudget is one owner's budget (UserID = Node.Owner.ID).
type UserLimitBudget struct {
	UserID string `json:"user_id"`
	// MaxInboundConnections = the user-total budget for this share WITHOUT
	// relayed connections (sources in flvx_node_hosts); the Helper adds its
	// live relay count. ServerMaxInboundConnections = the user's 入站连接数 on
	// this share, everything the Core receives (relays included).
	MaxInboundConnections       *int64 `json:"max_inbound_connections"`
	ServerMaxInboundConnections *int64 `json:"server_max_inbound_connections"`
	// MaxInboundOnlineIPs excludes relay IPs; RelayIPReserve = our nodes that
	// dial this user's nodes here (each keeps an IP slot).
	MaxInboundOnlineIPs *int `json:"max_inbound_online_ips"`
	RelayIPReserve      int  `json:"relay_ip_reserve"`
	// MaxRateMbps (plan 159, version 2 only): the user's 速率 on this share —
	// one limit for all of the user's nodes there, each direction; absent =
	// 不限. Never sent with version 1 (omitempty keeps v1 bodies identical).
	MaxRateMbps *int `json:"max_rate_mbps,omitempty"`
}

// UserLimitsReport is Custom's answer: the newest per-user usage the share's
// Helper reported (≤ one Helper interval old) and the sequence it applies.
type UserLimitsReport struct {
	AppliedSequence int64            `json:"applied_sequence"`
	CollectedAt     int64            `json:"collected_at"`
	Users           []UserLimitUsage `json:"users"`
}

// UserLimitUsage: InboundConnections / OnlineIPs exclude relays (inbound
// from flvx_node_hosts addresses), RelayConnections counts them.
type UserLimitUsage struct {
	UserID             string   `json:"user_id"`
	InboundConnections int      `json:"inbound_connections"`
	RelayConnections   int      `json:"relay_connections"`
	OnlineIPs          []string `json:"online_ips"`
}

// maxUserLimitUsers / maxUserLimitIPs bound what FLVX accepts in a report.
const (
	maxUserLimitUsers = 10000
	maxUserLimitIPs   = 1024
)

// PutUserLimits sends the budgets and returns the latest usage.
func (c *Client) PutUserLimits(ctx context.Context, id int64, req UserLimitsRequest) (UserLimitsReport, error) {
	var out UserLimitsReport
	err := c.request(ctx, http.MethodPut, fmt.Sprintf("/shares/%d/user-limits", id), req, &out)
	if err != nil {
		return UserLimitsReport{}, err
	}
	if out.AppliedSequence < 0 || out.CollectedAt < 0 || len(out.Users) > maxUserLimitUsers {
		return UserLimitsReport{}, errors.New("妙妙屋用户限额回报格式错误")
	}
	users := make([]UserLimitUsage, 0, len(out.Users))
	for _, u := range out.Users {
		if strings.TrimSpace(u.UserID) == "" || u.InboundConnections < 0 || u.RelayConnections < 0 {
			continue
		}
		if len(u.OnlineIPs) > maxUserLimitIPs {
			u.OnlineIPs = u.OnlineIPs[:maxUserLimitIPs]
		}
		ips := make([]string, 0, len(u.OnlineIPs))
		for _, raw := range u.OnlineIPs {
			if ip := net.ParseIP(strings.Trim(strings.TrimSpace(raw), "[]")); ip != nil {
				if v4 := ip.To4(); v4 != nil {
					ip = v4
				}
				ips = append(ips, ip.String())
			}
		}
		u.OnlineIPs = ips
		users = append(users, u)
	}
	out.Users = users
	return out, nil
}
