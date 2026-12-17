package contract_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-backend/internal/auth"
	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/http/response"
	"go-backend/internal/security"
	"go-backend/internal/store/model"
)

// Plan 422 over HTTP: an entry rule (双向) into the user's own VLESS Reality
// landing (the ns-pccly case). Real encrypted agent uploads: the entry counts
// handshake + data, the landing Core its inbound (data) and the node's own
// guard (handshake). The user is billed exactly the rule's bill, once; the
// handshake part shows in 主页, the admin user list and the node list.
func TestRealityHandshakeContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			now := time.Now().UnixMilli()
			rows := []interface{}{
				&model.User{ID: 501, User: "hs-user", Pwd: "x", RoleID: 1, Status: 1, Flow: 99999, Num: 10, ExpTime: now + 86400000, FlowResetTime: 1},
				&model.Node{ID: 601, Name: "US-landing", Secret: "hs-landing-secret", ServerIP: "203.0.113.1", Port: "10000-19999", LandingGuard: 4},
				&model.Node{ID: 602, Name: "Echo-entry", Secret: "hs-entry-secret", ServerIP: "203.0.113.2", Port: "10000-19999"},
				&model.Tunnel{ID: 801, Name: "Echo-US", Status: 1, Type: 2, Flow: 2, TrafficRatio: 1},
				&model.UserTunnel{ID: 701, UserID: 501, TunnelID: 801, Status: 1, Flow: 99999, ExpTime: now + 86400000},
				&model.Forward{ID: 901, UserID: 501, UserName: "hs-user", Name: "us vless", TunnelID: 801, Status: 1, LandingNodeID: 1, RemoteAddr: "203.0.113.1:30001"},
				&model.ForwardPort{ForwardID: 901, NodeID: 602, Port: 12000},
				&model.ChainTunnel{TunnelID: 801, NodeID: 602, ChainType: "1"},
				&model.ChainTunnel{TunnelID: 801, NodeID: 601, ChainType: "3"},
				&model.LandingServer{ID: 1, Source: "native", NodeID: 601, Name: "US", PublicHost: "203.0.113.1", FlowType: 2, TrafficRatio: 1, Status: "active", PortMin: 30000, PortMax: 30999},
				&model.LandingNode{ID: 1, UserID: 501, LandingServerID: 1, Name: "us", Protocol: "vless_reality_vision", Port: 30001, InboundTag: "flvxl-1", Status: "active", GuardPort: 30998},
				&model.LandingServerUser{LandingServerID: 1, UserID: 501, CreatedTime: now},
			}
			for _, row := range rows {
				if err := r.DB().Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			h := handler.New(r, "hs-contract", "test")
			router := httpserver.NewRouter(h, "hs-contract", r)
			admin, _ := auth.GenerateToken(1, "admin", 0, "hs-contract")
			user, _ := auth.GenerateToken(501, "hs-user", 1, "hs-contract")
			call := func(path, tok string, body interface{}) map[string]interface{} {
				t.Helper()
				raw, _ := json.Marshal(body)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/"+path, bytes.NewReader(raw))
				req.Header.Set("Authorization", tok)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				var out response.R
				if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Code != 0 {
					t.Fatalf("%s: %v %s", path, err, w.Body.String())
				}
				raw, _ = json.Marshal(map[string]interface{}{"data": out.Data})
				var m map[string]interface{}
				_ = json.Unmarshal(raw, &m)
				return m
			}
			upload := func(secret string, body interface{}) {
				t.Helper()
				plain, _ := json.Marshal(body)
				cipher, err := security.NewAESCrypto(secret)
				if err != nil {
					t.Fatal(err)
				}
				encrypted, err := cipher.Encrypt(plain)
				if err != nil {
					t.Fatal(err)
				}
				raw, _ := json.Marshal(map[string]interface{}{"encrypted": true, "data": encrypted})
				req := httptest.NewRequest(http.MethodPost, "/flow/upload?secret="+secret, bytes.NewReader(raw))
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				if w.Code != 200 || w.Body.String() != "ok" {
					t.Fatalf("flow upload %d %s", w.Code, w.Body.String())
				}
			}
			landing := func(up, down, gUp, gDown int64) {
				upload("hs-landing-secret", map[string]interface{}{"flows": []interface{}{}, "landing_counters": []interface{}{map[string]interface{}{
					"id": 1, "inbound_tag": "flvxl-1", "epoch": "100", "up_bytes": up, "down_bytes": down,
					"guard_tag": "flvxg-30998", "guard_up_bytes": gUp, "guard_down_bytes": gDown}}})
			}
			// Rollout baseline: the shared guard's history is nobody's bill.
			landing(0, 0, 4_000_000, 20_000_000)
			// ~100 short connections: 1.1 MB ↑ / 2.2 MB ↓ handshake + 0.9 / 7.8 MB data.
			upload("hs-entry-secret", []map[string]interface{}{{"n": "901_501_701_tcp", "d": 2_000_000, "u": 10_000_000}})
			landing(900_000, 7_800_000, 5_100_000, 22_200_000)

			u, _ := r.GetUserByID(501)
			if u.InFlow != 4_000_000 || u.OutFlow != 20_000_000 {
				t.Fatalf("user billed %d/%d, want the rule's 4000000/20000000 once", u.InFlow, u.OutFlow)
			}
			var day struct{ In, Out int64 }
			r.DB().Model(&model.TrafficDaily{}).Select(`COALESCE(SUM(in_bytes),0) AS "in", COALESCE(SUM(out_bytes),0) AS "out"`).
				Where("user_id = 501 AND server_kind = 'total'").Scan(&day)
			if day.In != u.InFlow || day.Out != u.OutFlow {
				t.Fatalf("rollup %+v != user %d/%d", day, u.InFlow, u.OutFlow)
			}
			var q model.UserServerQuota
			if err := r.DB().First(&q, "user_id = 501 AND server_kind = 'node' AND server_ref_id = 601").Error; err != nil {
				t.Fatal(err)
			}
			if q.UsedIn != u.InFlow || q.UsedOut != u.OutFlow {
				t.Fatalf("landing server quota %d/%d != user %d/%d", q.UsedIn, q.UsedOut, u.InFlow, u.OutFlow)
			}
			info := call("user/package", user, map[string]interface{}{})["data"].(map[string]interface{})["userInfo"].(map[string]interface{})
			if info["handshakeIn"] != float64(2_200_000) || info["handshakeOut"] != float64(4_400_000) {
				t.Fatalf("主页 handshake %v / %v", info["handshakeIn"], info["handshakeOut"])
			}
			var listed map[string]interface{}
			for _, it := range call("user/list", admin, map[string]interface{}{})["data"].([]interface{}) {
				if m := it.(map[string]interface{}); m["id"] == float64(501) {
					listed = m
				}
			}
			if listed == nil || listed["handshakeIn"] != float64(2_200_000) || listed["handshakeOut"] != float64(4_400_000) {
				t.Fatalf("user list %v", listed)
			}
			nodes := call("landing/node/list", user, map[string]interface{}{})["data"]
			raw, _ := json.Marshal(nodes)
			var list []map[string]interface{}
			_ = json.Unmarshal(raw, &list)
			if len(list) != 1 || list[0]["handshakeBilledIn"] != float64(2_200_000) || list[0]["handshakeBilledOut"] != float64(4_400_000) || list[0]["billedIn"] != float64(4_000_000) {
				t.Fatalf("node list %s", raw)
			}
			if _, ok := list[0]["handshakeTag"]; ok {
				t.Fatal("baseline internals exposed")
			}
		})
	}
}
