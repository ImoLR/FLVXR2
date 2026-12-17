package handler

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"go-backend/internal/landingcustom"
	"go-backend/internal/probe"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

type tglineNodeAlias = repo.TGLineNode

// Plan 419 r3: 「线路状态」 — only the caller's own lines, chains entry →
// relays / exits → 落地 (panel landing node or 「自有落地 host:port」), hop
// state from the node table, link ms from the panel's latency rounds, the
// entry / landing servers with the agents' latest numbers; no address of a
// panel server ever (only the user's own target).
func TestTGLines(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			e := poolTestEnv(t, dialect)
			now := time.Now()
			e.addPoolUser(2)
			e.addPoolUser(3)
			for _, n := range []struct {
				id     int64
				name   string
				status int
			}{{1, "沪台IPLC", 1}, {2, "马年", 1}, {3, "Dmit Nathan", 1}, {4, "AWS HK", 1}, {5, "Datawave HK 2", 0}} {
				e.exec(`INSERT INTO node(id, name, secret, server_ip, port, created_time, status) VALUES(?, ?, ?, '192.0.2.99', '1000-2000', ?, ?)`, n.id, n.name, fmt.Sprintf("s%d", n.id), e.now, n.status)
			}
			e.addTunnel(1, 1, 1) // type 1: 沪台IPLC → target
			e.addTunnel(2, 1, 1)
			e.exec("UPDATE tunnel SET type = 2 WHERE id = 2") // type 2: Dmit Nathan → exits AWS HK / Datawave HK 2
			e.exec("INSERT INTO chain_tunnel (tunnel_id,chain_type,node_id,inx) VALUES (1,'1',1,0),(2,'1',3,0),(2,'3',4,1),(2,'3',5,2)")
			caps := landingcustom.Share{ID: 7, Name: "shared", Status: "active", PortMin: 30000, PortMax: 30100, Protocols: []string{"ss2022"},
				Hosts: landingcustom.Hosts{IPv4: "203.0.113.70"}, Core: landingcustom.Core{State: "running"}}
			raw, _ := json.Marshal(caps)
			for _, v := range []interface{}{
				&model.LandingServer{ID: 1, NodeID: 2, Source: "native", Name: "Boil Hinet 马年", PublicHost: "203.0.113.2", FlowType: 1, TrafficRatio: 1, Status: "active"},
				&model.LandingServer{ID: 2, Source: "shared", RemoteServerID: 7, Name: "Boil Hinet 158", PublicHost: "203.0.113.70", PortMin: 30000, PortMax: 30100, FlowType: 2, TrafficRatio: 1, Status: "active", SharedCaps: string(raw), SharedCollectedAt: e.now, SharedLastSyncAt: e.now},
				&model.LandingServerUser{LandingServerID: 1, UserID: 2, CreatedTime: e.now},
				&model.LandingServerUser{LandingServerID: 2, UserID: 2, CreatedTime: e.now},
				&model.LandingNode{ID: 1, UserID: 2, LandingServerID: 2, Name: "vless 直连", Protocol: "ss2022", Port: 30001, InboundTag: "flvxl-1", Status: "active", RemoteState: "active"},
				&model.LandingNode{ID: 4, UserID: 2, LandingServerID: 1, Name: "ss 马年", Protocol: "ss2022", Port: 30004, InboundTag: "flvxl-4", Status: "active"},
			} {
				if err := e.r.DB().Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			fwd := func(id, uid, tunnel int64, name, remote string, status int, landing int64, mode string, inx int) {
				e.exec(`INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx, landing_node_id, mode)
					VALUES(?, ?, 'u', ?, ?, ?, 'fifo', 0, 0, ?, ?, ?, ?, ?, ?)`, id, uid, name, tunnel, remote, e.now, e.now, status, inx, landing, mode)
			}
			fwd(101, 2, 1, "沪台线", "203.0.113.70:30001", 1, 1, "gost", 0)
			fwd(102, 2, 2, "Dmit线", "203.0.113.2:30004", 1, 4, "gost", 1)
			fwd(103, 2, 1, "自有<b>&", "198.51.100.9:443", 1, 0, "gost", 2)
			fwd(104, 2, 1, "暂停线", "198.51.100.10:443", 0, 0, "gost", 3)
			fwd(105, 2, 1, "wg-hidden", "198.51.100.11:443", 1, 0, "wg_path", 4)
			fwd(201, 3, 1, "other-user-line", "198.51.100.12:443", 1, 0, "gost", 0)
			e.exec("INSERT INTO forward_port (forward_id, node_id, port) VALUES (101,1,40001),(102,3,40002),(103,1,40003),(104,1,40004),(201,1,40005)")

			nowMs := now.UnixMilli()
			e.h.probeObserve(1, probe.Sample{At: nowMs, CPU: 12.54, Mem: 40, NetIn: 1_000_000, NetOut: 2_000_000})
			e.h.probeObserve(2, probe.Sample{At: nowMs, CPU: 5, Mem: 20, NetIn: 10, NetOut: 20})
			e.h.probeObserve(3, probe.Sample{At: nowMs - 10*60*1000, CPU: 99}) // stale
			e.h.probeInit().latency.Record([]probe.Edge{{From: 3, To: 4, MS: 30.4, OK: true}, {From: 3, To: 5, OK: false}, {From: 4, To: 2, MS: 18, OK: true}}, now)

			u, _ := e.r.GetUserByID(2)
			v, err := e.h.tgLinesOf(u, now)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ = json.Marshal(v)
			js := string(raw)
			for _, bad := range []string{"other-user-line", "wg-hidden", "203.0.113.70", "203.0.113.2", "192.0.2.99", "secret", "nodeId"} {
				if strings.Contains(js, bad) {
					t.Fatalf("leaked %q: %s", bad, js)
				}
			}
			if len(v.Lines) != 4 || v.RefreshMs != 5000 {
				t.Fatalf("lines %s", js)
			}
			chain := func(l tgLine) string {
				parts := []string{}
				for i, h := range l.Hops {
					p := fmt.Sprintf("%s:%s[%s]", h.Role, h.Name, h.Status)
					if h.Sub != "" {
						p += "(" + h.Sub + ")"
					}
					if i < len(l.Links) {
						p += " -" + l.Links[i].Status
						if l.Links[i].MS != nil {
							p += fmt.Sprintf(" %.1f", *l.Links[i].MS)
						}
						p += "->"
					}
					parts = append(parts, p)
				}
				return strings.Join(parts, " ")
			}
			// 沪台线: type 1, shared landing online, last link unknown (no data).
			if g := chain(v.Lines[0]); g != "entry:沪台IPLC[ok] -unknown-> landing:Boil Hinet 158[ok](vless 直连)" || v.Lines[0].Status != tgOK || v.Lines[0].MS != nil || v.Lines[0].Note != "" {
				t.Fatalf("line 101 %s %+v", g, v.Lines[0])
			}
			// Dmit线: entry → exits (one offline: 🟡) → native landing; links from the latency book.
			if g := chain(v.Lines[1]); g != "entry:Dmit Nathan[ok] -ok 30.4-> relay:AWS HK / Datawave HK 2[warn] -ok 18.0-> landing:Boil Hinet 马年[ok](ss 马年)" {
				t.Fatalf("line 102 %s", g)
			}
			if l := v.Lines[1]; l.Status != tgWarn || l.Note != "中转 Datawave HK 2 离线，其余正常" || l.MS == nil || *l.MS != 48.4 {
				t.Fatalf("line 102 state %+v", l)
			}
			// 自有: the user's own target, unknown until 诊断.
			if g := chain(v.Lines[2]); g != "entry:沪台IPLC[ok] -unknown-> landing:自有落地 198.51.100.9:443[unknown]" || v.Lines[2].Name != "自有<b>&" || v.Lines[2].Hops[1].Kind != "own" {
				t.Fatalf("line 103 %s", g)
			}
			if l := v.Lines[3]; l.Status != tgPaused || l.Diag || l.State != "paused" {
				t.Fatalf("paused %+v", l)
			}
			// Servers: entries (fresh numbers / stale = none) + landing servers (no relays).
			srv := []string{}
			for _, s := range v.Servers {
				p := fmt.Sprintf("%s %s online=%v", s.Role, s.Name, s.Online)
				if s.CPU != nil {
					p += fmt.Sprintf(" cpu=%.1f mem=%.0f rx=%.0f tx=%.0f", *s.CPU, *s.Mem, *s.Rx, *s.Tx)
				}
				srv = append(srv, p)
			}
			if g := strings.Join(srv, " | "); g != "entry 沪台IPLC online=true cpu=12.5 mem=40 rx=1000000 tx=2000000 | landing Boil Hinet 158 online=true | entry Dmit Nathan online=true | landing Boil Hinet 马年 online=true cpu=5.0 mem=20 rx=10 tx=20" {
				t.Fatalf("servers %s", g)
			}
			if v.Lines[0].Hops[1].Server != 1 || v.Lines[1].Hops[2].Server != 3 || v.Lines[2].Hops[1].Server != -1 {
				t.Fatalf("server refs %s", js)
			}

			// Round 4: 连接 X / 上限 = the 监控 整机 numbers (memory only): none
			// without a report; a native node from its agent's machine metric
			// (cap only while 整机兜底 is on, blocking = full); a shared server
			// from Custom's status (the cap mmwx reports); never TIME_WAIT.
			for _, s := range v.Servers {
				if s.Conns != nil || s.ConnCap != nil || s.ConnFull {
					t.Fatalf("conns without a report %+v", s)
				}
			}
			srvWS := ws.NewServer(e.r, "test")
			e.h.wsServer = srvWS
			defer func() { e.h.wsServer = nil }()
			i64 := func(v int64) *int64 { return &v }
			srvWS.InjectMachineForTest(1, &ws.MachineConns{TCP: 700, UDP: 120, TimeWait: 333}, &ws.MachineProtect{Owner: "flvx", Enabled: true, MaxTotal: i64(1000), TWBuckets: i64(200)}, now)
			srvWS.InjectMachineForTest(3, &ws.MachineConns{TCP: 50, UDP: 2}, &ws.MachineProtect{Owner: "flvx", Enabled: false, MaxTotal: i64(1000)}, now)
			srvWS.InjectMachineForTest(2, &ws.MachineConns{TCP: 990, UDP: 20}, &ws.MachineProtect{Owner: "flvx", Enabled: true, MaxTotal: i64(1000), Blocking: true}, now.Add(-time.Minute)) // stale
			e.h.recordSharedMachine(2, &landingcustom.Machine{Conns: &landingcustom.MachineConns{Total: 1210, TCP: 1200, UDP: 10, TimeWait: 400},
				Protect: &landingcustom.MachineProtect{Owner: "mmwx", Enabled: true, MaxTotal: i64(1200), Blocking: true}}, now)
			vc, err := e.h.tgLinesOf(u, now)
			if err != nil {
				t.Fatal(err)
			}
			conns := []string{}
			for _, s := range vc.Servers {
				p := s.Name + " "
				if s.Conns != nil {
					p += fmt.Sprint(*s.Conns)
				} else {
					p += "—"
				}
				if s.ConnCap != nil {
					p += fmt.Sprintf("/%d", *s.ConnCap)
				}
				if s.ConnFull {
					p += " full"
				}
				conns = append(conns, p)
			}
			if g := strings.Join(conns, " | "); g != "沪台IPLC 820/1000 | Boil Hinet 158 1210/1200 full | Dmit Nathan 52 | Boil Hinet 马年 —" {
				t.Fatalf("conns %s", g)
			}
			raw, _ = json.Marshal(vc)
			for _, bad := range []string{"timeWait", "twBuckets", "owner", "nodeID", "sharedID", "dropped"} {
				if strings.Contains(string(raw), bad) {
					t.Fatalf("conns leaked %q: %s", bad, raw)
				}
			}

			// 诊断: someone else's line / a paused one / busy / too soon.
			if _, err := e.h.tgDiagnoseLine(t.Context(), u, 201); err == nil || err.Error() != errForwardNotFound.Error() {
				t.Fatalf("foreign line: %v", err)
			}
			if _, err := e.h.tgDiagnoseLine(t.Context(), u, 105); err == nil {
				t.Fatal("wg_path line diagnosed")
			}
			if _, err := e.h.tgDiagnoseLine(t.Context(), u, 104); err == nil || !strings.Contains(err.Error(), "暂停") {
				t.Fatalf("paused line: %v", err)
			}
			e.h.tgDiag.Store(u.ID, struct{}{})
			if _, err := e.h.tgDiagnoseLine(t.Context(), u, 101); err != errTGDiagBusy {
				t.Fatalf("busy: %v", err)
			}
			e.h.tgDiag.Delete(u.ID)
			e.h.lkThrottle.allow("tgdiag:2:101", time.Now(), tgDiagLineGap)
			if _, err := e.h.tgDiagnoseLine(t.Context(), u, 101); err == nil || !strings.Contains(err.Error(), "10 秒") {
				t.Fatalf("throttle: %v", err)
			}
			if _, busy := e.h.tgDiag.Load(u.ID); busy {
				t.Fatal("busy mark left behind")
			}

			// The admin sees only his own lines (none here).
			a, _ := e.r.GetUserByID(1)
			if va, err := e.h.tgLinesOf(a, now); err != nil || len(va.Lines) != 0 || len(va.Servers) != 0 {
				t.Fatalf("admin %+v %v", va, err)
			}
		})
	}
}

// 诊断 answers mapped onto the chain: link states, hop reached, the sentence.
func TestTGApplyDiagnosis(t *testing.T) {
	now := time.Now()
	mk := func(role string, inx int64, ids ...int64) tgLineStage {
		s := tgLineStage{role: role, inx: inx}
		for _, id := range ids {
			s.nodes = append(s.nodes, nodeRow(id))
		}
		return s
	}
	base := func(stages []tgLineStage, landing tgLineHop) tgLine {
		l := tgLine{ID: 1, Name: "x", State: "running", Diag: true}
		for _, s := range stages {
			hop := tgLineHop{Role: s.role, Server: -1}
			for _, n := range s.nodes {
				hop.Nodes = append(hop.Nodes, tgLineNodeView{Name: n.Name, Status: tgOK})
			}
			hop.Name, hop.Status = joinNames(hop.Nodes, ""), tgOK
			l.Hops = append(l.Hops, hop)
			l.Links = append(l.Links, tgLineLink{Status: tgUnknown})
		}
		l.Hops = append(l.Hops, landing)
		return l
	}
	own := tgLineHop{Role: "landing", Kind: "own", Name: ownLandingPrefix + "1.2.3.4:443", Status: tgUnknown, Server: -1, Nodes: []tgLineNodeView{{Name: "x", Status: tgUnknown}}}
	ok := func(ms float64) map[string]interface{} {
		return map[string]interface{}{"success": true, "averageTime": ms, "packetLoss": 0.0}
	}
	fail := map[string]interface{}{"success": false, "averageTime": 0, "packetLoss": 100.0, "message": "dial tcp 10.0.0.1:443: refused"}

	// Type 1, own landing reachable → 「线路正常 · 共 38 ms」.
	st := []tgLineStage{mk("entry", 0, 1)}
	items := []diagnosisWorkItem{{fromNodeID: 1, targetIP: "1.2.3.4", targetPort: 443, metadata: map[string]interface{}{"fromChainType": 1}}}
	l := tgApplyDiagnosis(base(st, own), st, 1, items, []map[string]interface{}{ok(37.6)}, now)
	if l.Status != tgOK || l.Note != "线路正常 · 共 38 ms" || l.Hops[1].Status != tgOK || !l.Diagnosed {
		t.Fatalf("ok %+v", l)
	}
	// Type 1, own landing refused → 「落地 1.2.3.4:443 连不上」, no raw message.
	l = tgApplyDiagnosis(base(st, own), st, 1, items, []map[string]interface{}{fail}, now)
	raw, _ := json.Marshal(l)
	if l.Status != tgDown || l.Note != "落地 1.2.3.4:443 连不上" || l.Hops[1].Status != tgDown || strings.Contains(string(raw), "10.0.0.1") {
		t.Fatalf("down %s", raw)
	}
	// Type 2: entry → hop inx 1 → exits (2 nodes); one exit unreachable → 🟡.
	st = []tgLineStage{mk("entry", 0, 1), mk("relay", 1, 2), mk("relay", tgExitInx, 3, 4)}
	items = []diagnosisWorkItem{
		{fromNodeID: 1, toNode: chainNodeRecord{NodeID: 2}, hasChainHop: true, metadata: map[string]interface{}{"fromChainType": 1, "toChainType": 2, "toInx": int64(1)}},
		{fromNodeID: 2, toNode: chainNodeRecord{NodeID: 3}, hasChainHop: true, metadata: map[string]interface{}{"fromChainType": 2, "fromInx": int64(1), "toChainType": 3}},
		{fromNodeID: 2, toNode: chainNodeRecord{NodeID: 4}, hasChainHop: true, metadata: map[string]interface{}{"fromChainType": 2, "fromInx": int64(1), "toChainType": 3}},
		{fromNodeID: 3, targetIP: "1.2.3.4", targetPort: 443, metadata: map[string]interface{}{"fromChainType": 3}},
		{fromNodeID: 4, targetIP: "1.2.3.4", targetPort: 443, metadata: map[string]interface{}{"fromChainType": 3}},
	}
	l = tgApplyDiagnosis(base(st, own), st, 2, items, []map[string]interface{}{ok(10), ok(20), fail, ok(30), fail}, now)
	if l.Status != tgWarn || l.Note != "部分线路不通，其余正常" || l.Hops[2].Status != tgWarn || l.Hops[2].Nodes[0].Status != tgOK || l.Hops[2].Nodes[1].Status != tgDown ||
		l.Links[0].Status != tgOK || l.Links[1].Status != tgWarn || l.Links[2].Status != tgWarn || *l.MS != 60 {
		t.Fatalf("type 2 %+v", l)
	}
	// Middle hop unreachable → 「中转 n2 连不上」.
	l = tgApplyDiagnosis(base(st, own), st, 2, items, []map[string]interface{}{fail, fail, fail, fail, fail}, now)
	if l.Status != tgDown || l.Note != "中转 n2 连不上" {
		t.Fatalf("hop down %+v", l)
	}
	// Loss on the last link → 🟡 「有丢包，可能会卡」.
	st = []tgLineStage{mk("entry", 0, 1)}
	items = items[:0]
	items = append(items, diagnosisWorkItem{fromNodeID: 1, targetIP: "1.2.3.4", targetPort: 443, metadata: map[string]interface{}{"fromChainType": 1}})
	l = tgApplyDiagnosis(base(st, own), st, 1, items, []map[string]interface{}{{"success": true, "averageTime": 40.0, "packetLoss": 25.0}}, now)
	if l.Status != tgWarn || l.Note != "有丢包，可能会卡" {
		t.Fatalf("loss %+v", l)
	}
	// Everything timed out → 「诊断超时」, state unknown.
	l = tgApplyDiagnosis(base(st, own), st, 1, items, []map[string]interface{}{{"success": false, "message": "诊断超时（30秒）"}}, now)
	if l.Status != tgUnknown || l.Note != "诊断超时，请稍后再试" {
		t.Fatalf("timeout %+v", l)
	}
	// Entry filter: probes only from the rule's own entries.
	st = []tgLineStage{mk("entry", 0, 1)}
	kept := tgKeepEntries([]diagnosisWorkItem{
		{fromNodeID: 1, metadata: map[string]interface{}{"fromChainType": 1}},
		{fromNodeID: 9, metadata: map[string]interface{}{"fromChainType": 1}},
		{fromNodeID: 9, metadata: map[string]interface{}{"fromChainType": 3}},
	}, st)
	if len(kept) != 2 || kept[0].fromNodeID != 1 || kept[1].metadata["fromChainType"] != 3 {
		t.Fatalf("kept %+v", kept)
	}
}

func nodeRow(id int64) (n tglineNodeAlias) {
	n.NodeID, n.Name, n.Status = id, fmt.Sprintf("n%d", id), 1
	return n
}
