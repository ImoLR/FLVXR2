// Plan 419 round 4b: 「我的节点」 on 「线路状态」 — every landing node of the
// user (all protocols; a 禁止直连 node that is also a line's landing shows
// here too), grouped by server, one compact row each: name + status pill,
// protocol chip (+ 「仅中转」), 使用中 / 未使用 from the 监控 node data and
// 本期流量 used / limit (the 我的状态 numbers). The order is fixed when the
// page loads (problems first, see tg-order.ts); 5 rows, then 展开全部.
// Status = the panel's own view (server / Core / config); no 诊断 here.
// Plan 427 (方案 B): the section is the muted outer card; each node is its
// own inner card under its server's name (the tree line runs beside them).
// Plan 435: 「未使用」 is never shown; 「使用中」 is a green pill whose three
// dots light up in turn (CSS only, .flvx-typing in globals.css) and sits at
// the left of the bottom row with the live numbers (方案 A) —
// `[使用中 •••] 1 IP · 32 连接 ……… 本期 7.30 GB`; the protocol row keeps only
// static chips. 方案 B (gallery only): the pill replaces 「正常」 top right.

import type { TgLines, TgLineState, TgMyNode } from "@/api/tgpanel";
import type { TgTone } from "@/components/tg/tg-ui";

import { useState } from "react";
import { Boxes } from "lucide-react";

import { TgSectionCard } from "@/components/tg/tg-cards";
import { Dot, mbps } from "@/components/tg/tg-lines-ui";
import { bytes, INNER_CARD_CLASS, limitText, Tag } from "@/components/tg/tg-ui";

/** Rows shown before 「展开全部」. */
export const MY_NODES_SHOWN = 5;

/** Plan 435: where 「使用中」 sits — "row" (方案 A, built: bottom row, left
 *  of the live numbers) or "status" (方案 B, gallery: replaces 「正常」 top
 *  right while the node is 正常; any problem status still wins). */
export const IN_USE_AT: "row" | "status" = "row";

const pillTone: Record<TgLineState, TgTone> = {
  ok: "green",
  warn: "amber",
  down: "red",
  unknown: "slate",
  paused: "slate",
};

const protoTone = (p: string): TgTone =>
  p.startsWith("SS")
    ? "teal"
    : p.startsWith("VLESS")
      ? "blue"
      : p === "AnyTLS"
        ? "violet"
        : "cyan";

// The 我的状态 tree line (light teal): a vertical line left of the cards
// and a short tick into each card at its name line; the last one ends there.
const TREE_ROW =
  "relative before:absolute before:-left-3 before:-top-2 before:bottom-0 before:border-l-2 before:border-teal-500/30 after:absolute after:-left-3 after:top-[21px] after:w-3 after:border-t-2 after:border-teal-500/30 last:before:bottom-auto last:before:h-[31px] dark:before:border-teal-400/30 dark:after:border-teal-400/30";

/** 「2 IP · 7 连接」 (plan 435: short, it follows the 使用中 pill), else
 *  the rate, else "". */
function usageText(n: TgMyNode) {
  const parts: string[] = [];

  if (n.onlineIps != null) parts.push(`${n.onlineIps} IP`);
  if (n.conns != null) parts.push(`${n.conns} 连接`);
  if (parts.length === 0 && n.rate != null && n.rate > 0)
    parts.push(`${mbps(n.rate)} Mb/s`);

  return parts.join(" · ");
}

/** Plan 435: 「使用中」 + three dots lighting up one after another
 *  (typing-indicator style, 1.2 s loop; static with reduced motion). */
export function InUsePill() {
  return (
    <Tag
      data-tg-inuse=""
      end={
        <span aria-hidden className="flvx-typing">
          <span />
          <span />
          <span />
        </span>
      }
      tone="green"
    >
      使用中
    </Tag>
  );
}

function NodeRow({ n }: { n: TgMyNode }) {
  // Usage only where the node can work (a stopped node has no clients).
  const live = n.status === "ok" || n.status === "warn";
  const inUse = live && n.inUse;
  const usage = inUse ? usageText(n) : "";
  // 方案 B: 使用中 takes the 「正常」 spot; a problem status keeps its pill.
  const atStatus = IN_USE_AT === "status" && inUse && n.status === "ok";

  return (
    <div
      className={`${TREE_ROW} ${INNER_CARD_CLASS} px-3 py-2.5`}
      data-tg-mynode={n.id}
      data-tg-mynode-status={n.status}
    >
      <div className="flex items-center gap-2">
        <span className="min-w-0 flex-1 truncate text-sm font-semibold leading-6">
          {n.name}
        </span>
        {atStatus ? (
          <InUsePill />
        ) : (
          <Tag tone={pillTone[n.status] ?? "slate"}>{n.reason || "正常"}</Tag>
        )}
      </div>
      <div className="mt-0.5 flex flex-wrap items-center gap-x-1.5 gap-y-1">
        <Tag tone={protoTone(n.protocol)}>{n.protocol}</Tag>
        {n.relayOnly ? <Tag tone="orange">仅中转</Tag> : null}
      </div>
      <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs tabular-nums">
        {inUse && !atStatus ? <InUsePill /> : null}
        {usage ? (
          <span
            className="min-w-0 truncate text-green-700 dark:text-green-300"
            data-tg-mynode-usage=""
          >
            {usage}
          </span>
        ) : null}
        <span
          className="ml-auto shrink-0 text-default-500"
          data-tg-mynode-used=""
        >
          本期{" "}
          <span className="font-semibold text-foreground">{bytes(n.used)}</span>{" "}
          / {n.limit > 0 ? limitText(n.limit) : "不限"}
        </span>
      </div>
    </div>
  );
}

/** The section (rendered only when the user has nodes). `nodes` = already in
 *  the page's fixed order; groups follow the first row of each server. */
export function MyNodesCard({
  data,
  nodes,
}: {
  data: TgLines;
  nodes: TgMyNode[];
}) {
  const [all, setAll] = useState(false);
  const shown = all ? nodes : nodes.slice(0, MY_NODES_SHOWN);
  const groups: { key: string; server: number; rows: TgMyNode[] }[] = [];

  shown.forEach((n) => {
    const key = data.servers[n.server]?.key ?? `#${n.server}`;
    const g = groups.find((x) => x.key === key);

    if (g) g.rows.push(n);
    else groups.push({ key, server: n.server, rows: [n] });
  });

  return (
    <TgSectionCard
      data-tg-mynodes=""
      icon={<Boxes />}
      section="nodes"
      tip="节点状态是面板看到的服务器/核心/配置状态；你到节点这一段面板测不了，连不上请在客户端测速或直接在这里发消息给管理员。「仅中转」= 大陆不能直连这个节点，要经线路（中转）连。"
      title="我的节点"
      tone="purple"
    >
      <div className="mt-2.5 space-y-3">
        {groups.map((g) => {
          const s = data.servers[g.server];

          return (
            <div key={g.key} data-tg-mynode-group={g.key}>
              <div className="flex items-center gap-1.5">
                <Dot size={8} status={s?.online ? "ok" : "down"} />
                <span className="min-w-0 truncate text-[13px] font-semibold text-default-600">
                  {s?.name ?? "落地服务器"}
                </span>
              </div>
              <div className="mt-2 space-y-2 pl-[18px]">
                {g.rows.map((n) => (
                  <NodeRow key={n.id} n={n} />
                ))}
              </div>
            </div>
          );
        })}
      </div>
      {nodes.length > MY_NODES_SHOWN ? (
        <button
          className="mt-3 w-full rounded-lg bg-teal-500/10 py-1.5 text-xs font-semibold text-teal-700 dark:bg-teal-400/15 dark:text-teal-300"
          data-tg-mynodes-more=""
          type="button"
          onClick={() => setAll((v) => !v)}
        >
          {all ? "收起" : `展开全部 · 共 ${nodes.length} 个节点`}
        </button>
      ) : null}
    </TgSectionCard>
  );
}
