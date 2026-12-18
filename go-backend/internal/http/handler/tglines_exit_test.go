package handler

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"go-backend/internal/landingcustom"
	"go-backend/internal/probe"
	"go-backend/internal/store/model"
)

// Plan 427 fixture (SQLite + PostgreSQL): the plan-180 tunnel 20 (entry 1 →
// 中转 {2, 3} 最优 → 出口 {4, 5} 最优) and a one-exit tunnel 21 (exit 4
// fixed), user 2's lines on them:
//
//	31  a.example:443,b.example:443   own landing, two targets
//	32  b.example:443                 own landing
//	33  b.example:443  nftables       (kernel DNAT: no chain pick)
//	35  203.0.113.2:30004             panel landing, native server on node 6
//	36  203.0.113.70:30001            panel landing, shared server (mmwx)
//	37  d.example:443                 own landing, unreachable from every exit
//	41  z.example:443  tunnel 21      single exit: never probed for the target
func tgExitEnv(t *testing.T, dialect string) (*flowTestEnv, *model.User) {
	t.Helper()
	e := poolTestEnv(t, dialect)
	e.addPoolUser(2)
	for id := int64(1); id <= 6; id++ {
		e.exec(`INSERT INTO node(id, name, secret, server_ip, port, created_time, status) VALUES(?, ?, ?, ?, '1000-2000', ?, 1)`,
			id, fmt.Sprintf("node-%d", id), fmt.Sprintf("n%d-secret", id), fmt.Sprintf("192.0.2.%d", id), e.now)
		e.exec(`UPDATE node SET server_ip_v4 = ?, tcp_listen_addr = '0.0.0.0', udp_listen_addr = '0.0.0.0' WHERE id = ?`, fmt.Sprintf("192.0.2.%d", id), id)
	}
	e.addTunnel(20, 1, 1)
	e.addTunnel(21, 1, 1)
	e.exec(`UPDATE tunnel SET type = 2 WHERE id IN (20, 21)`)
	e.exec(`INSERT INTO chain_tunnel(tunnel_id, chain_type, node_id, port, strategy, inx, protocol)
		VALUES(20, '1', 1, NULL, 'round', 1, 'tls'),
		      (20, '2', 2, 1302, 'best', 1, 'tls'),
		      (20, '2', 3, 1303, 'best', 1, 'tls'),
		      (20, '3', 4, 1304, 'best', 1, 'tls'),
		      (20, '3', 5, 1305, 'best', 2, 'tls'),
		      (21, '1', 1, NULL, 'round', 1, 'tls'),
		      (21, '2', 2, 1312, 'best', 1, 'tls'),
		      (21, '2', 3, 1313, 'best', 1, 'tls'),
		      (21, '3', 4, 1314, 'round', 1, 'tls')`)
	caps := landingcustom.Share{ID: 7, Name: "shared", Status: "active", PortMin: 30000, PortMax: 30100, Protocols: []string{"ss2022"},
		Hosts: landingcustom.Hosts{IPv4: "203.0.113.70"}, Core: landingcustom.Core{State: "running"}}
	raw, _ := json.Marshal(caps)
	for _, v := range []interface{}{
		&model.LandingServer{ID: 1, NodeID: 6, Source: "native", Name: "Boil Hinet 马年", PublicHost: "203.0.113.2", FlowType: 1, TrafficRatio: 1, Status: "active"},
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
	fwd := func(id, tunnel int64, name, remote string, landing int64, mode string) {
		e.exec(`INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx, landing_node_id, mode)
			VALUES(?, 2, 'u', ?, ?, ?, 'fifo', 0, 0, ?, ?, 1, ?, ?, ?)`, id, name, tunnel, remote, e.now, e.now, id, landing, mode)
		e.exec(`INSERT INTO forward_port(forward_id, node_id, port) VALUES(?, 1, ?)`, id, 30000+id)
	}
	fwd(31, 20, "two", "a.example:443,b.example:443", 0, "gost")
	fwd(32, 20, "own-b", "b.example:443", 0, "gost")
	fwd(33, 20, "nft-b", "b.example:443", 0, "nftables")
	fwd(35, 20, "native", "203.0.113.2:30004", 4, "gost")
	fwd(36, 20, "shared", "203.0.113.70:30001", 1, "gost")
	fwd(37, 20, "dead", "d.example:443", 0, "gost")
	fwd(41, 21, "one-exit", "z.example:443", 0, "gost")

	commands := &redeployCommandLog{}
	e.h.nodeCommandSender = commands.send
	e.h.bestPath = newBestPathManager()
	e.h.ruleBest = newRuleBestManager()
	e.h.chainSwapCapableFn = func(int64) bool { return true }
	e.h.destOrderCapableFn = func(int64) bool { return true }
	e.h.nodeOnlineFn = func(int64) bool { return true }
	u, err := e.r.GetUserByID(2)
	if err != nil || u == nil {
		t.Fatal(err)
	}
	return e, u
}

// exit → target answers of the fixture's round (missing = failed).
func tgExitDests() map[string]map[int64]float64 {
	d := rbEnvDests() // a: exit 4 near (5 / 60); b: exit 5 near (90 / 10)
	d["203.0.113.2:30004"] = map[int64]float64{4: 40, 5: 70}
	d["203.0.113.70:30001"] = map[int64]float64{4: 120, 5: 35}
	return d // d.example: nothing answers
}

func tgLinkText(l tgLineLink) string {
	if l.MS != nil {
		return fmt.Sprintf("%s %.1f", l.Status, *l.MS)
	}
	return l.Status
}

func tgLinesByID(t *testing.T, e *flowTestEnv, u *model.User, now time.Time) map[int64]tgLine {
	t.Helper()
	v, err := e.h.tgLinesOf(u, now)
	if err != nil {
		t.Fatal(err)
	}
	out := map[int64]tgLine{}
	for _, l := range v.Lines {
		out[l.ID] = l
	}
	return out
}

func tgLastLink(l tgLine) string {
	if len(l.Links) == 0 {
		return "none"
	}
	return tgLinkText(l.Links[len(l.Links)-1])
}

func TestTGLinesExitLinkFromRuleBest(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			e, u := tgExitEnv(t, dialect)
			now := time.Now()
			e.h.probeObserve(6, probe.Sample{At: now.UnixMilli(), CPU: 5, Mem: 20})
			edges := rbEnvEdges() // 1→2 10, 1→3 30, 2→4 100, 2→5 120, 3→4 20, 3→5 25
			book := func(at time.Time) {
				list := make([]probe.Edge, 0, len(edges))
				for k, ms := range edges {
					list = append(list, probe.Edge{From: k[0], To: k[1], MS: ms, OK: true})
				}
				e.h.probeInit().latency.Record(list, at)
			}

			// Before any round: no rule-best view → 「—」 as on fork.216.
			book(now)
			l := tgLinesByID(t, e, u, now)
			if g := tgLastLink(l[32]); g != tgUnknown || l[32].MS != nil || l[32].Status != tgOK || l[32].Note != "" {
				t.Fatalf("no round yet: last %s line %+v", g, l[32])
			}

			// Round 1: the decisions still follow the DB order (中转 2 → 出口 4),
			// so b.example goes out through exit 4 (90 ms) although exit 5
			// measures 10 ms — the link is the exit the rule USES.
			rbEnvRound(t, e, edges, tgExitDests(), now.Add(-time.Minute))
			l = tgLinesByID(t, e, u, now)
			if g := tgLastLink(l[32]); g != "ok 90.0" {
				t.Fatalf("round 1 used exit: %s", g)
			}
			// Header: every link has a number → total = best entry→中转 (10) +
			// best 中转→出口 (20) + 出口→落地 (90).
			if l[32].MS == nil || *l[32].MS != 120 || l[32].Status != tgOK {
				t.Fatalf("round 1 total %+v", l[32])
			}
			// nftables: no chain pick → the best exit's number.
			if g := tgLastLink(l[33]); g != "ok 10.0" {
				t.Fatalf("nftables line: %s", g)
			}
			// The target nobody reaches → 🔴 「落地 d.example:443 连不上」.
			if g := tgLastLink(l[37]); g != tgDown || l[37].Status != tgDown || l[37].Note != "落地 d.example:443 连不上" || l[37].MS != nil {
				t.Fatalf("dead target: %s %+v", g, l[37])
			}
			// The entry's agent offline: no applied walk → the best exit.
			e.h.nodeOnlineFn = func(id int64) bool { return id != 1 }
			if g := tgLastLink(tgLinesByID(t, e, u, now)[32]); g != "ok 10.0" {
				t.Fatalf("owner offline: %s", g)
			}
			e.h.nodeOnlineFn = func(int64) bool { return true }

			// Round 2: rule-level decisions switched (b → exit 5, a → exit 4).
			rbEnvRound(t, e, edges, tgExitDests(), now)
			l = tgLinesByID(t, e, u, now)
			for id, want := range map[int64]string{
				31: "ok 5.0",  // a via exit 4 (5), b via exit 5 (10): the better target
				32: "ok 10.0", // exit 5
				33: "ok 10.0",
				35: "ok 40.0", // native landing: 中转 3 → 出口 4 (30+20+40 < 30+25+70)
				36: "ok 35.0", // shared landing: 中转 3 → 出口 5 (30+25+35 < 30+20+120)
				37: tgDown,
				41: tgUnknown, // one fixed exit: rule-best never probes its target
			} {
				if g := tgLastLink(l[id]); g != want {
					t.Fatalf("round 2 line %d last %s, want %s", id, g, want)
				}
			}
			for id, want := range map[int64]float64{31: 35, 32: 40, 35: 70, 36: 65} {
				if l[id].MS == nil || *l[id].MS != want || l[id].Status != tgOK || l[id].Note != "" {
					t.Fatalf("round 2 line %d total %+v, want %.0f", id, l[id], want)
				}
			}
			// Panel landings keep their names; own landing hop stays 「自有落地」.
			if h := l[36].Hops[len(l[36].Hops)-1]; h.Kind != "panel" || h.Name != "Boil Hinet 158" || h.Sub != "vless 直连" {
				t.Fatalf("shared landing hop %+v", h)
			}
			if h := l[35].Hops[len(l[35].Hops)-1]; h.Kind != "panel" || h.Name != "Boil Hinet 马年" {
				t.Fatalf("native landing hop %+v", h)
			}
			// Single exit: last 「—」, header 「正常」 (no total).
			if l[41].MS != nil || l[41].Status != tgOK || l[41].Note != "" {
				t.Fatalf("single exit line %+v", l[41])
			}

			// Round 3: the shared landing stops answering from every exit →
			// 🔴 with the landing's name.
			dests := tgExitDests()
			delete(dests, "203.0.113.70:30001")
			at := now.Add(time.Minute)
			rbEnvRound(t, e, edges, dests, at)
			book(at)
			l = tgLinesByID(t, e, u, at)
			if g := tgLastLink(l[36]); g != tgDown || l[36].Status != tgDown || l[36].Note != "落地 Boil Hinet 158 连不上" {
				t.Fatalf("shared landing down: %s %+v", g, l[36])
			}

			// Stale (> 150 s since the round) → 「—」 again, header 「正常」.
			late := at.Add(10 * time.Minute)
			book(late) // inner links fresh, the rule-best view is not
			l = tgLinesByID(t, e, u, late)
			for _, id := range []int64{31, 32, 35, 36, 37} {
				if g := tgLastLink(l[id]); g != tgUnknown || l[id].MS != nil {
					t.Fatalf("stale line %d last %s %+v", id, g, l[id])
				}
			}
			// (own landings: 「正常」; the panel landings' servers have no fresh
			// report in the fixture by then, so they are not checked here)
			for _, id := range []int64{31, 32, 37} {
				if l[id].Status != tgOK || l[id].Note != "" {
					t.Fatalf("stale own line %d %+v", id, l[id])
				}
			}

			// No addresses of panel servers / node ids in the answer.
			v, _ := e.h.tgLinesOf(u, now)
			js, _ := json.Marshal(v)
			for _, bad := range []string{"203.0.113.70", "203.0.113.2", "192.0.2.", "nodeId"} {
				if strings.Contains(string(js), bad) {
					t.Fatalf("leaked %q: %s", bad, js)
				}
			}
		})
	}
}

// Plan 427 changes no probing: the round plans exactly the same pairs before
// and after any number of 线路状态 answers, and the answers leave the
// rule-best state (decisions, retry schedules, views, counters) untouched.
func TestTGLinesExitLinkProbesNothing(t *testing.T) {
	e, u := tgExitEnv(t, "sqlite")
	now := time.Now()
	pairsOf := func(at time.Time) []string {
		plans, pairs, _, err := e.h.planPathLatencyRound()
		if err != nil {
			t.Fatal(err)
		}
		e.h.attachRuleBestProbes(plans, pairs, at)
		out := make([]string, 0, len(pairs))
		for k := range pairs {
			out = append(out, fmt.Sprintf("%d>%s:%d", k.From, k.Host, k.Port))
		}
		sort.Strings(out)
		return out
	}
	// The fixture's round, pinned: 6 + 4 edges (tunnels 20 / 21) and one probe
	// per (exit, target) of tunnel 20 only (nftables / single exit add none).
	want := []string{
		"1>192.0.2.2:1302", "1>192.0.2.2:1312", "1>192.0.2.3:1303", "1>192.0.2.3:1313",
		"2>192.0.2.4:1304", "2>192.0.2.4:1314", "2>192.0.2.5:1305",
		"3>192.0.2.4:1304", "3>192.0.2.4:1314", "3>192.0.2.5:1305",
		"4>203.0.113.2:30004", "4>203.0.113.70:30001", "4>a.example:443", "4>b.example:443", "4>d.example:443",
		"5>203.0.113.2:30004", "5>203.0.113.70:30001", "5>a.example:443", "5>b.example:443", "5>d.example:443",
	}
	if got := pairsOf(now); !reflect.DeepEqual(got, want) {
		t.Fatalf("round pairs\n got %v\nwant %v", got, want)
	}
	rbEnvRound(t, e, rbEnvEdges(), tgExitDests(), now)
	snap := func() string {
		m := e.h.ruleBest
		m.mu.Lock()
		defer m.mu.Unlock()
		dead := map[string]ruleBestDeadState{}
		for k, v := range m.dead {
			dead[fmt.Sprint(k)] = *v
		}
		states := map[string]ruleBestState{}
		for k, v := range m.states {
			states[fmt.Sprint(k)] = *v
		}
		return fmt.Sprintf("%v|%v|%v|%p|%d %d %d %d %d %d %d %d", dead, states, m.dirty, m.views[20], m.switches, m.deferred, m.pushFailures, m.probes, m.deadRounds, m.capped, m.retries, m.autoOff)
	}
	pairsBefore := pairsOf(now.Add(time.Minute))
	before := snap()
	for i := 0; i < 5; i++ {
		if _, err := e.h.tgLinesOf(u, now); err != nil {
			t.Fatal(err)
		}
	}
	if after := snap(); after != before {
		t.Fatalf("线路状态 changed the rule-best state\nbefore %s\n after %s", before, after)
	}
	// The next round plans the same pairs (d.example's retry schedule, not
	// the answers above, decides whether it is probed).
	if got := pairsOf(now.Add(time.Minute)); !reflect.DeepEqual(got, pairsBefore) {
		t.Fatalf("pairs changed\nbefore %v\n after %v", pairsBefore, got)
	}
}
