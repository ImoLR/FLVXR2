package handler

import (
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"

	"go-backend/internal/http/response"
	"go-backend/internal/landingcustom"
	"go-backend/internal/linechain"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// 线路机 rules (plan 108). A tunnel whose entry is a 线路机 (public-internet
// line, e.g. DMIT) carries the client's landing protocol across the GFW, so
// its rules may only target TLS-camouflaged landing nodes — VLESS Reality
// Vision or (plan 250, for Surge users) AnyTLS — or a chain (「我自己的节点」,
// Reality or AnyTLS inbound). Snell / SS2022 / Mieru stay forbidden. Enforced
// here for every path that sets a rule target, for admins too; the UI only
// mirrors it.

const (
	lineMachineManualMsg  = "线路机隧道不能手动填写目标地址：请选择 VLESS Reality Vision 或 AnyTLS 落地节点，或「我的外部节点」"
	lineMachineRealityMsg = "线路机隧道只能使用 VLESS Reality Vision 或 AnyTLS 落地"
)

// lineMachineLandingProtocol: the landing protocols a 线路机 rule may target.
func lineMachineLandingProtocol(p string) bool {
	return p == "vless_reality_vision" || p == landingcustom.ProtocolAnyTLS
}

// isLineMachineTunnel reports whether any entry node of the tunnel is a 线路机.
func (h *Handler) isLineMachineTunnel(tunnelID int64) bool {
	if h == nil || h.repo == nil || tunnelID <= 0 {
		return false
	}
	info, err := h.repo.TunnelLineInfo(tunnelID)
	return err == nil && info != nil && info.LineMachine
}

// lineMachinePreCheck normalizes server targets before lookup/creation: on a
// 线路机 tunnel an unset protocol is VLESS Reality Vision (the default), AnyTLS
// is kept, anything else is refused.
func (h *Handler) lineMachinePreCheck(tunnelID int64, req map[string]interface{}) error {
	if req == nil || asInt64(req["landingServerId"], 0) <= 0 || !h.isLineMachineTunnel(tunnelID) {
		return nil
	}
	p := strings.TrimSpace(asString(req["landingProtocol"]))
	if p == "" {
		p = "vless_reality_vision"
	}
	if !lineMachineLandingProtocol(p) {
		return errors.New(lineMachineRealityMsg)
	}
	req["landingProtocol"] = p
	return nil
}

// lineMachineTargetError validates a resolved rule target. explicit is true
// when the request chose a landing node/server (not a typed address).
func (h *Handler) lineMachineTargetError(tunnelID int64, mode string, landingID int64, explicit bool) error {
	if strings.EqualFold(mode, "wg_path") || !h.isLineMachineTunnel(tunnelID) {
		return nil
	}
	if landingID <= 0 || !explicit {
		return errors.New(lineMachineManualMsg)
	}
	n, err := h.repo.GetLandingNode(landingID)
	if err != nil || n == nil {
		return errors.New("落地节点不存在")
	}
	if !lineMachineLandingProtocol(n.Protocol) {
		return errors.New(lineMachineRealityMsg)
	}
	return nil
}

func explicitLandingTarget(req map[string]interface{}) bool {
	return req != nil && (asInt64(req["landingNodeId"], 0) > 0 || asInt64(req["landingServerId"], 0) > 0)
}

// forwardLineCompliant: on a 线路机 tunnel a rule is compliant when it is a
// chain rule or targets a VLESS Reality Vision or AnyTLS landing node.
func forwardLineCompliant(f model.Forward, chained bool, landingProtocol map[int64]string) bool {
	if chained {
		return true
	}
	return f.LandingNodeID > 0 && lineMachineLandingProtocol(landingProtocol[f.LandingNodeID])
}

// pausedOnDeletedLanding (plan 451): the rule is paused (status != 1) and its
// landing_node_id points at a landing node absent from a successful
// LandingNodeProtocols lookup. Active rules on a missing node stay 不合规.
func pausedOnDeletedLanding(f model.Forward, landingProtocol map[int64]string) bool {
	if f.Status == 1 || f.LandingNodeID <= 0 {
		return false
	}
	_, exists := landingProtocol[f.LandingNodeID]
	return !exists
}

// loopbackTargetError: users must never type loopback/unspecified targets
// (they would reach node-local services such as the landing Core API).
// Chain rules use 127.0.0.1 only through the system-generated target.
func loopbackTargetError(remoteAddr string) error {
	for _, part := range strings.FieldsFunc(remoteAddr, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
		host := strings.TrimSpace(part)
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.ToLower(strings.Trim(host, "[]"))
		if host == "localhost" || strings.HasSuffix(host, ".localhost") {
			return errors.New("目标地址不能是本机（localhost）")
		}
		if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
			return errors.New("目标地址不能是本机回环地址（127.0.0.1、::1）或 0.0.0.0")
		}
	}
	return nil
}

// tunnelChainAvailability: the chain option needs a 线路机 tunnel with an exit
// tier whose nodes are FLVX nodes (no 线路机, chain-capable agents).
func tunnelChainAvailability(info *repo.TunnelLineInfo) (bool, string) {
	if info == nil || !info.LineMachine {
		return false, "仅线路机隧道可用"
	}
	if info.Type != 2 || len(info.Exits) == 0 {
		return false, "该隧道没有出口节点，只能转发到 Reality 落地节点"
	}
	for _, e := range info.Exits {
		switch {
		case e.LineMachine:
			return false, "出口节点「" + e.Name + "」是线路机，不能承载「我的外部节点」"
		case e.NodeID == 36:
			return false, "出口节点「" + e.Name + "」不能承载落地"
		case e.IsRemote:
			return false, "出口节点「" + e.Name + "」是远程节点，不能承载「我的外部节点」"
		case !e.LandingCapable || e.LandingChain < 1:
			return false, "出口节点「" + e.Name + "」的节点程序版本过低，需要升级后才能使用「我的外部节点」"
		}
	}
	return true, ""
}

// tunnelChainAnyTLSAvailability (plan 250): an AnyTLS chain inbound also
// needs every exit's agent to apply it (landing_chain ≥ 2); older agents keep
// serving Reality chains.
func tunnelChainAnyTLSAvailability(info *repo.TunnelLineInfo) (bool, string) {
	if ok, reason := tunnelChainAvailability(info); !ok {
		return false, reason
	}
	for _, e := range info.Exits {
		if e.LandingChain < repo.ChainAnyTLSVersion {
			return false, "出口节点「" + e.Name + "」的节点程序版本过低，升级后才能使用 AnyTLS"
		}
	}
	return true, ""
}

// chainUpstreamAvailability (plan 253): a VLESS Encryption user node needs
// every exit's agent to dial it (landing_vless_enc ≥ 1); an older agent
// would drop "encryption" and the node would refuse the connection.
func chainUpstreamAvailability(info *repo.TunnelLineInfo, up linechain.Upstream) (bool, string) {
	if info == nil || !up.Encrypted() {
		return true, ""
	}
	for _, e := range info.Exits {
		if !repo.NativeVLESSEncSupported(e.LandingVLESSEnc) {
			return false, "出口节点「" + e.Name + "」的节点程序版本过低，升级后才能连接 VLESS Encryption 节点"
		}
	}
	return true, ""
}

// chainInboundAvailability checks one inbound protocol on a tunnel.
func chainInboundAvailability(info *repo.TunnelLineInfo, inbound string) (bool, string) {
	if inbound == model.ChainInboundAnyTLS {
		return tunnelChainAnyTLSAvailability(info)
	}
	return tunnelChainAvailability(info)
}

// decorateTunnelLineInfo adds lineMachine / chainAvailable to tunnel list
// items (the rule dialog mirrors the backend rules with them).
func (h *Handler) decorateTunnelLineInfo(items []map[string]interface{}) {
	if h == nil || h.repo == nil || len(items) == 0 {
		return
	}
	lines, err := h.repo.LineMachineTunnelIDs()
	if err != nil {
		return
	}
	ids := []int64{}
	for id := range lines {
		ids = append(ids, id)
	}
	infos, err := h.repo.TunnelLineInfos(ids)
	if err != nil {
		return
	}
	for _, item := range items {
		id := asInt64(item["id"], 0)
		item["lineMachine"] = lines[id]
		if !lines[id] {
			item["chainAvailable"] = false
			continue
		}
		info := infos[id]
		if info == nil {
			continue
		}
		ok, reason := tunnelChainAvailability(info)
		if blocked, _ := item["blockedFeatures"].([]string); ok && stringSliceContains(blocked, repo.FilterFeatureTLS) {
			ok, reason = false, "此隧道屏蔽了 TLS 协议特征" // plan 224: the chain speaks VLESS Reality
		}
		item["chainAvailable"] = ok
		if !ok {
			item["chainUnavailableReason"] = reason
		}
		// Plan 250: the AnyTLS choice of 「我自己的节点」 (disabled with a
		// reason while an exit runs an older agent).
		anyOK, anyReason := ok, reason
		if ok {
			anyOK, anyReason = tunnelChainAnyTLSAvailability(info)
		}
		item["chainAnyTLSAvailable"] = anyOK
		if !anyOK {
			item["chainAnyTLSUnavailableReason"] = anyReason
		}
	}
}

// decorateForwardChains adds chain info and the 不合规 mark to rule list
// items with three batched queries (a fourth, only when hand-typed
// non-compliant rules are listed, reads their 「已确认合规」 confirmations);
// it returns the non-compliant count. admin: the viewer is an admin (only
// admins see lineComplianceAck).
func (h *Handler) decorateForwardChains(items []map[string]interface{}, admin bool) int {
	if h == nil || h.repo == nil || len(items) == 0 {
		return 0
	}
	ids := make([]int64, 0, len(items))
	landingIDs := []int64{}
	for _, item := range items {
		ids = append(ids, asInt64(item["id"], 0))
		if l := asInt64(item["landingNodeId"], 0); l > 0 {
			landingIDs = append(landingIDs, l)
		}
	}
	chains, err := h.repo.ForwardChainsByForwardIDs(ids)
	if err != nil {
		return 0
	}
	lines, err := h.repo.LineMachineTunnelIDs()
	if err != nil {
		return 0
	}
	protocols, protoErr := h.repo.LandingNodeProtocols(landingIDs)
	var nonCompliant []map[string]interface{}
	var ackable []int64
	for _, item := range items {
		id := asInt64(item["id"], 0)
		c, chained := chains[id]
		if chained {
			item["chain"] = map[string]interface{}{
				"state": c.State, "op": c.Op, "opStartedAt": c.OpStartedAt, "lastOpAt": c.LastOpAt, "error": c.LastError, "inboundProtocol": c.ChainInbound(),
				"upstreamProtocol": c.UpstreamProtocol, "upstreamHost": c.UpstreamHost, "upstreamPort": c.UpstreamPort,
				"summary": c.UpstreamProtocol + " · " + net.JoinHostPort(c.UpstreamHost, strconv.Itoa(c.UpstreamPort)),
			}
		}
		tunnelID := asInt64(item["tunnelId"], 0)
		if !lines[tunnelID] || strings.EqualFold(asString(item["mode"]), "wg_path") {
			continue
		}
		item["lineMachine"] = true
		f := model.Forward{LandingNodeID: asInt64(item["landingNodeId"], 0), Status: int(asInt64(item["status"], 1))}
		// Plan 451: a paused rule whose landing node was deleted (the
		// lifecycle removes an expired user's nodes after the grace period)
		// is a leftover that carries no traffic — not 不合规. Only when the
		// lookup succeeded, so a failed query keeps today's behaviour.
		if protoErr == nil && pausedOnDeletedLanding(f, protocols) {
			continue
		}
		if !forwardLineCompliant(f, chained && c.State == model.ChainStateActive, protocols) {
			nonCompliant = append(nonCompliant, item)
			if !chained && f.LandingNodeID <= 0 {
				ackable = append(ackable, id)
			}
		}
	}
	acks := map[int64]string{}
	if len(ackable) > 0 {
		if got, err := h.repo.ForwardLineComplianceAckSigs(ackable); err == nil {
			acks = got
		} else {
			log.Printf("[line-ack] read confirmations: %v", err)
		}
	}
	count := 0
	for _, item := range nonCompliant {
		if lineComplianceAckValid(item, acks) {
			if admin {
				item["lineComplianceAck"] = true
			}
			continue
		}
		item["lineNonCompliant"] = true
		count++
	}
	return count
}

// lineComplianceAckValid: a hand-typed rule whose stored confirmation was
// given for exactly its current tunnel + target (plan 164).
func lineComplianceAckValid(item map[string]interface{}, acks map[int64]string) bool {
	sig, ok := acks[asInt64(item["id"], 0)]
	if !ok || sig == "" || asInt64(item["landingNodeId"], 0) > 0 {
		return false
	}
	return sig == repo.LineComplianceAckSig(asInt64(item["tunnelId"], 0), 0, asString(item["remoteAddr"]))
}

// lineComplianceAckEligible: only a hand-typed target on a 线路机 tunnel can be
// confirmed — the panel cannot judge its protocol. Landing-node targets are
// known (not Reality / AnyTLS) and chain rules are system-managed.
func (h *Handler) lineComplianceAckEligible(f *forwardRecord) error {
	if f == nil {
		return errors.New("转发不存在")
	}
	if strings.EqualFold(f.Mode, "wg_path") || !h.isLineMachineTunnel(f.TunnelID) {
		return errors.New("只有线路机隧道上的转发需要确认合规")
	}
	if chain, _ := h.repo.GetForwardChainByForward(f.ID); chain != nil {
		return errors.New("「我的外部节点」转发由面板管理，不能手动确认合规")
	}
	if f.LandingNodeID > 0 {
		return errors.New("目标是落地节点，面板已知协议，不能手动确认合规")
	}
	return nil
}

// setLineComplianceAck stores or clears an admin's confirmation for the
// rule's current target. Clearing is always allowed.
func (h *Handler) setLineComplianceAck(forwardID int64, ack bool) error {
	f, err := h.getForwardRecord(forwardID)
	if err != nil {
		if errors.Is(err, errForwardNotFound) {
			return errors.New("转发不存在")
		}
		return err
	}
	if ack {
		if err := h.lineComplianceAckEligible(f); err != nil {
			return err
		}
	}
	return h.repo.SetForwardLineComplianceAck(forwardID, ack)
}

// forwardLineComplianceAck: POST /api/v1/forward/line-compliance-ack
// {id, ack} — admin only; panel-side mark, nothing is sent to nodes.
func (h *Handler) forwardLineComplianceAck(w http.ResponseWriter, r *http.Request) {
	if !requireAdminRequest(w, r) {
		return
	}
	var req struct {
		ID  int64 `json:"id"`
		Ack bool  `json:"ack"`
	}
	if err := decodeJSON(r.Body, &req); err != nil || req.ID <= 0 {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	if err := h.setLineComplianceAck(req.ID, req.Ack); err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	response.WriteJSON(w, response.OKEmpty())
}
