package probe

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Plan 378: price / currency sign / crown — whitelisted, omitted when empty;
// the cycle comes with a price even without days (switch off / no expiry).
func TestBuildSnapshotPriceCrown(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	in := demoInput(now)
	in.Nodes[0].PriceCents, in.Nodes[0].PriceCurrency, in.Nodes[0].RenewalCycle = 80000, "CNY", "year"
	in.Nodes[0].Crown = true
	in.Nodes[1].PriceCents, in.Nodes[1].PriceCurrency = 450, "USD" // no cycle → neutral pill
	in.Nodes[2].PriceCents, in.Nodes[2].PriceCurrency = 999, "EUR"  // unknown currency → not published
	snap := BuildSnapshot(in)
	n0 := snap.Nodes[0]
	if n0.Price != 80000 || n0.Cur != "¥" || n0.Cycle != "year" || !n0.Crown || n0.Days != nil {
		t.Fatalf("node 0 = %+v", n0)
	}
	want := "arch,cpu,crown,cur,cycle,disk,k,latency,load1,mem,name,net_in,net_out,online,os,price,region,seen,tcp,traffic_in,traffic_out,uptime"
	if got := strings.Join(keysOf(t, n0), ","); got != want {
		t.Fatalf("node keys\n got %s\nwant %s", got, want)
	}
	if n1 := snap.Nodes[1]; n1.Price != 450 || n1.Cur != "$" || n1.Cycle != "" || n1.Crown {
		t.Fatalf("node 1 = %+v", n1)
	}
	if n2 := snap.Nodes[2]; n2.Price != 0 || n2.Cur != "" {
		t.Fatalf("unknown currency published: %+v", n2)
	}
	raw, _ := json.Marshal(snap.Nodes[2])
	for _, bad := range []string{`"price"`, `"cur"`, `"crown"`, "EUR", "CNY", "USD"} {
		if bytes.Contains(raw, []byte(bad)) {
			t.Fatalf("empty node carries %s: %s", bad, raw)
		}
	}
	// Days on + expiry: the cycle from the expiry rule stays.
	in.ExpiryOn = true
	in.Nodes[0].ExpiryTime = now.Add(-24 * time.Hour).UnixMilli()
	if s := BuildSnapshot(in); s.Nodes[0].Days == nil || s.Nodes[0].Cycle != "year" || s.Nodes[0].Price != 80000 {
		t.Fatalf("with days: %+v", s.Nodes[0])
	}
}

// Plan 378: per-group machine order (positions, every shown member once,
// unordered members after in shown order) and the default open group.
func TestBuildSnapshotGroupOrderDefault(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	in := demoInput(now)
	in.Groups = []GroupInput{
		{Name: "空组", Nodes: []int64{99}, Open: true}, // not published → its Open is ignored
		{Name: "IXP", Nodes: []int64{11, 12, 13}, Order: []int64{13, 99, 11, 13}},
		{Name: "家宽", Nodes: []int64{12, 13}, Open: true},
		{Name: "无序", Nodes: []int64{11}},
	}
	snap := BuildSnapshot(in)
	if len(snap.Groups) != 3 {
		t.Fatalf("groups %+v", snap.Groups)
	}
	if o := snap.Groups[0].O; len(o) != 3 || o[0] != 2 || o[1] != 0 || o[2] != 1 {
		t.Fatalf("IXP order %v (want 13, 11, then 12 → 2,0,1)", o)
	}
	if snap.Groups[1].O != nil || snap.Groups[2].O != nil {
		t.Fatalf("order published without one: %+v", snap.Groups)
	}
	if snap.GroupDefault == nil || *snap.GroupDefault != 1 {
		t.Fatalf("default group %v", snap.GroupDefault)
	}
	if got := strings.Join(keysOf(t, snap.Groups[0]), ","); got != "name,o" {
		t.Fatalf("group keys %s", got)
	}
	// Hide node 13 → it leaves the order; ordered member 11 stays first.
	in.Nodes = in.Nodes[:2]
	s := BuildSnapshot(in)
	if o := s.Groups[0].O; len(o) != 2 || o[0] != 0 || o[1] != 1 {
		t.Fatalf("order after hiding 13: %v", o)
	}
	// No open group → field omitted.
	in.Groups[2].Open = false
	raw, _ := json.Marshal(BuildSnapshot(in))
	if bytes.Contains(raw, []byte(`group_default`)) {
		t.Fatalf("group_default without a default: %s", raw)
	}
}
