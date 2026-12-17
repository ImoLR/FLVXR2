package handler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/landingcustom"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func (h *Handler) runLandingReconcileLoop(ctx context.Context) {
	defer h.jobsWG.Done()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			h.reconcileLandingPolicy(time.Now())
			// Missing WARP devices: one batched pass at most every 5 minutes.
			h.maybeEnsureLandingWarp()
			// Drop monitor samples of deleted landing nodes (every delete path).
			if ids, err := h.repo.ListLandingNodeIDs(); err == nil {
				h.landingRateTracker().retain(ids, time.Now().UnixMilli())
			}
			// Full re-push repairs agent reconnects and interrupted hot applies. Identical
			// revisions are idempotent and do not restart the Core.
			servers, err := h.repo.ListLandingServers(0, true)
			if err == nil {
				for _, s := range servers {
					select {
					case <-ctx.Done():
						return
					default:
					}
					if s.Source == "native" {
						h.syncLandingServer(s.ID)
					}
				}
			}
			timer.Reset(time.Minute)
		}
	}
}

func (h *Handler) reconcileLandingPolicy(now time.Time) {
	if h == nil || h.repo == nil {
		return
	}
	h.landingPolicyMu.Lock()
	defer h.landingPolicyMu.Unlock()
	result, err := h.repo.ReconcileLandingPolicy(now)
	if err != nil {
		log.Printf("landing policy reconciliation failed: %v", err)
		return
	}
	// Plan 357: push a pause on the transition (or once per process, or after a failed
	// push's backoff), not for every already-paused forward on every pass.
	h.landingPush.retain(result.PauseForwardIDs, result.ResumeForwardIDs)
	pausedNow := make(map[int64]struct{}, len(result.PausedNowForwardIDs))
	for _, id := range result.PausedNowForwardIDs {
		pausedNow[id] = struct{}{}
	}
	for _, id := range result.PauseForwardIDs {
		if _, fresh := pausedNow[id]; !fresh && !h.landingPush.pauseDue(id, now) {
			continue
		}
		f, err := h.getForwardRecord(id)
		if err != nil || f == nil {
			continue
		}
		err = h.pauseForwardRuntimeForCNBlock(f)
		logLandingPush(h.landingPush.pauseResult(id, err, time.Now()))
	}
	for _, id := range result.ResumeForwardIDs {
		if !h.landingPush.resumeDue(id, now) {
			continue
		}
		f, err := h.getForwardRecord(id)
		if err != nil || f == nil {
			continue
		}
		if err = h.ensureUserTunnelForwardAllowed(f.UserID, f.TunnelID, now.UnixMilli()); err != nil {
			continue
		}
		if f.CNBlocked || (f.ExpiryTime.Valid && f.ExpiryTime.Int64 > 0 && f.ExpiryTime.Int64 <= now.UnixMilli()) || (f.TrafficLimit > 0 && f.InFlow+f.OutFlow >= f.TrafficLimit*bytesPerGB) {
			continue
		}
		if err = h.checkForwardRecordLanding(context.Background(), f); err != nil {
			logLandingPush(h.landingPush.resumeResult(id, err, time.Now()))
			continue
		}
		// Rebuild also restores nftables and previously offline agents.
		f.Status = 1
		if err = h.syncForwardServices(f, "UpdateService", true); err != nil {
			logLandingPush(h.landingPush.resumeResult(id, err, time.Now()))
			continue
		}
		err = h.repo.CompleteLandingForwardResume(id)
		logLandingPush(h.landingPush.resumeResult(id, err, time.Now()))
	}
	for _, id := range result.ServerIDs {
		h.syncLandingServer(id)
	}
}

// syncLandingServer sends full desired state, including disabled nodes so credentials
// and ports remain reserved during the renewal grace period. No secrets are logged.
type landingEgressReport struct {
	State    string   `json:"state"`
	Error    string   `json:"error"`
	Ready    bool     `json:"ready"`
	Warnings []string `json:"warnings"`
	Withheld []string `json:"withheld"`
	// Reality guard (plan 127): "" | on | restart_required | error.
	Guard      string `json:"guard"`
	GuardNodes int    `json:"guard_nodes"`
}

type landingSyncSnapshot struct {
	NodeID   int64                 `json:"-"`
	Revision int64                 `json:"revision"`
	Epoch    string                `json:"epoch"`
	State    string                `json:"state"`
	Error    string                `json:"error"`
	Nodes    []repo.LandingCounter `json:"nodes"`
	Egress   *landingEgressReport  `json:"egress"`
	// Plan 129: "restart_required" = the running Core is older than the
	// pinned binary the agent downloaded (absent on older agents).
	CoreUpdate string `json:"core_update"`
	// Plan 147: inbounds the agent could not add (port busy, Core refused);
	// absent on older agents, which fail the whole apply instead.
	NodeErrors []repo.LandingNodeReport `json:"node_errors"`
	// Plan 161: kernel state of the per-user 速率 (agents with landingRate).
	UserRate *landingRateReport `json:"user_rate"`
	// Plan 202: 禁止端口扫描 state + unrecorded hits (landing_scan_guard).
	ScanGuard *landingScanReport `json:"scan_guard"`
	// Plan 227: the guard's Reality dest IP pins (landing_reality agents).
	RealityPins []repo.RealityPin `json:"reality_pins"`
	// scanAdvanced: hits were recorded; push again right away.
	scanAdvanced bool
}

// landingRateReport is the agent's per-user 速率 state: off | on | error.
type landingRateReport struct {
	State string `json:"state"`
	Error string `json:"error"`
}

func (h *Handler) syncLandingServer(serverID int64) (*landingSyncSnapshot, error) {
	if h == nil || h.repo == nil {
		return nil, errors.New("落地服务器状态不可用")
	}
	if server, err := h.repo.GetLandingServer(serverID); err == nil && server != nil && server.Source == "shared" {
		return nil, h.syncSharedLandingServer(serverID)
	}
	// Plan 147: a never-used node whose port is busy on the machine moves to a
	// free port; push again right away (each node moves at most 3 times, so
	// this loop is bounded too).
	for attempt := 0; ; attempt++ {
		snapshot, moved, err := h.syncNativeLandingServer(serverID)
		if err != nil || !moved || attempt >= 3 {
			return snapshot, err
		}
	}
}

func (h *Handler) syncNativeLandingServer(serverID int64) (*landingSyncSnapshot, bool, error) {
	snapshot, err := h.syncNativeLandingServerOnce(serverID)
	if err != nil || snapshot == nil {
		return snapshot, false, err
	}
	// Plan 304: fresh nodes are about to move off a busy port — check their
	// new ports on the machine first (read-only count, no probe otherwise).
	if n, err := h.repo.NativeLandingMovableCount(serverID, snapshot.NodeErrors, time.Now()); err == nil && n > 0 {
		h.probeNativeLandingPorts(serverID, n)
	}
	moved, err := h.repo.ApplyNativeLandingNodeErrors(serverID, snapshot.NodeErrors, time.Now())
	if err != nil {
		log.Printf("landing node errors not recorded server=%d: %v", serverID, err)
		return snapshot, snapshot.scanAdvanced, nil
	}
	if len(moved) > 0 {
		log.Printf("landing server=%d moved never-used nodes %v off ports busy on the machine", serverID, moved)
	}
	return snapshot, len(moved) > 0 || snapshot.scanAdvanced, nil
}

func (h *Handler) syncNativeLandingServerOnce(serverID int64) (*landingSyncSnapshot, error) {
	h.landingSyncMu.Lock()
	defer h.landingSyncMu.Unlock()
	return h.syncNativeLandingServerLocked(serverID)
}

// syncNativeLandingServerLocked pushes one native server's desired state;
// the caller holds landingSyncMu (plan 252: the chain-only cleanup keeps it
// across push, Core removal and row delete).
func (h *Handler) syncNativeLandingServerLocked(serverID int64) (*landingSyncSnapshot, error) {
	s, err := h.repo.GetLandingServer(serverID)
	if err != nil || s == nil || s.Source != "native" || s.NodeID == 36 {
		return nil, errors.New("落地服务器状态不可用")
	}
	node, err := h.repo.GetNodeByID(s.NodeID)
	if err != nil || node == nil || !node.LandingCapable {
		return nil, errors.New("落地服务器状态不可用")
	}
	if node.Status != 1 {
		return nil, errors.New("节点离线，请在节点恢复在线后重试")
	}
	if h.nodeCommandSender == nil && h.wsServer == nil {
		return nil, errors.New("节点连接不可用，请稍后重试")
	}
	// Compile the outbound/routing plan; a content change advances the revision
	// so the agent never sees one revision with two different plans.
	plan, egressWarnings, egressErr := h.compileLandingEgress(s.ID)
	if node.LandingEgress < 1 {
		plan = nil
	}
	nodes, err := h.repo.ListLandingNodes(0, true)
	if err != nil {
		return nil, errors.New("落地服务器状态不可用")
	}
	// Plan 141: 仅入站 only for agents that apply it (landing_conn_mode >= 1);
	// older agents keep today's payload byte for byte (入站+出站). The
	// signature joins the revision so an agent upgrade or a mode change never
	// reuses a revision with new content.
	connSupported := repo.LandingConnModeSupported(s, node.LandingConnMode)
	// Plan 211: 节点总连接数 next to the 入站 limit for agents that apply both
	// (landing_conn_mode >= 2); older agents get the total the old way when
	// the node has no 入站 limit (see LandingSendLimits). What each node gets
	// joins the signature, so an agent upgrade or a new total never reuses a
	// revision.
	totalSupported := repo.NativeNodeTotalSupported(node.LandingConnMode)
	sentLimits := map[int64]repo.LandingSentLimits{}
	inboundIDs := []int64{}
	totalSig := []string{}
	// Plan 253 / 274 / 317: VLESS Encryption / AnyTLS / Snell / Mieru nodes
	// only to agents that run them.
	notSent := repo.NativeLandingNotSent(repo.NodeLandingProtocols(node))
	anytlsSent, snellSent, mieruSent := 0, 0, 0
	for i := range nodes {
		n := &nodes[i]
		if n.LandingServerID != s.ID || notSent(n.Protocol) {
			continue
		}
		switch n.Protocol {
		case landingcustom.ProtocolAnyTLS:
			anytlsSent++
		case landingcustom.ProtocolSnell:
			snellSent++
		case landingcustom.ProtocolMieru:
			mieruSent++
		}
		sent := repo.LandingSendLimits(n.MaxConnections, n.MaxTotalConnections, connSupported && repo.LandingNodeConnMode(n, s) == repo.LandingConnInbound, totalSupported)
		sentLimits[n.ID] = sent
		if sent.Inbound {
			inboundIDs = append(inboundIDs, n.ID)
		}
		if n.MaxTotalConnections > 0 {
			totalSig = append(totalSig, fmt.Sprintf("%d:%d:%t:%d", n.ID, sent.MaxConnections, sent.Inbound, sent.MaxTotal))
		}
	}
	globalInbound := s.MaxConnections > 0 && repo.LandingServerTotalConnMode(s, connSupported) == repo.LandingConnInbound
	connSig := repo.NativeLandingConnSig(inboundIDs, globalInbound)
	// Plan 274 / 317: AnyTLS / Snell / Mieru nodes that an agent upgrade
	// starts sending advance the revision (servers without such nodes keep
	// their signature byte for byte).
	connSig += repo.NativeExtraSignature(anytlsSent, snellSent, mieruSent)
	if len(totalSig) > 0 {
		sort.Strings(totalSig)
		sum := sha256.Sum256([]byte(strings.Join(totalSig, ",")))
		connSig += ";nt=" + hex.EncodeToString(sum[:8])
	}
	// Plan 129: the confirmed one-time Core upgrade restart joins the payload
	// (and the signature, so the revision advances) only while the agent
	// reports an outdated Core; it is never sent to agents that do not.
	upgradeCore := s.CoreUpgradeOK && s.CoreStaleEpoch != ""
	if upgradeCore {
		connSig += ";upgrade_core=" + s.CoreStaleEpoch
	}
	// Plan 158: per-user landing Core groups (user totals + per-server 入站连接数)
	// only for agents that apply them (landing_user_limits >= 1); older agents
	// keep today's payload byte for byte. The content joins the signature.
	userGroupOf := map[int64]string{}
	var userLimits map[string]interface{}
	if node.LandingUserLimits >= repo.LandingUserLimitsVersion {
		owners := []int64{}
		seenOwner := map[int64]bool{}
		for i := range nodes {
			n := &nodes[i]
			if n.LandingServerID == s.ID && !notSent(n.Protocol) && !seenOwner[n.UserID] {
				seenOwner[n.UserID] = true
				owners = append(owners, n.UserID)
			}
		}
		groupOf, groups, groupErr := h.landingUserGroups(s, owners)
		if groupErr != nil {
			return nil, errors.New("落地服务器状态不可用")
		}
		userGroupOf = groupOf
		userLimits = map[string]interface{}{"version": repo.LandingUserLimitsVersion, "relay_sources": h.landingRelaySources(context.Background()), "groups": groups}
		raw, _ := json.Marshal([]interface{}{userLimits, groupOf})
		sum := sha256.Sum256(raw)
		connSig += ";ul=" + hex.EncodeToString(sum[:8])
	}
	// Plan 161: per-user 速率 (row of the server's node, else the user's
	// default) only for agents that shape it (landingRate >= 1); older agents
	// keep today's payload byte for byte, and so does a capable agent while
	// no owner has a rate. The content joins the signature.
	rateGroupOf := map[int64]string{}
	var userRates map[string]interface{}
	if node.LandingRate >= repo.LandingRateVersion {
		rates, rateErr := h.repo.NativeLandingUserRates(s.ID, s.NodeID)
		if rateErr != nil {
			return nil, errors.New("落地服务器状态不可用")
		}
		if len(rates) > 0 {
			owners := make([]int64, 0, len(rates))
			for userID := range rates {
				owners = append(owners, userID)
			}
			sort.Slice(owners, func(i, j int) bool { return owners[i] < owners[j] })
			groups := make([]map[string]interface{}, 0, len(owners))
			for _, userID := range owners {
				group := landingQuotaGroupForUser(userID)
				rateGroupOf[userID] = group
				groups = append(groups, map[string]interface{}{"group": group, "rate_mbps": rates[userID]})
			}
			userRates = map[string]interface{}{"version": repo.LandingRateVersion, "groups": groups}
			raw, _ := json.Marshal(userRates)
			sum := sha256.Sum256(raw)
			connSig += ";ur=" + hex.EncodeToString(sum[:8])
		}
	}
	// Plan 202: 禁止端口扫描 for agents that apply it (landing_scan_guard >= 1);
	// older agents keep today's payload byte for byte. The content (incl.
	// the recorded-hit mark) joins the signature.
	var scanGuard map[string]interface{}
	if node.LandingScanGuard >= repo.LandingScanGuardVersion {
		if scanGuard, err = h.landingScanPayload(s, nodes, notSent, node.LandingScanGuard >= repo.LandingScanFloodVersion); err != nil {
			return nil, errors.New("落地服务器状态不可用")
		}
		connSig += landingScanSig(scanGuard)
	}
	// Plan 234: the 「Reality 目标 IP」 switch margin for agents that apply it
	// (landing_reality >= 3), only when not the default 20 ms (older agents and
	// the default keep today's payload byte for byte); joins the signature.
	pinMargin := -1
	if node.LandingReality >= repo.LandingRealityPinMarginVersion {
		if m := h.repo.SwitchMargins().RealityIPMs; m != repo.DefaultSwitchMarginRealityIPMs {
			pinMargin = m
			connSig += ";pm=" + strconv.Itoa(m)
		}
	}
	// Reality guard ports (plan 127) only for agents that apply them; older
	// agents keep today's payload byte for byte.
	guards := map[string]int{}
	if node.LandingGuard >= 1 {
		var guardWarnings []string
		// Plan 422: agents reporting their nodes' own guard counters get one
		// guard per node, so each node's handshake can be billed to it.
		perNode := node.LandingGuard >= repo.LandingGuardPerNodeVersion
		if guards, guardWarnings, err = h.repo.EnsureLandingGuardPorts(s.ID, perNode); err != nil {
			return nil, errors.New("落地服务器状态不可用")
		}
		egressWarnings = append(egressWarnings, guardWarnings...)
		// Plan 424: the guard assignment changes the payload without changing
		// the plan (switch to / back from per-node guards), so it must bump the
		// revision — the agent refuses a reused revision with new content.
		// Per-node agents only (older agents keep today's revision exactly);
		// a rollback to an older agent drops the mark, which bumps it too.
		if perNode {
			connSig += landingGuardSig(guards)
		}
	}
	revision, err := h.repo.TouchLandingRevision(s.ID, planHash(plan), &connSig)
	if err != nil {
		return nil, errors.New("落地服务器状态不可用")
	}
	s.Revision = revision
	desiredNodes := []map[string]interface{}{}
	for _, n := range nodes {
		// The native agent renders SS2022 / VLESS (plan 253: and VLESS
		// Encryption from landing_vless_enc 1, plan 274: AnyTLS from
		// landing_anytls 1, plan 317: Snell / Mieru from landing_snell /
		// landing_mieru 1). Never hand the agent one it cannot apply.
		if n.LandingServerID != s.ID || notSent(n.Protocol) {
			continue
		}
		// Plan 177: a chained node on an agent without egress plans would
		// leave directly; keep it off instead (fail closed).
		enabled := n.Status == "active" && (n.ChainExternalID == 0 || node.LandingEgress >= 1)
		sent := sentLimits[n.ID]
		desired := map[string]interface{}{"id": n.ID, "inbound_tag": n.InboundTag, "protocol": n.Protocol, "port": n.Port, "enabled": enabled, "max_connections": sent.MaxConnections, "max_online_ips": n.MaxOnlineIPs}
		if sent.Inbound {
			desired["conn_mode"] = repo.LandingConnInbound
		}
		if sent.MaxTotal > 0 {
			desired["max_total_connections"] = sent.MaxTotal
		}
		if group := userGroupOf[n.UserID]; group != "" {
			desired["quota_group"] = group
		}
		if group := rateGroupOf[n.UserID]; group != "" {
			desired["rate_group"] = group
		}
		if n.Protocol == "ss2022" {
			desired["ss2022"] = map[string]interface{}{"method": n.Method, "server_key": n.ServerKey, "user_key": n.UserKey}
		}
		if n.Protocol == "vless_reality_vision" {
			var names []string
			_ = json.Unmarshal([]byte(n.ServerNames), &names)
			desired["vless"] = map[string]interface{}{"uuid": n.UUID, "flow": n.Flow, "reality": map[string]interface{}{"dest": n.Dest, "server_names": names, "private_key": n.PrivateKey, "short_ids": []string{n.ShortID}}}
			if port := guards[n.InboundTag]; port > 0 {
				desired["guard_port"] = port
			}
		}
		if n.Protocol == landingcustom.ProtocolVLESSEnc {
			desired["vless_enc"] = repo.VLESSEncDesired(n)
		}
		if n.Protocol == landingcustom.ProtocolAnyTLS {
			desired["anytls"] = repo.NativeAnyTLSDesired(n)
		}
		if n.Protocol == landingcustom.ProtocolSnell {
			desired["snell"] = repo.NativeSnellDesired(n)
		}
		if n.Protocol == landingcustom.ProtocolMieru {
			desired["mieru"] = repo.NativeMieruDesired(n)
		}
		desiredNodes = append(desiredNodes, desired)
	}
	// Chain nodes (plan 108) only go to agents that apply listen + chain;
	// an older agent would expose them publicly with a direct outbound.
	if node.LandingChain >= 1 {
		copies, err := h.repo.ChainCopiesForServer(s.ID)
		if err != nil {
			return nil, errors.New("落地服务器状态不可用")
		}
		for _, c := range copies {
			// Plan 250: AnyTLS copies only to agents that apply them (the
			// egress plan leaves the same copies out, see LandingEgressData).
			if !repo.ChainCopySupported(c, node.LandingChain, node.LandingVLESSEnc) {
				continue
			}
			desired := chainDesiredNode(c)
			if port := guards[desired["inbound_tag"].(string)]; port > 0 {
				desired["guard_port"] = port
			}
			desiredNodes = append(desiredNodes, desired)
		}
	}
	payload := map[string]interface{}{"revision": s.Revision, "enabled": s.Status == "active", "max_connections": s.MaxConnections, "core_memory_mb": s.CoreMemoryMB, "core_cpu_percent": s.CoreCPUPercent, "nodes": desiredNodes}
	if globalInbound {
		payload["max_conn_mode"] = repo.LandingConnInbound
	}
	if plan != nil {
		payload["egress"] = plan
	}
	if upgradeCore {
		payload["upgrade_core_epoch"] = s.CoreStaleEpoch
	}
	if userLimits != nil {
		payload["user_limits"] = userLimits
	}
	if userRates != nil {
		payload["user_rates"] = userRates
	}
	if scanGuard != nil {
		payload["scan_guard"] = scanGuard
	}
	if pinMargin >= 0 {
		payload["reality_pin_margin_ms"] = pinMargin
	}
	result, err := h.sendNodeCommandWithTimeout(s.NodeID, "ApplyLandingDesired", payload, 30*time.Second, false, false)
	if err != nil || !result.Success {
		// Same single line as before, now with the agent's short reason (e.g.
		// "landing gRPC adi failed" when a port is taken by another program).
		reason := result.Message
		if err != nil {
			reason = err.Error()
		}
		if r := []rune(reason); len(r) > 120 {
			reason = string(r[:120])
		}
		log.Printf("landing desired sync pending server=%d node=%d reason=%q", s.ID, s.NodeID, reason)
		return nil, errors.New("节点未确认落地状态，请稍后重试")
	}
	raw, err := json.Marshal(result.Data)
	if err != nil {
		return nil, errors.New("节点落地状态格式错误")
	}
	var snapshot landingSyncSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return nil, errors.New("节点落地状态格式错误")
	}
	if snapshot.Revision != s.Revision || snapshot.State == "error" || snapshot.Error != "" {
		return nil, fmt.Errorf("节点尚未应用落地配置 revision=%d", s.Revision)
	}
	snapshot.NodeID = s.NodeID
	for i := range snapshot.Nodes {
		snapshot.Nodes[i].NodeID = s.NodeID
	}
	h.recordNativeEgress(s.ID, snapshot.Egress, egressWarnings, egressErr)
	if node.LandingScanGuard >= repo.LandingScanGuardVersion {
		snapshot.scanAdvanced = h.recordNativeScan(s, snapshot.ScanGuard, node.LandingScanGuard >= repo.LandingScanFloodVersion)
	}
	if node.LandingReality >= 1 {
		// omitempty on the agent: no guarded dest = no pins.
		pins := snapshot.RealityPins
		if pins == nil {
			pins = []repo.RealityPin{}
		}
		h.recordRealityPins(s.ID, pins)
	}
	// Plan 161: the reason a capable agent could not shape (shown on the
	// user's row); cleared once applied or when nothing is to be applied.
	rateErr := ""
	if snapshot.UserRate != nil && snapshot.UserRate.State == "error" {
		rateErr = snapshot.UserRate.Error
	}
	if rateErr != s.RateError {
		_ = h.repo.RecordLandingRateError(s.ID, rateErr)
	}
	staleEpoch := ""
	if snapshot.CoreUpdate == "restart_required" {
		staleEpoch = snapshot.Epoch
	}
	if staleEpoch != s.CoreStaleEpoch {
		_ = h.repo.RecordLandingCoreUpdate(s.ID, staleEpoch)
	}
	if snapshot.Egress != nil && snapshot.Egress.Ready && !s.EgressReady && !s.EgressRestartOK && node.LandingEgress >= 1 && h.landingServerReadyNow(s.ID) {
		// First report of a Core with the routing API (e.g. a newly enabled
		// landing): push again right away so the default and global rules
		// (plan 134) and queued node rules apply now, not a minute later.
		h.landingEgressSaveAsync([]int64{s.ID})
	}
	return &snapshot, nil
}

// landingServerReadyNow re-reads the stored readiness (a failed status write
// must not turn the re-push above into a loop).
func (h *Handler) landingServerReadyNow(id int64) bool {
	cur, err := h.repo.GetLandingServer(id)
	return err == nil && cur != nil && cur.EgressReady
}

// landingEgressWithheldFormat is the stored warning for nodes the agent keeps
// offline while the routing plan has not taken effect; plan 218 parses it
// back into egress.withheldNodes (keep one format for both).
const landingEgressWithheldFormat = "%d 个节点因出站与路由未生效已暂停"

// recordNativeEgress stores the agent's egress report plus panel-side
// compile warnings/errors (e.g. a WARP device still registering).
func (h *Handler) recordNativeEgress(serverID int64, report *landingEgressReport, compileWarnings []string, compileErr error) {
	if report == nil {
		return
	}
	state, errText := report.State, report.Error
	warnings := append(append([]string{}, compileWarnings...), report.Warnings...)
	if len(report.Withheld) > 0 {
		warnings = append(warnings, fmt.Sprintf(landingEgressWithheldFormat, len(report.Withheld)))
	}
	if compileErr != nil {
		state, errText = "error", compileErr.Error()
	}
	_ = h.repo.RecordLandingEgressStatus(serverID, state, errText, report.Ready, warnings)
	_ = h.repo.RecordLandingGuardState(serverID, report.Guard, report.GuardNodes)
}

// chainDesiredNode renders one chain copy for the agent: loopback VLESS
// Reality Vision (or AnyTLS, plan 250) whose only route is the user's node. No limits here: the
// rule's entry service enforces the user's connection and IP caps.
func chainDesiredNode(c repo.ChainCopy) map[string]interface{} {
	id := model.ChainAgentIDBase + c.Node.ID
	var upstream map[string]interface{}
	_ = json.Unmarshal([]byte(c.Chain.Upstream), &upstream)
	if upstream == nil {
		upstream = map[string]interface{}{}
	}
	upstream["tag"] = fmt.Sprintf("flvxc-%d", id)
	upstream["ip_version"] = "system"
	out := map[string]interface{}{
		"id": id, "inbound_tag": fmt.Sprintf("flvxl-%d", id), "protocol": "vless_reality_vision", "port": c.Node.Port, "enabled": true,
		"max_connections": 0, "max_online_ips": 0, "listen": "127.0.0.1",
		"chain": upstream,
	}
	if c.Chain.ChainInbound() == model.ChainInboundAnyTLS {
		// Plan 250 (landing_chain 2): loopback AnyTLS, certificate inline.
		out["protocol"] = model.ChainInboundAnyTLS
		out["anytls"] = map[string]interface{}{"password": c.Chain.Password, "certificate_pem": c.Chain.TLSCertPEM, "key_pem": c.Chain.TLSKeyPEM}
		return out
	}
	out["vless"] = map[string]interface{}{"uuid": c.Chain.UUID, "flow": "xtls-rprx-vision", "reality": map[string]interface{}{"dest": c.Chain.Dest, "server_names": repo.ChainServerNames(c.Chain), "private_key": c.Chain.PrivateKey, "short_ids": []string{c.Chain.ShortID}}}
	return out
}

// syncNativeLandingOnReconnect (plan 161): an agent that applies the per-user
// 速率 (e.g. right after its OTA) gets its native landing desired state now
// instead of at the next minute of the landing loop. Older agents keep
// today's timing; one command per reconnect of a landing node.
func (h *Handler) syncNativeLandingOnReconnect(nodeID int64) {
	if h == nil || h.repo == nil {
		return
	}
	node, err := h.repo.GetNodeByID(nodeID)
	if err != nil || node == nil || !node.LandingCapable || node.LandingRate < repo.LandingRateVersion {
		return
	}
	serverID, err := h.repo.NativeLandingServerIDForNode(nodeID)
	if err != nil || serverID <= 0 {
		return
	}
	go func() { _, _ = h.syncLandingServer(serverID) }()
}

// landingGuardSig: the per-node guard assignment (tag → port) as a short,
// order-independent revision-signature mark (plan 424).
func landingGuardSig(guards map[string]int) string {
	tags := make([]string, 0, len(guards))
	for tag := range guards {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	var b strings.Builder
	for _, tag := range tags {
		b.WriteString(tag)
		b.WriteByte('=')
		b.WriteString(strconv.Itoa(guards[tag]))
		b.WriteByte(';')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return ";gp=" + hex.EncodeToString(sum[:8])
}
