package contract_test

import (
	"net/url"
	"strings"
	"testing"

	"go-backend/internal/auth"
	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/store/model"
)

// Plan 406 「国旗」: created from the dialog with nameFlag (absent = off), the
// owner (or an admin) changes it on /landing/node/flag, links carry it; a
// bad code or someone else's node is refused. Both databases (the column is
// new: AutoMigrate adds it with default '').
func TestLandingNameFlagContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			for _, v := range []interface{}{
				&model.User{ID: 531, User: "flag-a", Status: 1, RoleID: 1, Num: 9},
				&model.User{ID: 532, User: "flag-b", Status: 1, RoleID: 1, Num: 9},
				&model.Node{ID: 631, Name: "马年", ServerIP: "203.0.113.31", Port: "10000-19999", LandingCapable: true, Region: "TW"},
				&model.UserGroup{ID: 731, Name: "flag-granted", Status: 1},
				&model.UserGroupUser{UserGroupID: 731, UserID: 531},
				&model.UserGroupUser{UserGroupID: 731, UserID: 532},
			} {
				if err := r.DB().Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			const secret = "landing-flag-contract"
			h := handler.New(r, secret, "test")
			router := httpserver.NewRouter(h, secret, r)
			admin, _ := auth.GenerateToken(1, "admin", 0, secret)
			userA, _ := auth.GenerateToken(531, "flag-a", 1, secret)
			userB, _ := auth.GenerateToken(532, "flag-b", 1, secret)
			if out := requestContractEnvelope(t, router, admin, "/api/v1/landing/server/enable", map[string]interface{}{"nodeId": 631}); out.Code != 0 {
				t.Fatalf("enable %+v", out)
			}
			s, err := r.GetLandingServerForNode(631)
			if err != nil || s == nil {
				t.Fatal(err)
			}
			s.MaxNodesPerUser = 5
			if err := r.SaveLandingServer(s, []int64{731}); err != nil {
				t.Fatal(err)
			}
			// The server list tells the dialog what 自动 means.
			servers := requestContractEnvelope(t, router, userA, "/api/v1/landing/server/list", map[string]interface{}{})
			if list, _ := servers.Data.([]interface{}); len(list) != 1 || list[0].(map[string]interface{})["nameFlagAuto"] != "TW" {
				t.Fatalf("server list %+v", servers.Data)
			}
			create := func(tok, name string, flag interface{}) map[string]interface{} {
				t.Helper()
				body := map[string]interface{}{"landingServerId": s.ID, "name": name, "protocol": "ss2022"}
				if flag != nil {
					body["nameFlag"] = flag
				}
				out := requestContractEnvelope(t, router, tok, "/api/v1/landing/node/create", body)
				if out.Code != 0 {
					return map[string]interface{}{"error": out.Msg}
				}
				return out.Data.(map[string]interface{})
			}
			auto := create(userA, "Boil Hinet ss2022", "auto")
			if auto["nameFlag"] != "auto" || auto["nameFlagAuto"] != "TW" || auto["nameFlagRegion"] != "TW" {
				t.Fatalf("auto create %v", auto)
			}
			plain := create(userA, "plain", nil)
			if plain["nameFlag"] != "off" || plain["nameFlagRegion"] != "" {
				t.Fatalf("create without nameFlag %v", plain)
			}
			if bad := create(userA, "bad", "XX"); bad["error"] == nil {
				t.Fatalf("bad code created %v", bad)
			}
			var count int64
			r.DB().Model(&model.LandingNode{}).Where("name = ?", "bad").Count(&count)
			if count != 0 {
				t.Fatal("node created despite a bad flag")
			}
			id := int64(auto["id"].(float64))
			var stored model.LandingNode
			r.DB().First(&stored, id)
			if stored.NameFlag != "auto" || stored.Name != "Boil Hinet ss2022" {
				t.Fatalf("stored %q %q", stored.NameFlag, stored.Name)
			}
			links := requestContractEnvelope(t, router, userA, "/api/v1/landing/node/links", map[string]interface{}{"id": id})
			if list, _ := links.Data.([]interface{}); len(list) == 0 || !strings.HasSuffix(list[0].(map[string]interface{})["url"].(string), "#"+url.PathEscape("🇹🇼 Boil Hinet ss2022")) {
				t.Fatalf("links %+v", links.Data)
			}
			plainID := int64(plain["id"].(float64))
			plainLinks := requestContractEnvelope(t, router, userA, "/api/v1/landing/node/links", map[string]interface{}{"id": plainID})
			if list, _ := plainLinks.Data.([]interface{}); len(list) == 0 || !strings.HasSuffix(list[0].(map[string]interface{})["url"].(string), "#plain") {
				t.Fatalf("plain links %+v", plainLinks.Data)
			}
			// Owner changes it; the other user may not; an admin may.
			if out := requestContractEnvelope(t, router, userA, "/api/v1/landing/node/flag", map[string]interface{}{"id": id, "nameFlag": "jp"}); out.Code != 0 || out.Data.(map[string]interface{})["nameFlagRegion"] != "JP" {
				t.Fatalf("owner flag %+v", out)
			}
			if out := requestContractEnvelope(t, router, userB, "/api/v1/landing/node/flag", map[string]interface{}{"id": id, "nameFlag": "off"}); out.Code == 0 {
				t.Fatalf("other user changed the flag %+v", out)
			}
			if out := requestContractEnvelope(t, router, userA, "/api/v1/landing/node/flag", map[string]interface{}{"id": id, "nameFlag": "EU"}); out.Code == 0 {
				t.Fatalf("bad code saved %+v", out)
			}
			r.DB().First(&stored, id)
			if stored.NameFlag != "JP" {
				t.Fatalf("stored after refusals %q", stored.NameFlag)
			}
			if out := requestContractEnvelope(t, router, admin, "/api/v1/landing/node/flag", map[string]interface{}{"id": id, "nameFlag": "off"}); out.Code != 0 || out.Data.(map[string]interface{})["nameFlag"] != "off" {
				t.Fatalf("admin flag %+v", out)
			}
			links = requestContractEnvelope(t, router, userA, "/api/v1/landing/node/links", map[string]interface{}{"id": id})
			if list, _ := links.Data.([]interface{}); len(list) == 0 || !strings.HasSuffix(list[0].(map[string]interface{})["url"].(string), "#"+url.PathEscape("Boil Hinet ss2022")) {
				t.Fatalf("links after off %+v", links.Data)
			}
		})
	}
}
