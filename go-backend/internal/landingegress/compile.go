package landingegress

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// NodeRef is one landing node on the server being compiled.
type NodeRef struct {
	ID       int64
	Tag      string
	Override *int64 // nil follows the server profile
	// Protocol is the node's protocol key (plan 149 「节点协议」 matcher);
	// "" = unknown (labels only), matched by every rule.
	Protocol string
	// Plan 134: the owner's node rules (normalized) and default outbound
	// ("" follows the upper layers); used only when CompileInput.NodeRules.
	Rules   []Rule
	Default string
	// Plan 177 「链式代理」: the owner's external node as a resolved outbound
	// (the compiler sets its tag), or ChainErr when it cannot be used here.
	// Either one makes the node chained: only block rules of the other
	// layers keep applying, then all its traffic leaves through Chain;
	// ChainErr (or no room for the outbound) blocks it — never direct.
	Chain    *PlanOutbound
	ChainErr string
}

// Chained reports a node with 「链式代理」 on (working or not).
func (n NodeRef) Chained() bool { return n.Chain != nil || n.ChainErr != "" }

// ChainOutboundTag names a chain outbound by its content, so identical
// external nodes on one server share one outbound and a changed node gets a
// new tag (added before the rules switch, like templates).
func ChainOutboundTag(o PlanOutbound) string {
	o.Tag = ""
	b, _ := json.Marshal(o)
	sum := sha256.Sum256(b)
	return "flvxo-x" + hex.EncodeToString(sum[:])[:24]
}

// Chain rule names (plan 177).
const (
	ChainRuleName      = "链式代理"
	ChainBlockRuleName = "链式代理不可用，暂停转发"
)

// CompileInput carries everything Compile needs; Resolve turns a template ID
// into a concrete outbound for this server (WARP account, upstream node creds).
type CompileInput struct {
	ServerProfileID  int64
	Nodes            []NodeRef
	Profiles         map[int64]Profile
	Resolve          func(outboundID int64) (PlanOutbound, error)
	AllowCoreRestart bool
	GeoIP, GeoSite   bool
	// Abuse emits the built-in anti-abuse rules (plan 127) for every node
	// whose profile keeps them. False while the server cannot take plan rules
	// yet (native Core without RoutingService and no restart confirmed): the
	// payload then stays exactly as before instead of pausing nodes.
	Abuse bool
	// Builtin: the agent understands PlanRule.Builtin (renders the rule before
	// chain rules and never pauses nodes for it). Only then are ChainTags
	// (chain copies on this server, plan 108) covered, following the server
	// profile's switch; older agents order chain rules first anyway.
	Builtin   bool
	ChainTags []string
	// AbuseOff: the admin's global switches of the default rules (plan 140 /
	// 143); the zero value is the pre-143 output (SMTP + BT on).
	AbuseOff AbuseSwitches
	// Plan 134 layers. Global layers are sent only when Layers (the same
	// readiness as Abuse); node rules only when NodeRules (otherwise they stay
	// queued until the Core can hot-apply them). Markers: the agent knows
	// BuiltinForced / BuiltinGlobal (native landing_guard >= LayersVersion):
	// 全局·强制 then also covers ChainTags and global layers fail open.
	// Outbounds and NoIPv4 / NoIPv6 drive the IP-version safety of the
	// global and node layers.
	Global    *Global
	Layers    bool
	NodeRules bool
	Markers   bool
	Outbounds map[int64]Outbound
	NoIPv4    bool
	NoIPv6    bool
	// Plan 316 「屏蔽本机厂商官网」: the server's vendor (nil = none or the
	// global switch is off). Emitted as the very first plan rule over every
	// node (and ChainTags when Builtin), with the same readiness as Abuse.
	// VendorMarker: the agent understands BuiltinVendor (landing_guard >=
	// VendorVersion; SNI / Host match); otherwise BuiltinAbuse when Builtin.
	Vendor       *Vendor
	VendorMarker bool
}

// Report says what of the layered input did not make it into the plan.
type Report struct {
	Warnings []string
	// NodeNotes: per node, why (part of) its own rules are not applied.
	NodeNotes map[int64][]string
	// GlobalNotes: global rules skipped on this server.
	GlobalNotes []string
	// ChainNotes (plan 177): per chained node, why its traffic is blocked
	// instead of leaving through its external node.
	ChainNotes map[int64]string
}

func (r *Report) note(id int64, msg string) {
	for _, m := range r.NodeNotes[id] {
		if m == msg {
			return
		}
	}
	r.NodeNotes[id] = append(r.NodeNotes[id], msg)
}

// OutboundTag is the plan tag of a template.
func OutboundTag(id int64) string { return "flvxo-" + strconv.FormatInt(id, 10) }

// Layer of a plan rule, used for fallbacks only (never sent).
const (
	layerServer      = iota // profile rules and profile defaults (pre-134 output)
	layerForced             // 全局·强制
	layerNode               // node rules and node defaults
	layerGlobal             // 全局·默认 and the 全局默认出站
	layerChainBlocks        // plan 177: block rules of a chained node's profile
	layerChain              // plan 177: chained nodes' catch-all rules
)

type groupRule struct {
	key   string
	rule  PlanRule
	tags  []string
	layer int
}

func ruleKey(r PlanRule) string {
	r.Name, r.InboundTags = "", nil
	b, _ := json.Marshal(r)
	return string(b)
}

// layerKey keeps rules of different layers apart when merging; server rules
// keep the bare key so pre-134 plans merge exactly as before.
func layerKey(layer int, r PlanRule) string {
	switch layer {
	case layerNode:
		return "n:" + ruleKey(r)
	case layerGlobal:
		return "g:" + ruleKey(r)
	case layerForced:
		return "f:" + ruleKey(r)
	}
	return ruleKey(r)
}

func actionTarget(action string) (string, int64) {
	if id, ok := ActionOutbound(action); ok {
		return OutboundTag(id), id
	}
	return action, 0
}

// EffectiveProfile resolves a node's profile (0 = built-in default).
func EffectiveProfile(serverProfile int64, override *int64) int64 {
	if override != nil {
		return *override
	}
	return serverProfile
}

// limitError marks plan-size errors that dropping node rules (and then the
// global layers) can resolve.
type limitError struct{ msg string }

func (e limitError) Error() string { return e.msg }

// Compile builds the server plan; see CompileLayers.
func Compile(in CompileInput) (*Plan, []string, error) {
	plan, rep, err := CompileLayers(in)
	return plan, rep.Warnings, err
}

// CompileLayers builds the server plan. Nodes on the built-in default produce
// only the default anti-abuse rules (when in.Abuse); every rule is scoped by
// inbound tags, so profiles never interfere. Identical leading rules of
// different profiles are merged into one rule; the default rules come first.
// Without global layers and node rules the plan is exactly the pre-134 plan.
// Global and node layers never take a server down: rules the server cannot
// carry (geo data, IP family, plan size) are skipped and reported instead;
// plan-size overflows drop node rules first (highest node ID first), then the
// global layers.
func CompileLayers(in CompileInput) (*Plan, Report, error) {
	rep := Report{NodeNotes: map[int64][]string{}}
	forced, deflt, gdef := in.globalLayer(&rep)
	nodes := make([]NodeRef, len(in.Nodes))
	copy(nodes, in.Nodes)
	for i := range nodes {
		in.nodeLayer(&nodes[i], &rep)
	}
	dropGlobal := false
	for {
		f, d, g := forced, deflt, gdef
		if dropGlobal {
			f, d, g = nil, nil, ActionDirect
		}
		plan, warnings, chainNotes, err := compilePlan(in, nodes, f, d, g)
		var le limitError
		if err == nil || !errors.As(err, &le) {
			rep.ChainNotes = chainNotes
			if len(chainNotes) > 0 {
				warnings = append(warnings, fmt.Sprintf("%d 个节点的链式代理未生效，流量暂时封锁（见节点卡片）", len(chainNotes)))
			}
			rep.Warnings = append(rep.Warnings, warnings...)
			rep.Warnings = append(rep.Warnings, rep.GlobalNotes...)
			if len(rep.NodeNotes) > 0 {
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("%d 个节点的节点规则未完全生效（见节点的路由规则）", len(rep.NodeNotes)))
			}
			return plan, rep, err
		}
		drop := -1
		for i := range nodes {
			if (len(nodes[i].Rules) > 0 || nodes[i].Default != "") && (drop < 0 || nodes[i].ID > nodes[drop].ID) {
				drop = i
			}
		}
		if drop >= 0 {
			rep.note(nodes[drop].ID, "服务器规则容量已满（"+le.msg+"），本节点的节点规则未生效")
			nodes[drop].Rules, nodes[drop].Default = nil, ""
			continue
		}
		if !dropGlobal && (len(forced) > 0 || len(deflt) > 0 || gdef != ActionDirect) {
			dropGlobal = true
			rep.GlobalNotes = append(rep.GlobalNotes, "全局规则未下发："+le.msg)
			continue
		}
		rep.Warnings = append(rep.Warnings, warnings...)
		rep.Warnings = append(rep.Warnings, rep.GlobalNotes...)
		return nil, rep, err
	}
}

// globalLayer: the global rules and the 全局默认出站 this server applies
// (plan 134). Shared by CompileLayers and EffectiveDefault (plan 139), so a
// label never disagrees with the plan.
func (in CompileInput) globalLayer(rep *Report) (forced, deflt []Rule, gdef string) {
	gdef = ActionDirect
	if !in.Layers || !in.Global.Active() {
		return nil, nil, gdef
	}
	forced = rep.filterGlobal(in, enabled(in.Global.Forced))
	deflt = rep.filterGlobal(in, enabled(in.Global.Default))
	gdef = in.Global.DefaultAction
	if gdef == "" {
		gdef = ActionDirect
	}
	if reason := in.familyConflict(gdef); reason != "" {
		rep.GlobalNotes = append(rep.GlobalNotes, "全局默认出站："+reason+"，本服务器改为直连")
		gdef = ActionDirect
	}
	return forced, deflt, gdef
}

// nodeLayer trims a node's own rules and default to what the server applies.
func (in CompileInput) nodeLayer(n *NodeRef, rep *Report) {
	if !in.NodeRules {
		n.Rules, n.Default = nil, ""
		return
	}
	n.Rules = enabled(n.Rules)
	if n.Chained() {
		// Plan 177: the chain replaces every non-block route of the node.
		n.Rules, n.Default = blockOnly(n.Rules), ""
	}
	if ip, site := RulesUseGeo(n.Rules); (ip && !in.GeoIP) || (site && !in.GeoSite) {
		rep.note(n.ID, "该服务器没有 geo 数据，使用 geoip / geosite 的节点规则未生效")
		n.Rules = nil
	}
	kept := []Rule{}
	for _, r := range n.Rules {
		if reason := in.familyConflict(r.Action); reason != "" {
			rep.note(n.ID, fmt.Sprintf("规则「%s」：%s，未生效", r.Name, reason))
			continue
		}
		kept = append(kept, r)
	}
	n.Rules = kept
	if reason := in.familyConflict(n.Default); reason != "" {
		rep.note(n.ID, "节点默认出站："+reason+"，改为跟随上级")
		n.Default = ""
	}
}

// nodeDefault: node default > profile default (pid != 0) > global default.
func nodeDefault(n NodeRef, pid int64, profiles map[int64]Profile, gdef string) (string, int) {
	def, layer := ActionDirect, layerServer
	switch {
	case n.Default != "":
		def, layer = n.Default, layerNode
	case pid != 0:
		def = profiles[pid].DefaultAction
	default:
		def, layer = gdef, layerGlobal
	}
	if def == "" {
		def = ActionDirect
	}
	return def, layer
}

// Default sources reported by EffectiveDefault.
const (
	DefaultFromNode   = "node"
	DefaultFromServer = "server"
	DefaultFromGlobal = "global"
)

// EffectiveDefault resolves the default outbound of a node (node == nil: of
// the server, i.e. a node without own rules) exactly like CompileLayers, and
// whether any rule layer (global rules, node rules, profile rules) routes
// traffic to another outbound than that default. Block-only rules, the
// built-in anti-abuse rules (SMTP/BT) and rules whose action is the default
// itself (plan 333: e.g. 「放行谷歌/苹果」 → 直连-强制ipv4 under a 强制 IPv4
// default, which only exempts them from a block rule) do not count.
func (in CompileInput) EffectiveDefault(node *NodeRef) (action, from string, rules bool) {
	rep := Report{NodeNotes: map[int64][]string{}}
	forced, deflt, gdef := in.globalLayer(&rep)
	var n NodeRef
	if node != nil {
		n = *node
		in.nodeLayer(&n, &rep)
	}
	pid := EffectiveProfile(in.ServerProfileID, n.Override)
	def, layer := nodeDefault(n, pid, in.Profiles, gdef)
	rules = routesElsewhere(forProtocol(forced, n.Protocol), def) || routesElsewhere(forProtocol(deflt, n.Protocol), def) || routesElsewhere(n.Rules, def)
	if p, ok := in.Profiles[pid]; pid != 0 && ok {
		rules = rules || routesElsewhere(forProtocol(enabled(p.Rules), n.Protocol), def)
	}
	switch layer {
	case layerNode:
		from = DefaultFromNode
	case layerGlobal:
		from = DefaultFromGlobal
	default:
		from = DefaultFromServer
	}
	return def, from, rules
}

// forProtocol keeps the rules that cover a node of this protocol (plan 149;
// "" = server label / unknown node: every rule).
func forProtocol(rules []Rule, protocol string) []Rule {
	if protocol == "" {
		return rules
	}
	out := []Rule{}
	for _, r := range rules {
		if RuleAppliesTo(r, protocol) {
			out = append(out, r)
		}
	}
	return out
}

// routesElsewhere: some rule sends matching traffic to another outbound than
// the default def. Pure block rules (e.g. 屏蔽大陆 IP, 屏蔽发信端口) only filter,
// and a rule to def itself (an exemption placed before a block rule) changes
// nothing about where allowed traffic leaves.
func routesElsewhere(rules []Rule, def string) bool {
	for _, r := range rules {
		if r.Enabled && r.Action != ActionBlock && !sameAction(r.Action, def) {
			return true
		}
	}
	return false
}

// sameAction compares two rule actions ("" = direct).
func sameAction(a, b string) bool {
	if a == "" {
		a = ActionDirect
	}
	if b == "" {
		b = ActionDirect
	}
	return a == b
}

// EffectiveLabel is the read-only outbound summary users see for a server
// (node == nil) or one node: the default outbound, e.g. 「强制 IPv4」 / 「WARP」,
// or 「链式代理」 for a chained node. Plan 333: rules never turn it into
// 「按规则分流」 any more (users found it meaningless; the rules themselves are
// listed in 设置路由 / 出站与路由); EffectiveRouted keeps that fact for admins.
func (in CompileInput) EffectiveLabel(node *NodeRef) string {
	label, _ := in.EffectiveOutbound(node)
	return label
}

// EffectiveRouted: some rule sends part of the traffic to another outbound
// than the one EffectiveLabel names (admin-only hint).
func (in CompileInput) EffectiveRouted(node *NodeRef) bool {
	_, routed := in.EffectiveOutbound(node)
	return routed
}

// EffectiveOutbound = EffectiveLabel + EffectiveRouted in one resolve.
func (in CompileInput) EffectiveOutbound(node *NodeRef) (label string, routed bool) {
	if node != nil && node.Chained() {
		return ChainRuleName, false
	}
	pid := in.ServerProfileID
	if node != nil {
		pid = EffectiveProfile(pid, node.Override)
	}
	if _, ok := in.Profiles[pid]; pid != 0 && !ok {
		return "直连", false // unknown profile: as Label always showed
	}
	action, _, rules := in.EffectiveDefault(node)
	return ActionLabel(action, in.Outbounds), rules
}

// filterGlobal drops global rules this server cannot carry (geo data, IP
// family of a forced outbound) and records why.
func (r *Report) filterGlobal(in CompileInput, rules []Rule) []Rule {
	out := []Rule{}
	for _, rule := range rules {
		if ip, site := RulesUseGeo([]Rule{rule}); (ip && !in.GeoIP) || (site && !in.GeoSite) {
			r.GlobalNotes = append(r.GlobalNotes, fmt.Sprintf("全局规则「%s」：该服务器没有 geo 数据，未生效", rule.Name))
			continue
		}
		if reason := in.familyConflict(rule.Action); reason != "" {
			r.GlobalNotes = append(r.GlobalNotes, fmt.Sprintf("全局规则「%s」：%s，未生效", rule.Name, reason))
			continue
		}
		out = append(out, rule)
	}
	return out
}

// familyConflict reports a template forcing an IP family the server lacks.
// WARP brings its own addresses (checked when resolving the account).
func (in CompileInput) familyConflict(action string) string {
	id, ok := ActionOutbound(action)
	if !ok {
		return ""
	}
	o, ok := in.Outbounds[id]
	if !ok || o.Type == TypeWarp {
		return ""
	}
	switch {
	case o.IPVersion == "force_ipv4" && in.NoIPv4:
		return fmt.Sprintf("出站「%s」强制 IPv4，但该服务器未检测到 IPv4 地址", o.Name)
	case o.IPVersion == "force_ipv6" && in.NoIPv6:
		return fmt.Sprintf("出站「%s」强制 IPv6，但该服务器未检测到 IPv6 地址", o.Name)
	}
	return ""
}

func toPlanRule(r Rule) PlanRule {
	return PlanRule{Name: r.Name, Domain: r.Domains, IP: r.IPs, Port: r.Ports, SourceIP: r.SourceIPs, SourcePort: r.SourcePorts, Network: r.Network, Protocol: r.Protocols}
}

// mergeLists interleaves rule lists with disjoint scopes. Any interleaving
// that keeps each list's own order is equivalent; heads shared by 2+ lists are
// emitted first and merged into one rule.
func mergeLists(lists [][]groupRule) []groupRule {
	out := []groupRule{}
	heads := make([]int, len(lists))
	for {
		counts := map[string]int{}
		order := []string{}
		for i, list := range lists {
			if heads[i] < len(list) {
				k := list[heads[i]].key
				if counts[k] == 0 {
					order = append(order, k)
				}
				counts[k]++
			}
		}
		if len(order) == 0 {
			return out
		}
		pick := order[0]
		for _, k := range order {
			if counts[k] > 1 {
				pick = k
				break
			}
		}
		var merged *groupRule
		tagSet := map[string]bool{}
		for i, list := range lists {
			if heads[i] < len(list) && list[heads[i]].key == pick {
				g := list[heads[i]]
				if merged == nil {
					merged = &g
				}
				for _, t := range g.tags {
					tagSet[t] = true
				}
				heads[i]++
				if counts[pick] == 1 {
					break
				}
			}
		}
		g := *merged
		g.rule.InboundTags = nil
		for t := range tagSet {
			g.rule.InboundTags = append(g.rule.InboundTags, t)
		}
		sort.Strings(g.rule.InboundTags)
		out = append(out, g)
	}
}

func defaultRuleName(layer int) string {
	switch layer {
	case layerNode:
		return "节点默认出站"
	case layerGlobal:
		return "全局默认出站"
	}
	return "默认出站"
}

func compilePlan(in CompileInput, nodes []NodeRef, forced, deflt []Rule, gdef string) (*Plan, []string, map[int64]string, error) {
	plan := &Plan{Version: Version, AllowCoreRestart: in.AllowCoreRestart, Outbounds: []PlanOutbound{}, Rules: []PlanRule{}}
	layers := []int{}
	emit := func(g groupRule) {
		plan.Rules = append(plan.Rules, g.rule)
		layers = append(layers, g.layer)
	}
	type groupKey struct {
		pid   int64
		layer int
		def   string
	}
	groups := map[groupKey][]string{}
	nodeTag := map[int64]string{}
	tagProto := map[string]string{}
	allTags := []string{}
	// Plan 177: chained nodes keep only the block rules of each layer (their
	// profile's in chainGroups) and get no default rule; their catch-all
	// chain rule comes after everything else.
	chained := map[string]bool{}
	chainGroups := map[int64][]string{}
	for _, n := range nodes {
		nodeTag[n.ID] = n.Tag
		tagProto[n.Tag] = n.Protocol
		allTags = append(allTags, n.Tag)
		pid := EffectiveProfile(in.ServerProfileID, n.Override)
		if n.Chained() {
			chained[n.Tag] = true
			if pid != 0 {
				chainGroups[pid] = append(chainGroups[pid], n.Tag)
			}
			continue
		}
		def, layer := nodeDefault(n, pid, in.Profiles, gdef)
		if pid == 0 && def == ActionDirect {
			continue
		}
		k := groupKey{pid, layer, def}
		groups[k] = append(groups[k], n.Tag)
	}
	sort.Strings(allTags)
	// Plan 149 「节点协议」: a scoped rule covers only the landing nodes with
	// one of its protocols (never chain copies); empty scope = unchanged.
	scoped := func(r Rule, tags []string) []string {
		if len(r.InboundProtocols) == 0 {
			return tags
		}
		out := []string{}
		for _, t := range tags {
			if p, ok := tagProto[t]; ok && RuleAppliesTo(r, p) && p != "" {
				out = append(out, t)
			}
		}
		return out
	}
	// routed: the tags a non-block rule may cover (chained nodes excluded).
	routed := func(action string, tags []string) []string {
		if action == ActionBlock || len(chained) == 0 {
			return tags
		}
		out := []string{}
		for _, t := range tags {
			if !chained[t] {
				out = append(out, t)
			}
		}
		return out
	}
	// Chained nodes' profiles contribute their block rules only; a blockOnly
	// group is keyed apart from the normal groups of the same profile.
	for pid, tags := range chainGroups {
		groups[groupKey{pid, layerChainBlocks, ActionDirect}] = tags
	}
	keys := make([]groupKey, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.pid != b.pid {
			return a.pid < b.pid
		}
		if a.layer != b.layer {
			return a.layer < b.layer
		}
		return a.def < b.def
	})
	// With 全局·默认 rules the defaults go after them, in their own block.
	separate := len(deflt) > 0
	var lists [][]groupRule
	var defaults []groupRule
	referenced := map[int64]bool{}
	refer := func(action string) string {
		target, id := actionTarget(action)
		if id > 0 {
			referenced[id] = true
		}
		return target
	}
	for _, k := range keys {
		tags := groups[k]
		sort.Strings(tags)
		var list []groupRule
		if k.pid != 0 {
			p, ok := in.Profiles[k.pid]
			if !ok {
				return nil, nil, nil, fmt.Errorf("路由方案 %d 不存在", k.pid)
			}
			abuse := in.Abuse && AbuseOn(k.pid, in.Profiles)
			inGroup := map[string]bool{}
			for _, t := range tags {
				inGroup[t] = true
			}
			for _, r := range p.Rules {
				if !r.Enabled || (abuse && in.AbuseOff.On(AbuseDuplicateOf(r))) || (k.layer == layerChainBlocks && r.Action != ActionBlock) {
					// A profile rule that only repeats a default rule (e.g. the
					// 「屏蔽 BT」 preset) is already covered right after safety.
					continue
				}
				scope := tags
				if len(r.LandingNodeIDs) > 0 {
					scope = nil
					for _, id := range r.LandingNodeIDs {
						if t := nodeTag[id]; t != "" && inGroup[t] {
							scope = append(scope, t)
						}
					}
					if len(scope) == 0 {
						continue
					}
				}
				if scope = scoped(r, scope); len(scope) == 0 {
					continue
				}
				pr := toPlanRule(r)
				pr.Outbound = refer(r.Action)
				list = append(list, groupRule{key: ruleKey(pr), rule: pr, tags: scope, layer: layerServer})
			}
		}
		if k.def != ActionDirect && k.layer != layerChainBlocks {
			pr := PlanRule{Name: defaultRuleName(k.layer), Outbound: refer(k.def)}
			if k.layer == layerGlobal && in.Markers {
				pr.Builtin = BuiltinGlobal
			}
			g := groupRule{key: layerKey(k.layer, pr), rule: pr, tags: tags, layer: k.layer}
			if separate {
				defaults = append(defaults, g)
			} else {
				list = append(list, g)
			}
		}
		if len(list) > 0 {
			lists = append(lists, list)
		}
	}
	// Layer 2: 全局·强制 over every node, and over chain copies when the agent
	// renders forced rules before the chain rules.
	forcedTags := append([]string(nil), allTags...)
	if in.Markers {
		forcedTags = append(forcedTags, in.ChainTags...)
		sort.Strings(forcedTags)
	}
	if len(forcedTags) > 0 {
		for _, r := range forced {
			tags := routed(r.Action, scoped(r, forcedTags))
			if len(tags) == 0 {
				continue
			}
			pr := toPlanRule(r)
			pr.Outbound = refer(r.Action)
			pr.InboundTags = append([]string(nil), tags...)
			if in.Markers {
				pr.Builtin = BuiltinForced
			}
			emit(groupRule{rule: pr, layer: layerForced})
		}
	}
	// Layer 3: node rules. Identical leading rules of different nodes merge,
	// so a category several owners pick is streamed into the Core once.
	ordered := append([]NodeRef(nil), nodes...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	var nodeLists [][]groupRule
	for _, n := range ordered {
		var list []groupRule
		for _, r := range n.Rules {
			pr := toPlanRule(r)
			pr.Outbound = refer(r.Action)
			list = append(list, groupRule{key: layerKey(layerNode, pr), rule: pr, tags: []string{n.Tag}, layer: layerNode})
		}
		if len(list) > 0 {
			nodeLists = append(nodeLists, list)
		}
	}
	for _, g := range mergeLists(nodeLists) {
		emit(g)
	}
	// Layer 4 (with the defaults when there is no 全局·默认): server profiles.
	for _, g := range mergeLists(lists) {
		emit(g)
	}
	// Layer 5: 全局·默认 over every non-chain node.
	if len(allTags) > 0 {
		for _, r := range deflt {
			tags := routed(r.Action, scoped(r, allTags))
			if len(tags) == 0 {
				continue
			}
			pr := toPlanRule(r)
			pr.Outbound = refer(r.Action)
			pr.InboundTags = append([]string(nil), tags...)
			if in.Markers {
				pr.Builtin = BuiltinGlobal
			}
			emit(groupRule{rule: pr, layer: layerGlobal})
		}
	}
	// Layer 6 after 全局·默认: one rule per distinct default.
	if separate {
		index := map[string]int{}
		var merged []groupRule
		for _, g := range defaults {
			if i, ok := index[g.key]; ok {
				merged[i].tags = append(merged[i].tags, g.tags...)
				continue
			}
			index[g.key] = len(merged)
			g.tags = append([]string(nil), g.tags...)
			merged = append(merged, g)
		}
		// Node defaults, then server profile defaults, then the global one.
		rank := map[int]int{layerNode: 0, layerServer: 1, layerGlobal: 2}
		sort.SliceStable(merged, func(i, j int) bool { return rank[merged[i].layer] < rank[merged[j].layer] })
		for _, g := range merged {
			sort.Strings(g.tags)
			g.rule.InboundTags = g.tags
			emit(g)
		}
	}
	layered := false
	for _, l := range layers {
		layered = layered || l != layerServer
	}
	var warnings []string
	if in.Abuse {
		var abuseTags []string
		for _, n := range nodes {
			if AbuseOn(EffectiveProfile(in.ServerProfileID, n.Override), in.Profiles) {
				abuseTags = append(abuseTags, n.Tag)
			}
		}
		if in.Builtin && AbuseOn(in.ServerProfileID, in.Profiles) {
			abuseTags = append(abuseTags, in.ChainTags...)
		}
		// Only the default rules switched on globally (plan 140).
		defaults := AbuseRules(in.AbuseOff)
		if len(abuseTags) > 0 && len(defaults) > 0 {
			sort.Strings(abuseTags)
			if len(plan.Rules)+len(defaults) > MaxPlanRules {
				if layered {
					// Global and node rules never push the defaults out.
					return nil, nil, nil, limitError{fmt.Sprintf("同一服务器的规则合计最多 %d 条", MaxPlanRules)}
				}
				// Never turn a valid plan into a rejected one (which would
				// block nodes): skip the defaults and say so.
				warnings = append(warnings, "该服务器的规则数已满，内置防滥用规则（屏蔽 "+strings.Join(AbuseRuleNames(in.AbuseOff), " / ")+"）未下发")
			} else {
				for i := range defaults {
					defaults[i].InboundTags = append([]string(nil), abuseTags...)
					if in.Builtin {
						defaults[i].Builtin = BuiltinAbuse
					}
				}
				plan.Rules = append(defaults, plan.Rules...)
				layers = append(make([]int, len(defaults)), layers...)
			}
		}
	}
	// Plan 316: the vendor rule goes in front of everything (also the 防滥用
	// defaults), so no layer, allow rule or user rule comes before it.
	if in.Abuse && in.Vendor != nil && len(in.Vendor.Domains) > 0 {
		set := map[string]bool{}
		for _, n := range nodes {
			set[n.Tag] = true
		}
		if in.Builtin {
			for _, t := range in.ChainTags {
				set[t] = true
			}
		}
		tags := make([]string, 0, len(set))
		for t := range set {
			tags = append(tags, t)
		}
		sort.Strings(tags)
		if len(tags) > 0 {
			if len(plan.Rules)+1 > MaxPlanRules {
				if layered {
					return nil, nil, nil, limitError{fmt.Sprintf("同一服务器的规则合计最多 %d 条", MaxPlanRules)}
				}
				warnings = append(warnings, "该服务器的规则数已满，内置规则「屏蔽本机厂商官网」未下发")
			} else {
				r := VendorPlanRule(*in.Vendor)
				r.InboundTags = tags
				switch {
				case in.VendorMarker:
					r.Builtin = BuiltinVendor
				case in.Builtin:
					r.Builtin = BuiltinAbuse
				}
				plan.Rules = append([]PlanRule{r}, plan.Rules...)
				layers = append([]int{layerServer}, layers...)
			}
		}
	}
	// Resolve templates actually referenced. Failures route to block, except
	// in global layers, which fall back to direct (never block traffic).
	ids := make([]int64, 0, len(referenced))
	for id := range referenced {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	failed := map[string]bool{}
	var failures []error
	var failedIDs []int64
	for _, id := range ids {
		o, err := in.Resolve(id)
		if err != nil {
			failed[OutboundTag(id)] = true
			failures = append(failures, err)
			failedIDs = append(failedIDs, id)
			continue
		}
		o.Tag = OutboundTag(id)
		plan.Outbounds = append(plan.Outbounds, o)
	}
	globalRef, otherRef := map[string]bool{}, map[string]bool{}
	for i := range plan.Rules {
		tag := plan.Rules[i].Outbound
		if !failed[tag] {
			continue
		}
		if layers[i] == layerForced || layers[i] == layerGlobal {
			globalRef[tag] = true
			plan.Rules[i].Outbound = ActionDirect
		} else {
			otherRef[tag] = true
			plan.Rules[i].Outbound = ActionBlock
		}
	}
	for i, id := range failedIDs {
		tag := OutboundTag(id)
		if otherRef[tag] || !globalRef[tag] {
			warnings = append(warnings, failures[i].Error())
		}
		if globalRef[tag] {
			reason := strings.TrimSuffix(failures[i].Error(), "，使用它的流量暂时封锁")
			warnings = append(warnings, "全局规则："+reason+"，全局规则中使用它的流量暂时改为直连")
		}
	}
	chainNotes := in.appendChainRules(plan, nodes)
	// Limits and capabilities.
	items, geoBytes := 0, 0
	for _, r := range plan.Rules {
		ip, site := usesGeo(r.IP, r.SourceIP)
		_, site2 := usesGeo(r.Domain)
		if ip && !in.GeoIP {
			return nil, warnings, nil, errors.New("该服务器没有 geoip 数据，不能使用 geoip 规则")
		}
		if (site || site2) && !in.GeoSite {
			return nil, warnings, nil, errors.New("该服务器没有 geosite 数据，不能使用 geosite 规则")
		}
		rr := Rule{Domains: r.Domain, IPs: r.IP, SourceIPs: r.SourceIP, Protocols: r.Protocol, Ports: r.Port, SourcePorts: r.SourcePort}
		items += RuleItems(rr)
		geoBytes += RuleGeoBytes(rr)
	}
	switch {
	case len(plan.Outbounds) > MaxPlanOutbounds:
		return nil, warnings, nil, limitError{fmt.Sprintf("同一服务器最多使用 %d 个出站模板", MaxPlanOutbounds)}
	case len(plan.Rules) > MaxPlanRules:
		return nil, warnings, nil, limitError{fmt.Sprintf("同一服务器的规则合计最多 %d 条", MaxPlanRules)}
	case items > MaxPlanItems:
		return nil, warnings, nil, limitError{fmt.Sprintf("同一服务器的匹配条目合计最多 %d 条", MaxPlanItems)}
	case geoBytes > MaxPlanGeoBytes:
		return nil, warnings, nil, limitError{"同一服务器上的 geo 分类合计过大（超过 3 MiB），请让节点使用同一个方案或改用更小的分类"}
	}
	return plan, warnings, chainNotes, nil
}

// appendChainRules adds the chained nodes' catch-all rules (plan 177) after
// every other rule, so all block rules covering them match first. Identical
// external nodes share one outbound; outbounds beyond the server's room
// (MaxPlanOutbounds, earliest node first) and unusable chains block the node
// instead (fail closed, never direct). It returns why nodes are blocked.
func (in CompileInput) appendChainRules(plan *Plan, nodes []NodeRef) map[int64]string {
	ordered := append([]NodeRef(nil), nodes...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	var order []string
	outs := map[string]PlanOutbound{}
	scopes := map[string][]string{}
	var blocked []string
	notes := map[int64]string{}
	for _, n := range ordered {
		if !n.Chained() {
			continue
		}
		if n.Chain == nil || n.ChainErr != "" {
			blocked = append(blocked, n.Tag)
			notes[n.ID] = n.ChainErr
			continue
		}
		o := *n.Chain
		o.Tag = ChainOutboundTag(o)
		if _, ok := outs[o.Tag]; !ok {
			if len(plan.Outbounds)+len(order) >= MaxPlanOutbounds {
				blocked = append(blocked, n.Tag)
				notes[n.ID] = fmt.Sprintf("该服务器的出站已满（每台服务器最多 %d 个不同的出站），链式代理未生效，本节点的流量暂时封锁", MaxPlanOutbounds)
				continue
			}
			outs[o.Tag] = o
			order = append(order, o.Tag)
		}
		scopes[o.Tag] = append(scopes[o.Tag], n.Tag)
	}
	for _, tag := range order {
		plan.Outbounds = append(plan.Outbounds, outs[tag])
		tags := scopes[tag]
		sort.Strings(tags)
		plan.Rules = append(plan.Rules, PlanRule{Name: ChainRuleName, InboundTags: tags, Outbound: tag})
	}
	if len(blocked) > 0 {
		sort.Strings(blocked)
		plan.Rules = append(plan.Rules, PlanRule{Name: ChainBlockRuleName, InboundTags: blocked, Outbound: ActionBlock})
	}
	if len(notes) == 0 {
		return nil
	}
	return notes
}

// Label is the read-only summary shown to users, e.g. 「出站：WARP」: the
// profile's default outbound (plan 333: rules no longer make it 「按规则分流」).
func Label(profileID int64, profiles map[int64]Profile, outbounds map[int64]Outbound) string {
	p, ok := profiles[profileID]
	if profileID == 0 || !ok {
		return "直连"
	}
	return ActionLabel(p.DefaultAction, outbounds)
}

// ActionLabel names an action without revealing upstream details.
func ActionLabel(action string, outbounds map[int64]Outbound) string {
	switch action {
	case ActionDirect, "":
		return "直连"
	case ActionBlock:
		return "封锁"
	}
	id, _ := ActionOutbound(action)
	o, ok := outbounds[id]
	if !ok {
		return "直连"
	}
	switch o.Type {
	case TypeWarp:
		return "WARP"
	case TypeProxy:
		return "代理"
	case TypeLandingNode:
		return "FLVX 落地"
	}
	switch o.IPVersion {
	case "force_ipv4":
		return "强制 IPv4"
	case "force_ipv6":
		return "强制 IPv6"
	}
	return "直连"
}

// BlockPlan is the fail-closed fallback when a server's plan cannot be
// compiled at sync time: nodes that were meant to follow a profile are blocked
// instead of silently leaving through the default outbound.
func BlockPlan(tags []string, allowRestart bool) *Plan {
	if len(tags) == 0 {
		return nil
	}
	sorted := append([]string(nil), tags...)
	sort.Strings(sorted)
	return &Plan{Version: Version, AllowCoreRestart: allowRestart, Outbounds: []PlanOutbound{}, Rules: []PlanRule{{Name: "出站与路由异常，暂停转发", InboundTags: sorted, Outbound: ActionBlock}}}
}
