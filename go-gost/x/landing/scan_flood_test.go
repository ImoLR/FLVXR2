package landing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Plan 330 「单目标洪水」: agent side of contract §10 against a fake Core.

func floodGuard(seen int64, flood int, action string) *ScanGuard {
	return &ScanGuard{Enabled: true, Identities: []string{"flvxl-1", "flvxl-2"}, Horizontal: 100, HorizontalWeb: 500, WebPorts: []int{80, 443}, WindowS: 60, Vertical: 30, Total: 1000, TotalWindowS: 300, Flood: flood, FloodWindowS: 10, FloodAction: action, Seen: seen}
}

const floodObserveJSON = `{"identity":"flvxl-1","type":"flood","count":200,"port":443,"host":"203.0.113.80","window_s":10,"at":"2026-11-28T15:00:00Z","seq":1795877484312097,"observe":true}`
const floodBlockJSON = `{"identity":"flvxl-2","type":"flood","count":200,"port":8080,"host":"203.0.113.81","window_s":10,"at":"2026-11-28T15:00:01Z","seq":1795877484312098}`

// Flood off, an older Core, and the pre-330 desired all push exactly what
// plan 202 pushed, and read /v1/scan without peak=reset.
func TestScanFloodOffByteIdentical(t *testing.T) {
	run := func(flood bool, g *ScanGuard) ([]byte, string, *ScanStatus) {
		m := NewManager(t.TempDir(), true)
		core := newScanCore(t, m, true)
		core.flood = flood
		m.desired = Desired{Revision: 1, Enabled: true, Nodes: []Node{testNode(t, 1), testNode(t, 2)}, ScanGuard: g}
		if err := m.desired.validate(); err != nil {
			t.Fatal(err)
		}
		scanTick(t, m, "e1")
		scanTick(t, m, "e1")
		core.mu.Lock()
		defer core.mu.Unlock()
		return core.bodies[len(core.bodies)-1], core.scanURLs[len(core.scanURLs)-1], m.scanStatus()
	}
	base, baseURL, baseSt := run(false, floodGuard(0, 0, ""))
	for name, c := range map[string]struct {
		flood bool
		g     *ScanGuard
	}{
		"new Core, flood 0":             {true, floodGuard(0, 0, "")},
		"new Core, flood 0 + leftovers": {true, &ScanGuard{Enabled: true, Identities: []string{"flvxl-1", "flvxl-2"}, Horizontal: 100, HorizontalWeb: 500, WebPorts: []int{80, 443}, WindowS: 60, Vertical: 30, Total: 1000, TotalWindowS: 300, FloodWindowS: 999, FloodAction: "x"}},
		"old Core (v1.4.83), flood 200": {false, floodGuard(0, 200, "observe")},
		"old Core (v1.4.83), block":     {false, floodGuard(0, 200, "block")},
	} {
		body, url, st := run(c.flood, c.g)
		if !bytes.Equal(body, base) {
			t.Errorf("%s: push differs\n%s\n%s", name, body, base)
		}
		if url != baseURL || strings.Contains(url, "peak") {
			t.Errorf("%s: scan read %q (base %q)", name, url, baseURL)
		}
		if st.State != "on" || len(st.Notices) != 0 || len(st.FloodPeaks) != 0 {
			t.Errorf("%s: status %+v", name, st)
		}
	}
	if baseSt.Flood != "" {
		t.Fatalf("flood off reports flood state %q", baseSt.Flood)
	}
	// Flood set but the running Core is v1.4.83: one Core restart needed.
	_, _, st := run(false, floodGuard(0, 200, "observe"))
	if st.Flood != "core_update" {
		t.Fatalf("old Core flood state %q", st.Flood)
	}
	// The status JSON with flood off is the plan-202 shape (no new keys).
	raw, _ := json.Marshal(baseSt)
	for _, k := range []string{"flood", "notices", "flood_peaks"} {
		if strings.Contains(string(raw), `"`+k+`"`) {
			t.Fatalf("flood off status carries %s: %s", k, raw)
		}
	}
}

// Observe: a notice only — never held, never blocked, the node keeps working;
// it syncs at once (ScanSeq) and is dropped once the panel recorded it.
func TestScanFloodObserveNeverBlocks(t *testing.T) {
	m := NewManager(t.TempDir(), true)
	core := newScanCore(t, m, true)
	core.flood = true
	n1, n2 := testNode(t, 1), testNode(t, 2)
	m.desired = Desired{Revision: 1, Enabled: true, Nodes: []Node{n1, n2}, ScanGuard: floodGuard(0, 200, "")}
	scanTick(t, m, "e1")
	cfg := core.last(t)
	var sg map[string]any
	if err := json.Unmarshal(cfg["scan_guard"], &sg); err != nil {
		t.Fatal(err)
	}
	if sg["flood"].(float64) != 200 || sg["flood_window_s"].(float64) != 10 || sg["flood_action"] != "observe" || len(sg["identities"].([]any)) != 2 {
		t.Fatalf("flood keys %v", sg)
	}
	if st := m.scanStatus(); st.Flood != "on" || st.State != "on" {
		t.Fatalf("status %+v", st)
	}
	core.set(`{"version":1,"hits":[` + floodObserveJSON + `],"blocked":[]}`)
	scanTick(t, m, "e1")
	cfg = core.last(t)
	st := m.scanStatus()
	if len(st.Hits) != 0 || len(st.Notices) != 1 || st.Notices[0].ID != 1 || st.Notices[0].Host != "203.0.113.80" || st.Notices[0].Port != 443 || st.Notices[0].Type != "flood" {
		t.Fatalf("observe hit: hits %+v notices %+v", st.Hits, st.Notices)
	}
	if b := blockedTags(t, cfg); b["flvxl-1/flvxl-1"] || b["flvxl-1/"] {
		t.Fatalf("observe hit blocked the node: %v", b)
	}
	if err := json.Unmarshal(cfg["scan_guard"], &sg); err != nil || len(sg["identities"].([]any)) != 2 || cfg["scan_unblock"] != nil {
		t.Fatalf("observe hit changed the guard: %v / %s", sg, cfg["scan_unblock"])
	}
	if m.ScanSeq() != 1795877484312097 {
		t.Fatalf("notice not signalled: %d", m.ScanSeq())
	}
	// Read again (same report, cursor moved): no second notice.
	scanTick(t, m, "e1")
	if u := core.scanURLs[len(core.scanURLs)-1]; !strings.Contains(u, "after=1795877484312097") || !strings.Contains(u, "peak=reset") {
		t.Fatalf("scan read %s", u)
	}
	if n := len(m.scanStatus().Notices); n != 1 {
		t.Fatalf("notices %d", n)
	}
	// The panel recorded it: gone, nothing pending.
	m.desired.ScanGuard = floodGuard(1795877484312097, 200, "observe")
	core.set(`{"version":1,"hits":[],"blocked":[]}`)
	scanTick(t, m, "e1")
	if st := m.scanStatus(); len(st.Notices) != 0 || m.ScanSeq() != 0 {
		t.Fatalf("recorded notice kept: %+v", st.Notices)
	}
}

// Block mode: a flood hit is a plan-202 hit (held until the panel records it,
// 解除禁用 lifts the Core block with its seq).
func TestScanFloodBlockHeldAndUnblock(t *testing.T) {
	m := NewManager(t.TempDir(), true)
	core := newScanCore(t, m, true)
	core.flood = true
	n1, n2 := testNode(t, 1), testNode(t, 2)
	m.desired = Desired{Revision: 1, Enabled: true, Nodes: []Node{n1, n2}, ScanGuard: floodGuard(0, 300, "block")}
	scanTick(t, m, "e1")
	var sg map[string]any
	_ = json.Unmarshal(core.last(t)["scan_guard"], &sg)
	if sg["flood_action"] != "block" || sg["flood"].(float64) != 300 {
		t.Fatalf("flood keys %v", sg)
	}
	core.set(`{"version":1,"hits":[` + floodBlockJSON + `],"blocked":[` + floodBlockJSON + `]}`)
	scanTick(t, m, "e1")
	cfg := core.last(t)
	st := m.scanStatus()
	if len(st.Hits) != 1 || st.Hits[0].ID != 2 || st.Hits[0].Type != "flood" || len(st.Notices) != 0 {
		t.Fatalf("block hit: %+v / %+v", st.Hits, st.Notices)
	}
	if b := blockedTags(t, cfg); !b["flvxl-2/flvxl-2"] || b["flvxl-1/flvxl-1"] {
		t.Fatalf("block hit not held: %v", b)
	}
	// Recorded + node disabled, then 解除禁用.
	core.set(`{"version":1,"hits":[],"blocked":[` + floodBlockJSON + `]}`)
	n2.Enabled = false
	m.desired = Desired{Revision: 2, Enabled: true, Nodes: []Node{n1, n2}, ScanGuard: floodGuard(1795877484312098, 300, "block")}
	scanTick(t, m, "e1")
	if core.last(t)["scan_unblock"] != nil || len(m.scanStatus().Hits) != 0 {
		t.Fatal("disabled node lifted")
	}
	n2.Enabled = true
	m.desired = Desired{Revision: 3, Enabled: true, Nodes: []Node{n1, n2}, ScanGuard: floodGuard(1795877484312098, 300, "block")}
	scanTick(t, m, "e1")
	var unblock []map[string]any
	if err := json.Unmarshal(core.last(t)["scan_unblock"], &unblock); err != nil || len(unblock) != 1 || unblock[0]["identity"] != "flvxl-2" {
		t.Fatalf("unblock %s", core.last(t)["scan_unblock"])
	}
}

// Peaks: the per-read Core peaks become one max per node and day (UTC+8),
// today and yesterday only; a lower later peak never replaces a higher one.
func TestScanFloodPeaksPerDay(t *testing.T) {
	m := NewManager(t.TempDir(), true)
	core := newScanCore(t, m, true)
	core.flood = true
	m.desired = Desired{Revision: 1, Enabled: true, Nodes: []Node{testNode(t, 1), testNode(t, 2)}, ScanGuard: floodGuard(0, 200, "observe")}
	peak := func(id string, count int, host, at string) string {
		return fmt.Sprintf(`{"identity":%q,"count":%d,"host":%q,"port":443,"window_s":10,"at":%q}`, id, count, host, at)
	}
	reads := [][]string{
		{peak("flvxl-1", 37, "1.1.1.1", "2026-11-27T10:00:00Z")}, // 11-27 18:00 TW
		{peak("flvxl-1", 12, "1.1.1.2", "2026-11-27T11:00:00Z"), peak("flvxl-2", 5, "2.2.2.2", "2026-11-27T11:00:00Z")},
		{peak("flvxl-1", 80, "1.1.1.3", "2026-11-27T16:30:00Z")}, // 11-28 00:30 TW
		{peak("flvxl-1", 90, "1.1.1.4", "2026-11-28T16:30:00Z")}, // 11-29 00:30 TW: 11-27 drops out
	}
	defer func(f func() time.Time) { scanNow = f }(scanNow)
	peaks := func() string {
		got := []string{}
		for _, p := range m.scanStatus().FloodPeaks {
			got = append(got, fmt.Sprintf("%d %s %s %d %s", p.ID, p.InboundTag, p.Day, p.Count, p.Host))
		}
		return strings.Join(got, "|")
	}
	want := []string{
		"1 flvxl-1 2026-11-27 37 1.1.1.1",
		"1 flvxl-1 2026-11-27 37 1.1.1.1|2 flvxl-2 2026-11-27 5 2.2.2.2",
		"1 flvxl-1 2026-11-27 37 1.1.1.1|1 flvxl-1 2026-11-28 80 1.1.1.3|2 flvxl-2 2026-11-27 5 2.2.2.2",
		// 11-29 01:00 TW: only yesterday (11-28) and today are kept.
		"1 flvxl-1 2026-11-28 80 1.1.1.3|1 flvxl-1 2026-11-29 90 1.1.1.4",
	}
	for i, r := range reads {
		now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC) // 20:00 TW
		if i == 3 {
			now = time.Date(2026, 11, 28, 17, 0, 0, 0, time.UTC) // 11-29 01:00 TW
		}
		scanNow = func() time.Time { return now }
		core.set(`{"version":1,"hits":[],"blocked":[],"flood_peak":[` + strings.Join(r, ",") + `]}`)
		scanTick(t, m, "e1")
		if got := peaks(); got != want[i] {
			t.Fatalf("read %d peaks\n got %s\nwant %s", i, got, want[i])
		}
	}
	for _, u := range core.scanURLs {
		if !strings.Contains(u, "peak=reset") {
			t.Fatalf("flood on but read without peak=reset: %s", u)
		}
	}
	// A node gone from the desired state takes its peaks along.
	core.set(`{"version":1,"hits":[],"blocked":[],"flood_peak":[` + peak("flvxl-2", 7, "2.2.2.3", "2026-11-28T17:00:00Z") + `]}`)
	scanTick(t, m, "e1")
	if !strings.Contains(peaks(), "flvxl-2") {
		t.Fatal("peak of node 2 missing")
	}
	m.desired.Nodes = []Node{testNode(t, 1)}
	m.desired.ScanGuard.Identities = []string{"flvxl-1"}
	core.set(`{"version":1,"hits":[],"blocked":[]}`)
	scanTick(t, m, "e1")
	if strings.Contains(peaks(), "flvxl-2") {
		t.Fatal("peak of a removed node kept")
	}
}

// Notices are bounded like the Core's observe ring.
func TestScanFloodNoticesBounded(t *testing.T) {
	m := NewManager(t.TempDir(), true)
	core := newScanCore(t, m, true)
	core.flood = true
	m.desired = Desired{Revision: 1, Enabled: true, Nodes: []Node{testNode(t, 1), testNode(t, 2)}, ScanGuard: floodGuard(0, 200, "observe")}
	hits := []string{}
	for i := 0; i < 1000; i++ {
		hits = append(hits, fmt.Sprintf(`{"identity":"flvxl-%d","type":"flood","count":200,"port":443,"host":"10.0.%d.%d","window_s":10,"at":"2026-11-28T15:00:00Z","seq":%d,"observe":true}`, i%2+1, i/250, i%250, 1795877484312097+int64(i)))
	}
	core.set(`{"version":1,"hits":[` + strings.Join(hits, ",") + `],"blocked":[]}`)
	scanTick(t, m, "e1")
	st := m.scanStatus()
	if len(st.Notices) != maxScanNotices || len(st.Hits) != 0 || m.ScanSeq() != 1795877484312097+999 {
		t.Fatalf("notices %d hits %d seq %d", len(st.Notices), len(st.Hits), m.ScanSeq())
	}
}

func TestScanFloodValidate(t *testing.T) {
	n1, n2 := testNode(t, 1), testNode(t, 2)
	base := func(g *ScanGuard) Desired {
		return Desired{Revision: 1, Enabled: true, Nodes: []Node{n1, n2}, ScanGuard: g}
	}
	for _, g := range []*ScanGuard{floodGuard(0, 200, ""), floodGuard(0, 20, "observe"), floodGuard(0, 100000, "block"), {Enabled: true, Identities: []string{"flvxl-1"}, Flood: 200}} {
		d := base(g)
		if err := d.validate(); err != nil {
			t.Fatalf("%+v: %v", g, err)
		}
	}
	bad := map[string]*ScanGuard{
		"low":    floodGuard(0, 19, "observe"),
		"high":   floodGuard(0, 100001, "observe"),
		"neg":    floodGuard(0, -1, "observe"),
		"window": {Enabled: true, Identities: []string{"flvxl-1"}, Flood: 200, FloodWindowS: 4},
		"wide":   {Enabled: true, Identities: []string{"flvxl-1"}, Flood: 200, FloodWindowS: 601},
		"action": floodGuard(0, 200, "kick"),
	}
	for name, g := range bad {
		d := base(g)
		if err := d.validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// A switched-off guard with half-edited flood values never breaks the push.
	d := base(&ScanGuard{Identities: []string{"flvxl-1"}, Flood: 5, FloodAction: "kick"})
	if err := d.validate(); err != nil {
		t.Fatal(err)
	}
}
