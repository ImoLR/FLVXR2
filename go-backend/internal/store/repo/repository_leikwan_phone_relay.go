package repo

import (
	"errors"
	"sort"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
)

// Plan 431 手机中转: 利群 备线 whose entry node only accepts cloud-vendor
// sources (node.cloud_source_only, the Mkcloud IXP entries) are reached by
// 手机本地 through a 利群入口 host: one relay port per (host, 备线 forward),
// DNATed by the host's 利群 file 「phone」. The ports are stored here, stay
// the same while the 备线 exists and are reserved for the panel's pickers.

// LeiKwanRelayPortBase: relay ports are picked from here up (preferred
// base + the LeiKwan forward id, like the old 1926x phone ports).
const LeiKwanRelayPortBase = 19000

// SetNodeCloudSourceOnly stores 「只收云厂商来源」.
func (r *Repository) SetNodeCloudSourceOnly(nodeID int64, on bool) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Update("cloud_source_only", on).Error
}

// ListLeiKwanPhoneRelays: every relay row (node, forward, port order).
func (r *Repository) ListLeiKwanPhoneRelays() ([]model.LeiKwanPhoneRelay, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var rows []model.LeiKwanPhoneRelay
	err := r.db.Order("node_id, backup_forward_id, id").Find(&rows).Error
	return rows, err
}

// leiKwanRelayPortsTx: the relay ports on one node (nil when none).
func leiKwanRelayPortsTx(tx *gorm.DB, nodeID int64) (map[int]bool, error) {
	if tx == nil || nodeID <= 0 {
		return nil, nil
	}
	var ports []int
	if err := tx.Model(&model.LeiKwanPhoneRelay{}).Where("node_id = ?", nodeID).Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	var out map[int]bool
	for _, p := range ports {
		if out == nil {
			out = map[int]bool{}
		}
		out[p] = true
	}
	return out, nil
}

// LeiKwanRelayWant: one 备线 forward that needs a relay port on every relay
// host; Preferred = LeiKwanRelayPortBase + the rule's LeiKwan forward id.
type LeiKwanRelayWant struct {
	BackupForwardID int64
	Preferred       int
}

// SyncLeiKwanPhoneRelays makes the relay rows match: rows of nodes not in
// entries or of 备线 not in want are deleted; every node in hosts gets a row
// for each wanted 备线 it does not have yet (a node that stops relaying keeps
// its rows, so its ports come back unchanged). A new port is the preferred one
// when free, else the first free port from LeiKwanRelayPortBase; free = not
// used by the panel on that node (forwards, tunnels, landing, check ports, the
// LeiKwan client, other relays) nor by the node's 手机本地 phone port.
// Returns whether a row was added or removed.
func (r *Repository) SyncLeiKwanPhoneRelays(entries, hosts []int64, want []LeiKwanRelayWant, now int64) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("repository not initialized")
	}
	isEntry := map[int64]bool{}
	for _, id := range entries {
		isEntry[id] = true
	}
	wanted := map[int64]int{}
	for _, w := range want {
		if w.BackupForwardID > 0 {
			wanted[w.BackupForwardID] = w.Preferred
		}
	}
	rows, err := r.ListLeiKwanPhoneRelays()
	if err != nil {
		return false, err
	}
	have := map[int64]map[int64]bool{}
	var drop []int64
	for _, row := range rows {
		if _, ok := wanted[row.BackupForwardID]; !ok || !isEntry[row.NodeID] {
			drop = append(drop, row.ID)
			continue
		}
		if have[row.NodeID] == nil {
			have[row.NodeID] = map[int64]bool{}
		}
		have[row.NodeID][row.BackupForwardID] = true
	}
	fids := make([]int64, 0, len(wanted))
	for fid := range wanted {
		fids = append(fids, fid)
	}
	sort.Slice(fids, func(a, b int) bool { return fids[a] < fids[b] })
	changed := false
	err = r.db.Transaction(func(tx *gorm.DB) error {
		if len(drop) > 0 {
			if err := tx.Where("id IN ?", drop).Delete(&model.LeiKwanPhoneRelay{}).Error; err != nil {
				return err
			}
			changed = true
		}
		for _, node := range hosts {
			if !isEntry[node] {
				continue
			}
			var missing []int64
			for _, fid := range fids {
				if !have[node][fid] {
					missing = append(missing, fid)
				}
			}
			if len(missing) == 0 {
				continue
			}
			used, err := leiKwanRelayUsedTx(tx, node)
			if err != nil {
				return err
			}
			for _, fid := range missing {
				port := wanted[fid]
				if port < LeiKwanRelayPortBase || port > 65535 || used[port] {
					port = 0
					for p := LeiKwanRelayPortBase; p <= 65535; p++ {
						if !used[p] {
							port = p
							break
						}
					}
				}
				if port == 0 {
					return errors.New("没有空闲的手机中转端口")
				}
				if err := tx.Create(&model.LeiKwanPhoneRelay{NodeID: node, BackupForwardID: fid, Port: port, CreatedTime: now}).Error; err != nil {
					return err
				}
				used[port] = true
				changed = true
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

// leiKwanRelayUsedTx: every port of the node a relay must not take.
func leiKwanRelayUsedTx(tx *gorm.DB, nodeID int64) (map[int]bool, error) {
	used := map[int]bool{}
	var forwardPorts []int
	if err := tx.Model(&model.ForwardPort{}).Where("node_id = ?", nodeID).Pluck("port", &forwardPorts).Error; err != nil {
		return nil, err
	}
	var chainPorts []int
	if err := tx.Model(&model.ChainTunnel{}).Where("node_id = ? AND port > 0", nodeID).Pluck("port", &chainPorts).Error; err != nil {
		return nil, err
	}
	landingPorts, err := landingPortsOnNode(tx, nodeID)
	if err != nil {
		return nil, err
	}
	monitorPorts, err := lineMonitorPortsOnNodeTx(tx, nodeID)
	if err != nil {
		return nil, err
	}
	var phonePorts []int
	if err := tx.Model(&model.PhoneLocalEntry{}).Where("node_id = ? AND port > 0", nodeID).Pluck("port", &phonePorts).Error; err != nil {
		return nil, err
	}
	for _, list := range [][]int{forwardPorts, chainPorts, landingPorts, monitorPorts, phonePorts} {
		for _, p := range list {
			used[p] = true
		}
	}
	reserved, err := leiKwanReservedPortsTx(tx, nodeID) // LeiKwan client + relays
	if err != nil {
		return nil, err
	}
	for p := range reserved {
		used[p] = true
	}
	return used, nil
}
