// Plan 419: the small pieces of the Telegram Mini App pages (「我的状态」 and
// the account picker) in the panel's 主页 look: cards with a tinted icon
// tile (MetricCard), tinted pills (the 落地 palette, ui-button-color-style)
// and slim bars (the 主页 「服务器流量」 Meter palette). Kept local so the
// /tg chunk stays small (no 落地 / dashboard modules pulled in).

import type { ReactNode } from "react";

import { Card, CardBody } from "@/shadcn-bridge/heroui/card";

export type TgTone =
  | "green"
  | "teal"
  | "cyan"
  | "sky"
  | "blue"
  | "violet"
  | "purple"
  | "pink"
  | "amber"
  | "orange"
  | "red"
  | "slate";

// Same classes as the 落地 Pill palette (landingToneClass).
const toneClass: Record<TgTone, string> = {
  green:
    "bg-green-500/15 text-green-700 dark:bg-green-400/15 dark:text-green-300",
  teal: "bg-teal-500/15 text-teal-700 dark:bg-teal-400/15 dark:text-teal-300",
  cyan: "bg-cyan-500/15 text-cyan-700 dark:bg-cyan-400/15 dark:text-cyan-300",
  sky: "bg-sky-500/15 text-sky-700 dark:bg-sky-400/15 dark:text-sky-300",
  blue: "bg-blue-500/15 text-blue-700 dark:bg-blue-400/20 dark:text-blue-300",
  violet:
    "bg-violet-500/15 text-violet-700 dark:bg-violet-400/20 dark:text-violet-300",
  purple:
    "bg-purple-500/15 text-purple-700 dark:bg-purple-400/20 dark:text-purple-300",
  pink: "bg-pink-500/15 text-pink-700 dark:bg-pink-400/20 dark:text-pink-300",
  amber:
    "bg-amber-500/15 text-amber-700 dark:bg-amber-400/15 dark:text-amber-300",
  orange:
    "bg-orange-500/15 text-orange-700 dark:bg-orange-400/15 dark:text-orange-300",
  red: "bg-red-500/15 text-red-700 dark:bg-red-400/20 dark:text-red-300",
  slate:
    "bg-slate-500/15 text-slate-600 dark:bg-slate-400/20 dark:text-slate-300",
};

/** A tinted pill (never grey / white). */
export function Tag({
  tone,
  icon,
  shrink = false,
  children,
  className = "",
  ...rest
}: {
  tone: TgTone;
  icon?: ReactNode;
  /** plan 435 r3: may shrink (text ellipsis) instead of pushing its row
   *  wider — the protocol chip next to the 「使用中」 pill at 360 px */
  shrink?: boolean;
  children: ReactNode;
  className?: string;
  /** plan 445: hover text (desktop) */
  title?: string;
} & DataAttrs) {
  return (
    <span
      className={`inline-flex max-w-full ${shrink ? "min-w-0" : "shrink-0"} items-center gap-1 whitespace-nowrap rounded-full px-2 text-xs font-semibold leading-5 ${toneClass[tone]} ${className}`}
      {...rest}
    >
      {icon ? (
        <span aria-hidden className="flex shrink-0 [&>svg]:h-3 [&>svg]:w-3">
          {icon}
        </span>
      ) : null}
      <span className="min-w-0 truncate">{children}</span>
    </span>
  );
}

/** `data-*` attributes passed through (shots / checks hook on them). */
export type DataAttrs = { [k: `data-${string}`]: string | undefined };

/** Round 2: a card title as one tinted pill (入口服务器 / 落地服务器).
 * Plan 428: size "lg" = one step bigger (the 线路状态 section titles). */
export function TitlePill({
  tone,
  icon,
  children,
  size = "md",
}: {
  tone: TgTone;
  icon: ReactNode;
  children: ReactNode;
  size?: "md" | "lg";
}) {
  const lg = size === "lg";

  return (
    <h2
      className={`inline-flex shrink-0 items-center gap-1.5 rounded-full font-semibold ${
        lg ? "px-3 py-1 text-base leading-6" : "px-2.5 py-1 text-sm leading-5"
      } ${toneClass[tone]}`}
    >
      <span
        aria-hidden
        className={`flex shrink-0 ${lg ? "[&>svg]:h-[18px] [&>svg]:w-[18px]" : "[&>svg]:h-4 [&>svg]:w-4"}`}
      >
        {icon}
      </span>
      {children}
    </h2>
  );
}

// Icon tile colours of the section cards (MetricCard style).
const tileClass: Record<TgTone, string> = {
  green: "bg-green-100 text-green-600 dark:bg-green-500/20 dark:text-green-400",
  teal: "bg-teal-100 text-teal-600 dark:bg-teal-500/20 dark:text-teal-400",
  cyan: "bg-cyan-100 text-cyan-600 dark:bg-cyan-500/20 dark:text-cyan-400",
  sky: "bg-sky-100 text-sky-600 dark:bg-sky-500/20 dark:text-sky-400",
  blue: "bg-blue-100 text-blue-600 dark:bg-blue-500/20 dark:text-blue-400",
  violet:
    "bg-violet-100 text-violet-600 dark:bg-violet-500/20 dark:text-violet-400",
  purple:
    "bg-purple-100 text-purple-600 dark:bg-purple-500/20 dark:text-purple-400",
  pink: "bg-pink-100 text-pink-600 dark:bg-pink-500/20 dark:text-pink-400",
  amber: "bg-amber-100 text-amber-600 dark:bg-amber-500/20 dark:text-amber-400",
  orange:
    "bg-orange-100 text-orange-600 dark:bg-orange-500/20 dark:text-orange-400",
  red: "bg-red-100 text-red-600 dark:bg-red-500/20 dark:text-red-400",
  slate: "bg-slate-100 text-slate-600 dark:bg-slate-500/20 dark:text-slate-400",
};

export function IconTile({ tone, icon }: { tone: TgTone; icon: ReactNode }) {
  return (
    <span
      aria-hidden
      className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-lg [&>svg]:h-4 [&>svg]:w-4 ${tileClass[tone]}`}
    >
      {icon}
    </span>
  );
}

/** The 主页 card (border + shadow-md). */
export const CARD_CLASS =
  "border border-gray-200 shadow-md dark:border-default-200";

/** Plan 427 (线路状态, 方案 B): one item (line / node / server) as an inner
 *  card inside a section card marked `data-tg-section` (the muted outer
 *  surface) — the 主页 「服务器流量」 layering; colours in styles/globals.css. */
export const INNER_CARD_CLASS = "flvx-tg-inner";

/** A section card: icon tile + title (+ pills / an action on the right). */
export function Section({
  tone,
  icon,
  title,
  extra,
  action,
  children,
  name,
}: {
  tone: TgTone;
  icon: ReactNode;
  title: ReactNode;
  extra?: ReactNode;
  action?: ReactNode;
  children: ReactNode;
  name: string;
}) {
  return (
    <Card className={CARD_CLASS} data-tg-status-card={name}>
      <CardBody className="p-3.5">
        <div className="flex items-center gap-2.5">
          <IconTile icon={icon} tone={tone} />
          <h2 className="shrink-0 text-base font-semibold text-foreground">
            {title}
          </h2>
          <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1">
            {extra}
          </div>
          {action}
        </div>
        <div className="mt-3">{children}</div>
      </CardBody>
    </Card>
  );
}

export type BarLevel = "normal" | "warn" | "full" | "soft";

// The 主页 Meter palette (traffic-shared.tsx, plan 411).
const barFill: Record<BarLevel, string> = {
  normal: "bg-[#0d9488]",
  warn: "bg-[#f59e0b] dark:bg-[#bf8a00]",
  full: "bg-[#dc2626] dark:bg-[#e83f5b]",
  soft: "bg-[#14b8a6] dark:bg-[#0d9488]/70",
};
const barTrack: Record<BarLevel, string> = {
  normal: "bg-teal-500/15 dark:bg-teal-400/15",
  warn: "bg-amber-500/15 dark:bg-amber-400/15",
  full: "bg-red-500/15 dark:bg-red-400/20",
  soft: "bg-default-100 dark:bg-default-100",
};

export const barLevel = (percent: number): BarLevel =>
  percent >= 100 ? "full" : percent >= 80 ? "warn" : "normal";

/** Slim rounded bar; percent clamped to 0–100, a sliver stays visible. */
export function Bar({
  percent,
  level = "normal",
  label,
  thick = false,
  size,
}: {
  percent: number;
  level?: BarLevel;
  label: string;
  thick?: boolean;
  /** round 2: "thin" = the node rows under a 落地 server */
  size?: "thin";
}) {
  const width = Math.max(0, Math.min(100, percent));
  const height = thick ? "h-2.5" : size === "thin" ? "h-1" : "h-1.5";

  return (
    <div
      aria-label={label}
      aria-valuemax={100}
      aria-valuemin={0}
      aria-valuenow={Math.round(width)}
      className={`${height} w-full overflow-hidden rounded-full ${barTrack[level]}`}
      role="meter"
    >
      <div
        className={`h-full rounded-full ${barFill[level]}`}
        style={{ width: width > 0 ? `max(${width}%, 3px)` : "0%" }}
      />
    </div>
  );
}

const AVATAR_TONES = [
  "from-teal-500 to-cyan-500",
  "from-violet-500 to-fuchsia-500",
  "from-sky-500 to-blue-500",
  "from-amber-500 to-orange-500",
  "from-emerald-500 to-green-500",
  "from-pink-500 to-rose-500",
];

/** A round initial (colour from the user id, stable). */
export function Avatar({
  name,
  id,
  size = 44,
}: {
  name: string;
  id: number;
  size?: number;
}) {
  const ch = Array.from(name.trim())[0]?.toUpperCase() || "?";

  return (
    <span
      aria-hidden
      className={`flex shrink-0 items-center justify-center rounded-full bg-gradient-to-br font-semibold text-white ${AVATAR_TONES[Math.abs(id) % AVATAR_TONES.length]}`}
      style={{
        width: size,
        height: size,
        fontSize: Math.round(size * 0.42),
      }}
    >
      {ch}
    </span>
  );
}

// ─── numbers & dates ────────────────────────────────────────────────

export const GB = 1024 * 1024 * 1024;
export const DAY = 86_400_000;

/** Same units as the 主页 cards: B / KB / MB / GB, 2 decimals. */
export function bytes(v: number) {
  if (!v || v <= 0) return "0 B";
  if (v < 1024) return `${v} B`;
  if (v < 1024 * 1024) return `${(v / 1024).toFixed(2)} KB`;
  if (v < GB) return `${(v / (1024 * 1024)).toFixed(2)} MB`;

  return `${(v / GB).toFixed(2)} GB`;
}

/** A limit as the admin typed it: whole GB without decimals. */
export function limitText(v: number) {
  const gb = v / GB;

  if (gb >= 1 && Math.abs(gb - Math.round(gb)) < 0.005) {
    return `${Math.round(gb)} GB`;
  }

  return bytes(v);
}

export function pctText(p: number) {
  if (p <= 0) return "0%";
  if (p < 0.1) return "<0.1%";

  return `${p.toFixed(1)}%`;
}

/** yyyy-mm-dd in Taiwan time (the panel's dates). */
export function twDate(ms: number) {
  const p = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Taipei",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).formatToParts(new Date(ms));
  const g = (t: string) => p.find((x) => x.type === t)?.value ?? "";

  return `${g("year")}-${g("month")}-${g("day")}`;
}

/** Whole days from today (TW) to a yyyy-mm-dd day. */
export function daysUntilDay(day: string, now = Date.now()) {
  const a = Date.parse(`${twDate(now)}T00:00:00Z`);
  const b = Date.parse(`${day}T00:00:00Z`);

  return Number.isFinite(a) && Number.isFinite(b)
    ? Math.round((b - a) / DAY)
    : 0;
}

export interface ExpiryInfo {
  tone: TgTone;
  text: string;
  /** The ⓘ text 「2027-02-02 到期」 ("" = no date: 永久有效). */
  tip: string;
  /** ≤ 7 days left or expired */
  warn: boolean;
  expired: boolean;
}

/** More than this many days left reads 「长期有效」 (round 2: not 「还有 10762 天」). */
export const LONG_TERM_DAYS = 3650;

/** Round 3: ONE small tag without the date — 「还有 48 天」 green, amber
 *  ≤ 7 天, red 「已过期 3 天」; the date only behind the ⓘ (`tip`).
 *  More than 10 years: 「长期有效」 (calm teal). Days round up, like the
 *  bot's /me. */
export function expiryInfo(expTime: number, now = Date.now()): ExpiryInfo {
  if (!expTime || expTime <= 0)
    return {
      tone: "teal",
      text: "永久有效",
      tip: "",
      warn: false,
      expired: false,
    };
  const tip = `${twDate(expTime)} 到期`;

  if (expTime <= now) {
    const ago = Math.max(1, Math.ceil((now - expTime) / DAY));

    return {
      tone: "red",
      text: `已过期 ${ago} 天`,
      tip,
      warn: true,
      expired: true,
    };
  }
  const left = Math.ceil((expTime - now) / DAY);

  if (left > LONG_TERM_DAYS)
    return { tone: "teal", text: "长期有效", tip, warn: false, expired: false };

  return {
    tone: left <= 7 ? "amber" : "green",
    text: `还有 ${left} 天`,
    tip,
    warn: left <= 7,
    expired: false,
  };
}

/** Account state: 正常 / 已过期 / 已停用. */
export function accountState(
  status: number,
  expTime: number,
  now = Date.now(),
): { tone: TgTone; text: string } {
  if (status === 0) return { tone: "slate", text: "已停用" };
  if (expTime > 0 && expTime <= now) return { tone: "red", text: "已过期" };

  return { tone: "green", text: "正常" };
}
