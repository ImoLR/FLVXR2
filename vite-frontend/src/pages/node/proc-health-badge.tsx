import { TriangleAlert } from "lucide-react";

import { Button } from "@/shadcn-bridge/heroui/button";
import {
  Dropdown,
  DropdownMenu,
  DropdownMenuLabel,
  DropdownTrigger,
} from "@/shadcn-bridge/heroui/dropdown";

// Plan 399: agent 进程健康 (fork.207+ agents, admin only). The agent counts its own zombie children and
// the tasks in its systemd unit (vs TasksMax) at most once a minute; the panel marks the node when there
// are > 100 zombies or the tasks pass 50 % of the limit (thresholds live in go-backend ws/proc_health.go,
// the API sends level + text). Same alert goes to TG through the rule-alert pass. ⚠ next to the name
// (plan 218 rule); the menu says what it means and how to clear it.

export interface NodeProcHealthView {
  zombies: number;
  children: number;
  tasks: number;
  tasksMax: number;
  at: number;
  level?: "" | "warning" | "danger";
  text?: string;
}

export interface ProcHealthNode {
  id: number;
  connectionStatus: "online" | "offline";
  procHealth?: NodeProcHealthView | null;
}

export function procHealthAttention(
  node: ProcHealthNode,
): { level: "warning" | "danger"; text: string } | null {
  const v = node.procHealth;

  if (node.connectionStatus !== "online" || !v || !v.level) return null;

  return { level: v.level, text: v.text || "agent 进程数异常" };
}

export function hasProcHealthAttention(node: ProcHealthNode): boolean {
  return procHealthAttention(node) !== null;
}

function timeText(ms: number): string {
  if (!ms) return "未知";
  const d = new Date(ms);

  return d.toLocaleString("zh-CN", { hour12: false });
}

export function NodeProcHealthAlert({ node }: { node: ProcHealthNode }) {
  const a = procHealthAttention(node);
  const v = node.procHealth;

  if (!a || !v) return null;
  const danger = a.level === "danger";
  const tone = danger ? "text-danger" : "text-warning";

  return (
    <Dropdown>
      <DropdownTrigger>
        <Button
          aria-label="agent 进程数异常"
          className={`h-6 min-w-0 shrink-0 gap-1 px-1 text-xs ${tone}`}
          color={danger ? "danger" : "warning"}
          data-testid="node-proc-health-alert"
          size="sm"
          title={a.text}
          variant="light"
          onClick={(event) => event.stopPropagation()}
        >
          <TriangleAlert aria-hidden="true" className="h-4 w-4 shrink-0" />
          <span className="hidden sm:inline">进程</span>
        </Button>
      </DropdownTrigger>
      <DropdownMenu aria-label="agent 进程详情">
        <DropdownMenuLabel className="max-w-[min(20rem,calc(100vw-2rem))] whitespace-normal text-xs font-normal">
          <p className={`flex items-center gap-1 font-medium ${tone}`}>
            <TriangleAlert
              aria-hidden="true"
              className="h-3.5 w-3.5 shrink-0"
            />
            agent 进程数异常
          </p>
          <p className="mt-1.5 break-words text-foreground">{a.text}。</p>
          <p className="mt-1.5 break-words text-foreground">
            进程数到上限后，限速、断开连接、面板升级都会失败，转发本身照常。
          </p>
          <p className="mt-1.5 break-words text-foreground">
            处理：重启这台的 agent 就会回收（转发断一下）。面板升级失败时，SSH
            执行 systemctl restart flvxx（或 flvx_agent）。
          </p>
          <p className="mt-2 text-default-500">
            未回收子进程 {v.zombies} · 进程数 {v.tasks}
            {v.tasksMax > 0 ? `/${v.tasksMax}` : ""} · 读取于 {timeText(v.at)}
          </p>
        </DropdownMenuLabel>
      </DropdownMenu>
    </Dropdown>
  );
}
