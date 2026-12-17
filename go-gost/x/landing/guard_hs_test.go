package landing

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Plan 422: one guard per node renders one allow + one block rule per
// (dest, serverNames) like the shared guards did; a key with one port renders
// exactly as before.
func TestGuardRulesMergedByKey(t *testing.T) {
	d := Desired{Revision: 1, Enabled: true, Nodes: []Node{
		realityNode(1, 39990, "www.lovelive-anime.jp:443"),
		realityNode(2, 39992, "www.lovelive-anime.jp:443"),
		realityNode(3, 39991, "www.lovelive-anime.jp:443"),
		realityNode(4, 39989, "[2001:db8::1]:8443", "b.example.com"),
	}}
	if err := d.validate(); err != nil {
		t.Fatal(err)
	}
	groups, byTag, warnings := d.guardGroups()
	if len(groups) != 4 || len(byTag) != 4 || len(warnings) != 0 {
		t.Fatalf("groups=%v byTag=%v warnings=%v", groups, byTag, warnings)
	}
	b, _ := json.Marshal(guardRules(groups))
	want := `[{"domain":["full:b.example.com"],"inboundTag":["flvxg-39989"],"outboundTag":"flvxg-direct","protocol":["tls"],"ruleTag":"flvxg-39989-allow","type":"field"},` +
		`{"inboundTag":["flvxg-39989"],"outboundTag":"block","ruleTag":"flvxg-39989-block","type":"field"},` +
		`{"domain":["full:www.lovelive-anime.jp"],"inboundTag":["flvxg-39990","flvxg-39991","flvxg-39992"],"outboundTag":"flvxg-direct","protocol":["tls"],"ruleTag":"flvxg-39990-allow","type":"field"},` +
		`{"inboundTag":["flvxg-39990","flvxg-39991","flvxg-39992"],"outboundTag":"block","ruleTag":"flvxg-39990-block","type":"field"}]`
	if string(b) != want {
		t.Fatalf("rules =\n%s\nwant\n%s", b, want)
	}
	// Each guard still has its own loopback inbound and the node its own dest.
	for tag, port := range byTag {
		if groups[port].inbound()["tag"] != guardTag(port) {
			t.Fatalf("%s: guard inbound tag", tag)
		}
	}
	// Shared guards (older panels): byte-identical to the per-port rendering.
	shared := Desired{Revision: 1, Enabled: true, Nodes: []Node{realityNode(1, 39999, "www.lovelive-anime.jp:443"), realityNode(2, 39999, "www.lovelive-anime.jp:443")}}
	g2, _, _ := shared.guardGroups()
	b2, _ := json.Marshal(guardRules(g2))
	if string(b2) != `[{"domain":["full:www.lovelive-anime.jp"],"inboundTag":["flvxg-39999"],"outboundTag":"flvxg-direct","protocol":["tls"],"ruleTag":"flvxg-39999-allow","type":"field"},{"inboundTag":["flvxg-39999"],"outboundTag":"block","ruleTag":"flvxg-39999-block","type":"field"}]` {
		t.Fatalf("shared rules changed: %s", b2)
	}
	// Rendering does not mutate the groups (the cache key re-renders them).
	if b3, _ := json.Marshal(guardRules(groups)); string(b3) != want {
		t.Fatalf("second render differs: %s", b3)
	}
}

func TestGuardSoleTags(t *testing.T) {
	got := guardSoleTags(map[string]int{"flvxl-1": 39990, "flvxl-2": 39999, "flvxl-3": 39999, "flvxl-4": 39991})
	if len(got) != 2 || got["flvxl-1"] != "flvxg-39990" || got["flvxl-4"] != "flvxg-39991" {
		t.Fatalf("sole = %v", got)
	}
	if len(guardSoleTags(nil)) != 0 {
		t.Fatal("nil map")
	}
}

// collect reports a node's own guard counters from the same statsquery; a
// shared guard (older panel) is attributed to nobody; the JSON of nodes
// without a guard is unchanged.
func TestCollectGuardCounters(t *testing.T) {
	dir, err := os.MkdirTemp("", "landing-hs-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	m := NewManager(dir, true)
	m.apiPort = 1
	ss := testNode(t, 4)
	m.desired = Desired{Revision: 1, Enabled: true, Nodes: []Node{
		realityNode(1, 39990, "www.lovelive-anime.jp:443"),
		realityNode(2, 39999, "www.lovelive-anime.jp:443"),
		realityNode(3, 39999, "www.lovelive-anime.jp:443"),
		ss,
	}}
	m.guardWant, m.guardByTag, _ = m.desired.guardGroups()
	if err := os.MkdirAll(filepath.Dir(m.socket()), 0700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", m.socket())
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"version":7,"started_at":"2026-12-17T00:00:00Z","inbounds":[],"proxy_users":[]}`))
	})}
	go server.Serve(listener)
	defer server.Close()
	stats := func(guardUp, guardDown int64) {
		body := fmt.Sprintf(`{"stat":[{"name":"inbound>>>flvxl-1>>>traffic>>>uplink","value":100},{"name":"inbound>>>flvxl-1>>>traffic>>>downlink","value":200},`+
			`{"name":"inbound>>>flvxg-39990>>>traffic>>>uplink","value":%d},{"name":"inbound>>>flvxg-39990>>>traffic>>>downlink","value":%d},`+
			`{"name":"inbound>>>flvxg-39999>>>traffic>>>uplink","value":7000},{"name":"inbound>>>flvxg-39999>>>traffic>>>downlink","value":9000},`+
			`{"name":"inbound>>>flvxl-2>>>traffic>>>downlink","value":5},{"name":"inbound>>>flvxl-4>>>traffic>>>uplink","value":3}]}`, guardUp, guardDown)
		if err := os.WriteFile(m.binary(), []byte("#!/bin/sh\nprintf '%s' '"+body+"'\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	stats(1100, 11000)
	if err := m.collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	byID := map[int64]Counter{}
	for _, c := range m.counters {
		byID[c.ID] = c
	}
	if c := byID[1]; c.UpBytes != 100 || c.DownBytes != 200 || c.GuardTag != "flvxg-39990" || c.GuardUpBytes != 1100 || c.GuardDownBytes != 11000 {
		t.Fatalf("node 1 = %+v", c)
	}
	for _, id := range []int64{2, 3, 4} {
		if c := byID[id]; c.GuardTag != "" || c.GuardUpBytes != 0 || c.GuardDownBytes != 0 {
			t.Fatalf("node %d must not carry guard counters: %+v", id, c)
		}
	}
	if byID[2].DownBytes != 5 || byID[4].UpBytes != 3 {
		t.Fatalf("node counters = %+v", byID)
	}
	raw, _ := json.Marshal(byID[4])
	if strings.Contains(string(raw), "guard") {
		t.Fatalf("unguarded node JSON changed: %s", raw)
	}
	raw, _ = json.Marshal(byID[1])
	if !strings.Contains(string(raw), `"guard_tag":"flvxg-39990","guard_up_bytes":1100,"guard_down_bytes":11000`) {
		t.Fatalf("guarded node JSON: %s", raw)
	}
	// A guard counter missing from a later sample (same epoch, same tag) keeps
	// the highest value seen, like the node's own counters.
	stats(0, 0)
	if err := m.collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c := m.counters[0]; c.GuardUpBytes != 1100 || c.GuardDownBytes != 11000 {
		t.Fatalf("guard counters went backwards: %+v", c)
	}
	// The node moves to another guard port: the new tag starts on its own.
	m.desired.Nodes[0].GuardPort = 39980
	m.guardWant, m.guardByTag, _ = m.desired.guardGroups()
	stats(1100, 11000)
	if err := m.collect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c := m.counters[0]; c.GuardTag != "flvxg-39980" || c.GuardUpBytes != 0 || c.GuardDownBytes != 0 {
		t.Fatalf("new guard tag must not inherit the old counters: %+v", c)
	}
}
