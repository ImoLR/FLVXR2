package repo

import (
	"database/sql"
	"errors"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/sublink"
)

// Plan 405 「入口：IPv4 / IPv6」.

func TestLandingIPv6EntryOf(t *testing.T) {
	v6 := func(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
	rec := func(domain, typ, role, ip string, inx int) model.NodeDDNSRecord {
		return model.NodeDDNSRecord{NodeID: 7, Domain: domain, RecordType: typ, Role: role, RecordID: "r-" + domain + typ, CurrentIP: ip, Inx: inx}
	}
	ddnsNode := model.Node{ID: 7, ServerIP: "203.0.113.7", ServerIPV6: v6("2001:db8::7"), DDNSEnabled: true}
	cases := []struct {
		name string
		node model.Node
		recs []model.NodeDDNSRecord
		hasA map[string]bool
		want LandingIPv6Entry
	}{
		{"no IPv6 at all", model.Node{ID: 7, ServerIP: "203.0.113.7"}, nil, nil, LandingIPv6Entry{}},
		{"IPv4 in the IPv6 field", model.Node{ID: 7, ServerIPV6: v6("203.0.113.8")}, nil, nil, LandingIPv6Entry{}},
		{"literal", model.Node{ID: 7, ServerIPV6: v6("[2001:DB8::0:7]")}, nil, nil, LandingIPv6Entry{Host: "2001:db8::7"}},
		{"AAAA-only extra DDNS name beats the literal", ddnsNode,
			[]model.NodeDDNSRecord{rec("main.example.com", "A", model.DDNSRoleMain, "203.0.113.7", 0), rec("V6.Example.com", "AAAA", model.DDNSRoleExtra, "2001:db8::99", 1)},
			map[string]bool{"main.example.com": true},
			LandingIPv6Entry{Host: "v6.example.com", IP: "2001:db8::99", Domain: true, AAAAOnly: true, DDNS: true}},
		{"main AAAA first", ddnsNode,
			[]model.NodeDDNSRecord{rec("x6.example.com", "AAAA", model.DDNSRoleExtra, "2001:db8::98", 0), rec("m6.example.com", "AAAA", model.DDNSRoleMain, "2001:db8::97", 1)},
			nil, LandingIPv6Entry{Host: "m6.example.com", IP: "2001:db8::97", Domain: true, AAAAOnly: true, DDNS: true}},
		{"dual-stack name → literal field", ddnsNode,
			[]model.NodeDDNSRecord{rec("dual.example.com", "AAAA", model.DDNSRoleMain, "2001:db8::96", 0)},
			map[string]bool{"dual.example.com": true}, LandingIPv6Entry{Host: "2001:db8::7"}},
		{"dual-stack name, no literal → its current IPv6", model.Node{ID: 7, ServerIPV6: v6("dual.example.com"), DDNSEnabled: true},
			[]model.NodeDDNSRecord{rec("dual.example.com", "AAAA", model.DDNSRoleMain, "2001:db8::96", 0), rec("dual.example.com", "A", model.DDNSRoleMain, "203.0.113.7", 0)},
			nil, LandingIPv6Entry{Host: "2001:db8::96", DDNS: true}},
		{"DDNS off: records ignored, field name kept", model.Node{ID: 7, ServerIPV6: v6("V6.example.com")},
			[]model.NodeDDNSRecord{rec("v6.example.com", "AAAA", model.DDNSRoleMain, "2001:db8::99", 0)},
			nil, LandingIPv6Entry{Host: "v6.example.com", Domain: true}},
		{"国内入口：不用域名", model.Node{ID: 7, ServerIPV6: v6("2001:db8::7"), DDNSEnabled: true, NoDomain: true},
			[]model.NodeDDNSRecord{rec("v6.example.com", "AAAA", model.DDNSRoleMain, "2001:db8::99", 0)},
			nil, LandingIPv6Entry{Host: "2001:db8::7"}},
		{"record not in Cloudflare yet", model.Node{ID: 7, DDNSEnabled: true},
			[]model.NodeDDNSRecord{{NodeID: 7, Domain: "v6.example.com", RecordType: "AAAA", Role: model.DDNSRoleMain, CurrentIP: "2001:db8::99"}},
			nil, LandingIPv6Entry{}},
		{"hand-typed name with a known A record", model.Node{ID: 7, ServerIPV6: v6("both.example.com")}, nil,
			map[string]bool{"both.example.com": true}, LandingIPv6Entry{Host: "both.example.com", Domain: true, HasA: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := LandingIPv6EntryOf(c.node, c.recs, c.hasA); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// landingIPv6Fixture: the landing fixture (node 601: 203.0.113.1, IPv6
// 2001:db8::1) plus a server on a node without any IPv6 (node 611).
func landingIPv6Fixture(t *testing.T, dialect string) (*Repository, *model.LandingServer, *model.LandingServer) {
	t.Helper()
	r, s := landingRepoFixture(t, dialect)
	orphanSeed(t, r, &model.Node{ID: 611, Name: "v4 only", ServerIP: "198.51.100.11", Port: "10000-19999", LandingCapable: true, Status: 1})
	s4, err := r.EnableLandingServer(611)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SaveLandingServer(s4, []int64{701}); err != nil {
		t.Fatal(err)
	}
	return r, s, s4
}

func directLink(t *testing.T, r *Repository, n *model.LandingNode) LandingLink {
	t.Helper()
	links, err := r.LandingNodeLinks(*n)
	if err != nil || len(links) == 0 || links[0].Kind != "direct" {
		t.Fatalf("links=%+v err=%v", links, err)
	}
	return links[0]
}

func linkHost(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("link %q: %v", raw, err)
	}
	return u.Host
}

func subDirect(t *testing.T, r *Repository, userID, landingID int64) SubPanelLink {
	t.Helper()
	d, err := r.SubPanelLinks(userID, nil, []int64{landingID}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range d.Links {
		if l.Ref.Kind == sublink.RefLandingDirect && l.Ref.LandingID == landingID {
			return l
		}
	}
	t.Fatalf("no 直连 sub link for landing %d: %+v", landingID, d.Links)
	return SubPanelLink{}
}

func TestLandingIPv6EntryLinksSubsAndFallback(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r, s, s4 := landingIPv6Fixture(t, dialect)

			// A server whose node has no IPv6: IPv6 refused, IPv4 as before.
			if _, err := r.CreateLandingNodeEntry(501, s4.ID, "v6 nope", "ss2022", false, "v6"); !errors.Is(err, ErrLandingNoIPv6) {
				t.Fatalf("v6 on a v4-only server: %v", err)
			}
			if _, err := r.CreateLandingNodeEntry(501, s4.ID, "bad", "ss2022", false, "v5"); err == nil {
				t.Fatal("unknown entry accepted")
			}
			plain, err := r.CreateLandingNode(501, s4.ID, "plain", "vless_reality_vision", false)
			if err != nil {
				t.Fatal(err)
			}
			viaEntry, err := r.CreateLandingNodeEntry(501, s4.ID, "plain v4", "vless_reality_vision", false, "v4")
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range []*model.LandingNode{plain, viaEntry} {
				cur, _ := r.GetLandingNode(n.ID)
				if cur.EntryIPv6() || cur.EntryFamily != model.LandingEntryV4 {
					t.Fatalf("v4 node stored %q", cur.EntryFamily)
				}
				l := directLink(t, r, cur)
				if h := linkHost(t, l.URL); h != "198.51.100.11:"+strconv.Itoa(cur.Port) || l.EntryLabel != nil {
					t.Fatalf("v4 link %+v", l)
				}
				sl := subDirect(t, r, 501, cur.ID)
				if sl.Node.Up.Server != "198.51.100.11" || sl.Node.AAAAOnly || sl.Node.EntryDomain != "" || sl.Detail != "198.51.100.11:"+strconv.Itoa(cur.Port) {
					t.Fatalf("v4 sub %+v", sl)
				}
			}

			// IPv4 node on the IPv6 server: unchanged.
			v4, err := r.CreateLandingNode(501, s.ID, "v4 here", "ss2022", false)
			if err != nil {
				t.Fatal(err)
			}
			if h := linkHost(t, directLink(t, r, v4).URL); h != "203.0.113.1:"+strconv.Itoa(v4.Port) {
				t.Fatalf("v4 node on v6 server: %s", h)
			}

			// IPv6 node, literal address: bracketed in the link, literal in subs.
			n6, err := r.CreateLandingNodeEntry(501, s.ID, "v6 node", "vless_reality_vision", false, "v6")
			if err != nil {
				t.Fatal(err)
			}
			if !n6.EntryIPv6() {
				t.Fatalf("stored %q", n6.EntryFamily)
			}
			n6, _ = r.GetLandingNode(n6.ID)
			l := directLink(t, r, n6)
			port := strconv.Itoa(n6.Port)
			if h := linkHost(t, l.URL); h != "[2001:db8::1]:"+port || l.EntryLabel == nil || !l.EntryLabel.IPv6 {
				t.Fatalf("v6 literal link %+v", l)
			}
			sl := subDirect(t, r, 501, n6.ID)
			if sl.Node.Up.Server != "2001:db8::1" || sl.Node.AAAAOnly || sl.Node.EntryDomain != "" || sl.Detail != "[2001:db8::1]:"+port {
				t.Fatalf("v6 literal sub %+v", sl)
			}

			// AAAA-only DDNS name (extra record next to an A main): the link
			// uses the name; the sub is built on its IPv6 (plan 302 path) and
			// gives the name + AAAAOnly to clients that resolve it.
			if err := r.db.Model(&model.Node{}).Where("id = ?", 601).Update("ddns_enabled", true).Error; err != nil {
				t.Fatal(err)
			}
			orphanSeed(t, r,
				&model.NodeDDNSRecord{NodeID: 601, Domain: "main.example.com", RecordType: "A", Role: model.DDNSRoleMain, RecordID: "ra", CurrentIP: "203.0.113.1"},
				&model.NodeDDNSRecord{NodeID: 601, Domain: "v6.example.com", RecordType: "AAAA", Role: model.DDNSRoleExtra, RecordID: "r6", CurrentIP: "2001:db8::99", Inx: 1})
			l = directLink(t, r, n6)
			if h := linkHost(t, l.URL); h != "v6.example.com:"+port || !l.EntryLabel.IPv6 {
				t.Fatalf("v6 DDNS link %+v", l)
			}
			sl = subDirect(t, r, 501, n6.ID)
			if sl.Node.Up.Server != "2001:db8::99" || sl.Node.EntryDomain != "v6.example.com" || sl.Node.AAAAOnly || sl.Detail != "v6.example.com:"+port {
				t.Fatalf("v6 DDNS sub %+v", sl)
			}
			named := sublink.UseEntryDomains([]sublink.Node{sl.Node})
			if named[0].Up.Server != "v6.example.com" || !named[0].AAAAOnly {
				t.Fatalf("entry-domain clients %+v", named[0])
			}
			if y, _ := sublink.Clash(named, "", false); !strings.Contains(string(y), "ipv6: true") {
				t.Fatalf("clash dns ipv6 not on:\n%s", y)
			}
			if y, _ := sublink.Clash([]sublink.Node{sl.Node}, "", false); strings.Contains(string(y), "ipv6: true") {
				t.Fatal("literal render turned ipv6 on")
			}
			// The IPv4 node on the same server: still the IPv4 host.
			if h := linkHost(t, directLink(t, r, v4).URL); h != "203.0.113.1:"+strconv.Itoa(v4.Port) {
				t.Fatalf("v4 node after DDNS: %s", h)
			}

			// The name gets an A record somewhere → dual-stack: the literal again.
			orphanSeed(t, r, &model.Node{ID: 612, Name: "other", ServerIP: "198.51.100.12"},
				&model.NodeDDNSRecord{NodeID: 612, Domain: "v6.example.com", RecordType: "A", Role: model.DDNSRoleMain, RecordID: "rx", CurrentIP: "198.51.100.12"})
			if h := linkHost(t, directLink(t, r, n6).URL); h != "[2001:db8::1]:"+port {
				t.Fatalf("dual-stack name: %s", h)
			}

			// The node loses IPv6: back to the IPv4 PublicHost (admin ⚠).
			if err := r.db.Exec("UPDATE node SET server_ip_v6 = NULL, ddns_enabled = ? WHERE id = 601", false).Error; err != nil {
				t.Fatal(err)
			}
			l = directLink(t, r, n6)
			if h := linkHost(t, l.URL); h != "203.0.113.1:"+port || l.EntryLabel != nil {
				t.Fatalf("fallback link %+v", l)
			}
			srv, _ := r.GetLandingServer(s.ID)
			e, err := r.LandingIPv6EntryOfNode(601)
			if err != nil || e.Available() {
				t.Fatalf("entry %+v %v", e, err)
			}
			if _, _, lost := LandingDirectHost(*n6, srv, e); !lost {
				t.Fatal("fallback not marked lost")
			}
			if sl = subDirect(t, r, 501, n6.ID); sl.Node.Up.Server != "203.0.113.1" || sl.Node.EntryDomain != "" {
				t.Fatalf("fallback sub %+v", sl)
			}
			if _, err := r.CreateLandingNodeEntry(501, s.ID, "v6 again", "ss2022", false, "v6"); !errors.Is(err, ErrLandingNoIPv6) {
				t.Fatalf("v6 create after IPv6 gone: %v", err)
			}
		})
	}
}

func TestLandingIPv6EntryUserSubdomain(t *testing.T) {
	r, s, _ := landingIPv6Fixture(t, "sqlite")
	if err := r.db.Model(&model.Node{}).Where("id = ?", 601).Updates(map[string]interface{}{
		"ddns_enabled": true, "user_subdomain_enabled": true, "ddns_provider_id": 1}).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	orphanSeed(t, r,
		&model.NodeDDNSRecord{NodeID: 601, Domain: "main.example.com", RecordType: "A", Role: model.DDNSRoleMain, RecordID: "ra", CurrentIP: "203.0.113.1", ZoneID: "z"},
		&model.NodeDDNSRecord{NodeID: 601, Domain: "v6.example.com", RecordType: "AAAA", Role: model.DDNSRoleExtra, RecordID: "r6", CurrentIP: "2001:db8::99", ZoneID: "z", Inx: 1},
		&model.UserSubdomain{UserID: 501, NodeID: 601, OriginNodeID: 601, Label: "u4", Domain: "u4.example.com", RecordID: "c4", Target: "main.example.com",
			State: model.UserSubdomainActive, Status: model.UserSubdomainSyncSynced, ReadyAt: now, CreatedTime: now},
		&model.UserSubdomain{UserID: 501, NodeID: 601, OriginNodeID: 601, Label: "u6", Domain: "u6.example.com", RecordID: "c6", Target: "v6.example.com",
			RecordDomain: "v6.example.com", State: model.UserSubdomainActive, Status: model.UserSubdomainSyncSynced, ReadyAt: now, CreatedTime: now})
	v4, err := r.CreateLandingNode(501, s.ID, "v4", "ss2022", false)
	if err != nil {
		t.Fatal(err)
	}
	n6, err := r.CreateLandingNodeEntry(501, s.ID, "v6", "ss2022", false, "v6")
	if err != nil {
		t.Fatal(err)
	}
	if h := linkHost(t, directLink(t, r, v4).URL); h != "u4.example.com:"+strconv.Itoa(v4.Port) {
		t.Fatalf("v4 name: %s", h)
	}
	if h := linkHost(t, directLink(t, r, n6).URL); h != "u6.example.com:"+strconv.Itoa(n6.Port) {
		t.Fatalf("v6 name: %s", h)
	}
	sl := subDirect(t, r, 501, n6.ID)
	if sl.Node.Up.Server != "u6.example.com" || !sl.Node.AAAAOnly || sl.Node.EntryDomain != "" {
		t.Fatalf("v6 name sub %+v", sl)
	}
	if sl4 := subDirect(t, r, 501, v4.ID); sl4.Node.Up.Server != "u4.example.com" || sl4.Node.AAAAOnly {
		t.Fatalf("v4 name sub %+v", sl4)
	}
	// No name for the AAAA record yet: withheld (never the node's domain).
	if err := r.db.Where("label = ?", "u6").Delete(&model.UserSubdomain{}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := r.LandingNodeLinks(*n6); err == nil {
		t.Fatal("v6 link handed out without the user's name")
	}
	d, err := r.SubPanelLinks(501, nil, []int64{n6.ID}, false)
	if err != nil || len(d.Links) != 0 {
		t.Fatalf("withheld v6 entry in sub: %+v %v", d, err)
	}
}
