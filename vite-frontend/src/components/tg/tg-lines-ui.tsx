// Plan 419 round 3: the pieces of 「线路状态」 — a line as a vertical chain
// 入口 → 中转 → 落地 on a tree line (status dot per hop, link ms between
// hops), the line's status pill, the one-sentence result box and the
// compact server rows (负载 · 内存 · 速率). Same palette as tg-ui.tsx.

import type { TgLine, TgLineServer, TgLineState } from "@/api/tgpanel";
import type { TgTone } from "@/components/tg/tg-ui";

import {
  CircleCheck,
  CircleHelp,
  CircleX,
  TriangleAlert,
  X,
} from "lucide-react";

import { Tag } from "@/components/tg/tg-ui";

const dotClass: Record<TgLineState, string> = {
  ok: "bg-green-500 ring-green-500/25",
  warn: "bg-amber-500 ring-amber-500/25",
  down: "bg-red-500 ring-red-500/25",
  unknown: "bg-slate-300 ring-slate-400/20 dark:bg-slate-500",
  paused: "bg-slate-300 ring-slate-400/20 dark:bg-slate-500",
};

/** A status dot (🟢 🟡 🔴 ⚪). */
export function Dot({
  status,
  size = 12,
  pulse = false,
}: {
  status: TgLineState;
  size?: number;
  pulse?: boolean;
}) {
  return (
    <span
      aria-hidden
      className={`inline-block shrink-0 rounded-full ring-4 ${dotClass[status]} ${pulse ? "animate-pulse" : ""}`}
      style={{ width: size, height: size }}
    />
  );
}

const lineTone: Record<TgLineState, TgTone> = {
  ok: "green",
  warn: "amber",
  down: "red",
  unknown: "slate",
  paused: "slate",
};
const lineText: Record<TgLineState, string> = {
  ok: "正常",
  warn: "注意",
  down: "不通",
  unknown: "未知",
  paused: "已暂停",
};

export const msText = (ms: number) =>
  ms < 10 ? `${ms.toFixed(1)} ms` : `${Math.round(ms)} ms`;

/** The line's one pill: 「正常 · 38 ms」 / 「注意」 / 「不通」 / 「已暂停」. */
export function LinePill({ line }: { line: TgLine }) {
  const ms = line.status === "ok" && line.ms != null ? line.ms : null;

  return (
    <Tag tone={lineTone[line.status]}>
      {lineText[line.status]}
      {ms != null ? ` · ${msText(ms)}` : ""}
    </Tag>
  );
}

const roleTone = (hop: TgLine["hops"][number]): TgTone =>
  hop.role === "entry"
    ? "blue"
    : hop.role === "relay"
      ? "teal"
      : hop.kind === "own"
        ? "cyan"
        : "purple";
const roleLabel = (hop: TgLine["hops"][number]) =>
  hop.role === "entry"
    ? "入口"
    : hop.role === "relay"
      ? "中转"
      : hop.kind === "own"
        ? "自有落地"
        : "落地";

const DASHED =
  "w-0 border-l-2 border-dashed border-slate-300 dark:border-slate-600";
const segClass: Record<TgLineState, string> = {
  ok: "w-0.5 bg-green-500/70",
  warn: "w-0.5 bg-amber-500/80",
  down: "w-0.5 bg-red-500/80",
  unknown: DASHED,
  paused: DASHED,
};
const segText: Record<TgLineState, string> = {
  ok: "text-green-700 dark:text-green-300",
  warn: "text-amber-700 dark:text-amber-300",
  down: "text-red-700 dark:text-red-300",
  unknown: "text-default-400",
  paused: "text-default-400",
};

/** 方案 A (recommended): the chain top → bottom on a tree line. */
export function ChainVertical({
  line,
  running,
}: {
  line: TgLine;
  running: boolean;
}) {
  const paused = line.status === "paused";

  return (
    <ol data-tg-chain className="mt-3">
      {line.hops.map((hop, i) => {
        const link = i < line.hops.length - 1 ? line.links[i] : undefined;
        const st: TgLineState = paused ? "paused" : hop.status;
        const testing = running && i > 0;
        const multi = hop.nodes.length > 1;
        const name =
          hop.kind === "own" ? hop.name.replace(/^自有落地\s*/, "") : hop.name;

        return (
          <li key={i} data-tg-hop={hop.role}>
            <div className="flex min-h-7 items-center gap-2.5">
              <span className="flex w-3 justify-center">
                <Dot pulse={testing} status={testing ? "unknown" : st} />
              </span>
              <Tag className="w-[68px] justify-center" tone={roleTone(hop)}>
                {roleLabel(hop)}
              </Tag>
              {multi ? (
                <span className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2.5 gap-y-0.5">
                  {hop.nodes.map((n, j) => (
                    <span
                      key={j}
                      className="inline-flex min-w-0 items-center gap-1 text-sm font-medium"
                    >
                      <Dot
                        size={7}
                        status={paused || testing ? "unknown" : n.status}
                      />
                      <span className="truncate">{n.name}</span>
                    </span>
                  ))}
                </span>
              ) : (
                <span className="flex min-w-0 flex-1 items-baseline gap-1.5">
                  <span
                    className={`min-w-0 truncate text-sm font-medium ${hop.sub ? "max-w-[62%] shrink-0" : ""} ${hop.kind === "own" ? "font-mono" : ""}`}
                  >
                    {name}
                  </span>
                  {hop.sub ? (
                    <span className="min-w-0 truncate text-xs text-default-500">
                      {hop.sub}
                    </span>
                  ) : null}
                </span>
              )}
            </div>
            {link ? (
              <div className="flex h-6 items-center gap-2.5">
                <span className="flex w-3 justify-center">
                  <span
                    className={`h-full rounded-full ${running ? "w-0.5 animate-pulse bg-violet-400/70" : segClass[paused ? "paused" : link.status]}`}
                  />
                </span>
                <span
                  className={`pl-[2px] text-xs font-semibold tabular-nums ${running ? "text-violet-600 dark:text-violet-300" : segText[paused ? "paused" : link.status]}`}
                >
                  {running
                    ? "测试中…"
                    : link.status === "down"
                      ? "不通"
                      : link.ms != null
                        ? `${msText(link.ms)}${link.loss ? ` · 丢包 ${Math.round(link.loss)}%` : ""}`
                        : "—"}
                </span>
              </div>
            ) : null}
          </li>
        );
      })}
    </ol>
  );
}

/** 方案 B (lab mockup only): one compact row of chips. */
export function ChainChips({ line }: { line: TgLine }) {
  return (
    <div data-tg-chain className="mt-3 flex flex-wrap items-center gap-1">
      {line.hops.map((hop, i) => (
        <span key={i} className="inline-flex items-center gap-1">
          <span className="inline-flex max-w-[150px] items-center gap-1 rounded-full bg-default-100 px-2 py-0.5 text-xs font-semibold">
            <Dot size={7} status={hop.status} />
            <span className="truncate">
              {hop.kind === "own"
                ? hop.name.replace(/^自有落地\s*/, "")
                : hop.name}
            </span>
          </span>
          {i < line.hops.length - 1 ? (
            <span
              className={`text-xs font-semibold tabular-nums ${segText[line.links[i]?.status ?? "unknown"]}`}
            >
              {line.links[i]?.ms != null
                ? `→ ${msText(line.links[i].ms as number)} →`
                : "→"}
            </span>
          ) : null}
        </span>
      ))}
    </div>
  );
}

const noteBox: Record<TgLineState, string> = {
  ok: "bg-green-500/10 text-green-800 dark:bg-green-400/10 dark:text-green-200",
  warn: "bg-amber-500/10 text-amber-800 dark:bg-amber-400/10 dark:text-amber-200",
  down: "bg-red-500/10 text-red-800 dark:bg-red-400/10 dark:text-red-200",
  unknown:
    "bg-slate-500/10 text-slate-700 dark:bg-slate-400/10 dark:text-slate-200",
  paused:
    "bg-slate-500/10 text-slate-700 dark:bg-slate-400/10 dark:text-slate-200",
};

/** The one plain sentence (诊断 answer, or a state the panel already knows). */
export function NoteBox({
  status,
  text,
  onClear,
}: {
  status: TgLineState;
  text: string;
  onClear?: () => void;
}) {
  const Icon =
    status === "ok"
      ? CircleCheck
      : status === "warn"
        ? TriangleAlert
        : status === "down"
          ? CircleX
          : CircleHelp;

  return (
    <div
      className={`mt-2.5 flex items-center gap-2 rounded-lg px-2.5 py-2 text-sm font-medium ${noteBox[status]}`}
      data-tg-note={status}
    >
      <Icon aria-hidden className="h-4 w-4 shrink-0" />
      <span className="min-w-0 flex-1">{text}</span>
      {onClear ? (
        <button
          aria-label="收起诊断结果"
          className="-mr-1 flex h-6 w-6 shrink-0 items-center justify-center rounded-md hover:bg-black/5 dark:hover:bg-white/10"
          type="button"
          onClick={onClear}
        >
          <X aria-hidden className="h-4 w-4" />
        </button>
      ) : null}
    </div>
  );
}

// ─── servers ─────────────────────────────────────────────────────────

/** bytes/s → 「12.3」 Mb/s. */
export function mbps(v: number | null) {
  if (v == null) return "—";
  const m = (v * 8) / 1e6;

  return m < 10 ? m.toFixed(1) : String(Math.round(m));
}

const pctTone = (v: number | null) =>
  v == null
    ? "text-default-400"
    : v >= 90
      ? "text-red-600 dark:text-red-400"
      : v >= 70
        ? "text-amber-600 dark:text-amber-400"
        : "text-foreground";

function Stat({
  label,
  value,
  className = "",
}: {
  label: string;
  value: React.ReactNode;
  className?: string;
}) {
  return (
    <div className="min-w-0 rounded-lg bg-default-100/70 px-2 py-1.5 dark:bg-default-100/40">
      <div className="text-xs text-default-500">{label}</div>
      <div
        className={`truncate text-sm font-semibold tabular-nums ${className}`}
      >
        {value}
      </div>
    </div>
  );
}

const roleTag: Record<TgLineServer["role"], { tone: TgTone; text: string }> = {
  entry: { tone: "blue", text: "入口" },
  landing: { tone: "purple", text: "落地" },
  both: { tone: "violet", text: "入口 · 落地" },
};

export function ServerRow({ s }: { s: TgLineServer }) {
  const pct = (v: number | null) => (v == null ? "—" : `${Math.round(v)}%`);
  const live = s.online;

  return (
    <div className="py-2.5" data-tg-server={s.key}>
      <div className="flex items-center gap-2">
        <Dot size={10} status={live ? "ok" : "down"} />
        <span className="min-w-0 flex-1 truncate text-sm font-semibold">
          {s.name}
        </span>
        {live ? null : <Tag tone="red">离线</Tag>}
        <Tag tone={roleTag[s.role].tone}>{roleTag[s.role].text}</Tag>
      </div>
      <div className="mt-2 grid grid-cols-[1fr_1fr_1.6fr] gap-1.5 pl-[18px]">
        <Stat
          className={pctTone(live ? s.cpu : null)}
          label="负载"
          value={live ? pct(s.cpu) : "—"}
        />
        <Stat
          className={pctTone(live ? s.mem : null)}
          label="内存"
          value={live ? pct(s.mem) : "—"}
        />
        <Stat
          label="速率 Mb/s"
          value={
            live && (s.tx != null || s.rx != null) ? (
              <span className="inline-flex gap-1.5">
                <span>
                  <span className="text-teal-600 dark:text-teal-400">↑</span>
                  {mbps(s.tx)}
                </span>
                <span>
                  <span className="text-sky-600 dark:text-sky-400">↓</span>
                  {mbps(s.rx)}
                </span>
              </span>
            ) : (
              "—"
            )
          }
        />
      </div>
    </div>
  );
}
