package landingegress

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"
)

// Plan 202 「禁止端口扫描」: a built-in behaviour rule of FLVX-native landing
// nodes. The pinned landing Core (Custom v1.4.83, scan_guard.v1) counts every
// outbound TCP dial per node and blocks the node itself when one of three
// patterns crosses its threshold within the window; the panel then disables
// the node until an admin lifts it. UDP is never counted. Plan 205: mmwx
// shares whose Helper + FLVX Core advertise it (landing-scan-guard-v1 §9) run
// the same rule; older shares show 共享服务器暂不支持.
//
// Plan 330 「单目标洪水」: a 4th check of the same rule (Custom v1.4.96,
// scan_guard.flood.v1, contract §10): ≥ Flood new TCP dials of one node to
// one IP:port within FloodWindowS, direct egress only. 仅告警 (observe, the
// default for the first week) records a notice and tells the admin; 直接禁用
// (block) is a plan-202 hit. Native landing agents with landing_scan_guard 2
// only; shares show 共享服务器暂不支持 for it.

// Fixed windows and web ports (only the thresholds are editable).
const (
	ScanWindowS      = 60
	ScanTotalWindowS = 300
)

// ScanWebPorts use HorizontalWeb instead of Horizontal.
var ScanWebPorts = []int{80, 443}

// Hit types reported by the Core.
const (
	ScanHorizontal = "horizontal"
	ScanVertical   = "vertical"
	ScanTotal      = "total"
	ScanFlood      = "flood" // plan 330
)

// Plan 330 flood modes: 仅告警 (default), 直接禁用, 关闭.
const (
	FloodObserve = "observe"
	FloodBlock   = "block"
	FloodOff     = "off"
)

// ScanGuard is the admin's global setting.
type ScanGuard struct {
	On            bool `json:"on"`
	Horizontal    int  `json:"horizontal"`
	HorizontalWeb int  `json:"horizontalWeb"`
	Vertical      int  `json:"vertical"`
	Total         int  `json:"total"`
	// Plan 330 「单目标洪水」: threshold (dials to one IP:port), window and
	// mode (observe | block | off).
	Flood        int    `json:"flood"`
	FloodWindowS int    `json:"floodWindowS"`
	FloodMode    string `json:"floodMode"`
}

// FloodActive: the flood check runs (rule on, mode not 关闭).
func (g ScanGuard) FloodActive() bool {
	return g.On && g.FloodMode != FloodOff
}

// ScanGuardDefaults: ON (a 内置 rule), 横向 100 IPs / 60 s (80/443: 500),
// 纵向 30 ports / 60 s, 总量 1000 IPs / 5 min; plan 330 单目标洪水 200 / 10 s
// 仅告警.
func ScanGuardDefaults() ScanGuard {
	return ScanGuard{On: true, Horizontal: 100, HorizontalWeb: 500, Vertical: 30, Total: 1000, Flood: 200, FloodWindowS: 10, FloodMode: FloodObserve}
}

// Validate keeps the thresholds in the Core's accepted range; the minimums
// stop an admin from disabling every node with a typo (a normal page load
// reaches a few dozen IPs).
func (g ScanGuard) Validate() error {
	check := func(v, min int, name string) error {
		if v < min || v > 100000 {
			return fmt.Errorf("%s需在 %d–100000 之间", name, min)
		}
		return nil
	}
	var mode error
	if g.FloodMode != FloodObserve && g.FloodMode != FloodBlock && g.FloodMode != FloodOff {
		mode = errors.New("单目标洪水模式只能是仅告警、直接禁用或关闭")
	}
	var window error
	if g.FloodWindowS < 5 || g.FloodWindowS > 600 {
		window = errors.New("单目标洪水统计时间需在 5–600 秒之间")
	}
	return errors.Join(
		check(g.Horizontal, 20, "横向扫描阈值"),
		check(g.HorizontalWeb, 20, "80/443 横向扫描阈值"),
		check(g.Vertical, 10, "纵向扫描阈值"),
		check(g.Total, 100, "总量阈值"),
		// Plan 330: a speed test reaches ~80 per 10 s on one target.
		check(g.Flood, 50, "单目标洪水阈值"),
		window, mode,
	)
}

// FloodTarget is "IP:端口" ([v6]:端口) of a flood hit.
func FloodTarget(host string, port int) string {
	if host == "" {
		return strconv.Itoa(port)
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// ScanReason is the short reason of a hit, e.g. 「同一端口 22 在 60 秒内连接了
// 100 个不同 IP」; used for the user message, the node card and Telegram.
func ScanReason(kind string, count, port int, host string, windowS int) string {
	if windowS <= 0 {
		windowS = ScanWindowS
	}
	span := fmt.Sprintf("%d 秒", windowS)
	if windowS%60 == 0 && windowS >= 120 {
		span = fmt.Sprintf("%d 分钟", windowS/60)
	}
	switch kind {
	case ScanHorizontal:
		return fmt.Sprintf("同一端口 %d 在 %s内连接了 %d 个不同 IP", port, span, count)
	case ScanVertical:
		if host == "" {
			return fmt.Sprintf("同一个 IP 在 %s内被连接了 %d 个不同端口", span, count)
		}
		return fmt.Sprintf("同一个 IP %s 在 %s内被连接了 %d 个不同端口", host, span, count)
	case ScanTotal:
		return fmt.Sprintf("%s内连接了 %d 个不同 IP", span, count)
	case ScanFlood:
		return fmt.Sprintf("同一目标 %s 在 %s内被连接了 %d 次", FloodTarget(host, port), span, count)
	}
	return fmt.Sprintf("%s内连接数异常（%d）", span, count)
}

// ScanTypeLabel: 横向 / 纵向 / 总量.
func ScanTypeLabel(kind string) string {
	switch kind {
	case ScanHorizontal:
		return "横向"
	case ScanVertical:
		return "纵向"
	case ScanTotal:
		return "总量"
	case ScanFlood:
		return "单目标洪水"
	}
	return kind
}

// ScanEventLabel is the event list label; observe = 「单目标洪水·仅告警」.
func ScanEventLabel(kind string, observe bool) string {
	if observe {
		return ScanTypeLabel(kind) + "·仅告警"
	}
	return ScanTypeLabel(kind)
}

// floodCause: 「对同一目标的大量连接（10 秒内 200 次，目标 x:p）」.
func floodCause(count, port int, host string, windowS int) string {
	if windowS <= 0 {
		windowS = 10
	}
	return fmt.Sprintf("对同一目标的大量连接（%d 秒内 %d 次，目标 %s）", windowS, count, FloodTarget(host, port))
}

// FloodUserMessage (plan 330) is the owner's message on a node disabled by
// a 单目标洪水 hit in 直接禁用 mode.
func FloodUserMessage(count, port int, host string, windowS int) string {
	return "该落地节点因检测到" + floodCause(count, port, host, windowS) + "已被禁用，如有疑问请联系管理员"
}

// FloodCreateMessage: the plan-205 新建 refusal for a flood block.
func FloodCreateMessage(count, port int, host string, windowS int) string {
	return "你的落地节点因检测到" + floodCause(count, port, host, windowS) + "已被禁用，暂不能新建落地节点，如有疑问请联系管理员"
}

// ScanUserMessage is what the owner sees on a disabled node.
func ScanUserMessage(reason string) string {
	return "该落地节点因检测到端口扫描（" + reason + "）已被禁用，如有疑问请联系管理员"
}

// ScanCreateMessage (plan 205) refuses a new landing node to a user whose
// node is (or was, until an admin lifts it) disabled by a scan.
func ScanCreateMessage(reason string) string {
	return "你的落地节点因检测到端口扫描（" + reason + "）已被禁用，暂不能新建落地节点，如有疑问请联系管理员"
}

// ScanTime formats a hit time for messages (UTC+8, the panel's zone).
func ScanTime(ms int64) string {
	return time.UnixMilli(ms).In(time.FixedZone("UTC+8", 8*3600)).Format("2006-01-02 15:04:05")
}
