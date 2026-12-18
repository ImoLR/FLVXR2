package repo

// Plan 419 round 3: 「线路状态」 of the Telegram Mini App — the caller's own
// forwards with their tunnel chain (entries, relay hops, exits), the
// forward's listening entries and the panel landing node it points at.
// Five small queries for any number of forwards (no N+1); nothing here is
// written or probed.

import (
	"errors"
	"strings"
)

// TGLineForward is one of the user's forwards.
type TGLineForward struct {
	ID             int64  `gorm:"column:id"`
	Name           string `gorm:"column:name"`
	TunnelID       int64  `gorm:"column:tunnel_id"`
	RemoteAddr     string `gorm:"column:remote_addr"`
	Status         int    `gorm:"column:status"`
	LandingNodeID  int64  `gorm:"column:landing_node_id"`
	ExternalNodeID int64  `gorm:"column:external_node_id"`
	Inx            int    `gorm:"column:inx"`
	TunnelType     int    `gorm:"column:tunnel_type"`
	TunnelStatus   int    `gorm:"column:tunnel_status"`
	// Plan 427: gost / nftables (the entry's own chain or kernel DNAT) —
	// which exit a rule uses comes from the chain only for gost.
	Mode string `gorm:"column:mode"`
}

// TGLineNode is a chain_tunnel row (TunnelID, ChainType 1 entry / 2 hop /
// 3 exit, Inx) or a forward_port entry (ForwardID) with its node's name and
// state (node.status 1 = online).
type TGLineNode struct {
	TunnelID  int64  `gorm:"column:tunnel_id"`
	ForwardID int64  `gorm:"column:forward_id"`
	ChainType string `gorm:"column:chain_type"`
	Inx       int64  `gorm:"column:inx"`
	NodeID    int64  `gorm:"column:node_id"`
	Name      string `gorm:"column:name"`
	Status    int    `gorm:"column:status"`
	IsRemote  int    `gorm:"column:is_remote"`
}

// TGLineLanding is a panel landing node a forward points at, with its
// server (NodeID > 0 = a native server running on that FLVX node).
type TGLineLanding struct {
	ID           int64  `gorm:"column:id"`
	UserID       int64  `gorm:"column:user_id"`
	Name         string `gorm:"column:name"`
	Status       string `gorm:"column:status"`
	ServerID     int64  `gorm:"column:server_id"`
	ServerName   string `gorm:"column:server_name"`
	ServerNodeID int64  `gorm:"column:server_node_id"`
	ServerSource string `gorm:"column:server_source"`
	ServerStatus string `gorm:"column:server_status"`
}

// TGLineChainUp is the user's own upstream of a chain rule (plan 108).
type TGLineChainUp struct {
	ForwardID int64  `gorm:"column:forward_id"`
	Host      string `gorm:"column:upstream_host"`
	Port      int    `gorm:"column:upstream_port"`
}

// TGLineData: everything 线路状态 reads from the database.
type TGLineData struct {
	Forwards []TGLineForward
	Chain    []TGLineNode // per tunnel, chain_type then inx then id
	Ports    []TGLineNode // per forward
	Landings map[int64]TGLineLanding
	ChainUps map[int64]TGLineChainUp
}

// TGLineRows reads the lines of one user (wg_path rules are left out: users
// never see them and they have no chain).
func (r *Repository) TGLineRows(userID int64) (TGLineData, error) {
	out := TGLineData{Landings: map[int64]TGLineLanding{}, ChainUps: map[int64]TGLineChainUp{}}
	if r == nil || r.db == nil {
		return out, errors.New("repository not initialized")
	}
	if err := r.db.Table("forward AS f").
		Select("f.id, f.name, f.tunnel_id, f.remote_addr, f.status, f.landing_node_id, f.external_node_id, f.inx, COALESCE(t.type, 0) AS tunnel_type, COALESCE(t.status, 0) AS tunnel_status, COALESCE(f.mode, '') AS mode").
		Joins("LEFT JOIN tunnel AS t ON t.id = f.tunnel_id").
		Where("f.user_id = ? AND (f.mode IS NULL OR f.mode <> ?)", userID, "wg_path").
		Order("f.inx ASC, f.id ASC").Scan(&out.Forwards).Error; err != nil {
		return out, err
	}
	if len(out.Forwards) == 0 {
		return out, nil
	}
	fids := make([]int64, 0, len(out.Forwards))
	tids := make([]int64, 0, len(out.Forwards))
	lids := make([]int64, 0, len(out.Forwards))
	seenT := map[int64]bool{}
	for _, f := range out.Forwards {
		fids = append(fids, f.ID)
		if !seenT[f.TunnelID] {
			seenT[f.TunnelID] = true
			tids = append(tids, f.TunnelID)
		}
		if f.LandingNodeID > 0 {
			lids = append(lids, f.LandingNodeID)
		}
	}
	if err := r.db.Table("chain_tunnel AS ct").
		Select("ct.tunnel_id, ct.chain_type, COALESCE(ct.inx, 0) AS inx, ct.node_id, COALESCE(n.name, '') AS name, COALESCE(n.status, 0) AS status, COALESCE(n.is_remote, 0) AS is_remote").
		Joins("LEFT JOIN node AS n ON n.id = ct.node_id").
		Where("ct.tunnel_id IN ?", tids).
		Order("ct.tunnel_id ASC, ct.chain_type ASC, ct.inx ASC, ct.id ASC").Scan(&out.Chain).Error; err != nil {
		return out, err
	}
	if err := r.db.Table("forward_port AS fp").
		Select("fp.forward_id, fp.node_id, COALESCE(n.name, '') AS name, COALESCE(n.status, 0) AS status, COALESCE(n.is_remote, 0) AS is_remote").
		Joins("LEFT JOIN node AS n ON n.id = fp.node_id").
		Where("fp.forward_id IN ?", fids).
		Order("fp.forward_id ASC, fp.id ASC").Scan(&out.Ports).Error; err != nil {
		return out, err
	}
	if len(lids) > 0 {
		var ls []TGLineLanding
		if err := r.db.Table("landing_node AS ln").
			Select("ln.id, ln.user_id, ln.name, ln.status, ls.id AS server_id, ls.name AS server_name, COALESCE(ls.node_id, 0) AS server_node_id, ls.source AS server_source, ls.status AS server_status").
			Joins("JOIN landing_server AS ls ON ls.id = ln.landing_server_id").
			Where("ln.id IN ?", lids).Scan(&ls).Error; err != nil {
			return out, err
		}
		for _, l := range ls {
			out.Landings[l.ID] = l
		}
	}
	var ups []TGLineChainUp
	if err := r.db.Table("forward_chain").Select("forward_id, upstream_host, upstream_port").
		Where("forward_id IN ?", fids).Scan(&ups).Error; err != nil {
		return out, err
	}
	for _, u := range ups {
		if strings.TrimSpace(u.Host) != "" && u.Port > 0 {
			out.ChainUps[u.ForwardID] = u
		}
	}
	return out, nil
}
