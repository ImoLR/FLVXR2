package repo

import (
	"time"

	"go-backend/internal/store/model"
)

// HandshakeTotal is the billed Reality handshake part (plan 422) of a total
// that already includes it (shown in the ⓘ 「其中 Reality 握手」).
type HandshakeTotal struct {
	In  int64 `json:"in"`
	Out int64 `json:"out"`
}

// UserHandshakeTotals returns, per user (id → flow reset day), the billed
// Reality handshake of the user's landing nodes in the user's current period:
// the part of the user's 已用流量 that is handshake. One grouped query over
// the nodes that have any; users without handshake bytes are absent.
func (r *Repository) UserHandshakeTotals(resetDays map[int64]int64, now time.Time) (map[int64]HandshakeTotal, error) {
	out := map[int64]HandshakeTotal{}
	if r == nil || r.db == nil || len(resetDays) == 0 {
		return out, nil
	}
	var rows []struct {
		UserID    int64
		PeriodKey int64
		HsIn      int64
		HsOut     int64
	}
	q := r.db.Model(&model.LandingNode{}).
		Select("user_id, period_key, CAST(SUM(handshake_billed_in) AS BIGINT) AS hs_in, CAST(SUM(handshake_billed_out) AS BIGINT) AS hs_out").
		Where("handshake_billed_in > 0 OR handshake_billed_out > 0")
	if len(resetDays) <= 500 {
		ids := make([]int64, 0, len(resetDays))
		for id := range resetDays {
			ids = append(ids, id)
		}
		q = q.Where("user_id IN ?", ids)
	}
	if err := q.Group("user_id, period_key").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		reset, ok := resetDays[row.UserID]
		if !ok || row.PeriodKey != LandingPeriodKey(reset, now) {
			continue
		}
		t := out[row.UserID]
		t.In += row.HsIn
		t.Out += row.HsOut
		out[row.UserID] = t
	}
	return out, nil
}

// CapHandshake keeps a handshake part within the total it belongs to (an
// admin flow reset, a deleted node or a rounding never shows more handshake
// than the total).
func CapHandshake(t HandshakeTotal, totalIn, totalOut int64) HandshakeTotal {
	return HandshakeTotal{In: max(0, min(t.In, totalIn)), Out: max(0, min(t.Out, totalOut))}
}
