package handler

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"go-backend/internal/landingcustom"
	"go-backend/internal/landingegress"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 419 round 4b: 「我的节点」 on 「线路状态」 — every landing node of the
// caller (an admin: his own; never somebody else's, never a chain-only
// exit), status + one plain reason from the panel's own data, 「仅中转」 from
// the real 禁止大陆直连 rule (any layer), usage from the 落地 monitor,
// 本期流量 as 我的状态; their servers join the 服务器 cards; no address, raw
// sync error or TIME_WAIT in the answer. Also: a user without lines still
// gets his nodes.
func TestTGLinesMyNodes(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			e := poolTestEnv(t, dialect)
			now := time.Now()
			nowMs := now.UnixMilli()
			e.addPoolUser(2)
			e.addPoolUser(3)
			for _, n := range []struct {
				id     int64
				name   string
				status int
			}{{2, "马年", 1}, {6, "Dmit T1", 0}, {7, "AWS HK", 1}, {8, "线路机出口", 1}} {
				e.exec(`INSERT INTO node(id, name, secret, server_ip, port, created_time, status) VALUES(?, ?, ?, '192.0.2.99', '1000-2000', ?, ?)`, n.id, n.name, fmt.Sprintf("s%d", n.id), e.now, n.status)
			}
			e.exec("UPDATE node SET landing_conn_mode = 1 WHERE id = 2")
			share := func(id int64, core string) string {
				raw, _ := json.Marshal(landingcustom.Share{ID: id, Name: "shared", Status: "active", PortMin: 30000, PortMax: 30100, Protocols: []string{"ss2022", "vless_reality_vision"},
					Hosts: landingcustom.Hosts{IPv4: "203.0.113.70"}, Core: landingcustom.Core{State: core}})
				return string(raw)
			}
			profile := model.LandingRouteProfile{ID: 5, Name: "屏蔽大陆", DefaultAction: "direct", CreatedTime: nowMs, UpdatedTime: nowMs,
				Rules: `[{"id":"p1","name":"大陆","enabled":true,"sourceIps":["geoip:cn"],"action":"block"}]`}
			for _, v := range []interface{}{
				&profile,
				&model.LandingServer{ID: 1, NodeID: 2, Source: "native", Name: "Boil Hinet 马年", PublicHost: "203.0.113.2", FlowType: 1, TrafficRatio: 1, Status: "active"},
				&model.LandingServer{ID: 2, Source: "shared", RemoteServerID: 7, Name: "Boil Hinet 158", PublicHost: "203.0.113.70", PortMin: 30000, PortMax: 30100, FlowType: 2, TrafficRatio: 1, Status: "active", SharedCaps: share(7, "running"), SharedCollectedAt: nowMs, SharedLastSyncAt: nowMs},
				&model.LandingServer{ID: 3, NodeID: 6, Source: "native", Name: "Dmit T1", PublicHost: "203.0.113.6", FlowType: 1, TrafficRatio: 1, Status: "active"},
				&model.LandingServer{ID: 4, Source: "shared", RemoteServerID: 8, Name: "Hinet 158 B", PublicHost: "203.0.113.71", PortMin: 30000, PortMax: 30100, FlowType: 2, TrafficRatio: 1, Status: "active", SharedCaps: share(8, "error"), SharedCollectedAt: nowMs, SharedLastSyncAt: nowMs},
				&model.LandingServer{ID: 5, Source: "shared", RemoteServerID: 9, Name: "Hinet 158 C", PublicHost: "203.0.113.72", PortMin: 30000, PortMax: 30100, FlowType: 2, TrafficRatio: 1, Status: "active", SharedCaps: share(9, "running"), SharedCollectedAt: nowMs, SharedLastSyncAt: nowMs, SharedSyncError: "dial tcp 198.51.100.77:9443: connection refused"},
				&model.LandingServer{ID: 6, NodeID: 7, Source: "native", Name: "AWS HK", PublicHost: "203.0.113.7", FlowType: 1, TrafficRatio: 1, Status: "active", RouteProfileID: 5},
				&model.LandingServer{ID: 7, NodeID: 8, Source: "native", Name: "chain exit", PublicHost: "203.0.113.8", FlowType: 1, TrafficRatio: 1, Status: "active", ChainOnly: true},
			} {
				if err := e.r.DB().Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			grants := []model.LandingServerUser{{LandingServerID: 1, UserID: 3, CreatedTime: e.now}}
			for _, sid := range []int64{1, 2, 3, 4, 5, 6} {
				grants = append(grants, model.LandingServerUser{LandingServerID: sid, UserID: 2, CreatedTime: e.now})
			}
			if err := e.r.DB().Create(&grants).Error; err != nil {
				t.Fatal(err)
			}
			gb := int64(1 << 30)
			type nd struct {
				id      int64
				uid     int64
				server  int64
				name    string
				proto   string
				status  string
				remote  string
				syncErr string
				del     bool
				in, out int64
				limit   int64
				inbound int
				rules   string
			}
			for i, n := range []nd{
				{id: 11, uid: 2, server: 2, name: "ss 禁直连", proto: "ss2022", status: "active", remote: "active", in: 1 * gb, out: 2 * gb},
				{id: 12, uid: 2, server: 1, name: "vless 马年", proto: "vless_reality_vision", status: "active", in: 40 * gb, out: 60 * gb, limit: 200 * gb, inbound: 7},
				{id: 13, uid: 2, server: 1, name: "停用的", proto: "vless_reality_vision", status: "disabled"},
				{id: 14, uid: 2, server: 1, name: "用完的", proto: "ss2022", status: "paused_quota", in: 5 * gb, out: 5 * gb, limit: 10 * gb},
				{id: 15, uid: 2, server: 1, name: "额度", proto: "ss2022", status: "paused_server_quota"},
				{id: 16, uid: 2, server: 1, name: "到期", proto: "ss2022", status: "paused_expired"},
				{id: 17, uid: 2, server: 1, name: "删除中", proto: "ss2022", status: "disabled", del: true},
				{id: 18, uid: 2, server: 3, name: "离线机", proto: "vless_reality_vision", status: "active"},
				{id: 19, uid: 2, server: 4, name: "核心坏", proto: "ss2022", status: "active", remote: "active"},
				{id: 20, uid: 2, server: 5, name: "同步坏", proto: "ss2022", status: "active", remote: "active"},
				{id: 21, uid: 2, server: 1, name: "端口占用", proto: "ss2022", status: "active", syncErr: "port 30021 busy on 203.0.113.2"},
				{id: 22, uid: 2, server: 2, name: "等确认", proto: "vless_reality_vision", status: "active", remote: ""},
				{id: 23, uid: 2, server: 6, name: "方案屏蔽", proto: "vless_reality_vision", status: "active"},
				{id: 24, uid: 2, server: 1, name: "自己规则", proto: "anytls", status: "active",
					rules: `[{"id":"n1","name":"禁大陆","enabled":true,"sourceIps":["geoip:cn"],"action":"block"}]`},
				{id: 31, uid: 3, server: 1, name: "other-user-node", proto: "ss2022", status: "active"},
				{id: 41, uid: 1, server: 1, name: "admin own", proto: "ss2022", status: "active"},
				{id: 42, uid: 1, server: 7, name: "admin chain exit", proto: "ss2022", status: "active"},
			} {
				rules, count := "[]", 0
				if n.rules != "" {
					rules, count = n.rules, 1
				}
				ln := model.LandingNode{ID: n.id, UserID: n.uid, LandingServerID: n.server, Name: n.name, Protocol: n.proto, Port: 30000 + i, InboundTag: fmt.Sprintf("flvxl-%d", n.id),
					Status: n.status, RemoteState: n.remote, SyncError: n.syncErr, DeletePending: n.del, BilledIn: n.in, BilledOut: n.out, TrafficLimitBytes: n.limit,
					InboundConnections: n.inbound, Connections: n.inbound*3 + 40, RouteRules: rules, RouteRuleCount: count, CreatedTime: nowMs, UpdatedTime: nowMs}
				if err := e.r.DB().Create(&ln).Error; err != nil {
					t.Fatal(err)
				}
			}
			// 全局·强制: plan 149 「禁止大陆直连」 (SS only) + a disabled all-protocol copy.
			if _, err := e.r.SaveLandingGlobal(&landingegress.Global{DefaultAction: landingegress.ActionDirect, Default: []landingegress.Rule{},
				Forced: []landingegress.Rule{
					{ID: "g1", Name: "禁止大陆直连", Enabled: true, SourceIPs: []string{"geoip:cn"}, InboundProtocols: []string{"ss2022"}, Action: landingegress.ActionBlock},
					{ID: "g2", Name: "关着的", Enabled: false, SourceIPs: []string{"geoip:cn"}, Action: landingegress.ActionBlock},
				}}); err != nil {
				t.Fatal(err)
			}
			// The 落地 monitor's live numbers: 2 online IPs + rates on node 12.
			tr := e.h.landingRateTracker()
			tr.observe([]repo.LandingCounter{onlineIPCounter(nativeCounter(12, 1, 0, 0, 7), 2)}, nowMs-5000)
			tr.observe([]repo.LandingCounter{onlineIPCounter(nativeCounter(12, 1, 50_000, 100_000, 7), 2)}, nowMs)
			// Node 11 (shared, online): sample without traffic → 未使用.
			tr.observe([]repo.LandingCounter{onlineIPCounter(sharedCounter(11, nowMs, 0, 0, 0), 0)}, nowMs)

			u, _ := e.r.GetUserByID(2)
			v, err := e.h.tgLinesOf(u, now)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(v)
			js := string(raw)
			for _, bad := range []string{"other-user-node", "admin own", "chain exit", "203.0.113", "198.51.100", "192.0.2.99", "busy", "refused", "secret",
				"timeWait", "syncError", "nodeId", "userId", "inboundTag", "tcp"} {
				if strings.Contains(js, bad) {
					t.Fatalf("leaked %q: %s", bad, js)
				}
			}
			if len(v.Lines) != 0 {
				t.Fatalf("lines %s", js)
			}
			got := []string{}
			for _, n := range v.Nodes {
				p := fmt.Sprintf("%d %s [%s] %s/%s @%s", n.ID, n.Name, n.Protocol, n.Status, n.Reason, v.Servers[n.Server].Name)
				if n.RelayOnly {
					p += " 仅中转"
				}
				got = append(got, p)
			}
			want := []string{
				"12 vless 马年 [VLESS Reality] ok/ @Boil Hinet 马年",
				"13 停用的 [VLESS Reality] paused/已停用 @Boil Hinet 马年",
				"14 用完的 [SS2022] down/流量用完 @Boil Hinet 马年 仅中转",
				"15 额度 [SS2022] down/服务器额度用完 @Boil Hinet 马年 仅中转",
				"16 到期 [SS2022] down/已到期 @Boil Hinet 马年 仅中转",
				"17 删除中 [SS2022] paused/删除中 @Boil Hinet 马年 仅中转",
				"21 端口占用 [SS2022] down/同步失败 @Boil Hinet 马年 仅中转",
				"24 自己规则 [AnyTLS] ok/ @Boil Hinet 马年 仅中转",
				"11 ss 禁直连 [SS2022] ok/ @Boil Hinet 158 仅中转",
				"22 等确认 [VLESS Reality] warn/同步中 @Boil Hinet 158",
				"18 离线机 [VLESS Reality] down/服务器离线 @Dmit T1",
				"19 核心坏 [SS2022] down/核心异常 @Hinet 158 B 仅中转",
				"20 同步坏 [SS2022] down/同步失败 @Hinet 158 C 仅中转",
				"23 方案屏蔽 [VLESS Reality] ok/ @AWS HK 仅中转",
			}
			if g := strings.Join(got, "\n"); g != strings.Join(want, "\n") {
				t.Fatalf("nodes\n%s\nwant\n%s", g, strings.Join(want, "\n"))
			}
			by := map[int64]tgMyNode{}
			for _, n := range v.Nodes {
				by[n.ID] = n
			}
			// Usage: 7 client connections + 2 IPs + 30 KB/s (in use); node 11 known zeros (未使用);
			// offline server → no numbers.
			if n := by[12]; !n.InUse || n.Conns == nil || *n.Conns != 7 || n.OnlineIPs == nil || *n.OnlineIPs != 2 || n.Rate == nil || *n.Rate != 30000 {
				t.Fatalf("usage 12 %+v", n)
			}
			if n := by[11]; n.InUse || n.OnlineIPs == nil || *n.OnlineIPs != 0 {
				t.Fatalf("usage 11 %+v", n)
			}
			if n := by[18]; n.InUse || n.Conns != nil || n.OnlineIPs != nil || n.Rate != nil {
				t.Fatalf("offline usage 18 %+v", n)
			}
			// 本期流量 = billed in + out / the node's limit (as 我的状态).
			if n := by[12]; n.Used != 100*gb || n.Limit != 200*gb {
				t.Fatalf("quota 12 %+v", n)
			}
			if n := by[14]; n.Used != 10*gb || n.Limit != 10*gb {
				t.Fatalf("quota 14 %+v", n)
			}
			// Servers: each once, landing role, online from the panel's state.
			srv := []string{}
			for _, s := range v.Servers {
				srv = append(srv, fmt.Sprintf("%s %s %v", s.Role, s.Name, s.Online))
			}
			if g := strings.Join(srv, " | "); g != "landing Boil Hinet 马年 true | landing Boil Hinet 158 true | landing Dmit T1 false | landing Hinet 158 B false | landing Hinet 158 C false | landing AWS HK true" {
				t.Fatalf("servers %s", g)
			}

			// The admin: his own node only (no chain-only exit, nobody else's).
			a, _ := e.r.GetUserByID(1)
			va, err := e.h.tgLinesOf(a, now)
			if err != nil {
				t.Fatal(err)
			}
			if len(va.Nodes) != 1 || va.Nodes[0].Name != "admin own" || len(va.Servers) != 1 {
				t.Fatalf("admin %+v", va)
			}
			// Another user: his own node only.
			o, _ := e.r.GetUserByID(3)
			vo, err := e.h.tgLinesOf(o, now)
			if err != nil {
				t.Fatal(err)
			}
			if len(vo.Nodes) != 1 || vo.Nodes[0].Name != "other-user-node" {
				t.Fatalf("other %+v", vo)
			}
			// A user with neither lines nor nodes: nothing (the snapshot is skipped).
			e.addPoolUser(5)
			e.exec("INSERT INTO landing_server_user (landing_server_id, user_id, created_time) VALUES (1, 5, ?)", e.now)
			n, _ := e.r.GetUserByID(5)
			if vn, err := e.h.tgLinesOf(n, now); err != nil || len(vn.Nodes) != 0 || len(vn.Lines) != 0 || len(vn.Servers) != 0 {
				t.Fatalf("empty %+v %v", vn, err)
			}
		})
	}
}

// One state + one plain reason per node, from existing data only.
func TestTGNodeStatus(t *testing.T) {
	on := landingMonitorServerView{Status: "active", Online: true, Source: "native"}
	cases := []struct {
		view landingMonitorServerView
		seen bool
		node landingMonitorNodeView
		want string
	}{
		{on, true, landingMonitorNodeView{Status: "active"}, "ok/"},
		{on, true, landingMonitorNodeView{Status: "pending"}, "warn/同步中"},
		{on, true, landingMonitorNodeView{Status: "error"}, "down/节点异常"},
		{on, true, landingMonitorNodeView{Status: "error", SyncError: "x"}, "down/同步失败"},
		{on, true, landingMonitorNodeView{Status: "disabled"}, "paused/已停用"},
		{on, true, landingMonitorNodeView{Status: "active", DeletePending: true}, "paused/删除中"},
		{on, true, landingMonitorNodeView{Status: "paused_quota"}, "down/流量用完"},
		{on, true, landingMonitorNodeView{Status: "paused_server_quota"}, "down/服务器额度用完"},
		{on, true, landingMonitorNodeView{Status: "paused_expired"}, "down/已到期"},
		{on, false, landingMonitorNodeView{Status: "active"}, "unknown/状态未知"},
		{landingMonitorServerView{Status: "disabled", Online: true}, true, landingMonitorNodeView{Status: "active"}, "paused/服务器已停用"},
		{landingMonitorServerView{Status: "active", Source: "native"}, true, landingMonitorNodeView{Status: "active"}, "down/服务器离线"},
		{landingMonitorServerView{Status: "active", Source: "shared", CoreState: "error"}, true, landingMonitorNodeView{Status: "active"}, "down/核心异常"},
		{landingMonitorServerView{Status: "active", Source: "shared", CoreState: "running", SyncError: "x"}, true, landingMonitorNodeView{Status: "active"}, "down/同步失败"},
		{landingMonitorServerView{Status: "active", Source: "shared", CoreState: "running"}, true, landingMonitorNodeView{Status: "active"}, "down/服务器离线"},
		// The node's own stop wins over the server.
		{landingMonitorServerView{Status: "active", Source: "native"}, true, landingMonitorNodeView{Status: "disabled"}, "paused/已停用"},
	}
	for i, c := range cases {
		st, why := tgNodeStatus(c.view, c.seen, c.node)
		if g := st + "/" + why; g != c.want {
			t.Fatalf("case %d: %s, want %s", i, g, c.want)
		}
	}
}
