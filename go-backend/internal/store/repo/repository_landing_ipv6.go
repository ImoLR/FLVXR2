package repo

import (
	"errors"
	"net"
	"sort"
	"strings"

	"go-backend/internal/store/model"
)

// Plan 405 「入口：IPv4 / IPv6」 of native landing nodes. A landing server
// whose node has an IPv6 entry address offers the choice at creation; the
// node then keeps its port and credentials and only its 直连 host (link dialog,
// copy, QR, client snippets, subscriptions) changes to the IPv6 entry. Nodes
// without the choice, and every node of a server whose node has no IPv6, read
// exactly as before.

// LandingIPv6Entry is the IPv6 entry address of a landing server's node.
type LandingIPv6Entry struct {
	Host string // "" = the node has no IPv6 entry address
	// IP: the current IPv6 behind a DDNS name ("" for a literal / hand-typed name).
	IP       string
	Domain   bool // Host is a hostname (else an IPv6 literal)
	AAAAOnly bool // Host is a DDNS name with an AAAA record and no A record of that name
	// HasA: Host is a hostname known to have an A record too — clients may
	// connect over IPv4 (admin ⚠). Known from the DDNS rows; the handler adds
	// a cached lookup for hand-typed names.
	HasA bool
	DDNS bool // Host comes from one of the node's DDNS records
}

// Available: the node has an IPv6 entry address.
func (e LandingIPv6Entry) Available() bool { return e.Host != "" }

// LandingIPv6EntryOf picks the IPv6 entry of a node from its address fields
// and its DDNS records (hasA: lower-case names with an A record on any node):
//  1. an AAAA-only DDNS name (DDNS on, not 「国内入口：不用域名」, record in
//     Cloudflare with a current IPv6) — dynamic-IPv6 safe; main record first;
//  2. node.server_ip_v6 when it is an IPv6 literal;
//  3. the current IPv6 of a synced AAAA DDNS record of a dual-stack name;
//  4. a hostname typed into node.server_ip_v6.
//
// Only node.server_ip_v6 and AAAA DDNS records count: a node with neither
// has no IPv6 entry (the main address / 附加 IP are not looked at).
func LandingIPv6EntryOf(node model.Node, records []model.NodeDDNSRecord, hasA map[string]bool) LandingIPv6Entry {
	var aaaa []model.NodeDDNSRecord
	if node.DDNSEnabled && !node.NoDomain {
		for _, rec := range records {
			if rec.NodeID != 0 && rec.NodeID != node.ID {
				continue
			}
			ip := net.ParseIP(strings.Trim(strings.TrimSpace(rec.CurrentIP), "[]"))
			if !strings.EqualFold(rec.RecordType, "AAAA") || strings.TrimSpace(rec.Domain) == "" || rec.RecordID == "" || ip == nil || ip.To4() != nil {
				continue
			}
			aaaa = append(aaaa, rec)
		}
		sort.SliceStable(aaaa, func(i, j int) bool {
			mi, mj := aaaa[i].Role == model.DDNSRoleMain, aaaa[j].Role == model.DDNSRoleMain
			if mi != mj {
				return mi
			}
			if aaaa[i].Inx != aaaa[j].Inx {
				return aaaa[i].Inx < aaaa[j].Inx
			}
			return aaaa[i].ID < aaaa[j].ID
		})
	}
	ownA := map[string]bool{}
	for _, rec := range records {
		if strings.EqualFold(rec.RecordType, "A") {
			ownA[strings.ToLower(strings.TrimSpace(rec.Domain))] = true
		}
	}
	dual := func(domain string) bool { return hasA[domain] || ownA[domain] }
	for _, rec := range aaaa {
		domain := strings.ToLower(strings.TrimSpace(rec.Domain))
		if !dual(domain) {
			ip := net.ParseIP(strings.Trim(strings.TrimSpace(rec.CurrentIP), "[]"))
			return LandingIPv6Entry{Host: domain, IP: ip.String(), Domain: true, AAAAOnly: true, DDNS: true}
		}
	}
	v6 := strings.ToLower(strings.Trim(strings.TrimSpace(node.ServerIPV6.String), "[]"))
	if ip := net.ParseIP(v6); ip != nil {
		if ip.To4() == nil {
			return LandingIPv6Entry{Host: ip.String()}
		}
		v6 = "" // an IPv4 address in the IPv6 field is no IPv6 entry
	}
	if len(aaaa) > 0 {
		ip := net.ParseIP(strings.Trim(strings.TrimSpace(aaaa[0].CurrentIP), "[]"))
		return LandingIPv6Entry{Host: ip.String(), DDNS: true}
	}
	if v6 != "" && !strings.ContainsAny(v6, " /,") {
		return LandingIPv6Entry{Host: v6, Domain: true, HasA: dual(v6)}
	}
	return LandingIPv6Entry{}
}

// LandingIPv6Entries returns the IPv6 entry of each given node (missing =
// none). Two queries (nodes + every DDNS record, a small table); none
// without ids.
func (r *Repository) LandingIPv6Entries(nodeIDs []int64) (map[int64]LandingIPv6Entry, error) {
	out := map[int64]LandingIPv6Entry{}
	if len(nodeIDs) == 0 {
		return out, nil
	}
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var nodes []model.Node
	if err := r.db.Select("id", "server_ip_v6", "ddns_enabled", "no_domain").Where("id IN ?", nodeIDs).Find(&nodes).Error; err != nil {
		return nil, err
	}
	if len(nodes) == 0 {
		return out, nil
	}
	recs, hasA, err := r.ddnsRecordsByNode()
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if e := LandingIPv6EntryOf(n, recs[n.ID], hasA); e.Available() {
			out[n.ID] = e
		}
	}
	return out, nil
}

// LandingIPv6EntryOfNode: the IPv6 entry of one node.
func (r *Repository) LandingIPv6EntryOfNode(nodeID int64) (LandingIPv6Entry, error) {
	m, err := r.LandingIPv6Entries([]int64{nodeID})
	if err != nil {
		return LandingIPv6Entry{}, err
	}
	return m[nodeID], nil
}

// landingIPv6Server: the server's 直连 may use an IPv6 entry (native only).
func landingIPv6Server(s *model.LandingServer) bool {
	return s != nil && s.NodeID > 0 && s.Source != "shared"
}

// LandingDirectHost is the 直连 host of landing node n on server s before
// plan-303 names: the server's PublicHost, or for an IPv6-entry node the
// node's IPv6 entry e. lost: an IPv6-entry node whose node has no IPv6
// entry any more — it falls back to PublicHost (admin ⚠).
func LandingDirectHost(n model.LandingNode, s *model.LandingServer, e LandingIPv6Entry) (host string, v6, lost bool) {
	if s == nil {
		return "", false, false
	}
	if !n.EntryIPv6() || !landingIPv6Server(s) {
		return s.PublicHost, false, false
	}
	if !e.Available() {
		return s.PublicHost, false, true
	}
	return e.Host, true, false
}

// landingIPv6EntriesFor loads the IPv6 entries of the servers of the
// IPv6-entry nodes among ns (no query when there is none).
func (r *Repository) landingIPv6EntriesFor(ns []model.LandingNode, servers map[int64]*model.LandingServer) (map[int64]LandingIPv6Entry, error) {
	ids := []int64{}
	seen := map[int64]bool{}
	for i := range ns {
		if !ns[i].EntryIPv6() {
			continue
		}
		s := servers[ns[i].LandingServerID]
		if landingIPv6Server(s) && !seen[s.NodeID] {
			seen[s.NodeID] = true
			ids = append(ids, s.NodeID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return r.LandingIPv6Entries(ids)
}

// ErrLandingNoIPv6 is returned when an IPv6 entry is asked for on a server
// whose node has no IPv6 address.
var ErrLandingNoIPv6 = errors.New("这台服务器的节点没有 IPv6 地址，只能用 IPv4 入口")

// normalizeLandingEntryFamily reads the create option ("" / v4 / v6).
func normalizeLandingEntryFamily(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "v4", "ipv4":
		return model.LandingEntryV4, nil
	case "v6", "ipv6":
		return model.LandingEntryV6, nil
	}
	return "", errors.New("入口只能是 IPv4 或 IPv6")
}
