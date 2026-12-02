package handler

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/ws"
)

// pauseRecorder is a fake node sender that counts PauseService pushes per
// forward (one push = its "_tcp" service command) and every command type.
type pauseRecorder struct {
	mu     sync.Mutex
	pushes map[string]int // forward id prefix ("20") -> PauseService _tcp commands
	types  map[string]int
	fail   bool          // PauseService answers an error (node offline)
	gate   chan struct{} // when set, PauseService waits until it is closed
}

func newPauseRecorder() *pauseRecorder {
	return &pauseRecorder{pushes: map[string]int{}, types: map[string]int{}}
}

func (p *pauseRecorder) send(_ int64, cmd string, data interface{}, _ time.Duration) (ws.CommandResult, error) {
	p.mu.Lock()
	p.types[cmd]++
	gate, fail := p.gate, p.fail
	if cmd == "PauseService" {
		if m, ok := data.(map[string]interface{}); ok {
			if names, ok := m["services"].([]string); ok && len(names) == 1 && strings.HasSuffix(names[0], "_tcp") {
				p.pushes[strings.SplitN(names[0], "_", 2)[0]]++
			}
		}
	}
	p.mu.Unlock()
	if cmd == "PauseService" {
		if gate != nil {
			<-gate
		}
		if fail {
			return ws.CommandResult{}, errors.New("节点不在线")
		}
	}
	return ws.CommandResult{}, nil
}

func (p *pauseRecorder) count(forward string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pushes[forward]
}

func (p *pauseRecorder) commands(cmd string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.types[cmd]
}

func (p *pauseRecorder) set(fn func(p *pauseRecorder)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fn(p)
}

// Plan 357: a slow node (pause commands hang) and many concurrent flow uploads
// must not create one waiting goroutine per upload; every check still runs
// (traffic limit pause, user quota pause) and an already landing-paused forward
// is pushed once, not once per upload.
func TestFlowUploadEnforcementBoundedUnderSlowNode(t *testing.T) {
	e := newFlowTestEnv(t)
	const secret = "node-secret-bounded"
	e.addNode(1, secret)
	e.addTunnel(1, tunnelFlowOneWay, 1)
	// Forward 20 (user 2): over its traffic limit with the next byte.
	e.addUser(2)
	e.addUserTunnel(10, 2, 1)
	e.addForward(20, 2, 1)
	e.exec(`UPDATE forward SET traffic_limit = 1, in_flow = ? WHERE id = 20`, bytesPerGB)
	e.exec(`INSERT INTO forward_port (forward_id, node_id, port) VALUES (20, 1, 11000)`)
	// Forward 40 (user 4): its daily quota is used up by the uploads.
	e.addUser(4)
	e.addUserTunnel(14, 4, 1)
	e.addForward(40, 4, 1)
	e.exec(`INSERT INTO forward_port (forward_id, node_id, port) VALUES (40, 1, 11002)`)
	if _, err := e.h.commitFlowItems(1, []flowItem{{N: "40_4_14_tcp", D: 1, U: 1}}); err != nil {
		t.Fatal(err)
	}
	e.exec(`UPDATE user_quota SET daily_limit_gb = 1, daily_used_bytes = ? WHERE user_id = 4`, bytesPerGB-100)
	// Forward 30 (user 3, disabled): already landing-auto-paused, as on prod.
	e.addUser(3)
	e.exec(`UPDATE user SET status = 0 WHERE id = 3`)
	e.addForward(30, 3, 1)
	e.exec(`UPDATE forward SET status = 0, landing_auto_paused = 1 WHERE id = 30`)
	e.exec(`INSERT INTO forward_port (forward_id, node_id, port) VALUES (30, 1, 11001)`)

	rec := newPauseRecorder()
	rec.gate = make(chan struct{})
	e.h.nodeCommandSender = rec.send

	const uploads = 120
	var wg sync.WaitGroup
	codes := make(chan int, uploads)
	for i := 0; i < uploads; i++ {
		body := encryptFlowUpload(t, secret, []flowItem{{N: "20_2_10_tcp", D: 1, U: 1}, {N: "40_4_14_tcp", D: 5, U: 5}})
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/flow/upload?secret="+secret, bytes.NewReader(body))
			res := httptest.NewRecorder()
			e.h.flowUpload(res, req)
			codes <- res.Code
		}()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != http.StatusOK {
			t.Fatalf("upload answered %d", code)
		}
	}
	// Every upload is answered while the first enforcement hangs on the node:
	// one runner, no goroutine per upload.
	if n := goroutinesIn("handler.(*Handler).runFlowEnforceWork"); n != 1 {
		close(rec.gate)
		t.Fatalf("%d enforcement goroutines for %d uploads (want the single runner)", n, uploads)
	}
	if queued, _, running, _ := e.h.flowEnforceStats(); !running || queued != uploads {
		close(rec.gate)
		t.Fatalf("runner=%v queued=%d, want the hung runner and %d queued", running, queued, uploads)
	}
	close(rec.gate)
	e.h.WaitFlowEnforce()

	if s := e.forwardStatus(20); s != 0 {
		t.Fatalf("forward over its traffic limit not paused (status=%d)", s)
	}
	if s := e.forwardStatus(40); s != 0 {
		t.Fatalf("forward of the user over quota not paused (status=%d)", s)
	}
	var disabled int
	if err := e.r.DB().Raw(`SELECT disabled_by_quota FROM user_quota WHERE user_id = 4`).Scan(&disabled).Error; err != nil || disabled != 1 {
		t.Fatalf("user quota not marked disabled: %d %v", disabled, err)
	}
	if n := rec.count("30"); n != 1 {
		t.Fatalf("landing-paused forward 30 pushed %d times, want once", n)
	}
	if n := rec.commands("TerminateConnections"); n != 0 {
		t.Fatalf("sent %d TerminateConnections (no agent knows it)", n)
	}
	queued, runs, running, _ := e.h.flowEnforceStats()
	if queued != uploads || runs > 3 || running {
		t.Fatalf("queued=%d runs=%d running=%v, want %d uploads merged into ≤3 runs", queued, runs, running, uploads)
	}
}

// Plan 357: a landing policy pause is pushed on the transition, not on every
// pass; a failed push is retried only after its backoff; a re-pause after an
// outside resume is pushed even if the forward was pushed before.
func TestLandingPolicyPausePushedOnceAndRetriedAfterBackoff(t *testing.T) {
	e := newFlowTestEnv(t)
	e.addUser(2)
	e.addTunnel(1, 2, 1)
	e.addUserTunnel(10, 2, 1)
	e.addForward(20, 2, 1)
	for _, id := range []int64{1, 2, 3} {
		e.addNode(id, "test-node")
	}
	e.exec("INSERT INTO forward_port (forward_id,node_id,port) VALUES (20,1,11000),(20,2,11000)")
	e.exec("INSERT INTO chain_tunnel (tunnel_id,chain_type,node_id) VALUES (1,'3',3)")
	e.exec("UPDATE node SET default_user_quota_bytes=100 WHERE id=3")
	rec := newPauseRecorder()
	e.h.nodeCommandSender = rec.send
	if _, err := e.h.commitFlowItems(1, []flowItem{{N: "20_2_10_tcp", D: 40, U: 10}}); err != nil {
		t.Fatal(err)
	}

	e.h.reconcileLandingPolicy(time.Now())
	if s := e.forwardStatus(20); s != 0 {
		t.Fatalf("forward over its server quota not paused (status=%d)", s)
	}
	if n := rec.count("20"); n != 2 { // both entry nodes
		t.Fatalf("transition pushed %d node pauses, want 2", n)
	}
	for i := 0; i < 5; i++ {
		e.h.reconcileLandingPolicy(time.Now())
	}
	if n := rec.count("20"); n != 2 {
		t.Fatalf("already paused forward pushed again: %d node pauses after 5 more passes", n)
	}

	// Resumed outside the reconcile, then blocked again while the node is offline.
	e.exec("UPDATE forward SET status = 1, landing_auto_paused = 0 WHERE id = 20")
	rec.set(func(p *pauseRecorder) { p.fail = true })
	e.h.reconcileLandingPolicy(time.Now())
	if s := e.forwardStatus(20); s != 0 {
		t.Fatalf("forward not paused again (status=%d)", s)
	}
	if n := rec.count("20"); n != 3 {
		t.Fatalf("re-pause after an outside resume not pushed: %d", n)
	}
	st := e.h.landingPush.pause[20]
	if st == nil || st.ok || st.failures != 1 || time.Until(st.next) < 4*time.Minute {
		t.Fatalf("failed push state %+v, want a ~5 min backoff", st)
	}
	for i := 0; i < 3; i++ {
		e.h.reconcileLandingPolicy(time.Now())
	}
	if n := rec.count("20"); n != 3 {
		t.Fatalf("failed push retried before its backoff: %d", n)
	}
	st.next = time.Now().Add(-time.Second)
	e.h.reconcileLandingPolicy(time.Now())
	if n := rec.count("20"); n != 4 {
		t.Fatalf("failed push not retried after its backoff: %d", n)
	}
	if st = e.h.landingPush.pause[20]; st.failures != 2 || time.Until(st.next) < 9*time.Minute {
		t.Fatalf("second failure state %+v, want a ~10 min backoff", st)
	}
	rec.set(func(p *pauseRecorder) { p.fail = false })
	st.next = time.Now().Add(-time.Second)
	e.h.reconcileLandingPolicy(time.Now())
	if n := rec.count("20"); n != 6 || !e.h.landingPush.pause[20].ok {
		t.Fatalf("retry after the node is back: pushes %d state %+v", n, e.h.landingPush.pause[20])
	}
	e.h.reconcileLandingPolicy(time.Now())
	if n := rec.count("20"); n != 6 {
		t.Fatalf("pushed again after a successful retry: %d", n)
	}
	if n := rec.commands("TerminateConnections"); n != 0 {
		t.Fatalf("sent %d TerminateConnections", n)
	}

	// No longer paused: its state is forgotten.
	e.exec("UPDATE node SET default_user_quota_bytes=0 WHERE id=3")
	e.exec("DELETE FROM user_server_quota")
	e.exec("UPDATE forward SET landing_auto_paused = 0 WHERE id = 20")
	e.h.reconcileLandingPolicy(time.Now())
	if _, ok := e.h.landingPush.pause[20]; ok {
		t.Fatal("state of a forward that is no longer landing-paused kept")
	}
}

// goroutinesIn counts the goroutines whose stack contains fn.
func goroutinesIn(fn string) int {
	buf := make([]byte, 16<<20)
	n := runtime.Stack(buf, true)
	count := 0
	for _, g := range strings.Split(string(buf[:n]), "\n\n") {
		if strings.Contains(g, fn) {
			count++
		}
	}
	return count
}

func TestLandingPushBackoffAndLogRateLimit(t *testing.T) {
	var tr landingPushTracker
	now := time.Now()
	fail := errors.New("节点不在线")
	if !tr.pauseDue(7, now) {
		t.Fatal("unknown forward not due")
	}
	if line := tr.pauseResult(7, fail, now); !strings.Contains(line, "forward=7 failed") {
		t.Fatalf("first failure not logged: %q", line)
	}
	wantDelays := []time.Duration{10 * time.Minute, 20 * time.Minute, 30 * time.Minute, 30 * time.Minute}
	for i, want := range wantDelays {
		at := now.Add(time.Duration(i+1) * time.Minute)
		if line := tr.pauseResult(7, fail, at); line != "" {
			t.Fatalf("failure %d logged again within the hour: %q", i+2, line)
		}
		if got := tr.pause[7].next.Sub(at); got != want {
			t.Fatalf("failure %d backoff %s, want %s", i+2, got, want)
		}
	}
	if line := tr.pauseResult(7, fail, now.Add(61*time.Minute)); !strings.Contains(line, "5× since last line") {
		t.Fatalf("hourly line %q", line)
	}
	if line := tr.pauseResult(7, nil, now.Add(62*time.Minute)); !strings.Contains(line, "ok after 6 failed") {
		t.Fatalf("recovery line %q", line)
	}
	if tr.pauseDue(7, now.Add(10*time.Hour)) {
		t.Fatal("successful push due again")
	}
	if line := tr.resumeResult(8, fail, now); line == "" || tr.resumeDue(8, now.Add(59*time.Second)) || !tr.resumeDue(8, now.Add(time.Minute)) {
		t.Fatalf("resume backoff: line %q", line)
	}
	tr.retain(nil, nil)
	if len(tr.pause) != 0 || len(tr.resume) != 0 {
		t.Fatal("retain kept forwards that are gone")
	}
}

func TestFlowEnforceWorkMerge(t *testing.T) {
	b1 := newFlowIngestBatch()
	b1.addLocalFlow(20, 2, 10, 1, 1, true, true)
	b1.addShareFlow(5, 10)
	b2 := newFlowIngestBatch()
	b2.addLocalFlow(20, 2, 10, 1, 1, true, true)
	b2.addLocalFlow(21, 3, 11, 1, 1, true, true)
	over := &model.UserQuotaView{UserID: 3, DailyLimitGB: 1, DailyUsedBytes: bytesPerGB}
	under := &model.UserQuotaView{UserID: 2, DailyLimitGB: 1, DailyUsedBytes: 1}
	disabled := &model.UserQuotaView{UserID: 4, DailyLimitGB: 1, DailyUsedBytes: bytesPerGB, DisabledByQuota: 1}

	w := newFlowEnforceWork(b1, map[int64]*model.UserQuotaView{2: under}, true)
	w.merge(newFlowEnforceWork(b2, map[int64]*model.UserQuotaView{3: over, 4: disabled}, false))
	if !w.reconcile || w.uploads != 2 {
		t.Fatalf("reconcile=%v uploads=%d", w.reconcile, w.uploads)
	}
	if len(w.forwards) != 2 || w.forwards[0] != 20 || w.forwards[1] != 21 {
		t.Fatalf("forwards %v", w.forwards)
	}
	if len(w.policies) != 2 || len(w.shares) != 1 {
		t.Fatalf("policies %v shares %v", w.policies, w.shares)
	}
	if len(w.quotaUsers) != 1 || w.quotaUsers[0] != 3 {
		t.Fatalf("quota users %v, want only the exceeded, not yet disabled one", w.quotaUsers)
	}
}
