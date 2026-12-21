package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// tgViewCall runs one handler as (uid, role) with a JSON body.
func tgViewCall(t *testing.T, fn http.HandlerFunc, uid int64, role int, body string) response.R {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/x", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, auth.Claims{Sub: fmt.Sprint(uid), RoleID: role}))
	w := httptest.NewRecorder()
	fn(w, req)
	var out response.R
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err, w.Body.String())
	}
	return out
}

func tgViewData(t *testing.T, out response.R, v interface{}) {
	t.Helper()
	b, _ := json.Marshal(out.Data)
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err, string(b))
	}
}

// tgViewSnapshot: every row the view must never change.
func tgViewSnapshot(t *testing.T, r *repo.Repository) string {
	t.Helper()
	var b strings.Builder
	for _, q := range []interface{}{&[]model.User{}, &[]model.TGUserLink{}, &[]model.TGUserPref{}, &[]model.UserServerQuota{}, &[]model.Forward{}} {
		if err := r.DB().Order("id").Find(q).Error; err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(q)
		b.Write(raw)
	}
	return b.String()
}

// Plan 445: the admin's read-only view of a user's TG pages + the batched
// quota briefs behind the 主页 ranking tags and the 「查看用户」 list.
//   - admin only: a normal user asking for anyone (himself too) gets 403;
//   - view/status = the user's own /tg/status answer, field for field;
//   - view/lines = his lines with diag off everywhere (+ who it is);
//   - nothing is written (users, TG link / prefs, quotas, forwards);
//   - an admin cannot 诊断 the viewed user's line (owner only);
//   - briefs: 总额 + used-up servers as 我的状态 shows them (a used-up
//     quota on a server he no longer has is not counted), admins listed
//     without servers, the number of queries does not grow with users.
func TestTGAdminView(t *testing.T) {
	const gb = int64(1 << 30)
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			e := poolTestEnv(t, dialect)
			now := time.Now()
			// user 1 = the seeded admin
			if err := e.r.DB().Model(&model.User{}).Where("id = ?", 1).Updates(map[string]interface{}{"user": "imolr", "role_id": 0, "flow": 99999, "in_flow": 3 * gb}).Error; err != nil {
				t.Fatal(err)
			}
			for _, u := range []model.User{
				{ID: 2, User: "khalilgao", Pwd: "x", RoleID: 1, Status: 1, Flow: 1200, InFlow: 400 * gb, OutFlow: 54 * gb, FlowResetTime: 9, Num: 10, CreatedTime: e.now, ExpTime: e.now + 86400000},
				{ID: 3, User: "usb2", Pwd: "x", RoleID: 1, Status: 1, Flow: 99999, InFlow: 5 * gb, FlowResetTime: 4, Num: 10, CreatedTime: e.now, ExpTime: e.now + 86400000},
				{ID: 4, User: "@sure", Pwd: "x", RoleID: 1, Status: 1, Flow: 600, InFlow: 600 * gb, FlowResetTime: 0, Num: 10, CreatedTime: e.now},
				{ID: 5, User: "ns-quiet", Pwd: "x", RoleID: 1, Status: 1, Flow: 100, InFlow: gb, FlowResetTime: 1, Num: 10, CreatedTime: e.now},
			} {
				u := u
				if err := e.r.DB().Create(&u).Error; err != nil {
					t.Fatal(err)
				}
			}
			for id, name := range map[int64]string{49: "Dmit Nathan", 50: "沪台", 51: "old entry"} {
				e.exec(`INSERT INTO node(id, name, secret, server_ip, port, created_time, status) VALUES(?, ?, ?, '192.0.2.9', '1000-2000', ?, 1)`, id, name, fmt.Sprintf("s%d", id), e.now)
			}
			e.addTunnel(1, 1, 1)
			e.addTunnel(2, 1, 1)
			e.exec("INSERT INTO chain_tunnel (tunnel_id,chain_type,node_id,inx) VALUES (1,'1',49,0),(2,'1',50,0)")
			e.addUserTunnel(10, 2, 1)
			e.addUserTunnel(11, 2, 2)
			e.addUserTunnel(12, 3, 2)
			e.exec(`INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx, landing_node_id, mode)
				VALUES(301, 2, 'khalilgao', 'Nathan 线', 1, '198.51.100.9:443', 'fifo', 0, 0, ?, ?, 1, 0, 0, 'gost'),
				      (302, 2, 'khalilgao', '沪台线', 2, '198.51.100.9:443', 'fifo', 0, 0, ?, ?, 1, 1, 0, 'gost')`, e.now, e.now, e.now, e.now)
			e.exec("INSERT INTO forward_port (forward_id, node_id, port) VALUES (301,49,40001),(302,50,40002)")
			for _, q := range []model.UserServerQuota{
				// khalilgao: Nathan used up (100.3 / 100 G), 沪台 fine
				{UserID: 2, ServerKind: "node", ServerRefID: 49, LimitBytes: 100 * gb, LimitOverride: true, UsedIn: 100*gb + gb/3, PeriodKey: repo.LandingPeriodKey(9, now), Paused: true},
				{UserID: 2, ServerKind: "node", ServerRefID: 50, LimitBytes: 100 * gb, LimitOverride: true, UsedIn: 10 * gb, PeriodKey: repo.LandingPeriodKey(9, now)},
				// usb2: a used-up quota left on a server he no longer has (not shown on his page)
				{UserID: 3, ServerKind: "node", ServerRefID: 51, LimitBytes: 10 * gb, LimitOverride: true, UsedIn: 20 * gb, PeriodKey: repo.LandingPeriodKey(4, now), Paused: true},
			} {
				q := q
				if err := e.r.DB().Create(&q).Error; err != nil {
					t.Fatal(err)
				}
			}
			for _, v := range []interface{}{
				&model.TGUserLink{UserID: 2, TGUserID: 5550002, TGUsername: "khalil_tg", BoundTime: e.now, LastSeen: e.now - 1000},
				&model.TGUserPref{TGUserID: 5550002, NotifyOff: true, UpdatedTime: e.now - 1000},
			} {
				if err := e.r.DB().Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			before := tgViewSnapshot(t, e.r)
			uid2 := `{"userId":2}`

			// Not an admin → 403, whoever is asked for (himself too).
			for _, c := range []struct {
				name string
				fn   http.HandlerFunc
				body string
			}{{"status", e.h.tgAdminViewStatus, uid2}, {"status-self", e.h.tgAdminViewStatus, `{"userId":3}`},
				{"lines", e.h.tgAdminViewLines, uid2}, {"users", e.h.tgAdminViewUsers, `{}`}} {
				if out := tgViewCall(t, c.fn, 3, 1, c.body); out.Code != 403 || out.Data != nil {
					t.Fatalf("%s as a user: %+v", c.name, out)
				}
			}
			// Bad / unknown id.
			if out := tgViewCall(t, e.h.tgAdminViewStatus, 1, 0, `{}`); out.Code == 0 {
				t.Fatalf("no id: %+v", out)
			}
			if out := tgViewCall(t, e.h.tgAdminViewLines, 1, 0, `{"userId":999}`); out.Code == 0 || out.Msg != "用户不存在" {
				t.Fatalf("unknown id: %+v", out)
			}

			// view/status = his own /tg/status, field for field.
			own := tgViewCall(t, e.h.tgStatus, 2, 1, `{}`)
			view := tgViewCall(t, e.h.tgAdminViewStatus, 1, 0, uid2)
			if own.Code != 0 || view.Code != 0 {
				t.Fatalf("own %+v view %+v", own, view)
			}
			var a, b map[string]interface{}
			tgViewData(t, own, &a)
			tgViewData(t, view, &b)
			if !reflect.DeepEqual(a, b) {
				t.Fatalf("view differs from his own page:\nown  %v\nview %v", a, b)
			}
			var st tgStatusView
			tgViewData(t, view, &st)
			if st.User.Name != "khalilgao" || st.Admin != nil || !st.TG.Bound || st.TG.Notify {
				t.Fatalf("status %+v", st)
			}
			var nathan *tgTrafficRow
			for i := range st.Traffic.Entries {
				if st.Traffic.Entries[i].RefID == 49 {
					nathan = &st.Traffic.Entries[i]
				}
			}
			if nathan == nil || !nathan.Exhausted || nathan.Used != 100*gb+gb/3 {
				t.Fatalf("Nathan row %+v in %+v", nathan, st.Traffic.Entries)
			}
			// The admin's own page still has his 管理 block.
			var mine tgStatusView
			tgViewData(t, tgViewCall(t, e.h.tgStatus, 1, 0, `{}`), &mine)
			if mine.Admin == nil || mine.User.Name != "imolr" {
				t.Fatalf("admin own page %+v", mine)
			}

			// view/lines: his lines, never a 诊断, + who.
			out := tgViewCall(t, e.h.tgAdminViewLines, 1, 0, uid2)
			if out.Code != 0 {
				t.Fatalf("lines %+v", out)
			}
			var lv struct {
				tgLinesView
				User tgViewWho `json:"user"`
			}
			tgViewData(t, out, &lv)
			if lv.User.ID != 2 || lv.User.Name != "khalilgao" || len(lv.Lines) != 2 {
				t.Fatalf("view lines %+v", lv)
			}
			for _, l := range lv.Lines {
				if l.Diag {
					t.Fatalf("line %d offers 诊断 in the admin view", l.ID)
				}
			}
			var ownLines tgLinesView
			tgViewData(t, tgViewCall(t, e.h.tgLines, 2, 1, `{}`), &ownLines)
			if len(ownLines.Lines) != 2 || !ownLines.Lines[0].Diag {
				t.Fatalf("his own lines %+v", ownLines.Lines)
			}
			// The admin cannot 诊断 his line (owner only); nothing runs.
			if d := tgViewCall(t, e.h.tgLineDiagnose, 1, 0, `{"id":301}`); d.Code == 0 || d.Msg != "线路不存在" {
				t.Fatalf("admin diagnose of a user's line: %+v", d)
			}
			if after := tgViewSnapshot(t, e.r); after != before {
				t.Fatalf("viewing wrote something:\nbefore %s\nafter  %s", before, after)
			}

			// 查看用户 list: non-admins, 总额 + used-up servers, most recently active first.
			day := repo.TrafficDayKey(now)
			for _, row := range []model.TrafficDaily{
				{Day: day, UserID: 2, ServerKind: repo.TrafficKindTotal, InBytes: 5 * gb},
				{Day: day - 1, UserID: 4, ServerKind: repo.TrafficKindTotal, InBytes: gb},
				{Day: day, UserID: 5, ServerKind: repo.TrafficKindTotal, InBytes: gb}, // same day as khalilgao, nothing used up
				{Day: day, UserID: 3, ServerKind: repo.TrafficKindTotal},              // nothing used: not "active"
			} {
				row := row
				if err := e.r.DB().Create(&row).Error; err != nil {
					t.Fatal(err)
				}
			}
			before = tgViewSnapshot(t, e.r)
			out = tgViewCall(t, e.h.tgAdminViewUsers, 1, 0, `{}`)
			var list struct {
				Users []tgViewUser `json:"users"`
			}
			tgViewData(t, out, &list)
			if out.Code != 0 || len(list.Users) != 4 {
				t.Fatalf("users %+v", out)
			}
			ids := []int64{}
			for _, u := range list.Users {
				ids = append(ids, u.ID)
			}
			// latest day first; the same day: used up first (khalilgao before ns-quiet)
			if !reflect.DeepEqual(ids, []int64{2, 5, 4, 3}) {
				t.Fatalf("order %v", ids)
			}
			k, s, u3 := list.Users[0], list.Users[2], list.Users[3]
			if k.Name != "khalilgao" || k.FlowGB != 1200 || k.Used != 454*gb || k.Exhausted != 1 || k.ResetDay != 9 || k.LastDay != day {
				t.Fatalf("khalilgao %+v", k)
			}
			if s.FlowGB != 600 || s.Used != 600*gb || s.Exhausted != 0 || s.LastDay != day-1 {
				t.Fatalf("@sure %+v", s)
			}
			if u3.FlowGB != 99999 || u3.Exhausted != 0 || u3.LastDay != 0 {
				t.Fatalf("usb2 (stale quota on a server he no longer has) %+v", u3)
			}
			if after := tgViewSnapshot(t, e.r); after != before {
				t.Fatalf("the view wrote something:\nbefore %s\nafter  %s", before, after)
			}

			// Ranking payload: the same briefs for every ranked user.
			out = tgViewCall(t, e.h.trafficRanking, 1, 0, `{}`)
			var rk repo.TrafficRankingView
			tgViewData(t, out, &rk)
			if out.Code != 0 || rk.Quotas[2].Exhausted != 1 || rk.Quotas[2].FlowGB != 1200 || rk.Quotas[4].Used != 600*gb {
				t.Fatalf("ranking quotas %+v", rk.Quotas)
			}
			if _, ok := rk.Quotas[3]; ok {
				t.Fatalf("usb2 is not ranked (no traffic) but has a tag: %+v", rk.Quotas)
			}
			if tgViewCall(t, e.h.trafficRanking, 3, 1, `{}`).Code != 403 {
				t.Fatal("ranking as a user")
			}

			// Batched: the same number of queries for 3 users or 30 (none used up).
			for i := int64(100); i < 127; i++ {
				u := model.User{ID: i, User: fmt.Sprintf("bulk-%d", i), Pwd: "x", RoleID: 1, Status: 1, Flow: 100, FlowResetTime: 1, Num: 1, CreatedTime: e.now}
				if err := e.r.DB().Create(&u).Error; err != nil {
					t.Fatal(err)
				}
				q := model.UserServerQuota{UserID: i, ServerKind: "node", ServerRefID: 50, LimitBytes: 100 * gb, LimitOverride: true, UsedIn: gb, PeriodKey: repo.LandingPeriodKey(1, now)}
				if err := e.r.DB().Create(&q).Error; err != nil {
					t.Fatal(err)
				}
			}
			count := func(ids []int64) int {
				n := 0
				db := e.r.DB()
				name := fmt.Sprintf("count-%d", len(ids))
				inc := func(*gorm.DB) { n++ }
				_ = db.Callback().Query().After("gorm:query").Register(name, inc)
				_ = db.Callback().Row().After("gorm:row").Register(name, inc)
				defer func() {
					_ = db.Callback().Query().Remove(name)
					_ = db.Callback().Row().Remove(name)
				}()
				if _, err := e.r.UserQuotaBriefs(ids, now); err != nil {
					t.Fatal(err)
				}
				return n
			}
			small := count([]int64{100, 101, 102})
			big := []int64{}
			for i := int64(100); i < 127; i++ {
				big = append(big, i)
			}
			if many := count(big); many != small || small == 0 {
				t.Fatalf("queries: 3 users %d, 27 users %d", small, many)
			}
		})
	}
}
