// Plan 378 公开探针 tags shared by the phone list, the desktop rows and the
// cards: 「皇冠」 on the flag, the price pill 「¥800/年」 and the days pill
// 「147 天」. Plain components, no state.
import type { ProbeCycle, ProbeNode } from "./api";

import { useId } from "react";

import { regionFlag, regionName } from "@/utils/region";

/** Days pill colours (probe only; the 节点 page keeps its own rule). */
export function daysToneClass(days: number): string {
  if (days <= 3)
    return "bg-red-100 text-red-600 dark:bg-red-900/40 dark:text-red-400";
  if (days <= 7)
    return "bg-amber-100 text-amber-700 dark:bg-amber-900/40 dark:text-amber-400";

  return "bg-green-100 text-green-600 dark:bg-green-900/40 dark:text-green-400";
}

export function daysText(days: number): string {
  return days < 0 ? `过期 ${-days} 天` : `${days} 天`;
}

const CYCLE_TONE: Record<ProbeCycle, string> = {
  year: "bg-violet-100 text-violet-700 dark:bg-violet-900/40 dark:text-violet-300",
  month: "bg-sky-100 text-sky-700 dark:bg-sky-900/40 dark:text-sky-300",
  quarter: "bg-teal-100 text-teal-700 dark:bg-teal-900/40 dark:text-teal-300",
  halfyear:
    "bg-indigo-100 text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300",
};
const NEUTRAL_TONE =
  "bg-slate-100 text-slate-600 dark:bg-slate-700/40 dark:text-slate-300";

const CYCLE_UNIT: Record<ProbeCycle, string> = {
  year: "年",
  month: "月",
  quarter: "季",
  halfyear: "半年",
};
const CYCLE_WORD: Record<ProbeCycle, string> = {
  year: "年付",
  month: "月付",
  quarter: "季付",
  halfyear: "半年付",
};

const knownCycle = (c?: string): ProbeCycle | undefined =>
  c && c in CYCLE_UNIT ? (c as ProbeCycle) : undefined;

/** 80000 → 「800」, 3990 → 「39.9」, 450 → 「4.5」. */
export function formatPrice(cents: number): string {
  const v = Math.round(cents) / 100;

  return Number.isInteger(v) ? String(v) : String(Number(v.toFixed(2)));
}

const PILL =
  "inline-flex shrink-0 items-baseline gap-px whitespace-nowrap rounded-full px-[9px] font-bold tabular-nums";

/**
 * 「¥800/年」 (cycle tint), 「年付」 (no price), 「¥800」 (no cycle, neutral),
 * nothing when neither is set.
 */
export function PricePill({
  node,
  size = "phone",
}: {
  node: ProbeNode;
  size?: "phone" | "desk";
}) {
  const cycle = knownCycle(node.cycle);
  const price = node.price && node.cur ? node.price : 0;

  if (!price && !cycle) return null;
  const tone = cycle ? CYCLE_TONE[cycle] : NEUTRAL_TONE;
  const box =
    size === "desk"
      ? "text-[12.5px] leading-[22px]"
      : "text-[12.5px] leading-[21px]";

  if (!price)
    return (
      <span className={`${PILL} ${box} ${tone}`} data-probe-price="cycle">
        {CYCLE_WORD[cycle!]}
      </span>
    );

  return (
    <span className={`${PILL} ${box} ${tone}`} data-probe-price="price">
      {node.cur}
      {formatPrice(price)}
      {cycle && (
        <small className="text-[10.5px] font-semibold opacity-75">
          /{CYCLE_UNIT[cycle]}
        </small>
      )}
    </span>
  );
}

/** 「147 天」 / 「过期 3 天」; nothing when the snapshot carries no days. */
export function DaysPill({
  node,
  size = "phone",
}: {
  node: ProbeNode;
  size?: "phone" | "desk";
}) {
  if (node.days === undefined) return null;

  return (
    <span
      className={`inline-flex shrink-0 items-center whitespace-nowrap rounded-full px-2 font-bold tabular-nums ${size === "desk" ? "text-xs leading-[22px]" : "text-[11.5px] leading-5"} ${daysToneClass(node.days)}`}
      data-probe-days={node.days}
    >
      {daysText(node.days)}
    </span>
  );
}

/** The gold crown (mockup v5 SVG); sits on the flag's top-left corner. */
export function CrownIcon({ className = "" }: { className?: string }) {
  // One gradient per crown: ids must stay unique on the page.
  const gid = `probe-crown-${useId().replace(/[^a-zA-Z0-9_-]/g, "")}`;

  return (
    <svg
      aria-hidden
      className={`pointer-events-none absolute -left-[11px] -top-[14px] h-[17px] w-[22px] rotate-[-28deg] drop-shadow-[0_1px_1px_rgba(0,0,0,0.2)] ${className}`}
      viewBox="0 0 24 18"
    >
      <defs>
        <linearGradient id={gid} x1="0" x2="0" y1="0" y2="1">
          <stop offset="0" stopColor="#ffe27a" />
          <stop offset=".55" stopColor="#f5b301" />
          <stop offset="1" stopColor="#d48806" />
        </linearGradient>
      </defs>
      <path
        d="M2 6.5 7 10.5 12 2.5 17 10.5 22 6.5 20 15.5H4Z"
        fill={`url(#${gid})`}
        stroke="#b7791f"
        strokeLinejoin="round"
        strokeWidth="1"
      />
      <rect
        fill="#e0a106"
        height="2.4"
        rx="1"
        stroke="#b7791f"
        strokeWidth=".8"
        width="16"
        x="4"
        y="15"
      />
      <circle
        cx="2"
        cy="6"
        fill="#ffd34d"
        r="1.6"
        stroke="#b7791f"
        strokeWidth=".7"
      />
      <circle
        cx="12"
        cy="2"
        fill="#ffd34d"
        r="1.6"
        stroke="#b7791f"
        strokeWidth=".7"
      />
      <circle
        cx="22"
        cy="6"
        fill="#ffd34d"
        r="1.6"
        stroke="#b7791f"
        strokeWidth=".7"
      />
      <circle cx="12" cy="11" fill="#e11d48" r="1.3" />
    </svg>
  );
}

/** Flag (or an empty slot for a crown without a flag) + the crown. */
export function FlagCrown({ node }: { node: ProbeNode }) {
  const flag = regionFlag(node.region);

  if (!flag && !node.crown) return null;

  return (
    <span
      aria-label={node.region ? regionName(node.region) : undefined}
      className={`relative inline-block shrink-0 ${flag ? "" : "w-3"}`}
      data-probe-crown={node.crown ? "1" : undefined}
      role={flag ? "img" : undefined}
    >
      {node.crown && <CrownIcon />}
      {flag}
    </span>
  );
}

/** Faint gold row tint of a crowned machine (left → transparent). */
export const CROWN_ROW_PHONE =
  "bg-[linear-gradient(90deg,#fde68a33,transparent_70%)] dark:bg-[linear-gradient(90deg,#f59e0b1f,transparent_70%)]";
export const CROWN_ROW_DESK =
  "bg-[linear-gradient(90deg,#fde68a40,transparent_45%)] dark:bg-[linear-gradient(90deg,#f59e0b24,transparent_45%)]";

/** Status dot with a soft ring (green online / red offline). */
export function StatusDot({ online }: { online: boolean }) {
  return (
    <span
      aria-label={online ? "在线" : "离线"}
      className={`h-2 w-2 shrink-0 rounded-full ${online ? "bg-green-600 shadow-[0_0_0_3px_rgba(22,163,74,0.18)] dark:bg-green-400 dark:shadow-[0_0_0_3px_rgba(74,222,128,0.18)]" : "bg-red-600 shadow-[0_0_0_3px_rgba(220,38,38,0.18)] dark:bg-red-400 dark:shadow-[0_0_0_3px_rgba(248,113,113,0.18)]"}`}
      role="img"
    />
  );
}
