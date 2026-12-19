package repo

import (
	"database/sql"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func autoNode(serverIP, v4, v6, extras, auto string) *model.Node {
	ns := func(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
	return &model.Node{ID: 7, ServerIP: serverIP, ServerIPV4: ns(v4), ServerIPV6: ns(v6), ExtraIPs: ns(extras), ExtraIPsAuto: auto}
}

func TestPlanAutoExtras(t *testing.T) {
	t0 := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		node       *model.Node
		nic        []string
		owned      []string
		domainMode bool
		gated      bool
		now        time.Time
		state      *AutoExtraState
		wantExtras string
		wantAuto   string
		wantChange bool
		wantRemove map[string]string
		wantNext   bool
	}{
		{
			name:       "main ip only on nic: nothing",
			node:       autoNode("203.0.113.9", "203.0.113.9", "", "", ""),
			nic:        []string{"203.0.113.9"},
			wantExtras: "", wantAuto: "",
		},
		{
			name:       "second v4 + v6 added as auto, after manual",
			node:       autoNode("198.51.100.1", "198.51.100.1", "", `["192.0.2.50"]`, ""),
			nic:        []string{"198.51.100.1", "198.51.100.2", "2001:db8:1::5"},
			wantExtras: "192.0.2.50,198.51.100.2,2001:db8:1::5", wantAuto: "198.51.100.2,2001:db8:1::5", wantChange: true,
		},
		{
			name:       "manual entry on the nic stays manual",
			node:       autoNode("198.51.100.1", "", "", `["198.51.100.2"]`, ""),
			nic:        []string{"198.51.100.1", "198.51.100.2"},
			wantExtras: "198.51.100.2", wantAuto: "",
		},
		{
			name:       "v6 main typed: not duplicated",
			node:       autoNode("198.51.100.1", "198.51.100.1", "2001:db8::10", "", ""),
			nic:        []string{"198.51.100.1", "2001:db8::10"},
			wantExtras: "", wantAuto: "",
		},
		{
			name:       "ddns owned address is left to ddns",
			node:       autoNode("hk.example.com", "", "hk6.example.com", "", ""),
			nic:        []string{"2001:db8:aa::1", "2001:db8:bb::1"},
			owned:      []string{"2001:db8:aa::1", "2001:db8:bb::1"},
			wantExtras: "", wantAuto: "",
		},
		{
			name:       "missing auto kept within grace, next check set",
			node:       autoNode("198.51.100.1", "", "", `["2001:db8:1::5"]`, `["2001:db8:1::5"]`),
			nic:        []string{"198.51.100.1"},
			now:        t0,
			wantExtras: "2001:db8:1::5", wantAuto: "2001:db8:1::5", wantNext: true,
		},
		{
			name:       "missing auto removed after grace",
			node:       autoNode("198.51.100.1", "", "", `["2001:db8:1::5","192.0.2.7"]`, `["2001:db8:1::5"]`),
			nic:        []string{"198.51.100.1"},
			now:        t0.Add(AutoExtraGrace),
			state:      &AutoExtraState{MissingSince: map[string]time.Time{"2001:db8:1::5": t0}},
			wantExtras: "192.0.2.7", wantAuto: "", wantChange: true,
			wantRemove: map[string]string{"2001:db8:1::5": ""},
		},
		{
			name: "new prefix replaces old one (paired)",
			node: autoNode("198.51.100.1", "", "", `["2001:db8:2::5","2001:db8:1::5"]`, `["2001:db8:1::5","2001:db8:2::5"]`),
			nic:  []string{"198.51.100.1", "2001:db8:2::5"},
			now:  t0.Add(AutoExtraGrace + time.Second),
			state: &AutoExtraState{
				MissingSince: map[string]time.Time{"2001:db8:1::5": t0},
				AddedAt:      map[string]time.Time{"2001:db8:2::5": t0.Add(2 * time.Second)},
			},
			wantExtras: "2001:db8:2::5", wantAuto: "2001:db8:2::5", wantChange: true,
			wantRemove: map[string]string{"2001:db8:1::5": "2001:db8:2::5"},
		},
		{
			name:       "auto that became main leaves the list",
			node:       autoNode("198.51.100.1", "198.51.100.1", "2001:db8:1::5", `["2001:db8:1::5"]`, `["2001:db8:1::5"]`),
			nic:        []string{"198.51.100.1", "2001:db8:1::5"},
			wantExtras: "", wantAuto: "", wantChange: true,
		},
		{
			name:       "auto now owned by ddns (literal mode) becomes manual",
			node:       autoNode("198.51.100.1", "", "", `["2001:db8:1::5"]`, `["2001:db8:1::5"]`),
			nic:        []string{"198.51.100.1", "2001:db8:1::5"},
			owned:      []string{"2001:db8:1::5"},
			wantExtras: "2001:db8:1::5", wantAuto: "", wantChange: true,
		},
		{
			name:       "auto now owned by ddns (domain mode) is dropped",
			node:       autoNode("198.51.100.1", "", "", `["2001:db8:1::5"]`, `["2001:db8:1::5"]`),
			nic:        []string{"198.51.100.1", "2001:db8:1::5"},
			owned:      []string{"2001:db8:1::5"},
			domainMode: true,
			wantExtras: "", wantAuto: "", wantChange: true,
			wantRemove: map[string]string{"2001:db8:1::5": ""},
		},
		{
			name:       "NAT box: no public NIC address, nothing added, manual kept",
			node:       autoNode("120.253.251.146", "120.253.251.146", "", `["114.28.144.72"]`, ""),
			nic:        nil,
			wantExtras: "114.28.144.72", wantAuto: "",
		},
		{
			name:       "Cloudflare WARP IPv6 from an old agent is not an entry",
			node:       autoNode("198.51.100.1", "", "", "", ""),
			nic:        []string{"198.51.100.1", "2606:4700:110:8a2c:1::2"},
			wantExtras: "", wantAuto: "",
		},
		{
			name:       "gated box (Nobrand): uplink IPv6 never added, auto ones leave at once",
			node:       autoNode("120.253.251.133", "120.253.251.133", "", `["114.28.144.69","2a14:7586:6114:1::5"]`, `["2a14:7586:6114:1::5"]`),
			nic:        []string{"2a14:7586:6114:1::5", "2a14:7586:6114:1::6"},
			gated:      true,
			wantExtras: "114.28.144.69", wantAuto: "", wantChange: true,
			wantRemove: map[string]string{"2a14:7586:6114:1::5": ""},
		},
		{
			name:       "stale auto value not in extras is cleaned",
			node:       autoNode("198.51.100.1", "", "", `["192.0.2.7"]`, `["2001:db8:9::9"]`),
			nic:        []string{"198.51.100.1"},
			wantExtras: "192.0.2.7", wantAuto: "", wantChange: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := c.state
			if st == nil {
				st = &AutoExtraState{}
			}
			owned := map[string]bool{}
			for _, o := range c.owned {
				owned[o] = true
			}
			now := c.now
			if now.IsZero() {
				now = t0
			}
			p := PlanAutoExtras(AutoExtraInput{Node: c.node, NIC: c.nic, Owned: owned, DomainMode: c.domainMode, Gated: c.gated, Now: now}, st)
			if got := strings.Join(p.Extras, ","); got != c.wantExtras {
				t.Errorf("extras = %q, want %q", got, c.wantExtras)
			}
			if got := strings.Join(p.Auto, ","); got != c.wantAuto {
				t.Errorf("auto = %q, want %q", got, c.wantAuto)
			}
			if p.Changed != c.wantChange {
				t.Errorf("changed = %v, want %v", p.Changed, c.wantChange)
			}
			if len(p.Removed) != len(c.wantRemove) {
				t.Errorf("removed = %v, want %v", p.Removed, c.wantRemove)
			}
			for k, v := range c.wantRemove {
				if p.Removed[k] != v {
					t.Errorf("removed[%s] = %q, want %q", k, p.Removed[k], v)
				}
			}
			if (!p.NextCheck.IsZero()) != c.wantNext {
				t.Errorf("nextCheck = %v, want set=%v", p.NextCheck, c.wantNext)
			}
		})
	}
}

func TestPlanAutoExtrasBlipAndCap(t *testing.T) {
	t0 := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	node := autoNode("198.51.100.1", "", "", `["2001:db8:1::5"]`, `["2001:db8:1::5"]`)
	st := &AutoExtraState{}
	// Address gone for a moment (networkd restart) …
	p := PlanAutoExtras(AutoExtraInput{Node: node, NIC: []string{"198.51.100.1"}, Now: t0}, st)
	if p.Changed || st.MissingSince["2001:db8:1::5"].IsZero() {
		t.Fatalf("blip: changed=%v missing=%v", p.Changed, st.MissingSince)
	}
	// … and back: nothing changes, the pending removal is forgotten.
	p = PlanAutoExtras(AutoExtraInput{Node: node, NIC: []string{"198.51.100.1", "2001:db8:1::5"}, Now: t0.Add(time.Minute)}, st)
	if p.Changed || len(st.MissingSince) != 0 || !p.NextCheck.IsZero() {
		t.Fatalf("back: changed=%v missing=%v next=%v", p.Changed, st.MissingSince, p.NextCheck)
	}

	// Cap: 15 manual + many NIC addresses → only one auto fits.
	manual := []string{}
	for i := 10; i < 25; i++ {
		manual = append(manual, "192.0.2."+strconv.Itoa(i))
	}
	full := autoNode("198.51.100.1", "", "", encodeIPList(manual), "")
	nic := []string{"198.51.100.1", "198.51.100.2", "198.51.100.3", "198.51.100.4"}
	p = PlanAutoExtras(AutoExtraInput{Node: full, NIC: nic, Now: t0}, &AutoExtraState{})
	if len(p.Extras) != MaxNodeExtraIPs || strings.Join(p.Auto, ",") != "198.51.100.2" {
		t.Fatalf("cap: extras=%d auto=%v", len(p.Extras), p.Auto)
	}
}

func TestMergeManualExtraIPs(t *testing.T) {
	node := autoNode("198.51.100.1", "198.51.100.1", "", `["192.0.2.7","198.51.100.2","2001:db8:1::5"]`, `["198.51.100.2","2001:db8:1::5"]`)
	cases := []struct {
		name, submitted, v6, wantExtras, wantAuto, wantErr string
	}{
		{name: "new dialog sends manual only", submitted: "192.0.2.7",
			wantExtras: `["192.0.2.7","198.51.100.2","2001:db8:1::5"]`, wantAuto: `["198.51.100.2","2001:db8:1::5"]`},
		{name: "old dialog sends everything", submitted: `["192.0.2.7","198.51.100.2","2001:db8:1::5"]`,
			wantExtras: `["192.0.2.7","198.51.100.2","2001:db8:1::5"]`, wantAuto: `["198.51.100.2","2001:db8:1::5"]`},
		{name: "manual removed, auto kept", submitted: "",
			wantExtras: `["198.51.100.2","2001:db8:1::5"]`, wantAuto: `["198.51.100.2","2001:db8:1::5"]`},
		{name: "auto typed as main v6 leaves the list", submitted: "192.0.2.7", v6: "2001:db8:1::5",
			wantExtras: `["192.0.2.7","198.51.100.2"]`, wantAuto: `["198.51.100.2"]`},
		{name: "manual duplicate of main still refused", submitted: "198.51.100.1",
			wantErr: "与节点主 IP 重复"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			extras, auto, err := MergeManualExtraIPs(c.submitted, node, "198.51.100.1", "198.51.100.1", c.v6)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if extras != c.wantExtras || auto != c.wantAuto {
				t.Fatalf("got %s / %s, want %s / %s", extras, auto, c.wantExtras, c.wantAuto)
			}
		})
	}
	// A node without auto entries behaves exactly like before.
	plain := autoNode("198.51.100.1", "", "", "", "")
	extras, auto, err := MergeManualExtraIPs("192.0.2.7\n192.0.2.8", plain, "198.51.100.1")
	if err != nil || extras != `["192.0.2.7","192.0.2.8"]` || auto != "" {
		t.Fatalf("plain: %s %s %v", extras, auto, err)
	}
}
