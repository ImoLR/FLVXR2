import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import toast from "react-hot-toast";
import { Check, ChevronLeft, GripVertical, Plus, X } from "lucide-react";
import {
  DndContext,
  DragEndEvent,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  closestCenter,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";

import {
  DEFAULT_LIMITS,
  RouteNodeOption,
  RoutingPanel,
  normalizeRouting,
} from "./routing";

import {
  ExpandActions,
  ExpandChip,
  ExpandField,
  ExpandRow,
  useExpandOne,
} from "@/components/expand-row";
import { AddExternalDialog } from "@/pages/landing/chain-proxy";
import { Pill, landingToneClass } from "@/pages/landing/pill";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Input } from "@/shadcn-bridge/heroui/input";
import { Switch } from "@/shadcn-bridge/heroui/switch";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import {
  SubEntryMode,
  SubFormat,
  SubItem,
  SubPool,
  SubPoolNode,
  SubPoolSource,
  SubLinkSet,
  SubRouteEntry,
  SubRuleMode,
  SubSelected,
  subCreate,
  subPool,
  subUpdate,
} from "@/api/sub-link";
import { SubEntryBadge } from "@/pages/sub-link/entry-badge";
import { type EntryLabel, EntryLabelPills } from "@/components/entry-label";
import { isAdmin } from "@/utils/auth";
import { isAppMode } from "@/utils/app-bridge";

// Plan 185 编辑订阅: left = everything the user can add (grouped by source),
// right = the ordered list that becomes the subscription. Phones get two
// tabs (可选 / 已选) with checkboxes and a sticky 取消 / 保存 bar.
// Plan 256: a 「分流」 tab (desktop 节点 | 分流, phones a third tab); the
// 国内直连 / 全部走代理 switch is its fixed 「国内网站」 row. The 外部节点
// group is always shown with 「＋ 添加」.

type Filter =
  | "all"
  | "rule"
  | "landing"
  | "external"
  | "leikwan"
  | `src:${number}`;

const FORMATS: [SubFormat, string][] = [
  ["auto", "自动识别"],
  ["clash", "Clash"],
  ["singbox", "sing-box"],
  ["base64", "节点链接"],
];

// User 11-15: 「节点链接」 (stored base64) = the plain share links only — no
// rule config, the client's own rules decide. Not the same as an empty 分流
// list (that is still a Clash / sing-box config with 国内 → 直连).
const LINKS_HINT =
  "只给节点链接，不带分流和规则，由客户端自己的规则决定（v2rayN / Shadowrocket 等）";
// The saved 分流 stays and applies again under 自动识别 (and to ?t=clash /
// singbox / surge links); a 节点链接 pull without ?t= never carries it.
const LINKS_ROUTING_NOTE =
  "当前格式「节点链接」不带分流；用自动识别时，Clash / sing-box / Surge 等客户端仍会用这里的分流";

/** The muted tinted label chip in front of a segmented setting. */
function SegLabel({ text }: { text: string }) {
  return (
    <span
      data-seg-label
      className="inline-flex shrink-0 items-center rounded-md bg-slate-500/15 px-1.5 py-0.5 text-[11px] font-semibold leading-4 text-slate-600 dark:bg-slate-400/20 dark:text-slate-300"
    >
      {text}
    </span>
  );
}

function Seg<T extends string>({
  label,
  value,
  options,
  onChange,
  stacked,
}: {
  label: string;
  value: T;
  options: [T, string][];
  onChange: (v: T) => void;
  /** H5: the label on its own line, the options across the full width */
  stacked?: boolean;
}) {
  return (
    <div
      className={stacked ? "space-y-1" : "flex items-center gap-3"}
      data-seg={label}
    >
      <SegLabel text={label} />
      <div
        aria-label={label}
        className={`${stacked ? "flex w-full" : "inline-flex"} rounded-xl bg-slate-500/10 p-0.5 dark:bg-slate-400/15`}
        role="radiogroup"
      >
        {options.map(([v, text]) => (
          <button
            key={v}
            aria-checked={value === v}
            className={`whitespace-nowrap rounded-lg px-2.5 py-1 text-[13px] ${stacked ? "flex-1" : ""} ${
              value === v
                ? "bg-white font-semibold text-foreground shadow-sm dark:bg-slate-700"
                : "text-default-600"
            }`}
            role="radio"
            type="button"
            onClick={() => onChange(v)}
          >
            {text}
          </button>
        ))}
      </div>
    </div>
  );
}

const groupChip: Record<
  SubSelected["group"],
  { tone: "green" | "teal" | "purple" | "amber" | "violet"; text: string }
> = {
  rule: { tone: "green", text: "转发" },
  landing: { tone: "teal", text: "落地" },
  external: { tone: "purple", text: "外部节点" },
  source: { tone: "amber", text: "" },
  source_all: { tone: "amber", text: "整组" },
  // Plan 272: 利群汇聚 rules (single / 全部, auto-follow)
  leikwan: { tone: "violet", text: "利群" },
  leikwan_all: { tone: "violet", text: "利群·全部" },
};

// Plan 272: the 「全部利群规则（自动跟随）」 row.
const LEIKWAN_ALL_NAME = "全部利群转发";
const leikwanAllNote = (n?: number) =>
  `现在 ${n || 0} 条 · 添加 / 删除利群转发会自动同步`;

function protocolText(n: {
  protocol?: string;
  chain?: boolean;
  external?: string;
  externalAuto?: boolean;
}) {
  if (n.external)
    return `${n.protocol || ""} · 端口转发 · 外部节点 ${n.external}${n.externalAuto ? "（自动识别）" : ""}`;

  return `${n.protocol || ""}${n.chain ? "（链式）" : ""}`;
}

// Plan 284: 「端口转发 · 外部节点 <名>」 (+ 「自动识别」) next to the name.
function ExternalForwardTag({ n }: { n: SubPoolNode }) {
  if (!n.external) return null;

  return (
    <span
      data-sub-external-tag
      className="ml-1 inline-flex flex-wrap items-center gap-1 align-middle"
    >
      <span className="inline-flex items-center whitespace-nowrap rounded-full bg-cyan-500/15 px-2 text-[10px] font-semibold leading-[18px] text-cyan-700 dark:bg-cyan-400/15 dark:text-cyan-300">
        端口转发 · 外部节点 {n.external}
      </span>
      {n.externalAuto && (
        <span
          className="inline-flex items-center whitespace-nowrap rounded-full bg-slate-500/15 px-2 text-[10px] font-semibold leading-[18px] text-slate-600 dark:bg-slate-400/15 dark:text-slate-300"
          title="这条手动填写的转发，目标正好是你的外部节点，已自动识别"
        >
          自动识别
        </span>
      )}
    </span>
  );
}

// H5 type chip of the 「已选」 row (user 11-14: name + one small chip).
const groupChipH5: Record<SubSelected["group"], string> = {
  rule: "转发",
  landing: "落地",
  external: "外部",
  source: "订阅源",
  source_all: "整组",
  leikwan: "利群",
  leikwan_all: "利群·全部",
};

function SelectedRow({
  item,
  onRemove,
  h5,
  shownName,
  entryLabel,
}: {
  item: SubSelected;
  onRemove: () => void;
  h5?: { open: boolean; onToggle: () => void; detail?: string };
  /** Plan 315: the name the client shows (fixed names) */
  shownName?: string;
  /** Plan 321: 电信 / 联通 / IPv6 of the entry (from the pool). */
  entryLabel?: EntryLabel;
}) {
  const {
    setNodeRef,
    transform,
    transition,
    isDragging,
    attributes,
    listeners,
  } = useSortable({ id: item.key });
  const chip = groupChip[item.group];
  const all = item.group === "source_all";
  const lkAll = item.group === "leikwan_all";

  if (h5) {
    const tone = landingToneClass[chip.tone];

    return (
      <ExpandRow
        chip={
          <ExpandChip className={item.missing ? landingToneClass.red : tone}>
            {item.missing ? "已失效" : groupChipH5[item.group]}
          </ExpandChip>
        }
        className={`border-b border-divider last:border-b-0 ${
          all ? "bg-amber-500/10 dark:bg-amber-400/10" : ""
        } ${lkAll ? "bg-violet-500/10 dark:bg-violet-400/10" : ""} ${item.missing ? "bg-red-500/10 dark:bg-red-400/10" : ""}`}
        leading={
          <button
            aria-label="拖动排序"
            className="-ml-1 flex h-10 w-7 cursor-grab touch-none items-center justify-center text-default-400"
            type="button"
            {...attributes}
            {...listeners}
          >
            <GripVertical size={16} />
          </button>
        }
        name={
          all
            ? `${item.sourceName} · 全部节点`
            : lkAll
              ? LEIKWAN_ALL_NAME
              : shownName || item.name || "（已删除的节点）"
        }
        nameClassName={
          item.missing ? "text-red-700 line-through dark:text-red-300" : ""
        }
        nameTitle={all ? item.sourceName : shownName || item.name}
        open={h5.open}
        rowProps={{ "data-sub-selected": item.key }}
        rowRef={setNodeRef}
        status={item.missing ? "bad" : undefined}
        statusTitle={item.missing ? "已失效" : undefined}
        style={{
          transform: CSS.Transform.toString(transform),
          transition,
          opacity: isDragging ? 0.6 : 1,
          position: isDragging ? "relative" : undefined,
          zIndex: isDragging ? 10 : undefined,
        }}
        onToggle={h5.onToggle}
      >
        {item.missing ? (
          <ExpandField label="状态">
            <span className="text-red-600 dark:text-red-300">
              已失效 · 保存时自动移除
            </span>
          </ExpandField>
        ) : all ? (
          <ExpandField label="节点">
            现在 {item.count || 0} 个 · 机场那边增删节点会自动同步
          </ExpandField>
        ) : lkAll ? (
          <ExpandField label="转发">{leikwanAllNote(item.count)}</ExpandField>
        ) : (
          <>
            {item.protocol && (
              <ExpandField label="协议">{protocolText(item)}</ExpandField>
            )}
            {h5.detail && (
              <ExpandField label={item.group === "rule" ? "入口" : "地址"}>
                {h5.detail}
                <EntryLabelPills className="ml-1.5" label={entryLabel} />
              </ExpandField>
            )}
          </>
        )}
        <ExpandField label="来源">
          {item.group === "source" || all
            ? `外部订阅源「${item.sourceName}」`
            : item.group === "rule"
              ? "我的转发"
              : item.group === "landing"
                ? "我的落地节点"
                : item.group === "leikwan" || lkAll
                  ? "我的利群转发"
                  : "我的外部节点"}
        </ExpandField>
        <ExpandActions>
          <Button color="danger" size="sm" variant="flat" onPress={onRemove}>
            移除
          </Button>
        </ExpandActions>
      </ExpandRow>
    );
  }

  return (
    <div
      ref={setNodeRef}
      className={`flex items-center gap-2 border-b border-divider px-3 py-2 last:border-b-0 ${
        all ? "bg-amber-500/10 dark:bg-amber-400/10" : ""
      } ${lkAll ? "bg-violet-500/10 dark:bg-violet-400/10" : ""} ${item.missing ? "bg-red-500/10 dark:bg-red-400/10" : ""}`}
      data-sub-selected={item.key}
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        opacity: isDragging ? 0.6 : 1,
        position: isDragging ? "relative" : undefined,
        zIndex: isDragging ? 10 : undefined,
      }}
    >
      <button
        aria-label="拖动排序"
        className="shrink-0 cursor-grab touch-none text-default-400"
        type="button"
        {...attributes}
        {...listeners}
      >
        <GripVertical size={16} />
      </button>
      <div className="min-w-0 flex-1">
        <div
          className={`truncate text-sm ${item.missing ? "text-red-700 line-through dark:text-red-300" : ""}`}
        >
          {all
            ? `${item.sourceName} · 全部节点（自动跟随）`
            : lkAll
              ? `${LEIKWAN_ALL_NAME}（自动跟随）`
              : shownName || item.name || "（已删除的节点）"}
        </div>
        <div
          className={`truncate text-xs ${item.missing ? "text-red-600 dark:text-red-300" : "text-default-500"}`}
        >
          {item.missing
            ? "已失效 · 保存时自动移除"
            : all
              ? `现在 ${item.count || 0} 个 · 机场那边增删节点会自动同步`
              : lkAll
                ? leikwanAllNote(item.count)
                : protocolText(item)}
          {!item.missing && !all && !lkAll && (
            <EntryLabelPills className="ml-1.5" label={entryLabel} />
          )}
        </div>
      </div>
      {!item.missing && (
        <Pill tone={chip.tone}>
          {item.group === "source"
            ? item.sourceName
            : lkAll
              ? `${chip.text} ${item.count || 0}`
              : chip.text}
        </Pill>
      )}
      <Button
        isIconOnly
        aria-label="移除"
        className="min-h-7 min-w-7"
        color="danger"
        size="sm"
        variant="flat"
        onPress={onRemove}
      >
        <X size={14} />
      </Button>
    </div>
  );
}

interface Group {
  key: string;
  title: string;
  filter: Filter;
  nodes: SubPoolNode[];
  source?: SubPoolSource;
  sel: SubSelected["group"];
  /** plan 272: the 利群汇聚 group (follow toggle instead of 全部加入) */
  leikwan?: boolean;
}

export function SubEditor({
  sub,
  isH5,
  onClose,
  onSaved,
}: {
  sub: SubItem | null;
  isH5: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [pool, setPool] = useState<SubPool | null>(null);
  const [loadError, setLoadError] = useState("");
  const [name, setName] = useState(sub?.name || "");
  const [format, setFormat] = useState<SubFormat>(sub?.format || "auto");
  const [mode, setMode] = useState<SubRuleMode>(sub?.ruleMode || "cn_direct");
  // Plan 297: the 利群 nodes' entry — 跟主入口 (default) or 手机本地
  // (127.0.0.1). The row shows for a 手机本地 sub, and in the im.gamer App
  // for an admin; a browser editing a normal sub sees nothing new.
  const [entryMode, setEntryMode] = useState<SubEntryMode>(
    sub?.entryMode === "local" ? "local" : "main",
  );
  // Plan 315 「节点名带入口名」: a new subscription starts with fixed names
  // (off); an existing one shows its setting (NULL = on, today's names).
  const namesAtOpen = sub ? sub.entryNames !== false : false;
  const [entryNames, setEntryNames] = useState(namesAtOpen);
  const [selected, setSelected] = useState<SubSelected[]>([]);
  const [search, setSearch] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [tab, setTab] = useState<"pool" | "selected" | "routing">("pool");
  // Plan 364 (H5): the whole editor is one scroller; a tab tap while scrolled
  // past the tab bar starts the new list at its top.
  const scrollRef = useRef<HTMLDivElement>(null);
  const tabsAnchorRef = useRef<HTMLDivElement>(null);
  const [tabJump, setTabJump] = useState(0);

  useLayoutEffect(() => {
    const el = scrollRef.current;
    const anchor = tabsAnchorRef.current;

    if (!tabJump || !el || !anchor) return;
    if (el.scrollTop > anchor.offsetTop) el.scrollTop = anchor.offsetTop;
  }, [tabJump]);
  const [view, setView] = useState<"nodes" | "routing">("nodes");
  const [saving, setSaving] = useState(false);
  const [routing, setRouting] = useState<SubRouteEntry[]>([]);
  // Plan 261: the stored 规则集链接 sets the list's link entries use.
  const [links, setLinks] = useState<Record<string, SubLinkSet>>({});
  const [addingExternal, setAddingExternal] = useState(false);

  useEffect(() => {
    void subPool(sub?.id).then((res) => {
      if (res.code !== 0) {
        setLoadError(res.msg || "加载失败");

        return;
      }
      setPool(res.data);
      setSelected(res.data.selected || []);
      setRouting(
        normalizeRouting(res.data.routing || [], res.data.routingCatalog || []),
      );
      setLinks(res.data.routingLinks || {});
    });
  }, [sub?.id]);

  // After 「＋ 添加」 in the 外部节点 group: refresh the pool only (the
  // unsaved selection and 分流 stay as they are).
  const reloadPool = async () => {
    const res = await subPool(sub?.id);

    if (res.code === 0) setPool(res.data);
  };
  const routingOn = !!pool?.routingCatalog;
  const entryRow =
    !!pool?.leikwanGranted &&
    (sub?.entryMode === "local" || (isAppMode() && isAdmin()));
  const catalog = pool?.routingCatalog || [];
  const limits = pool?.routingLimits || DEFAULT_LIMITS;

  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, {
      activationConstraint: { delay: 200, tolerance: 8 },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );

  const keys = useMemo(() => new Set(selected.map((s) => s.key)), [selected]);
  // Plan 315: with 「节点名带入口名」 off, a rule node is named after the
  // forward; 「 · 入口名」 only when the forward is picked through 2+ entries.
  const fixedName = useMemo(() => {
    const per = new Map<number, number>();

    for (const s of selected)
      if (s.group === "rule" && !s.missing && s.base !== undefined) {
        const f = s.ref.forwardId || 0;

        per.set(f, (per.get(f) || 0) + 1);
      }

    return (s: SubSelected) =>
      entryNames || s.group !== "rule" || s.base === undefined || s.missing
        ? undefined
        : (per.get(s.ref.forwardId || 0) || 0) > 1 && s.entryName
          ? `${s.base} · ${s.entryName}`
          : s.base;
  }, [selected, entryNames]);
  // H5 「已选」 rows (user 11-14): one open at a time; the expanded area shows
  // the address / entry from the pool.
  const selExpand = useExpandOne(selected.map((s) => s.key));
  const poolDetail = useMemo(() => {
    const m = new Map<string, string>();

    if (pool) {
      for (const n of [
        ...pool.rules,
        ...pool.landing,
        ...pool.external,
        ...pool.sources.flatMap((x) => x.nodes),
        ...(pool.leikwan || []),
      ])
        m.set(n.key, n.detail);
    }

    return m;
  }, [pool]);
  // Plan 321: entry tags by pool key (pool rows and the selected list).
  const poolEntryLabel = useMemo(() => {
    const m = new Map<string, EntryLabel>();

    for (const n of pool?.rules || [])
      if (n.entryLabel) m.set(n.key, n.entryLabel);

    return m;
  }, [pool]);
  const followed = useMemo(
    () =>
      new Set(
        selected
          .filter((s) => s.group === "source_all")
          .map((s) => s.ref.sourceId || 0),
      ),
    [selected],
  );
  // Plan 272: 「全部利群规则」 is followed like a source's 整组跟随.
  const lkFollowKey = pool?.leikwanFollowKey || "ka";
  const lkFollowed = selected.some(
    (s) => s.group === "leikwan_all" || s.key === lkFollowKey,
  );
  const lkAvailable = (pool?.leikwan || []).filter((n) => !n.disabled);
  const nodeTotal = selected.reduce(
    (n, s) =>
      n +
      (s.missing
        ? 0
        : s.group === "source_all" || s.group === "leikwan_all"
          ? s.count || 0
          : 1),
    0,
  );
  // Plan 193: at most maxNodes (100) nodes per subscription.
  const maxNodes = pool?.maxNodes || 100;
  const over = nodeTotal > maxNodes;
  // Plan 197: over-limit hints point to the admin (~4 s toast).
  const capToast = { id: "sub-node-cap", duration: 4000 };
  const capMsg = `每条订阅最多 ${maxNodes} 个节点，如需更多请联系管理员`;

  // 分流 「走哪里 → 某个节点」: the nodes now in the subscription (picked
  // ones, and every node of a followed source).
  const nodeOptions: RouteNodeOption[] = useMemo(() => {
    const out: RouteNodeOption[] = [];

    for (const s of selected) {
      if (s.missing) continue;
      if (s.group === "source_all") {
        const src = pool?.sources.find((x) => x.id === s.ref.sourceId);

        src?.nodes.forEach((n) =>
          out.push({
            key: n.key,
            name: n.name,
            detail: src.name,
            source: "source",
          }),
        );
      } else if (s.group === "leikwan_all") {
        (pool?.leikwan || [])
          .filter((n) => !n.disabled)
          .forEach((n) =>
            out.push({
              key: n.key,
              name: n.name,
              detail: "利群汇聚",
              source: "leikwan",
            }),
          );
      } else
        out.push({
          key: s.key,
          name: s.name || s.key,
          detail: s.group === "source" ? s.sourceName : undefined,
          source: s.group,
        });
    }

    return out;
  }, [selected, pool]);
  const nodeNames = useMemo(
    () => new Set(nodeOptions.map((n) => n.name.trim())),
    [nodeOptions],
  );

  const groups: Group[] = useMemo(() => {
    if (!pool) return [];
    const out: Group[] = [
      {
        key: "rule",
        title: "转发 · 我的面板节点",
        filter: "rule",
        nodes: pool.rules,
        sel: "rule",
      },
      {
        key: "landing",
        title: "落地 · 直连",
        filter: "landing",
        nodes: pool.landing,
        sel: "landing",
      },
      {
        key: "external",
        title: "外部节点",
        filter: "external",
        nodes: pool.external,
        sel: "external",
      },
    ];

    for (const s of pool.sources) {
      out.push({
        key: `src:${s.id}`,
        title: `外部订阅 · ${s.name}`,
        filter: `src:${s.id}`,
        nodes: s.nodes,
        source: s,
        sel: "source",
      });
    }
    // Plan 272: 利群汇聚 after the existing groups (granted users only).
    if (pool.leikwanGranted)
      out.push({
        key: "leikwan",
        title: "利群汇聚",
        filter: "leikwan",
        nodes: pool.leikwan || [],
        sel: "leikwan",
        leikwan: true,
      });

    return out;
  }, [pool]);

  const q = search.trim().toLowerCase();
  const match = (n: SubPoolNode) =>
    !q || `${n.name} ${n.protocol} ${n.detail}`.toLowerCase().includes(q);
  const visibleGroups = groups
    .filter((g) => filter === "all" || g.filter === filter)
    .map((g) => ({ ...g, shown: g.nodes.filter(match) }))
    .filter(
      (g) =>
        g.shown.length > 0 ||
        (!q &&
          (g.key === "rule" ||
            g.key === "external" ||
            g.key === "leikwan" ||
            !!g.source)),
    );
  const poolTotal = groups.reduce((n, g) => n + g.nodes.length, 0);

  const toItem = (n: SubPoolNode, g: Group): SubSelected => ({
    ref: n.ref,
    key: n.key,
    name: n.name,
    protocol: n.protocol,
    chain: n.chain,
    external: n.external,
    externalAuto: n.externalAuto,
    group: g.sel,
    sourceName: g.source?.name,
    base: n.base,
    entryName: n.entryName,
  });
  const add = (n: SubPoolNode, g: Group) => {
    if (n.disabled) {
      toast.error(n.reason || "这个节点不能放进订阅");

      return;
    }
    if (!keys.has(n.key) && nodeTotal + 1 > maxNodes) {
      toast.error(capMsg, capToast);

      return;
    }
    setSelected((cur) =>
      cur.some((s) => s.key === n.key) ? cur : [...cur, toItem(n, g)],
    );
  };
  const remove = (key: string) =>
    setSelected((cur) => cur.filter((s) => s.key !== key));
  const toggle = (n: SubPoolNode, g: Group) =>
    keys.has(n.key) ? remove(n.key) : add(n, g);
  const addAll = (g: Group) => {
    const adding = g.nodes.filter((n) => !keys.has(n.key)).length;

    if (nodeTotal + adding > maxNodes) {
      toast.error(capMsg, capToast);

      return;
    }
    setSelected((cur) => {
      const have = new Set(cur.map((s) => s.key));

      return [
        ...cur,
        ...g.nodes.filter((n) => !have.has(n.key)).map((n) => toItem(n, g)),
      ];
    });
  };
  const toggleFollow = (s: SubPoolSource) => {
    if (!keys.has(s.followKey)) {
      const singles = selected.filter(
        (x) => x.group === "source" && x.ref.sourceId === s.id && !x.missing,
      ).length;
      const total = nodeTotal - singles + s.nodeCount;

      if (total > maxNodes) {
        toast.error(capMsg, capToast);

        return;
      }
    }
    setSelected((cur) => {
      if (cur.some((x) => x.key === s.followKey))
        return cur.filter((x) => x.key !== s.followKey);

      return [
        ...cur.filter(
          (x) => !(x.group === "source" && x.ref.sourceId === s.id),
        ),
        {
          ref: { kind: "source_all", sourceId: s.id },
          key: s.followKey,
          group: "source_all",
          sourceName: s.name,
          count: s.nodeCount,
        },
      ];
    });
  };

  // Plan 272: 「全部利群规则（自动跟随）」 replaces the single 利群 picks.
  const toggleLeiKwanFollow = () => {
    if (!lkFollowed) {
      const singles = selected.filter(
        (x) => x.group === "leikwan" && !x.missing,
      ).length;

      if (nodeTotal - singles + lkAvailable.length > maxNodes) {
        toast.error(capMsg, capToast);

        return;
      }
    }
    setSelected((cur) => {
      if (cur.some((x) => x.group === "leikwan_all" || x.key === lkFollowKey))
        return cur.filter(
          (x) => !(x.group === "leikwan_all" || x.key === lkFollowKey),
        );

      return [
        ...cur.filter((x) => x.group !== "leikwan"),
        {
          ref: { kind: "leikwan_all" },
          key: lkFollowKey,
          group: "leikwan_all",
          name: LEIKWAN_ALL_NAME,
          count: lkAvailable.length,
        },
      ];
    });
  };

  const onDragEnd = (e: DragEndEvent) => {
    if (!e.over || e.active.id === e.over.id) return;
    setSelected((cur) => {
      const from = cur.findIndex((s) => s.key === e.active.id);
      const to = cur.findIndex((s) => s.key === e.over?.id);

      return from < 0 || to < 0 ? cur : arrayMove(cur, from, to);
    });
  };

  const save = async () => {
    if (over) {
      toast.error(
        `每条订阅最多 ${maxNodes} 个节点，现在是 ${nodeTotal} 个，如需更多请联系管理员`,
        capToast,
      );

      return;
    }
    setSaving(true);
    try {
      const body = {
        id: sub?.id,
        name: name.trim() || "我的订阅",
        format,
        ruleMode: mode,
        items: selected.filter((s) => !s.missing).map((s) => s.ref),
        ...(routingOn ? { routing } : {}),
        ...(entryRow ? { entryMode } : {}),
        // Plan 315: sent for a new subscription or a change only (an old row
        // stays NULL until the switch is touched).
        ...(!sub || entryNames !== namesAtOpen ? { entryNames } : {}),
      };
      const res = sub ? await subUpdate(body) : await subCreate(body);

      if (res.code !== 0) {
        toast.error(res.msg || "保存失败");

        return;
      }
      toast.success(sub ? "已保存，客户端下次更新订阅时生效" : "订阅已创建");
      onSaved();
    } finally {
      setSaving(false);
    }
  };

  const filters: [Filter, string][] = [
    ["all", "全部"],
    ...groups
      .filter(
        (g) =>
          g.nodes.length > 0 ||
          g.source ||
          g.key === "external" ||
          g.key === "leikwan",
      )
      .map((g): [Filter, string] => [
        g.filter,
        `${g.source ? g.source.name : g.key === "rule" ? "转发" : g.key === "landing" ? "落地" : g.key === "leikwan" ? (isH5 ? "利群" : "利群汇聚") : isH5 ? "外部" : "外部节点"}${isH5 ? "" : ` ${g.nodes.length}`}`,
      ]),
  ];

  // Plan 364: on H5 the lists have no scroll area of their own (natural
  // height inside the editor's one scroller); overflow-clip keeps the rounded
  // box without breaking the sticky group headers.
  const columnBox = isH5
    ? "flex flex-col overflow-hidden rounded-2xl border border-divider supports-[overflow:clip]:overflow-clip"
    : "flex min-h-0 flex-col overflow-hidden rounded-2xl border border-divider";
  const poolColumn = (
    <div className={columnBox} data-sub-pool-list="">
      <div className="space-y-2 border-b border-divider bg-default-50 px-3 py-2.5 dark:bg-default-100/40">
        {!isH5 && (
          <div className="flex items-center justify-between">
            <span className="text-sm font-semibold">可选节点</span>
            <span className="text-xs text-default-500">共 {poolTotal} 个</span>
          </div>
        )}
        <Input
          aria-label="搜索"
          placeholder={isH5 ? "搜索" : "搜索名称 / 地址 / 协议"}
          size="sm"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <div className="flex flex-wrap gap-1.5">
          {filters.map(([f, text]) => (
            <button
              key={f}
              className={`rounded-lg px-2 py-0.5 text-xs font-semibold ${
                filter === f
                  ? "bg-blue-500/15 text-blue-700 dark:bg-blue-400/20 dark:text-blue-300"
                  : "bg-slate-500/10 text-slate-600 dark:bg-slate-400/15 dark:text-slate-300"
              }${isH5 ? " max-w-[9rem] truncate" : ""}`}
              title={isH5 ? text : undefined}
              type="button"
              onClick={() => setFilter(f)}
            >
              {text}
            </button>
          ))}
        </div>
      </div>
      <div className={isH5 ? "" : "max-h-[52vh] min-h-[320px] overflow-y-auto"}>
        {visibleGroups.map((g) => {
          const follow = g.source
            ? followed.has(g.source.id)
            : g.leikwan
              ? lkFollowed
              : false;
          const allIn =
            !g.source &&
            g.nodes.length > 0 &&
            g.nodes.every((n) => keys.has(n.key));

          return (
            <div key={g.key}>
              <div
                className={`sticky ${isH5 ? "top-12" : "top-0"} z-[1] flex items-center gap-2 border-b border-divider bg-default-100 px-3 py-1.5 text-[13px] font-semibold dark:bg-default-50`}
              >
                <span className="min-w-0 truncate">
                  {isH5
                    ? g.source
                      ? g.source.name
                      : g.title.split(" · ")[0]
                    : g.title}
                </span>
                {g.source && !isH5 && <Pill tone="amber">每 6 小时更新</Pill>}
                <span className="flex-1" />
                {g.key === "external" && (
                  <button
                    data-external-add-open
                    className="rounded-lg bg-purple-500/15 px-2 py-0.5 text-xs font-semibold text-purple-700 dark:bg-purple-400/20 dark:text-purple-300"
                    title="粘贴你自己的节点链接，或从订阅导入"
                    type="button"
                    onClick={() => setAddingExternal(true)}
                  >
                    ＋ 添加
                  </button>
                )}
                {g.leikwan ? (
                  <button
                    className={`whitespace-nowrap rounded-lg px-2 py-0.5 text-xs font-semibold ${
                      follow
                        ? "bg-violet-500/25 text-violet-800 dark:bg-violet-400/25 dark:text-violet-200"
                        : "bg-violet-500/15 text-violet-700 dark:bg-violet-400/15 dark:text-violet-300"
                    }`}
                    data-leikwan-follow={follow ? "on" : "off"}
                    title="新添加的利群转发会自动出现在订阅里（手动落地的除外）"
                    type="button"
                    onClick={toggleLeiKwanFollow}
                  >
                    {isH5
                      ? follow
                        ? "全部跟随 ✓"
                        : "全部跟随"
                      : follow
                        ? "全部利群转发（自动跟随）✓"
                        : "全部利群转发（自动跟随）"}
                  </button>
                ) : g.source ? (
                  <button
                    className={`rounded-lg px-2 py-0.5 text-xs font-semibold ${
                      follow
                        ? "bg-amber-500/25 text-amber-800 dark:bg-amber-400/25 dark:text-amber-200"
                        : "bg-amber-500/15 text-amber-700 dark:bg-amber-400/15 dark:text-amber-300"
                    }`}
                    title="机场那边加了新节点会自动出现在订阅里"
                    type="button"
                    onClick={() => toggleFollow(g.source!)}
                  >
                    {follow ? "整组跟随 ✓" : "整组跟随"}
                  </button>
                ) : (
                  g.nodes.length > 0 && (
                    <button
                      className="rounded-lg bg-green-500/15 px-2 py-0.5 text-xs font-semibold text-green-700 disabled:opacity-50 dark:bg-green-400/15 dark:text-green-300"
                      disabled={allIn}
                      type="button"
                      onClick={() => addAll(g)}
                    >
                      全部加入
                    </button>
                  )
                )}
              </div>
              {g.key === "rule" && (pool?.portForwards || 0) > 0 && !q && (
                <p className="border-b border-divider px-3 py-1.5 text-xs text-default-400">
                  另有 {pool?.portForwards}{" "}
                  条普通端口转发，没有代理协议，不能放进订阅
                </p>
              )}
              {g.key === "rule" && g.nodes.length === 0 && !q && (
                <p className="border-b border-divider px-3 py-2 text-xs text-default-400">
                  接了「我的面板节点」或「我的外部节点」的转发会出现在这里
                </p>
              )}
              {g.key === "external" && g.nodes.length === 0 && !q && (
                <p className="border-b border-divider px-3 py-2 text-xs text-default-400">
                  还没有外部节点，点「＋ 添加」粘贴你自己的节点链接
                </p>
              )}
              {g.leikwan && g.nodes.length === 0 && !q && (
                <p className="border-b border-divider px-3 py-2 text-xs text-default-400">
                  还没有利群转发：在「利群汇聚」页添加后会出现在这里
                </p>
              )}
              {g.source && g.nodes.length === 0 && (
                <p className="border-b border-divider px-3 py-2 text-xs text-default-400">
                  {g.source.lastError
                    ? `还没有拿到节点（${g.source.lastError}）`
                    : "这个订阅源暂时没有节点"}
                </p>
              )}
              {g.shown.map((n) => {
                // Plan 272: a disabled 利群 rule (手动落地) is never in the
                // subscription, followed or not.
                const off = !!n.disabled;
                const inSub = (follow && !off) || keys.has(n.key);
                // Plan 284: the 外部节点 label is a tag next to the name.
                const detail = `${protocolText({ ...n, external: undefined })} · ${n.detail}${
                  off && n.reason ? ` · ${n.reason}` : ""
                }`;

                return isH5 ? (
                  <button
                    key={n.key}
                    className={`flex w-full items-center gap-3 border-b border-divider px-3 py-2 text-left ${follow || off ? "opacity-70" : ""}`}
                    disabled={follow || off}
                    title={off ? n.reason : undefined}
                    type="button"
                    onClick={() => toggle(n, g)}
                  >
                    <span
                      className={`flex h-4 w-4 shrink-0 items-center justify-center rounded border ${
                        inSub
                          ? "border-blue-600 bg-blue-600 text-white"
                          : "border-default-300"
                      }`}
                    >
                      {inSub && <Check size={12} strokeWidth={3} />}
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm">{n.name}</span>
                      {n.external && (
                        <span className="block">
                          <ExternalForwardTag n={n} />
                        </span>
                      )}
                      <span className="block truncate text-xs text-default-500">
                        <EntryLabelPills
                          className="mr-1.5"
                          label={n.entryLabel}
                        />
                        {detail}
                      </span>
                    </span>
                  </button>
                ) : (
                  <div
                    key={n.key}
                    className={`flex items-center gap-2 border-b border-divider px-3 py-2 last:border-b-0 ${off ? "opacity-60" : ""}`}
                    title={off ? n.reason : undefined}
                  >
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-sm">
                        {n.name}
                        <ExternalForwardTag n={n} />
                        <EntryLabelPills
                          className="ml-1.5"
                          label={n.entryLabel}
                        />
                      </div>
                      <div className="truncate text-xs text-default-500">
                        {detail}
                      </div>
                    </div>
                    {off ? (
                      <span className="shrink-0 text-xs text-default-400">
                        不能加
                      </span>
                    ) : inSub ? (
                      <Button
                        isIconOnly
                        aria-label={follow ? "整组跟随中" : "从订阅移除"}
                        className="min-h-7 min-w-7"
                        isDisabled={follow}
                        size="sm"
                        variant="flat"
                        onPress={() => remove(n.key)}
                      >
                        <Check size={14} />
                      </Button>
                    ) : (
                      <Button
                        isIconOnly
                        aria-label="加入订阅"
                        className="min-h-7 min-w-7"
                        color="success"
                        size="sm"
                        variant="flat"
                        onPress={() => add(n, g)}
                      >
                        <Plus size={14} />
                      </Button>
                    )}
                  </div>
                );
              })}
            </div>
          );
        })}
        {pool && visibleGroups.length === 0 && (
          <p className="p-4 text-center text-sm text-default-400">
            {q ? "没有匹配的节点" : "还没有可以放进订阅的节点"}
          </p>
        )}
      </div>
    </div>
  );

  const selectedColumn = (
    <div className={columnBox} data-sub-selected-list="">
      {!isH5 && (
        <div className="flex items-center justify-between border-b border-divider bg-default-50 px-3 py-2.5 dark:bg-default-100/40">
          <span className="text-sm font-semibold">
            订阅里的节点 ·{" "}
            <span className={over ? "text-danger" : ""}>
              {nodeTotal} / {maxNodes}
            </span>
          </span>
          <span className="text-xs text-default-500">
            拖动排序 = 客户端里的顺序
          </span>
        </div>
      )}
      {over && (
        <p className="border-b border-divider bg-red-500/10 px-3 py-1.5 text-xs text-red-700 dark:text-red-300">
          超过 {maxNodes} 个节点的上限：客户端只会拿到前 {maxNodes}{" "}
          个，如需更多请联系管理员
        </p>
      )}
      <div className={isH5 ? "" : "max-h-[52vh] min-h-[320px] overflow-y-auto"}>
        {selected.length === 0 ? (
          <p className="p-6 text-center text-sm text-default-400">
            {isH5
              ? "还没有选节点，去「可选」里勾选"
              : "从左边点「＋」把节点加进来"}
          </p>
        ) : (
          <DndContext
            collisionDetection={closestCenter}
            sensors={sensors}
            onDragEnd={onDragEnd}
            onDragStart={() => selExpand.close()}
          >
            <SortableContext
              items={selected.map((s) => s.key)}
              strategy={verticalListSortingStrategy}
            >
              {selected.map((s) => (
                <SelectedRow
                  key={s.key}
                  entryLabel={poolEntryLabel.get(s.key)}
                  h5={
                    isH5
                      ? {
                          open: selExpand.open === s.key,
                          onToggle: () => selExpand.toggle(s.key),
                          detail: poolDetail.get(s.key),
                        }
                      : undefined
                  }
                  item={s}
                  shownName={fixedName(s)}
                  onRemove={() => remove(s.key)}
                />
              ))}
            </SortableContext>
          </DndContext>
        )}
      </div>
    </div>
  );

  const routingNote = format === "base64" && (
    <p
      data-routing-format-note
      className="mb-2 shrink-0 rounded-lg bg-slate-500/10 px-3 py-2 text-xs text-default-500 dark:bg-slate-400/15"
    >
      {LINKS_ROUTING_NOTE}
    </p>
  );
  const routingPanel = (
    <RoutingPanel
      catalog={catalog}
      defaults={pool?.routingDefaults || []}
      isH5={isH5}
      limits={limits}
      links={links}
      mode={mode}
      nodeNames={nodeNames}
      nodeOptions={nodeOptions}
      routing={routing}
      onChange={setRouting}
      onLinks={(sets) =>
        setLinks((cur) => ({
          ...cur,
          ...Object.fromEntries(sets.map((x) => [String(x.id), x])),
        }))
      }
      onModeChange={setMode}
    />
  );
  const addExternal = addingExternal && (
    <AddExternalDialog
      shared={false}
      onAdded={() => reloadPool()}
      onClose={() => setAddingExternal(false)}
    />
  );

  const linksHint = format === "base64" && (
    <p data-format-hint className="text-xs text-default-400">
      {LINKS_HINT}
    </p>
  );
  const entryControl = entryRow && (
    <div className="space-y-1" data-sub-entry-row="">
      <Seg
        label="利群入口"
        options={[
          [
            "main",
            `跟主入口${pool?.leikwanMainEntry ? `（${pool.leikwanMainEntry}）` : ""}`,
          ],
          ["local", "手机本地"],
        ]}
        stacked={isH5}
        value={entryMode}
        onChange={setEntryMode}
      />
      <p className="flex flex-wrap items-center gap-1 text-xs text-default-400">
        {entryMode === "local" ? (
          <>
            <SubEntryBadge mode="local" />
            利群节点地址是
            127.0.0.1:端口，要在开着利群客户端的设备上用（比如装了 App
            的手机）。
          </>
        ) : (
          "利群节点走主入口，换主入口后刷新订阅即可。"
        )}
      </p>
    </div>
  );
  // Plan 315: only rule nodes ever carry an entry name.
  const namesRow = (!!pool?.rules.length || !namesAtOpen) && (
    <div className="space-y-1" data-sub-entry-names={entryNames ? "on" : "off"}>
      <div className="inline-flex items-center gap-2">
        <SegLabel text="节点名" />
        <Switch
          aria-label="节点名带入口名"
          isSelected={entryNames}
          size="sm"
          onValueChange={setEntryNames}
        />
        <button
          className="text-[13px]"
          type="button"
          onClick={() => setEntryNames(!entryNames)}
        >
          节点名带入口名
        </button>
      </div>
      <p className="text-xs text-default-400">
        关掉后节点名字固定：换入口、更新订阅名字都不变，客户端（如
        NekoBox）里按名字写的分流规则不用改
      </p>
    </div>
  );
  const settings = (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
      <Seg
        label="客户端"
        options={FORMATS}
        value={format}
        onChange={setFormat}
      />
      {entryControl}
      {namesRow}
    </div>
  );
  const hint = (
    <p className="text-xs text-default-400">
      客户端不支持的协议会自动跳过（例如 sing-box 没有
      Snell），不会让整条订阅报错。
    </p>
  );

  if (isH5) {
    return (
      <>
        <Modal isOpen size="full" onOpenChange={(o) => !o && onClose()}>
          <ModalContent className="flex flex-col gap-0 overflow-hidden p-0">
            {/* Plan 364: one scroller for the whole editor — the settings
                scroll away, the tab bar sticks, the list gets the screen. */}
            <div
              ref={scrollRef}
              className="relative min-h-0 flex-1 overflow-y-auto overscroll-contain"
              data-sub-editor-scroll=""
            >
              <div className="flex items-center gap-1 px-3 pb-2 pt-3">
                <button
                  aria-label="返回"
                  className="p-1"
                  type="button"
                  onClick={onClose}
                >
                  <ChevronLeft size={20} />
                </button>
                <span className="truncate text-base font-semibold">
                  {sub ? `编辑「${sub.name}」` : "新建订阅"}
                </span>
              </div>
              <div className="space-y-2 px-3 pb-2">
                <Input
                  aria-label="名称"
                  placeholder="名称（客户端里显示为订阅名）"
                  size="sm"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
                <div className="space-y-1.5">
                  <Seg
                    stacked
                    label="客户端"
                    options={FORMATS}
                    value={format}
                    onChange={setFormat}
                  />
                  {linksHint}
                  {entryControl}
                  {namesRow}
                </div>
              </div>
              <div ref={tabsAnchorRef} aria-hidden="true" />
              <div
                className="sticky top-0 z-20 flex h-12 items-center bg-content1 px-3"
                data-sub-editor-tabs=""
              >
                <div className="flex w-full rounded-xl bg-slate-500/10 p-0.5 dark:bg-slate-400/15">
                  {(
                    [
                      ["pool", `可选 ${poolTotal}`],
                      ["selected", `已选 ${nodeTotal}/${maxNodes}`],
                      ...(routingOn
                        ? ([["routing", `分流 ${routing.length}`]] as const)
                        : []),
                    ] as const
                  ).map(([k, text]) => (
                    <button
                      key={k}
                      className={`flex-1 rounded-lg py-1.5 text-sm ${
                        tab === k
                          ? "bg-white font-semibold shadow-sm dark:bg-slate-700"
                          : "text-default-600"
                      }`}
                      data-editor-tab={k}
                      type="button"
                      onClick={() => {
                        setTab(k);
                        setTabJump((n) => n + 1);
                      }}
                    >
                      {text}
                    </button>
                  ))}
                </div>
              </div>
              <div className="px-3 pb-3 pt-1">
                {loadError ? (
                  <p className="text-sm text-danger">{loadError}</p>
                ) : tab === "pool" ? (
                  poolColumn
                ) : tab === "routing" ? (
                  <>
                    {routingNote}
                    {routingPanel}
                  </>
                ) : (
                  selectedColumn
                )}
              </div>
            </div>
            <div className="flex shrink-0 gap-2 border-t border-divider bg-content1 px-3 py-2.5">
              <Button
                className="flex-1"
                color="danger"
                variant="flat"
                onPress={onClose}
              >
                取消
              </Button>
              <Button
                className="flex-[2]"
                color="success"
                isDisabled={!pool}
                isLoading={saving}
                onPress={save}
              >
                保存（{nodeTotal}）
              </Button>
            </div>
          </ModalContent>
        </Modal>
        {addExternal}
      </>
    );
  }

  return (
    <>
      <Modal
        isOpen
        scrollBehavior="inside"
        size="4xl"
        onOpenChange={(o) => !o && onClose()}
      >
        <ModalContent>
          <ModalHeader>{sub ? "编辑订阅" : "新建订阅"}</ModalHeader>
          <ModalBody>
            <div className="flex flex-wrap items-center gap-3">
              <Input
                aria-label="名称"
                className="w-72"
                placeholder="订阅名称，例如：日常"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
              <span className="text-xs text-default-500">
                名称只给自己看，客户端里显示为订阅名
              </span>
            </div>
            {routingOn && (
              <div className="flex gap-1 border-b border-divider">
                {(
                  [
                    ["nodes", "节点", nodeTotal],
                    ["routing", "分流", routing.length],
                  ] as const
                ).map(([k, text, n]) => (
                  <button
                    key={k}
                    className={`-mb-px flex items-center gap-1.5 border-b-2 px-3 pb-2 text-sm ${
                      view === k
                        ? "border-primary font-semibold text-foreground"
                        : "border-transparent text-default-500"
                    }`}
                    data-editor-view={k}
                    type="button"
                    onClick={() => setView(k)}
                  >
                    {text}
                    <Pill tone={k === "routing" ? "cyan" : "slate"}>{n}</Pill>
                  </button>
                ))}
              </div>
            )}
            {loadError ? (
              <p className="text-sm text-danger">{loadError}</p>
            ) : view === "routing" && routingOn ? (
              <div className="min-h-[420px]">
                {routingNote}
                {routingPanel}
              </div>
            ) : (
              <div className="grid grid-cols-2 gap-4">
                {poolColumn}
                {selectedColumn}
              </div>
            )}
          </ModalBody>
          <ModalFooter className="items-center justify-between">
            <div className="space-y-1">
              {settings}
              {linksHint}
              {hint}
            </div>
            <div className="flex gap-2">
              <Button color="danger" variant="flat" onPress={onClose}>
                取消
              </Button>
              <Button
                color="success"
                isDisabled={!pool}
                isLoading={saving}
                onPress={save}
              >
                保存
              </Button>
            </div>
          </ModalFooter>
        </ModalContent>
      </Modal>
      {addExternal}
    </>
  );
}
