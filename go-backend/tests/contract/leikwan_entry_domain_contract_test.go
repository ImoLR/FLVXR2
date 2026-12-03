package contract_test

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// Plan 370 — 利群固定入口域名 through the API (SQLite + PostgreSQL) against a
// stateful fake Cloudflare zone and a controllable "authoritative server":
// a grant gets ONE random name, a CNAME to the 主入口's DDNS main domain (A
// = IPv4 when the entry has no DDNS), TTL 60; subs (every format), rule
// links, landing links and rule rows carry it once the authoritative servers
// answer it (IP before); 换主入口 re-points the record, the old entry's grace
// is held until the new target is answered and then runs 3 min; a sub pull
// carrying the name does not end the grace (an IP sub still does);
// 停用 / 到期 delete the record and keep the name; grant delete retires it.

func TestLeiKwanEntryDomainContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) { leiKwanEntryDomainFlow(t, dialect) })
	}
}

// lkAuth emulates the zone's authoritative servers: they answer what the
// fake zone holds, unless frozen (Cloudflare's edge lagging behind the API).
type lkAuth struct {
	mu     sync.Mutex
	cf     *usFakeCF
	frozen map[string][]string // name → answers while frozen
	asked  int
}

func (a *lkAuth) answer(name, qtype string) ([]string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked++
	if v, ok := a.frozen[name]; ok {
		return v, true
	}
	out := []string{}
	for _, rec := range a.cf.byName(name) {
		if rec["type"] == qtype {
			out = append(out, fmt.Sprint(rec["content"]))
		}
	}
	return out, true
}

func (a *lkAuth) freeze(name string, v []string) {
	a.mu.Lock()
	a.frozen[name] = v
	a.mu.Unlock()
}

func (a *lkAuth) thaw(name string) {
	a.mu.Lock()
	delete(a.frozen, name)
	a.mu.Unlock()
}

func (e *lkLineEnv) pullFmt(token, t string) string {
	e.t.Helper()
	path := "/s/" + token
	if t != "" {
		path += "?t=" + t
	}
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("User-Agent", "clash-verge/v2.0.0")
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	if w.Code != 200 {
		e.t.Fatalf("pull %s: %d %s", path, w.Code, w.Body.String())
	}
	b, _ := io.ReadAll(w.Body)
	if t == "base64" {
		dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
		if err != nil {
			e.t.Fatalf("base64 body: %v", err)
		}
		return string(dec)
	}
	return string(b)
}

func leiKwanEntryDomainFlow(t *testing.T, dialect string) {
	e := newLKLineEnv(t, dialect)
	db := e.r.DB()
	now := time.Now().UnixMilli()
	e.must(db.Model(&model.LandingNode{}).Where("id IN ?", []int64{501, 502, 503}).Updates(map[string]interface{}{"server_key": "MTIzNDU2Nzg5MDEyMzQ1Ng==", "user_key": "YWJjZGVmZ2hpamtsbW5vcA=="}).Error)

	// Cloudflare: provider 1 + the entries' DDNS main records (火山广州 52 has
	// no DDNS → its names fall back to an A record).
	fake := newUSFakeCF()
	api := httptest.NewServer(fake)
	t.Cleanup(api.Close)
	e.h.SetDDNSAPIBase(api.URL)
	auth := &lkAuth{cf: fake, frozen: map[string][]string{}}
	e.h.SetLeiKwanEntryDomainAnswer(auth.answer)
	if out := e.ok("/api/v1/node/ddns/provider/create", e.admin, map[string]interface{}{"name": "Cloudflare imgamer.top", "providerType": "cloudflare", "token": "cf-token-370-abcdef"}); out == nil {
		t.Log("provider created")
	}
	ddnsRec := map[int64][2]string{58: {"baidu-gz.imgamer.top", "106.13.17.23"}, 60: {"aliyun-gz.imgamer.top", "8.134.172.154"}, 61: {"volc-sh.imgamer.top", "14.103.34.108"}}
	for node, d := range ddnsRec {
		fake.mu.Lock()
		id := fake.add("A", d[0], d[1], "FLVX DDNS")
		fake.mu.Unlock()
		e.must(db.Create(&model.NodeDDNSRecord{NodeID: node, Domain: d[0], RecordType: "A", Role: "main", Source: "static", ZoneID: "z1", RecordID: id, CurrentIP: d[1], TTL: 120, Status: "synced", LastSyncAt: now}).Error)
		e.must(db.Model(&model.Node{}).Where("id = ?", node).Updates(map[string]interface{}{"ddns_enabled": true, "ddns_provider_id": 1}).Error)
	}
	// import/apply puts the four entries into the 利群入口 group.
	e.ok("/api/v1/leikwan/import/apply", e.admin, map[string]interface{}{"confirmed": true})
	pass := func() { e.h.LeiKwanEntryDomainPassNow(true) }
	nameOf := func(uid int64) model.LeiKwanEntryDomain {
		t.Helper()
		var rows []model.LeiKwanEntryDomain
		e.must(db.Where("user_id = ? AND state <> ?", uid, "retired").Find(&rows).Error)
		if len(rows) != 1 {
			t.Fatalf("user %d names: %+v", uid, rows)
		}
		return rows[0]
	}
	grantOf := func(uid int64) model.LeiKwanGrant {
		t.Helper()
		var g model.LeiKwanGrant
		e.must(db.Where("user_id = ?", uid).First(&g).Error)
		return g
	}
	entryRecs := func() map[string]map[string]interface{} {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		out := map[string]map[string]interface{}{}
		for _, r := range fake.recs {
			if r["comment"] == "flvx-user leikwan-entry" {
				out[fmt.Sprint(r["name"])] = r
			}
		}
		return out
	}

	// --- alice: grant on 百度云广州, a rule, her 利群汇聚 sub ---
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 58, "backupLine": false})
	e.fake.Mu.Lock()
	e.fake.Options.ForwardLimit = 12
	e.fake.Mu.Unlock()
	e.fakeLimitRefresh()
	lineID := num(e.lineByName("利群·广港")["id"])
	ra := e.ok("/api/v1/leikwan-rule/create", e.user, map[string]interface{}{"lineId": lineID, "name": "我的广港", "landingNodeId": 501, "requestId": "req-370-a"})["rule"].(map[string]interface{})
	ruleA := num(ra["id"])
	var xa model.LeiKwanRule
	e.must(db.First(&xa, ruleA).Error)
	port := fmt.Sprint(xa.ListenPort)
	sub := e.ok("/api/v1/leikwan-rule/sub", e.user, map[string]interface{}{})
	token := sub["token"].(string)

	// Before the first pass: no name yet → the IP, as before plan 370.
	if body := e.pullFmt(token, "clash"); !strings.Contains(body, "106.13.17.23") || strings.Contains(body, ".imgamer.top") {
		t.Fatalf("sub before the name: %.400s", body)
	}

	// The pass reserves + creates + confirms the name (CNAME baidu-gz, TTL 60).
	pass()
	na := nameOf(2)
	if !na.HandedOut() || na.State != "active" || len(na.Label) != 7 || !strings.HasSuffix(na.Domain, ".imgamer.top") || strings.Contains(na.Domain, "alice") {
		t.Fatalf("alice name: %+v", na)
	}
	rec := entryRecs()[na.Domain]
	if rec == nil || rec["type"] != "CNAME" || rec["content"] != "baidu-gz.imgamer.top" || fmt.Sprint(rec["ttl"]) != "60" || rec["proxied"] != false {
		t.Fatalf("cf record: %+v", rec)
	}
	if na.DNSNodeID != 58 || na.DNSTarget != "baidu-gz.imgamer.top" {
		t.Fatalf("confirmed target: %+v", na)
	}

	// Every client format carries the name, never the entry IP.
	bodies := map[string]string{}
	for _, f := range []string{"clash", "singbox", "base64", "surge", "loon", "qx"} {
		body := e.pullFmt(token, f)
		if !strings.Contains(body, na.Domain) || strings.Contains(body, "106.13.17.23") {
			t.Fatalf("%s sub with the name: %.600s", f, body)
		}
		bodies[f] = body
	}
	// Rule 复制链接, rule row, landing 复制链接, grant views.
	link := e.ok("/api/v1/leikwan-rule/link", e.user, map[string]interface{}{"id": ruleA})
	if link["address"] != na.Domain+":"+port || !strings.Contains(fmt.Sprint(link["url"]), na.Domain+":"+port) {
		t.Fatalf("rule link: %+v", link)
	}
	list := e.ok("/api/v1/leikwan-rule/list", e.user, map[string]interface{}{})
	row := list["rules"].([]interface{})[0].(map[string]interface{})
	ent := row["entry"].(map[string]interface{})
	if ent["address"] != na.Domain+":"+port || ent["host"] != "106.13.17.23" {
		t.Fatalf("rule row entry: %+v", ent)
	}
	ug := list["grant"].(map[string]interface{})
	ued := ug["entryDomain"].(map[string]interface{})
	// Plan 376 r3: users see where their name points — by entry name only.
	if ued["domain"] != na.Domain || ued["state"] != "ready" || ued["target"] != nil || ued["recordType"] != nil || ued["pointsTo"] != "百度云广州" || ug["mainEntryHost"] != na.Domain {
		t.Fatalf("user grant view: %+v", ug)
	}
	lout, _ := e.call("/api/v1/landing/node/links", e.user, map[string]interface{}{"id": 501})
	if raw := fmt.Sprint(lout.Data); lout.Code != 0 || !strings.Contains(raw, na.Domain+":"+port) || strings.Contains(raw, "106.13.17.23:"+port) {
		t.Fatalf("landing links: %.800s", raw)
	}
	adminGrant := func(uid int64) map[string]interface{} {
		for _, it := range e.ok("/api/v1/leikwan/grant/list", e.admin, map[string]interface{}{})["grants"].([]interface{}) {
			if g := it.(map[string]interface{}); num(g["userId"]) == uid {
				return g
			}
		}
		t.Fatalf("grant %d missing", uid)
		return nil
	}
	if ed := adminGrant(2)["entryDomain"].(map[string]interface{}); ed["pointsTo"] != "百度云广州" || ed["target"] != "baidu-gz.imgamer.top" || ed["recordType"] != "CNAME" {
		t.Fatalf("admin grant entryDomain: %+v", ed)
	}

	// --- 换主入口 百度云广州 → 阿里广州 with 只开主入口 on ---
	global := map[string]interface{}{"holdS": 30, "leaseSettleS": 30, "grace": "switch", "returnCheckS": 2.5, "ioError": "record", "coalesce": "off", "entryLock": true}
	e.ok("/api/v1/leikwan/setting/save", e.admin, map[string]interface{}{"global": global})
	pa := xa.ListenPort
	if !e.blocks(60)[pa] || e.blocks(58)[pa] {
		t.Fatal("before the change: only 百度云广州 open")
	}
	auth.freeze(na.Domain, []string{"baidu-gz.imgamer.top"}) // the edge still serves the old target
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 60, "backupLine": false})
	if g := grantOf(2); g.EntryDNSWait != 1 || g.PrevEntryNodeID != 58 {
		t.Fatalf("grant after the change: %+v", g)
	}
	pass()
	if rec := entryRecs()[na.Domain]; rec["content"] != "aliyun-gz.imgamer.top" {
		t.Fatalf("record not re-pointed: %+v", rec)
	}
	if n := nameOf(2); n.Target != "aliyun-gz.imgamer.top" || n.DNSNodeID != 58 {
		t.Fatalf("re-point not confirmed yet → dns still 58: %+v", n)
	}
	// Held: even 10 min after the change the old entry stays open, a light
	// pass does not end it, and a sub pull (it carries the name) does not.
	e.must(db.Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).UpdateColumn("entry_changed_at", time.Now().Add(-10*time.Minute).UnixMilli()).Error)
	e.h.LeiKwanLightPassNow()
	for f, before := range bodies {
		if after := e.pullFmt(token, f); after != before {
			t.Fatalf("%s sub changed by 换主入口 (must stay byte-identical)", f)
		}
	}
	if g := grantOf(2); g.PrevEntryNodeID != 58 || g.EntryDNSWait != 1 {
		t.Fatalf("held grace ended early: %+v", g)
	}
	if e.blocks(58)[pa] || e.blocks(60)[pa] || !e.blocks(61)[pa] {
		t.Fatal("held grace: 百度云广州 + 阿里广州 open, 火山上海 closed")
	}
	gv := adminGrant(2)
	if gr := gv["grace"].(map[string]interface{}); gr["dnsWait"] != true {
		t.Fatalf("grace view while re-pointing: %+v", gr)
	}
	if ed := gv["entryDomain"].(map[string]interface{}); ed["repointing"] != true || ed["pointsTo"] != "百度云广州" {
		t.Fatalf("entryDomain while re-pointing: %+v", ed)
	}
	// The edge catches up → confirmed → the 3 min start now.
	auth.thaw(na.Domain)
	pass()
	g := grantOf(2)
	if g.EntryDNSWait != 0 || g.PrevEntryNodeID != 58 || time.Since(time.UnixMilli(g.EntryChangedAt)) > time.Minute {
		t.Fatalf("grace after the confirm: %+v", g)
	}
	if n := nameOf(2); n.DNSNodeID != 60 || n.DNSTarget != "aliyun-gz.imgamer.top" {
		t.Fatalf("confirm: %+v", n)
	}
	if e.blocks(58)[pa] {
		t.Fatal("old entry closed before its 3 min")
	}
	// A pull right now still does not end it …
	e.pullFmt(token, "clash")
	if grantOf(2).PrevEntryNodeID != 58 {
		t.Fatal("named sub pull ended the grace")
	}
	// … the 3 min do.
	e.must(db.Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).UpdateColumn("entry_changed_at", time.Now().Add(-4*time.Minute).UnixMilli()).Error)
	e.h.LeiKwanLightPassNow()
	if grantOf(2).PrevEntryNodeID != 0 || !e.blocks(58)[pa] || e.blocks(60)[pa] {
		t.Fatal("grace not ended after 3 min from the confirm")
	}
	if after := nameOf(2); after.Domain != na.Domain || after.Label != na.Label {
		t.Fatalf("name changed: %+v", after)
	}

	// --- A fallback: 火山广州 has no DDNS → A record = its IPv4 ---
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 52, "backupLine": false})
	pass()
	if rec := entryRecs()[na.Domain]; rec["type"] != "A" || rec["content"] != "101.96.213.164" {
		t.Fatalf("A fallback: %+v", rec)
	}
	if g := grantOf(2); g.EntryDNSWait != 0 || g.PrevEntryNodeID != 60 {
		t.Fatalf("grant after the A re-point: %+v", g)
	}
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 60, "backupLine": false})
	pass()
	if rec := entryRecs()[na.Domain]; rec["type"] != "CNAME" || rec["content"] != "aliyun-gz.imgamer.top" {
		t.Fatalf("back to CNAME: %+v", rec)
	}

	// --- bob: no ready name (Cloudflare failing) → IP, a pull ends the grace ---
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 3, "mainEntryNodeId": 58, "backupLine": false})
	rb := e.ok("/api/v1/leikwan-rule/create", e.other, map[string]interface{}{"lineId": lineID, "name": "bob 广港", "landingNodeId": 503, "requestId": "req-370-b"})["rule"].(map[string]interface{})
	var xb model.LeiKwanRule
	e.must(db.First(&xb, num(rb["id"])).Error)
	fake.mu.Lock()
	fake.failCreates = 100
	fake.mu.Unlock()
	pass()
	nb := nameOf(3)
	if nb.HandedOut() || nb.ReadyAt != 0 {
		t.Fatalf("bob name should not be ready: %+v", nb)
	}
	tokB := e.ok("/api/v1/leikwan-rule/sub", e.other, map[string]interface{}{})["token"].(string)
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 3, "mainEntryNodeId": 60, "backupLine": false})
	if gb := grantOf(3); gb.EntryDNSWait != 0 || gb.PrevEntryNodeID != 58 {
		t.Fatalf("bob grant: %+v", gb)
	}
	time.Sleep(5 * time.Millisecond)
	if body := e.pullFmt(tokB, "clash"); !strings.Contains(body, "8.134.172.154") || strings.Contains(body, nb.Domain) {
		t.Fatalf("bob sub (not ready → IP): %.400s", body)
	}
	if grantOf(3).PrevEntryNodeID != 0 {
		t.Fatal("IP sub pull should end the grace (plan 276 behaviour)")
	}
	fake.mu.Lock()
	fake.failCreates = 0
	fake.mu.Unlock()

	// --- lifecycle: 停用 → record gone, name kept; 启用 → same name back ---
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 60, "backupLine": false, "status": 0})
	pass()
	if n := nameOf(2); n.State != "paused" || n.RecordID != "" || entryRecs()[na.Domain] != nil {
		t.Fatalf("paused: %+v", n)
	}
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 60, "backupLine": false, "status": 1})
	pass()
	if n := nameOf(2); n.State != "active" || n.Domain != na.Domain || entryRecs()[na.Domain]["content"] != "aliyun-gz.imgamer.top" {
		t.Fatalf("re-enabled: %+v", n)
	}
	// 到期 → paused; 续期 → back.
	e.must(db.Model(&model.User{}).Where("id = ?", 2).UpdateColumn("exp_time", now-1000).Error)
	pass()
	if n := nameOf(2); n.State != "paused" || n.Reason != "expired" || entryRecs()[na.Domain] != nil {
		t.Fatalf("expired: %+v", n)
	}
	e.must(db.Model(&model.User{}).Where("id = ?", 2).UpdateColumn("exp_time", now+864e5).Error)
	pass()
	if n := nameOf(2); n.State != "active" || n.Domain != na.Domain {
		t.Fatalf("renewed: %+v", n)
	}
	// Grant deleted (bob, after his rule) → name retired, never reused.
	e.ok("/api/v1/leikwan-rule/delete", e.admin, map[string]interface{}{"id": xb.ID, "confirmed": true})
	e.ok("/api/v1/leikwan/grant/delete", e.admin, map[string]interface{}{"userId": 3})
	pass()
	var retired model.LeiKwanEntryDomain
	e.must(db.Where("id = ?", nb.ID).First(&retired).Error)
	if retired.State != "retired" || retired.Reason != "grant_deleted" || retired.RecordID != "" || entryRecs()[nb.Domain] != nil {
		t.Fatalf("retired: %+v", retired)
	}
	// New grant while the zone is full → a new name, capped (⚠ for the
	// admin, the IP stays); room again → created, handed out.
	fake.mu.Lock()
	fake.quota = len(fake.recs)
	fake.mu.Unlock()
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 3, "mainEntryNodeId": 58, "backupLine": false})
	pass()
	nb2 := nameOf(3)
	if nb2.Label == nb.Label || nb2.Status != "capped" || nb2.HandedOut() {
		t.Fatalf("capped new name: %+v (old %s)", nb2, nb.Label)
	}
	if ed := adminGrant(3)["entryDomain"].(map[string]interface{}); ed["state"] != "capped" || ed["attention"] != true {
		t.Fatalf("capped view: %+v", ed)
	}
	fake.mu.Lock()
	fake.quota = 200
	fake.mu.Unlock()
	pass()
	if n := nameOf(3); n.ID != nb2.ID || !n.HandedOut() {
		t.Fatalf("after room: %+v", n)
	}
	// Records the panel did not write were never touched.
	for _, name := range []string{"mmwx.imgamer.top", "flvxx.imgamer.top", "baidu-gz.imgamer.top", "aliyun-gz.imgamer.top"} {
		if len(fake.byName(name)) != 1 {
			t.Fatalf("foreign record %s touched", name)
		}
	}
	if auth.asked == 0 {
		t.Fatal("authoritative check never asked")
	}
}
