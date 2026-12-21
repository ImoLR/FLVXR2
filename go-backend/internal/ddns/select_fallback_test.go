package ddns

import "testing"

// Plan 444: the fallback matrix of PickAddress.
func TestPickAddressFallbackMatrix(t *testing.T) {
	const (
		seenV4 = "123.204.3.9" // panel-seen IPv4 (agent on IPv4)
		seenV6 = "2001:b011:9805:15db:be24:11ff:fed1:2032"
		repV4  = "114.41.82.10"    // node.reported_ip_v4
		nicV4  = "179.253.229.113" // public IPv4 on a NIC
		ctV6   = "240e:b8f:80d:5104:ca:8aff:fec0:2813"
		cuV6   = "2408:820c:750d:2794:ca:8aff:fec0:2813"
	)
	nic := AgentAddrs{V4: []string{nicV4}, V6: []string{cuV6}}
	online := func(panel, reported string, addrs *AgentAddrs) Inputs {
		in := Inputs{Online: true, AddrReport: true, PanelIP: panel, ReportedV4: reported}
		if addrs != nil {
			in.HaveAddrs, in.Addrs = true, *addrs
		}
		return in
	}
	empty := AgentAddrs{V4: []string{}, V6: []string{}}
	cases := []struct {
		name        string
		typ, source string
		prefix      string
		in          Inputs
		want, via   string
		wait        bool
	}{
		// A · configured source wins whenever it has an address.
		{"A panel: seen v4", "A", SourcePanel, "", online(seenV4, repV4, &nic), seenV4, SourcePanel, false},
		{"A reported: reported", "A", SourceReported, "", online(seenV4, repV4, &nic), repV4, SourceReported, false},
		{"A iface: nic", "A", SourceIface, "", online(seenV4, repV4, &nic), nicV4, SourceIface, false},
		// A · the 12-21 incident: agent on IPv6, egress IPv4 reported.
		{"A panel: agent on IPv6 → reported", "A", SourcePanel, "", online(seenV6, repV4, &empty), repV4, SourceReported, false},
		{"A panel: v6 + no report → nic", "A", SourcePanel, "", online(seenV6, "", &nic), nicV4, SourceIface, false},
		{"A panel: private seen → reported", "A", SourcePanel, "", online("192.168.89.38", repV4, nil), repV4, SourceReported, false},
		{"A panel: nothing anywhere", "A", SourcePanel, "", online(seenV6, "", &empty), "", "", false},
		{"A reported: empty → panel", "A", SourceReported, "", online(seenV4, "", &nic), seenV4, SourcePanel, false},
		{"A reported: bogus → nic", "A", SourceReported, "", online(seenV6, "10.0.0.1", &nic), nicV4, SourceIface, false},
		{"A iface: no NIC v4 → panel", "A", SourceIface, "", online(seenV4, repV4, &empty), seenV4, SourcePanel, false},
		{"A iface: no NIC v4, v6 conn → reported", "A", SourceIface, "", online(seenV6, repV4, &empty), repV4, SourceReported, false},
		// A iface waits for this session's NIC report (no jump right after a reconnect).
		{"A iface: report pending → wait", "A", SourceIface, "", online(seenV4, repV4, nil), "", "", true},
		// An agent that cannot report NIC addresses falls back at once.
		{"A iface: old agent → panel", "A", SourceIface, "", Inputs{Online: true, PanelIP: seenV4, ReportedV4: repV4}, seenV4, SourcePanel, false},
		// Offline: configured source only (no stored-IP fallback).
		{"A panel offline", "A", SourcePanel, "", Inputs{ReportedV4: repV4}, "", "", false},
		{"A reported offline", "A", SourceReported, "", Inputs{ReportedV4: repV4}, repV4, SourceReported, false},
		{"A iface offline", "A", SourceIface, "", Inputs{ReportedV4: repV4}, "", "", false},
		// static never moves, online or not.
		{"A static", "A", SourceStatic, "120.253.251.132", online(seenV4, repV4, &nic), "120.253.251.132", SourceStatic, false},
		{"A static offline", "A", SourceStatic, "120.253.251.132", Inputs{}, "120.253.251.132", SourceStatic, false},
		{"A static bad", "A", SourceStatic, "10.1.1.1", online(seenV4, repV4, &nic), "", "", false},

		// AAAA · the NIC report first.
		{"AAAA auto: nic", "AAAA", SourceAuto, "", online(seenV6, "", &nic), cuV6, SourceAuto, false},
		{"AAAA cu: nic", "AAAA", SourceCU, "", online(seenV6, "", &nic), cuV6, SourceCU, false},
		// AAAA · NIC has nothing matching → panel-seen IPv6 if it matches.
		{"AAAA auto: no nic v6 → seen", "AAAA", SourceAuto, "", online(seenV6, "", &empty), seenV6, SourcePanel, false},
		{"AAAA auto: seen is v4", "AAAA", SourceAuto, "", online(seenV4, "", &empty), "", "", false},
		{"AAAA ct: seen ct", "AAAA", SourceCT, "", online(ctV6, "", &nic), ctV6, SourcePanel, false},
		{"AAAA ct: seen not ct", "AAAA", SourceCT, "", online(seenV6, "", &nic), "", "", false},
		{"AAAA cm: seen cu", "AAAA", SourceCM, "", online(cuV6, "", &empty), "", "", false},
		{"AAAA cu: seen cu", "AAAA", SourceCU, "", online(cuV6, "", &empty), cuV6, SourcePanel, false},
		{"AAAA prefix: seen matches", "AAAA", SourcePrefix, "2001:b011", online(seenV6, "", &nic), seenV6, SourcePanel, false},
		{"AAAA prefix cidr: seen matches", "AAAA", SourcePrefix, "2001:b011::/32", online(seenV6, "", &nic), seenV6, SourcePanel, false},
		{"AAAA prefix: seen other", "AAAA", SourcePrefix, "2408:820c", online(seenV6, "", &empty), "", "", false},
		{"AAAA auto: report pending → wait", "AAAA", SourceAuto, "", online(seenV6, "", nil), "", "", true},
		{"AAAA auto: offline", "AAAA", SourceAuto, "", Inputs{PanelIP: ""}, "", "", false},
		{"AAAA auto: old agent → seen", "AAAA", SourceAuto, "", Inputs{Online: true, PanelIP: seenV6}, seenV6, SourcePanel, false},
		{"AAAA auto: seen documentation range", "AAAA", SourceAuto, "", online("2001:db8::1", "", &empty), "", "", false},
		{"AAAA static", "AAAA", SourceStatic, "2407:cdc0:d003:2c06:badb:71b:f533:104d", online(seenV6, "", &nic), "2407:cdc0:d003:2c06:badb:71b:f533:104d", SourceStatic, false},
	}
	for _, c := range cases {
		got := PickAddress(c.typ, c.source, c.prefix, c.in)
		if got.Addr != c.want || got.Via != c.via || got.Wait != c.wait {
			t.Errorf("%s: got %+v, want addr %q via %q wait %v", c.name, got, c.want, c.via, c.wait)
		}
	}
}

// The configured order is deterministic: two candidates never swap.
func TestPickAddressDeterministicOrder(t *testing.T) {
	in := Inputs{Online: true, AddrReport: true, HaveAddrs: true, Addrs: AgentAddrs{V4: []string{"179.253.229.113"}},
		PanelIP: "2001:b011::1", ReportedV4: "114.41.82.10"}
	for i := 0; i < 50; i++ {
		if got := PickAddress("A", SourcePanel, "", in); got.Addr != "114.41.82.10" || got.Via != SourceReported {
			t.Fatalf("run %d: %+v", i, got)
		}
	}
}

func TestSameIP(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.2.3.4", "1.2.3.4", true},
		{"::ffff:1.2.3.4", "1.2.3.4", true},
		{"2001:DB8::1", "2001:db8::1", true},
		{"[2001:db8::1]", "2001:db8::1", true},
		{"1.2.3.4", "1.2.3.5", false},
		{"", "", true},
		{"", "1.2.3.4", false},
	} {
		if got := SameIP(c.a, c.b); got != c.want {
			t.Errorf("SameIP(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
