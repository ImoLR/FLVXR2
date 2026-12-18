package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"

	"go-backend/internal/landingcustom"
	"go-backend/internal/store/model"

	"gorm.io/gorm"
)

// Plan 434 (owner 12-18): some entries sit behind a vendor gateway that judges
// the FIRST packet of every connection (Nobrand IPLC 53 / 54 / 67, measured in
// plan 431: TLS / HTTP / SOCKS / QUIC / fully random first packets are
// swallowed; Snell, Mieru and the FLVX tunnel 「TCP」 pass). The admin sets
// 「入口协议限制」 on such a node = the allow-list of what passes:
//   - landing protocols of a native landing server on the node (users dial the
//     node directly),
//   - landing protocols of rules whose tunnel ENTERS at the node (the user's
//     client protocol passes the gateway),
//   - the tunnel transport of a hop that enters the node (relay / exit).
// Pickers disable what is not allowed; saves of NEW choices are refused;
// existing landings / tunnels / rules are never changed — they get an admin ⚠
// (EntryGatewayIssues). Off (the default) = no allow-list at all.

// Entry gateway items (stored in node.entry_protocol_allow).
var (
	EntryGatewayLandingItems   = []string{"ss2022", "vless_reality_vision", landingcustom.ProtocolVLESSEnc, landingcustom.ProtocolAnyTLS, landingcustom.ProtocolSnell, landingcustom.ProtocolMieru}
	EntryGatewayTransportItems = []string{"tcp", "mtcp", "tls", "mtls", "wss", "mwss"}
	// EntryGatewayPresetNobrand: 「Nobrand 网关：仅 Snell / Mieru / TCP」 (plan 431
	// matrix; MTCP passes too but only ~15 Mbit/s — the admin may tick it).
	EntryGatewayPresetNobrand = []string{landingcustom.ProtocolSnell, landingcustom.ProtocolMieru, "tcp"}
)

var entryGatewayItemLabels = map[string]string{
	"ss2022": "SS2022", "vless_reality_vision": "VLESS Reality", landingcustom.ProtocolVLESSEnc: "VLESS Encryption",
	landingcustom.ProtocolAnyTLS: "AnyTLS", landingcustom.ProtocolSnell: "Snell", landingcustom.ProtocolMieru: "Mieru",
	"tcp": "TCP", "mtcp": "MTCP", "tls": "TLS", "mtls": "MTLS", "wss": "WSS", "mwss": "MWSS",
}

// EntryGatewayItemLabel: SS2022 / VLESS Reality / … / TCP / TLS …
func EntryGatewayItemLabel(item string) string {
	if l, ok := entryGatewayItemLabels[item]; ok {
		return l
	}
	return strings.ToUpper(item)
}

func entryGatewayItemKnown(item string) bool {
	_, ok := entryGatewayItemLabels[item]
	return ok
}

// EntryGateway is one node's 「入口协议限制」.
type EntryGateway struct {
	allow map[string]bool
}

// On: the node has an allow-list.
func (g EntryGateway) On() bool { return len(g.allow) > 0 }

// Blocks reports whether item (a landing protocol or a tunnel transport,
// "" = the tunnel default TLS) would be swallowed by the gateway.
func (g EntryGateway) Blocks(item string) bool {
	if !g.On() {
		return false
	}
	item = strings.ToLower(strings.TrimSpace(item))
	if item == "" {
		item = "tls"
	}
	return !g.allow[item]
}

// Allowed lists the allowed items of one kind in canonical order.
func (g EntryGateway) allowed(items []string) []string {
	out := []string{}
	for _, it := range items {
		if g.allow[it] {
			out = append(out, it)
		}
	}
	return out
}

// Items: every allowed item, canonical order (landing protocols first).
func (g EntryGateway) Items() []string {
	return append(g.allowed(EntryGatewayLandingItems), g.allowed(EntryGatewayTransportItems)...)
}

func entryGatewayLabels(items []string) string {
	if len(items) == 0 {
		return ""
	}
	parts := make([]string, 0, len(items))
	for _, it := range items {
		parts = append(parts, EntryGatewayItemLabel(it))
	}
	return strings.Join(parts, " / ")
}

// allowedSuffix: 「（只放行 Snell / Mieru）」 / 「（不放行任何落地协议）」.
func (g EntryGateway) allowedSuffix(items []string, none string) string {
	if l := entryGatewayLabels(g.allowed(items)); l != "" {
		return "（只放行 " + l + "）"
	}
	return "（" + none + "）"
}

// LandingBlockedMsg: why a native landing server on the node cannot run
// protocol (create dialog reason / API refusal).
func (g EntryGateway) LandingBlockedMsg(protocol string) string {
	return "这台服务器的入口网关会拦截 " + EntryGatewayItemLabel(protocol) + g.allowedSuffix(EntryGatewayLandingItems, "不放行任何落地协议")
}

// RuleBlockedMsg: why a rule entering at nodeName cannot use a landing node
// of protocol.
func (g EntryGateway) RuleBlockedMsg(nodeName, protocol string) string {
	return "隧道入口「" + nodeName + "」的网关会拦截 " + EntryGatewayItemLabel(protocol) + g.allowedSuffix(EntryGatewayLandingItems, "不放行任何落地协议")
}

// HopBlockedMsg: why a tunnel hop entering nodeName cannot use transport.
func (g EntryGateway) HopBlockedMsg(nodeName, transport string) string {
	if transport == "" {
		transport = "tls"
	}
	return "「" + nodeName + "」的入口网关会拦截 " + EntryGatewayItemLabel(transport) + " 隧道" + g.allowedSuffix(EntryGatewayTransportItems, "不放行任何隧道协议")
}

// LandingBlocked: landing protocol → reason, for the protocols the gateway
// swallows (create dialog / server settings).
func (g EntryGateway) LandingBlocked() map[string]string {
	if !g.On() {
		return nil
	}
	out := map[string]string{}
	for _, p := range EntryGatewayLandingItems {
		if g.Blocks(p) {
			out[p] = g.LandingBlockedMsg(p)
		}
	}
	return out
}

// TransportBlocked: transport → reason for a hop entering nodeName.
func (g EntryGateway) TransportBlocked(nodeName string) map[string]string {
	if !g.On() {
		return nil
	}
	out := map[string]string{}
	for _, p := range EntryGatewayTransportItems {
		if g.Blocks(p) {
			out[p] = g.HopBlockedMsg(nodeName, p)
		}
	}
	return out
}

// ParseEntryProtocolAllow reads node.entry_protocol_allow (JSON array; ""
// = off); unknown items are dropped.
func ParseEntryProtocolAllow(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var list []string
	if json.Unmarshal([]byte(raw), &list) != nil {
		return nil
	}
	set := map[string]bool{}
	for _, it := range list {
		it = strings.ToLower(strings.TrimSpace(it))
		if entryGatewayItemKnown(it) {
			set[it] = true
		}
	}
	return EntryGateway{allow: set}.Items()
}

// NodeEntryGateway: the node's 「入口协议限制」 (nil node = off).
func NodeEntryGateway(n *model.Node) EntryGateway {
	if n == nil {
		return EntryGateway{}
	}
	return EntryGatewayOf(n.EntryProtocolAllow)
}

// EntryGatewayOf parses a stored allow-list.
func EntryGatewayOf(raw string) EntryGateway {
	set := map[string]bool{}
	for _, it := range ParseEntryProtocolAllow(raw) {
		set[it] = true
	}
	return EntryGateway{allow: set}
}

// NormalizeEntryProtocolAllow validates the node dialog value (array of
// items, a JSON array string, or nil / [] / "" = off) → stored text.
func NormalizeEntryProtocolAllow(v interface{}) (string, error) {
	var list []string
	switch x := v.(type) {
	case nil:
		return "", nil
	case string:
		x = strings.TrimSpace(x)
		if x == "" {
			return "", nil
		}
		if err := json.Unmarshal([]byte(x), &list); err != nil {
			return "", errors.New("入口协议限制格式错误")
		}
	case []string:
		list = x
	case []interface{}:
		for _, it := range x {
			s, ok := it.(string)
			if !ok {
				return "", errors.New("入口协议限制格式错误")
			}
			list = append(list, s)
		}
	default:
		return "", errors.New("入口协议限制格式错误")
	}
	set := map[string]bool{}
	for _, it := range list {
		it = strings.ToLower(strings.TrimSpace(it))
		if it == "" {
			continue
		}
		if !entryGatewayItemKnown(it) {
			return "", fmt.Errorf("入口协议限制：未知协议 %s", it)
		}
		set[it] = true
	}
	if len(set) == 0 {
		return "", nil
	}
	items := EntryGateway{allow: set}.Items()
	b, _ := json.Marshal(items)
	return string(b), nil
}

// SetNodeEntryProtocolAllow stores 「入口协议限制」 ("" = off).
func (r *Repository) SetNodeEntryProtocolAllow(nodeID int64, value string) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Update("entry_protocol_allow", value).Error
}

// NodeEntryGateways loads the gateways of every node that has one (one query).
func (r *Repository) NodeEntryGateways() (map[int64]EntryGateway, map[int64]string, error) {
	out, names := map[int64]EntryGateway{}, map[int64]string{}
	if r == nil || r.db == nil {
		return out, names, nil
	}
	var rows []struct {
		ID                 int64
		Name               string
		EntryProtocolAllow string
	}
	if err := r.db.Model(&model.Node{}).Select("id", "name", "entry_protocol_allow").
		Where("entry_protocol_allow <> ''").Scan(&rows).Error; err != nil {
		return nil, nil, err
	}
	for _, rw := range rows {
		if g := EntryGatewayOf(rw.EntryProtocolAllow); g.On() {
			out[rw.ID] = g
			names[rw.ID] = rw.Name
		}
	}
	return out, names, nil
}

// TunnelEntryGatewayBlocked: landing protocol → reason for every protocol a
// gateway at one of the tunnel's entry nodes swallows (nil = none). gws /
// names come from NodeEntryGateways (lists call it once).
func (r *Repository) TunnelEntryGatewayBlocked(tunnelID int64, gws map[int64]EntryGateway, names map[int64]string) map[string]string {
	if r == nil || r.db == nil || tunnelID <= 0 || len(gws) == 0 {
		return nil
	}
	var nodeIDs []int64
	if err := r.db.Model(&model.ChainTunnel{}).Where("tunnel_id = ? AND chain_type = ?", tunnelID, "1").
		Order("inx ASC, id ASC").Pluck("node_id", &nodeIDs).Error; err != nil {
		return nil
	}
	return entryGatewayBlockedFor(nodeIDs, gws, names)
}

func entryGatewayBlockedFor(nodeIDs []int64, gws map[int64]EntryGateway, names map[int64]string) map[string]string {
	var out map[string]string
	for _, id := range nodeIDs {
		g, ok := gws[id]
		if !ok {
			continue
		}
		for _, p := range EntryGatewayLandingItems {
			if g.Blocks(p) {
				if out == nil {
					out = map[string]string{}
				}
				if _, seen := out[p]; !seen {
					out[p] = g.RuleBlockedMsg(names[id], p)
				}
			}
		}
	}
	return out
}

// TunnelEntryGatewayError: the reason a rule on tunnelID cannot use a landing
// node of protocol ("" = it passes every entry gateway).
func (r *Repository) TunnelEntryGatewayError(tunnelID int64, protocol string) string {
	gws, names, err := r.NodeEntryGateways()
	if err != nil || len(gws) == 0 {
		return ""
	}
	return r.TunnelEntryGatewayBlocked(tunnelID, gws, names)[protocol]
}

// LandingServerEntryGatewayError: why a node of protocol cannot be created on
// s ("" = fine; shared servers are never limited).
func (r *Repository) LandingServerEntryGatewayError(s *model.LandingServer, protocol string) string {
	if r == nil || r.db == nil {
		return ""
	}
	return landingServerEntryGatewayErrorTx(r.db, s, protocol)
}

// landingServerEntryGatewayErrorTx: same, inside a transaction (SQLite has one
// connection — never query outside the open tx).
func landingServerEntryGatewayErrorTx(tx *gorm.DB, s *model.LandingServer, protocol string) string {
	if tx == nil || s == nil || s.Source == "shared" || s.NodeID <= 0 {
		return ""
	}
	var n model.Node
	if err := tx.Select("id", "entry_protocol_allow").First(&n, s.NodeID).Error; err != nil {
		return ""
	}
	if g := NodeEntryGateway(&n); g.Blocks(protocol) {
		return g.LandingBlockedMsg(protocol)
	}
	return ""
}

// EntryGatewayIssue is one existing object that breaks a node's 「入口协议限制」
// (admin ⚠, never changed by the panel).
type EntryGatewayIssue struct {
	Kind string `json:"kind"` // landing_server | landing_nodes | tunnel_hop | forward
	ID   int64  `json:"id"`
	Item string `json:"item"`
	Text string `json:"text"`
}

const entryGatewayIssueCap = 30

// EntryGatewayIssues lists, per limited node, the existing landing servers /
// landing nodes / tunnel hops / rules the gateway would swallow (a handful of
// queries over the limited nodes only).
func (r *Repository) EntryGatewayIssues() (map[int64][]EntryGatewayIssue, error) {
	out := map[int64][]EntryGatewayIssue{}
	gws, names, err := r.NodeEntryGateways()
	if err != nil || len(gws) == 0 {
		return out, err
	}
	nodeIDs := make([]int64, 0, len(gws))
	for id := range gws {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Slice(nodeIDs, func(i, j int) bool { return nodeIDs[i] < nodeIDs[j] })
	add := func(nodeID int64, it EntryGatewayIssue) {
		if len(out[nodeID]) < entryGatewayIssueCap {
			out[nodeID] = append(out[nodeID], it)
		}
	}
	// 1) native landing servers on limited nodes: enabled protocols + nodes.
	var servers []model.LandingServer
	if err := r.db.Where("source <> ? AND node_id IN ?", "shared", nodeIDs).Order("id").Find(&servers).Error; err != nil {
		return nil, err
	}
	for _, s := range servers {
		g := gws[s.NodeID]
		for _, p := range ParseLandingProtocols(s.Protocols) {
			if g.Blocks(p) {
				add(s.NodeID, EntryGatewayIssue{Kind: "landing_server", ID: s.ID, Item: p,
					Text: "落地服务器「" + s.Name + "」开着 " + EntryGatewayItemLabel(p) + "（入口网关会拦截）"})
			}
		}
		var counts []struct {
			Protocol string
			N        int64
		}
		if err := r.db.Model(&model.LandingNode{}).Select("protocol, COUNT(*) AS n").
			Where("landing_server_id = ? AND status = ? AND delete_pending = ?", s.ID, "active", false).
			Group("protocol").Scan(&counts).Error; err != nil {
			return nil, err
		}
		sort.Slice(counts, func(i, j int) bool { return counts[i].Protocol < counts[j].Protocol })
		for _, c := range counts {
			if g.Blocks(c.Protocol) && c.N > 0 {
				add(s.NodeID, EntryGatewayIssue{Kind: "landing_nodes", ID: s.ID, Item: c.Protocol,
					Text: fmt.Sprintf("「%s」上有 %d 个 %s 落地节点（入口网关会拦截）", s.Name, c.N, EntryGatewayItemLabel(c.Protocol))})
			}
		}
	}
	// 2) tunnel hops entering a limited node (relay / exit rows).
	var hops []struct {
		TunnelID int64
		NodeID   int64
		Protocol string
		Name     string
	}
	if err := r.db.Table("chain_tunnel").Select("chain_tunnel.tunnel_id, chain_tunnel.node_id, chain_tunnel.protocol, tunnel.name").
		Joins("JOIN tunnel ON tunnel.id = chain_tunnel.tunnel_id").
		Where("chain_tunnel.chain_type IN ? AND chain_tunnel.node_id IN ?", []string{"2", "3"}, nodeIDs).
		Order("chain_tunnel.tunnel_id, chain_tunnel.id").Scan(&hops).Error; err != nil {
		return nil, err
	}
	for _, h := range hops {
		g := gws[h.NodeID]
		p := strings.ToLower(strings.TrimSpace(h.Protocol))
		if p == "" {
			p = "tls"
		}
		if g.Blocks(p) {
			add(h.NodeID, EntryGatewayIssue{Kind: "tunnel_hop", ID: h.TunnelID, Item: p,
				Text: "隧道「" + h.Name + "」用 " + EntryGatewayItemLabel(p) + " 进这台（入口网关会拦截）"})
		}
	}
	// 3) rules whose tunnel enters at a limited node, with a landing node.
	var rules []struct {
		ID       int64
		Name     string
		NodeID   int64
		Protocol string
	}
	if err := r.db.Table("forward").Select("forward.id, forward.name, chain_tunnel.node_id, landing_node.protocol").
		Joins("JOIN chain_tunnel ON chain_tunnel.tunnel_id = forward.tunnel_id AND chain_tunnel.chain_type = ?", "1").
		Joins("JOIN landing_node ON landing_node.id = forward.landing_node_id").
		Where("forward.landing_node_id > 0 AND chain_tunnel.node_id IN ?", nodeIDs).
		Order("forward.id").Scan(&rules).Error; err != nil {
		return nil, err
	}
	for _, f := range rules {
		if g := gws[f.NodeID]; g.Blocks(f.Protocol) {
			add(f.NodeID, EntryGatewayIssue{Kind: "forward", ID: f.ID, Item: f.Protocol,
				Text: "转发「" + f.Name + "」从这台进，落地是 " + EntryGatewayItemLabel(f.Protocol) + "（入口网关会拦截）"})
		}
	}
	_ = names
	return out, nil
}

// ParseLandingProtocols reads landing_server.protocols (JSON array).
func ParseLandingProtocols(raw string) []string {
	var list []string
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &list) != nil {
		return nil
	}
	return list
}

// ---- 入口运营商标签 for literal addresses (node.entry_carriers) ----

// Plan 321 tags entry addresses from DDNS records only; a node whose entries
// are plain IP literals (「国内入口：不用域名」, e.g. Nobrand 移动 + 电信 entries)
// has no record to carry the tag. node.entry_carriers maps the node's own
// addresses (main / IPv4 / IPv6 / 附加 IP) to ct / cu / cm and feeds the same
// LoadEntryLabels, so every place plan 321 tags shows them too.

// ParseEntryCarriers reads node.entry_carriers ({address: ct|cu|cm}).
func ParseEntryCarriers(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var m map[string]string
	if json.Unmarshal([]byte(raw), &m) != nil {
		return nil
	}
	out := map[string]string{}
	for k, v := range m {
		v = strings.ToLower(strings.TrimSpace(v))
		if k = nodeAddressKey(k); k != "" && (v == "ct" || v == "cu" || v == "cm") {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// NodeEntryAddresses: the node's own entry addresses (main, IPv4, IPv6,
// 附加 IP) in dialog order, deduplicated by nodeAddressKey.
func NodeEntryAddresses(serverIP, v4, v6, extraIPs string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, a := range append([]string{serverIP, v4, v6}, ParseNodeExtraIPs(extraIPs)...) {
		k := nodeAddressKey(a)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// NormalizeEntryCarriers validates the node dialog value ({address: code},
// "" / none / unknown address dropped) against the node's addresses.
func NormalizeEntryCarriers(v interface{}, addresses []string) (string, error) {
	m := map[string]string{}
	switch x := v.(type) {
	case nil:
		return "", nil
	case string:
		if strings.TrimSpace(x) == "" {
			return "", nil
		}
		if err := json.Unmarshal([]byte(x), &m); err != nil {
			return "", errors.New("入口运营商标签格式错误")
		}
	case map[string]interface{}:
		for k, val := range x {
			s, ok := val.(string)
			if !ok && val != nil {
				return "", errors.New("入口运营商标签格式错误")
			}
			m[k] = s
		}
	case map[string]string:
		m = x
	default:
		return "", errors.New("入口运营商标签格式错误")
	}
	own := map[string]bool{}
	for _, a := range addresses {
		own[nodeAddressKey(a)] = true
	}
	out := map[string]string{}
	for k, code := range m {
		code = strings.ToLower(strings.TrimSpace(code))
		if code == "" || code == EntryCarrierNone {
			continue
		}
		if code != "ct" && code != "cu" && code != "cm" {
			return "", errors.New("入口运营商标签只能是 电信 / 联通 / 移动")
		}
		key := nodeAddressKey(k)
		if !own[key] {
			return "", fmt.Errorf("入口运营商标签：%s 不是这台节点的地址", strings.TrimSpace(k))
		}
		out[key] = code
	}
	if len(out) == 0 {
		return "", nil
	}
	b, _ := json.Marshal(out) // map keys sorted → stable text
	return string(b), nil
}

// SetNodeEntryCarriers stores 「入口运营商标签」 ("" = none).
func (r *Repository) SetNodeEntryCarriers(nodeID int64, value string) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if err := r.db.Model(&model.Node{}).Where("id = ?", nodeID).Update("entry_carriers", value).Error; err != nil {
		return err
	}
	if value != "" {
		r.entryCarriersAny.Store(true)
	}
	return nil
}

// initEntryCarriersFlag: does any node carry 「入口运营商标签」 (one query at open).
func (r *Repository) initEntryCarriersFlag() {
	var n int64
	if r.db.Model(&model.Node{}).Where("entry_carriers <> ''").Count(&n).Error == nil {
		r.entryCarriersAny.Store(n > 0)
	}
}

// NodeEntryCarrierCodes: the node's labelled addresses that are still its own
// (stale keys from an address edit are ignored) → code.
func NodeEntryCarrierCodes(n *model.Node) map[string]string {
	if n == nil {
		return nil
	}
	codes := ParseEntryCarriers(n.EntryCarriers)
	if len(codes) == 0 {
		return nil
	}
	own := map[string]bool{}
	for _, a := range NodeEntryAddresses(n.ServerIP, n.ServerIPV4.String, n.ServerIPV6.String, n.ExtraIPs.String) {
		own[a] = true
	}
	out := map[string]string{}
	for k, c := range codes {
		if own[k] {
			out[k] = c
		}
	}
	return out
}

// LabelledEntry is one tagged entry address of a node.
type LabelledEntry struct {
	Host    string `json:"host"`
	Carrier string `json:"carrier"` // 电信 / 联通 / 移动
}

// NodeLabelledEntries: the node's tagged literal addresses in dialog order.
func NodeLabelledEntries(n *model.Node) []LabelledEntry {
	codes := NodeEntryCarrierCodes(n)
	if len(codes) == 0 {
		return nil
	}
	out := []LabelledEntry{}
	for _, a := range NodeEntryAddresses(n.ServerIP, n.ServerIPV4.String, n.ServerIPV6.String, n.ExtraIPs.String) {
		if c := codes[a]; c != "" {
			out = append(out, LabelledEntry{Host: a, Carrier: EntryCarrierLabel(c)})
		}
	}
	return out
}

// mergeNodeEntryCarriers adds node.entry_carriers to the label index; a
// DDNS-derived carrier for the same host wins (plan 321 keeps its meaning).
func (r *Repository) mergeNodeEntryCarriers(x *EntryLabels) error {
	var nodes []model.Node
	if err := r.db.Select("id", "server_ip", "server_ip_v4", "server_ip_v6", "extra_ips", "entry_carriers").
		Where("entry_carriers <> ''").Find(&nodes).Error; err != nil {
		return err
	}
	for i := range nodes {
		n := &nodes[i]
		for host, code := range NodeEntryCarrierCodes(n) {
			h := normLabelHost(host)
			if old, ok := x.byHost[h]; ok && old.Carrier != "" {
				continue
			}
			ip := net.ParseIP(h)
			x.byHost[h] = EntryLabel{Carrier: EntryCarrierLabel(code), IPv6: ip != nil && ip.To4() == nil}
		}
		if _, ok := x.byNode[n.ID]; !ok {
			if l, ok := x.byHost[normLabelHost(n.ServerIP)]; ok && l.Carrier != "" {
				x.byNode[n.ID] = l
			}
		}
	}
	return nil
}

// entryGatewayDefaultProtocols: a landing server newly enabled on a limited
// node starts with the allowed landing protocols its agent runs (else the
// usual default, which then shows the admin ⚠).
func entryGatewayDefaultProtocols(n *model.Node, fallback string) string {
	g := NodeEntryGateway(n)
	if !g.On() {
		return fallback
	}
	out := []string{}
	for _, p := range g.allowed(EntryGatewayLandingItems) {
		ok := true
		switch p {
		case landingcustom.ProtocolSnell:
			ok = NativeSnellSupported(n.LandingSnell)
		case landingcustom.ProtocolMieru:
			ok = NativeMieruSupported(n.LandingMieru)
		case landingcustom.ProtocolAnyTLS:
			ok = NativeAnyTLSSupported(n.LandingAnyTLS)
		case landingcustom.ProtocolVLESSEnc:
			ok = NativeVLESSEncSupported(n.LandingVLESSEnc)
		}
		if ok {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// EntryGatewayNewlyBlocked: the first protocol of next that old did not
// enable and the node's gateway swallows ("" = none) — server save refuses
// only new choices; an existing one keeps working and shows ⚠.
func EntryGatewayNewlyBlocked(g EntryGateway, old string, next []string) string {
	if !g.On() {
		return ""
	}
	had := map[string]bool{}
	for _, p := range ParseLandingProtocols(old) {
		had[p] = true
	}
	for _, p := range next {
		if !had[p] && g.Blocks(p) {
			return p
		}
	}
	return ""
}

// EntryGatewayHop is one tunnel hop row (relay / exit) to check.
type EntryGatewayHop struct {
	NodeID   int64
	Protocol string
}

// EntryGatewayHopErrorTx: the reason a tunnel save is refused because a hop
// entering a limited node uses a transport its gateway swallows ("" = fine).
// A (node, transport) pair the tunnel already had is kept (never changed by
// the panel, shown with ⚠) — only new choices are refused.
func EntryGatewayHopErrorTx(tx *gorm.DB, tunnelID int64, hops []EntryGatewayHop) string {
	if tx == nil || len(hops) == 0 {
		return ""
	}
	var rows []struct {
		ID                 int64
		Name               string
		EntryProtocolAllow string
	}
	ids := make([]int64, 0, len(hops))
	for _, h := range hops {
		ids = append(ids, h.NodeID)
	}
	if err := tx.Model(&model.Node{}).Select("id", "name", "entry_protocol_allow").
		Where("id IN ? AND entry_protocol_allow <> ''", ids).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return ""
	}
	gws, names := map[int64]EntryGateway{}, map[int64]string{}
	for _, rw := range rows {
		gws[rw.ID], names[rw.ID] = EntryGatewayOf(rw.EntryProtocolAllow), rw.Name
	}
	had := map[string]bool{}
	if tunnelID > 0 {
		var old []model.ChainTunnel
		if err := tx.Where("tunnel_id = ? AND chain_type IN ?", tunnelID, []string{"2", "3"}).Find(&old).Error; err == nil {
			for _, o := range old {
				had[fmt.Sprintf("%d|%s", o.NodeID, normHopProtocol(o.Protocol.String))] = true
			}
		}
	}
	for _, h := range hops {
		g, ok := gws[h.NodeID]
		p := normHopProtocol(h.Protocol)
		if !ok || !g.Blocks(p) || had[fmt.Sprintf("%d|%s", h.NodeID, p)] {
			continue
		}
		return g.HopBlockedMsg(names[h.NodeID], p)
	}
	return ""
}

func normHopProtocol(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	if p == "" {
		return "tls"
	}
	return p
}

// TunnelHopGatewayIssues (admin tunnel list): per tunnel, the hops entering a
// limited node with a transport its gateway swallows (one query).
func (r *Repository) TunnelHopGatewayIssues() (map[int64][]string, error) {
	out := map[int64][]string{}
	gws, names, err := r.NodeEntryGateways()
	if err != nil || len(gws) == 0 {
		return out, err
	}
	ids := make([]int64, 0, len(gws))
	for id := range gws {
		ids = append(ids, id)
	}
	var rows []model.ChainTunnel
	if err := r.db.Where("chain_type IN ? AND node_id IN ?", []string{"2", "3"}, ids).Order("tunnel_id, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, rw := range rows {
		p := normHopProtocol(rw.Protocol.String)
		if g := gws[rw.NodeID]; g.Blocks(p) {
			out[rw.TunnelID] = append(out[rw.TunnelID], g.HopBlockedMsg(names[rw.NodeID], p))
		}
	}
	return out, nil
}

// attachTunnelGatewayBlocked (plan 434): rule-dialog tunnel lists get
// gatewayBlocked = landing protocol → reason when one of the tunnel's entry
// nodes has 「入口协议限制」 (one query, only when such a node exists).
func (r *Repository) attachTunnelGatewayBlocked(items []map[string]interface{}) {
	if r == nil || r.db == nil || len(items) == 0 {
		return
	}
	gws, names, err := r.NodeEntryGateways()
	if err != nil || len(gws) == 0 {
		return
	}
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		if id, ok := it["id"].(int64); ok {
			ids = append(ids, id)
		}
	}
	nodeIDs := make([]int64, 0, len(gws))
	for id := range gws {
		nodeIDs = append(nodeIDs, id)
	}
	var rows []struct {
		TunnelID int64
		NodeID   int64
	}
	if err := r.db.Model(&model.ChainTunnel{}).Select("tunnel_id, node_id").
		Where("chain_type = ? AND tunnel_id IN ? AND node_id IN ?", "1", ids, nodeIDs).
		Order("tunnel_id, inx, id").Scan(&rows).Error; err != nil {
		return
	}
	per := map[int64][]int64{}
	for _, rw := range rows {
		per[rw.TunnelID] = append(per[rw.TunnelID], rw.NodeID)
	}
	for _, it := range items {
		id, _ := it["id"].(int64)
		if b := entryGatewayBlockedFor(per[id], gws, names); len(b) > 0 {
			it["gatewayBlocked"] = b
		}
	}
}

// labelledEntriesByNode: every node's 电信 / 联通 / 移动 entries (one query,
// only nodes that have tags).
func (r *Repository) labelledEntriesByNode() map[int64][]LabelledEntry {
	out := map[int64][]LabelledEntry{}
	if r == nil || r.db == nil || !r.entryCarriersAny.Load() {
		return out
	}
	var nodes []model.Node
	if err := r.db.Select("id", "server_ip", "server_ip_v4", "server_ip_v6", "extra_ips", "entry_carriers").
		Where("entry_carriers <> ''").Find(&nodes).Error; err != nil {
		return out
	}
	for i := range nodes {
		if e := NodeLabelledEntries(&nodes[i]); len(e) > 0 {
			out[nodes[i].ID] = e
		}
	}
	return out
}

// directEntries (plan 434): the 直连 hosts of a landing whose node has
// several tagged entries and whose direct host is one of them — that one
// first, then the others in dialog order; nil = the usual single 直连.
func directEntries(direct string, entries []LabelledEntry) []LabelledEntry {
	if len(entries) < 2 || direct == "" {
		return nil
	}
	key := nodeAddressKey(direct)
	idx := -1
	for i, e := range entries {
		if e.Host == key {
			idx = i
		}
	}
	if idx < 0 {
		return nil
	}
	out := []LabelledEntry{entries[idx]}
	for i, e := range entries {
		if i != idx {
			out = append(out, e)
		}
	}
	return out
}
