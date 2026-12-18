package repo

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"strings"
	"time"

	"go-backend/internal/landingcustom"
	"go-backend/internal/store/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *Repository) GetLandingServer(id int64) (*model.LandingServer, error) {
	var v model.LandingServer
	err := r.db.First(&v, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}
func (r *Repository) GetLandingServerForNode(id int64) (*model.LandingServer, error) {
	var v model.LandingServer
	err := r.db.Where("source = 'native' AND node_id = ?", id).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}
func (r *Repository) GetLandingNode(id int64) (*model.LandingNode, error) {
	var v model.LandingNode
	err := r.db.First(&v, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}
func landingPermission(db *gorm.DB, userID, serverID int64) (bool, error) {
	var count int64
	err := db.Table("landing_server AS s").Where("s.id = ? AND s.chain_only = ?", serverID, false).Where(landingAccessCond("s.id"), userID, userID).Count(&count).Error
	return count > 0, err
}
func (r *Repository) UserCanUseLandingServer(userID, serverID int64) (bool, error) {
	return landingPermission(r.db, userID, serverID)
}
func (r *Repository) ListLandingServers(userID int64, admin bool) ([]model.LandingServer, error) {
	out := []model.LandingServer{}
	q := r.db.Model(&model.LandingServer{})
	if !admin {
		// Chain-only exits (plan 108) are never public landing servers.
		q = q.Where("status = ? AND chain_only = ?", "active", false).Where(landingAccessCond("landing_server.id"), userID, userID)
	}
	err := q.Order("id ASC").Find(&out).Error
	return out, err
}
func (r *Repository) ListLandingNodes(userID int64, admin bool) ([]model.LandingNode, error) {
	out := []model.LandingNode{}
	q := r.db
	if !admin {
		q = q.Where("user_id = ?", userID)
	}
	err := q.Order("id ASC").Find(&out).Error
	return out, err
}
// LiveLandingNodeCount (plan 335): the server's landing nodes that are not
// being deleted (a native server without any shows 禁止端口扫描 「暂无节点」).
func (r *Repository) LiveLandingNodeCount(serverID int64) (int64, error) {
	var n int64
	err := r.db.Model(&model.LandingNode{}).Where("landing_server_id = ? AND delete_pending = ?", serverID, false).Count(&n).Error
	return n, err
}

func (r *Repository) LandingServerGroupIDs(id int64) ([]int64, error) {
	out := []int64{}
	err := r.db.Model(&model.LandingServerUserGroup{}).Where("landing_server_id = ?", id).Order("user_group_id").Pluck("user_group_id", &out).Error
	return out, err
}

func (r *Repository) EnableLandingServer(nodeID int64) (*model.LandingServer, error) {
	s, _, err := r.EnableLandingServerNote(nodeID)
	return s, err
}

// EnableLandingServerNote enables a native landing on the node. note is set
// when the default range 30000-39999 had used ports and another free block
// was picked (plan 216), e.g. 「端口段 30000-30999（30000-39999 有端口被占用：…）」.
func (r *Repository) EnableLandingServerNote(nodeID int64) (*model.LandingServer, string, error) {
	// This production host must never run a FLVX landing core, regardless of privileges.
	if nodeID == 36 {
		return nil, "", errors.New("节点 36 是妙妙屋生产主机，禁止启用落地")
	}
	var s model.LandingServer
	note := ""
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var n model.Node
		if err := tx.First(&n, nodeID).Error; err != nil {
			return errors.New("节点不存在")
		}
		if !n.LandingCapable {
			return errors.New("节点程序需升级")
		}
		if n.IsRemote != 0 {
			return errors.New("仅支持本地 FLVX 节点")
		}
		var existing model.LandingServer
		if err := tx.Where("node_id = ?", nodeID).First(&existing).Error; err == nil {
			// Enabling a chain-only exit (plan 108) makes it a public landing;
			// its chain nodes keep running unchanged.
			if existing.ChainOnly {
				existing.ChainOnly = false
				existing.Protocols = entryGatewayDefaultProtocols(&n, `["ss2022","vless_reality_vision"]`) // plan 434
				existing.UpdatedTime = time.Now().UnixMilli()
				// Now public: reserve its range like a fresh enable (plan 139);
				// a busy range moves to a free block that still holds the
				// exit's landing-node listeners (plan 216). Its chain-node
				// listeners (127.0.0.1, picked from 1024-65535, plan 225) keep
				// their ports and never constrain the block (plan 274).
				lo, hi := activeLandingRange(&existing)
				if lo > 0 && existing.Source == "native" {
					own, err := landingServerPublicPorts(tx, existing.ID)
					if err != nil {
						return err
					}
					if lo, hi, note, err = pickNativeLandingRange(tx, n, existing.ID, lo, hi, own); err != nil {
						return err
					}
					existing.PortMin, existing.PortMax = lo, hi
				}
				if err := tx.Model(&existing).Updates(map[string]interface{}{"chain_only": false, "protocols": existing.Protocols, "port_min": existing.PortMin, "port_max": existing.PortMax, "updated_time": existing.UpdatedTime}).Error; err != nil {
					return err
				}
				if err := applyNativeLandingRange(tx, &existing, 0, 0, lo, hi); err != nil {
					return err
				}
			}
			s = existing
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		now := time.Now().UnixMilli()
		host := strings.TrimSpace(n.ServerIP)
		if n.ServerIPV4.Valid && n.ServerIPV4.String != "" {
			host = n.ServerIPV4.String
		}
		lo, hi, picked, err := pickNativeLandingRange(tx, n, 0, landingDefaultPortMin, landingDefaultPortMax, nil)
		if err != nil {
			return err
		}
		note = picked
		s = model.LandingServer{Source: "native", NodeID: nodeID, Name: n.Name, PublicHost: host, PortMin: lo, PortMax: hi, FlowType: 2, TrafficRatio: 1, DefaultExpiryMode: "follow_user", MaxNodesPerUser: 3, DefaultMaxTotalConnections: LandingDefaultNodeTotal, Protocols: entryGatewayDefaultProtocols(&n, `["ss2022","vless_reality_vision"]`), RealityDest: "www.lovelive-anime.jp:443", RealityServerNames: `["www.lovelive-anime.jp"]`, CoreMemoryMB: 256, CoreCPUPercent: 50, Status: "active", Revision: 1, CreatedTime: now, UpdatedTime: now, Vendor: NodeVendorMirror(&n)} // plan 318: rollback mirror
		// Plan 139: the landing range leaves the node's rule range.
		if err := applyNativeLandingRange(tx, &s, 0, 0, s.PortMin, s.PortMax); err != nil {
			return err
		}
		return tx.Create(&s).Error
	})
	if err != nil {
		note = ""
	}
	return &s, note, err
}

// landingServerPublicPorts are the public listener ports a landing server
// already hands out (its landing nodes). Chain-node listeners are loopback
// only (plan 108) and live anywhere in 1024-65535 (plan 225), so they are not
// part of the public range (plan 274).
func landingServerPublicPorts(tx *gorm.DB, serverID int64) ([]int, error) {
	var ports []int
	if err := tx.Model(&model.LandingNode{}).Where("landing_server_id = ?", serverID).Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	return ports, nil
}
func ValidateLandingServer(s *model.LandingServer) error { return validateLandingServer(s, nil) }

// validLandingCoreLimits: native servers keep their Core caps (≥64 MiB,
// ≥1 %); shared servers store 0 / 0 = 不限制 (plan 223, decided by 妙妙屋).
func validLandingCoreLimits(s *model.LandingServer) bool {
	if s.Source == "shared" {
		return s.CoreMemoryMB >= 0 && s.CoreCPUPercent >= 0
	}
	return s.CoreMemoryMB >= 64 && s.CoreCPUPercent >= 1
}

// validateLandingServer: keep lists protocols already enabled on the server;
// an extra protocol among them stays allowed even while the share does not
// advertise it (its nodes are withheld, see LandingNodeWithheld), so a
// temporarily missing capability never blocks unrelated server saves.
func validateLandingServer(s *model.LandingServer, keep map[string]bool) error {
	if s.NodeID == 36 {
		return errors.New("节点 36 是妙妙屋生产主机，禁止启用落地")
	}
	if (s.Source != "native" || s.NodeID <= 0) && (s.Source != "shared" || s.NodeID != 0 || s.RemoteServerID <= 0) {
		return errors.New("落地服务器来源无效")
	}
	if strings.TrimSpace(s.Name) == "" || len(s.Name) > 100 || strings.TrimSpace(s.PublicHost) == "" || strings.ContainsAny(s.PublicHost, " /?#@\r\n\t") {
		return errors.New("落地名称或公网地址无效")
	}
	if strings.Contains(s.PublicHost, ":") && net.ParseIP(strings.Trim(s.PublicHost, "[]")) == nil {
		return errors.New("公网地址只填写域名或 IP，不包含端口")
	}
	if s.PortMin < 1024 || s.PortMax > 65535 || s.PortMax < s.PortMin {
		return errors.New("落地端口段必须在 1024–65535 内")
	}
	if (s.FlowType != 1 && s.FlowType != 2) || math.IsNaN(s.TrafficRatio) || math.IsInf(s.TrafficRatio, 0) || s.TrafficRatio <= 0 || s.TrafficRatio > 1000 {
		return errors.New("流量计算或倍率无效")
	}
	if s.DefaultMaxTotalConnections < 0 || s.DefaultMaxTotalConnections > MaxLandingNodeTotal || s.DefaultMaxConnections > MaxLandingNodeTotal {
		return errors.New("节点连接数须为 0（不限）到 10000000")
	}
	if s.MaxConnections < 0 || s.DefaultMaxConnections < 0 || s.DefaultMaxOnlineIPs < 0 || s.DefaultTrafficLimitBytes < 0 || s.DefaultUserQuotaBytes < 0 || s.MaxNodesPerUser < 1 || !validLandingCoreLimits(s) {
		return errors.New("落地限制无效")
	}
	if s.Status != "active" && s.Status != "disabled" {
		return errors.New("落地状态无效")
	}
	if !validLandingConnMode(s.ConnMode) || !validLandingConnMode(s.MaxConnMode) {
		return errors.New("连接数计算方式无效")
	}
	if s.Source == "shared" && NormalizeLandingConnMode(s.MaxConnMode) != LandingConnTotal {
		return errors.New("共享服务器总连接数由妙妙屋管理（按入站+出站计算）")
	}
	// Plan 147: 节点连接数计算方式 is FLVX-native only; shared nodes stay 入站+出站.
	if s.Source == "shared" && NormalizeLandingConnMode(s.ConnMode) != LandingConnTotal {
		return errors.New("共享服务器的节点连接数固定按入站+出站计算")
	}
	switch s.DefaultExpiryMode {
	case "follow_user", "permanent":
	case "days":
		if s.DefaultExpiryDays < 1 {
			return errors.New("有效期天数无效")
		}
	case "fixed":
		if s.DefaultExpiresAt == nil || *s.DefaultExpiresAt <= 0 {
			return errors.New("有效期无效")
		}
	default:
		return errors.New("有效期模式无效")
	}
	var protocols []string
	if json.Unmarshal([]byte(s.Protocols), &protocols) != nil || len(protocols) == 0 {
		return errors.New("请选择协议模板")
	}
	for _, p := range protocols {
		if !knownLandingProtocol(p) {
			return errors.New("协议模板无效")
		}
		// Plan 121: the extra protocols need the shared Core of a capable share
		// (plan 253: VLESS Encryption, plan 274: AnyTLS, plan 317: Snell /
		// Mieru also run on native landings).
		if s.Source != "shared" && !nativeLandingProtocol(p) {
			return errors.New("该协议暂不支持自有落地")
		}
	}
	if err := validateLandingProtocolDefaults(s); err != nil {
		return err
	}
	var names []string
	if json.Unmarshal([]byte(s.RealityServerNames), &names) != nil || len(names) == 0 {
		return errors.New("Reality serverNames 无效")
	}
	for _, n := range names {
		if strings.TrimSpace(n) == "" || strings.ContainsAny(n, " /:\r\n") {
			return errors.New("Reality serverNames 无效")
		}
	}
	if _, _, err := net.SplitHostPort(s.RealityDest); err != nil {
		return errors.New("Reality dest 必须是 host:port")
	}
	return validateSharedLandingSettings(s, keep)
}
func (r *Repository) SaveLandingServer(s *model.LandingServer, groups []int64) error {
	return r.SaveLandingServerOpts(s, groups, LandingServerSaveOptions{})
}

// LandingServerSaveOptions are save-time choices that are not server columns.
type LandingServerSaveOptions struct {
	// ApplyConnModeToNodes (plan 141 「应用到现有节点」): every node of the
	// server follows the server's 计算方式 again and gets its 节点连接数.
	// Without it, a 计算方式 change keeps existing nodes on the old one.
	ApplyConnModeToNodes bool
	// ApplyNodeTotalToNodes (plan 211 「同时应用到现有 N 个节点」): every node of
	// the server gets the server's 新节点默认 节点总连接数.
	ApplyNodeTotalToNodes bool
}

func (r *Repository) SaveLandingServerOpts(s *model.LandingServer, groups []int64, opts LandingServerSaveOptions) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var old model.LandingServer
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, s.ID).Error; err != nil {
			return err
		}
		if old.NodeID != s.NodeID || old.Source != s.Source {
			return errors.New("不能更换落地服务器来源")
		}
		s.RemoteServerID = old.RemoteServerID
		s.SharedCaps, s.SharedLastSyncAt, s.SharedSyncError = old.SharedCaps, old.SharedLastSyncAt, old.SharedSyncError
		s.SharedDesiredHash, s.SharedPushedRevision, s.SharedAppliedRevision = old.SharedDesiredHash, old.SharedPushedRevision, old.SharedAppliedRevision
		s.SharedLastPushAt, s.SharedCollectedAt = old.SharedLastPushAt, old.SharedCollectedAt
		s.SharedBusyPorts = old.SharedBusyPorts
		// Egress assignment and reported state change only through their own
		// validated paths (SetLandingServerEgress / RecordLandingEgressStatus).
		s.RouteProfileID, s.EgressHash, s.EgressRestartOK = old.RouteProfileID, old.EgressHash, old.EgressRestartOK
		s.EgressState, s.EgressError, s.EgressReady, s.EgressCheckedAt, s.EgressWarnings = old.EgressState, old.EgressError, old.EgressReady, old.EgressCheckedAt, old.EgressWarnings
		s.ChainOnly = old.ChainOnly
		s.Vendor = old.Vendor // plan 316: own API path
		// The Reality guard switch has its own path (SetLandingRealityGuard).
		s.RealityGuardOff, s.GuardState, s.GuardNodes = old.RealityGuardOff, old.GuardState, old.GuardNodes
		// Plan 129: the Core upgrade report / confirmation have their own paths.
		s.CoreStaleEpoch, s.CoreUpgradeOK = old.CoreStaleEpoch, old.CoreUpgradeOK
		// Plan 147: carve record and agent busy-port reports have their own paths.
		s.RuleCarved, s.NativeBusyPorts = old.RuleCarved, old.NativeBusyPorts
		// Plan 227: 测速 results and pins come from the machine; in 自动（最快）
		// the dest follows the 测速, not the form (a stale client keeps the mode).
		s.RealityProbe, s.RealityProbedAt, s.RealityProbeError = old.RealityProbe, old.RealityProbedAt, old.RealityProbeError
		s.RealityPins, s.RealityPinsAt = old.RealityPins, old.RealityPinsAt
		s.RealitySamples = old.RealitySamples // plan 229 history
		// Plan 286: 「显示地区」 has its own path (SetLandingServerRegionOverride).
		s.RegionOverride = old.RegionOverride
		if s.RealityMode == "" {
			s.RealityMode = old.RealityMode
		}
		s.RealityMode = NormalizeRealityMode(s.RealityMode)
		if s.RealityMode == RealityModeAuto {
			s.RealityDest, s.RealityServerNames = old.RealityDest, old.RealityServerNames
		}
		// Plan 211: 服务器总连接数 is hidden and never enforced by FLVX (a
		// shared server's own total belongs to 妙妙屋).
		s.MaxConnections = 0
		// Plan 223: a shared server's Core memory / CPU are decided by the
		// sharer (妙妙屋); FLVX shows them read-only as 不限制 (0 / 0).
		if s.Source == "shared" {
			s.CoreMemoryMB, s.CoreCPUPercent = 0, 0
		}
		keep := map[string]bool{}
		var oldProtocols []string
		_ = json.Unmarshal([]byte(old.Protocols), &oldProtocols)
		for _, p := range oldProtocols {
			keep[p] = true
		}
		if err := validateLandingServer(s, keep); err != nil {
			return err
		}
		// Plan 253 / 274 / 317: switching VLESS Encryption, AnyTLS, Snell or
		// Mieru on for a native server needs an agent that runs it (an enabled
		// one stays on across an agent downgrade; its nodes are withheld from
		// that agent).
		if s.Source == "native" {
			for _, p := range []string{landingcustom.ProtocolVLESSEnc, landingcustom.ProtocolAnyTLS, landingcustom.ProtocolSnell, landingcustom.ProtocolMieru} {
				if keep[p] || !landingServerHasProtocol(s, p) {
					continue
				}
				var native model.Node
				if err := tx.Select(append([]string{"id"}, landingAgentProtocolColumns...)).First(&native, s.NodeID).Error; err != nil {
					return errors.New(nativeProtocolAgentReason(p, LandingAgentProtocols{}) + "，暂不能启用")
				}
				if reason := nativeProtocolAgentReason(p, NodeLandingProtocols(&native)); reason != "" {
					return errors.New(reason + "，暂不能启用")
				}
			}
		}
		if s.ChainOnly && len(groups) > 0 {
			return errors.New("该服务器只用于「我的外部节点」，不对用户开放；如需公开，请在节点页「启用为落地」")
		}
		if s.Status != "active" {
			var chains int64
			if err := tx.Model(&model.ForwardChainNode{}).Where("landing_server_id = ?", s.ID).Count(&chains).Error; err != nil {
				return err
			}
			if chains > 0 {
				return fmt.Errorf("该服务器上有 %d 个「我的外部节点」转发的出口节点在使用，不能停用", chains)
			}
		}
		var count int64
		if err := tx.Model(&model.LandingNode{}).Where("landing_server_id = ? AND (port < ? OR port > ?)", s.ID, s.PortMin, s.PortMax).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("新端口段不能排除已有落地节点")
		}
		for _, id := range groups {
			if err := tx.Model(&model.UserGroup{}).Where("id = ?", id).Count(&count).Error; err != nil {
				return err
			}
			if count != 1 {
				return errors.New("用户组不存在")
			}
		}
		// Plan 139: keep the node rule range and the landing range disjoint
		// (carve the new range, give back what left it, also on disable).
		oldLo, oldHi := activeLandingRange(&old)
		newLo, newHi := activeLandingRange(s)
		if err := applyNativeLandingRange(tx, s, oldLo, oldHi, newLo, newHi); err != nil {
			return err
		}
		// Plan 141: nodes that follow the server keep the mode they had unless
		// the admin applies the new one (and the server's 节点连接数) to all.
		oldConnMode := NormalizeLandingConnMode(old.ConnMode)
		// Plan 158: the 计算方式 selectors are retired. A client without them
		// sends no connMode → keep the stored value (no node rows rewritten);
		// a missing maxConnMode makes the server total 入站+出站 (a total stored
		// as 仅入站 changes only now, on an explicit save, as the dialog says).
		if s.ConnMode == "" {
			s.ConnMode = old.ConnMode
		}
		s.ConnMode, s.MaxConnMode, s.ConnModeSig = NormalizeLandingConnMode(s.ConnMode), NormalizeLandingConnMode(s.MaxConnMode), old.ConnModeSig
		if opts.ApplyNodeTotalToNodes {
			if err := tx.Model(&model.LandingNode{}).Where("landing_server_id = ?", s.ID).Update("max_total_connections", s.DefaultMaxTotalConnections).Error; err != nil {
				return err
			}
		}
		if opts.ApplyConnModeToNodes && s.Source != "shared" {
			if err := tx.Model(&model.LandingNode{}).Where("landing_server_id = ?", s.ID).Updates(map[string]any{"conn_mode": nil, "max_connections": s.DefaultMaxConnections}).Error; err != nil {
				return err
			}
		} else if oldConnMode != s.ConnMode {
			if err := tx.Model(&model.LandingNode{}).Where("landing_server_id = ? AND conn_mode IS NULL", s.ID).Update("conn_mode", oldConnMode).Error; err != nil {
				return err
			}
		}
		s.CreatedTime = old.CreatedTime
		s.UpdatedTime = time.Now().UnixMilli()
		s.Revision = old.Revision + 1
		if err := tx.Save(s).Error; err != nil {
			return err
		}
		if err := tx.Where("landing_server_id = ?", s.ID).Delete(&model.LandingServerUserGroup{}).Error; err != nil {
			return err
		}
		for _, id := range groups {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&model.LandingServerUserGroup{LandingServerID: s.ID, UserGroupID: id}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// DefaultLandingUserMaxNodes is the old hard default of the total
// landing-node cap: the initial global default (plan 131) and the value kept
// in rows that follow the global default.
const DefaultLandingUserMaxNodes = 5

// landingUserSetting reads a user's landing setting row (follow-global
// defaults when no row exists). The cap in force comes from
// effectiveLandingMaxNodes (repository_landing_limits.go), the single place
// used by node creation, transfer, the admin user dialog and the server list.
func landingUserSetting(db *gorm.DB, userID int64) (model.LandingUserSetting, error) {
	s := model.LandingUserSetting{UserID: userID, MaxNodes: DefaultLandingUserMaxNodes, RuleMaxNode: DefaultLandingRuleMaxNode, RuleMaxTotal: DefaultLandingRuleMaxTotal}
	err := db.First(&s, "user_id = ?", userID).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return s, err
	}
	return s, nil
}

// LandingUserNodeCounts is what the node limits of createLandingNode see for
// one user: the total cap, the user's node count over all servers and per
// server. Counted exactly like creation counts (every landing_node row of the
// user, delete-pending included). One grouped query for any number of servers.
type LandingUserNodeCounts struct {
	MaxNodes  int
	Unlimited bool
	Total     int64
	PerServer map[int64]int64
}

func (r *Repository) LandingUserNodeCounts(userID int64) (LandingUserNodeCounts, error) {
	out := LandingUserNodeCounts{PerServer: map[int64]int64{}}
	limit, err := r.EffectiveLandingMaxNodes(userID)
	if err != nil {
		return out, err
	}
	out.MaxNodes, out.Unlimited = limit.Effective, limit.Unlimited
	var rows []struct {
		LandingServerID int64
		N               int64
	}
	if err := r.db.Model(&model.LandingNode{}).Select("landing_server_id, COUNT(*) AS n").Where("user_id = ?", userID).Group("landing_server_id").Scan(&rows).Error; err != nil {
		return out, err
	}
	for _, row := range rows {
		out.PerServer[row.LandingServerID] = row.N
		out.Total += row.N
	}
	return out, nil
}

// Remaining is how many more nodes the user can create on a server with the
// given per-user cap (never below 0).
func (c LandingUserNodeCounts) Remaining(serverID int64, maxNodesPerUser int) int64 {
	left := int64(maxNodesPerUser) - c.PerServer[serverID]
	if total := int64(c.MaxNodes) - c.Total; !c.Unlimited && total < left {
		left = total
	}
	if left < 0 {
		return 0
	}
	return left
}

// GetLandingUserSetting returns the user's row (MaxNodes = the stored own
// value or 5 when following the global default), the cap in force and the
// per-server quotas.
func (r *Repository) GetLandingUserSetting(userID int64) (model.LandingUserSetting, LandingMaxNodes, []model.UserServerQuota, error) {
	return r.getLandingUserSettingAt(userID, time.Now())
}

// getLandingUserSettingAt returns the per-server rows as of now: a row whose
// stored period has elapsed reads 已用 0 and not paused, exactly like
// applyServerQuotasTx (which zeroes it on the next upload) and the user's
// 主页 「服务器流量」 card. Only the view changes; stored counters stay.
func (r *Repository) getLandingUserSettingAt(userID int64, now time.Time) (model.LandingUserSetting, LandingMaxNodes, []model.UserServerQuota, error) {
	var u model.User
	if err := r.db.Select("id", "role_id", "flow_reset_time").First(&u, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.LandingUserSetting{}, LandingMaxNodes{}, nil, errors.New("用户不存在")
		}
		return model.LandingUserSetting{}, LandingMaxNodes{}, nil, err
	}
	limit, s, err := effectiveLandingMaxNodes(r.db, &u)
	if err != nil {
		return s, limit, nil, err
	}
	qs := []model.UserServerQuota{}
	err = r.db.Where("user_id = ?", userID).Order("server_kind, server_ref_id").Find(&qs).Error
	period := LandingPeriodKey(u.FlowResetTime, now)
	for i := range qs {
		if qs[i].PeriodKey != period {
			qs[i].UsedIn, qs[i].UsedOut, qs[i].Paused = 0, 0, false
		}
	}
	return s, limit, qs, err
}
func (r *Repository) SaveLandingUserSetting(userID int64, maxNodes int, quotas []model.UserServerQuota, extendFixedByMs int64) error {
	return r.SaveLandingUserSettingWithGrants(userID, maxNodes, quotas, extendFixedByMs, nil)
}

// SaveLandingUserSettingWithGrants also replaces the user's direct server grants
// when serverIDs is non-nil (nil keeps them, for older clients). A landing-kind
// quota row that did not exist before this save grants its server as well: an
// admin adding a per-server limit means the user should use that server.
// Revoking keeps an existing quota row and is not undone by later saves.
//
// maxNodes is the user's own total node cap; LandingMaxNodesFollowGlobal
// makes the user follow the global default instead (plan 131).
func (r *Repository) SaveLandingUserSettingWithGrants(userID int64, maxNodes int, quotas []model.UserServerQuota, extendFixedByMs int64, serverIDs *[]int64) error {
	return r.SaveLandingUserSettingFull(userID, maxNodes, quotas, extendFixedByMs, serverIDs, nil)
}

// SaveLandingUserSettingFull also replaces the user's 共享流量池 when pools is
// non-nil (plan 157; nil keeps them, for older clients).
func (r *Repository) SaveLandingUserSettingFull(userID int64, maxNodes int, quotas []model.UserServerQuota, extendFixedByMs int64, serverIDs *[]int64, pools *[]TrafficPoolInput) error {
	custom := maxNodes != LandingMaxNodesFollowGlobal
	if !custom {
		maxNodes = DefaultLandingUserMaxNodes
	}
	if maxNodes < 0 || maxNodes > LandingMaxNodesLimit || extendFixedByMs < 0 {
		return errors.New("落地设置无效")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.First(&user, userID).Error; err != nil {
			return errors.New("用户不存在")
		}
		// Flow ingestion locks landing nodes before per-server quota rows. Keep the
		// same order when settings and fixed-expiry renewal share one transaction.
		var lockedNodes []model.LandingNode
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).Order("id ASC").Find(&lockedNodes).Error; err != nil {
			return err
		}
		// Keep the row's other columns (plan 134 node-rule caps).
		setting, err := landingUserSetting(tx, userID)
		if err != nil {
			return err
		}
		setting.UserID, setting.MaxNodes, setting.MaxNodesCustom = userID, maxNodes, custom
		if err := tx.Save(&setting).Error; err != nil {
			return err
		}
		// Zero values with a column default are skipped on insert; set both.
		if err := tx.Model(&setting).Updates(map[string]interface{}{"max_nodes": maxNodes, "max_nodes_custom": custom}).Error; err != nil {
			return err
		}
		existingLanding := map[int64]bool{}
		var existingIDs []int64
		if err := tx.Model(&model.UserServerQuota{}).Where("user_id = ? AND server_kind = ?", userID, "landing").Pluck("server_ref_id", &existingIDs).Error; err != nil {
			return err
		}
		for _, id := range existingIDs {
			existingLanding[id] = true
		}
		autoGrant := []int64{}
		for _, q := range quotas {
			if q.ServerKind == "landing" && q.ServerRefID > 0 && !existingLanding[q.ServerRefID] && !q.FollowDefault {
				autoGrant = append(autoGrant, q.ServerRefID)
			}
		}
		for _, q := range quotas {
			if (q.ServerKind != "node" && q.ServerKind != "landing") || q.ServerRefID <= 0 || q.LimitBytes < 0 {
				return errors.New("服务器流量限额无效")
			}
			// Plan 158: 入站连接数 of this user on this server (0 = 不限).
			if q.MaxInboundConnections < 0 || q.MaxInboundConnections > MaxUserServerConnections {
				return fmt.Errorf("服务器入站连接数须为 0（不限）到 %d", MaxUserServerConnections)
			}
			// Plan 159: 速率 (Mbps); without RateOverride the row follows
			// the user's default and the stored value is irrelevant.
			if q.RateKeep {
				q.RateMbps, q.RateOverride = 0, false // new row: follows the default
			} else if !q.RateOverride {
				q.RateMbps = 0
			}
			if err := ValidServerRate(q.RateMbps); err != nil {
				return err
			}
			if q.ServerKind == "node" {
				var node model.Node
				if err := tx.First(&node, q.ServerRefID).Error; err != nil {
					return errors.New("服务器不存在")
				}
			} else {
				var server model.LandingServer
				if err := tx.First(&server, q.ServerRefID).Error; err != nil || server.Source != "shared" {
					return errors.New("共享服务器不存在")
				}
				// Plan 159: a share revoked while the dialog was open is gone;
				// its row is not re-created (the revoke removed it).
				if SharedLandingCaps(&server).Status == "revoked" {
					continue
				}
				if !q.FollowDefault && capExceeded(q.LimitBytes, SharedLandingCaps(&server).TrafficLimit) {
					return errors.New("服务器流量限额不能超过妙妙屋上限")
				}
			}
			now := time.Now().UnixMilli()
			if q.FollowDefault {
				// Plan 158: only 入站连接数 (and plan 159 速率) change; the
				// traffic quota keeps following the server default (a new row
				// starts that way).
				row := model.UserServerQuota{UserID: userID, ServerKind: q.ServerKind, ServerRefID: q.ServerRefID, MaxInboundConnections: q.MaxInboundConnections, RateMbps: q.RateMbps, RateOverride: q.RateOverride, CreatedTime: now, UpdatedTime: now}
				if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}, {Name: "server_kind"}, {Name: "server_ref_id"}}, DoUpdates: clause.Assignments(quotaRateAssignments(q, map[string]interface{}{"max_inbound_connections": q.MaxInboundConnections, "updated_time": now}))}).Create(&row).Error; err != nil {
					return err
				}
				continue
			}
			q.ID = 0
			q.UserID = userID
			q.LimitOverride = true
			q.UsedIn, q.UsedOut, q.PeriodKey, q.Paused = 0, 0, 0, false
			q.CreatedTime = now
			q.UpdatedTime = now
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}, {Name: "server_kind"}, {Name: "server_ref_id"}}, DoUpdates: clause.Assignments(quotaRateAssignments(q, map[string]interface{}{"limit_bytes": q.LimitBytes, "limit_override": true, "max_inbound_connections": q.MaxInboundConnections, "updated_time": now}))}).Create(&q).Error; err != nil {
				return err
			}
		}
		// After the quota rows: same lock order as the flow transaction.
		if pools != nil {
			if err := replaceUserTrafficPoolsTx(tx, &user, *pools, time.Now()); err != nil {
				return err
			}
		}
		grantNow := time.Now().UnixMilli()
		if serverIDs != nil {
			if err := replaceLandingUserGrantsTx(tx, userID, *serverIDs, grantNow); err != nil {
				return err
			}
		}
		if err := grantLandingServersTx(tx, userID, autoGrant, grantNow); err != nil {
			return err
		}
		if extendFixedByMs > 0 {
			var serverIDs []int64
			if err := tx.Model(&model.LandingNode{}).Where("user_id = ? AND expiry_mode = ? AND expires_at > 0", userID, "fixed").Distinct().Pluck("landing_server_id", &serverIDs).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.LandingNode{}).Where("user_id = ? AND expiry_mode = ? AND expires_at > 0", userID, "fixed").Updates(map[string]interface{}{"expires_at": gorm.Expr("expires_at + ?", extendFixedByMs), "updated_time": time.Now().UnixMilli()}).Error; err != nil {
				return err
			}
			if len(serverIDs) > 0 {
				return tx.Model(&model.LandingServer{}).Where("id IN ?", serverIDs).Update("revision", gorm.Expr("revision + 1")).Error
			}
		}
		return nil
	})
}

// quotaRateAssignments adds the plan-159 速率 columns to a row upsert unless
// the client did not send them (RateKeep: an existing row keeps its rate).
func quotaRateAssignments(q model.UserServerQuota, m map[string]interface{}) map[string]interface{} {
	if !q.RateKeep {
		m["rate_mbps"], m["rate_override"] = q.RateMbps, q.RateOverride
	}
	return m
}

func (r *Repository) SetNodeLandingCapability(id int64, capable bool) error {
	return r.db.Model(&model.Node{}).Where("id = ? AND landing_capable <> ?", id, capable).Update("landing_capable", capable).Error
}
func (r *Repository) SetNodeDefaultUserQuota(id, limit int64) error {
	if limit < 0 {
		return errors.New("每个用户默认限额不能为负数")
	}
	return r.db.Model(&model.Node{}).Where("id = ?", id).Update("default_user_quota_bytes", limit).Error
}

func newLandingCredentials(n *model.LandingNode) error {
	if n.Protocol == "ss2022" {
		a, b := make([]byte, 16), make([]byte, 16)
		if _, err := rand.Read(a); err != nil {
			return err
		}
		if _, err := rand.Read(b); err != nil {
			return err
		}
		n.Method = "2022-blake3-aes-128-gcm"
		n.ServerKey = base64.StdEncoding.EncodeToString(a)
		n.UserKey = base64.StdEncoding.EncodeToString(b)
		return nil
	}
	if n.Protocol != "vless_reality_vision" {
		return errors.New("协议模板无效")
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	n.PrivateKey = base64.RawURLEncoding.EncodeToString(key.Bytes())
	n.PublicKey = base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	n.UUID = fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
	n.Flow = "xtls-rprx-vision"
	return nil
}
func (r *Repository) CreateLandingNode(userID, serverID int64, name, protocol string, admin bool) (*model.LandingNode, error) {
	n, _, err := r.createLandingNode(userID, serverID, name, protocol, admin, false, "")
	return n, err
}

// CreateLandingNodeEntry (plan 405) is CreateLandingNode with the 「入口」
// choice: "" / "v4" = IPv4 as before, "v6" = the node's IPv6 entry (native
// servers whose node has an IPv6 address only).
func (r *Repository) CreateLandingNodeEntry(userID, serverID int64, name, protocol string, admin bool, entry string) (*model.LandingNode, error) {
	family, err := normalizeLandingEntryFamily(entry)
	if err != nil {
		return nil, err
	}
	n, _, err := r.createLandingNode(userID, serverID, name, protocol, admin, false, family)
	return n, err
}

// ReuseOrCreateLandingNode serializes lookup and creation with the same owner
// and server locks as explicit creation. Chain listeners live in a separate
// table; they can never be candidates here.
// landingNodeNameError: names are stored up to 100 bytes; say which rule
// failed (QA F20: a too-long name was reported as missing).
func landingNodeNameError(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("请填写节点名称")
	}
	if len(name) > 100 {
		return errors.New("节点名称太长：最多 100 字节（约 33 个汉字）")
	}
	return nil
}

// landingNodeNameTaken (plan 333): another node of the same user already
// has this name — trimmed, case-insensitive; nodes waiting for deletion do
// not count.
func landingNodeNameTaken(tx *gorm.DB, userID, exceptID int64, name string) (bool, error) {
	var names []string
	q := tx.Model(&model.LandingNode{}).Where("user_id = ? AND delete_pending = ?", userID, false)
	if exceptID > 0 {
		q = q.Where("id <> ?", exceptID)
	}
	if err := q.Pluck("name", &names).Error; err != nil {
		return false, err
	}
	key := strings.TrimSpace(name)
	for _, other := range names {
		if strings.EqualFold(strings.TrimSpace(other), key) {
			return true, nil
		}
	}
	return false, nil
}

// LandingNodeNameTakenError is what create says for a duplicate name.
func LandingNodeNameTakenError(name string) error {
	return fmt.Errorf("你已有叫「%s」的节点，换个名字", strings.TrimSpace(name))
}

// freeLandingNodeName: the forward form's 新建落地 names the node after the
// forward; a taken name gets 「 2」, 「 3」 … instead of failing the forward.
func freeLandingNodeName(tx *gorm.DB, userID int64, name string) (string, error) {
	for i := 2; i < 1000; i++ {
		candidate := fmt.Sprintf("%s %d", name, i)
		if len(candidate) > 100 {
			candidate = fmt.Sprintf("转发落地 %d", i)
		}
		taken, err := landingNodeNameTaken(tx, userID, 0, candidate)
		if err != nil || !taken {
			return candidate, err
		}
	}
	return "", LandingNodeNameTakenError(name)
}

func (r *Repository) ReuseOrCreateLandingNode(userID, serverID int64, name, protocol string, admin bool) (*model.LandingNode, bool, error) {
	return r.createLandingNode(userID, serverID, name, protocol, admin, true, "")
}

func (r *Repository) createLandingNode(userID, serverID int64, name, protocol string, admin, reuse bool, entry string) (*model.LandingNode, bool, error) {
	name = strings.TrimSpace(name)
	if err := landingNodeNameError(name); err != nil {
		return nil, false, err
	}
	var n model.LandingNode
	created := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		// Lock the owner and server to serialize both total and per-server node limits.
		var u model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, userID).Error; err != nil {
			return errors.New("用户不存在")
		}
		now := time.Now().UnixMilli()
		if u.Status != 1 || (u.ExpTime > 0 && u.ExpTime <= now) {
			return errors.New("用户已停用或到期")
		}
		var s model.LandingServer
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, serverID).Error; err != nil {
			return errors.New("落地服务器不存在")
		}
		if s.NodeID == 36 {
			return errors.New("节点 36 禁止启用落地")
		}
		agentVLESSEnc := 0
		var agentCaps LandingAgentProtocols
		var native model.Node
		if s.Source == "native" {
			if err := tx.First(&native, s.NodeID).Error; err != nil {
				return errors.New("落地服务器节点不存在")
			}
			if !native.LandingCapable {
				return errors.New("节点程序需升级")
			}
			agentVLESSEnc = native.LandingVLESSEnc
			agentCaps = NodeLandingProtocols(&native)
		} else if !SharedLandingAvailable(&s) {
			return errors.New("妙妙屋共享已暂停、撤销或额度用完")
		}

		if s.Status != "active" || (s.AvailableUntil != nil && *s.AvailableUntil <= now) || s.ChainOnly {
			return errors.New("落地服务器不可用")
		}
		// The owner's access decides, also when an admin creates the node for a
		// non-admin user: the lifecycle job would otherwise disable it at once.
		if !admin || u.RoleID != 0 {
			ok, err := landingPermission(tx, userID, serverID)
			if err != nil {
				return err
			}
			if !ok {
				if admin {
					return errors.New("该用户无权使用此落地服务器：请先在用户编辑「落地」的「可用落地服务器」中授权，或把用户加入可见用户组")
				}
				return errors.New("无权使用该落地服务器")
			}
		}
		var protocols []string
		_ = json.Unmarshal([]byte(s.Protocols), &protocols)
		allowed := false
		for _, p := range protocols {
			if p == protocol {
				allowed = true
			}
		}
		if !allowed {
			return errors.New("该服务器未启用此协议")
		}
		// Plan 434: the node's entry gateway would swallow this protocol.
		if msg := landingServerEntryGatewayErrorTx(tx, &s, protocol); msg != "" {
			return errors.New(msg)
		}
		if err := checkExtraProtocolCreate(&s, protocol); err != nil {
			return err
		}
		if err := checkNativeExtraCreate(&s, protocol, agentCaps); err != nil {
			return err
		}
		if isVLESSEnc(protocol) {
			if err := checkVLESSEncCreate(&s, agentVLESSEnc); err != nil {
				return err
			}
		}
		// Plan 405: an IPv6 entry needs a native server whose node has an
		// IPv6 address (LandingIPv6EntryOf).
		if entry == model.LandingEntryV6 {
			if s.Source != "native" || !landingIPv6Server(&s) {
				return ErrLandingNoIPv6
			}
			var recs []model.NodeDDNSRecord
			if err := tx.Find(&recs).Error; err != nil {
				return err
			}
			hasA := map[string]bool{}
			own := []model.NodeDDNSRecord{}
			for _, rec := range recs {
				if strings.EqualFold(rec.RecordType, "A") {
					hasA[strings.ToLower(strings.TrimSpace(rec.Domain))] = true
				}
				if rec.NodeID == native.ID {
					own = append(own, rec)
				}
			}
			if !LandingIPv6EntryOf(native, own, hasA).Available() {
				return ErrLandingNoIPv6
			}
		}
		if reuse {
			var candidates []model.LandingNode
			if err := tx.Where("user_id = ? AND landing_server_id = ? AND protocol = ? AND status = ? AND delete_pending = ?", userID, serverID, protocol, "active", false).Order("created_time ASC, id ASC").Find(&candidates).Error; err != nil {
				return err
			}
			for _, candidate := range candidates {
				if LandingNodeWithheld(&s, &candidate) {
					continue
				}
				expiry := EffectiveLandingExpiry(&candidate, &s, &u)
				if (expiry > 0 && expiry <= now) || (candidate.TrafficLimitBytes > 0 && candidate.BilledIn+candidate.BilledOut >= candidate.TrafficLimitBytes) {
					continue
				}
				n = candidate
				return nil
			}
		}
		// Plan 333: names are unique per user (the forward form's automatic
		// name gets a number instead).
		if taken, err := landingNodeNameTaken(tx, userID, 0, name); err != nil {
			return err
		} else if taken {
			if !reuse {
				return LandingNodeNameTakenError(name)
			}
			if name, err = freeLandingNodeName(tx, userID, name); err != nil {
				return err
			}
		}
		// Plan 205: a user with a node disabled by 禁止端口扫描 (also one
		// deleted before an admin lifted it) cannot create a new node until
		// an admin 解除禁用. Admins are not limited.
		if !admin {
			block, err := landingScanUserBlockTx(tx, userID)
			if err != nil {
				return err
			}
			if block != nil {
				return errors.New(block.CreateMessage())
			}
		}
		limit, _, err := effectiveLandingMaxNodes(tx, &u)
		if err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.LandingNode{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
			return err
		}
		if !limit.Allows(count) {
			return errors.New("已达到用户落地节点上限")
		}
		if err := tx.Model(&model.LandingNode{}).Where("user_id = ? AND landing_server_id = ?", userID, serverID).Count(&count).Error; err != nil {
			return err
		}
		if s.Source == "shared" {
			var total int64
			if err := tx.Model(&model.LandingNode{}).Where("landing_server_id = ?", serverID).Count(&total).Error; err != nil {
				return err
			}
			if total >= 1000 {
				return errors.New("妙妙屋共享服务器最多支持 1000 个节点")
			}
		}
		if count >= int64(s.MaxNodesPerUser) {
			return errors.New("已达到该服务器每人节点上限")
		}
		port, err := landingFreePort(tx, s)
		if err != nil {
			return err
		}
		n = model.LandingNode{UserID: userID, LandingServerID: serverID, Name: name, Protocol: protocol, Port: port, MaxConnections: s.DefaultMaxConnections, MaxTotalConnections: s.DefaultMaxTotalConnections, MaxOnlineIPs: s.DefaultMaxOnlineIPs, TrafficLimitBytes: s.DefaultTrafficLimitBytes, ExpiryMode: "follow_user", Status: "active", Dest: s.RealityDest, ServerNames: s.RealityServerNames, CreatedTime: now, UpdatedTime: now}
		switch s.DefaultExpiryMode {
		case "days":
			v := now + int64(s.DefaultExpiryDays)*86400000
			n.ExpiryMode = "fixed"
			n.ExpiresAt = &v
		case "fixed":
			n.ExpiryMode = "fixed"
			n.ExpiresAt = s.DefaultExpiresAt
		case "permanent":
			n.ExpiryMode = "fixed"
		}
		if s.Source == "shared" {
			if expiry := EffectiveLandingExpiry(&n, &s, &u); n.ExpiresAt != nil && expiry > 0 && *n.ExpiresAt > expiry {
				n.ExpiresAt = &expiry
			}
			if err := validateSharedLandingNode(&n, &s); err != nil {
				return err
			}
		}
		if landingcustom.IsExtraProtocol(n.Protocol) {
			if err := newExtraLandingCredentials(&n, &s); err != nil {
				return err
			}
		} else if isVLESSEnc(n.Protocol) {
			if err := newVLESSEncCredentials(&n); err != nil {
				return err
			}
		} else if err := newLandingCredentials(&n); err != nil {
			return err
		}
		if entry == model.LandingEntryV6 {
			n.EntryFamily = model.LandingEntryV6
		}
		if err := tx.Create(&n).Error; err != nil {
			return err
		}
		created = true
		n.InboundTag = fmt.Sprintf("flvxl-%d", n.ID)
		if err := tx.Model(&n).Update("inbound_tag", n.InboundTag).Error; err != nil {
			return err
		}
		return tx.Model(&s).Update("revision", gorm.Expr("revision + 1")).Error
	})
	return &n, created && err == nil, err
}
func landingFreePort(tx *gorm.DB, s model.LandingServer) (int, error) {
	used, node, ruleUsed, err := landingUsedPorts(tx, s)
	if err != nil {
		return 0, err
	}
	for p := s.PortMin; p <= s.PortMax; p++ {
		if !used[p] {
			return p, nil
		}
	}
	return 0, landingNoFreePortError(s, node, ruleUsed)
}

// landingUsedPorts: every port the landing picker must not hand out on this
// server, the native node row and how many of them the node's rule range
// covers (for the "range exhausted" message).
func landingUsedPorts(tx *gorm.DB, s model.LandingServer) (map[int]bool, model.Node, int, error) {
	var node model.Node
	if s.Source == "native" {
		if err := tx.First(&node, s.NodeID).Error; err != nil {
			return nil, node, 0, err
		}
	}
	used := map[int]bool{}
	ruleSpans := parsePortSpans(node.Port)
	for _, sp := range portSpansOverlap(ruleSpans, s.PortMin, s.PortMax) {
		for p := sp.lo; p <= sp.hi; p++ {
			used[p] = true
		}
	}
	ruleUsed := len(used)
	for _, q := range []struct {
		m      interface{}
		column string
		where  string
		id     int64
	}{{&model.LandingNode{}, "port", "landing_server_id = ?", s.ID}, {&model.ForwardChainNode{}, "port", "landing_server_id = ?", s.ID}, {&model.ForwardPort{}, "port", "node_id = ?", s.NodeID}, {&model.ChainTunnel{}, "port", "node_id = ? AND port IS NOT NULL", s.NodeID}, {&model.NodeDeployedInbound{}, "listen_port", "node_id = ?", s.NodeID}, {&model.NodeRuntimeResource{}, "port", "node_id = ? AND status <> 'released'", s.NodeID}, {&model.LineMonitorPort{}, "port", "node_id = ?", s.NodeID}} {
		if s.Source == "shared" && q.id != s.ID {
			continue
		}
		if s.Source == "shared" && q.column != "port" {
			continue
		}
		var ports []int
		if err := tx.Model(q.m).Where(q.where, q.id).Pluck(q.column, &ports).Error; err != nil {
			return nil, node, 0, err
		}
		for _, p := range ports {
			used[p] = true
		}
	}
	if s.Source == "shared" {
		busy, err := sharedMachineBusyPorts(tx, s)
		if err != nil {
			return nil, node, 0, err
		}
		for p := range busy {
			used[p] = true
		}
	} else {
		// Reality guard listeners (plan 127) occupy loopback ports too.
		guards, err := landingGuardPortsOnNode(tx, s.NodeID)
		if err != nil {
			return nil, node, 0, err
		}
		for _, p := range guards {
			used[p] = true
		}
		// Plan 147: ports the agent reported taken by another program;
		// plan 304: also the ones the pre-allocation probe found taken.
		for p := range nativeBusyPortsFresh(&s, time.Now()) {
			used[p] = true
		}
		// Plan 265: ports the machine's LeiKwan client listens on (+ plan 431 手机中转).
		lkReserved, err := leiKwanNodeReservedTx(tx, node.ID, node.LeiKwanForwards)
		if err != nil {
			return nil, node, 0, err
		}
		for p := range lkReserved {
			used[p] = true
		}
	}
	return used, node, ruleUsed, nil
}

// landingNoFreePortError says concretely why a landing range is exhausted
// (plan 139): swallowed by the node's rule range, or taken by listeners.
func landingNoFreePortError(s model.LandingServer, node model.Node, ruleUsed int) error {
	rng := formatPortRange(s.PortMin, s.PortMax)
	total := s.PortMax - s.PortMin + 1
	if s.Source == "shared" {
		return fmt.Errorf("落地端口段 %s 的 %d 个端口已全部被落地节点或这台机器上的其他程序占用，请扩大落地端口段", rng, total)
	}
	if ruleUsed >= total {
		return fmt.Errorf("落地端口段 %s 已全部被节点「%s」的转发端口段 %s 占用，请在节点编辑里把 %s 从转发端口段中排除，或给落地换一个端口段", rng, node.Name, node.Port, rng)
	}
	if ruleUsed > 0 {
		return fmt.Errorf("落地端口段 %s 无可用端口：其中 %d 个在节点「%s」的转发端口段 %s 内，其余 %d 个已被落地节点、隧道或其他监听占用；请从转发端口段中排除落地端口段或扩大落地端口段", rng, ruleUsed, node.Name, node.Port, total-ruleUsed)
	}
	return fmt.Errorf("落地端口段 %s 的 %d 个端口已全部被落地节点、隧道或节点上的其他监听占用，请扩大落地端口段", rng, total)
}
func (r *Repository) UpdateLandingNode(n *model.LandingNode) error {
	if n.DeletePending {
		return errors.New("节点正在等待妙妙屋确认删除，请稍后重试删除")
	}
	if err := landingNodeNameError(n.Name); err != nil {
		return err
	}
	if n.MaxConnections < 0 || n.MaxOnlineIPs < 0 || n.TrafficLimitBytes < 0 || n.MaxTotalConnections < 0 || n.MaxTotalConnections > MaxLandingNodeTotal {
		return errors.New("节点限制无效")
	}
	if n.FlowType != nil && *n.FlowType != 1 && *n.FlowType != 2 {
		return errors.New("流量计算无效")
	}
	if n.ConnMode != nil && (*n.ConnMode == "" || !validLandingConnMode(*n.ConnMode)) {
		return errors.New("连接数计算方式无效")
	}
	if n.TrafficRatio != nil && (math.IsNaN(*n.TrafficRatio) || math.IsInf(*n.TrafficRatio, 0) || *n.TrafficRatio <= 0 || *n.TrafficRatio > 1000) {
		return errors.New("倍率无效")
	}
	if n.ExpiryMode != "follow_user" && n.ExpiryMode != "fixed" {
		return errors.New("有效期模式无效")
	}
	if n.Status != "active" && n.Status != "disabled" && n.Status != "paused_quota" && n.Status != "paused_server_quota" && n.Status != "paused_expired" {
		return errors.New("状态无效")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		var server model.LandingServer
		if err := tx.First(&server, n.LandingServerID).Error; err != nil {
			return err
		}
		if err := validateSharedLandingNode(n, &server); err != nil {
			return err
		}
		if server.Source == "shared" && n.ConnMode != nil {
			// Plan 147: no 计算方式 override on a shared node (fixed 入站+出站).
			// Asking for 仅入站 is refused; a value already stored (fork.86-88
			// row, none on prod) is just cleared so the node stays editable.
			if *n.ConnMode == LandingConnInbound {
				var cur model.LandingNode
				if err := tx.Select("id", "conn_mode").First(&cur, n.ID).Error; err != nil {
					return err
				}
				if cur.ConnMode == nil || *cur.ConnMode != LandingConnInbound {
					return errors.New("共享服务器的节点连接数固定按入站+出站计算")
				}
			}
			n.ConnMode = nil
		}
		n.UpdatedTime = time.Now().UnixMilli()
		if err := tx.Model(&model.LandingNode{}).Where("id = ?", n.ID).Updates(map[string]interface{}{"name": n.Name, "max_connections": n.MaxConnections, "max_total_connections": n.MaxTotalConnections, "max_online_ips": n.MaxOnlineIPs, "traffic_limit_bytes": n.TrafficLimitBytes, "flow_type": n.FlowType, "traffic_ratio": n.TrafficRatio, "conn_mode": n.ConnMode, "expiry_mode": n.ExpiryMode, "expires_at": n.ExpiresAt, "status": n.Status, "auto_disabled": n.AutoDisabled, "updated_time": n.UpdatedTime}).Error; err != nil {
			return err
		}
		return tx.Model(&model.LandingServer{}).Where("id = ?", n.LandingServerID).Update("revision", gorm.Expr("revision + 1")).Error
	})
}
func (r *Repository) DeleteLandingNode(id int64, requireDisabled ...bool) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var n model.LandingNode
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&n, id).Error; err != nil {
			return err
		}
		if len(requireDisabled) > 0 && requireDisabled[0] && (n.Status != "disabled" || n.AutoDisabled) {
			return errors.New("节点设置已变化，请重试删除")
		}
		if err := landingNodeReferenceError(tx, id); err != nil {
			return err
		}
		if err := tx.Delete(&n).Error; err != nil {
			return err
		}
		return tx.Model(&model.LandingServer{}).Where("id = ?", n.LandingServerID).Update("revision", gorm.Expr("revision + 1")).Error
	})
}

// PrepareLandingNodeDeletion keeps the identity and counter cursor until the
// agent has blocked existing connections and acknowledged its final counters.
func (r *Repository) PrepareLandingNodeDeletion(id int64) (*model.LandingNode, error) {
	var n model.LandingNode
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&n, id).Error; err != nil {
			return err
		}
		if err := landingNodeReferenceError(tx, id); err != nil {
			return err
		}
		n.Status, n.AutoDisabled, n.UpdatedTime = "disabled", false, time.Now().UnixMilli()
		if err := tx.Model(&n).Updates(map[string]interface{}{"status": n.Status, "auto_disabled": false, "updated_time": n.UpdatedTime}).Error; err != nil {
			return err
		}
		return tx.Model(&model.LandingServer{}).Where("id = ?", n.LandingServerID).UpdateColumn("revision", gorm.Expr("revision + 1")).Error
	})
	return &n, err
}

// Keep the refusal bounded even when many rules share one node.
func landingNodeReferenceError(tx *gorm.DB, id int64) error {
	var count int64
	if err := tx.Model(&model.Forward{}).Where("landing_node_id = ?", id).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return leiKwanLandingReferenceError(tx, id)
	}
	var names []string
	if err := tx.Model(&model.Forward{}).Where("landing_node_id = ?", id).Order("id ASC").Limit(5).Pluck("name", &names).Error; err != nil {
		return err
	}
	label := "「" + strings.Join(names, "」、「") + "」"
	if count > 5 {
		label += fmt.Sprintf("等 %d 条", count)
	}
	return fmt.Errorf("该节点仍被转发 %s 引用，请先删除或修改转发", label)
}

// leiKwanLandingReferenceError (plan 276, F05): a 利群 rule landing on the
// node keeps it like a normal rule does.
func leiKwanLandingReferenceError(tx *gorm.DB, id int64) error {
	var count int64
	if err := tx.Model(&model.LeiKwanRule{}).Where("landing_node_id = ?", id).Count(&count).Error; err != nil || count == 0 {
		return err
	}
	var names []string
	if err := tx.Model(&model.LeiKwanRule{}).Where("landing_node_id = ?", id).Order("id ASC").Limit(5).Pluck("name", &names).Error; err != nil {
		return err
	}
	label := "「" + strings.Join(names, "」、「") + "」"
	if count > 5 {
		label += fmt.Sprintf("等 %d 条", count)
	}
	return fmt.Errorf("该节点仍被利群转发 %s 用作落地，请先给这些转发换落地或删除转发", label)
}

// landingServerHasProtocol reports whether the server's 协议模板 has p.
func landingServerHasProtocol(s *model.LandingServer, p string) bool {
	var ps []string
	_ = json.Unmarshal([]byte(s.Protocols), &ps)
	for _, x := range ps {
		if x == p {
			return true
		}
	}
	return false
}
