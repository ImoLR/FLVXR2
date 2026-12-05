package handler

// Plan 395 (user 12-05 「还是要显示上」): the 利群汇聚 预热 chip shows how many
// ms the pool saves, like the FLVX tunnel / rule tag (plans 244 / 249 / 285):
// 「预热 −24 ms ▾」, tap → 预热条数 · 命中 · 现连 → 预热 (1 h).
//
// Source: the shown entry's latest host report (stored on every ingest, read
// by the rule list like plan 310) — agents with state.warmMs ≥ 1 put the
// -warmms front's per-forward window there (forwards[].warm). No new write,
// dial or agent call. Older agent / front, stale report, offline entry → no
// warmState → the page keeps today's 「预热 N」 chip.
//
// Definition (plan doc 395): 现连 (cold) = median of the LeiKwan client's own
// latest_tcp readings (one per TCP selection) in the hour — the front's pool
// dials a loopback port, so its own dial time shows nothing of the setup to
// the relay; warm extra = (take + lost time of dead pooled streams + 现连 per
// dead one, the redial) / warm streams; saved = 现连 − warm extra; 命中 =
// warm / (warm + miss). ≥ 10 warm streams and ≥ 3 现连 readings, else
// 「预热中 · 数据不足」. The App's 手机本地 rows compute the same view from
// getState (vite-frontend pages/leikwan/panel/warm-ms.ts — keep both in step).

import (
	"math"
	"time"
)

const lkWarmMinCold = 3

// lkAgentWarmMs mirrors the agent's LKWarmMs (= the front's file per forward).
type lkAgentWarmMs struct {
	Size    int     `json:"size"`
	WarmN   int64   `json:"warmN"`
	MissN   int64   `json:"missN"`
	DeadN   int64   `json:"deadN"`
	TakeMs  float64 `json:"takeMs"`
	LostMs  float64 `json:"lostMs"`
	ColdN   int     `json:"coldN"`
	ColdMs  float64 `json:"coldMs"`
	WindowS int     `json:"windowS"`
}

// lkWarmHop: the one measured hop (入口机 → 利群专线), the shape of the FLVX
// tag's hop rows plus lk (现连 → 预热 wording) and 预热条数.
type lkWarmHop struct {
	From     string   `json:"from"`
	To       string   `json:"to"`
	WarmN    int64    `json:"warmN"`
	HitPct   int      `json:"hitPct"`
	ColdMs   float64  `json:"coldMs"`
	ExtraMs  float64  `json:"extraMs"`
	SavedMs  *float64 `json:"savedMs,omitempty"`
	DeadN    int64    `json:"deadN,omitempty"`
	Enough   bool     `json:"enough"`
	Streams  int64    `json:"streams"`
	ColdN    int      `json:"coldN"`
	Lk       bool     `json:"lk"`
	PoolSize int      `json:"poolSize,omitempty"`
}

// lkWarmView is rule["warmState"]: the FLVX WarmPoolState (kind "leikwan")
// plus poolSize (预热条数, the panel's value), hostSize (the front's pool now)
// and note (why 预热中 · 数据不足 when it is the 现连 readings).
type lkWarmView struct {
	Status    string      `json:"status"` // faster | slower | warming
	SavedMs   float64     `json:"savedMs"`
	Reason    string      `json:"reason,omitempty"`
	HitPct    int         `json:"hitPct"`
	ColdMs    float64     `json:"coldMs"`
	ExtraMs   float64     `json:"extraMs"`
	WarmN     int64       `json:"warmN"`
	Kind      string      `json:"kind"`
	Hops      []lkWarmHop `json:"hops"`
	WindowMin int         `json:"windowMin"`
	Streams   int64       `json:"streams"`
	MinWarm   int         `json:"minWarm"`
	ColdN     int         `json:"coldN"`
	MinCold   int         `json:"minCold"`
	PoolSize  int         `json:"poolSize"`
	HostSize  int         `json:"hostSize"`
	Note      string      `json:"note,omitempty"`
}

// lkWarmViewOf turns one forward's window into the tag view; nil when there
// is none or the front has no pool for it now.
func lkWarmViewOf(w *lkAgentWarmMs, poolSize int, from, to string) *lkWarmView {
	if w == nil || w.Size <= 0 || w.WarmN < 0 || w.MissN < 0 {
		return nil
	}
	v := &lkWarmView{Kind: "leikwan", MinWarm: warmMinWarmStreams, MinCold: lkWarmMinCold, PoolSize: poolSize, HostSize: w.Size,
		WarmN: w.WarmN, ColdN: w.ColdN, Streams: w.WarmN + w.MissN, WindowMin: 60}
	if w.WindowS >= 60 {
		v.WindowMin = w.WindowS / 60
	}
	if v.Streams > 0 {
		v.HitPct = int(math.Round(float64(w.WarmN) * 100 / float64(v.Streams)))
	}
	if w.ColdN > 0 {
		v.ColdMs = round1(w.ColdMs)
	}
	if w.WarmN > 0 {
		dead := w.DeadN
		if dead > w.WarmN {
			dead = w.WarmN
		}
		v.ExtraMs = round1((w.TakeMs + w.LostMs + float64(dead)*v.ColdMs) / float64(w.WarmN))
	}
	hop := lkWarmHop{From: from, To: to, WarmN: w.WarmN, HitPct: v.HitPct, ColdMs: v.ColdMs, ExtraMs: v.ExtraMs, DeadN: w.DeadN,
		Streams: v.Streams, ColdN: w.ColdN, Lk: true, PoolSize: poolSize}
	enough := w.WarmN >= warmMinWarmStreams && w.ColdN >= lkWarmMinCold
	switch {
	case enough:
		saved := round1(v.ColdMs - v.ExtraMs)
		v.SavedMs, hop.SavedMs, hop.Enough = saved, &saved, true
		if saved >= 0 {
			v.Status = "faster"
		} else {
			v.Status = "slower"
			if float64(w.DeadN)/float64(w.WarmN) >= warmDeadReasonRatio {
				v.Reason = "预热连接常被对方断开"
			}
		}
	default:
		v.Status = "warming"
		if w.WarmN >= warmMinWarmStreams {
			v.Note = "现连读数不足"
		}
	}
	v.Hops = []lkWarmHop{hop}
	return v
}

// lkRuleWarmState: rule["warmState"] of an admin row — the shown entry's
// latest report when it is fresh and from an agent that passes the stats on.
func lkRuleWarmState(e *leiKwanEntryNode, hr *lkHostRtt, forwardID int64, poolSize int, lineName string, now time.Time) *lkWarmView {
	if e == nil || !e.Online || hr == nil || hr.warmMs < 1 || poolSize <= 0 || forwardID <= 0 ||
		now.Sub(time.UnixMilli(hr.reportedAt)) > hr.fresh {
		return nil
	}
	f := hr.forwards[forwardID]
	if f == nil {
		return nil
	}
	return lkWarmViewOf(f.Warm, poolSize, e.Name, lineName)
}
