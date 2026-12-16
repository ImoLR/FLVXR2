package handler

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"go-backend/internal/landingcustom"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/tgbot"
)

// Plan 419: 我的状态 / bot /me 「流量」 — entry quotas, landing quotas and the
// user's own nodes (我的节点) per landing server, most used first; never
// another user's nodes; admins (no quota rows) get their nodes' sums.
func TestTGStatusTraffic(t *testing.T) {
	const gb = int64(1 << 30)
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			e := poolTestEnv(t, dialect)
			now := time.Now()
			e.addPoolUser(2)
			e.addPoolUser(3)
			for id, name := range map[int64]string{1: "沪台IPLC", 2: "马年", 3: "Dmit Nathan"} {
				e.exec(`INSERT INTO node(id, name, secret, server_ip, port, created_time, status) VALUES(?, ?, ?, '127.0.0.1', '1000-2000', ?, 1)`, id, name, fmt.Sprintf("s%d", id), e.now)
			}
			// Entries: tunnel 1 (entry node 1) and tunnel 2 (entry node 3) granted to user 2.
			e.addTunnel(1, 1, 1)
			e.addTunnel(2, 1, 1)
			e.addUserTunnel(10, 2, 1)
			e.addUserTunnel(11, 2, 2)
			e.exec("INSERT INTO chain_tunnel (tunnel_id,chain_type,node_id,inx) VALUES (1,'1',1,0),(2,'1',3,0)")
			caps := landingcustom.Share{ID: 7, Name: "shared", Status: "active", PortMin: 30000, PortMax: 30100, Protocols: []string{"ss2022"}, Hosts: landingcustom.Hosts{IPv4: "203.0.113.70"}}
			raw, _ := json.Marshal(caps)
			rows := []interface{}{
				&model.LandingServer{ID: 1, NodeID: 2, Source: "native", Name: "Boil Hinet 马年", PublicHost: "203.0.113.2", FlowType: 1, TrafficRatio: 1, Status: "active"},
				&model.LandingServer{ID: 2, Source: "shared", RemoteServerID: 7, Name: "Boil Hinet 158", PublicHost: "203.0.113.70", PortMin: 30000, PortMax: 30100, FlowType: 2, TrafficRatio: 1, Status: "active", SharedCaps: string(raw)},
				&model.LandingServer{ID: 3, Source: "shared", RemoteServerID: 8, Name: "unused", PublicHost: "203.0.113.71", PortMin: 30000, PortMax: 30100, FlowType: 2, TrafficRatio: 1, Status: "active", SharedCaps: string(raw)},
				&model.LandingServerUser{LandingServerID: 1, UserID: 2, CreatedTime: e.now},
				&model.LandingServerUser{LandingServerID: 2, UserID: 2, CreatedTime: e.now},
				&model.LandingServerUser{LandingServerID: 3, UserID: 2, CreatedTime: e.now},
				&model.LandingServerUser{LandingServerID: 2, UserID: 3, CreatedTime: e.now},
				// user 2: two nodes on 158 (b used more), one deleting (hidden), one on 马年 with its own limit
				&model.LandingNode{ID: 1, UserID: 2, LandingServerID: 2, Name: "usb2-a", Protocol: "ss2022", Port: 30001, InboundTag: "flvxl-1", Status: "active", BilledIn: 30 * gb, BilledOut: 50 * gb},
				&model.LandingNode{ID: 2, UserID: 2, LandingServerID: 2, Name: "usb2-b", Protocol: "ss2022", Port: 30002, InboundTag: "flvxl-2", Status: "active", BilledIn: 20 * gb, BilledOut: 100 * gb},
				&model.LandingNode{ID: 3, UserID: 2, LandingServerID: 2, Name: "gone", Protocol: "ss2022", Port: 30003, InboundTag: "flvxl-3", Status: "active", DeletePending: true, BilledIn: 500 * gb},
				&model.LandingNode{ID: 4, UserID: 2, LandingServerID: 1, Name: "usb2-<b>&", Protocol: "ss2022", Port: 30004, InboundTag: "flvxl-4", Status: "active", BilledOut: 5 * gb, TrafficLimitBytes: 10 * gb},
				// another user's node on the same server: never shown to user 2
				&model.LandingNode{ID: 5, UserID: 3, LandingServerID: 2, Name: "other-user", Protocol: "ss2022", Port: 30005, InboundTag: "flvxl-5", Status: "active", BilledIn: 999 * gb},
				// the admin's own node
				&model.LandingNode{ID: 6, UserID: 1, LandingServerID: 2, Name: "admin-node", Protocol: "ss2022", Port: 30006, InboundTag: "flvxl-6", Status: "active", BilledIn: 7 * gb},
			}
			for _, v := range rows {
				if err := e.r.DB().Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			period := repo.LandingPeriodKey(1, now)
			for _, q := range []model.UserServerQuota{
				{UserID: 2, ServerKind: "node", ServerRefID: 1, LimitBytes: 100 * gb, LimitOverride: true, UsedIn: 10 * gb, UsedOut: 2 * gb, PeriodKey: period},
				{UserID: 2, ServerKind: "node", ServerRefID: 3, LimitBytes: 100 * gb, LimitOverride: true, UsedIn: gb / 2, PeriodKey: period},
				{UserID: 2, ServerKind: "landing", ServerRefID: 2, LimitBytes: 1000 * gb, LimitOverride: true, UsedIn: 200 * gb, PeriodKey: period},
				// an elapsed period reads 0 (enforcement rule)
				{UserID: 2, ServerKind: "node", ServerRefID: 2, UsedIn: 77 * gb, PeriodKey: period - 1},
			} {
				if err := e.r.DB().Create(&q).Error; err != nil {
					t.Fatal(err)
				}
			}
			u, err := e.r.GetUserByID(2)
			if err != nil || u == nil {
				t.Fatal(err)
			}
			c, err := e.h.tgStatusCoreOf(u, now)
			if err != nil {
				t.Fatal(err)
			}
			tr := c.Traffic
			got := func(rows []tgTrafficRow) string {
				var parts []string
				for _, r := range rows {
					s := fmt.Sprintf("%s:%d %s %d/%d", r.Kind, r.RefID, r.Name, r.Used/(gb/10), r.Limit/gb)
					for _, n := range r.Nodes {
						s += fmt.Sprintf(" [%s %d/%d]", n.Name, n.Used/gb, n.Limit/gb)
					}
					parts = append(parts, s)
				}
				return strings.Join(parts, " | ")
			}
			if g := got(tr.Entries); g != "node:1 沪台IPLC 120/100 | node:3 Dmit Nathan 5/100" {
				t.Fatalf("entries %s", g)
			}
			if g := got(tr.Landings); g != "landing:2 Boil Hinet 158 2000/1000 [usb2-b 120/0] [usb2-a 80/0] | node:2 Boil Hinet 马年 0/0 [usb2-<b>& 5/10]" {
				t.Fatalf("landings %s", g)
			}
			if tr.NodeCount != 3 || tr.HiddenLandings != 1 || tr.HiddenEntries != 0 || tr.NextReset == "" {
				t.Fatalf("counts %+v", tr)
			}
			if c.Landings.Total != 4 { // the 落地 page counts the deleting node too
				t.Fatalf("landing count %+v", c.Landings)
			}
			raw, _ = json.Marshal(tr)
			if strings.Contains(string(raw), "other-user") || strings.Contains(string(raw), "admin-node") || strings.Contains(string(raw), "gone") {
				t.Fatalf("foreign / deleting node leaked: %s", raw)
			}

			// /me uses the same builder: same rows, escaped names, same order.
			s := tgSummaryOf(c)
			if len(s.Entries) != 2 || len(s.LandingServers) != 2 || s.LandingServers[0].Nodes[0].Name != "usb2-b" {
				t.Fatalf("summary %+v", s)
			}
			me := tgbot.MeText(s, now)
			for _, want := range []string{"🚪 <b>入口服务器</b> · 2 台", "沪台IPLC · <b>12.00</b> / 100 GB\n", "🖥 <b>Boil Hinet 158</b> · <b>200.00</b> / 1000 GB",
				"├ usb2-b · 120.00 GB", "└ usb2-a · 80.00 GB", "└ usb2-&lt;b&gt;&amp; · 5.00 / 10 GB"} {
				if !strings.Contains(me, want) {
					t.Fatalf("/me missing %q:\n%s", want, me)
				}
			}
			if strings.Contains(me, "剩") { // round 2: no 「剩 …」 per row
				t.Fatalf("/me still has 剩:\n%s", me)
			}
			if strings.Contains(me, "other-user") || strings.Contains(me, "<b>&") {
				t.Fatalf("/me leaked or unescaped:\n%s", me)
			}

			// The admin: no quota rows, only his own node, 不限.
			a, _ := e.r.GetUserByID(1)
			ca, err := e.h.tgStatusCoreOf(a, now)
			if err != nil {
				t.Fatal(err)
			}
			if g := got(ca.Traffic.Entries) + " || " + got(ca.Traffic.Landings); g != " || landing:2 Boil Hinet 158 70/0 [admin-node 7/0]" {
				t.Fatalf("admin traffic %s", g)
			}
		})
	}
}
