package handler

import (
	"context"
	"log"
	"net/netip"
	"strings"
	"time"

	"go-backend/internal/ddns"
	"go-backend/internal/store/model"
)

// Plan 381 「国内入口：不用域名」 (node.no_domain).
//
// Chinese clouds freeze the account of a box whose IP is the target of a
// non-ICP domain. A flagged node therefore never has a name of ours pointing
// at it: DDNS and 用户专属域名 stay off (refused), its own DDNS records are
// deleted, a 利群固定入口域名 whose 主入口 is the node pauses (subs carry the
// IP). The stored DDNS record rows stay as config only: they say which
// address source each node address follows, and the panel keeps the node's
// IP literals current itself (noDomainFollow).

const noDomainDDNSRefused = "国内入口不用域名：不能开启 DDNS 或用户专属域名"

// noDomainLastError is shown on a record row whose Cloudflare record went.
const noDomainLastError = "国内入口不用域名：记录已删除，节点地址由面板直接更新"

// noDomainOwnedAddress returns the first of addrs that is one of our DDNS
// record names ("" = none): a flagged node cannot keep such an address.
func (h *Handler) noDomainOwnedAddress(nodeID int64, addrs []string) string {
	records, err := h.repo.ListAllDDNSRecords()
	if err != nil {
		return ""
	}
	ours := map[string]bool{}
	for _, rec := range records {
		ours[strings.ToLower(strings.TrimSpace(rec.Domain))] = true
	}
	for _, a := range addrs {
		a = strings.ToLower(strings.TrimSuffix(strings.Trim(strings.TrimSpace(a), "[]"), "."))
		if a != "" && ours[a] {
			return a
		}
	}
	return ""
}

// noDomainChanged: the flag just went on — delete the node's own records
// and let the 303 / 利群 passes pause the names pointing at it.
func (h *Handler) noDomainChanged(nodeID int64) {
	m := h.ddnsState()
	m.pending.Add(1)
	go func() {
		defer m.pending.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		h.noDomainCleanup(ctx, nodeID)
		h.userSubKick()
		h.lkEntryDomainKick()
	}()
}

// noDomainCleanupAll runs the cleanup for every flagged node (startup: a
// record left from before the flag, or deleted by hand, is settled once).
func (h *Handler) noDomainCleanupAll(ctx context.Context) {
	ids, err := h.repo.NoDomainNodeIDs()
	if err != nil {
		log.Printf("[no-domain] list: %v", err)
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		h.noDomainCleanup(ctx, id)
	}
}

// noDomainCleanup deletes the node's own DDNS records (comment FLVX DDNS,
// same name) from Cloudflare and forgets their ids. Records the panel did not
// write are left alone (logged). Serialized with the node's DDNS sync.
func (h *Handler) noDomainCleanup(ctx context.Context, nodeID int64) {
	if h == nil || h.repo == nil {
		return
	}
	lock := h.ddnsState().nodeLock(nodeID)
	lock.Lock()
	defer lock.Unlock()
	node, err := h.repo.GetNodeByID(nodeID)
	if err != nil || node == nil || !node.NoDomain {
		return
	}
	records, err := h.repo.GetNodeDDNSRecords(nodeID)
	if err != nil {
		return
	}
	var client *ddns.Client
	for _, rec := range records {
		if rec.RecordID == "" {
			continue
		}
		if client == nil {
			provider, err := h.repo.GetDNSProvider(node.DDNSProviderID)
			if err != nil || provider == nil {
				log.Printf("[no-domain] node %d: DNS 服务商不可用，记录 %s 未删除", nodeID, rec.Domain)
				return
			}
			client = h.ddnsClient(provider)
		}
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		cur, err := client.GetRecord(cctx, rec.ZoneID, rec.RecordID)
		switch {
		case err != nil && isCFNotFound(err):
			// already gone
		case err != nil:
			cancel()
			log.Printf("[no-domain] node %d %s: read record: %v", nodeID, rec.Domain, err)
			continue
		case cur.Comment != ddns.RecordComment || !strings.EqualFold(strings.TrimSuffix(cur.Name, "."), rec.Domain):
			cancel()
			log.Printf("[no-domain] node %d %s: record %s is not ours (%s %q), left alone", nodeID, rec.Domain, rec.RecordID, cur.Name, cur.Comment)
			continue
		default:
			if err := client.DeleteRecord(cctx, rec.ZoneID, rec.RecordID); err != nil && !isCFNotFound(err) {
				cancel()
				log.Printf("[no-domain] node %d %s: delete record: %v", nodeID, rec.Domain, err)
				continue
			}
			log.Printf("[no-domain] node %d %s %s record deleted (%s)", nodeID, rec.RecordType, rec.Domain, cur.Content)
		}
		cancel()
		_ = h.repo.UpdateDDNSRecordState(rec.ID, map[string]interface{}{
			"record_id": "", "status": model.DDNSStatusPending, "last_error": noDomainLastError,
			"applied": false, "fail_count": 0, "next_retry_at": int64(0),
		})
	}
}

// noDomainFollow keeps a flagged node's IP literals current without DNS: for
// each stored record row (the address source it follows: 电信 240e, 联通
// 2408, 上报出口 IPv4 …), when the agent's address for that source changed
// and the old address is a literal in the node fields, the literal is
// replaced and the usual node-update sync runs (tunnel entry addresses,
// hops, listen IPs) — subscriptions then carry the new IP. Called with the
// node's DDNS lock held (from ddnsSyncNode).
func (h *Handler) noDomainFollow(node *model.Node, records []model.NodeDDNSRecord) {
	m := h.ddnsState()
	online, _, clientIP := h.ddnsSession(node.ID)
	if !online {
		return
	}
	addrs, _ := m.addrsOf(node.ID)
	now := m.now()
	for _, rec := range records {
		if rec.Source == ddns.SourceStatic {
			continue // a fixed address never moves
		}
		seenIP := clientIP
		if rec.Source == ddns.SourceReported {
			seenIP = node.ReportedIPV4
		}
		desired, ok := ddns.SelectAddress(rec.RecordType, rec.Source, rec.SourcePrefix, addrs, seenIP)
		if !ok || desired == "" || noDomainSameIP(desired, rec.CurrentIP) {
			continue
		}
		old := rec.CurrentIP
		if old != "" {
			oldNode, newNode, err := h.repo.ReplaceNodeAddressLiteral(node.ID, old, desired)
			if err != nil {
				log.Printf("[no-domain] node %d %s: address %s -> %s: %v", node.ID, rec.Domain, old, desired, err)
				continue
			}
			if oldNode != nil && newNode != nil {
				result := h.syncNodeUpdate(oldNode, newNode)
				log.Printf("[no-domain] node %d address %s -> %s (%s): %d tunnels, %d rules, %d failures",
					node.ID, old, desired, rec.Source, result.TunnelsUpdated, result.RulesUpdated, len(result.Failures))
				node = newNode
			} else {
				log.Printf("[no-domain] node %d %s source %s now %s (node fields did not hold %s)", node.ID, rec.Domain, rec.Source, desired, old)
			}
		}
		_ = h.repo.UpdateDDNSRecordState(rec.ID, map[string]interface{}{"current_ip": desired, "last_check_at": now.UnixMilli()})
	}
}

func noDomainSameIP(a, b string) bool {
	x, err1 := netip.ParseAddr(strings.Trim(strings.TrimSpace(a), "[]"))
	y, err2 := netip.ParseAddr(strings.Trim(strings.TrimSpace(b), "[]"))
	if err1 != nil || err2 != nil {
		return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	return x.Unmap() == y.Unmap()
}
