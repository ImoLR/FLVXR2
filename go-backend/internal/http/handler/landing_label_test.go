package handler

import (
	"strconv"
	"testing"

	"go-backend/internal/landingegress"
)

// Plan 139: server and node labels follow the 全局默认出站 (prod: 「直连-强制ipv4出站」),
// for admins and users, and fall back to 直连 when the server lacks IPv4.
func TestLandingLabelsFollowGlobalDefault(t *testing.T) {
	e, _ := layersEnv(t)
	o, err := e.r.SaveLandingOutbound(&landingegress.Outbound{Name: "直连-强制ipv4出站", Type: landingegress.TypeDirect, IPVersion: "force_ipv4"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.r.SaveLandingGlobal(&landingegress.Global{DefaultAction: "outbound:" + strconv.FormatInt(o.ID, 10)}); err != nil {
		t.Fatal(err)
	}
	check := func(want string, uid int64, role int) {
		t.Helper()
		out := layerCall(t, e.h, "/api/v1/landing/server/list", map[string]any{}, uid, role)
		list, _ := out.Data.([]any)
		if out.Code != 0 || len(list) != 1 || list[0].(map[string]any)["egressLabel"] != want {
			t.Fatalf("server label role %d: %+v", role, out)
		}
		out = layerCall(t, e.h, "/api/v1/landing/node/list", map[string]any{}, uid, role)
		nodes, _ := out.Data.([]any)
		if out.Code != 0 || len(nodes) == 0 {
			t.Fatalf("node list: %+v", out)
		}
		for _, n := range nodes {
			if n.(map[string]any)["egressLabel"] != want {
				t.Fatalf("node label role %d: %+v", role, n)
			}
		}
	}
	check("强制 IPv4", 1, 0)
	e.exec("INSERT INTO landing_server_user (landing_server_id, user_id) VALUES (1, 2)")
	check("强制 IPv4", 2, 1)
	out := layerCall(t, e.h, "/api/v1/landing/node/list", map[string]any{}, 1, 0)
	if name := out.Data.([]any)[0].(map[string]any)["effectiveRouteProfileName"]; name != "默认 · 强制 IPv4" {
		t.Fatalf("default profile name %v", name)
	}
	// An IPv6-only server cannot force IPv4: the plan falls back to direct, so does the label.
	e.exec("UPDATE node SET egress_detected = 'v6' WHERE id = 2")
	check("直连", 1, 0)
}

// Plan 333 (prod 11-28): global default 直连-强制ipv4 + forced 「放行谷歌/苹果」 to the
// same outbound (exempts them from 屏蔽大陆网站) is not a split → 「强制 IPv4」, not
// 「按规则分流」. A real split keeps the default name; only admins get egressRouted.
func TestLandingLabelIgnoresRuleToDefault(t *testing.T) {
	e, _ := layersEnv(t)
	o, err := e.r.SaveLandingOutbound(&landingegress.Outbound{Name: "直连-强制ipv4出站", Type: landingegress.TypeDirect, IPVersion: "force_ipv4"})
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := e.r.SaveLandingOutbound(&landingegress.Outbound{Name: "直连-强制ipv6出站", Type: landingegress.TypeDirect, IPVersion: "force_ipv6"})
	if err != nil {
		t.Fatal(err)
	}
	v4 := "outbound:" + strconv.FormatInt(o.ID, 10)
	allow := landingegress.Rule{ID: "g", Name: "放行谷歌/苹果", Enabled: true, Domains: []string{"geosite:google@cn", "geosite:apple@cn"}, Action: v4}
	block := landingegress.Rule{ID: "c", Name: "屏蔽大陆网站", Enabled: true, Domains: []string{"geosite:cn"}, Action: landingegress.ActionBlock}
	if _, err := e.r.SaveLandingGlobal(&landingegress.Global{DefaultAction: v4, Forced: []landingegress.Rule{allow, block}}); err != nil {
		t.Fatal(err)
	}
	e.exec("INSERT INTO landing_server_user (landing_server_id, user_id) VALUES (1, 2)")
	check := func(routed bool) {
		t.Helper()
		out := layerCall(t, e.h, "/api/v1/landing/server/list", map[string]any{}, 1, 0)
		list, _ := out.Data.([]any)
		if out.Code != 0 || len(list) != 1 {
			t.Fatalf("admin server list: %+v", out)
		}
		s := list[0].(map[string]any)
		egress, _ := s["egress"].(map[string]any)
		if s["egressLabel"] != "强制 IPv4" || s["egressRouted"] != routed || egress == nil || egress["label"] != "强制 IPv4" || egress["routed"] != routed {
			t.Fatalf("admin server label %v routed %v egress %v (want routed %v)", s["egressLabel"], s["egressRouted"], egress, routed)
		}
		out = layerCall(t, e.h, "/api/v1/landing/server/list", map[string]any{}, 2, 1)
		list, _ = out.Data.([]any)
		if out.Code != 0 || len(list) != 1 {
			t.Fatalf("user server list: %+v", out)
		}
		s = list[0].(map[string]any)
		if _, leak := s["egressRouted"]; leak || s["egressLabel"] != "强制 IPv4" {
			t.Fatalf("user server label %v routed key %v", s["egressLabel"], leak)
		}
		for _, uid := range []int64{1, 2} {
			out = layerCall(t, e.h, "/api/v1/landing/node/list", map[string]any{}, uid, map[int64]int{1: 0, 2: 1}[uid])
			for _, n := range out.Data.([]any) {
				if n.(map[string]any)["egressLabel"] != "强制 IPv4" {
					t.Fatalf("node label uid %d: %+v", uid, n)
				}
			}
		}
	}
	check(false)
	// A real split (part of the traffic to IPv6): label = the default outbound, routed for admins.
	split := landingegress.Rule{ID: "s", Name: "奈飞走 IPv6", Enabled: true, Domains: []string{"geosite:netflix"}, Action: "outbound:" + strconv.FormatInt(proxy.ID, 10)}
	if _, err := e.r.SaveLandingGlobal(&landingegress.Global{DefaultAction: v4, Forced: []landingegress.Rule{allow, block}, Default: []landingegress.Rule{split}}); err != nil {
		t.Fatal(err)
	}
	check(true)
}
