// Plan 378: the phone list of the public probe (mockups 「定稿（第五版）」).
// Phone (< 640 px): one rounded card, one row per machine — status dot, flag
// (+ crown), the name on one line, price + days pills stacked on the right.
// (Plan 383: the desktop 「表格」 is the fork.200 table again, card.tsx
// CompactRow.) Rows are memoized per node object (mergeSnapshot keeps
// unchanged nodes), so a 2 s frame only re-renders the machines that moved.
import type { ProbeNode } from "./api";

import { memo } from "react";

import {
  CROWN_ROW_PHONE,
  DaysPill,
  FlagCrown,
  PricePill,
  StatusDot,
} from "./tags";

interface RowProps {
  node: ProbeNode;
  onOpen: (k: string) => void;
}

export const PhoneRow = memo(function PhoneRow({ node, onOpen }: RowProps) {
  const off = !node.online;
  const price = <PricePill node={node} />;
  const days = <DaysPill node={node} />;

  return (
    <button
      className={`flex min-h-[60px] w-full items-center gap-[9px] border-t border-divider py-[13px] pl-3.5 pr-3 text-left first:border-t-0 focus:outline-none focus-visible:bg-default-100/60 ${off ? "opacity-55" : ""} ${node.crown ? CROWN_ROW_PHONE : ""}`}
      data-probe-row={node.k}
      type="button"
      onClick={() => onOpen(node.k)}
    >
      <StatusDot online={node.online} />
      <span className="mr-0.5 flex min-w-0 flex-1 items-center gap-1.5 text-[16.5px] font-[650] tracking-[.1px] text-foreground">
        <FlagCrown node={node} />
        <span data-probe-name className="truncate">
          {node.name}
        </span>
      </span>
      {(!!node.price || !!node.cycle || node.days !== undefined) && (
        <span className="flex shrink-0 flex-col items-end gap-[5px]">
          {price}
          {days}
        </span>
      )}
      <span aria-hidden className="text-lg leading-none text-default-400">
        ›
      </span>
    </button>
  );
});
