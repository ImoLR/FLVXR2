package nodeaddr

import (
	"fmt"
	"net/netip"
	"reflect"
	"testing"
)

func a(ip, iface string, opts ...func(*Addr)) Addr {
	out := Addr{IP: netip.MustParseAddr(ip), Iface: iface}
	for _, o := range opts {
		o(&out)
	}
	return out
}

func def(x *Addr)  { x.DefaultRoute = true }
func tmp(x *Addr)  { x.Temporary = true }
func depr(x *Addr) { x.Deprecated = true }
func tent(x *Addr) { x.Tentative = true }

func TestFilterKeepsStablePublicAddresses(t *testing.T) {
	got := Filter([]Addr{
		a("fe80::ca:8aff:fec0:2813", "eth0"),                      // link-local
		a("fd00::1", "eth0"),                                      // ULA
		a("2001:db8::5", "eth0"),                                  // documentation
		a("2408:820c:750b:dc64:1111:2222:3333:4444", "eth0", tmp), // privacy
		a("240e:b8f:a30:1904:ca:8aff:fec0:2813", "eth0", depr),    // old prefix, deprecated
		a("240e:b8f:72d:5c04:ca:8aff:fec0:9999", "eth0", tent),    // DAD running
		a("2408:820c:750b:dc64:ca:8aff:fec0:2813", "eth1"),
		a("240e:b8f:72d:5c04:ca:8aff:fec0:2813", "eth0", def),
		a("2400:1111::1", "docker0"),  // container bridge
		a("2400:2222::1", "wg0"),      // tunnel
		a("10.3.100.20", "eth0", def), // private
		a("100.64.1.2", "eth0"),       // CGNAT
		a("203.0.113.9", "eth0"),      // TEST-NET-3
		a("8.8.4.4", "eth1"),
		a("1.1.1.1", "eth0", def),
		a("1.1.1.1", "eth0", def), // duplicate
	})
	want := Report{
		V4: []string{"1.1.1.1", "8.8.4.4"},
		V6: []string{"240e:b8f:72d:5c04:ca:8aff:fec0:2813", "2408:820c:750b:dc64:ca:8aff:fec0:2813"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Filter = %+v, want %+v", got, want)
	}
}

func TestFilterCapsAndNeverNil(t *testing.T) {
	empty := Filter(nil)
	if empty.V4 == nil || empty.V6 == nil || len(empty.V4)+len(empty.V6) != 0 {
		t.Fatalf("empty report = %#v", empty)
	}
	var many []Addr
	for i := 0; i < 40; i++ {
		many = append(many, a(fmt.Sprintf("2400:cb00::%x", i+1), "eth0"))
	}
	if got := Filter(many); len(got.V6) != MaxPerFamily {
		t.Fatalf("cap: %d addresses", len(got.V6))
	}
}

func TestReportEqualIsOrderSensitive(t *testing.T) {
	x := Report{V6: []string{"2400::1", "2400::2"}}
	y := Report{V6: []string{"2400::2", "2400::1"}}
	if x.Equal(y) || !x.Equal(Report{V6: []string{"2400::1", "2400::2"}}) {
		t.Fatal("Equal must compare in order")
	}
}

// Plan 437: the NIC report is the only source of automatic 附加 IP, so the
// filter is checked against the machine shapes we run (fixtures = what
// netlink returns on such boxes).
func TestFilterMachineFixtures(t *testing.T) {
	cases := []struct {
		name  string
		addrs []Addr
		want  Report
	}{
		{
			name: "NAT box (Nobrand IPLC): only a private address, nothing reported",
			addrs: []Addr{
				a("172.16.2.10", "eth0", def),
				a("fe80::5054:ff:fe12:3456", "eth0"),
				a("10.8.0.1", "wg0"),
			},
			want: Report{V4: []string{}, V6: []string{}},
		},
		{
			name: "multi-IP box: main + secondary IPv4 + IPv6 on eth0, alias label on eth0:1",
			addrs: []Addr{
				a("45.76.1.2", "eth0", def),
				a("45.76.1.3", "eth0:1", def),
				a("2401:c080:1000:4a6c::1", "eth0", def),
				a("2401:c080:1000:4a6c:aaaa:bbbb:cccc:dddd", "eth0", def, tmp), // privacy address
			},
			want: Report{V4: []string{"45.76.1.2", "45.76.1.3"}, V6: []string{"2401:c080:1000:4a6c::1"}},
		},
		{
			name: "Vmsilo-like: private IPv4 (NAT) + own 电信 IPv6 on the NIC",
			addrs: []Addr{
				a("10.0.0.8", "ens3", def),
				a("240e:978:1503:c0::8f", "ens3", def),
			},
			want: Report{V4: []string{}, V6: []string{"240e:978:1503:c0::8f"}},
		},
		{
			name: "containers, VPNs and WARP are never entries",
			addrs: []Addr{
				a("38.47.1.9", "eth0", def),
				a("172.17.0.1", "docker0"),
				a("172.18.0.1", "br-4f2a9c"),
				a("10.88.0.1", "podman0"),
				a("100.101.102.103", "tailscale0"),
				a("2001:4860:4860::8888", "tailscale0"),
				a("2606:4700:110:8a2c:1::2", "wgcf"),
				a("2606:4700:110:8a2c:1::3", "WARP"),
				a("2606:4700:110:8a2c:1::4", "CloudflareWARP"),
				a("2a0e:1234::1", "tun0"),
				a("2a0e:1234::2", "gre1"),
				a("2a0e:1234::3", "sit1"),
				a("2a0e:1234::4", "gost-tun"),
				a("44.1.2.3", "veth9a8b7c"),
				a("127.0.0.1", "lo"),
			},
			want: Report{V4: []string{"38.47.1.9"}, V6: []string{}},
		},
		{
			name: "special ranges dropped even on a real NIC",
			addrs: []Addr{
				a("100.64.0.7", "eth0", def),   // CGNAT
				a("192.168.1.2", "eth0"),       // RFC1918
				a("169.254.3.4", "eth0"),       // link-local
				a("fd12:3456::1", "eth0"),      // ULA
				a("2002:c000:204::1", "eth0"),  // 6to4
				a("64:ff9b::1.2.3.4", "eth0"),  // NAT64
				a("2001:db8:1::1", "eth0"),     // documentation
				a("198.18.0.1", "eth0"),        // benchmark
				a("2409:8a1e:6c21::1", "eth0"), // 移动 IPv6 (kept)
				a("120.253.251.146", "eth0"),   // public IPv4 (kept)
			},
			want: Report{V4: []string{"120.253.251.146"}, V6: []string{"2409:8a1e:6c21::1"}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Filter(c.addrs); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Filter = %+v, want %+v", got, c.want)
			}
		})
	}
}
