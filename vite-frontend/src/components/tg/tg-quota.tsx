// Plan 445: a user's 总额 at a glance — the 主页 「流量排行」 row tags and the
// Telegram 「查看用户」 list. Same numbers as his TG 总流量 tile (in + out of
// the account's GB, 99999 = 不限): teal, amber ≥ 80 %, red ≥ 100 % (已用完).
// Servers whose quota is used up = one red tag (his forwards there are
// auto-paused).

import type { UserQuotaBrief } from "@/api/traffic-stats";

import { GB, Tag, type TgTone, bytes } from "@/components/tg/tg-ui";

const UNLIMITED_GB = 99999;

/** % of the account total used; null = 不限. */
export function totalPct(b: UserQuotaBrief): number | null {
  if (b.flowGb >= UNLIMITED_GB || b.flowGb <= 0) return null;

  return (b.used / (b.flowGb * GB)) * 100;
}

export const totalUsedUp = (b: UserQuotaBrief) => (totalPct(b) ?? 0) >= 100;

/** Any quota used up (the account total or a server). */
export const anyUsedUp = (b: UserQuotaBrief) =>
  totalUsedUp(b) || (b.exhausted ?? 0) > 0;

/** 「总额 已用 / 总量」 (不限 when unlimited). */
export function TotalQuotaTag({ b }: { b: UserQuotaBrief }) {
  const pct = totalPct(b);
  const tone: TgTone =
    pct === null ? "teal" : pct >= 100 ? "red" : pct >= 80 ? "amber" : "teal";
  const total = pct === null ? "不限" : `${b.flowGb} GB`;
  const title =
    pct === null
      ? `总流量已用 ${bytes(b.used)}，不限总量`
      : `总流量已用 ${bytes(b.used)} / ${total}（${pct.toFixed(1)}%）`;

  return (
    <Tag data-quota-total="" title={title} tone={tone}>
      {pct !== null && pct >= 100 ? "总额已用完" : "总额"}{" "}
      <span className="tabular-nums">
        {bytes(b.used)} / {total}
      </span>
    </Tag>
  );
}

/** 「N 台服务器已用完」 (nothing when none). */
export function ServersUsedUpTag({ b }: { b: UserQuotaBrief }) {
  const n = b.exhausted ?? 0;

  if (n <= 0) return null;

  return (
    <Tag
      data-quota-servers=""
      title={`${n} 台服务器的额度已用完，他经过这些服务器的转发已自动暂停`}
      tone="red"
    >
      {n} 台服务器已用完
    </Tag>
  );
}
