package handler

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/linechain"
	"go-backend/internal/store/model"
	"go-backend/internal/sublink"
)

// Plan 396 — subscriptions.
//
// A subscription made for the phone (entry_mode = local, 「手机本地」) already
// renders its 利群 nodes on 127.0.0.1 (plan 297). With the module on and the
// owner allowed (and owning a registered phone, plan 397), its FLVX forward
// nodes whose entry has phone access (agent listening, not excluded) move to
// 127.0.0.1:<phone port> as well; names stay (plan 315). Browser / desktop
// subscriptions (entry_mode main) are never touched. No domain → 127.0.0.1
// trick anywhere (resolvers filter rebinding).

const (
	plLocalHost    = "127.0.0.1"
	plSubAutoKind  = "phone_local"
	plSubName      = "手机本地转发"
	plSubMaxRefs   = 100
	errPlModuleOff = "手机本地未开启"
)

func errInvalid(msg string) error { return errors.New(msg) }

// phoneLocalSubNodes — HOOK (b), in subRenderFor after resolve. Off, a main
// subscription or a user not allowed → nodes unchanged (same slice).
func (h *Handler) phoneLocalSubNodes(s *model.UserSubscription, nodes []sublink.Node) []sublink.Node {
	if h == nil || s == nil || !s.EntryLocal() || len(nodes) == 0 {
		return nodes
	}
	any := false
	for i := range nodes {
		if strings.HasPrefix(nodes[i].Key, "f:") {
			any = true
			break
		}
	}
	if !any {
		return nodes
	}
	set := h.plSettings()
	if !set.allowed(s.UserID) {
		return nodes
	}
	// Plan 397 safety gate: only an owner whose App registered a phone
	// (1.0.13+, holds a phone credential) gets 127.0.0.1 forward nodes. Users
	// on App ≤ 1.0.12 (no phone listener) keep the fork.205 bytes.
	if devs, err := h.repo.ListPhoneLocalDevices([]int64{s.UserID}); err != nil || len(devs) == 0 {
		return nodes
	}
	v, err := h.plView(s.UserID, set)
	if err != nil {
		return nodes
	}
	var out []sublink.Node
	for i := range nodes {
		fid, ok := plForwardOfKey(nodes[i].Key)
		if !ok {
			continue
		}
		if _, has := v.phone[fid]; !has {
			continue // its entry has no phone access: the server address stays
		}
		row, has := v.fRows[fid]
		if !has || row.LocalPort <= 0 {
			continue
		}
		if out == nil {
			out = append([]sublink.Node(nil), nodes...)
		}
		out[i] = plRehostNode(nodes[i], row.LocalPort)
	}
	if out == nil {
		return nodes
	}
	return out
}

// plForwardOfKey: "f:<forwardId>:<entry>" → forward id.
func plForwardOfKey(key string) (int64, bool) {
	if !strings.HasPrefix(key, "f:") {
		return 0, false
	}
	rest := key[2:]
	if i := strings.IndexByte(rest, ':'); i > 0 {
		rest = rest[:i]
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	return id, err == nil && id > 0
}

// plRehostNode: the node on 127.0.0.1:port (TLS server name / WS host keep
// the old name when the server was a name).
func plRehostNode(n sublink.Node, port int) sublink.Node {
	oldHost := ""
	if n.Extra != nil {
		e := *n.Extra
		oldHost = strings.Trim(e.Server, "[]")
		if e.SNI == "" && oldHost != "" && net.ParseIP(oldHost) == nil {
			e.SNI = oldHost
		}
		e.Server, e.Port = plLocalHost, port
		n.Extra = &e
	} else {
		oldHost = strings.Trim(n.Up.Server, "[]")
		n.Up = linechain.Rehost(n.Up, plLocalHost, port)
	}
	n.URI = plRehostURI(n.URI, oldHost, port)
	n.EntryDomain, n.AAAAOnly = "", false
	return n
}

// plRehostURI replaces the authority's host:port of a share link in place
// (everything else byte for byte). vmess:// (base64 JSON) is rewritten field
// by field; anything else unknown → "" (the renderer builds the link from
// the node itself).
func plRehostURI(uri, oldHost string, port int) string {
	if uri == "" {
		return ""
	}
	newAuth := net.JoinHostPort(plLocalHost, strconv.Itoa(port))
	scheme, rest, ok := strings.Cut(uri, "://")
	if !ok {
		return ""
	}
	if strings.EqualFold(scheme, "vmess") {
		body := rest
		frag := ""
		if i := strings.IndexByte(body, '#'); i >= 0 {
			body, frag = body[:i], body[i:]
		}
		raw, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			if raw, err = base64.RawStdEncoding.DecodeString(body); err != nil {
				return ""
			}
		}
		var m map[string]interface{}
		if json.Unmarshal(raw, &m) != nil {
			return ""
		}
		if sni, _ := m["sni"].(string); sni == "" && oldHost != "" && net.ParseIP(oldHost) == nil {
			if tlsOn, _ := m["tls"].(string); tlsOn == "tls" {
				m["sni"] = oldHost
			}
		}
		if h, _ := m["host"].(string); h == "" && oldHost != "" && net.ParseIP(oldHost) == nil {
			m["host"] = oldHost
		}
		m["add"], m["port"] = plLocalHost, strconv.Itoa(port)
		b, err := json.Marshal(m)
		if err != nil {
			return ""
		}
		return scheme + "://" + base64.StdEncoding.EncodeToString(b) + frag
	}
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	auth := rest[:end]
	at := strings.LastIndexByte(auth, '@')
	hostport := auth[at+1:]
	if _, p, err := net.SplitHostPort(hostport); err != nil || p == "" {
		return ""
	}
	tail := rest[end:]
	if oldHost != "" && net.ParseIP(oldHost) == nil && plURINeedsSNI(scheme, tail) {
		tail = plAddQuery(tail, "sni", oldHost)
	}
	return scheme + "://" + auth[:at+1] + newAuth + tail
}

// plURINeedsSNI: a TLS link without its own server name (the client would
// send 127.0.0.1).
func plURINeedsSNI(scheme, tail string) bool {
	q := tail
	if i := strings.IndexByte(q, '#'); i >= 0 {
		q = q[:i]
	}
	if strings.Contains(q, "sni=") || strings.Contains(q, "peer=") || strings.Contains(q, "servername=") {
		return false
	}
	switch strings.ToLower(scheme) {
	case "trojan", "anytls", "hysteria2", "hy2", "tuic":
		return true
	}
	return strings.Contains(q, "security=tls")
}

func plAddQuery(tail, k, v string) string {
	frag := ""
	if i := strings.IndexByte(tail, '#'); i >= 0 {
		tail, frag = tail[:i], tail[i:]
	}
	sep := "?"
	if strings.Contains(tail, "?") {
		sep = "&"
	}
	return tail + sep + k + "=" + v + frag
}

// ---- 手机本地订阅 (App) ----------------------------------------------------------

// plSubAPI: the user's 「手机本地转发」 subscription — "get" (none = null) or
// "create" (create / sync: every forward with phone access, fixed names).
func (h *Handler) plSubAPI(w http.ResponseWriter, r *http.Request, uid int64, _ int) {
	var req struct {
		Action string `json:"action"`
	}
	if err := plDecode(r, &req); err != nil {
		subFail(w, err)
		return
	}
	if !h.subLinkEnabled() {
		subFail(w, errors.New("订阅功能已被管理员关闭"))
		return
	}
	set := h.plSettings()
	if !set.allowed(uid) {
		subFail(w, errors.New(errPlModuleOff))
		return
	}
	s, err := h.plSyncSub(r, uid, set, req.Action == "create")
	if err != nil {
		subFail(w, err)
		return
	}
	if s == nil {
		response.WriteJSON(w, response.OK(map[string]interface{}{"sub": nil}))
		return
	}
	response.WriteJSON(w, response.OK(map[string]interface{}{"sub": map[string]interface{}{"id": s.ID, "name": s.Name, "token": s.Token,
		"entryMode": model.SubEntryLocal, "nodes": len(sublink.ParseRefs(s.Items))}}))
}

// plSyncSub: the user's auto 手机本地 subscription with items = their forwards
// that have phone access (one ref each, the phone entry's link). create =
// make it when missing; an existing one is synced (items only).
func (h *Handler) plSyncSub(r *http.Request, uid int64, set plSettings, create bool) (*model.UserSubscription, error) {
	subs, err := h.repo.ListSubscriptions(uid)
	if err != nil {
		return nil, err
	}
	var s *model.UserSubscription
	for i := range subs {
		if subs[i].AutoKind == plSubAutoKind {
			s = &subs[i]
			break
		}
	}
	if s == nil && !create {
		return nil, nil
	}
	v, err := h.plView(uid, set)
	if err != nil {
		return nil, err
	}
	d, err := h.subLoad(r.Context(), uid, nil, true, false)
	if err != nil {
		return nil, err
	}
	var refs []sublink.Ref
	for _, id := range v.order {
		x, ok := v.phone[id]
		if !ok {
			continue
		}
		links := d.byForward[id]
		var pick *sublink.Ref
		for i := range links {
			node, _, _ := strings.Cut(links[i].Ref.Entry, "|")
			if node == strconv.FormatInt(x.NodeID, 10) {
				pick = &links[i].Ref
				break
			}
		}
		if pick == nil && len(links) > 0 {
			pick = &links[0].Ref
		}
		if pick != nil && len(refs) < plSubMaxRefs {
			refs = append(refs, *pick)
		}
	}
	items := sublink.RefsJSON(refs)
	if s != nil {
		if s.Items != items {
			if _, err := h.repo.UpdateSubscription(s.ID, uid, s.Name, s.Format, s.RuleMode, items, s.Routing); err != nil {
				return nil, err
			}
			s.Items = items
			h.subState().cache.purgeSub(s.ID)
		}
		return s, nil
	}
	token, err := sublink.NewToken()
	if err != nil {
		return nil, errors.New("生成订阅链接失败")
	}
	now := time.Now().UnixMilli()
	routing := sublink.RoutingJSON(sublink.DefaultRouting())
	ns := &model.UserSubscription{UserID: uid, Name: plSubName, Token: token, Format: sublink.FormatAuto, RuleMode: sublink.ModeCNDirect,
		Items: items, Routing: &routing, CreatedTime: now, UpdatedTime: now, AutoKind: plSubAutoKind,
		EntryMode: model.SubEntryLocal, EntryNames: lkFixedNames()}
	if err := h.repo.CreateSubscription(ns, 0); err != nil {
		return nil, errors.New("创建手机本地订阅失败")
	}
	return ns, nil
}
