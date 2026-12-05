package handler

import (
	"container/list"
	"context"
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-backend/internal/clientip"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/model"
	"go-backend/internal/sublink"

	"rsc.io/qr"
)

// Render cache: per (token, format) for 60 s, bounded by entries and bytes.
const (
	subCacheEntries = 256
	subCacheBytes   = 16 << 20
	subRenderTTL    = 60 * time.Second
	subPullMarkGap  = 60 * time.Second
)

type subRender struct {
	key   string
	body  []byte
	nodes int
	// leikwan (plan 276, F03): the owner's 利群 nodes in this body — only a
	// pull that carries at least one ends a 换主入口 grace.
	leikwan int
	// lkNamed (plan 370): those nodes carry the owner's fixed entry name, so
	// the pull does not end a 换主入口 grace (the address never changed).
	lkNamed bool
	subID   int64
	userID  int64
	at      time.Time
}

type subRenderCache struct {
	mu    sync.Mutex
	ll    *list.List
	m     map[string]*list.Element
	bytes int
	max   int
	maxB  int
	ttl   time.Duration
	now   func() time.Time
}

func newSubRenderCache(max, maxBytes int, ttl time.Duration) *subRenderCache {
	return &subRenderCache{ll: list.New(), m: map[string]*list.Element{}, max: max, maxB: maxBytes, ttl: ttl, now: time.Now}
}

func (c *subRenderCache) get(key string) *subRender {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.m[key]
	if !ok {
		return nil
	}
	v := el.Value.(*subRender)
	if c.now().Sub(v.at) > c.ttl {
		c.removeLocked(el)
		return nil
	}
	c.ll.MoveToFront(el)
	return v
}

func (c *subRenderCache) put(v *subRender) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.m[v.key]; ok {
		c.removeLocked(el)
	}
	if len(v.body) > c.maxB {
		return
	}
	c.m[v.key] = c.ll.PushFront(v)
	c.bytes += len(v.body)
	for c.ll.Len() > c.max || c.bytes > c.maxB {
		c.removeLocked(c.ll.Back())
	}
}

func (c *subRenderCache) removeLocked(el *list.Element) {
	v := el.Value.(*subRender)
	c.ll.Remove(el)
	delete(c.m, v.key)
	c.bytes -= len(v.body)
}

func (c *subRenderCache) purge(match func(*subRender) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for el := c.ll.Front(); el != nil; {
		next := el.Next()
		if match(el.Value.(*subRender)) {
			c.removeLocked(el)
		}
		el = next
	}
}

func (c *subRenderCache) purgeSub(id int64) {
	c.purge(func(v *subRender) bool { return v.subID == id })
}

func (c *subRenderCache) purgeUser(id int64) {
	c.purge(func(v *subRender) bool { return v.userID == id })
}

func (c *subRenderCache) stats() (int, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ll.Len(), c.bytes
}

// Render flavours of one format (part of the cache key).
const (
	subFlavorStash     = "stash"     // Clash without what Stash cannot load
	subFlavorSurfboard = "surfboard" // Surge profile limited to Surfboard
)

// Plan 193 burst guard: cold renders (cache misses) run at most
// subRenderSlots at a time; a pull waits at most subRenderWait for a slot and
// at most subRenderWaiters pulls wait at all, the rest get 503 at once.
const (
	subRenderSlots   = 3
	subRenderWaiters = 16
)

var subRenderWait = 3 * time.Second // var: tests shorten it

var errSubBusy = errors.New("sub link: render busy")

// subRenderSlot takes a cold-render slot; release must be called when ok.
func (st *subLinkState) subRenderSlot(ctx context.Context) (release func(), ok bool) {
	select {
	case st.slots <- struct{}{}:
		return func() { <-st.slots }, true
	default:
	}
	if st.waiting.Add(1) > subRenderWaiters {
		st.waiting.Add(-1)
		return nil, false
	}
	defer st.waiting.Add(-1)
	t := time.NewTimer(subRenderWait)
	defer t.Stop()
	select {
	case st.slots <- struct{}{}:
		return func() { <-st.slots }, true
	case <-t.C:
	case <-ctx.Done():
	}
	return nil, false
}

// subRenderFor renders (or reuses) a subscription in one format; "count"
// only resolves the nodes (browser page). flavor is "" or a subFlavor*.
// Stale external sources are refetched first, outside the render slot (the
// fetch is network-bound and single-flight per source); the slot covers the
// database load, resolution and generation. errSubBusy: no slot in time.
func (h *Handler) subRenderFor(ctx context.Context, s *model.UserSubscription, format, flavor, origin string, entryDomains bool) (*subRender, error) {
	st := h.subState()
	key := s.Token + "|" + format
	if flavor != "" {
		key += "|" + flavor
	}
	if !entryDomains && (format == sublink.FormatClash || format == sublink.FormatSingBox) {
		key += "|v6lit" // plan 302: NekoBox / Hiddify / unknown clients
	}
	if s.EntryLocal() {
		// Plan 297: a 手机本地 subscription renders its 利群 nodes on
		// 127.0.0.1 (the row's entry_mode; the cache is also purged on change).
		key += "|lk=local"
		ctx = subEntryCtx(ctx, s)
	}
	routing := sublink.ParseRouting(s.Routing)
	if format == sublink.FormatSingBox || len(routing) > 0 && (format == sublink.FormatClash || format == sublink.FormatSurge) {
		key += "|" + origin // plan 226 / 256: rule sets download from this origin
	}
	if v := st.cache.get(key); v != nil {
		return v, nil
	}
	refs := sublink.ParseRefs(s.Items)
	if err := h.subRefreshRefs(ctx, s.UserID, refs); err != nil {
		return nil, err
	}
	release, ok := st.subRenderSlot(ctx)
	if !ok {
		return nil, errSubBusy
	}
	defer release()
	// Another pull of the same link may have rendered it while this one waited.
	if v := st.cache.get(key); v != nil {
		return v, nil
	}
	d, err := h.subLoad(ctx, s.UserID, refs, false, false)
	if err != nil {
		return nil, err
	}
	nodes, _ := d.withNames(s).resolve(refs, model.MaxSubscriptionNodes)
	nodes = h.phoneLocalSubNodes(s, nodes) // plan 396 hook (b): 手机本地 FLVX nodes on 127.0.0.1 (off = unchanged)
	sublink.FinalizeNames(nodes)
	if entryDomains {
		nodes = sublink.UseEntryDomains(nodes)
	}
	lkNodes := 0
	for _, n := range nodes {
		if strings.HasPrefix(n.Key, "k:") {
			lkNodes++
		}
	}
	if format == sublink.FormatClash || format == sublink.FormatSingBox || format == sublink.FormatSurge {
		// Plan 261: the stored sets of link entries (and a background
		// refresh of the due ones; never waited for here).
		h.subLinkResolve(s.UserID, routing)
	}
	v := &subRender{key: key, subID: s.ID, userID: s.UserID, at: time.Now(), leikwan: lkNodes}
	v.lkNamed = lkNodes > 0 && d.leikwan != nil && d.leikwan.named
	switch format {
	case sublink.FormatSingBox:
		v.body, v.nodes = sublink.SingBoxRouted(nodes, s.RuleMode, origin, routing)
	case sublink.FormatBase64:
		v.body, v.nodes = sublink.Base64(nodes)
	case sublink.FormatSurge:
		v.body, v.nodes = sublink.SurgeRouted(nodes, s.RuleMode, flavor == subFlavorSurfboard, routing, origin)
	case sublink.FormatLoon:
		v.body, v.nodes = sublink.Loon(nodes)
	case sublink.FormatQX:
		v.body, v.nodes = sublink.QX(nodes)
	case "count":
		v.nodes = len(nodes)
	default:
		v.body, v.nodes = sublink.ClashRouted(nodes, s.RuleMode, flavor == subFlavorStash, routing, origin)
	}
	st.cache.put(v)
	return v, nil
}

// subEntryClashLabels: Clash-format clients that run mihomo (or Stash) and
// therefore resolve AAAA-only proxy names (our Clash document needs mihomo:
// GEOSITE rules, "#group" DoH). NekoBox only imports the proxies and resolves
// server names with its own IPv6 setting (off by default → IPv4 only).
var subEntryClashLabels = map[string]bool{
	"Stash": true, "Clash Verge": true, "FlClash": true, "Clash Nyanpasu": true, "Clash for Android": true,
	"ClashX": true, "Clash Meta": true, "mihomo": true, "Clash": true,
}

// subEntryDomains (plan 302): whether this pull writes IPv6-only entry
// domains (else their current IPv6, as before the domain): mihomo / Stash
// Clash and the official sing-box apps.
func subEntryDomains(format string, client sublink.Client) bool {
	switch format {
	case sublink.FormatClash:
		return subEntryClashLabels[client.Label]
	case sublink.FormatSingBox:
		return client.Label == "sing-box"
	}
	return false
}

func subPlain(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if code == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "60")
	}
	if code == http.StatusServiceUnavailable {
		w.Header().Set("Retry-After", "5")
	}
	w.WriteHeader(code)
	_, _ = w.Write([]byte(msg))
}

// queryFormat maps ?t= to a format ("" = not given / unknown). surfboard is
// the Surge format in its Surfboard flavour.
func queryFormat(t string) (format string, surfboard bool) {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "clash", "mihomo", "stash":
		return sublink.FormatClash, false
	case "singbox", "sing-box":
		return sublink.FormatSingBox, false
	case "base64", "v2ray", "shadowrocket":
		return sublink.FormatBase64, false
	case "surge":
		return sublink.FormatSurge, false
	case "surfboard":
		return sublink.FormatSurge, true
	case "loon":
		return sublink.FormatLoon, false
	case "qx", "quanx", "quantumultx":
		return sublink.FormatQX, false
	}
	return "", false
}

// subPublicURL is the address of a subscription as the client requested it:
// scheme from the TLS state, X-Forwarded-Proto (nginx passes cloudflared's
// value through for /s/) or Cloudflare's CF-Visitor, host as requested.
// query is appended as is ("" for none).
func subPublicURL(r *http.Request, token, query string) string {
	link := subPublicOrigin(r) + "/s/" + token
	if query != "" {
		link += "?" + query
	}
	return link
}

// subPublicOrigin is scheme://host of the panel as the client reached it.
func subPublicOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if p := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); p == "https" || p == "http" {
		scheme = p
	} else if v := r.Header.Get("CF-Visitor"); strings.Contains(v, `"https"`) {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// subPublic serves GET /s/<token> without login. Nothing is logged per
// pull (the token is the secret); refusals are summarized once a minute.
func (h *Handler) subPublic(w http.ResponseWriter, r *http.Request) {
	middleware.SuppressRequestLog(w)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		subPlain(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	st := h.subState()
	if !h.subLinkEnabled() {
		subPlain(w, http.StatusForbidden, "订阅功能已关闭")
		return
	}
	ipKey := clientip.LimitKey(r)
	if !st.missRL.Take(ipKey) {
		st.refusals.Note("ip")
		subPlain(w, http.StatusTooManyRequests, "请求太频繁，请稍后再试")
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/s/")
	if !sublink.ValidToken(token) {
		st.refusals.Note("bad_token")
		http.NotFound(w, r)
		return
	}
	s, err := h.repo.GetSubscriptionByToken(token)
	if err != nil {
		st.missRL.Refund(ipKey)
		subPlain(w, http.StatusServiceUnavailable, "暂时不可用，请稍后再试")
		return
	}
	if s == nil {
		st.refusals.Note("unknown_token")
		http.NotFound(w, r)
		return
	}
	st.missRL.Refund(ipKey)
	if !st.tokenRL.Take(strconv.FormatInt(s.ID, 10)) {
		st.refusals.Note("per_token")
		subPlain(w, http.StatusTooManyRequests, "拉取太频繁（每小时最多 60 次），请稍后再试")
		return
	}
	user, err := h.repo.GetUserByID(s.UserID)
	if err != nil {
		subPlain(w, http.StatusServiceUnavailable, "暂时不可用，请稍后再试")
		return
	}
	now := time.Now()
	if user == nil || user.Status == 0 || (user.ExpTime > 0 && user.ExpTime < now.UnixMilli()) {
		subPlain(w, http.StatusForbidden, "账号已停用或已到期")
		return
	}
	client := sublink.DetectClient(r.Header.Get("User-Agent"))
	tParam := strings.TrimSpace(r.URL.Query().Get("t"))
	format, surfboard := queryFormat(tParam)
	fromQuery := format != ""
	if format == "" && client.Browser {
		h.subPage(w, r, s)
		return
	}
	if format == "" {
		// The saved choice (auto | clash | singbox | base64), auto = by UA.
		format = s.Format
		if format == sublink.FormatAuto || !sublink.ValidFormat(format) {
			format = client.Format
		}
	}
	flavor := ""
	switch {
	case format == sublink.FormatClash && client.Stash:
		flavor = subFlavorStash
	case format == sublink.FormatSurge && (surfboard || client.Surfboard):
		flavor = subFlavorSurfboard
	}
	v, err := h.subRenderFor(r.Context(), s, format, flavor, subPublicOrigin(r), subEntryDomains(format, client))
	if err != nil {
		if errors.Is(err, errSubBusy) {
			st.refusals.Note("busy")
			subPlain(w, http.StatusServiceUnavailable, "服务器繁忙，请过几秒再更新订阅")
			return
		}
		subPlain(w, http.StatusServiceUnavailable, "暂时不可用，请稍后再试")
		return
	}
	body := v.body
	if format == sublink.FormatSurge {
		// The managed-config line names the exact URL the client pulled (incl.
		// a valid ?t=) so updates come back to the same format; it is not part
		// of the cached body (it depends on the request).
		query := ""
		if fromQuery {
			query = "t=" + url.QueryEscape(strings.ToLower(tParam))
		}
		line := sublink.SurgeManagedLine(subPublicURL(r, s.Token, query))
		body = make([]byte, 0, len(line)+len(v.body))
		body = append(append(body, line...), v.body...)
	}
	const giga = int64(1024 * 1024 * 1024)
	info := "upload=0; download=" + strconv.FormatInt(user.InFlow+user.OutFlow, 10) + "; total=" + strconv.FormatInt(user.Flow*giga, 10)
	if user.ExpTime > 0 {
		info += "; expire=" + strconv.FormatInt(user.ExpTime/1000, 10)
	}
	ext, ctype := ".yaml", "text/yaml; charset=utf-8"
	switch format {
	case sublink.FormatSingBox:
		ext, ctype = ".json", "application/json; charset=utf-8"
	case sublink.FormatBase64, sublink.FormatLoon, sublink.FormatQX:
		ext, ctype = ".txt", "text/plain; charset=utf-8"
	case sublink.FormatSurge:
		ext, ctype = ".conf", "text/plain; charset=utf-8"
	}
	hd := w.Header()
	hd.Set("Content-Type", ctype)
	hd.Set("Cache-Control", "no-store")
	hd.Set("subscription-userinfo", info)
	hd.Set("profile-update-interval", "12")
	title := subClientTitle(s)
	hd.Set("profile-title", "base64:"+base64.StdEncoding.EncodeToString([]byte(title)))
	hd.Set("content-disposition", "attachment; filename=\"flvx"+ext+"\"; filename*=UTF-8''"+url.PathEscape(title+ext))
	hd.Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
	h.subMarkPulled(s.ID, client.Label, v.nodes, now)
	if v.leikwan > 0 && !s.EntryLocal() && !v.lkNamed {
		// plan 272: ends a 换主入口 grace (276: only with 利群 nodes; 297: not
		// from a 手机本地 sub, whose nodes are not on the new 主入口; 370: not
		// when they carry the fixed entry name — its DNS decides the grace)
		h.leiKwanSubPulled(s.UserID, now)
	}
}

// subMarkPulled writes the card's 「最近拉取」 at most once a minute per
// subscription (memory check first, then a conditional update).
func (h *Handler) subMarkPulled(id int64, client string, nodes int, now time.Time) {
	st := h.subState()
	st.mu.Lock()
	if at, ok := st.marked[id]; ok && now.Sub(at) < subPullMarkGap {
		st.mu.Unlock()
		return
	}
	if len(st.marked) >= 4096 {
		for k, at := range st.marked {
			if now.Sub(at) >= subPullMarkGap {
				delete(st.marked, k)
			}
		}
	}
	st.marked[id] = now
	st.mu.Unlock()
	_ = h.repo.MarkSubscriptionPulled(id, now.UnixMilli(), client, nodes, subPullMarkGap)
}

var subPageTmpl = template.Must(template.New("sub").Parse(`<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex"><title>{{.Name}} · 订阅</title>
<style>
body{margin:0;background:#eef1f4;color:#1f2937;font:15px/1.6 -apple-system,"PingFang SC","Noto Sans SC","Microsoft YaHei",sans-serif}
.card{max-width:440px;margin:32px auto;background:#fff;border-radius:18px;padding:22px;box-shadow:0 0 0 1px #e6e9ee}
h1{font-size:20px;margin:0 0 4px}.muted{color:#6b7280;font-size:13px}
.pill{display:inline-block;border-radius:999px;padding:0 10px;font-size:12px;font-weight:600;background:rgba(34,197,94,.15);color:#15803d}
.url{margin:14px 0 8px;background:#f1f5f9;border-radius:10px;padding:9px 11px;font:12.5px ui-monospace,Menlo,monospace;word-break:break-all}
button{border:0;border-radius:10px;padding:8px 14px;font-weight:600;background:#16a34a;color:#fff;font-size:14px;cursor:pointer}
.qr{text-align:center;margin:16px 0 6px}.qr img{width:220px;height:220px;image-rendering:pixelated}
ul{padding-left:18px;margin:6px 0 0}li{margin:3px 0}
@media (max-width:480px){.card{margin:14px 12px;padding:18px}}
@media (prefers-color-scheme:dark){body{background:#0f172a;color:#e5e7eb}.card{background:#111827;box-shadow:0 0 0 1px #1f2937}.url{background:#1f2937}.muted{color:#9ca3af}.pill{color:#86efac}}
</style></head><body><div class="card">
<h1>{{.Name}}</h1><div class="muted"><span class="pill">{{.Count}} 个节点</span> · 这是一条代理订阅链接，请在客户端里导入</div>
<div class="url" id="u">{{.URL}}</div>
<button type="button" onclick="navigator.clipboard&&navigator.clipboard.writeText(document.getElementById('u').textContent).then(function(){this.textContent='已复制'}.bind(this))">复制订阅链接</button>
{{if .QR}}<div class="qr"><img alt="订阅二维码" src="{{.QR}}"></div><div class="muted" style="text-align:center">手机客户端扫码导入</div>{{end}}
<p class="muted" style="margin-top:16px">怎么导入（链接会自动识别客户端）：</p>
<ul class="muted">
<li>Clash Verge / mihomo / Stash：订阅 → 新建 → 粘贴链接</li>
<li>sing-box（SFA / SFI / SFM）：配置 → 新建 → 远程 → 粘贴链接</li>
<li>Shadowrocket / v2rayN / v2rayNG：添加订阅 → 粘贴链接或扫码</li>
<li>Surge / Surfboard：从 URL 下载配置 → 粘贴链接</li>
<li>Loon / Quantumult X：订阅节点（节点资源）→ 添加 → 粘贴链接</li>
</ul>
<p class="muted">链接就是你的密码，不要发给别人；泄露了请在面板「订阅」里重置。</p>
</div></body></html>`))

// subPage is the small page a browser gets: name, node count, the link and
// a QR code. No node secrets.
func (h *Handler) subPage(w http.ResponseWriter, r *http.Request, s *model.UserSubscription) {
	v, err := h.subRenderFor(r.Context(), s, "count", "", "", false)
	count := 0
	if err == nil {
		count = v.nodes
	}
	link := subPublicURL(r, s.Token, "")
	data := map[string]interface{}{"Name": subClientTitle(s), "Count": count, "URL": link}
	if code, err := qr.Encode(link, qr.M); err == nil {
		code.Scale = 6
		data["QR"] = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()))
	}
	hd := w.Header()
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Cache-Control", "no-store")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("X-Robots-Tag", "noindex")
	hd.Set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'")
	_ = subPageTmpl.Execute(w, data)
}
