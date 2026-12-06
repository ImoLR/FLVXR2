package handler

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// Plan 405 「入口：IPv4 / IPv6」: a server whose node has no IPv6 shows no new
// key anywhere; with IPv6 the create choice appears, an IPv6 node links on
// the IPv6 address, and once the node loses IPv6 the admin gets ⚠ counts.
func TestLandingIPv6EntryViews(t *testing.T) {
	e := newFlowTestEnv(t)
	e.addUser(2)
	seedHandlerLanding(t, e, 2, 2, 1)
	e.exec("UPDATE node SET landing_capable=?, landing_egress=1 WHERE id=2", true)
	egressAgent(t, e, true)
	if err := e.r.DB().Create(&model.LandingServerUser{LandingServerID: 1, UserID: 2, CreatedTime: 1}).Error; err != nil {
		t.Fatal(err)
	}
	servers := func(uid int64, role int) map[string]any {
		t.Helper()
		out := layerCall(t, e.h, "/api/v1/landing/server/list", map[string]any{}, uid, role)
		raw, _ := json.Marshal(out.Data)
		var list []map[string]any
		if err := json.Unmarshal(raw, &list); err != nil || len(list) != 1 {
			t.Fatalf("servers: %s", raw)
		}
		return list[0]
	}
	nodes := func(uid int64, role int) map[float64]map[string]any {
		t.Helper()
		out := layerCall(t, e.h, "/api/v1/landing/node/list", map[string]any{}, uid, role)
		raw, _ := json.Marshal(out.Data)
		var list []map[string]any
		_ = json.Unmarshal(raw, &list)
		m := map[float64]map[string]any{}
		for _, v := range list {
			m[v["id"].(float64)] = v
		}
		return m
	}
	rawOf := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	keys := []string{"ipv6Entry", "ipv6Nodes", "ipv6Lost", "entryFamily", "ipv6EntryLost"}
	noKeys := func(what string, v any) {
		t.Helper()
		raw := rawOf(v)
		for _, k := range keys {
			if strings.Contains(raw, `"`+k+`"`) {
				t.Fatalf("%s has %s: %s", what, k, raw)
			}
		}
	}

	// No IPv6 on the node: nothing new, IPv6 refused.
	noKeys("admin server", servers(1, 0))
	noKeys("user server", servers(2, 1))
	noKeys("admin nodes", nodes(1, 0))
	create := func(sub string, role int, body string) (map[string]any, string) {
		t.Helper()
		out := layerCall(t, e.h, "/api/v1/landing/node/create", json.RawMessage(body), mustInt(sub), role)
		if out.Code != 0 {
			return nil, out.Msg
		}
		return dataMap(t, out), ""
	}
	if _, msg := create("2", 1, `{"landingServerId":1,"name":"v6","protocol":"ss2022","entryFamily":"v6"}`); !strings.Contains(msg, "IPv6") {
		t.Fatalf("v6 without IPv6: %q", msg)
	}
	v4, msg := create("2", 1, `{"landingServerId":1,"name":"v4","protocol":"ss2022"}`)
	if msg != "" {
		t.Fatal(msg)
	}
	noKeys("v4 create view", v4)

	// The node gets IPv6: the choice appears (admin + user), IPv4 nodes unchanged.
	e.exec("UPDATE node SET server_ip_v6 = '2001:db8::2' WHERE id = 2")
	if got := rawOf(servers(1, 0)["ipv6Entry"]); got != `{"host":"2001:db8::2"}` {
		t.Fatalf("admin ipv6Entry %s", got)
	}
	if got := rawOf(servers(2, 1)["ipv6Entry"]); got != `{"host":"2001:db8::2"}` {
		t.Fatalf("user ipv6Entry %s", got)
	}
	noKeys("v4 nodes on a v6 server", nodes(1, 0))
	n6, msg := create("2", 1, `{"landingServerId":1,"name":"v6","protocol":"vless_reality_vision","entryFamily":"v6"}`)
	if msg != "" || n6["entryFamily"] != "v6" {
		t.Fatalf("v6 create %v %q", n6, msg)
	}
	id := n6["id"].(float64)
	links := layerCall(t, e.h, "/api/v1/landing/node/links", map[string]any{"id": id}, 2, 1)
	var ls []map[string]any
	raw, _ := json.Marshal(links.Data)
	_ = json.Unmarshal(raw, &ls)
	if len(ls) == 0 {
		t.Fatalf("links %s", raw)
	}
	u, _ := url.Parse(ls[0]["url"].(string))
	if u.Host != "[2001:db8::2]:"+strconv.Itoa(int(n6["port"].(float64))) || rawOf(ls[0]["entryLabel"]) != `{"ipv6":true}` {
		t.Fatalf("v6 link %s", raw)
	}
	if s := servers(1, 0); s["ipv6Nodes"] != float64(1) || s["ipv6Lost"] != nil {
		t.Fatalf("admin counts %v %v", s["ipv6Nodes"], s["ipv6Lost"])
	}
	if s := servers(2, 1); s["ipv6Nodes"] != nil {
		t.Fatal("user sees admin counts")
	}

	// IPv6 gone: IPv4 link, admin ⚠ (server count + node flag), users no flag.
	e.exec("UPDATE node SET server_ip_v6 = NULL WHERE id = 2")
	if s := servers(1, 0); s["ipv6Lost"] != float64(1) || s["ipv6Entry"] != nil {
		t.Fatalf("lost counts %v %v", s["ipv6Lost"], s["ipv6Entry"])
	}
	if v := nodes(1, 0)[id]; v["ipv6EntryLost"] != true || v["entryFamily"] != "v6" {
		t.Fatalf("admin node %v", v)
	}
	if v := nodes(2, 1)[id]; v["ipv6EntryLost"] != nil || v["entryFamily"] != "v6" {
		t.Fatalf("user node %v", v)
	}

	// A hostname typed into the IPv6 field that also has an A record: ⚠.
	var lookups atomic.Int32
	old := landingV6ALookup
	landingV6ALookup = func(context.Context, string) bool { lookups.Add(1); return true }
	t.Cleanup(func() { landingV6ALookup = old })
	e.exec("UPDATE node SET server_ip_v6 = 'both.example.test' WHERE id = 2")
	deadline := time.Now().Add(3 * time.Second)
	for {
		entry, _ := servers(1, 0)["ipv6Entry"].(map[string]any)
		if entry["hasA"] == true && entry["host"] == "both.example.test" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("hasA never set: %v (lookups %d)", entry, lookups.Load())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := rawOf(servers(2, 1)["ipv6Entry"]); got != `{"host":"both.example.test"}` {
		t.Fatalf("user sees hasA: %s", got)
	}
}

func mustInt(s string) int64 { v, _ := strconv.ParseInt(s, 10, 64); return v }
