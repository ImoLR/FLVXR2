package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/sublink"
	"go-backend/internal/ws"
)

type plRecorder struct {
	mu   sync.Mutex
	cmds []plCmd
	// reply for SetPhoneAccess (nil = listening on the pushed port)
	reply func(nodeID int64, data interface{}) (ws.CommandResult, error)
}

type plCmd struct {
	node int64
	typ  string
	data string
}

func (r *plRecorder) sent(typ string) []plCmd {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []plCmd
	for _, c := range r.cmds {
		if c.typ == typ {
			out = append(out, c)
		}
	}
	return out
}

func (r *plRecorder) reset() {
	r.mu.Lock()
	r.cmds = nil
	r.mu.Unlock()
}

// plEnv: the sub fixture (user 2's forward 901 on node 602 port 20009) with a
// recorded command sender and node 602 as a connected phone-access agent.
func plEnv(t *testing.T) (*flowTestEnv, *plRecorder) {
	t.Helper()
	e := subEnv(t)
	seedSubPanel(t, e)
	rec := &plRecorder{}
	e.h.nodeCommandSender = func(id int64, typ string, data interface{}, _ time.Duration) (ws.CommandResult, error) {
		b, _ := json.Marshal(data)
		rec.mu.Lock()
		rec.cmds = append(rec.cmds, plCmd{node: id, typ: typ, data: string(b)})
		reply := rec.reply
		rec.mu.Unlock()
		switch typ {
		case "TcpPing":
			return ws.CommandResult{Success: true, Data: map[string]interface{}{"success": false}}, nil
		case "SetPhoneAccess":
			if reply != nil {
				return reply(id, data)
			}
			var m map[string]interface{}
			_ = json.Unmarshal(b, &m)
			port := asInt(m["port"], 0)
			return ws.CommandResult{Success: true, Data: map[string]interface{}{"listening": port > 0, "port": port}}, nil
		}
		return ws.CommandResult{Success: true}, nil
	}
	started := time.Unix(1_800_000_000, 0)
	plSessionsFn = func(*Handler) map[int64]ws.PhoneAccessSession {
		return map[int64]ws.PhoneAccessSession{602: {Version: 1, Started: started}}
	}
	t.Cleanup(func() { plSessionsFn = nil })
	return e, rec
}

func plSet(e *flowTestEnv, k, v string) {
	if err := e.r.UpsertConfig(k, v, time.Now().UnixMilli()); err != nil {
		e.t.Fatal(err)
	}
}

func plCall(t *testing.T, h *Handler, path string, body any, uid int64, role int) response.R {
	t.Helper()
	mux := http.NewServeMux()
	h.registerPhoneLocal(mux)
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/v1/phone-local/"+path, bytes.NewReader(raw))
	req = req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, auth.Claims{Sub: strconv.FormatInt(uid, 10), RoleID: role}))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var out response.R
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %v %s", path, err, w.Body.String())
	}
	return out
}

// localSub: user 2's subscription with forward 901, on 手机本地 (entry_mode
// local) or main.
func localSub(t *testing.T, e *flowTestEnv, mode string) model.UserSubscription {
	t.Helper()
	refs := []sublink.Ref{{Kind: sublink.RefForwardLink, ForwardID: 901, Entry: "602|198.51.100.10"}}
	tok, _ := sublink.NewToken()
	s := model.UserSubscription{UserID: 2, Name: "s-" + mode, Token: tok, Format: "auto",
		RuleMode: "cn_direct", Items: sublink.RefsJSON(refs), EntryMode: mode, CreatedTime: 1, UpdatedTime: 1}
	if err := e.r.DB().Create(&s).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func pullB64(t *testing.T, e *flowTestEnv, token string) string {
	t.Helper()
	e.h.subState().cache.purge(func(*subRender) bool { return true })
	w := subPull(e.h, token, "Shadowrocket", "203.0.113.6")
	return decodeB64(t, w.Body.String())
}

// Module off — with its tables full of rows — is fork.205: used ports, the
// AUTO pick, rendered subscriptions and agent pushes are unchanged.
func TestPhoneLocalSwitchOffIsIdentical(t *testing.T) {
	e, rec := plEnv(t)
	local, main := localSub(t, e, model.SubEntryLocal), localSub(t, e, model.SubEntryMain)

	// Baseline (fork.205 view): no module rows at all.
	usedBefore, _ := e.r.GetUsedPortsOnNodeAsMap(602)
	localBefore, mainBefore := pullB64(t, e, local.Token), pullB64(t, e, main.Token)

	// Module rows exist (e.g. it was on earlier), switch explicitly off (plan
	// 397: absent = on, so the admin's "false" is the fork.205 override).
	e.r.DB().Create(&model.PhoneLocalEntry{NodeID: 602, Port: 20000, Pin: "ab", State: "ok"})
	e.r.DB().Create(&model.PhoneLocalPort{UserID: 2, Kind: "f", RefID: 901, LocalPort: 20009})
	e.r.DB().Create(&model.PhoneLocalDevice{UserID: 2, DeviceKey: "dev-0123456789abcdef", Epoch: 1})
	plSet(e, plKeyUsers, "all")
	for _, sw := range []string{"false", " false "} {
		plSet(e, "phone_local_enabled", sw)
		usedAfter, _ := e.r.GetUsedPortsOnNodeAsMap(602)
		if len(usedAfter) != len(usedBefore) || usedAfter[20000] {
			t.Fatalf("switch %q: used ports changed: %v vs %v", sw, usedAfter, usedBefore)
		}
		if got := pullB64(t, e, local.Token); got != localBefore {
			t.Fatalf("switch %q: local sub changed:\n%s\nvs\n%s", sw, got, localBefore)
		}
		if got := pullB64(t, e, main.Token); got != mainBefore {
			t.Fatalf("switch %q: main sub changed", sw)
		}
		nodes := []sublink.Node{{Name: "x", Key: "f:901:602|198.51.100.10"}}
		if out := e.h.phoneLocalSubNodes(&local, nodes); &out[0] != &nodes[0] {
			t.Fatal("hook (b) copied the nodes while off")
		}
		rec.reset()
		e.h.phoneLocalReconcile()
		if n := len(rec.cmds); n != 0 {
			t.Fatalf("switch %q: %d commands sent while off: %v", sw, n, rec.cmds)
		}
	}
	// AUTO pick: node 602 range narrowed to 3 ports, two taken by forwards →
	// the free one (20000, the module's own row) is picked exactly as fork.205.
	e.exec("UPDATE node SET port = '20000-20002' WHERE id = 602")
	e.exec("UPDATE forward_port SET port = 20001 WHERE forward_id = 901")
	e.exec("UPDATE forward_port SET port = 20002 WHERE forward_id = 903")
	for i := 0; i < 5; i++ {
		if p := e.h.phoneLocalPickForwardPort(2, 811, []int64{602}); p != 20000 {
			t.Fatalf("off: pick %d, want 20000", p)
		}
	}
	// On: the phone-access port is reserved everywhere.
	plSet(e, "phone_local_enabled", "true")
	if used, _ := e.r.GetUsedPortsOnNodeAsMap(602); !used[20000] {
		t.Fatal("on: phone-access port not reserved")
	}
	if p := e.h.phoneLocalPickForwardPort(2, 811, []int64{602}); p == 20000 {
		t.Fatal("on: AUTO pick took the phone-access port")
	}
}

func TestPhoneLocalOnPushPlanSub(t *testing.T) {
	e, rec := plEnv(t)
	local, main := localSub(t, e, model.SubEntryLocal), localSub(t, e, model.SubEntryMain)
	mainBefore := pullB64(t, e, main.Token)
	plSet(e, "phone_local_enabled", "true")

	// Allowlist narrowed to admins only: user 2 gets no plan, no push.
	if out := plCall(t, e.h, "admin/save", map[string]any{"mode": "admins"}, 1, 0); out.Code != 0 {
		t.Fatalf("admin save %v", out)
	}
	plan := dataMap(t, plCall(t, e.h, "plan", map[string]any{"deviceId": "dev-0123456789abcdef", "deviceName": "Pixel"}, 2, 1))
	if plan["enabled"] != false {
		t.Fatalf("not allowed user got %v", plan)
	}
	e.h.phoneLocalReconcile()
	if n := len(rec.sent("SetPhoneAccess")); n != 0 {
		t.Fatalf("pushed %d with no allowed user", n)
	}
	// Open to everyone (one action), the App registers.
	if out := plCall(t, e.h, "admin/save", map[string]any{"mode": "all"}, 1, 0); out.Code != 0 {
		t.Fatalf("admin save %v", out)
	}
	plCall(t, e.h, "plan", map[string]any{"deviceId": "dev-0123456789abcdef", "deviceName": "Pixel"}, 2, 1)
	e.h.phoneLocalReconcile()
	pushes := rec.sent("SetPhoneAccess")
	if len(pushes) != 1 || pushes[0].node != 602 {
		t.Fatalf("pushes %v", pushes)
	}
	var p plAgentPayload
	if err := json.Unmarshal([]byte(pushes[0].data), &p); err != nil {
		t.Fatal(err)
	}
	if p.Port < 20000 || p.Port > 29999 || p.Port == 20009 || p.Port == 20011 || !strings.Contains(p.Cert, "CERTIFICATE") {
		t.Fatalf("payload port %d", p.Port)
	}
	u := p.Users["2"]
	if len(u.Tokens) != 1 || !strings.HasPrefix(u.Forwards["901"], "901_2_") || !strings.HasSuffix(u.Forwards["901"], "_tcp") {
		t.Fatalf("user payload %+v", u)
	}
	if _, other := p.Users["3"]; other {
		t.Fatal("user 3 (no device) in payload")
	}
	if len(rec.sent("TcpPing")) == 0 {
		t.Fatal("port not probed on the host before use")
	}
	// The plan now has the entry and the forward on its entry port.
	plan = dataMap(t, plCall(t, e.h, "plan", map[string]any{"deviceId": "dev-0123456789abcdef"}, 2, 1))
	entries, forwards := plan["entries"].([]any), plan["forwards"].([]any)
	if len(entries) != 1 || len(forwards) != 1 {
		t.Fatalf("plan %v", plan)
	}
	en, fw := entries[0].(map[string]any), forwards[0].(map[string]any)
	if en["host"] != "198.51.100.10" || int(en["port"].(float64)) != p.Port || len(en["pin"].(string)) != 64 {
		t.Fatalf("entry %v", en)
	}
	if int(fw["localPort"].(float64)) != 20009 || fw["remapped"] != false || plTokenHash(plan["token"].(string)) != u.Tokens[0] {
		t.Fatalf("forward %v", fw)
	}
	// Same state → no second push; a reconnect (new session) → full state again.
	e.h.phoneLocalReconcile()
	if n := len(rec.sent("SetPhoneAccess")); n != 1 {
		t.Fatalf("re-pushed unchanged state (%d)", n)
	}
	// Subscriptions: the 手机本地 one moves to 127.0.0.1, the main one not.
	if got := pullB64(t, e, local.Token); !strings.Contains(got, "@127.0.0.1:20009") || strings.Contains(got, "198.51.100.10") {
		t.Fatalf("local sub %s", got)
	}
	if got := pullB64(t, e, main.Token); got != mainBefore {
		t.Fatal("main sub changed")
	}
	// Excluding the entry: back to the server address, listener closed.
	rec.reset()
	plCall(t, e.h, "admin/save", map[string]any{"exclude": "602"}, 1, 0)
	e.h.phoneLocalReconcile()
	if pushes := rec.sent("SetPhoneAccess"); len(pushes) != 1 || pushes[0].data != "{}" {
		t.Fatalf("exclude pushes %v", pushes)
	}
	if got := pullB64(t, e, local.Token); strings.Contains(got, "127.0.0.1") {
		t.Fatal("excluded entry still on 127.0.0.1")
	}
	plCall(t, e.h, "admin/save", map[string]any{"exclude": ""}, 1, 0)
	e.h.phoneLocalReconcile()
	// Switch off: one empty push, then silence.
	rec.reset()
	plSet(e, "phone_local_enabled", "false")
	e.h.phoneLocalReconcile()
	e.h.phoneLocalReconcile()
	if pushes := rec.sent("SetPhoneAccess"); len(pushes) != 1 || pushes[0].data != "{}" {
		t.Fatalf("off pushes %v", pushes)
	}
}

// An agent still listening from before (pa=1) while the module is off gets
// one empty state; a capable agent that does not listen gets nothing.
func TestPhoneLocalOffClosesStaleListener(t *testing.T) {
	e, rec := plEnv(t)
	plSet(e, "phone_local_enabled", "false")
	plSessionsFn = func(*Handler) map[int64]ws.PhoneAccessSession {
		return map[int64]ws.PhoneAccessSession{602: {Version: 1, On: true, Started: time.Unix(5, 0)}, 601: {Version: 1, Started: time.Unix(5, 0)}}
	}
	e.h.phoneLocalReconcile()
	e.h.phoneLocalReconcile()
	pushes := rec.sent("SetPhoneAccess")
	if len(pushes) != 1 || pushes[0].node != 602 || pushes[0].data != "{}" {
		t.Fatalf("pushes %v", pushes)
	}
}

func TestPhoneLocalBusyPortMoves(t *testing.T) {
	e, rec := plEnv(t)
	plSet(e, "phone_local_enabled", "true")
	plSet(e, plKeyUsers, "all")
	e.r.TouchPhoneLocalDevice(2, "dev-0123456789abcdef", "")
	first := 0
	rec.reply = func(_ int64, data interface{}) (ws.CommandResult, error) {
		p := data.(*plAgentPayload)
		if first == 0 {
			first = p.Port
			return ws.CommandResult{Success: false, Data: map[string]interface{}{"busy": true, "port": p.Port}}, errInvalid("busy")
		}
		return ws.CommandResult{Success: true, Data: map[string]interface{}{"listening": true, "port": p.Port}}, nil
	}
	e.h.phoneLocalReconcile()
	if en, _ := e.r.GetPhoneLocalEntry(602); en == nil || en.State != "busy" {
		t.Fatalf("entry %+v", en)
	}
	e.h.phoneLocalReconcile()
	en, _ := e.r.GetPhoneLocalEntry(602)
	if en.State != "ok" || en.Port == first || en.Port == 0 {
		t.Fatalf("after re-pick %+v (first %d)", en, first)
	}
}

func TestPhoneLocalPortBook(t *testing.T) {
	e, _ := plEnv(t)
	plSet(e, "phone_local_enabled", "true")
	plSet(e, plKeyUsers, "all")
	// A second forward of user 2 on another entry with the same port, and a
	// 利群 rule on 20011.
	e.exec("INSERT INTO node(id, name, secret, server_ip, port, version, http, tls, socks, created_time, status, tcp_listen_addr, udp_listen_addr) VALUES (603, 'n3', 's603', '198.51.100.30', '20000-29999', '', 0, 0, 0, 1, 1, '[::]', '[::]')")
	e.r.DB().Create(&model.Forward{ID: 905, UserID: 2, UserName: "a", Name: "二号", TunnelID: 811, Status: 1, RemoteAddr: "203.0.113.21:30002"})
	e.r.DB().Create(&model.ForwardPort{ForwardID: 905, NodeID: 603, Port: 20009})
	e.r.DB().Create(&model.LeiKwanRule{ID: 77, UserID: 2, ListenPort: 20011})
	rows, _ := e.r.ListPhoneLocalForwards([]int64{2})
	f, k, err := e.h.plEnsurePorts(2, rows)
	if err != nil {
		t.Fatal(err)
	}
	if f[901].LocalPort != 20009 || f[905].LocalPort != plRangeMin || k[77].LocalPort != 20011 {
		t.Fatalf("book f=%+v k=%+v", f, k)
	}
	// Stable: the entry port changes, the phone port does not.
	e.exec("UPDATE forward_port SET port = 21000 WHERE forward_id = 901")
	rows, _ = e.r.ListPhoneLocalForwards([]int64{2})
	if f, _, _ = e.h.plEnsurePorts(2, rows); f[901].LocalPort != 20009 {
		t.Fatalf("moved by itself: %+v", f[901])
	}
	// The App reports 42000 busy on a phone → the next free one.
	moved, p, err := e.h.plPortBusy(2, 905, plRangeMin)
	if err != nil || !moved || p != plRangeMin+1 {
		t.Fatalf("busy move %v %d %v", moved, p, err)
	}
	// AUTO pick for a new forward of user 2 avoids every phone port of the user.
	e.exec("UPDATE node SET port = '20009-20012' WHERE id = 602")
	for i := 0; i < 5; i++ {
		got := e.h.phoneLocalPickForwardPort(2, 811, []int64{602})
		if got != 20010 && got != 20012 {
			t.Fatalf("pick %d", got)
		}
	}
}

func TestPlRehostURI(t *testing.T) {
	vm := base64.StdEncoding.EncodeToString([]byte(`{"add":"jp.example.net","port":"443","tls":"tls","id":"u"}`))
	cases := []struct{ in, host, want string }{
		{"ss://Y2hhY2hhMjA%3D@198.51.100.10:20009#%E6%B8%B8", "198.51.100.10", "ss://Y2hhY2hhMjA%3D@127.0.0.1:41000#%E6%B8%B8"},
		{"vless://uuid@[2001:db8::1]:443?security=reality&sni=a.com#x", "2001:db8::1", "vless://uuid@127.0.0.1:41000?security=reality&sni=a.com#x"},
		{"anytls://pw@hk.example.net:443/?insecure=0#n", "hk.example.net", "anytls://pw@127.0.0.1:41000/?insecure=0&sni=hk.example.net#n"},
		{"trojan://pw@hk.example.net:443?sni=s.com#n", "hk.example.net", "trojan://pw@127.0.0.1:41000?sni=s.com#n"},
		{"mierus://u:p@198.51.100.10:2999?profile=x#n", "198.51.100.10", "mierus://u:p@127.0.0.1:41000?profile=x#n"},
		{"garbage", "", ""},
	}
	for _, c := range cases {
		if got := plRehostURI(c.in, c.host, 41000); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.want)
		}
	}
	got := plRehostURI("vmess://"+vm+"#n", "jp.example.net", 41000)
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(got, "vmess://"), "#n"))
	var m map[string]any
	json.Unmarshal(raw, &m)
	if m["add"] != "127.0.0.1" || m["port"] != "41000" || m["sni"] != "jp.example.net" || m["id"] != "u" {
		t.Fatalf("vmess %v", m)
	}
}

func TestPhoneLocalSubAPI(t *testing.T) {
	e, _ := plEnv(t)
	plSet(e, "phone_local_enabled", "true")
	plSet(e, plKeyUsers, "2")
	if out := plCall(t, e.h, "sub", map[string]any{"action": "create"}, 3, 1); out.Code == 0 {
		t.Fatal("user 3 (not in the list) got a 手机本地 subscription")
	}
	plCall(t, e.h, "plan", map[string]any{"deviceId": "dev-0123456789abcdef"}, 2, 1)
	e.h.phoneLocalReconcile()
	sub := dataMap(t, plCall(t, e.h, "sub", map[string]any{"action": "create"}, 2, 1))["sub"].(map[string]any)
	if sub["entryMode"] != "local" || int(sub["nodes"].(float64)) != 1 {
		t.Fatalf("sub %v", sub)
	}
	if got := pullB64(t, e, sub["token"].(string)); !strings.Contains(got, "@127.0.0.1:20009") {
		t.Fatalf("pull %s", got)
	}
	again := dataMap(t, plCall(t, e.h, "sub", map[string]any{"action": "create"}, 2, 1))["sub"].(map[string]any)
	if again["id"] != sub["id"] {
		t.Fatal("second create made another subscription")
	}
	st := dataMap(t, plCall(t, e.h, "state", nil, 2, 1))
	if st["enabled"] != true {
		t.Fatalf("state %v", st)
	}
}

// A forward that took the phone-access port (e.g. made while the module was
// off) moves the module's port, never the forward.
func TestPhoneLocalPortTakenByForwardMoves(t *testing.T) {
	e, _ := plEnv(t)
	plSet(e, "phone_local_enabled", "true")
	plSet(e, plKeyUsers, "all")
	e.r.TouchPhoneLocalDevice(2, "dev-0123456789abcdef", "")
	e.h.phoneLocalReconcile()
	en, _ := e.r.GetPhoneLocalEntry(602)
	if en == nil || en.Port == 0 {
		t.Fatalf("entry %+v", en)
	}
	if e.r.PhoneLocalPortInUse(602, en.Port) {
		t.Fatal("the module's own port counted as taken")
	}
	e.exec("UPDATE forward_port SET port = ? WHERE forward_id = 903", en.Port)
	if !e.r.PhoneLocalPortInUse(602, en.Port) {
		t.Fatal("forward on the phone-access port not seen")
	}
	e.h.phoneLocalReconcile()
	en2, _ := e.r.GetPhoneLocalEntry(602)
	if en2.Port == en.Port || en2.State != "ok" {
		t.Fatalf("not moved: %+v (was %d)", en2, en.Port)
	}
}

// An entry known only by a name (DDNS, like Dmit Nathan / Echo): the phone
// dials the IP of the panel's own DDNS record — no name is ever resolved.
func TestPhoneLocalEntryHostFromDDNS(t *testing.T) {
	e, _ := plEnv(t)
	plSet(e, "phone_local_enabled", "true")
	plSet(e, plKeyUsers, "all")
	e.exec("UPDATE node SET server_ip = 'sh.example.net', server_ip_v4 = 'sh.example.net' WHERE id = 602")
	if err := e.r.DB().Create(&model.NodeDDNSRecord{NodeID: 602, Domain: "sh-ddns.example.net", RecordType: "A", CurrentIP: "198.51.100.77"}).Error; err != nil {
		t.Fatal(err)
	}
	plCall(t, e.h, "plan", map[string]any{"deviceId": "dev-0123456789abcdef"}, 2, 1)
	e.h.phoneLocalReconcile()
	plan := dataMap(t, plCall(t, e.h, "plan", map[string]any{"deviceId": "dev-0123456789abcdef"}, 2, 1))
	entries, _ := plan["entries"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["host"] != "198.51.100.77" {
		t.Fatalf("entries %v", plan["entries"])
	}
}

// Plan 397 defaults: no vite_config keys at all = module ON for every user;
// the admin can still narrow it ("admins") or switch it off ("false").
func TestPhoneLocalDefaultsOnForAllUsers(t *testing.T) {
	e, _ := plEnv(t)
	s := e.h.plSettings()
	if !s.On || s.Mode != "all" || !s.allowed(2) || !s.allowed(3) {
		t.Fatalf("defaults %+v", s)
	}
	st := dataMap(t, plCall(t, e.h, "state", nil, 2, 1))
	if st["enabled"] != true || st["module"] != true {
		t.Fatalf("state %v", st)
	}
	got := dataMap(t, plCall(t, e.h, "admin/get", nil, 1, 0))
	if got["enabled"] != true || got["mode"] != "all" {
		t.Fatalf("admin/get %v", got)
	}
	// Narrow to admins: stored as "admins" (no longer the empty value).
	plCall(t, e.h, "admin/save", map[string]any{"mode": "admins"}, 1, 0)
	if v, _ := e.r.GetViteConfigValue(plKeyUsers); v != "admins" {
		t.Fatalf("stored %q", v)
	}
	if s := e.h.plSettings(); s.allowed(2) || s.Mode != "admins" {
		t.Fatalf("admins mode %+v", s)
	}
	if got := dataMap(t, plCall(t, e.h, "admin/get", nil, 1, 0)); got["mode"] != "admins" {
		t.Fatalf("admin/get %v", got)
	}
	// An empty 指定用户 list = admins only too.
	plCall(t, e.h, "admin/save", map[string]any{"mode": "list", "users": ""}, 1, 0)
	if s := e.h.plSettings(); s.allowed(2) {
		t.Fatal("empty list allowed user 2")
	}
	plCall(t, e.h, "admin/save", map[string]any{"mode": "all"}, 1, 0)
	if !e.h.plSettings().allowed(2) {
		t.Fatal("all mode")
	}
	// Switch off from the config page / card.
	plCall(t, e.h, "admin/save", map[string]any{"enabled": false}, 1, 0)
	if s := e.h.plSettings(); s.On || s.allowed(1) {
		t.Fatalf("off %+v", s)
	}
	plCall(t, e.h, "admin/save", map[string]any{"enabled": true}, 1, 0)
	if !e.h.plSettings().On {
		t.Fatal("back on")
	}
}

// Plan 397 safety gate: module on by default, entry ready (agent listening),
// but the owner's App never registered a phone (App <= 1.0.12, or a client
// pulling a 手机本地 subscription without the 1.0.13 listener) → the local
// subscription is byte-identical to the switch-off render; after the App
// registers it moves to 127.0.0.1.
func TestPhoneLocalSubNeedsRegisteredPhone(t *testing.T) {
	e, _ := plEnv(t)
	local, main := localSub(t, e, model.SubEntryLocal), localSub(t, e, model.SubEntryMain)
	plSet(e, "phone_local_enabled", "false")
	localOff, mainOff := pullB64(t, e, local.Token), pullB64(t, e, main.Token)
	e.exec("DELETE FROM vite_config WHERE name = 'phone_local_enabled'") // default = on
	e.r.DB().Create(&model.PhoneLocalEntry{NodeID: 602, Port: 20000, Pin: strings.Repeat("ab", 32), State: "ok"})
	e.h.phoneLocalReconcile() // no device anywhere: nothing to push
	if got := pullB64(t, e, local.Token); got != localOff {
		t.Fatalf("no phone: local sub changed:\n%s\nvs\n%s", got, localOff)
	}
	nodes := []sublink.Node{{Name: "x", Key: "f:901:602|198.51.100.10"}}
	if out := e.h.phoneLocalSubNodes(&local, nodes); &out[0] != &nodes[0] {
		t.Fatal("hook (b) copied the nodes without a registered phone")
	}
	var rows int64
	e.r.DB().Model(&model.PhoneLocalPort{}).Count(&rows)
	if rows != 0 {
		t.Fatalf("port book written without a phone (%d rows)", rows)
	}
	// Another user's phone does not count.
	e.r.TouchPhoneLocalDevice(3, "dev-other-0123456789", "")
	if got := pullB64(t, e, local.Token); got != localOff {
		t.Fatal("other user's phone changed user 2's sub")
	}
	// The owner's 1.0.13 App registers → 127.0.0.1; the main sub never moves.
	plCall(t, e.h, "plan", map[string]any{"deviceId": "dev-0123456789abcdef", "deviceName": "Pixel"}, 2, 1)
	if got := pullB64(t, e, local.Token); !strings.Contains(got, "@127.0.0.1:20009") {
		t.Fatalf("registered phone: local sub %s", got)
	}
	if got := pullB64(t, e, main.Token); got != mainOff {
		t.Fatal("main sub changed")
	}
}
