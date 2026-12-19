package repo

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"strings"
	"time"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Plan 437 「附加 IP 自动」: the public IPv4 / IPv6 bound to a node's NICs
// (agent report, plan 142) that are not its main address become 附加 IP,
// marked auto in node.extra_ips_auto. Only auto entries are ever added or
// removed by the panel; manual ones (typed in the node dialog) are never
// touched. Addresses owned by the node's DDNS records are left to DDNS / 国内入口
// 不用域名 (plan 142 / 381). The whoami egress (plan 334) is never a source:
// only NIC-bound addresses are. Extra IPs stay what they were: addresses an
// admin may tick as a tunnel entry — nothing is handed out automatically.

// AutoExtraGrace: an auto IP missing from the NIC report this long (while the
// agent keeps reporting) is removed. Short blips (networkd restart, DAD) stay.
const AutoExtraGrace = 10 * time.Minute

// notEntryRanges: NIC addresses that never take inbound connections even
// when an old agent reports them — Cloudflare WARP client IPv6 (wgcf /
// warp-go interfaces before the plan 437 agent filter).
var notEntryRanges = []netip.Prefix{netip.MustParsePrefix("2606:4700:110::/48")}

func notEntryRange(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return true
	}
	for _, p := range notEntryRanges {
		if p.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}

// ParseAutoExtraIPs reads node.extra_ips_auto (JSON array) into canonical IPs.
func ParseAutoExtraIPs(raw string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, token := range splitNodeIPList(raw) {
		ip := parseLiteralIP(token)
		if ip == nil {
			continue
		}
		key := ip.String()
		if !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}

func encodeIPList(list []string) string {
	if len(list) == 0 {
		return ""
	}
	b, _ := json.Marshal(list)
	return string(b)
}

// NullableIPList is a 附加 IP value for an in-memory node copy.
func NullableIPList(list []string) sql.NullString {
	s := encodeIPList(list)
	return sql.NullString{String: s, Valid: s != ""}
}

// AutoExtraState is the panel's memory of one node's auto IPs between agent
// reports (not stored: after a panel restart the agent reports again and the
// grace starts over).
type AutoExtraState struct {
	MissingSince map[string]time.Time // auto IP → first report without it
	AddedAt      map[string]time.Time // auto IP → when it was added
}

// AutoExtraInput is what one reconcile pass looks at.
type AutoExtraInput struct {
	Node *model.Node
	// NIC: the agent's public NIC addresses (v4 then v6, default-route
	// interface first), canonical.
	NIC []string
	// Owned: addresses one of the node's DDNS records stands for (current IP
	// or the address its source selects now) — never auto.
	Owned map[string]bool
	// DomainMode: DDNS switches this node's address fields to domains (on,
	// not 「保持节点地址」, not 国内入口不用域名) — an auto literal that DDNS now
	// owns is dropped (the domain stands for it) instead of kept as manual.
	DomainMode bool
	// Gated: the node sits behind a vendor entry gateway (node.entry_gate,
	// Nobrand IPLC): its NIC addresses are the overseas uplink, never an
	// entry — nothing is added and auto entries leave at once.
	Gated bool
	Now   time.Time
	Grace time.Duration
}

// AutoExtraPlan is the outcome of one reconcile pass.
type AutoExtraPlan struct {
	Extras  []string // the full new 附加 IP list (manual + auto)
	Auto    []string // the new auto subset
	Changed bool
	Added   []string
	// Removed: auto IPs that left (missing past the grace, or now owned by
	// DDNS in domain mode) → their replacement ("" = none). A replacement is
	// an auto IP of the same family that appeared while the old one was
	// missing (a new SLAAC / DHCP prefix), so a ticked tunnel entry follows.
	Removed map[string]string
	// NextCheck: when the earliest pending removal is due (zero = none).
	NextCheck time.Time
}

func ipFamilyKey(ip string) int {
	if p := net.ParseIP(ip); p != nil && p.To4() != nil {
		return 4
	}
	return 6
}

// nodePrimaryKeys: the node's main address fields (address keys).
func nodePrimaryKeys(node *model.Node) map[string]bool {
	out := map[string]bool{}
	for _, a := range []string{node.ServerIP, node.ServerIPV4.String, node.ServerIPV6.String, node.IntranetIP.String} {
		if strings.TrimSpace(a) != "" {
			out[nodeAddressKey(a)] = true
		}
	}
	return out
}

// SplitNodeExtraIPs returns the manual and auto parts of the stored 附加 IP
// (auto = the entries of extra_ips_auto still present in extra_ips).
func SplitNodeExtraIPs(node *model.Node) (manual, auto []string) {
	if node == nil {
		return nil, nil
	}
	autoSet := map[string]bool{}
	for _, ip := range ParseAutoExtraIPs(node.ExtraIPsAuto) {
		autoSet[ip] = true
	}
	for _, e := range ParseNodeExtraIPs(node.ExtraIPs.String) {
		if autoSet[e] {
			auto = append(auto, e)
		} else {
			manual = append(manual, e)
		}
	}
	return manual, auto
}

// PlanAutoExtras decides one reconcile pass (pure; st is updated in place).
func PlanAutoExtras(in AutoExtraInput, st *AutoExtraState) AutoExtraPlan {
	plan := AutoExtraPlan{Removed: map[string]string{}}
	node := in.Node
	if node == nil {
		return plan
	}
	if st.MissingSince == nil {
		st.MissingSince = map[string]time.Time{}
	}
	if st.AddedAt == nil {
		st.AddedAt = map[string]time.Time{}
	}
	grace := in.Grace
	if grace <= 0 {
		grace = AutoExtraGrace
	}
	extras := ParseNodeExtraIPs(node.ExtraIPs.String)
	manualList, autoList := SplitNodeExtraIPs(node)
	autoOld := map[string]bool{}
	for _, ip := range autoList {
		autoOld[ip] = true
	}
	manual := map[string]bool{}
	for _, ip := range manualList {
		manual[ip] = true
	}
	primary := nodePrimaryKeys(node)
	nic := map[string]bool{}
	var present []string // candidates in NIC order
	for _, raw := range in.NIC {
		ip := parseLiteralIP(raw)
		if ip == nil {
			continue
		}
		key := ip.String()
		if nic[key] {
			continue
		}
		nic[key] = true
		if !in.Gated && !primary[key] && !manual[key] && !in.Owned[key] && !notEntryRange(key) {
			present = append(present, key)
		}
	}

	keepAuto := map[string]bool{}
	drop := map[string]bool{} // leaves extra_ips
	toManual := map[string]bool{}
	var removed []string // auto IPs gone (for replacement pairing), extras order
	for _, ip := range autoList {
		switch {
		case primary[ip]:
			drop[ip] = true // now a main address (moved)
			delete(st.MissingSince, ip)
		case in.Gated:
			drop[ip] = true // behind an entry gateway: never an entry
			removed = append(removed, ip)
			delete(st.MissingSince, ip)
		case in.Owned[ip]:
			delete(st.MissingSince, ip)
			if in.DomainMode {
				drop[ip] = true
				removed = append(removed, ip)
			} else {
				toManual[ip] = true
			}
		case nic[ip]:
			keepAuto[ip] = true
			delete(st.MissingSince, ip)
		default:
			since, ok := st.MissingSince[ip]
			if !ok {
				since = in.Now
				st.MissingSince[ip] = since
			}
			if due := since.Add(grace); !in.Now.Before(due) {
				drop[ip] = true
				removed = append(removed, ip)
			} else {
				keepAuto[ip] = true
				if plan.NextCheck.IsZero() || due.Before(plan.NextCheck) {
					plan.NextCheck = due
				}
			}
		}
	}

	// New auto IPs, within the 附加 IP cap (manual entries first).
	kept := 0
	for _, e := range extras {
		if !drop[e] {
			kept++
		}
	}
	var added []string
	for _, ip := range present {
		if autoOld[ip] {
			continue
		}
		if kept+len(added) >= MaxNodeExtraIPs {
			break
		}
		added = append(added, ip)
		st.AddedAt[ip] = in.Now
	}

	// Pair each removed IP with an auto IP of its family that appeared while
	// it was missing (and is on the NIC now).
	used := map[string]bool{}
	for _, old := range removed {
		repl := ""
		since, missing := st.MissingSince[old]
		if missing {
			for _, cand := range append(append([]string{}, autoList...), added...) {
				if used[cand] || drop[cand] || !nic[cand] || ipFamilyKey(cand) != ipFamilyKey(old) {
					continue
				}
				if at, ok := st.AddedAt[cand]; ok && !at.Before(since.Add(-time.Minute)) {
					repl = cand
					used[cand] = true
					break
				}
			}
		}
		plan.Removed[old] = repl
		delete(st.MissingSince, old)
		delete(st.AddedAt, old)
	}

	newExtras := make([]string, 0, len(extras)+len(added))
	newAuto := make([]string, 0, len(autoList)+len(added))
	for _, e := range extras {
		if drop[e] {
			continue
		}
		newExtras = append(newExtras, e)
		if keepAuto[e] {
			newAuto = append(newAuto, e)
		}
	}
	newExtras = append(newExtras, added...)
	newAuto = append(newAuto, added...)
	for ip := range toManual {
		delete(st.AddedAt, ip)
	}
	// Forget state of addresses that are no longer auto at all.
	for ip := range st.MissingSince {
		if !keepAuto[ip] {
			delete(st.MissingSince, ip)
		}
	}
	plan.Extras, plan.Auto, plan.Added = newExtras, newAuto, added
	plan.Changed = strings.Join(newExtras, ",") != strings.Join(extras, ",") ||
		strings.Join(newAuto, ",") != strings.Join(autoList, ",") ||
		encodeIPList(newAuto) != node.ExtraIPsAuto
	return plan
}

// MergeManualExtraIPs is the node-dialog save (plan 437): the submitted 附加 IP
// list minus the current auto entries is the manual part (validated as
// before); the auto entries that are not now a main address or typed by hand
// are kept after it. Returns the stored extra_ips JSON (” = none) and the
// new extra_ips_auto value. Old dialogs that send the whole list (manual +
// auto) and new ones that send only the manual part both work.
func MergeManualExtraIPs(submitted string, node *model.Node, primaries ...string) (string, string, error) {
	autoList := []string{}
	if node != nil {
		_, autoList = SplitNodeExtraIPs(node)
	}
	autoSet := map[string]bool{}
	for _, ip := range autoList {
		autoSet[ip] = true
	}
	manualRaw := make([]string, 0)
	for _, token := range splitNodeIPList(submitted) {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		if ip := parseLiteralIP(token); ip != nil && autoSet[ip.String()] {
			continue
		}
		manualRaw = append(manualRaw, token)
	}
	manualJSON, err := NormalizeNodeExtraIPs(strings.Join(manualRaw, "\n"), primaries...)
	if err != nil {
		return "", "", err
	}
	manual := ParseNodeExtraIPs(manualJSON)
	primary := map[string]bool{}
	for _, p := range primaries {
		if strings.TrimSpace(p) != "" {
			primary[nodeAddressKey(p)] = true
		}
	}
	have := map[string]bool{}
	for _, m := range manual {
		have[m] = true
	}
	all := append([]string{}, manual...)
	keep := []string{}
	for _, ip := range autoList {
		if primary[ip] || have[ip] || len(all) >= MaxNodeExtraIPs {
			continue
		}
		have[ip] = true
		all = append(all, ip)
		keep = append(keep, ip)
	}
	return encodeIPList(all), encodeIPList(keep), nil
}

// UpdateNodeAutoExtras stores one reconcile pass: the plan is computed
// inside the transaction from the locked row, so a concurrent manual save
// is never overwritten. Returns the node before / after (nil when nothing
// changed).
func (r *Repository) UpdateNodeAutoExtras(nodeID int64, decide func(node *model.Node) AutoExtraPlan) (oldNode, newNode *model.Node, plan AutoExtraPlan, err error) {
	if r == nil || r.db == nil {
		return nil, nil, plan, errors.New("repository not initialized")
	}
	err = r.db.Transaction(func(tx *gorm.DB) error {
		var node model.Node
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", nodeID).First(&node).Error; err != nil {
			return err
		}
		plan = decide(&node)
		if !plan.Changed {
			return nil
		}
		before := node
		extras := encodeIPList(plan.Extras)
		auto := encodeIPList(plan.Auto)
		node.ExtraIPs = sql.NullString{String: extras, Valid: extras != ""}
		node.ExtraIPsAuto = auto
		if err := tx.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
			"extra_ips": node.ExtraIPs, "extra_ips_auto": auto,
		}).Error; err != nil {
			return err
		}
		oldNode, newNode = &before, &node
		return nil
	})
	return oldNode, newNode, plan, err
}

// SetNodeExtraIPsAuto stores the auto subset after a node-dialog save.
func (r *Repository) SetNodeExtraIPsAuto(nodeID int64, auto string) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Update("extra_ips_auto", auto).Error
}

// Entry gateway presets (plan 437, node.entry_gate).
const EntryGateNobrand = "nobrand"

// ValidEntryGate: ” or a known preset.
func ValidEntryGate(v string) bool { return v == "" || v == EntryGateNobrand }

// SetNodeEntryGate sets the preset (admin data; the post-release step sets
// it for the Nobrand boxes).
func (r *Repository) SetNodeEntryGate(nodeID int64, gate string) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if !ValidEntryGate(gate) {
		return errors.New("未知的入口网关类型")
	}
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Update("entry_gate", gate).Error
}
