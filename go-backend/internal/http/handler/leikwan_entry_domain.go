package handler

// 利群固定入口域名 (plan 370, user 12-02 ~23:55 TW). NekoBox binds a 分流 rule
// to the node object of the sub it came from; when the 利群 nodes carried the
// 主入口's IP, every 换主入口 changed the nodes and the user had to re-pick
// them. Now every user with a 利群 grant (admins too) owns ONE fixed name
// <label>.<zone> — a CNAME to the current 主入口's DDNS main domain (A = the
// entry's IPv4 when it has none), TTL 60, DNS only — and subscriptions and
// links carry the name. 换主入口 only re-points the record: the grace of the
// old entry is held until the zone's authoritative servers answer the new
// target, then runs its 3 min (plan 364) from that moment; a sub pull no
// longer ends it (the client address did not change).
//
// Lifecycle (plan 303 semantics): grant / user 停用, 到期 → record deleted,
// name kept (same name back on 启用 / 续期); grant or user deleted → record
// deleted, name retired (a retired label is never handed out again — labels
// are unique across this table and user_subdomain). A fresh name is handed
// out only after the authoritative servers answer it (never a public
// resolver: imgamer.top caches NXDOMAIN for 30 min); until then, and when the
// zone is full or creating keeps failing (admin ⚠), the IP stays in use.
//
// Reused from plan 303: the zone cache (userSubCheckZone — quota / room,
// authoritative servers, listing), label generator, error texts, backoff.
// Only records carrying ddns.EntryRecordComment and known by id are changed.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"go-backend/internal/ddns"
	"go-backend/internal/linechain"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/sublink"
	"go-backend/internal/usersub"
)

const (
	lkDomainFullEvery   = 10 * time.Minute
	lkDomainFastWait    = 200 * time.Millisecond
	lkDomainConfirmWait = 20 * time.Second // per pass; a slower answer is picked up by the next one
	lkDomainRecheck     = 5 * time.Second  // next pass while a name waits for its answer
	// lkDomainSilentReady: no authoritative server known (zone check failed) —
	// an API-verified record counts as answered after this long.
	lkDomainSilentReady = 30 * time.Second
)

type lkEntryDomainManager struct {
	mu       sync.Mutex
	run      sync.Mutex
	kick     chan struct{}
	lastFull time.Time
	nextDue  time.Time
	warn     string // admin ⚠ text of the last pass not tied to one name (no zone …)
	now      func() time.Time
	// answer (tests): replaces the authoritative query; checked=false = no
	// server to ask.
	answer func(name, qtype string) (values []string, checked bool)
	// confirmWait: how long one pass waits for an answer (tests: short).
	confirmWait time.Duration
}

var lkDomainInit sync.Mutex

func (h *Handler) lkDomainState() *lkEntryDomainManager {
	lkDomainInit.Lock()
	defer lkDomainInit.Unlock()
	if h.lkDomain == nil {
		h.lkDomain = &lkEntryDomainManager{kick: make(chan struct{}, 1), now: time.Now, confirmWait: lkDomainConfirmWait}
	}
	return h.lkDomain
}

// SetLeiKwanEntryDomainAnswer replaces the authoritative check (tests).
func (h *Handler) SetLeiKwanEntryDomainAnswer(fn func(name, qtype string) ([]string, bool)) {
	m := h.lkDomainState()
	m.mu.Lock()
	m.answer = fn
	m.confirmWait = time.Second
	m.mu.Unlock()
}

// lkEntryDomainKick asks for a pass right away (never blocks).
func (h *Handler) lkEntryDomainKick() {
	if h == nil {
		return
	}
	m := h.lkDomainState()
	select {
	case m.kick <- struct{}{}:
	default:
	}
}

// runLeiKwanEntryDomainLoop: a pass on every kick and every 10 min (idle
// panels: two COUNT queries); names waiting for an answer / a retry wake it
// sooner.
func (h *Handler) runLeiKwanEntryDomainLoop(ctx context.Context) {
	defer h.jobsWG.Done()
	m := h.lkDomainState()
	timer := time.NewTimer(60 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-m.kick:
			select {
			case <-ctx.Done():
				return
			case <-time.After(lkDomainFastWait):
			}
		}
		m.mu.Lock()
		full := m.now().Sub(m.lastFull) >= lkDomainFullEvery
		m.mu.Unlock()
		passCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		h.lkEntryDomainPass(passCtx, full, false)
		cancel()
		m.mu.Lock()
		wait := lkDomainFullEvery - m.now().Sub(m.lastFull)
		if !m.nextDue.IsZero() {
			if d := m.nextDue.Sub(m.now()); d < wait {
				wait = d
			}
		}
		m.mu.Unlock()
		if wait < time.Second {
			wait = time.Second
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(wait)
	}
}

// LeiKwanEntryDomainPassNow runs one pass synchronously (tests, admin).
func (h *Handler) LeiKwanEntryDomainPassNow(full bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	h.lkEntryDomainPass(ctx, full, true)
}

// lkDomainTarget is what a name should point at now.
type lkDomainTarget struct {
	Type   string // CNAME | A ("" = nothing usable)
	Value  string
	NodeID int64
	Name   string // entry node name
}

// lkDomainFacts: the entry nodes' DDNS main records and addresses.
type lkDomainFacts struct {
	nodes map[int64]repo.LeiKwanEntryTarget
}

func (f *lkDomainFacts) target(nodeID int64) lkDomainTarget {
	n, ok := f.nodes[nodeID]
	if !ok {
		return lkDomainTarget{NodeID: nodeID}
	}
	t := lkDomainTarget{NodeID: nodeID, Name: n.Name}
	if n.NoDomain {
		return t // plan 381: nothing may point here (the name is paused)
	}
	if n.DDNSEnabled && n.Main.Domain != "" && n.Main.Synced && !n.Main.V6Only {
		t.Type, t.Value = "CNAME", n.Main.Domain
		return t
	}
	if ip := lkEntryIPv4(n); ip != "" {
		t.Type, t.Value = "A", ip
	}
	return t
}

// noDomain (plan 381): the node is a 「国内入口：不用域名」 node.
func (f *lkDomainFacts) noDomain(nodeID int64) bool {
	n, ok := f.nodes[nodeID]
	return ok && n.NoDomain
}

// lkEntryIPv4: the entry's IPv4 (node address, else the reported / v4 field).
func lkEntryIPv4(n repo.LeiKwanEntryTarget) string {
	for _, raw := range []string{n.ServerIP, n.ServerIPv4} {
		if a, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(raw), "[]")); err == nil && a.Is4() {
			return a.String()
		}
	}
	return ""
}

// lkDomainLifecycle: the state a user's name should be in.
func lkDomainLifecycle(g *model.LeiKwanGrant, u *model.User, now int64) (state, reason string) {
	switch {
	case u == nil:
		return model.LeiKwanEntryDomainRetired, model.LeiKwanEntryDomainReasonUserDeleted
	case g == nil:
		return model.LeiKwanEntryDomainRetired, model.LeiKwanEntryDomainReasonGrantGone
	case g.Status != 1:
		return model.LeiKwanEntryDomainPaused, model.LeiKwanEntryDomainReasonGrantOff
	case u.Status != 1:
		return model.LeiKwanEntryDomainPaused, model.LeiKwanEntryDomainReasonDisabled
	case u.ExpTime > 0 && u.ExpTime < now:
		return model.LeiKwanEntryDomainPaused, model.LeiKwanEntryDomainReasonExpired
	}
	return model.LeiKwanEntryDomainActive, ""
}

// lkEntryDomainPass is one pass: lifecycle, reservations, Cloudflare,
// authoritative confirmation, held graces. force: ignore retry backoff.
func (h *Handler) lkEntryDomainPass(ctx context.Context, full, force bool) {
	if h == nil || h.repo == nil {
		return
	}
	m := h.lkDomainState()
	m.run.Lock()
	defer m.run.Unlock()
	now := m.now()
	m.mu.Lock()
	if full {
		m.lastFull = now
	}
	m.nextDue = time.Time{}
	m.mu.Unlock()
	work, err := h.repo.LeiKwanEntryDomainWork()
	if err != nil {
		log.Printf("[leikwan-domain] facts: %v", err)
		return
	}
	if !work {
		m.mu.Lock()
		m.warn = ""
		m.mu.Unlock()
		return
	}
	grants, err := h.repo.ListLeiKwanGrants()
	if err != nil {
		log.Printf("[leikwan-domain] grants: %v", err)
		return
	}
	rows, err := h.repo.ListLeiKwanEntryDomains(false)
	if err != nil {
		log.Printf("[leikwan-domain] names: %v", err)
		return
	}
	grantOf := map[int64]*model.LeiKwanGrant{}
	ids := map[int64]bool{}
	nodeIDs := map[int64]bool{}
	for i := range grants {
		grantOf[grants[i].UserID] = &grants[i]
		ids[grants[i].UserID] = true
		nodeIDs[grants[i].MainEntryNodeID] = true
	}
	for _, row := range rows {
		ids[row.UserID] = true
	}
	users, err := h.repo.LeiKwanEntryDomainUsers(userSubKeys(ids))
	if err != nil {
		log.Printf("[leikwan-domain] users: %v", err)
		return
	}
	userOf := func(id int64) *model.User {
		if u, ok := users[id]; ok {
			return &u
		}
		return nil
	}
	touched := map[int64]bool{}

	// Entry facts: the grants' 主入口 plus every 利群入口 (zone of a new name).
	var entryGroup int64
	if s, _ := h.repo.GetLeiKwanSetting(); s != nil {
		entryGroup = s.EntryGroupID
	}
	groupIDs := []int64{}
	if entryGroup > 0 {
		if members, err := h.repo.NodeIDsInGroup(entryGroup); err == nil {
			for _, id := range members {
				nodeIDs[id] = true
				groupIDs = append(groupIDs, id)
			}
		}
	}
	targets, err := h.repo.LeiKwanEntryTargets(userSubKeys(nodeIDs))
	if err != nil {
		log.Printf("[leikwan-domain] entries: %v", err)
		return
	}
	facts := &lkDomainFacts{nodes: targets}

	// 1. Lifecycle of the existing names.
	nameOf := map[int64]model.LeiKwanEntryDomain{}
	for _, row := range rows {
		state, reason := lkDomainLifecycle(grantOf[row.UserID], userOf(row.UserID), now.UnixMilli())
		if g := grantOf[row.UserID]; state == model.LeiKwanEntryDomainActive && g != nil && facts.noDomain(g.MainEntryNodeID) {
			// Plan 381: the 主入口 is a 「国内入口：不用域名」 node — the record
			// goes (the name is kept), subs / links carry the IP.
			state, reason = model.LeiKwanEntryDomainPaused, model.LeiKwanEntryDomainReasonNoDomain
		}
		if _, dup := nameOf[row.UserID]; dup && state != model.LeiKwanEntryDomainRetired {
			state, reason = model.LeiKwanEntryDomainRetired, model.LeiKwanEntryDomainReasonGrantGone // never two live names per user
		}
		if state != row.State || reason != row.Reason {
			fields := map[string]interface{}{"state": state, "reason": reason}
			if state == model.LeiKwanEntryDomainRetired {
				fields["retired_at"] = now.UnixMilli()
			}
			if err := h.repo.UpdateLeiKwanEntryDomain(row.ID, fields); err != nil {
				log.Printf("[leikwan-domain] %s: %v", row.Domain, err)
				continue
			}
			log.Printf("[leikwan-domain] %s %s (%s)", row.Domain, state, reason)
			row.State, row.Reason = state, reason
			touched[row.UserID] = true
		}
		if row.State != model.LeiKwanEntryDomainRetired {
			nameOf[row.UserID] = row
		}
	}

	// 2. Reservations: every grant whose user exists gets a name (paused
	// when the grant / user is off).
	warn := ""
	for _, g := range grants {
		if _, ok := nameOf[g.UserID]; ok {
			continue
		}
		if facts.noDomain(g.MainEntryNodeID) {
			continue // plan 381: no name while the 主入口 takes none
		}
		u := userOf(g.UserID)
		if u == nil {
			continue
		}
		row, err := h.lkDomainReserve(ctx, &g, u, facts, groupIDs, now)
		if err != nil {
			warn = "入口域名创建失败：" + err.Error()
			continue
		}
		nameOf[g.UserID] = *row
	}
	m.mu.Lock()
	m.warn = warn
	m.mu.Unlock()

	// Zones of the names (room for creates, authoritative servers).
	zoneWant := map[string][2]interface{}{}
	cappedZone := map[string]bool{}
	all, err := h.repo.ListLeiKwanEntryDomains(true)
	if err != nil {
		log.Printf("[leikwan-domain] reload: %v", err)
		return
	}
	for _, row := range all {
		if (row.RecordID != "" || row.State == model.LeiKwanEntryDomainActive) && row.ZoneID != "" && row.ProviderID > 0 {
			key := userSubZoneKey(row.ProviderID, row.ZoneID)
			zoneWant[key] = [2]interface{}{row.ProviderID, row.ZoneID}
			cappedZone[key] = cappedZone[key] || row.Status == model.UserSubdomainSyncCapped
		}
	}
	us := h.userSubState()
	for key, ref := range zoneWant {
		us.mu.Lock()
		z := us.zones[key]
		us.mu.Unlock()
		retry := z != nil && z.Error != "" && now.Sub(time.UnixMilli(z.CheckedAt)) >= 30*time.Second
		// The 303 pass lists the same zone every 10 min: reuse a fresh listing.
		stale := z != nil && now.Sub(time.UnixMilli(z.CheckedAt)) >= lkDomainFullEvery-time.Minute
		// A name waiting for room re-lists its zone on every full pass.
		if z == nil || z.CheckedAt == 0 || (full && (stale || cappedZone[key])) || retry {
			h.userSubCheckZone(ctx, ref[0].(int64), ref[1].(string))
		}
	}

	// 3. Cloudflare, row by row.
	var next time.Time
	due := func(at time.Time) {
		if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	for _, row := range all {
		if ctx.Err() != nil {
			break
		}
		if row.State == model.LeiKwanEntryDomainRetired && row.RecordID == "" {
			continue
		}
		if !force && row.Status == model.UserSubdomainSyncFailed && row.NextRetryAt > now.UnixMilli() {
			due(time.UnixMilli(row.NextRetryAt))
			continue
		}
		want := lkDomainTarget{}
		if row.State == model.LeiKwanEntryDomainActive {
			if g := grantOf[row.UserID]; g != nil {
				want = facts.target(g.MainEntryNodeID)
			}
		}
		if h.lkDomainSync(ctx, row, want, full, now) {
			touched[row.UserID] = true
		}
	}

	// 4. Authoritative confirmation (fresh names, re-points).
	if h.lkDomainConfirm(ctx, now) {
		due(m.now().Add(lkDomainRecheck))
	}

	// 5. Held graces: release once the name answers the grant's 主入口.
	if released := h.lkDomainReleaseGraces(now); len(released) > 0 {
		for _, uid := range released {
			touched[uid] = true
		}
	}
	rowsAfter, _ := h.repo.ListLeiKwanEntryDomains(false)
	for _, row := range rowsAfter {
		if row.Status == model.UserSubdomainSyncFailed && row.NextRetryAt > 0 {
			due(time.UnixMilli(row.NextRetryAt))
		}
	}
	m.mu.Lock()
	m.nextDue = next
	m.mu.Unlock()
	for uid := range touched {
		h.subState().cache.purgeUser(uid)
	}
}

// lkDomainReserve stores a fresh random name for the grant's user in the
// zone of the 主入口's DDNS record (else any 利群入口's). DB only.
func (h *Handler) lkDomainReserve(ctx context.Context, g *model.LeiKwanGrant, u *model.User, facts *lkDomainFacts, group []int64, now time.Time) (*model.LeiKwanEntryDomain, error) {
	candidates := append([]int64{g.MainEntryNodeID}, group...)
	sort.SliceStable(candidates[1:], func(i, j int) bool { return candidates[1+i] < candidates[1+j] })
	var zoneNode *repo.LeiKwanEntryTarget
	for _, id := range candidates {
		if n, ok := facts.nodes[id]; ok && !n.NoDomain && n.DDNSEnabled && n.ProviderID > 0 && n.Main.ZoneID != "" && n.Main.Domain != "" {
			n := n
			zoneNode = &n
			break
		}
	}
	if zoneNode == nil {
		return nil, errors.New("利群入口都没有 DDNS 域名，找不到可用的 DNS 区域")
	}
	zoneName := h.userSubZoneName(ctx, repo.UserSubdomainNode{ID: zoneNode.ID, ProviderID: zoneNode.ProviderID, Main: zoneNode.Main})
	if zoneName == "" {
		return nil, errors.New("Cloudflare 区域名还不知道（稍后重试）")
	}
	us := h.userSubState()
	us.mu.Lock()
	var listed map[string][]ddns.Record
	if z := us.zones[userSubZoneKey(zoneNode.ProviderID, zoneNode.Main.ZoneID)]; z != nil {
		listed = z.byName
	}
	us.mu.Unlock()
	state, reason := lkDomainLifecycle(g, u, now.UnixMilli())
	for attempt := 0; attempt < 8; attempt++ {
		label := usersub.NewLabel()
		domain := label + "." + zoneName
		if taken, err := h.repo.UserSubdomainLabelTaken(label); err != nil {
			return nil, err
		} else if taken || len(listed[domain]) > 0 {
			continue
		}
		row := &model.LeiKwanEntryDomain{UserID: g.UserID, Label: label, Domain: domain, ProviderID: zoneNode.ProviderID,
			ZoneID: zoneNode.Main.ZoneID, State: state, Reason: reason, Status: model.UserSubdomainSyncPending}
		if err := h.repo.CreateLeiKwanEntryDomain(row); err != nil {
			low := strings.ToLower(err.Error())
			if strings.Contains(low, "unique") || strings.Contains(low, "duplicate") {
				continue
			}
			return nil, err
		}
		log.Printf("[leikwan-domain] %s reserved for user %d (%s)", domain, g.UserID, state)
		return row, nil
	}
	return nil, errors.New("没有找到空闲的名字")
}

// lkDomainSync brings one name's record in line with want (Type "" = no
// record: paused / retired). True when what clients get may have changed.
func (h *Handler) lkDomainSync(ctx context.Context, row model.LeiKwanEntryDomain, want lkDomainTarget, full bool, now time.Time) bool {
	us := h.userSubState()
	zoneKey := userSubZoneKey(row.ProviderID, row.ZoneID)
	us.mu.Lock()
	z := us.zones[zoneKey]
	var listing *userSubZone
	if full && z != nil && z.Error == "" && z.byID != nil {
		listing = z
	}
	us.mu.Unlock()
	active := row.State == model.LeiKwanEntryDomainActive
	if active && want.Type == "" {
		// Keep whatever the record holds (the user still needs the name).
		h.lkDomainFail(row, ddnsConfigErr("主入口既没有 DDNS 主域名，也没有 IPv4 地址，入口域名指不过去"), now)
		return false
	}
	needs := false
	if active {
		needs = row.RecordID == "" || !strings.EqualFold(row.Target, want.Value) || row.RecordType != want.Type || row.Status != model.UserSubdomainSyncSynced || row.TargetNodeID != want.NodeID
		if !needs && listing != nil {
			cur, ok := listing.byID[row.RecordID]
			needs = !ok || !strings.EqualFold(strings.TrimSuffix(cur.Content, "."), want.Value) || cur.Type != want.Type || cur.Proxied || cur.TTL != ddns.EntryRecordTTL
		}
	} else {
		needs = row.RecordID != "" || row.Status != model.UserSubdomainSyncSynced
		if !needs && listing != nil {
			for _, rec := range listing.byName[strings.ToLower(row.Domain)] {
				if ddns.IsEntryRecord(rec) {
					needs = true // our leftover
				}
			}
		}
	}
	if !needs {
		return false
	}
	provider, err := h.repo.GetDNSProvider(row.ProviderID)
	if err != nil || provider == nil {
		h.lkDomainFail(row, ddnsConfigErr("DNS 服务商不存在或已删除"), now)
		return false
	}
	client := h.ddnsClient(provider)
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if !active {
		ids := []string{}
		if row.RecordID != "" {
			ids = append(ids, row.RecordID)
		}
		if listing != nil {
			for _, rec := range listing.byName[strings.ToLower(row.Domain)] {
				if ddns.IsEntryRecord(rec) && rec.ID != row.RecordID {
					ids = append(ids, rec.ID)
				}
			}
		}
		for _, id := range ids {
			if err := client.DeleteEntryRecord(cctx, row.ZoneID, id, row.Domain); err != nil && !errors.Is(err, ddns.ErrNotEntryRecord) {
				h.lkDomainFail(row, err, now)
				return false
			}
		}
		_ = h.repo.UpdateLeiKwanEntryDomain(row.ID, map[string]interface{}{
			"record_id": "", "record_type": "", "target": "", "target_node_id": int64(0), "dns_target": "", "dns_node_id": int64(0),
			"status": model.UserSubdomainSyncSynced, "last_error": "", "fail_count": 0, "next_retry_at": int64(0), "last_sync_at": now.UnixMilli(),
		})
		if row.RecordID != "" {
			us.mu.Lock()
			if z := us.zones[zoneKey]; z != nil && z.Used > 0 {
				z.Used--
			}
			us.mu.Unlock()
			log.Printf("[leikwan-domain] %s record deleted (%s %s)", row.Domain, row.State, row.Reason)
		}
		return true
	}
	recordID := row.RecordID
	if recordID != "" {
		if _, err := client.UpdateEntryRecord(cctx, row.ZoneID, recordID, want.Type, row.Domain, want.Value); err != nil {
			switch {
			case ddns.IsNotFound(err):
				recordID = "" // removed in the dashboard: create it again
			case row.RecordType != "" && row.RecordType != want.Type && !ddns.IsAuthError(err):
				// Type change refused: replace the record (a gap of one call).
				if derr := client.DeleteEntryRecord(cctx, row.ZoneID, recordID, row.Domain); derr != nil && !errors.Is(derr, ddns.ErrNotEntryRecord) {
					h.lkDomainFail(row, err, now)
					return false
				}
				recordID = ""
			default:
				h.lkDomainFail(row, err, now)
				return false
			}
		}
	}
	created := false
	if recordID == "" {
		existing, err := client.ListRecords(cctx, row.ZoneID, row.Domain, "")
		if err != nil {
			h.lkDomainFail(row, err, now)
			return false
		}
		for _, rec := range existing {
			if ddns.IsEntryRecord(rec) && (rec.Type == "CNAME" || rec.Type == "A") && recordID == "" {
				recordID = rec.ID // ours (left over): adopt
				continue
			}
			h.lkDomainFail(row, ddnsConfigErr("Cloudflare 里已有同名 %s 记录（不是面板创建的）", rec.Type), now)
			return false
		}
		if recordID != "" {
			if _, err := client.UpdateEntryRecord(cctx, row.ZoneID, recordID, want.Type, row.Domain, want.Value); err != nil {
				h.lkDomainFail(row, err, now)
				return false
			}
		} else {
			us.mu.Lock()
			z := us.zones[zoneKey]
			room, known := 0, false
			if z != nil && z.CheckedAt > 0 && z.Error == "" && z.Quota > 0 {
				room, known = usersub.Room(z.Used, z.Quota), true
			}
			used, quota := 0, 0
			if z != nil {
				used, quota = z.Used, z.Quota
			}
			us.mu.Unlock()
			if known && room <= 0 {
				h.lkDomainCapped(row, fmt.Sprintf("Cloudflare 记录数已到上限（%d / %d，预留 %d 条给管理员 DDNS）", used, quota, usersub.CapReserve))
				return false
			}
			rec, err := client.CreateEntryRecord(cctx, row.ZoneID, want.Type, row.Domain, want.Value)
			if err != nil {
				if ddns.IsQuotaError(err) {
					us.mu.Lock()
					if z := us.zones[zoneKey]; z != nil && z.Quota > 0 {
						z.Used = z.Quota
					}
					us.mu.Unlock()
					h.lkDomainCapped(row, "Cloudflare 记录数已到上限："+err.Error())
					return false
				}
				h.lkDomainFail(row, err, now)
				return false
			}
			recordID, created = rec.ID, true
			us.mu.Lock()
			if z := us.zones[zoneKey]; z != nil {
				z.Used++
			}
			us.mu.Unlock()
		}
	}
	cur, err := client.GetRecord(cctx, row.ZoneID, recordID)
	if err == nil && (cur.Type != want.Type || !strings.EqualFold(strings.TrimSuffix(cur.Name, "."), row.Domain) ||
		!strings.EqualFold(strings.TrimSuffix(cur.Content, "."), want.Value)) {
		err = fmt.Errorf("读回的记录不对（%s %s → %s）", cur.Type, cur.Name, cur.Content)
	}
	if err != nil {
		if created {
			_ = h.repo.UpdateLeiKwanEntryDomain(row.ID, map[string]interface{}{"record_id": recordID})
			row.RecordID = recordID
		}
		h.lkDomainFail(row, fmt.Errorf("记录已提交，读回校验失败：%w", err), now)
		return false
	}
	_ = h.repo.UpdateLeiKwanEntryDomain(row.ID, map[string]interface{}{
		"record_id": recordID, "record_type": want.Type, "target": strings.ToLower(want.Value), "target_node_id": want.NodeID,
		"status": model.UserSubdomainSyncSynced, "last_error": "", "fail_count": 0, "next_retry_at": int64(0), "last_sync_at": now.UnixMilli(),
	})
	switch {
	case created:
		log.Printf("[leikwan-domain] %s %s %s created (entry %s)", row.Domain, want.Type, want.Value, want.Name)
	case !strings.EqualFold(row.Target, want.Value):
		log.Printf("[leikwan-domain] %s re-pointed %s → %s %s (entry %s)", row.Domain, row.Target, want.Type, want.Value, want.Name)
	}
	return false // clients see the change once the authoritative servers answer it
}

func (h *Handler) lkDomainFail(row model.LeiKwanEntryDomain, err error, now time.Time) {
	fails := row.FailCount + 1
	delay := ddns.Backoff(fails)
	if row.ReadyAt == 0 || row.Target != "" {
		delay = userSubFreshBackoff(fails) // fresh names / re-points are retried quickly
	}
	var cfg *ddnsConfigError
	if errors.As(err, &cfg) || ddns.IsAuthError(err) {
		delay = 10 * time.Minute
		if fails < usersub.FailShow {
			fails = usersub.FailShow
		}
	}
	msg := userSubErrText(err)
	_ = h.repo.UpdateLeiKwanEntryDomain(row.ID, map[string]interface{}{
		"status": model.UserSubdomainSyncFailed, "last_error": lkTrim(msg, 250), "fail_count": fails, "next_retry_at": now.Add(delay).UnixMilli(),
	})
	if fails == 1 || fails == usersub.FailShow || fails%10 == 0 {
		log.Printf("[leikwan-domain] %s sync failed (%d): %s", row.Domain, fails, msg)
	}
}

func (h *Handler) lkDomainCapped(row model.LeiKwanEntryDomain, msg string) {
	if row.Status == model.UserSubdomainSyncCapped && row.LastError == msg {
		return
	}
	_ = h.repo.UpdateLeiKwanEntryDomain(row.ID, map[string]interface{}{
		"status": model.UserSubdomainSyncCapped, "last_error": lkTrim(msg, 250), "fail_count": 0, "next_retry_at": int64(0),
	})
	log.Printf("[leikwan-domain] %s waits for room in the zone: %s", row.Domain, msg)
}

func lkTrim(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// lkDomainConfirm: names whose record (API-verified) is not yet seen on the
// zone's authoritative servers are asked until they answer the record's
// content (≤ lkDomainConfirmWait per pass). Returns true when some name is
// still waiting.
func (h *Handler) lkDomainConfirm(ctx context.Context, start time.Time) bool {
	rows, err := h.repo.ListLeiKwanEntryDomains(false)
	if err != nil {
		return false
	}
	left := []model.LeiKwanEntryDomain{}
	for _, row := range rows {
		if row.State == model.LeiKwanEntryDomainActive && row.RecordID != "" && row.Target != "" &&
			(row.ReadyAt == 0 || !strings.EqualFold(row.DNSTarget, row.Target) || row.DNSNodeID != row.TargetNodeID) {
			left = append(left, row)
		}
	}
	m := h.lkDomainState()
	m.mu.Lock()
	limit := m.confirmWait
	m.mu.Unlock()
	for len(left) > 0 && ctx.Err() == nil {
		next := left[:0]
		for _, row := range left {
			ok, checked := h.lkDomainAnswered(ctx, row)
			if !checked && m.now().Sub(time.UnixMilli(row.LastSyncAt)) >= lkDomainSilentReady {
				ok = true // no server to ask: the API-verified record counts
			}
			if !ok {
				next = append(next, row)
				continue
			}
			at := m.now().UnixMilli()
			fields := map[string]interface{}{"dns_target": row.Target, "dns_node_id": row.TargetNodeID, "dns_at": at}
			if row.ReadyAt == 0 {
				fields["ready_at"] = at
			}
			_ = h.repo.UpdateLeiKwanEntryDomain(row.ID, fields)
			h.subState().cache.purgeUser(row.UserID)
			how := "authoritative DNS answers"
			if !checked {
				how = "API-verified; no authoritative server to ask"
			}
			log.Printf("[leikwan-domain] %s answers %s %s (%s, %v after the pass)", row.Domain, row.RecordType, row.Target, how, m.now().Sub(start).Round(100*time.Millisecond))
		}
		left = next
		if len(left) == 0 {
			return false
		}
		if m.now().Sub(start) >= limit {
			return true
		}
		select {
		case <-ctx.Done():
		case <-time.After(500 * time.Millisecond):
		}
	}
	return len(left) > 0
}

// lkDomainAnswered: every authoritative server of the name's zone answers
// the record's current content. checked=false: no server known.
func (h *Handler) lkDomainAnswered(ctx context.Context, row model.LeiKwanEntryDomain) (ok, checked bool) {
	m := h.lkDomainState()
	m.mu.Lock()
	fn := m.answer
	m.mu.Unlock()
	match := func(values []string) bool {
		for _, v := range values {
			if strings.EqualFold(strings.TrimSuffix(v, "."), row.Target) {
				return true
			}
		}
		return false
	}
	if fn != nil {
		values, checked := fn(row.Domain, row.RecordType)
		return checked && match(values), checked
	}
	us := h.userSubState()
	us.mu.Lock()
	var servers []string
	if z := us.zones[userSubZoneKey(row.ProviderID, row.ZoneID)]; z != nil {
		servers = append(servers, z.authIPs...)
	}
	us.mu.Unlock()
	if len(servers) == 0 {
		return false, false
	}
	for _, server := range servers {
		values, err := ddns.AuthoritativeAnswer(ctx, server, row.Domain, row.RecordType)
		if err != nil || !match(values) {
			return false, true
		}
	}
	return true, true
}

// lkDomainReleaseGraces: grants whose grace is held for a re-point start
// their 3 min once the owner's name answers the grant's 主入口 — or at once
// when there is no handed-out name to wait for. Returns the released users.
func (h *Handler) lkDomainReleaseGraces(now time.Time) []int64 {
	grants, err := h.repo.ListLeiKwanGrants()
	if err != nil {
		return nil
	}
	held := []model.LeiKwanGrant{}
	for _, g := range grants {
		if g.EntryDNSWait == 1 {
			held = append(held, g)
		}
	}
	if len(held) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(held))
	for _, g := range held {
		ids = append(ids, g.UserID)
	}
	names, err := h.repo.LeiKwanEntryDomainsOf(ids)
	if err != nil {
		return nil
	}
	out := []int64{}
	leiKwanRuleMu.Lock()
	defer leiKwanRuleMu.Unlock()
	for _, g := range held {
		d, ok := names[g.UserID]
		at, main := int64(0), g.MainEntryNodeID
		switch {
		case !ok || !d.HandedOut():
			at, main = now.UnixMilli(), 0 // nothing to wait for
		case d.DNSNodeID == g.MainEntryNodeID && strings.EqualFold(d.DNSTarget, d.Target) && d.DNSAt > 0:
			at = d.DNSAt
		default:
			continue
		}
		if done, err := h.repo.ReleaseLeiKwanEntryDNSWait(g.UserID, main, at); err == nil && done {
			log.Printf("利群：用户 %d 的入口域名已指向新主入口，旧入口至少再保留 %d 分钟，没有新连接 %d 分钟后只保留已有连接", g.UserID, int(lkOpenMin/time.Minute), int(lkQuietFor/time.Minute))
			out = append(out, g.UserID)
		}
	}
	return out
}

// ---- reading side ----

// lkEntryDomainOf: the user's current name (nil = none).
func (h *Handler) lkEntryDomainOf(userID int64) *model.LeiKwanEntryDomain {
	if h == nil || h.repo == nil || userID <= 0 {
		return nil
	}
	d, err := h.repo.LeiKwanEntryDomainOf(userID)
	if err != nil {
		return nil
	}
	return d
}

// lkHandedOutDomain: the name subscriptions / links carry for the user (""
// = not ready: the IP as before).
func (h *Handler) lkHandedOutDomain(userID int64) string {
	if d := h.lkEntryDomainOf(userID); d != nil && d.HandedOut() {
		return d.Domain
	}
	return ""
}

// lkNameSafe: a node may carry the name instead of the IP — its TLS name /
// WebSocket host does not follow the server field (else the bytes on the
// wire would change besides the address lookup; plan 302's rule).
func lkNameSafe(n sublink.Node) bool { return sublink.EntryNameSafe(n) }

// lkGraceOpen (plans 272 / 364 / 370): the previous 主入口 is still open — a
// re-point of the owner's name is pending, or the 3 min since the change (or
// since the name answered the new entry) have not run out.
// Plan 376: the phase pass (1 min) ends it — by the clock (IP subs, old
// agents: 3 min as before) or by traffic — so open = an old entry is set.
func lkGraceOpen(g model.LeiKwanGrant) bool {
	return g.PrevEntryNodeID > 0 && g.PrevEntryNodeID != g.MainEntryNodeID
}

// lkEntryDomainView: the 「入口域名」 line of a grant (admin: + target, error,
// ⚠; users: their name and state only).
func (h *Handler) lkEntryDomainView(g model.LeiKwanGrant, d *model.LeiKwanEntryDomain, entries []leiKwanEntryNode, admin bool) map[string]interface{} {
	if d == nil {
		if !admin {
			return nil
		}
		m := h.lkDomainState()
		m.mu.Lock()
		warn := m.warn
		m.mu.Unlock()
		v := map[string]interface{}{"state": "none"}
		if warn != "" {
			v["state"], v["attention"], v["error"] = "failed", true, warn
		}
		return v
	}
	state := "pending" // 正在就绪
	switch {
	case d.State == model.LeiKwanEntryDomainPaused:
		state = "paused"
	case d.Status == model.UserSubdomainSyncCapped && d.ReadyAt == 0:
		state = "capped"
	case d.Status == model.UserSubdomainSyncFailed && d.ReadyAt == 0 && d.FailCount >= usersub.FailShow:
		state = "failed"
	case d.HandedOut():
		state = "ready"
	}
	v := map[string]interface{}{"domain": d.Domain, "state": state}
	if d.State == model.LeiKwanEntryDomainPaused {
		v["reason"] = d.Reason
	}
	repointing := state == "ready" && (g.EntryDNSWait == 1 || d.DNSNodeID != g.MainEntryNodeID || !strings.EqualFold(d.DNSTarget, d.Target))
	v["repointing"] = repointing
	nodeName := func(id int64) string {
		if e := leiKwanEntryByID(entries, id); e != nil {
			return e.Name
		}
		if n, err := h.repo.GetNodeRecord(id); err == nil && n != nil {
			return n.Name
		}
		return ""
	}
	// r3: users see where their name points too — by entry name only (no
	// record target / IP, no error).
	if d.DNSNodeID > 0 && (admin || state == "ready") {
		v["pointsTo"], v["pointsToNodeId"] = nodeName(d.DNSNodeID), d.DNSNodeID
	}
	if !admin {
		return v
	}
	if d.Target != "" {
		v["recordType"], v["target"] = d.RecordType, d.Target
	}
	if d.LastError != "" && d.Status != model.UserSubdomainSyncSynced {
		v["error"] = d.LastError
		// ⚠: the admin has to act (cap, config) or a re-point keeps failing.
		if d.Status == model.UserSubdomainSyncCapped || d.FailCount >= usersub.FailShow {
			v["attention"] = true
		}
	}
	return v
}

// lkEntryAddrFor: the host a 利群 rule row shows for the entry (plan 370:
// the name of the user whose 主入口 it is, when handed out).
func lkEntryAddrFor(domains map[int64]model.LeiKwanEntryDomain, userID int64) string {
	if d, ok := domains[userID]; ok && d.HandedOut() {
		return d.Domain
	}
	return ""
}

// lkEntryOn builds a 利群 node on the entry — on the user's fixed name when
// handed out and the node is safe to move, else on the IP. usedName tells
// which one went out.
func lkEntryOn(e *lkEntry, build func(host string) (sublink.Node, error)) (n sublink.Node, usedName bool, err error) {
	if e.Domain != "" {
		if n, err := build(e.Domain); err == nil && lkNameSafe(n) {
			return n, true, nil
		}
	}
	n, err = build(e.Host)
	return n, false, err
}

// lkEntryURLOn: a landing link on the entry (name when safe, else IP).
func lkEntryURLOn(e *lkEntry, uri func(host string) string) (string, string) {
	if e.Domain != "" {
		u := uri(e.Domain)
		if up, _, err := linechain.ParseLink(u); err == nil && lkNameSafe(sublink.Node{Up: up}) {
			return u, e.Domain
		}
	}
	return uri(e.Host), e.Host
}

// lkHostPort joins an entry host and port (IPv6 literals bracketed).
func lkHostPort(host string, port int) string {
	return net.JoinHostPort(strings.Trim(host, "[]"), fmt.Sprint(port))
}

// lkGrantViewForUser (plan 370): a user's own grant shows his fixed name and
// its state only (no target host, no Cloudflare error); his 主入口 address is
// the name once handed out.
// r3 (user 12-03): no entry IP for ordinary users — 主入口 host = the name
// or nothing; the entries he may switch to himself, by name.
// caps = the drain-capable agents (nil = read them).
func (h *Handler) lkGrantViewForUser(gv map[string]interface{}, g model.LeiKwanGrant, entries []leiKwanEntryNode, caps map[int64]bool) {
	d := h.lkEntryDomainOf(g.UserID)
	delete(gv, "entryDomain")
	if ed := h.lkEntryDomainView(g, d, entries, false); ed != nil {
		gv["entryDomain"] = ed
	}
	delete(gv, "mainEntryHost")
	if d != nil && d.HandedOut() {
		gv["mainEntryHost"] = d.Domain
	}
	delete(gv, "allowedEntryNodeIds")
	delete(gv, "mainEntryOutsideGroup")
	allowed := lkAllowedView(g, entries)
	if caps == nil && len(allowed) > 1 {
		caps = h.leiKwanDrainCaps() // the 换主入口 dialog's wording (plan 376)
	}
	for _, a := range allowed {
		if caps[a["id"].(int64)] {
			a["drain"] = true
		}
	}
	gv["allowedEntries"] = allowed
	gv["canSwitch"] = len(allowed) > 1 && g.Status == 1
}

// LeiKwanLightPassNow runs the 1-min 利群 light pass once (tests).
func (h *Handler) LeiKwanLightPassNow() { h.leiKwanLightPass(time.Now()) }
