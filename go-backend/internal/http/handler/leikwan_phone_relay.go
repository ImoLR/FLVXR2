package handler

import (
	"encoding/json"
	"log"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 431 手机中转 (owner 12-18). The Mkcloud IXP entries accept connections
// only from cloud-vendor machines (node.cloud_source_only), so 手机本地 can
// never dial a 利群 备线 entering there. Such a 备线 gets one relay port on
// every 利群入口 host that relays — online, the full 利群 stack, an IPv4
// literal address and the 利群 file 「phone」 (/etc/leikwan-phone-backup.nft,
// own table ip leikwan_phone_backup, loaded by leikwan-phone-backup.service;
// the agent renders DNAT + masquerade from the panel under 接管, plan 269) —
// and the phone plan hands the phone <主入口 IP>:<relay port> (the first other
// relaying host by node id when the 主入口 cannot: prod 百度云广州). 备线 on
// other entries stay direct. The VPS 日志快切 is untouched (the cloud hosts
// dial the IXP entry themselves).

var lkRelayMu sync.Mutex

// lkRelayRule: one rendered relay (port → target) of a host.
type lkRelayRule struct {
	fid     int64
	target  string
	comment string
}

// loadLKRelay: relay rows and the 「phone」 file of every 利群 host report.
func (h *Handler) loadLKRelay(g *lkGen) error {
	rows, err := h.repo.ListLeiKwanPhoneRelays()
	if err != nil {
		return err
	}
	for _, r := range rows {
		if g.relay[r.NodeID] == nil {
			g.relay[r.NodeID] = map[int64]int{}
		}
		g.relay[r.NodeID][r.BackupForwardID] = r.Port
	}
	hosts, err := h.repo.ListLeiKwanHosts()
	if err != nil {
		return err
	}
	for _, host := range hosts {
		if rules, ok := lkReportedPhone(host.Report); ok {
			g.phoneFile[host.NodeID] = rules
		}
	}
	return nil
}

// lkReportedPhone: the 「phone」 file rules of a stored report (ok = the
// host has the file).
func lkReportedPhone(raw string) (map[string]string, bool) {
	if strings.TrimSpace(raw) == "" || !strings.Contains(raw, `"phone"`) {
		return nil, false
	}
	var rep struct {
		V     int `json:"v"`
		Files struct {
			Phone *lkPhoneView `json:"phone"`
		} `json:"files"`
	}
	if json.Unmarshal([]byte(raw), &rep) != nil || rep.V != 1 || rep.Files.Phone == nil || !rep.Files.Phone.Present {
		return nil, false
	}
	if rep.Files.Phone.Rules == nil {
		return map[string]string{}, true
	}
	return rep.Files.Phone.Rules, true
}

// lkIPv4 returns the IPv4 literal of host ("" when it is not one).
func lkIPv4(host string) string {
	a, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(host), "[]"))
	if err != nil {
		return ""
	}
	a = a.Unmap()
	if !a.Is4() {
		return ""
	}
	return a.String()
}

// relayTarget: the IPv4 "ip:port" a relay DNATs to for 备线 forward fid
// (the host table is ip-family; a name or IPv6 entry is never relayed).
func (g *lkGen) relayTarget(fid int64) (string, bool) {
	host, port, err := net.SplitHostPort(g.backups[fid])
	if err != nil {
		return "", false
	}
	ip := lkIPv4(host)
	if ip == "" {
		return "", false
	}
	return net.JoinHostPort(ip, port), true
}

// relayWanted: 备线 forward fid needs a relay (its entry only accepts cloud
// sources and has an IPv4 address).
func (g *lkGen) relayWanted(fid int64) bool {
	if fid <= 0 || !g.cloudOnly[fid] {
		return false
	}
	_, ok := g.relayTarget(fid)
	return ok
}

// relayRules: the relay rules the panel renders on host nodeID (port →
// rule): its relay rows whose 备线 still needs one, only while the host has
// the 「phone」 file (no file = the host does not relay; nothing is pushed).
func (g *lkGen) relayRules(nodeID int64) map[string]lkRelayRule {
	if g.noRelay || g.phoneFile[nodeID] == nil {
		return nil
	}
	var out map[string]lkRelayRule
	for fid, port := range g.relay[nodeID] {
		if !g.relayWanted(fid) || g.backupNode[fid] == nodeID || port <= 0 {
			continue
		}
		target, _ := g.relayTarget(fid)
		if out == nil {
			out = map[string]lkRelayRule{}
		}
		out[strconv.Itoa(port)] = lkRelayRule{fid: fid, target: target, comment: "phone relay fwd " + strconv.FormatInt(fid, 10)}
	}
	return out
}

// relayHostIP: the IPv4 the phone dials on a relaying 利群入口 ("" = this
// host does not relay now: offline, not the full 利群 stack, no IPv4
// literal or no 「phone」 file).
func (g *lkGen) relayHostIP(e leiKwanEntryNode, info lkEntryInfo) string {
	if !e.Online || !lkFullStack(info.prof) || g.phoneFile[e.ID] == nil {
		return ""
	}
	return lkIPv4(e.Host)
}

// lkPhoneVia: where 手机本地 dials one IXP 备线 (plan 431).
type lkPhoneVia struct {
	NodeID int64  `json:"nodeId"`
	Name   string `json:"name"`
	Addr   string `json:"-"`
	Port   int    `json:"port"`
	// Live: the host reports the relay rule (false = written soon / 接管 off).
	Live bool `json:"live"`
}

// phoneVia: the relay userID's phone uses for 备线 forward fid — the user's
// 主入口 when it relays this 备线 (rule live there), else the first other
// relaying host by node id with the rule live, else the first relaying host
// with a port (not live yet). nil = the phone dials the 备线 directly.
func (g *lkGen) phoneVia(entries []leiKwanEntryNode, infos map[int64]lkEntryInfo, userID, fid int64) *lkPhoneVia {
	if !g.relayWanted(fid) {
		return nil
	}
	target, _ := g.relayTarget(fid)
	list := append([]leiKwanEntryNode(nil), entries...)
	main := g.mainEntry[userID]
	sort.SliceStable(list, func(a, b int) bool {
		if (list[a].ID == main) != (list[b].ID == main) {
			return list[a].ID == main
		}
		return list[a].ID < list[b].ID
	})
	var pending *lkPhoneVia
	for _, e := range list {
		ip := g.relayHostIP(e, infos[e.ID])
		port := g.relay[e.ID][fid]
		if ip == "" || port <= 0 || g.backupNode[fid] == e.ID {
			continue
		}
		v := &lkPhoneVia{NodeID: e.ID, Name: e.Name, Addr: net.JoinHostPort(ip, strconv.Itoa(port)), Port: port}
		if g.phoneFile[e.ID][strconv.Itoa(port)] == target {
			v.Live = true
			return v
		}
		if pending == nil {
			pending = v
		}
	}
	return pending
}

// leiKwanPhoneRelaySync makes the relay rows follow the 利群 data: every IXP
// 备线 of a 利群 rule gets a port on every relaying 利群入口 (preferred 19000
// + the LeiKwan forward id), rows of gone 备线 / hosts are dropped. Run by
// the host loop before the pushes and by the phone plan. True = changed.
func (h *Handler) leiKwanPhoneRelaySync() bool {
	if h == nil || h.repo == nil {
		return false
	}
	lkRelayMu.Lock() // the host loop and the phone plan may both run it
	defer lkRelayMu.Unlock()
	setting, err := h.repo.GetLeiKwanSetting()
	if err != nil {
		return false
	}
	var entries []leiKwanEntryNode
	if setting != nil && setting.EntryGroupID > 0 {
		if entries = h.leiKwanEntryNodes(setting.EntryGroupID); len(entries) == 0 {
			return false // a group read failure must not drop every port
		}
	}
	g, err := h.newLKGen()
	if err != nil {
		return false
	}
	infos := h.leiKwanEntryInfos(entries)
	pref := map[int64]int{}
	for _, x := range g.rules {
		fid := x.BackupForwardID
		if x.ListenPort <= 0 || !g.relayWanted(fid) {
			continue
		}
		p := repo.LeiKwanRelayPortBase + int(x.ForwardID)
		if old, ok := pref[fid]; !ok || p < old {
			pref[fid] = p
		}
	}
	want := make([]repo.LeiKwanRelayWant, 0, len(pref))
	for fid, p := range pref {
		want = append(want, repo.LeiKwanRelayWant{BackupForwardID: fid, Preferred: p})
	}
	ids, hosts := make([]int64, 0, len(entries)), []int64{}
	for _, e := range entries {
		ids = append(ids, e.ID)
		if g.relayHostIP(e, infos[e.ID]) != "" {
			hosts = append(hosts, e.ID)
		}
	}
	sort.Slice(hosts, func(a, b int) bool { return hosts[a] < hosts[b] })
	changed, err := h.repo.SyncLeiKwanPhoneRelays(ids, hosts, want, time.Now().UnixMilli())
	if err != nil {
		log.Printf("利群手机中转端口同步失败: %v", err)
		return false
	}
	return changed
}

// leiKwanRulePhoneVia (admin, App): rule id → where the caller's 手机本地
// dials its IXP 备线 (the same choice as the phone plan; rules without one
// are absent).
func (h *Handler) leiKwanRulePhoneVia(rules []model.LeiKwanRule, uid int64) map[int64]*lkPhoneVia {
	setting, err := h.repo.GetLeiKwanSetting()
	if err != nil || setting == nil || setting.EntryGroupID <= 0 || len(rules) == 0 {
		return nil
	}
	entries := h.leiKwanEntryNodes(setting.EntryGroupID)
	infos := h.leiKwanEntryInfos(entries)
	g, err := h.newLKGen()
	if err != nil {
		return nil
	}
	out := map[int64]*lkPhoneVia{}
	for _, x := range rules {
		if v := g.phoneVia(entries, infos, uid, x.BackupForwardID); v != nil {
			out[x.ID] = v
		}
	}
	return out
}

// leiKwanPhoneViaFor (诊断, 手机本地): where uid's phone dials 备线 forward
// fid (nil = directly).
func (h *Handler) leiKwanPhoneViaFor(uid, fid int64) *lkPhoneVia {
	setting, err := h.repo.GetLeiKwanSetting()
	if err != nil || setting == nil || setting.EntryGroupID <= 0 || fid <= 0 {
		return nil
	}
	entries := h.leiKwanEntryNodes(setting.EntryGroupID)
	g, err := h.newLKGen()
	if err != nil {
		return nil
	}
	return g.phoneVia(entries, h.leiKwanEntryInfos(entries), uid, fid)
}
