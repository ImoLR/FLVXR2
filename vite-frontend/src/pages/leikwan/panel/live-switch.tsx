import type {
  LeiKwanGrant,
  LeiKwanGrantLive,
  LeiKwanLiveHost,
  LeiKwanLiveOld,
} from "@/api/leikwan-line";

import { AlertTriangle } from "lucide-react";

import { HelpTip, TipLines } from "@/components/help-tip";
import { Pill } from "@/pages/landing/pill";
import { fmtBytes } from "@/pages/leikwan/panel/shared";

/**
 * Plan 376: 换主入口 without a break. The old 主入口 stays open while the
 * user's clients still open connections there, then only keeps the
 * established ones (no live page or stream is cut) and closes when none is
 * left. These pieces show where the traffic goes now, the old entries
 * winding down and clients still dialing an entry already closed for them.
 * Add-only: existing chips and notices keep their place.
 */

/** ⓘ: why the switch is not instant everywhere. */
export const LK_SWITCH_TIP_LINES = [
  "换主入口靠 DNS：入口域名约 1 分钟改指到新入口。",
  "运营商的 DNS 和客户端会缓存旧地址，一般几分钟；有的客户端要断开重连才换。这部分面板控制不了。",
  "所以旧入口不会马上关：还有新连接进来就继续开着；5 分钟没有新连接后不再接新连接，已有连接用完才关（最长各 2 小时，到点一定关闭），正在打开的网页和视频不会断。",
  "订阅里是 IP 的用户：刷新订阅或 3 分钟后旧入口直接停用。",
];

/** 「HH:mm」 today, 「MM-DD HH:mm」 on another day (the viewer's clock). */
export function lkClock(ms: number): string {
  const d = new Date(ms);
  const p = (n: number) => String(n).padStart(2, "0");
  const hm = `${p(d.getHours())}:${p(d.getMinutes())}`;

  return d.toDateString() === new Date().toDateString()
    ? hm
    : `${p(d.getMonth() + 1)}-${p(d.getDate())} ${hm}`;
}

/** r2 (user 12-03): the old entry always closes in the end — chip tails. */
export const closeByText = (closeBy?: number, used = false) =>
  closeBy ? ` · ${used ? "用完或" : ""}最晚 ${lkClock(closeBy)} 关闭` : "";

export function SwitchTip({ className }: { className?: string }) {
  return (
    <HelpTip className={className} label="换主入口">
      <TipLines lines={LK_SWITCH_TIP_LINES} />
    </HelpTip>
  );
}

const conns = (o: LeiKwanLiveOld) =>
  o.connsKnown ? `还有 ${o.conns} 个连接` : "";

/**
 * Plan 376 r2 (user 12-03): 「流量正在走」 is an icon now — three stacked
 * chevrons »»» (green = the 主入口, amber = not), pulsing left to right
 * (static with prefers-reduced-motion, globals.css `.lk-flow`). Screen
 * readers and the hover title keep the words.
 *
 * Variant A (default): the mark rides on the chip that already names that
 * entry (the 入口域名 arrow tag, 「旧入口 X 保留中 / 收尾中」); entries without
 * such a chip get their own 「»»» X」 chip. Variant B (gallery build with
 * VITE_LK_FLOW_SEPARATE=1): every entry with traffic gets its own chip.
 */
export const LK_FLOW_ON_CHIPS = import.meta.env.VITE_LK_FLOW_SEPARATE !== "1";

export function FlowMark({
  main,
  still = false,
  className = "",
}: {
  main?: boolean;
  /** no pulse (no traffic) */
  still?: boolean;
  className?: string;
}) {
  const tone =
    main === undefined
      ? ""
      : main
        ? "text-green-600 dark:text-green-400"
        : "text-amber-600 dark:text-amber-400";

  return (
    <svg
      aria-hidden
      className={`h-3 w-[19px] shrink-0 ${still ? "" : "lk-flow"} ${tone} ${className}`}
      data-leikwan-flow-mark={still ? "still" : main ? "main" : "other"}
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth={2.6}
      viewBox="0 0 20 12"
    >
      <path d="M2 1.5 6.5 6 2 10.5" />
      <path d="M8 1.5 12.5 6 8 10.5" />
      <path d="M14 1.5 18.5 6 14 10.5" />
    </svg>
  );
}

/** One entry's 「最近 5 分钟」 line (hover title). */
export const flowTitle = (t: LeiKwanLiveHost) =>
  `流量正在走 ${t.name}${t.main ? "（主入口）" : "（不是主入口）"}：最近 5 分钟 ${fmtBytes(t.bytes)}`;

/** The traffic of one entry in the last 5 min (undefined = none / unknown). */
export const flowHost = (
  live: LeiKwanGrantLive | null | undefined,
  nodeId: number | undefined,
): LeiKwanLiveHost | undefined =>
  live?.known && nodeId
    ? live.traffic.find((t) => t.nodeId === nodeId)
    : undefined;

/**
 * Variant A: entries whose mark another chip of this card already draws —
 * the arrow tag (pointer: the admin 入口域名 line is shown) and the old
 * entries (cards: GracePill + draining; withOpen: the dialog's open +
 * draining chips).
 */
export function flowAttachedIds(
  g: LeiKwanGrant,
  {
    pointer = false,
    withOpen = false,
  }: { pointer?: boolean; withOpen?: boolean },
): number[] {
  if (!LK_FLOW_ON_CHIPS) return [];
  const ids: number[] = [];
  const ed = g.entryDomain;

  if (pointer && ed?.pointsTo && ed.pointsToNodeId) ids.push(ed.pointsToNodeId);
  if (!withOpen && g.grace) ids.push(g.grace.prevEntryNodeId);
  (g.live?.old || []).forEach((o) => {
    if (withOpen || o.phase === "draining") ids.push(o.nodeId);
  });

  return ids;
}

/** A chip's flow mark + its words for screen readers (variant A only). */
export function FlowOnChip({ host }: { host?: LeiKwanLiveHost }) {
  if (!host || !LK_FLOW_ON_CHIPS) return null;

  return (
    <>
      <FlowMark main={host.main} />
      <span className="sr-only">流量正在走</span>
    </>
  );
}

/** 「»»» 阿里广州」 chips: the entries the user's 利群 traffic flows through
 *  (bytes of the user's 利群 ports, last 5 min), minus those whose mark
 *  rides on another chip (attached). */
export function TrafficPill({
  live,
  attached = [],
}: {
  live?: LeiKwanGrantLive | null;
  attached?: number[];
}) {
  if (!live?.known) return null;
  if (!live.traffic.length)
    return (
      <span
        className="inline-flex min-w-0 max-w-full"
        data-leikwan-traffic="none"
      >
        <Pill
          icon={<FlowMark still />}
          title="最近 5 分钟这个用户的利群转发在各个入口都没有流量"
          tone="slate"
        >
          最近 5 分钟没有流量
        </Pill>
      </span>
    );
  const rest = live.traffic.filter((t) => !attached.includes(t.nodeId));

  return (
    <>
      {rest.map((t) => (
        <span
          key={t.nodeId}
          className="inline-flex min-w-0 max-w-full"
          data-leikwan-flow-node={t.nodeId}
          data-leikwan-traffic={t.main ? "main" : "other"}
        >
          <Pill
            wrap
            icon={<FlowMark />}
            title={flowTitle(t)}
            tone={t.main ? "green" : "amber"}
          >
            <span className="sr-only">流量正在走 </span>
            {t.name}
          </Pill>
        </span>
      ))}
    </>
  );
}

/** True when TrafficPill draws nothing for these attachments. */
export const trafficAllAttached = (
  live: LeiKwanGrantLive | null | undefined,
  attached: number[],
) =>
  !live?.known ||
  (live.traffic.length > 0 &&
    live.traffic.every((t) => attached.includes(t.nodeId)));

/** Admin chips: old entries winding down + the red ⚠ (compact).
 *  withOpen: also the old entry still open (the grant dialog; the cards
 *  show it as the grace chip). */
export function SwitchPills({
  g,
  withOpen = false,
}: {
  g: LeiKwanGrant;
  withOpen?: boolean;
}) {
  const live = g.live;
  const open = withOpen
    ? (live?.old || []).filter((o) => o.phase === "open")
    : [];
  const draining = (live?.old || []).filter((o) => o.phase === "draining");
  const attempts = live?.attempts || [];

  if (!open.length && !draining.length && !attempts.length) return null;

  return (
    <>
      {open.map((o) => (
        <span
          key={`o${o.nodeId}`}
          className="inline-flex min-w-0 max-w-full"
          data-leikwan-old="open"
        >
          <Pill
            wrap
            icon={
              <FlowOnChip host={flowHost(live, oldFlowNode(g, o.nodeId))} />
            }
            title={`旧入口「${o.name}」还开着：5 分钟没有新连接后不再接新连接，已有连接用完自动关闭${o.closeBy ? `，最晚 ${lkClock(o.closeBy)} 一定关闭` : ""}${flowLine(live, oldFlowNode(g, o.nodeId))}`}
            tone="amber"
          >
            旧入口 {o.name} 保留中{o.connsKnown ? ` · ${o.conns} 个连接` : ""}
            {closeByText(o.closeBy)}
          </Pill>
        </span>
      ))}
      {draining.map((o) => (
        <span
          key={`d${o.nodeId}`}
          className="inline-flex min-w-0 max-w-full"
          data-leikwan-old="draining"
        >
          <Pill
            wrap
            icon={
              <FlowOnChip host={flowHost(live, oldFlowNode(g, o.nodeId))} />
            }
            title={`旧入口「${o.name}」不再接新连接，已有连接用完自动关闭${o.closeBy ? `，最晚 ${lkClock(o.closeBy)} 一定关闭` : "（最长 2 小时）"}${flowLine(live, oldFlowNode(g, o.nodeId))}`}
            tone="amber"
          >
            旧入口 {o.name} 收尾中{o.connsKnown ? ` · ${conns(o)}` : ""}
            {closeByText(o.closeBy, true)}
          </Pill>
        </span>
      ))}
      {attempts.map((a) => (
        <span
          key={`a${a.nodeId}`}
          className="inline-flex min-w-0 max-w-full"
          data-leikwan-attempts={a.nodeId}
        >
          <Pill
            wrap
            icon={<AlertTriangle size={12} />}
            title={`10 分钟内 ${a.count} 次：这个用户的客户端还在连已停用的入口「${a.name}」。请他在客户端断开重连；节点地址是 IP 的要重新选利群汇聚订阅里的节点。`}
            tone="red"
          >
            客户端还在连已停用的 {a.name}
          </Pill>
        </span>
      ))}
    </>
  );
}

/** 「\n流量正在走 X：最近 5 分钟 …」 for a chip's title (variant A). */
export const flowLine = (
  live: LeiKwanGrantLive | null | undefined,
  nodeId: number,
) => {
  const t = LK_FLOW_ON_CHIPS ? flowHost(live, nodeId) : undefined;

  return t ? `\n${flowTitle(t)}` : "";
};

/**
 * Variant A, one mark per entry: an old-entry chip (保留中 / 收尾中) draws
 * the »»» of its entry unless the arrow tag already names that entry (the
 * name still answers the old entry while re-pointing).
 */
export const oldFlowNode = (g: LeiKwanGrant, nodeId: number) =>
  g.entryDomain?.pointsTo && g.entryDomain.pointsToNodeId === nodeId
    ? 0
    : nodeId;

/** Text after 「旧入口 X 保留中」 on the admin chip (open phase); r2: + the
 *  latest close. */
export function openConnsText(g: LeiKwanGrant): string {
  const o = g.live?.old?.find((x) => x.phase === "open");

  return `${o?.connsKnown ? ` · ${o.conns} 个连接` : ""}${closeByText(o?.closeBy || g.grace?.closeBy)}`;
}

const amberBox =
  "flex items-start gap-2 rounded-xl border border-amber-500/40 bg-amber-500/10 px-3.5 py-2.5 text-sm text-amber-800 dark:border-amber-400/40 dark:bg-amber-400/10 dark:text-amber-200";
const redBox =
  "flex items-start gap-2 rounded-xl border border-red-500/50 bg-red-500/10 px-3.5 py-2.5 text-sm text-red-800 dark:border-red-400/50 dark:bg-red-400/10 dark:text-red-200";

/**
 * Banners for the user page (and the admin's own grant): old entries
 * draining and clients dialing a closed entry. The open phase stays in
 * GraceNotice.
 */
export function SwitchNotices({
  grant: g,
  entryLock,
}: {
  grant?: LeiKwanGrant | null;
  entryLock: boolean;
}) {
  if (!g || !entryLock) return null;
  const draining = (g.live?.old || []).filter((o) => o.phase === "draining");
  const attempts = g.live?.attempts || [];

  if (!draining.length && !attempts.length) return null;

  return (
    <>
      {draining.map((o) => (
        <div
          key={`d${o.nodeId}`}
          className={amberBox}
          data-leikwan-drain-notice={o.nodeId}
          role="status"
        >
          <AlertTriangle className="mt-0.5 shrink-0" size={16} />
          <span className="min-w-0 break-words">
            旧入口 <b>{o.name}</b> 不再接新连接
            {o.connsKnown ? (
              <>
                ，还有 <b>{o.conns}</b> 个连接
              </>
            ) : (
              "，只保留已有连接"
            )}
            {o.closeBy ? (
              <>
                ，用完或最晚 <b>{lkClock(o.closeBy)}</b> 关闭
              </>
            ) : (
              "，用完自动关闭"
            )}
            ；正在用的不会断。
            <SwitchTip className="-my-1 ml-0.5" />
          </span>
        </div>
      ))}
      {attempts.map((a) => (
        <div
          key={`a${a.nodeId}`}
          className={redBox}
          data-leikwan-attempt-notice={a.nodeId}
          role="alert"
        >
          <AlertTriangle className="mt-0.5 shrink-0" size={16} />
          <span className="min-w-0 break-words">
            客户端还在连已停用的入口 <b>{a.name}</b>（10 分钟内 {a.count}{" "}
            次）：请在客户端断开重连；节点地址是 IP
            的请重新选利群汇聚订阅里的节点。
            <SwitchTip className="-my-1 ml-0.5" />
          </span>
        </div>
      ))}
    </>
  );
}
