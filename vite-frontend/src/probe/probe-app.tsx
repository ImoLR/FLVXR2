// Plan 187 公开「探针」页 (/tz). Public, read-only, no login. Smoothness rules:
// first data from a GET fired before this chunk loaded, no spinner after the
// first paint, memoized cards keyed by the opaque node key, CSS transitions
// for bars, tabular numbers, nothing animated on entry.
// Plan 378: phones (< 640 px) get one compact list (rows.tsx PhoneRow);
// 「默认打开分组」 and the admin's per-group machine order come with the
// snapshot. Plan 383: the desktop is the fork.200 page again (table, cards,
// toolbar) plus the crown and the 「价格」 column / pill.
import type { ProbeGroupMode, ProbeNode, ProbeSnapshot } from "./api";

import {
  Suspense,
  lazy,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import * as Dialog from "@radix-ui/react-dialog";

import { isProbeOnlyHost, speedHistory, useProbe } from "./api";
import { CompactRow, NodeTitle, ServerCard, StatusPill } from "./card";
import { formatBytes, formatSpeed } from "./format";
import { PhoneRow } from "./rows";
import { hasPriceTag } from "./tags";
import { Sparkline, seriesColors } from "./sparkline";

import { useMobileBreakpoint } from "@/hooks/useMobileBreakpoint";
import { compareRegions, regionFlag, regionName } from "@/utils/region";
import { currentBuildId } from "@/utils/build-id";
import {
  getEffectiveMode,
  reapplyActiveTheme,
  saveMode,
} from "@/themes/registry";

const loadDetail = () => import("./detail");
const Detail = lazy(loadDetail);

type SortKey = "default" | "cpu" | "net" | "tcp" | "expiry";
type ViewMode = "cards" | "table";

const VIEW_KEY = "flvx-probe-view";
const SORT_KEY = "flvx-probe-sort";
// Plan 189: the visitor's 地区 / 分组 choice (absent = the admin default).
const GROUP_MODE_KEY = "flvx-probe-group-mode";
// Plan 378: the visitor's group chip ("" = 全部; absent = 「默认打开分组」).
const GROUP_KEY = "flvx-probe-group";
// Phones below this width get the compact list (mockups v5).
const PHONE_MAX = 640;
// Pill value for machines in no custom group.
const UNGROUPED = "\u0000none";

function useCoarseNow(everyMs: number) {
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), everyMs);

    return () => clearInterval(id);
  }, [everyMs]);

  return now;
}

function useDarkMode() {
  const [dark, setDark] = useState(() =>
    document.documentElement.classList.contains("dark"),
  );

  useEffect(() => {
    const obs = new MutationObserver(() =>
      setDark(document.documentElement.classList.contains("dark")),
    );

    obs.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["class"],
    });

    return () => obs.disconnect();
  }, []);

  return dark;
}

function stored<T extends string>(
  key: string,
  allowed: readonly T[],
  fallback: T,
): T {
  try {
    const v = localStorage.getItem(key) as T | null;

    if (v && allowed.includes(v)) return v;
  } catch {
    /* private mode */
  }

  return fallback;
}

function Kpi({
  label,
  children,
  sub,
}: {
  label: string;
  children: React.ReactNode;
  sub?: React.ReactNode;
}) {
  return (
    <div className="min-w-0">
      <div className="text-xs text-default-500">{label}</div>
      <div className="mt-0.5 truncate text-lg font-semibold tabular-nums text-foreground sm:text-xl">
        {children}
      </div>
      {sub && (
        <div className="truncate text-xs tabular-nums text-default-500">
          {sub}
        </div>
      )}
    </div>
  );
}

function Header({ snap, dark }: { snap: ProbeSnapshot; dark: boolean }) {
  const online = snap.nodes.filter((n) => n.online);
  let rx = 0;
  let tx = 0;
  let tin = 0;
  let tout = 0;
  let load = 0;

  for (const n of online) {
    rx += n.net_in;
    tx += n.net_out;
    tin += n.traffic_in;
    tout += n.traffic_out;
    load += n.load1;
  }
  const colors = seriesColors(dark);
  const hist = speedHistory;
  const top = Math.max(1, ...hist.map((p) => Math.max(p.rx, p.tx))) * 1.2;

  return (
    <div className="grid grid-cols-2 gap-4 rounded-xl border border-divider bg-content1 p-4 shadow-sm sm:grid-cols-4">
      <Kpi label="在线" sub={`共 ${snap.nodes.length} 台`}>
        <span className="text-green-700 dark:text-green-300">
          {online.length}
        </span>
        <span className="text-default-400"> / {snap.nodes.length}</span>
      </Kpi>
      <div className="col-span-2 min-w-0 sm:col-span-1">
        <div className="flex items-baseline justify-between gap-2">
          <span className="text-xs text-default-500">总网速</span>
          <span className="text-[11px] text-default-400">近 3 分钟</span>
        </div>
        <div className="mt-0.5 flex flex-wrap gap-x-3 text-sm font-semibold tabular-nums">
          <span style={{ color: colors.a }}>↓ {formatSpeed(rx)}</span>
          <span style={{ color: colors.b }}>↑ {formatSpeed(tx)}</span>
        </div>
        <div className="relative mt-1 h-7">
          <Sparkline
            className="absolute inset-0"
            color={colors.a}
            label="总下行速度"
            max={top}
            values={hist.map((p) => p.rx)}
          />
          <Sparkline
            className="absolute inset-0"
            color={colors.b}
            label="总上行速度"
            max={top}
            values={hist.map((p) => p.tx)}
          />
        </div>
      </div>
      <Kpi label="累计流量" sub="在线机器开机以来">
        <span className="whitespace-normal text-sm sm:text-lg">
          ↓ {formatBytes(tin)} <span className="text-default-400">·</span> ↑{" "}
          {formatBytes(tout)}
        </span>
      </Kpi>
      <Kpi label="平均负载" sub="1 分钟">
        {online.length ? (load / online.length).toFixed(2) : "—"}
      </Kpi>
    </div>
  );
}

function ThemeToggle({
  dark,
  className = "h-8 w-8 bg-slate-500/15 text-slate-600 hover:bg-slate-500/25 dark:bg-slate-400/20 dark:text-slate-300",
}: {
  dark: boolean;
  className?: string;
}) {
  return (
    <button
      aria-label={dark ? "切换到亮色" : "切换到暗色"}
      className={`flex shrink-0 items-center justify-center rounded-full ${className}`}
      type="button"
      onClick={() => {
        saveMode(getEffectiveMode() === "dark" ? "light" : "dark");
        reapplyActiveTheme();
      }}
    >
      {dark ? (
        <svg
          className="h-4 w-4"
          fill="none"
          stroke="currentColor"
          strokeWidth={2}
          viewBox="0 0 24 24"
        >
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
        </svg>
      ) : (
        <svg
          className="h-4 w-4"
          fill="none"
          stroke="currentColor"
          strokeWidth={2}
          viewBox="0 0 24 24"
        >
          <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
        </svg>
      )}
    </button>
  );
}

function Skeleton() {
  return (
    <div
      aria-hidden
      className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
    >
      {Array.from({ length: 8 }, (_, i) => (
        <div
          key={i}
          className="h-[214px] rounded-xl border border-divider bg-content1 p-4"
        >
          <div className="h-9 w-2/3 rounded-lg bg-default-200/60 dark:bg-default-100/30" />
          <div className="mt-5 grid grid-cols-2 gap-4">
            {Array.from({ length: 4 }, (_, j) => (
              <div
                key={j}
                className="h-6 rounded bg-default-200/50 dark:bg-default-100/20"
              />
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}

function Notice({ title, text }: { title: string; text: string }) {
  return (
    <div className="mx-auto mt-24 max-w-md rounded-xl border border-divider bg-content1 p-8 text-center shadow-sm">
      <div className="text-lg font-semibold text-foreground">{title}</div>
      <div className="mt-2 text-sm text-default-500">{text}</div>
    </div>
  );
}

const SEG =
  "rounded-full px-2.5 py-[3px] text-xs font-semibold transition-colors";
// Plan 383: desktop toolbar = the fork.200 segment / chip look.
const SEG_DESK =
  "rounded-full px-3 py-1 text-xs font-semibold transition-colors";
const SEG_DESK_ON =
  "bg-teal-500/20 text-teal-700 dark:bg-teal-400/20 dark:text-teal-200";
// Group / region chips (mockup v5): count a little lighter.
const CHIP =
  "shrink-0 whitespace-nowrap rounded-full font-semibold transition-colors";
const chipTone = (active: boolean) =>
  active
    ? "bg-teal-100 text-teal-700 dark:bg-teal-900 dark:text-teal-300"
    : "bg-slate-500/10 text-default-500 hover:text-foreground dark:bg-slate-400/10";

const ICON_BTN =
  "flex h-8 w-8 shrink-0 items-center justify-center rounded-full";
const iconTone = (active: boolean) =>
  active
    ? "bg-teal-100 text-teal-700 dark:bg-teal-900 dark:text-teal-300"
    : "bg-slate-500/10 text-default-500 dark:bg-slate-400/15 dark:text-default-500";

function SearchIcon() {
  return (
    <svg
      className="h-4 w-4"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      viewBox="0 0 24 24"
    >
      <circle cx="11" cy="11" r="7" />
      <path d="m20 20-3.5-3.5" />
    </svg>
  );
}

function SortIcon() {
  return (
    <svg
      className="h-4 w-4"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      viewBox="0 0 24 24"
    >
      <path d="M7 4v16M3 16l4 4 4-4M17 20V4M13 8l4-4 4 4" />
    </svg>
  );
}

function LoginIcon() {
  return (
    <svg
      className="h-4 w-4"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      viewBox="0 0 24 24"
    >
      <path d="M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4M10 17l5-5-5-5M15 12H3" />
    </svg>
  );
}

/** Phone summary: 在线 | 总网速 on one line (mockup v5; plan 385: fork.200
 *  weights — 14 px semibold numbers). */
function PhoneSummary({ snap, dark }: { snap: ProbeSnapshot; dark: boolean }) {
  let online = 0;
  let rx = 0;
  let tx = 0;

  for (const n of snap.nodes) {
    if (!n.online) continue;
    online++;
    rx += n.net_in;
    tx += n.net_out;
  }
  const colors = seriesColors(dark);

  return (
    <div className="mb-3 flex items-center gap-3 rounded-xl border border-divider bg-content1 px-3 py-2 tabular-nums">
      <div className="shrink-0">
        <div className="text-[11px] text-default-500">在线</div>
        <div className="text-sm font-semibold">
          <span className="text-green-600 dark:text-green-400">{online}</span>
          <span className="text-default-400"> / {snap.nodes.length}</span>
        </div>
      </div>
      <div className="w-px self-stretch bg-divider" />
      <div className="min-w-0 flex-1">
        <div className="text-[11px] text-default-500">总网速</div>
        <div className="truncate whitespace-nowrap text-sm font-semibold">
          <span style={{ color: colors.a }}>↓ {formatSpeed(rx)}</span>
          {"\u00a0\u00a0"}
          <span style={{ color: colors.b }}>↑ {formatSpeed(tx)}</span>
        </div>
      </div>
    </div>
  );
}

function Segmented<T extends string>({
  value,
  options,
  onChange,
  label,
  desk,
}: {
  value: T;
  options: { v: T; t: string }[];
  onChange: (v: T) => void;
  label: string;
  /** Plan 383: the fork.200 desktop look (teal active segment). */
  desk?: boolean;
}) {
  const on = desk
    ? SEG_DESK_ON
    : "bg-content1 text-foreground shadow-sm dark:bg-default-200/60";

  return (
    <div
      aria-label={label}
      className={`flex shrink-0 items-center rounded-full bg-slate-500/10 p-0.5 dark:bg-slate-400/10 ${desk ? "gap-1" : ""}`}
      role="group"
    >
      {options.map((o) => (
        <button
          key={o.v}
          aria-pressed={value === o.v}
          className={`${desk ? SEG_DESK : SEG} ${value === o.v ? on : "text-default-500 hover:text-foreground"}`}
          type="button"
          onClick={() => onChange(o.v)}
        >
          {o.t}
        </button>
      ))}
    </div>
  );
}

function storedGroup(): string | null {
  try {
    return localStorage.getItem(GROUP_KEY);
  } catch {
    return null;
  }
}

export default function ProbeApp() {
  const { snap, status, live } = useProbe();
  const dark = useDarkMode();
  const phone = useMobileBreakpoint(PHONE_MAX);
  const now = useCoarseNow(30_000);
  const [query, setQuery] = useState("");
  const [searchOpen, setSearchOpen] = useState(false);
  const [sortOpen, setSortOpen] = useState(false);
  const [region, setRegion] = useState("");
  const [sort, setSort] = useState<SortKey>(() =>
    stored(
      SORT_KEY,
      ["default", "cpu", "net", "tcp", "expiry"] as const,
      "default",
    ),
  );
  const [view, setView] = useState<ViewMode>(() =>
    // Plan 201: 表格 is the default view on desktop; a stored 卡片 choice is
    // still honoured. Plan 378: phones always use the list.
    stored(VIEW_KEY, ["cards", "table"] as const, "table"),
  );
  const [modePref, setModePref] = useState<ProbeGroupMode | null>(() => {
    const v = stored(GROUP_MODE_KEY, ["region", "group", ""] as const, "");

    return v === "" ? null : v;
  });
  // null = the visitor never picked a chip → 「默认打开分组」.
  const [groupPref, setGroupPref] = useState<string | null>(storedGroup);
  const [openKey, setOpenKey] = useState<string | null>(null);
  const [probeHost, setProbeHost] = useState<boolean | null>(() => {
    try {
      return localStorage.getItem(
        `flvx_probe_host:${window.location.hostname}`,
      ) === "1"
        ? true
        : null;
    } catch {
      return null;
    }
  });
  const chipRow = useRef<HTMLDivElement>(null);

  useEffect(() => {
    void isProbeOnlyHost().then(setProbeHost);
    // Chart chunk: preload once the page is idle, so the detail opens at once.
    const idle = (window as any).requestIdleCallback as
      | ((cb: () => void) => number)
      | undefined;
    const t = idle
      ? idle(() => void loadDetail())
      : window.setTimeout(() => void loadDetail(), 1500);

    return () => {
      if (!idle) clearTimeout(t);
    };
  }, []);

  useEffect(() => {
    if (snap?.title) document.title = snap.title;
  }, [snap?.title]);

  // A long-open public tab picks up a new release (version.json changes).
  useEffect(() => {
    const id = setInterval(async () => {
      if (document.hidden) return;
      try {
        const res = await fetch("/version.json", { cache: "no-store" });
        const body = await res.json();

        const current = currentBuildId();

        if (
          body?.build &&
          current &&
          body.build !== current &&
          !current.startsWith("local")
        ) {
          window.location.reload();
        }
      } catch {
        /* offline */
      }
    }, 15 * 60_000);

    return () => clearInterval(id);
  }, []);

  const nodes = snap?.nodes;
  const nameSig = nodes ? nodes.map((n) => `${n.k}:${n.name}`).join("|") : "";
  const names = useMemo(
    () => new Map((nodes ?? []).map((n) => [n.k, n.name])),
    [nameSig],
  );

  // Plan 194: 「到期」 sort only while the snapshot carries days (admin switch
  // 显示到期天数 off → the page looks exactly as before).
  const hasExpiry = !!nodes?.some((n) => n.days !== undefined);
  // Plan 378: the 价格 column only while some machine has a price or cycle.
  const hasPrice = !!nodes?.some(hasPriceTag);
  const sortBy: SortKey = sort === "expiry" && !hasExpiry ? "default" : sort;

  const regions = useMemo(() => {
    const counts = new Map<string, number>();

    for (const n of nodes ?? [])
      counts.set(n.region, (counts.get(n.region) ?? 0) + 1);

    return [...counts.entries()].sort((a, b) => compareRegions(a[0], b[0]));
  }, [nodes]);

  // Plan 189 custom groups: published only when one holds a shown machine.
  const groupSig = (snap?.groups ?? []).map((g) => g.name).join("\u0000");
  const groupNames = useMemo(
    () => (groupSig === "" ? [] : groupSig.split("\u0000")),
    [groupSig],
  );
  const hasGroups = groupNames.length > 0;
  // Plan 378: 「默认打开分组」 (absent / deleted / empty → 全部).
  const defaultGroup =
    snap?.group_default !== undefined
      ? groupNames[snap.group_default]
      : undefined;
  const mode: ProbeGroupMode = hasGroups
    ? (modePref ??
      (groupPref === null && defaultGroup
        ? "group"
        : (snap?.group_mode ?? "region")))
    : "region";
  const group = groupPref ?? defaultGroup ?? "";
  const groupCounts = useMemo(() => {
    const counts = groupNames.map(() => 0);
    let none = 0;

    for (const n of nodes ?? []) {
      if (!n.g?.length) none++;
      for (const i of n.g ?? []) if (i < counts.length) counts[i]++;
    }

    return { counts, none };
  }, [nodes, groupNames]);
  // A pill whose group the admin removed meanwhile falls back to 全部.
  const groupIdx =
    group === "" || group === UNGROUPED ? -1 : groupNames.indexOf(group);
  const groupSel =
    group === UNGROUPED && groupCounts.none > 0
      ? UNGROUPED
      : groupIdx >= 0
        ? group
        : "";
  // Plan 378: the admin's machine order of the selected group (「默认」 sort).
  const orderSig =
    mode === "group" && groupIdx >= 0
      ? (snap?.groups?.[groupIdx]?.o?.join(",") ?? "")
      : "";

  const shown = useMemo(() => {
    let list: ProbeNode[] = nodes ?? [];
    const q = query.trim().toLowerCase();

    if (q)
      list = list.filter(
        (n) =>
          n.name.toLowerCase().includes(q) ||
          regionName(n.region).includes(q) ||
          (mode === "group" &&
            (n.g ?? []).some((i) => groupNames[i]?.toLowerCase().includes(q))),
      );
    if (mode === "region" && region)
      list = list.filter((n) => n.region === (region === "-" ? "" : region));
    if (mode === "group" && groupSel === UNGROUPED)
      list = list.filter((n) => !n.g?.length);
    else if (mode === "group" && groupIdx >= 0)
      list = list.filter((n) => n.g?.includes(groupIdx));
    if (sortBy === "expiry") {
      // Soonest first (expired on top), machines without expiry last.
      const left = (n: ProbeNode) => n.days ?? Number.MAX_SAFE_INTEGER;

      list = [...list].sort((a, b) => left(a) - left(b));
    } else if (sortBy !== "default") {
      const val = (n: ProbeNode) =>
        sortBy === "cpu"
          ? n.cpu
          : sortBy === "tcp"
            ? n.tcp
            : n.net_in + n.net_out;

      list = [...list].sort(
        (a, b) => Number(b.online) - Number(a.online) || val(b) - val(a),
      );
    } else if (orderSig && nodes) {
      const rank = new Map<string, number>();

      orderSig.split(",").forEach((pos, r) => {
        const n = nodes[Number(pos)];

        if (n) rank.set(n.k, r);
      });
      list = [...list].sort(
        (a, b) =>
          (rank.get(a.k) ?? Number.MAX_SAFE_INTEGER) -
          (rank.get(b.k) ?? Number.MAX_SAFE_INTEGER),
      );
    }

    return list;
  }, [
    nodes,
    query,
    region,
    sortBy,
    mode,
    groupSel,
    groupIdx,
    groupNames,
    orderSig,
  ]);

  const onOpen = useCallback((k: string) => setOpenKey(k), []);
  const openNode = openKey ? nodes?.find((n) => n.k === openKey) : undefined;
  const lastOpen = useRef<ProbeNode | undefined>(undefined);

  if (openNode) lastOpen.current = openNode;

  // Phone: keep the selected chip in view (e.g. the default group is not
  // the first one). Horizontal only; the page never scrolls for it.
  const chipKey = mode === "group" ? `g:${groupSel}` : `r:${region}`;

  useEffect(() => {
    const row = chipRow.current;
    const on = row?.querySelector<HTMLElement>('[aria-pressed="true"]');

    if (!row || !on) return;
    if (
      on.offsetLeft < row.scrollLeft ||
      on.offsetLeft + on.offsetWidth > row.scrollLeft + row.clientWidth
    )
      row.scrollLeft = Math.max(0, on.offsetLeft - 16);
  }, [chipKey, phone, hasGroups]);

  const setSortStored = (v: SortKey) => {
    setSort(v);
    try {
      localStorage.setItem(SORT_KEY, v);
    } catch {
      /* ignore */
    }
  };
  const setModeStored = (v: ProbeGroupMode) => {
    setModePref(v);
    try {
      localStorage.setItem(GROUP_MODE_KEY, v);
    } catch {
      /* ignore */
    }
  };
  // Plan 378: a picked chip is remembered (and so is 分组 mode with it).
  const pickGroup = (v: string) => {
    setGroupPref(v);
    try {
      localStorage.setItem(GROUP_KEY, v);
    } catch {
      /* ignore */
    }
    if (modePref === null) setModeStored("group");
  };
  const setViewStored = (v: ViewMode) => {
    setView(v);
    try {
      localStorage.setItem(VIEW_KEY, v);
    } catch {
      /* ignore */
    }
  };

  const total = snap?.nodes.length ?? 0;
  // Plan 383: the desktop keeps the fork.200 chips (全部 first, teal tint,
  // 12 px); the phone keeps the mockup v5 chips (全部 last), plan 385 at the
  // fork.200 chip size (12 px, py-1).
  const chipClass = (active: boolean) =>
    phone
      ? `${CHIP} px-3 py-1 text-xs ${chipTone(active)}`
      : `${SEG_DESK} ${active ? SEG_DESK_ON : "bg-slate-500/10 text-default-600 dark:bg-slate-400/10"}`;
  const count = (n: number) =>
    phone ? <b className="ml-[3px] font-medium opacity-60">{n}</b> : ` ${n}`;
  const allChip = (active: boolean, onClick: () => void) => (
    <button
      key="\u0000all"
      aria-pressed={active}
      className={chipClass(active)}
      type="button"
      onClick={onClick}
    >
      全部{count(total)}
    </button>
  );
  const withAll = (items: React.ReactNode[], all: React.ReactNode) =>
    phone ? [...items, all] : [all, ...items];
  const chips =
    mode === "group"
      ? withAll(
          [
            ...groupNames.map((name, i) => (
              <button
                key={name}
                aria-pressed={groupSel === name}
                className={chipClass(groupSel === name)}
                type="button"
                onClick={() => pickGroup(groupSel === name ? "" : name)}
              >
                {name}
                {count(groupCounts.counts[i])}
              </button>
            )),
            groupCounts.none > 0 && (
              <button
                key={UNGROUPED}
                aria-pressed={groupSel === UNGROUPED}
                className={chipClass(groupSel === UNGROUPED)}
                type="button"
                onClick={() =>
                  pickGroup(groupSel === UNGROUPED ? "" : UNGROUPED)
                }
              >
                未分组{count(groupCounts.none)}
              </button>
            ),
          ],
          allChip(groupSel === "", () => pickGroup("")),
        )
      : regions.length > 1
        ? withAll(
            regions.map(([code, n]) => (
              <button
                key={code || "-"}
                aria-pressed={region === (code || "-")}
                className={chipClass(region === (code || "-"))}
                type="button"
                onClick={() =>
                  setRegion(region === (code || "-") ? "" : code || "-")
                }
              >
                {regionFlag(code)} {regionName(code)}
                {count(n)}
              </button>
            )),
            allChip(region === "", () => setRegion("")),
          )
        : null;
  const modeSwitch = hasGroups && (
    <Segmented
      desk={!phone}
      label="分组方式"
      options={
        phone
          ? [
              { v: "group", t: "分组" },
              { v: "region", t: "地区" },
            ]
          : [
              { v: "region", t: "地区" },
              { v: "group", t: "分组" },
            ]
      }
      value={mode}
      onChange={setModeStored}
    />
  );
  const sortOptions: { v: SortKey; t: string }[] = [
    { v: "default", t: "默认" },
    { v: "cpu", t: "CPU" },
    { v: "net", t: "网速" },
    { v: "tcp", t: "TCP" },
    ...(hasExpiry ? [{ v: "expiry" as const, t: "到期" }] : []),
  ];
  const scopeLabel =
    mode === "group"
      ? groupSel === ""
        ? "全部"
        : groupSel === UNGROUPED
          ? "未分组"
          : groupSel
      : region === ""
        ? "全部"
        : regionName(region === "-" ? "" : region);
  const empty = shown.length === 0 && (
    <div className="py-16 text-center text-sm text-default-500">
      没有符合条件的服务器
    </div>
  );

  return (
    <div className="min-h-screen bg-default-50/60 text-foreground dark:bg-background">
      <div className="mx-auto max-w-[1400px] px-4 pb-10 pt-3.5 sm:px-6 sm:pt-4">
        <header className="relative mb-3 flex items-center justify-between gap-3 sm:mb-4">
          <div className="flex min-w-0 items-center gap-2">
            <h1 className="truncate text-lg font-bold text-foreground sm:text-xl">
              {snap?.title ?? "探针"}
            </h1>
            {status === "ok" && (
              <span
                className={`h-2 w-2 shrink-0 rounded-full ${live ? "bg-green-500" : "bg-amber-500"}`}
                title={live ? "实时更新中" : "实时连接中断，每 5 秒刷新"}
              />
            )}
          </div>
          {phone ? (
            <div className="flex shrink-0 items-center gap-2">
              {snap && status !== "off" && (
                <>
                  <button
                    aria-label="搜索"
                    aria-pressed={searchOpen}
                    className={`${ICON_BTN} ${iconTone(searchOpen || query !== "")}`}
                    type="button"
                    onClick={() => {
                      if (searchOpen) setQuery("");
                      setSearchOpen(!searchOpen);
                    }}
                  >
                    <SearchIcon />
                  </button>
                  <button
                    aria-expanded={sortOpen}
                    aria-label="排序"
                    className={`${ICON_BTN} ${iconTone(sortOpen || sortBy !== "default")}`}
                    type="button"
                    onClick={() => setSortOpen(!sortOpen)}
                  >
                    <SortIcon />
                  </button>
                </>
              )}
              {probeHost === false && (
                <a
                  aria-label="登录面板"
                  className={`${ICON_BTN} ${iconTone(false)}`}
                  href="/"
                  title="登录面板"
                >
                  <LoginIcon />
                </a>
              )}
              <ThemeToggle
                className={`h-8 w-8 ${iconTone(false)}`}
                dark={dark}
              />
            </div>
          ) : (
            <div className="flex shrink-0 items-center gap-2">
              {probeHost === false && (
                <a
                  className="rounded-full bg-teal-500/15 px-3 py-1 text-xs font-semibold text-teal-700 hover:bg-teal-500/25 dark:bg-teal-400/15 dark:text-teal-300"
                  href="/"
                >
                  登录面板
                </a>
              )}
              <ThemeToggle dark={dark} />
            </div>
          )}
          {phone && sortOpen && (
            <>
              <button
                aria-label="关闭排序"
                className="fixed inset-0 z-20 cursor-default"
                type="button"
                onClick={() => setSortOpen(false)}
              />
              <div
                className="absolute right-0 top-full z-30 mt-2 w-40 overflow-hidden rounded-xl border border-divider bg-content1 py-1 shadow-lg"
                role="menu"
              >
                {sortOptions.map((o) => (
                  <button
                    key={o.v}
                    aria-checked={sortBy === o.v}
                    className={`flex w-full items-center justify-between px-3.5 py-2.5 text-left text-sm ${sortBy === o.v ? "font-semibold text-teal-700 dark:text-teal-300" : "text-foreground"}`}
                    role="menuitemradio"
                    type="button"
                    onClick={() => {
                      setSortStored(o.v);
                      setSortOpen(false);
                    }}
                  >
                    {o.t}
                    {sortBy === o.v && <span aria-hidden>✓</span>}
                  </button>
                ))}
              </div>
            </>
          )}
        </header>

        {status === "off" && (
          <Notice text="管理员还没有打开公开探针页。" title="探针未开启" />
        )}
        {status === "error" && !snap && (
          <Notice
            text="暂时无法读取服务器状态，稍后会自动重试。"
            title="连接失败"
          />
        )}
        {status === "loading" && !snap && <Skeleton />}

        {snap && status !== "off" && phone && (
          <>
            {searchOpen && (
              <input
                // eslint-disable-next-line jsx-a11y/no-autofocus
                autoFocus
                aria-label="搜索服务器"
                className="mb-3 h-8 w-full rounded-full border border-divider bg-content1 px-3 text-sm text-foreground outline-none placeholder:text-default-400 focus:border-teal-500"
                placeholder="搜索名称或地区"
                type="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            )}
            <PhoneSummary dark={dark} snap={snap} />
            {chips && (
              <div
                ref={chipRow}
                className="relative -mx-4 mb-3 flex gap-1.5 overflow-x-auto px-4 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
              >
                {chips}
              </div>
            )}
            <div className="mx-1 mb-1.5 mt-0.5 flex items-center justify-between gap-3 text-xs text-default-500">
              <span data-probe-scope className="min-w-0 truncate">
                {scopeLabel} · {shown.length} 台
              </span>
              {modeSwitch}
            </div>
            {empty}
            {shown.length > 0 && (
              <div
                className="overflow-hidden rounded-xl border border-divider bg-content1"
                data-probe-list="phone"
              >
                {shown.map((n) => (
                  <PhoneRow key={n.k} node={n} onOpen={onOpen} />
                ))}
              </div>
            )}
          </>
        )}

        {snap && status !== "off" && !phone && (
          <>
            <Header dark={dark} snap={snap} />
            <div className="my-4 flex flex-wrap items-center gap-2">
              <input
                aria-label="搜索服务器"
                className="h-8 w-56 rounded-full border border-divider bg-content1 px-3 text-sm text-foreground outline-none placeholder:text-default-400 focus:border-teal-500"
                placeholder="搜索名称或地区"
                type="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
              {modeSwitch}
              {chips && <div className="flex flex-wrap gap-1.5">{chips}</div>}
              <div className="ml-auto flex flex-wrap items-center justify-end gap-2">
                <Segmented
                  desk
                  label="排序"
                  options={sortOptions}
                  value={sortBy}
                  onChange={setSortStored}
                />
                <Segmented
                  desk
                  label="显示方式"
                  options={[
                    { v: "cards", t: "卡片" },
                    { v: "table", t: "表格" },
                  ]}
                  value={view}
                  onChange={setViewStored}
                />
              </div>
            </div>

            {empty}

            {view === "cards" ? (
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                {shown.map((n) => (
                  <ServerCard
                    key={n.k}
                    names={names}
                    node={n}
                    now={n.online ? 0 : now}
                    onOpen={onOpen}
                  />
                ))}
              </div>
            ) : (
              shown.length > 0 && (
                <div
                  className="overflow-x-auto rounded-xl border border-divider bg-content1 shadow-sm"
                  data-probe-list="desk"
                >
                  <table className="w-full min-w-[960px] text-sm">
                    <thead>
                      <tr className="text-left text-xs text-default-500">
                        {[
                          "服务器",
                          "状态",
                          ...(hasExpiry ? ["到期"] : []),
                          ...(hasPrice ? ["价格"] : []),
                          "CPU",
                          "内存",
                          "硬盘",
                          "负载",
                          "网速",
                          "流量",
                          "TCP",
                          "延迟",
                        ].map((h) => (
                          <th
                            key={h}
                            className={`${hasPrice ? "px-2.5" : "px-3"} py-2 font-medium`}
                          >
                            {h}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {shown.map((n) => (
                        <CompactRow
                          key={n.k}
                          expiryCol={hasExpiry}
                          names={names}
                          node={n}
                          now={n.online ? 0 : now}
                          priceCol={hasPrice}
                          onOpen={onOpen}
                        />
                      ))}
                    </tbody>
                  </table>
                </div>
              )
            )}
            <div className="mt-6 text-center text-[11px] text-default-400">
              只显示管理员公开的服务器状态 · 每 2 秒更新
            </div>
          </>
        )}
      </div>

      <Dialog.Root
        open={!!openKey}
        onOpenChange={(o) => !o && setOpenKey(null)}
      >
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-40 bg-black/40 dark:bg-black/60" />
          <Dialog.Content
            aria-describedby={undefined}
            className="fixed inset-x-0 bottom-0 z-50 max-h-[92dvh] overflow-y-auto rounded-t-2xl border border-divider bg-content1 p-4 shadow-xl focus:outline-none sm:inset-auto sm:left-1/2 sm:top-1/2 sm:w-[min(920px,94vw)] sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-2xl sm:p-6"
          >
            {lastOpen.current && (
              <>
                <div className="mb-3 flex items-start justify-between gap-3">
                  <Dialog.Title asChild>
                    <div>
                      <NodeTitle node={lastOpen.current} size="lg" />
                    </div>
                  </Dialog.Title>
                  <div className="flex shrink-0 items-center gap-2">
                    <StatusPill node={lastOpen.current} now={now} />
                    <Dialog.Close asChild>
                      <button
                        className="rounded-full bg-red-500/15 px-3 py-1 text-xs font-semibold text-red-700 hover:bg-red-500/25 dark:bg-red-400/20 dark:text-red-300"
                        type="button"
                      >
                        关闭
                      </button>
                    </Dialog.Close>
                  </div>
                </div>
                <Suspense fallback={<div className="h-[520px]" />}>
                  <Detail dark={dark} names={names} node={lastOpen.current} />
                </Suspense>
              </>
            )}
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
      {!snap && status !== "off" && <span className="sr-only">正在读取</span>}
    </div>
  );
}
