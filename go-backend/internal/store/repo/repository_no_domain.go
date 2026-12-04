package repo

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-backend/internal/store/model"
)

// Plan 381: 「国内入口：不用域名」 (node.no_domain) data access.

// SetNodeNoDomain stores the flag. Turning it on also turns DDNS and
// 用户专属域名 off in the same write (the records stay as config only).
func (r *Repository) SetNodeNoDomain(nodeID int64, on bool) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	updates := map[string]interface{}{"no_domain": on}
	if on {
		updates["ddns_enabled"] = false
		updates["user_subdomain_enabled"] = false
	}
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(updates).Error
}

// NoDomainNodeIDs: every node with the flag on.
func (r *Repository) NoDomainNodeIDs() ([]int64, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var ids []int64
	err := r.db.Model(&model.Node{}).Where("no_domain = ?", true).Order("id").Pluck("id", &ids).Error
	return ids, err
}

// NodeNoDomain reports the flag of one node (false when absent).
func (r *Repository) NodeNoDomain(nodeID int64) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("repository not initialized")
	}
	var ids []int64
	if err := r.db.Model(&model.Node{}).Where("id = ? AND no_domain = ?", nodeID, true).Limit(1).Pluck("id", &ids).Error; err != nil {
		return false, err
	}
	return len(ids) > 0, nil
}

// ReplaceNodeAddressLiteral (plan 381) swaps the IP literal oldIP for newIP
// in the node's address fields (server_ip, IPv4 / IPv6 address, extra IPs).
// Hostnames and other addresses stay. oldNode / newNode are nil when no field
// held oldIP. Both must be IP literals of the same family.
func (r *Repository) ReplaceNodeAddressLiteral(nodeID int64, oldIP, newIP string) (oldNode, newNode *model.Node, err error) {
	if r == nil || r.db == nil {
		return nil, nil, errors.New("repository not initialized")
	}
	from, to := parseLiteralIP(oldIP), parseLiteralIP(newIP)
	if from == nil || to == nil || (from.To4() == nil) != (to.To4() == nil) {
		return nil, nil, errors.New("地址替换需要同一族的两个 IP")
	}
	if from.Equal(to) {
		return nil, nil, nil
	}
	newText := to.String()
	err = r.db.Transaction(func(tx *gorm.DB) error {
		var node model.Node
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", nodeID).First(&node).Error; err != nil {
			return err
		}
		before := node
		next, changed := replaceNodeLiteral(node, from.String(), newText)
		if !changed {
			return nil
		}
		if err := tx.Model(&model.Node{}).Where("id = ?", node.ID).Updates(map[string]interface{}{
			"server_ip": next.ServerIP, "server_ip_v4": next.ServerIPV4, "server_ip_v6": next.ServerIPV6,
			"extra_ips": next.ExtraIPs, "updated_time": time.Now().UnixMilli(),
		}).Error; err != nil {
			return err
		}
		oldNode, newNode = &before, &next
		return nil
	})
	return oldNode, newNode, err
}

// replaceNodeLiteral returns the node with every address field equal to the
// literal from (canonical) set to to.
func replaceNodeLiteral(node model.Node, from, to string) (model.Node, bool) {
	changed := false
	same := func(v string) bool {
		ip := parseLiteralIP(v)
		return ip != nil && ip.String() == from
	}
	if same(node.ServerIP) {
		node.ServerIP, changed = to, true
	}
	for _, f := range []*sql.NullString{&node.ServerIPV4, &node.ServerIPV6} {
		if f.Valid && same(f.String) {
			*f, changed = sql.NullString{String: to, Valid: true}, true
		}
	}
	if extras := ParseNodeExtraIPs(node.ExtraIPs.String); len(extras) > 0 {
		out := make([]string, 0, len(extras))
		seen := map[string]bool{}
		hit := false
		for _, e := range extras {
			if same(e) {
				e, hit = to, true
			}
			if seen[strings.ToLower(e)] {
				continue
			}
			seen[strings.ToLower(e)] = true
			out = append(out, e)
		}
		if hit {
			raw, _ := json.Marshal(out)
			node.ExtraIPs = sql.NullString{String: string(raw), Valid: true}
			changed = true
		}
	}
	return node, changed
}
