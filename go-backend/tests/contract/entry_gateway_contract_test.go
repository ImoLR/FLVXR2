package contract_test

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 434: 「入口协议限制」 (a vendor gateway that swallows TLS / random first
// packets, Nobrand IPLC) + 「入口运营商标签」 (移动 / 电信 entries of a node
// without DNS names). New choices the gateway swallows are refused (landing
// protocol, rule target, tunnel hop); existing ones are kept and listed for
// the admin ⚠; tagged entries show everywhere plan 321 tags show and give one
// 直连 per entry.
func TestEntryGatewayContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) { runEntryGateway(t, dialect) })
	}
}

func runEntryGateway(t *testing.T, dialect string) {
	const secret = "entry-gateway-jwt"
	r := landingContractRepo(t, dialect)
	now := time.Now().UnixMilli()
	ns := func(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
	gw := model.Node{ID: 654, Name: "Nobrand IPLC 沪港", Secret: "gw-secret", ServerIP: "120.253.251.146", ServerIPV4: ns("120.253.251.146"),
		ExtraIPs: ns(`["114.28.144.72"]`), Port: "1001-1099", CreatedTime: now, Status: 1, TCPListenAddr: "[::]", UDPListenAddr: "[::]",
		LandingCapable: true, LandingSnell: repo.LandingSnellVersion, LandingMieru: repo.LandingMieruVersion, NoDomain: true}
	entry := model.Node{ID: 655, Name: "阿里广州", Secret: "entry-secret", ServerIP: "8.134.172.154", ServerIPV4: ns("8.134.172.154"), Port: "20000-20999",
		CreatedTime: now, Status: 1, TCPListenAddr: "[::]", UDPListenAddr: "[::]"}
	exit := model.Node{ID: 656, Name: "AWS HK", Secret: "exit-secret", ServerIP: "198.51.100.56", ServerIPV4: ns("198.51.100.56"), Port: "30000-30999",
		CreatedTime: now, Status: 1, TCPListenAddr: "[::]", UDPListenAddr: "[::]"}
	other := model.Node{ID: 657, Name: "Dmit", Secret: "other-secret", ServerIP: "203.0.113.57", ServerIPV4: ns("203.0.113.57"), Port: "10000-19999",
		CreatedTime: now, Status: 1, TCPListenAddr: "[::]", UDPListenAddr: "[::]", LandingCapable: true}
	const uid = 700
	for _, v := range []interface{}{&gw, &entry, &exit, &other,
		&model.User{ID: uid, User: "gw_user", Pwd: "x", RoleID: 1, ExpTime: now + 86400000*365, Flow: 99999, FlowResetTime: 1, Num: 99, CreatedTime: now, Status: 1},
	} {
		if err := r.DB().Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := handler.New(r, secret, "test")
	router := httpserver.NewRouter(h, secret, r)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	admin, _ := auth.GenerateToken(1, "admin", 0, secret)
	user, _ := auth.GenerateToken(uid, "gw_user", 1, secret)
	call := func(tok, path string, body interface{}) response.R {
		t.Helper()
		return requestContractEnvelope(t, router, tok, path, body)
	}
	node := func(id int64) model.Node {
		t.Helper()
		var n model.Node
		if err := r.DB().First(&n, id).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	nodeUpdate := func(n model.Node, extra map[string]interface{}) response.R {
		t.Helper()
		body := map[string]interface{}{"id": n.ID, "name": n.Name, "serverIpV4": n.ServerIP, "serverIpV6": "", "intranetIp": "",
			"extraIPs": strings.Join(repo.ParseNodeExtraIPs(n.ExtraIPs.String), "\n"), "interfaceName": "", "port": n.Port,
			"tcpListenAddr": "[::]", "udpListenAddr": "[::]", "noDomain": n.NoDomain}
		for k, v := range extra {
			body[k] = v
		}
		return call(admin, "/api/v1/node/update", body)
	}

	// 1. Node dialog: bad values are refused, nothing stored.
	if out := nodeUpdate(gw, map[string]interface{}{"entryProtocolAllow": []string{"snell", "hy2"}}); out.Code == 0 || !strings.Contains(out.Msg, "未知协议") {
		t.Fatalf("unknown item accepted: %+v", out)
	}
	if out := nodeUpdate(gw, map[string]interface{}{"entryCarriers": map[string]string{"1.2.3.4": "ct"}}); out.Code == 0 || !strings.Contains(out.Msg, "不是这台节点的地址") {
		t.Fatalf("foreign address accepted: %+v", out)
	}
	if out := nodeUpdate(gw, map[string]interface{}{"entryCarriers": map[string]string{"114.28.144.72": "cx"}}); out.Code == 0 {
		t.Fatalf("bad carrier accepted: %+v", out)
	}
	if n := node(gw.ID); n.EntryProtocolAllow != "" || n.EntryCarriers != "" {
		t.Fatalf("refused saves stored %q / %q", n.EntryProtocolAllow, n.EntryCarriers)
	}

	// 2. The Nobrand preset + 移动 / 电信 tags (any order → canonical text).
	if out := nodeUpdate(gw, map[string]interface{}{"entryProtocolAllow": []string{"tcp", "mieru", "snell"},
		"entryCarriers": map[string]string{"120.253.251.146": "cm", "114.28.144.72": "ct"}}); out.Code != 0 {
		t.Fatalf("save gateway: %+v", out)
	}
	if n := node(gw.ID); n.EntryProtocolAllow != `["snell","mieru","tcp"]` || n.EntryCarriers != `{"114.28.144.72":"ct","120.253.251.146":"cm"}` {
		t.Fatalf("stored %q / %q", n.EntryProtocolAllow, n.EntryCarriers)
	}
	// An older client (no keys) keeps both.
	if out := nodeUpdate(node(gw.ID), nil); out.Code != 0 {
		t.Fatalf("plain save: %+v", out)
	}
	if n := node(gw.ID); n.EntryProtocolAllow == "" || n.EntryCarriers == "" {
		t.Fatal("a save without the keys cleared them")
	}
	listed := func(tok string) map[string]interface{} {
		t.Helper()
		out := call(tok, "/api/v1/node/list", map[string]interface{}{})
		if out.Code != 0 {
			return nil
		}
		for _, it := range out.Data.([]interface{}) {
			m := it.(map[string]interface{})
			if int64(m["id"].(float64)) == gw.ID {
				return m
			}
		}
		return nil
	}
	if m := listed(admin); m == nil || jsonText(m["entryProtocolAllow"]) != `["snell","mieru","tcp"]` || jsonText(m["entryCarriers"]) != `{"114.28.144.72":"ct","120.253.251.146":"cm"}` {
		t.Fatalf("admin node list: %v", m)
	}

	// 3. Enabling a landing on the limited node starts with what passes (and
	// the agent runs); another node keeps the usual default.
	if out := call(admin, "/api/v1/landing/server/enable", map[string]interface{}{"nodeId": gw.ID}); out.Code != 0 {
		t.Fatalf("enable gw: %+v", out)
	}
	if out := call(admin, "/api/v1/landing/server/enable", map[string]interface{}{"nodeId": other.ID}); out.Code != 0 {
		t.Fatalf("enable other: %+v", out)
	}
	gs, _ := r.GetLandingServerForNode(gw.ID)
	osrv, _ := r.GetLandingServerForNode(other.ID)
	if gs == nil || osrv == nil || gs.Protocols != `["snell","mieru"]` || osrv.Protocols != `["ss2022","vless_reality_vision"]` {
		t.Fatalf("enable defaults: %+v / %+v", gs, osrv)
	}
	for _, s := range []*model.LandingServer{gs, osrv} {
		if err := r.DB().Create(&model.LandingServerUser{LandingServerID: s.ID, UserID: uid, CreatedTime: now}).Error; err != nil {
			t.Fatal(err)
		}
	}
	// A server enabled before the limit still has SS2022 on (kept, ⚠).
	if err := r.DB().Model(&model.LandingServer{}).Where("id = ?", gs.ID).Update("protocols", `["ss2022","snell","mieru"]`).Error; err != nil {
		t.Fatal(err)
	}

	// 4. Server view: blocked protocols (users too) + 2 tagged entries.
	serverView := func(tok string, id int64) map[string]interface{} {
		t.Helper()
		out := call(tok, "/api/v1/landing/server/list", map[string]interface{}{})
		if out.Code != 0 {
			t.Fatalf("server list: %+v", out)
		}
		for _, it := range out.Data.([]interface{}) {
			m := it.(map[string]interface{})
			if int64(m["id"].(float64)) == id {
				return m
			}
		}
		t.Fatalf("server %d not listed", id)
		return nil
	}
	for _, tok := range []string{admin, user} {
		v := serverView(tok, gs.ID)
		blocked, _ := v["entryBlocked"].(map[string]interface{})
		if blocked["ss2022"] == nil || blocked["vless_reality_vision"] == nil || blocked["snell"] != nil || blocked["mieru"] != nil {
			t.Fatalf("entryBlocked: %v", v["entryBlocked"])
		}
		if !strings.Contains(blocked["ss2022"].(string), "只放行 Snell / Mieru") {
			t.Fatalf("reason: %v", blocked["ss2022"])
		}
		if jsonText(v["labelledEntries"]) != `[{"carrier":"移动","host":"120.253.251.146"},{"carrier":"电信","host":"114.28.144.72"}]` {
			t.Fatalf("labelledEntries: %s", jsonText(v["labelledEntries"]))
		}
		if tok == user && v["entryGatewayIssues"] != nil {
			t.Fatal("user sees the admin issues")
		}
		if tok == admin && !strings.Contains(jsonText(v["entryGatewayIssues"]), "开着 SS2022") {
			t.Fatalf("admin issues: %s", jsonText(v["entryGatewayIssues"]))
		}
	}
	if v := serverView(admin, osrv.ID); v["entryBlocked"] != nil || v["labelledEntries"] != nil {
		t.Fatalf("unlimited server: %v %v", v["entryBlocked"], v["labelledEntries"])
	}

	// 5. Landing nodes: SS2022 refused on the limited server, Snell fine.
	createNode := func(serverID int64, name, protocol string) response.R {
		t.Helper()
		return call(user, "/api/v1/landing/node/create", map[string]interface{}{"landingServerId": serverID, "name": name, "protocol": protocol})
	}
	if out := createNode(gs.ID, "沪港-ss", "ss2022"); out.Code == 0 || !strings.Contains(out.Msg, "入口网关会拦截 SS2022") {
		t.Fatalf("ss2022 on the gateway: %+v", out)
	}
	out := createNode(gs.ID, "沪港-snell", "snell")
	if out.Code != 0 {
		t.Fatalf("snell on the gateway: %+v", out)
	}
	snellID := int64(out.Data.(map[string]interface{})["id"].(float64))
	if out := createNode(osrv.ID, "dmit-ss", "ss2022"); out.Code != 0 {
		t.Fatalf("ss2022 elsewhere: %+v", out)
	}
	var dmitSS model.LandingNode
	if err := r.DB().Where("name = ?", "dmit-ss").First(&dmitSS).Error; err != nil {
		t.Fatal(err)
	}

	// 6. 直连 per tagged entry: 移动 (the server's host) first, then 电信.
	out = call(user, "/api/v1/landing/node/links", map[string]interface{}{"id": snellID})
	if out.Code != 0 {
		t.Fatalf("links: %+v", out)
	}
	var links []repo.LandingLink
	_ = json.Unmarshal([]byte(jsonText(out.Data)), &links)
	if len(links) != 2 || links[0].Kind != "direct" || links[1].Kind != "direct" || links[0].EntryLabel == nil || links[0].EntryLabel.Carrier != "移动" ||
		links[1].EntryLabel == nil || links[1].EntryLabel.Carrier != "电信" || !strings.Contains(links[0].Clash, "120.253.251.146") || !strings.Contains(links[1].Clash, "114.28.144.72") ||
		!strings.Contains(links[1].Clash, "沪港-snell 电信") {
		t.Fatalf("direct links: %s", jsonText(out.Data))
	}
	// The other landing keeps its single 直连.
	if out := call(user, "/api/v1/landing/node/links", map[string]interface{}{"id": dmitSS.ID}); out.Code != 0 || len(out.Data.([]interface{})) != 1 {
		t.Fatalf("plain links: %+v", out)
	}

	// 7. Server save: a newly enabled blocked protocol is refused; keeping
	// the old SS2022 is allowed.
	saveBody := func(protocols []string) map[string]interface{} {
		current, _ := r.GetLandingServer(gs.ID)
		raw, _ := json.Marshal(current)
		m := map[string]interface{}{}
		_ = json.Unmarshal(raw, &m)
		m["protocols"], m["realityServerNames"], m["userGroupIds"] = protocols, []string{"www.lovelive-anime.jp"}, []int64{}
		return m
	}
	if out := call(admin, "/api/v1/landing/server/save", saveBody([]string{"ss2022", "vless_reality_vision", "snell", "mieru"})); out.Code == 0 || !strings.Contains(out.Msg, "入口网关会拦截 VLESS Reality") {
		t.Fatalf("enable reality on the gateway: %+v", out)
	}
	if out := call(admin, "/api/v1/landing/server/save", saveBody([]string{"ss2022", "snell", "mieru"})); out.Code != 0 {
		t.Fatalf("keep ss2022: %+v", out)
	}

	// 8. Tunnels: a hop entering the limited node must use 「TCP」.
	tunnelBody := func(name string, exitID int64, protocol string) map[string]interface{} {
		return map[string]interface{}{"name": name, "type": 2, "flow": 1, "status": 1,
			"inNodeId":  []interface{}{map[string]interface{}{"nodeId": entry.ID, "protocol": "tls"}},
			"outNodeId": []interface{}{map[string]interface{}{"nodeId": exitID, "protocol": protocol}}}
	}
	if out := call(admin, "/api/v1/tunnel/create", tunnelBody("gz→沪港 tls", gw.ID, "tls")); out.Code == 0 || !strings.Contains(out.Msg, "入口网关会拦截 TLS 隧道") {
		t.Fatalf("tls hop into the gateway: %+v", out)
	}
	if out := call(admin, "/api/v1/tunnel/create", tunnelBody("gz→沪港", gw.ID, "tcp")); out.Code != 0 {
		t.Fatalf("tcp hop into the gateway: %+v", out)
	}
	// An existing violating tunnel (made before the limit) stays editable.
	legacy := model.Tunnel{Name: "legacy tls", TrafficRatio: 1, Type: 2, Protocol: "tls", Flow: 1, CreatedTime: now, UpdatedTime: now, Status: 1}
	if err := r.DB().Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	for _, ct := range []model.ChainTunnel{
		{TunnelID: legacy.ID, ChainType: "1", NodeID: entry.ID, Port: sql.NullInt64{Int64: 20011, Valid: true}, Strategy: ns("round"), Inx: sql.NullInt64{Int64: 1, Valid: true}, Protocol: ns("tls")},
		{TunnelID: legacy.ID, ChainType: "3", NodeID: gw.ID, Port: sql.NullInt64{Int64: 1011, Valid: true}, Strategy: ns("round"), Inx: sql.NullInt64{Int64: 1, Valid: true}, Protocol: ns("tls")},
	} {
		c := ct
		if err := r.DB().Create(&c).Error; err != nil {
			t.Fatal(err)
		}
	}
	upd := tunnelBody("legacy tls (renamed)", gw.ID, "tls")
	upd["id"] = legacy.ID
	if out := call(admin, "/api/v1/tunnel/update", upd); out.Code != 0 {
		t.Fatalf("legacy tunnel edit: %+v", out)
	}
	// A tunnel entering AT the limited node (rules: the client protocol passes it).
	entryTunnel := model.Tunnel{Name: "沪港入口", TrafficRatio: 1, Type: 1, Protocol: "tls", Flow: 99999, CreatedTime: now, UpdatedTime: now, Status: 1, InIP: ns("120.253.251.146,114.28.144.72")}
	if err := r.DB().Create(&entryTunnel).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Create(&model.ChainTunnel{TunnelID: entryTunnel.ID, ChainType: "1", NodeID: gw.ID, Port: sql.NullInt64{Int64: 1020, Valid: true}, Strategy: ns("round"), Inx: sql.NullInt64{Int64: 1, Valid: true}, Protocol: ns("tls")}).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Create(&model.UserTunnel{UserID: uid, TunnelID: entryTunnel.ID, Num: 99, Flow: 99999, FlowResetTime: 1, ExpTime: now + 86400000*365, Status: 1}).Error; err != nil {
		t.Fatal(err)
	}
	stop := startMockNodeSession(t, server.URL, gw.Secret)
	t.Cleanup(stop)

	// 9. Admin tunnel list: the legacy hop is flagged; entries are tagged.
	out = call(admin, "/api/v1/tunnel/list", map[string]interface{}{})
	if out.Code != 0 {
		t.Fatalf("tunnel list: %+v", out)
	}
	seenHop, seenLabels := false, false
	for _, it := range out.Data.([]interface{}) {
		m := it.(map[string]interface{})
		switch int64(m["id"].(float64)) {
		case legacy.ID:
			seenHop = strings.Contains(jsonText(m["gatewayHopIssues"]), "入口网关会拦截 TLS 隧道")
		case entryTunnel.ID:
			seenLabels = jsonText(m["inIpLabels"]) == `{"114.28.144.72":{"carrier":"电信"},"120.253.251.146":{"carrier":"移动"}}`
		}
	}
	if !seenHop || !seenLabels {
		t.Fatalf("tunnel list hop %v labels %v: %s", seenHop, seenLabels, jsonText(out.Data))
	}

	// 10. Rules on the tunnel entering at the limited node: the user's picker
	// knows what is blocked; SS2022 refused (any mode), Snell fine.
	out = call(user, "/api/v1/tunnel/user/tunnel", map[string]interface{}{})
	if out.Code != 0 || !strings.Contains(jsonText(out.Data), "隧道入口「Nobrand IPLC 沪港」的网关会拦截 SS2022") {
		t.Fatalf("user tunnel list lacks gatewayBlocked: %s", jsonText(out.Data))
	}
	createRule := func(name string, extra map[string]interface{}) response.R {
		body := map[string]interface{}{"tunnelId": entryTunnel.ID, "name": name, "strategy": "fifo"}
		for k, v := range extra {
			body[k] = v
		}
		return call(user, "/api/v1/forward/create", body)
	}
	// A landing node the user owns on the other server, protocol SS2022.
	if out := createRule("via 沪港 → dmit ss", map[string]interface{}{"landingNodeId": dmitSS.ID}); out.Code == 0 || !strings.Contains(out.Msg, "网关会拦截 SS2022") {
		t.Fatalf("ss2022 rule through the gateway: %+v", out)
	}
	if out := createRule("via 沪港 → new ss", map[string]interface{}{"landingServerId": osrv.ID, "landingProtocol": "ss2022"}); out.Code == 0 || !strings.Contains(out.Msg, "网关会拦截 SS2022") {
		t.Fatalf("new ss2022 landing rule through the gateway: %+v", out)
	}
	if out := createRule("via 沪港 typed", map[string]interface{}{"remoteAddr": "198.51.100.9:443"}); out.Code != 0 {
		t.Fatalf("typed target refused: %+v", out)
	}
	// 11. Admin ⚠ list on the node: the SS2022 server protocol + legacy hop.
	m := listed(admin)
	issues := jsonText(m["entryGatewayIssues"])
	if !strings.Contains(issues, "开着 SS2022") || !strings.Contains(issues, "legacy tls (renamed)") {
		t.Fatalf("node issues: %s", issues)
	}
	// Rules show their entry tags (plan 321 path).
	out = call(user, "/api/v1/forward/list", map[string]interface{}{})
	if out.Code != 0 || !strings.Contains(jsonText(out.Data), `"entryLabels":{"114.28.144.72":{"carrier":"电信"},"120.253.251.146":{"carrier":"移动"}}`) {
		t.Fatalf("forward entry labels: %s", jsonText(out.Data))
	}

	// 12. Subscription pool: one 直连 per tagged entry (the first keeps the
	// old key), and a rule entering through both entries is named 移动 / 电信
	// instead of ①②. (The rule is pointed at the Snell node in the DB: the
	// API refuses mainland targets, which is not what this checks.)
	if err := r.DB().Model(&model.Forward{}).Where("name = ?", "via 沪港 typed").Updates(map[string]interface{}{"landing_node_id": snellID}).Error; err != nil {
		t.Fatal(err)
	}
	out = call(user, "/api/v1/sub/pool", map[string]interface{}{})
	pool := jsonText(out.Data)
	for _, want := range []string{
		`"key":"l:` + jsonText(snellID) + `","name":"沪港-snell（直连 移动）"`,
		`"key":"l:` + jsonText(snellID) + `:114.28.144.72","name":"沪港-snell（直连 电信）"`,
		`via 沪港 typed · Nobrand IPLC 沪港 移动`,
		`via 沪港 typed · Nobrand IPLC 沪港 电信`,
	} {
		if out.Code != 0 || !strings.Contains(pool, want) {
			t.Fatalf("sub pool lacks %s: %s", want, pool)
		}
	}
}

func jsonText(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}
