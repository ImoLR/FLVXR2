// Plan 445: the 「额度」 block under a user's per-server split (主页 「流量排行」
// → a user row). The same data as his Telegram 「我的状态」 — read with the
// admin's view of it (POST /api/v1/tg/admin/view/status, the TG builder; one
// request when the dialog opens, nothing polled): 总流量 + 「x 天后重置」,
// 入口服务器 and 落地服务器 each used / limit; a used-up server = red
// 「已用完」 + 「转发已暂停」 (enforcement paused his forwards there).

import type { TgStatus, TgTrafficRow } from "@/api/tgpanel";

import { useEffect, useState } from "react";
import { DoorOpen, Gauge, PlaneLanding } from "lucide-react";

import { getTgViewStatus } from "@/api/tgpanel";
import { HelpTip, TipLines } from "@/components/help-tip";
import { resetTagText } from "@/components/tg/tg-traffic";
import { Tag, type TgTone } from "@/components/tg/tg-ui";
import {
  Meter,
  formatBytes,
  formatLimit,
} from "@/pages/dashboard/components/traffic-shared";

const GB = 1024 * 1024 * 1024;

const level = (pct: number) =>
  pct >= 100 ? "full" : pct >= 80 ? "warn" : "normal";

function GroupTitle({
  icon,
  tone,
  children,
}: {
  icon: React.ReactNode;
  tone: TgTone;
  children: React.ReactNode;
}) {
  return (
    <div className="flex items-center">
      <Tag icon={icon} tone={tone}>
        {children}
      </Tag>
    </div>
  );
}

/** One quota line: name (+ red state tags), used / limit, a bar. */
function QuotaLine({
  name,
  used,
  limit,
  tags,
  dataKey,
}: {
  name: string;
  used: number;
  /** bytes; 0 = 不限 */
  limit: number;
  tags?: React.ReactNode;
  dataKey: string;
}) {
  const pct = limit > 0 ? (used / limit) * 100 : 0;

  return (
    <li className="space-y-1.5" data-quota-line={dataKey}>
      <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
        <div className="flex min-w-0 max-w-full items-center gap-1.5">
          <span className="min-w-0 truncate text-sm font-medium text-foreground">
            {name}
          </span>
          {tags}
        </div>
        <span className="ml-auto shrink-0 text-sm tabular-nums text-default-500">
          <span className="font-semibold text-foreground">
            {formatBytes(used)}
          </span>{" "}
          / {limit > 0 ? formatLimit(limit) : "不限"}
          {limit > 0 ? (
            <span className="ml-1.5 text-xs">{pct.toFixed(1)}%</span>
          ) : null}
        </span>
      </div>
      {limit > 0 ? (
        <Meter
          label={`${name} 已用 ${pct.toFixed(1)}%`}
          level={level(pct)}
          percent={pct}
        />
      ) : null}
    </li>
  );
}

function ServerLines({ rows }: { rows: TgTrafficRow[] }) {
  return (
    <ul className="space-y-2.5">
      {rows.map((r) => {
        const stopped = !!r.exhausted || !!r.poolPaused;

        return (
          <QuotaLine
            key={`${r.kind}:${r.refId}`}
            dataKey={`${r.kind}:${r.refId}`}
            limit={r.limit}
            name={r.name || `#${r.refId}`}
            tags={
              stopped ? (
                <>
                  <Tag tone="red">
                    {r.exhausted ? "已用完" : "流量池已用完"}
                  </Tag>
                  <Tag tone="red">转发已暂停</Tag>
                </>
              ) : null
            }
            used={r.used}
          />
        );
      })}
    </ul>
  );
}

export function UserQuotaBlock({ userId }: { userId: number }) {
  const [st, setSt] = useState<TgStatus | null>(null);
  const [failed, setFailed] = useState("");

  useEffect(() => {
    let alive = true;

    setSt(null);
    setFailed("");
    getTgViewStatus(userId)
      .then((res) => {
        if (!alive) return;
        if (res.code === 0 && res.data) setSt(res.data);
        else setFailed(res.msg || "读取失败");
      })
      .catch(() => alive && setFailed("读取失败"));

    return () => {
      alive = false;
    };
  }, [userId]);

  const u = st?.user;
  const unlimited = !u || u.flowGb >= 99999;
  const total = u && !unlimited ? u.flowGb * GB : 0;
  const reset = u ? resetTagText(u.resetDay, st?.traffic?.nextReset || "") : "";
  const t = st?.traffic;

  return (
    <section
      className="mt-4 border-t border-divider pt-3"
      data-user-quota-block={userId}
    >
      <div className="mb-2.5 flex items-center gap-1.5">
        <Gauge
          aria-hidden
          className="h-4 w-4 text-teal-600 dark:text-teal-400"
        />
        <span className="text-sm font-semibold text-foreground">额度</span>
        <HelpTip label="额度">
          <TipLines
            lines={[
              "和他在 Telegram「我的状态」里看到的一样：总流量 = 账号总额度；入口 / 落地服务器 = 本期在每台用了多少、上限多少（不限 = 这台没有单独上限）。",
              "某台「已用完」时，他经过这台的转发已自动暂停，下个周期或调高这台的额度后恢复。",
              "不限流量、本期还没用的服务器不列出。",
            ]}
          />
        </HelpTip>
      </div>
      {!st ? (
        <p className="py-3 text-center text-sm text-default-500">
          {failed || "正在加载…"}
        </p>
      ) : (
        <div className="space-y-3.5">
          <ul>
            <QuotaLine
              dataKey="total"
              limit={total}
              name="总流量"
              tags={reset ? <Tag tone="teal">{reset}</Tag> : null}
              used={u ? u.inFlow + u.outFlow : 0}
            />
          </ul>
          {t && t.entries.length > 0 ? (
            <div className="space-y-2" data-quota-group="entries">
              <GroupTitle icon={<DoorOpen />} tone="sky">
                入口服务器
              </GroupTitle>
              <ServerLines rows={t.entries} />
            </div>
          ) : null}
          {t && t.landings.length > 0 ? (
            <div className="space-y-2" data-quota-group="landings">
              <GroupTitle icon={<PlaneLanding />} tone="violet">
                落地服务器
              </GroupTitle>
              <ServerLines rows={t.landings} />
            </div>
          ) : null}
        </div>
      )}
    </section>
  );
}
