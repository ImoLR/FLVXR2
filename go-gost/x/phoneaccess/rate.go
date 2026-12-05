package phoneaccess

import (
	"context"

	"golang.org/x/time/rate"
)

// rateChunk: writes are limited in pieces so one big write never needs a
// burst larger than the bucket.
const rateChunk = 16 << 10

// rateLimit is one user's 速率 on this node for phone streams, both
// directions (like the kernel class: ingress = upload, egress = download).
type rateLimit struct {
	bps  int64
	up   *rate.Limiter
	down *rate.Limiter
}

func newRateLimit(bps int64) *rateLimit {
	burst := int(bps / 5)
	if burst < 64<<10 {
		burst = 64 << 10
	}
	return &rateLimit{bps: bps, up: rate.NewLimiter(rate.Limit(bps), burst), down: rate.NewLimiter(rate.Limit(bps), burst)}
}

func wait(l *rate.Limiter, n int) {
	for n > 0 {
		k := n
		if k > l.Burst() {
			k = l.Burst()
		}
		_ = l.WaitN(context.Background(), k)
		n -= k
	}
}

func (r *rateLimit) waitUp(n int)   { wait(r.up, n) }
func (r *rateLimit) waitDown(n int) { wait(r.down, n) }
