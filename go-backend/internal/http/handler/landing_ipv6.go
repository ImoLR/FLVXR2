package handler

import (
	"context"
	"net"
	"sync"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 405 「入口：IPv4 / IPv6」: server and node views. Servers whose node
// has no IPv6 entry and IPv4 nodes get no new key at all.

// landingServerIPv6 adds the IPv6 entry of native servers to their views:
//   - ipv6Entry {host, domain?, aaaaOnly?, hasA?} — the create dialog offers
//     「入口：IPv4 / IPv6」 (users: host = their own 专属域名 / "" while it is
//     not ready, never the node's domain on a node with names);
//   - admin: ipv6Nodes (IPv6-entry nodes on the server) and ipv6Lost (those
//     falling back to IPv4 because the node has no IPv6 any more) → ⚠.
//
// all: the server's landing nodes (admin counts); names: the user's names
// (user views only). Two queries for the whole list.
func (h *Handler) landingServerIPv6(views map[int64]map[string]interface{}, ss []model.LandingServer, all []model.LandingNode, admin bool, uid int64, names *repo.UserEntryNames) {
	nodeIDs := []int64{}
	for _, s := range ss {
		if s.Source != "shared" && s.NodeID > 0 {
			nodeIDs = append(nodeIDs, s.NodeID)
		}
	}
	if len(nodeIDs) == 0 {
		return
	}
	entries, err := h.repo.LandingIPv6Entries(nodeIDs)
	if err != nil {
		return
	}
	v6Nodes := map[int64]int{}
	if admin {
		for _, n := range all {
			if n.EntryIPv6() && !n.DeletePending {
				v6Nodes[n.LandingServerID]++
			}
		}
	}
	for _, s := range ss {
		v := views[s.ID]
		if v == nil || s.Source == "shared" || s.NodeID <= 0 {
			continue
		}
		e := entries[s.NodeID]
		if e.Available() {
			if admin {
				view := map[string]interface{}{"host": e.Host}
				if e.Domain {
					view["domain"] = true
				}
				if e.AAAAOnly {
					view["aaaaOnly"] = true
				}
				if e.HasA || (e.Domain && !e.DDNS && landingIPv6HostHasA(e.Host)) {
					view["hasA"] = true
				}
				v["ipv6Entry"] = view
			} else {
				host := e.Host
				if !names.Empty() {
					if uh := names.Resolve(uid, s.NodeID, e.Host); uh.Hidden {
						host = ""
					} else if uh.Host != "" {
						host = uh.Host
					}
				}
				v["ipv6Entry"] = map[string]interface{}{"host": host}
			}
		}
		if c := v6Nodes[s.ID]; c > 0 {
			v["ipv6Nodes"] = c
			if !e.Available() {
				v["ipv6Lost"] = c
			}
		}
	}
}

// landingNodeIPv6Lost marks admin views of IPv6-entry nodes whose node has
// no IPv6 entry any more (their 直连 uses the IPv4 address meanwhile).
func (h *Handler) landingNodeIPv6Lost(views []map[string]interface{}, nodes []model.LandingNode, servers map[int64]*model.LandingServer) {
	ids := []int64{}
	seen := map[int64]bool{}
	for _, n := range nodes {
		if s := servers[n.LandingServerID]; n.EntryIPv6() && s != nil && s.Source != "shared" && s.NodeID > 0 && !seen[s.NodeID] {
			seen[s.NodeID] = true
			ids = append(ids, s.NodeID)
		}
	}
	if len(ids) == 0 {
		return
	}
	entries, err := h.repo.LandingIPv6Entries(ids)
	if err != nil {
		return
	}
	for i, n := range nodes {
		if i >= len(views) {
			break
		}
		if s := servers[n.LandingServerID]; s != nil {
			if _, _, lost := repo.LandingDirectHost(n, s, entries[s.NodeID]); lost {
				views[i]["ipv6EntryLost"] = true
			}
		}
	}
}

// landingNodeIPv6View: the node's 入口 (only IPv6-entry nodes get the key).
func landingNodeIPv6View(v map[string]interface{}, n model.LandingNode) {
	if n.EntryIPv6() {
		v["entryFamily"] = model.LandingEntryV6
	}
}

// ---- A record of a hand-typed IPv6-entry hostname (admin ⚠ only) ----

const (
	landingV6ATTL     = 10 * time.Minute
	landingV6ATimeout = 3 * time.Second
)

type landingV6AEntry struct {
	hasA bool
	at   time.Time
	busy bool
}

var landingV6A = struct {
	sync.Mutex
	m map[string]*landingV6AEntry
}{m: map[string]*landingV6AEntry{}}

// landingV6ALookup is replaced in tests.
var landingV6ALookup = func(ctx context.Context, host string) bool {
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	return err == nil && len(ips) > 0
}

// landingIPv6HostHasA: the last known answer for a hostname typed into a
// node's IPv6 field (never blocks: a missing / stale answer starts one
// background lookup and the next list shows it).
func landingIPv6HostHasA(host string) bool {
	landingV6A.Lock()
	defer landingV6A.Unlock()
	e := landingV6A.m[host]
	if e == nil {
		if len(landingV6A.m) > 256 {
			landingV6A.m = map[string]*landingV6AEntry{}
		}
		e = &landingV6AEntry{}
		landingV6A.m[host] = e
	}
	if !e.busy && time.Since(e.at) > landingV6ATTL {
		e.busy = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), landingV6ATimeout)
			defer cancel()
			has := landingV6ALookup(ctx, host)
			landingV6A.Lock()
			e.hasA, e.at, e.busy = has, time.Now(), false
			landingV6A.Unlock()
		}()
	}
	return e.hasA
}
