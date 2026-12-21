package handler

import (
	"log"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"go-backend/internal/carrierip"
	"go-backend/internal/ddns"
	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

// Plan 437 「附加 IP 自动」 (see repo.PlanAutoExtras): every agent NIC report
// (plan 142, already sent by every agent since fork.82: at start, on a
// kernel address change and on the 10-minute tick) reconciles the node's
// auto 附加 IP. Runs off the WS read loop, serialized with the node's DDNS /
// 国内入口不用域名 work and node saves by the node's DDNS lock. Memory: one
// small map entry per node that has a pending removal or a fresh address.

type autoExtraManager struct {
	mu     sync.Mutex
	state  map[int64]*repo.AutoExtraState
	timers map[int64]*time.Timer
	grace  time.Duration // tests shorten it
}

var autoExtraInit sync.Mutex

func (h *Handler) autoExtras() *autoExtraManager {
	autoExtraInit.Lock()
	defer autoExtraInit.Unlock()
	if h.autoExtra == nil {
		h.autoExtra = &autoExtraManager{
			state:  map[int64]*repo.AutoExtraState{},
			timers: map[int64]*time.Timer{},
			grace:  repo.AutoExtraGrace,
		}
	}
	return h.autoExtra
}

func (a *autoExtraManager) stateOf(nodeID int64) *repo.AutoExtraState {
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.state[nodeID]
	if st == nil {
		st = &repo.AutoExtraState{}
		a.state[nodeID] = st
	}
	return st
}

// tidy drops the per-node state when nothing is pending.
func (a *autoExtraManager) tidy(nodeID int64, st *repo.AutoExtraState) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(st.MissingSince) == 0 {
		// AddedAt only matters while some other address is missing.
		delete(a.state, nodeID)
	}
}

// schedule re-runs the reconcile when a pending removal is due (one timer
// per node, replaced on every pass).
func (h *Handler) autoExtraSchedule(nodeID int64, at time.Time) {
	a := h.autoExtras()
	a.mu.Lock()
	defer a.mu.Unlock()
	if t := a.timers[nodeID]; t != nil {
		t.Stop()
		delete(a.timers, nodeID)
	}
	if at.IsZero() {
		return
	}
	wait := time.Until(at) + time.Second
	if wait < time.Second {
		wait = time.Second
	}
	a.timers[nodeID] = time.AfterFunc(wait, func() { h.autoExtraKick(nodeID) })
}

// autoExtraKick runs one reconcile in the background (non-blocking).
func (h *Handler) autoExtraKick(nodeID int64) {
	if h == nil || h.repo == nil || nodeID <= 0 {
		return
	}
	m := h.ddnsState()
	m.pending.Add(1)
	go func() {
		defer m.pending.Done()
		h.autoExtraReconcile(nodeID)
	}()
}

// autoExtraOwned: the addresses the node's DDNS records stand for (their
// current IP and what their source selects now). Only when the records are
// live: DDNS on, or 国内入口不用域名 (records = which source a literal follows).
// Plan 444: a DDNS node's records pick like the sync does (configured source,
// then the fallbacks) so both always agree on an address.
func autoExtraOwned(node *model.Node, records []model.NodeDDNSRecord, in ddns.Inputs) map[string]bool {
	owned := map[string]bool{}
	if node == nil || !(node.DDNSEnabled || node.NoDomain) {
		return owned
	}
	add := func(s string) {
		if ip, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(s), "[]")); err == nil {
			owned[ip.Unmap().String()] = true
		}
	}
	for _, rec := range records {
		add(rec.CurrentIP)
		if !node.NoDomain {
			add(ddns.PickAddress(rec.RecordType, rec.Source, rec.SourcePrefix, in).Addr)
			continue
		}
		seen := in.PanelIP
		if rec.Source == ddns.SourceReported {
			seen = node.ReportedIPV4
		}
		if desired, ok := ddns.SelectAddress(rec.RecordType, rec.Source, rec.SourcePrefix, in.Addrs, seen); ok {
			add(desired)
		}
	}
	return owned
}

func (h *Handler) autoExtraReconcile(nodeID int64) {
	m := h.ddnsState()
	lock := m.nodeLock(nodeID)
	lock.Lock()
	defer lock.Unlock()
	addrs, ok := m.addrsOf(nodeID)
	if !ok {
		return // offline / no report yet: change nothing
	}
	node, err := h.repo.GetNodeByID(nodeID)
	if err != nil || node == nil || node.IsRemote == 1 {
		return
	}
	var records []model.NodeDDNSRecord
	if node.DDNSEnabled || node.NoDomain {
		records, _ = h.repo.GetNodeDDNSRecords(nodeID)
	}
	owned := autoExtraOwned(node, records, h.ddnsInputs(nodeID, node.ReportedIPV4))
	domainMode := node.DDNSEnabled && !node.DDNSKeepAddress && !node.NoDomain
	nic := append(append([]string{}, addrs.V4...), addrs.V6...)
	a := h.autoExtras()
	st := a.stateOf(nodeID)
	now := m.now()
	oldNode, newNode, plan, err := h.repo.UpdateNodeAutoExtras(nodeID, func(n *model.Node) repo.AutoExtraPlan {
		return repo.PlanAutoExtras(repo.AutoExtraInput{
			Node: n, NIC: nic, Owned: owned, DomainMode: domainMode, Gated: n.EntryGate != "", Now: now, Grace: a.grace,
		}, st)
	})
	if err != nil {
		log.Printf("[entry-ip-auto] node %d: %v", nodeID, err)
		return
	}
	h.autoExtraSchedule(nodeID, plan.NextCheck)
	a.tidy(nodeID, st)
	if oldNode == nil || newNode == nil {
		return
	}
	gone := make([]string, 0, len(plan.Removed))
	for old, repl := range plan.Removed {
		if repl == "" {
			repl = "-"
		}
		gone = append(gone, old+"→"+repl)
	}
	sort.Strings(gone)
	log.Printf("[entry-ip-auto] node %d 附加 IP 自动: added %v, removed %v, auto now %v", nodeID, plan.Added, gone, plan.Auto)
	h.autoExtraSyncRemoved(newNode, plan.Removed)
}

// autoExtraSyncRemoved rewrites tunnel entries / forward listen addresses
// that used a removed auto IP: to its replacement when there is one, else the
// address is dropped (same as an admin deleting a 附加 IP in the dialog).
// Additions need no sync: nothing refers to a new address yet.
func (h *Handler) autoExtraSyncRemoved(node *model.Node, removed map[string]string) {
	if len(removed) == 0 {
		return
	}
	var pairedOld, pairedNew, dropped []string
	for old, repl := range removed {
		if repl != "" {
			pairedOld, pairedNew = append(pairedOld, old), append(pairedNew, repl)
		} else {
			dropped = append(dropped, old)
		}
	}
	h.autoExtraSyncPairs(node, pairedOld, pairedNew)
	h.autoExtraSyncPairs(node, dropped, nil)
}

func (h *Handler) autoExtraSyncPairs(node *model.Node, oldList, newList []string) {
	if len(oldList) == 0 {
		return
	}
	before, after := *node, *node
	before.ExtraIPs = repo.NullableIPList(oldList)
	after.ExtraIPs = repo.NullableIPList(newList)
	result := h.syncNodeUpdate(&before, &after)
	if result.EntryAddressesUpdated > 0 || len(result.Failures) > 0 {
		log.Printf("[entry-ip-auto] node %d %v -> %v: %d tunnels, %d rules, %d failures",
			node.ID, oldList, newList, result.TunnelsUpdated, result.RulesUpdated, len(result.Failures))
	}
}

// ---- node list view ----

// nodeEntryIPView: per node, the 运营商 tag of each literal main / 附加 IP
// (ct / cm / cu, "" = 未识别), which 附加 IP are auto, and whether the
// agent's NIC report shows a NAT box (no public IPv4 on any NIC although the
// node is reached over IPv4 / leaves over IPv4) — then nothing is added and
// the dialog says to type the vendor's entry IPs.
func (h *Handler) attachNodeEntryIPViews(items []map[string]interface{}) {
	m := h.ddnsState()
	for _, item := range items {
		id := asInt64(item["id"], 0)
		carriers := map[string]string{}
		addrs := []string{asString(item["serverIp"]), listString(item["serverIpV4"]), listString(item["serverIpV6"])}
		addrs = append(addrs, repo.ParseNodeExtraIPs(listString(item["extraIPs"]))...)
		for _, a := range addrs {
			ip, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(a), "[]"))
			if err != nil {
				continue
			}
			key := ip.Unmap().String()
			carriers[key] = carrierip.Lookup(ip)
		}
		if len(carriers) > 0 {
			item["ipCarriers"] = carriers
		}
		if auto := repo.ParseAutoExtraIPs(asString(item["extraIPsAuto"])); len(auto) > 0 {
			item["extraIPsAuto"] = auto
		} else {
			delete(item, "extraIPsAuto")
		}
		if nic, ok := m.addrsOf(id); ok {
			item["nicIps"] = nic
			if len(nic.V4) == 0 {
				_, _, clientIP := h.ddnsSession(id)
				if item["egressV4Known"] == true || isIPv4Literal(clientIP) ||
					isIPv4Literal(asString(item["serverIp"])) || isIPv4Literal(listString(item["serverIpV4"])) {
					item["entryNat"] = true
				}
			}
		}
		delete(item, "egressV4Known")
	}
}

func isIPv4Literal(s string) bool {
	ip, err := netip.ParseAddr(strings.TrimSpace(s))
	return err == nil && ip.Unmap().Is4()
}

// nodeEntryGate sets node.entry_gate (plan 437; admin only like the rest of
// /api/v1/node/). Not part of the node dialog: the Nobrand boxes get it in a
// one-off post-release step. Body {id, gate: "nobrand" | ""}.
func (h *Handler) nodeEntryGate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	var req struct {
		ID   int64  `json:"id"`
		Gate string `json:"gate"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	req.Gate = strings.TrimSpace(req.Gate)
	if req.ID <= 0 {
		response.WriteJSON(w, response.ErrDefault("节点ID不能为空"))
		return
	}
	if !repo.ValidEntryGate(req.Gate) {
		response.WriteJSON(w, response.ErrDefault("未知的入口网关类型"))
		return
	}
	if node, err := h.repo.GetNodeByID(req.ID); err != nil || node == nil {
		response.WriteJSON(w, response.ErrDefault("节点不存在"))
		return
	}
	if err := h.repo.SetNodeEntryGate(req.ID, req.Gate); err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	log.Printf("[entry-gate] node %d -> %q", req.ID, req.Gate)
	h.autoExtraKick(req.ID) // a gated box keeps no auto 附加 IP (its NIC is the uplink)
	response.WriteJSON(w, response.OKEmpty())
}

// InjectNodeAddrs hands a NIC address report to the panel as if the node's
// agent had sent it (contract tests and the screenshot lab only; production
// reports arrive over the agent WS).
func (h *Handler) InjectNodeAddrs(nodeID int64, v4, v6 []string) {
	h.onNodeAddrs(nodeID, ws.NodeAddrs{V4: v4, V6: v6})
}
