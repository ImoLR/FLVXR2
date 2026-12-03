package handler

import (
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestLeiKwanAllowedSet(t *testing.T) {
	if got := lkParseAllowed(""); got != nil {
		t.Fatalf("empty: %v", got)
	}
	if got := lkParseAllowed("bad"); got != nil {
		t.Fatalf("bad: %v", got)
	}
	if got := lkParseAllowed("[60,58,60,0,-1]"); len(got) != 2 || got[0] != 58 || got[1] != 60 {
		t.Fatalf("normalised: %v", got)
	}
	// exactly the 主入口 = '' (the set follows the 主入口)
	if s := lkAllowedString([]int64{58}, 58); s != "" {
		t.Fatalf("main only: %q", s)
	}
	if s := lkAllowedString(nil, 58); s != "" {
		t.Fatalf("nil: %q", s)
	}
	if s := lkAllowedString([]int64{60}, 58); s != "[58,60]" {
		t.Fatalf("main added: %q", s)
	}
	g := model.LeiKwanGrant{MainEntryNodeID: 61}
	if a := lkGrantAllowed(g); len(a) != 1 || a[0] != 61 {
		t.Fatalf("default: %v", a)
	}
	g.AllowedEntries = "[58,60]"
	if a := lkGrantAllowed(g); len(a) != 3 || !lkIDIn(a, 61) {
		t.Fatalf("main always in: %v", a)
	}
}

func TestLeiKwanExpiryEarlier(t *testing.T) {
	cases := []struct {
		user, grant, at int64
		by              string
	}{
		{0, 0, 0, ""},
		{100, 0, 100, "account"},
		{0, 200, 200, "grant"},
		{100, 200, 100, "account"},
		{300, 200, 200, "grant"},
		{200, 200, 200, "account"},
	}
	for _, c := range cases {
		if at, by := lkExpiry(c.user, c.grant); at != c.at || by != c.by {
			t.Fatalf("lkExpiry(%d,%d) = %d %q, want %d %q", c.user, c.grant, at, by, c.at, c.by)
		}
	}
}

func TestLeiKwanGrantLimitBlocks(t *testing.T) {
	now := time.Now().UnixMilli()
	ok := model.User{Status: 1, Flow: 999}
	if r := leiKwanBlockReason(ok, true, lkGrantLimit{Exp: now - 1}, nil, nil, now); r != "利群授权已到期" {
		t.Fatalf("grant expired: %q", r)
	}
	if r := leiKwanBlockReason(ok, true, lkGrantLimit{Exp: now + 1000}, nil, nil, now); r != "" {
		t.Fatalf("grant not expired: %q", r)
	}
	if r := leiKwanBlockReason(ok, true, lkGrantLimit{FlowGB: 1, Used: 1 << 30}, nil, nil, now); r != "利群流量已用完" {
		t.Fatalf("grant flow: %q", r)
	}
	if r := leiKwanBlockReason(ok, true, lkGrantLimit{FlowGB: 2, Used: 1 << 30}, nil, nil, now); r != "" {
		t.Fatalf("grant flow left: %q", r)
	}
	if r := leiKwanBlockReason(ok, true, lkGrantLimit{FlowGB: 0, Used: 1 << 40}, nil, nil, now); r != "" {
		t.Fatalf("0 = 不限: %q", r)
	}
	// the account's 到期 is named first when both passed
	if r := leiKwanBlockReason(model.User{Status: 1, Flow: 999, ExpTime: now - 5}, true, lkGrantLimit{Exp: now - 1}, nil, nil, now); r != "账号已到期" {
		t.Fatalf("both expired: %q", r)
	}
	if u := lkRulesUsed([]model.LeiKwanRule{{UserID: 2, InFlow: 3, OutFlow: 4}, {UserID: 2, InFlow: 1}, {UserID: 3, OutFlow: 9}}); u[2] != 8 || u[3] != 9 {
		t.Fatalf("used: %v", u)
	}
}

func TestLeiKwanUserSwitchCheck(t *testing.T) {
	now := time.Now()
	entries := []leiKwanEntryNode{{ID: 58, Name: "百度云广州", Online: true}, {ID: 60, Name: "阿里广州", Online: true}, {ID: 61, Name: "火山上海", Online: false}}
	base := model.LeiKwanGrant{UserID: 2, Status: 1, MainEntryNodeID: 58, AllowedEntries: "[58,60,61]"}
	check := func(g model.LeiKwanGrant, to int64, want string) {
		t.Helper()
		err := lkUserSwitchCheck(&g, to, entries, now)
		if want == "" {
			if err != nil {
				t.Fatalf("to %d: %v", to, err)
			}
			return
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("to %d: %v, want %q", to, err, want)
		}
	}
	check(base, 60, "")
	check(base, 58, "已经是你的主入口")
	check(base, 52, "只能换到管理员给你的入口")
	check(base, 61, "离线")
	check(base, 0, "请选择入口")
	g := base
	g.AllowedEntries = ""
	check(g, 60, "只能换到管理员给你的入口")
	g = base
	g.AllowedEntries = "[58,60,99]"
	check(g, 99, "不能用了")
	g = base
	g.PrevEntryNodeID, g.EntryDNSWait, g.EntryChangedAt = 60, 1, now.Add(-time.Hour).UnixMilli()
	check(g, 60, "入口域名还在改指")
	g = base
	g.EntryChangedAt = now.Add(-10 * time.Second).UnixMilli()
	check(g, 60, "刚换过主入口")
	g.EntryChangedAt = now.Add(-31 * time.Second).UnixMilli()
	check(g, 60, "")
	g = base
	g.Status = 0
	check(g, 60, "已停用")
	g = base
	g.ExpTime = now.Add(-time.Second).UnixMilli()
	check(g, 60, "已到期")
	check(base, 60, "")
	if err := lkUserSwitchCheck(nil, 60, entries, now); err == nil {
		t.Fatal("no grant")
	}
}
