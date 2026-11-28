package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/landingcustom"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

type sharedRetry struct {
	failures int
	next     time.Time
	lastErr  string
	scoped   bool   // last failure concerned this one share only (plan 243)
	class    string // plan 271: error class of the last failure (log)
}
type sharedLandingState struct {
	retries             map[string]sharedRetry
	offline             sharedRetry
	lastList, lastHosts time.Time
	lastPushRevision    map[int64]int64
	hostsHash           string
	hostAddresses       map[string][]string
	// Plan 158 (landing-user-limits-v1): last budgets sent per server (JSON),
	// when, and the exchange sequence (monotonic per server).
	userLimitsHash map[int64]string
	userLimitsAt   map[int64]time.Time
	userLimitsSeq  map[int64]int64
	// Plan 243: vanish evidence, the per-server message of the last list round
	// (item problem / vanish count / mass hold), revoked shares Custom no longer
	// knows (no more status polls) and what was last logged per server.
	vanish *repo.SharedVanishTracker
	issues map[int64]string
	gone   map[int64]bool
	logged map[string]string
}

func (h *Handler) sharedState() *sharedLandingState {
	if h.sharedLanding == nil {
		h.sharedLanding = &sharedLandingState{retries: map[string]sharedRetry{}, lastPushRevision: map[int64]int64{}, hostAddresses: map[string][]string{}, userLimitsHash: map[int64]string{}, userLimitsAt: map[int64]time.Time{}, userLimitsSeq: map[int64]int64{}, vanish: repo.NewSharedVanishTracker(), issues: map[int64]string{}, gone: map[int64]bool{}, logged: map[string]string{}}
	}
	return h.sharedLanding
}

// sharedScopedError: a per-server call that keeps backing off after a failure
// that concerned only its share (see sharedShareScoped).
type sharedScopedError struct{ msg string }

func (e *sharedScopedError) Error() string { return e.msg }

// sharedShareScoped (plan 243): Custom answered a per-server call (status /
// push / user limits) with a verdict about that share only — 404 not_found,
// 409, 422. Such an answer proves Custom is reachable, so it neither trips the
// transport breaker nor marks the whole integration (whose error used to show
// 同步异常 on every shared card); it stays on that server's own error.
func sharedShareScoped(key string, err error) bool {
	return strings.Contains(key, ":") && sharedShareVerdict(err)
}
func sharedShareVerdict(err error) bool {
	var api *landingcustom.APIError
	return errors.As(err, &api) && (api.Status == 409 || api.Status == 422 || landingcustom.IsNotFound(err))
}

// sharedErrScoped: an error from a per-server call that must not fail the round.
func sharedErrScoped(err error) bool {
	var held *sharedScopedError
	return errors.As(err, &held) || sharedShareVerdict(err)
}

// noteSharedListReport publishes one successful list round (plan 243): the
// per-server messages re-applied after polls/pushes, the mass-guard holds the
// views show as ⚠, and one log line per change (never per round).
// Called with sharedLandingMu held.
func (h *Handler) noteSharedListReport(rep repo.SharedListReport) {
	st := h.sharedState()
	issues := map[int64]string{}
	for _, m := range []map[int64]string{rep.Skipped, rep.Missing, rep.Held} {
		for id, msg := range m {
			issues[id] = msg
		}
	}
	for id, old := range st.issues {
		if issues[id] == "" {
			_ = h.repo.ClearSharedSyncErrorIf(id, old)
		}
	}
	st.issues = issues
	h.sharedHold.Range(func(k, _ any) bool {
		if _, ok := rep.Held[k.(int64)]; !ok {
			h.sharedHold.Delete(k)
		}
		return true
	})
	for id, msg := range rep.Held {
		h.sharedHold.Store(id, msg)
	}
	current := map[string]string{}
	for id, msg := range issues {
		current[fmt.Sprintf("landing_server=%d", id)] = msg
	}
	for remote, msg := range rep.SkippedRemote {
		current[fmt.Sprintf("remote_server=%d", remote)] = msg
	}
	for key, msg := range current {
		if st.logged[key] != msg {
			log.Printf("[shared-landing] %s: %s", key, msg)
			st.logged[key] = msg
		}
	}
	for key := range st.logged {
		if _, ok := current[key]; !ok {
			log.Printf("[shared-landing] %s: list problem cleared", key)
			delete(st.logged, key)
		}
	}
	for _, id := range rep.Revoked {
		log.Printf("[shared-landing] landing_server=%d revoked: share vanished from 妙妙屋 (missing / not_found in %d rounds over >= 3 min)", id, 3)
	}
}

// sharedHoldMessage: the mass-guard message for a shared server, if held.
func (h *Handler) sharedHoldMessage(id int64) string {
	if v, ok := h.sharedHold.Load(id); ok {
		return v.(string)
	}
	return ""
}

func sharedBackoff(failures int) time.Duration {
	return min(15*time.Second*time.Duration(1<<min(max(failures-1, 0), 6)), 10*time.Minute)
}

// Called with sharedLandingMu held. Per-operation backoff plus a shared transport
// breaker avoids one failed request per server when Custom is unreachable.
// force (立即同步) always makes one real attempt. manual (an explicit admin or
// user action such as a node edit) skips this operation's own backoff, e.g.
// after a 409/422, but still honours the transport breaker while Custom is
// unreachable. While backing off, the last real cause is reported instead of a
// bare retry notice; the text is stable so ticks do not churn the stored error.
//
// Plan 271: every real failure and every skipped request is reported to the
// sync health (log + the 3 min display threshold); a success clears the
// key's streak and, once the server has no failing request left, the
// transient error it stored.
func (h *Handler) sharedAttempt(key string, force, manual bool, fn func() error) error {
	state := h.sharedState()
	health := h.sharedHealth()
	now := time.Now()
	r := state.retries[key]
	keyBlocked := now.Before(r.next) && !manual
	if !force && (keyBlocked || now.Before(state.offline.next)) {
		cause := r.lastErr
		if !keyBlocked || cause == "" {
			cause = state.offline.lastErr
		}
		var out error
		switch {
		case cause == "":
			out = errors.New("同步异常，正在退避重试")
		case keyBlocked && r.scoped:
			out = &sharedScopedError{cause + "（自动重试中）"}
		default:
			out = errors.New(cause + "（自动重试中）")
		}
		health.skip(key, out.Error(), !keyBlocked, state.offline.class)
		return out
	}
	err := fn()
	if err == nil {
		delete(state.retries, key)
		state.offline = sharedRetry{}
		h.sharedRecovered(key, health.ok(key))
		return nil
	}
	health.fail(key, err, err.Error(), time.Since(now))
	r.failures++
	r.next = now.Add(sharedBackoff(r.failures))
	r.lastErr = err.Error()
	r.scoped = sharedShareScoped(key, err)
	r.class = landingcustom.ErrorClass(err)
	state.retries[key] = r
	if r.scoped {
		return err // that share's own error only (plan 243)
	}
	var api *landingcustom.APIError
	if !errors.As(err, &api) || (api.Status != 409 && api.Status != 422) {
		state.offline.failures++
		state.offline.next = now.Add(sharedBackoff(state.offline.failures))
		state.offline.lastErr = err.Error()
		state.offline.class = r.class
	}
	_ = h.repo.SetLandingIntegrationResult(err.Error(), 0)
	return err
}
func (h *Handler) landingIntegrationView() map[string]any {
	cfg, _ := h.repo.GetLandingIntegration()
	v := landingMap(cfg)
	v["hasToken"] = cfg.Token != ""
	return v
}
func (h *Handler) landingIntegrationGet(w http.ResponseWriter, r *http.Request) {
	if !h.ensureAdminAccess(w, r) {
		return
	}
	response.WriteJSON(w, response.OK(h.landingIntegrationView()))
}
func (h *Handler) landingIntegrationSave(w http.ResponseWriter, r *http.Request) {
	if !h.ensureAdminAccess(w, r) {
		return
	}
	var req struct {
		BaseURL string `json:"baseUrl"`
		Token   string `json:"token"`
	}
	if err := landingDecode(r, &req); err != nil {
		landingError(w, err)
		return
	}
	h.sharedLandingMu.Lock()
	err := h.repo.SaveLandingIntegration(req.BaseURL, strings.TrimSpace(req.Token))
	if err == nil {
		h.sharedLanding = nil
	}
	h.sharedLandingMu.Unlock()
	if err != nil {
		landingError(w, err)
		return
	}
	h.syncSharedIntegration(r.Context(), true)
	response.WriteJSON(w, response.OK(h.landingIntegrationView()))
}
func (h *Handler) landingIntegrationTest(w http.ResponseWriter, r *http.Request) {
	if !h.ensureAdminAccess(w, r) {
		return
	}
	var req struct {
		BaseURL string `json:"baseUrl"`
		Token   string `json:"token"`
	}
	if err := landingDecode(r, &req); err != nil {
		landingError(w, err)
		return
	}
	cfg, err := h.repo.GetLandingIntegration()
	if err != nil {
		landingError(w, errors.New("接入设置读取失败"))
		return
	}
	if req.BaseURL == "" {
		req.BaseURL = cfg.BaseURL
	}
	if req.Token == "" {
		req.Token = cfg.Token
	}
	client, err := landingcustom.New(req.BaseURL, req.Token)
	if err != nil {
		landingError(w, err)
		return
	}
	shares, err := client.Shares(r.Context())
	if err != nil {
		landingError(w, err)
		return
	}
	response.WriteJSON(w, response.OK(map[string]any{"shareCount": len(shares)}))
}
func (h *Handler) landingIntegrationSync(w http.ResponseWriter, r *http.Request) {
	if !h.ensureAdminAccess(w, r) {
		return
	}
	h.syncSharedIntegration(r.Context(), true)
	response.WriteJSON(w, response.OK(h.landingIntegrationView()))
}
func (h *Handler) runSharedLandingLoop(ctx context.Context) {
	defer h.jobsWG.Done()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			h.syncSharedIntegration(ctx, false)
			timer.Reset(5 * time.Second)
		}
	}
}

// Network work is serialized separately from the native agent and policy locks.
// Enforcement always runs after unlocking, because it can push a new desired state.
func (h *Handler) syncSharedIntegration(ctx context.Context, force bool) {
	enforce := []func(){}
	configured := false
	policyDue := force
	h.sharedLandingMu.Lock()
	func() {
		cfg, err := h.repo.GetLandingIntegration()
		if err != nil || cfg.Token == "" {
			return
		}
		client, err := landingcustom.New(cfg.BaseURL, cfg.Token)
		if err != nil {
			return
		}
		configured = true
		st := h.sharedState()
		now := time.Now()
		if force || now.Sub(st.lastList) >= time.Minute {
			err = h.sharedAttempt("shares", force, false, func() error {
				shares, e := client.Shares(ctx)
				if e != nil {
					return e
				}
				report, e := h.repo.SyncSharedLandingList(shares, now.UnixMilli(), st.vanish)
				if e != nil {
					return e
				}
				h.noteSharedListReport(report)
				st.lastList = now
				policyDue = true
				return nil
			})
			if err != nil {
				return
			} // retain everything from the last complete good response
		}
		hosts, e := h.repo.LandingHostInventory()
		if e != nil {
			err = errors.New("FLVX 主机地址读取失败")
		} else {
			sort.Strings(hosts.Native)
			sort.Strings(hosts.Nodes)
			raw, _ := json.Marshal(hosts)
			if force || string(raw) != st.hostsHash || now.Sub(st.lastHosts) >= 10*time.Minute {
				// DNS is best effort for reports, outside the Custom transport breaker.
				resolved, _ := resolveSharedHosts(ctx, hosts, st.hostAddresses)
				e = h.sharedAttempt("hosts", force, false, func() error {
					putErr := client.PutHosts(ctx, resolved)
					if putErr == nil {
						st.hostsHash = string(raw)
						st.lastHosts = now
					}
					return putErr
				})
				if e != nil {
					err = e
				}
			}
		}
		servers, e := h.repo.ListLandingServers(0, true)
		if e != nil {
			return
		}
		for _, s := range servers {
			if s.Source != "shared" {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			revoked := repo.SharedLandingCaps(&s).Status == "revoked"
			// Plan 243: a revoked share Custom answered not_found for is over;
			// it is not polled again (until a restart forgets this).
			if !st.gone[s.ID] && (force || now.UnixMilli()-s.SharedLastSyncAt >= time.Minute.Milliseconds()) {
				var apply func()
				e = h.sharedAttempt(fmt.Sprintf("status:%d", s.ID), force, false, func() error {
					var pollErr error
					apply, pollErr = h.pollSharedLanding(ctx, client, s)
					switch {
					case pollErr == nil:
						st.vanish.StatusOK(s.ID)
					case landingcustom.IsNotFound(pollErr) && revoked:
						st.gone[s.ID] = true
						_ = h.repo.SetSharedSyncError(s.ID, "")
						return nil
					case landingcustom.IsNotFound(pollErr):
						// Counted here, decided by the next successful list round.
						st.vanish.NotFound(s.ID, time.Now())
					}
					return pollErr
				})
				if apply != nil {
					enforce = append(enforce, apply)
				}
				if e == nil && !st.gone[s.ID] {
					e = h.repo.FinalizeSharedLandingDeletions(s.ID)
				}
				if e != nil {
					if !sharedErrScoped(e) {
						err = e
					}
					_ = h.repo.SetSharedSyncError(s.ID, e.Error())
				}
			}
			// Re-evaluate content even if revision was not bumped by an owner rename or renewal.
			if e = h.pushSharedLanding(ctx, client, s, force, false); e != nil && !sharedErrScoped(e) {
				err = e
			}
			// Plan 158: per-user limits of shares that apply them. A failure is
			// recorded on the integration status (sharedAttempt) and backs off;
			// the share's usage expires after 2 minutes.
			if e = h.exchangeSharedUserLimits(ctx, client, s, force); e != nil && !sharedErrScoped(e) {
				err = e
			}
			// Plan 243: the list round's problem for this share (invalid item,
			// vanish count, mass hold) outlives the poll / push that just ran.
			if msg := st.issues[s.ID]; msg != "" {
				_ = h.repo.SetSharedSyncErrorIfDiffers(s.ID, msg)
			}
		}
		if err == nil {
			_ = h.repo.SetLandingIntegrationResult("", st.lastList.UnixMilli())
		}
	}()
	h.sharedLandingMu.Unlock()
	for _, apply := range enforce {
		apply()
	}
	if configured && policyDue {
		h.reconcileLandingPolicy(time.Now())
	}
}

// A nil cache requires fresh DNS for native enablement. Periodic reports supply
// a cache and retain literals plus last successful addresses on resolution failure.
func resolveSharedHosts(ctx context.Context, hosts landingcustom.LandingHosts, cache map[string][]string) (landingcustom.LandingHosts, error) {
	resolve := func(input []string) ([]string, error) {
		set := map[string]bool{}
		for _, host := range input {
			host = strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
			if host == "" {
				continue
			}
			if ip := net.ParseIP(host); ip != nil {
				set[ip.String()] = true
				continue
			}
			child, cancel := context.WithTimeout(ctx, 2*time.Second)
			ips, err := net.DefaultResolver.LookupHost(child, host)
			cancel()
			if err != nil || len(ips) == 0 {
				if cache == nil {
					return nil, errors.New("FLVX 主机地址解析失败，保留上次主机报告")
				}
				ips = cache[host]
			} else if cache != nil {
				cache[host] = ips
			}
			set[host] = true
			for _, ip := range ips {
				set[ip] = true
			}
		}
		out := make([]string, 0, len(set))
		for host := range set {
			out = append(out, host)
		}
		sort.Strings(out)
		return out, nil
	}
	var err error
	hosts.Nodes, err = resolve(hosts.Nodes)
	if err != nil {
		return hosts, err
	}
	hosts.Native, err = resolve(hosts.Native)
	return hosts, err
}

// force re-sends an unchanged desired state; manual (an explicit admin/user
// action) only bypasses this push's own retry backoff for one attempt.
func (h *Handler) pushSharedLanding(ctx context.Context, client *landingcustom.Client, s model.LandingServer, force, manual bool) error {
	caps := repo.SharedLandingCaps(&s)
	// Custom explicitly refuses PUT for paused/revoked shares; it stops them itself.
	if caps.Status != "active" {
		return nil
	}
	// Egress is attached only when Custom advertises support (compile returns
	// nil otherwise), so older Custom versions keep receiving today's payload.
	plan, warnings, egressErr := h.compileLandingEgress(s.ID)
	if egressErr != nil {
		_ = h.repo.RecordLandingEgressStatus(s.ID, "error", egressErr.Error(), true, warnings)
	} else if len(warnings) > 0 && plan != nil {
		h.mergeLandingEgressWarnings(s.ID, warnings)
	}
	desired, err := h.repo.SharedLandingDesired(s.ID, plan)
	if err != nil {
		return err
	}
	if !force && desired.Revision == s.SharedPushedRevision && time.Now().UnixMilli()-s.SharedLastPushAt < 10*time.Minute.Milliseconds() {
		return nil
	}
	st := h.sharedState()
	key := fmt.Sprintf("push:%d", s.ID)
	if st.lastPushRevision[s.ID] != desired.Revision {
		delete(st.retries, key)
		st.lastPushRevision[s.ID] = desired.Revision
	}
	err = h.sharedAttempt(key, force, manual, func() error { return client.PutDesired(ctx, s.RemoteServerID, desired) })
	// Transport failure only records sync health, never mutates the nodes.
	_ = h.repo.SetSharedPushResult(s.ID, desired.Revision, time.Now().UnixMilli(), err)
	return err
}
func (h *Handler) pollSharedLanding(ctx context.Context, client *landingcustom.Client, s model.LandingServer) (func(), error) {
	status, err := client.Status(ctx, s.RemoteServerID)
	if err != nil {
		return nil, err
	}
	counters := []repo.LandingCounter{}
	for _, node := range status.Nodes {
		id, e := strconv.ParseInt(node.ID, 10, 64)
		if e != nil || id <= 0 {
			return nil, errors.New("妙妙屋节点标识无效")
		}
		counters = append(counters, repo.LandingCounter{ID: id, ServerID: s.ID, InboundTag: fmt.Sprintf("flvxl-%d", id), Epoch: "1", CollectedAt: status.CollectedAt, UpBytes: node.UpBytes, DownBytes: node.DownBytes, Connections: node.Connections, OnlineIPCount: node.OnlineIPCount, OnlineIPs: node.OnlineIPs, InboundConnections: node.InboundConnections, TCP: node.TCP})
	}
	apply, err := h.commitFlowWithLanding(0, nil, counters)
	if err != nil {
		return nil, errors.New("妙妙屋落地流量入账失败，保留原计数重试")
	}
	if err = h.repo.RecordSharedStatus(s.ID, status, time.Now().UnixMilli()); err != nil {
		return apply, errors.New("妙妙屋节点状态保存失败")
	}
	h.recordSharedMachine(s.ID, status.Machine, time.Now())
	// Plan 205: the share's 禁止端口扫描 report rides on this poll (no extra
	// request). New hits disable their nodes and move the seen mark, so the
	// push right after this poll carries a new revision (seen + enabled:false).
	if status.ScanGuard != nil {
		h.recordNativeScan(&s, sharedScanReport(status.ScanGuard), false)
	}
	if status.Egress != nil {
		_ = h.repo.RecordLandingEgressStatus(s.ID, status.Egress.State, status.Egress.Error, true, status.Egress.Warnings)
	}
	// Plan 227: the Helper's Reality dest IP pins ride on this poll.
	if repo.SharedLandingCaps(&s).RealityPin.Supports(landingcustom.RealityPinVersion) {
		pins := sharedRealityPins(status.RealityPins)
		if pins == nil {
			pins = []repo.RealityPin{}
		}
		h.recordRealityPins(s.ID, pins)
	}
	return apply, nil
}
func (h *Handler) syncSharedLandingServer(id int64) error {
	h.sharedLandingMu.Lock()
	defer h.sharedLandingMu.Unlock()
	s, err := h.repo.GetLandingServer(id)
	if err != nil || s == nil {
		return errors.New("共享服务器不存在")
	}
	cfg, err := h.repo.GetLandingIntegration()
	if err != nil {
		return errors.New("接入设置读取失败")
	}
	client, err := landingcustom.New(cfg.BaseURL, cfg.Token)
	if err != nil {
		return err
	}
	return h.pushSharedLanding(context.Background(), client, *s, false, true)
}

// Refuse new native enablement if Custom cannot currently verify the inventory.
// A failure has no effect on already running native or shared nodes.
func (h *Handler) checkSharedNativeConflict(ctx context.Context, nodeID int64) error {
	cfg, err := h.repo.GetLandingIntegration()
	if err != nil {
		return errors.New("接入设置读取失败")
	}
	if cfg.Token == "" {
		return nil
	}
	h.sharedLandingMu.Lock()
	defer h.sharedLandingMu.Unlock()
	client, err := landingcustom.New(cfg.BaseURL, cfg.Token)
	if err != nil {
		return err
	}
	shares, err := client.Shares(ctx)
	if err != nil {
		return errors.New("无法核验妙妙屋共享，请在连接恢复后启用自有落地")
	}
	n, err := h.repo.GetNodeByID(nodeID)
	if err != nil || n == nil {
		return errors.New("节点不存在")
	}
	own := []string{n.ServerIP, n.ServerIPV4.String, n.ServerIPV6.String, n.IntranetIP.String}
	var extra []string
	if json.Unmarshal([]byte(n.ExtraIPs.String), &extra) != nil {
		extra = strings.FieldsFunc(n.ExtraIPs.String, func(r rune) bool { return r == ',' || r == '\n' || r == ' ' })
	}
	own = append(own, extra...)
	resolved, err := resolveSharedHosts(ctx, landingcustom.LandingHosts{Nodes: own, Native: []string{}}, nil)
	if err != nil {
		return err
	}
	set := map[string]bool{}
	for _, host := range resolved.Nodes {
		set[host] = true
	}
	for _, s := range shares {
		if s.Status == "revoked" {
			continue
		}
		remote, e := resolveSharedHosts(ctx, landingcustom.LandingHosts{Nodes: []string{s.Hosts.IPv4, s.Hosts.IPv6, s.Hosts.Domain}, Native: []string{}}, nil)
		if e != nil {
			return errors.New("妙妙屋共享地址解析失败，暂不能启用自有落地")
		}
		for _, host := range remote.Nodes {
			if set[host] {
				return errors.New("该机器已由妙妙屋共享给 FLVX，不能同时启用自有落地")
			}
		}
	}
	return nil
}

func (h *Handler) deleteSharedLandingNode(w http.ResponseWriter, r *http.Request, n *model.LandingNode) {
	h.sharedLandingMu.Lock()
	n, err := h.repo.PrepareSharedLandingDeletion(n.ID)
	if err != nil {
		h.sharedLandingMu.Unlock()
		landingError(w, err)
		return
	}
	var enforce func()
	pending := true
	err = func() error {
		s, e := h.repo.GetLandingServer(n.LandingServerID)
		if e != nil || s == nil {
			return errors.New("共享服务器不存在")
		}
		cfg, e := h.repo.GetLandingIntegration()
		if e != nil {
			return errors.New("接入设置读取失败")
		}
		client, e := landingcustom.New(cfg.BaseURL, cfg.Token)
		if e != nil {
			return e
		}
		// Omission requests removal, while keeping the local accounting identity.
		if e = h.pushSharedLanding(r.Context(), client, *s, false, true); e != nil {
			return e
		}
		enforce, e = h.pollSharedLanding(r.Context(), client, *s)
		if e != nil {
			return e
		}
		if e = h.repo.FinalizeSharedLandingDeletions(s.ID); e != nil {
			return e
		}
		current, e := h.repo.GetLandingNode(n.ID)
		if e != nil {
			return e
		}
		pending = current != nil
		return nil
	}()
	h.sharedLandingMu.Unlock()
	if enforce != nil {
		enforce()
	}
	if err != nil {
		_ = h.repo.SetSharedSyncError(n.LandingServerID, err.Error())
	}
	out := response.OK(map[string]bool{"pending": pending})
	if pending {
		out.Msg = "已提交删除，等待妙妙屋确认最终流量后释放端口"
	}
	response.WriteJSON(w, out)
}

// sharedCoreNotice explains why a shared server cannot run FLVX nodes yet, from
// the last caps/status already stored (no extra request). Unknown states from
// newer Custom versions are shown, never rejected. Empty when ready or idle.
func sharedCoreNotice(s *model.LandingServer, hasEnabledNodes bool) string {
	if s == nil || s.Source != "shared" {
		return ""
	}
	caps := repo.SharedLandingCaps(s)
	if caps.Status != "active" {
		return ""
	}
	state := strings.ToLower(strings.TrimSpace(caps.Core.State))
	switch state {
	case "running":
		return ""
	case "helper_outdated", "unsupported", "helper_unsupported":
		return "妙妙屋端尚未就绪：Helper 需升级"
	}
	// A stopped core with nothing to run is the normal idle state.
	if !hasEnabledNodes {
		return ""
	}
	switch state {
	case "", "stopped":
		if s.SharedCollectedAt == 0 && s.SharedAppliedRevision == 0 {
			return "妙妙屋端核心未运行：该服务器 Helper 从未上报 FLVX 状态，可能需要升级 Helper"
		}
		return "妙妙屋端核心未运行"
	case "error":
		return "妙妙屋端核心异常，请检查该服务器 Helper"
	}
	if len(state) > 32 || strings.Trim(state, "abcdefghijklmnopqrstuvwxyz0123456789_-") != "" {
		state = "未知"
	}
	return "妙妙屋端尚未就绪（状态：" + state + "）"
}
