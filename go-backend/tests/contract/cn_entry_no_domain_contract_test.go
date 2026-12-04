package contract_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// Plan 381 — 「国内入口：不用域名」 through the API (SQLite + PostgreSQL): a
// 利群 grant whose 主入口 gets the flag loses its fixed entry name (record
// deleted, name paused `cn_no_domain`, no new name reserved), the entry's own
// DDNS record is deleted, every sub format / rule link / landing link / rule
// row carries the entry IP again, and 换主入口 onto a flagged entry runs the
// IP path (no DNS wait). Enabling DDNS on a flagged node is refused.

func TestCNEntryNoDomainContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) { cnEntryNoDomainFlow(t, dialect) })
	}
}

func cnEntryNoDomainFlow(t *testing.T, dialect string) {
	e := newLKLineEnv(t, dialect)
	db := e.r.DB()
	now := time.Now().UnixMilli()
	e.must(db.Model(&model.LandingNode{}).Where("id IN ?", []int64{501, 502, 503}).Updates(map[string]interface{}{"server_key": "MTIzNDU2Nzg5MDEyMzQ1Ng==", "user_key": "YWJjZGVmZ2hpamtsbW5vcA=="}).Error)

	fake := newUSFakeCF()
	api := httptest.NewServer(fake)
	t.Cleanup(api.Close)
	e.h.SetDDNSAPIBase(api.URL)
	auth := &lkAuth{cf: fake, frozen: map[string][]string{}}
	e.h.SetLeiKwanEntryDomainAnswer(auth.answer)
	e.ok("/api/v1/node/ddns/provider/create", e.admin, map[string]interface{}{"name": "Cloudflare imgamer.top", "providerType": "cloudflare", "token": "cf-token-381-abcdef"})
	ddnsRec := map[int64][2]string{58: {"baidu-gz.imgamer.top", "106.13.17.23"}, 60: {"aliyun-gz.imgamer.top", "8.134.172.154"}, 61: {"volc-sh.imgamer.top", "14.103.34.108"}}
	for node, d := range ddnsRec {
		fake.mu.Lock()
		id := fake.add("A", d[0], d[1], "FLVX DDNS")
		fake.mu.Unlock()
		e.must(db.Create(&model.NodeDDNSRecord{NodeID: node, Domain: d[0], RecordType: "A", Role: "main", Source: "static", SourcePrefix: d[1], ZoneID: "z1", RecordID: id, CurrentIP: d[1], TTL: 120, Status: "synced", LastSyncAt: now}).Error)
		e.must(db.Model(&model.Node{}).Where("id = ?", node).Updates(map[string]interface{}{"ddns_enabled": true, "ddns_provider_id": 1, "ddns_keep_address": true}).Error)
	}
	e.ok("/api/v1/leikwan/import/apply", e.admin, map[string]interface{}{"confirmed": true})
	pass := func() { e.h.LeiKwanEntryDomainPassNow(true) }
	cfNames := func() map[string]map[string]interface{} {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		out := map[string]map[string]interface{}{}
		for _, r := range fake.recs {
			out[fmt.Sprint(r["name"])] = r
		}
		return out
	}
	names := func(uid int64) []model.LeiKwanEntryDomain {
		var rows []model.LeiKwanEntryDomain
		e.must(db.Where("user_id = ?", uid).Order("id").Find(&rows).Error)
		return rows
	}
	grp := func(n model.Node) interface{} {
		if n.GroupID.Valid {
			return n.GroupID.Int64
		}
		return nil
	}
	// The node dialog's field set (stored values) + the flag.
	flag := func(id int64, on bool) (int, string) {
		var n model.Node
		e.must(db.First(&n, id).Error)
		body := map[string]interface{}{"id": id, "name": n.Name, "serverIpV4": n.ServerIP, "serverIpV6": n.ServerIPV6.String,
			"intranetIp": "", "extraIPs": "", "interfaceName": "", "port": n.Port, "tcpListenAddr": "[::]", "udpListenAddr": "[::]",
			"groupId": grp(n), "noDomain": on}
		out, _ := e.call("/api/v1/node/update", e.admin, body)
		e.h.WaitDDNS()
		return out.Code, out.Msg
	}

	// alice: grant on 百度云广州, a rule, her 利群汇聚 sub; the name is ready.
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 58, "backupLine": false})
	e.fake.Mu.Lock()
	e.fake.Options.ForwardLimit = 12
	e.fake.Mu.Unlock()
	e.fakeLimitRefresh()
	lineID := num(e.lineByName("利群·广港")["id"])
	ra := e.ok("/api/v1/leikwan-rule/create", e.user, map[string]interface{}{"lineId": lineID, "name": "我的广港", "landingNodeId": 501, "requestId": "req-381-a"})["rule"].(map[string]interface{})
	ruleA := num(ra["id"])
	var xa model.LeiKwanRule
	e.must(db.First(&xa, ruleA).Error)
	port := fmt.Sprint(xa.ListenPort)
	token := e.ok("/api/v1/leikwan-rule/sub", e.user, map[string]interface{}{})["token"].(string)
	pass()
	na := names(2)
	if len(na) != 1 || !na[0].HandedOut() || cfNames()[na[0].Domain] == nil {
		t.Fatalf("setup: alice name %+v", na)
	}
	if body := e.pullFmt(token, "clash"); !strings.Contains(body, na[0].Domain) {
		t.Fatalf("setup: sub without the name: %.300s", body)
	}

	// The flag on 百度云广州 (an API save without `ddns`).
	if code, msg := flag(58, true); code != 0 {
		t.Fatalf("flag 58: %d %s", code, msg)
	}
	var n58 model.Node
	e.must(db.First(&n58, 58).Error)
	if !n58.NoDomain || n58.DDNSEnabled || n58.UserSubdomainEnabled {
		t.Fatalf("node 58: noDomain=%v ddns=%v usersub=%v", n58.NoDomain, n58.DDNSEnabled, n58.UserSubdomainEnabled)
	}
	if cfNames()["baidu-gz.imgamer.top"] != nil {
		t.Fatal("the entry's own DDNS record must be deleted")
	}
	pass()
	na = names(2)
	if len(na) != 1 || na[0].State != model.LeiKwanEntryDomainPaused || na[0].Reason != model.LeiKwanEntryDomainReasonNoDomain || na[0].RecordID != "" || na[0].HandedOut() {
		t.Fatalf("alice name after the flag: %+v", na)
	}
	if cfNames()[na[0].Domain] != nil {
		t.Fatal("the 利群 entry record must be deleted")
	}
	// Every format, the rule link, the rule row and the landing links carry the IP.
	for _, f := range []string{"clash", "singbox", "base64", "surge", "loon", "qx"} {
		body := e.pullFmt(token, f)
		if !strings.Contains(body, "106.13.17.23") || strings.Contains(body, ".imgamer.top") {
			t.Fatalf("%s sub after the flag: %.600s", f, body)
		}
	}
	link := e.ok("/api/v1/leikwan-rule/link", e.user, map[string]interface{}{"id": ruleA})
	if link["address"] != "106.13.17.23:"+port {
		t.Fatalf("rule link: %+v", link)
	}
	list := e.ok("/api/v1/leikwan-rule/list", e.user, map[string]interface{}{})
	ent := list["rules"].([]interface{})[0].(map[string]interface{})["entry"].(map[string]interface{})
	if ent["address"] != "106.13.17.23:"+port {
		t.Fatalf("rule row entry: %+v", ent)
	}
	if ug, _ := list["grant"].(map[string]interface{}); ug != nil {
		if ed, _ := ug["entryDomain"].(map[string]interface{}); ed != nil && ed["state"] == "ready" {
			t.Fatalf("user grant view still ready: %+v", ed)
		}
	}
	lout, _ := e.call("/api/v1/landing/node/links", e.user, map[string]interface{}{"id": 501})
	if raw := fmt.Sprint(lout.Data); lout.Code != 0 || strings.Contains(raw, ".imgamer.top:"+port) || !strings.Contains(raw, "106.13.17.23:"+port) {
		t.Fatalf("landing links: %.600s", raw)
	}
	// A later pass keeps it that way (no re-create, no new name).
	pass()
	if rows := names(2); len(rows) != 1 || rows[0].RecordID != "" || rows[0].State != model.LeiKwanEntryDomainPaused {
		t.Fatalf("second pass: %+v", rows)
	}

	// DDNS cannot be turned on for the flagged node.
	var n model.Node
	e.must(db.First(&n, 58).Error)
	out, _ := e.call("/api/v1/node/update", e.admin, map[string]interface{}{"id": 58, "name": n.Name, "serverIpV4": n.ServerIP, "port": n.Port,
		"tcpListenAddr": "[::]", "udpListenAddr": "[::]", "groupId": grp(n),
		"ddns": map[string]interface{}{"enabled": true, "providerId": 1, "records": []interface{}{map[string]interface{}{"domain": "baidu-gz.imgamer.top", "type": "A", "role": "main", "source": "static", "prefix": "106.13.17.23"}}}})
	if out.Code == 0 || !strings.Contains(out.Msg, "国内入口不用域名") {
		t.Fatalf("DDNS on a flagged node: %+v", out)
	}
	if cfNames()["baidu-gz.imgamer.top"] != nil {
		t.Fatal("refused save re-created the record")
	}

	// 换主入口 onto another flagged entry: the IP path (no DNS wait), still
	// no name, no record.
	if code, msg := flag(60, true); code != 0 {
		t.Fatalf("flag 60: %d %s", code, msg)
	}
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 60, "backupLine": false})
	var g model.LeiKwanGrant
	e.must(db.Where("user_id = ?", 2).First(&g).Error)
	if g.EntryDNSWait != 0 || g.MainEntryNodeID != 60 {
		t.Fatalf("grant after the switch: %+v", g)
	}
	pass()
	if rows := names(2); len(rows) != 1 || rows[0].RecordID != "" || rows[0].HandedOut() {
		t.Fatalf("after the switch: %+v", rows)
	}
	for name, r := range cfNames() {
		if r["comment"] == "flvx-user leikwan-entry" || name == "aliyun-gz.imgamer.top" {
			t.Fatalf("record %s must be gone: %+v", name, r)
		}
	}
	if body := e.pullFmt(token, "clash"); !strings.Contains(body, "8.134.172.154") || strings.Contains(body, ".imgamer.top") {
		t.Fatalf("sub after the switch: %.400s", body)
	}

	// bob gets a grant on the flagged 火山上海 after the flag: no name at all.
	if code, msg := flag(61, true); code != 0 {
		t.Fatalf("flag 61: %d %s", code, msg)
	}
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 3, "mainEntryNodeId": 61, "backupLine": false})
	pass()
	if rows := names(3); len(rows) != 0 {
		t.Fatalf("bob got a name on a flagged entry: %+v", rows)
	}
}
