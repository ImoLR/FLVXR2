// Plan 419: 「我的状态」 → 流量: 总流量, then 入口服务器 (per-server quotas),
// then 落地服务器 → 节点 as a tree like 我的节点 (方案 A): every landing
// server row (= the 主页 「服务器流量」 row) with the user's own nodes under
// it on the teal tree line, each node = name + 已用 (/ 限额 · 剩余) + a thin
// bar, most used first. Long lists show the top few + 「展开全部」.

import type { TgStatus, TgTrafficRow } from "@/api/tgpanel";

import { useState } from "react";
import {
  ArrowDown,
  ArrowUp,
  DoorOpen,
  PlaneLanding,
  RotateCcw,
} from "lucide-react";

import {
  Bar,
  GB,
  Tag,
  barLevel,
  bytes,
  daysUntilDay,
  limitText,
  pctText,
} from "@/components/tg/tg-ui";

/** Nodes shown per landing server before 「展开全部」. */
const NODES_SHOWN = 5;
/** Server rows shown per group before 「展开全部」. */
const ROWS_SHOWN = 6;

function resetLine(resetDay: number, nextReset: string) {
  if (!resetDay) return "不自动重置";
  if (!nextReset) return `每月 ${resetDay} 号重置`;
  const d = daysUntilDay(nextReset);
  const when = d <= 0 ? "今天" : d === 1 ? "明天" : `${d} 天后`;

  return `每月 ${resetDay} 号重置 · ${when}`;
}

/** 总流量: used / total, a thick bar, ↑ ↓, 剩余, reset. */
export function TotalFlow({ st }: { st: TgStatus }) {
  const u = st.user;
  const used = u.inFlow + u.outFlow;
  const unlimited = u.flowGb >= 99999;
  const total = u.flowGb * GB;
  const pct = !unlimited && total > 0 ? (used / total) * 100 : 0;
  const level = barLevel(pct);
  const nextReset = st.traffic?.nextReset || "";

  return (
    <div data-tg-flow="total">
      <div className="flex items-center justify-between gap-2">
        <span className="text-sm font-semibold text-foreground">总流量</span>
        {unlimited ? (
          <Tag tone="violet">不限</Tag>
        ) : (
          <Tag
            tone={
              level === "full" ? "red" : level === "warn" ? "amber" : "teal"
            }
          >
            已用 {pctText(pct)}
          </Tag>
        )}
      </div>
      <div className="mt-1 flex items-baseline gap-1.5">
        <span className="text-2xl font-bold tabular-nums text-foreground">
          {bytes(used)}
        </span>
        <span className="text-sm text-default-500">
          / {unlimited ? "不限" : `${u.flowGb} GB`}
        </span>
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
      <div className="mt-2.5 flex flex-wrap gap-1.5">
        {!unlimited ? (
          used >= total ? (
            <Tag tone="red">已用完</Tag>
          ) : (
            <Tag tone="green">剩余 {bytes(total - used)}</Tag>
          )
        ) : null}
        <Tag icon={<ArrowUp />} tone="sky">
          {bytes(u.inFlow)}
        </Tag>
        <Tag icon={<ArrowDown />} tone="purple">
          {bytes(u.outFlow)}
        </Tag>
        <Tag icon={<RotateCcw />} tone="cyan">
          {resetLine(u.resetDay, nextReset)}
        </Tag>
      </div>
    </div>
  );
}

/** One server row — the 主页 「服务器流量」 row: name + role, bar, 已用 / 限额 · 剩余. */
export function ServerRow({
  row,
  accountBytes,
  maxUsed,
  side,
  children,
}: {
  row: TgTrafficRow;
  /** the account's total in bytes (0 = 不限): a 不限 server's bar = its share */
  accountBytes: number;
  /** the busiest row's used (bars of 不限 rows when the account is 不限) */
  maxUsed: number;
  side: "entry" | "landing";
  children?: React.ReactNode;
}) {
  const limited = row.limit > 0;
  const pct = limited ? (row.used / row.limit) * 100 : 0;
  const level = row.exhausted ? "full" : barLevel(pct);
  const soft = limited
    ? 0
    : accountBytes > 0
      ? (row.used / accountBytes) * 100
      : (row.used / Math.max(1, maxUsed)) * 100;
  const nodes = row.nodes?.length ?? 0;

  return (
    <div
      className="rounded-lg border border-divider bg-content1 p-2.5"
      data-tg-server={`${row.kind}:${row.refId}`}
    >
      <div className="flex items-center gap-1.5">
        <span className="min-w-0 truncate text-sm font-semibold text-foreground">
          {row.name || `#${row.refId}`}
        </span>
        {side === "entry" || row.entry ? <Tag tone="teal">入口</Tag> : null}
        {side === "landing" ? <Tag tone="purple">落地</Tag> : null}
        {side === "landing" && nodes > 0 ? (
          <Tag tone="pink">{nodes} 个节点</Tag>
        ) : null}
        {row.poolName ? (
          <Tag tone={row.poolPaused ? "red" : "violet"}>
            池 {row.poolName}
            {row.poolPaused ? " · 已用完" : ""}
          </Tag>
        ) : null}
        <span className="flex-1" />
        {limited && level === "full" ? <Tag tone="red">已用完</Tag> : null}
        {limited && level === "warn" ? <Tag tone="amber">接近上限</Tag> : null}
      </div>
      <div className="mt-2">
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
      <div className="mt-1.5 flex items-baseline justify-between gap-2 text-sm">
        <span className="min-w-0 truncate text-default-600">
          已用{" "}
          <span className="font-semibold tabular-nums text-foreground">
            {bytes(row.used)}
          </span>
          {limited ? <> / {limitText(row.limit)}</> : null}
        </span>
        <span className="shrink-0 text-xs tabular-nums text-default-500">
          {limited
            ? row.used >= row.limit
              ? pctText(pct)
              : `剩余 ${bytes(row.limit - row.used)}`
            : accountBytes > 0
              ? `不限 · 占账号 ${pctText(soft)}`
              : "不限"}
        </span>
      </div>
      {children}
    </div>
  );
}

/** 方案 A: the user's nodes under a landing server, on the tree line. */
function NodeTree({ row }: { row: TgTrafficRow }) {
  const [all, setAll] = useState(false);
  const nodes = row.nodes ?? [];

  if (nodes.length === 0) {
    return <p className="mt-2 text-xs text-default-500">这台还没有你的节点</p>;
  }
  const shown = all ? nodes : nodes.slice(0, NODES_SHOWN);
  const serverUsed = Math.max(
    1,
    nodes.reduce((s, n) => s + n.used, 0),
  );

  return (
    <div className="flvx-rule-group mt-2.5">
      <div data-tg-node-tree className="space-y-1.5 pl-5">
        {shown.map((n) => {
          const limited = n.limit > 0;
          const pct = limited
            ? (n.used / n.limit) * 100
            : (n.used / serverUsed) * 100;

          return (
            <div
              key={n.id}
              className="flvx-rule-tree-node rounded-md bg-default-50 px-2.5 py-1.5 dark:bg-default-100/40"
              data-tg-node={n.id}
            >
              <div className="flex items-baseline justify-between gap-2">
                <span className="min-w-0 truncate text-sm font-medium text-foreground">
                  {n.name}
                </span>
                <span className="shrink-0 text-xs tabular-nums text-default-600">
                  <span className="font-semibold text-foreground">
                    {bytes(n.used)}
                  </span>
                  {limited ? (
                    <>
                      {" "}
                      / {limitText(n.limit)}
                      {n.used < n.limit
                        ? ` · 剩 ${bytes(n.limit - n.used)}`
                        : ""}
                    </>
                  ) : (
                    ` · 占 ${pctText(pct)}`
                  )}
                </span>
              </div>
              <div className="mt-1">
                <Bar
                  label={`${n.name} 已用 ${bytes(n.used)}`}
                  level={limited ? barLevel(pct) : "soft"}
                  percent={pct}
                />
              </div>
            </div>
          );
        })}
      </div>
      {nodes.length > NODES_SHOWN ? (
        <button
          className="mt-1.5 ml-8 rounded-full bg-teal-500/10 px-2.5 py-0.5 text-xs font-semibold text-teal-700 dark:bg-teal-400/15 dark:text-teal-300"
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
  unit,
}: {
  open: boolean;
  total: number;
  onToggle: () => void;
  unit: string;
}) {
  return (
    <button
      className="w-full rounded-lg bg-teal-500/10 py-1.5 text-xs font-semibold text-teal-700 dark:bg-teal-400/15 dark:text-teal-300"
      type="button"
      onClick={onToggle}
    >
      {open ? "收起" : `展开全部 · 共 ${total} ${unit}`}
    </button>
  );
}

function Group({
  icon,
  title,
  extra,
  children,
}: {
  icon: React.ReactNode;
  title: string;
  extra?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <div>
      <div className="mb-2 flex items-center gap-1.5">
        <span aria-hidden className="text-default-500 [&>svg]:h-4 [&>svg]:w-4">
          {icon}
        </span>
        <span className="text-sm font-semibold text-foreground">{title}</span>
        {extra}
      </div>
      <div className="space-y-2">{children}</div>
    </div>
  );
}

/** 入口服务器, then 落地服务器 → 节点 (方案 A). */
export function ServerTraffic({ st }: { st: TgStatus }) {
  const [entriesAll, setEntriesAll] = useState(false);
  const [landingsAll, setLandingsAll] = useState(false);
  const t = st.traffic;

  if (!t) return null;
  const flowGb = st.user.flowGb;
  const accountBytes = flowGb > 0 && flowGb < 99999 ? flowGb * GB : 0;
  const maxUsed = Math.max(
    0,
    ...t.entries.map((r) => r.used),
    ...t.landings.map((r) => r.used),
  );
  const entries = entriesAll ? t.entries : t.entries.slice(0, ROWS_SHOWN);
  const landings = landingsAll ? t.landings : t.landings.slice(0, ROWS_SHOWN);
  const hidden = (t.hiddenEntries || 0) + (t.hiddenLandings || 0);

  return (
    <div className="space-y-4">
      {t.entries.length > 0 ? (
        <Group
          extra={<Tag tone="teal">{t.entries.length} 台</Tag>}
          icon={<DoorOpen />}
          title="入口服务器"
        >
          {entries.map((r) => (
            <ServerRow
              key={`${r.kind}:${r.refId}`}
              accountBytes={accountBytes}
              maxUsed={maxUsed}
              row={r}
              side="entry"
            />
          ))}
          {t.entries.length > ROWS_SHOWN ? (
            <MoreButton
              open={entriesAll}
              total={t.entries.length}
              unit="台"
              onToggle={() => setEntriesAll((v) => !v)}
            />
          ) : null}
        </Group>
      ) : null}
      {t.landings.length > 0 ? (
        <Group
          extra={
            <>
              <Tag tone="purple">{t.landings.length} 台</Tag>
              <Tag tone="pink">{t.nodeCount} 个节点</Tag>
            </>
          }
          icon={<PlaneLanding />}
          title="落地服务器 · 节点"
        >
          {landings.map((r) => (
            <ServerRow
              key={`${r.kind}:${r.refId}`}
              accountBytes={accountBytes}
              maxUsed={maxUsed}
              row={r}
              side="landing"
            >
              <NodeTree row={r} />
            </ServerRow>
          ))}
          {t.landings.length > ROWS_SHOWN ? (
            <MoreButton
              open={landingsAll}
              total={t.landings.length}
              unit="台"
              onToggle={() => setLandingsAll((v) => !v)}
            />
          ) : null}
        </Group>
      ) : null}
      {t.entries.length + t.landings.length === 0 ? (
        <p className="text-xs text-default-500">
          还没有入口 / 落地服务器的用量
        </p>
      ) : null}
      {hidden > 0 ? (
        <p className="text-xs text-default-500">
          另有 {hidden} 台服务器不限流量、本期还没用，没有列出
        </p>
      ) : null}
    </div>
  );
}
