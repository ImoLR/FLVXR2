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
	"go-backend/internal/store/model"
)

// TestTagFolderAdminGuardContract: plan 327 round 2 — node tags
// (/api/v1/node-tag/*), the tunnel page folders (/api/v1/tunnel-group-new/*
// and the older alias /api/v1/tunnel-group/* on the same table) and the
// display-only tunnel lists (/api/v1/tunnel-list/*) are admin only. A normal
// user gets 403 「权限不足，仅管理员可操作」 on every route and nothing changes;
// the admin still lists / creates / renames / assigns / deletes. SQLite and
// PostgreSQL.
func TestTagFolderAdminGuardContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			now := time.Now().UnixMilli()
			db := r.DB()
			for _, row := range []interface{}{
				&model.User{ID: 872, User: "normal", Pwd: "x", RoleID: 1, Status: 1, Flow: 100, ExpTime: now + 86400000, FlowResetTime: 1, Num: 10},
				&model.Node{ID: 831, Name: "东京 IIJ", Region: "JP", Secret: "tfg-831", ServerIP: "203.0.113.31", Port: "1-2", Inx: 1, Status: 1},
				&model.Tunnel{ID: 841, Name: "沪日 IPLC", TrafficRatio: 1, Type: 2, Protocol: "tls", Flow: 99999, CreatedTime: now, UpdatedTime: now, Status: 1},
				&model.Tunnel{ID: 842, Name: "深港 IXP", TrafficRatio: 1, Type: 2, Protocol: "tls", Flow: 99999, CreatedTime: now, UpdatedTime: now, Status: 1},
				&model.NodeTag{ID: 61, Name: "日本", Color: "#ef4444", CreatedTime: 1},
				&model.NodeTag{ID: 62, Name: "家宽", Color: "#22c55e", CreatedTime: 1},
				&model.NodeTagNode{NodeID: 831, TagID: 61, CreatedAt: 1},
				&model.TunnelGroupNew{ID: 71, Name: "日本线路", Color: "#3b82f6", CreatedTime: 1, UpdatedTime: 1, Status: 1},
				&model.TunnelGroupNew{ID: 72, Name: "香港线路", Color: "#3b82f6", CreatedTime: 1, UpdatedTime: 1, Status: 1},
				&model.TunnelGroupTunnelNew{TunnelGroupID: 71, TunnelID: 841, CreatedTime: 1},
				&model.TunnelList{ID: 81, Name: "常用", CreatedTime: 1, UpdatedTime: 1, Status: 1},
				&model.TunnelListTunnel{TunnelListID: 81, TunnelID: 841, CreatedTime: 1},
			} {
				if err := db.Create(row).Error; err != nil {
					t.Fatalf("seed %T: %v", row, err)
				}
			}

			h := handler.New(r, probeSecret, "test")
			router := httpserver.NewRouter(h, probeSecret, r)
			admin, _ := auth.GenerateToken(1, "admin", 0, probeSecret)
			user, _ := auth.GenerateToken(872, "normal", 1, probeSecret)
			type g = map[string]interface{}
			call := func(path, token string, body interface{}) response.R {
				t.Helper()
				raw, _ := json.Marshal(body)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/"+path, bytes.NewReader(raw))
				req.Host = "panel.example.com"
				req.Header.Set("Authorization", token)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				var out response.R
				if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
					t.Fatalf("%s: %v %s", path, err, w.Body.String())
				}
				return out
			}
			snapshot := func() string {
				t.Helper()
				var parts []interface{}
				for _, q := range []struct{ table, cols string }{
					{"node_tag", "id, name, color"},
					{"node_tag_node", "node_id, tag_id"},
					{"tunnel_group_new", "id, name, color, description, inx, status"},
					{"tunnel_group_tunnel_new", "tunnel_group_id, tunnel_id"},
					{"tunnel_list", "id, name, inx, status"},
					{"tunnel_list_tunnel", "tunnel_list_id, tunnel_id, inx"},
				} {
					var rows []map[string]interface{}
					if err := db.Table(q.table).Select(q.cols).Order(q.cols).Find(&rows).Error; err != nil {
						t.Fatal(err)
					}
					parts = append(parts, q.table, rows)
				}
				raw, _ := json.Marshal(parts)
				return string(raw)
			}

			routes := []struct {
				path string
				body interface{}
			}{
				{"node-tag/list", g{}},
				{"node-tag/create", g{"name": "用户建的", "color": "#ff0000"}},
				{"node-tag/update", g{"id": 61, "name": "改名", "color": "#ff0000"}},
				{"node-tag/delete", g{"id": 62}},
				{"node-tag/assign", g{"nodeId": 831, "tagIds": []int64{62}}},
				{"tunnel-group-new/list", g{}},
				{"tunnel-group-new/create", g{"name": "用户建的"}},
				{"tunnel-group-new/update", g{"id": 71, "name": "改名", "color": "#ff0000"}},
				{"tunnel-group-new/delete", g{"id": 72}},
				{"tunnel-group-new/assign", g{"groupId": 72, "tunnelIds": []int64{841, 842}}},
				{"tunnel-group/list", g{}},
				{"tunnel-group/create", g{"name": "用户建的 2"}},
				{"tunnel-group/update", g{"id": 71, "name": "改名 2", "color": "#ff0000"}},
				{"tunnel-group/delete", g{"id": 72}},
				{"tunnel-group/assign", g{"tunnelId": 842, "groupIds": []int64{71, 72}}},
				{"tunnel-list/list", g{}},
				{"tunnel-list/create", g{"name": "用户建的"}},
				{"tunnel-list/update", g{"id": 81, "name": "改名"}},
				{"tunnel-list/delete", g{"id": 81}},
				{"tunnel-list/assign", g{"listId": 81, "tunnelIds": []int64{842}}},
				{"tunnel-list/order", g{"orders": []g{{"id": 81, "inx": 9}}}},
				{"tunnel-list/tunnel-order", g{"listId": 81, "orders": []g{{"tunnelId": 841, "inx": 9}}}},
			}
			before := snapshot()
			for _, c := range routes {
				out := call(c.path, user, c.body)
				if out.Code != 403 || out.Msg != "权限不足，仅管理员可操作" || out.Data != nil {
					t.Fatalf("normal user %s: %+v", c.path, out)
				}
			}
			if after := snapshot(); after != before {
				t.Fatalf("normal user changed tags / folders:\nbefore %s\nafter  %s", before, after)
			}

			// Admin: every list answers, and the mutations still work.
			count := func(path string) int {
				t.Helper()
				out := call(path, admin, g{})
				if out.Code != 0 {
					t.Fatalf("admin %s: %+v", path, out)
				}
				list, _ := out.Data.([]interface{})
				return len(list)
			}
			if n := count("node-tag/list"); n != 2 {
				t.Fatalf("admin node-tag/list = %d", n)
			}
			if n := count("tunnel-group-new/list"); n != 2 {
				t.Fatalf("admin tunnel-group-new/list = %d", n)
			}
			if n := count("tunnel-group/list"); n != 2 {
				t.Fatalf("admin tunnel-group/list = %d", n)
			}
			if n := count("tunnel-list/list"); n != 1 {
				t.Fatalf("admin tunnel-list/list = %d", n)
			}
			for _, c := range []struct {
				path string
				body interface{}
			}{
				{"node-tag/create", g{"name": "新标签", "color": "#6b7280"}},
				{"node-tag/update", g{"id": 61, "name": "JP", "color": "#ef4444"}},
				{"node-tag/assign", g{"nodeId": 831, "tagIds": []int64{61, 62}}},
				{"node-tag/delete", g{"id": 62}},
				{"tunnel-group-new/create", g{"name": "新文件夹"}},
				{"tunnel-group-new/update", g{"id": 71, "name": "JP 线路", "color": "#3b82f6"}},
				{"tunnel-group-new/assign", g{"groupId": 72, "tunnelIds": []int64{842}}},
				{"tunnel-group/assign", g{"tunnelId": 841, "groupIds": []int64{71, 72}}},
				{"tunnel-group-new/delete", g{"id": 72}},
				{"tunnel-list/create", g{"name": "备用"}},
				{"tunnel-list/assign", g{"listId": 81, "tunnelIds": []int64{841, 842}}},
				{"tunnel-list/update", g{"id": 81, "name": "常用线路"}},
			} {
				if out := call(c.path, admin, c.body); out.Code != 0 {
					t.Fatalf("admin %s: %+v", c.path, out)
				}
			}
			var tag model.NodeTag
			if err := db.First(&tag, 61).Error; err != nil || tag.Name != "JP" {
				t.Fatalf("admin node-tag/update not saved: %+v %v", tag, err)
			}
			var folders int64
			db.Model(&model.TunnelGroupNew{}).Count(&folders)
			var listed int64
			db.Model(&model.TunnelListTunnel{}).Where("tunnel_list_id = ?", 81).Count(&listed)
			if folders != 2 || listed != 2 {
				t.Fatalf("admin folders %d (want 2: 71 + 新文件夹), list 81 tunnels %d (want 2)", folders, listed)
			}
		})
	}
}
