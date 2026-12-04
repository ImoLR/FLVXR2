package repo

import (
	"database/sql"
	"testing"

	"go-backend/internal/store/model"
)

func TestReplaceNodeLiteral(t *testing.T) {
	ns := func(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
	n := model.Node{ServerIP: "240e::1", ServerIPV6: ns("[240e::1]"), ExtraIPs: ns(`["2408::1","paid-v4.bgp1.leikwanhost.com"]`)}
	out, ok := replaceNodeLiteral(n, "240e::1", "240e::2")
	if !ok || out.ServerIP != "240e::2" || out.ServerIPV6.String != "240e::2" || out.ExtraIPs.String != n.ExtraIPs.String {
		t.Fatalf("main: %+v", out)
	}
	out, ok = replaceNodeLiteral(n, "2408::1", "2408::9")
	if !ok || out.ExtraIPs.String != `["2408::9","paid-v4.bgp1.leikwanhost.com"]` || out.ServerIP != "240e::1" {
		t.Fatalf("extra: %+v", out)
	}
	if _, ok := replaceNodeLiteral(n, "1.2.3.4", "1.2.3.5"); ok {
		t.Fatal("absent literal reported a change")
	}
	v4 := model.Node{ServerIP: "106.13.17.23", ServerIPV4: ns("106.13.17.23")}
	if out, ok := replaceNodeLiteral(v4, "106.13.17.23", "106.13.17.99"); !ok || out.ServerIP != "106.13.17.99" || out.ServerIPV4.String != "106.13.17.99" {
		t.Fatalf("v4: %+v", out)
	}
}
