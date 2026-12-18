// Plan 341: a small ⓘ next to a field label that holds the "nice to know" text which used to sit
// under the field as grey small print. Desktop: hover shows it (no focus change), a click pins it.
// Phone: a tap toggles it (a scroll that starts on the icon does not open it). Keyboard: Enter /
// Space toggles, Esc closes. Same Radix dropdown family as the bridge `Dropdown` that the 我的节点
// ⓘ (ServerInfoButton) uses — the panel has no Popover / Tooltip primitive.
import type { ReactNode } from "react";

import { Info } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { cn } from "@/lib/utils";

const HOVER_OPEN_MS = 120;
const HOVER_CLOSE_MS = 200;

export function HelpTip({
  children,
  label,
  className,
  text,
  panelClassName,
  icon,
}: {
  children: ReactNode;
  /** What the tip is about (screen readers: 「<label>：说明」). */
  label: string;
  className?: string;
  /** Plan 372: a short question after the ⓘ (the 说明条 「利群汇聚是什么？」);
   *  the ⓘ and the text are one button. Without it: the plain ⓘ. */
  text?: ReactNode;
  /** Plan 372: extra classes for the bubble (e.g. a wider max width). */
  panelClassName?: string;
  /** Plan 434: another sign instead of the ⓘ (e.g. the amber ⚠). */
  icon?: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  // "hover" = opened by a resting mouse (closes when the mouse leaves);
  // "press" = click / tap / key (stays until pressed again, Esc or outside).
  const openedBy = useRef<"hover" | "press">("press");
  const timer = useRef<number | undefined>(undefined);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const clear = () => {
    if (timer.current !== undefined) window.clearTimeout(timer.current);
    timer.current = undefined;
  };

  useEffect(() => clear, []);

  const onEnter = (event: React.PointerEvent) => {
    if (event.pointerType !== "mouse") return;
    clear();
    if (!open)
      timer.current = window.setTimeout(() => {
        openedBy.current = "hover";
        setOpen(true);
      }, HOVER_OPEN_MS);
  };
  const onLeave = (event: React.PointerEvent) => {
    if (event.pointerType !== "mouse") return;
    clear();
    if (openedBy.current === "hover")
      timer.current = window.setTimeout(() => setOpen(false), HOVER_CLOSE_MS);
  };

  // Radix stays in charge of Esc / outside press / keyboard toggling.
  const onOpenChange = (next: boolean) => {
    clear();
    if (next) openedBy.current = "press";
    setOpen(next);
  };
  // Hover-opened tips never take the focus (the field being typed in keeps it).
  const noFocusSteal = {
    onOpenAutoFocus: (event: Event) => {
      if (openedBy.current === "hover") event.preventDefault();
    },
  } as Record<string, unknown>;

  return (
    <DropdownMenu modal={false} open={open} onOpenChange={onOpenChange}>
      <DropdownMenuTrigger asChild>
        <button
          ref={triggerRef}
          // With a visible question the button is named by it.
          aria-label={text ? undefined : `${label}：说明`}
          className={cn(
            text
              ? "inline-flex shrink-0 items-center gap-1 rounded-full px-1.5 py-0.5 align-middle text-xs font-medium text-default-600 transition-colors hover:bg-default-100 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/50 data-[state=open]:bg-default-100 data-[state=open]:text-foreground"
              : "inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full align-middle text-default-500 transition-colors hover:bg-default-100 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/50 data-[state=open]:bg-default-100 data-[state=open]:text-foreground",
            className,
          )}
          data-help-tip=""
          type="button"
          onClick={(event) => {
            // Inside a <label> / clickable row: only the tip reacts.
            event.preventDefault();
            event.stopPropagation();
            clear();
            if (open && openedBy.current === "press") {
              setOpen(false);
            } else {
              openedBy.current = "press";
              setOpen(true);
            }
          }}
          // Radix toggles on pointerdown; the click above decides instead, so a
          // hover-opened tip is pinned (not closed) by a click and a finger that
          // starts a scroll on the icon opens nothing.
          onPointerDown={(event) => event.preventDefault()}
          onPointerEnter={onEnter}
          onPointerLeave={onLeave}
        >
          {icon ?? <Info aria-hidden size={14} strokeWidth={2} />}
          {text}
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="start"
        className={cn(
          "flvx-help-tip w-max min-w-0 max-w-[min(18rem,calc(100vw-2rem))] whitespace-normal break-words p-2.5 text-xs leading-5 text-default-700",
          panelClassName,
        )}
        collisionPadding={12}
        data-help-tip-panel=""
        onCloseAutoFocus={(event) => {
          if (openedBy.current === "hover") event.preventDefault();
        }}
        onPointerDownOutside={(event) => {
          if (triggerRef.current?.contains(event.target as Node))
            event.preventDefault();
        }}
        onPointerEnter={(event) => {
          if (event.pointerType === "mouse") clear();
        }}
        onPointerLeave={onLeave}
        {...noFocusSteal}
      >
        {children}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** A field label with a ⓘ: `label={<TipLabel text="落地地址" tip="…" />}`. */
export function TipLabel({
  text,
  tip,
  className,
}: {
  text: ReactNode;
  tip: ReactNode;
  className?: string;
}) {
  // Inline (not flex): when a long label wraps, the ⓘ follows its last word.
  return (
    <span className={cn("inline", className)}>
      {text}
      <HelpTip
        className="-my-1 ml-1"
        label={typeof text === "string" ? text : "说明"}
      >
        {tip}
      </HelpTip>
    </span>
  );
}

/** Several notes in one ⓘ: one short paragraph each. */
export function TipLines({ lines }: { lines: ReactNode[] }) {
  const shown = lines.filter(Boolean);

  return (
    <div className="space-y-1.5">
      {shown.map((line, index) => (
        <p key={index}>{line}</p>
      ))}
    </div>
  );
}
