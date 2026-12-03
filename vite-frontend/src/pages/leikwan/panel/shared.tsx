import type { ReactNode } from "react";
import type {
  LeiKwanHostValue,
  LeiKwanQuota,
  LeiKwanTrigger,
} from "@/api/leikwan-line";

import { HelpTip } from "@/components/help-tip";
import { Pill, type LandingTone } from "@/pages/landing/pill";
import { Switch } from "@/shadcn-bridge/heroui/switch";

// Plan 266: the small shared pieces of the 利群专线 screens. Colours follow
// the tinted palette of the 落地 / 规则 pages (no white or solid-blue chips).

/**
 * Plan 350 (user 11-30: 「这个灰色毫无意义」): ONE colour per KIND of
 * information on every 利群汇聚 tab, drawer and dialog. Grey only says
 * off / none / not running; a chip with another colour in a row means
 * another kind of thing. Latency numbers keep the latency scale (MsTag /
 * latencyTone: green fast, amber slower, red slow).
 */
export const LK = {
  /** 正常 / 开 / 有这个功能：就绪 在线 已连接 开 预热池 日志快切 预热 10 */
  ok: "green",
  /** 进行中 / 要留意：连接中 测试 已满 有差异 旧入口保留中 */
  wait: "amber",
  /** 坏了 / 不能用：离线 连接失败 读取失败 已到期 已暂停 */
  bad: "red",
  /** 没有 / 关 / 没在跑：未连接 关 已停用 不预热 无预热池 未检测到 */
  off: "slate",
  /** 数量和流量：7 条 转发 7 授权 1 人 名额 7/8 ↑↓ GB 备线 87 MB 单向 ×1 */
  count: "purple",
  /** 入口机 / 专线 / 分组的名字：主入口 百度云广州 CAN→HKG 利群专线 */
  place: "teal",
  /** 手机本地（只在这台手机） */
  phone: "violet",
  /** 利群客户端和版本：稳定版 测试版 手机 App App 1.0.11 核心 … Android */
  client: "cyan",
  /** 人和账号：imolr 账号 服务 39 */
  person: "blue",
  /** r5: 「管理员」 badge in the 授权 card header (not blue: user 12-04) */
  admin: "orange",
  /** 协议 / 落地类型：tcp+udp SS2022 手动 */
  proto: "pink",
} as const satisfies Record<string, LandingTone>;

export function LineChip() {
  return <Pill tone={LK.place}>利群专线</Pill>;
}

export function PipeChip() {
  return (
    <Pill title="plan 094 的管道模式隧道，不在利群汇聚组里" tone={LK.place}>
      管道模式
    </Pill>
  );
}

export function QuotaPill({ quota }: { quota?: LeiKwanQuota }) {
  if (!quota) return null;
  if (quota.error)
    return (
      <Pill title={quota.error} tone={LK.bad}>
        名额读取失败
      </Pill>
    );
  const full = quota.limit > 0 && quota.active >= quota.limit;

  return (
    <Pill
      title="名额是整个利群账号共用的；授权时不扣，添加转发时才扣"
      tone={full ? LK.wait : LK.count}
    >
      利群名额 {quota.active} / {quota.limit}
      {full ? " · 已满" : ""}
    </Pill>
  );
}

export function OnOff({ on, label }: { on: boolean; label?: string }) {
  return (
    <Pill tone={on ? LK.ok : LK.off}>
      {label ? `${label} ` : ""}
      {on ? "开" : "关"}
    </Pill>
  );
}

/** A label / value row of the read-only status lists. */
export function KV({
  label,
  children,
  labelClassName = "w-28",
}: {
  label: string;
  children: ReactNode;
  /** label column width (H5 rows use a narrower one) */
  labelClassName?: string;
}) {
  return (
    <div className="flex items-start gap-3 py-1 text-sm">
      <span className={`${labelClassName} shrink-0 text-default-500`}>
        {label}
      </span>
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5 break-all">
        {children}
      </div>
    </div>
  );
}

export function SectionTitle({
  title,
  hint,
  tip,
  right,
}: {
  title: string;
  hint?: ReactNode;
  /** Plan 346: nice-to-know text behind a ⓘ after the title. */
  tip?: ReactNode;
  right?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="min-w-0">
        <h3 className="flex items-center gap-1 text-sm font-semibold">
          {title}
          {tip && <HelpTip label={title}>{tip}</HelpTip>}
        </h3>
        {hint && <p className="mt-0.5 text-xs text-default-500">{hint}</p>}
      </div>
      {right}
    </div>
  );
}

const hv = (v?: number | null) =>
  v === undefined || v === null ? "—" : String(v);

/**
 * 「主机现值」: what each 利群入口 machine runs today for one LeiKwan forward
 * (imported read-only; step 1 never writes these files).
 */
export function HostValuesTable({
  values,
  compact = false,
}: {
  values?: LeiKwanHostValue[];
  compact?: boolean;
}) {
  if (!values || values.length === 0)
    return <span className="text-xs text-default-400">还没有主机快照</span>;

  return (
    <div className="overflow-x-auto rounded-lg bg-default-100/60 dark:bg-default-50/40">
      <table className="w-full min-w-[420px] text-xs">
        <thead className="text-default-500">
          <tr>
            <th className="px-2 py-1 text-left font-medium">入口机</th>
            <th className="px-2 py-1 text-left font-medium">预热 主/备</th>
            <th className="px-2 py-1 text-left font-medium">日志快切</th>
            {!compact && (
              <th className="px-2 py-1 text-left font-medium">切回复查</th>
            )}
          </tr>
        </thead>
        <tbody>
          {values.map((v) => (
            <tr key={v.nodeId} className="border-t border-divider/60">
              <td className="whitespace-nowrap px-2 py-1">{v.nodeName}</td>
              <td className="px-2 py-1 tabular-nums">
                {hv(v.warmMain)} / {hv(v.warmBackup)}
              </td>
              <td className="px-2 py-1">
                {v.logswitch ? (
                  <span title={v.backup}>开 → {v.backup}</span>
                ) : (
                  "—"
                )}
              </td>
              {!compact && (
                <td className="px-2 py-1">{v.returnCheck || "—"}</td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** The global 日志快切 trigger set, read-only, each with its signal source. */
export function TriggerList({ triggers }: { triggers: LeiKwanTrigger[] }) {
  return (
    <ul className="space-y-1.5">
      {triggers.map((t) => (
        <li key={t.key} className="flex flex-wrap items-center gap-1.5 text-xs">
          {/* Plan 350: the signal source is the LeiKwan client's own
              (one colour); 恢复 = back to normal. */}
          <Pill tone={LK.client}>{t.source}</Pill>
          {t.recover && <Pill tone={LK.ok}>恢复：{t.recover}</Pill>}
          <span className="font-medium">{t.name}</span>
          <span className="font-mono text-[11px] text-default-400">
            {t.key}
          </span>
          {t.note && <span className="text-default-500">· {t.note}</span>}
        </li>
      ))}
    </ul>
  );
}

export const fmtBytes = (n?: number) => {
  const v = n || 0;

  if (v < 1024) return `${v} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let x = v / 1024;
  let i = 0;

  while (x >= 1024 && i < units.length - 1) {
    x /= 1024;
    i++;
  }

  return `${x.toFixed(x >= 100 ? 0 : 1)} ${units[i]}`;
};

/** Bridge Switch + text label (the bridge Switch renders no children). */
export function LabeledSwitch({
  isSelected,
  isDisabled,
  onValueChange,
  children,
}: {
  isSelected: boolean;
  isDisabled?: boolean;
  onValueChange: (v: boolean) => void;
  children: ReactNode;
}) {
  return (
    <label
      className={`inline-flex cursor-pointer items-center gap-2 text-sm ${isDisabled ? "opacity-50" : ""}`}
    >
      <Switch
        isDisabled={isDisabled}
        isSelected={isSelected}
        size="sm"
        onValueChange={onValueChange}
      />
      <span>{children}</span>
    </label>
  );
}
