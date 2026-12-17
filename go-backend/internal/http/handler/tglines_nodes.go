package handler

// Plan 419 round 4b: 「我的节点」 on the Telegram 「线路状态」 page — every
// landing node of the caller (an admin: his own), one compact row each:
// state + one plain reason from what the panel already knows (server online,
// the shared Core, the node's own state), 「仅中转」 (plan 149 「禁止大陆
// 直连」 covers it), usage from the 落地 monitor (client connections, online
// IPs, rate) and 本期流量 as 我的状态 shows it. The panel cannot test the
// user → node hop, so nothing is probed; the servers join the 服务器 cards.

import (
	"strings"

	"go-backend/internal/store/repo"
)

// tgProtocolLabel: the protocol chip (short names; 「VLESS Reality Vision」
// → 「VLESS Reality」).
func tgProtocolLabel(p string) string {
	return strings.TrimSuffix(repo.LandingProtocolName(p), " Vision")
}

// tgNodeStatus: one node's state and its one plain reason ("" = 正常). The
// node's own stop first (deleting / 停用 / quota / 到期 — the user's or the
// admin's doing), then its server (停用 / offline / the shared Core / sync),
// then the node's sync.
func tgNodeStatus(view landingMonitorServerView, seen bool, n landingMonitorNodeView) (string, string) {
	switch {
	case n.DeletePending:
		return tgPaused, "删除中"
	case n.Status == "disabled":
		return tgPaused, "已停用"
	case n.Status == "paused_quota":
		return tgDown, "流量用完"
	case n.Status == "paused_server_quota":
		return tgDown, "服务器额度用完"
	case n.Status == "paused_expired":
		return tgDown, "已到期"
	case !seen:
		return tgUnknown, "状态未知"
	case view.Status != "active":
		return tgPaused, "服务器已停用"
	case !view.Online:
		if view.Source == "shared" {
			switch {
			case view.CoreState != "" && view.CoreState != "running":
				return tgDown, "核心异常"
			case view.SyncError != "":
				return tgDown, "同步失败"
			}
		}
		return tgDown, "服务器离线"
	case n.Status == "error":
		if n.SyncError != "" {
			return tgDown, "同步失败"
		}
		return tgDown, "节点异常"
	case n.Status == "pending":
		return tgWarn, "同步中"
	case n.Status == "active":
		return tgOK, ""
	}
	return tgUnknown, "状态未知"
}

// tgMyNodes builds the rows (c.own is non-empty). Reads: the 仅中转 rules
// (TGNodesRelayOnly: 2 small queries, +1 when a 路由方案 is in use); the
// rest is the snapshot / memory the context already holds.
func (h *Handler) tgMyNodes(c *tgLinesCtx) ([]tgMyNode, error) {
	ids := make([]int64, 0, len(c.own))
	profiles := map[int64]int64{}
	for _, n := range c.own {
		ids = append(ids, n.ID)
		profiles[n.LandingServerID] = c.lservers[n.LandingServerID].RouteProfileID
	}
	relay, err := h.repo.TGNodesRelayOnly(ids, profiles)
	if err != nil {
		return nil, err
	}
	out := make([]tgMyNode, 0, len(c.own))
	for _, n := range c.own {
		nv, ok := c.lnodes[n.ID]
		if !ok {
			continue
		}
		s := c.lservers[n.LandingServerID]
		view, seen := c.landing[s.ID]
		row := tgMyNode{ID: n.ID, Name: n.Name, Protocol: tgProtocolLabel(n.Protocol), RelayOnly: relay[n.ID],
			Used: nv.BilledBytes, Limit: nv.TrafficLimitBytes}
		row.Server = c.landingServer(repo.TGLineLanding{ServerID: s.ID, ServerName: s.Name, ServerNodeID: s.NodeID, ServerSource: s.Source, ServerStatus: s.Status})
		row.Status, row.Reason = tgNodeStatus(view, seen, nv)
		// Usage only while the server is online (older numbers would lie).
		if seen && view.Online && !nv.DeletePending {
			if nv.InboundKnown {
				conns := nv.InboundConnections
				row.Conns = &conns
			}
			row.OnlineIPs = nv.OnlineIPs
			if nv.UpRate != nil || nv.DownRate != nil {
				sum := 0.0
				if nv.UpRate != nil {
					sum += *nv.UpRate
				}
				if nv.DownRate != nil {
					sum += *nv.DownRate
				}
				row.Rate = f64(sum)
			}
			row.InUse = (row.Conns != nil && *row.Conns > 0) || (row.OnlineIPs != nil && *row.OnlineIPs > 0) || (row.Rate != nil && *row.Rate > 0)
		}
		out = append(out, row)
	}
	return out, nil
}
