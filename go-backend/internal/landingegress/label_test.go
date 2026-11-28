package landingegress

import "testing"

// Plan 139: labels follow CompileLayers' precedence (node default > profile
// default > 全局默认出站, IP-family fallback to direct). Plan 333: the label is
// always the default outbound (never 「按规则分流」); routed = some rule sends
// traffic to another outbound than that default.
func TestEffectiveLabelPrecedence(t *testing.T) {
	outbounds := map[int64]Outbound{
		1: {ID: 1, Name: "直连-强制ipv4出站", Type: TypeDirect, IPVersion: "force_ipv4"},
		2: {ID: 2, Name: "代理", Type: TypeProxy},
		3: {ID: 3, Name: "仅 v6", Type: TypeDirect, IPVersion: "force_ipv6"},
		5: {ID: 5, Name: "WARP", Type: TypeWarp},
	}
	profiles := map[int64]Profile{
		7: {ID: 7, Name: "WARP 默认", DefaultAction: "outbound:5"},
		8: {ID: 8, Name: "分流", DefaultAction: ActionDirect, Rules: []Rule{{ID: "r", Name: "r", Enabled: true, Ports: "443", Action: "outbound:5"}}},
	}
	base := func() CompileInput {
		return CompileInput{Profiles: profiles, Outbounds: outbounds, Layers: true, NodeRules: true, Abuse: true, GeoIP: true, GeoSite: true,
			Global: &Global{DefaultAction: "outbound:1"}}
	}
	rule := Rule{ID: "x", Name: "x", Enabled: true, Ports: "25", Action: ActionBlock}
	routed := Rule{ID: "y", Name: "y", Enabled: true, Domains: []string{"example.com"}, Action: "outbound:2"}
	allow := Rule{ID: "g", Name: "放行谷歌/苹果", Enabled: true, Domains: []string{"geosite:google@cn", "geosite:apple@cn"}, Action: "outbound:1"}
	cnBlock := Rule{ID: "c", Name: "屏蔽大陆网站", Enabled: true, Domains: []string{"geosite:cn"}, Action: ActionBlock}
	cases := []struct {
		name   string
		in     func() CompileInput
		node   *NodeRef
		want   string
		from   string
		routed bool
	}{
		{"global default ipv4", base, nil, "强制 IPv4", DefaultFromGlobal, false},
		{"no global layer", func() CompileInput { in := base(); in.Global = &Global{}; return in }, nil, "直连", DefaultFromGlobal, false},
		{"layers not ready", func() CompileInput { in := base(); in.Layers = false; return in }, nil, "直连", DefaultFromGlobal, false},
		{"server lacks ipv4 → direct", func() CompileInput { in := base(); in.NoIPv4 = true; return in }, nil, "直连", DefaultFromGlobal, false},
		{"global proxy", func() CompileInput { in := base(); in.Global.DefaultAction = "outbound:2"; return in }, nil, "代理", DefaultFromGlobal, false},
		{"profile default wins over global", func() CompileInput { in := base(); in.ServerProfileID = 7; return in }, nil, "WARP", DefaultFromServer, false},
		{"profile rules", func() CompileInput { in := base(); in.ServerProfileID = 8; return in }, nil, "直连", DefaultFromServer, true},
		{"global forced block rule only filters", func() CompileInput { in := base(); in.Global.Forced = []Rule{rule}; return in }, nil, "强制 IPv4", DefaultFromGlobal, false},
		{"global forced routing rule", func() CompileInput { in := base(); in.Global.Forced = []Rule{routed}; return in }, nil, "强制 IPv4", DefaultFromGlobal, true},
		{"global default routing rule", func() CompileInput { in := base(); in.Global.Default = []Rule{routed}; return in }, nil, "强制 IPv4", DefaultFromGlobal, true},
		{"profile with block rules only", func() CompileInput {
			in := base()
			in.Profiles = map[int64]Profile{9: {ID: 9, Name: "封锁", DefaultAction: "outbound:5", Rules: []Rule{rule}}}
			in.ServerProfileID = 9
			return in
		}, nil, "WARP", DefaultFromServer, false},
		{"disabled global rule ignored", func() CompileInput {
			in := base()
			off := rule
			off.Enabled = false
			in.Global.Forced = []Rule{off}
			return in
		}, nil, "强制 IPv4", DefaultFromGlobal, false},
		{"abuse switches do not count", func() CompileInput { in := base(); in.AbuseOff = AbuseSwitches{}; return in }, nil, "强制 IPv4", DefaultFromGlobal, false},
		{"node follows global", base, &NodeRef{ID: 1}, "强制 IPv4", DefaultFromGlobal, false},
		{"node default wins", base, &NodeRef{ID: 1, Default: "outbound:2"}, "代理", DefaultFromNode, false},
		{"node default ignored when node rules not ready", func() CompileInput { in := base(); in.NodeRules = false; return in }, &NodeRef{ID: 1, Default: "outbound:2"}, "强制 IPv4", DefaultFromGlobal, false},
		{"node default family conflict follows upper", func() CompileInput { in := base(); in.NoIPv6 = true; return in }, &NodeRef{ID: 1, Default: "outbound:3"}, "强制 IPv4", DefaultFromGlobal, false},
		{"node routing rules", base, &NodeRef{ID: 1, Rules: []Rule{routed}}, "强制 IPv4", DefaultFromGlobal, true},
		{"node block rules only", base, &NodeRef{ID: 1, Rules: []Rule{rule}}, "强制 IPv4", DefaultFromGlobal, false},
		{"node profile override", base, &NodeRef{ID: 1, Override: ptr(7)}, "WARP", DefaultFromServer, false},
		{"node override to default follows global", func() CompileInput { in := base(); in.ServerProfileID = 7; return in }, &NodeRef{ID: 1, Override: ptr(0)}, "强制 IPv4", DefaultFromGlobal, false},
		{"unknown profile", func() CompileInput { in := base(); in.ServerProfileID = 99; return in }, nil, "直连", "", false},
		// Plan 333 (prod 11-28): global default 直连-强制ipv4 + forced 「放行谷歌/苹果」
		// (geosite google@cn / apple@cn → the same outbound:1, only there to exempt
		// them from 屏蔽大陆网站) is not a split: 强制 IPv4, not routed.
		{"allow rule to the default outbound", func() CompileInput { in := base(); in.Global.Forced = []Rule{allow, cnBlock}; return in }, nil, "强制 IPv4", DefaultFromGlobal, false},
		{"allow rule to the default outbound (node)", func() CompileInput { in := base(); in.Global.Forced = []Rule{allow, cnBlock}; return in }, &NodeRef{ID: 1, Protocol: "ss2022"}, "强制 IPv4", DefaultFromGlobal, false},
		{"allow rule + real split", func() CompileInput {
			in := base()
			in.Global.Forced = []Rule{allow, cnBlock}
			in.Global.Default = []Rule{routed}
			return in
		}, nil, "强制 IPv4", DefaultFromGlobal, true},
		// The same rule is a split for a node whose own default is another outbound.
		{"allow rule vs node default", func() CompileInput { in := base(); in.Global.Forced = []Rule{allow}; return in }, &NodeRef{ID: 1, Default: "outbound:2"}, "代理", DefaultFromNode, true},
		// A profile rule to the profile's own default is not a split either.
		{"profile rule to its default", func() CompileInput {
			in := base()
			in.Profiles = map[int64]Profile{9: {ID: 9, Name: "WARP", DefaultAction: "outbound:5", Rules: []Rule{{ID: "w", Name: "w", Enabled: true, Ports: "443", Action: "outbound:5"}}}}
			in.ServerProfileID = 9
			return in
		}, nil, "WARP", DefaultFromServer, false},
		// "" and direct are the same action.
		{"direct rule under a direct default", func() CompileInput {
			in := base()
			in.Global.DefaultAction = ""
			in.Global.Forced = []Rule{{ID: "d", Name: "d", Enabled: true, Ports: "80", Action: ActionDirect}}
			return in
		}, nil, "直连", DefaultFromGlobal, false},
		// Plan 177: a chained node stays 链式代理 whatever the rules say.
		{"chained node", func() CompileInput { in := base(); in.Global.Default = []Rule{routed}; return in }, &NodeRef{ID: 1, ChainErr: "chained"}, ChainRuleName, "", false},
	}
	for _, c := range cases {
		in := c.in()
		if got := in.EffectiveLabel(c.node); got != c.want {
			t.Errorf("%s: label %q want %q", c.name, got, c.want)
		}
		if label, routed := in.EffectiveOutbound(c.node); label != c.want || routed != c.routed {
			t.Errorf("%s: outbound %q routed %v want %q %v", c.name, label, routed, c.want, c.routed)
		}
		if got := in.EffectiveRouted(c.node); got != c.routed {
			t.Errorf("%s: routed %v want %v", c.name, got, c.routed)
		}
		if got := in.EffectiveLabel(c.node); got == "按规则分流" {
			t.Errorf("%s: label 按规则分流", c.name)
		}
		if c.from == "" {
			continue
		}
		if _, from, _ := in.EffectiveDefault(c.node); from != c.from {
			t.Errorf("%s: from %q want %q", c.name, from, c.from)
		}
	}
}

// The label and the compiled plan agree on the global default.
func TestEffectiveDefaultMatchesPlan(t *testing.T) {
	in := CompileInput{Outbounds: map[int64]Outbound{1: {ID: 1, Type: TypeDirect, IPVersion: "force_ipv4"}}, Layers: true, NodeRules: true,
		Global: &Global{DefaultAction: "outbound:1"}, Nodes: []NodeRef{{ID: 7, Tag: "flvxl-7"}},
		Resolve: func(id int64) (PlanOutbound, error) {
			return PlanOutbound{Tag: OutboundTag(id), Type: "direct", IPVersion: "force_ipv4"}, nil
		}}
	plan, _, err := CompileLayers(in)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range plan.Rules {
		if r.Outbound == OutboundTag(1) && len(r.InboundTags) == 1 && r.InboundTags[0] == "flvxl-7" {
			found = true
		}
	}
	action, _, _ := in.EffectiveDefault(&in.Nodes[0])
	if !found || action != "outbound:1" {
		t.Fatalf("plan rule %v, label action %q", found, action)
	}
	in.NoIPv4 = true
	plan, _, _ = CompileLayers(in)
	if action, _, _ := in.EffectiveDefault(&in.Nodes[0]); action != ActionDirect || (plan != nil && plan.Active()) {
		t.Fatalf("family fallback: action %q plan %+v", action, plan)
	}
}
