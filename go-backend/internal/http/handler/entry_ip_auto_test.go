package handler

import (
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

// Plan 437: NIC public IPs → auto 附加 IP, end to end on the handler (SQLite):
// add, 运营商 tags + NAT hint in node/list, a ticked entry follows a new IPv6
// prefix after the grace, the dialog save keeps auto entries, DDNS-owned
// addresses are never added.

const (
	autoMain   = "120.253.251.146" // 移动
	autoCT     = "114.28.144.72"   // 电信
	autoV6Old  = "2409:8a1e:1::5"  // 移动 IPv6
	autoV6New  = "2409:8a1e:2::5"
	autoForeig = "45.76.1.2"
)

type autoLab struct {
	*flowTestEnv
	clock time.Time
}

func newAutoLab(t *testing.T) *autoLab {
	t.Helper()
	l := &autoLab{flowTestEnv: newNodeSyncEnv(t), clock: time.Unix(1792800000, 0)}
	l.exec(`UPDATE node SET server_ip = ?, server_ip_v4 = ?, extra_ips = NULL WHERE id = 23`, autoMain, autoMain)
	l.exec(`UPDATE tunnel SET in_ip = ? WHERE id = 25`, autoMain)
	l.h.wsServer = nil
	l.h.nodeCommandSender = func(int64, string, interface{}, time.Duration) (ws.CommandResult, error) {
		return ws.CommandResult{}, nil
	}
	l.h.ddnsState().now = func() time.Time { return l.clock }
	l.h.ddnsState().session = func(int64) (bool, bool, string) { return true, true, autoMain }
	return l
}

func (l *autoLab) report(v4, v6 []string) {
	l.h.onNodeAddrs(23, ws.NodeAddrs{V4: v4, V6: v6})
	l.h.ddnsState().pending.Wait()
}

func (l *autoLab) extras() (string, string) {
	n, err := l.r.GetNodeByID(23)
	if err != nil {
		l.t.Fatal(err)
	}
	return strings.Join(repo.ParseNodeExtraIPs(n.ExtraIPs.String), ","), strings.Join(repo.ParseAutoExtraIPs(n.ExtraIPsAuto), ",")
}

func (l *autoLab) nodeItem() map[string]interface{} {
	var items []map[string]interface{}
	nodeSyncRequest(l.t, l.h.nodeList, map[string]interface{}{}, &items)
	for _, it := range items {
		if asInt64(it["id"], 0) == 23 {
			return it
		}
	}
	l.t.Fatal("node 23 missing from node/list")
	return nil
}

func TestEntryIPAutoFlow(t *testing.T) {
	l := newAutoLab(t)

	// First report: the second IPv4 and the IPv6 become auto 附加 IP.
	l.report([]string{autoMain, autoCT, "10.0.0.5"}, []string{autoV6Old})
	if extras, auto := l.extras(); extras != autoCT+","+autoV6Old || auto != extras {
		t.Fatalf("after first report: extras=%q auto=%q", extras, auto)
	}
	item := l.nodeItem()
	carriers, _ := item["ipCarriers"].(map[string]interface{})
	if carriers[autoMain] != "cm" || carriers[autoCT] != "ct" || carriers[autoV6Old] != "cm" {
		t.Fatalf("ipCarriers = %v", item["ipCarriers"])
	}
	if item["entryNat"] != nil || item["entryGate"] != "" {
		t.Fatalf("entryNat/entryGate = %v / %v", item["entryNat"], item["entryGate"])
	}
	if a, _ := item["extraIPsAuto"].([]interface{}); len(a) != 2 {
		t.Fatalf("extraIPsAuto = %v", item["extraIPsAuto"])
	}
	// Default tunnel entries never change by themselves.
	var inIP string
	l.r.DB().Raw(`SELECT in_ip FROM tunnel WHERE id = 25`).Scan(&inIP)
	if inIP != autoMain {
		t.Fatalf("tunnel in_ip changed to %q", inIP)
	}

	// The admin ticks the IPv6 as a tunnel entry; the prefix then rotates.
	l.exec(`UPDATE tunnel SET in_ip = ? WHERE id = 25`, autoMain+","+autoV6Old)
	l.report([]string{autoMain, autoCT}, []string{autoV6New})
	if extras, auto := l.extras(); extras != autoCT+","+autoV6Old+","+autoV6New || auto != extras {
		t.Fatalf("within grace: extras=%q auto=%q", extras, auto)
	}
	l.clock = l.clock.Add(repo.AutoExtraGrace + time.Second)
	l.h.autoExtraReconcile(23)
	l.h.ddnsState().pending.Wait()
	if extras, auto := l.extras(); extras != autoCT+","+autoV6New || auto != extras {
		t.Fatalf("after grace: extras=%q auto=%q", extras, auto)
	}
	l.r.DB().Raw(`SELECT in_ip FROM tunnel WHERE id = 25`).Scan(&inIP)
	if inIP != autoMain+","+autoV6New {
		t.Fatalf("ticked entry did not follow the new prefix: %q", inIP)
	}

	// Dialog save (new form sends only the manual list): auto entries stay,
	// a manual one is added in front.
	body := nodeSyncBody("entry", autoMain)
	body["extraIPs"] = autoForeig
	var result nodeSyncResult
	nodeSyncRequest(t, l.h.nodeUpdate, body, &result)
	l.h.ddnsState().pending.Wait()
	if extras, auto := l.extras(); extras != autoForeig+","+autoCT+","+autoV6New || auto != autoCT+","+autoV6New {
		t.Fatalf("after dialog save: extras=%q auto=%q", extras, auto)
	}
	if l.nodeItem()["ipCarriers"].(map[string]interface{})[autoForeig] != "" {
		t.Fatal("foreign IP must be 未识别 (empty code)")
	}

	// NAT: the NIC shows no public address any more → hint, nothing added,
	// the manual entry stays; the auto ones leave after the grace.
	l.report(nil, nil)
	if l.nodeItem()["entryNat"] != true {
		t.Fatal("entryNat not set for a NIC report without public IPv4")
	}
	l.clock = l.clock.Add(repo.AutoExtraGrace + time.Second)
	l.h.autoExtraReconcile(23)
	l.h.ddnsState().pending.Wait()
	if extras, auto := l.extras(); extras != autoForeig || auto != "" {
		t.Fatalf("NAT after grace: extras=%q auto=%q", extras, auto)
	}
}

func TestEntryIPAutoLeavesDDNSAddresses(t *testing.T) {
	l := newDDNSLab(t)
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, l.node48Body(node48DDNS(nil))); code != 0 {
		t.Fatalf("save: %d %s", code, msg)
	}
	l.wait()
	before := l.node().ExtraIPs.String
	// 沪台-like: CT (main record) + CU (extra record) on the NIC, plus a
	// third, unrelated global IPv6.
	l.agentReports(ctNew, cuIP, "2409:8a1e:3::7")
	n := l.node()
	auto := repo.ParseAutoExtraIPs(n.ExtraIPsAuto)
	if len(auto) != 1 || auto[0] != "2409:8a1e:3::7" {
		t.Fatalf("auto = %v (extras %s, before %s)", auto, n.ExtraIPs.String, before)
	}
	for _, e := range repo.ParseNodeExtraIPs(n.ExtraIPs.String) {
		if e == ctNew || e == ctOld {
			t.Fatalf("DDNS-owned address %s added as 附加 IP: %s", e, n.ExtraIPs.String)
		}
	}
}

func TestEntryGateAdminOnly(t *testing.T) {
	l := newAutoLab(t)
	if code, _, _ := adminPost(t, l.h.nodeEntryGate, map[string]interface{}{"id": 23, "gate": "bogus"}); code == 0 {
		t.Fatal("unknown gate accepted")
	}
	// An auto IPv6 (the box's own uplink) is there before the flag …
	l.report([]string{autoMain}, []string{autoV6Old})
	if _, auto := l.extras(); auto != autoV6Old {
		t.Fatalf("auto before gate = %q", auto)
	}
	if code, msg, _ := adminPost(t, l.h.nodeEntryGate, map[string]interface{}{"id": 23, "gate": "nobrand"}); code != 0 {
		t.Fatalf("set gate: %d %s", code, msg)
	}
	l.h.ddnsState().pending.Wait()
	// … and leaves at once when the box is flagged (entries = vendor gateway).
	if extras, auto := l.extras(); extras != "" || auto != "" {
		t.Fatalf("gated box kept auto entries: %q / %q", extras, auto)
	}
	if g := l.nodeItem()["entryGate"]; g != "nobrand" {
		t.Fatalf("entryGate = %v", g)
	}
	// A node dialog save never touches it.
	var result nodeSyncResult
	nodeSyncRequest(t, l.h.nodeUpdate, nodeSyncBody("entry", autoMain), &result)
	if n, _ := l.r.GetNodeByID(23); n.EntryGate != "nobrand" {
		t.Fatalf("gate lost on dialog save: %q", n.EntryGate)
	}
}
