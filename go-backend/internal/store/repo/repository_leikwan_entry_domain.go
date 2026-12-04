package repo

import (
	"errors"
	"time"

	"go-backend/internal/store/model"
)

// 利群固定入口域名 (plan 370): data access only; the handler's pass decides.

// LeiKwanEntryDomainWork: anything for the entry-name pass to look at (a
// grant, or a name that is not retired). Idle panels: two COUNT queries.
func (r *Repository) LeiKwanEntryDomainWork() (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("repository not initialized")
	}
	var n int64
	if err := r.db.Model(&model.LeiKwanGrant{}).Count(&n).Error; err != nil || n > 0 {
		return n > 0, err
	}
	if err := r.db.Model(&model.LeiKwanEntryDomain{}).Where("state <> ?", model.LeiKwanEntryDomainRetired).Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

// ListLeiKwanEntryDomains: every name that is not retired (retired too when
// asked), oldest first.
func (r *Repository) ListLeiKwanEntryDomains(withRetired bool) ([]model.LeiKwanEntryDomain, error) {
	var rows []model.LeiKwanEntryDomain
	q := r.db.Order("id")
	if !withRetired {
		q = q.Where("state <> ?", model.LeiKwanEntryDomainRetired)
	}
	err := q.Find(&rows).Error
	return rows, err
}

// LeiKwanEntryDomainOf: the user's current name (nil = none).
func (r *Repository) LeiKwanEntryDomainOf(userID int64) (*model.LeiKwanEntryDomain, error) {
	if r == nil || r.db == nil || userID <= 0 {
		return nil, nil
	}
	var rows []model.LeiKwanEntryDomain
	if err := r.db.Where("user_id = ? AND state <> ?", userID, model.LeiKwanEntryDomainRetired).Order("id desc").Limit(1).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// LeiKwanEntryDomainsOf: user id → current name (one query; users without a
// name are absent).
func (r *Repository) LeiKwanEntryDomainsOf(userIDs []int64) (map[int64]model.LeiKwanEntryDomain, error) {
	out := map[int64]model.LeiKwanEntryDomain{}
	if r == nil || r.db == nil || len(userIDs) == 0 {
		return out, nil
	}
	var rows []model.LeiKwanEntryDomain
	if err := r.db.Where("user_id IN ? AND state <> ?", userIDs, model.LeiKwanEntryDomainRetired).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.UserID] = row
	}
	return out, nil
}

// GetLeiKwanEntryDomain reads one name by id.
func (r *Repository) GetLeiKwanEntryDomain(id int64) (*model.LeiKwanEntryDomain, error) {
	var rows []model.LeiKwanEntryDomain
	if err := r.db.Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// CreateLeiKwanEntryDomain inserts a fresh name (the unique label index is
// the final guard against reuse).
func (r *Repository) CreateLeiKwanEntryDomain(row *model.LeiKwanEntryDomain) error {
	now := time.Now().UnixMilli()
	if row.CreatedTime == 0 {
		row.CreatedTime = now
	}
	row.UpdatedTime = now
	if row.State == "" {
		row.State = model.LeiKwanEntryDomainActive
	}
	if row.Status == "" {
		row.Status = "pending"
	}
	return r.db.Create(row).Error
}

// UpdateLeiKwanEntryDomain writes the given columns of one name.
func (r *Repository) UpdateLeiKwanEntryDomain(id int64, fields map[string]interface{}) error {
	fields["updated_time"] = time.Now().UnixMilli()
	return r.db.Model(&model.LeiKwanEntryDomain{}).Where("id = ?", id).Updates(fields).Error
}

// LeiKwanEntryDomainUsers: user id → (status, exp_time) of the given users;
// absent = deleted.
func (r *Repository) LeiKwanEntryDomainUsers(ids []int64) (map[int64]model.User, error) {
	out := map[int64]model.User{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []model.User
	if err := r.db.Select("id", "user", "role_id", "status", "exp_time").Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, u := range rows {
		out[u.ID] = u
	}
	return out, nil
}

// SetLeiKwanEntryDNSWait (plan 370) marks a grant's grace as held until the
// owner's entry name answers the new 主入口.
func (r *Repository) SetLeiKwanEntryDNSWait(userID int64, wait bool) error {
	v := 0
	if wait {
		v = 1
	}
	return r.db.Model(&model.LeiKwanGrant{}).Where("user_id = ?", userID).UpdateColumn("entry_dns_wait", v).Error
}

// ReleaseLeiKwanEntryDNSWait (plan 370): the owner's name now answers the
// grant's 主入口 (mainEntry; 0 = any) at `at` — the held grace starts its
// 3 min from then. True when a grant was released.
func (r *Repository) ReleaseLeiKwanEntryDNSWait(userID, mainEntry, at int64) (bool, error) {
	q := r.db.Model(&model.LeiKwanGrant{}).Where("user_id = ? AND entry_dns_wait = 1", userID)
	if mainEntry > 0 {
		q = q.Where("main_entry_node_id = ?", mainEntry)
	}
	res := q.UpdateColumns(map[string]interface{}{"entry_dns_wait": 0, "entry_changed_at": at})
	return res.RowsAffected > 0, res.Error
}

// LeiKwanEntryTarget: what a 利群 entry name may point at on one node.
type LeiKwanEntryTarget struct {
	ID          int64
	Name        string
	ServerIP    string
	ServerIPv4  string
	DDNSEnabled bool
	ProviderID  int64
	Main        UserSubdomainMain
	// NoDomain (plan 381): 「国内入口：不用域名」 — no name may point here.
	NoDomain bool
}

// LeiKwanEntryTargets: the given nodes' DDNS main record and addresses
// (absent = deleted). Two queries.
func (r *Repository) LeiKwanEntryTargets(nodeIDs []int64) (map[int64]LeiKwanEntryTarget, error) {
	out := map[int64]LeiKwanEntryTarget{}
	if len(nodeIDs) == 0 {
		return out, nil
	}
	var nodes []model.Node
	if err := r.db.Select("id", "name", "server_ip", "server_ip_v4", "ddns_enabled", "ddns_provider_id", "no_domain").Where("id IN ?", nodeIDs).Find(&nodes).Error; err != nil {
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
		out[n.ID] = LeiKwanEntryTarget{ID: n.ID, Name: n.Name, ServerIP: n.ServerIP, ServerIPv4: n.ServerIPV4.String,
			DDNSEnabled: n.DDNSEnabled, ProviderID: n.DDNSProviderID, Main: UserSubdomainMainOf(recs[n.ID], hasA), NoDomain: n.NoDomain}
	}
	return out, nil
}

// NodeIDsInGroup: the node ids of one node group.
func (r *Repository) NodeIDsInGroup(groupID int64) ([]int64, error) {
	var ids []int64
	err := r.db.Model(&model.Node{}).Where("group_id = ?", groupID).Order("id").Pluck("id", &ids).Error
	return ids, err
}
