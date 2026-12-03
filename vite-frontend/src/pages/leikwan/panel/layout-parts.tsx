import type { ReactNode } from "react";

import { useRef } from "react";
import { ChevronRight, Minus, Plus } from "lucide-react";

import { HelpTip } from "@/components/help-tip";
import { lkFillerRef, useLkKeep } from "@/utils/lk-accordion";

/**
 * Plan 376 r5: the desktop page grid of 利群汇聚 (admin and user alike) —
 * left 专线 · 转发, right the side column (套餐流量 + 授权 / 流量 + 入口).
 * The side column fits 「[百度云广州] 101.96.213.164」 on one line in a 授权
 * card (13 px IP); the tree keeps its 760-px rule (rule-tree.tsx).
 */
export const LK_SIDE_GRID =
  "grid grid-cols-1 items-start gap-5 xl:grid-cols-[minmax(0,1fr)_320px]";

// Plan 270: small layout pieces of the 利群汇聚 page (approved design
// /leikwan-redesign/): the white card, the H5 tab pills and the H5 ＋/− card
// row (blue ＋ closed, red − open, details under a dashed line; one open per
// list; plan 351: the tapped row stays where it was; plan 353: lists use
// useLkAccordion — a row above that cannot collapse without a jump stays open
// until it is off-screen; plan 355: closing a row near the page bottom does
// not move it either — LkBottomFiller).

/**
 * Plan 355: 页面底部补一段（同背景）— the extra bit at the end of the 利群 page
 * (height 0 unless a close near the bottom needs it; lk-accordion sets and
 * shrinks it). Fully transparent (no background, border or text): the page
 * background simply continues. Not inside a space-y container, so it adds
 * nothing to the layout at height 0.
 */
export function LkBottomFiller() {
  return <div ref={lkFillerRef} aria-hidden="true" data-lk-filler="" />;
}

export function LkCard({
  children,
  className = "",
  ...rest
}: {
  children: ReactNode;
  className?: string;
} & Record<`data-${string}`, unknown>) {
  return (
    <section
      className={`rounded-2xl border border-divider bg-content1 ${className}`}
      {...rest}
    >
      {children}
    </section>
  );
}

export function LkCardTitle({
  title,
  chip,
  hint,
  tip,
  right,
}: {
  title: string;
  chip?: ReactNode;
  hint?: ReactNode;
  /** Plan 346: nice-to-know text behind a ⓘ right after the title. */
  tip?: ReactNode;
  right?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        {/* Plan 346: the ⓘ sticks to the title (never wraps away from it). */}
        <span className="inline-flex items-center gap-1">
          <h2 className="text-base font-semibold">{title}</h2>
          {tip && <HelpTip label={title}>{tip}</HelpTip>}
        </span>
        {chip}
        {hint && <span className="text-xs text-default-500">{hint}</span>}
      </div>
      {right}
    </div>
  );
}

/** H5 tab pill: selected = teal tint, others = plain card pill. */
export function LkTab({
  active,
  children,
  onPress,
}: {
  active: boolean;
  children: ReactNode;
  onPress: () => void;
}) {
  return (
    <button
      aria-pressed={active}
      className={`h-9 shrink-0 whitespace-nowrap rounded-full px-4 text-sm transition-colors ${
        active
          ? "bg-teal-500/20 font-semibold text-teal-800 dark:bg-teal-400/20 dark:text-teal-200"
          : "border border-divider bg-content1 text-default-600"
      }`}
      type="button"
      onClick={onPress}
    >
      {children}
    </button>
  );
}

export function LkChevron({ open }: { open: boolean }) {
  return (
    <ChevronRight
      aria-hidden="true"
      className={`shrink-0 text-default-500 transition-transform ${open ? "rotate-90" : ""}`}
      size={16}
    />
  );
}

/** Round ＋/− toggle (blue when closed, red when open). */
export function LkToggle({
  open,
  onToggle,
}: {
  open: boolean;
  onToggle: () => void;
}) {
  return (
    <button
      data-expand-toggle
      aria-expanded={open}
      aria-label={open ? "收起详情" : "展开详情"}
      className={`flex h-7 w-8 shrink-0 items-center justify-center rounded-lg ${
        open
          ? "bg-red-500/15 text-red-700 dark:bg-red-400/20 dark:text-red-300"
          : "bg-blue-500/15 text-blue-700 dark:bg-blue-400/20 dark:text-blue-300"
      }`}
      type="button"
      onClick={(e) => {
        e.stopPropagation();
        onToggle();
      }}
    >
      {open ? <Minus size={16} /> : <Plus size={16} />}
    </button>
  );
}

/** H5 card row: dot + name (wraps) + chip + ＋/−; details below.
 *  Plan 376 r4: `fixed` = the same card always open, no ＋/− (desktop 授权
 *  cards mirror the phone's). */
export function LkExpandCard({
  name,
  dot,
  chip,
  leading,
  open,
  onToggle,
  onTap,
  fixed = false,
  children,
  className = "",
  ...rest
}: {
  name: ReactNode;
  dot?: ReactNode;
  chip?: ReactNode;
  leading?: ReactNode;
  open: boolean;
  /** r4: always open, header not a toggle (desktop) */
  fixed?: boolean;
  /** a single row (not in a one-open list): plain toggle, kept in place */
  onToggle?: () => void;
  /** Plan 353: the row of a useLkAccordion list (`{...acc.item(key)}`) —
   *  the list keeps the tapped row still itself */
  onTap?: (head?: HTMLElement | null) => void;
  children: ReactNode;
  className?: string;
} & Record<`data-${string}`, unknown>) {
  // Plan 351: a tap keeps this row under the finger — instant, before paint,
  // no glide. Plan 353: rows of a one-open list hand the tap to the list.
  const rowRef = useRef<HTMLDivElement>(null);
  const keep = useLkKeep();
  const toggle = () => {
    if (onTap) {
      onTap(rowRef.current);

      return;
    }
    // Plan 355: closing near the page bottom keeps the row still too.
    keep(rowRef.current, open);
    onToggle?.();
  };

  if (fixed)
    return (
      <div
        className={`rounded-xl border border-divider bg-content1 ${className}`}
        data-expand-fixed=""
        {...rest}
      >
        {/* A narrow column (desktop 授权, LK_SIDE_GRID): a long chip drops
            under the name instead of squeezing it. */}
        <div className="flex min-h-[48px] flex-wrap items-center gap-x-2 gap-y-1 py-1.5 pl-3 pr-3">
          {leading}
          {dot}
          <span className="min-w-0 break-words text-sm font-semibold leading-5">
            {name}
          </span>
          {chip && (
            <span className="ml-auto inline-flex min-w-0 max-w-full">
              {chip}
            </span>
          )}
        </div>
        <div className="mx-2.5 space-y-2 border-t border-dashed border-divider px-1 pb-3 pt-2.5">
          {children}
        </div>
      </div>
    );

  return (
    <div
      className={`rounded-xl border border-divider bg-content1 ${className}`}
      data-expand-open={open ? "" : undefined}
      data-expand-row=""
      {...rest}
    >
      {/* The whole row toggles; the ＋ button is the accessible control. */}
      {/* eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions */}
      <div
        ref={rowRef}
        className="flex min-h-[48px] cursor-pointer select-none items-center gap-2 py-1.5 pl-3 pr-2"
        data-expand-head=""
        onClick={toggle}
      >
        {leading}
        {dot}
        <span className="min-w-0 flex-1 break-words text-sm font-semibold leading-5">
          {name}
        </span>
        {chip}
        <LkToggle open={open} onToggle={toggle} />
      </div>
      {open && (
        <div
          data-expand-body
          className="mx-2.5 space-y-2 border-t border-dashed border-divider px-1 pb-3 pt-2.5"
        >
          {children}
        </div>
      )}
    </div>
  );
}

/** One label / value line of an H5 card's details. */
export function LkField({
  label,
  children,
  compact = false,
}: {
  label: string;
  children: ReactNode;
  /** Plan 376 r5: the 授权 / 入口 / 流量 cards — a narrower label column
   *  (3 characters) so 「[百度云广州] 101.96.213.164」 fits one line in the
   *  desktop side column */
  compact?: boolean;
}) {
  return (
    <div
      className={`flex text-[13px] leading-6 ${compact ? "gap-2" : "gap-3"}`}
    >
      <span
        className={`shrink-0 text-default-500 ${compact ? "w-10" : "w-12"}`}
        data-lk-label=""
      >
        {label}
      </span>
      {/* r4: break-words (not break-all) — a time or number moves to the
          next line whole (「最晚 20:56」), a long address still breaks. */}
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1 break-words">
        {children}
      </div>
    </div>
  );
}

export function LkDot({
  ok = true,
  off = false,
  title,
}: {
  ok?: boolean;
  /** Plan 295: offline = red */
  off?: boolean;
  title?: string;
}) {
  return (
    <span
      aria-label={title}
      className={`h-2 w-2 shrink-0 rounded-full ${off ? "bg-red-500" : ok ? "bg-green-500" : "bg-slate-400"}`}
      role="img"
      title={title}
    />
  );
}
