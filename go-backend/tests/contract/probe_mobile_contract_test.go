package contract_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/probe"
	"go-backend/internal/store/model"
)

// Plan 378 公开探针手机版: node 价格 / 币种 / 皇冠 round-trip through
// node/create, node/update and node/list (absent keys keep them), reach the
// public snapshot only as price cents + 「¥」/「$」 + crown; per-group
// 「机器排序」 and 「默认打开分组」 save through the probe card, publish as
// group positions / an index, survive a 节点 page group save, and an unknown
// default group is refused without writing anything. SQLite + PostgreSQL.
func TestProbeMobileContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			open, _ := landingReopenableRepo(t, dialect)
			r := open()
			defer func() { r.Close() }()
			router := httpserver.NewRouter(handler.New(r, probeSecret, "test"), probeSecret, r)
			admin := mustAdminToken(t, probeSecret)
			keyer := probe.NewKeyer(probeSecret)

			post := func(path string, body interface{}) (int, string, interface{}) {
				t.Helper()
				out := requestContractEnvelope(t, router, admin, "/api/v1/"+path, body)
				return out.Code, out.Msg, out.Data
			}
			listed := func(name string) map[string]interface{} {
				t.Helper()
				code, msg, data := post("node/list", map[string]interface{}{})
				if code != 0 {
					t.Fatalf("list: %d %s", code, msg)
				}
				for _, row := range mustContractSlice(t, data, "node list") {
					if item := row.(map[string]interface{}); item["name"] == name {
						return item
					}
				}
				t.Fatalf("node %q not listed", name)
				return nil
			}
			stored := func(name string) model.Node {
				t.Helper()
				var n model.Node
				if err := r.DB().Where("name = ?", name).Take(&n).Error; err != nil {
					t.Fatal(err)
				}
				return n
			}

			// Create: one with a price + crown, two without.
			for i, body := range []map[string]interface{}{
				{"name": "Dmit Nathan", "serverIpV4": "192.0.2.51", "vendors": []string{"dmit"}, "priceCents": 10000, "priceCurrency": "USD", "crown": true, "renewalCycle": "year", "expiryTime": 1_900_000_000_000},
				{"name": "Dmit Echo", "serverIpV4": "192.0.2.52", "vendors": []string{"dmit"}},
				{"name": "PQS TW", "serverIpV4": "192.0.2.53", "vendors": []string{"dmit"}},
			} {
				if code, msg, _ := post("node/create", body); code != 0 {
					t.Fatalf("create %d: %d %s", i, code, msg)
				}
			}
			if item := listed("Dmit Nathan"); item["priceCents"] != float64(10000) || item["priceCurrency"] != "USD" || item["crown"] != true {
				t.Fatalf("created price %v %v %v", item["priceCents"], item["priceCurrency"], item["crown"])
			}
			if item := listed("Dmit Echo"); item["priceCents"] != float64(0) || item["priceCurrency"] != "" || item["crown"] != false {
				t.Fatalf("plain node %v %v %v", item["priceCents"], item["priceCurrency"], item["crown"])
			}

			echo := stored("Dmit Echo")
			update := func(n model.Node, extra map[string]interface{}) (int, string) {
				t.Helper()
				body := map[string]interface{}{"id": n.ID, "name": n.Name, "serverIp": n.ServerIP, "serverIpV4": n.ServerIPV4.String, "port": n.Port}
				for k, v := range extra {
					body[k] = v
				}
				code, msg, _ := post("node/update", body)
				return code, msg
			}
			if code, msg := update(echo, map[string]interface{}{"priceCents": 80000, "priceCurrency": "CNY", "renewalCycle": "month"}); code != 0 {
				t.Fatalf("update price: %d %s", code, msg)
			}
			if n := stored("Dmit Echo"); n.PriceCents != 80000 || n.PriceCurrency != "CNY" || n.Crown {
				t.Fatalf("stored %d %q %v", n.PriceCents, n.PriceCurrency, n.Crown)
			}
			// Absent keys keep the price; bad values are refused, nothing written.
			if code, msg := update(echo, map[string]interface{}{"renewalCycle": "month"}); code != 0 {
				t.Fatalf("update without price: %d %s", code, msg)
			}
			for name, bad := range map[string]map[string]interface{}{
				"fraction":  {"priceCents": 12.5},
				"currency":  {"priceCents": 100, "priceCurrency": "EUR"},
				"too large": {"priceCents": 100_000_001},
			} {
				if code, _ := update(echo, bad); code == 0 {
					t.Fatalf("%s accepted", name)
				}
			}
			if n := stored("Dmit Echo"); n.PriceCents != 80000 || n.PriceCurrency != "CNY" {
				t.Fatalf("price changed by absent / refused updates: %d %q", n.PriceCents, n.PriceCurrency)
			}

			nathan, pqs := stored("Dmit Nathan"), stored("PQS TW")
			// Probe card: groups with an order + 默认打开分组 (a brand-new group,
			// so it only has a name).
			grp := func(id int64, name string, nodes []int64, order []int64) map[string]interface{} {
				g := map[string]interface{}{"id": id, "name": name, "nodes": nodes}
				if order != nil {
					g["order"] = order
				}
				return g
			}
			save := func(groups []interface{}, def *string) (int, string) {
				t.Helper()
				body := map[string]interface{}{"title": "", "latency": true, "groups": groups, "groupMode": "region", "nodes": []map[string]interface{}{}}
				if def != nil {
					body["defaultGroupName"] = *def
				}
				code, msg, _ := post("config/probe/save", body)
				return code, msg
			}
			str := func(s string) *string { return &s }
			if code, msg := save([]interface{}{
				grp(0, "IEPL", []int64{echo.ID, nathan.ID, pqs.ID}, []int64{pqs.ID, 99999, nathan.ID}),
				grp(0, "线路机", []int64{nathan.ID, echo.ID}, nil),
			}, str(" 线路机 ")); code != 0 {
				t.Fatalf("save groups: %d %s", code, msg)
			}
			type adminView struct {
				Groups []struct {
					ID    int64   `json:"id"`
					Name  string  `json:"name"`
					Nodes []int64 `json:"nodes"`
					Order []int64 `json:"order"`
				} `json:"groups"`
				DefaultGroup int64 `json:"defaultGroup"`
			}
			adminGet := func() adminView {
				t.Helper()
				code, msg, data := post("config/probe", nil)
				if code != 0 {
					t.Fatalf("admin get %d %s", code, msg)
				}
				raw, _ := json.Marshal(data)
				var v adminView
				_ = json.Unmarshal(raw, &v)
				return v
			}
			v := adminGet()
			if len(v.Groups) != 2 || v.DefaultGroup != v.Groups[1].ID || v.DefaultGroup <= 0 {
				t.Fatalf("admin view %+v", v)
			}
			if o := v.Groups[0].Order; len(o) != 2 || o[0] != pqs.ID || o[1] != nathan.ID {
				t.Fatalf("stored order %v", o)
			}
			// Unknown default group → refused, nothing written.
			if code, _ := save([]interface{}{grp(v.Groups[0].ID, "IEPL", []int64{echo.ID}, nil)}, str("不存在")); code == 0 {
				t.Fatal("unknown default group accepted")
			}
			if v2 := adminGet(); len(v2.Groups) != 2 || len(v2.Groups[0].Order) != 2 {
				t.Fatalf("refused save wrote: %+v", v2)
			}

			// Public snapshot.
			if code, _, _ := post("config/update", map[string]string{"login_monitor_link": "true"}); code != 0 {
				t.Fatal("switch on")
			}
			snapshot := func() (map[string]json.RawMessage, []byte) {
				t.Helper()
				req := httptest.NewRequest(http.MethodGet, "/api/v1/probe/snapshot", nil)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				if w.Code != http.StatusOK {
					t.Fatalf("snapshot %d %s", w.Code, w.Body.String())
				}
				var env struct {
					Data map[string]json.RawMessage `json:"data"`
				}
				_ = json.Unmarshal(w.Body.Bytes(), &env)
				return env.Data, w.Body.Bytes()
			}
			snap, body := snapshot()
			if string(snap["group_default"]) != "1" {
				t.Fatalf("group_default %s", snap["group_default"])
			}
			var nodes []map[string]json.RawMessage
			_ = json.Unmarshal(snap["nodes"], &nodes)
			pos := map[string]int{}
			for i, n := range nodes {
				var k string
				_ = json.Unmarshal(n["k"], &k)
				pos[k] = i
			}
			wantO := []int{pos[keyer.Key(pqs.ID)], pos[keyer.Key(nathan.ID)], pos[keyer.Key(echo.ID)]}
			wantGroups, _ := json.Marshal([]map[string]interface{}{{"name": "IEPL", "o": wantO}, {"name": "线路机"}})
			if string(snap["groups"]) != string(wantGroups) {
				t.Fatalf("groups %s want %s", snap["groups"], wantGroups)
			}
			for _, n := range nodes {
				var k string
				_ = json.Unmarshal(n["k"], &k)
				switch k {
				case keyer.Key(nathan.ID):
					if string(n["price"]) != "10000" || string(n["cur"]) != `"$"` || string(n["crown"]) != "true" || string(n["cycle"]) != `"year"` {
						t.Fatalf("nathan %s %s %s %s", n["price"], n["cur"], n["crown"], n["cycle"])
					}
				case keyer.Key(echo.ID):
					// Price + cycle published although 到期 is not set.
					if string(n["price"]) != "80000" || string(n["cur"]) != `"¥"` || n["crown"] != nil || string(n["cycle"]) != `"month"` || n["days"] != nil {
						t.Fatalf("echo %v", n)
					}
				case keyer.Key(pqs.ID):
					if n["price"] != nil || n["cur"] != nil || n["crown"] != nil || n["cycle"] != nil {
						t.Fatalf("pqs carries tags: %v", n)
					}
				}
			}
			for _, bad := range []string{"CNY", "USD", "priceCents", "priceCurrency", `"order"`, "defaultGroup", "192.0.2."} {
				if bytes.Contains(body, []byte(bad)) {
					t.Fatalf("snapshot leaks %q: %s", bad, body)
				}
			}

			// 节点 page group save (no order in its API) keeps the probe order;
			// removing a member drops it from the order too.
			code, msg, data := post("node/groups", map[string]interface{}{})
			if code != 0 {
				t.Fatalf("node groups: %d %s", code, msg)
			}
			raw, _ := json.Marshal(data)
			if strings.Contains(string(raw), `"order"`) {
				t.Fatalf("node page view carries the probe order: %s", raw)
			}
			if code, msg, _ := post("node/groups/save", map[string]interface{}{"groups": []map[string]interface{}{
				{"id": v.Groups[0].ID, "name": "IEPL", "nodes": []int64{echo.ID, pqs.ID}},
				{"id": v.Groups[1].ID, "name": "线路机", "nodes": []int64{nathan.ID, echo.ID}},
			}}); code != 0 {
				t.Fatalf("node page save: %d %s", code, msg)
			}
			v = adminGet()
			if o := v.Groups[0].Order; len(o) != 1 || o[0] != pqs.ID || v.DefaultGroup != v.Groups[1].ID {
				t.Fatalf("after node page save: %+v", v)
			}

			// Clear the default (全部) and delete the group → snapshot omits it.
			if code, msg := save([]interface{}{grp(v.Groups[0].ID, "IEPL", []int64{echo.ID, pqs.ID}, []int64{pqs.ID})}, str("")); code != 0 {
				t.Fatalf("clear default: %d %s", code, msg)
			}
			if snap, _ := snapshot(); snap["group_default"] != nil {
				t.Fatalf("group_default after clear: %s", snap["group_default"])
			}
			if v := adminGet(); v.DefaultGroup != 0 {
				t.Fatalf("defaultGroup after clear %d", v.DefaultGroup)
			}
		})
	}
}
