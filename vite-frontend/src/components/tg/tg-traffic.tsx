// Plan 419: 「我的状态」 → 流量. Round 2 (owner 12-17: the round-1 流量 card
// was too busy): three calm cards with whitespace doing the grouping —
//   总流量: used / total + bar + %, one 「18 天后重置」 tag with an ⓘ
//     (「每月 4 号重置」); no 本期起 / 剩余 / ↑↓ any more.
//   入口服务器 / 落地服务器: the title is one tinted pill (one accent per
//     card); each server = bold name + used / limit (或 不限) + bar, a thin
//     divider between servers. 落地 keeps 方案 A: the user's nodes under
//     their server on a light tree line, indented and quieter than the
//     server row, most used first. Long lists show the top few + 展开全部.

import type { TgStatus, TgTrafficNode, TgTrafficRow } from "@/api/tgpanel";

import { useState } from "react";
import { ChartColumn, DoorOpen, PlaneLanding, RefreshCw } from "lucide-react";

import { HelpTip } from "@/components/help-tip";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody } from "@/shadcn-bridge/heroui/card";
import {
  Bar,
  CARD_CLASS,
  GB,
  Section,
  Tag,
  TitlePill,
  type TgTone,
  barLevel,
  bytes,
  daysUntilDay,
  limitText,
  pctText,
} from "@/components/tg/tg-ui";

/** Nodes shown per landing server before 「展开全部」. */
const NODES_SHOWN = 5;
/** Server rows shown per card before 「展开全部」. */
const ROWS_SHOWN = 6;

/** 「18 天后重置」 (the ⓘ says 「每月 4 号重置」); "" = no reset. */
export function resetTagText(resetDay: number, nextReset: string) {
  if (!resetDay) return "";
  if (!nextReset) return `每月 ${resetDay} 号重置`;
  const d = daysUntilDay(nextReset);

  return d <= 0 ? "今天重置" : d === 1 ? "明天重置" : `${d} 天后重置`;
}

const pctTone: Record<string, string> = {
  normal: "text-teal-700 dark:text-teal-300",
  warn: "text-amber-600 dark:text-amber-300",
  full: "text-red-600 dark:text-red-400",
};

/** 总流量 card: used / total (big), bar + %, one reset tag + ⓘ. */
export function TotalFlowCard({
  st,
  busy,
  onRefresh,
}: {
  st: TgStatus;
  busy: boolean;
  onRefresh: () => void;
}) {
  const u = st.user;
  const used = u.inFlow + u.outFlow;
  const unlimited = u.flowGb >= 99999;
  const total = u.flowGb * GB;
  const pct = !unlimited && total > 0 ? (used / total) * 100 : 0;
  const level = barLevel(pct);
  const nextReset = st.traffic?.nextReset || "";
  const reset = resetTagText(u.resetDay, nextReset);

  return (
    <Section
      action={
        <Button
          isIconOnly
          aria-label="刷新"
          className="h-8 w-8 min-w-8"
          color="primary"
          isDisabled={busy}
          size="sm"
          variant="flat"
          onPress={onRefresh}
        >
          <RefreshCw className={`h-4 w-4 ${busy ? "animate-spin" : ""}`} />
        </Button>
      }
      icon={<ChartColumn />}
      name="flow"
      title="总流量"
      tone="teal"
    >
      <div data-tg-flow="total">
        <div className="flex items-baseline gap-1.5">
          <span className="text-2xl font-bold tabular-nums text-foreground">
            {bytes(used)}
          </span>
          <span className="text-sm text-default-500">
            / {unlimited ? "不限" : `${u.flowGb} GB`}
          </span>
          <span className="flex-1" />
          {!unlimited ? (
            <span
              className={`text-sm font-semibold tabular-nums ${pctTone[level]}`}
            >
              {pctText(pct)}
            </span>
          ) : null}
        </div>
        {!unlimited ? (
          <div className="mt-2">
            <Bar
              thick
              label={`总流量已用 ${pctText(pct)}`}
              level={level}
              percent={pct}
            />
          </div>
        ) : null}
        {reset ? (
          <div data-tg-reset className="mt-3 flex items-center gap-0.5">
            <Tag tone="teal">{reset}</Tag>
            {nextReset ? (
              <HelpTip label="流量重置">每月 {u.resetDay} 号重置</HelpTip>
            ) : null}
          </div>
        ) : null}
      </div>
    </Section>
  );
}

/** A card whose title is one tinted pill (入口服务器 / 落地服务器). */
function PillCard({
  name,
  tone,
  icon,
  title,
  hidden,
  children,
}: {
  name: string;
  tone: TgTone;
  icon: React.ReactNode;
  title: string;
  /** 不限 + unused servers left out (said in the ⓘ, not as small text) */
  hidden: number;
  children: React.ReactNode;
}) {
  return (
    <Card className={CARD_CLASS} data-tg-status-card={name}>
      <CardBody className="p-3.5">
        <div className="flex items-center gap-1">
          <TitlePill icon={icon} tone={tone}>
            {title}
          </TitlePill>
          {hidden > 0 ? (
            <HelpTip label={title}>
              另有 {hidden} 台不限流量、本期还没用的服务器，没有列出
            </HelpTip>
          ) : null}
        </div>
        <div className="mt-1">{children}</div>
      </CardBody>
    </Card>
  );
}

/** One server: bold name + used / limit on one line, its bar under it. */
function ServerHead({
  row,
  accountBytes,
  maxUsed,
}: {
  row: TgTrafficRow;
  /** the account's total in bytes (0 = 不限): a 不限 server's bar = its share */
  accountBytes: number;
  /** the busiest row's used (bars of 不限 rows when the account is 不限) */
  maxUsed: number;
}) {
  const limited = row.limit > 0;
  const pct = limited ? (row.used / row.limit) * 100 : 0;
  const stopped = !!row.exhausted || !!row.poolPaused;
  const level = row.exhausted ? "full" : barLevel(pct);
  const soft = limited
    ? 0
    : accountBytes > 0
      ? (row.used / accountBytes) * 100
      : (row.used / Math.max(1, maxUsed)) * 100;

  return (
    <div>
      <div className="flex items-baseline gap-2">
        <span className="min-w-0 truncate text-[15px] font-semibold leading-6 text-foreground">
          {row.name || `#${row.refId}`}
        </span>
        {stopped ? (
          <Tag className="self-center" tone="red">
            {row.exhausted ? "已用完" : "流量池已用完"}
          </Tag>
        ) : null}
        <span className="flex-1" />
        <span className="shrink-0 text-sm tabular-nums text-default-500">
          <span className="font-semibold text-foreground">
            {bytes(row.used)}
          </span>{" "}
          / {limited ? limitText(row.limit) : "不限"}
        </span>
      </div>
      <div className="mt-1.5">
        {limited ? (
          <Bar
            label={`${row.name} 已用 ${pctText(pct)}`}
            level={level}
            percent={pct}
          />
        ) : (
          <Bar
            label={`${row.name} 已用 ${bytes(row.used)}`}
            level="soft"
            percent={soft}
          />
        )}
      </div>
    </div>
  );
}

// The light tree line (方案 A, like 我的节点): a vertical line left of the
// nodes and a short tick at each node's name line; the last one ends there.
const TREE_NODE =
  "relative before:absolute before:-left-3 before:-top-2 before:bottom-0 before:border-l-2 before:border-teal-500/30 after:absolute after:-left-3 after:top-[9px] after:w-2 after:border-t-2 after:border-teal-500/30 last:before:bottom-auto last:before:h-[19px] dark:before:border-teal-400/30 dark:after:border-teal-400/30";

function NodeRow({ n, serverUsed }: { n: TgTrafficNode; serverUsed: number }) {
  const limited = n.limit > 0;
  const pct = limited ? (n.used / n.limit) * 100 : (n.used / serverUsed) * 100;

  return (
    <div className={TREE_NODE} data-tg-node={n.id}>
      <div className="flex items-baseline gap-2">
        <span className="min-w-0 flex-1 truncate text-[13px] leading-5 text-default-600">
          {n.name}
        </span>
        <span className="shrink-0 text-xs tabular-nums text-default-500">
          {bytes(n.used)}
          {limited ? ` / ${limitText(n.limit)}` : ""}
        </span>
      </div>
      <div className="mt-1 opacity-70">
        <Bar
          label={`${n.name} 已用 ${bytes(n.used)}`}
          level={limited ? barLevel(pct) : "soft"}
          percent={pct}
          size="thin"
        />
      </div>
    </div>
  );
}

/** 方案 A: the user's nodes under a landing server, on the tree line. */
function NodeTree({ row }: { row: TgTrafficRow }) {
  const [all, setAll] = useState(false);
  const nodes = row.nodes ?? [];

  if (nodes.length === 0) return null;
  const shown = all ? nodes : nodes.slice(0, NODES_SHOWN);
  const serverUsed = Math.max(
    1,
    nodes.reduce((s, n) => s + n.used, 0),
  );

  return (
    <div className="mt-2">
      <div data-tg-node-tree className="space-y-2 pl-[18px]">
        {shown.map((n) => (
          <NodeRow key={n.id} n={n} serverUsed={serverUsed} />
        ))}
      </div>
      {nodes.length > NODES_SHOWN ? (
        <button
          className="ml-[18px] mt-1 py-0.5 text-xs font-semibold text-teal-700 dark:text-teal-300"
          type="button"
          onClick={() => setAll((v) => !v)}
        >
          {all ? "收起" : `展开全部 · 共 ${nodes.length} 个节点`}
        </button>
      ) : null}
    </div>
  );
}

function MoreButton({
  open,
  total,
  onToggle,
}: {
  open: boolean;
  total: number;
  onToggle: () => void;
}) {
  return (
    <button
      className="mt-2 w-full rounded-lg bg-teal-500/10 py-1.5 text-xs font-semibold text-teal-700 dark:bg-teal-400/15 dark:text-teal-300"
      type="button"
      onClick={onToggle}
    >
      {open ? "收起" : `展开全部 · 共 ${total} 台`}
    </button>
  );
}

function scale(st: TgStatus) {
  const t = st.traffic;
  const flowGb = st.user.flowGb;
  const accountBytes = flowGb > 0 && flowGb < 99999 ? flowGb * GB : 0;
  const maxUsed = t
    ? Math.max(
        0,
        ...t.entries.map((r) => r.used),
        ...t.landings.map((r) => r.used),
      )
    : 0;

  return { accountBytes, maxUsed };
}

/** 🚪 入口服务器 card (none → nothing). */
export function EntryCard({ st }: { st: TgStatus }) {
  const [all, setAll] = useState(false);
  const t = st.traffic;

  if (!t || t.entries.length === 0) return null;
  const { accountBytes, maxUsed } = scale(st);
  const rows = all ? t.entries : t.entries.slice(0, ROWS_SHOWN);

  return (
    <PillCard
      hidden={t.hiddenEntries || 0}
      icon={<DoorOpen />}
      name="entries"
      title="入口服务器"
      tone="sky"
    >
      <div className="divide-y divide-divider">
        {rows.map((r) => (
          <div
            key={`${r.kind}:${r.refId}`}
            className="py-3 last:pb-0.5"
            data-tg-server={`${r.kind}:${r.refId}`}
          >
            <ServerHead accountBytes={accountBytes} maxUsed={maxUsed} row={r} />
          </div>
        ))}
      </div>
      {t.entries.length > ROWS_SHOWN ? (
        <MoreButton
          open={all}
          total={t.entries.length}
          onToggle={() => setAll((v) => !v)}
        />
      ) : null}
    </PillCard>
  );
}

/** 🛬 落地服务器 card: each server with its nodes (方案 A tree). */
export function LandingCard({ st }: { st: TgStatus }) {
  const [all, setAll] = useState(false);
  const t = st.traffic;

  if (!t || t.landings.length === 0) return null;
  const { accountBytes, maxUsed } = scale(st);
  const rows = all ? t.landings : t.landings.slice(0, ROWS_SHOWN);

  return (
    <PillCard
      hidden={t.hiddenLandings || 0}
      icon={<PlaneLanding />}
      name="landings"
      title="落地服务器"
      tone="violet"
    >
      <div className="divide-y divide-divider">
        {rows.map((r) => (
          <div
            key={`${r.kind}:${r.refId}`}
            className="py-3 last:pb-0.5"
            data-tg-server={`${r.kind}:${r.refId}`}
          >
            <ServerHead accountBytes={accountBytes} maxUsed={maxUsed} row={r} />
            <NodeTree row={r} />
          </div>
        ))}
      </div>
      {t.landings.length > ROWS_SHOWN ? (
        <MoreButton
          open={all}
          total={t.landings.length}
          onToggle={() => setAll((v) => !v)}
        />
      ) : null}
    </PillCard>
  );
}
