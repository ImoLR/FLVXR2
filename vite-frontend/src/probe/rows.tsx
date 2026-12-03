// Plan 378: the two list styles of the public probe (mockups 「定稿（第五版）」).
// Phone (< 640 px): one rounded card, one row per machine — status dot, flag
// (+ crown), the name on one line, price + days pills stacked on the right.
// Desktop 「表格」: one ~52 px CSS-grid row per machine with aligned columns.
// Rows are memoized per node object (mergeSnapshot keeps unchanged nodes), so
// a 2 s frame only re-renders the machines whose numbers moved.
import type { ProbeNode } from "./api";

import { memo } from "react";

import { formatBytes, formatSpeed, pct } from "./format";
import {
  CROWN_ROW_DESK,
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

/** Desktop grid columns (price / days only when some machine has them). */
export function deskColumns(hasPrice: boolean, hasDays: boolean) {
  const cols: { key: string; label: string; width: string }[] = [
    { key: "name", label: "服务器", width: "minmax(240px,2.2fr)" },
  ];

  if (hasPrice) cols.push({ key: "price", label: "价格", width: "104px" });
  if (hasDays) cols.push({ key: "days", label: "剩余", width: "84px" });
  cols.push(
    { key: "cpu", label: "CPU", width: "minmax(0,1fr)" },
    { key: "mem", label: "内存", width: "minmax(0,1fr)" },
    { key: "disk", label: "硬盘", width: "minmax(0,1fr)" },
    { key: "load", label: "负载", width: "56px" },
    { key: "net", label: "网速", width: "minmax(0,1.6fr)" },
    { key: "traffic", label: "流量", width: "minmax(0,1.6fr)" },
    { key: "tcp", label: "TCP", width: "52px" },
    { key: "chev", label: "", width: "12px" },
  );

  return { cols, template: cols.map((c) => c.width).join(" ") };
}

const GRID = "grid items-center gap-3.5 px-[18px]";

function UsageBar({ value }: { value: number }) {
  const w = Math.max(2, Math.min(100, value));
  const color =
    value >= 85
      ? "bg-red-500 dark:bg-red-400"
      : value >= 60
        ? "bg-amber-500 dark:bg-amber-400"
        : "bg-green-500 dark:bg-green-400";

  return (
    <span className="flex min-w-0 items-center gap-[7px] text-[12.5px] font-semibold tabular-nums text-foreground">
      <span className="w-[38px] shrink-0 text-right">{pct(value)}</span>
      <span className="h-[5px] min-w-0 flex-1 overflow-hidden rounded-full bg-default-200/70 dark:bg-default-100/40">
        <span
          aria-valuenow={value}
          className={`block h-full rounded-full ${color} transition-[width] duration-500 ease-out`}
          role="meter"
          style={{ width: `${w}%` }}
        />
      </span>
    </span>
  );
}

const DASH = <span className="text-default-400">—</span>;

interface DeskProps extends RowProps {
  template: string;
  hasPrice: boolean;
  hasDays: boolean;
}

export const DeskRow = memo(function DeskRow({
  node,
  onOpen,
  template,
  hasPrice,
  hasDays,
}: DeskProps) {
  const off = !node.online;

  return (
    <button
      className={`${GRID} h-[52px] w-full border-t border-divider text-left text-[13.5px] tabular-nums text-foreground hover:bg-default-100/60 focus:outline-none focus-visible:bg-default-100/60 dark:hover:bg-default-50/10 ${off ? "opacity-50" : ""} ${node.crown ? CROWN_ROW_DESK : ""}`}
      data-probe-row={node.k}
      style={{ gridTemplateColumns: template }}
      type="button"
      onClick={() => onOpen(node.k)}
    >
      <span className="flex min-w-0 items-center gap-2.5 text-[15px] font-[650]">
        <StatusDot online={node.online} />
        <FlagCrown node={node} />
        <span data-probe-name className="truncate" title={node.name}>
          {node.name}
        </span>
      </span>
      {hasPrice && (
        <span className="min-w-0">
          <PricePill node={node} size="desk" />
        </span>
      )}
      {hasDays && (
        <span className="min-w-0">
          <DaysPill node={node} size="desk" />
        </span>
      )}
      <span className="min-w-0">
        {off ? DASH : <UsageBar value={node.cpu} />}
      </span>
      <span className="min-w-0">
        {off ? DASH : <UsageBar value={node.mem} />}
      </span>
      <span className="min-w-0">
        {off ? DASH : <UsageBar value={node.disk} />}
      </span>
      <span>{off ? DASH : node.load1.toFixed(2)}</span>
      <span className="truncate whitespace-nowrap text-[12.5px]">
        {off ? (
          DASH
        ) : (
          <>
            <span className="text-teal-600 dark:text-teal-400">
              ↓ {formatSpeed(node.net_in)}
            </span>
            {"  "}
            <span className="text-purple-600 dark:text-purple-400">
              ↑ {formatSpeed(node.net_out)}
            </span>
          </>
        )}
      </span>
      <span className="truncate whitespace-nowrap text-[12.5px] text-default-500">
        {off
          ? DASH
          : `↓ ${formatBytes(node.traffic_in)} · ↑ ${formatBytes(node.traffic_out)}`}
      </span>
      <span>{off ? DASH : node.tcp}</span>
      <span aria-hidden className="text-default-400">
        ›
      </span>
    </button>
  );
});

export function DeskHeader({
  cols,
  template,
}: {
  cols: { key: string; label: string }[];
  template: string;
}) {
  return (
    <div
      className={`${GRID} h-[38px] text-xs text-default-500`}
      role="row"
      style={{ gridTemplateColumns: template }}
    >
      {cols.map((c) => (
        <span key={c.key} role="columnheader">
          {c.label}
        </span>
      ))}
    </div>
  );
}
