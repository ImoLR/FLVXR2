import type { ReactNode } from "react";

import { ChevronDown, Globe } from "lucide-react";

import { landingProtocolLabel, landingProtocolShortLabel } from "@/api/landing";
import {
  Dropdown,
  DropdownMenu,
  DropdownTrigger,
} from "@/shadcn-bridge/heroui/dropdown";

// Plan 149: the one tinted chip of the 落地 pages. The bridge Chip renders
// solid colours (its bg-opacity-15 has no effect) or white bordered chips; the
// user wants neither: one consistent palette of tinted pills, readable in light
// and dark mode.
//
// Palette (keep it the same everywhere on 落地):
//   green  = online / 运行中 / 直连 / 剩余 > 7 天 / 长期有效
//   slate  = offline / 已停用 / disabled / neutral info
//   purple = 单向/双向 · 倍率, 规则 N, counts, 经规则转发, 妙妙屋共享
//   teal   = other outbounds (rule actions); the 出口 chip itself is the
//            petrol-cyan EgressPill (plan 339)
//   pink   = 协议
//   cyan   = FLVX 自有落地 (same accent as the monitor tab)
//   amber  = warnings (≤ 7 天, 待升级, 同步中 …)
//   red    = errors / 封锁 / 已过期
export type LandingTone =
  | "green"
  | "slate"
  | "purple"
  | "teal"
  | "pink"
  | "cyan"
  | "amber"
  | "red"
  // Plan 272: 利群汇聚 (violet, like the 诊断 / 利群 accents)
  | "violet";

export const landingToneClass: Record<LandingTone, string> = {
  green:
    "bg-green-500/15 text-green-700 dark:bg-green-400/15 dark:text-green-300",
  slate:
    "bg-slate-500/15 text-slate-600 dark:bg-slate-400/20 dark:text-slate-300",
  purple:
    "bg-purple-500/15 text-purple-700 dark:bg-purple-400/20 dark:text-purple-300",
  teal: "bg-teal-500/15 text-teal-700 dark:bg-teal-400/15 dark:text-teal-300",
  pink: "bg-pink-500/15 text-pink-700 dark:bg-pink-400/20 dark:text-pink-300",
  cyan: "bg-cyan-500/15 text-cyan-700 dark:bg-cyan-400/15 dark:text-cyan-300",
  amber:
    "bg-amber-500/15 text-amber-700 dark:bg-amber-400/15 dark:text-amber-300",
  red: "bg-red-500/15 text-red-700 dark:bg-red-400/20 dark:text-red-300",
  violet:
    "bg-violet-500/15 text-violet-700 dark:bg-violet-400/20 dark:text-violet-300",
};

const pillBase =
  "inline-flex max-w-full shrink-0 items-center gap-1 whitespace-nowrap rounded-full px-2 text-xs font-semibold leading-[18px]";

/** Bridge Chip colours mapped onto the palette (for shared colour tables). */
export function toneOf(
  color: "default" | "primary" | "secondary" | "success" | "warning" | "danger",
): LandingTone {
  switch (color) {
    case "success":
      return "green";
    case "warning":
      return "amber";
    case "danger":
      return "red";
    case "secondary":
      return "purple";
    case "primary":
      return "teal";
  }

  return "slate";
}

/** Rule action tone: 封锁 red, 直连 green, other outbounds teal, 插入时选择 purple. */
export function actionTone(action: string): LandingTone {
  if (action === "block") return "red";
  if (!action || action === "direct") return "green";
  if (action === "ask") return "purple";

  return "teal";
}

export function Pill({
  tone,
  children,
  className = "",
  icon,
  title,
  wrap = false,
}: {
  tone: LandingTone;
  children: ReactNode;
  className?: string;
  icon?: ReactNode;
  title?: string;
  /** Plan 270: long text wraps inside the pill instead of being cut. */
  wrap?: boolean;
}) {
  return (
    <span
      className={`${pillBase} ${landingToneClass[tone]} ${wrap ? "!shrink !whitespace-normal py-px" : ""} ${className}`}
      data-landing-pill={tone}
      title={title}
    >
      {icon}
      <span className={wrap ? "min-w-0 break-words" : "min-w-0 truncate"}>
        {children}
      </span>
    </span>
  );
}

/**
 * Plan 339: the 出口 family (user: 「强制 IPv4」 not blue, still eye-catching,
 * distinct from green 在线/正常/创建, orange 链式代理, pink 协议, purple 双向,
 * amber 设置). One petrol-cyan family: every real choice (强制 IPv4 / 强制
 * IPv6 / WARP / 代理 / FLVX 落地) = solid #007595 (Tailwind v4 cyan-700) with
 * white text, ≈ 5.3:1 (WCAG AA) in light and dark mode; 直连 = the quiet
 * member (tinted, cyan-800 / cyan-200 ink); 封锁 = red. Plan 333 round 2 had
 * solid blue-600 here.
 */
export const egressPillClass =
  "bg-[#007595] text-white shadow-sm shadow-cyan-900/25 dark:bg-[#007595] dark:text-white dark:shadow-none dark:ring-1 dark:ring-inset dark:ring-cyan-200/35";

export const egressQuietClass =
  "bg-cyan-500/12 text-cyan-800 ring-1 ring-inset ring-cyan-600/20 dark:bg-cyan-400/12 dark:text-cyan-200 dark:ring-cyan-300/25";

export type EgressKind = "strong" | "quiet" | "block";

export const egressKind = (label?: string): EgressKind =>
  !label || label === "直连" ? "quiet" : label === "封锁" ? "block" : "strong";

export function EgressPill({
  label,
  title,
  prefix = false,
  className = "",
}: {
  /** the outbound name, e.g. 「强制 IPv4」 ("" = 直连) */
  label?: string;
  title?: string;
  /** show 「出口：」 before the name (node card override). */
  prefix?: boolean;
  className?: string;
}) {
  const name = label || "直连";
  const kind = egressKind(label);
  const tone =
    kind === "strong"
      ? egressPillClass
      : kind === "block"
        ? landingToneClass.red
        : egressQuietClass;

  return (
    <span
      className={`${pillBase} ${tone} ${className}`}
      data-egress-kind={kind}
      data-landing-pill="egress"
      title={title || `出口：${name}`}
    >
      <Globe aria-hidden className="h-3 w-3 shrink-0" strokeWidth={2.4} />
      <span className="min-w-0 truncate">
        {prefix ? `出口：${name}` : name}
      </span>
    </span>
  );
}

/**
 * Plan 149: all protocols of a server in ONE chip. One protocol shows its
 * name; more show 「SS2022 等 N 种」 (compact: 「协议 · N」). Tap / click opens the
 * full list (works on touch, uses only the data already loaded).
 */
export function ProtocolPill({
  protocols,
  compact = false,
}: {
  protocols: string[];
  compact?: boolean;
}) {
  if (!protocols.length) return null;
  const labels = protocols.map(landingProtocolLabel);
  const first = landingProtocolShortLabel(protocols[0]);
  const text =
    labels.length === 1
      ? first
      : compact
        ? `协议 · ${labels.length}`
        : `${first} 等 ${labels.length} 种`;

  return (
    <Dropdown>
      <DropdownTrigger>
        <button
          aria-label={`协议：${labels.join("、")}`}
          className={`${pillBase} ${landingToneClass.pink} cursor-pointer hover:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-pink-500 dark:hover:brightness-110`}
          data-landing-pill="pink"
          title={labels.join("、")}
          type="button"
        >
          <span className="min-w-0 truncate">{text}</span>
          <ChevronDown aria-hidden className="h-3 w-3 shrink-0" />
        </button>
      </DropdownTrigger>
      <DropdownMenu aria-label="协议">
        <div className="flvx-landing max-w-[80vw] space-y-1.5 p-2">
          <p className="text-xs text-default-500">
            支持的协议（{labels.length}）
          </p>
          <div className="flex flex-wrap gap-1">
            {labels.map((label) => (
              <Pill key={label} tone="pink">
                {label}
              </Pill>
            ))}
          </div>
        </div>
      </DropdownMenu>
    </Dropdown>
  );
}

type ChipColor =
  | "default"
  | "primary"
  | "secondary"
  | "success"
  | "warning"
  | "danger";

/**
 * Plan 149: drop-in for the bridge Chip on the 落地 admin pages (same props):
 * flat colours become their tinted tone, bordered / default chips tinted
 * slate. Text-colour overrides of the old white chips are dropped.
 */
export function TintChip({
  color = "default",
  variant,
  className = "",
  children,
  title,
}: {
  color?: ChipColor;
  variant?: "solid" | "flat" | "light" | "bordered";
  size?: "sm" | "md" | "lg";
  className?: string;
  children: ReactNode;
  title?: string;
}) {
  const tone = variant === "bordered" ? "slate" : toneOf(color);
  const kept = className
    .split(/\s+/)
    .filter((c) => c && !/^(dark:)?text-default-\d+$/.test(c))
    .join(" ");

  return (
    <Pill className={kept} title={title} tone={tone}>
      {children}
    </Pill>
  );
}
