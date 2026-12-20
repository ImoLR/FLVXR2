package repo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/landingcustom"
	"go-backend/internal/landingegress"
	"go-backend/internal/store/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *Repository) GetLandingIntegration() (model.LandingIntegration, error) {
	v := model.LandingIntegration{ID: 1, BaseURL: landingcustom.DefaultBaseURL}
	err := r.db.First(&v, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return v, err
}
func (r *Repository) SaveLandingIntegration(base, token string) error {
	base, err := landingcustom.NormalizeBaseURL(base)
	if err != nil {
		return err
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		var v model.LandingIntegration
		err := tx.First(&v, 1).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if token == "" {
			token = v.Token
		}
		if _, err = landingcustom.New(base, token); err != nil {
			return err
		}
		// Moving an integration to a different Custom must not silently rebind IDs.
		if v.BaseURL != "" && base != v.BaseURL {
			var count int64
			if err = tx.Model(&model.LandingServer{}).Where("source = ?", "shared").Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return errors.New("已有共享服务器时不能更换妙妙屋地址")
			}
		}
		v.ID, v.BaseURL, v.Token, v.UpdatedTime = 1, base, token, time.Now().UnixMilli()
		return tx.Save(&v).Error
	})
}
func (r *Repository) SetLandingIntegrationResult(errText string, now int64) error {
	values := map[string]any{"sync_error": errText}
	if errText == "" {
		values["last_sync_at"] = now
	}
	return r.db.Model(&model.LandingIntegration{}).Where("id = 1").Updates(values).Error
}

func SharedLandingCaps(s *model.LandingServer) landingcustom.Share {
	var c landingcustom.Share
	_ = json.Unmarshal([]byte(s.SharedCaps), &c)
	return c
}

// SharedRealityGuardSupported: the share's Helper renders the Reality guard
// (landing-reality-guard-v1 advertised in the share list).
func SharedRealityGuardSupported(s *model.LandingServer) bool {
	return s.Source == "shared" && SharedLandingCaps(s).RealityGuard.Supports(landingcustom.RealityGuardVersion)
}

// SharedScanGuardSupported: the share's Helper and FLVX Core run 禁止端口扫描
// (landing-scan-guard-v1 §9.1 advertised in the share list, plan 205).
func SharedScanGuardSupported(s *model.LandingServer) bool {
	return s.Source == "shared" && SharedLandingCaps(s).ScanGuard.Supports(landingcustom.ScanGuardVersion)
}

func SharedLandingAvailable(s *model.LandingServer) bool {
	if s.Source != "shared" {
		return true
	}
	c := SharedLandingCaps(s)
	return c.Status == "active" && (c.TrafficLimit == 0 || c.TrafficUsed < c.TrafficLimit)
}

// sharedAutoHost reports whether current is one of the addresses Custom sent
// last time, i.e. the public host was auto-picked rather than set by an admin.
func sharedAutoHost(current string, old landingcustom.Hosts) bool {
	norm := func(v string) string { return strings.ToLower(strings.Trim(strings.TrimSpace(v), "[]")) }
	c := norm(current)
	if c == "" {
		return true
	}
	for _, h := range []string{old.IPv4, old.IPv6, old.Domain} {
		if h = norm(h); h != "" && h == c {
			return true
		}
	}
	return false
}
func capExceeded(value, cap int64) bool { return cap > 0 && (value == 0 || value > cap) }
func ValidateSharedLandingSettings(s *model.LandingServer) error {
	return validateSharedLandingSettings(s, nil)
}
func validateSharedLandingSettings(s *model.LandingServer, keep map[string]bool) error {
	if s.Source != "shared" {
		return nil
	}
	c := SharedLandingCaps(s)
	if c.ID <= 0 || s.RemoteServerID != c.ID {
		return errors.New("妙妙屋共享上限尚未同步")
	}
	if s.PortMin < c.PortMin || s.PortMax > c.PortMax {
		return errors.New("FLVX 端口段不能超出妙妙屋共享端口段")
	}
	// v1 has no server-limit field in desired. The share's own total belongs to
	// 妙妙屋 (its Helper enforces it); FLVX keeps none (plan 211).
	if s.MaxConnections != 0 {
		return errors.New("共享服务器总连接数由妙妙屋管理")
	}
	// Plan 211: node limits count 入站 / per node, not the share's pool, so
	// they are no longer bounded by (or copied from) the share's total.
	if capExceeded(s.DefaultTrafficLimitBytes, c.TrafficLimit) || capExceeded(s.DefaultUserQuotaBytes, c.TrafficLimit) {
		return errors.New("FLVX 默认流量限额不能超过妙妙屋上限（0 表示不限）")
	}
	if c.ShareUntil != nil && ((s.DefaultExpiryMode == "fixed" && s.DefaultExpiresAt != nil && *s.DefaultExpiresAt > *c.ShareUntil) || (s.DefaultExpiryMode == "days" && int64(s.DefaultExpiryDays) > (*c.ShareUntil-time.Now().UnixMilli())/86400000)) {
		return errors.New("新节点默认有效期不能超过妙妙屋共享期限")
	}
	if c.ShareUntil != nil && (s.AvailableUntil == nil || *s.AvailableUntil > *c.ShareUntil) {
		return errors.New("FLVX 可用期限不能超过妙妙屋共享期限")
	}
	var ps []string
	_ = json.Unmarshal([]byte(s.Protocols), &ps)
	allowed := SharedAllowedProtocols(s)
	for _, p := range ps {
		if allowed[p] {
			continue
		}
		if landingcustom.IsCapProtocol(p) {
			if keep[p] {
				continue
			}
			return errors.New("妙妙屋端暂不支持 " + LandingProtocolName(p) + "（该服务器 Helper 需升级），不能启用")
		}
		return errors.New("协议不在妙妙屋允许列表内")
	}
	// Server defaults of an enabled, advertised Snell / Mieru must be options
	// the share accepts (an unadvertised one is only kept, never used).
	for _, p := range ps {
		cp, ok := c.ProtocolCaps.Supports(p)
		if !ok {
			continue
		}
		if p == landingcustom.ProtocolSnell && (!cp.AllowsSnellVersion(s.SnellVersion) || !cp.AllowsObfs(s.SnellObfs)) {
			return errors.New("妙妙屋端不支持所选的 Snell 版本或混淆方式")
		}
		if p == landingcustom.ProtocolMieru && !cp.AllowsTransport(MieruTransportTCP) {
			return errors.New("妙妙屋端不支持 Mieru TCP 传输")
		}
	}
	if s.MaxNodesPerUser > c.PortMax-c.PortMin+1 || s.MaxNodesPerUser > 1000 {
		return errors.New("每人节点数不能超过共享端口数量或妙妙屋节点上限")
	}
	return nil
}
func validateSharedLandingNode(n *model.LandingNode, s *model.LandingServer) error {
	if s.Source != "shared" {
		return nil
	}
	c := SharedLandingCaps(s)
	if capExceeded(n.TrafficLimitBytes, c.TrafficLimit) {
		return errors.New("节点流量限额不能超过妙妙屋上限")
	}
	// follow_user/permanent remain useful defaults; effective expiry is capped.
	if n.ExpiresAt != nil && c.ShareUntil != nil && *n.ExpiresAt > *c.ShareUntil {
		return errors.New("节点有效期不能超过妙妙屋共享期限")
	}
	return nil
}
func capValue(v, limit int64) int64 {
	if capExceeded(v, limit) {
		return limit
	}
	return v
}

// sharedItemProblem validates one share list item on its own (plan 243).
func sharedItemProblem(c landingcustom.Share) string {
	switch {
	case c.PortMin < 1024 || c.PortMax < c.PortMin || c.PortMax > 65535:
		return "端口段无效"
	case c.TrafficLimit < 0 || c.TrafficUsed < 0 || c.MaxConnections < 0:
		return "上限无效"
	case c.Status != "active" && c.Status != "paused" && c.Status != "revoked":
		return "状态无效"
	case len(c.Protocols) == 0:
		return "未提供协议"
	case c.Hosts.IPv4 == "" && c.Hosts.IPv6 == "" && c.Hosts.Domain == "":
		return "地址缺失（妙妙屋端服务器可能已删除）"
	}
	return ""
}

// SharedListReport is what one list round did (plan 243). Ids are
// landing_server ids unless noted.
type SharedListReport struct {
	// Skipped: items rejected on their own; the row keeps its last good config.
	Skipped map[int64]string
	// SkippedRemote: rejected items without a FLVX row (remote id, or 0 for a
	// bad id) — nothing to keep, only logged.
	SkippedRemote map[int64]string
	// Missing: known shares absent from this list, still below the threshold.
	Missing map[int64]string
	// Held: suspects kept as they are by the mass guard (admin ⚠).
	Held map[int64]string
	// Revoked: shares revoked this round because they vanished.
	Revoked []int64
}

// SyncSharedLandings applies a share list without vanish tracking (tests and
// callers that only know explicit states).
func (r *Repository) SyncSharedLandings(shares []landingcustom.Share, now int64) error {
	_, err := r.SyncSharedLandingList(shares, now, nil)
	return err
}

// SyncSharedLandingList applies one complete share list. Plan 243: every item
// is validated on its own — an invalid item is skipped (its row keeps the last
// good config and gets the item's error) while the valid ones still apply, so
// one broken share can no longer stop the sync of all others. A share revokes
// on an explicit `revoked` state, or — with a tracker — after it vanished
// (see SharedVanishTracker); both go through the same revoked branch below.
// Transport errors never reach here and retain everything as before.
func (r *Repository) SyncSharedLandingList(shares []landingcustom.Share, now int64, tracker *SharedVanishTracker) (SharedListReport, error) {
	rep := SharedListReport{Skipped: map[int64]string{}, SkippedRemote: map[int64]string{}, Missing: map[int64]string{}, Held: map[int64]string{}}
	counts := map[int64]int{}
	for i := range shares {
		// Optional landing-protocols-v1 fields are bounded, never fatal.
		shares[i].Sanitize()
		if shares[i].ID > 0 {
			counts[shares[i].ID]++
		}
	}
	present := map[int64]bool{}
	problems := map[int64]string{} // remote id -> item problem
	revokeOnly := map[int64]bool{} // remote id: explicit revoked, other fields unusable
	valid := make([]landingcustom.Share, 0, len(shares))
	for _, c := range shares {
		if c.ID <= 0 {
			rep.SkippedRemote[0] = "妙妙屋共享列表包含无效的共享标识，已跳过该项"
			continue
		}
		present[c.ID] = true
		if counts[c.ID] > 1 {
			problems[c.ID] = "妙妙屋共享列表中该共享重复出现，已跳过，保留上次配置"
			continue
		}
		if p := sharedItemProblem(c); p != "" {
			if c.Status == "revoked" {
				// An explicit revocation is honoured even when the rest of the
				// item is unusable (e.g. its server is already gone).
				revokeOnly[c.ID] = true
				continue
			}
			problems[c.ID] = "妙妙屋共享数据无效（" + p + "），已跳过，保留上次配置"
			continue
		}
		valid = append(valid, c)
	}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		// Match policy/flow lock order: nodes before their server rows.
		var locked []model.LandingNode
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("landing_server_id IN (SELECT id FROM landing_server WHERE source = 'shared')").Order("id").Find(&locked).Error; err != nil {
			return err
		}
		var rows []model.LandingServer
		if err := tx.Where("source = ?", "shared").Order("id").Find(&rows).Error; err != nil {
			return err
		}
		byRemote := map[int64]model.LandingServer{}
		var known []model.LandingServer
		for _, s := range rows {
			byRemote[s.RemoteServerID] = s
			if SharedLandingCaps(&s).Status != "revoked" {
				known = append(known, s)
			}
		}
		// The stored caps with status revoked: what an explicit revocation of
		// that share would carry, so the apply below changes nothing else.
		revokedFromStored := func(s model.LandingServer) landingcustom.Share {
			c := SharedLandingCaps(&s)
			c.ID, c.Status, c.BusyPorts = s.RemoteServerID, "revoked", SharedBusyPortList(&s)
			return c
		}
		revoking := map[int64]bool{} // remote ids
		apply := make([]landingcustom.Share, 0, len(valid)+len(revokeOnly))
		for remoteID := range revokeOnly {
			if s, ok := byRemote[remoteID]; ok {
				revoking[remoteID] = true
				apply = append(apply, revokedFromStored(s))
			}
		}
		if tracker != nil {
			d := tracker.observe(known, present, len(shares) == 0, time.UnixMilli(now))
			rep.Held, rep.Missing = d.held, d.missing
			for _, id := range d.revoke {
				for _, s := range known {
					if s.ID == id && !revoking[s.RemoteServerID] {
						revoking[s.RemoteServerID] = true
						apply = append(apply, revokedFromStored(s))
						rep.Revoked = append(rep.Revoked, id)
					}
				}
			}
		}
		for _, c := range valid {
			if !revoking[c.ID] {
				apply = append(apply, c)
			}
		}
		sort.SliceStable(apply, func(i, j int) bool { return apply[i].ID < apply[j].ID })
		for _, c := range apply {
			if err := applySharedShareTx(tx, c, now); err != nil {
				return err
			}
		}
		// Skipped items: the row keeps its config and shows the item's problem
		// (revoked rows stay quiet: they are over).
		for remoteID, msg := range problems {
			s, ok := byRemote[remoteID]
			if !ok {
				rep.SkippedRemote[remoteID] = msg
				continue
			}
			if revoking[remoteID] || SharedLandingCaps(&s).Status == "revoked" {
				continue
			}
			rep.Skipped[s.ID] = msg
		}
		for id, msg := range mergeSharedIssues(rep.Skipped, rep.Missing, rep.Held) {
			if err := tx.Model(&model.LandingServer{}).Where("id = ? AND shared_sync_error <> ?", id, msg).Update("shared_sync_error", msg).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return SharedListReport{}, err
	}
	return rep, nil
}

// mergeSharedIssues: the message each server shows for this list round
// (hold wins over a still-counting vanish, which wins over an item problem).
func mergeSharedIssues(skipped, missing, held map[int64]string) map[int64]string {
	out := map[int64]string{}
	for _, m := range []map[int64]string{skipped, missing, held} {
		for id, msg := range m {
			out[id] = msg
		}
	}
	return out
}

// applySharedShareTx applies one validated item (or an explicit / vanish
// revocation) to its landing_server row.
func applySharedShareTx(tx *gorm.DB, c landingcustom.Share, now int64) error {
	var s model.LandingServer
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("source = ? AND remote_server_id = ?", "shared", c.ID).First(&s).Error
	fresh := errors.Is(err, gorm.ErrRecordNotFound)
	if err != nil && !fresh {
		return err
	}
	// Plan 338: a share that is already revoked never creates a row (an
	// admin may have deleted the over row; a stale list must not bring it
	// back).
	if fresh && c.Status == "revoked" {
		return nil
	}
	host := c.Hosts.Domain
	if host == "" {
		host = c.Hosts.IPv4
	}
	if host == "" {
		host = c.Hosts.IPv6
	}
	if fresh {
		s = model.LandingServer{Source: "shared", RemoteServerID: c.ID, Name: c.Name, PublicHost: host, PortMin: c.PortMin, PortMax: c.PortMax, FlowType: 2, TrafficRatio: 1, DefaultExpiryMode: "follow_user", MaxNodesPerUser: min(3, c.PortMax-c.PortMin+1), RealityDest: "www.lovelive-anime.jp:443", RealityServerNames: `["www.lovelive-anime.jp"]`, Status: "active", Revision: 1, CreatedTime: now}
		// Only the v1 protocols start enabled; AnyTLS / Snell / Mieru are
		// opt-in per server in 落地服务器设置 once advertised.
		b, _ := json.Marshal(c.Protocols)
		s.Protocols = string(b)
		if validLandingHostname(strings.ToLower(c.Hosts.Domain)) {
			s.AnyTLSServerName = strings.ToLower(c.Hosts.Domain)
		}
		normalizeLandingProtocolDefaults(&s)
	} else {
		old := SharedLandingCaps(&s)
		// Plan 159: revocation is the end of a shared server (FLVX keeps
		// the row for its nodes' history): its per-server rows go with it.
		if old.Status != "revoked" && c.Status == "revoked" {
			if err = deleteSharedServerRowsTx(tx, s.ID); err != nil {
				return err
			}
		}
		if old.ShareUntil != nil && s.AvailableUntil != nil && *old.ShareUntil == *s.AvailableUntil {
			s.AvailableUntil = c.ShareUntil
		}
		// A terminal revocation cannot be resurrected by a stale list response.
		if old.Status == "revoked" {
			c.Status = "revoked"
		}
		// Follow Custom only while the address is still the one it picked
		// (e.g. a DDNS IP becomes the domain); keep an admin's own edit.
		if sharedAutoHost(s.PublicHost, old.Hosts) {
			s.PublicHost = host
		}
		s.PortMin = max(s.PortMin, c.PortMin)
		s.PortMax = min(s.PortMax, c.PortMax)
		if s.PortMin > s.PortMax {
			s.PortMin = c.PortMin
			s.PortMax = c.PortMax
		}
		var ps []string
		_ = json.Unmarshal([]byte(s.Protocols), &ps)
		allowed := []string{}
		for _, p := range ps {
			// An enabled extra protocol (plan 253: or VLESS Encryption)
			// survives a missing capability (its nodes are withheld until the
			// capability returns).
			if landingcustom.IsCapProtocol(p) {
				allowed = append(allowed, p)
				continue
			}
			for _, cp := range c.Protocols {
				if p == cp {
					allowed = append(allowed, p)
					break
				}
			}
		}
		b, _ := json.Marshal(allowed)
		s.Protocols = string(b)
	}
	// Plan 211: the share's total stays in SharedCaps (妙妙屋 enforces
	// it); it is no longer copied into FLVX's server total, the node
	// defaults or the nodes (that made the 「800 (入站)」 node limits).
	s.MaxConnections = 0
	// Plan 223: a shared server's Core memory / CPU belong to 妙妙屋
	// (never sent from FLVX); FLVX keeps 0 / 0 = 不限制.
	s.CoreMemoryMB, s.CoreCPUPercent = 0, 0
	if fresh {
		s.DefaultMaxTotalConnections = LandingDefaultNodeTotal
	}
	s.DefaultTrafficLimitBytes = capValue(s.DefaultTrafficLimitBytes, c.TrafficLimit)
	s.DefaultUserQuotaBytes = capValue(s.DefaultUserQuotaBytes, c.TrafficLimit)
	s.MaxNodesPerUser = min(s.MaxNodesPerUser, c.PortMax-c.PortMin+1, 1000)
	if c.ShareUntil != nil && (s.AvailableUntil == nil || *s.AvailableUntil > *c.ShareUntil) {
		s.AvailableUntil = c.ShareUntil
	}
	busy := c.BusyPorts
	c.BusyPorts = nil
	raw, _ := json.Marshal(c)
	s.SharedCaps = string(raw)
	s.SharedBusyPorts = ""
	if len(busy) > 0 {
		b, _ := json.Marshal(busy)
		s.SharedBusyPorts = string(b)
	}
	s.UpdatedTime = now
	if fresh {
		if err = tx.Create(&s).Error; err != nil {
			return err
		}
		// The model's column defaults (256 / 50) replace zero values
		// on Create; write the 不限制 zeros explicitly.
		if err = tx.Model(&model.LandingServer{}).Where("id = ?", s.ID).Updates(map[string]any{"core_memory_mb": 0, "core_cpu_percent": 0}).Error; err != nil {
			return err
		}
		s.CoreMemoryMB, s.CoreCPUPercent = 0, 0
	} else {
		if err = tx.Save(&s).Error; err != nil {
			return err
		}
	}
	// Existing overrides remain bounded if the owner tightens their share.
	if c.TrafficLimit > 0 {
		if err = tx.Model(&model.LandingNode{}).Where("landing_server_id = ? AND (traffic_limit_bytes = 0 OR traffic_limit_bytes > ?)", s.ID, c.TrafficLimit).Update("traffic_limit_bytes", c.TrafficLimit).Error; err != nil {
			return err
		}
		if err = tx.Model(&model.UserServerQuota{}).Where("server_kind = 'landing' AND server_ref_id = ? AND (limit_bytes = 0 OR limit_bytes > ?)", s.ID, c.TrafficLimit).Update("limit_bytes", c.TrafficLimit).Error; err != nil {
			return err
		}
	}
	return nil
}

// SharedLandingDesired persists a content hash before sending: retrying a timeout
// reuses the exact revision; owner/expiry changes also advance it without relying
// on every caller to bump the server revision.
func (r *Repository) SharedLandingDesired(id int64, egress *landingegress.Plan) (landingcustom.Desired, error) {
	out := landingcustom.Desired{Nodes: []landingcustom.Node{}, Egress: egress}
	pinMargin := r.SwitchMargins().RealityIPMs // read outside the transaction
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var s model.LandingServer
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, id).Error; err != nil {
			return err
		}
		if s.Source != "shared" {
			return errors.New("不是共享服务器")
		}
		var ns []model.LandingNode
		if err := tx.Where("landing_server_id = ?", id).Order("id").Find(&ns).Error; err != nil {
			return err
		}
		if len(ns) > 1000 {
			return errors.New("妙妙屋共享服务器最多支持 1000 个节点")
		}
		withheld := LandingWithheldFunc(&s)
		// Plan 158: node limits count 入站 only on a share that applies user
		// limits (landing-user-limits-v1); elsewhere the field is omitted and
		// the number stays 入站+出站, byte-identical to before.
		connModes := LandingConnModeSupported(&s, 0)
		// Plan 211: 节点总连接数 — both limits to a share with node_total v1;
		// elsewhere the total travels as a plain (入站+出站) max_connections
		// when the node has no 入站 limit (see LandingSendLimits).
		nodeTotal := SharedNodeTotalSupported(&s)
		for _, n := range ns {
			if n.DeletePending || withheld(&n) {
				continue
			}
			var u model.User
			if err := tx.First(&u, n.UserID).Error; err != nil {
				return err
			}
			d := landingcustom.Node{ID: strconv.FormatInt(n.ID, 10), Owner: landingcustom.Owner{ID: strconv.FormatInt(n.UserID, 10), Name: u.User}, Name: n.Name, Protocol: n.Protocol, Port: n.Port, Enabled: n.Status == "active" && s.Status == "active" && SharedLandingAvailable(&s), MaxConnections: n.MaxConnections, MaxOnlineIPs: n.MaxOnlineIPs}
			if n.ChainExternalID > 0 && !SharedChainSupported(&s) {
				// Plan 177: the share no longer takes FLVX egress plans, so the
				// chain cannot apply; the node stays off instead of leaving
				// directly (fail closed). It comes back with the capability.
				d.Enabled = false
			}
			if expiry := EffectiveLandingExpiry(&n, &s, &u); expiry > 0 {
				d.ExpiresAt = &expiry
			}
			if n.Protocol == "ss2022" {
				d.SS2022 = &landingcustom.SS2022{Method: n.Method, ServerKey: n.ServerKey, UserKey: n.UserKey}
			}
			if n.Protocol == "vless_reality_vision" {
				names := []string{}
				_ = json.Unmarshal([]byte(n.ServerNames), &names)
				d.VLESS = &landingcustom.VLESS{UUID: n.UUID, Flow: n.Flow, Reality: landingcustom.Reality{Dest: n.Dest, ServerNames: names, PrivateKey: n.PrivateKey, ShortIDs: []string{n.ShortID}}}
			}
			sent := LandingSendLimits(n.MaxConnections, n.MaxTotalConnections, connModes && LandingNodeConnMode(&n, &s) == LandingConnInbound, nodeTotal)
			d.MaxConnections, d.MaxTotalConnections = sent.MaxConnections, sent.MaxTotal
			if sent.Inbound && sent.MaxConnections > 0 {
				d.ConnMode = landingcustom.ConnModeInbound
			}
			fillSharedExtraProtocol(n, &d)
			out.Nodes = append(out.Nodes, d)
		}
		// Plan 129: the Reality guard switch goes only to a share whose Helper
		// renders it (landing-reality-guard-v1); elsewhere the field is
		// omitted, exactly as before.
		if SharedRealityGuardSupported(&s) {
			on := !s.RealityGuardOff
			out.RealityGuard = &on
		}
		// Plan 205: 禁止端口扫描 goes only to a share that advertises it
		// (landing-scan-guard-v1 §9), also while the rule is off (enabled
		// false + seen), exactly the native object. Guarded = every node of
		// this desired state (the shared Core counts any listed tag).
		if SharedScanGuardSupported(&s) {
			g, err := landingScanGuardTx(tx)
			if err != nil {
				return err
			}
			ids := make([]string, 0, len(out.Nodes))
			for _, d := range out.Nodes {
				ids = append(ids, "flvxl-"+d.ID)
			}
			sort.Strings(ids)
			out.ScanGuard = LandingScanPayload(g, ids, s.ScanSeenSeq)
		}
		// Plan 234: the Reality 目标 IP margin goes only to a share whose
		// Helper takes it (reality_pin v2) and only when not the default.
		if pinMargin != DefaultSwitchMarginRealityIPMs && SharedLandingCaps(&s).RealityPin.Supports(landingcustom.RealityPinMarginVersion) {
			m := pinMargin
			out.RealityPinMarginMs = &m
		}
		// Without egress / guards the hash input stays the node list (and
		// with egress only, the same object as before), so upgrading the
		// panel does not bump revisions of unchanged shares.
		raw, _ := json.Marshal(out.Nodes)
		if out.Egress != nil || out.RealityGuard != nil || out.ScanGuard != nil || out.RealityPinMarginMs != nil {
			in := map[string]any{"nodes": out.Nodes}
			if out.Egress != nil {
				in["egress"] = out.Egress
			}
			if out.RealityGuard != nil {
				in["reality_guard"] = *out.RealityGuard
			}
			if out.ScanGuard != nil {
				in["scan_guard"] = out.ScanGuard
			}
			if out.RealityPinMarginMs != nil {
				in["reality_pin_margin_ms"] = *out.RealityPinMarginMs
			}
			raw, _ = json.Marshal(in)
		}
		sum := sha256.Sum256(raw)
		hash := hex.EncodeToString(sum[:])
		if s.SharedDesiredHash != hash {
			s.Revision = max(s.Revision+1, s.SharedPushedRevision+1)
			if s.Revision > 9007199254740991 {
				return errors.New("妙妙屋期望状态版本超出范围")
			}
			if err := tx.Model(&s).Updates(map[string]any{"shared_desired_hash": hash, "revision": s.Revision}).Error; err != nil {
				return err
			}
		}
		out.Revision = s.Revision
		return nil
	})
	return out, err
}
func (r *Repository) SetSharedPushResult(id, revision, now int64, problem error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		v := map[string]any{}
		if problem == nil {
			v["shared_pushed_revision"] = revision
			v["shared_last_push_at"] = now
			v["shared_sync_error"] = ""
		} else {
			v["shared_sync_error"] = problem.Error()
			var e *landingcustom.APIError
			if errors.As(problem, &e) && e.Status == 422 {
				for _, p := range e.Problems {
					q := tx.Model(&model.LandingNode{}).Where("landing_server_id = ?", id)
					if p.NodeID != "" {
						nodeID, err := strconv.ParseInt(p.NodeID, 10, 64)
						if err != nil {
							continue
						}
						q = q.Where("id = ?", nodeID)
					}
					if err := q.Updates(map[string]any{"remote_state": "error", "sync_error": p.Message, "rejected_revision": revision}).Error; err != nil {
						return err
					}
				}
			}
		}
		return tx.Model(&model.LandingServer{}).Where("id = ?", id).Updates(v).Error
	})
}
func (r *Repository) SetSharedSyncError(id int64, message string) error {
	return r.db.Model(&model.LandingServer{}).Where("id = ?", id).Update("shared_sync_error", message).Error
}
func (r *Repository) RecordSharedStatus(id int64, status landingcustom.Status, now int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var s model.LandingServer
		if err := tx.First(&s, id).Error; err != nil {
			return err
		}
		if status.CollectedAt < s.SharedCollectedAt {
			return nil
		}
		if s.SharedPushedRevision >= s.Revision {
			if err := tx.Model(&s).Update("shared_sync_error", "").Error; err != nil {
				return err
			}
		}
		c := SharedLandingCaps(&s)
		c.Core = status.Core
		c.TrafficUsed = status.TrafficUsed
		raw, _ := json.Marshal(c)
		// Plan 129: the Helper's Reality guard report (absent = not asked for
		// or no Reality node), in the same columns as a native agent's report.
		guardState, guardNodes := "", 0
		if g := status.RealityGuard; g != nil {
			guardState, guardNodes = g.State, g.Nodes
		}
		if err := tx.Model(&s).Updates(map[string]any{"shared_caps": string(raw), "shared_applied_revision": status.AppliedRevision, "shared_collected_at": status.CollectedAt, "shared_last_sync_at": now, "guard_state": guardState, "guard_nodes": guardNodes}).Error; err != nil {
			return err
		}
		for _, n := range status.Nodes {
			nodeID, err := strconv.ParseInt(n.ID, 10, 64)
			if err != nil {
				continue
			}
			if n.State != "active" && n.State != "error" && n.State != "removed" {
				continue
			}
			message := ""
			if n.State == "error" {
				message = "妙妙屋节点应用异常，请检查共享配置及 Helper 状态"
			}
			if err := tx.Model(&model.LandingNode{}).Where("id = ? AND landing_server_id = ? AND rejected_revision <= ?", nodeID, id, status.AppliedRevision).Updates(map[string]any{"remote_state": n.State, "sync_error": message, "rejected_revision": 0}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// Host inventories are deliberately credentials-free.
//
// Plan 230: Nodes also carries every node's known egress addresses
// (EgressHistoryIPs): a NAT node dials landings from addresses that are none
// of its own fields (Leikwanhost 沪台IPLC → 103.246.219.39 / 114.35.6.24), and
// Nodes is what both landing kinds use as relay sources for the user limits
// (shared: Custom's flvx_node_hosts → Helper; native: landingRelaySources).
// Native stays the machines' own addresses only (dual-install detection).
func (r *Repository) LandingHostInventory() (landingcustom.LandingHosts, error) {
	return r.landingHostInventoryAt(time.Now())
}

func (r *Repository) landingHostInventoryAt(now time.Time) (landingcustom.LandingHosts, error) {
	out := landingcustom.LandingHosts{Native: []string{}, Nodes: []string{}}
	var nodes []model.Node
	if err := r.db.Where("is_remote = 0").Find(&nodes).Error; err != nil {
		return out, err
	}
	var servers []model.LandingServer
	if err := r.db.Where("source = 'native'").Find(&servers).Error; err != nil {
		return out, err
	}
	byNode := map[int64]model.LandingServer{}
	for _, s := range servers {
		byNode[s.NodeID] = s
	}
	for _, n := range nodes {
		s, isNative := byNode[n.ID]
		// Plan 437: auto 附加 IP (NIC report) stay out of this inventory so the
		// relay sources pushed to landings / 妙妙屋 Custom are exactly what they
		// were (native relay sources already take the live NIC report).
		if n.ExtraIPsAuto != "" {
			manual, _ := SplitNodeExtraIPs(&n)
			n.ExtraIPs = NullableIPList(manual)
		}
		hosts := landingNodeHosts(s, n)
		for host := range hosts {
			if strings.TrimSpace(host) == "" {
				continue
			}
			out.Nodes = append(out.Nodes, host)
			// Retain disabled native hosts too: their managed Core still belongs to FLVX.
			if isNative {
				out.Native = append(out.Native, host)
			}
		}
		for _, ip := range EgressHistoryIPs(n, now) {
			if !hosts[ip] {
				out.Nodes = append(out.Nodes, ip)
			}
		}
	}
	return out, nil
}

func (r *Repository) PrepareSharedLandingDeletion(id int64) (*model.LandingNode, error) {
	var n model.LandingNode
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&n, id).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.Forward{}).Where("landing_node_id = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("该节点仍被转发引用，请先删除或修改转发")
		}
		// Plan 276 (F05): 利群 rules landing on it keep it too.
		if err := leiKwanLandingReferenceError(tx, id); err != nil {
			return err
		}
		// Custom's 200 is acceptance, not an applied acknowledgement. Retrying must
		// keep the same omission/revision so an asynchronous Helper can catch up.
		if n.DeletePending {
			return nil
		}
		n.Status, n.AutoDisabled, n.DeletePending, n.UpdatedTime = "disabled", false, true, time.Now().UnixMilli()
		if err := tx.Model(&n).Updates(map[string]any{"status": "disabled", "auto_disabled": false, "delete_pending": true, "updated_time": n.UpdatedTime}).Error; err != nil {
			return err
		}
		return tx.Model(&model.LandingServer{}).Where("id = ?", n.LandingServerID).UpdateColumn("revision", gorm.Expr("revision + 1")).Error
	})
	return &n, err
}

// sharedRemovedGrace bounds how long a node the 妙妙屋 side already reports as
// removed may hold its deletion on a non-zero connection count. Plan 139:
// Custom keeps reporting the last connection count of a removed inbound (node
// 103: 29 for hours, bytes frozen, no online IPs), which used to block the
// deletion forever. The poll right before finalizing books the final counters.
const sharedRemovedGrace = 3 * time.Minute

// sharedRemovedSettled: the remote side removed the node and its connections
// are gone, or the grace since `since` (deletion request / expiry) is over.
func sharedRemovedSettled(n *model.LandingNode, since int64, now time.Time) bool {
	if n.RemoteState != "removed" {
		return false
	}
	return n.Connections == 0 || (since > 0 && now.UnixMilli()-since >= sharedRemovedGrace.Milliseconds())
}

// LandingLiveConnections is a node's connection count for totals and views: a
// node the 妙妙屋 side reports as removed has no inbound left, so a count it
// still reports is stale and never adds to server or monitor totals.
func LandingLiveConnections(n *model.LandingNode) int {
	if n.RemoteState == "removed" {
		return 0
	}
	return n.Connections
}

// FinalizeSharedLandingDeletions runs only after a successful status poll has
// booked its counters. Pending nodes already disappeared from desired, so deleting
// their local identities must not advance the revision again.
func (r *Repository) FinalizeSharedLandingDeletions(serverID int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var nodes []model.LandingNode
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("landing_server_id = ? AND delete_pending = ?", serverID, true).Order("id").Find(&nodes).Error; err != nil {
			return err
		}
		if len(nodes) == 0 {
			return nil
		}
		var server model.LandingServer
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&server, serverID).Error; err != nil {
			return err
		}
		caps := SharedLandingCaps(&server)
		if server.Source != "shared" || caps.Status == "revoked" {
			return nil
		}
		// The background poll can run before a failed omission push is retried.
		if caps.Status == "active" && server.SharedPushedRevision < server.Revision {
			return nil
		}
		now := time.Now()
		for _, n := range nodes {
			if n.Status != "disabled" || n.AutoDisabled {
				continue
			}
			confirmed := sharedRemovedSettled(&n, n.UpdatedTime, now)
			if caps.Status == "active" {
				confirmed = confirmed && server.SharedAppliedRevision >= server.SharedPushedRevision
			}
			// Never-applied nodes have no final counters; retain the existing ACK rule.
			if n.LastCounterAt == 0 && caps.Status == "active" && server.SharedAppliedRevision >= server.SharedPushedRevision && server.SharedPushedRevision > 0 {
				confirmed = true
			}
			if !confirmed {
				continue
			}
			var count int64
			if err := tx.Model(&model.Forward{}).Where("landing_node_id = ?", n.ID).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				continue
			}
			if err := tx.Delete(&n).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// SetSharedSyncErrorIfDiffers writes a shared server's error only when it
// changed (plan 243: re-applied every round, normally a no-op).
func (r *Repository) SetSharedSyncErrorIfDiffers(id int64, message string) error {
	return r.db.Model(&model.LandingServer{}).Where("id = ? AND shared_sync_error <> ?", id, message).Update("shared_sync_error", message).Error
}

// ClearSharedSyncErrorIf clears a shared server's error only if it is still
// the given message (a list problem that went away; newer errors stay).
func (r *Repository) ClearSharedSyncErrorIf(id int64, message string) error {
	return r.db.Model(&model.LandingServer{}).Where("id = ? AND shared_sync_error = ?", id, message).Update("shared_sync_error", "").Error
}
