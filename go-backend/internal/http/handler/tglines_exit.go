package handler

// Plan 427: the last link of a 线路状态 line (出口 → 落地) from numbers the
// panel ALREADY has. The path-latency book only holds node → node edges
// inside tunnels, so 出口 → 落地 was always 「—」 and the header never had a
// total. The same 60 s round also measures every exit → rule target of the
// 「规则最优」 tunnels (exit layer = 最优 with ≥ 2 exits, switch on; plan 180)
// and keeps the answers per tunnel in memory (ruleBestView.Dests, published
// by storeViews for the rule list's 「含落地」 ms). This file only READS that:
// no probe, no change to the round's pairs / caps / retry schedule, no DB.
//
//   - the exit the rule uses now = the rule list's own walk (walkRulePick:
//     the rule-level decision, the tunnel decision for an old agent) from the
//     rule's entries; its exit → target ms is the link;
//   - no applied walk (waiting / owner offline / nftables) or no number for
//     that exit → the best number among the line's exits;
//   - data older than pathLatencyMaxAge, a target not probed (single exit,
//     switch off, over the probe cap) → unknown 「—」, as before;
//   - target unreachable from every exit (the rule-best dead state, nothing
//     answered since) → down: 「落地 … 连不上」.

import (
	"math"
	"strings"
	"time"

	"go-backend/internal/store/repo"
)

// viewsOf: the latest round's rule-best views of these tunnels (memory only,
// one lock, nothing copied). A view is replaced, never changed, once a round
// published it (storeViews swaps the whole map), so the pointers are safe to
// read after the lock — the rule list reads them the same way (view()).
func (m *ruleBestManager) viewsOf(tunnelIDs []int64) map[int64]*ruleBestView {
	if m == nil || len(tunnelIDs) == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var out map[int64]*ruleBestView
	for _, id := range tunnelIDs {
		v := m.views[id]
		if v == nil || len(v.Dests) == 0 {
			continue
		}
		if out == nil {
			out = make(map[int64]*ruleBestView, len(tunnelIDs))
		}
		out[id] = v
	}
	return out
}

// tgRuleBest: what one /tg/lines answer reads of the rule-best data — the
// views of the user's type-2 tunnels that measured targets, and the rule
// list's walk (owner facts cached for the answer).
type tgRuleBest struct {
	views map[int64]*ruleBestView
	walk  func(tunnelID int64, view *ruleBestView, entryID int64, dest string) rulePickItem
}

func (h *Handler) tgRuleBestOf(forwards []repo.TGLineForward) tgRuleBest {
	if h == nil || h.ruleBest == nil || len(forwards) == 0 {
		return tgRuleBest{}
	}
	ids := make([]int64, 0, len(forwards))
	seen := make(map[int64]bool, len(forwards))
	for _, f := range forwards {
		if f.TunnelType == 2 && !seen[f.TunnelID] {
			seen[f.TunnelID] = true
			ids = append(ids, f.TunnelID)
		}
	}
	views := h.ruleBest.viewsOf(ids)
	if len(views) == 0 {
		return tgRuleBest{}
	}
	owner := h.rulePickOwners()
	return tgRuleBest{views: views, walk: func(tunnelID int64, view *ruleBestView, entryID int64, dest string) rulePickItem {
		return h.walkRulePick(tunnelID, view, entryID, dest, owner, true)
	}}
}

// exitTargetLink: the line's 出口 → 落地 link from the rule-best numbers;
// ok = false when they say nothing about it (the caller keeps its old
// source). entries = the rule's own entries (forward_port, else the
// tunnel's).
func (c *tgLinesCtx) exitTargetLink(f repo.TGLineForward, entries []int64) (tgLineLink, bool) {
	view := c.rb.views[f.TunnelID]
	if view == nil || f.TunnelType != 2 || view.UpdatedAt <= 0 || c.now.Sub(time.UnixMilli(view.UpdatedAt)) > pathLatencyMaxAge {
		return tgLineLink{}, false
	}
	gost := false
	switch strings.ToLower(strings.TrimSpace(f.Mode)) {
	case "", "gost":
		gost = true // nftables: kernel DNAT, the chain's pick does not apply
	}
	var walkFrom []int64
	if gost && c.rb.walk != nil && len(view.Groups) > 0 {
		for _, id := range entries {
			for _, row := range view.Groups[0] {
				if row.NodeID == id {
					walkFrom = append(walkFrom, id)
					break
				}
			}
		}
	}
	best := math.Inf(1)
	known, dead := 0, 0
	for _, raw := range splitRemoteTargets(f.RemoteAddr) {
		key := normalizeDestKey(raw)
		vd, ok := view.Dests[key]
		if key == "" || !ok {
			continue
		}
		known++
		if len(vd.Exit) == 0 {
			if vd.Dead {
				dead++
			}
			continue
		}
		ms, used := math.Inf(1), false
		if len(vd.Exit) > 1 { // one number = that one anyway
			for _, entry := range walkFrom {
				it := c.rb.walk(f.TunnelID, view, entry, key)
				if it.Status != bestPathStatusApplied || it.exit <= 0 {
					continue
				}
				if v, ok := vd.Exit[it.exit]; ok && v < ms {
					ms, used = v, true
				}
			}
		}
		if !used {
			for _, v := range vd.Exit {
				if v < ms {
					ms = v
				}
			}
		}
		if ms < best {
			best = ms
		}
	}
	switch {
	case !math.IsInf(best, 1):
		if best >= tgLinkSlowMs {
			return tgLineLink{Status: tgWarn, MS: f64(best)}, true
		}
		return tgLineLink{Status: tgOK, MS: f64(best)}, true
	case known > 0 && dead == known:
		return tgLineLink{Status: tgDown}, true
	}
	return tgLineLink{}, false
}
