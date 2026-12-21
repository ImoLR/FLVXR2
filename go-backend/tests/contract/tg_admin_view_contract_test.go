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

// TestTelegramAdminViewContract: plan 445 through the real router (auth
// middleware + handlers) on SQLite and PostgreSQL — the admin's read-only
// view of a user's TG pages answers only an admin; a normal user's token gets
// 403 for every route and every id (his own too); no token = 401.
func TestTelegramAdminViewContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			now := time.Now().UnixMilli()
			ensureContractUser(t, r, 1, 0)
			for _, u := range []model.User{
				{ID: 21, User: "khalilgao", Pwd: "x", RoleID: 1, Status: 1, Flow: 1200, InFlow: 5 << 30, Num: 10, FlowResetTime: 9, CreatedTime: now, ExpTime: now + 86400000},
				{ID: 22, User: "usb2", Pwd: "x", RoleID: 1, Status: 1, Flow: 1600, Num: 10, FlowResetTime: 4, CreatedTime: now, ExpTime: now + 86400000},
			} {
				u := u
				if err := r.DB().Create(&u).Error; err != nil {
					t.Fatal(err)
				}
			}
			h := handler.New(r, probeSecret, "test")
			router := httpserver.NewRouter(h, probeSecret, r)
			admin, _ := auth.GenerateToken(1, "admin", 0, probeSecret)
			user, _ := auth.GenerateToken(21, "khalilgao", 1, probeSecret)
			do := func(path, token string, body interface{}) response.R {
				t.Helper()
				b, _ := json.Marshal(body)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/"+path, bytes.NewReader(b))
				req.Header.Set("Content-Type", "application/json")
				if token != "" {
					req.Header.Set("Authorization", token)
				}
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				var out response.R
				if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
					t.Fatalf("%s: %v %s", path, err, w.Body.String())
				}
				return out
			}
			routes := []struct {
				path string
				body interface{}
			}{
				{"tg/admin/view/users", map[string]interface{}{}},
				{"tg/admin/view/status", map[string]int64{"userId": 22}},
				{"tg/admin/view/status", map[string]int64{"userId": 21}},
				{"tg/admin/view/lines", map[string]int64{"userId": 22}},
				{"tg/admin/view/lines", map[string]int64{"userId": 21}},
			}
			for _, rt := range routes {
				if out := do(rt.path, user, rt.body); out.Code != 403 || out.Data != nil {
					t.Fatalf("%s %v as a user: %+v", rt.path, rt.body, out)
				}
				if out := do(rt.path, "", rt.body); out.Code != 401 || out.Data != nil {
					t.Fatalf("%s without a token: %+v", rt.path, out)
				}
				if out := do(rt.path, admin, rt.body); out.Code != 0 || out.Data == nil {
					t.Fatalf("%s %v as the admin: %+v", rt.path, rt.body, out)
				}
			}
			// The admin sees the user's page, not his own.
			out := do("tg/admin/view/status", admin, map[string]int64{"userId": 22})
			b, _ := json.Marshal(out.Data)
			var st struct {
				User struct {
					ID   int64  `json:"id"`
					Name string `json:"name"`
				} `json:"user"`
				Admin interface{} `json:"admin"`
			}
			_ = json.Unmarshal(b, &st)
			if st.User.ID != 22 || st.User.Name != "usb2" || st.Admin != nil {
				t.Fatalf("view status %s", b)
			}
			// The user's own page is unchanged for him.
			if out := do("tg/status", user, map[string]interface{}{}); out.Code != 0 {
				t.Fatalf("own status %+v", out)
			}
		})
	}
}
