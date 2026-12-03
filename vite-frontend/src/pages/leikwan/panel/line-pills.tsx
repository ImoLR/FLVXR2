import type { ReactNode } from "react";
import type {
  LeiKwanLine,
  LeiKwanLineList,
  LeiKwanRule,
} from "@/api/leikwan-line";

import { ChevronDown } from "lucide-react";

import { AttentionIcon } from "@/pages/landing/admin-attention";
import {
  Pill,
  landingToneClass,
  pillBase,
  type LandingTone,
} from "@/pages/landing/pill";
import { BackupPathLines } from "@/pages/leikwan/panel/backup-tunnel";
import { LK } from "@/pages/leikwan/panel/shared";
import {
  Dropdown,
  DropdownMenu,
  DropdownTrigger,
} from "@/shadcn-bridge/heroui/dropdown";

/**
 * Plan 376 r2 (user 12-03): a 专线 row shows STATES outside and folds the
 * list-like details behind a tap, like the 落地 「协议 · N」 pill:
 * - 「备线 开 ▾」 → the 备线隧道 (name, type, path, 前置 → 备线入口 latency,
 *   auto / linked counts); red ⚠ when the admin has to act (备线未建好 /
 *   要按新备线重建). 「备线 不建」 is a plain state.
 * - 「加速 全开 ▾」 → 预热池 / 日志快切 / 切回前复查 with their values (the 专线
 *   dialog's 「利群加速」 section); amber ⚠ on the chip and on the item when
 *   one is off or a rule's 主入口 cannot run it.
 * - 「单向 ×1」 stays a plain state chip.
 * Same chips on desktop (header line 2) and H5 (opened card).
 */

/** A tinted pill that opens a small panel (desktop click / touch tap). The
 *  wrapper keeps clicks and keys away from the 专线 header (lk-accordion):
 *  opening the panel never opens / closes the 专线. */
function PillMenu({
  tone,
  label,
  title,
  icon,
  text,
  panel,
  data,
}: {
  tone: LandingTone;
  /** screen-reader name of the button */
  label: string;
  title: string;
  icon?: ReactNode;
  text: string;
  panel: ReactNode;
  data: Record<string, string>;
}) {
  return (
    // eslint-disable-next-line jsx-a11y/no-static-element-interactions
    <span
      className="inline-flex max-w-full"
      onClick={(e) => e.stopPropagation()}
      onKeyDown={(e) => e.stopPropagation()}
    >
      <Dropdown>
        <DropdownTrigger>
          <button
            aria-label={label}
            className={`${pillBase} ${landingToneClass[tone]} cursor-pointer hover:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-teal-500 dark:hover:brightness-110`}
            data-landing-pill={tone}
            title={title}
            type="button"
            {...data}
          >
            {icon}
            <span className="min-w-0 truncate">{text}</span>
            <ChevronDown aria-hidden className="h-3 w-3 shrink-0" />
          </button>
        </DropdownTrigger>
        <DropdownMenu aria-label={label}>
          <div className="flvx-landing w-[min(380px,86vw)] space-y-2 p-2.5">
            {panel}
          </div>
        </DropdownMenu>
      </Dropdown>
    </span>
  );
}

const smallWarn = (level: "warn" | "error") => (
  <AttentionIcon className="h-3.5 w-3.5" level={level} />
);

/** The entry the rows show (admin view: the admin's own 主入口, plan 301)
 *  cannot run one of these keys for some rules of the line. */
function limitNote(rules: LeiKwanRule[], keys: string[]): string {
  const hit = rules.filter((r) =>
    (r.entryLimits || []).some((l) => keys.includes(l.key)),
  );

  if (!hit.length) return "";
  const entries = Array.from(
    new Set(hit.map((r) => r.entry?.nodeName || "主入口")),
  );
  const labels = Array.from(
    new Set(
      hit.flatMap((r) =>
        (r.entryLimits || [])
          .filter((l) => keys.includes(l.key))
          .map((l) => l.label),
      ),
    ),
  );
  const stable = hit.some((r) =>
    (r.entryLimits || []).some(
      (l) => keys.includes(l.key) && l.why.includes("稳定版"),
    ),
  );

  const some = hit.length < rules.length ? `（${hit.length} 条转发）` : "";

  return `主入口 ${entries.join("、")} 不支持${labels.join("、")}${some}${stable ? "：利群客户端是稳定版" : ""}`;
}

interface AccelItem {
  key: string;
  label: string;
  on: boolean;
  value: string;
  /** what it means while off (normally on) */
  offNote: string;
  /** a rule's 主入口 cannot run it */
  limit: string;
}

export function lineAccelItems(
  line: LeiKwanLine,
  rules: LeiKwanRule[],
): AccelItem[] {
  const a = line.accel;
  const warmOn = a.warm.main > 0;
  const rcOn = a.logswitch && a.returnCheck;

  return [
    {
      key: "warm",
      label: "预热池",
      on: warmOn,
      value: warmOn
        ? `主 ${a.warm.main} · 备 ${a.warm.backup} · 待命 ${a.warm.standby}`
        : "关",
      offNote: "不预热：每个新连接都要现连，首包慢一点",
      limit: warmOn ? limitNote(rules, ["warm"]) : "",
    },
    {
      key: "logswitch",
      label: "日志快切",
      on: a.logswitch,
      value: a.logswitch ? "开" : "关",
      offNote: "主线出故障时不会自动改走备线",
      limit: a.logswitch ? limitNote(rules, ["logswitch", "triggers"]) : "",
    },
    {
      key: "returnCheck",
      label: "切回前复查",
      on: rcOn,
      value: rcOn ? "开" : a.logswitch ? "关" : "关（日志快切关着）",
      offNote: "切回主线前不再复查主线是否真的好了",
      limit: "",
    },
  ];
}

/** 「加速 全开 ▾」: the 利群加速 defaults of a 专线 in one chip. */
export function LineAccelPill({
  line,
  rules,
}: {
  line: LeiKwanLine;
  rules: LeiKwanRule[];
}) {
  const items = lineAccelItems(line, rules);
  const on = items.filter((i) => i.on).length;
  const warn = items.some((i) => !i.on || i.limit);
  const text =
    on === items.length
      ? "加速 全开"
      : on === 0
        ? "加速 全关"
        : `加速 开 ${on}/${items.length}`;
  const summary = items.map((i) => `${i.label} ${i.value}`).join("、");
  const problems = items
    .filter((i) => !i.on || i.limit)
    .map((i) => (i.on ? i.limit : `${i.label}关着：${i.offNote}`));

  return (
    <PillMenu
      data={{
        "data-leikwan-accel": warn ? "warn" : on ? "on" : "off",
      }}
      icon={warn ? smallWarn("warn") : undefined}
      label={`利群加速：${summary}${problems.length ? `。要留意：${problems.join("；")}` : ""}`}
      panel={
        <>
          <p className="text-xs text-default-500">
            利群加速 · 这条专线的默认值
          </p>
          <div className="space-y-1.5">
            {items.map((i) => {
              const bad = !i.on || !!i.limit;

              return (
                <div
                  key={i.key}
                  className="space-y-0.5"
                  data-leikwan-accel-item={i.key}
                  data-warn={bad ? "" : undefined}
                >
                  <div className="flex items-center justify-between gap-3">
                    <span className="flex items-center gap-1 text-sm">
                      {bad && smallWarn("warn")}
                      {i.label}
                    </span>
                    <Pill tone={i.on ? LK.ok : LK.off}>{i.value}</Pill>
                  </div>
                  {!i.on && (
                    <p className="text-[11px] leading-4 text-amber-700 dark:text-amber-300">
                      {i.offNote}
                    </p>
                  )}
                  {i.limit && (
                    <p className="text-[11px] leading-4 text-amber-700 dark:text-amber-300">
                      {i.limit}
                    </p>
                  )}
                </div>
              );
            })}
          </div>
          <p className="border-t border-divider pt-1.5 text-[11px] leading-4 text-default-500">
            单条转发可以另设；改默认值点上面的「专线」。
          </p>
        </>
      }
      text={text}
      title={`${summary}${problems.length ? `\n⚠ ${problems.join("\n⚠ ")}` : ""}`}
      tone={on ? LK.ok : LK.off}
    />
  );
}

const typeLabel = (type?: number) => (type === 1 ? "端口转发" : "隧道转发");

/** 「备线 开 ▾」 / 「备线 不建」: the 备线隧道 of a 专线 behind one tap. */
export function LineBackupPill({
  line,
  rules,
  data,
}: {
  line: LeiKwanLine;
  rules: LeiKwanRule[];
  data: LeiKwanLineList | null;
}) {
  const name = line.backupTunnelName;

  if (!name)
    return (
      <span
        className="inline-flex min-w-0 max-w-full"
        data-leikwan-backup="none"
      >
        <Pill title="这条专线不建备线：日志快切时没有备线可切" tone={LK.off}>
          备线 不建
        </Pill>
      </span>
    );
  const tunnel = (data?.backupTunnels || []).find(
    (t) => t.id === line.backupTunnelId,
  );
  const stats = line.backupStats || { auto: 0, linked: 0, stale: 0 };
  const broken = rules.filter((r) => r.backupError);
  const act = broken.length > 0 || stats.stale > 0;
  const problems = [
    ...(stats.stale > 0
      ? [`${stats.stale} 条自动备线还在旧备线隧道上：点「按新备线重建」`]
      : []),
    ...broken.map(
      (r) =>
        `${r.name}：${r.backupStale ? "备线还指向旧落地" : "备线未建好"}${r.backupError ? `（${r.backupError}）` : ""}`,
    ),
  ];

  return (
    <PillMenu
      data={{ "data-leikwan-backup": act ? "act" : "on" }}
      icon={act ? smallWarn("error") : undefined}
      label={`备线隧道：${name}${problems.length ? `。要处理：${problems.join("；")}` : ""}`}
      panel={
        <>
          <p className="text-xs text-default-500">备线隧道</p>
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="min-w-0 break-words text-sm font-medium">
              {name}
            </span>
            {tunnel && <Pill tone={LK.proto}>{typeLabel(tunnel.type)}</Pill>}
          </div>
          <BackupPathLines data={data} tunnel={tunnel} />
          <div className="flex flex-wrap gap-1">
            {(stats.auto > 0 || stats.linked === 0) && (
              <Pill title="这条专线上面板自动建的备线转发" tone={LK.count}>
                自动建 {stats.auto} 条
              </Pill>
            )}
            {stats.linked > 0 && (
              <Pill title="导入时链接的现有转发" tone={LK.count}>
                导入时链接 {stats.linked} 条
              </Pill>
            )}
          </div>
          {problems.map((p) => (
            <p
              key={p}
              className="flex items-start gap-1 text-[11px] leading-4 text-red-700 dark:text-red-300"
              data-leikwan-backup-problem=""
            >
              {smallWarn("error")}
              <span className="min-w-0 break-words">{p}</span>
            </p>
          ))}
          <p className="border-t border-divider pt-1.5 text-[11px] leading-4 text-default-500">
            日志快切时新连接改走备线，经主入口转发，用户地址不变。
          </p>
        </>
      }
      text="备线 开"
      title={`备线隧道 · ${name}${problems.length ? `\n⚠ ${problems.join("\n⚠ ")}` : ""}`}
      tone={LK.ok}
    />
  );
}

/** 「单向 ×1」: how 利群流量 is billed (a state, stays outside). */
export function LineFlowModePill({ line }: { line: LeiKwanLine }) {
  if (line.flowMode === undefined && line.trafficRatio === undefined)
    return null;

  return (
    <Pill
      title="利群流量计费：单向 (上传+下载)×倍率；双向 再 ×2"
      tone={LK.count}
    >
      {line.flowMode === 2 ? "双向" : "单向"} ×{line.trafficRatio || 1}
    </Pill>
  );
}

/** The 专线's line-2 chips (desktop header + H5 opened card). */
export function LineChips({
  line,
  rules,
  data,
}: {
  line: LeiKwanLine;
  rules: LeiKwanRule[];
  data: LeiKwanLineList | null;
}) {
  return (
    <>
      <LineBackupPill data={data} line={line} rules={rules} />
      <LineAccelPill line={line} rules={rules} />
      <LineFlowModePill line={line} />
    </>
  );
}
