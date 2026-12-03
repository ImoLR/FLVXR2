package contract_test

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// Plan 376 r3 — users switch their own 主入口 (SQLite + PostgreSQL): the admin
// grants alice the entries 百度云广州 + 阿里广州; alice switches herself
// through the same flow as the admin's 换主入口 (re-point wait, old entry kept,
// same log line), only inside her set, only her own grant, never while the
// entry name is still re-pointing or right after a change. Her views carry no
// entry IP and no admin-only fields. The grant's own 利群流量 / 到期 block her
// rules like the account limits (whichever comes first).

func TestLeiKwanUserEntrySwitchContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) { leiKwanUserEntrySwitchFlow(t, dialect) })
	}
}

// lkEntryIPs: the entry hosts' IPs of the contract seed.
var lkEntryIPs = []string{"101.96.213.164", "106.13.17.23", "8.134.172.154", "14.103.34.108"}

func leiKwanUserEntrySwitchFlow(t *testing.T, dialect string) {
	e := newLKLineEnv(t, dialect)
	db := e.r.DB()
	e.must(db.Model(&model.LandingNode{}).Where("id IN ?", []int64{501, 502, 503}).Updates(map[string]interface{}{"server_key": "MTIzNDU2Nzg5MDEyMzQ1Ng==", "user_key": "YWJjZGVmZ2hpamtsbW5vcA=="}).Error)
	e.ok("/api/v1/leikwan/import/apply", e.admin, map[string]interface{}{"confirmed": true})
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 58, "backupLine": false})
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 3, "mainEntryNodeId": 58, "backupLine": false})
	e.fake.Mu.Lock()
	e.fake.Options.ForwardLimit = 12
	e.fake.Mu.Unlock()
	e.fakeLimitRefresh()
	lineID := num(e.lineByName("利群·广港")["id"])
	ra := e.ok("/api/v1/leikwan-rule/create", e.user, map[string]interface{}{"lineId": lineID, "name": "我的广港", "landingNodeId": 501, "requestId": "req-376r3-a"})["rule"].(map[string]interface{})
	ruleID := num(ra["id"])

	grantOf := func(uid int64) model.LeiKwanGrant {
		t.Helper()
		var g model.LeiKwanGrant
		e.must(db.Where("user_id = ?", uid).First(&g).Error)
		return g
	}
	switchTo := func(token string, body map[string]interface{}) (int, string) {
		t.Helper()
		out, _ := e.call("/api/v1/leikwan-rule/entry-switch", token, body)
		return out.Code, out.Msg
	}
	reject := func(token string, body map[string]interface{}, want string) {
		t.Helper()
		code, msg := switchTo(token, body)
		if code == 0 || !strings.Contains(msg, want) {
			t.Fatalf("entry-switch %v: code=%d msg=%q, want reject %q", body, code, msg, want)
		}
	}
	userList := func() map[string]interface{} {
		t.Helper()
		return e.ok("/api/v1/leikwan-rule/list", e.user, map[string]interface{}{})
	}
	noIP := func(what string, v interface{}) {
		t.Helper()
		raw, _ := json.Marshal(v)
		for _, ip := range lkEntryIPs {
			if strings.Contains(string(raw), ip) {
				t.Fatalf("%s carries the entry IP %s: %s", what, ip, raw)
			}
		}
	}

	// --- Default grants: only the 主入口 — nothing to switch to. ---
	ug := userList()["grant"].(map[string]interface{})
	if ug["canSwitch"] != false || len(ug["allowedEntries"].([]interface{})) != 1 {
		t.Fatalf("default allowed set: %+v", ug)
	}
	reject(e.user, map[string]interface{}{"mainEntryNodeId": 60}, "只能换到管理员给你的入口")

	// --- The admin's set: the 主入口 must be in it, entries from the group. ---
	if out, _ := e.call("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 58, "backupLine": false, "allowedEntryNodeIds": []int64{60}}); out.Code == 0 {
		t.Fatal("a set without the 主入口 was accepted")
	}
	if out, _ := e.call("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 58, "backupLine": false, "allowedEntryNodeIds": []int64{58, 2}}); out.Code == 0 {
		t.Fatal("a set with a node outside 「利群入口」 was accepted")
	}
	grantExp := time.Now().Add(10 * 24 * time.Hour).UnixMilli()
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 58, "backupLine": false,
		"allowedEntryNodeIds": []int64{60, 58}, "flowLimitGb": 50, "expireAt": grantExp})
	if g := grantOf(2); g.AllowedEntries != "[58,60]" || g.FlowGB != 50 || g.ExpTime != grantExp {
		t.Fatalf("stored grant: %+v", g)
	}
	var ag map[string]interface{}
	for _, it := range e.ok("/api/v1/leikwan/grant/list", e.admin, map[string]interface{}{})["grants"].([]interface{}) {
		if g := it.(map[string]interface{}); num(g["userId"]) == 2 {
			ag = g
		}
	}
	if ids := ag["allowedEntryNodeIds"].([]interface{}); len(ids) != 2 || num(ag["flowLimitGb"]) != 50 || num(ag["expireAt"]) != grantExp {
		t.Fatalf("admin grant view: %+v", ag)
	}
	// alice's account ends in 1 day, the grant in 10: the account's 到期 wins.
	e.must(db.Model(&model.User{}).Where("id = ?", 2).Update("flow_reset_time", 15).Error)
	var alice model.User
	e.must(db.First(&alice, 2).Error)
	ug = userList()["grant"].(map[string]interface{})
	ex := ug["expiry"].(map[string]interface{})
	if num(ex["at"]) != alice.ExpTime || ex["by"] != "account" || num(ug["flowLimitGb"]) != 50 {
		t.Fatalf("user expiry / flow: %+v", ug)
	}
	// r4: the 周期 line = the account's reset day (0 = never).
	if v, ok := ug["flowResetDay"]; !ok || num(v) != 15 || alice.FlowResetTime != 15 {
		t.Fatalf("flowResetDay: %+v (account %d)", ug["flowResetDay"], alice.FlowResetTime)
	}
	names := []string{}
	for _, it := range ug["allowedEntries"].([]interface{}) {
		names = append(names, it.(map[string]interface{})["name"].(string))
	}
	if ug["canSwitch"] != true || strings.Join(names, ",") != "百度云广州,阿里广州" {
		t.Fatalf("user allowed entries: %+v", ug["allowedEntries"])
	}
	for _, k := range []string{"allowedEntryNodeIds", "mainEntryHost", "mainEntryOutsideGroup"} {
		if _, ok := ug[k]; ok {
			t.Fatalf("user grant view has %s: %+v", k, ug)
		}
	}
	noIP("user list (IP grant)", ug)

	// --- Rejected picks: outside the set, the same entry, another user's
	// grant (no user id is read: an unknown field is refused). ---
	reject(e.user, map[string]interface{}{"mainEntryNodeId": 61}, "只能换到管理员给你的入口")
	reject(e.user, map[string]interface{}{"mainEntryNodeId": 58}, "已经是你的主入口")
	reject(e.user, map[string]interface{}{"mainEntryNodeId": 60, "userId": 3}, "请求参数错误")
	reject(e.other, map[string]interface{}{"mainEntryNodeId": 60}, "只能换到管理员给你的入口")
	if g := grantOf(3); g.MainEntryNodeID != 58 || g.PrevEntryNodeID != 0 {
		t.Fatalf("bob's grant moved: %+v", g)
	}

	// --- alice's fixed name is handed out and answers 百度云广州 (plan 370). ---
	now := time.Now()
	e.must(db.Create(&model.LeiKwanEntryDomain{UserID: 2, Label: "lab376r3", Domain: "lab376r3.imgamer.top", RecordID: "rec376r3", RecordType: "CNAME",
		Target: "baidu-gz.imgamer.top", TargetNodeID: 58, DNSTarget: "baidu-gz.imgamer.top", DNSNodeID: 58, State: "active", Status: "synced",
		ReadyAt: now.UnixMilli(), CreatedTime: now.UnixMilli()}).Error)
	global := map[string]interface{}{"holdS": 30, "leaseSettleS": 30, "grace": "switch", "returnCheckS": 2.5, "ioError": "record", "coalesce": "off", "entryLock": true}
	e.ok("/api/v1/leikwan/setting/save", e.admin, map[string]interface{}{"global": global})

	var buf bytes.Buffer
	log.SetOutput(&buf)
	code, msg := switchTo(e.user, map[string]interface{}{"mainEntryNodeId": 60})
	log.SetOutput(os.Stderr)
	if code != 0 {
		t.Fatalf("alice switch to 阿里广州: %d %s", code, msg)
	}
	if !strings.Contains(buf.String(), "利群：用户 2 主入口 百度云广州 → 阿里广州，旧入口 百度云广州 保留中（用户自己换）") {
		t.Fatalf("log line: %q", buf.String())
	}
	if g := grantOf(2); g.MainEntryNodeID != 60 || g.PrevEntryNodeID != 58 || g.EntryDNSWait != 1 || g.AllowedEntries != "[58,60]" {
		t.Fatalf("after the user switch: %+v", g)
	}
	list := userList()
	ug = list["grant"].(map[string]interface{})
	gr := ug["grace"].(map[string]interface{})
	ed := ug["entryDomain"].(map[string]interface{})
	if gr["dnsWait"] != true || gr["prevEntryName"] != "百度云广州" || ed["pointsTo"] != "百度云广州" || ed["repointing"] != true || ug["mainEntryHost"] != "lab376r3.imgamer.top" {
		t.Fatalf("user view while re-pointing: grace %+v domain %+v", gr, ed)
	}
	for _, k := range []string{"target", "recordType", "error"} {
		if _, ok := ed[k]; ok {
			t.Fatalf("user entry domain has %s: %+v", k, ed)
		}
	}
	for _, it := range list["rules"].([]interface{}) {
		ent := it.(map[string]interface{})["entry"].(map[string]interface{})
		if !strings.HasPrefix(ent["address"].(string), "lab376r3.imgamer.top:") {
			t.Fatalf("user rule entry: %+v", ent)
		}
		// entry.host stays the IP for the App's tcpPing (plan 370; the name
		// resolves to it anyway) — never shown on the page.
		delete(ent, "host")
	}
	noIP("user list (named grant)", list)

	// --- Not while the name is still re-pointing; not right after a change. ---
	reject(e.user, map[string]interface{}{"mainEntryNodeId": 58}, "入口域名还在改指")
	if ok, err := e.r.ReleaseLeiKwanEntryDNSWait(2, 60, time.Now().UnixMilli()); err != nil || !ok {
		t.Fatalf("release %v %v", ok, err)
	}
	reject(e.user, map[string]interface{}{"mainEntryNodeId": 58}, "刚换过主入口")
	e.must(db.Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).Update("entry_changed_at", time.Now().Add(-time.Minute).UnixMilli()).Error)
	e.must(db.Model(&model.LeiKwanEntryDomain{}).Where("user_id = ?", 2).Updates(map[string]interface{}{"dns_node_id": 60, "dns_target": "ali-gz.imgamer.top", "target": "ali-gz.imgamer.top", "target_node_id": 60}).Error)
	// back to 百度云广州 (in the set) while 百度云广州 is still the open old entry
	if code, msg := switchTo(e.user, map[string]interface{}{"mainEntryNodeId": 58}); code != 0 {
		t.Fatalf("switch back: %d %s", code, msg)
	}
	if g := grantOf(2); g.MainEntryNodeID != 58 || g.PrevEntryNodeID != 60 || g.EntryDNSWait != 1 {
		t.Fatalf("after switching back: %+v", g)
	}

	// --- A stopped / expired grant cannot switch. ---
	e.must(db.Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).Updates(map[string]interface{}{"entry_dns_wait": 0, "prev_entry_node_id": 0, "entry_changed_at": time.Now().Add(-time.Hour).UnixMilli()}).Error)
	e.must(db.Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).Update("exp_time", time.Now().Add(-time.Minute).UnixMilli()).Error)
	reject(e.user, map[string]interface{}{"mainEntryNodeId": 60}, "已到期")
	if ex := userList()["grant"].(map[string]interface{})["expiry"].(map[string]interface{}); ex["by"] != "grant" || ex["expired"] != true {
		t.Fatalf("expired grant view: %+v", ex)
	}
	e.h.ReconcileLeiKwanBlocks()
	if x := e.rule(ruleID); x.BlockReason != "利群授权已到期" {
		t.Fatalf("grant expiry block: %q", x.BlockReason)
	}
	// 利群流量: 2 GB used of a 1 GB grant → blocked; 0 = 不限 → open.
	e.must(db.Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).Updates(map[string]interface{}{"exp_time": 0, "flow_gb": 1}).Error)
	e.must(db.Model(&model.LeiKwanRule{}).Where("id = ?", ruleID).Updates(map[string]interface{}{"in_flow": int64(1) << 30, "out_flow": int64(1) << 30}).Error)
	e.h.ReconcileLeiKwanBlocks()
	if x := e.rule(ruleID); x.BlockReason != "利群流量已用完" {
		t.Fatalf("grant flow block: %q", x.BlockReason)
	}
	if fu := userList()["grant"].(map[string]interface{}); num(fu["flowUsed"]) != 2<<30 {
		t.Fatalf("flowUsed: %+v", fu["flowUsed"])
	}
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 58, "backupLine": false, "flowLimitGb": 0})
	e.h.ReconcileLeiKwanBlocks()
	if x := e.rule(ruleID); x.BlockReason != "" {
		t.Fatalf("不限 must unblock: %q", x.BlockReason)
	}
	// An old client's save (no set / limits) keeps both.
	if g := grantOf(2); g.AllowedEntries != "[58,60]" || g.FlowGB != 0 {
		t.Fatalf("old-client save: %+v", g)
	}
	e.must(db.Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).Update("status", 0).Error)
	reject(e.user, map[string]interface{}{"mainEntryNodeId": 60}, "已停用")
}
