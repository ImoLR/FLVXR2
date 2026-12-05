package repo

import (
	"database/sql"
	"errors"
	"net"
	"sort"
	"strings"
	"time"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Plan 396 「手机本地」 module — data access. Everything here reads / writes
// the module's own tables (phone_local_*) or reads existing ones; nothing
// writes an existing table.

// PhoneLocalSwitchKey is the master switch (vite_config, default ON since
// plan 397 / fork.206; the admin turns it off with the value "false").
const PhoneLocalSwitchKey = "phone_local_enabled"

// PhoneLocalOnTx: the master switch — absent = on (plan 397 default), only
// "false" = off (same rule as sub_link_enabled). A failed read = off (safe:
// fork.205 behaviour).
func PhoneLocalOnTx(tx *gorm.DB) bool {
	if tx == nil {
		return false
	}
	var vals []string
	if err := tx.Model(&model.ViteConfig{}).Where("name = ?", PhoneLocalSwitchKey).Limit(1).Pluck("value", &vals).Error; err != nil {
		return false
	}
	if len(vals) == 0 {
		return true
	}
	return strings.TrimSpace(vals[0]) != "false"
}

// PhoneLocalOn: the master switch outside a transaction.
func (r *Repository) PhoneLocalOn() bool {
	if r == nil || r.db == nil {
		return false
	}
	return PhoneLocalOnTx(r.db)
}

// phoneLocalReservedPortsTx — HOOK (a), used-ports side: while the module is
// on, the entry's phone-access port is reserved in every port allocator and
// conflict check. Called from landingPortsOnNode, the "other listeners on
// this node" collector that pickNodePortTx, GetUsedPortsOnNodeAsMap (forward
// AUTO pick), the 检测端口 picker and HasOtherForwardOnNodePort[Tx] (manual
// forward ports) all read. Off → nil (fork.205 behaviour).
func phoneLocalReservedPortsTx(tx *gorm.DB, nodeID int64) []int {
	if tx == nil || nodeID <= 0 || !PhoneLocalOnTx(tx) {
		return nil
	}
	var ports []int
	if err := tx.Model(&model.PhoneLocalEntry{}).Where("node_id = ? AND port > 0", nodeID).Pluck("port", &ports).Error; err != nil {
		return nil
	}
	return ports
}

// ---- entries ---------------------------------------------------------------

func (r *Repository) ListPhoneLocalEntries() ([]model.PhoneLocalEntry, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var out []model.PhoneLocalEntry
	err := r.db.Order("node_id ASC").Find(&out).Error
	return out, err
}

func (r *Repository) GetPhoneLocalEntry(nodeID int64) (*model.PhoneLocalEntry, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var e model.PhoneLocalEntry
	err := r.db.Where("node_id = ?", nodeID).Take(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &e, err
}

func (r *Repository) SavePhoneLocalEntry(e *model.PhoneLocalEntry) error {
	if r == nil || r.db == nil || e == nil {
		return errors.New("repository not initialized")
	}
	now := time.Now().UnixMilli()
	e.UpdatedTime = now
	if e.ID == 0 {
		e.CreatedTime = now
		return r.db.Create(e).Error
	}
	return r.db.Save(e).Error
}

// PhoneLocalFreePort: the first port of the node's forward range that no
// allocator uses (GetUsedPortsOnNodeAsMap = the forward picker's view) and
// that is not in skip (ports found taken on the host).
func (r *Repository) PhoneLocalFreePort(nodeID int64, skip map[int]bool) (int, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("repository not initialized")
	}
	var node model.Node
	if err := r.db.Select("port").Where("id = ?", nodeID).Take(&node).Error; err != nil {
		return 0, err
	}
	used, err := r.GetUsedPortsOnNodeAsMap(nodeID)
	if err != nil {
		return 0, err
	}
	// The module's own ports of this node count as used even while the
	// switch is off (a re-pick must not hand out the current one again).
	var own []int
	_ = r.db.Model(&model.PhoneLocalEntry{}).Where("node_id = ? AND port > 0", nodeID).Pluck("port", &own).Error
	for _, p := range own {
		used[p] = true
	}
	for _, p := range parsePortRangeSpec(node.Port) {
		if p > 0 && !used[p] && !skip[p] {
			return p, nil
		}
	}
	return 0, errors.New("节点端口已满，无可用端口")
}

// PhoneLocalPortInUse: something else (forward, tunnel, landing, check port,
// 利群 client) holds port on the node now — the module then moves its port.
// The module's own reservation is not part of this view.
func (r *Repository) PhoneLocalPortInUse(nodeID int64, port int) bool {
	if r == nil || r.db == nil || port <= 0 {
		return false
	}
	var n int64
	if r.db.Model(&model.ForwardPort{}).Where("node_id = ? AND port = ?", nodeID, port).Count(&n); n > 0 {
		return true
	}
	if r.db.Model(&model.ChainTunnel{}).Where("node_id = ? AND port = ?", nodeID, port).Count(&n); n > 0 {
		return true
	}
	if r.db.Model(&model.LineMonitorPort{}).Where("node_id = ? AND port = ?", nodeID, port).Count(&n); n > 0 {
		return true
	}
	if ports, err := landingPortsOnNodeBase(r.db, nodeID); err == nil {
		for _, p := range ports {
			if p == port {
				return true
			}
		}
	}
	if lk, err := leiKwanReservedPortsTx(r.db, nodeID); err == nil && lk[port] {
		return true
	}
	return false
}

// ---- forwards ----------------------------------------------------------------

// PhoneLocalForwardRow: one running gost forward on one entry node.
type PhoneLocalForwardRow struct {
	ForwardID    int64  `gorm:"column:forward_id"`
	UserID       int64  `gorm:"column:user_id"`
	TunnelID     int64  `gorm:"column:tunnel_id"`
	Name         string `gorm:"column:name"`
	NodeID       int64  `gorm:"column:node_id"`
	Port         int    `gorm:"column:port"`
	PortRowID    int64  `gorm:"column:port_row_id"`
	UserTunnelID int64  `gorm:"-"`
}

// ListPhoneLocalForwards: running gost forwards (status 1; nftables /
// wg_path forwards have no gost service to hand a stream to) of the given
// users (nil = all), one row per entry node, in forward / entry order, with
// the user tunnel id of the service name (one query for all).
func (r *Repository) ListPhoneLocalForwards(userIDs []int64) ([]PhoneLocalForwardRow, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	q := r.db.Table("forward").
		Select("forward.id AS forward_id, forward.user_id, forward.tunnel_id, forward.name, forward_port.node_id, forward_port.port, forward_port.id AS port_row_id").
		Joins("JOIN forward_port ON forward_port.forward_id = forward.id").
		Where("forward.status = 1 AND (forward.mode = '' OR forward.mode = 'gost') AND forward_port.port > 0")
	if userIDs != nil {
		if len(userIDs) == 0 {
			return nil, nil
		}
		q = q.Where("forward.user_id IN ?", userIDs)
	}
	var rows []PhoneLocalForwardRow
	if err := q.Order("forward.id ASC, forward_port.id ASC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return rows, nil
	}
	users := map[int64]bool{}
	for _, x := range rows {
		users[x.UserID] = true
	}
	ids := make([]int64, 0, len(users))
	for id := range users {
		ids = append(ids, id)
	}
	type ut struct {
		UserID   int64 `gorm:"column:user_id"`
		TunnelID int64 `gorm:"column:tunnel_id"`
		ID       int64 `gorm:"column:id"`
	}
	var uts []ut
	if err := r.db.Model(&model.UserTunnel{}).Select("user_id, tunnel_id, MIN(id) AS id").Where("user_id IN ?", ids).
		Group("user_id, tunnel_id").Scan(&uts).Error; err != nil {
		return nil, err
	}
	first := map[[2]int64]int64{}
	for _, u := range uts {
		first[[2]int64{u.UserID, u.TunnelID}] = u.ID
	}
	for i := range rows {
		rows[i].UserTunnelID = first[[2]int64{rows[i].UserID, rows[i].TunnelID}]
	}
	return rows, nil
}

// PhoneLocalNodes: id → node (name, addresses, remote flag) for the given ids.
func (r *Repository) PhoneLocalNodes(ids []int64) (map[int64]model.Node, error) {
	out := map[int64]model.Node{}
	if r == nil || r.db == nil || len(ids) == 0 {
		return out, nil
	}
	var nodes []model.Node
	if err := r.db.Select("id", "name", "server_ip", "server_ip_v4", "server_ip_v6", "is_remote", "status", "port").Where("id IN ?", ids).Find(&nodes).Error; err != nil {
		return nil, err
	}
	var named []int64
	for _, n := range nodes {
		out[n.ID] = n
		if !phoneLocalHasIP(n) {
			named = append(named, n.ID)
		}
	}
	// A node known by a name (DDNS, e.g. Dmit Nathan / Echo): the IP the
	// panel's own DDNS record holds — the phone never resolves a name.
	if len(named) > 0 {
		var recs []model.NodeDDNSRecord
		if err := r.db.Select("node_id", "record_type", "current_ip").Where("node_id IN ? AND current_ip <> ''", named).Order("id ASC").Find(&recs).Error; err == nil {
			for _, rec := range recs {
				n := out[rec.NodeID]
				ip := net.ParseIP(strings.TrimSpace(rec.CurrentIP))
				switch {
				case ip == nil:
				case ip.To4() != nil && strings.EqualFold(rec.RecordType, "A") && !phoneLocalIsIP(n.ServerIPV4.String):
					n.ServerIPV4 = sql.NullString{String: ip.String(), Valid: true}
				case ip.To4() == nil && strings.EqualFold(rec.RecordType, "AAAA") && !phoneLocalIsIP(n.ServerIPV6.String):
					n.ServerIPV6 = sql.NullString{String: ip.String(), Valid: true}
				}
				out[rec.NodeID] = n
			}
		}
	}
	return out, nil
}

func phoneLocalIsIP(s string) bool {
	return net.ParseIP(strings.Trim(strings.TrimSpace(s), "[]")) != nil
}

func phoneLocalHasIP(n model.Node) bool {
	return phoneLocalIsIP(n.ServerIPV4.String) || phoneLocalIsIP(n.ServerIP) || phoneLocalIsIP(n.ServerIPV6.String)
}

// PhoneLocalAdminIDs: users with role 0.
func (r *Repository) PhoneLocalAdminIDs() ([]int64, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var ids []int64
	err := r.db.Model(&model.User{}).Where("role_id = 0").Order("id ASC").Pluck("id", &ids).Error
	return ids, err
}

// PhoneLocalUserNames: id → name (admin card).
func (r *Repository) PhoneLocalUserNames() (map[int64]string, error) {
	type row struct {
		ID   int64  `gorm:"column:id"`
		User string `gorm:"column:user"`
	}
	var rows []row
	if err := r.db.Model(&model.User{}).Select("id, \"user\"").Order("id ASC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(rows))
	for _, x := range rows {
		out[x.ID] = x.User
	}
	return out, nil
}

// PhoneLocalLeiKwanPorts: the user's 利群 rule listen ports (rule id → port).
func (r *Repository) PhoneLocalLeiKwanPorts(userID int64) (map[int64]int, error) {
	out := map[int64]int{}
	if r == nil || r.db == nil {
		return out, errors.New("repository not initialized")
	}
	var rules []model.LeiKwanRule
	if err := r.db.Select("id", "listen_port").Where("user_id = ? AND listen_port > 0", userID).Find(&rules).Error; err != nil {
		return out, err
	}
	for _, x := range rules {
		out[x.ID] = x.ListenPort
	}
	return out, nil
}

// ---- devices -------------------------------------------------------------------

// PhoneLocalMaxDevices per user (the oldest one beyond it is dropped).
const PhoneLocalMaxDevices = 5

// TouchPhoneLocalDevice registers (or refreshes) a device of the user.
func (r *Repository) TouchPhoneLocalDevice(userID int64, key, name string) (*model.PhoneLocalDevice, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	now := time.Now().UnixMilli()
	var d model.PhoneLocalDevice
	err := r.db.Where("user_id = ? AND device_key = ?", userID, key).Take(&d).Error
	switch {
	case err == nil:
		upd := map[string]interface{}{"last_seen_time": now}
		if name != "" && name != d.Name {
			upd["name"] = name
			d.Name = name
		}
		if now-d.LastSeenTime > int64(time.Minute/time.Millisecond) || upd["name"] != nil {
			if err := r.db.Model(&model.PhoneLocalDevice{}).Where("id = ?", d.ID).Updates(upd).Error; err != nil {
				return nil, err
			}
		}
		d.LastSeenTime = now
		return &d, nil
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return nil, err
	}
	d = model.PhoneLocalDevice{UserID: userID, DeviceKey: key, Name: name, Epoch: 1, CreatedTime: now, LastSeenTime: now}
	if err := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&d).Error; err != nil {
		return nil, err
	}
	if d.ID == 0 { // a parallel request created it
		if err := r.db.Where("user_id = ? AND device_key = ?", userID, key).Take(&d).Error; err != nil {
			return nil, err
		}
	}
	var all []model.PhoneLocalDevice
	if err := r.db.Where("user_id = ?", userID).Order("last_seen_time DESC, id DESC").Find(&all).Error; err == nil && len(all) > PhoneLocalMaxDevices {
		for _, old := range all[PhoneLocalMaxDevices:] {
			r.db.Delete(&model.PhoneLocalDevice{}, old.ID)
		}
	}
	return &d, nil
}

// ListPhoneLocalDevices: devices of the given users (nil = all).
func (r *Repository) ListPhoneLocalDevices(userIDs []int64) ([]model.PhoneLocalDevice, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	q := r.db.Model(&model.PhoneLocalDevice{})
	if userIDs != nil {
		if len(userIDs) == 0 {
			return nil, nil
		}
		q = q.Where("user_id IN ?", userIDs)
	}
	var out []model.PhoneLocalDevice
	err := q.Order("user_id ASC, id ASC").Find(&out).Error
	return out, err
}

// DeletePhoneLocalDevice (the user's own; admin: any).
func (r *Repository) DeletePhoneLocalDevice(userID, id int64, any bool) error {
	q := r.db.Where("id = ?", id)
	if !any {
		q = q.Where("user_id = ?", userID)
	}
	return q.Delete(&model.PhoneLocalDevice{}).Error
}

// ---- port book -------------------------------------------------------------------

func (r *Repository) ListPhoneLocalPorts(userID int64) ([]model.PhoneLocalPort, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var out []model.PhoneLocalPort
	err := r.db.Where("user_id = ?", userID).Order("kind ASC, ref_id ASC").Find(&out).Error
	return out, err
}

// SavePhoneLocalPorts writes the changed rows of a user's book in one
// transaction (delete = rows whose ref is gone).
func (r *Repository) SavePhoneLocalPorts(userID int64, upsert []model.PhoneLocalPort, deleteIDs []int64) error {
	if len(upsert) == 0 && len(deleteIDs) == 0 {
		return nil
	}
	now := time.Now().UnixMilli()
	return r.db.Transaction(func(tx *gorm.DB) error {
		if len(deleteIDs) > 0 {
			if err := tx.Where("user_id = ? AND id IN ?", userID, deleteIDs).Delete(&model.PhoneLocalPort{}).Error; err != nil {
				return err
			}
		}
		// Moves first to a free temp value would be needed only for swaps;
		// rows changing port are deleted + re-created to avoid the unique
		// (user, port) index firing mid-update.
		sort.Slice(upsert, func(i, j int) bool { return upsert[i].RefID < upsert[j].RefID })
		for i := range upsert {
			row := upsert[i]
			row.UserID = userID
			row.UpdatedTime = now
			if row.ID != 0 {
				if err := tx.Where("id = ?", row.ID).Delete(&model.PhoneLocalPort{}).Error; err != nil {
					return err
				}
				row.ID = 0
			}
			if row.CreatedTime == 0 {
				row.CreatedTime = now
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// PhoneLocalViteConfig: the module's vite_config values (absent = "").
func (r *Repository) PhoneLocalViteConfig(keys ...string) map[string]string {
	out := map[string]string{}
	if r == nil || r.db == nil {
		return out
	}
	var rows []model.ViteConfig
	if err := r.db.Where("name IN ?", keys).Find(&rows).Error; err != nil {
		return out
	}
	for _, x := range rows {
		out[x.Name] = x.Value
	}
	return out
}
