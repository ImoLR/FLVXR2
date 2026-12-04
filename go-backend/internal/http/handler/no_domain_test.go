package handler

import (
	"strings"
	"testing"

	"go-backend/internal/ddns"
)

// Plan 381 — 「国内入口：不用域名」 on a node like 沪台 48 (CT main + CU extra
// AAAA, 保持节点地址): the flag refuses DDNS / 用户专属域名, deletes the
// node's own records (only ours), and the panel then keeps the node's IP
// literals, tunnel entry addresses and listen IPs current without DNS.
func TestNoDomainNode48(t *testing.T) {
	l := newDDNSLab(t)
	l.cf.allowDelete = true

	// DDNS on with 保持节点地址: records created, node address stays literal.
	code, msg, _ := adminPost(t, l.h.nodeUpdate, l.node48Body(node48DDNS(map[string]interface{}{})))
	if code != 0 {
		t.Fatalf("save: %d %s", code, msg)
	}
	body := l.node48Body(nil)
	cfg := node48DDNS(nil)
	cfg["keepAddress"] = true
	body["ddns"] = cfg
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, body); code != 0 {
		t.Fatalf("keep: %d %s", code, msg)
	}
	l.wait()
	l.agentReports(ctOld, cuIP)
	if len(l.cf.find(ctDom, "AAAA")) != 1 || len(l.cf.find(cuDom, "AAAA")) != 1 {
		t.Fatal("records not created")
	}
	// A foreign record under the same name family must survive the cleanup.
	foreign := l.cf.add(ddns.Record{Type: "A", Name: "other.imgamer.top", Content: "1.2.3.4", TTL: 120, Comment: "mmwx"})

	// The flag together with DDNS on is refused.
	body = l.node48Body(node48DDNS(nil))
	body["noDomain"] = true
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, body); code == 0 || !strings.Contains(msg, "国内入口不用域名") {
		t.Fatalf("flag + DDNS on: %d %s", code, msg)
	}

	// Flag on through an API save without `ddns`: DDNS + 用户专属域名 off,
	// both records deleted, the rows kept as follow config.
	body = l.node48Body(nil)
	body["noDomain"] = true
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, body); code != 0 {
		t.Fatalf("flag on: %d %s", code, msg)
	}
	l.wait()
	n := l.node()
	if !n.NoDomain || n.DDNSEnabled || n.UserSubdomainEnabled {
		t.Fatalf("node after flag: noDomain=%v ddns=%v usersub=%v", n.NoDomain, n.DDNSEnabled, n.UserSubdomainEnabled)
	}
	if len(l.cf.find(ctDom, "AAAA")) != 0 || len(l.cf.find(cuDom, "AAAA")) != 0 {
		t.Fatal("own records must be deleted")
	}
	if len(l.cf.find("other.imgamer.top", "A")) != 1 || foreign == "" {
		t.Fatal("a record that is not the node's own was touched")
	}
	recs := l.records()
	if len(recs) != 2 || recs[ctDom].RecordID != "" || recs[ctDom].LastError != noDomainLastError || recs[ctDom].Source != "ct" {
		t.Fatalf("rows after flag: %+v", recs)
	}

	// Turning DDNS or 用户专属域名 back on is refused while the flag is on.
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, l.node48Body(node48DDNS(nil))); code == 0 || !strings.Contains(msg, "国内入口不用域名") {
		t.Fatalf("DDNS on with flag: %d %s", code, msg)
	}
	cfg = node48DDNS(nil)
	cfg["enabled"] = false
	cfg["userSubdomain"] = true
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, l.node48Body(cfg)); code == 0 || !strings.Contains(msg, "国内入口不用域名") {
		t.Fatalf("用户专属域名 on with flag: %d %s", code, msg)
	}

	// CT prefix rotates: the node literal, the tunnel entry and nothing in
	// Cloudflare change.
	calls := l.cf.totalCalls()
	l.agentReports(ctNew, cuIP)
	n = l.node()
	if n.ServerIPV6.String != ctNew || n.ServerIP != ctNew {
		t.Fatalf("main address after CT rotation = %q / %q", n.ServerIP, n.ServerIPV6.String)
	}
	if got := l.tunnelInIP(25); got != ctNew+","+cuIP {
		t.Fatalf("tunnel 25 in_ip = %q", got)
	}
	if got := l.bindIP(); got != cuIP {
		t.Fatalf("listen IP (CU) must stay, got %q", got)
	}
	// CU rotates: the extra IP, the tunnel entry and the explicit listen IP follow.
	l.agentReports(ctNew, cuNew)
	n = l.node()
	if extras := decodeExtras(n.ExtraIPs.String); len(extras) != 1 || extras[0] != cuNew {
		t.Fatalf("extra IPs after CU rotation = %q", n.ExtraIPs.String)
	}
	if got := l.tunnelInIP(25); got != ctNew+","+cuNew {
		t.Fatalf("tunnel 25 in_ip = %q", got)
	}
	if got := l.bindIP(); got != cuNew {
		t.Fatalf("listen IP = %q, want the new CU address", got)
	}
	if l.cf.totalCalls() != calls {
		t.Fatalf("a flagged node made %d Cloudflare calls", l.cf.totalCalls()-calls)
	}
	if recs := l.records(); recs[ctDom].CurrentIP != ctNew || recs[cuDom].CurrentIP != cuNew {
		t.Fatalf("follow state: %+v", recs)
	}
	// The same report again: nothing more.
	rw := l.rewrites()
	l.agentReports(ctNew, cuNew)
	if l.rewrites() != rw {
		t.Fatal("an unchanged report rewrote tunnels")
	}
	// The startup pass leaves the settled rows alone (no Cloudflare call).
	l.h.noDomainCleanupAll(t.Context())
	if l.cf.totalCalls() != calls {
		t.Fatal("startup cleanup called Cloudflare for settled rows")
	}

	// Node list: admins see the flag.
	items, err := l.r.ListNodes(nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range items {
		if asInt64(it["id"], 0) == 23 {
			found = it["noDomain"] == true
		}
	}
	if !found {
		t.Fatal("node list item lacks noDomain=true")
	}

	// Flag off again: allowed; DDNS can be re-enabled afterwards.
	body = l.node48Body(nil)
	body["noDomain"] = false
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, body); code != 0 || l.node().NoDomain {
		t.Fatalf("flag off: %d %s", code, msg)
	}
}

// The flag is refused while a node address is still one of our DDNS names
// (the record goes away with the flag).
func TestNoDomainRefusesDomainAddress(t *testing.T) {
	l := newDDNSLab(t)
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, l.node48Body(node48DDNS(nil))); code != 0 {
		t.Fatalf("save: %d %s", code, msg)
	}
	l.wait()
	l.agentReports(ctOld, cuIP)
	if l.node().ServerIPV6.String != ctDom {
		t.Fatal("setup: address not switched to the domain")
	}
	body := l.node48Body(nil)
	body["noDomain"] = true
	code, msg, _ := adminPost(t, l.h.nodeUpdate, body)
	if code == 0 || !strings.Contains(msg, ctDom) {
		t.Fatalf("flag with a domain address: %d %s", code, msg)
	}
	if l.node().NoDomain {
		t.Fatal("flag stored despite the refusal")
	}
	// With the address typed back as IP literals the flag goes on.
	body["serverIpV6"] = ctOld
	body["extraIPs"] = cuIP
	body["ddns"] = map[string]interface{}{"enabled": false, "providerId": 1, "records": node48DDNS(nil)["records"]}
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, body); code != 0 {
		t.Fatalf("flag with IP literals: %d %s", code, msg)
	}
	if n := l.node(); !n.NoDomain || n.ServerIPV6.String != ctOld || n.DDNSEnabled {
		t.Fatalf("node: %+v", n)
	}
}
