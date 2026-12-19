package carrierip

import (
	"net/netip"
	"runtime"
	"testing"
)

func TestLookupKnownEntries(t *testing.T) {
	cases := []struct {
		ip   string
		want string
	}{
		{"120.253.251.146", CM},      // Nobrand 沪港 移动 entry
		{"120.253.251.132", CM},      // Nobrand 5cm 移动 entry
		{"114.28.144.72", CT},        // Nobrand 沪港 电信 entry
		{"114.28.144.69", CT},        // Nobrand 1cm 电信 entry
		{"39.156.66.10", CM},         // 移动 (Beijing)
		{"36.112.0.1", CT},           // 电信
		{"240e:b8f:72d:5c04::1", CT}, // 电信 IPv6 (沪台 SLAAC)
		{"2409:8000::1", CM},         // 移动 IPv6
		{"[2409:8000::1]", CM},       // brackets
		{"::ffff:120.253.251.146", CM},
		{"114.111.176.37", ""}, // SHIXP (no BGP) → 未识别
		{"8.134.172.154", ""},  // Aliyun
		{"106.13.17.23", ""},   // Baidu cloud
		{"1.1.1.1", ""},        // foreign
		{"10.0.0.1", ""},       // private
		{"2001:db8::1", ""},    // documentation
		{"example.com", ""},    // hostname
		{"", ""},
	}
	for _, c := range cases {
		if got := LookupString(c.ip); got != c.want {
			t.Errorf("LookupString(%q) = %q, want %q", c.ip, got, c.want)
		}
	}
}

func TestMostSpecificWinsAndAmbiguous(t *testing.T) {
	tb := parse(`
# test
ct 10.0.0.0/8
cm 10.1.0.0/16
cu 10.1.2.0/24
cm 10.9.9.0/24
cu 10.9.9.0/24
ct 2400::/16
cu 2400:1::/32
`)
	cases := map[string]string{
		"10.0.0.1":    CT,
		"10.1.0.1":    CM,
		"10.1.2.3":    CU,
		"10.9.9.9":    "", // same prefix, two carriers
		"11.0.0.1":    "",
		"2400:2::1":   CT,
		"2400:1:2::1": CU,
		"2401::1":     "",
	}
	for ip, want := range cases {
		if got := tb.lookup(netip.MustParseAddr(ip)); got != want {
			t.Errorf("lookup(%s) = %q, want %q", ip, got, want)
		}
	}
}

func TestLabel(t *testing.T) {
	if Label(CT) != "电信" || Label(CM) != "移动" || Label(CU) != "联通" || Label("") != "" || Label("x") != "" {
		t.Fatal("labels")
	}
}

// The parsed table stays small (resource rule: the panel runs on a 4 GB box).
func TestTableFootprint(t *testing.T) {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	tb := parse(embedded)
	runtime.GC()
	runtime.ReadMemStats(&after)
	n := 0
	for _, b := range append(append([]bucket{}, tb.v4...), tb.v6...) {
		n += len(b.keys)
	}
	if n < 6000 {
		t.Fatalf("only %d prefixes parsed", n)
	}
	if grown := int64(after.HeapAlloc) - int64(before.HeapAlloc); grown > 512<<10 {
		t.Fatalf("table uses %d bytes, want < 512 KiB", grown)
	}
	runtime.KeepAlive(tb)
}

func BenchmarkLookup(b *testing.B) {
	a := netip.MustParseAddr("120.253.251.146")
	get()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Lookup(a)
	}
}
