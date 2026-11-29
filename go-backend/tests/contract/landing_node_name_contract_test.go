package contract_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-backend/internal/auth"
	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/store/model"
)

// Plan 333: node names are unique per user on create (trimmed,
// case-insensitive); the same name is fine for two different users. Round 2:
// there is no rename — the node keeps the name typed in the create dialog,
// /node/update stays admin-only and /node/rename does not exist.
func TestLandingNodeNameContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			for _, v := range []interface{}{
				&model.User{ID: 521, User: "name-a", Status: 1, RoleID: 1, Num: 9},
				&model.User{ID: 522, User: "name-b", Status: 1, RoleID: 1, Num: 9},
				&model.Node{ID: 621, Name: "native-name", ServerIP: "203.0.113.21", Port: "10000-19999", LandingCapable: true},
				&model.UserGroup{ID: 721, Name: "name-granted", Status: 1},
				&model.UserGroupUser{UserGroupID: 721, UserID: 521},
				&model.UserGroupUser{UserGroupID: 721, UserID: 522},
			} {
				if err := r.DB().Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			const secret = "landing-name-contract"
			h := handler.New(r, secret, "test")
			router := httpserver.NewRouter(h, secret, r)
			admin, _ := auth.GenerateToken(1, "admin", 0, secret)
			userA, _ := auth.GenerateToken(521, "name-a", 1, secret)
			userB, _ := auth.GenerateToken(522, "name-b", 1, secret)
			if out := requestContractEnvelope(t, router, admin, "/api/v1/landing/server/enable", map[string]interface{}{"nodeId": 621}); out.Code != 0 {
				t.Fatalf("enable %+v", out)
			}
			s, err := r.GetLandingServerForNode(621)
			if err != nil || s == nil {
				t.Fatal(err)
			}
			s.MaxNodesPerUser = 5
			if err := r.SaveLandingServer(s, []int64{721}); err != nil {
				t.Fatal(err)
			}
			create := func(tok, name string) (int64, string) {
				t.Helper()
				out := requestContractEnvelope(t, router, tok, "/api/v1/landing/node/create", map[string]interface{}{"landingServerId": s.ID, "name": name, "protocol": "ss2022"})
				if out.Code != 0 {
					return 0, out.Msg
				}
				return int64(out.Data.(map[string]interface{})["id"].(float64)), ""
			}
			a1, msg := create(userA, "台湾家宽")
			if a1 == 0 {
				t.Fatalf("create a1: %s", msg)
			}
			a2, msg := create(userA, "香港游戏")
			if a2 == 0 {
				t.Fatalf("create a2: %s", msg)
			}
			// Create: duplicate (trim + case-insensitive) refused; another user may use it.
			if id, msg := create(userA, "  台湾家宽 "); id != 0 || msg != "你已有叫「台湾家宽」的节点，换个名字" {
				t.Fatalf("duplicate create: id %d msg %q", id, msg)
			}
			b1, msg := create(userB, "台湾家宽")
			if b1 == 0 {
				t.Fatalf("other user same name: %s", msg)
			}
			if _, msg := create(userA, "Game"); msg != "" {
				t.Fatal(msg)
			}
			if id, msg := create(userA, "GAME"); id != 0 || msg == "" {
				t.Fatalf("case-insensitive duplicate accepted: %d", id)
			}
			// The forward form's 新建落地 names the node after the forward: a taken
			// name gets a number instead of failing the forward.
			if n, created, err := r.ReuseOrCreateLandingNode(521, s.ID, "香港游戏", "vless_reality_vision", false); err != nil || !created || n.Name != "香港游戏 2" {
				t.Fatalf("auto name: %+v created %v err %v", n, created, err)
			}
			// /node/update stays admin-only.
			if out := requestContractEnvelope(t, router, userA, "/api/v1/landing/node/update", map[string]interface{}{"id": a2, "name": "x"}); out.Code == 0 {
				t.Fatal("user reached node/update")
			}
			if n, _ := r.GetLandingNode(a2); n.Name != "香港游戏" {
				t.Fatalf("user changed the name through node/update: %q", n.Name)
			}
			// No rename endpoint (round 2): owners keep the created name.
			for _, tok := range []string{userA, admin} {
				req := httptest.NewRequest(http.MethodPost, "/api/v1/landing/node/rename", strings.NewReader(fmt.Sprintf(`{"id":%d,"name":"x"}`, a2)))
				req.Header.Set("Authorization", tok)
				req.Header.Set("Content-Type", "application/json")
				res := httptest.NewRecorder()
				router.ServeHTTP(res, req)
				var out struct {
					Code *int `json:"code"`
				}
				if res.Code == http.StatusOK && json.Unmarshal(res.Body.Bytes(), &out) == nil && out.Code != nil && *out.Code == 0 {
					t.Fatalf("node/rename still answers: %s", res.Body.String())
				}
			}
			if n, _ := r.GetLandingNode(a2); n.Name != "香港游戏" {
				t.Fatalf("name changed: %q", n.Name)
			}
		})
	}
}
