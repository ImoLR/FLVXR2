package contract_test

import (
	"testing"

	"go-backend/internal/auth"
	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/store/model"
)

// Plan 333: POST /api/v1/landing/node/rename — the owner (or an admin)
// changes only the node's name; another user cannot. Names are unique per
// user (trimmed, case-insensitive) on rename and on create; the same name is
// fine for two different users. Port / keys stay unchanged.
func TestLandingNodeRenameContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			for _, v := range []interface{}{
				&model.User{ID: 521, User: "rename-a", Status: 1, RoleID: 1, Num: 9},
				&model.User{ID: 522, User: "rename-b", Status: 1, RoleID: 1, Num: 9},
				&model.Node{ID: 621, Name: "native-rename", ServerIP: "203.0.113.21", Port: "10000-19999", LandingCapable: true},
				&model.UserGroup{ID: 721, Name: "rename-granted", Status: 1},
				&model.UserGroupUser{UserGroupID: 721, UserID: 521},
				&model.UserGroupUser{UserGroupID: 721, UserID: 522},
			} {
				if err := r.DB().Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			const secret = "landing-rename-contract"
			h := handler.New(r, secret, "test")
			router := httpserver.NewRouter(h, secret, r)
			admin, _ := auth.GenerateToken(1, "admin", 0, secret)
			userA, _ := auth.GenerateToken(521, "rename-a", 1, secret)
			userB, _ := auth.GenerateToken(522, "rename-b", 1, secret)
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
			rename := func(tok string, id int64, name string) (string, string) {
				t.Helper()
				out := requestContractEnvelope(t, router, tok, "/api/v1/landing/node/rename", map[string]interface{}{"id": id, "name": name})
				if out.Code != 0 {
					return "", out.Msg
				}
				return out.Data.(map[string]interface{})["name"].(string), ""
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
			before, _ := r.GetLandingNode(a1)
			// Owner renames: only the name changes.
			if name, msg := rename(userA, a1, "  台湾家宽-游戏 "); name != "台湾家宽-游戏" {
				t.Fatalf("owner rename: %q %q", name, msg)
			}
			after, _ := r.GetLandingNode(a1)
			if after.Name != "台湾家宽-游戏" || after.Port != before.Port || after.ServerKey != before.ServerKey || after.UserKey != before.UserKey || after.InboundTag != before.InboundTag || after.Protocol != before.Protocol || after.Status != before.Status {
				t.Fatalf("rename changed more than the name: %+v → %+v", before, after)
			}
			// Duplicate of the user's own other node refused; renaming to its own name is fine.
			if _, msg := rename(userA, a1, "香港游戏"); msg != "你已有叫「香港游戏」的节点，换个名字" {
				t.Fatalf("duplicate rename: %q", msg)
			}
			if name, msg := rename(userA, a1, "台湾家宽-游戏"); name != "台湾家宽-游戏" {
				t.Fatalf("same name: %q", msg)
			}
			// Empty / too long.
			if _, msg := rename(userA, a2, "   "); msg != "请填写节点名称" {
				t.Fatalf("empty: %q", msg)
			}
			long := ""
			for i := 0; i < 34; i++ {
				long += "名"
			}
			if _, msg := rename(userA, a2, long); msg == "" {
				t.Fatal("101+ bytes accepted")
			}
			// Another user cannot rename it (and learns nothing about it).
			if _, msg := rename(userB, a2, "抢走"); msg == "" {
				t.Fatal("other user renamed a node")
			}
			if n, _ := r.GetLandingNode(a2); n.Name != "香港游戏" {
				t.Fatalf("other user's rename stuck: %q", n.Name)
			}
			// Admin may rename any node; uniqueness is per owner.
			if name, msg := rename(admin, b1, "香港游戏"); name != "香港游戏" {
				t.Fatalf("admin rename: %q", msg)
			}
			if _, msg := rename(admin, a2, "台湾家宽-游戏"); msg == "" {
				t.Fatal("admin rename into the owner's duplicate accepted")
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
			// No token.
			if out := requestContractEnvelope(t, router, "", "/api/v1/landing/node/rename", map[string]interface{}{"id": a2, "name": "x"}); out.Code == 0 {
				t.Fatal("anonymous rename")
			}
		})
	}
}
