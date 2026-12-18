// Plan 419 round 3: the pieces of 「线路状态」 — a line as a vertical chain
// 入口 → 中转 → 落地 on a tree line (status dot per hop, link ms between
// hops), the line's status pill, the one-sentence result box and the
// compact server rows (负载 · 内存 · 速率). Same palette as tg-ui.tsx.
// Round 4: a ↓ arrow between two hops with the link's latency as a small
// tag beside it (the panel's per-minute numbers, or the 诊断 answer), and
// a 4th server number 连接 X / 上限 (the 监控 整机连接 / 整机兜底).
// Plan 427 (方案 B): a server row is an inner card of the 服务器 section.

import type { TgLine, TgLineServer, TgLineState } from "@/api/tgpanel";
import type { TgTone } from "@/components/tg/tg-ui";

import {
  CircleCheck,
  CircleHelp,
  CircleX,
  LoaderCircle,
  TriangleAlert,
  X,
} from "lucide-react";

import { HelpTip } from "@/components/help-tip";
import { INNER_CARD_CLASS, Tag } from "@/components/tg/tg-ui";
import { connLevel } from "@/pages/landing/conn-mode";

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

/** The line's one pill: 「正常 · 38 ms」 / 「注意」 / 「不通」 / 「已暂停」;
 *  round 4: 「诊断中」 while a 诊断 runs (also on a folded line). */
export function LinePill({ line, busy }: { line: TgLine; busy?: boolean }) {
  const ms = line.status === "ok" && line.ms != null ? line.ms : null;

  if (busy)
    return (
      <Tag icon={<LoaderCircle className="animate-spin" />} tone="violet">
        诊断中
      </Tag>
    );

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

// Round 4: the arrow between two hops and the tag beside it, by the link's
// state (the page's own thresholds: 🟡 = ≥ 500 ms or lossy / partly down).
const arrowClass: Record<TgLineState, string> = {
  ok: "text-green-500 dark:text-green-400",
  warn: "text-amber-500 dark:text-amber-400",
  down: "text-red-500 dark:text-red-400",
  unknown: "text-slate-400 dark:text-slate-500",
  paused: "text-slate-400 dark:text-slate-500",
};
const linkTone: Record<TgLineState, TgTone> = {
  ok: "green",
  warn: "amber",
  down: "red",
  unknown: "slate",
  paused: "slate",
};

/** A clear ↓ between two hops (shaft + head), coloured by the link. */
export function LinkArrow({
  status,
  running = false,
}: {
  status: TgLineState;
  running?: boolean;
}) {
  return (
    <svg
      aria-hidden
      className={`block shrink-0 ${running ? "animate-pulse text-violet-500 dark:text-violet-400" : arrowClass[status]}`}
      data-tg-arrow={running ? "running" : status}
      fill="none"
      height="26"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="2.25"
      viewBox="0 0 14 26"
      width="14"
    >
      <path d="M7 2v20" />
      <path d="m2 17 5 6 5-6" />
    </svg>
  );
}

/** The link's latency as a small tag: 「38 ms」, 「38 ms · 丢包 5%」,
 *  「不通」, 「—」 (no data), 「测试中…」 while a 诊断 runs. */
export function LinkTag({
  link,
  running = false,
  paused = false,
}: {
  link: TgLine["links"][number];
  running?: boolean;
  paused?: boolean;
}) {
  if (running)
    return (
      <Tag className="tabular-nums" tone="violet">
        测试中…
      </Tag>
    );
  const text =
    link.status === "down"
      ? "不通"
      : link.ms != null
        ? `${msText(link.ms)}${link.loss ? ` · 丢包 ${Math.round(link.loss)}%` : ""}`
        : link.loss
          ? `丢包 ${Math.round(link.loss)}%`
          : "—";

  return (
    <Tag
      className={`tabular-nums ${text === "—" ? "min-w-8 justify-center" : ""}`}
      tone={paused ? "slate" : linkTone[link.status]}
    >
      {text}
    </Tag>
  );
}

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
  className = "mt-3",
}: {
  line: TgLine;
  running: boolean;
  className?: string;
}) {
  const paused = line.status === "paused";

  return (
    <ol data-tg-chain className={className}>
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
              <div
                className="flex items-center gap-2.5 py-0.5"
                data-tg-link={running ? "running" : link.status}
              >
                <span className="flex w-3 justify-center">
                  <LinkArrow
                    running={running}
                    status={paused ? "paused" : link.status}
                  />
                </span>
                <LinkTag link={link} paused={paused} running={running} />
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
  className = "mt-2.5",
}: {
  status: TgLineState;
  text: string;
  onClear?: () => void;
  className?: string;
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
      className={`${className} flex items-center gap-2 rounded-lg px-2.5 py-2 text-sm font-medium ${noteBox[status]}`}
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
  label: React.ReactNode;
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

// Round 4: 连接 coloured like the 监控 page (connLevel: amber from 80 % of
// the cap, red at it; refusing = red); no cap = plain.
const connTone = {
  ok: "text-green-600 dark:text-green-400",
  warn: "text-amber-600 dark:text-amber-400",
  full: "text-red-600 dark:text-red-400",
} as const;

/** 「820 / 1000」, 「52」 (no cap), 「—」 (no data / offline). */
function ConnValue({ s }: { s: TgLineServer }) {
  if (!s.online || s.conns == null) return <>—</>;
  const cap = s.connCap ?? 0;
  const level = s.connFull ? "full" : connLevel(s.conns, cap);

  return (
    <span
      className={cap > 0 || s.connFull ? connTone[level] : undefined}
      data-tg-conn-level={cap > 0 || s.connFull ? level : "none"}
    >
      {s.conns}
      {cap > 0 ? (
        <span className="text-xs font-medium opacity-70">/{cap}</span>
      ) : null}
    </span>
  );
}

export function ServerRow({ s }: { s: TgLineServer }) {
  const pct = (v: number | null) => (v == null ? "—" : `${Math.round(v)}%`);
  const live = s.online;

  return (
    <div className={`${INNER_CARD_CLASS} px-3 py-2.5`} data-tg-server={s.key}>
      <div className="flex items-center gap-2">
        <Dot size={10} status={live ? "ok" : "down"} />
        <span className="min-w-0 flex-1 truncate text-sm font-semibold">
          {s.name}
        </span>
        {live ? null : <Tag tone="red">离线</Tag>}
        <Tag tone={roleTag[s.role].tone}>{roleTag[s.role].text}</Tag>
      </div>
      <div className="mt-2 grid grid-cols-[minmax(0,0.75fr)_minmax(0,0.75fr)_minmax(0,1.3fr)_minmax(0,1.35fr)] gap-1.5">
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
        <Stat
          label={
            <span className="inline-flex items-center gap-0.5">
              连接
              <HelpTip className="-my-0.5 h-4 w-4" label="连接">
                整台机器的连接数（所有用户）/ 整机上限，到上限新连接会被拒。
              </HelpTip>
            </span>
          }
          value={<ConnValue s={s} />}
        />
      </div>
    </div>
  );
}
