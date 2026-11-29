import type { MouseEvent, ReactNode } from "react";

import { Button } from "@/shadcn-bridge/heroui/button";

// Plans 163 / 173 / 175 (rules page), shared with the tunnel page (plan 178):
// one look for collapsible groups — collapsed header, the open group's teal
// accent + sticky tinted header + tree line (CSS in styles/globals.css,
// `flvx-rule-group*` / `flvx-rule-tree*`) and the 「收起 · 组名」 footer.

export const treeGroupWrapperClass = (collapsed: boolean): string =>
  `flvx-rule-group overflow-hidden supports-[overflow:clip]:overflow-clip rounded-lg border border-divider bg-content1${collapsed ? "" : " flvx-rule-group-open"}`;

// The open group's header sticks (solid tint); collapsed headers are plain.
export const treeGroupHeaderClass = (collapsed: boolean): string =>
  collapsed
    ? "flex items-center justify-between bg-default-100/50 hover:bg-default-200/50 px-4 py-2.5 max-md:px-2 max-md:gap-1"
    : "flvx-rule-group-head-open sticky z-20 flex items-center justify-between border-b px-4 py-2.5 max-md:px-2 max-md:gap-1";

// Plan 339 r2 (item 14): the whole card is the tap target. A click counts
// only when it lands on the card itself — not on a control with its own
// action inside it (buttons, links, menus, `data-no-toggle`; the card's own
// toggle element is marked `data-card-toggle`), not inside a popover /
// dialog portal (React bubbles those through the tree, but the DOM node is
// outside the card) and not when it ends a text selection inside the card.
const OWN_ACTION =
  'button, a[href], input, textarea, select, label, [role="button"], [role="menuitem"], [role="menu"], [role="dialog"], [role="listbox"], [role="option"], [data-no-toggle]';

export const isCardTap = (event: MouseEvent<HTMLElement>): boolean => {
  const card = event.currentTarget;
  const target = event.target;

  if (!(target instanceof Element) || !card.contains(target)) return false;
  const hit = target.closest(OWN_ACTION);

  if (hit && hit !== card && !hit.hasAttribute("data-card-toggle"))
    return false;
  const picked = window.getSelection?.();

  return !(
    picked &&
    !picked.isCollapsed &&
    picked.toString().trim() &&
    card.contains(picked.anchorNode)
  );
};

export const TreeGroupHeader = ({
  collapsed,
  className,
  onToggle,
  guardTaps = false,
  children,
}: {
  collapsed: boolean;
  className: string;
  onToggle: () => void;
  /** Plan 339 r2: toggle only on {@link isCardTap} taps (我的节点 cards). */
  guardTaps?: boolean;
  children: ReactNode;
}) => (
  <div
    aria-expanded={!collapsed}
    className={`${className} cursor-pointer select-none transition-colors`}
    data-group-header=""
    role="button"
    tabIndex={0}
    onClick={(event) => {
      if (!guardTaps || isCardTap(event)) onToggle();
    }}
    onKeyDown={(e) => {
      if (e.target !== e.currentTarget) return;
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        onToggle();
      }
    }}
  >
    {children}
  </div>
);

export const TreeGroupChevron = ({ collapsed }: { collapsed: boolean }) => (
  <Button
    isIconOnly
    aria-label={collapsed ? "展开分组" : "折叠分组"}
    className="h-7 w-7 min-w-7 pointer-events-none"
    size="sm"
    variant="flat"
  >
    <svg
      aria-hidden="true"
      className={`h-4 w-4 transition-transform ${collapsed ? "-rotate-90" : "rotate-0"}`}
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="2"
      viewBox="0 0 24 24"
    >
      <path d="m6 9 6 6 6-6" />
    </svg>
  </Button>
);

// Plan 173: a clear end of the open group; closes it like the header.
// Plan 289: variant "region" = the 落地 page region groups (slim row tinted
// in the region colour, styles/globals.css `flvx-landing-region-footer`).
// Plan 348: variant "flat" = a group without a box (我的节点 servers): no
// border, no tint, a neutral pill (`flvx-tree-flat-footer`).
const FOOTER_CLASS = {
  group:
    "flvx-rule-group-footer flex w-full items-center justify-center border-t px-3 py-2",
  region:
    "flvx-landing-region-footer flex w-full items-center justify-center px-3 py-1.5",
  flat: "flvx-tree-flat-footer flex w-full items-center justify-center px-3 py-2",
};

export const TreeGroupFooter = ({
  name,
  onToggle,
  variant = "group",
}: {
  name: string;
  onToggle: () => void;
  variant?: "group" | "region" | "flat";
}) => (
  <button
    aria-label={`收起 ${name}`}
    className={FOOTER_CLASS[variant]}
    data-group-footer=""
    type="button"
    onClick={onToggle}
  >
    <span className="flvx-rule-group-footer-pill inline-flex min-w-0 max-w-full items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium">
      <svg
        aria-hidden="true"
        className="h-3.5 w-3.5 shrink-0"
        fill="none"
        stroke="currentColor"
        strokeLinecap="round"
        strokeLinejoin="round"
        strokeWidth="2"
        viewBox="0 0 24 24"
      >
        <path d="m18 15-6-6-6 6" />
      </svg>
      <span className="shrink-0">收起 ·</span>
      <span className="min-w-0 truncate">{name}</span>
    </span>
  </button>
);
