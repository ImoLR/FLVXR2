// Plan 378 公开探针 tags: 「皇冠」 on the flag, the price pill 「¥800/年」 and
// the phone list's days pill 「147 天」. Plan 383/385: the pills match the
// fork.200 table pills (12 px, 18 px line, semibold) on desktop and phone.
// Plain components, no state.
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

// Plan 392: 月付 = 橘红 (B), user 12-04 — sky read too close to the green
// days pill. The other candidates the user also liked (gallery
// :8791/probe-month-color/), swap the `month` line to use one:
//   sky (fork.200–204): "bg-sky-100 text-sky-700 dark:bg-sky-900/40 dark:text-sky-300"
//   A orange: "bg-orange-100 text-orange-700 dark:bg-orange-900/40 dark:text-orange-300"
//   C rose:   "bg-rose-100 text-rose-700 dark:bg-rose-900/40 dark:text-rose-300"
//   D yellow: "bg-yellow-100 text-yellow-700 dark:bg-yellow-900/40 dark:text-yellow-300"
//             (close to the 4–7 天 amber days pill)
const CYCLE_TONE: Record<ProbeCycle, string> = {
  year: "bg-violet-100 text-violet-700 dark:bg-violet-900/40 dark:text-violet-300",
  month:
    "bg-[#ffe4d6] text-[#d9480f] dark:bg-[rgba(140,40,10,0.45)] dark:text-[#ff9e6e]",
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

/** Plan 383: true when PricePill renders something. */
export function hasPriceTag(node: ProbeNode): boolean {
  return !!knownCycle(node.cycle) || !!(node.price && node.cur);
}

/** 80000 → 「800」, 3990 → 「39.9」, 450 → 「4.5」. */
export function formatPrice(cents: number): string {
  const v = Math.round(cents) / 100;

  return Number.isInteger(v) ? String(v) : String(Number(v.toFixed(2)));
}

const PILL =
  "inline-flex shrink-0 items-baseline gap-px whitespace-nowrap rounded-full tabular-nums";
// Plan 385: phone list and desktop share the fork.200 table pill
// (12 px / 600, 18 px high — the old 「在线 53 天」 pill).
const PRICE_BOX = "px-2 text-xs font-semibold leading-[18px]";
const PRICE_UNIT = "text-[11px] font-medium opacity-75";

/**
 * 「¥800/年」 (cycle tint), 「年付」 (no price), 「¥800」 (no cycle, neutral),
 * nothing when neither is set.
 */
export function PricePill({ node }: { node: ProbeNode }) {
  const cycle = knownCycle(node.cycle);
  const price = node.price && node.cur ? node.price : 0;

  if (!price && !cycle) return null;
  const tone = cycle ? CYCLE_TONE[cycle] : NEUTRAL_TONE;

  if (!price)
    return (
      <span className={`${PILL} ${PRICE_BOX} ${tone}`} data-probe-price="cycle">
        {CYCLE_WORD[cycle!]}
      </span>
    );

  return (
    <span className={`${PILL} ${PRICE_BOX} ${tone}`} data-probe-price="price">
      {node.cur}
      {formatPrice(price)}
      {cycle && <small className={PRICE_UNIT}>/{CYCLE_UNIT[cycle]}</small>}
    </span>
  );
}

/** Phone list 「147 天」 / 「过期 3 天」; nothing when the snapshot carries no
 *  days (the desktop keeps the fork.200 ExpiryPill). */
export function DaysPill({ node }: { node: ProbeNode }) {
  if (node.days === undefined) return null;

  return (
    <span
      className={`inline-flex shrink-0 items-center whitespace-nowrap rounded-full px-2 text-xs font-semibold leading-[18px] tabular-nums ${daysToneClass(node.days)}`}
      data-probe-days={node.days}
    >
      {daysText(node.days)}
    </span>
  );
}

// Crown box on the flag's top-left corner: phone = mockup v5 size (the 16 px
// name of the detail sheet), desk = scaled for 14 px names (table, cards and,
// since plan 385, the phone list).
const CROWN_BOX = {
  phone: "-left-[11px] -top-[14px] h-[17px] w-[22px]",
  desk: "-left-[9px] -top-[11px] h-[14px] w-[18px]",
};

/** The gold crown (mockup v5 SVG); sits on the flag's top-left corner. */
export function CrownIcon({ size = "phone" }: { size?: "phone" | "desk" }) {
  // One gradient per crown: ids must stay unique on the page.
  const gid = `probe-crown-${useId().replace(/[^a-zA-Z0-9_-]/g, "")}`;

  return (
    <svg
      aria-hidden
      className={`pointer-events-none absolute ${CROWN_BOX[size]} rotate-[-28deg] drop-shadow-[0_1px_1px_rgba(0,0,0,0.2)]`}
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
export function FlagCrown({
  node,
  size = "phone",
}: {
  node: ProbeNode;
  size?: "phone" | "desk";
}) {
  const flag = regionFlag(node.region);

  if (!flag && !node.crown) return null;

  return (
    <span
      aria-label={node.region ? regionName(node.region) : undefined}
      className={`relative inline-block shrink-0 ${flag ? "" : "w-3"}`}
      data-probe-crown={node.crown ? "1" : undefined}
      role={flag ? "img" : undefined}
    >
      {node.crown && <CrownIcon size={size} />}
      {flag}
    </span>
  );
}

/** Faint gold row tint of a crowned machine (left → transparent). */
export const CROWN_ROW_PHONE =
  "bg-[linear-gradient(90deg,#fde68a33,transparent_70%)] dark:bg-[linear-gradient(90deg,#f59e0b1f,transparent_70%)]";
export const CROWN_ROW_DESK =
  "bg-[linear-gradient(90deg,#fde68a40,transparent_45%)] dark:bg-[linear-gradient(90deg,#f59e0b24,transparent_45%)]";
/** Plan 383: the same tint on a crowned desktop card (from the top-left). */
export const CROWN_CARD =
  "bg-[linear-gradient(135deg,#fde68a4d,transparent_55%)] dark:bg-[linear-gradient(135deg,#f59e0b29,transparent_55%)]";

/** Status dot with a soft ring (green online / red offline). */
export function StatusDot({ online }: { online: boolean }) {
  return (
    <span
      aria-label={online ? "在线" : "离线"}
      className={`h-[7px] w-[7px] shrink-0 rounded-full ${online ? "bg-green-600 shadow-[0_0_0_2px_rgba(22,163,74,0.18)] dark:bg-green-400 dark:shadow-[0_0_0_2px_rgba(74,222,128,0.18)]" : "bg-red-600 shadow-[0_0_0_2px_rgba(220,38,38,0.18)] dark:bg-red-400 dark:shadow-[0_0_0_2px_rgba(248,113,113,0.18)]"}`}
      role="img"
    />
  );
}
