package repo

import (
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/landingegress"
	"go-backend/internal/store/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Plan 202 「禁止端口扫描」 (native landing nodes; plan 205 adds mmwx-shared
// servers through Custom, same records): the global switch and thresholds,
// the reported hits (recorded once per server + seq, the node disabled in the
// same transaction), 解除禁用, the event list and the owner's 新建 restriction.

// LandingScanGuardVersion is the agent capability (landing_scan_guard) that
// applies Desired.scan_guard and reports scan hits.
const LandingScanGuardVersion = 1

// LandingScanFloodVersion (plan 330): landing_scan_guard 2 also applies the
// 单目标洪水 keys and reports notices / peaks / the flood state.
const LandingScanFloodVersion = 2

// Plan 330 peaks: kept 30 days; the admin view shows the last 7.
const (
	landingScanPeakKeepDays = 30
	LandingScanPeakViewDays = 7
)

var landingScanDayZone = time.FixedZone("UTC+8", 8*3600)

// LandingScanDay is a day key of the peaks (UTC+8).
func LandingScanDay(t time.Time) string { return t.In(landingScanDayZone).Format("2006-01-02") }

// Event retention: 30 days AND at most 5000 rows.
const (
	landingScanEventKeep    = 30 * 24 * time.Hour
	landingScanEventMaxRows = 5000
)

// LandingScanHit is one Core hit as reported by the agent (Status.scan_guard).
type LandingScanHit struct {
	ID         int64     `json:"id"`
	InboundTag string    `json:"inbound_tag"`
	Type       string    `json:"type"`
	Count      int       `json:"count"`
	Port       int       `json:"port"`
	Host       string    `json:"host"`
	WindowS    int       `json:"window_s"`
	At         time.Time `json:"at"`
	Seq        int64     `json:"seq"`
}

// LandingFloodPeak (plan 330) is one node's daily peak as reported by the
// agent (Status.scan_guard.flood_peaks).
type LandingFloodPeak struct {
	ID         int64     `json:"id"`
	InboundTag string    `json:"inbound_tag"`
	Day        string    `json:"day"`
	Count      int       `json:"count"`
	Host       string    `json:"host"`
	Port       int       `json:"port"`
	WindowS    int       `json:"window_s"`
	At         time.Time `json:"at"`
}

// LandingScanReport is the agent's Status.scan_guard as recorded: the v1
// state + hits (nodes disabled), and (plan 330) the flood state + observe
// notices (recorded, nothing disabled).
type LandingScanReport struct {
	State      string
	FloodState *string // nil = not reported (older agent / share): kept
	Hits       []LandingScanHit
	Notices    []LandingScanHit
}

// LandingScanBlock is the reason stored on a disabled node (ScanBlock JSON).
type LandingScanBlock struct {
	Type    string `json:"type"`
	Count   int    `json:"count"`
	Port    int    `json:"port,omitempty"`
	Host    string `json:"host,omitempty"`
	WindowS int    `json:"windowS"`
	At      int64  `json:"at"`
	Seq     int64  `json:"seq"`
}

// Reason is the short text of the block (see landingegress.ScanReason).
func (b LandingScanBlock) Reason() string {
	return landingegress.ScanReason(b.Type, b.Count, b.Port, b.Host, b.WindowS)
}

// UserMessage is the owner's message on the disabled node (plan 330: its
// own wording for a 单目标洪水 block).
func (b LandingScanBlock) UserMessage() string {
	if b.Type == landingegress.ScanFlood {
		return landingegress.FloodUserMessage(b.Count, b.Port, b.Host, b.WindowS)
	}
	return landingegress.ScanUserMessage(b.Reason())
}

// CreateMessage is the plan-205 新建 refusal.
func (b LandingScanBlock) CreateMessage() string {
	if b.Type == landingegress.ScanFlood {
		return landingegress.FloodCreateMessage(b.Count, b.Port, b.Host, b.WindowS)
	}
	return landingegress.ScanCreateMessage(b.Reason())
}

// LandingScanBlockOf decodes a node's reason (nil = not scan-blocked).
func LandingScanBlockOf(n *model.LandingNode) *LandingScanBlock {
	if n == nil || n.ScanBlockedAt <= 0 {
		return nil
	}
	var b LandingScanBlock
	if json.Unmarshal([]byte(n.ScanBlock), &b) != nil || b.Type == "" {
		b = LandingScanBlock{At: n.ScanBlockedAt}
	}
	if b.At == 0 {
		b.At = n.ScanBlockedAt
	}
	return &b
}

// LandingScanNotice is one node disabled by a scan (for the admin notice).
type LandingScanNotice struct {
	ServerID   int64
	ServerName string
	NodeID     int64
	NodeName   string
	UserID     int64
	Block      LandingScanBlock
	// Observe (plan 330): a 仅告警 notice, the node was not disabled.
	Observe bool
}

func scanGuardFromSetting(s model.LandingEgressSetting) landingegress.ScanGuard {
	g := landingegress.ScanGuardDefaults()
	g.On = s.BuiltinScanGuard == nil || *s.BuiltinScanGuard
	for _, f := range []struct {
		v   int
		dst *int
	}{{s.ScanHorizontal, &g.Horizontal}, {s.ScanHorizontalWeb, &g.HorizontalWeb}, {s.ScanVertical, &g.Vertical}, {s.ScanTotal, &g.Total},
		{s.ScanFlood, &g.Flood}, {s.ScanFloodWindowS, &g.FloodWindowS}} {
		if f.v > 0 {
			*f.dst = f.v
		}
	}
	switch s.ScanFloodMode {
	case landingegress.FloodObserve, landingegress.FloodBlock, landingegress.FloodOff:
		g.FloodMode = s.ScanFloodMode
	}
	return g
}

// GetLandingScanGuard returns the global setting (defaults while unset).
func (r *Repository) GetLandingScanGuard() (landingegress.ScanGuard, error) {
	return landingScanGuardTx(r.db)
}

func landingScanGuardTx(db *gorm.DB) (landingegress.ScanGuard, error) {
	var rows []model.LandingEgressSetting
	if err := db.Where("id = ?", 1).Limit(1).Find(&rows).Error; err != nil {
		return landingegress.ScanGuardDefaults(), err
	}
	if len(rows) == 0 {
		return landingegress.ScanGuardDefaults(), nil
	}
	return scanGuardFromSetting(rows[0]), nil
}

// SaveLandingScanGuard stores the switch and thresholds (only these columns).
func (r *Repository) SaveLandingScanGuard(g landingegress.ScanGuard) error {
	if err := g.Validate(); err != nil {
		return err
	}
	on := g.On
	row := model.LandingEgressSetting{ID: 1, SourceWhitelist: "[]", GlobalForced: "[]", GlobalDefault: "[]", GlobalAction: landingegress.ActionDirect,
		BuiltinScanGuard: &on, ScanHorizontal: g.Horizontal, ScanHorizontalWeb: g.HorizontalWeb, ScanVertical: g.Vertical, ScanTotal: g.Total,
		ScanFlood: g.Flood, ScanFloodWindowS: g.FloodWindowS, ScanFloodMode: g.FloodMode,
		GlobalSeedVersion: landingGlobalSeedVersion, PresetSeedVersion: landingPresetSeedVersion, UpdatedTime: time.Now().UnixMilli()}
	return r.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.AssignmentColumns([]string{"builtin_scan_guard", "scan_horizontal", "scan_horizontal_web", "scan_vertical", "scan_total", "scan_flood", "scan_flood_window_s", "scan_flood_mode"})}).Create(&row).Error
}

// RecordLandingScanStatus stores the agent's guard state and records the
// hits the panel has not seen yet (seq > server.ScanSeenSeq) in one
// transaction: one event per hit (unique per server + seq), the hit's node
// disabled with its reason unless it already is, and the high-water mark the
// next push sends back as scan_guard.seen. It returns the nodes it disabled
// and whether the high-water mark moved (the agent then needs a push).
func (r *Repository) RecordLandingScanStatus(serverID int64, state string, hits []LandingScanHit, now time.Time) ([]LandingScanNotice, bool, error) {
	notices, _, advanced, err := r.RecordLandingScanReport(serverID, LandingScanReport{State: state, Hits: hits}, now)
	return notices, advanced, err
}

// RecordLandingScanReport is RecordLandingScanStatus plus (plan 330) the
// flood state and the observe notices: each notice becomes one event
// (observe, nothing disabled) in the same transaction and moves the same
// high-water mark (hits and notices share the Core's seq counter). It
// returns the disabled nodes, the recorded notices and whether the mark moved.
func (r *Repository) RecordLandingScanReport(serverID int64, rep LandingScanReport, now time.Time) ([]LandingScanNotice, []LandingScanNotice, bool, error) {
	var notices, observed []LandingScanNotice
	advanced := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var s model.LandingServer
		if err := tx.Select("id", "name", "source", "scan_seen_seq", "scan_state", "scan_flood_state").First(&s, serverID).Error; err != nil {
			return err
		}
		updates := map[string]any{}
		if rep.State != s.ScanState {
			updates["scan_state"] = rep.State
		}
		if rep.FloodState != nil && *rep.FloodState != s.ScanFloodState {
			updates["scan_flood_state"] = *rep.FloodState
		}
		type entry struct {
			LandingScanHit
			observe bool
		}
		fresh := []entry{}
		top := s.ScanSeenSeq
		for i, list := range [][]LandingScanHit{rep.Hits, rep.Notices} {
			for _, h := range list {
				if h.Seq > s.ScanSeenSeq && h.InboundTag != "" {
					fresh = append(fresh, entry{h, i == 1})
					if h.Seq > top {
						top = h.Seq
					}
				}
			}
		}
		sort.Slice(fresh, func(i, j int) bool { return fresh[i].Seq < fresh[j].Seq })
		if len(fresh) > 0 && (s.Source == "native" || s.Source == "shared") {
			tags := make([]string, 0, len(fresh))
			for _, h := range fresh {
				tags = append(tags, h.InboundTag)
			}
			var nodes []model.LandingNode
			if err := tx.Where("landing_server_id = ? AND inbound_tag IN ?", serverID, tags).Find(&nodes).Error; err != nil {
				return err
			}
			byTag := map[string]*model.LandingNode{}
			for i := range nodes {
				byTag[nodes[i].InboundTag] = &nodes[i]
			}
			nowMs := now.UnixMilli()
			events := []model.LandingScanEvent{}
			for _, h := range fresh {
				n := byTag[h.InboundTag]
				if n == nil {
					continue // node deleted meanwhile: nothing to disable
				}
				at := h.At.UnixMilli()
				if h.At.IsZero() {
					at = nowMs
				}
				host := h.Host
				if len(host) > 64 {
					host = host[:64]
				}
				kind := h.Type
				if len(kind) > 16 {
					kind = kind[:16]
				}
				block := LandingScanBlock{Type: kind, Count: h.Count, Port: h.Port, Host: host, WindowS: h.WindowS, At: at, Seq: h.Seq}
				ev := model.LandingScanEvent{LandingServerID: serverID, Seq: h.Seq, Type: kind, Count: h.Count, Port: h.Port, Host: host, WindowS: h.WindowS, HitAt: at, CreatedTime: nowMs, Observe: h.observe}
				ev.LandingNodeID, ev.UserID, ev.NodeName = n.ID, n.UserID, n.Name
				if h.observe {
					// Plan 330 仅告警: recorded and reported, nothing disabled.
					observed = append(observed, LandingScanNotice{ServerID: serverID, ServerName: s.Name, NodeID: n.ID, NodeName: n.Name, UserID: n.UserID, Block: block, Observe: true})
				} else if n.ScanBlockedAt == 0 && !n.DeletePending {
					// A node already disabled by a scan keeps its first reason.
					raw, _ := json.Marshal(block)
					if err := tx.Model(&model.LandingNode{}).Where("id = ?", n.ID).Updates(map[string]any{"status": "disabled", "auto_disabled": false, "scan_blocked_at": nowMs, "scan_block": string(raw), "updated_time": nowMs}).Error; err != nil {
						return err
					}
					n.ScanBlockedAt = nowMs
					ev.Blocked = true
					notices = append(notices, LandingScanNotice{ServerID: serverID, ServerName: s.Name, NodeID: n.ID, NodeName: n.Name, UserID: n.UserID, Block: block})
				}
				events = append(events, ev)
			}
			if len(events) > 0 {
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&events, 100).Error; err != nil {
					return err
				}
				if err := pruneLandingScanEvents(tx, now); err != nil {
					return err
				}
			}
		}
		if top != s.ScanSeenSeq {
			updates["scan_seen_seq"] = top
			advanced = true
		}
		if len(updates) == 0 {
			return nil
		}
		return tx.Model(&model.LandingServer{}).Where("id = ?", serverID).Updates(updates).Error
	})
	if err != nil {
		return nil, nil, false, err
	}
	return notices, observed, advanced, nil
}

// landingScanOpenBlock matches the events that disabled a node and were not
// lifted yet: they carry the owner's 新建 restriction (plan 205), also after
// the node is deleted, so retention never removes them.
const landingScanOpenBlock = "blocked = ? AND unblocked_at = 0"

// pruneLandingScanEvents keeps 30 days and at most 5000 rows, open blocks
// excepted (runs only when hits were recorded, i.e. rarely).
func pruneLandingScanEvents(tx *gorm.DB, now time.Time) error {
	if err := tx.Where("created_time < ?", now.Add(-landingScanEventKeep).UnixMilli()).Where("NOT ("+landingScanOpenBlock+")", true).Delete(&model.LandingScanEvent{}).Error; err != nil {
		return err
	}
	var count int64
	if err := tx.Model(&model.LandingScanEvent{}).Count(&count).Error; err != nil {
		return err
	}
	if count <= landingScanEventMaxRows {
		return nil
	}
	var cut []int64
	if err := tx.Model(&model.LandingScanEvent{}).Order("id DESC").Offset(landingScanEventMaxRows).Limit(1).Pluck("id", &cut).Error; err != nil || len(cut) == 0 {
		return err
	}
	return tx.Where("id <= ?", cut[0]).Where("NOT ("+landingScanOpenBlock+")", true).Delete(&model.LandingScanEvent{}).Error
}

// ErrNotScanBlocked: 解除禁用 on a node that is not disabled by a scan.
var ErrNotScanBlocked = errors.New("该节点没有因端口扫描被禁用")

// LiftLandingScanBlock is 解除禁用: clears the node's scan block and records
// who lifted it on its open event(s). activate also sets the node active (the
// 「解除禁用」 button); the admin edit path sets the status itself.
func (r *Repository) LiftLandingScanBlock(nodeID int64, by string, activate bool, now time.Time) (*model.LandingNode, error) {
	var out model.LandingNode
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&out, nodeID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("落地节点不存在")
			}
			return err
		}
		if out.ScanBlockedAt <= 0 {
			return ErrNotScanBlocked
		}
		nowMs := now.UnixMilli()
		updates := map[string]any{"scan_blocked_at": 0, "scan_block": "", "updated_time": nowMs}
		if activate && out.Status == "disabled" {
			updates["status"], updates["auto_disabled"] = "active", false
			out.Status, out.AutoDisabled = "active", false
		}
		if err := tx.Model(&model.LandingNode{}).Where("id = ?", nodeID).Updates(updates).Error; err != nil {
			return err
		}
		out.ScanBlockedAt, out.ScanBlock, out.UpdatedTime = 0, "", nowMs
		if len(by) > 64 {
			by = by[:64]
		}
		if err := tx.Model(&model.LandingScanEvent{}).Where("landing_node_id = ? AND blocked = ? AND unblocked_at = 0", nodeID, true).
			Updates(map[string]any{"unblocked_at": nowMs, "unblocked_by": by}).Error; err != nil {
			return err
		}
		// The node's enabled flag is not part of the egress hash / signature,
		// so move the revision like every other node status change; otherwise
		// the agent refuses the unblocked payload as "landing revision reused
		// with different content" and the Core keeps the block (fork.111).
		return tx.Model(&model.LandingServer{}).Where("id = ?", out.LandingServerID).UpdateColumn("revision", gorm.Expr("revision + 1")).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ErrScanEventNotOpen: 解除禁用 on a record that has nothing to lift.
var ErrScanEventNotOpen = errors.New("该记录没有待解除的禁用")

// LiftLandingScanEvent is 解除禁用 from the event list (plan 205). A node
// still disabled by the scan is lifted exactly like its 「解除禁用」 button
// (returned, the caller pushes its server); for a node deleted meanwhile only
// the open record closes, which ends the owner's 新建 restriction (nil node).
func (r *Repository) LiftLandingScanEvent(eventID int64, by string, now time.Time) (*model.LandingNode, error) {
	var ev model.LandingScanEvent
	if err := r.db.First(&ev, eventID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("记录不存在")
		}
		return nil, err
	}
	if !ev.Blocked || ev.UnblockedAt > 0 {
		return nil, ErrScanEventNotOpen
	}
	var nodes []model.LandingNode
	if err := r.db.Select("id").Where("id = ? AND scan_blocked_at > 0", ev.LandingNodeID).Limit(1).Find(&nodes).Error; err != nil {
		return nil, err
	}
	if len(nodes) == 1 {
		return r.LiftLandingScanBlock(ev.LandingNodeID, by, true, now)
	}
	if len(by) > 64 {
		by = by[:64]
	}
	return nil, r.db.Model(&model.LandingScanEvent{}).Where("landing_node_id = ? AND "+landingScanOpenBlock, ev.LandingNodeID, true).
		Updates(map[string]any{"unblocked_at": now.UnixMilli(), "unblocked_by": by}).Error
}

// GetLandingScanEvent returns one scan record (nil = none).
func (r *Repository) GetLandingScanEvent(id int64) (*model.LandingScanEvent, error) {
	var ev model.LandingScanEvent
	if err := r.db.First(&ev, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &ev, nil
}

// LandingScanPendingNotice (plan 402) is an open block whose admin Telegram
// notice has not gone out yet.
type LandingScanPendingNotice struct {
	EventID     int64
	CreatedTime int64
	LandingScanNotice
}

// landingScanNoticeBatch bounds one notice pass (a message lists ≤ 10 nodes
// and counts the rest; the rest is marked with it).
const landingScanNoticeBatch = 200

// PendingLandingScanNotices (plan 402): open (not lifted) block events
// recorded since `since` whose notice_at is 0, oldest first.
func (r *Repository) PendingLandingScanNotices(since time.Time) ([]LandingScanPendingNotice, error) {
	var rows []model.LandingScanEvent
	if err := r.db.Where(landingScanOpenBlock+" AND observe = ? AND notice_at = 0 AND created_time >= ?", true, false, since.UnixMilli()).
		Order("id").Limit(landingScanNoticeBatch).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	ids := []int64{}
	seen := map[int64]bool{}
	for _, ev := range rows {
		if !seen[ev.LandingServerID] {
			seen[ev.LandingServerID] = true
			ids = append(ids, ev.LandingServerID)
		}
	}
	var servers []model.LandingServer
	if err := r.db.Select("id", "name").Where("id IN ?", ids).Find(&servers).Error; err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, s := range servers {
		names[s.ID] = s.Name
	}
	out := make([]LandingScanPendingNotice, 0, len(rows))
	for _, ev := range rows {
		server := names[ev.LandingServerID]
		if server == "" {
			server = "#" + strconv.FormatInt(ev.LandingServerID, 10)
		}
		block := LandingScanBlock{Type: ev.Type, Count: ev.Count, Port: ev.Port, Host: ev.Host, WindowS: ev.WindowS, At: ev.HitAt, Seq: ev.Seq}
		out = append(out, LandingScanPendingNotice{EventID: ev.ID, CreatedTime: ev.CreatedTime, LandingScanNotice: LandingScanNotice{
			ServerID: ev.LandingServerID, ServerName: server, NodeID: ev.LandingNodeID, NodeName: ev.NodeName, UserID: ev.UserID, Block: block,
		}})
	}
	return out, nil
}

// MarkLandingScanNoticed (plan 402) records that the admin was told.
func (r *Repository) MarkLandingScanNoticed(ids []int64, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	return r.db.Model(&model.LandingScanEvent{}).Where("id IN ? AND notice_at = 0", ids).Update("notice_at", at.UnixMilli()).Error
}

// LandingScanUserBlock (plan 205) is the scan block that keeps a user from
// creating landing nodes: one of their nodes is disabled by a scan, or a node
// disabled by a scan was deleted before an admin lifted it (its open record).
// nil = no restriction.
func (r *Repository) LandingScanUserBlock(userID int64) (*LandingScanBlock, error) {
	return landingScanUserBlockTx(r.db, userID)
}

func landingScanUserBlockTx(db *gorm.DB, userID int64) (*LandingScanBlock, error) {
	var nodes []model.LandingNode
	if err := db.Select("id", "scan_blocked_at", "scan_block").Where("user_id = ? AND scan_blocked_at > 0", userID).Order("scan_blocked_at DESC, id DESC").Limit(1).Find(&nodes).Error; err != nil {
		return nil, err
	}
	if len(nodes) == 1 {
		return LandingScanBlockOf(&nodes[0]), nil
	}
	var evs []model.LandingScanEvent
	if err := db.Where("user_id = ? AND "+landingScanOpenBlock, userID, true).Order("id DESC").Limit(1).Find(&evs).Error; err != nil {
		return nil, err
	}
	if len(evs) == 0 {
		return nil, nil
	}
	e := evs[0]
	return &LandingScanBlock{Type: e.Type, Count: e.Count, Port: e.Port, Host: e.Host, WindowS: e.WindowS, At: e.HitAt, Seq: e.Seq}, nil
}

// LandingScanDeletedOpen counts open blocks whose node is gone (deleted
// before 解除禁用): each still keeps its owner from creating nodes.
func (r *Repository) LandingScanDeletedOpen() (int64, error) {
	var n int64
	err := r.db.Model(&model.LandingScanEvent{}).Where(landingScanOpenBlock, true).
		Where("NOT EXISTS (SELECT 1 FROM landing_node WHERE landing_node.id = landing_scan_event.landing_node_id AND landing_node.scan_blocked_at > 0)").Count(&n).Error
	return n, err
}

// LandingScanPayload is the desired scan_guard object, one shape for native
// agents and mmwx shares (contract landing-scan-guard-v1 §8.1 / §9.2): the
// thresholds, the guarded tags (empty while the rule is off) and the highest
// hit seq the panel recorded for that server.
func LandingScanPayload(g landingegress.ScanGuard, ids []string, seen int64) map[string]interface{} {
	if !g.On || ids == nil {
		ids = []string{}
	}
	return map[string]interface{}{
		"enabled": g.On && len(ids) > 0, "identities": ids,
		"horizontal": g.Horizontal, "horizontal_web": g.HorizontalWeb, "web_ports": landingegress.ScanWebPorts, "window_s": landingegress.ScanWindowS,
		"vertical": g.Vertical, "total": g.Total, "total_window_s": landingegress.ScanTotalWindowS,
		"seen": seen,
	}
}

// LandingScanEventView is one row of the admin event list.
type LandingScanEventView struct {
	model.LandingScanEvent
	ServerName string `json:"serverName"`
	UserName   string `json:"userName"`
	Reason     string `json:"reason"`
	TypeLabel  string `json:"typeLabel"`
	// NodeBlocked: the node is still disabled by a scan right now.
	NodeBlocked bool `json:"nodeBlocked"`
}

// ListLandingScanEvents returns the newest events (optionally of one node).
func (r *Repository) ListLandingScanEvents(nodeID int64, limit int) ([]LandingScanEventView, int64, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := r.db.Model(&model.LandingScanEvent{})
	if nodeID > 0 {
		q = q.Where("landing_node_id = ?", nodeID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.LandingScanEvent
	if err := q.Order("created_time DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	serverIDs, userIDs, nodeIDs := []int64{}, []int64{}, []int64{}
	for _, e := range rows {
		serverIDs = append(serverIDs, e.LandingServerID)
		userIDs = append(userIDs, e.UserID)
		nodeIDs = append(nodeIDs, e.LandingNodeID)
	}
	servers := map[int64]string{}
	if len(serverIDs) > 0 {
		var ss []model.LandingServer
		if err := r.db.Select("id", "name").Where("id IN ?", serverIDs).Find(&ss).Error; err != nil {
			return nil, 0, err
		}
		for _, s := range ss {
			servers[s.ID] = s.Name
		}
	}
	names, err := r.UserNamesByIDs(userIDs)
	if err != nil {
		return nil, 0, err
	}
	blocked := map[int64]bool{}
	if len(nodeIDs) > 0 {
		var ids []int64
		if err := r.db.Model(&model.LandingNode{}).Where("id IN ? AND scan_blocked_at > 0", nodeIDs).Pluck("id", &ids).Error; err != nil {
			return nil, 0, err
		}
		for _, id := range ids {
			blocked[id] = true
		}
	}
	out := make([]LandingScanEventView, 0, len(rows))
	for _, e := range rows {
		out = append(out, LandingScanEventView{LandingScanEvent: e, ServerName: servers[e.LandingServerID], UserName: names[e.UserID],
			Reason: landingegress.ScanReason(e.Type, e.Count, e.Port, e.Host, e.WindowS), TypeLabel: landingegress.ScanEventLabel(e.Type, e.Observe), NodeBlocked: blocked[e.LandingNodeID]})
	}
	return out, total, nil
}

// LandingScanCounts: nodes disabled by a scan right now and stored events.
func (r *Repository) LandingScanCounts() (blocked int64, events int64, err error) {
	if err = r.db.Model(&model.LandingNode{}).Where("scan_blocked_at > 0").Count(&blocked).Error; err != nil {
		return
	}
	err = r.db.Model(&model.LandingScanEvent{}).Count(&events).Error
	return
}

// NativeLandingScanTargets lists the inbound tags of a native server's
// SS2022 / VLESS nodes (the identities the agent guards).
func NativeLandingScanTargets(nodes []model.LandingNode, serverID int64, isExtra func(string) bool) []string {
	tags := []string{}
	for i := range nodes {
		n := &nodes[i]
		if n.LandingServerID == serverID && !isExtra(n.Protocol) && strings.HasPrefix(n.InboundTag, "flvxl-") {
			tags = append(tags, n.InboundTag)
		}
	}
	sort.Strings(tags)
	return tags
}

// LandingScanFloodPayload (plan 330) adds the 单目标洪水 keys to a native
// payload for an agent with landing_scan_guard 2 while the rule is on and
// the mode is not 关闭 (otherwise the payload stays the plan-202 one).
func LandingScanFloodPayload(payload map[string]interface{}, g landingegress.ScanGuard) {
	if payload == nil || !g.FloodActive() {
		return
	}
	payload["flood"], payload["flood_window_s"], payload["flood_action"] = g.Flood, g.FloodWindowS, g.FloodMode
}

// RecordLandingScanPeaks (plan 330) raises the stored daily peak of each
// reported node (one row per node and day, only when the count is higher;
// nodes are checked against the server) and drops peaks older than 30 days.
// The caller sends only peaks that rose since its last write.
func (r *Repository) RecordLandingScanPeaks(serverID int64, peaks []LandingFloodPeak, now time.Time) error {
	if len(peaks) == 0 {
		return nil
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		tags := make([]string, 0, len(peaks))
		for _, p := range peaks {
			tags = append(tags, p.InboundTag)
		}
		var nodes []model.LandingNode
		if err := tx.Select("id", "user_id", "inbound_tag").Where("landing_server_id = ? AND inbound_tag IN ?", serverID, tags).Find(&nodes).Error; err != nil {
			return err
		}
		byTag := map[string]model.LandingNode{}
		for _, n := range nodes {
			byTag[n.InboundTag] = n
		}
		nowMs := now.UnixMilli()
		rows := []model.LandingScanPeak{}
		for _, p := range peaks {
			n, ok := byTag[p.InboundTag]
			if !ok || p.Count <= 0 || len(p.Day) != 10 {
				continue
			}
			host := p.Host
			if len(host) > 64 {
				host = host[:64]
			}
			at := p.At.UnixMilli()
			if p.At.IsZero() {
				at = nowMs
			}
			rows = append(rows, model.LandingScanPeak{LandingNodeID: n.ID, Day: p.Day, LandingServerID: serverID, UserID: n.UserID, Count: p.Count, Host: host, Port: p.Port, WindowS: p.WindowS, At: at, UpdatedTime: nowMs})
		}
		if len(rows) == 0 {
			return nil
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "landing_node_id"}, {Name: "day"}},
			DoUpdates: clause.AssignmentColumns([]string{"count", "host", "port", "window_s", "at", "updated_time", "landing_server_id", "user_id"}),
			Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "landing_scan_peak.count < excluded.count"}}},
		}).Create(&rows).Error; err != nil {
			return err
		}
		return tx.Where("day < ?", LandingScanDay(now.AddDate(0, 0, -landingScanPeakKeepDays))).Delete(&model.LandingScanPeak{}).Error
	})
}

// LandingScanPeakView is one node's highest 单目标洪水 count of the last days.
type LandingScanPeakView struct {
	model.LandingScanPeak
	NodeName   string `json:"nodeName"`
	ServerName string `json:"serverName"`
	UserName   string `json:"userName"`
	Target     string `json:"target"`
}

// LandingScanPeaks returns, per node, the highest stored peak of the last
// `days` days (UTC+8, today included), highest first, at most limit rows.
func (r *Repository) LandingScanPeaks(now time.Time, days, limit int) ([]LandingScanPeakView, error) {
	var rows []model.LandingScanPeak
	if err := r.db.Where("day >= ?", LandingScanDay(now.AddDate(0, 0, 1-days))).Find(&rows).Error; err != nil {
		return nil, err
	}
	best := map[int64]model.LandingScanPeak{}
	for _, p := range rows {
		if cur, ok := best[p.LandingNodeID]; !ok || p.Count > cur.Count || (p.Count == cur.Count && p.At > cur.At) {
			best[p.LandingNodeID] = p
		}
	}
	list := make([]model.LandingScanPeak, 0, len(best))
	for _, p := range best {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return list[i].LandingNodeID < list[j].LandingNodeID
	})
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	if len(list) == 0 {
		return []LandingScanPeakView{}, nil
	}
	nodeIDs, serverIDs, userIDs := []int64{}, []int64{}, []int64{}
	for _, p := range list {
		nodeIDs, serverIDs, userIDs = append(nodeIDs, p.LandingNodeID), append(serverIDs, p.LandingServerID), append(userIDs, p.UserID)
	}
	nodeNames, serverNames := map[int64]string{}, map[int64]string{}
	var ns []model.LandingNode
	if err := r.db.Select("id", "name").Where("id IN ?", nodeIDs).Find(&ns).Error; err != nil {
		return nil, err
	}
	for _, n := range ns {
		nodeNames[n.ID] = n.Name
	}
	var ss []model.LandingServer
	if err := r.db.Select("id", "name").Where("id IN ?", serverIDs).Find(&ss).Error; err != nil {
		return nil, err
	}
	for _, s := range ss {
		serverNames[s.ID] = s.Name
	}
	users, err := r.UserNamesByIDs(userIDs)
	if err != nil {
		return nil, err
	}
	out := make([]LandingScanPeakView, 0, len(list))
	for _, p := range list {
		out = append(out, LandingScanPeakView{LandingScanPeak: p, NodeName: nodeNames[p.LandingNodeID], ServerName: serverNames[p.LandingServerID], UserName: users[p.UserID], Target: landingegress.FloodTarget(p.Host, p.Port)})
	}
	return out, nil
}

// LandingScanObserveSince (plan 330): 仅告警 notices recorded since `since`
// (unix ms) and the newest of them (nil = none), for the admin notice line.
func (r *Repository) LandingScanObserveSince(since int64) (int64, *LandingScanEventView, error) {
	q := r.db.Model(&model.LandingScanEvent{}).Where("observe = ? AND created_time >= ?", true, since)
	var n int64
	if err := q.Count(&n).Error; err != nil || n == 0 {
		return n, nil, err
	}
	var rows []model.LandingScanEvent
	if err := r.db.Where("observe = ? AND created_time >= ?", true, since).Order("created_time DESC, id DESC").Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return n, nil, err
	}
	e := rows[0]
	var ss []model.LandingServer
	_ = r.db.Select("id", "name").Where("id = ?", e.LandingServerID).Find(&ss).Error
	view := LandingScanEventView{LandingScanEvent: e, Reason: landingegress.ScanReason(e.Type, e.Count, e.Port, e.Host, e.WindowS), TypeLabel: landingegress.ScanEventLabel(e.Type, true)}
	if len(ss) == 1 {
		view.ServerName = ss[0].Name
	}
	if names, err := r.UserNamesByIDs([]int64{e.UserID}); err == nil {
		view.UserName = names[e.UserID]
	}
	return n, &view, nil
}
