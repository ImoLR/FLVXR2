package landing

import (
	"net"
	"sort"
	"strconv"
	"strings"
)

// Reality guard (plan 127). REALITY relays every connection whose ClientHello
// it does not authenticate to the node's dest, so anyone can use a landing as
// a free relay to whatever else the dest's IP serves (a CDN edge) by sending
// another SNI. With the guard, dest points at a loopback helper inbound of the
// same Core whose routing only lets the node's own serverNames through to the
// real dest; everything else (other SNI, no SNI, not TLS, no ClientHello
// within the Core's sniffing window) is closed.
//
// Authenticated user data never passes the guard: REALITY only fetches the
// dest's handshake through it (as it fetches it from dest today) and closes
// that connection once the client is authenticated.
//
// The panel assigns one loopback port per (dest, serverNames) group on a
// server, out of the ports it never gives to anything else (plan 422: one port
// per landing node for agents reporting GuardVersion >= 4, so the guard's
// counters are that node's handshake bytes). The guard is
// fail-open: without the routing API, with a failed rule update or a helper
// that cannot listen, the node keeps its real dest (as before plan 127).

// GuardVersion is reported as landing_guard: this agent applies Node.GuardPort
// and builtin plan rules (rendered before chain rules, never withholding).
// Version 2 (plan 134) adds the global layer markers "forced" (any outbound,
// rendered before chain rules) and "global" (any outbound, kept in place);
// neither withholds a node when the plan cannot be applied.
// Version 3 (plan 316) adds the builtin "vendor" rule (屏蔽本机厂商官网):
// block only, rendered right after the safety rule, never withholding, and
// its names also match the sniffed TLS SNI / HTTP Host (see vendor.go).
// Version 4 (plan 422) reports a node's own guard counters
// (Counter.GuardTag / GuardUpBytes / GuardDownBytes) and renders the rules of
// guards with the same dest and serverNames as one allow + one block rule, so
// the panel may give every Reality node its own guard port.
const GuardVersion = 4

const guardTagPrefix = "flvxg-"

func guardTag(port int) string { return guardTagPrefix + strconv.Itoa(port) }

type guardGroup struct {
	Port     int
	Host     string
	DestPort int
	Names    []string // sorted, lower-case
	// Addr is what the guard dials: the pinned fastest IP of Host (plan 227)
	// or Host itself without a pin. Not part of key(): grouping stays by dest.
	Addr string
}

func (g *guardGroup) dialAddress() string {
	if g.Addr != "" {
		return g.Addr
	}
	return g.Host
}

func (g *guardGroup) key() string {
	return net.JoinHostPort(g.Host, strconv.Itoa(g.DestPort)) + "|" + strings.Join(g.Names, ",")
}

// guardOutboundTag is the freedom outbound the guard's allow rules use instead
// of "direct" (plan 137, QA F14). REALITY closes its guard connection as soon
// as it has the dest's handshake, but the outbound's policy decides when the
// dest leg goes: on "direct" (level 0, downlinkOnly 5 s) every new Reality
// connection kept the leg open ~5 s — 2 extra Core sockets, 3 extra /proc/net
// rows (what machine protection counts) and a spliced pipe pair. Level
// guardUserLevel is deliberately not defined in the base config, so the Core
// uses its built-in session (uplinkOnly/downlinkOnly 1 s). Hot-applied through
// the API like the egress outbounds; the Core never restarts for it.
const (
	guardOutboundTag = "flvxg-direct"
	guardUserLevel   = 9
)

func guardOutbound() map[string]any {
	return map[string]any{"tag": guardOutboundTag, "protocol": "freedom",
		"settings": map[string]any{"domainStrategy": "UseIP", "userLevel": guardUserLevel}}
}

// inbound is the loopback helper: TLS sniffing for routing only, so the
// connection always goes to the configured dest, never to the sniffed name.
// With a pin (plan 227) the target is the pinned IP: the allow rule still
// matches the sniffed SNI, and the Core does no DNS lookup per connection.
func (g *guardGroup) inbound() map[string]any {
	return map[string]any{
		"tag": guardTag(g.Port), "listen": "127.0.0.1", "port": g.Port, "protocol": "dokodemo-door",
		"settings": map[string]any{"address": g.dialAddress(), "port": g.DestPort, "network": "tcp"},
		"sniffing": map[string]any{"enabled": true, "destOverride": []string{"tls"}, "routeOnly": true},
	}
}

// rules match only the helper inbound and come before the safety rule: the
// destination is fixed (the dest REALITY already dialed directly before), and
// a domain-only match needs no DNS lookup of the sniffed name.
//
// The allow rule also requires the sniffed protocol "tls": when the dest is a
// domain (every production dest, e.g. www.lovelive-anime.jp:443) and sniffing
// finds no SNI (no-SNI ClientHello, not TLS at all), the Core matches the
// domain rule against the dokodemo target itself, which IS an allowed name —
// without this condition such probes were relayed to the real dest.
func (g *guardGroup) rules() []any {
	tag := guardTag(g.Port)
	domains := make([]string, 0, len(g.Names))
	for _, n := range g.Names {
		domains = append(domains, "full:"+n)
	}
	return []any{
		map[string]any{"type": "field", "ruleTag": tag + "-allow", "inboundTag": []string{tag}, "protocol": []string{"tls"}, "domain": domains, "outboundTag": guardOutboundTag},
		map[string]any{"type": "field", "ruleTag": tag + "-block", "inboundTag": []string{tag}, "outboundTag": "block"},
	}
}

// guardGroups returns the valid guard groups of enabled Reality nodes keyed by
// port, plus the node tag → port map. Invalid or inconsistent guard ports are
// ignored (that node keeps its real dest) and reported as warnings.
func (d Desired) guardGroups() (map[int]*guardGroup, map[string]int, []string) {
	groups, byTag := map[int]*guardGroup{}, map[string]int{}
	var warnings []string
	if !d.Enabled {
		return groups, byTag, nil
	}
	nodePorts := map[int]bool{}
	for _, n := range d.Nodes {
		nodePorts[n.Port] = true
	}
	for _, n := range d.Nodes {
		if n.GuardPort == 0 || !n.Enabled {
			continue
		}
		if n.Protocol != "vless_reality_vision" || n.VLESS == nil || n.GuardPort < 1024 || n.GuardPort > 65535 || nodePorts[n.GuardPort] {
			warnings = append(warnings, n.InboundTag+": Reality 防盗端口无效，已按未开启处理")
			continue
		}
		host, portText, err := net.SplitHostPort(n.VLESS.Reality.Dest)
		port, perr := strconv.Atoi(portText)
		if err != nil || perr != nil || host == "" || port < 1 || port > 65535 {
			warnings = append(warnings, n.InboundTag+": Reality dest 无效，防盗未开启")
			continue
		}
		names := make([]string, 0, len(n.VLESS.Reality.ServerNames))
		for _, name := range n.VLESS.Reality.ServerNames {
			names = append(names, strings.ToLower(strings.TrimSpace(name)))
		}
		sort.Strings(names)
		g := &guardGroup{Port: n.GuardPort, Host: host, DestPort: port, Names: names}
		if old, ok := groups[g.Port]; ok && old.key() != g.key() {
			warnings = append(warnings, n.InboundTag+": Reality 防盗端口与其它目标冲突，防盗未开启")
			continue
		} else if !ok {
			groups[g.Port] = g
		}
		byTag[n.InboundTag] = g.Port
	}
	return groups, byTag, warnings
}

// guardRules renders the rules of the given groups in port order. Guards
// with the same dest and serverNames (plan 422: one guard per node) share one
// allow and one block rule listing all their tags, so the rule count stays one
// pair per (dest, serverNames) as with shared guards; a key with a single port
// renders exactly as before.
func guardRules(groups map[int]*guardGroup) []any {
	ports := make([]int, 0, len(groups))
	for p := range groups {
		ports = append(ports, p)
	}
	sort.Ints(ports)
	var keys []string
	byKey := map[string][]int{}
	for _, p := range ports {
		k := groups[p].key()
		if _, ok := byKey[k]; !ok {
			keys = append(keys, k)
		}
		byKey[k] = append(byKey[k], p)
	}
	var out []any
	for _, k := range keys {
		members := byKey[k]
		rules := groups[members[0]].rules()
		if len(members) > 1 {
			tags := make([]string, 0, len(members))
			for _, p := range members {
				tags = append(tags, guardTag(p))
			}
			for _, r := range rules {
				r.(map[string]any)["inboundTag"] = tags
			}
		}
		out = append(out, rules...)
	}
	return out
}

// guardSoleTags maps the tag of every guard port that exactly one desired
// node points at to that node's inbound tag (plan 422): only then are the
// guard's counters the node's own handshake bytes.
func guardSoleTags(byTag map[string]int) map[string]string {
	users := map[int]int{}
	for _, port := range byTag {
		users[port]++
	}
	out := map[string]string{}
	for tag, port := range byTag {
		if users[port] == 1 {
			out[tag] = guardTag(port)
		}
	}
	return out
}

// guardDeferAccept (TCP_DEFER_ACCEPT, seconds) makes the kernel hand a guarded
// Reality connection to the Core only once its first bytes (the ClientHello)
// have arrived. REALITY dials dest — the guard — at accept, and the guard has
// the Core's fixed 200 ms sniffing window to see the ClientHello; deferring the
// accept keeps a ClientHello that arrives late (lost first segment, slow
// client) inside that window. Clients that never send are accepted after the
// timeout and then closed at once (the guard sees no ClientHello).
//
// Plan 274: the timeout must outlast an entry's warm pool (端口转发 to this
// landing pre-dials silent conns and recycles them at ≤ 110 s, warmpool
// ageMax), so it is ≥ 130 s, as agreed with mmwx (same value on shared
// servers). Linux stores it as a SYN-ACK retransmit count (secs_to_retrans,
// 1 s doubling, TCP_RTO_MAX 120 s): 130 → 8 retransmits, a silent conn is
// accepted (and closed) only after 1+2+…+64+120 = 247 s (measured in the
// plan 274 lab). Until then it is a request socket in the listener's queue:
// never accepted by the Core, so never counted as a connection, an online IP
// or a scan target. Data (a real ClientHello) is accepted at once, as before.
const guardDeferAccept = "130"

// deferAcceptSockopt is the stream sockopt that sets guardDeferAccept on an
// inbound's listener (guarded Reality nodes; plan 274: public AnyTLS nodes,
// whose clients also always send first, get the same hold).
func deferAcceptSockopt() map[string]any {
	return map[string]any{"customSockopt": []any{map[string]any{"system": "linux", "network": "tcp", "level": "6", "opt": "9", "value": guardDeferAccept, "type": "int"}}}
}

// withGuardDest points a rendered Reality inbound at its guard.
func withGuardDest(cfg map[string]any, port int) map[string]any {
	stream, _ := cfg["streamSettings"].(map[string]any)
	reality, _ := stream["realitySettings"].(map[string]any)
	if reality == nil {
		return cfg
	}
	copyReality := map[string]any{}
	for k, v := range reality {
		copyReality[k] = v
	}
	copyReality["dest"] = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	copyStream := map[string]any{}
	for k, v := range stream {
		copyStream[k] = v
	}
	copyStream["realitySettings"] = copyReality
	copyStream["sockopt"] = deferAcceptSockopt()
	out := map[string]any{}
	for k, v := range cfg {
		out[k] = v
	}
	out["streamSettings"] = copyStream
	return out
}
