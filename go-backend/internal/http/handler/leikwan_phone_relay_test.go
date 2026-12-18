package handler

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// lkRelayLab: 利群入口 百度云广州 58 / 阿里广州 60 / 火山广州 52 (offline, old
// hand-made phone port 19047), IXP 深港ixp1 (node 2, 「只收云厂商来源」) with
// 备线 148 (263) and 711 (615), a line machine 49 with 备线 900 (264).
func lkRelayLab(t *testing.T) (*Handler, *repo.Repository) {
	t.Helper()
	r, err := repo.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{repo: r, lkKick: make(chan struct{}, 1)}
	db := r.DB()
	now := time.Now().UnixMilli()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	grp := sql.NullInt64{Int64: 5, Valid: true}
	must(db.Create(&model.Node{ID: 2, Name: "深港ixp1", Secret: "s2", ServerIP: "163.53.52.189", Port: "1-65535", CreatedTime: now, Status: 1, CloudSourceOnly: true}).Error)
	must(db.Create(&model.Node{ID: 49, Name: "Dmit Nathan", Secret: "s49", ServerIP: "154.3.1.2", Port: "1-65535", CreatedTime: now, Status: 1}).Error)
	must(db.Create(&model.Node{ID: 52, Name: "火山广州", Secret: "s52", ServerIP: "101.96.213.164", Port: "1-65535", CreatedTime: now, Status: 0, GroupID: grp}).Error)
	must(db.Create(&model.Node{ID: 58, Name: "百度云广州", Secret: "s58", ServerIP: "106.13.17.23", Port: "1-65535", CreatedTime: now, Status: 1, GroupID: grp}).Error)
	must(db.Create(&model.Node{ID: 60, Name: "阿里广州", Secret: "s60", ServerIP: "8.134.172.154", Port: "1-65535", CreatedTime: now, Status: 1, GroupID: grp}).Error)
	for _, f := range []struct {
		id, node int64
		port     int
	}{{148, 2, 35046}, {711, 2, 48927}, {900, 49, 40000}} {
		must(db.Create(&model.Forward{ID: f.id, UserID: 1, Name: "備線", TunnelID: 90, RemoteAddr: "x:1", CreatedTime: now, UpdatedTime: now, Status: 1}).Error)
		must(db.Create(&model.ForwardPort{ForwardID: f.id, NodeID: f.node, Port: f.port}).Error)
	}
	must(db.Create(&model.LeiKwanLine{ID: 1, AccountID: 1, RouteID: 21, Name: "利群·广港", Accel: `{"warm":{"main":10,"backup":4},"logswitch":true}`, Status: 1}).Error)
	must(db.Create(&model.LeiKwanRule{UserID: 1, LineID: 1, ForwardID: 263, Name: "263", ListenPort: 10018, BackupForwardID: 148, BackupMode: "auto", Status: 1}).Error)
	must(db.Create(&model.LeiKwanRule{UserID: 1, LineID: 1, ForwardID: 264, Name: "264", ListenPort: 10015, BackupForwardID: 900, BackupMode: "auto", Status: 1}).Error)
	must(db.Create(&model.LeiKwanRule{UserID: 1, LineID: 1, ForwardID: 615, Name: "615", ListenPort: 30000, BackupForwardID: 711, BackupMode: "auto", Status: 1}).Error)
	must(db.Create(&model.LeiKwanSetting{ID: 1, AccountID: 1, EntryGroupID: 5, Global: `{}`}).Error)
	must(db.Create(&model.LeiKwanGrant{UserID: 1, MainEntryNodeID: 60, BackupLine: 1, Status: 1}).Error)
	full := `{"files":{"warm":true,"logswitch":true,"triggers":true}}`
	for _, id := range []int64{52, 58, 60} {
		host, err := r.EnsureLeiKwanHost(id)
		must(err)
		host.Manage, host.Profile = 1, full
		if id == 52 {
			host.Profile = `{"files":{"warm":true,"logswitch":true,"triggers":true,"phone":true},"phone":{"19047":{"forwardId":148}}}`
		}
		must(r.SaveLeiKwanHostConfig(host))
	}
	lkRelayReport(t, r, 52, map[string]string{"19047": "163.53.52.189:35046"})
	lkRelayReport(t, r, 58, map[string]string{}) // bootstrapped, empty
	lkRelayReport(t, r, 60, nil)                 // no 「phone」 file yet
	return h, r
}

// lkRelayReport stores a host report; phone nil = the host has no file.
func lkRelayReport(t *testing.T, r *repo.Repository, nodeID int64, phone map[string]string) {
	t.Helper()
	rep := lkHostReport{V: 1, At: time.Now().UnixMilli()}
	if phone != nil {
		rep.Files.Phone = &lkPhoneView{Path: "/etc/leikwan-phone-backup.nft", Present: true, Rules: phone}
	}
	raw, _ := json.Marshal(rep)
	if err := r.SaveLeiKwanHostReport(nodeID, string(raw), time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
}

func lkRelayRows(t *testing.T, r *repo.Repository) map[int64]map[int64]int {
	t.Helper()
	rows, err := r.ListLeiKwanPhoneRelays()
	if err != nil {
		t.Fatal(err)
	}
	out := map[int64]map[int64]int{}
	for _, x := range rows {
		if out[x.NodeID] == nil {
			out[x.NodeID] = map[int64]int{}
		}
		out[x.NodeID][x.BackupForwardID] = x.Port
	}
	return out
}

func lkPlanBackups(t *testing.T, h *Handler, uid int64) (map[int64]string, map[int64]string) {
	t.Helper()
	plan, err := h.leiKwanPhonePlan(uid)
	if err != nil {
		t.Fatal(err)
	}
	backup, via := map[int64]string{}, map[int64]string{}
	for _, f := range plan.Forwards {
		backup[f.ForwardID], via[f.ForwardID] = f.Backup, f.Via
	}
	return backup, via
}

// Plan 431: IXP 备线 get stable relay ports on the relaying 利群入口 (online,
// full stack, 「phone」 file), the host file renders them, the phone plan
// hands <主入口 or fallback IP>:<port>, other 备线 stay direct.
func TestLeiKwanPhoneRelay(t *testing.T) {
	h, r := lkRelayLab(t)
	db := r.DB()

	if !h.leiKwanPhoneRelaySync() {
		t.Fatal("first sync changed nothing")
	}
	rows := lkRelayRows(t, r)
	if len(rows) != 1 || rows[58][148] != 19263 || rows[58][711] != 19615 || len(rows[58]) != 2 {
		t.Fatalf("rows %v (want only 百度云广州: 148→19263, 711→19615; 900 is not IXP; 52 offline; 60 has no file)", rows)
	}
	if h.leiKwanPhoneRelaySync() {
		t.Fatal("second sync changed something")
	}
	// The pickers skip relay ports.
	res, err := r.LeiKwanReservedPorts(58)
	if err != nil || !res[19263] || !res[19615] {
		t.Fatalf("reserved %v %v", res, err)
	}

	g, err := h.newLKGen()
	if err != nil {
		t.Fatal(err)
	}
	d := g.desired(58, parseLKProfile(`{"files":{"warm":true,"logswitch":true,"triggers":true}}`))
	if d.Phone == nil || len(d.Phone.Rules) != 2 || d.Phone.Rules["19263"] != "163.53.52.189:35046" || d.Phone.Rules["19615"] != "163.53.52.189:48927" {
		t.Fatalf("百度云广州 phone %+v", d.Phone)
	}
	if !strings.Contains(d.Phone.Comments["19263"], "148") {
		t.Fatalf("comments %v", d.Phone.Comments)
	}
	// 火山广州 (offline, old hand-made port): exactly its pin, nothing added.
	d52 := g.desired(52, parseLKProfile(`{"files":{"phone":true},"phone":{"19047":{"forwardId":148}}}`))
	if len(d52.Phone.Rules) != 1 || d52.Phone.Rules["19047"] != "163.53.52.189:35046" {
		t.Fatalf("火山广州 phone %+v", d52.Phone)
	}
	// 阿里广州 without the file: the phone file is not managed there.
	if d60 := g.desired(60, parseLKProfile(`{"files":{"warm":true,"logswitch":true,"triggers":true}}`)); d60.Phone != nil {
		t.Fatalf("阿里广州 phone %+v", d60.Phone)
	}

	// Phone plan, user 1 (主入口 阿里广州 does not relay): 百度云广州 (pending,
	// not live yet); 264 (line machine 备线) stays direct.
	backup, via := lkPlanBackups(t, h, 1)
	if backup[263] != "106.13.17.23:19263" || via[263] != "百度云广州" || backup[615] != "106.13.17.23:19615" {
		t.Fatalf("plan %v %v", backup, via)
	}
	if backup[264] != "154.3.1.2:40000" || via[264] != "" {
		t.Fatalf("non-IXP 备线 %q via %q", backup[264], via[264])
	}

	// 阿里广州 bootstrapped: gets the same ports; while its rules are not live
	// the plan keeps 百度云广州 (live there); once live → via the 主入口.
	lkRelayReport(t, r, 58, map[string]string{"19263": "163.53.52.189:35046", "19615": "163.53.52.189:48927"})
	lkRelayReport(t, r, 60, map[string]string{})
	h.leiKwanPhoneRelaySync()
	rows = lkRelayRows(t, r)
	if rows[60][148] != 19263 || rows[60][711] != 19615 {
		t.Fatalf("阿里广州 rows %v", rows)
	}
	if backup, _ = lkPlanBackups(t, h, 1); backup[263] != "106.13.17.23:19263" {
		t.Fatalf("pending 主入口 → live fallback: %v", backup)
	}
	lkRelayReport(t, r, 60, map[string]string{"19263": "163.53.52.189:35046", "19615": "163.53.52.189:48927"})
	if backup, via = lkPlanBackups(t, h, 1); backup[263] != "8.134.172.154:19263" || via[263] != "阿里广州" {
		t.Fatalf("via 主入口: %v %v", backup, via)
	}
	// 主入口 offline → 百度云广州.
	if err := db.Model(&model.Node{}).Where("id = 60").Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if backup, _ = lkPlanBackups(t, h, 1); backup[263] != "106.13.17.23:19263" {
		t.Fatalf("主入口 offline: %v", backup)
	}
	// Rule list (admin, App): the same choice.
	rules, _ := r.ListLeiKwanRules(0)
	vias := h.leiKwanRulePhoneVia(rules, 1)
	n := 0
	for _, x := range rules {
		if v := vias[x.ID]; v != nil {
			n++
			if v.Name != "百度云广州" || !v.Live {
				t.Fatalf("rule %d via %+v", x.ForwardID, v)
			}
		}
	}
	if n != 2 {
		t.Fatalf("rule vias %v", vias)
	}

	// The 备线 of 615 goes away → its relay rows go, the file follows.
	if err := db.Model(&model.LeiKwanRule{}).Where("forward_id = 615").Update("backup_forward_id", 0).Error; err != nil {
		t.Fatal(err)
	}
	h.leiKwanPhoneRelaySync()
	if rows = lkRelayRows(t, r); rows[58][711] != 0 || rows[60][711] != 0 || rows[58][148] != 19263 {
		t.Fatalf("after 备线 delete %v", rows)
	}
	g, _ = h.newLKGen()
	if d = g.desired(58, parseLKProfile(`{"files":{"warm":true}}`)); len(d.Phone.Rules) != 1 {
		t.Fatalf("file after delete %v", d.Phone.Rules)
	}
	// 「只收云厂商来源」 off: nothing relayed at once, the plan dials directly.
	if err := db.Model(&model.Node{}).Where("id = 2").Update("cloud_source_only", false).Error; err != nil {
		t.Fatal(err)
	}
	g, _ = h.newLKGen()
	if d = g.desired(58, parseLKProfile(`{"files":{"warm":true}}`)); d.Phone == nil || len(d.Phone.Rules) != 0 {
		t.Fatalf("flag off: file %+v (want managed, empty)", d.Phone)
	}
	if backup, _ = lkPlanBackups(t, h, 1); backup[263] != "163.53.52.189:35046" {
		t.Fatalf("flag off plan %v", backup)
	}
	if rows = lkRelayRows(t, r); len(rows) != 0 {
		t.Fatalf("flag off rows %v", rows)
	}
}

// A port the panel already uses on the host: the relay takes the first free
// one from 19000; the preferred port stays the forward's.
func TestLeiKwanPhoneRelayPortTaken(t *testing.T) {
	h, r := lkRelayLab(t)
	db := r.DB()
	now := time.Now().UnixMilli()
	if err := db.Create(&model.Forward{ID: 5000, UserID: 1, Name: "x", TunnelID: 1, RemoteAddr: "x:1", CreatedTime: now, UpdatedTime: now, Status: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ForwardPort{ForwardID: 5000, NodeID: 58, Port: 19263}).Error; err != nil {
		t.Fatal(err)
	}
	h.leiKwanPhoneRelaySync()
	rows := lkRelayRows(t, r)
	if rows[58][148] != 19000 || rows[58][711] != 19615 {
		t.Fatalf("rows %v", rows)
	}
}

// learn (采用主机现值) ignores relay ports on both sides: a pending relay
// does not block it and relay ports never become host pins.
func TestLeiKwanPhoneRelayLearn(t *testing.T) {
	h, _ := lkRelayLab(t)
	h.leiKwanPhoneRelaySync()
	g, err := h.newLKGen()
	if err != nil {
		t.Fatal(err)
	}
	rep := &lkHostReport{V: 1, Files: lkFilesView{
		Warm:      &lkTokensView{Present: true, Tokens: map[string]string{"263": "10", "backup:263": "4", "264": "10", "backup:264": "4", "615": "10", "backup:615": "4"}},
		Triggers:  &lkTokensView{Present: true, Tokens: map[string]string{}},
		Logswitch: &lkLogswitchView{Present: true, Lines: []string{"263:10018>163.53.52.189:35046", "264:10015>154.3.1.2:40000", "615:30000>163.53.52.189:48927"}},
		// relay 19263 live, 19615 still pending, 19999 a hand-made port.
		Phone: &lkPhoneView{Present: true, Rules: map[string]string{"19263": "163.53.52.189:35046", "19999": "1.2.3.4:5"}},
	}}
	g.mainEntry[1] = 58
	prof, _, diffs, err := g.learn(58, rep)
	if err != nil {
		t.Fatalf("learn: %v %+v", err, diffs)
	}
	if len(prof.Phone) != 1 || prof.Phone["19999"].Target != "1.2.3.4:5" {
		t.Fatalf("learned phone %+v", prof.Phone)
	}
	d := g.desired(58, prof)
	if len(d.Phone.Rules) != 3 || d.Phone.Rules["19615"] != "163.53.52.189:48927" || d.Phone.Rules["19999"] != "1.2.3.4:5" {
		t.Fatalf("desired after learn %v", d.Phone.Rules)
	}
}

// 诊断 (手机本地): the 备线 row names the relay 利群入口 for admins.
func TestLeiKwanDiagBackupTitleVia(t *testing.T) {
	j := &lkDiagJob{admin: true, local: true, landing: "99U", rule: model.LeiKwanRule{LandingNodeID: 1}, entry: lkLocalEntry()}
	if got := j.backupTitle("深港ixp1 备线"); got != "手机 → 深港ixp1 备线 → 99U" {
		t.Fatalf("direct %q", got)
	}
	j.via = &lkPhoneVia{Name: "百度云广州", Port: 19263}
	if got := j.backupTitle("深港ixp1 备线"); got != "手机 → 百度云广州 → 深港ixp1 备线 → 99U" {
		t.Fatalf("via %q", got)
	}
	j.admin = false
	if got := j.backupTitle(""); got != "手机 → 备线（FLVX 隧道） → 99U" {
		t.Fatalf("user %q", got)
	}
}
