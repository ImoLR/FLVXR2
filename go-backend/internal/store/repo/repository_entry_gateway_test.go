package repo

import (
	"database/sql"
	"path/filepath"
	"testing"

	"go-backend/internal/store/model"
)

func TestEntryGatewayNormalize(t *testing.T) {
	for in, want := range map[string]string{
		``:                           ``,
		`[]`:                         ``,
		`["TCP","snell","mieru"]`:    `["snell","mieru","tcp"]`,
		`["mtcp","snell"," mieru "]`: `["snell","mieru","mtcp"]`,
	} {
		got, err := NormalizeEntryProtocolAllow(in)
		if err != nil || got != want {
			t.Fatalf("%q → %q %v, want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeEntryProtocolAllow([]interface{}{"snell", "hy2"}); err == nil {
		t.Fatal("unknown item accepted")
	}
	g := EntryGatewayOf(`["snell","mieru","tcp"]`)
	if !g.On() || g.Blocks("snell") || g.Blocks("TCP") || !g.Blocks("") || !g.Blocks("tls") || !g.Blocks("ss2022") || !g.Blocks("mtcp") {
		t.Fatal("Blocks")
	}
	if EntryGatewayOf("").Blocks("tls") || EntryGatewayOf("garbage").On() {
		t.Fatal("off gateway blocks")
	}
	if msg := g.HopBlockedMsg("沪港", ""); msg != "「沪港」的入口网关会拦截 TLS 隧道（只放行 TCP）" {
		t.Fatalf("hop msg %q", msg)
	}
	if msg := EntryGatewayOf(`["tcp"]`).LandingBlockedMsg("snell"); msg != "这台服务器的入口网关会拦截 Snell（不放行任何落地协议）" {
		t.Fatalf("landing msg %q", msg)
	}
	if p := EntryGatewayNewlyBlocked(g, `["ss2022","snell"]`, []string{"ss2022", "snell", "anytls"}); p != "anytls" {
		t.Fatalf("newly blocked %q", p)
	}
	if p := EntryGatewayNewlyBlocked(g, `["ss2022","snell"]`, []string{"ss2022", "mieru"}); p != "" {
		t.Fatalf("kept ss2022 refused: %q", p)
	}
}

func TestEntryCarriersNormalizeAndDirect(t *testing.T) {
	addrs := NodeEntryAddresses("120.253.251.146", "120.253.251.146", "", `["114.28.144.72","2001:DB8::1"]`)
	if len(addrs) != 3 || addrs[2] != "2001:db8::1" {
		t.Fatalf("addresses %v", addrs)
	}
	got, err := NormalizeEntryCarriers(map[string]interface{}{"120.253.251.146": "cm", "114.28.144.72": "CT", "[2001:db8::1]": "none"}, addrs)
	if err != nil || got != `{"114.28.144.72":"ct","120.253.251.146":"cm"}` {
		t.Fatalf("carriers %q %v", got, err)
	}
	if _, err := NormalizeEntryCarriers(map[string]interface{}{"8.8.8.8": "ct"}, addrs); err == nil {
		t.Fatal("foreign address accepted")
	}
	n := &model.Node{ServerIP: "120.253.251.146", ExtraIPs: sql.NullString{String: `["114.28.144.72"]`, Valid: true}, EntryCarriers: got + ""}
	n.EntryCarriers = `{"114.28.144.72":"ct","120.253.251.146":"cm","9.9.9.9":"cu"}` // stale key ignored
	entries := NodeLabelledEntries(n)
	if len(entries) != 2 || entries[0].Carrier != "移动" || entries[1].Carrier != "电信" {
		t.Fatalf("entries %+v", entries)
	}
	if d := directEntries("114.28.144.72", entries); len(d) != 2 || d[0].Host != "114.28.144.72" {
		t.Fatalf("direct from 电信 %+v", d)
	}
	if d := directEntries("203.0.113.1", entries); d != nil {
		t.Fatalf("foreign direct host %+v", d)
	}
	if d := directEntries("120.253.251.146", entries[:1]); d != nil {
		t.Fatal("a single tagged entry needs no split")
	}
}

// A DDNS record's carrier (plan 321) keeps winning over the node tag.
func TestEntryLabelsMergeNodeCarriers(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "labels.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	for _, v := range []interface{}{
		&model.Node{ID: 1, Name: "nb", Secret: "s1", ServerIP: "120.253.251.146", ExtraIPs: sql.NullString{String: `["114.28.144.72"]`, Valid: true},
			Port: "1-2", EntryCarriers: `{"114.28.144.72":"ct","120.253.251.146":"cm"}`},
		&model.Node{ID: 2, Name: "ht", Secret: "s2", ServerIP: "ht-ct.example.com", ExtraIPs: sql.NullString{String: `["ht-cu.example.com"]`, Valid: true},
			Port: "1-2", EntryCarriers: `{"ht-cu.example.com":"cm"}`},
		&model.NodeDDNSRecord{NodeID: 2, Domain: "ht-cu.example.com", RecordType: "AAAA", Role: "extra", Source: "cu", CurrentIP: "2408::1"},
	} {
		if err := r.db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	x, err := r.LoadEntryLabels()
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]string{"120.253.251.146": "移动", "114.28.144.72": "电信", "ht-cu.example.com": "联通"} {
		if l, _ := x.Of(host); l.Carrier != want {
			t.Fatalf("%s → %+v, want %s", host, l, want)
		}
	}
	if l, ok := x.Node(1); !ok || l.Carrier != "移动" {
		t.Fatalf("node 1 main tag %+v %v", l, ok)
	}
}
