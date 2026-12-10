import type { ServerTrafficRow, ServerTrafficView } from "@/api/traffic-stats";

import { useCallback, useState } from "react";

import { getServerTraffic } from "@/api/traffic-stats";
import { HelpTip, TipLines } from "@/components/help-tip";
import { Card, CardBody, CardHeader } from "@/shadcn-bridge/heroui/card";
import { Pill } from "@/pages/landing/pill";
import {
  Meter,
  RolePill,
  formatBytes,
  formatLimit,
  meterLevel,
  shortDay,
  useVisiblePoll,
} from "@/pages/dashboard/components/traffic-shared";

// Plan 212: the user's 「服务器流量」 — one row per granted server (入口 + 落地)
// with this period's billed usage against the per-server limit. The numbers
// are the ones the panel enforces (user_server_quota); hidden when the user
// has no granted server.
// Plan 411: a 不限 server gets a light bar too — 本期已用 / 账号总流量 (or, when
// the account is unlimited as well, vs this user's busiest server); the notes
// moved from inline small print into one ⓘ after the title.

const POLL_MS = 60000;
const GB = 1024 * 1024 * 1024;
/** `user.flow` (GB): 99999 = 不限; 0 = not set. */
const UNLIMITED_FLOW_GB = 99999;

const usedOf = (row: ServerTrafficRow) =>
  (row.usedIn || 0) + (row.usedOut || 0);

function sharePct(percent: number) {
  if (percent <= 0) return "0%";
  if (percent < 0.1) return "<0.1%";

  return `${percent.toFixed(1)}%`;
}

function ServerRow({
  row,
  accountBytes,
  maxUsed,
}: {
  row: ServerTrafficRow;
  /** the account's total flow in bytes; 0 = 不限 */
  accountBytes: number;
  /** the busiest server's 本期已用 (relative bars when accountBytes = 0) */
  maxUsed: number;
}) {
  const used = usedOf(row);
  const limited = row.limitBytes > 0;
  const percent = limited ? (used / row.limitBytes) * 100 : 0;
  const level = row.exhausted ? "full" : meterLevel(percent);
  // 不限: the share of the account's total, or vs the busiest server.
  const softPercent = limited
    ? 0
    : accountBytes > 0
      ? (used / accountBytes) * 100
      : (used / Math.max(1, maxUsed)) * 100;

  return (
    <div
      className="space-y-2 rounded-lg border border-divider p-3"
      data-server-traffic-row={`${row.serverKind}:${row.serverRefId}`}
    >
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <span
            className="min-w-0 truncate font-medium text-foreground"
            title={row.serverName}
          >
            {row.serverName || `#${row.serverRefId}`}
          </span>
          {row.entry && <RolePill kind="entry" />}
          {row.landing && <RolePill kind="landing" />}
          {row.poolName && (
            <Pill title={`另受共享流量池「${row.poolName}」限制`} tone="slate">
              池
            </Pill>
          )}
        </div>
        {limited && level === "full" && (
          <Pill
            title="这台服务器的本期流量已用完：经过它的转发会暂停，到重置日或管理员调高额度后恢复"
            tone="red"
          >
            已用完
          </Pill>
        )}
        {limited && level === "warn" && <Pill tone="amber">接近上限</Pill>}
      </div>
      {limited ? (
        <Meter
          label={`${row.serverName} 已用 ${percent.toFixed(1)}%`}
          level={level}
          percent={percent}
        />
      ) : (
        <Meter
          label={
            accountBytes > 0
              ? `${row.serverName} 占账号总流量 ${sharePct(softPercent)}`
              : `${row.serverName} 已用 ${formatBytes(used)}`
          }
          level="soft"
          percent={softPercent}
        />
      )}
      <div className="flex items-baseline justify-between gap-2 text-sm">
        <span className="min-w-0 truncate text-default-600">
          已用{" "}
          <span className="font-semibold text-foreground">
            {formatBytes(used)}
          </span>
          {limited && <> / {formatLimit(row.limitBytes)}</>}
        </span>
        <span className="shrink-0 text-xs text-default-500">
          {limited
            ? used >= row.limitBytes
              ? `${percent.toFixed(1)}%`
              : `剩余 ${formatBytes(row.limitBytes - used)}`
            : accountBytes > 0
              ? `不限 · 占账号 ${sharePct(softPercent)}`
              : "不限"}
        </span>
      </div>
    </div>
  );
}

export default function ServerTrafficCard({
  accountFlowGb,
}: {
  /** the user's 总流量 (`user.flow`, GB); 99999 / 0 = 不限 */
  accountFlowGb?: number;
}) {
  const [view, setView] = useState<ServerTrafficView | null>(null);

  const load = useCallback(() => {
    getServerTraffic()
      .then((res) => {
        if (res.code === 0 && res.data) setView(res.data);
      })
      .catch(() => undefined);
  }, []);

  useVisiblePoll(load, POLL_MS);

  if (!view || view.servers.length === 0) return null;
  // 入口 first, then 落地; the panel's order (by id) inside each group.
  const rows = [...view.servers].sort(
    (a, b) => Number(b.entry) - Number(a.entry),
  );
  const period = view.periodStart
    ? `本期 ${shortDay(view.periodStart)} 起，${shortDay(view.nextReset)} 重置`
    : "不自动重置（累计）";
  const flowGb = accountFlowGb || 0;
  const accountBytes =
    flowGb > 0 && flowGb !== UNLIMITED_FLOW_GB ? flowGb * GB : 0;
  const maxUsed = Math.max(0, ...rows.map(usedOf));
  const anyLimited = rows.some((r) => r.limitBytes > 0);
  const anyUnlimited = rows.some((r) => r.limitBytes <= 0);
  const pools = [
    ...new Set(rows.map((r) => r.poolName).filter((n): n is string => !!n)),
  ];

  return (
    <Card
      data-server-traffic-card
      className="mb-6 lg:mb-8 border border-gray-200 dark:border-default-200 shadow-md"
    >
      <CardHeader className="pb-2">
        <div className="flex w-full flex-col gap-1">
          <div className="flex items-center gap-2">
            <svg
              aria-hidden="true"
              className="h-5 w-5 text-teal-600 dark:text-teal-400"
              fill="none"
              stroke="currentColor"
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeWidth={2}
              viewBox="0 0 24 24"
            >
              <rect height="7" rx="2" width="18" x="3" y="3" />
              <rect height="7" rx="2" width="18" x="3" y="14" />
              <path d="M7 6.5h.01M7 17.5h.01M11 6.5h6M11 17.5h6" />
            </svg>
            <h2 className="text-lg lg:text-xl font-semibold text-foreground">
              服务器流量
            </h2>
            <HelpTip label="服务器流量">
              <TipLines
                lines={[
                  "转发经过的每台服务器（入口、落地）都会计入本期已用，按计费流量统计。",
                  anyLimited &&
                    "有上限的服务器：条 = 已用 / 这台的上限；用完后经过它的转发会暂停，到重置日或管理员调高额度后恢复。",
                  anyUnlimited &&
                    (accountBytes > 0
                      ? "不限的服务器（浅色条）：条 = 占账号总流量的比例，不是这台服务器的上限。"
                      : "不限的服务器（浅色条）：账号流量也不限，条按本期用得最多的那台对比。"),
                  "经入口到落地的流量在两台上各算一次，所以各条相加可能大于账号已用。",
                  pools.length > 0 &&
                    `标「池」的服务器另受共享流量池限制：${pools.map((n) => `「${n}」`).join("")}。`,
                ]}
              />
            </HelpTip>
            <span className="rounded-full bg-default-100 px-2 py-1 text-xs text-default-600 dark:bg-default-50">
              {rows.length}
            </span>
          </div>
          <p className="text-xs text-default-500">{period}</p>
        </div>
      </CardHeader>
      <CardBody className="pt-0">
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {rows.map((row) => (
            <ServerRow
              key={`${row.serverKind}:${row.serverRefId}`}
              accountBytes={accountBytes}
              maxUsed={maxUsed}
              row={row}
            />
          ))}
        </div>
      </CardBody>
    </Card>
  );
}
