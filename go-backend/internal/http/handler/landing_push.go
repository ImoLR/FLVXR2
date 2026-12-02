package handler

import (
	"fmt"
	"log"
	"time"
)

// Plan 357: landing policy pause/resume pushes per forward.
//
// repo.ReconcileLandingPolicy lists every blocked landing-auto-paused forward on
// every pass, and the reconcile runs after every flow upload. Pushing
// PauseService for all of them each time cost node round trips per upload and
// kept the enforcement queue from ever draining. Now a pause is pushed when a
// forward is paused this pass, once per process for a forward paused earlier
// (panel restart; the agent reconnect re-pause of plan 236 covers agents), and
// after a failed push only when its backoff has passed. A resume that fails on
// the node side (landing check, service sync) backs off the same way.
// Failure log lines are rate-limited per forward.

const (
	landingPauseRetryMin  = 5 * time.Minute
	landingPauseRetryMax  = 30 * time.Minute
	landingResumeRetryMin = time.Minute
	landingResumeRetryMax = 10 * time.Minute
	landingPushLogEvery   = time.Hour
)

type landingPushState struct {
	ok       bool      // last push succeeded
	failures int       // consecutive failed pushes
	next     time.Time // earliest retry after a failure
	logged   time.Time // last failure log line
	unlogged int       // failures since that line
}

// landingPushTracker is only used inside reconcileLandingPolicy (landingPolicyMu).
type landingPushTracker struct {
	pause  map[int64]*landingPushState
	resume map[int64]*landingPushState
}

// retain drops forwards that are no longer paused / waiting for a resume, so
// a later pause of the same forward starts fresh.
func (t *landingPushTracker) retain(pauseIDs, resumeIDs []int64) {
	keep := func(m map[int64]*landingPushState, ids []int64) {
		if len(m) == 0 {
			return
		}
		set := make(map[int64]struct{}, len(ids))
		for _, id := range ids {
			set[id] = struct{}{}
		}
		for id := range m {
			if _, ok := set[id]; !ok {
				delete(m, id)
			}
		}
	}
	keep(t.pause, pauseIDs)
	keep(t.resume, resumeIDs)
}

// pauseDue: a forward without a successful push from this process is due,
// unless a failed push is still backing off.
func (t *landingPushTracker) pauseDue(id int64, now time.Time) bool {
	return pushDue(t.pause[id], now)
}

func (t *landingPushTracker) resumeDue(id int64, now time.Time) bool {
	return pushDue(t.resume[id], now)
}

func pushDue(st *landingPushState, now time.Time) bool {
	if st == nil {
		return true
	}
	if st.ok {
		return false
	}
	return !now.Before(st.next)
}

// pauseResult records a pause push; it returns the log line to print ("" = none).
func (t *landingPushTracker) pauseResult(id int64, err error, now time.Time) string {
	if t.pause == nil {
		t.pause = map[int64]*landingPushState{}
	}
	return recordPush(t.pause, id, err, now, landingPauseRetryMin, landingPauseRetryMax, "pause")
}

// resumeResult records a failed resume (err != nil) or forgets the forward (nil).
func (t *landingPushTracker) resumeResult(id int64, err error, now time.Time) string {
	if t.resume == nil {
		t.resume = map[int64]*landingPushState{}
	}
	if err == nil {
		st := t.resume[id]
		delete(t.resume, id)
		if st != nil && st.failures > 0 {
			return fmt.Sprintf("landing policy resume forward=%d ok after %d failed attempts", id, st.failures)
		}
		return ""
	}
	return recordPush(t.resume, id, err, now, landingResumeRetryMin, landingResumeRetryMax, "resume")
}

func recordPush(m map[int64]*landingPushState, id int64, err error, now time.Time, retryMin, retryMax time.Duration, kind string) string {
	st := m[id]
	if st == nil {
		st = &landingPushState{}
		m[id] = st
	}
	if err == nil {
		line := ""
		if st.failures > 0 {
			line = fmt.Sprintf("landing policy %s forward=%d ok after %d failed attempts", kind, id, st.failures)
		}
		*st = landingPushState{ok: true}
		return line
	}
	st.ok = false
	st.failures++
	delay := retryMin
	for i := 1; i < st.failures && delay < retryMax; i++ {
		delay *= 2
	}
	if delay > retryMax {
		delay = retryMax
	}
	st.next = now.Add(delay)
	st.unlogged++
	if !st.logged.IsZero() && now.Sub(st.logged) < landingPushLogEvery {
		return ""
	}
	line := fmt.Sprintf("landing policy %s forward=%d failed (%d× since last line, retry in %s): %v", kind, id, st.unlogged, delay, err)
	st.logged = now
	st.unlogged = 0
	return line
}

func logLandingPush(line string) {
	if line != "" {
		log.Print(line)
	}
}
