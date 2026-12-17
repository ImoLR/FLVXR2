import type { ReactNode } from "react";

import { ChevronRight, MoreHorizontal } from "lucide-react";

import { NODE_PROBLEMS, NodeProblemKey } from "./admin-groups";
import {
  AdminAttention,
  AttentionIcon,
  AttentionLevel,
} from "./admin-attention";
import { ChainPill } from "./chain-proxy";
import { EgressPill, Pill, ProtocolPill } from "./pill";
import { availableSoon, serverInfoFacts } from "./my-tree-server";

import {
  LandingNode,
  LandingServer,
  landingCreatableProtocols,
  landingDate,
  landingGB,
} from "@/api/landing";
import {
  Dropdown,
  DropdownItem,
  DropdownMenu,
  DropdownTrigger,
} from "@/shadcn-bridge/heroui/dropdown";
import { RealityHandshakeTip } from "@/components/reality-handshake-tip";
import { cn } from "@/lib/utils";

// Plan 339 — 我的节点 v3 server card. Every server (with or without nodes)
// has the same rows: ① flag · name · status · ⚠ … 「＋ 节点」 (with the
// viewer's slots) · ⋯, ② information chips (共享 / 双向 · 1× / 协议 · N, and on
// desktop the 出口 chip), ③ phones: the 出口 chip, ④ the traffic chip + bar.
// Round 3: no small text line at all — the node count lives in the slots,
// the traffic in the bar. Warnings never sit in the chip line: they are
// listed behind ONE ⚠ per server (popover with the jump); server facts +
// admin actions behind ONE 「⋯」.

/**
 * The card owner's traffic on one server (plan 339 r3, same numbers as the
 * 主页 「服务器流量」 card = what enforcement counts): 本期已用 (billed: 单向 /
 * 双向 × 倍率) and the per-server limit (user_server_quota own value or the
 * server's 每人默认限额; 0 = 不限), plus the 流量池 the server is in.
 */
export interface ServerCap {
  used: number;
  limit: number;
  pool?: { name: string; used: number; limit: number; paused: boolean };
}

/** Bar colour steps = the quota-watch TG steps (80 / 95 / 100 %). */
export const METER_WARN = 0.8;
export const METER_HIGH = 0.95;

export type MeterLevel = "ok" | "warn" | "high" | "none";

export interface TrafficMeter {
  used: number;
  /** 0 = 不限 (no bar) */
  limit: number;
  /** the bar shows this 流量池 (it is closer to its limit than the server's own) */
  pool?: string;
  ratio: number;
  level: MeterLevel;
}

const meterLevel = (ratio: number): MeterLevel =>
  ratio >= METER_HIGH ? "high" : ratio >= METER_WARN ? "warn" : "ok";

/**
 * The one number the bar shows: the limit that cuts first — the server's own
 * limit or its 流量池 (a paused pool counts as full). No limit → 「不限」 with
 * the owner's 本期已用 (`fallbackUsed` = the sum of their nodes here when no
 * counter row exists, e.g. admin accounts).
 */
export function trafficMeter(
  cap: ServerCap | undefined,
  fallbackUsed: number,
): TrafficMeter {
  const own = cap && cap.limit > 0 ? cap.used / cap.limit : -1;
  const pool =
    cap?.pool && cap.pool.limit > 0
      ? Math.max(cap.pool.used / cap.pool.limit, cap.pool.paused ? 1 : 0)
      : -1;

  if (cap?.pool && pool > own)
    return {
      used: cap.pool.used,
      limit: cap.pool.limit,
      pool: cap.pool.name || "流量池",
      ratio: pool,
      level: meterLevel(pool),
    };
  if (cap && own >= 0)
    return {
      used: cap.used,
      limit: cap.limit,
      ratio: own,
      level: meterLevel(own),
    };

  return {
    used: cap ? cap.used : fallbackUsed,
    limit: 0,
    ratio: 0,
    level: "none",
  };
}

/**
 * Row ④ — the traffic chip: 「已用 X GB / 总 Y GB」 + a thin bar (green, amber
 * ≥ 80 %, red ≥ 95 %); a 流量池 says so; no limit = 「已用 X GB · 不限」 over
 * an empty track. Same size on every card.
 */
export function ServerTrafficBar({
  meter,
  handshake,
}: {
  meter: TrafficMeter;
  /** Plan 422: Σ the Reality handshake of the owner's nodes here (inside
   *  `used`); the ⓘ shows it unless the bar is a 流量池 (several servers). */
  handshake?: { in: number; out: number };
}) {
  const capped = meter.limit > 0;
  const pct = capped ? Math.min(100, meter.ratio * 100) : 0;
  const shown = capped
    ? `${Math.min(999, Math.floor(meter.ratio * 100))}%`
    : "";

  return (
    <div
      className="flvx-traffic"
      data-server-row="traffic"
      data-traffic-level={meter.level}
      data-traffic-pool={meter.pool ? "" : undefined}
      title={
        capped
          ? `${meter.pool ? `流量池「${meter.pool}」（池里的服务器合计）` : "这台服务器"}本期已用 ${landingGB(meter.used)} GB，总 ${landingGB(meter.limit)} GB（计费流量：单向 / 双向 × 倍率，用完会暂停）`
          : `这台服务器本期已用 ${landingGB(meter.used)} GB，不限流量`
      }
    >
      <div className="flvx-traffic-text">
        {meter.pool && <span className="flvx-traffic-tag">流量池</span>}
        <span className="min-w-0 truncate">
          已用 {landingGB(meter.used)} GB
          {capped ? (
            <>
              <span className="flvx-traffic-sep"> / </span>总{" "}
              {landingGB(meter.limit)} GB
            </>
          ) : (
            <>
              <span className="flvx-traffic-sep"> · </span>不限
            </>
          )}
        </span>
        {!meter.pool && handshake && (
          <RealityHandshakeTip
            className="-my-1 ml-0.5 shrink-0"
            down={handshake.out}
            up={handshake.in}
          />
        )}
        {capped && <span className="ml-auto shrink-0 pl-1">{shown}</span>}
      </div>
      <div aria-hidden className="flvx-traffic-track">
        {capped && (
          <div
            className="flvx-traffic-fill"
            style={{
              width: `${meter.used > 0 ? Math.max(pct, 1.5) : 0}%`,
            }}
          />
        )}
      </div>
    </div>
  );
}

/**
 * The card owner's node slots on one server: used / 每人最多 and how many can
 * still be made here (users: myRemaining, which also counts the total cap).
 */
export interface NodeSlots {
  used: number;
  per: number;
  left: number;
}

export function nodeSlots(
  server: LandingServer,
  used: number,
  own: boolean,
): NodeSlots {
  const per = Math.max(1, server.maxNodesPerUser || 1);
  const room = Math.max(0, per - used);
  const left =
    own && server.myRemaining !== undefined
      ? Math.min(server.myRemaining, room)
      : room;

  return { used, per, left };
}

export const slotsText = (slots: NodeSlots) => `${slots.used}/${slots.per}`;

/**
 * Round 4: the slots as a small vertical meter (battery look) — one short
 * bar per slot, filled from the bottom = used, outline = still free, faint =
 * held back by the total node cap. > 5 slots (or more used than allowed)
 * keeps the number form 「0/10」.
 */
export function SlotPips({
  slots,
  tone,
}: {
  slots: NodeSlots;
  /** on = inside the solid green button; soft = the read-only meter */
  tone: "on" | "soft";
}) {
  if (slots.per > 5 || slots.used > slots.per)
    return (
      <span
        className={cn(
          "flvx-slot-count tabular-nums",
          tone === "on" ? "flvx-slot-count-on" : "flvx-slot-count-soft",
        )}
        data-slot-count={slotsText(slots)}
      >
        {slotsText(slots)}
      </span>
    );

  return (
    <span
      aria-hidden
      className={cn(
        "flvx-slot-pips",
        slots.per > 3 && "flvx-slot-pips-dense",
        tone === "soft" && "flvx-slot-pips-soft",
      )}
      data-slot-pips={slotsText(slots)}
    >
      {Array.from({ length: slots.per }, (_, i) => (
        <span
          key={i}
          className={
            i < slots.used
              ? "flvx-pip flvx-pip-used"
              : i < slots.used + slots.left
                ? "flvx-pip flvx-pip-free"
                : "flvx-pip flvx-pip-held"
          }
        />
      ))}
    </span>
  );
}

/**
 * Why 「＋ 节点」 cannot be used here (null = it can). 「off」 = the server
 * refuses everyone right now (停用 / 已过可用期 / 共享暂停 / 扫描禁用, a rose
 * 🔒 pill); 「full」 = the owner's slots are used up (a solid amber
 * 「已满 n/n」 / 「总数已满」). `short` fits a 360 px phone.
 */
export interface CreateBlock {
  kind: "off" | "full";
  reason: string;
  short: string;
}

export function createBlock(
  server: LandingServer,
  admin: boolean,
  now: number,
  slots?: NodeSlots,
): CreateBlock | null {
  const off = (reason: string, short: string): CreateBlock => ({
    kind: "off",
    reason,
    short,
  });

  if (server.status !== "active")
    return off("这台服务器已停用，暂不能创建节点", "已停用");
  if (server.availableUntil && server.availableUntil <= now)
    return off("这台服务器已过可用期，不能再创建节点", "已到期");
  if (server.sharedAvailable === false)
    return off("妙妙屋共享暂不可用，暂不能创建节点", "共享暂停");
  if (!admin && server.scanCreateBlocked)
    return off(server.scanCreateBlocked, "扫描禁用");
  if (slots && slots.left === 0)
    return slots.used >= slots.per
      ? {
          kind: "full",
          reason: `已满：这台服务器每人最多 ${slots.per} 个节点，已建 ${slots.used} 个（删掉一个才能再建）`,
          short: `已满 ${slotsText(slots)}`,
        }
      : {
          kind: "full",
          reason:
            "你的节点总数已到上限：删掉其他服务器上的节点，或请管理员调高上限",
          short: "总数已满",
        };

  return null;
}

export type WarningAction = "settings" | "shared" | "node" | "server";

export interface ServerWarning {
  key: string;
  level: AttentionLevel;
  text: string;
  action?: WarningAction;
  /** action "node": the node to show */
  nodeId?: number;
}

export const WARNING_ACTION_LABEL: Record<WarningAction, string> = {
  settings: "去设置",
  shared: "共享详情",
  node: "查看节点",
  server: "去服务器页",
};

/**
 * Every warning of one server card, for this viewer. Admin-only reasons
 * (plan 218 attention, Core 待升级, 妙妙屋 sync) only when `admin`; users see
 * what is meant for them (their nodes, 可用至, their traffic cap, why they
 * cannot create).
 */
export function serverWarnings({
  server,
  admin,
  attention,
  problems,
  now,
  meter,
}: {
  server: LandingServer;
  admin: boolean;
  attention: AdminAttention | null;
  problems: Map<NodeProblemKey, LandingNode[]>;
  now: number;
  /** the owner's traffic bar (a limited one at ≥ 80 % / ≥ 95 % is a warning) */
  meter?: TrafficMeter;
}): ServerWarning[] {
  const out: ServerWarning[] = [];

  if (admin) {
    for (const reason of attention?.reasons || [])
      out.push({
        key: `attention-${reason.key}`,
        level: reason.level,
        text: reason.text,
        // 升级节点程序 / a node's VPS 厂商 / its IPv6 address (plan 405) are
        // fixed on the 服务器 page.
        action:
          reason.key === "agent" ||
          reason.key.startsWith("ipv6-") ||
          (reason.key.startsWith("vendor") && server.vendorFromNode)
            ? "server"
            : "settings",
      });
    // Confirmed and waiting for the restart: not an action, still worth
    // knowing (fork.185 showed 「Core 待升级」 as a chip).
    if (
      server.egress?.coreUpgradeRequired &&
      server.egress.coreUpgradeConfirmed
    )
      out.push({
        key: "core-upgrade-waiting",
        level: "warn",
        text: "落地 Core 待升级：已确认重启，下次保存设置时重启生效",
        action: "settings",
      });
    if (server.source === "shared" && server.sharedSyncError)
      out.push({
        key: "shared-sync",
        level: "warn",
        text: `妙妙屋同步异常：${server.sharedSyncError}`,
        action: "shared",
      });
    if (server.source === "shared" && server.sharedNotice)
      out.push({
        key: "shared-notice",
        level: "warn",
        text: server.sharedNotice,
        action: "shared",
      });
  }
  if (server.status === "active" && server.sharedAvailable === false)
    out.push({
      key: "shared-off",
      level: "warn",
      text: "妙妙屋共享暂不可用：暂时不能在这台服务器上创建节点",
      ...(admin ? { action: "shared" as const } : {}),
    });
  if (!admin && server.scanCreateBlocked)
    out.push({
      key: "scan-create",
      level: "error",
      text: server.scanCreateBlocked,
    });
  for (const { key, tone, label } of NODE_PROBLEMS) {
    const list = problems.get(key);

    if (!list?.length) continue;
    out.push({
      key: `node-${key}`,
      level: tone === "red" ? "error" : "warn",
      text: `${label} ${list.length} 个：${list.map((node) => node.name).join("、")}`,
      action: "node",
      nodeId: list[0].id,
    });
  }
  const soon = availableSoon(server, now);

  if (soon)
    out.push({
      key: "available",
      level: soon === "已过可用期" ? "error" : "warn",
      text: `服务器${soon === "已过可用期" ? "已过可用期" : soon}（可用至 ${landingDate(server.availableUntil)}）`,
    });
  if (meter && meter.limit > 0 && meter.ratio >= METER_WARN)
    out.push({
      key: "cap",
      level: meter.ratio >= METER_HIGH ? "error" : "warn",
      text: `${meter.ratio >= 1 ? "本期流量已用完" : `本期流量已用 ${Math.floor(meter.ratio * 100)}%`}：${landingGB(meter.used)} / ${landingGB(meter.limit)} GB${meter.pool ? `（流量池「${meter.pool}」）` : ""}`,
    });

  return out;
}

export const warningLevel = (warnings: ServerWarning[]): AttentionLevel =>
  warnings.some((w) => w.level === "error") ? "error" : "warn";

/** ONE ⚠ per server (right of the status pill) → every warning + jump. */
export function ServerWarningMark({
  name,
  warnings,
  onAction,
}: {
  name: string;
  warnings: ServerWarning[];
  onAction: (warning: ServerWarning) => void;
}) {
  if (!warnings.length) return null;
  const level = warningLevel(warnings);

  return (
    <Dropdown placement="bottom-end">
      <DropdownTrigger>
        <button
          aria-label={`需要注意 ${warnings.length} 项：${name}`}
          className="-m-1 flex shrink-0 items-center rounded-full p-1 outline-none focus-visible:ring-2 focus-visible:ring-amber-500"
          data-server-warn={level}
          title={`需要注意 ${warnings.length} 项（点开查看）`}
          type="button"
        >
          <AttentionIcon level={level} />
        </button>
      </DropdownTrigger>
      <DropdownMenu aria-label="需要注意">
        <div
          className="flvx-landing w-[min(22rem,88vw)] p-1.5"
          data-server-warn-panel=""
        >
          <p
            className={cn(
              "flex min-w-0 items-center gap-1.5 px-1 text-sm font-semibold",
              level === "error"
                ? "text-red-700 dark:text-red-300"
                : "text-amber-700 dark:text-amber-300",
            )}
          >
            <AttentionIcon level={level} />
            <span className="shrink-0">需要注意 {warnings.length} 项</span>
            <span className="min-w-0 truncate text-xs font-normal text-default-500">
              · {name}
            </span>
          </p>
          <ul className="mt-1.5 space-y-1">
            {warnings.map((warning) => (
              <li
                key={warning.key}
                className="rounded-lg px-1 py-1"
                data-server-warn-item={warning.key}
              >
                <div className="flex gap-1.5 text-xs leading-relaxed">
                  <span
                    aria-hidden
                    className={cn(
                      "mt-[6px] h-1.5 w-1.5 shrink-0 rounded-full",
                      warning.level === "error" ? "bg-red-500" : "bg-amber-500",
                    )}
                  />
                  <span className="min-w-0 flex-1 break-words text-foreground">
                    {warning.text}
                  </span>
                </div>
                {warning.action && (
                  <DropdownItem
                    className={cn(
                      "ml-3 mt-1 inline-flex h-6 w-auto cursor-pointer gap-0.5 rounded-full px-2 py-0 text-xs font-semibold",
                      warning.action === "settings" ||
                        warning.action === "server"
                        ? "bg-amber-500/15 text-amber-700 focus:bg-amber-500/25 dark:bg-amber-400/15 dark:text-amber-300"
                        : warning.action === "shared"
                          ? "bg-purple-500/15 text-purple-700 focus:bg-purple-500/25 dark:bg-purple-400/20 dark:text-purple-300"
                          : "bg-teal-500/15 text-teal-700 focus:bg-teal-500/25 dark:bg-teal-400/15 dark:text-teal-300",
                    )}
                    onPress={() => onAction(warning)}
                  >
                    {WARNING_ACTION_LABEL[warning.action]}
                    <ChevronRight aria-hidden className="h-3 w-3" />
                  </DropdownItem>
                )}
              </li>
            ))}
          </ul>
        </div>
      </DropdownMenu>
    </Dropdown>
  );
}

/** Region / user header: one aggregated ⚠ with the number of servers. */
export function AggregateWarnMark({
  level,
  count,
  title,
}: {
  level: AttentionLevel;
  count: number;
  title: string;
}) {
  if (!count) return null;

  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center gap-0.5 text-xs font-bold tabular-nums",
        level === "error"
          ? "text-red-700 dark:text-red-300"
          : "text-amber-700 dark:text-amber-300",
      )}
      data-region-attention={level}
      title={title}
    >
      <AttentionIcon level={level} />
      {count}
    </span>
  );
}

export interface ServerMenuAction {
  key: string;
  label: string;
  tone: "amber" | "purple" | "red";
  onPress: () => void;
}

const MENU_TONE: Record<ServerMenuAction["tone"], string> = {
  amber:
    "bg-amber-500/15 text-amber-700 focus:bg-amber-500/25 dark:bg-amber-400/15 dark:text-amber-300",
  purple:
    "bg-purple-500/15 text-purple-700 focus:bg-purple-500/25 dark:bg-purple-400/20 dark:text-purple-300",
  red: "bg-red-500/15 text-red-700 focus:bg-red-500/25 dark:bg-red-400/20 dark:text-red-300",
};

/**
 * The server's ONE small icon box: 「⋯」 → its facts (what the old ⓘ showed)
 * and, for admins, 设置 / 共享详情 / 删除.
 */
export function ServerMoreMenu({
  server,
  admin,
  cap,
  actions,
}: {
  server: LandingServer;
  admin: boolean;
  cap?: ServerCap;
  actions: ServerMenuAction[];
}) {
  const facts = serverInfoFacts(server, admin, cap);

  return (
    <Dropdown placement="bottom-end">
      <DropdownTrigger>
        <button
          aria-label={`${admin ? "服务器详情与设置" : "服务器详情"}：${server.name}`}
          className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-slate-500/10 text-slate-600 hover:bg-slate-500/20 dark:bg-slate-400/15 dark:text-slate-300"
          data-server-more=""
          title={admin ? "详情 / 设置" : "详情"}
          type="button"
        >
          <MoreHorizontal size={16} />
        </button>
      </DropdownTrigger>
      <DropdownMenu aria-label="服务器">
        <div
          className="flvx-landing w-[min(20rem,86vw)] p-1.5"
          data-server-more-panel=""
        >
          <p className="mb-1.5 truncate px-1 text-sm font-bold">
            {server.name}
          </p>
          <dl className="grid grid-cols-[4.75rem_minmax(0,1fr)] gap-x-2 gap-y-1 px-1 text-xs">
            {facts.map(([label, value]) => (
              <Fact key={label} label={label} value={value} />
            ))}
          </dl>
          {actions.length > 0 && (
            <div className="mt-2.5 grid grid-cols-1 gap-1.5 border-t border-divider pt-2.5">
              {actions.map((action) => (
                <DropdownItem
                  key={action.key}
                  className={cn(
                    "h-8 cursor-pointer justify-center rounded-lg text-sm font-semibold",
                    MENU_TONE[action.tone],
                  )}
                  onPress={action.onPress}
                >
                  {action.label}
                </DropdownItem>
              ))}
            </div>
          )}
        </div>
      </DropdownMenu>
    </Dropdown>
  );
}

function Fact({ label, value }: { label: string; value: ReactNode }) {
  return (
    <>
      <dt className="text-default-500">{label}</dt>
      <dd className="min-w-0 break-words text-foreground">{value}</dd>
    </>
  );
}

/** Row ② — information only (never a warning). */
export function ServerInfoChips({
  server,
  admin,
  children,
}: {
  server: LandingServer;
  admin: boolean;
  /** desktop: the 出口 chip ends this row */
  children?: ReactNode;
}) {
  const ratio = Number(server.trafficRatio ?? 1);
  const flow = server.flowType === 2 ? "双向" : "单向";
  const creatable = landingCreatableProtocols(server);
  const protocols = creatable.length ? creatable : server.protocols || [];

  return (
    <div
      className="flex min-w-0 flex-wrap items-center gap-1"
      data-server-row="chips"
    >
      {admin && server.chainOnly && (
        <Pill
          title={`自动安装，只承载「我的外部节点」线路机加速，不对用户开放${server.chainNodeCount ? `；链式出口 ${server.chainNodeCount} 个` : ""}`}
          tone="slate"
        >
          链式出口{server.chainNodeCount ? ` · ${server.chainNodeCount}` : ""}
        </Pill>
      )}
      {admin && server.source === "shared" && (
        <Pill title="来源：妙妙屋共享" tone="slate">
          妙妙屋共享
        </Pill>
      )}
      <Pill
        title={`计费：${flow} · 倍率 ${ratio}×（${flow === "双向" ? "上传和下载都计入流量" : "只计一个方向"}）`}
        tone="petrol"
      >
        {flow} · {ratio}×
      </Pill>
      <span data-server-protocols={protocols.join(",")}>
        <ProtocolPill compact protocols={protocols} />
      </span>
      {children}
    </div>
  );
}

/**
 * The 出口 chip, icon first: 「[icon] 出口：强制 IPv4」 (直连 too). All of the
 * viewer's nodes here chained to the same 外部节点 → 「出口：链式代理 → X」
 * (orange, failed red); else the server's default outbound in the 出口 family.
 */
export function ServerEgressChip({
  server,
  nodes,
  admin,
}: {
  server: LandingServer;
  nodes: LandingNode[];
  admin: boolean;
}) {
  const live = nodes.filter((node) => !node.deletePending);
  const first = live[0]?.chain;
  const chained =
    first && live.every((node) => node.chain?.externalId === first.externalId);
  const failed = chained
    ? live.find((node) => node.chain?.state === "error")
    : undefined;
  const label = server.egressLabel || "直连";

  return (
    <span className="flex min-w-0 max-w-full" data-server-egress="">
      {chained ? (
        <ChainPill prefix node={failed || live[0]} />
      ) : (
        <EgressPill
          prefix
          label={label}
          title={`出口：${label}${admin && server.egressRouted ? "（部分流量按规则走其他出站）" : ""}`}
        />
      )}
    </span>
  );
}
