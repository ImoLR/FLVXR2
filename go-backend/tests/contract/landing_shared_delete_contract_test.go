package contract_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/http/response"
	"go-backend/internal/landingcustom"
	"go-backend/internal/store/model"
)

// Plan 338 over HTTP: an admin deletes a revoked, unused 妙妙屋 shared landing
// server (grants and per-server rows go, scan history stays); a server with a
// node, a live share, the protected Boil Hinet 158 and native servers are
// refused; non-admins get 403; a stale list never brings the row back.
func TestLandingSharedDeleteContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			future := time.Now().Add(30 * 24 * time.Hour).UnixMilli()
			for _, v := range []interface{}{
				&model.User{ID: 502, User: "clot-like", Status: 1, RoleID: 1, ExpTime: future},
				&model.Node{ID: 601, Name: "native", ServerIP: "203.0.113.1", Port: "10000-19999", LandingCapable: true},
				&model.UserGroup{ID: 701, Name: "landing-granted", Status: 1},
			} {
				if err := r.DB().Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			h := handler.New(r, "landing-shared-delete", "test")
			router := httpserver.NewRouter(h, "landing-shared-delete", r)
			token := func(id int64, name string, role int) string {
				v, _ := auth.GenerateToken(id, name, role, "landing-shared-delete")
				return v
			}
			admin, user := token(1, "admin", 0), token(502, "clot-like", 1)
			call := func(path, tok string, body interface{}) response.R {
				t.Helper()
				raw, _ := json.Marshal(body)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/landing/"+path, bytes.NewReader(raw))
				req.Header.Set("Authorization", tok)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				var out response.R
				if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
					t.Fatal(err, w.Body.String())
				}
				return out
			}
			share := func(id int64, name, host, status string) landingcustom.Share {
				return landingcustom.Share{ID: id, Name: name, Hosts: landingcustom.Hosts{Domain: host}, Status: status, PortMin: 30000, PortMax: 30999, Protocols: []string{"ss2022", "vless_reality_vision"}}
			}
			now := time.Now().UnixMilli()
			active := []landingcustom.Share{
				share(5, "Boil Hinet 马年", "boilhinet2.imgamer.top", "active"),
				share(12, "Boil Hinet 158", "boilhinet.imgamer.top", "active"),
				share(16, "PQS TW", "pqstw.imgamer.top", "active"),
			}
			if err := r.SyncSharedLandings(active, now); err != nil {
				t.Fatal(err)
			}
			if out := call("server/enable", admin, map[string]interface{}{"nodeId": 601}); out.Code != 0 {
				t.Fatalf("enable %+v", out)
			}
			native, _ := r.GetLandingServerForNode(601)
			byRemote := map[int64]model.LandingServer{}
			var rows []model.LandingServer
			if err := r.DB().Where("source = 'shared'").Find(&rows).Error; err != nil {
				t.Fatal(err)
			}
			for _, s := range rows {
				byRemote[s.RemoteServerID] = s
			}
			manian, s158, pqs := byRemote[5], byRemote[12], byRemote[16]
			if manian.ID == 0 || s158.ID == 0 || pqs.ID == 0 {
				t.Fatalf("shares not synced: %+v", byRemote)
			}

			// The old grant (clot88's case), a group grant, a node on PQS TW.
			if out := call("user/save", admin, map[string]interface{}{"userId": 502, "maxNodes": 2, "quotas": []interface{}{}, "serverIds": []int64{manian.ID, s158.ID}}); out.Code != 0 {
				t.Fatalf("grant %+v", out)
			}
			if err := r.DB().Create(&model.LandingServerUserGroup{LandingServerID: manian.ID, UserGroupID: 701}).Error; err != nil {
				t.Fatal(err)
			}
			if err := r.DB().Create(&model.LandingNode{UserID: 502, LandingServerID: pqs.ID, Name: "pqs-node", Protocol: "ss2022", Port: 30001, InboundTag: "flvxl-pqs", Status: "active", CreatedTime: now, UpdatedTime: now}).Error; err != nil {
				t.Fatal(err)
			}
			// 妙妙屋 revokes 马年 and PQS TW; 158 stays live.
			revoked := []landingcustom.Share{
				share(5, "Boil Hinet 马年", "boilhinet2.imgamer.top", "revoked"),
				share(12, "Boil Hinet 158", "boilhinet.imgamer.top", "active"),
				share(16, "PQS TW", "pqstw.imgamer.top", "revoked"),
			}
			if err := r.SyncSharedLandings(revoked, now+1000); err != nil {
				t.Fatal(err)
			}
			// Rows that only an admin delete removes (revocation keeps the
			// grants; a quota row may come back through user/save).
			for _, v := range []interface{}{
				&model.UserServerQuota{UserID: 502, ServerKind: "landing", ServerRefID: manian.ID, LimitBytes: 1 << 30, CreatedTime: now, UpdatedTime: now},
				&model.LandingScanEvent{LandingServerID: manian.ID, Seq: 1, LandingNodeID: 999, UserID: 502, NodeName: "old", Type: "vertical", Count: 300, CreatedTime: now},
				&model.RuleAlertState{AlertKey: "ls:x:scan-core", Subject: "ls:" + itoa(manian.ID), State: "sent"},
			} {
				if err := r.DB().Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}

			// The admin list marks only the eligible row.
			out := call("server/list", admin, map[string]interface{}{})
			if out.Code != 0 {
				t.Fatalf("list %+v", out)
			}
			deletable := map[int64]bool{}
			for _, item := range out.Data.([]interface{}) {
				m := item.(map[string]interface{})
				deletable[int64(m["id"].(float64))] = m["deletable"] == true
				if int64(m["id"].(float64)) == manian.ID {
					g, _ := m["deleteGrants"].(map[string]interface{})
					if g["users"] != float64(1) || g["groups"] != float64(1) {
						t.Fatalf("deleteGrants %+v", m["deleteGrants"])
					}
				}
			}
			if !deletable[manian.ID] || deletable[s158.ID] || deletable[pqs.ID] || deletable[native.ID] {
				t.Fatalf("deletable flags %v (马年 %d, 158 %d, PQS %d, native %d)", deletable, manian.ID, s158.ID, pqs.ID, native.ID)
			}
			// Users never see the flag.
			out = call("server/list", user, map[string]interface{}{})
			for _, item := range out.Data.([]interface{}) {
				if _, ok := item.(map[string]interface{})["deletable"]; ok {
					t.Fatalf("user sees deletable: %+v", item)
				}
			}

			// Non-admin: 403, nothing removed.
			if out := call("server/delete", user, map[string]interface{}{"id": manian.ID, "confirm": true}); out.Code != 403 {
				t.Fatalf("user delete %+v", out)
			}
			// No confirm: refused.
			if out := call("server/delete", admin, map[string]interface{}{"id": manian.ID}); out.Code == 0 || !strings.Contains(out.Msg, "确认") {
				t.Fatalf("unconfirmed delete %+v", out)
			}
			refused := func(id int64, want string) {
				t.Helper()
				out := call("server/delete", admin, map[string]interface{}{"id": id, "confirm": true})
				if out.Code == 0 || !strings.Contains(out.Msg, want) {
					t.Fatalf("delete %d = %+v, want refusal with %q", id, out, want)
				}
			}
			kept := func(id int64) {
				t.Helper()
				var n int64
				r.DB().Model(&model.LandingServer{}).Where("id = ?", id).Count(&n)
				if n != 1 {
					t.Fatalf("refused delete %d removed the row", id)
				}
			}
			refused(pqs.ID, "节点")     // revoked, but a node is left
			refused(s158.ID, "业务")    // live share + protected
			refused(native.ID, "妙妙屋") // native servers are never deleted here
			refused(99999, "不存在")
			kept(pqs.ID)
			kept(s158.ID)
			kept(native.ID)
			kept(manian.ID)

			// The protected 158 stays even once revoked.
			if err := r.SyncSharedLandings([]landingcustom.Share{share(5, "Boil Hinet 马年", "boilhinet2.imgamer.top", "revoked"), share(12, "Boil Hinet 158", "boilhinet.imgamer.top", "revoked")}, now+2000); err != nil {
				t.Fatal(err)
			}
			refused(s158.ID, "业务")
			kept(s158.ID)
			// A live (non-revoked) share without the protection is refused too.
			if err := r.SyncSharedLandings([]landingcustom.Share{share(30, "Live share", "live.example.com", "active")}, now+3000); err != nil {
				t.Fatal(err)
			}
			var live model.LandingServer
			if err := r.DB().Where("source = 'shared' AND remote_server_id = 30").First(&live).Error; err != nil {
				t.Fatal(err)
			}
			refused(live.ID, "未收回")
			kept(live.ID)

			// The eligible delete.
			out = call("server/delete", admin, map[string]interface{}{"id": manian.ID, "confirm": true})
			if out.Code != 0 {
				t.Fatalf("delete %+v", out)
			}
			got := out.Data.(map[string]interface{})
			if got["userGrants"].(float64) != 1 || got["groupGrants"].(float64) != 1 || got["quotas"].(float64) != 1 || got["alerts"].(float64) != 1 {
				t.Fatalf("delete result %+v", got)
			}
			for _, q := range []struct {
				sql  string
				want int64
			}{
				{"SELECT COUNT(*) FROM landing_server WHERE id = ?", 0},
				{"SELECT COUNT(*) FROM landing_server_user WHERE landing_server_id = ?", 0},
				{"SELECT COUNT(*) FROM landing_server_user_group WHERE landing_server_id = ?", 0},
				{"SELECT COUNT(*) FROM user_server_quota WHERE server_kind = 'landing' AND server_ref_id = ?", 0},
				{"SELECT COUNT(*) FROM landing_scan_event WHERE landing_server_id = ?", 1}, // history stays
			} {
				if n := mustQueryInt64(t, r, q.sql, manian.ID); n != q.want {
					t.Fatalf("%s = %d, want %d", q.sql, n, q.want)
				}
			}
			// The 158 grant of the same user is untouched.
			if n := mustQueryInt64(t, r, "SELECT COUNT(*) FROM landing_server_user WHERE landing_server_id = ?", s158.ID); n != 1 {
				t.Fatalf("158 grant = %d", n)
			}
			// The user no longer sees it.
			out = call("server/list", user, map[string]interface{}{})
			for _, item := range out.Data.([]interface{}) {
				if int64(item.(map[string]interface{})["id"].(float64)) == manian.ID {
					t.Fatal("user still sees the deleted server")
				}
			}
			// A stale list with the revoked share does not bring it back.
			if err := r.SyncSharedLandings(revoked, now+4000); err != nil {
				t.Fatal(err)
			}
			if n := mustQueryInt64(t, r, "SELECT COUNT(*) FROM landing_server WHERE source = 'shared' AND remote_server_id = 5"); n != 0 {
				t.Fatalf("revoked share re-created: %d", n)
			}
			refused(manian.ID, "不存在")
			// The scan event list still reads (server name empty).
			if out := call("scan/events", admin, map[string]interface{}{}); out.Code != 0 {
				t.Fatalf("scan events %+v", out)
			}
		})
	}
}
