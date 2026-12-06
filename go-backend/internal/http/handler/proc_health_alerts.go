package handler

import (
	"fmt"
	"strconv"

	"go-backend/internal/ws"
)

// Plan 399: agent process health (zombie children / tasks vs the unit's
// TasksMax) in the rule-alert pass, so the admin hears about a child-process
// leak on Telegram before fork/exec starts failing on the node. Same rules
// as every rule alert: told after two passes, ≤ 1/key/hour, one 「已恢复」.
// A node that is offline (or reconnected but not reported yet) keeps its
// alert as it is — no false 「已恢复」.

func procAlertKey(nodeID int64) (subject, key string) {
	subject = "nd:" + strconv.FormatInt(nodeID, 10)
	return subject, subject + ":procs"
}

func (h *Handler) collectNodeProcAlerts(out map[string]ruleAlert, subjects map[string]bool) error {
	if h.wsServer == nil {
		return nil
	}
	names, err := h.repo.AllNodeNames()
	if err != nil {
		return err
	}
	for id := range names {
		subject, _ := procAlertKey(id)
		subjects[subject] = true
	}
	reported := map[int64]bool{}
	for _, id := range h.wsServer.ProcHealthNodeIDs() {
		name, ok := names[id]
		if !ok {
			h.wsServer.ForgetProcHealth(id) // node deleted
			continue
		}
		reported[id] = true
		subject, key := procAlertKey(id)
		v, state := h.wsServer.ProcHealth(id)
		switch {
		case state == ws.ProcHealthStale:
			out[key] = ruleAlert{Key: key, Subject: subject, Keep: true}
		case state == ws.ProcHealthFresh && v != nil && v.Level != "":
			level := "warn"
			if v.Level == "danger" {
				level = "error"
			}
			out[key] = ruleAlert{Key: key, Subject: subject, Level: level,
				Label: fmt.Sprintf("节点「%s」：agent 进程数异常", name),
				Detail: v.Text + "。进程数到上限后，限速（tc）、断开连接、面板 OTA 都会失败" +
					"（fork/exec: resource temporarily unavailable），转发本身照常。",
				Fix: "重启这台的 agent 会回收这些进程（转发断一下）：面板升级 agent；" +
					"进程数已满时面板 OTA 会失败，就 SSH 执行 systemctl restart flvxx（或 flvx_agent）"}
		}
	}
	// After a panel restart an offline node has no reading yet: unknown too.
	online := map[int64]bool{}
	for _, id := range h.wsServer.ConnectedNodeIDs() {
		online[id] = true
	}
	for id := range names {
		if !reported[id] && !online[id] {
			subject, key := procAlertKey(id)
			out[key] = ruleAlert{Key: key, Subject: subject, Keep: true}
		}
	}
	return nil
}
