import { useState } from "react";
import { ChevronDown, ChevronUp, TriangleAlert } from "lucide-react";

import { Pill, landingToneClass, type LandingTone } from "./pill";

import { landingDate } from "@/api/landing";
import {
  type EgressBuiltin,
  type FloodMode,
  type FloodState,
  type ScanGuardServer,
} from "@/api/landing-egress";
import { Button } from "@/shadcn-bridge/heroui/button";

// Plan 330 「单目标洪水」: the 4th check of 禁止端口扫描 — one landing node
// opening ≥ N new TCP connections to the same IP:端口 within the window (CC
// style), direct egress only. Admin: the line, the mode switch (仅告警 /
// 直接禁用 / 关闭), per-server state, the 7-day peaks and the 24 h notices.
// Users: the line only in 直接禁用 (in 仅告警 nothing changes for them).

type Guard = NonNullable<EgressBuiltin["scanGuard"]>;

export const floodModeLabel: Record<FloodMode, string> = {
  observe: "仅告警",
  block: "直接禁用",
  off: "关闭",
};

const floodModeTone: Record<FloodMode, LandingTone> = {
  observe: "amber",
  block: "red",
  off: "slate",
};

const floodStateTone: Record<FloodState, LandingTone> = {
  on: "green",
  off: "slate",
  flood_off: "slate",
  shared: "slate",
  agent: "amber",
  core: "amber",
  error: "red",
  idle: "slate",
  pending: "slate",
};

const floodStateShort: Record<FloodState, string> = {
  on: "生效中",
  off: "全局已关闭",
  flood_off: "已关闭",
  shared: "共享服务器暂不支持",
  agent: "需要升级节点",
  core: "需重启落地 Core",
  error: "检测异常",
  idle: "暂无节点",
  pending: "等待同步",
};

/** 「IP:端口」 ([v6]:端口). */
export const floodTarget = (host: string, port: number) =>
  !host
    ? String(port)
    : host.includes(":")
      ? `[${host}]:${port}`
      : `${host}:${port}`;

const span = (s: number) =>
  s % 60 === 0 && s >= 120 ? `${s / 60} 分钟` : `${s} 秒`;

/** 「单目标洪水：同一目标 ≥200 次 / 10 秒」. */
export function floodChip(g: Guard): string {
  return `单目标洪水：同一目标 ≥${g.flood ?? 200} 次 / ${span(g.floodWindowS ?? 10)}`;
}

/** Users' locked row: shown only in 直接禁用. */
export function floodUserVisible(g: Guard): boolean {
  return g.floodMode === "block";
}

function ModeSwitch({
  mode,
  disabled,
  onChange,
}: {
  mode: FloodMode;
  disabled: boolean;
  onChange: (m: FloodMode) => void;
}) {
  return (
    <div
      data-flood-mode
      aria-label="单目标洪水模式"
      className="inline-flex shrink-0 items-center gap-1"
      role="radiogroup"
    >
      {(["observe", "block", "off"] as FloodMode[]).map((m) => {
        const active = m === mode;

        return (
          <button
            key={m}
            aria-checked={active}
            className={`inline-flex h-6 shrink-0 items-center whitespace-nowrap rounded-full px-2.5 text-xs font-semibold transition ${
              active
                ? `${landingToneClass[floodModeTone[m]]} ring-1 ring-current`
                : "bg-default-100 text-default-500 hover:bg-default-200"
            } ${disabled ? "cursor-not-allowed opacity-60" : ""}`}
            disabled={disabled || active}
            role="radio"
            type="button"
            onClick={() => onChange(m)}
          >
            {floodModeLabel[m]}
          </button>
        );
      })}
    </div>
  );
}

/** The admin part inside the 内置 row (below the plan-202 chips). */
export function FloodAdminBlock({
  guard,
  editable,
  saving,
  onMode,
}: {
  guard: Guard;
  editable: boolean;
  saving: boolean;
  onMode: (m: FloodMode) => void;
}) {
  const [peaksOpen, setPeaksOpen] = useState(false);
  const mode = (guard.floodMode || "observe") as FloodMode;
  const servers = guard.servers || [];
  const native = servers.filter((s) => s.source === "native");
  const shared = servers.filter((s) => s.source !== "native");
  const peaks = guard.floodPeaks || [];
  const top = peaks[0];
  const days = guard.floodPeakDays || 7;
  const latest = guard.floodObservedLatest;
  const observed = guard.floodObserved24h ?? 0;
  const off = !guard.on || mode === "off";

  return (
    <div
      data-flood-admin
      className={`space-y-1 rounded-lg bg-default-100/60 px-2 py-1.5 ${off ? "opacity-80" : ""}`}
    >
      <div className="flex flex-wrap items-center gap-1.5">
        <span className="text-xs font-semibold text-default-700">
          单目标洪水
        </span>
        <Pill tone="slate">
          同一目标 ≥{guard.flood ?? 200} 次 / {span(guard.floodWindowS ?? 10)}
        </Pill>
        <Pill tone="slate">只数直连出口</Pill>
        {editable ? (
          <ModeSwitch
            disabled={saving || !guard.on}
            mode={mode}
            onChange={onMode}
          />
        ) : (
          <Pill tone={floodModeTone[mode]}>{floodModeLabel[mode]}</Pill>
        )}
      </div>
      <p className="text-xs text-default-500">
        同一个落地节点在 {span(guard.floodWindowS ?? 10)}内对同一个 IP:端口 新建{" "}
        {guard.flood ?? 200} 个以上 TCP 连接（CC 式攻击）。链式代理、WARP
        出口和被规则拦截的连接不计。
        {mode === "observe" &&
          "仅告警：只记录并通知管理员，不禁用节点，用户看不到。"}
        {mode === "block" &&
          "直接禁用：和端口扫描一样立即禁用节点，用户能看到这条规则。"}
        {mode === "off" && "已关闭：Core 不统计单目标洪水。"}
      </p>
      {native.length + shared.length > 0 && (
        <div className="flex flex-wrap items-center gap-1">
          {native.map((s: ScanGuardServer) => {
            const st = (s.floodState || "pending") as FloodState;

            return (
              <Pill
                key={s.id}
                title={s.floodLabel || ""}
                tone={floodStateTone[st] || "slate"}
              >
                {s.name}：{floodStateShort[st] || s.floodLabel}
              </Pill>
            );
          })}
          {shared.length > 0 && (
            <Pill title={shared.map((s) => s.name).join("、")} tone="slate">
              妙妙屋共享 {shared.length} 台：暂不支持
            </Pill>
          )}
        </div>
      )}
      <div
        data-flood-peak
        className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-default-600"
      >
        <span>
          {top
            ? `最近 ${days} 天最高：${top.count} 次 / ${span(top.windowS || guard.floodWindowS || 10)}（目标 ${top.target}，${top.nodeName || `节点 #${top.landingNodeId}`}，${landingDate(top.at)}）`
            : `最近 ${days} 天最高：还没有数据（节点升级后开始统计）`}
        </span>
        {peaks.length > 1 && (
          <Button
            className="h-6 min-w-0 px-2 text-xs"
            color="secondary"
            endContent={
              peaksOpen ? <ChevronUp size={12} /> : <ChevronDown size={12} />
            }
            size="sm"
            variant="flat"
            onPress={() => setPeaksOpen((v) => !v)}
          >
            各节点最高
          </Button>
        )}
      </div>
      {peaksOpen && peaks.length > 1 && (
        <div
          data-flood-peaks
          className="divide-y divide-divider rounded-md border border-divider bg-default-50 text-xs"
        >
          {peaks.map((p) => (
            <div
              key={p.landingNodeId}
              className="grid gap-x-2 px-2 py-1 sm:grid-cols-[minmax(0,1fr)_auto_auto] sm:items-center"
            >
              <span className="min-w-0 truncate">
                <span className="font-medium">
                  {p.nodeName || `#${p.landingNodeId}`}
                </span>
                <span className="text-default-500">
                  {" "}
                  · {p.userName || `用户 #${p.userId}`} · {p.serverName}
                </span>
              </span>
              <span className="tabular-nums font-semibold">
                {p.count} 次 / {span(p.windowS || 10)} · {p.target}
              </span>
              <span className="tabular-nums text-default-500">
                {landingDate(p.at)}
              </span>
            </div>
          ))}
        </div>
      )}
      {observed > 0 && (
        <p
          data-flood-notice
          className="flex items-start gap-1 text-xs text-amber-700 dark:text-amber-300"
        >
          <TriangleAlert className="mt-0.5 shrink-0" size={12} />
          <span>
            最近 24 小时单目标洪水·仅告警 {observed} 次
            {latest &&
              `（最新：${latest.nodeName} → ${floodTarget(latest.host, latest.port)}，${latest.userName || `用户 #${latest.userId}`}，${landingDate(latest.hitAt)}）`}
            ，节点没有被禁用；详情见「查看记录」。
          </span>
        </p>
      )}
    </div>
  );
}
