package handler

import (
	"fmt"
	"strings"

	"go-backend/internal/ddns"
	"go-backend/internal/store/model"
)

// Plan 444: a DDNS record that does not follow its node's IP reaches the
// admin on Telegram through the plan 337 rule-alert pass (rule_alert_state:
// told after two passes, ≤ 1 per record per hour, one 「已恢复」, restarts
// never re-send). Only online nodes with DDNS on: an offline node (or one
// whose NIC report of this session is still on its way) keeps whatever was
// told (Keep) — node-offline is a separate concern.

func ddnsAlertKey(recordID int64) (subject, key string) {
	return fmt.Sprintf("dd:%d", recordID), fmt.Sprintf("ddns:%d", recordID)
}

// collectDDNSAlerts adds one alert per record that is off: no address after
// every fallback, a failed sync, or DNS ≠ the node's known IP.
func (h *Handler) collectDDNSAlerts(out map[string]ruleAlert, subjects map[string]bool) error {
	checks, err := h.ddnsChecks()
	if err != nil {
		return err
	}
	for _, c := range checks {
		subject, key := ddnsAlertKey(c.Rec.ID)
		subjects[subject] = true
		if !c.In.Online || c.Pick.Wait {
			out[key] = ruleAlert{Key: key, Subject: subject, Keep: true}
			continue
		}
		if a, ok := ddnsAlertFor(c, subject, key); ok {
			out[key] = a
		}
	}
	return nil
}

// ddnsAlertFor builds the alert of one checked record (ok=false: in line).
// The label holds no address so the stored row does not change every pass.
func ddnsAlertFor(c ddnsCheck, subject, key string) (ruleAlert, bool) {
	rec := c.Rec
	failed := rec.Status == model.DDNSStatusFailed
	noAddr := c.Pick.Addr == ""
	if !failed && !noAddr && !c.Off {
		return ruleAlert{}, false
	}
	a := ruleAlert{Key: key, Subject: subject, Level: "error",
		Label: fmt.Sprintf("节点「%s」DDNS：%s（%s）", c.NodeName, rec.Domain, rec.RecordType)}
	cur := ddnsIPText(rec.CurrentIP)
	reason := ""
	switch {
	case noAddr:
		text := ddnsNoAddrText(rec)
		if rec.Status == model.DDNSStatusUpgrade || rec.Status == model.DDNSStatusNoAddr {
			text = rec.LastError
		}
		a.Detail = fmt.Sprintf("DNS 现值 %s，找不到应指向的地址：%s", cur, text)
		a.Fix = "节点在线但面板拿不到它的公网地址：检查节点网络，或在「节点」页编辑该节点 → DDNS 换地址来源"
		return a, true
	case c.Off:
		reason = "面板会自动同步，但还没改过来"
		if failed {
			reason = "同步失败：" + rec.LastError
		}
	default: // failed, DNS already holds the node's IP
		a.Level = "warn"
		a.Detail = fmt.Sprintf("DNS 现值 %s（与节点 IP 一致），但同步失败：%s", cur, rec.LastError)
		a.Fix = "面板会自动重试；也可在「节点」页编辑该节点 → DDNS 点「立即同步」"
		return a, true
	}
	via := ""
	if c.Pick.Via != rec.Source {
		via = "（" + ddnsSourceName(c.Pick.Via, rec.RecordType) + "）"
	}
	a.Detail = fmt.Sprintf("DNS 现值 %s → 应为 %s%s，原因：%s", cur, c.Pick.Addr, via, reason)
	a.Fix = "面板每 5 分钟自动重试；也可在「节点」页编辑该节点 → DDNS 点「立即同步」"
	return a, true
}

// ddnsSourceName: the 地址来源 label of the node dialog.
func ddnsSourceName(source, recordType string) string {
	switch source {
	case ddns.SourcePanel:
		if recordType == "AAAA" {
			return "面板看到的 IPv6"
		}
		return "面板看到的出口 IPv4"
	case ddns.SourceReported:
		return "节点上报的出口 IPv4"
	case ddns.SourceIface:
		return "网卡公网 IPv4"
	case ddns.SourceStatic:
		return "固定 IP"
	}
	return strings.ToUpper(source)
}
