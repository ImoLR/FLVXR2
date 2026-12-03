//go:build linux

package socket

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
)

// Plan 376: an old 主入口 winds down by traffic instead of being cut.
//
// The flvx_leikwan table (pre = prerouting -150, before the front's redirect
// and the logswitch DNAT) gets, in this order:
//
//  1. `ct state new jump newc` — only packets that open a connection enter
//     newc, where a named counter n<port> counts them per port. This runs
//     BEFORE any drop, so the panel also sees attempts on a closed port
//     (today's counters sit after the drop and miss them).
//  2. block: the port is closed both ways (quota / expiry / 只开主入口),
//     unchanged from before.
//  3. drain: `ct state new` drop — new connections are refused, packets of
//     established ones (conntrack ESTABLISHED / RELATED) pass both ways.
//  4. the byte counters u<port> / d<port> (billing) after the drops.
//
// lkTableLayout bumps whenever this layout changes: an agent that finds a
// table written by an older layout rewrites it once (named counters keep
// their values across the rewrite).
const lkTableLayout = 2

// lkConntrackFile: the kernel's connection table (no conntrack binary on the
// entry hosts; nf_conntrack exposes this file).
const lkConntrackFile = "/proc/net/nf_conntrack"

// lkConntrackMaxLines bounds one read (nf_conntrack_max is 32–64 k here).
const lkConntrackMaxLines = 300_000

// lkTableSpec: what the flvx_leikwan table holds.
type lkTableSpec struct {
	Count []int // u/d byte counters
	New   []int // n new-connection counters (before any drop)
	Block []int // closed both ways
	Drain []int // new connections refused, established ones flow
}

func lkPortSet(ports []int) string {
	list := make([]string, len(ports))
	for i, p := range ports {
		list[i] = strconv.Itoa(p)
	}
	return strings.Join(list, ", ")
}

// lkUnion: sorted, de-duplicated union of port lists.
func lkUnion(lists ...[]int) []int {
	var all []int
	for _, l := range lists {
		all = append(all, l...)
	}
	return lkCleanPorts(all)
}

// lkMinus: a without the ports in b (sorted).
func lkMinus(a, b []int) []int {
	drop := map[int]bool{}
	for _, p := range b {
		drop[p] = true
	}
	var out []int
	for _, p := range a {
		if !drop[p] {
			out = append(out, p)
		}
	}
	return lkCleanPorts(out)
}

// lkTableScript renders the table (idempotent: `nft -f` of it twice gives
// the same rules; counters are named objects and keep their values).
func lkTableScript(s lkTableSpec) string {
	t := lkTable
	var b strings.Builder
	b.WriteString("table inet " + t + " {\n")
	for _, p := range s.Count {
		fmt.Fprintf(&b, "\tcounter u%d { }\n\tcounter d%d { }\n", p, p)
	}
	for _, p := range s.New {
		fmt.Fprintf(&b, "\tcounter n%d { }\n", p)
	}
	b.WriteString("\tchain pre { type filter hook prerouting priority -150; policy accept; }\n")
	b.WriteString("\tchain post { type filter hook postrouting priority 150; policy accept; }\n")
	b.WriteString("\tchain newc { }\n}\n")
	b.WriteString("flush chain inet " + t + " pre\nflush chain inet " + t + " post\nflush chain inet " + t + " newc\n")
	b.WriteString("add rule inet " + t + " pre iifname \"lo\" return\n")
	b.WriteString("add rule inet " + t + " post oifname \"lo\" return\n")
	if len(s.New) > 0 {
		b.WriteString("add rule inet " + t + " pre ct state new jump newc\n")
		for _, p := range s.New {
			fmt.Fprintf(&b, "add rule inet %s newc meta l4proto { tcp, udp } ct original proto-dst %d counter name \"n%d\"\n", t, p, p)
		}
	}
	if len(s.Block) > 0 {
		set := lkPortSet(s.Block)
		b.WriteString("add rule inet " + t + " pre meta l4proto { tcp, udp } ct original proto-dst { " + set + " } drop\n")
		b.WriteString("add rule inet " + t + " post ct direction reply meta l4proto { tcp, udp } ct original proto-dst { " + set + " } drop\n")
	}
	if len(s.Drain) > 0 {
		b.WriteString("add rule inet " + t + " pre ct state new meta l4proto { tcp, udp } ct original proto-dst { " + lkPortSet(s.Drain) + " } drop\n")
	}
	for _, p := range s.Count {
		fmt.Fprintf(&b, "add rule inet %s pre ct direction original meta l4proto { tcp, udp } ct original proto-dst %d counter name \"u%d\"\n", t, p, p)
		fmt.Fprintf(&b, "add rule inet %s post ct direction reply meta l4proto { tcp, udp } ct original proto-dst %d counter name \"d%d\"\n", t, p, p)
	}
	return b.String()
}

// lkTrafficScript: the pre-376 call shape (count + block; every port also
// gets its new-connection counter).
func lkTrafficScript(count, block []int) string {
	return lkTableScript(lkTableSpec{Count: count, Block: block, New: lkUnion(count, block)})
}

// lkNftPort reads a port as nft prints it: a JSON number (nft ≥ 1.1) or a
// string — "10015", or "0x271f [invalid type]" (nft 1.0.x prints
// `ct original proto-dst` values in hex, e.g. on 阿里广州).
func lkNftPort(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		if x > 0 && x < 65536 && x == float64(int(x)) {
			return int(x), true
		}
	case json.Number:
		if n, err := strconv.Atoi(string(x)); err == nil && n > 0 && n < 65536 {
			return n, true
		}
	case string:
		s := strings.TrimSpace(x)
		if i := strings.IndexByte(s, ' '); i >= 0 {
			s = s[:i]
		}
		var n int64
		var err error
		if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
			n, err = strconv.ParseInt(s[2:], 16, 32)
		} else {
			n, err = strconv.ParseInt(s, 10, 32)
		}
		if err == nil && n > 0 && n < 65536 {
			return int(n), true
		}
	}
	return 0, false
}

// lkNftPorts: the ports of a match's right side (a set or one value).
func lkNftPorts(right any) ([]int, bool) {
	if m, ok := right.(map[string]any); ok {
		right = m["set"]
	}
	list, isList := right.([]any)
	if !isList {
		list = []any{right}
	}
	var out []int
	for _, v := range list {
		if m, ok := v.(map[string]any); ok {
			// {"range": [from, to]}
			r, _ := m["range"].([]any)
			if len(r) != 2 {
				return nil, false
			}
			a, okA := lkNftPort(r[0])
			b, okB := lkNftPort(r[1])
			if !okA || !okB || b < a || b-a > 4096 {
				return nil, false
			}
			for q := a; q <= b; q++ {
				out = append(out, q)
			}
			continue
		}
		p, ok := lkNftPort(v)
		if !ok {
			return nil, false
		}
		out = append(out, p)
	}
	return out, len(out) > 0
}

// lkLiveTable reads the drop rules of the live pre chain from
// `nft -j list table inet flvx_leikwan`: block = drop without a ct state
// match, drain = drop of `ct state new`. ok = false when the listing has no
// pre-chain rules to judge by (then nothing is concluded).
func lkLiveTable(raw []byte) (block, drain []int, ok bool) {
	var doc struct {
		Nftables []map[string]json.RawMessage `json:"nftables"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil, nil, false
	}
	for _, item := range doc.Nftables {
		r, has := item["rule"]
		if !has {
			continue
		}
		var rule struct {
			Chain string           `json:"chain"`
			Expr  []map[string]any `json:"expr"`
		}
		if json.Unmarshal(r, &rule) != nil || rule.Chain != "pre" {
			continue
		}
		ok = true
		isDrop, isNew := false, false
		var ports []int
		portsOK := false
		for _, e := range rule.Expr {
			if _, d := e["drop"]; d {
				isDrop = true
				continue
			}
			m, _ := e["match"].(map[string]any)
			if m == nil {
				continue
			}
			left, _ := m["left"].(map[string]any)
			ct, _ := left["ct"].(map[string]any)
			if ct == nil {
				continue
			}
			switch ct["key"] {
			case "state":
				isNew = lkNftHas(m["right"], "new")
			case "proto-dst":
				ports, portsOK = lkNftPorts(m["right"])
			}
		}
		if !isDrop {
			continue
		}
		if !portsOK {
			return nil, nil, false // a drop we cannot read: no verdict
		}
		if isNew {
			drain = append(drain, ports...)
		} else {
			block = append(block, ports...)
		}
	}
	return lkCleanPorts(block), lkCleanPorts(drain), ok
}

func lkNftHas(v any, want string) bool {
	switch x := v.(type) {
	case string:
		return x == want
	case []any:
		for _, e := range x {
			if s, _ := e.(string); s == want {
				return true
			}
		}
	case map[string]any:
		return lkNftHas(x["set"], want)
	}
	return false
}

// lkReadNew: the new-connection counters n<port> (packets) of the listing.
func lkReadNew(raw []byte) map[string]int64 {
	var doc struct {
		Nftables []map[string]json.RawMessage `json:"nftables"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	out := map[string]int64{}
	for _, item := range doc.Nftables {
		c, ok := item["counter"]
		if !ok {
			continue
		}
		var ctr struct {
			Name    string `json:"name"`
			Packets int64  `json:"packets"`
		}
		if json.Unmarshal(c, &ctr) != nil || len(ctr.Name) < 2 || ctr.Name[0] != 'n' {
			continue
		}
		if _, err := strconv.Atoi(ctr.Name[1:]); err != nil {
			continue
		}
		out[ctr.Name[1:]] = ctr.Packets
	}
	return out
}

// lkLocalIPs: this host's own addresses (connections from them are the
// host's own, e.g. the warm pool's 127.0.0.1 → :port, not a client's).
func lkLocalIPs() map[string]bool {
	out := map[string]bool{}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return out
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			out[n.IP.String()] = true
		}
	}
	return out
}

// lkCountLive counts the established client connections per port in a
// /proc/net/nf_conntrack listing: TCP in state ESTABLISHED, UDP flows that
// got an answer; original destination port in `ports`; original source
// not one of this host's addresses (nor loopback). Only the original
// direction's tuple (the first src/dst/sport/dport) is read.
func lkCountLive(r io.Reader, ports []int, local map[string]bool) (map[int]int, error) {
	want := map[int]bool{}
	for _, p := range ports {
		want[p] = true
	}
	out := map[int]int{}
	for _, p := range ports {
		out[p] = 0
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 4096), 64*1024)
	lines := 0
	for sc.Scan() {
		lines++
		if lines > lkConntrackMaxLines {
			return out, fmt.Errorf("连接表超过 %d 行，只数了前面的", lkConntrackMaxLines)
		}
		f := strings.Fields(sc.Text())
		if len(f) < 6 {
			continue
		}
		proto := f[2]
		if proto != "tcp" && proto != "udp" {
			continue
		}
		rest := f[5:]
		if proto == "tcp" {
			if f[5] != "ESTABLISHED" {
				continue
			}
			rest = f[6:]
		}
		var src, dport string
		unreplied := false
		for _, kv := range rest {
			switch {
			case kv == "[UNREPLIED]":
				unreplied = true
			case src == "" && strings.HasPrefix(kv, "src="):
				src = kv[4:]
			case dport == "" && strings.HasPrefix(kv, "dport="):
				dport = kv[6:]
			}
		}
		if proto == "udp" && unreplied {
			continue
		}
		p, err := strconv.Atoi(dport)
		if err != nil || !want[p] {
			continue
		}
		ip := net.ParseIP(src)
		if ip == nil || ip.IsLoopback() || local[ip.String()] {
			continue
		}
		out[p]++
	}
	return out, sc.Err()
}

// lkConntrackLive: lkCountLive on the kernel's table.
func lkConntrackLive(ports []int) (map[int]int, error) {
	f, err := os.Open(lkConntrackFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return lkCountLive(f, ports, lkLocalIPs())
}
