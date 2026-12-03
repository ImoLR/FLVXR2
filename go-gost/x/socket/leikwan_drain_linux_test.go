//go:build linux

package socket

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Plan 376: rule order — new-connection counters (jump newc, only `ct state
// new`) before the block and drain drops, byte counters after them; a drain
// port drops `ct state new` only and has no reply-direction drop, so
// established flows keep going both ways.
func TestLeiKwanDrainScript(t *testing.T) {
	s := lkTableScript(lkTableSpec{Count: []int{10015, 10018}, New: []int{10015, 10018, 10020, 30000}, Block: []int{10020}, Drain: []int{10015, 30000}})
	idx := func(sub string) int {
		t.Helper()
		i := strings.Index(s, sub)
		if i < 0 {
			t.Fatalf("script lacks %q:\n%s", sub, s)
		}
		return i
	}
	jump := idx("pre ct state new jump newc")
	nCtr := idx(`newc meta l4proto { tcp, udp } ct original proto-dst 30000 counter name "n30000"`)
	block := idx("pre meta l4proto { tcp, udp } ct original proto-dst { 10020 } drop")
	drain := idx("pre ct state new meta l4proto { tcp, udp } ct original proto-dst { 10015, 30000 } drop")
	bytesU := idx(`pre ct direction original meta l4proto { tcp, udp } ct original proto-dst 10015 counter name "u10015"`)
	idx("flush chain inet flvx_leikwan newc")
	idx("chain newc { }")
	idx("counter n10020 { }")
	if !(jump < block && jump < drain && block < bytesU && drain < bytesU && nCtr < bytesU) {
		t.Fatalf("order jump %d n %d block %d drain %d bytes %d:\n%s", jump, nCtr, block, drain, bytesU, s)
	}
	// Drain ports: only the new-state drop; no reply drop, no plain drop.
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(line, "drop") && strings.Contains(line, "10015") && !strings.Contains(line, "ct state new") {
			t.Fatalf("a drain port is dropped beyond new connections: %q", line)
		}
		if strings.Contains(line, " post ") && strings.Contains(line, "drop") && strings.Contains(line, "30000") {
			t.Fatalf("a drain port has a reply drop: %q", line)
		}
	}
	// Idempotent text (the same spec renders the same script).
	if s2 := lkTableScript(lkTableSpec{Count: []int{10015, 10018}, New: []int{10015, 10018, 10020, 30000}, Block: []int{10020}, Drain: []int{10015, 30000}}); s2 != s {
		t.Fatal("script not deterministic")
	}
	// No new-connection ports → no jump (an empty newc chain stays harmless).
	if strings.Contains(lkTableScript(lkTableSpec{Block: []int{1}}), "jump newc") {
		t.Fatal("jump without new-connection counters")
	}
}

// Listings as the two nft versions on the 利群入口 hosts print them:
// nft 1.0.6 (阿里广州) prints `ct original proto-dst` values as
// "0x271f [invalid type]" strings, nft 1.1.3 (百度云广州) as numbers.
const lkListingHex = `{"nftables": [{"metainfo": {"version": "1.0.6"}}, {"table": {"family": "inet", "name": "flvx_leikwan", "handle": 26}},
 {"counter": {"family": "inet", "name": "u10015", "table": "flvx_leikwan", "handle": 3, "packets": 5470, "bytes": 434999}},
 {"counter": {"family": "inet", "name": "d10015", "table": "flvx_leikwan", "handle": 4, "packets": 3532, "bytes": 10466105}},
 {"counter": {"family": "inet", "name": "n10015", "table": "flvx_leikwan", "handle": 5, "packets": 17, "bytes": 1020}},
 {"counter": {"family": "inet", "name": "n10016", "table": "flvx_leikwan", "handle": 6, "packets": 4, "bytes": 240}},
 {"chain": {"family": "inet", "table": "flvx_leikwan", "name": "pre", "handle": 1, "type": "filter", "hook": "prerouting", "prio": -150, "policy": "accept"}},
 {"rule": {"family": "inet", "table": "flvx_leikwan", "chain": "pre", "handle": 419, "expr": [{"match": {"op": "==", "left": {"meta": {"key": "iifname"}}, "right": "lo"}}, {"return": null}]}},
 {"rule": {"family": "inet", "table": "flvx_leikwan", "chain": "pre", "handle": 420, "expr": [{"match": {"op": "in", "left": {"ct": {"key": "state"}}, "right": "new"}}, {"jump": {"target": "newc"}}]}},
 {"rule": {"family": "inet", "table": "flvx_leikwan", "chain": "pre", "handle": 423, "expr": [{"match": {"op": "==", "left": {"meta": {"key": "l4proto"}}, "right": {"set": ["tcp", "udp"]}}}, {"match": {"op": "==", "left": {"ct": {"key": "proto-dst", "dir": "original"}}, "right": {"set": ["0x271f [invalid type]", "0x2720 [invalid type]", "0x7531 [invalid type]"]}}}, {"drop": null}]}},
 {"rule": {"family": "inet", "table": "flvx_leikwan", "chain": "pre", "handle": 424, "expr": [{"match": {"op": "in", "left": {"ct": {"key": "state"}}, "right": "new"}}, {"match": {"op": "==", "left": {"meta": {"key": "l4proto"}}, "right": {"set": ["tcp", "udp"]}}}, {"match": {"op": "==", "left": {"ct": {"key": "proto-dst", "dir": "original"}}, "right": {"set": ["0x2722 [invalid type]"]}}}, {"drop": null}]}},
 {"rule": {"family": "inet", "table": "flvx_leikwan", "chain": "post", "handle": 425, "expr": [{"match": {"op": "==", "left": {"ct": {"key": "direction"}}, "right": "reply"}}, {"match": {"op": "==", "left": {"ct": {"key": "proto-dst", "dir": "original"}}, "right": {"set": ["0x271f [invalid type]"]}}}, {"drop": null}]}},
 {"rule": {"family": "inet", "table": "flvx_leikwan", "chain": "pre", "handle": 428, "expr": [{"match": {"op": "==", "left": {"ct": {"key": "direction"}}, "right": "original"}}, {"match": {"op": "==", "left": {"ct": {"key": "proto-dst", "dir": "original"}}, "right": "0x271f [invalid type]"}}, {"counter": "u10015"}]}}]}`

const lkListingInt = `{"nftables": [{"metainfo": {"version": "1.1.3"}}, {"table": {"family": "inet", "name": "flvx_leikwan"}},
 {"rule": {"family": "inet", "table": "flvx_leikwan", "chain": "pre", "handle": 1, "expr": [{"match": {"op": "==", "left": {"meta": {"key": "l4proto"}}, "right": {"set": ["tcp", "udp"]}}}, {"match": {"op": "==", "left": {"ct": {"key": "proto-dst", "dir": "original"}}, "right": {"set": [10015, {"range": [10016, 10018]}]}}}, {"drop": null}]}},
 {"rule": {"family": "inet", "table": "flvx_leikwan", "chain": "pre", "handle": 2, "expr": [{"match": {"op": "==", "left": {"ct": {"key": "state"}}, "right": ["new"]}}, {"match": {"op": "==", "left": {"ct": {"key": "proto-dst", "dir": "original"}}, "right": 30000}}, {"drop": null}]}}]}`

func TestLeiKwanLiveTableHex(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{{"0x271f [invalid type]", "10015", true}, {"10015", "10015", true}, {"0X7531", "30001", true}, {"0x0", "", false}, {"abc", "", false}} {
		p, ok := lkNftPort(c.in)
		if ok != c.ok || (ok && fmt.Sprint(p) != c.want) {
			t.Errorf("lkNftPort(%q) = %d %v", c.in, p, ok)
		}
	}
	block, drain, ok := lkLiveTable([]byte(lkListingHex))
	if !ok || !reflect.DeepEqual(block, []int{10015, 10016, 30001}) || !reflect.DeepEqual(drain, []int{10018}) {
		t.Fatalf("hex listing: block %v drain %v ok %v", block, drain, ok)
	}
	block, drain, ok = lkLiveTable([]byte(lkListingInt))
	if !ok || !reflect.DeepEqual(block, []int{10015, 10016, 10017, 10018}) || !reflect.DeepEqual(drain, []int{30000}) {
		t.Fatalf("int listing: block %v drain %v ok %v", block, drain, ok)
	}
	// No pre rules in the listing → no verdict.
	if _, _, ok := lkLiveTable([]byte(`{"nftables": [{"table": {"family": "inet", "name": "flvx_leikwan"}}]}`)); ok {
		t.Fatal("verdict without rules")
	}
	// A drop whose ports cannot be read → no verdict (never a rewrite loop).
	odd := strings.Replace(lkListingInt, `30000}}`, `{"concat": [1, 2]}}}`, 1)
	if _, _, ok := lkLiveTable([]byte(odd)); ok {
		t.Fatal("verdict from an unreadable drop")
	}
	if nw := lkReadNew([]byte(lkListingHex)); nw["10015"] != 17 || nw["10016"] != 4 || len(nw) != 2 {
		t.Fatalf("new counters %v", nw)
	}
}

func TestLeiKwanCountLive(t *testing.T) {
	table := strings.Join([]string{
		// client → :10015, established (counted twice: v4 + v6)
		"ipv4     2 tcp      6 431994 ESTABLISHED src=14.112.32.35 dst=172.19.51.233 sport=51234 dport=10015 src=172.19.51.233 dst=14.112.32.35 sport=10015 dport=51234 [ASSURED] mark=0 zone=0 use=2",
		"ipv6     10 tcp      6 431994 ESTABLISHED src=2408:8456:0000:0000:0000:0000:0000:0001 dst=2408:4000::5 sport=51235 dport=10015 src=2408:4000::5 dst=2408:8456::1 sport=10015 dport=51235 [ASSURED] mark=0 zone=0 use=2",
		// closing / handshaking → not live
		"ipv4     2 tcp      6 118 TIME_WAIT src=14.112.32.35 dst=172.19.51.233 sport=51236 dport=10015 src=172.19.51.233 dst=14.112.32.35 sport=10015 dport=51236 [ASSURED] mark=0 zone=0 use=2",
		"ipv4     2 tcp      6 57 SYN_RECV src=14.112.32.35 dst=172.19.51.233 sport=51237 dport=10015 src=172.19.51.233 dst=14.112.32.35 sport=10015 dport=51237 mark=0 zone=0 use=2",
		// the host's own (warm pool on loopback, an own address) → not a client
		"ipv4     2 tcp      6 431994 ESTABLISHED src=127.0.0.1 dst=127.0.0.1 sport=39620 dport=10015 src=127.0.0.1 dst=127.0.0.1 sport=10015 dport=39620 [ASSURED] mark=0 zone=0 use=2",
		"ipv4     2 tcp      6 431994 ESTABLISHED src=172.19.51.233 dst=8.8.8.8 sport=40000 dport=30000 src=8.8.8.8 dst=172.19.51.233 sport=30000 dport=40000 [ASSURED] mark=0 zone=0 use=2",
		// UDP: answered counts, unreplied does not
		"ipv4     2 udp      17 113 src=14.112.32.35 dst=172.19.51.233 sport=5353 dport=30000 src=172.19.51.233 dst=14.112.32.35 sport=30000 dport=5353 [ASSURED] mark=0 zone=0 use=2",
		"ipv4     2 udp      17 25 src=14.112.32.36 dst=172.19.51.233 sport=5354 dport=30000 [UNREPLIED] src=172.19.51.233 dst=14.112.32.36 sport=30000 dport=5354 mark=0 zone=0 use=2",
		// a port nobody asked about; the reply tuple's dport must not count
		"ipv4     2 tcp      6 431994 ESTABLISHED src=1.2.3.4 dst=172.19.51.233 sport=10018 dport=443 src=172.19.51.233 dst=1.2.3.4 sport=443 dport=10018 [ASSURED] mark=0 zone=0 use=2",
		"ipv4     2 icmp     1 29 src=1.2.3.4 dst=172.19.51.233 type=8 code=0 id=1 src=172.19.51.233 dst=1.2.3.4 type=0 code=0 id=1 mark=0 zone=0 use=2",
		"garbage",
	}, "\n")
	local := map[string]bool{"172.19.51.233": true}
	got, err := lkCountLive(strings.NewReader(table), []int{10015, 10018, 30000}, local)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[int]int{10015: 2, 10018: 0, 30000: 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("live %v want %v", got, want)
	}
}

// trafficTick end to end with a fake nft: drain / watch apply at once (even
// outside the night window), the report carries drained / live / new, an
// unchanged sync writes nothing, a pre-376 table is rewritten once, a live
// table that lost its drain rule is rewritten.
func TestLeiKwanTrafficTickDrain(t *testing.T) {
	m := lkFixture(t, "aliyun-gz")
	m.load()
	var scripts []string
	listing := `{"nftables": [{"table": {"family": "inet", "name": "flvx_leikwan"}},
	 {"counter": {"family": "inet", "name": "u10015", "table": "flvx_leikwan", "packets": 3, "bytes": 1200}},
	 {"counter": {"family": "inet", "name": "d10015", "table": "flvx_leikwan", "packets": 5, "bytes": 9000}},
	 {"counter": {"family": "inet", "name": "n10015", "table": "flvx_leikwan", "packets": 7, "bytes": 420}}]}`
	table := true
	m.run = func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
		switch strings.Join(args, " ") {
		case "-j list table inet flvx_leikwan":
			if !table {
				return nil, os.ErrNotExist
			}
			return []byte(listing), nil
		case "-f -":
			scripts = append(scripts, string(stdin))
			table = true
		}
		return nil, nil
	}
	var asked []int
	m.ctLive = func(ports []int) (map[int]int, error) {
		asked = ports
		out := map[int]int{}
		for _, p := range ports {
			out[p] = 2
		}
		return out, nil
	}
	// A table written by a pre-376 agent (layout 0, no drain): rewritten once.
	m.persist.Epoch, m.persist.CountPorts = "e1", []int{10015, 10016}
	want := &LeiKwanHostSync{V: 1, Traffic: true, Ports: []int{10015, 10016}, NightOnly: true}
	tr := m.trafficTick(context.Background(), want)
	if len(scripts) != 1 || !strings.Contains(scripts[0], `counter name "n10016"`) || tr.Epoch != "e1" || m.persist.Layout != lkTableLayout {
		t.Fatalf("layout upgrade: %v %+v", scripts, tr)
	}
	if tr.New["10015"] != 7 || tr.Live != nil || tr.Ports["10015"] != [2]int64{1200, 9000} {
		t.Fatalf("counters %+v", tr)
	}
	// Same sync: nothing written.
	m.trafficTick(context.Background(), want)
	if len(scripts) != 1 {
		t.Fatalf("idempotent: %d", len(scripts))
	}
	// Drain 10015 + watch 10016 at 14:00 TW (outside the night window): at once.
	want.Drain, want.Watch = []int{10015}, []int{10016}
	tr = m.trafficTick(context.Background(), want)
	if len(scripts) != 2 || !strings.Contains(scripts[1], "pre ct state new meta l4proto { tcp, udp } ct original proto-dst { 10015 } drop") {
		t.Fatalf("drain: %v", scripts)
	}
	if !reflect.DeepEqual(tr.Drained, []int{10015}) || !reflect.DeepEqual(asked, []int{10015, 10016}) || tr.Live["10015"] != 2 || tr.Live["10016"] != 2 {
		t.Fatalf("drain report %+v asked %v", tr, asked)
	}
	raw, _ := json.Marshal(tr)
	if !strings.Contains(string(raw), `"drained":[10015]`) || !strings.Contains(string(raw), `"live":{`) {
		t.Fatalf("json %s", raw)
	}
	// The live table shows a block but no drain rule (someone edited it):
	// rewritten; a port both blocked and drained is blocked.
	listing = strings.Replace(listing, `]}`, `, {"rule": {"family": "inet", "table": "flvx_leikwan", "chain": "pre", "expr": [{"match": {"op": "==", "left": {"ct": {"key": "proto-dst", "dir": "original"}}, "right": {"set": ["0x2720 [invalid type]"]}}}, {"drop": null}]}}]}`, 1)
	want.Block = []int{10016}
	want.Drain = []int{10015, 10016}
	m.trafficTick(context.Background(), want)
	if len(scripts) != 3 || !strings.Contains(scripts[2], "proto-dst { 10016 } drop") || !strings.Contains(scripts[2], "ct state new meta l4proto { tcp, udp } ct original proto-dst { 10015 } drop") {
		t.Fatalf("block+drain: %v", scripts[len(scripts)-1])
	}
	if !reflect.DeepEqual(m.persist.DrainPorts, []int{10015}) {
		t.Fatalf("drain kept %v", m.persist.DrainPorts)
	}
	// Listing now matches block 10016 but lacks the drain rule → rewrite.
	m.trafficTick(context.Background(), want)
	if len(scripts) != 4 {
		t.Fatalf("live table without the drain rule not rewritten: %d", len(scripts))
	}
	// Drain + watch gone: no conntrack read any more.
	asked = nil
	want.Drain, want.Watch, want.Block = nil, nil, nil
	listing = `{"nftables": [{"table": {"family": "inet", "name": "flvx_leikwan"}}]}`
	tr = m.trafficTick(context.Background(), want)
	if asked != nil || tr.Live != nil || len(tr.Drained) != 0 {
		t.Fatalf("after drain: asked %v %+v", asked, tr)
	}
	// An old panel's sync (no drain / watch fields) parses as before.
	var s LeiKwanHostSync
	if err := json.Unmarshal([]byte(`{"v":1,"traffic":true,"ports":[1],"block":[2]}`), &s); err != nil || s.Drain != nil || s.Watch != nil {
		t.Fatalf("old sync %+v %v", s, err)
	}
	// The panel's keys (go-backend lkSync: "drain" / "watch").
	if err := json.Unmarshal([]byte(`{"v":1,"block":[2],"drain":[3],"watch":[4]}`), &s); err != nil || !reflect.DeepEqual(s.Drain, []int{3}) || !reflect.DeepEqual(s.Watch, []int{4}) {
		t.Fatalf("panel sync %+v %v", s, err)
	}
	// The host state says the agent understands drain.
	_, st := m.read()
	if st.Drain != lkHostDrainVersion {
		t.Fatalf("state.drain %d", st.Drain)
	}
}
