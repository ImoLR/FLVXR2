package handler

import (
	"log"
	"sort"
	"sync"
	"time"

	"go-backend/internal/store/model"
)

// Plan 357: the follow-up enforcement of agent flow uploads (landing policy
// reconcile, user quota / peer share / forward traffic limit / flow policy
// pauses) runs on ONE goroutine fed by a merging queue.
//
// Before, /flow/upload started one goroutine per upload that waited on
// flowEnforceMu while holding its whole flow batch. When one enforcement pass
// took longer than the gap between uploads (a slow node answering pause
// commands), the waiting goroutines and their batches piled up without bound
// (prod fork.192: 1 500 goroutines after 10 min, ~3 GB after 38 h).
//
// Now pending uploads collapse into one work item: the landing reconcile is
// global (one run covers every upload) and the per-entity checks re-read the
// database, so the union of the ids is all that has to be kept. The queue holds
// at most one pending item and one goroutine runs it.

// flowEnforceWork is the enforcement owed by one or more flow uploads.
type flowEnforceWork struct {
	reconcile     bool // run the landing policy reconcile
	leiKwanBlocks bool // run the 利群 block reconcile afterwards (plan 276)

	// quotaUsers: users whose daily/monthly quota was over the limit (and not
	// yet disabled) after one of the uploads; re-read when the work runs.
	quotaUsers []int64
	quotaViews map[int64]*model.UserQuotaView
	shares     []int64
	forwards   []int64
	policies   []flowPolicyCheck

	seenShares   map[int64]struct{}
	seenForwards map[int64]struct{}
	seenPolicies map[flowPolicyCheck]struct{}

	uploads int // uploads merged into this item
}

// newFlowEnforceWork keeps only the ids of a batch's follow-up checks (not the
// batch itself, whose counter maps are no longer needed after the commit).
func newFlowEnforceWork(b *flowIngestBatch, quotas map[int64]*model.UserQuotaView, reconcile bool) *flowEnforceWork {
	w := &flowEnforceWork{
		reconcile:    reconcile,
		quotaViews:   map[int64]*model.UserQuotaView{},
		seenShares:   map[int64]struct{}{},
		seenForwards: map[int64]struct{}{},
		seenPolicies: map[flowPolicyCheck]struct{}{},
		uploads:      1,
	}
	userIDs := make([]int64, 0, len(quotas))
	for userID := range quotas {
		userIDs = append(userIDs, userID)
	}
	sort.Slice(userIDs, func(i, j int) bool { return userIDs[i] < userIDs[j] })
	for _, userID := range userIDs {
		w.addQuota(userID, quotas[userID])
	}
	if b != nil {
		for _, id := range b.shareChecks {
			w.addShare(id)
		}
		for _, id := range b.forwardChecks {
			w.addForward(id)
		}
		for _, check := range b.policyChecks {
			w.addPolicy(check)
		}
	}
	return w
}

// addQuota remembers a user whose quota view needs enforcement. Views that
// enforceUserQuotaIfNeeded would ignore (not exceeded, already disabled) are
// dropped right away.
func (w *flowEnforceWork) addQuota(userID int64, view *model.UserQuotaView) {
	if userID <= 0 || view == nil || view.DisabledByQuota == 1 || !isUserQuotaExceeded(view) {
		return
	}
	if _, ok := w.quotaViews[userID]; !ok {
		w.quotaUsers = append(w.quotaUsers, userID)
	}
	w.quotaViews[userID] = view
}

func (w *flowEnforceWork) addShare(id int64) {
	if _, ok := w.seenShares[id]; ok {
		return
	}
	w.seenShares[id] = struct{}{}
	w.shares = append(w.shares, id)
}

func (w *flowEnforceWork) addForward(id int64) {
	if _, ok := w.seenForwards[id]; ok {
		return
	}
	w.seenForwards[id] = struct{}{}
	w.forwards = append(w.forwards, id)
}

func (w *flowEnforceWork) addPolicy(check flowPolicyCheck) {
	if _, ok := w.seenPolicies[check]; ok {
		return
	}
	w.seenPolicies[check] = struct{}{}
	w.policies = append(w.policies, check)
}

// merge adds o's checks to w (o is the newer upload).
func (w *flowEnforceWork) merge(o *flowEnforceWork) {
	if o == nil {
		return
	}
	w.reconcile = w.reconcile || o.reconcile
	w.leiKwanBlocks = w.leiKwanBlocks || o.leiKwanBlocks
	for _, userID := range o.quotaUsers {
		w.addQuota(userID, o.quotaViews[userID])
	}
	for _, id := range o.shares {
		w.addShare(id)
	}
	for _, id := range o.forwards {
		w.addForward(id)
	}
	for _, check := range o.policies {
		w.addPolicy(check)
	}
	w.uploads += o.uploads
}

// runFlowEnforceWork runs one work item now, on the caller's goroutine.
func (h *Handler) runFlowEnforceWork(w *flowEnforceWork) {
	if h == nil || w == nil {
		return
	}
	func() {
		// Uploads of several nodes may finish together; checks of the same
		// forward or user must not pause and reset it twice.
		h.flowEnforceMu.Lock()
		defer h.flowEnforceMu.Unlock()
		if w.reconcile {
			h.reconcileLandingPolicy(time.Now())
		}
		h.enforceFlowWork(w)
	}()
	if w.leiKwanBlocks {
		h.leiKwanReconcileBlocks()
	}
}

// enforceFlowWork runs the per-entity checks; the caller holds flowEnforceMu.
func (h *Handler) enforceFlowWork(w *flowEnforceWork) {
	if h == nil || h.repo == nil || w == nil {
		return
	}
	for _, userID := range w.quotaUsers {
		view := w.quotaViews[userID]
		// The state may have moved on since the upload (window roll, reset,
		// another pause): decide on the current view.
		if fresh, err := h.repo.GetUserQuotaView(userID, time.Now()); err == nil {
			view = fresh
		}
		h.enforceUserQuotaIfNeeded(userID, view)
	}
	for _, shareID := range w.shares {
		share, err := h.repo.GetPeerShare(shareID)
		if err != nil || share == nil || !isPeerShareFlowExceeded(share) {
			continue
		}
		h.enforcePeerShareFlowLimit(share.ID)
	}
	for _, forwardID := range w.forwards {
		h.enforceForwardTrafficLimit(forwardID)
	}
	for _, check := range w.policies {
		h.enforceFlowPolicies(check.userID, check.userTunnelID)
	}
}

// flowEnforceQueue: at most one pending (merged) item and one runner.
type flowEnforceQueue struct {
	mu      sync.Mutex
	pending *flowEnforceWork
	running bool

	queued uint64 // work items handed in
	runs   uint64 // items run (after merging)
}

// queueFlowEnforce hands w to the runner and returns at once. The runner is
// started when none is running; otherwise w is merged into the pending item.
func (h *Handler) queueFlowEnforce(w *flowEnforceWork) {
	if h == nil || w == nil {
		return
	}
	q := &h.flowEnforceQ
	q.mu.Lock()
	q.queued++
	if q.pending == nil {
		q.pending = w
	} else {
		q.pending.merge(w)
	}
	if q.running {
		q.mu.Unlock()
		return
	}
	q.running = true
	h.flowEnforceWG.Add(1)
	q.mu.Unlock()
	go h.drainFlowEnforce()
}

// flowEnforceMinGap spaces back-to-back runs of one runner: uploads arriving
// meanwhile merge into the next run (one landing reconcile ≈ 15 ms on prod data;
// ~7 uploads/s would otherwise run it ~7 times a second).
var flowEnforceMinGap = time.Second

func (h *Handler) drainFlowEnforce() {
	defer h.flowEnforceWG.Done()
	q := &h.flowEnforceQ
	var lastStart time.Time
	for {
		q.mu.Lock()
		if q.pending == nil {
			q.running = false
			q.mu.Unlock()
			return
		}
		q.mu.Unlock()
		if !lastStart.IsZero() {
			if wait := flowEnforceMinGap - time.Since(lastStart); wait > 0 {
				time.Sleep(wait)
			}
		}
		// Only this runner takes the pending item, so it is still there.
		q.mu.Lock()
		w := q.pending
		q.pending = nil
		q.runs++
		q.mu.Unlock()
		lastStart = time.Now()
		h.runFlowEnforceRecovered(w)
	}
}

func (h *Handler) runFlowEnforceRecovered(w *flowEnforceWork) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("flow enforcement panicked (uploads=%d): %v", w.uploads, rec)
		}
	}()
	h.runFlowEnforceWork(w)
}

// flowEnforceStats returns (items handed in, items run, runner active, uploads pending).
func (h *Handler) flowEnforceStats() (queued, runs uint64, running bool, pending int) {
	q := &h.flowEnforceQ
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.pending != nil {
		pending = q.pending.uploads
	}
	return q.queued, q.runs, q.running, pending
}
