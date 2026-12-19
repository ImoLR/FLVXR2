package contract_test

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"go-backend/internal/auth"
	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/store/model"
)

// Plan 437 through the FULL router with real JWTs, SQLite + PostgreSQL:
// NIC public IPs → auto 附加 IP, 运营商 tags, NAT hint, the dialog save keeps
// auto entries, node.entry_gate is admin-only data (own endpoint, never in
// the dialog) and reaches the native landing server's 设置 for admins only.
func TestEntryIPAutoContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			for _, row := range []interface{}{
				&model.Node{ID: 54, Name: "Nobrand IPLC 沪港", ServerIP: "120.253.251.146", Port: "1001-1099", Secret: "n54",
					ServerIPV4: sql.NullString{String: "120.253.251.146", Valid: true},
					ExtraIPs:   sql.NullString{String: `["114.28.144.72"]`, Valid: true}},
				&model.Node{ID: 60, Name: "阿里广州", ServerIP: "8.134.172.154", Port: "10000-19999", Secret: "n60",
					ServerIPV4: sql.NullString{String: "8.134.172.154", Valid: true}},
				&model.User{ID: 803, User: "entry-user", Flow: 100, Status: 1, RoleID: 1},
				&model.LandingServer{ID: 9, Source: "native", NodeID: 54, Name: "沪港", PublicHost: "120.253.251.146", Status: "active"},
			} {
				if err := r.DB().Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			const secret = "entry-ip-auto-contract"
			h := handler.New(r, secret, "test")
			h.SetMutationRateLimitEnabled(false)
			router := httpserver.NewRouter(h, secret, r)
			admin, _ := auth.GenerateToken(1, "admin", 0, secret)
			user, _ := auth.GenerateToken(803, "entry-user", 1, secret)
			call := func(token, path string, body interface{}) map[string]interface{} {
				t.Helper()
				out := requestContractEnvelope(t, router, token, path, body)
				raw, _ := json.Marshal(out)
				var m map[string]interface{}
				_ = json.Unmarshal(raw, &m)
				return m
			}
			code := func(m map[string]interface{}) int { v, _ := m["code"].(float64); return int(v) }
			nodeOf := func(id float64) map[string]interface{} {
				t.Helper()
				out := call(admin, "/api/v1/node/list", map[string]interface{}{})
				for _, it := range out["data"].([]interface{}) {
					if m := it.(map[string]interface{}); m["id"] == id {
						return m
					}
				}
				t.Fatalf("node %v missing", id)
				return nil
			}

			// Agent reports: node 60 has a second IPv4 and a 移动 IPv6 on its
			// NIC; node 54 (NAT) has no public address at all.
			h.InjectNodeAddrs(60, []string{"8.134.172.154", "8.134.172.155"}, []string{"2409:8a1e:1::5"})
			h.InjectNodeAddrs(54, nil, nil)
			h.WaitDDNS()

			n60 := nodeOf(60)
			var extras []string
			_ = json.Unmarshal([]byte(n60["extraIPs"].(string)), &extras)
			if strings.Join(extras, ",") != "8.134.172.155,2409:8a1e:1::5" {
				t.Fatalf("node 60 extraIPs = %v", n60["extraIPs"])
			}
			if a, _ := n60["extraIPsAuto"].([]interface{}); len(a) != 2 {
				t.Fatalf("node 60 extraIPsAuto = %v", n60["extraIPsAuto"])
			}
			c60 := n60["ipCarriers"].(map[string]interface{})
			if c60["8.134.172.154"] != "" || c60["2409:8a1e:1::5"] != "cm" || n60["entryNat"] != nil {
				t.Fatalf("node 60 carriers / nat = %v / %v", c60, n60["entryNat"])
			}
			n54 := nodeOf(54)
			c54 := n54["ipCarriers"].(map[string]interface{})
			if c54["120.253.251.146"] != "cm" || c54["114.28.144.72"] != "ct" || n54["entryNat"] != true || n54["extraIPsAuto"] != nil {
				t.Fatalf("node 54 = carriers %v nat %v auto %v", c54, n54["entryNat"], n54["extraIPsAuto"])
			}

			// Old-style dialog save (whole list) keeps the auto entries auto.
			body := map[string]interface{}{"id": 60, "name": "阿里广州", "serverIp": "8.134.172.154", "serverIpV4": "8.134.172.154", "serverIpV6": "",
				"extraIPs": "8.134.172.155\n2409:8a1e:1::5\n45.76.1.2", "port": "10000-19999", "tcpListenAddr": "[::]", "udpListenAddr": "[::]"}
			if out := call(admin, "/api/v1/node/update", body); code(out) != 0 {
				t.Fatalf("node update: %+v", out)
			}
			h.WaitDDNS()
			var n model.Node
			r.DB().First(&n, 60)
			if n.ExtraIPs.String != `["45.76.1.2","8.134.172.155","2409:8a1e:1::5"]` || n.ExtraIPsAuto != `["8.134.172.155","2409:8a1e:1::5"]` {
				t.Fatalf("after save: %s / %s", n.ExtraIPs.String, n.ExtraIPsAuto)
			}

			// Entry gate: admin-only endpoint; users get 403.
			if out := call(user, "/api/v1/node/entry-gate", map[string]interface{}{"id": 54, "gate": "nobrand"}); code(out) != 403 {
				t.Fatalf("user entry-gate: %+v", out)
			}
			if out := call(admin, "/api/v1/node/entry-gate", map[string]interface{}{"id": 54, "gate": "nobrand"}); code(out) != 0 {
				t.Fatalf("admin entry-gate: %+v", out)
			}
			if g := nodeOf(54)["entryGate"]; g != "nobrand" {
				t.Fatalf("entryGate = %v", g)
			}
			servers := call(admin, "/api/v1/landing/server/list", map[string]interface{}{})
			raw, _ := json.Marshal(servers)
			if !strings.Contains(string(raw), `"entryGate":"nobrand"`) {
				t.Fatalf("admin server list lacks entryGate: %.300s", raw)
			}
			servers = call(user, "/api/v1/landing/server/list", map[string]interface{}{})
			raw, _ = json.Marshal(servers)
			if strings.Contains(string(raw), "entryGate") {
				t.Fatalf("user server list leaks entryGate: %.300s", raw)
			}
		})
	}
}
