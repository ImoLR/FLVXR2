import { useLocation } from "react-router-dom";
import { RuleLandingTarget, LandingTargetValue } from "@/pages/landing/rule-target";
import { ForwardLineBadges } from "@/pages/landing/chain-links";
import { ForwardLinkAction, forwardLinkKind } from "@/pages/forward/link-actions";
import {
  RULE_BEST_OFF_CHANGED,
  RuleBestOffBadge,
  RuleBestPickLine,
  normalizeRuleBestOff,
  normalizeRuleBestPick,
  type RuleBestOff,
  type RuleBestPick,
} from "@/pages/forward/best-pick";
import { RuleWarmPoolLine } from "@/pages/forward/warm-line";
import { PhoneLocalForwardCard } from "@/pages/phone-local/forward-card";
import {
  normalizeWarmPoolState,
  type WarmPoolState,
} from "@/pages/tunnel/warm-pool-tag";
import {
  ChainStatus,
  ForwardChainInfo,
  ForwardExternalInfo,
  createChainForward,
  newSubmitKey,
  updateChainForward,
  waitChainOperation,
} from "@/api/line-chain";
import type {
  ForwardApiItem,
  ForwardClientIPsApiData,
  PathTunnelApiItem,
  PathTunnelDetailApiItem,
  TunnelLatencyApiItem,
} from "@/api/types";

import {
  useState,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useCallback,
} from "react";
import toast from "react-hot-toast";
import {
  DndContext,
  pointerWithin,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  useSensor,
  useSensors,
  DragEndEvent,
} from "@dnd-kit/core";
import {
  arrayMove,
  SortableContext,
  sortableKeyboardCoordinates,
  rectSortingStrategy,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";

import { AnimatedPage } from "@/components/animated-page";
import { SearchBar } from "@/components/search-bar";
import { Card, CardBody, CardHeader } from "@/shadcn-bridge/heroui/card";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import { Input } from "@/shadcn-bridge/heroui/input";
import { Textarea } from "@/shadcn-bridge/heroui/input";
import { Select, SelectItem, SelectSection } from "@/shadcn-bridge/heroui/select";
import { DatePicker } from "@/shadcn-bridge/heroui/date-picker";
import { DatePresets } from "@/shadcn-bridge/heroui/date-presets";
import { useLocalStorageState } from "@/hooks/use-local-storage-state";
import {
  Table,
  TableBody,
  TableCell,
  TableColumn,
  TableHeader,
  TableRow,
} from "@/shadcn-bridge/heroui/table";
import {
  Modal,
  ModalContent,
  ModalHeader,
  ModalBody,
  ModalFooter,
} from "@/shadcn-bridge/heroui/modal";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { Switch } from "@/shadcn-bridge/heroui/switch";
import { Alert } from "@/shadcn-bridge/heroui/alert";
import { Progress } from "@/shadcn-bridge/heroui/progress";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import {
  createForward,
  getForwardList,
	getForwardClientIPs,
  getPeerShareList,
  getPeerRemoteUsageList,
  updateForward,
  deleteForward,
  forceDeleteForward,
  userTunnel,
  getUserTunnelLatency,
  getNodeList,
  pauseForwardService,
  resumeForwardService,
  diagnoseForward,
  updateForwardOrder,
  getConfigByName,
  updateConfig,
  batchResetForward,
  getForwardTrafficResetLogs,
  deleteForwardTrafficResetLog,
  getPathTunnelDetail,
  getPathTunnelList,
  reenableAllRuleBest,
} from "@/api";
import {
  type ForwardAddressItem,
  formatInAddress,
  formatRemoteAddress,
  hasMultipleAddresses,
  resolveForwardAddressAction,
} from "@/pages/forward/address";
import {
  buildForwardDiagnosisFallbackResult,
  getForwardDiagnosisQualityDisplay,
  type ForwardDiagnosisResult,
} from "@/pages/forward/diagnosis";
import { diagnoseForwardStream } from "@/api/diagnosis-stream";
import {
  executeForwardBatchChangeTunnel,
  executeForwardBatchDelete,
  executeForwardBatchRedeploy,
  executeForwardBatchToggleService,
} from "@/pages/forward/batch-actions";
import {
  convertNyItemToForwardInput,
  parseNyFormatData,
} from "@/pages/forward/import-format";
import { buildForwardOrder, FORWARD_ORDER_KEY } from "@/pages/forward/order";
import { PageLoadingState } from "@/components/page-state";
import { FlowStrip } from "@/components/flow-strip";
import { HelpTip, TipLabel, TipLines } from "@/components/help-tip";
import { usePullToRefresh } from "@/hooks/usePullToRefresh";
import {
  TreeGroupChevron,
  TreeGroupFooter,
  TreeGroupHeader,
  treeGroupHeaderClass,
  treeGroupWrapperClass,
} from "@/components/tree-group";
import {
  buildPendingGroupScroll,
  settleGroupScroll,
  type PendingGroupScroll,
} from "@/utils/group-accordion";
import { useMobileBreakpoint } from "@/hooks/useMobileBreakpoint";
import { saveOrder } from "@/utils/order-storage";
import { JwtUtil } from "@/utils/jwt";
import {
  EntryKeptTag,
  EntryNameTags,
  EntryNotices,
  hasReadyingEntry,
  type EntryNotice,
} from "@/pages/forward/entry-name-tags";
import { type EntryLabel, EntryLabelLine } from "@/components/entry-label";
import { canonicalIp, parseExtraIPs } from "@/utils/node-ips";
import { timestampToCalendarDate, calendarDateToTimestamp } from "@/utils/date";
import { MULTI_REGION, compareRegions, exitRegionKey, exitRegionLabel, regionLabel } from "@/utils/region";

export interface Forward {
  landingNodeId?: number;
  id: number;
  name: string;
  tunnelId: number;
  tunnelName: string;
  tunnelTrafficRatio?: number;
  inIp: string;
  // Plan 303 round 2: host → tag of the owner's 专属域名 in inIp.
  entryNameTags?: Record<string, string>;
  // Plan 303 round 3: entries withheld from inIp (no address yet) and why.
  entryNotices?: EntryNotice[];
  // Plan 305 (admins only): entry nodes this forward keeps its old address on.
  entryKeptNodes?: number[];
  // Plan 321: host → 电信 / 联通 / IPv6 tag of the entry addresses in inIp.
  entryLabels?: Record<string, EntryLabel>;
  inPort: number;
  remoteAddr: string;
  interfaceName?: string;
  strategy: string;
  status: number;
  inFlow: number;
  outFlow: number;
  serviceRunning: boolean;
  federationShareFlow?: number;
  createdTime: string;
  userName?: string;
  userRemark?: string;
  userId?: number;
  inx?: number;
  speedId?: number | null;
  maxConnections?: number;
  maxClientIps?: number;
  currentConnections?: number;
  trafficLimit?: number;
  expiryTime?: number | null;
  speedLimitEnabled?: boolean;
  speedLimit?: number;
  /** plan 168 (admin): entry nodes that still limit this rule the old way (gost / nftables). */
  inSpeed?: number; // 新增：实时上行速度 (bytes/s)
  outSpeed?: number; // 新增：实时下行速度 (bytes/s)
  mode?: "gost" | "nftables" | "wg_path";
  wgPathId?: number;
  wgRuleType?: "port" | "cidr" | "local";
  sourceCidr?: string;
  targetCidr?: string;
  snatEnabled?: boolean;
  pathName?: string;
  cnBlocked?: boolean;
  cnBlockedReason?: string;
  chain?: ForwardChainInfo;
  /** Plan 284: target = one of the owner's 外部节点 (plain port forward). */
  externalNode?: ForwardExternalInfo;
  lineMachine?: boolean;
  lineNonCompliant?: boolean;
  // Plan 164: admin view only — an admin confirmed the hand-typed target.
  lineComplianceAck?: boolean;
  // Plan 152: set when the rule opens only on some entries of its tunnel.
  entryKey?: string;
  entryLabel?: string;
  // Plan 180: the 最优 pick line (rules on tunnels with a 最优 layer).
  bestPick?: RuleBestPick | null;
  // Plan 180 r2: admin view only — 「规则最优」 was turned off automatically.
  ruleBestOff?: RuleBestOff | null;
  // Plan 249: the 预热 tag (users: only a green one of their own rule).
  warmPoolState?: WarmPoolState | null;
}
interface Tunnel {
  lineMachine?: boolean;
  // Plan 224: what the entry protocol filter blocks ("tls" / "http").
  blockedFeatures?: string[];
  // Plan 434: landing protocol → why an entry node's gateway swallows it.
  gatewayBlocked?: Record<string, string>;
  // Plan 284: every filter kind it blocks (「我的外部节点」 picker).
  blockedFilters?: string[];
  chainAvailable?: boolean;
  chainUnavailableReason?: string;
  // Plan 250: the AnyTLS choice of 「我自己的节点」 (older exit agents: off).
  chainAnyTLSAvailable?: boolean;
  chainAnyTLSUnavailableReason?: string;
  entryGroups?: Array<{ key: string; label: string; region: string; name?: string }>;
  exitRegions?: string[];
  groups?: TunnelLineGroup[];
  id: number;
  name: string;
  type?: number;
  inIp?: string;
  inNodeId?: Array<{ nodeId: number }>;
  inNodePortSta?: number;
  inNodePortEnd?: number;
  portRangeMin?: number;
  portRangeMax?: number;
  remark?: string;
  trafficRatio?: number;
}

function getConnectionColorClass(count: number, badge = false): string {
  const [text, background] = count > 500
    ? ["text-danger-600 dark:text-danger-400", "bg-danger-500/10"]
    : count >= 300
      ? ["text-warning-600 dark:text-warning-400", "bg-warning-500/10"]
      : ["text-success-600 dark:text-success-400", "bg-success-500/10"];

  return badge ? `${text} ${background}` : text;
}

interface TunnelPickerSection {
  key: string;
  label: string;
  entryLabel: string;
  region: string;
  // name: the tunnel name rendered for this option's entry (plan 152).
  options: Array<{ key: string; tunnel: Tunnel; entryKey: string; entryLabel: string; name: string }>;
}

function buildTunnelPickerSections(tunnels: Tunnel[]): TunnelPickerSection[] {
  const sections = new Map<string, TunnelPickerSection>();

  tunnels.forEach((tunnel) => {
    const entries = tunnel.entryGroups?.length
      ? tunnel.entryGroups
      : [{ key: "default", label: "默认入口", region: "" }];
    const seenEntries = new Set<string>();

    entries.forEach((entry) => {
      if (seenEntries.has(entry.key)) return;
      seenEntries.add(entry.key);
      const region = exitRegionKey(tunnel.exitRegions);
      const key = JSON.stringify([entry.key, region]);
      const section = sections.get(key) || {
        key,
        label: `${entry.label} → ${regionLabel(region)}`,
        entryLabel: entry.label,
        region,
        options: [],
      };

      section.options.push({ key: JSON.stringify([tunnel.id, entry.key]), tunnel, entryKey: entry.key, entryLabel: entry.label, name: ("name" in entry && entry.name) || tunnel.name });
      sections.set(key, section);
    });
  });

  return Array.from(sections.values()).sort((a, b) =>
    a.entryLabel.localeCompare(b.entryLabel, "zh-CN") || compareRegions(a.region, b.region) || a.key.localeCompare(b.key),
  );
}

function tunnelPickerKey(sections: TunnelPickerSection[], id: number | null, preferred: string): string[] {
  const options = sections.flatMap((section) => section.options);
  const option = options.find((item) => item.key === preferred && item.tunnel.id === id)
    || options.find((item) => item.tunnel.id === id);

  return option ? [option.key] : [];
}

// 线路分组 (plan 144): the permission tunnel groups covering each picker option
// (tunnel, entry key); entryKeys [] = every entry. Uncovered options → 其他.
interface TunnelLineGroup {
  id: number;
  name: string;
  color?: string;
  inx?: number;
  entryKeys?: string[];
}

interface TunnelGroupPill {
  key: string;
  label: string;
  color: string;
  sections: TunnelPickerSection[];
  optionKeys: Set<string>;
  tunnelIds: Set<number>;
}

const TUNNEL_GROUP_OTHER = "other";

function buildTunnelGroupPills(tunnels: Tunnel[]): TunnelGroupPill[] {
  const groups = new Map<string, { id: number; label: string; color: string; inx: number; tunnels: Tunnel[] }>();
  const other: Tunnel[] = [];
  const add = (key: string, group: TunnelLineGroup | null, tunnel: Tunnel) => {
    if (!group) {
      other.push(tunnel);

      return;
    }
    const entry = groups.get(key) || { id: group.id, label: group.name, color: group.color || "", inx: group.inx ?? 0, tunnels: [] };

    entry.tunnels.push(tunnel);
    groups.set(key, entry);
  };

  tunnels.forEach((tunnel) => {
    const entries = tunnel.entryGroups?.length ? tunnel.entryGroups : null;
    const lineGroups = tunnel.groups || [];
    const covers = (group: TunnelLineGroup, entryKey: string) => !group.entryKeys?.length || group.entryKeys.includes(entryKey);

    if (!entries) {
      // Single 默认入口 option.
      lineGroups.forEach((group) => add(`g${group.id}`, group, tunnel));
      if (!lineGroups.length) add(TUNNEL_GROUP_OTHER, null, tunnel);

      return;
    }
    lineGroups.forEach((group) => {
      const covered = entries.filter((entry) => covers(group, entry.key));

      if (covered.length) add(`g${group.id}`, group, { ...tunnel, entryGroups: covered });
    });
    const uncovered = entries.filter((entry) => !lineGroups.some((group) => covers(group, entry.key)));

    if (uncovered.length) add(TUNNEL_GROUP_OTHER, null, { ...tunnel, entryGroups: uncovered });
  });

  const pill = (key: string, label: string, color: string, list: Tunnel[]): TunnelGroupPill => {
    const sections = buildTunnelPickerSections(list);
    const options = sections.flatMap((section) => section.options);

    return {
      key,
      label,
      color,
      sections,
      optionKeys: new Set(options.map((option) => option.key)),
      tunnelIds: new Set(options.map((option) => option.tunnel.id)),
    };
  };
  const pills = Array.from(groups.entries())
    .sort(([, a], [, b]) => a.inx - b.inx || a.id - b.id)
    .map(([key, group]) => pill(key, group.label, group.color, group.tunnels));

  if (other.length) pills.push(pill(TUNNEL_GROUP_OTHER, "其他", "", other));

  return pills;
}

const tunnelGroupStorageKey = (userId: number | string | null) => `forward-tunnel-group:${userId ?? "anon"}`;

// Plan 152 part C: an option stands for one entry, so it shows only that
// entry's path latency (matched by the viewer's entry key). Older payloads
// without keys keep showing every entry.
type OptionLatencyEntries = TunnelLatencyApiItem["entries"];
function optionLatency(entries: OptionLatencyEntries | undefined, entryKey: string): OptionLatencyEntries | undefined {
  if (!entries?.length || !entries.some((entry) => entry.entryKey)) return entries;

  return entries.filter((entry) => entry.entryKey === entryKey);
}

interface Node {
  id: number;
  name?: string;
  serverIp?: string;
  serverIpV4?: string;
  serverIpV6?: string;
  extraIPs?: string;
}
interface ForwardForm extends LandingTargetValue {
  id?: number;
  userId?: number;
  name: string;
  tunnelId: number | null;
  inPort: number | null;
  inIp: string;
  remoteAddr: string;
  interfaceName?: string;
  strategy: string;
  speedId: number | null;
  maxConnections: number;
  maxClientIps: number;
  trafficLimit: number;
  expiryTime: number | null;
  speedLimitEnabled: boolean;
  speedLimit: number;
  mode: "gost" | "nftables" | "wg_path";
  wgPathId: number | null;
  wgRuleType: "port" | "cidr" | "local";
  sourceCidr: string;
  targetCidr: string;
  snatEnabled: boolean;
  // Plan 164: 「已确认合规」 tick (admin, edit of a hand-typed 线路机 rule).
  lineComplianceAck?: boolean;
}
interface ForwardUserGroup {
  userId: number;
  userName: string;
  tunnels: ForwardTunnelGroup[];
}
interface ForwardTunnelGroup {
  tunnelKey: string;
  tunnelName: string;
  tunnelTrafficRatio?: number;
  items: Forward[];
}
interface BatchProgressState {
  active: boolean;
  label: string;
  percent: number;
}
type ForwardGroupOrderMap = Record<string, string[]>;
// Plan 164 / 180 r2: header chips that jump through flagged rules.
type JumpKind = "line" | "ruleBest";
// Plan 163: stores EXPANDED tunnel groups only (missing key = collapsed).
type ForwardGroupExpandedMap = Record<string, boolean>;
type ForwardDisplayMode = "grouped" | "list" | "card";
const UNKNOWN_FORWARD_USER_NAME = "未知用户";
const UNCATEGORIZED_FORWARD_TUNNEL_NAME = "未分类";
// Plan 163: the layout is a per-user, per-browser choice that defaults to the
// tunnel-grouped layout. Versioned key so every existing user sees the new
// default once; the global `forward_compact_mode` config is no longer used.
const FORWARD_DISPLAY_MODE_LOCAL_STORAGE_PREFIX = "forward-display-mode:v2";
const FORWARD_LEGACY_VIEW_MODE_KEY = "forward-view-mode";
const FORWARD_POLL_INTERVAL_MS = 15000;
// Federation share usage changes slowly; fetched on page load, then at most
// every 5 minutes instead of on every list refresh (plan 136 F17).
const FEDERATION_SHARE_CACHE_MS = 5 * 60 * 1000;
const FORWARD_GROUP_ORDER_CONFIG_KEY = "forward_group_order_map";
// Plan 289: the open group is no longer remembered (component memory only);
// the old `forward_group_expanded_map` config / `forward-group-expanded:v2`
// keys are neither read nor written (local keys: utils/forget-group-open).
const FORWARD_GROUP_ORDER_LOCAL_STORAGE_PREFIX = "forward-group-order";
// Pre-163 "collapsed" map (missing = expanded); removed on first load.
const FORWARD_LEGACY_GROUP_COLLAPSED_LOCAL_STORAGE_PREFIX =
  "forward-group-collapsed";
const FORWARD_TUNNEL_GROUP_SORTABLE_PREFIX = "forward-tunnel-group";
const FORWARD_GROUPED_TABLE_MIN_WIDTH_CLASS = "min-w-[1370px]";
const FORWARD_GROUPED_TABLE_COLUMN_CLASS = {
  select: "w-14",
  drag: "w-14 pl-2",
  name: "w-[180px]",
  inAddr: "w-[160px]",
  inPort: "w-[80px]",
  targetAddr: "w-[120px]",
  targetPort: "w-[80px]",
  strategy: "w-[90px]",
  totalFlow: "w-[110px]",
  status: "w-[90px]",
  actions: "w-[160px] text-right pr-4",
} as const;
const normalizeForwardUserName = (userName?: string): string => {
  const normalized = (userName || UNKNOWN_FORWARD_USER_NAME).trim();

  return normalized || UNKNOWN_FORWARD_USER_NAME;
};
const compareForwardUserNameAsc = (a: string, b: string): number => {
  return a.localeCompare(b, "en", {
    sensitivity: "base",
    numeric: true,
  });
};
const normalizeForwardTunnelName = (tunnelName?: string): string => {
  const normalized = (tunnelName || "").trim();

  return normalized || UNCATEGORIZED_FORWARD_TUNNEL_NAME;
};
const buildForwardTunnelGroupKey = (tunnelName?: string): string => {
  const normalized = normalizeForwardTunnelName(tunnelName);

  if (normalized === UNCATEGORIZED_FORWARD_TUNNEL_NAME) {
    return "__uncategorized__";
  }

  return normalized.toLocaleLowerCase();
};
const compareForwardTunnelNameAsc = (a: string, b: string): number => {
  return a.localeCompare(b, "en", {
    sensitivity: "base",
    numeric: true,
  });
};
const compareForwardTunnelGroupKeyAsc = (a: string, b: string): number => {
  const aIsUncategorized = a === "__uncategorized__";
  const bIsUncategorized = b === "__uncategorized__";

  if (aIsUncategorized !== bIsUncategorized) {
    return aIsUncategorized ? 1 : -1;
  }

  return compareForwardTunnelNameAsc(a, b);
};
const normalizeTunnelTrafficRatio = (value: unknown): number => {
  if (typeof value === "number" && Number.isFinite(value) && value > 0) {
    return value;
  }
  if (typeof value === "string") {
    const parsed = Number(value);

    if (Number.isFinite(parsed) && parsed > 0) {
      return parsed;
    }
  }

  return 1;
};
const formatTunnelTrafficRatio = (value?: number): string => {
  const ratio = normalizeTunnelTrafficRatio(value);

  if (Number.isInteger(ratio)) {
    return `${ratio}x`;
  }

  return `${parseFloat(ratio.toFixed(2))}x`;
};
const buildForwardGroupOrderLocalKey = (tokenUserId: number): string => {
  return `${FORWARD_GROUP_ORDER_LOCAL_STORAGE_PREFIX}:u:${tokenUserId}`;
};
const buildForwardDisplayModeLocalKey = (tokenUserId: number | null): string => {
  return `${FORWARD_DISPLAY_MODE_LOCAL_STORAGE_PREFIX}:u:${tokenUserId ?? 0}`;
};
const readForwardDisplayMode = (tokenUserId: number | null): ForwardDisplayMode => {
  try {
    // One-time cleanup of the pre-163 keys: they must not pick the layout.
    localStorage.removeItem(FORWARD_LEGACY_VIEW_MODE_KEY);
    if (tokenUserId !== null) {
      localStorage.removeItem(
        `${FORWARD_LEGACY_GROUP_COLLAPSED_LOCAL_STORAGE_PREFIX}:u:${tokenUserId}`,
      );
    }
    const saved = localStorage.getItem(buildForwardDisplayModeLocalKey(tokenUserId));

    return saved === "list" || saved === "card" ? saved : "grouped";
  } catch {
    return "grouped";
  }
};
const parsePreferenceMap = <T,>(
  raw: string | null,
): Record<string, T> | null => {
  if (!raw) {
    return null;
  }
  try {
    const parsed = JSON.parse(raw);

    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
      return null;
    }

    return parsed as Record<string, T>;
  } catch {
    return null;
  }
};
const parseGroupOrderMap = (raw: string | null): ForwardGroupOrderMap => {
  const parsed = parsePreferenceMap<unknown>(raw);

  if (!parsed) {
    return {};
  }
  const result: ForwardGroupOrderMap = {};

  Object.entries(parsed).forEach(([userId, value]) => {
    if (!Array.isArray(value)) {
      return;
    }
    const keys = value
      .map((item) => (typeof item === "string" ? item.trim() : ""))
      .filter((item) => item !== "");

    if (keys.length > 0) {
      result[userId] = Array.from(new Set(keys));
    }
  });

  return result;
};
const sanitizeGroupOrderMap = (
  source: ForwardGroupOrderMap,
  availableTunnelKeysByUser: Map<number, Set<string>>,
): ForwardGroupOrderMap => {
  const sanitized: ForwardGroupOrderMap = {};

  availableTunnelKeysByUser.forEach((availableKeys, userId) => {
    if (availableKeys.size === 0) {
      return;
    }
    const orderFromSource = source[userId.toString()] || [];
    const used = new Set<string>();
    const merged: string[] = [];

    orderFromSource.forEach((key) => {
      if (!availableKeys.has(key) || used.has(key)) {
        return;
      }
      used.add(key);
      merged.push(key);
    });
    Array.from(availableKeys)
      .sort(compareForwardTunnelGroupKeyAsc)
      .forEach((key) => {
        if (!used.has(key)) {
          used.add(key);
          merged.push(key);
        }
      });
    if (merged.length > 0) {
      sanitized[userId.toString()] = merged;
    }
  });

  return sanitized;
};
// Applies a reorder of the visible groups to the stored order while keeping
// groups that are not on screen (paging / filters) where they were.
const mergeVisibleGroupOrder = (
  stored: string[],
  visibleOrder: string[],
): string[] => {
  const visible = new Set(visibleOrder);
  const queue = [...visibleOrder];
  const seen = new Set<string>();
  const result: string[] = [];

  stored.forEach((key) => {
    if (seen.has(key)) {
      return;
    }
    seen.add(key);
    if (!visible.has(key)) {
      result.push(key);

      return;
    }
    const next = queue.shift();

    if (next !== undefined) {
      result.push(next);
    }
  });

  return result.concat(queue);
};
const sanitizeGroupExpandedMap = (
  source: ForwardGroupExpandedMap,
  availableCollapseKeys: Set<string>,
): ForwardGroupExpandedMap => {
  const sanitized: ForwardGroupExpandedMap = {};

  availableCollapseKeys.forEach((key) => {
    if (source[key] === true) {
      sanitized[key] = true;
    }
  });

  return sanitized;
};
const buildTunnelGroupCollapseKey = (
  userId: number,
  tunnelKey: string,
): string => {
  return `${userId}:${tunnelKey}`;
};
const buildTunnelGroupSortableId = (
  userId: number,
  tunnelKey: string,
): string => {
  return `${FORWARD_TUNNEL_GROUP_SORTABLE_PREFIX}:${userId}:${tunnelKey}`;
};
const parseTunnelGroupSortableId = (
  value: unknown,
): { userId: number; tunnelKey: string } | null => {
  if (typeof value !== "string") {
    return null;
  }
  if (!value.startsWith(`${FORWARD_TUNNEL_GROUP_SORTABLE_PREFIX}:`)) {
    return null;
  }
  const parts = value.split(":");

  if (parts.length < 3) {
    return null;
  }
  const userId = Number(parts[1]);
  const tunnelKey = parts.slice(2).join(":").trim();

  if (!Number.isFinite(userId) || tunnelKey === "") {
    return null;
  }

  return { userId, tunnelKey };
};
const buildAvailableGroupData = (
  forwards: Forward[],
): {
  availableTunnelKeysByUser: Map<number, Set<string>>;
  availableCollapseKeys: Set<string>;
} => {
  const availableTunnelKeysByUser = new Map<number, Set<string>>();
  const availableCollapseKeys = new Set<string>();

  forwards.forEach((forward) => {
    const userId = forward.userId ?? 0;
    const tunnelKey = buildForwardTunnelGroupKey(forward.tunnelName);
    let set = availableTunnelKeysByUser.get(userId);

    if (!set) {
      set = new Set<string>();
      availableTunnelKeysByUser.set(userId, set);
    }
    set.add(tunnelKey);
    availableCollapseKeys.add(buildTunnelGroupCollapseKey(userId, tunnelKey));
  });

  return { availableTunnelKeysByUser, availableCollapseKeys };
};
const normalizeForwardItems = (items: Forward[]): Forward[] => {
  return items.map((forward) => ({
    ...forward,
    serviceRunning: forward.status === 1,
  }));
};
const mapForwardApiItems = (items: ForwardApiItem[]): Forward[] => {
  return (items || []).map((forward) => ({
    id: forward.id,
    name: forward.name,
    tunnelId: forward.tunnelId ?? 0,
    tunnelName:
      (forward as any).mode === "wg_path"
        ? ((forward as any).pathName || "WG 隧道")
        : forward.tunnelName || "",
    tunnelTrafficRatio: normalizeTunnelTrafficRatio(forward.tunnelTrafficRatio),
    inIp: forward.inIp || "",
    // Plan 303 round 2: tags of the owner's 专属域名 in inIp.
    entryNameTags:
      ((forward as any).entryNameTags as Record<string, string> | undefined) ||
      undefined,
    entryNotices:
      ((forward as any).entryNotices as EntryNotice[] | undefined) || undefined,
    entryKeptNodes:
      ((forward as any).entryKeptNodes as number[] | undefined) || undefined,
    // Plan 321: 电信 / 联通 / IPv6 of the entry addresses in inIp.
    entryLabels:
      ((forward as any).entryLabels as
        | Record<string, EntryLabel>
        | undefined) || undefined,
    inPort: forward.inPort ?? 0,
    // A chain rule (plan 108) shows the user's own node as its target; the
    // rule's real 127.0.0.1 target is internal.
    remoteAddr: (forward as any).chain
      ? formatChainTarget((forward as any).chain as ForwardChainInfo)
      : forward.remoteAddr || "",
    chain: (forward as any).chain as ForwardChainInfo | undefined,
    // Plan 284: the target is one of the owner's 外部节点 (normal tunnels).
    externalNode: (forward as any).chain
      ? undefined
      : ((forward as any).externalNode as ForwardExternalInfo | undefined),
    bestPick: normalizeRuleBestPick((forward as any).bestPick),
    ruleBestOff: normalizeRuleBestOff((forward as any).ruleBestOff),
    warmPoolState: normalizeWarmPoolState((forward as any).warmPoolState),
    lineMachine: (forward as any).lineMachine === true,
    lineNonCompliant: (forward as any).lineNonCompliant === true,
    lineComplianceAck: (forward as any).lineComplianceAck === true,
    landingNodeId: Number(forward.landingNodeId || 0) || undefined,
    strategy: typeof forward.strategy === "string" ? forward.strategy : "fifo",
    status: typeof forward.status === "number" ? forward.status : 0,
    inFlow: forward.inFlow ?? 0,
    outFlow: forward.outFlow ?? 0,
    createdTime:
      typeof forward.createdTime === "string" ? forward.createdTime : "",
    userName:
      typeof forward.userName === "string" ? forward.userName : undefined,
    userRemark:
      typeof (forward as any).userRemark === "string"
        ? (forward as any).userRemark
        : undefined,
    userId: typeof forward.userId === "number" ? forward.userId : undefined,
    inx: typeof forward.inx === "number" ? forward.inx : undefined,
    speedId:
      typeof forward.speedId === "number" || forward.speedId === null
        ? forward.speedId
        : undefined,
    serviceRunning: forward.status === 1,
    maxConnections: forward.maxConnections ?? 0,
    maxClientIps: forward.maxClientIps ?? 0,
    currentConnections: forward.currentConnections ?? 0,
    trafficLimit: forward.trafficLimit ?? 0,
    expiryTime: forward.expiryTime ?? null,
    speedLimitEnabled: forward.speedLimitEnabled ?? false,
    speedLimit: forward.speedLimit ?? 0,
    inSpeed: (forward as any).inSpeed ?? 0,
    outSpeed: (forward as any).outSpeed ?? 0,
    mode: (forward as any).mode || "gost",
    wgPathId: Number((forward as any).wgPathId || 0) || undefined,
    wgRuleType: (forward as any).wgRuleType || "port",
    sourceCidr: (forward as any).sourceCidr || "",
    targetCidr: (forward as any).targetCidr || "",
    snatEnabled: (forward as any).snatEnabled ?? true,
    pathName: (forward as any).pathName || "",
    cnBlocked: forward.cnBlocked === true,
    cnBlockedReason:
      typeof forward.cnBlockedReason === "string"
        ? forward.cnBlockedReason
        : "",
    // Plan 152: present only for rules bound to some entries.
    entryKey: typeof (forward as any).entryKey === "string" ? (forward as any).entryKey : undefined,
    entryLabel: typeof (forward as any).entryLabel === "string" ? (forward as any).entryLabel : undefined,
  }));
};

const formatChainTarget = (chain: ForwardChainInfo) =>
  chain.upstreamHost.includes(":")
    ? `[${chain.upstreamHost}]:${chain.upstreamPort}`
    : `${chain.upstreamHost}:${chain.upstreamPort}`;

const ForwardCNBlockedWarning = ({ forward }: { forward: Forward }) => {
  if (!forward.cnBlocked) return null;

  return (
    <div
      className="mt-1 whitespace-normal text-xs font-medium leading-snug text-warning-600 dark:text-warning-400"
      title={forward.cnBlockedReason || undefined}
    >
      ⚠ 该转发的落地地址位于中国大陆，已被暂停，请更改落地地址
    </div>
  );
};
// Plan 164: helper text under the 「已确认合规」 tick in the rule dialog.
const LINE_ACK_HELP =
  "目标是手填地址，面板无法判断协议；勾选表示管理员已确认它是 VLESS Reality Vision。只有管理员能看到；目标或隧道改了会自动取消。";
// Plan 341: the one line that stays visible; the full text sits behind the ⓘ.
const LINE_ACK_SHORT = "确认手填目标是 VLESS Reality Vision；改目标或隧道会自动取消";
// Plan 164: a rule reached from 「线路机不合规 N 条」 flashes for about 2 s —
// cell background (table rows) or an outline ring (cards), so nothing moves.
const flashForwardElement = (el: HTMLElement) => {
  if (typeof el.animate !== "function") return;
  const timing: KeyframeAnimationOptions = {
    duration: 2000,
    easing: "ease-out",
  };

  if (el.tagName === "TR") {
    const tint = "rgba(245, 165, 36, 0.3)";

    Array.from(el.children).forEach((cell) =>
      (cell as HTMLElement).animate(
        [
          { backgroundColor: tint },
          { backgroundColor: tint, offset: 0.55 },
          { backgroundColor: "rgba(245, 165, 36, 0)" },
        ],
        timing,
      ),
    );

    return;
  }
  // Cards: an outline ring (the card's own box-shadow is !important).
  const card = (el.firstElementChild as HTMLElement | null) ?? el;
  const ring = {
    outlineStyle: "solid",
    outlineWidth: "3px",
    outlineOffset: "2px",
  };

  card.animate(
    [
      { ...ring, outlineColor: "rgba(245, 165, 36, 0.95)" },
      { ...ring, outlineColor: "rgba(245, 165, 36, 0.95)", offset: 0.55 },
      { ...ring, outlineColor: "rgba(245, 165, 36, 0)" },
    ],
    timing,
  );
};
// Scrolls a rule row/card into the middle of the screen once it is rendered.
const revealForwardElement = (forwardId: number) => {
  let tries = 0;
  const find = () => {
    const el = document.querySelector<HTMLElement>(
      `[data-forward-id="${forwardId}"]`,
    );

    if (!el) {
      tries += 1;
      if (tries < 15) window.setTimeout(find, 100);

      return;
    }
    const reduceMotion = window.matchMedia?.(
      "(prefers-reduced-motion: reduce)",
    ).matches;

    el.scrollIntoView({
      behavior: reduceMotion ? "auto" : "smooth",
      block: "center",
    });
    flashForwardElement(el);
  };

  window.setTimeout(find, 60);
};
const SortableTunnelGroupContainer = ({
  groupKey,
  groupUserId,
  tunnel,
  collapsed,
  onToggleCollapsed,
  wrapperClassName,
  headerClassName,
  titleClassName,
  countClassName,
  bodyClassName,
  children,
}: {
  groupKey: string;
  groupUserId: number;
  tunnel: ForwardTunnelGroup;
  collapsed: boolean;
  onToggleCollapsed: () => void;
  wrapperClassName: string;
  headerClassName: string;
  titleClassName: string;
  countClassName: string;
  bodyClassName: string;
  children: React.ReactNode;
}) => {
  const sortableId = buildTunnelGroupSortableId(groupUserId, tunnel.tunnelKey);
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: sortableId });
  const style: React.CSSProperties = {
    transform: transform
      ? CSS.Transform.toString({
          ...transform,
          x: Math.round(transform.x),
          y: Math.round(transform.y),
        })
      : undefined,
    transition: isDragging ? undefined : transition || undefined,
    opacity: isDragging ? 0.55 : 1,
    willChange: isDragging ? "transform" : undefined,
    zIndex: isDragging ? 1 : undefined,
  };
  // Plan 163: groups start collapsed, so the header carries the rule count and
  // a paused / abnormal hint (from the list already loaded, no extra request).
  let pausedCount = 0;
  let abnormalCount = 0;
  let nonCompliantCount = 0;

  tunnel.items.forEach((item) => {
    if (item.status === 0) pausedCount++;
    else if (item.status === -1) abnormalCount++;
    // Plan 164: 线路机 rules the panel flags (acknowledged ones are not).
    if (item.lineNonCompliant) nonCompliantCount++;
  });
  const statusHints = (
    <>
      {pausedCount > 0 && (
        <span className="whitespace-nowrap rounded bg-warning-500/10 px-1.5 py-0.5 text-[10px] font-medium text-warning-600 dark:text-warning-400">
          {pausedCount} 条已暂停
        </span>
      )}
      {abnormalCount > 0 && (
        <span className="whitespace-nowrap rounded bg-danger-500/10 px-1.5 py-0.5 text-[10px] font-medium text-danger-600 dark:text-danger-400">
          {abnormalCount} 条异常
        </span>
      )}
      {nonCompliantCount > 0 && (
        <span className="whitespace-nowrap rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-400/15 dark:text-amber-300">
          {nonCompliantCount} 条不合规
        </span>
      )}
    </>
  );

  return (
    <div
      ref={setNodeRef}
      className={wrapperClassName}
      data-group-key={groupKey}
      style={style}
    >
      <TreeGroupHeader
        className={headerClassName}
        collapsed={collapsed}
        onToggle={onToggleCollapsed}
      >
        <div className="flex items-center gap-2 min-w-0">
          <TreeGroupChevron collapsed={collapsed} />
          {/* Plan 163: phones put the ratio + hints under the name so long
              tunnel names keep the full width. */}
          <div className="flex min-w-0 flex-col gap-1 md:flex-row md:items-center md:gap-2">
            <span className={titleClassName}>{tunnel.tunnelName}</span>
            <div className="flex flex-wrap items-center gap-1.5">
              {/* 隧道倍率标识 - 统一 10px 字体 */}
              <span className="shrink-0 whitespace-nowrap rounded bg-default-100 px-1.5 py-0.5 text-[10px] font-normal text-default-500 md:mr-1.5">
                {formatTunnelTrafficRatio(tunnel.tunnelTrafficRatio)}
              </span>
              <span className="contents md:hidden">{statusHints}</span>
            </div>
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          <span className="contents max-md:hidden">{statusHints}</span>
          <span className={countClassName}>{tunnel.items.length} 条</span>
          <div
            className="cursor-grab active:cursor-grabbing p-1 text-default-400 flex-shrink-0 hover:text-default-600 transition-colors"
            title="拖拽分组排序"
            {...attributes}
            {...listeners}
            onClick={(e) => e.stopPropagation()}
            onPointerDown={(e) => e.stopPropagation()}
          >
            <svg
              aria-hidden="true"
              className="w-4 h-4"
              fill="currentColor"
              viewBox="0 0 20 20"
            >
              <path d="M7 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 2zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 14zm6-8a2 2 0 1 1-.001-4.001A2 2 0 0 1 13 6zm0 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 14z" />
            </svg>
          </div>
        </div>
      </TreeGroupHeader>
      {!collapsed && <div className={bodyClassName}>{children}</div>}
      {/* Plan 173: a clear end of the open group; closes it like the header. */}
      {!collapsed && (
        <TreeGroupFooter
          name={tunnel.tunnelName}
          onToggle={onToggleCollapsed}
        />
      )}
    </div>
  );
};
// 可拖拽的规则卡片组件
const SortableForwardCard = ({ forward, renderCard }: any) => {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: forward.id });
  const style: React.CSSProperties = {
    transform: transform
      ? CSS.Transform.toString({
          ...transform,
          x: Math.round(transform.x),
          y: Math.round(transform.y),
        })
      : undefined,
    transition: isDragging ? undefined : transition || undefined,
    opacity: isDragging ? 0.5 : 1,
    willChange: isDragging ? "transform" : undefined,
  };

  return (
    <div
      ref={setNodeRef}
      className="h-full"
      data-forward-id={forward.id}
      style={style}
      {...attributes}
    >
      {renderCard(forward, listeners)}
    </div>
  );
};
// 可拖拽的表格行组件
const SortableTableRow = ({
  copyToClipboard,
  forward,
  selectedIds,
  toggleSelect,
  handleServiceToggle,
  handleEdit,
  handleCopy,
  handleViewTrafficResetLogs,
  handleDelete,
  handleDiagnose,
  formatFlow,
  formatSpeed,
  isAdmin,
  togglingIds,
  showAddressModal,
}: any) => {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: forward.id });
  const style = {
    transform: CSS.Transform.toString(transform),
    transition: isDragging ? "none" : transition,
    opacity: isDragging ? 0.6 : 1,
    zIndex: isDragging ? 50 : undefined,
    position: isDragging ? ("relative" as const) : undefined,
    willChange: "transform",
    backgroundColor: isDragging ? "var(--nextui-default-100)" : undefined,
  };
  const rowBg = selectedIds.has(forward.id)
    ? "bg-primary-50/70 dark:bg-primary-900/40"
    : "";
  // Plan 175: a paused rule is muted inside its tunnel group (tree line,
  // checkbox, drag handle, 状态 and 操作 stay at full strength); only the cell
  // content fades, so zebra / hover / selection tints stay even.
  const dim = forward.status === 0 ? " flvx-rule-tree-dim" : "";
  // Plan 303 round 3: every entry withheld (no address yet) → no 「默认 IP」.
  const withheldOnly = !forward.inIp && (forward.entryNotices?.length ?? 0) > 0;
  const rawInIp = forward.inIp
    ? forward.inIp.replace(/\s/g, "")
    : withheldOnly
      ? ""
      : "默认 IP";
  const inAddrNoPorts =
    rawInIp === "默认 IP"
      ? rawInIp
      : rawInIp
          .split(",")
          .map((ip: string) => ip.trim().replace(/:\d+$/, ""))
          .join(",");
  const inAddrWithPorts =
    withheldOnly
    ? ""
    : rawInIp === "默认 IP"
      ? `默认 IP:${forward.inPort}`
      : rawInIp
          .split(",")
          .map(
            (ip: string) =>
              `${ip.trim().replace(/:\d+$/, "")}:${forward.inPort}`,
          )
          .join(",");
  const remoteAddrOnly = (forward.remoteAddr.split(",")[0] || "").replace(
    /:\d+$/,
    "",
  );
  const remotePortOnly =
    forward.remoteAddr.split(",")[0].match(/:(\d+)$/)?.[1] || "-";

  return (
    <TableRow
      key={forward.id}
      ref={setNodeRef}
      className="flvx-rule-tree-row"
      data-forward-id={forward.id}
      data-paused={forward.status === 0 ? "" : undefined}
      data-selected={selectedIds.has(forward.id) ? "" : undefined}
      style={style as any}
    >
      {/* Plan 175: the tree line from the group header runs through this
          cell with an elbow into the checkbox (pure CSS, globals.css). */}
      <TableCell className={`flvx-rule-tree-cell ${rowBg}`}>
        <div className="flex h-full items-center">
          <Checkbox
            isSelected={selectedIds.has(forward.id)}
            onValueChange={() => toggleSelect(forward.id)}
          />
        </div>
      </TableCell>
      <TableCell className={rowBg}>
        <div
          className="cursor-grab active:cursor-grabbing p-1 text-default-400 flex-shrink-0 hover:text-default-600 transition-colors flex-shrink-0"
          {...attributes}
          {...listeners}
        >
          <svg
            aria-hidden="true"
            className="w-4 h-4"
            fill="currentColor"
            viewBox="0 0 20 20"
          >
            <path d="M7 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 2zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 14zm6-8a2 2 0 1 1-.001-4.001A2 2 0 0 1 13 6zm0 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 14z" />
          </svg>
        </div>
      </TableCell>
      {/* 添加用户名单元格 */}
      {isAdmin && (
        <TableCell className={`whitespace-nowrap ${rowBg}${dim}`}>
          <span className="text-sm text-foreground">
            {forward.userRemark && forward.userRemark.trim()
              ? forward.userRemark.trim()
              : forward.userName || "-"}
          </span>
        </TableCell>
      )}
      <TableCell className={`text-foreground ${rowBg}${dim}`}>
        <div className="min-w-[180px] max-w-[320px]">
          <span
            className="cursor-pointer text-sm font-medium text-foreground transition-colors hover:text-primary"
            onClick={() => copyToClipboard(forward.name, "转发名称")}
          >
            {forward.name}
            {forward.mode === "nftables" && (
              <span className="ml-2 inline-flex items-center px-1.5 py-0.5 rounded text-xs font-medium bg-blue-100 text-blue-800">
                nft
              </span>
            )}
          </span>
          <ForwardCNBlockedWarning forward={forward} />
          <ForwardLineBadges forward={forward} />
          <RuleBestPickLine pick={forward.bestPick} />
          <RuleWarmPoolLine
            forwardId={forward.id}
            state={forward.warmPoolState}
          />
          <RuleBestOffBadge forwardId={forward.id} off={forward.ruleBestOff} />
        </div>
      </TableCell>
      <TableCell className={`${rowBg}${dim}`}>
        <div className="flex items-center gap-1.5 overflow-hidden">
          <svg
            className="w-3.5 h-3.5 text-primary hover:text-primary-600 cursor-pointer shrink-0 transition-colors"
            fill="none"
            stroke="currentColor"
            strokeWidth={2.5}
            viewBox="0 0 24 24"
            onClick={(e) => {
              e.stopPropagation();
              if (inAddrWithPorts)
                copyToClipboard(
                  inAddrWithPorts.split(",").join("\n"),
                  "完整入口",
                );
            }}
          >
            <path d="M8 5H6a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2v-1M8 5a2 2 0 002 2h2a2 2 0 002-2M8 5a2 2 0 012-2h2a2 2 0 012 2m0 0h2a2 2 0 012 2v3m2 4H10m0 0l3-3m-3 3l3 3" />
          </svg>
          <span
            className="text-sm font-medium text-foreground cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors truncate max-w-[100px] inline-block"
            title={inAddrNoPorts}
            onClick={() =>
              inAddrNoPorts &&
              copyToClipboard(inAddrNoPorts.split(",").join("\n"), "入口地址")
            }
          >
            {inAddrNoPorts || "—"}
          </span>
        </div>
        <EntryLabelLine
          addresses={inAddrNoPorts}
          className="mt-0.5"
          labels={forward.entryLabels}
        />
        <EntryNameTags className="mt-0.5" tags={forward.entryNameTags} />
        <EntryKeptTag
          admin={isAdmin}
          className="mt-0.5"
          nodes={forward.entryKeptNodes}
        />
        <EntryNotices
          admin={isAdmin}
          className="mt-0.5"
          notices={forward.entryNotices}
        />
      </TableCell>
      <TableCell className={`${rowBg}${dim}`}>
        <span
          className="text-sm font-medium text-foreground cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors"
          onClick={() => copyToClipboard(forward.inPort.toString(), "入口端口")}
        >
          {forward.inPort}
        </span>
      </TableCell>
      <TableCell className={`${rowBg}${dim}`}>
        <div className="flex items-center gap-1.5 overflow-hidden">
          <svg
            className="w-3.5 h-3.5 text-primary hover:text-primary-600 cursor-pointer shrink-0 transition-colors"
            fill="none"
            stroke="currentColor"
            strokeWidth={2.5}
            viewBox="0 0 24 24"
            onClick={(e) => {
              e.stopPropagation();
              copyToClipboard(forward.remoteAddr.split(",")[0], "完整落地");
            }}
          >
            <path d="M8 5H6a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2v-1M8 5a2 2 0 002 2h2a2 2 0 002-2M8 5a2 2 0 012-2h2a2 2 0 012 2m0 0h2a2 2 0 012 2v3m2 4H10m0 0l3-3m-3 3l3 3" />
          </svg>
          <span
            className="text-sm font-medium text-foreground cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors truncate max-w-[100px] inline-block"
            title={remoteAddrOnly}
            onClick={() => copyToClipboard(remoteAddrOnly, "落地地址")}
          >
            {remoteAddrOnly}
          </span>
          {forward.remoteAddr.includes(",") && (
            <span className="text-primary-400 ml-0.5">...</span>
          )}
        </div>
      </TableCell>
      <TableCell className={`${rowBg}${dim}`}>
        <span
          className="text-sm font-medium text-foreground cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors"
          onClick={() => copyToClipboard(remotePortOnly, "落地端口")}
        >
          {remotePortOnly}
        </span>
      </TableCell>
      <TableCell className={`whitespace-nowrap ${rowBg}${dim}`}>
        <div className="flex items-center gap-1">
          <Button
            isIconOnly
            className="w-6 h-6 min-w-6"
            size="sm"
            variant="flat"
            onPress={() => handleViewTrafficResetLogs(forward)}
          >
            <svg
              aria-hidden="true"
              className="w-4 h-4"
              fill="none"
              stroke="currentColor"
              strokeWidth={2}
              viewBox="0 0 24 24"
            >
              <path
                d="M19 9l-7 7-7-7"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </Button>
          <span className="text-sm font-medium text-foreground">
            {formatFlow(getForwardDisplayFlow(forward))}
          </span>
        </div>
      </TableCell>
      <TableCell className={`whitespace-nowrap ${rowBg}${dim}`}>
        <div className="flex flex-col gap-1 w-full">
          <span
            className="block w-full min-w-[80px] min-h-[20px] px-1.5 py-0.5 rounded text-[10px] font-medium bg-blue-500/10 text-blue-600 dark:text-blue-400"
            title="上行带宽"
          >
            <span className="mr-1">↑</span>
            {formatSpeed(forward.inSpeed || 0)}
          </span>
          <span
            className="block w-full min-w-[80px] min-h-[20px] px-1.5 py-0.5 rounded text-[10px] font-medium bg-purple-500/10 text-purple-600 dark:text-purple-400"
            title="下行带宽"
          >
            <span className="mr-1">↓</span>
            {formatSpeed(forward.outSpeed || 0)}
          </span>
          <span
            className={`block w-full min-w-[80px] min-h-[20px] px-1.5 py-0.5 rounded text-[10px] font-medium ${getConnectionColorClass(forward.currentConnections ?? 0, true)}`}
            title="当前连接数"
          >
            <span className="mr-1">⇄</span>
            {forward.currentConnections ?? 0} 连接
          </span>
        </div>
      </TableCell>
      <TableCell className={rowBg}>
        <div className="flex items-center gap-2.5 whitespace-nowrap">
          <div
            className={`inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium ${forward.serviceRunning ? "bg-success-500/10 text-success-600 dark:text-success-400" : "bg-warning-500/10 text-warning-600 dark:text-warning-400"}`}
          >
            {forward.serviceRunning ? "正常" : "暂停"}
          </div>
        </div>
      </TableCell>
      <TableCell className={rowBg}>
        <div className="flex justify-start gap-1.5 pl-2">
          <Button
            className="min-h-7 px-2"
            color={forward.serviceRunning ? "success" : "warning"}
            isLoading={togglingIds?.has(forward.id)}
            size="sm"
            title={forward.serviceRunning ? "暂停" : "启用"}
            variant="flat"
            onPress={() => handleServiceToggle(forward)}
          >
            {forward.serviceRunning ? "暂停" : "启用"}
          </Button>
          <Button
            className="min-h-7 px-2"
            color="primary"
            size="sm"
            title="编辑"
            variant="flat"
            onPress={() => handleEdit(forward)}
          >
            编辑
          </Button>
          <Button
            className="min-h-7 px-2"
            color="warning"
            size="sm"
            title="复制（新建一条相同设置的转发）"
            variant="flat"
            onPress={() => handleCopy(forward)}
          >
            复制
          </Button>
          <Button
            className="min-h-7 px-2"
            color="secondary"
            size="sm"
            title="诊断"
            variant="flat"
            onPress={() => handleDiagnose(forward)}
          >
            诊断
          </Button>
          <ForwardLinkAction
            forward={forward}
            showAddressModal={showAddressModal}
          />
          <Button
            className="min-h-7 px-2"
            color="danger"
            size="sm"
            title="删除"
            variant="flat"
            onPress={() => handleDelete(forward)}
          >
            删除
          </Button>
        </div>
      </TableCell>
    </TableRow>
  );
};
const SortableCompactTableRow = ({
  copyToClipboard,
  forward,
  selectedIds,
  toggleSelect,
  handleServiceToggle,
  handleEdit,
  handleCopy,
  handleViewTrafficResetLogs,
  handleDelete,
  handleDiagnose,
  formatFlow,
  formatSpeed,
  isAdmin,
  togglingIds,
  showAddressModal,
}: any) => {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: forward.id });
  const style = {
    transform: CSS.Transform.toString(transform),
    transition: isDragging ? "none" : transition,
    opacity: isDragging ? 0.6 : 1,
    zIndex: isDragging ? 50 : undefined,
    position: isDragging ? ("relative" as const) : undefined,
    willChange: "transform",
    backgroundColor: isDragging ? "var(--nextui-default-100)" : undefined,
  };
  const rowBg = selectedIds.has(forward.id)
    ? "bg-primary-50/70 dark:bg-primary-900/40"
    : "";
  // Plan 303 round 3: every entry withheld (no address yet) → no 「默认IP」.
  const withheldOnly = !forward.inIp && (forward.entryNotices?.length ?? 0) > 0;
  const rawInIp = forward.inIp
    ? forward.inIp.replace(/\s/g, "")
    : withheldOnly
      ? ""
      : "默认IP";
  const inAddrNoPorts =
    rawInIp === "默认IP"
      ? rawInIp
      : rawInIp
          .split(",")
          .map((ip: string) => ip.trim().replace(/:\d+$/, ""))
          .join(",");
  const inAddrWithPorts =
    withheldOnly
    ? ""
    : rawInIp === "默认IP"
      ? `默认IP:${forward.inPort}`
      : rawInIp
          .split(",")
          .map(
            (ip: string) =>
              `${ip.trim().replace(/:\d+$/, "")}:${forward.inPort}`,
          )
          .join(",");
  const remoteAddrOnly = (forward.remoteAddr.split(",")[0] || "").replace(
    /:\d+$/,
    "",
  );
  const remotePortOnly =
    forward.remoteAddr.split(",")[0].match(/:(\d+)$/)?.[1] || "-";

  return (
    <TableRow
      key={forward.id}
      ref={setNodeRef}
      data-forward-id={forward.id}
      style={style as any}
    >
      <TableCell className={rowBg}>
        <div className="flex items-center justify-center h-full">
          <Checkbox
            isSelected={selectedIds.has(forward.id)}
            onValueChange={() => toggleSelect(forward.id)}
          />
        </div>
      </TableCell>
      <TableCell className={rowBg}>
        <div
          className="cursor-grab active:cursor-grabbing p-1 text-default-400 flex-shrink-0 hover:text-default-600 transition-colors flex-shrink-0"
          {...attributes}
          {...listeners}
        >
          <svg
            aria-hidden="true"
            className="w-4 h-4"
            fill="currentColor"
            viewBox="0 0 20 20"
          >
            <path d="M7 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 2zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 14zm6-8a2 2 0 1 1-.001-4.001A2 2 0 0 1 13 6zm0 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 14z" />
          </svg>
        </div>
      </TableCell>
      {/* 添加用户名单元格 */}
      {isAdmin && (
        <TableCell className={`whitespace-nowrap ${rowBg}`}>
          <span className="text-sm text-foreground">
            {forward.userRemark && forward.userRemark.trim()
              ? forward.userRemark.trim()
              : forward.userName || "-"}
          </span>
        </TableCell>
      )}
      <TableCell className={`text-foreground ${rowBg}`}>
        <div className="min-w-[180px] max-w-[320px]">
          <span
            className="cursor-pointer hover:text-primary transition-colors text-foreground"
            onClick={() => copyToClipboard(forward.name, "转发名称")}
          >
            {forward.name}
            {forward.mode === "nftables" && (
              <span className="ml-2 inline-flex items-center px-1.5 py-0.5 rounded text-xs font-medium bg-blue-100 text-blue-800">
                nft
              </span>
            )}
          </span>
          <ForwardCNBlockedWarning forward={forward} />
          <ForwardLineBadges forward={forward} />
          <RuleBestPickLine pick={forward.bestPick} />
          <RuleWarmPoolLine
            forwardId={forward.id}
            state={forward.warmPoolState}
          />
          <RuleBestOffBadge forwardId={forward.id} off={forward.ruleBestOff} />
        </div>
      </TableCell>
      <TableCell className={`whitespace-nowrap ${rowBg}`}>
        <div className="flex items-center">
          <span className="font-medium text-foreground text-sm">
            {forward.tunnelName}
          </span>
          {/* 隧道倍率标识 - 统一 10px 字体 */}
          <span className="shrink-0 whitespace-nowrap rounded bg-default-100 px-1.5 py-0.5 text-[10px] font-normal text-default-500 ml-1.5">
            {formatTunnelTrafficRatio(forward.tunnelTrafficRatio)}
          </span>
        </div>
      </TableCell>
      <TableCell className={rowBg}>
        <div className="flex items-center gap-1.5 overflow-hidden">
          <svg
            className="w-3.5 h-3.5 text-primary hover:text-primary-600 cursor-pointer shrink-0 transition-colors"
            fill="none"
            stroke="currentColor"
            strokeWidth={2.5}
            viewBox="0 0 24 24"
            onClick={(e) => {
              e.stopPropagation();
              if (inAddrWithPorts)
                copyToClipboard(
                  inAddrWithPorts.split(",").join("\n"),
                  "完整入口",
                );
            }}
          >
            <path d="M8 5H6a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2v-1M8 5a2 2 0 002 2h2a2 2 0 002-2M8 5a2 2 0 012-2h2a2 2 0 012 2m0 0h2a2 2 0 012 2v3m2 4H10m0 0l3-3m-3 3l3 3" />
          </svg>
          <span
            className="text-sm font-medium text-foreground cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors truncate max-w-[100px] inline-block"
            title={inAddrNoPorts}
            onClick={() =>
              inAddrNoPorts &&
              copyToClipboard(inAddrNoPorts.split(",").join("\n"), "入口地址")
            }
          >
            {inAddrNoPorts || "—"}
          </span>
        </div>
        <EntryLabelLine
          addresses={inAddrNoPorts}
          className="mt-0.5"
          labels={forward.entryLabels}
        />
        <EntryNameTags className="mt-0.5" tags={forward.entryNameTags} />
        <EntryKeptTag
          admin={isAdmin}
          className="mt-0.5"
          nodes={forward.entryKeptNodes}
        />
        <EntryNotices
          admin={isAdmin}
          className="mt-0.5"
          notices={forward.entryNotices}
        />
      </TableCell>
      <TableCell className={rowBg}>
        <span
          className="text-sm font-medium text-foreground cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors"
          onClick={() => copyToClipboard(forward.inPort.toString(), "入口端口")}
        >
          {forward.inPort}
        </span>
      </TableCell>
      <TableCell className={rowBg}>
        <div className="flex items-center gap-1.5 overflow-hidden">
          <svg
            className="w-3.5 h-3.5 text-primary hover:text-primary-600 cursor-pointer shrink-0 transition-colors"
            fill="none"
            stroke="currentColor"
            strokeWidth={2.5}
            viewBox="0 0 24 24"
            onClick={(e) => {
              e.stopPropagation();
              copyToClipboard(forward.remoteAddr.split(",")[0], "完整落地");
            }}
          >
            <path d="M8 5H6a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2v-1M8 5a2 2 0 002 2h2a2 2 0 002-2M8 5a2 2 0 012-2h2a2 2 0 012 2m0 0h2a2 2 0 012 2v3m2 4H10m0 0l3-3m-3 3l3 3" />
          </svg>
          <span
            className="text-sm font-medium text-foreground cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors truncate max-w-[100px] inline-block"
            title={remoteAddrOnly}
            onClick={() => copyToClipboard(remoteAddrOnly, "落地地址")}
          >
            {remoteAddrOnly}
          </span>
          {forward.remoteAddr.includes(",") && (
            <span className="text-primary-400 ml-0.5">...</span>
          )}
        </div>
      </TableCell>
      <TableCell className={rowBg}>
        <span
          className="text-sm font-medium text-foreground cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors"
          onClick={() => copyToClipboard(remotePortOnly, "落地端口")}
        >
          {remotePortOnly}
        </span>
      </TableCell>
      <TableCell className={`whitespace-nowrap ${rowBg}`}>
        <div className="flex items-center gap-1">
          <Button
            isIconOnly
            className="w-6 h-6 min-w-6"
            size="sm"
            variant="flat"
            onPress={() => handleViewTrafficResetLogs(forward)}
          >
            <svg
              aria-hidden="true"
              className="w-4 h-4"
              fill="none"
              stroke="currentColor"
              strokeWidth={2}
              viewBox="0 0 24 24"
            >
              <path
                d="M19 9l-7 7-7-7"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </Button>
          <span className="text-sm font-medium text-foreground">
            {formatFlow(getForwardDisplayFlow(forward))}
          </span>
        </div>
      </TableCell>
      <TableCell className={`whitespace-nowrap ${rowBg}`}>
        <div className="flex flex-col gap-1 w-full">
          <span
            className="block w-full min-w-[80px] min-h-[20px] px-1.5 py-0.5 rounded text-[10px] font-medium bg-blue-500/10 text-blue-600 dark:text-blue-400"
            title="上行带宽"
          >
            <span className="mr-1">↑</span>
            {formatSpeed(forward.inSpeed || 0)}
          </span>
          <span
            className="block w-full min-w-[80px] min-h-[20px] px-1.5 py-0.5 rounded text-[10px] font-medium bg-purple-500/10 text-purple-600 dark:text-purple-400"
            title="下行带宽"
          >
            <span className="mr-1">↓</span>
            {formatSpeed(forward.outSpeed || 0)}
          </span>
          <span
            className={`block w-full min-w-[80px] min-h-[20px] px-1.5 py-0.5 rounded text-[10px] font-medium ${getConnectionColorClass(forward.currentConnections ?? 0, true)}`}
            title="当前连接数"
          >
            <span className="mr-1">⇄</span>
            {forward.currentConnections ?? 0} 连接
          </span>
        </div>
      </TableCell>
      <TableCell className={rowBg}>
        <div className="flex items-center gap-2.5 whitespace-nowrap">
          <div
            className={`inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium ${forward.serviceRunning ? "bg-success-500/10 text-success-600 dark:text-success-400" : "bg-warning-500/10 text-warning-600 dark:text-warning-400"}`}
          >
            {forward.serviceRunning ? "正常" : "暂停"}
          </div>
        </div>
      </TableCell>
      <TableCell className={rowBg}>
        <div className="flex justify-start gap-1.5 pl-2">
          <Button
            className="min-h-7 px-2"
            color={forward.serviceRunning ? "success" : "warning"}
            isLoading={togglingIds?.has(forward.id)}
            size="sm"
            title={forward.serviceRunning ? "暂停" : "启用"}
            variant="flat"
            onPress={() => handleServiceToggle(forward)}
          >
            {forward.serviceRunning ? "暂停" : "启用"}
          </Button>
          <Button
            className="min-h-7 px-2"
            color="primary"
            size="sm"
            title="编辑"
            variant="flat"
            onPress={() => handleEdit(forward)}
          >
            编辑
          </Button>
          <Button
            className="min-h-7 px-2"
            color="warning"
            size="sm"
            title="复制（新建一条相同设置的转发）"
            variant="flat"
            onPress={() => handleCopy(forward)}
          >
            复制
          </Button>
          <Button
            className="min-h-7 px-2"
            color="secondary"
            size="sm"
            title="诊断"
            variant="flat"
            onPress={() => handleDiagnose(forward)}
          >
            诊断
          </Button>
          <ForwardLinkAction
            forward={forward}
            showAddressModal={showAddressModal}
          />
          <Button
            className="min-h-7 px-2"
            color="danger"
            size="sm"
            title="删除"
            variant="flat"
            onPress={() => handleDelete(forward)}
          >
            删除
          </Button>
        </div>
      </TableCell>
    </TableRow>
  );
};
const getForwardDisplayFlow = (forward: Forward): number => {
  const directFlow = (forward.inFlow || 0) + (forward.outFlow || 0);

  if (directFlow > 0) {
    return directFlow;
  }

  return forward.federationShareFlow || 0;
};

export default function ForwardPage() {
  const landingLocation = useLocation();
  const tokenUserId = JwtUtil.getUserIdFromToken();
  const tokenRoleId = JwtUtil.getRoleIdFromToken();
  const isAdmin = tokenRoleId === 0;
  const [searchParams, setSearchParams] = useLocalStorageState(
    "forward-search-params",
    {
      name: "",
      userId: tokenUserId ? tokenUserId.toString() : "all",
      tunnelId: "all",
      speedLimitId: undefined as number | undefined,
      inPort: "",
      remoteAddr: "",
    },
  );
  const [isSearchModalOpen, setIsSearchModalOpen] = useState(false);
  // 工具栏搜索框状态
  const [isSearchVisible, setIsSearchVisible] = useState(false);
  const [searchKeyword, setSearchKeyword] = useLocalStorageState(
    "forward-search-keyword",
    "",
  );
  // Plan 175: an admin's 所属用户 pick (another user) still counts for the
  // 筛选(N) badge and the 重置 button, but it is not a filter for the tunnel
  // groups: they stay collapsed with the plan-173 accordion.
  const userPickActive =
    searchParams.userId !== "all" &&
    searchParams.userId !== (tokenUserId ? tokenUserId.toString() : "all");
  const activeFilterCount =
    (searchParams.name ? 1 : 0) +
    (userPickActive ? 1 : 0) +
    (searchParams.tunnelId !== "all" ? 1 : 0) +
    (searchParams.speedLimitId !== undefined ? 1 : 0) +
    (searchParams.inPort ? 1 : 0) +
    (searchParams.remoteAddr ? 1 : 0) +
    (searchKeyword.trim() ? 1 : 0);
  const [togglingIds, setTogglingIds] = useState<Set<number>>(new Set());
  const [loading, setLoading] = useState(true);
  const [forwards, setForwards] = useState<Forward[]>([]);
  const lineNonCompliantCount = useMemo(
    () => forwards.filter((forward) => forward.lineNonCompliant).length,
    [forwards],
  );
  // Plan 180 r2: rules whose 「规则最优」 was turned off automatically (admin).
  const ruleBestOffCount = useMemo(
    () => forwards.filter((forward) => forward.ruleBestOff).length,
    [forwards],
  );
  const [tunnels, setTunnels] = useState<Tunnel[]>([]);
  const [allTunnels, setAllTunnels] = useState<Tunnel[]>([]);
  const [formTunnelOptionKey, setFormTunnelOptionKey] = useState("");
  // Plan 152: only an option the user actively picks (re)binds a rule to an
  // entry; editing without touching 选择隧道 keeps the stored binding.
  const [entryTouched, setEntryTouched] = useState(false);
  const [editBinding, setEditBinding] = useState<{ key: string; label: string } | null>(null);
  // Plan 164: tunnel of the hand-typed 线路机 rule being edited when an admin
  // may tick 「已确认合规」 (null = not offered).
  const [editLineAckTunnelId, setEditLineAckTunnelId] = useState<number | null>(
    null,
  );
  const editOptionOriginRef = useRef("");
  const [filterTunnelOptionKey, setFilterTunnelOptionKey] = useState("");
  const tunnelPickerSections = useMemo(() => buildTunnelPickerSections(tunnels), [tunnels]);
  const tunnelPickerIds = useMemo(() => new Map(
    tunnelPickerSections.flatMap((section) => section.options.map((option) => [option.key, option.tunnel.id] as const)),
  ), [tunnelPickerSections]);
  const [wgPaths, setWGPaths] = useState<PathTunnelApiItem[]>([]);
  const [wgPathDetails, setWGPathDetails] = useState<
    Record<number, PathTunnelDetailApiItem>
  >({});
  const [nodes, setNodes] = useState<Node[]>([]);
  const [forwardPage, setForwardPage] = useState(1);
  const [forwardPageSize, setForwardPageSize] = useLocalStorageState(
    "forwardPageSize",
    10,
  );
  const [groupPage, setGroupPage] = useState(1);
  const [groupPageSize, setGroupPageSize] = useState(10);
  const isMobile = useMobileBreakpoint();
  // searchKeyword removed
  // isSearchVisible removed
  // Plan 163: 分组（按隧道名分组）is the default on desktop and phone; the
  // mode button choice is remembered per user in this browser.
  const [displayMode, setDisplayMode] = useState<ForwardDisplayMode>(() =>
    readForwardDisplayMode(tokenUserId),
  );
  const compactMode = displayMode !== "grouped";
  const viewMode: "grouped" | "direct" =
    displayMode === "card" ? "direct" : "grouped";

  useEffect(() => {
    setDisplayMode(readForwardDisplayMode(tokenUserId));
  }, [tokenUserId]);

  // 用户切换时归零筛选条件
  useEffect(() => {
    const currentUserId = tokenUserId ? tokenUserId.toString() : null;
    const prevUserId = localStorage.getItem("forward-last-user-id");

    // 只有用户真正切换时才归零（不是页面刷新）
    if (prevUserId !== null && prevUserId !== currentUserId) {
      setSearchParams({
        name: "",
        userId: currentUserId || "all",
        tunnelId: "all",
        speedLimitId: undefined,
        inPort: "",
        remoteAddr: "",
      });
    }
    // 保存当前用户 ID 到 localStorage
    localStorage.setItem("forward-last-user-id", currentUserId || "");
  }, [tokenUserId, setSearchParams]);
  // 筛选状态
  // filterUserId removed
  // filterTunnelId removed
  // 拖拽排序相关状态
  const [forwardOrder, setForwardOrder] = useState<number[]>([]);
  // 弹窗状态
  const [modalOpen, setModalOpen] = useState(false);
  const [tunnelLatency, setTunnelLatency] = useState<Record<number, TunnelLatencyApiItem["entries"]>>({});

  useEffect(() => {
    if (!modalOpen) return;
    setTunnelLatency({});
    let closed = false;
    const refresh = async () => {
      try {
        const result = await getUserTunnelLatency();

        if (!closed) {
          setTunnelLatency(result.code === 0 ? Object.fromEntries((result.data || []).map((item) => [item.tunnelId, item.entries])) : {});
        }
      } catch {
        if (!closed) setTunnelLatency({});
      }
    };

    void refresh();
    const timer = window.setInterval(refresh, 60000);

    return () => { closed = true; window.clearInterval(timer); };
  }, [modalOpen]);
  // isFilterModalOpen removed
  const [deleteModalOpen, setDeleteModalOpen] = useState(false);
  const [addressModalOpen, setAddressModalOpen] = useState(false);
  const [diagnosisModalOpen, setDiagnosisModalOpen] = useState(false);
  const [isEdit, setIsEdit] = useState(false);
  const [isCopy, setIsCopy] = useState(false);
  const [submitLoading, setSubmitLoading] = useState(false);
  // 「我自己的节点」(plan 108): one submit key per dialog submission and the
  // progress of the background preparation on the tunnel exits.
  const submitKeyRef = useRef("");
  const chainCancelRef = useRef(false);
  const [chainProgress, setChainProgress] = useState("");
  const [chainError, setChainError] = useState("");
  const [chainRunning, setChainRunning] = useState(false);
  const [deleteLoading, setDeleteLoading] = useState(false);
  const [diagnosisLoading, setDiagnosisLoading] = useState(false);
  const [forwardToDelete, setForwardToDelete] = useState<Forward | null>(null);
  const [currentDiagnosisForward, setCurrentDiagnosisForward] =
    useState<Forward | null>(null);
  const [diagnosisResult, setDiagnosisResult] =
    useState<ForwardDiagnosisResult | null>(null);
  const [diagnosisProgress, setDiagnosisProgress] = useState({
    total: 0,
    completed: 0,
    success: 0,
    failed: 0,
    timedOut: false,
  });
  const diagnosisAbortRef = useRef<AbortController | null>(null);
  const isTogglingRef = useRef(false);
  const [addressModalTitle, setAddressModalTitle] = useState("");
  const [addressList, setAddressList] = useState<ForwardAddressItem[]>([]);
  // 导出相关状态
  const [exportModalOpen, setExportModalOpen] = useState(false);
  const [exportData, setExportData] = useState("");
  const [exportLoading, setExportLoading] = useState(false);
  const [selectedTunnelForExport, setSelectedTunnelForExport] = useState<
    number | null
  >(null);

  // 导入相关状态
  type ImportFormat = "flvx" | "ny";
  const [importModalOpen, setImportModalOpen] = useState(false);
  const [importData, setImportData] = useState("");
  const [importLoading, setImportLoading] = useState(false);
  const [importFormat, setImportFormat] = useState<ImportFormat>("flvx");
  const [selectedTunnelForImport, setSelectedTunnelForImport] = useState<
    number | null
  >(null);
  const [importResults, setImportResults] = useState<
    Array<{
      line: string;
      success: boolean;
      message: string;
      forwardName?: string;
    }>
  >([]);
  // 表单状态
  const [form, setForm] = useState<ForwardForm>({
    name: "",
    tunnelId: null,
    inPort: null,
    inIp: "",
    remoteAddr: "",
    interfaceName: "",
    strategy: "fifo",
    speedId: null,
    maxConnections: 0,
    maxClientIps: 0,
    trafficLimit: 0,
    expiryTime: null,
    speedLimitEnabled: false,
    speedLimit: 0,
    mode: "gost",
    wgPathId: null,
    wgRuleType: "port",
    sourceCidr: "",
    targetCidr: "",
    snatEnabled: true,
  });
  const [inIpTouched, setInIpTouched] = useState(false);
  // 线路分组 pills in front of 选择隧道 (only with ≥ 2 pills, not for WG).
  const tunnelGroupPills = useMemo(() => buildTunnelGroupPills(tunnels), [tunnels]);
  const [formTunnelGroup, setFormTunnelGroup] = useState("");
  const tunnelGroupReadyRef = useRef(false);
  const editTunnelOriginRef = useRef<Pick<ForwardForm, "tunnelId" | "inIp" | "targetMode"> | null>(null);
  const showTunnelGroups = tunnelGroupPills.length >= 2 && form.mode !== "wg_path";
  const activeTunnelGroup = showTunnelGroups
    ? tunnelGroupPills.find((pill) => pill.key === formTunnelGroup) || tunnelGroupPills[0]
    : null;
  const formTunnelSections = activeTunnelGroup ? activeTunnelGroup.sections : tunnelPickerSections;
  // Colour dots only help when the groups have different colours (prod: all default blue).
  const tunnelGroupDots = new Set(tunnelGroupPills.map((pill) => pill.color).filter(Boolean)).size > 1;

  useEffect(() => {
    if (!modalOpen) {
      tunnelGroupReadyRef.current = false;
      editTunnelOriginRef.current = null;
      editOptionOriginRef.current = "";

      return;
    }
    if (tunnelGroupPills.length < 2) return;
    if (tunnelGroupReadyRef.current && tunnelGroupPills.some((pill) => pill.key === formTunnelGroup)) return;
    tunnelGroupReadyRef.current = true;
    let next: TunnelGroupPill | undefined;

    if (form.tunnelId !== null) {
      // Edit / copy: the first group holding the rule's tunnel, else 其他.
      next = tunnelGroupPills.find((pill) => pill.optionKeys.has(formTunnelOptionKey) && pill.tunnelIds.has(form.tunnelId as number))
        || tunnelGroupPills.find((pill) => pill.tunnelIds.has(form.tunnelId as number))
        || tunnelGroupPills.find((pill) => pill.key === TUNNEL_GROUP_OTHER);
      if (isEdit && !editTunnelOriginRef.current) {
        editTunnelOriginRef.current = { tunnelId: form.tunnelId, inIp: form.inIp, targetMode: form.targetMode };
        editOptionOriginRef.current = formTunnelOptionKey;
      }
    } else {
      const saved = localStorage.getItem(tunnelGroupStorageKey(tokenUserId));

      next = tunnelGroupPills.find((pill) => pill.key === saved);
    }
    setFormTunnelGroup((next || tunnelGroupPills[0]).key);
  }, [modalOpen, tunnelGroupPills]);

  const selectTunnelGroup = (key: string) => {
    const pill = tunnelGroupPills.find((item) => item.key === key);

    if (!pill || key === activeTunnelGroup?.key) return;
    setFormTunnelGroup(key);
    localStorage.setItem(tunnelGroupStorageKey(tokenUserId), key);
    const current = form.tunnelId === null ? undefined : tunnelPickerKey(formTunnelSections, form.tunnelId, formTunnelOptionKey)[0];

    if (current && pill.optionKeys.has(current)) {
      setFormTunnelOptionKey(current);

      return;
    }
    const origin = isEdit ? editTunnelOriginRef.current : null;

    setFormTunnelOptionKey("");
    if (origin && origin.tunnelId !== null && pill.tunnelIds.has(origin.tunnelId)) {
      // Back in a group holding the rule's own tunnel: restore it.
      setForm((prev) => ({ ...prev, ...origin }));
      const originKey = editOptionOriginRef.current;

      if (originKey && pill.optionKeys.has(originKey)) {
        setFormTunnelOptionKey(originKey);
        setEntryTouched(false);
      } else {
        // Unbound rules stay unbound; a bound rule shown on another entry
        // follows what the picker now shows.
        setEntryTouched(Boolean(originKey));
      }
    } else if (form.tunnelId !== null) {
      // Never keep a tunnel the chosen group does not list.
      setForm((prev) => ({ ...prev, tunnelId: null }));
    }
  };
  // 表单验证错误
  const [errors, setErrors] = useState<{ [key: string]: string }>({});
  // 批量操作相关状态
  const [selectMode, setSelectMode] = useState(false);
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [batchDeleteModalOpen, setBatchDeleteModalOpen] = useState(false);
  const [batchChangeTunnelModalOpen, setBatchChangeTunnelModalOpen] =
    useState(false);
  const [batchTargetTunnelId, setBatchTargetTunnelId] = useState<number | null>(
    null,
  );
  const [batchRedeployLoading, setBatchRedeployLoading] = useState(false);
  const [batchPauseLoading, setBatchPauseLoading] = useState(false);
  const [batchResumeLoading, setBatchResumeLoading] = useState(false);
  const [batchDeleteLoading, setBatchDeleteLoading] = useState(false);
  const [batchChangeTunnelLoading, setBatchChangeTunnelLoading] =
    useState(false);
  // 批量归零相关状态
  const [batchResetTrafficLoading, setBatchResetTrafficLoading] =
    useState(false);
  const [batchResetTrafficModalOpen, setBatchResetTrafficModalOpen] =
    useState(false);
  // 流量归零日志相关状态
  const [trafficResetLogModalOpen, setTrafficResetLogModalOpen] =
    useState(false);
  const [trafficResetLogsLoading, setTrafficResetLogsLoading] = useState(false);
  const [trafficResetLogs, setTrafficResetLogs] = useState<any[]>([]);
  const [currentLogForward, setCurrentLogForward] = useState<Forward | null>(
    null,
  );
  const [deleteLogModalOpen, setDeleteLogModalOpen] = useState(false);
  const [logToDelete, setLogToDelete] = useState<number | null>(null);
  const [batchProgress, setBatchProgress] = useState<BatchProgressState>({
    active: false,
    label: "",
    percent: 0,
  });
  const [groupOrderMap, setGroupOrderMap] = useState<ForwardGroupOrderMap>({});
  const [expandedTunnelGroups, setExpandedTunnelGroups] =
    useState<ForwardGroupExpandedMap>({});
  // Plan 163: while a filter is active every shown group is open; clicks then
  // only close/open groups for that filter (never saved).
  const [filterClosedGroups, setFilterClosedGroups] = useState<Set<string>>(
    () => new Set(),
  );
  // Plan 164: the group opened by 「线路机不合规 N 条」 is open for this visit
  // only — the saved state is not written. Plan 173: it is the one open group
  // (accordion) until the next header / footer click.
  const [jumpOpenKey, setJumpOpenKey] = useState<string | null>(null);
  // Plan 173: after a group header / footer click the tapped header is kept
  // where it was (closing a long group above must not move it off screen);
  // an opened group is then scrolled so its header sits at the top.
  const pendingGroupScrollRef = useRef<PendingGroupScroll | null>(null);
  const [groupScrollSeq, setGroupScrollSeq] = useState(0);
  const [lineJumpId, setLineJumpId] = useState<number | null>(null);
  // Plan 180 r2: 「规则最优已关闭 N 条」 cycles the same way.
  const [ruleBestJumpId, setRuleBestJumpId] = useState<number | null>(null);
  const [lineJumpSeq, setLineJumpSeq] = useState(0);
  const lineJumpPendingRef = useRef<{
    afterId: number | null;
    at: number;
    kind: JumpKind;
  } | null>(null);
  // Plan 163: a newly created rule's group is opened once the list has it.
  const revealForwardRef = useRef<{
    id: number;
    tunnelId: number;
    userId: number | null;
    at: number;
  } | null>(null);
  const [groupPreferenceHydrated, setGroupPreferenceHydrated] = useState(false);
  const [advancedOptionsOpen, setAdvancedOptionsOpen] = useState(false);
  const [liveClientIPs, setLiveClientIPs] = useState<ForwardClientIPsApiData | null>(null);
  const [liveClientIPsLoading, setLiveClientIPsLoading] = useState(false);
  const [liveClientIPsError, setLiveClientIPsError] = useState("");
  const liveClientIPsRequest = useRef(0);
  const refreshLiveClientIPs = useCallback(async () => {
    if (!form.id) return;
    const request = ++liveClientIPsRequest.current;
    setLiveClientIPsLoading(true);
    const res = await getForwardClientIPs(form.id);
    if (request !== liveClientIPsRequest.current) return;
    setLiveClientIPsLoading(false);
    if (res.code === 0) {
      setLiveClientIPs(res.data);
      setLiveClientIPsError("");
    } else {
      setLiveClientIPs(null);
      setLiveClientIPsError(res.msg || "读取当前连接 IP 失败");
    }
  }, [form.id]);

  useEffect(() => {
    if (!isAdmin || !modalOpen || !isEdit || !advancedOptionsOpen || !form.id) {
      liveClientIPsRequest.current++;
      setLiveClientIPs(null);
      setLiveClientIPsError("");
      setLiveClientIPsLoading(false);
      return;
    }
    void refreshLiveClientIPs();
    const timer = window.setInterval(() => void refreshLiveClientIPs(), 5000);
    return () => {
      window.clearInterval(timer);
      liveClientIPsRequest.current++;
    };
  }, [isAdmin, modalOpen, isEdit, advancedOptionsOpen, form.id, refreshLiveClientIPs]);
  const parseNodeIPs = (node?: Node): string[] => {
    if (!node) {
      return [];
    }
    const ips: string[] = [];
    const add = (value?: string) => {
      const trimmed = (value || "").trim();

      if (trimmed) {
        ips.push(trimmed);
      }
    };

    add(node.serverIpV4);
    add(node.serverIpV6);
    add(node.serverIp);
    // Listen IPs must be literal: extra DDNS domains are entries only.
    parseExtraIPs(node.extraIPs)
      .filter((v) => canonicalIp(v))
      .forEach((v) => ips.push(v));

    return Array.from(new Set(ips));
  };
  const tunnelInIpOptionMap = useMemo(() => {
    const map = new Map<number, string[]>();
    const nodeMap = new Map<number, Node>(nodes.map((n) => [n.id, n]));

    for (const tunnel of allTunnels) {
      const collected: string[] = [];
      const entryNodes = tunnel.inNodeId || [];

      for (const entry of entryNodes) {
        collected.push(...parseNodeIPs(nodeMap.get(entry.nodeId)));
      }
      if (collected.length === 0) {
        (tunnel.inIp || "")
          .split(",")
          .map((v) => v.trim())
          .filter((v) => v)
          .forEach((v) => collected.push(v));
      }
      map.set(tunnel.id, Array.from(new Set(collected)));
    }

    return map;
  }, [allTunnels, nodes]);
  const currentTunnelIpOptions = useMemo(() => {
    if (!form.tunnelId) {
      return [];
    }

    return tunnelInIpOptionMap.get(form.tunnelId) || [];
  }, [form.tunnelId, tunnelInIpOptionMap]);
  const isCurrentTunnelMultiEntrance = useMemo(() => {
    if (!form.tunnelId) {
      return false;
    }
    const currentTunnel = allTunnels.find(
      (tunnel) => tunnel.id === form.tunnelId,
    );

    return (currentTunnel?.inNodeId?.length || 0) > 1;
  }, [allTunnels, form.tunnelId]);
  const editingChain = isEdit
    ? forwards.find((forward) => forward.id === form.id)?.chain
    : undefined;
  const selectedLineTunnel = tunnels.find((tunnel) => tunnel.id === form.tunnelId);
  // Plan 164: the tick stays while the rule keeps its tunnel and 手动填写 target.
  const showLineAck =
    isEdit &&
    editLineAckTunnelId !== null &&
    form.tunnelId === editLineAckTunnelId &&
    (form.targetMode || "manual") === "manual" &&
    form.mode !== "wg_path";
  const currentTunnelPortRange = useMemo(() => {
    if (!form.tunnelId) {
      return null;
    }
    const currentTunnel = allTunnels.find(
      (tunnel) => tunnel.id === form.tunnelId,
    );

    if (
      currentTunnel?.portRangeMin &&
      currentTunnel?.portRangeMax &&
      currentTunnel.portRangeMin > 0 &&
      currentTunnel.portRangeMax > 0
    ) {
      return {
        min: currentTunnel.portRangeMin,
        max: currentTunnel.portRangeMax,
      };
    }

    return null;
  }, [allTunnels, form.tunnelId]);

  useEffect(() => {
    return () => {
      diagnosisAbortRef.current?.abort();
      diagnosisAbortRef.current = null;
    };
  }, []);
  const persistGroupOrderToLocal = (nextOrderMap: ForwardGroupOrderMap) => {
    if (tokenUserId === null) {
      return;
    }
    try {
      localStorage.setItem(
        buildForwardGroupOrderLocalKey(tokenUserId),
        JSON.stringify(nextOrderMap),
      );
    } catch {}
  };
  const persistGroupOrderToGlobal = async (
    nextOrderMap: ForwardGroupOrderMap,
  ): Promise<void> => {
    if (!isAdmin || tokenUserId === null) {
      return;
    }
    try {
      const currentRes = await getConfigByName(FORWARD_GROUP_ORDER_CONFIG_KEY);
      const globalMap =
        parsePreferenceMap<ForwardGroupOrderMap>(
          currentRes.code === 0 && typeof currentRes.data?.value === "string"
            ? currentRes.data.value
            : null,
        ) || {};

      globalMap[tokenUserId.toString()] = nextOrderMap;
      const saveRes = await updateConfig(
        FORWARD_GROUP_ORDER_CONFIG_KEY,
        JSON.stringify(globalMap),
      );

      if (saveRes.code !== 0) {
        toast.error(saveRes.msg || "保存分组排序失败");
      }
    } catch {
      toast.error("保存分组排序失败");
    }
  };
  useEffect(() => {
    let cancelled = false;
    const loadGroupPreferences = async () => {
      if (tokenUserId === null) {
        if (!cancelled) {
          setGroupOrderMap({});
          setGroupPreferenceHydrated(true);
        }

        return;
      }
      let localOrderMap: ForwardGroupOrderMap = {};

      try {
        localOrderMap = parseGroupOrderMap(
          localStorage.getItem(buildForwardGroupOrderLocalKey(tokenUserId)),
        );
      } catch {
        localOrderMap = {};
      }
      if (isAdmin) {
        try {
          const globalOrderRes = await getConfigByName(
            FORWARD_GROUP_ORDER_CONFIG_KEY,
          );
          const globalOrderMap = parsePreferenceMap<ForwardGroupOrderMap>(
            globalOrderRes.code === 0 &&
              typeof globalOrderRes.data?.value === "string"
              ? globalOrderRes.data.value
              : null,
          );
          const globalOrderBucket = globalOrderMap?.[tokenUserId.toString()];

          if (
            globalOrderBucket &&
            typeof globalOrderBucket === "object" &&
            !Array.isArray(globalOrderBucket)
          ) {
            localOrderMap = parseGroupOrderMap(
              JSON.stringify(globalOrderBucket),
            );
          }
        } catch {}
      }
      if (cancelled) {
        return;
      }
      setGroupOrderMap(localOrderMap);
      persistGroupOrderToLocal(localOrderMap);
      setGroupPreferenceHydrated(true);
    };

    setGroupPreferenceHydrated(false);
    loadGroupPreferences();

    return () => {
      cancelled = true;
    };
  }, [tokenUserId, isAdmin]);
  const parseShareIdFromTunnelName = (tunnelName: string): number | null => {
    const normalized = (tunnelName || "").trim();

    if (!normalized.startsWith("Share-")) {
      return null;
    }
    const raw = normalized.slice("Share-".length);
    const idx = raw.indexOf("-Port-");

    if (idx <= 0) {
      return null;
    }
    const shareId = Number(raw.slice(0, idx).trim());

    return Number.isFinite(shareId) && shareId > 0 ? shareId : null;
  };
  const federationShareCacheRef = useRef<{
    at: number;
    usage: Awaited<ReturnType<typeof getPeerRemoteUsageList>>;
    shares: Awaited<ReturnType<typeof getPeerShareList>>;
  } | null>(null);
  const mergeFederationShareFlow = useCallback(
    async (forwardsData: Forward[]): Promise<Forward[]> => {
      // Federation shares are admin-only (non-admins only got two 403s).
      if (forwardsData.length === 0 || !isAdmin) {
        return forwardsData;
      }
      try {
        const cached = federationShareCacheRef.current;
        const fresh =
          cached && Date.now() - cached.at < FEDERATION_SHARE_CACHE_MS;
        const [usageRes, localShareRes] = fresh
          ? [cached.usage, cached.shares]
          : await Promise.all([getPeerRemoteUsageList(), getPeerShareList()]);

        if (!fresh && usageRes.code === 0 && localShareRes.code === 0) {
          federationShareCacheRef.current = {
            at: Date.now(),
            usage: usageRes,
            shares: localShareRes,
          };
        }
        const flowByShare = new Map<number, number>();
        const shareIdsByTunnel = new Map<number, Set<number>>();

        if (usageRes.code === 0 && Array.isArray(usageRes.data)) {
          usageRes.data.forEach((item: Record<string, unknown>) => {
            const shareId = Number(item.shareId || 0);
            const currentFlow = Number(item.currentFlow || 0);

            if (
              Number.isFinite(shareId) &&
              shareId > 0 &&
              Number.isFinite(currentFlow) &&
              currentFlow > 0
            ) {
              const prev = flowByShare.get(shareId) || 0;

              flowByShare.set(shareId, Math.max(prev, currentFlow));
            }
            if (Number.isFinite(shareId) && shareId > 0) {
              const bindings = Array.isArray(item.bindings)
                ? (item.bindings as Array<Record<string, unknown>>)
                : [];

              bindings.forEach((binding) => {
                const tunnelId = Number(binding.tunnelId || 0);
                const chainType = Number(binding.chainType || 0);

                if (!Number.isFinite(tunnelId) || tunnelId <= 0) {
                  return;
                }
                if (Number.isFinite(chainType) && chainType !== 1) {
                  return;
                }
                let shareSet = shareIdsByTunnel.get(tunnelId);

                if (!shareSet) {
                  shareSet = new Set<number>();
                  shareIdsByTunnel.set(tunnelId, shareSet);
                }
                shareSet.add(shareId);
              });
            }
          });
        }
        if (localShareRes.code === 0 && Array.isArray(localShareRes.data)) {
          localShareRes.data.forEach((item: Record<string, unknown>) => {
            const shareId = Number(item.id || 0);
            const currentFlow = Number(item.currentFlow || 0);

            if (
              Number.isFinite(shareId) &&
              shareId > 0 &&
              Number.isFinite(currentFlow) &&
              currentFlow > 0
            ) {
              const prev = flowByShare.get(shareId) || 0;

              flowByShare.set(shareId, Math.max(prev, currentFlow));
            }
          });
        }
        if (flowByShare.size === 0) {
          return forwardsData;
        }
        const resolveShareIdForForward = (forward: Forward): number | null => {
          const candidates = new Set<number>();
          const shareIdFromName = parseShareIdFromTunnelName(
            forward.tunnelName || "",
          );

          if (shareIdFromName) {
            candidates.add(shareIdFromName);
          }
          const tunnelId = Number(forward.tunnelId || 0);
          const shareSetByTunnel = shareIdsByTunnel.get(tunnelId);

          if (shareSetByTunnel && shareSetByTunnel.size > 0) {
            shareSetByTunnel.forEach((shareId) => {
              if (Number.isFinite(shareId) && shareId > 0) {
                candidates.add(shareId);
              }
            });
          }
          if (candidates.size === 0) {
            return null;
          }
          let bestShareId: number | null = null;
          let bestFlow = 0;

          candidates.forEach((shareId) => {
            const shareFlow = flowByShare.get(shareId) || 0;

            if (shareFlow > bestFlow) {
              bestFlow = shareFlow;
              bestShareId = shareId;
            }
          });

          return bestShareId;
        };
        const resolvedShareByForwardId = new Map<number, number>();

        forwardsData.forEach((forward) => {
          const shareId = resolveShareIdForForward(forward);

          if (shareId) {
            resolvedShareByForwardId.set(forward.id, shareId);
          }
        });
        const forwardCountByShare = new Map<number, number>();

        forwardsData.forEach((forward) => {
          const shareId = resolvedShareByForwardId.get(forward.id) || null;

          if (!shareId || !flowByShare.has(shareId)) {
            return;
          }
          forwardCountByShare.set(
            shareId,
            (forwardCountByShare.get(shareId) || 0) + 1,
          );
        });

        return forwardsData.map((forward) => {
          const shareId = resolvedShareByForwardId.get(forward.id) || null;

          if (!shareId) {
            return { ...forward, federationShareFlow: undefined };
          }
          const shareFlow = flowByShare.get(shareId) || 0;

          if (shareFlow <= 0) {
            return { ...forward, federationShareFlow: undefined };
          }
          const directFlow = (forward.inFlow || 0) + (forward.outFlow || 0);

          if (directFlow > 0) {
            return { ...forward, federationShareFlow: undefined };
          }
          const count = forwardCountByShare.get(shareId) || 1;
          const estimated = Math.max(1, Math.floor(shareFlow / count));

          return { ...forward, federationShareFlow: estimated };
        });
      } catch {
        return forwardsData;
      }
    },
    [isAdmin],
  );
  // 3形态模式切换（分组 -> 列表 -> 卡片），按用户记在本浏览器（plan 163）
  const handleModeCycle = () => {
    const nextMode: ForwardDisplayMode =
      displayMode === "grouped"
        ? "list" // 1. 分组 -> 列表
        : displayMode === "list"
          ? "card" // 2. 列表 -> 卡片
          : "grouped"; // 3. 卡片 -> 分组

    setDisplayMode(nextMode);
    try {
      localStorage.setItem(buildForwardDisplayModeLocalKey(tokenUserId), nextMode);
    } catch {}
  };

  // 根据当前状态推断按钮文本和颜色
  const getModeButtonConfig = () => {
    if (!compactMode && viewMode === "grouped")
      return { text: "分组", color: "primary" };
    if (compactMode && viewMode === "grouped")
      return { text: "列表", color: "success" };
    if (compactMode && viewMode === "direct")
      return { text: "卡片", color: "secondary" };

    return { text: "分组", color: "primary" };
  };
  const modeBtnConfig = getModeButtonConfig();
  // 切换精简模式
  const applyForwardList = useCallback(
    async (items: Forward[]) => {
      const mergedForwards = await mergeFederationShareFlow(
        normalizeForwardItems(items),
      );

      setForwards(mergedForwards);
      const currentUserId = JwtUtil.getUserIdFromToken();
      const { order, fromDatabase } = buildForwardOrder(
        mergedForwards,
        currentUserId,
      );

      setForwardOrder(order);
      if (fromDatabase) {
        saveOrder(FORWARD_ORDER_KEY, order);
      }
    },
    [mergeFederationShareFlow],
  );
  const refreshForwardList = useCallback(
    async (lod = true) => {
      if (lod) setLoading(true);
      try {
        const params = {}; // 永远拉取全量数据，用于本地过滤和拖拽排序
        const forwardsRes = await getForwardList(params);

        if (forwardsRes.code === 0) {
          await applyForwardList(
            mapForwardApiItems(forwardsRes.data?.items ?? []),
          );
        } else {
          toast.error(forwardsRes.msg || "获取转发列表失败");
        }
      } catch {
        toast.error("获取转发列表失败");
      } finally {
        if (lod) setLoading(false);
      }
    },
    [applyForwardList],
  );
  // 加载所有数据
  const loadData = useCallback(
    async (lod = true) => {
      setLoading(lod);
      try {
        const params = {}; // 永远拉取全量数据
        // Plan 170: 限速规则 are retired — no speed limit list any more.
        const [tunnelsRes, forwardsRes, wgPathsRes] =
          await Promise.all([
            userTunnel(),
            getForwardList(params),
            isAdmin
              ? getPathTunnelList()
              : Promise.resolve({ code: 0, msg: "", data: [] }),
          ]);

        if (tunnelsRes.code === 0) {
          setTunnels(tunnelsRes.data || []);
          setAllTunnels((tunnelsRes.data || []) as Tunnel[]);
        }
        if (forwardsRes.code === 0) {
          await applyForwardList(
            mapForwardApiItems(forwardsRes.data?.items ?? []),
          );
        }
        if (wgPathsRes.code === 0) {
          const paths = (wgPathsRes.data || []) as PathTunnelApiItem[];

          setWGPaths(paths);
          const detailEntries = await Promise.all(
            paths.map(async (path) => {
              const res = await getPathTunnelDetail(path.id);

              return res.code === 0 && res.data
                ? ([path.id, res.data] as const)
                : null;
            }),
          );

          setWGPathDetails(
            Object.fromEntries(
              detailEntries.filter(Boolean) as Array<
                readonly [number, PathTunnelDetailApiItem]
              >,
            ),
          );
        }
        if (isAdmin) {
          const nodesRes = await getNodeList();

          if (nodesRes.code === 0) setNodes((nodesRes.data || []) as Node[]);
        }
      } catch {
        toast.error("加载数据失败");
      } finally {
        setLoading(false);
      }
    },
    [isAdmin, applyForwardList],
  );

  useEffect(() => {
    loadData();
  }, [loadData]);
  usePullToRefresh(loadData);
  // 定时刷新连接数（每 15 秒，plan 136 F17：原 5 秒）；标签页隐藏时暂停，切回时立即刷新
  useEffect(() => {
    const refreshIfIdle = () => {
      // 只在页面可见时刷新，且不在加载中
      if (!document.hidden && !loading && !isTogglingRef.current) {
        refreshForwardList(false);
      }
    };
    const interval = setInterval(refreshIfIdle, FORWARD_POLL_INTERVAL_MS);
    const onVisibility = () => {
      if (!document.hidden) refreshIfIdle();
    };

    document.addEventListener("visibilitychange", onVisibility);
    // Plan 180 r2: 「重新开启规则最优」 refreshes the list (badge + header count).
    const onRuleBestChanged = () => refreshForwardList(false);

    window.addEventListener(RULE_BEST_OFF_CHANGED, onRuleBestChanged);

    return () => {
      clearInterval(interval);
      document.removeEventListener("visibilitychange", onVisibility);
      window.removeEventListener(RULE_BEST_OFF_CHANGED, onRuleBestChanged);
    };
  }, [loading, refreshForwardList]);
  // Plan 303 round 3: while a 「正在就绪」 tag / notice is on screen, refresh
  // every 3 s (at most 2 min) so it disappears on its own; no polling
  // otherwise (the 15 s connection refresh above stays as it is).
  const readyingShown = useMemo(
    () => forwards.some((f) => hasReadyingEntry(f)),
    [forwards],
  );

  useEffect(() => {
    if (!readyingShown) return;
    let ticks = 0;
    const timer = window.setInterval(() => {
      ticks += 1;
      if (ticks > 40) {
        window.clearInterval(timer);

        return;
      }
      if (!document.hidden && !isTogglingRef.current) {
        refreshForwardList(false);
      }
    }, 3000);

    return () => window.clearInterval(timer);
  }, [readyingShown, refreshForwardList]);
  // 表单验证
  const validateForm = (): boolean => {
    const newErrors: { [key: string]: string } = {};

    if (!form.name.trim()) {
      newErrors.name = "请输入转发名称";
    } else if (form.name.length < 2 || form.name.length > 50) {
      newErrors.name = "转发名称长度应在2-50个字符之间";
    }
    if (form.mode === "wg_path") {
      if (!form.wgPathId) {
        newErrors.wgPathId = "请选择 WG 隧道";
      }
      if (form.wgRuleType === "cidr") {
        if (!form.targetCidr.trim()) {
          newErrors.targetCidr = "请输入目标网段";
        }
      } else if (!form.remoteAddr.trim()) {
        newErrors.remoteAddr = "请输入落地地址";
      }
    } else if (!form.tunnelId) {
      newErrors.tunnelId = "请选择关联隧道";
    }
    if (
      form.inPort !== null &&
      form.inPort !== undefined &&
      form.inPort > 0 &&
      currentTunnelPortRange
    ) {
      if (
        form.inPort < currentTunnelPortRange.min ||
        form.inPort > currentTunnelPortRange.max
      ) {
        newErrors.inPort = `端口 ${form.inPort} 不在允许范围 ${currentTunnelPortRange.min}-${currentTunnelPortRange.max} 内`;
      }
    }
    if (form.mode !== "wg_path" && form.targetMode === "chain") {
      if (form.mode !== "gost") newErrors.remoteAddr = "「我的外部节点」只支持 gost 模式";
      else if (!(form.chainLink || "").trim() && !form.chainExternalId && !(isEdit && editingChain))
        newErrors.remoteAddr = "请选择外部节点，或粘贴新节点";
    } else if (form.mode !== "wg_path" && form.targetMode === "external") {
      // Plan 284: a plain port forward to one of the owner's 外部节点.
      if (!form.externalNodeId) newErrors.remoteAddr = "请选择外部节点";
    } else if (form.mode !== "wg_path" && form.targetMode === "node") {
      if (!form.landingNodeId) newErrors.remoteAddr = "请选择我的面板节点";
    } else if (form.mode === "wg_path" && form.wgRuleType === "cidr") {
      // CIDR 内网转发使用目标网段，不校验落地地址。
    } else if (!form.remoteAddr.trim()) {
      newErrors.remoteAddr = "请输入落地地址";
    } else {
      // 验证地址格式
      const addresses = form.remoteAddr
        .split("\n")
        .map((addr) => addr.trim())
        .filter((addr) => addr);
      const ipv4Pattern =
        /^(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?):\d+$/;
      const ipv6FullPattern =
        /^\[((([0-9a-fA-F]{1,4}:){7}([0-9a-fA-F]{1,4}|:))|(([0-9a-fA-F]{1,4}:){6}(:[0-9a-fA-F]{1,4}|((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})|:))|(([0-9a-fA-F]{1,4}:){5}(((:[0-9a-fA-F]{1,4}){1,2})|:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})|:))|(([0-9a-fA-F]{1,4}:){4}(((:[0-9a-fA-F]{1,4}){1,3})|((:[0-9a-fA-F]{1,4})?:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(([0-9a-fA-F]{1,4}:){3}(((:[0-9a-fA-F]{1,4}){1,4})|((:[0-9a-fA-F]{1,4}){0,2}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(([0-9a-fA-F]{1,4}:){2}(((:[0-9a-fA-F]{1,4}){1,5})|((:[0-9a-fA-F]{1,4}){0,3}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(([0-9a-fA-F]{1,4}:){1}(((:[0-9a-fA-F]{1,4}){1,6})|((:[0-9a-fA-F]{1,4}){0,4}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(:(((:[0-9a-fA-F]{1,4}){1,7})|((:[0-9a-fA-F]{1,4}){0,5}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:)))\]:\d+$/;
      const domainPattern =
        /^[a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?)*:\d+$/;

      for (let i = 0; i < addresses.length; i++) {
        const addr = addresses[i];

        if (
          !ipv4Pattern.test(addr) &&
          !ipv6FullPattern.test(addr) &&
          !domainPattern.test(addr)
        ) {
          newErrors.remoteAddr = `第${i + 1}行地址格式错误`;
          break;
        }
      }
    }
    setErrors(newErrors);

    return Object.keys(newErrors).length === 0;
  };
  const resetChainDialog = () => {
    submitKeyRef.current = newSubmitKey();
    chainCancelRef.current = false;
    setChainProgress("");
    setChainError("");
    setChainRunning(false);
  };
  // 新增规则
  // Plan 282: NFtables bypasses the tunnel 协议过滤, so only an admin's own
  // rules may use it; any other rule opens (and saves) as Gost.
  const nftAllowedFor = (ownerId?: number | null) =>
    isAdmin && (!ownerId || String(ownerId) === String(tokenUserId));
  const modeForOwner = (
    mode: Forward["mode"] | undefined,
    ownerId?: number | null,
  ): "gost" | "nftables" | "wg_path" =>
    mode === "nftables" && !nftAllowedFor(ownerId) ? "gost" : mode || "gost";
  const nftAllowedForOwner = nftAllowedFor(form.userId);
  const handleAdd = () => {
    setIsEdit(false);
    setIsCopy(false);
    setInIpTouched(false);
    setFormTunnelOptionKey("");
    setEntryTouched(false);
    setEditBinding(null);
    setForm({
      name: "",
      tunnelId: null,
      inPort: null,
      inIp: "",
      remoteAddr: "",
      interfaceName: "",
      strategy: "fifo",
      speedId: null,
      maxConnections: 0,
      maxClientIps: 0,
      trafficLimit: 0,
      expiryTime: null,
      speedLimitEnabled: false,
      speedLimit: 0,
      mode: "gost",
      wgPathId: null,
      wgRuleType: "port",
      sourceCidr: "",
      targetCidr: "",
      snatEnabled: true,
    });
    setErrors({});
    resetChainDialog();
    setModalOpen(true);
  };
  useEffect(() => {
    const nodeId = Number(new URLSearchParams(landingLocation.search).get("landingNodeId"));
    if (!nodeId) return;
    handleAdd();
    const ownerId = Number(new URLSearchParams(landingLocation.search).get("landingUserId"));
    setForm((prev) => ({ ...prev, targetMode: "node", landingNodeId: nodeId, ...(isAdmin && ownerId > 0 ? { userId: ownerId } : {}) }));
  }, [landingLocation.search]);
  // 编辑规则
  const handleEdit = (forward: Forward) => {
    setIsEdit(true);
    setIsCopy(false);
    setInIpTouched(false);
    // A bound rule reopens on its own (tunnel, entry) option and pill.
    setFormTunnelOptionKey(forward.entryKey ? JSON.stringify([forward.tunnelId, forward.entryKey]) : "");
    setEntryTouched(false);
    setEditBinding(forward.entryKey ? { key: forward.entryKey, label: forward.entryLabel || "" } : null);
    setEditLineAckTunnelId(
      isAdmin &&
        (forward.lineNonCompliant || forward.lineComplianceAck) &&
        !forward.chain &&
        !forward.landingNodeId &&
        forward.mode !== "wg_path"
        ? forward.tunnelId
        : null,
    );
    setForm({
      id: forward.id,
      userId: forward.userId,
      name: forward.name,
      tunnelId: forward.tunnelId,
      inPort: forward.inPort,
      inIp: forward.inIp || "",
      remoteAddr: forward.chain ? "" : forward.remoteAddr.split(",").join("\n"),
      landingNodeId: forward.landingNodeId,
      targetMode: forward.chain
        ? "chain"
        : forward.landingNodeId
          ? "node"
          : forward.externalNode && !forward.externalNode.auto
            ? "external"
            : "manual",
      externalNodeId:
        forward.externalNode && !forward.externalNode.auto
          ? forward.externalNode.id
          : undefined,
      chainExternalId: undefined,
      chainLink: "",
      chainInbound:
        forward.chain?.inboundProtocol === "anytls"
          ? "anytls"
          : "vless_reality_vision",
      interfaceName: forward.interfaceName || "",
      strategy: forward.strategy || "fifo",
      speedId: null, // plan 170: rule speed retired
      maxConnections: forward.maxConnections ?? 0,
      maxClientIps: forward.maxClientIps ?? 0,
      trafficLimit: forward.trafficLimit ?? 0,
      expiryTime: forward.expiryTime ?? null,
      speedLimitEnabled: forward.speedLimitEnabled ?? false,
      speedLimit: forward.speedLimit ?? 0,
      mode: modeForOwner(forward.mode, forward.userId),
      wgPathId: forward.wgPathId || null,
      wgRuleType: forward.wgRuleType || "port",
      sourceCidr: forward.sourceCidr || "",
      targetCidr: forward.targetCidr || "",
      snatEnabled: forward.snatEnabled ?? true,
      lineComplianceAck: forward.lineComplianceAck === true,
    });
    setErrors({});
    resetChainDialog();
    setModalOpen(true);
  };
  // 复制规则
  const handleCopy = (forward: Forward) => {
    setIsEdit(false);
    setIsCopy(true);
    setInIpTouched(false);
    // A copy of a bound rule keeps its entry (as if picked again).
    setFormTunnelOptionKey(forward.entryKey ? JSON.stringify([forward.tunnelId, forward.entryKey]) : "");
    setEntryTouched(Boolean(forward.entryKey));
    setEditBinding(null);
    setForm({
      userId: forward.userId,
      name: forward.name,
      tunnelId: forward.tunnelId,
      inPort: null,
      inIp: forward.inIp || "",
      remoteAddr: forward.chain ? "" : forward.remoteAddr.split(",").join("\n"),
      landingNodeId: forward.landingNodeId,
      targetMode: forward.chain
        ? "chain"
        : forward.landingNodeId
          ? "node"
          : forward.externalNode && !forward.externalNode.auto
            ? "external"
            : "manual",
      externalNodeId:
        forward.externalNode && !forward.externalNode.auto
          ? forward.externalNode.id
          : undefined,
      chainExternalId: undefined,
      chainLink: "",
      chainInbound:
        forward.chain?.inboundProtocol === "anytls"
          ? "anytls"
          : "vless_reality_vision",
      interfaceName: forward.interfaceName || "",
      strategy: forward.strategy || "fifo",
      speedId: null, // plan 170: rule speed retired
      maxConnections: forward.maxConnections ?? 0,
      maxClientIps: forward.maxClientIps ?? 0,
      trafficLimit: forward.trafficLimit ?? 0,
      expiryTime: forward.expiryTime ?? null,
      speedLimitEnabled: forward.speedLimitEnabled ?? false,
      speedLimit: forward.speedLimit ?? 0,
      mode: modeForOwner(forward.mode, forward.userId),
      wgPathId: forward.wgPathId || null,
      wgRuleType: forward.wgRuleType || "port",
      sourceCidr: forward.sourceCidr || "",
      targetCidr: forward.targetCidr || "",
      snatEnabled: forward.snatEnabled ?? true,
    });
    setErrors({});
    resetChainDialog();
    setModalOpen(true);
  };
  // 查看流量归零日志
  const handleViewTrafficResetLogs = async (forward: Forward) => {
    setTrafficResetLogsLoading(true);
    setCurrentLogForward(forward);
    try {
      const res = await getForwardTrafficResetLogs(forward.id, 30);

      if (res.code === 0) {
        setTrafficResetLogs((res.data as any)?.logs || []);
        setTrafficResetLogModalOpen(true);
      } else {
        toast.error(res.msg || "获取日志失败");
      }
    } catch {
      toast.error("网络错误，请重试");
    } finally {
      setTrafficResetLogsLoading(false);
    }
  };
  // 删除流量归零日志
  const handleDeleteLog = async () => {
    if (!logToDelete || !currentLogForward) return;
    try {
      const res = await deleteForwardTrafficResetLog(logToDelete);

      if (res.code === 0) {
        toast.success("删除成功");
        // 重新获取最新列表
        const refreshRes = await getForwardTrafficResetLogs(
          currentLogForward.id,
          30,
        );

        if (refreshRes.code === 0) {
          setTrafficResetLogs(refreshRes.data || []);
        }
        setDeleteLogModalOpen(false);
        setLogToDelete(null);
      } else {
        toast.error(res.msg || "删除失败");
      }
    } catch {
      toast.error("删除失败");
    }
  };
  // 显示删除确认
  const handleDelete = (forward: Forward) => {
    setForwardToDelete(forward);
    setDeleteModalOpen(true);
  };
  // 确认删除规则
  const confirmDelete = async () => {
    if (!forwardToDelete) return;
    setDeleteLoading(true);
    try {
      const res = await deleteForward(forwardToDelete.id);

      if (res.code === 0) {
        toast.success("删除成功");
        setDeleteModalOpen(false);
        setForwardToDelete(null);
        setForwards((prev) =>
          prev.filter((forward) => forward.id !== forwardToDelete.id),
        );
        setForwardOrder((prev) => {
          const next = prev.filter((id) => id !== forwardToDelete.id);

          saveOrder(FORWARD_ORDER_KEY, next);

          return next;
        });
        setSelectedIds((prev) => {
          const next = new Set(prev);

          next.delete(forwardToDelete.id);

          return next;
        });
      } else {
        // 删除失败，询问是否强制删除
        const confirmed = window.confirm(
          `常规删除失败：${res.msg || "删除失败"}\n\n是否需要强制删除？\n\n⚠️ 注意：强制删除不会去验证节点端是否已经删除对应的转发服务。`,
        );

        if (confirmed) {
          const forceRes = await forceDeleteForward(forwardToDelete.id);

          if (forceRes.code === 0) {
            toast.success("强制删除成功");
            setDeleteModalOpen(false);
            setForwardToDelete(null);
            setForwards((prev) =>
              prev.filter((forward) => forward.id !== forwardToDelete.id),
            );
            setForwardOrder((prev) => {
              const next = prev.filter((id) => id !== forwardToDelete.id);

              saveOrder(FORWARD_ORDER_KEY, next);

              return next;
            });
            setSelectedIds((prev) => {
              const next = new Set(prev);

              next.delete(forwardToDelete.id);

              return next;
            });
          } else {
            toast.error(forceRes.msg || "强制删除失败");
          }
        }
      }
    } catch {
      toast.error("删除失败");
    } finally {
      setDeleteLoading(false);
    }
  };
  // 处理隧道选择变化
  const handleTunnelChange = (tunnelId: string) => {
    const nextTunnelId = parseInt(tunnelId);
    const options = tunnelInIpOptionMap.get(nextTunnelId) || [];

    const nextTunnel = tunnels.find((tunnel) => tunnel.id === nextTunnelId);

    setInIpTouched(false);
    setForm((prev) => {
      const tunnelChanged = prev.tunnelId !== nextTunnelId;
      let targetMode = prev.targetMode;

      let externalNodeId = prev.externalNodeId;
      let chainExternalId = prev.chainExternalId;

      if (prev.mode !== "wg_path") {
        if (nextTunnel?.lineMachine && (!targetMode || targetMode === "manual")) {
          targetMode = nextTunnel.chainAvailable ? "chain" : "node";
        } else if (nextTunnel?.lineMachine && targetMode === "external") {
          // Plan 284: the same 「我的外部节点」 choice, as a chain here.
          targetMode = nextTunnel.chainAvailable ? "chain" : "node";
          chainExternalId = prev.externalNodeId;
        } else if (!nextTunnel?.lineMachine && targetMode === "chain") {
          targetMode = prev.chainExternalId ? "external" : "manual";
          externalNodeId = prev.chainExternalId;
        }
      }

      return {
        ...prev,
        tunnelId: nextTunnelId,
        targetMode,
        externalNodeId,
        chainExternalId,
        inIp: tunnelChanged ? "" : options.includes(prev.inIp) ? prev.inIp : "",
      };
    });
  };
  const setLandingTargetBackendError = (message: string) => {
    if (!/(中国大陆|落地地址|落地网段|域名.+解析失败)/.test(message)) {
      return;
    }
    const field =
      form.mode === "wg_path" && form.wgRuleType === "cidr"
        ? "targetCidr"
        : "remoteAddr";

    setErrors((current) => ({ ...current, [field]: message }));
  };
  // Plan 152 「只开所选入口」: the picked option binds the rule to its entry
  // when the 线路分组 pills are shown and the chosen group lists only part of
  // that tunnel's entries. key "" = every entry the owner may use.
  const pickedEntryBinding = (): { key: string; label: string } | null => {
    if (form.mode === "wg_path" || form.tunnelId === null) return null;
    const pickedKey = tunnelPickerKey(formTunnelSections, form.tunnelId, formTunnelOptionKey)[0];
    const option = formTunnelSections.flatMap((section) => section.options).find((item) => item.key === pickedKey);

    if (!option) return null;
    const total = tunnels.find((tunnel) => tunnel.id === form.tunnelId)?.entryGroups?.length ?? 0;
    const listed = formTunnelSections.flatMap((section) => section.options).filter((item) => item.tunnel.id === form.tunnelId).length;

    if (showTunnelGroups && option.entryKey !== "default" && total > 1 && listed < total) {
      return { key: option.entryKey, label: option.entryLabel };
    }

    return { key: "", label: "" };
  };
  // Request field: omitted unless the user picked an option in this dialog,
  // so an edit never binds (or unbinds) a rule silently.
  const entryKeyField = (): { entryKey?: string } => {
    if (!entryTouched) return {};
    const binding = pickedEntryBinding();

    if (!binding) return {};
    if (binding.key) return { entryKey: binding.key };

    return isEdit ? { entryKey: "" } : {};
  };
  // Small hint under 选择隧道 (plan 152).
  const entryBindHint = ((): { bound: boolean; label: string } | null => {
    if (!modalOpen || form.mode === "wg_path" || form.tunnelId === null) return null;
    if (entryTouched) {
      const binding = pickedEntryBinding();

      return binding?.key ? { bound: true, label: binding.label } : null;
    }
    if (!isEdit) return null;
    if (editBinding) {
      const boundKey = JSON.stringify([form.tunnelId, editBinding.key]);
      const option = tunnelPickerSections.flatMap((section) => section.options).find((item) => item.key === boundKey);

      return { bound: true, label: option?.entryLabel || editBinding.label };
    }
    const total = tunnels.find((tunnel) => tunnel.id === form.tunnelId)?.entryGroups?.length ?? 0;
    // Only for the viewer's own rule: an admin's picker lists entries another
    // owner may not have, so "全部入口" could mislead there.
    const ownRule = !isAdmin || !form.userId || String(form.userId) === String(tokenUserId);

    return ownRule && showTunnelGroups && total > 1 ? { bound: false, label: "" } : null;
  })();
  // 「我自己的节点」: save, then follow the preparation on the tunnel exits.
  // Plan 163: remember a rule just created in the dialog so its tunnel group
  // opens when the refreshed list contains it.
  const armRevealCreatedForward = (id: number) => {
    revealForwardRef.current = {
      id,
      tunnelId: form.tunnelId ?? 0,
      userId: isAdmin && form.userId ? form.userId : tokenUserId,
      at: Date.now(),
    };
  };
  const submitChain = async () => {
    setSubmitLoading(true);
    setChainError("");
    setChainProgress("");
    try {
      const payload: Record<string, unknown> = {
        name: form.name,
        tunnelId: form.tunnelId,
        inPort: form.inPort,
        targetMode: "chain",
        chainLink: form.chainExternalId ? "" : (form.chainLink || "").trim(),
        // Plan 284: or one of the owner's 外部节点 (resolved by the panel).
        ...(form.chainExternalId ? { chainExternalId: form.chainExternalId } : {}),
        // Plan 250: VLESS Reality (default) or AnyTLS on the tunnel exits.
        chainInbound: form.chainInbound || "vless_reality_vision",
        mode: "gost",
        strategy: "fifo",
        maxConnections: form.maxConnections,
        maxClientIps: form.maxClientIps,
        trafficLimit: form.trafficLimit,
        expiryTime: form.expiryTime,
        ...entryKeyField(),
      };
      let res;

      if (isEdit) {
        payload.id = form.id;
        if (inIpTouched) payload.inIp = form.inIp || "";
        res = await updateChainForward(payload);
      } else {
        payload.inIp = form.inIp || undefined;
        payload.idempotencyKey = submitKeyRef.current;
        if (isAdmin && form.userId) payload.userId = form.userId;
        res = await createChainForward(payload);
      }
      if (res.code !== 0) {
        setChainError(res.msg || "操作失败");
        toast.error(res.msg || "操作失败");

        return;
      }
      const status = res.data as ChainStatus | undefined;

      if (!isEdit) armRevealCreatedForward(Number(status?.forwardId) || 0);

      if (!status?.chainId || !status.opStartedAt) {
        toast.success(isEdit ? "修改成功" : "创建成功");
        setModalOpen(false);
        await refreshForwardList(false);

        return;
      }
      chainCancelRef.current = false;
      setChainRunning(true);
      setChainProgress(status.progress || "正在准备出口…");
      const final = await waitChainOperation(
        status.chainId,
        status.opStartedAt,
        (current) => setChainProgress(current.progress || "正在处理…"),
        () => chainCancelRef.current,
      );

      setChainRunning(false);
      setChainProgress("");
      if (!final) {
        if (!chainCancelRef.current)
          setChainError("仍在后台处理，请稍后刷新转发列表查看结果");
        await refreshForwardList(false);

        return;
      }
      if (final.error || final.state === "failed") {
        setChainError(final.error || "操作失败");
        submitKeyRef.current = newSubmitKey();
        await refreshForwardList(false);

        return;
      }
      toast.success(isEdit ? "修改成功" : "创建成功");
      setModalOpen(false);
      await refreshForwardList(false);
    } catch {
      toast.error("操作失败");
    } finally {
      setChainRunning(false);
      setSubmitLoading(false);
    }
  };
  // 提交表单
  const handleSubmit = async () => {
    if (!validateForm()) return;

    // nftables 能否转发取决于入口与目标的地址类型（IPv4/IPv6），由后端按入口地址判断：
    // 无法转发时自动改用 gost，并在保存结果里提示。

    if (form.mode !== "wg_path" && form.targetMode === "chain") {
      await submitChain();

      return;
    }

    setSubmitLoading(true);
    try {
      const processedRemoteAddr = (
        form.mode === "wg_path" && form.wgRuleType === "cidr"
          ? form.targetCidr
          : form.remoteAddr
      )
        .split("\n")
        .map((addr) => addr.trim())
        .filter((addr) => addr)
        .join(",");
      // Plan 284: externalNodeId links the forward to a 外部节点 (0 clears it).
      const landingTarget = form.mode !== "wg_path" && form.targetMode === "node"
        ? { landingNodeId: form.landingNodeId, externalNodeId: 0 }
        : form.mode !== "wg_path" && form.targetMode === "external"
          ? { externalNodeId: form.externalNodeId, targetMode: "external" }
          : { externalNodeId: 0 };
      const addressCount = processedRemoteAddr.split(",").length;
      let res: { code: number; msg: string };

      if (isEdit) {
        const updateData = {
          id: form.id,
          name: form.name,
          tunnelId: form.tunnelId,
          inPort: form.inPort,
          ...(inIpTouched ? { inIp: form.inIp || "" } : {}),
          remoteAddr: form.targetMode && form.targetMode !== "manual" && form.mode !== "wg_path" ? "" : processedRemoteAddr,
          ...landingTarget,
          strategy: addressCount > 1 ? form.strategy : "fifo",
          maxConnections: form.maxConnections,
          maxClientIps: form.maxClientIps,
          trafficLimit: form.trafficLimit,
          expiryTime: form.expiryTime,
          mode: modeForOwner(form.mode, form.userId),
          wgPathId: form.wgPathId,
          wgRuleType: form.wgRuleType,
          sourceCidr: form.sourceCidr,
          targetCidr: form.targetCidr,
          snatEnabled: form.snatEnabled,
          ...entryKeyField(),
          ...(showLineAck
            ? { lineComplianceAck: form.lineComplianceAck === true }
            : {}),
        };

        res = await updateForward(updateData);
      } else {
        const createData: Record<string, unknown> = {
          name: form.name,
          tunnelId: form.tunnelId,
          inPort: form.inPort,
          inIp: form.inIp || undefined,
          remoteAddr: form.targetMode && form.targetMode !== "manual" && form.mode !== "wg_path" ? "" : processedRemoteAddr,
          ...landingTarget,
          strategy: addressCount > 1 ? form.strategy : "fifo",
          maxConnections: form.maxConnections,
          maxClientIps: form.maxClientIps,
          trafficLimit: form.trafficLimit,
          expiryTime: form.expiryTime,
          mode: modeForOwner(form.mode, form.userId),
          wgPathId: form.wgPathId,
          wgRuleType: form.wgRuleType,
          sourceCidr: form.sourceCidr,
          targetCidr: form.targetCidr,
          snatEnabled: form.snatEnabled,
          ...entryKeyField(),
        };

        if (isAdmin && form.userId) {
          createData.userId = form.userId;
        }
        // One key per dialog submission: a double click or client retry
        // cannot create the rule twice.
        createData.idempotencyKey = submitKeyRef.current;

        res = await createForward(createData);
      }
      if (res.code === 0) {
        if (!isEdit)
          armRevealCreatedForward(
            Number((res as { data?: { id?: number } }).data?.id) || 0,
          );
        const warningItems = Array.isArray((res as any).data?.warnings)
          ? (res as any).data.warnings
              .map((item: unknown) =>
                typeof item === "string" ? item.trim() : "",
              )
              .filter((item: string) => item)
          : [];

        warningItems.forEach((warning: string) => {
          toast(warning, {
            icon: "⚠️",
            duration: 5000,
          });
        });
        toast.success(isEdit ? "修改成功" : "创建成功");
        setModalOpen(false);
        await refreshForwardList(false);
      } else {
        const message = res.msg || "操作失败";

        setLandingTargetBackendError(message);
        toast.error(message);
      }
    } catch {
      toast.error("操作失败");
    } finally {
      setSubmitLoading(false);
    }
  };
  // 处理服务开关
  const handleServiceToggle = async (forward: Forward) => {
    if (forward.status !== 1 && forward.status !== 0) {
      toast.error("转发状态异常，无法操作");

      return;
    }
    if (togglingIds.has(forward.id)) return; // 防止狂点

    const targetState = !forward.serviceRunning;

    isTogglingRef.current = true;
    setTogglingIds((prev) => new Set(prev).add(forward.id)); // 开启此行的 Loading

    try {
      let res: { code: number; msg: string };

      if (targetState) {
        res = await resumeForwardService(forward.id);
      } else {
        res = await pauseForwardService(forward.id);
      }

      if (res.code === 0) {
        toast.success(targetState ? "服务已启动" : "服务已暂停");
        setForwards((prev) =>
          prev.map((f) =>
            f.id === forward.id
              ? {
                  ...f,
                  serviceRunning: targetState,
                  status: targetState ? 1 : 0,
                }
              : f,
          ),
        );
      } else {
        toast.error(res.msg || "操作失败");
      }
    } catch {
      toast.error("网络错误，操作失败");
    } finally {
      setTogglingIds((prev) => {
        const next = new Set(prev);

        next.delete(forward.id);

        return next;
      });
      isTogglingRef.current = false;
    }
  };
  // 诊断规则
  const handleDiagnose = async (forward: Forward) => {
    diagnosisAbortRef.current?.abort();
    const abortController = new AbortController();

    diagnosisAbortRef.current = abortController;
    setCurrentDiagnosisForward(forward);
    setDiagnosisModalOpen(true);
    setDiagnosisLoading(true);
    setDiagnosisProgress({
      total: 0,
      completed: 0,
      success: 0,
      failed: 0,
      timedOut: false,
    });
    setDiagnosisResult({
      forwardName: forward.name,
      timestamp: Date.now(),
      results: [],
    });
    try {
      let streamErrorMessage = "";
      const streamResult = await diagnoseForwardStream(
        forward.id,
        {
          onStart: (payload) => {
            const startForwardName =
              typeof payload.forwardName === "string" &&
              payload.forwardName.trim() !== ""
                ? payload.forwardName
                : forward.name;
            const startTotal = Number(payload.total);
            const startItems = Array.isArray(payload.items)
              ? (payload.items as ForwardDiagnosisResult["results"])
              : [];

            setDiagnosisResult((prev) => ({
              forwardName: startForwardName,
              timestamp: Date.now(),
              results: startItems.length > 0 ? startItems : prev?.results || [],
            }));
            if (Number.isFinite(startTotal) && startTotal >= 0) {
              setDiagnosisProgress((prev) => ({
                ...prev,
                total: startTotal,
              }));
            }
          },
          onItem: ({ index, result, progress }) => {
            setDiagnosisResult((prev) => {
              const base: ForwardDiagnosisResult = prev || {
                forwardName: forward.name,
                timestamp: Date.now(),
                results: [],
              };
              const nextResults = [...base.results];
              // The stream index is the placeholder's position from the
              // start event; the target may differ (e.g. the exit test
              // rotates targets), so prefer it (QA F22: stale 「诊断中」).
              const existingIndex =
                Number.isInteger(index) &&
                index >= 0 &&
                index < nextResults.length &&
                nextResults[index]?.diagnosing
                  ? index
                  : nextResults.findIndex(
                      (item) =>
                        item.description === result.description &&
                        item.nodeId === result.nodeId &&
                        item.targetIp === result.targetIp &&
                        item.targetPort === result.targetPort,
                    );

              if (existingIndex >= 0) {
                nextResults[existingIndex] = {
                  ...result,
                  diagnosing: false,
                };
              } else {
                nextResults.push({
                  ...result,
                  diagnosing: false,
                });
              }

              return {
                ...base,
                timestamp: Date.now(),
                results: nextResults,
              };
            });
            setDiagnosisProgress({
              total: progress.total,
              completed: progress.completed,
              success: progress.success,
              failed: progress.failed,
              timedOut: Boolean(progress.timedOut),
            });
          },
          onDone: (progress) => {
            setDiagnosisProgress({
              total: progress.total,
              completed: progress.completed,
              success: progress.success,
              failed: progress.failed,
              timedOut: Boolean(progress.timedOut),
            });
          },
          onError: (message) => {
            streamErrorMessage = message;
          },
        },
        abortController.signal,
      );

      if (streamResult.fallback) {
        const response = await diagnoseForward(forward.id);

        if (response.code === 0) {
          const resultData = response.data as ForwardDiagnosisResult;
          const successCount = resultData.results.filter(
            (r) => r.success,
          ).length;
          const failedCount = resultData.results.length - successCount;

          setDiagnosisResult(resultData);
          setDiagnosisProgress({
            total: resultData.results.length,
            completed: resultData.results.length,
            success: successCount,
            failed: failedCount,
            timedOut: false,
          });
        } else {
          toast.error(response.msg || "诊断失败");
          setDiagnosisResult(
            buildForwardDiagnosisFallbackResult({
              forwardName: forward.name,
              remoteAddr: forward.remoteAddr,
              description: "诊断失败",
              message: response.msg || "诊断过程中发生错误",
            }),
          );
          setDiagnosisProgress({
            total: 1,
            completed: 1,
            success: 0,
            failed: 1,
            timedOut: false,
          });
        }

        return;
      }
      if (streamErrorMessage) {
        toast.error(streamErrorMessage);
      }
      if (streamResult.timedOut) {
        toast.error("诊断超时（单条30秒 / 整体2分钟），已返回当前结果");
      }
    } catch {
      if (abortController.signal.aborted) {
        return;
      }
      toast.error("网络错误，请重试");
      setDiagnosisResult(
        buildForwardDiagnosisFallbackResult({
          forwardName: forward.name,
          remoteAddr: forward.remoteAddr,
          description: "网络错误",
          message: "无法连接到服务器",
        }),
      );
      setDiagnosisProgress({
        total: 1,
        completed: 1,
        success: 0,
        failed: 1,
        timedOut: false,
      });
    } finally {
      if (diagnosisAbortRef.current === abortController) {
        diagnosisAbortRef.current = null;
      }
      setDiagnosisLoading(false);
    }
  };
  // 格式化流量
  const formatFlow = (value: number): string => {
    if (value === 0) return "0 B";
    if (value < 1024) return value + " B";
    if (value < 1024 * 1024) return (value / 1024).toFixed(2) + " K";
    if (value < 1024 * 1024 * 1024)
      return (value / (1024 * 1024)).toFixed(2) + " M";
    if (value < 1024 * 1024 * 1024 * 1024)
      return (value / (1024 * 1024 * 1024)).toFixed(2) + " G";

    return (value / (1024 * 1024 * 1024 * 1024)).toFixed(2) + " T";
  };
  // 格式化带宽速度
  const formatSpeed = (bytesPerSecond: number): string => {
    if (bytesPerSecond === 0) return "0 B/s";
    const k = 1024;
    const sizes = ["B/s", "KB/s", "MB/s", "GB/s"];
    const i = Math.floor(Math.log(bytesPerSecond) / Math.log(k));

    return (
      parseFloat((bytesPerSecond / Math.pow(k, i)).toFixed(2)) + " " + sizes[i]
    );
  };
  // 格式化日期时间
  const formatDateTime = (timestamp: number): string => {
    if (!timestamp) return "-";
    const date = new Date(timestamp);

    return date.toLocaleString("zh-CN", {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
    });
  };
  // 显示地址列表弹窗
  const showAddressModal = (
    addressString: string,
    port: number | null,
    title: string,
  ) => {
    const action = resolveForwardAddressAction(addressString, port, title);

    if (action.type === "none") {
      return;
    }
    if (action.type === "copy") {
      copyToClipboard(action.text, action.label);

      return;
    }
    setAddressList(action.items);
    setAddressModalTitle(action.title);
    setAddressModalOpen(true);
  };
  // 复制到剪贴板
  const copyToClipboard = async (text: string, label: string = "内容") => {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
        toast.success(`已复制${label}`);
      } else {
        const textArea = document.createElement("textarea");

        textArea.value = text;
        textArea.style.position = "fixed";
        textArea.style.left = "-9999px";
        textArea.style.top = "0";
        document.body.appendChild(textArea);
        textArea.focus();
        textArea.select();
        try {
          document.execCommand("copy");
          toast.success(`已复制${label}`);
        } catch (err) {
          toast.error("复制失败");
        }
        document.body.removeChild(textArea);
      }
    } catch {
      toast.error("复制失败");
    }
  };
  // 复制地址
  const copyAddress = async (addressItem: ForwardAddressItem) => {
    try {
      setAddressList((prev) =>
        prev.map((item) =>
          item.id === addressItem.id ? { ...item, copying: true } : item,
        ),
      );
      await copyToClipboard(addressItem.address, "地址");
    } catch {
      toast.error("复制失败");
    } finally {
      setAddressList((prev) =>
        prev.map((item) =>
          item.id === addressItem.id ? { ...item, copying: false } : item,
        ),
      );
    }
  };
  // 复制所有地址
  const copyAllAddresses = async () => {
    if (addressList.length === 0) return;
    const allAddresses = addressList.map((item) => item.address).join("\n");

    await copyToClipboard(allAddresses, "所有地址");
  };
  // 导出规则数据
  const handleExport = () => {
    setSelectedTunnelForExport(null);
    setExportData("");
    setExportModalOpen(true);
  };
  // 执行导出
  const executeExport = () => {
    if (!selectedTunnelForExport) {
      toast.error("请选择要导出的隧道");

      return;
    }
    setExportLoading(true);
    try {
      // 获取要导出的规则列表
      const forwardsToExport = sortedForwards.filter(
        (forward) => forward.tunnelId === selectedTunnelForExport,
      );

      if (forwardsToExport.length === 0) {
        toast.error("所选隧道没有转发数据");
        setExportLoading(false);

        return;
      }
      // 格式化导出数据：remoteAddr|name|inPort
      const exportLines = forwardsToExport.map((forward) => {
        return `${forward.remoteAddr}|${forward.name}|${forward.inPort}`;
      });
      const exportText = exportLines.join("\n");

      setExportData(exportText);
    } catch {
      toast.error("导出失败");
    } finally {
      setExportLoading(false);
    }
  };
  // 复制导出数据
  const copyExportData = async () => {
    await copyToClipboard(exportData, "转发数据");
  };
  // 导入规则数据
  const handleImport = () => {
    setImportData("");
    setImportResults([]);
    setSelectedTunnelForImport(null);
    setImportModalOpen(true);
  };
  // 执行导入
  const executeImport = async () => {
    if (!importData.trim()) {
      toast.error("请输入要导入的数据");

      return;
    }
    if (!selectedTunnelForImport) {
      toast.error("请选择要导入的隧道");

      return;
    }
    setImportLoading(true);
    setImportResults([]);
    try {
      if (importFormat === "ny") {
        const parsedItems = parseNyFormatData(importData);

        if (parsedItems.length === 0) {
          toast.error("未解析到有效的ny格式数据");
          setImportLoading(false);

          return;
        }
        for (const item of parsedItems) {
          if (item.error) {
            setImportResults((prev) => [
              {
                line: item.line,
                success: false,
                message: item.error || "解析失败",
              },
              ...prev,
            ]);
            continue;
          }
          if (!item.parsed) {
            setImportResults((prev) => [
              {
                line: item.line,
                success: false,
                message: "解析失败",
              },
              ...prev,
            ]);
            continue;
          }
          const parsedNyItem = item.parsed;
          const nyForwardInput = convertNyItemToForwardInput(parsedNyItem);

          try {
            const response = await createForward({
              name: nyForwardInput.name,
              tunnelId: selectedTunnelForImport,
              inPort: nyForwardInput.inPort,
              remoteAddr: nyForwardInput.remoteAddr,
              strategy: nyForwardInput.strategy,
            });

            if (response.code === 0) {
              setImportResults((prev) => [
                {
                  line: item.line,
                  success: true,
                  message: `创建成功 (${parsedNyItem.dest.length}个目标)`,
                  forwardName: nyForwardInput.name,
                },
                ...prev,
              ]);
            } else {
              setImportResults((prev) => [
                {
                  line: item.line,
                  success: false,
                  message: response.msg || "创建失败",
                },
                ...prev,
              ]);
            }
          } catch {
            setImportResults((prev) => [
              {
                line: item.line,
                success: false,
                message: "网络错误，创建失败",
              },
              ...prev,
            ]);
          }
        }
      } else {
        const lines = importData
          .trim()
          .split("\n")
          .filter((line) => line.trim());

        for (let i = 0; i < lines.length; i++) {
          const line = lines[i].trim();
          const parts = line.split("|");

          if (parts.length < 2) {
            setImportResults((prev) => [
              {
                line,
                success: false,
                message: "格式错误：需要至少包含落地地址和转发名称",
              },
              ...prev,
            ]);
            continue;
          }
          const [remoteAddr, name, inPort] = parts;

          if (!remoteAddr.trim() || !name.trim()) {
            setImportResults((prev) => [
              {
                line,
                success: false,
                message: "落地地址和转发名称不能为空",
              },
              ...prev,
            ]);
            continue;
          }
          const addresses = remoteAddr.trim().split(",");
          const addressPattern = /^[^:]+:\d+$/;
          const isValidFormat = addresses.every((addr) =>
            addressPattern.test(addr.trim()),
          );

          if (!isValidFormat) {
            setImportResults((prev) => [
              {
                line,
                success: false,
                message:
                  "落地地址格式错误，应为 地址:端口 格式，多个地址用逗号分隔",
              },
              ...prev,
            ]);
            continue;
          }
          try {
            let portNumber: number | null = null;

            if (inPort && inPort.trim()) {
              const port = parseInt(inPort.trim());

              if (isNaN(port) || port < 1 || port > 65535) {
                setImportResults((prev) => [
                  {
                    line,
                    success: false,
                    message: "入口端口格式错误，应为1-65535之间的数字",
                  },
                  ...prev,
                ]);
                continue;
              }
              portNumber = port;
            }
            const response = await createForward({
              name: name.trim(),
              tunnelId: selectedTunnelForImport,
              inPort: portNumber,
              remoteAddr: remoteAddr.trim(),
              strategy: "fifo",
            });

            if (response.code === 0) {
              setImportResults((prev) => [
                {
                  line,
                  success: true,
                  message: "创建成功",
                  forwardName: name.trim(),
                },
                ...prev,
              ]);
            } else {
              setImportResults((prev) => [
                {
                  line,
                  success: false,
                  message: response.msg || "创建失败",
                },
                ...prev,
              ]);
            }
          } catch {
            setImportResults((prev) => [
              {
                line,
                success: false,
                message: "网络错误，创建失败",
              },
              ...prev,
            ]);
          }
        }
      }
      toast.success("导入执行完成");
      await refreshForwardList(false);
    } catch {
      toast.error("导入过程中发生错误");
    } finally {
      setImportLoading(false);
    }
  };
  // 获取状态显示
  const getStatusDisplay = (status: number) => {
    switch (status) {
      case 1:
        return { color: "success", text: "正常" };
      case 0:
        return { color: "warning", text: "暂停" };
      case -1:
        return { color: "danger", text: "异常" };
      default:
        return { color: "default", text: "未知" };
    }
  };
  // 获取策略显示
  const getStrategyDisplay = (strategy: string) => {
    switch (strategy) {
      case "fifo":
        return { color: "primary", text: "主备" };
      case "round":
        return { color: "success", text: "轮询" };
      case "rand":
        return { color: "warning", text: "随机" };
      default:
        return { color: "default", text: "未知" };
    }
  };
  // 获取地址数量
  const getAddressCount = (addressString: string): number => {
    if (!addressString) return 0;
    const addresses = addressString
      .split("\n")
      .map((addr) => addr.trim())
      .filter((addr) => addr);

    return addresses.length;
  };
  // 处理拖拽结束
  const handleDragEnd = async (event: DragEndEvent) => {
    const { active, over } = event;

    if (!active || !over || active.id === over.id) return;
    const activeGroup = parseTunnelGroupSortableId(active.id);
    const overGroup = parseTunnelGroupSortableId(over.id);

    if (activeGroup && overGroup) {
      if (compactMode || !groupPreferenceHydrated) {
        return;
      }
      if (activeGroup.userId !== overGroup.userId) {
        return;
      }
      const userIdKey = activeGroup.userId.toString();
      const currentOrder = sanitizedGroupOrderMap[userIdKey] || [];
      const oldIndex = currentOrder.indexOf(activeGroup.tunnelKey);
      const newIndex = currentOrder.indexOf(overGroup.tunnelKey);

      if (oldIndex < 0 || newIndex < 0 || oldIndex === newIndex) {
        return;
      }
      const moved = arrayMove(currentOrder, oldIndex, newIndex);
      const nextOrderMap: ForwardGroupOrderMap = {
        ...groupOrderMap,
        [userIdKey]: mergeVisibleGroupOrder(
          groupOrderMap[userIdKey] || [],
          moved,
        ),
      };

      setGroupOrderMap(nextOrderMap);
      persistGroupOrderToLocal(nextOrderMap);
      void persistGroupOrderToGlobal(nextOrderMap);

      return;
    }
    // 确保 forwardOrder 存在且有效
    if (!forwardOrder || forwardOrder.length === 0) return;
    const activeId = Number(active.id);
    const overId = Number(over.id);

    // 检查 ID 是否有效
    if (isNaN(activeId) || isNaN(overId)) return;
    const activeForward = forwards.find((forward) => forward.id === activeId);
    const overForward = forwards.find((forward) => forward.id === overId);
    const activeUserId = activeForward?.userId ?? 0;
    const overUserId = overForward?.userId ?? 0;
    const activeTunnelGroupKey = buildForwardTunnelGroupKey(
      activeForward?.tunnelName,
    );
    const overTunnelGroupKey = buildForwardTunnelGroupKey(
      overForward?.tunnelName,
    );

    // 非精简模式仅允许在同一用户+隧道分组内拖拽，避免混排
    if (!compactMode) {
      if (
        activeUserId !== overUserId ||
        activeTunnelGroupKey !== overTunnelGroupKey
      ) {
        return;
      }
    }
    let oldIndex: number;
    let newIndex: number;
    let currentOrder: number[];

    if (compactMode) {
      currentOrder = sortedForwards.map((f) => f.id);
      oldIndex = currentOrder.indexOf(activeId);
      newIndex = currentOrder.indexOf(overId);
    } else {
      currentOrder = forwardOrder;
      oldIndex = forwardOrder.indexOf(activeId);
      newIndex = forwardOrder.indexOf(overId);
    }
    if (oldIndex !== -1 && newIndex !== -1 && oldIndex !== newIndex) {
      const newOrder = arrayMove(currentOrder, oldIndex, newIndex);

      if (!compactMode) {
        setForwardOrder(newOrder);
        saveOrder(FORWARD_ORDER_KEY, newOrder);
      }
      // 持久化到数据库
      try {
        const forwardsToUpdate = newOrder.map((id, index) => ({
          id,
          inx: index,
        }));
        const response = await updateForwardOrder({
          forwards: forwardsToUpdate,
        });

        if (response.code === 0) {
          // 更新本地数据中的 inx 字段
          setForwards((prev) =>
            prev.map((forward) => {
              const updatedForward = forwardsToUpdate.find(
                (f) => f.id === forward.id,
              );

              if (updatedForward) {
                return { ...forward, inx: updatedForward.inx };
              }

              return forward;
            }),
          );
        } else {
          toast.error("保存排序失败：" + (response.msg || "未知错误"));
        }
      } catch {
        toast.error("保存排序失败，请重试");
      }
    }
  };
  const toggleSelect = (id: number) => {
    const newSet = new Set(selectedIds);

    if (newSet.has(id)) {
      newSet.delete(id);
    } else {
      newSet.add(id);
    }
    setSelectedIds(newSet);
  };
  const deselectAll = () => {
    setSelectedIds(new Set());
  };
  const handleBatchDelete = async () => {
    if (selectedIds.size === 0) return;
    setBatchDeleteLoading(true);
    setBatchProgress({
      active: true,
      label: `正在删除 ${selectedIds.size} 条转发...`,
      percent: 30,
    });
    try {
      const outcome = await executeForwardBatchDelete(Array.from(selectedIds));

      if (outcome.toastVariant === "success") {
        toast.success(outcome.toastMessage);
      } else {
        toast.error(outcome.toastMessage);
      }
      if (outcome.shouldRefresh) {
        setBatchProgress({
          active: true,
          label: outcome.progressLabel || "正在刷新转发列表...",
          percent: outcome.progressPercent ?? 75,
        });
        setSelectedIds(new Set());
        setSelectMode(false);
        if (outcome.closeDeleteModal) {
          setBatchDeleteModalOpen(false);
        }
        await refreshForwardList(false);
      }
    } finally {
      setBatchProgress({ active: false, label: "", percent: 0 });
      setBatchDeleteLoading(false);
    }
  };
  const handleBatchResetTraffic = async () => {
    const selectedLocalIds = Array.from(selectedIds);

    if (selectedLocalIds.length === 0) {
      toast.error("请选择转发进行归零");
      setBatchResetTrafficModalOpen(false);

      return;
    }
    setBatchResetTrafficLoading(true);
    try {
      const res = await batchResetForward(selectedLocalIds);

      if (res.code === 0) {
        const successCount =
          (res.data as any)?.filter((r: { success: boolean }) => r.success)
            .length || 0;

        toast.success(
          `已成功归零 ${successCount}/${selectedLocalIds.length} 条转发的流量统计`,
        );
        setBatchResetTrafficModalOpen(false);
        setSelectMode(false);
        setSelectedIds(new Set());
        await refreshForwardList(false);
      } else {
        toast.error(res.msg || "批量归零失败");
      }
    } catch {
      toast.error("网络错误，请重试");
    } finally {
      setBatchResetTrafficLoading(false);
    }
  };
  const handleBatchPause = async () => {
    if (selectedIds.size === 0) return;
    setBatchPauseLoading(true);
    setBatchProgress({
      active: true,
      label: `正在停用 ${selectedIds.size} 条转发...`,
      percent: 30,
    });
    try {
      const outcome = await executeForwardBatchToggleService(
        Array.from(selectedIds),
        false,
      );

      if (outcome.toastVariant === "success") {
        toast.success(outcome.toastMessage);
      } else {
        toast.error(outcome.toastMessage);
      }
      if (outcome.shouldRefresh) {
        setBatchProgress({
          active: true,
          label: outcome.progressLabel || "正在刷新转发列表...",
          percent: outcome.progressPercent ?? 75,
        });
        setSelectedIds(new Set());
        setSelectMode(false);
        await refreshForwardList(false);
      }
    } finally {
      setBatchProgress({ active: false, label: "", percent: 0 });
      setBatchPauseLoading(false);
    }
  };
  const handleBatchResume = async () => {
    if (selectedIds.size === 0) return;
    setBatchResumeLoading(true);
    setBatchProgress({
      active: true,
      label: `正在启用 ${selectedIds.size} 条转发...`,
      percent: 30,
    });
    try {
      const outcome = await executeForwardBatchToggleService(
        Array.from(selectedIds),
        true,
      );

      if (outcome.toastVariant === "success") {
        toast.success(outcome.toastMessage);
      } else {
        toast.error(outcome.toastMessage);
      }
      if (outcome.shouldRefresh) {
        setBatchProgress({
          active: true,
          label: outcome.progressLabel || "正在刷新转发列表...",
          percent: outcome.progressPercent ?? 75,
        });
        setSelectedIds(new Set());
        setSelectMode(false);
        await refreshForwardList(false);
      }
    } finally {
      setBatchProgress({ active: false, label: "", percent: 0 });
      setBatchResumeLoading(false);
    }
  };
  const handleBatchRedeploy = async () => {
    if (selectedIds.size === 0) return;
    setBatchRedeployLoading(true);
    setBatchProgress({
      active: true,
      label: `正在重新下发 ${selectedIds.size} 条转发...`,
      percent: 30,
    });
    try {
      const outcome = await executeForwardBatchRedeploy(
        Array.from(selectedIds),
      );

      if (outcome.toastVariant === "success") {
        toast.success(outcome.toastMessage);
      } else {
        toast.error(outcome.toastMessage);
      }
      if (outcome.shouldRefresh) {
        setBatchProgress({
          active: true,
          label: outcome.progressLabel || "正在刷新转发列表...",
          percent: outcome.progressPercent ?? 75,
        });
        setSelectedIds(new Set());
        setSelectMode(false);
        await refreshForwardList(false);
      }
    } finally {
      setBatchProgress({ active: false, label: "", percent: 0 });
      setBatchRedeployLoading(false);
    }
  };
  const handleBatchChangeTunnel = async () => {
    if (selectedIds.size === 0 || !batchTargetTunnelId) return;
    setBatchChangeTunnelLoading(true);
    setBatchProgress({
      active: true,
      label: `正在为 ${selectedIds.size} 条转发切换隧道...`,
      percent: 30,
    });
    try {
      const outcome = await executeForwardBatchChangeTunnel(
        Array.from(selectedIds),
        batchTargetTunnelId,
      );

      if (outcome.toastVariant === "success") {
        toast.success(outcome.toastMessage);
      } else {
        toast.error(outcome.toastMessage);
      }
      if (outcome.shouldRefresh) {
        setBatchProgress({
          active: true,
          label: outcome.progressLabel || "正在刷新转发列表...",
          percent: outcome.progressPercent ?? 75,
        });
        setSelectedIds(new Set());
        setSelectMode(false);
        if (outcome.closeChangeTunnelModal) {
          setBatchChangeTunnelModalOpen(false);
        }
        if (outcome.resetTargetTunnel) {
          setBatchTargetTunnelId(null);
        }
        await refreshForwardList(false);
      }
    } finally {
      setBatchProgress({ active: false, label: "", percent: 0 });
      setBatchChangeTunnelLoading(false);
    }
  };
  // 传感器配置 - 使用默认配置避免错误
  const sensors = useSensors(
    useSensor(MouseSensor, {
      activationConstraint: {
        distance: 8,
      },
    }),
    useSensor(TouchSensor, {
      activationConstraint: {
        delay: 250,
        tolerance: 8,
      },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );
  // 根据排序顺序获取规则列表
  const orderedForwards = useMemo((): Forward[] => {
    // 确保 forwards 数组存在且有效
    if (!forwards || forwards.length === 0) {
      return [];
    }
    let filteredForwards = forwards;

    if (searchParams.userId !== "all") {
      const targetUserId = parseInt(searchParams.userId);

      filteredForwards = filteredForwards.filter(
        (f) => f.userId === targetUserId || (targetUserId === 0 && !f.userId),
      );
    }
    if (searchParams.tunnelId !== "all") {
      const targetTunnelId = parseInt(searchParams.tunnelId);

      filteredForwards = filteredForwards.filter(
        (f) => f.tunnelId === targetTunnelId,
      );
    }
    // 限速规则筛选 (plan 170: retired; the filter is never set any more)
    if (searchParams.speedLimitId !== undefined) {
      if (searchParams.speedLimitId === -1) {
        // 不限速（speedId 为 null 或 undefined）
        filteredForwards = filteredForwards.filter(
          (f) => f.speedId === null || f.speedId === undefined,
        );
      } else {
        // 特定限速规则
        filteredForwards = filteredForwards.filter(
          (f) => f.speedId === searchParams.speedLimitId,
        );
      }
    }
    if (searchParams.name.trim()) {
      const lowerName = searchParams.name.toLowerCase();

      filteredForwards = filteredForwards.filter(
        (f) => f.name && f.name.toLowerCase().includes(lowerName),
      );
    }
    // 工具栏搜索框过滤（支持搜索规则名称、入口端口、落地地址、落地端口）
    if (searchKeyword.trim()) {
      const lowerKeyword = searchKeyword.toLowerCase();
      const keywordPort = parseInt(searchKeyword.trim());

      filteredForwards = filteredForwards.filter((f) => {
        // 规则名称模糊匹配
        const nameMatch = f.name && f.name.toLowerCase().includes(lowerKeyword);
        // 入口端口精确匹配
        const inPortMatch = !isNaN(keywordPort) && f.inPort === keywordPort;
        // 落地地址模糊匹配
        const remoteAddrMatch =
          f.remoteAddr && f.remoteAddr.toLowerCase().includes(lowerKeyword);
        // 落地端口精确匹配（从 remoteAddr 中提取端口）
        const remotePortMatch = (() => {
          if (isNaN(keywordPort) || !f.remoteAddr) return false;
          // 从 remoteAddr 中提取最后一个端口号（支持多个地址的情况）
          const remotePort = f.remoteAddr.split(",")[0].match(/:(\d+)$/)?.[1];

          return remotePort && parseInt(remotePort) === keywordPort;
        })();

        return nameMatch || inPortMatch || remoteAddrMatch || remotePortMatch;
      });
    }
    if (searchParams.inPort.trim()) {
      const targetPort = parseInt(searchParams.inPort.trim());

      if (!isNaN(targetPort)) {
        filteredForwards = filteredForwards.filter(
          (f) => f.inPort === targetPort,
        );
      }
    }
    if (searchParams.remoteAddr.trim()) {
      const lowerAddr = searchParams.remoteAddr.toLowerCase();

      filteredForwards = filteredForwards.filter(
        (f) => f.remoteAddr && f.remoteAddr.toLowerCase().includes(lowerAddr),
      );
    }
    // 确保过滤后的规则列表有效
    if (!filteredForwards || filteredForwards.length === 0) {
      return [];
    }
    // 优先使用数据库中的 inx 字段进行排序
    const sortedByDb = [...filteredForwards].sort((a, b) => {
      const aInx = a.inx ?? 0;
      const bInx = b.inx ?? 0;

      if (aInx !== bInx) {
        return aInx - bInx;
      }

      return (a.id ?? 0) - (b.id ?? 0);
    });

    // 如果数据库中没有排序信息，则使用本地存储的顺序
    if (
      forwardOrder &&
      forwardOrder.length > 0 &&
      sortedByDb.every((f) => f.inx === undefined || f.inx === 0)
    ) {
      const forwardMap = new Map(filteredForwards.map((f) => [f.id, f]));
      const localSortedForwards: Forward[] = [];

      forwardOrder.forEach((id) => {
        const forward = forwardMap.get(id);

        if (forward) {
          localSortedForwards.push(forward);
        }
      });
      // 添加不在排序列表中的规则（新添加的）
      filteredForwards.forEach((forward) => {
        if (!forwardOrder.includes(forward.id)) {
          localSortedForwards.push(forward);
        }
      });

      return localSortedForwards;
    }

    return sortedByDb;
  }, [forwards, forwardOrder, searchParams, searchKeyword]);
  const availableGroupData = useMemo(
    () => buildAvailableGroupData(forwards),
    [forwards],
  );
  const sanitizedGroupOrderMap = useMemo(
    () =>
      sanitizeGroupOrderMap(
        groupOrderMap,
        availableGroupData.availableTunnelKeysByUser,
      ),
    [groupOrderMap, availableGroupData],
  );
  const sanitizedExpandedTunnelGroups = useMemo(
    () =>
      sanitizeGroupExpandedMap(
        expandedTunnelGroups,
        availableGroupData.availableCollapseKeys,
      ),
    [expandedTunnelGroups, availableGroupData],
  );

  // The sanitized maps are only used for display. Opening the page never writes
  // preferences back (no global config write, and groups hidden by paging or
  // filters keep their stored order); only drag / collapse actions save.
  const groupedForwards = useMemo((): ForwardUserGroup[] => {
    if (orderedForwards.length === 0) {
      return [];
    }
    type MutableForwardUserGroup = {
      userId: number;
      userName: string;
      tunnelMap: Map<string, ForwardTunnelGroup>;
    };
    const userGroupMap = new Map<number, MutableForwardUserGroup>();

    orderedForwards.forEach((forward) => {
      const userId = forward.userId ?? 0;
      const rawUserName = normalizeForwardUserName(forward.userName);
      const userName =
        forward.userRemark && forward.userRemark.trim()
          ? forward.userRemark.trim()
          : rawUserName;
      const tunnelName = normalizeForwardTunnelName(forward.tunnelName);
      const tunnelKey = buildForwardTunnelGroupKey(forward.tunnelName);
      let existingGroup = userGroupMap.get(userId);

      if (!existingGroup) {
        existingGroup = {
          userId,
          userName,
          tunnelMap: new Map<string, ForwardTunnelGroup>(),
        };
        userGroupMap.set(userId, existingGroup);
      } else if (
        existingGroup.userName === UNKNOWN_FORWARD_USER_NAME &&
        userName !== UNKNOWN_FORWARD_USER_NAME
      ) {
        existingGroup.userName = userName;
      }
      const existingTunnelGroup = existingGroup.tunnelMap.get(tunnelKey);

      if (!existingTunnelGroup) {
        existingGroup.tunnelMap.set(tunnelKey, {
          tunnelKey,
          tunnelName,
          tunnelTrafficRatio: normalizeTunnelTrafficRatio(
            forward.tunnelTrafficRatio,
          ),
          items: [forward],
        });

        return;
      }
      existingTunnelGroup.items.push(forward);
      if (
        existingTunnelGroup.tunnelName === UNCATEGORIZED_FORWARD_TUNNEL_NAME &&
        tunnelName !== UNCATEGORIZED_FORWARD_TUNNEL_NAME
      ) {
        existingTunnelGroup.tunnelName = tunnelName;
      }
      if (
        normalizeTunnelTrafficRatio(existingTunnelGroup.tunnelTrafficRatio) ===
          1 &&
        normalizeTunnelTrafficRatio(forward.tunnelTrafficRatio) !== 1
      ) {
        existingTunnelGroup.tunnelTrafficRatio = normalizeTunnelTrafficRatio(
          forward.tunnelTrafficRatio,
        );
      }
    });
    const groups = Array.from(userGroupMap.values()).map((group) => {
      const tunnels = Array.from(group.tunnelMap.values());
      const tunnelOrder = sanitizedGroupOrderMap[group.userId.toString()] || [];
      const tunnelOrderIndex = new Map<string, number>();

      tunnelOrder.forEach((key, index) => {
        tunnelOrderIndex.set(key, index);
      });
      tunnels.sort((a, b) => {
        const aIndex = tunnelOrderIndex.get(a.tunnelKey);
        const bIndex = tunnelOrderIndex.get(b.tunnelKey);

        if (aIndex !== undefined || bIndex !== undefined) {
          if (aIndex === undefined) {
            return 1;
          }
          if (bIndex === undefined) {
            return -1;
          }

          return aIndex - bIndex;
        }
        const nameCompare = compareForwardTunnelNameAsc(
          a.tunnelName,
          b.tunnelName,
        );

        if (nameCompare !== 0) {
          return nameCompare;
        }

        return compareForwardTunnelNameAsc(a.tunnelKey, b.tunnelKey);
      });

      return {
        userId: group.userId,
        userName: group.userName,
        tunnels,
      };
    });

    groups.sort((a, b) => {
      if (isAdmin && tokenUserId !== null) {
        const aIsSelf = a.userId === tokenUserId;
        const bIsSelf = b.userId === tokenUserId;

        if (aIsSelf !== bIsSelf) {
          return aIsSelf ? -1 : 1;
        }
      }
      const nameCompare = compareForwardUserNameAsc(a.userName, b.userName);

      if (nameCompare !== 0) {
        return nameCompare;
      }

      return a.userId - b.userId;
    });

    return groups;
  }, [orderedForwards, isAdmin, tokenUserId, sanitizedGroupOrderMap]);

  const sortedForwards = useMemo(() => {
    if (compactMode) {
      return orderedForwards;
    }

    return groupedForwards.flatMap((group) =>
      group.tunnels.flatMap((tunnel) => tunnel.items),
    );
  }, [compactMode, orderedForwards, groupedForwards]);
  const forwardTotal = sortedForwards.length;
  const paginatedForwards = useMemo(() => {
    const start = (forwardPage - 1) * forwardPageSize;

    return sortedForwards.slice(start, start + forwardPageSize);
  }, [sortedForwards, forwardPage, forwardPageSize]);

  useEffect(() => {
    const maxPage = Math.ceil(forwardTotal / forwardPageSize);

    if (forwardPage > maxPage && maxPage > 0) setForwardPage(1);
  }, [forwardTotal, forwardPageSize, forwardPage]);

  const paginationUI = (
    <div className="flex flex-wrap items-center justify-center gap-2 mt-4 mb-4">
      <Button
        className="min-w-8 px-2"
        isDisabled={forwardPage === 1}
        size="sm"
        variant="flat"
        onPress={() => setForwardPage((p) => Math.max(1, p - 1))}
      >
        {"<"}
      </Button>
      {(() => {
        const totalPages = Math.ceil(forwardTotal / forwardPageSize);
        const pages = [];

        if (totalPages <= 7) {
          for (let i = 1; i <= totalPages; i++) pages.push(i);
        } else {
          pages.push(1);
          if (forwardPage > 3) pages.push("...");
          const start = Math.max(2, forwardPage - 1);
          const end = Math.min(totalPages - 1, forwardPage + 1);

          for (let i = start; i <= end; i++) pages.push(i);
          if (forwardPage < totalPages - 2) pages.push("...");
          pages.push(totalPages);
        }

        return pages.map((p, idx) =>
          typeof p === "string" ? (
            <span key={"e" + idx} className="text-default-400 text-sm px-1">
              {p}
            </span>
          ) : (
            <Button
              key={p}
              color={p === forwardPage ? "primary" : "default"}
              size="sm"
              variant={p === forwardPage ? "solid" : "flat"}
              onPress={() => setForwardPage(p)}
            >
              {p}
            </Button>
          ),
        );
      })()}
      <Button
        className="min-w-8 px-2"
        isDisabled={forwardPage >= Math.ceil(forwardTotal / forwardPageSize)}
        size="sm"
        variant="flat"
        onPress={() =>
          setForwardPage((p) =>
            Math.min(Math.ceil(forwardTotal / forwardPageSize), p + 1),
          )
        }
      >
        {">"}
      </Button>
      {/* <span className="text-default-400 text-sm ml-2">每页</span> */}
      <select
        className="text-sm border border-input rounded px-2 py-1 bg-background"
        value={forwardPageSize}
        onChange={(e) => {
          setForwardPageSize(Number(e.target.value));
          setForwardPage(1);
        }}
      >
        <option value={10}>10</option>
        <option value={50}>50</option>
        <option value={100}>100</option>
      </select>
      <span className="text-default-400 text-sm">条</span>
    </div>
  );

  // 分组视图分页
  const groupTotal = groupedForwards.length;
  const paginatedGroupedForwards = useMemo(() => {
    const start = (groupPage - 1) * groupPageSize;

    return groupedForwards.slice(start, start + groupPageSize);
  }, [groupedForwards, groupPage, groupPageSize]);

  useEffect(() => {
    const maxPage = Math.ceil(groupTotal / groupPageSize);

    if (groupPage > maxPage && maxPage > 0) setGroupPage(1);
  }, [groupTotal, groupPageSize, groupPage]);

  const groupPaginationUI = (
    <div className="flex flex-wrap items-center justify-center gap-2 mt-4 mb-4">
      <Button
        className="min-w-8 px-2"
        isDisabled={groupPage === 1}
        size="sm"
        variant="flat"
        onPress={() => setGroupPage((p) => Math.max(1, p - 1))}
      >
        {"<"}
      </Button>
      {(() => {
        const totalPages = Math.ceil(groupTotal / groupPageSize);
        const pages = [];

        if (totalPages <= 7) {
          for (let i = 1; i <= totalPages; i++) pages.push(i);
        } else {
          pages.push(1);
          if (groupPage > 3) pages.push("...");
          const start = Math.max(2, groupPage - 1);
          const end = Math.min(totalPages - 1, groupPage + 1);

          for (let i = start; i <= end; i++) pages.push(i);
          if (groupPage < totalPages - 2) pages.push("...");
          pages.push(totalPages);
        }

        return pages.map((p, idx) =>
          typeof p === "string" ? (
            <span key={"e" + idx} className="text-default-400 text-sm px-1">
              {p}
            </span>
          ) : (
            <Button
              key={p}
              color={p === groupPage ? "primary" : "default"}
              size="sm"
              variant={p === groupPage ? "solid" : "flat"}
              onPress={() => setGroupPage(p)}
            >
              {p}
            </Button>
          ),
        );
      })()}
      <Button
        className="min-w-8 px-2"
        isDisabled={groupPage >= Math.ceil(groupTotal / groupPageSize)}
        size="sm"
        variant="flat"
        onPress={() =>
          setGroupPage((p) =>
            Math.min(Math.ceil(groupTotal / groupPageSize), p + 1),
          )
        }
      >
        {">"}
      </Button>
      {/* <span className="text-default-400 text-sm ml-2">每页</span> */}
      <select
        className="text-sm border border-input rounded px-2 py-1 bg-background"
        value={groupPageSize}
        onChange={(e) => {
          setGroupPageSize(Number(e.target.value));
          setGroupPage(1);
        }}
      >
        <option value={5}>5</option>
        <option value={10}>10</option>
        <option value={20}>20</option>
      </select>
      <span className="text-default-400 text-sm">个分组</span>
    </div>
  );

  const sortableForwardIds = useMemo(
    () => sortedForwards.map((f) => f.id).filter((id) => id > 0),
    [sortedForwards],
  );
  const selectAll = () => {
    const allIds = sortedForwards.map((f) => f.id);

    setSelectedIds(new Set(allIds));
  };
  const isAllSelected = useMemo(() => {
    return (
      sortedForwards &&
      sortedForwards.length > 0 &&
      selectedIds.size === sortedForwards.length
    );
  }, [sortedForwards, selectedIds]);
  const handleSelectAllToggle = (isSelected: boolean) => {
    if (isSelected) {
      const allIds = sortedForwards.map((f) => f.id);

      setSelectedIds(new Set(allIds));
    } else {
      setSelectedIds(new Set());
    }
  };
  // Plan 163: groups are collapsed unless the user opened them (saved per
  // user). While a filter is active every shown group is open and clicks only
  // apply to that filter session. Plan 175: an admin picking a user alone is
  // not filter mode (keyword / name / tunnel / port / 落地 / speed are, also
  // combined with a user pick).
  const groupFilterActive = activeFilterCount - (userPickActive ? 1 : 0) > 0;
  const groupFilterSignature = groupFilterActive
    ? JSON.stringify([searchParams, searchKeyword.trim()])
    : "";

  useEffect(() => {
    setFilterClosedGroups((prev) => (prev.size === 0 ? prev : new Set()));
  }, [groupFilterSignature]);
  // Plan 173: accordion — outside filter mode at most one group is open
  // (page-wide, admin view across users too). The map holds at most one key.
  // Plan 289: in component memory only — every visit starts collapsed.
  const savedOpenTunnelGroupKey = useMemo((): string | null => {
    for (const group of groupedForwards) {
      for (const tunnel of group.tunnels) {
        const key = buildTunnelGroupCollapseKey(group.userId, tunnel.tunnelKey);

        if (sanitizedExpandedTunnelGroups[key] === true) return key;
      }
    }

    return null;
  }, [groupedForwards, sanitizedExpandedTunnelGroups]);
  const openTunnelGroupKey = jumpOpenKey ?? savedOpenTunnelGroupKey;
  const isTunnelGroupExpanded = (collapseKey: string): boolean =>
    groupFilterActive
      ? !filterClosedGroups.has(collapseKey)
      : collapseKey === openTunnelGroupKey;
  const saveOpenTunnelGroup = (collapseKey: string | null) => {
    const savedKeys = Object.keys(expandedTunnelGroups).filter(
      (key) => expandedTunnelGroups[key] === true,
    );

    if (
      collapseKey === null
        ? savedKeys.length === 0
        : savedKeys.length === 1 && savedKeys[0] === collapseKey
    ) {
      return;
    }
    const nextExpandedMap: ForwardGroupExpandedMap =
      collapseKey === null ? {} : { [collapseKey]: true };

    setExpandedTunnelGroups(nextExpandedMap);
  };
  const queueTunnelGroupScroll = (
    collapseKey: string,
    open: boolean,
    toTop: boolean,
    anchor: boolean,
  ) => {
    pendingGroupScrollRef.current = buildPendingGroupScroll(
      collapseKey,
      open,
      toTop,
      anchor,
    );
    setGroupScrollSeq((seq) => seq + 1);
  };
  const toggleTunnelGroupCollapsed = (userId: number, tunnelKey: string) => {
    const collapseKey = buildTunnelGroupCollapseKey(userId, tunnelKey);

    if (groupFilterActive) {
      // Filter mode is unchanged: every match open, clicks only for this
      // filter session, no accordion and no scroll to the top.
      queueTunnelGroupScroll(
        collapseKey,
        filterClosedGroups.has(collapseKey),
        false,
        true,
      );
      setFilterClosedGroups((prev) => {
        const next = new Set(prev);

        if (!next.delete(collapseKey)) next.add(collapseKey);

        return next;
      });

      return;
    }
    const open = collapseKey !== openTunnelGroupKey;

    queueTunnelGroupScroll(collapseKey, open, true, true);
    // A click ends a jump-opened group (plan 164); the click is saved.
    setJumpOpenKey(null);
    saveOpenTunnelGroup(open ? collapseKey : null);
  };

  // Plan 173: runs once after a header / footer click (or a reveal) has been
  // rendered — no scroll listeners. First keep the tapped header where it was
  // (a long group above may just have collapsed), then scroll an opened group
  // so its header sits at the top; a closed one only if it left the screen.
  useLayoutEffect(() => {
    const pending = pendingGroupScrollRef.current;

    if (!pending) return;
    pendingGroupScrollRef.current = null;
    settleGroupScroll(pending);
  }, [groupScrollSeq]);

  // Plan 164: 「线路机不合规 N 条」 cycles through the flagged rules in the
  // order they are shown; hidden counts those a filter hides right now.
  // Plan 180 r2: 「规则最优已关闭 N 条」 works the same way (kind ruleBest).
  const jumps = useMemo(() => {
    const build = (flagged: (forward: Forward) => boolean) => {
      const order = sortedForwards.filter(flagged);
      const hidden = forwards.filter(flagged).length - order.length;

      return { order, hidden, flagged };
    };

    return {
      line: build((forward) => Boolean(forward.lineNonCompliant)),
      ruleBest: build((forward) => Boolean(forward.ruleBestOff)),
    };
  }, [sortedForwards, forwards]);
  const lineJump = jumps.line;
  const lineJumpPosition =
    lineJump.order.findIndex((forward) => forward.id === lineJumpId) + 1;
  const ruleBestJumpPosition =
    jumps.ruleBest.order.findIndex((forward) => forward.id === ruleBestJumpId) +
    1;
  const handleJump = (kind: JumpKind) => {
    const jump = jumps[kind];

    if (jump.order.length + jump.hidden === 0) return;
    if (jump.hidden > 0) {
      // A filter (or the 所属用户 picker) hides some of them: show the rules
      // again; the target is picked once the list shows all of them.
      const keepUser =
        searchParams.userId === "all" ||
        forwards.every(
          (forward) =>
            !jump.flagged(forward) ||
            String(forward.userId ?? 0) === searchParams.userId,
        );

      setSearchParams({
        name: "",
        userId: keepUser ? searchParams.userId : "all",
        tunnelId: "all",
        speedLimitId: undefined,
        inPort: "",
        remoteAddr: "",
      });
      setSearchKeyword("");
    }
    lineJumpPendingRef.current = {
      afterId: kind === "ruleBest" ? ruleBestJumpId : lineJumpId,
      at: Date.now(),
      kind,
    };
    setLineJumpSeq((seq) => seq + 1);
  };
  const handleLineJump = () => handleJump("line");
  const handleRuleBestJump = () => handleJump("ruleBest");
  // Plan 429: 「全部重新开启」 = 「重新开启转发最优」 on every auto-off rule.
  const [ruleBestAllOpen, setRuleBestAllOpen] = useState(false);
  const [ruleBestAllBusy, setRuleBestAllBusy] = useState(false);
  const confirmRuleBestReenableAll = async () => {
    setRuleBestAllBusy(true);
    try {
      const res = await reenableAllRuleBest();

      if (res.code === 0) {
        const data = (res.data || {}) as { done?: number; failed?: number };
        const done = Number(data.done) || 0;
        const failed = Number(data.failed) || 0;

        if (failed > 0) {
          toast.error(`已重新开启 ${done} 条，${failed} 条失败`);
        } else {
          toast.success(`已重新开启 ${done} 条`);
        }
        setRuleBestAllOpen(false);
        window.dispatchEvent(new Event(RULE_BEST_OFF_CHANGED));
      } else {
        toast.error(res.msg || "重新开启失败");
      }
    } catch {
      toast.error("重新开启失败");
    } finally {
      setRuleBestAllBusy(false);
    }
  };

  // Plan 164: once the list shows every flagged rule (filters applied), pick
  // the next one, go to its page, open its group, scroll it to the centre and
  // flash it.
  useEffect(() => {
    const pending = lineJumpPendingRef.current;

    if (!pending) return;
    const jump = jumps[pending.kind];

    if (
      Date.now() - pending.at > 10000 ||
      jump.order.length + jump.hidden === 0
    ) {
      lineJumpPendingRef.current = null;

      return;
    }
    if (jump.hidden > 0 || jump.order.length === 0) return;
    const at = jump.order.findIndex(
      (forward) => forward.id === pending.afterId,
    );
    const targetId = jump.order[(at + 1) % jump.order.length].id;

    if (!compactMode) {
      const groupIndex = groupedForwards.findIndex((group) =>
        group.tunnels.some((tunnel) =>
          tunnel.items.some((forward) => forward.id === targetId),
        ),
      );

      if (groupIndex < 0) return;
      const group = groupedForwards[groupIndex];
      const tunnel = group.tunnels.find((item) =>
        item.items.some((forward) => forward.id === targetId),
      );

      if (!tunnel) return;
      const collapseKey = buildTunnelGroupCollapseKey(
        group.userId,
        tunnel.tunnelKey,
      );

      setGroupPage(Math.floor(groupIndex / groupPageSize) + 1);
      if (groupFilterActive) {
        setFilterClosedGroups((prev) => {
          if (!prev.has(collapseKey)) return prev;
          const next = new Set(prev);

          next.delete(collapseKey);

          return next;
        });
      } else if (openTunnelGroupKey !== collapseKey) {
        // Plan 173: accordion — this group becomes the one open group.
        setJumpOpenKey(collapseKey);
      }
    } else {
      const index = sortedForwards.findIndex(
        (forward) => forward.id === targetId,
      );

      if (index < 0) return;
      setForwardPage(Math.floor(index / forwardPageSize) + 1);
    }
    lineJumpPendingRef.current = null;
    if (pending.kind === "ruleBest") {
      setRuleBestJumpId(targetId);
    } else {
      setLineJumpId(targetId);
    }
    revealForwardElement(targetId);
  }, [lineJumpSeq, jumps, groupedForwards, sortedForwards, compactMode]);

  // Plan 163: open the group of a rule created in the dialog once the list
  // contains it (saved as open, like a click on its header).
  useEffect(() => {
    const pending = revealForwardRef.current;

    if (!pending || forwards.length === 0) return;
    if (Date.now() - pending.at > 60000) {
      revealForwardRef.current = null;

      return;
    }
    const created =
      pending.id > 0
        ? forwards.find((forward) => forward.id === pending.id)
        : forwards
            .filter(
              (forward) =>
                forward.tunnelId === pending.tunnelId &&
                (pending.userId === null || forward.userId === pending.userId),
            )
            .reduce<Forward | undefined>(
              (latest, forward) =>
                !latest || forward.id > latest.id ? forward : latest,
              undefined,
            );

    if (!created) return;
    revealForwardRef.current = null;
    const collapseKey = buildTunnelGroupCollapseKey(
      created.userId ?? 0,
      buildForwardTunnelGroupKey(created.tunnelName),
    );

    setFilterClosedGroups((prev) => {
      if (!prev.has(collapseKey)) return prev;
      const next = new Set(prev);

      next.delete(collapseKey);

      return next;
    });
    // Plan 173: accordion — saved as the one open group.
    setJumpOpenKey(null);
    saveOpenTunnelGroup(collapseKey);
    // Bring the opened group into view: header to the top (filter mode: only
    // when it is off screen, as before).
    queueTunnelGroupScroll(collapseKey, true, !groupFilterActive, false);
  }, [forwards]);
  // 生成用作筛选项的用户和隧道列表
  const uniqueUsers = useMemo(() => {
    const userMap = new Map<number, { id: number; name: string }>();

    forwards.forEach((f) => {
      const uId = f.userId ?? 0;
      const userName = normalizeForwardUserName(f.userName);
      const userRemark = f.userRemark;
      const displayName =
        userRemark && userRemark.trim() ? userRemark.trim() : userName;

      const existingUser = userMap.get(uId);

      if (!existingUser) {
        userMap.set(uId, { id: uId, name: displayName });

        return;
      }
      if (
        !existingUser.name ||
        existingUser.name === UNKNOWN_FORWARD_USER_NAME
      ) {
        existingUser.name = displayName;
      }
    });
    const users = Array.from(userMap.values());

    users.sort((a, b) => {
      if (isAdmin && tokenUserId !== null) {
        const aIsSelf = a.id === tokenUserId;
        const bIsSelf = b.id === tokenUserId;

        if (aIsSelf !== bIsSelf) {
          return aIsSelf ? -1 : 1;
        }
      }
      const nameCompare = compareForwardUserNameAsc(a.name, b.name);

      if (nameCompare !== 0) {
        return nameCompare;
      }

      return a.id - b.id;
    });

    return users;
  }, [forwards, isAdmin, tokenUserId]);
  // 生成用作筛选项的隧道列表（先按用户过滤，再检查是否有规则）
  const availableTunnels = useMemo(() => {
    // 如果选中了特定用户，只返回该用户有规则的隧道
    if (searchParams.userId !== "all") {
      const targetUserId = parseInt(searchParams.userId);

      // 先找出该用户的所有规则
      const userForwards = forwards.filter(
        (f) => f.userId === targetUserId || (targetUserId === 0 && !f.userId),
      );

      // 提取这些规则涉及的隧道 ID
      const tunnelIdsWithForwards = new Set<number>();

      userForwards.forEach((f) => {
        if (f.tunnelId) {
          tunnelIdsWithForwards.add(f.tunnelId);
        }
      });

      // 只返回有规则的隧道
      return tunnels.filter((tunnel) => tunnelIdsWithForwards.has(tunnel.id));
    }

    // 如果是"全部用户"，返回所有有规则的隧道
    const tunnelIdsWithForwards = new Set<number>();

    forwards.forEach((f) => {
      if (f.tunnelId) {
        tunnelIdsWithForwards.add(f.tunnelId);
      }
    });

    return tunnels.filter((tunnel) => tunnelIdsWithForwards.has(tunnel.id));
  }, [tunnels, forwards, searchParams.userId]);
  const filterTunnelSections = useMemo(() => buildTunnelPickerSections(availableTunnels), [availableTunnels]);
  // 渲染规则卡片
  const renderForwardCard = (
    forward: Forward,
    listeners?: any,
    inTunnelGroup = false,
  ) => {
    // Plan 303 round 3: every entry withheld (no address yet) → no 「默认IP」.
    const withheldOnly =
      !forward.inIp && (forward.entryNotices?.length ?? 0) > 0;
    const rawInIp = forward.inIp
      ? forward.inIp.replace(/\s/g, "")
      : withheldOnly
        ? ""
        : "默认IP";
    const inAddrNoPorts =
      rawInIp === "默认IP"
        ? rawInIp
        : rawInIp
            .split(",")
            .map((ip: string) => ip.trim().replace(/:\d+$/, ""))
            .join(",");
    const inAddrWithPorts =
      withheldOnly
      ? ""
      : rawInIp === "默认IP"
        ? `默认IP:${forward.inPort}`
        : rawInIp
            .split(",")
            .map(
              (ip: string) =>
                `${ip.trim().replace(/:\d+$/, "")}:${forward.inPort}`,
            )
            .join(",");
    const statusDisplay = getStatusDisplay(forward.status);
    const strategyDisplay = getStrategyDisplay(forward.strategy);
    const strategyChip = (
      <div
        className={`inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium flex-shrink-0 ${strategyDisplay.color === "primary" ? "bg-primary-500/10 text-primary-600 dark:text-primary-400" : strategyDisplay.color === "success" ? "bg-success-500/10 text-success-600 dark:text-success-400" : strategyDisplay.color === "warning" ? "bg-warning-500/10 text-warning-600 dark:text-warning-400" : strategyDisplay.color === "danger" ? "bg-danger-500/10 text-danger-600 dark:text-danger-400" : "bg-default-500/10 text-default-500"}`}
      >
        {strategyDisplay.text}
      </div>
    );
    // Plan 175: inside a tunnel group the header already names the tunnel
    // (and its 倍率), so the card skips that line; a paused rule is muted.
    const dim = inTunnelGroup && forward.status === 0 ? " opacity-60" : "";

    return (
      <Card
        key={forward.id}
        className="group h-full flex flex-col shadow-sm border border-divider hover:shadow-md transition-shadow duration-200 overflow-hidden"
        data-rule-card={inTunnelGroup ? "tree" : undefined}
      >
        <CardHeader className="pb-2 md:pb-2 flex-col items-start gap-1.5">
          {/* 第一行：复选框与开关 */}
          <div className="flex justify-between items-center w-full">
            <div className="flex items-center -ml-1">
              <Checkbox
                isSelected={selectedIds.has(forward.id)}
                onValueChange={() => toggleSelect(forward.id)}
              />
            </div>

            <div className="flex items-center gap-1.5 -mr-1">
              {/* 隧道状态标识 */}
              <div
                className={`inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium ${statusDisplay.color === "primary" ? "bg-primary-500/10 text-primary-600 dark:text-primary-400" : statusDisplay.color === "success" ? "bg-success-500/10 text-success-600 dark:text-success-400" : statusDisplay.color === "warning" ? "bg-warning-500/10 text-warning-600 dark:text-warning-400" : statusDisplay.color === "danger" ? "bg-danger-500/10 text-danger-600 dark:text-danger-400" : "bg-default-500/10 text-default-500"}`}
              >
                {statusDisplay.text}
              </div>
              {/* 暂停启用开关 */}
              <Switch
                isDisabled={
                  (forward.status !== 1 && forward.status !== 0) ||
                  togglingIds?.has(forward.id)
                }
                isSelected={forward.serviceRunning}
                size="sm"
                onValueChange={() => handleServiceToggle(forward)}
              />
              {/* 拖拽排序图标 */}
              {viewMode === "direct" && (
                <div
                  className="cursor-grab active:cursor-grabbing p-1 text-default-400 hover:text-default-600 transition-colors touch-manipulation flex-shrink-0"
                  {...listeners}
                  style={{ touchAction: "none" }}
                  title="拖拽排序"
                >
                  <svg
                    aria-hidden="true"
                    className="w-4 h-4"
                    fill="currentColor"
                    viewBox="0 0 24 24"
                  >
                    <path d="M7 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 2zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 14zm6-8a2 2 0 1 1-.001-4.001A2 2 0 0 1 13 6zm0 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 14z" />
                  </svg>
                </div>
              )}
            </div>
          </div>
          {/* 第二行：规则名与隧道信息 */}
          <div className={`flex-1 min-w-0 w-full pl-0.5${dim}`}>
            <div className="flex items-center justify-between gap-2 mb-1">
              <div className="flex items-center gap-1.5 min-w-0 flex-1">
                <h3
                  className="font-bold text-foreground truncate text-sm cursor-pointer hover:text-primary transition-colors"
                  onClick={() => copyToClipboard(forward.name, "转发名称")}
                >
                  {forward.name}
                </h3>
                {forward.mode === "nftables" && (
                  <span className="inline-flex items-center px-1.5 py-0.5 rounded text-xs font-medium bg-blue-100 text-blue-800 flex-shrink-0">
                    nft
                  </span>
                )}
              </div>
              {inTunnelGroup && strategyChip}
            </div>
          </div>
          {!inTunnelGroup && (
            <div className="flex-1 min-w-0 w-full pl-0.5">
              <div className="flex items-center justify-between gap-2 mt-0.5">
                <span className="text-xs text-foreground font-bold truncate flex items-center max-md:min-w-0 max-md:whitespace-normal">
                  <span className="truncate max-md:whitespace-normal max-md:break-all">
                    {normalizeForwardTunnelName(forward.tunnelName)}
                  </span>
                  <span className="shrink-0 whitespace-nowrap rounded bg-default-100 px-1.5 py-0.5 text-[10px] font-normal text-default-500 ml-1">
                    {formatTunnelTrafficRatio(forward.tunnelTrafficRatio)}
                  </span>
                </span>
                {/* 隧道模式标识 */}
                {strategyChip}
              </div>
            </div>
          )}
          <ForwardCNBlockedWarning forward={forward} />
          <ForwardLineBadges forward={forward} />
          <RuleBestPickLine pick={forward.bestPick} />
          <RuleWarmPoolLine
            forwardId={forward.id}
            state={forward.warmPoolState}
          />
          <RuleBestOffBadge forwardId={forward.id} off={forward.ruleBestOff} />
        </CardHeader>
        {/* 卡片视图卡片布局显示 */}
        <CardBody className="flex flex-1 flex-col pt-0 pb-3 md:pt-0 md:pb-3">
          <div className={`space-y-3 flex-1 py-1${dim}`}>
            {/* 入口信息区 */}
            <div className="space-y-1">
              <div className="flex gap-1 px-1 text-[11px] font-bold text-foreground uppercase tracking-wider">
                <span className="flex-1 text-left">入口地址</span>
                <span className="w-16 text-center">端口</span>
              </div>
              <div className="flex gap-1 items-center">
                <div className="flex-1 min-w-0 h-8 max-md:h-auto max-md:min-h-8 max-md:py-1 bg-default-100/60 text-red-100/60 dark:bg-default-50/10 hover:bg-default-200 dark:hover:bg-default-100/20 rounded-md px-2 flex items-center transition-colors">
                  <div className="flex items-center gap-1.5 w-full max-md:min-w-0">
                    <svg
                      className="w-3.5 h-3.5 text-primary hover:text-primary-600 cursor-pointer shrink-0 transition-colors"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth={2.5}
                      viewBox="0 0 24 24"
                      onClick={(e) => {
                        e.stopPropagation();
                        copyToClipboard(
                          inAddrWithPorts.split(",").join("\n"),
                          "完整入口",
                        );
                      }}
                    >
                      <path d="M8 5H6a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2v-1M8 5a2 2 0 002 2h2a2 2 0 002-2M8 5a2 2 0 012-2h2a2 2 0 012 2m0 0h2a2 2 0 012 2v3m2 4H10m0 0l3-3m-3 3l3 3" />
                    </svg>
                    <code
                      className="text-xs font-medium text-foreground font-bold truncate block flex-1 cursor-pointer max-w-[100px] max-md:max-w-none max-md:min-w-0 max-md:whitespace-normal max-md:break-all"
                      title={inAddrNoPorts}
                      onClick={() =>
                        inAddrNoPorts &&
                        copyToClipboard(
                          inAddrNoPorts.split(",").join("\n"),
                          "入口地址",
                        )
                      }
                    >
                      {inAddrNoPorts || "—"}
                    </code>
                  </div>
                </div>
                <div
                  className="w-16 h-8 max-md:h-auto max-md:min-h-8 max-md:shrink-0 max-md:py-1 bg-default-100/60 dark:bg-default-50/10 hover:bg-default-200 dark:hover:bg-default-100/20 rounded-md px-2 flex items-center justify-center cursor-pointer transition-colors"
                  onClick={() =>
                    copyToClipboard(forward.inPort.toString(), "入口端口")
                  }
                >
                  <code className="text-xs font-medium text-foreground font-bold max-md:min-w-0 max-md:break-all">
                    {forward.inPort}
                  </code>
                </div>
              </div>
              <EntryLabelLine
                addresses={inAddrNoPorts}
                className="px-1"
                labels={forward.entryLabels}
              />
              <EntryNameTags className="px-1" tags={forward.entryNameTags} />
              <EntryKeptTag
                admin={isAdmin}
                className="px-1"
                nodes={forward.entryKeptNodes}
              />
              <EntryNotices
                admin={isAdmin}
                className="px-1"
                notices={forward.entryNotices}
              />
            </div>
            {/* 落地信息区 */}
            <div className="space-y-1">
              <div className="flex gap-1 px-1 text-[11px] font-bold text-foreground uppercase tracking-wider">
                <span className="flex-1 text-left">
                  落地地址
                  {isMobile && hasMultipleAddresses(forward.remoteAddr) && (
                    <button
                      className="ml-1 inline-flex items-center px-1.5 py-0.5 rounded text-xs font-medium bg-default-500/10 text-default-500"
                      title="查看全部落地地址"
                      type="button"
                      onClick={() => showAddressModal(forward.remoteAddr, null, "落地地址")}
                    >
                      +{forward.remoteAddr.split(",").filter((address) => address.trim()).length - 1}
                    </button>
                  )}
                </span>
                <span className="w-16 text-center">端口</span>
              </div>
              <div className="flex gap-1 items-center">
                <div className="flex-1 min-w-0 h-8 max-md:h-auto max-md:min-h-8 max-md:py-1 bg-default-100/60 dark:bg-default-50/10 hover:bg-default-200 dark:hover:bg-default-100/20 rounded-md px-2 flex items-center transition-colors">
                  <div className="flex items-center gap-1.5 w-full max-md:min-w-0">
                    <svg
                      className="w-3.5 h-3.5 text-primary hover:text-primary-600 cursor-pointer shrink-0 transition-colors"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth={2.5}
                      viewBox="0 0 24 24"
                      onClick={(e) => {
                        e.stopPropagation();
                        copyToClipboard(
                          `${forward.remoteAddr.split(",")[0]}`,
                          "完整落地",
                        );
                      }}
                    >
                      <path d="M8 5H6a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2v-1M8 5a2 2 0 002 2h2a2 2 0 002-2M8 5a2 2 0 012-2h2a2 2 0 012 2m0 0h2a2 2 0 012 2v3m2 4H10m0 0l3-3m-3 3l3 3" />
                    </svg>
                    <code
                      className="text-xs font-medium text-foreground font-bold truncate block flex-1 cursor-pointer max-w-[100px] max-md:max-w-none max-md:min-w-0 max-md:whitespace-normal max-md:break-all"
                      title={forward.remoteAddr
                        .split(",")[0]
                        .replace(/:\d+$/, "")}
                      onClick={() =>
                        copyToClipboard(
                          forward.remoteAddr.split(",")[0].replace(/:\d+$/, ""),
                          "落地地址",
                        )
                      }
                    >
                      {forward.remoteAddr.split(",")[0].replace(/:\d+$/, "")}
                    </code>
                  </div>
                </div>
                <div
                  className="w-16 h-8 max-md:h-auto max-md:min-h-8 max-md:shrink-0 max-md:py-1 bg-default-100/60 dark:bg-default-50/10 hover:bg-default-200 dark:hover:bg-default-100/20 rounded-md px-2 flex items-center justify-center cursor-pointer transition-colors"
                  onClick={() =>
                    copyToClipboard(
                      forward.remoteAddr.split(",")[0].match(/:(\d+)$/)?.[1] ||
                        "",
                      "落地端口",
                    )
                  }
                >
                  <code className="text-xs font-medium text-foreground font-bold max-md:min-w-0 max-md:break-all">
                    {forward.remoteAddr.split(",")[0].match(/:(\d+)$/)?.[1] ||
                      "-"}
                  </code>
                </div>
              </div>
            </div>
          </div>
          <div
            className={`text-[11px] text-default-500 px-1 pb-1 truncate max-md:whitespace-normal max-md:break-all${dim}`}
            title="实时带宽和当前连接数"
          >
            <span className="text-blue-600 dark:text-blue-400">↑ {formatSpeed(forward.inSpeed || 0)}</span>
            {" · "}
            <span className="text-purple-600 dark:text-purple-400">↓ {formatSpeed(forward.outSpeed || 0)}</span>
            {" · "}
            <span className={getConnectionColorClass(forward.currentConnections ?? 0)}>{forward.currentConnections ?? 0} 连接</span>
          </div>
          {/* 底部 Chip 区 */}
          <div
            className={`flex items-center justify-between pt-2 border-t border-divider gap-1 whitespace-nowrap max-md:flex-wrap${dim}`}
          >
            <div className="flex items-center gap-1 max-md:flex-wrap">
              <span className="inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium bg-blue-500/10 text-blue-600 dark:text-blue-400">
                ↑{formatFlow(forward.inFlow || 0)}
              </span>
              <span className="inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium bg-purple-500/10 text-purple-600 dark:text-purple-400">
                ↓{formatFlow(forward.outFlow || 0)}
              </span>
            </div>
            <div className="inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium bg-danger-500/10 text-danger-600 dark:text-default-400">
              ⇅{formatFlow((forward.inFlow || 0) + (forward.outFlow || 0))}
            </div>
          </div>
          <div className="flex gap-1.5 mt-3">
            <Button
              className="flex-1 min-h-8 flex-shrink-0 max-md:min-w-0"
              color="primary"
              size="sm"
              variant="flat"
              onPress={() => handleEdit(forward)}
            >
              编辑
            </Button>
            <Button
              className="flex-1 min-h-8 flex-shrink-0 max-md:min-w-0"
              color="warning"
              size="sm"
              variant="flat"
              title="复制（新建一条相同设置的转发）"
              onPress={() => handleCopy(forward)}
            >
              复制
            </Button>
            <Button
              className="flex-1 min-h-8 flex-shrink-0 max-md:min-w-0"
              color="warning"
              size="sm"
              variant="flat"
              onPress={() => handleDiagnose(forward)}
            >
              诊断
            </Button>
            <Button
              className="flex-1 min-h-8 flex-shrink-0 max-md:min-w-0"
              color="danger"
              size="sm"
              variant="flat"
              onPress={() => handleDelete(forward)}
            >
              删除
            </Button>
          </div>
          {forwardLinkKind(forward) && (
            <div className="mt-1.5 flex">
              <ForwardLinkAction
                className="flex-1 min-h-8"
                forward={forward}
                showAddressModal={showAddressModal}
              />
            </div>
          )}
        </CardBody>
      </Card>
    );
  };

  const renderTunnelGroupForwardCard = (forward: Forward, listeners?: any) =>
    renderForwardCard(forward, listeners, true);

  if (loading || !groupPreferenceHydrated) {
    return <PageLoadingState message="正在加载..." />;
  }

  return (
    <AnimatedPage className="px-3 lg:px-6 py-8">
      {/* Plan 341: 你的设备 → 入口 → 隧道 → 落地, in one line. */}
      <FlowStrip admin={isAdmin} page="forward" />
      {/* Plan 396: 手机本地 status (only inside the App with the module on). */}
      <PhoneLocalForwardCard />
      {/* 页面头部 */}
      <div className="flex items-center mb-6 gap-3 max-md:flex-wrap">
        <div className="flex items-center gap-2 max-md:flex-wrap max-md:min-w-0 max-md:w-full">
          {selectedIds.size > 0 ? (
            <>
              <Button
                color="primary"
                size="sm"
                variant="flat"
                onPress={selectAll}
              >
                全选
              </Button>
              <Button
                color="warning"
                size="sm"
                variant="flat"
                onPress={deselectAll}
              >
                清空
              </Button>
              <Button
                color="danger"
                isLoading={batchPauseLoading}
                size="sm"
                variant="flat"
                onPress={handleBatchPause}
              >
                停用
              </Button>
              <Button
                color="success"
                isLoading={batchResumeLoading}
                size="sm"
                variant="flat"
                onPress={handleBatchResume}
              >
                启用
              </Button>
              <Button
                color="primary"
                isLoading={batchRedeployLoading}
                size="sm"
                variant="flat"
                onPress={handleBatchRedeploy}
              >
                下发
              </Button>
              <Button
                color="success"
                isLoading={batchChangeTunnelLoading}
                size="sm"
                variant="flat"
                onPress={() => setBatchChangeTunnelModalOpen(true)}
              >
                隧道
              </Button>
              <Button
                color="primary"
                isDisabled={selectedIds.size === 0}
                isLoading={batchResetTrafficLoading}
                size="sm"
                variant="flat"
                onPress={() => setBatchResetTrafficModalOpen(true)}
              >
                归零
              </Button>
              <Button
                color="danger"
                isLoading={batchDeleteLoading}
                size="sm"
                variant="flat"
                onPress={() => setBatchDeleteModalOpen(true)}
              >
                删除
              </Button>
              <span className="text-sm text-danger-400 shrink-0">
                已选 {selectedIds.size} 项
              </span>
            </>
          ) : (
            <>
              {/* 工具栏搜索框 */}
              <SearchBar
                isVisible={isSearchVisible}
                placeholder="转发名称IP端口"
                value={searchKeyword}
                onChange={setSearchKeyword}
                onClose={() => setIsSearchVisible(false)}
                onOpen={() => setIsSearchVisible(true)}
              />
              {/* 显示模式切换按钮 */}
              {/* 显示模式4形态切换按钮 */}
              <Button
                color={modeBtnConfig.color as any}
                size="sm"
                variant="flat"
                onPress={handleModeCycle}
              >
                {modeBtnConfig.text}
              </Button>
              {/* 导入按钮 */}
              <Button
                color="secondary"
                size="sm"
                variant="flat"
                onPress={handleImport}
              >
                导入
              </Button>
              {/* 导出按钮 */}
              <Button
                color="success"
                isLoading={exportLoading}
                size="sm"
                variant="flat"
                onPress={handleExport}
              >
                导出
              </Button>
              {isAdmin && lineNonCompliantCount > 0 && (
                <Chip
                  aria-label={`线路机不合规 ${lineNonCompliantCount} 条，定位到${lineJumpPosition > 0 ? "下一条" : "第一条"}`}
                  className="cursor-pointer select-none"
                  color="warning"
                  role="button"
                  size="sm"
                  tabIndex={0}
                  title={`线路机隧道上目标不是 VLESS Reality Vision / AnyTLS 落地或「我的外部节点」的转发；仍在运行，修改目标后即合规。点一下定位到转发${lineNonCompliantCount > 1 ? "，再点跳到下一条" : ""}`}
                  variant="flat"
                  onClick={handleLineJump}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      handleLineJump();
                    }
                  }}
                >
                  线路机不合规 {lineNonCompliantCount} 条
                  {lineNonCompliantCount > 1 && lineJumpPosition > 0 && (
                    <span className="ml-1 font-medium tabular-nums opacity-90">
                      · {lineJumpPosition}/{lineNonCompliantCount}
                    </span>
                  )}
                </Chip>
              )}
              {isAdmin && ruleBestOffCount > 0 && (
                <Chip
                  aria-label={`转发最优已关闭 ${ruleBestOffCount} 条，定位到${ruleBestJumpPosition > 0 ? "下一条" : "第一条"}`}
                  className="cursor-pointer select-none"
                  color="warning"
                  data-rule-best-off-count={ruleBestOffCount}
                  role="button"
                  size="sm"
                  tabIndex={0}
                  title={`这些转发的落地从所有出口都连不上（已重试 1/3/10/60 分钟），已自动关闭转发最优，改按隧道选路，仍在运行。检查出口或落地后，在转发上点「重新开启转发最优」。点一下定位到转发${ruleBestOffCount > 1 ? "，再点跳到下一条" : ""}`}
                  variant="flat"
                  onClick={handleRuleBestJump}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      handleRuleBestJump();
                    }
                  }}
                >
                  转发最优已关闭 {ruleBestOffCount} 条
                  {ruleBestOffCount > 1 && ruleBestJumpPosition > 0 && (
                    <span className="ml-1 font-medium tabular-nums opacity-90">
                      · {ruleBestJumpPosition}/{ruleBestOffCount}
                    </span>
                  )}
                </Chip>
              )}
              {isAdmin && ruleBestOffCount > 0 && (
                <Chip
                  aria-label={`全部重新开启 ${ruleBestOffCount} 条转发最优`}
                  className="cursor-pointer select-none"
                  color="success"
                  data-rule-best-reenable-all={ruleBestOffCount}
                  role="button"
                  size="sm"
                  tabIndex={0}
                  title="把自动关闭的转发最优全部重新开启（与在每条转发上点「重新开启转发最优」相同）"
                  variant="flat"
                  onClick={() => setRuleBestAllOpen(true)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      setRuleBestAllOpen(true);
                    }
                  }}
                >
                  全部重新开启
                </Chip>
              )}
              <Button
                color="primary"
                size="sm"
                variant="flat"
                onPress={handleAdd}
              >
                新增
              </Button>
              {/* 筛选按钮 */}
              {/* <Button
                className="whitespace-nowrap bg-red-100"
                color={activeFilterCount > 0 ? "secondary" : "danger"}
                size="sm"
                variant="flat"
                onPress={() => setIsSearchModalOpen(true)}
              >
                筛选{activeFilterCount > 0 && `(${activeFilterCount})`}
              </Button> */}
              {activeFilterCount > 0 && (
                <Button
                  color="warning"
                  size="sm"
                  variant="flat"
                  onPress={() => {
                    setSearchParams({
                      name: "",
                      userId: tokenUserId ? tokenUserId.toString() : "all",
                      tunnelId: "all",
                      speedLimitId: undefined,
                      inPort: "",
                      remoteAddr: "",
                    });
                    setSearchKeyword("");
                  }}
                >
                  重置
                </Button>
              )}
            </>
          )}
        </div>
      </div>
      {/* Plan 163: on desktop 分组 the admin user picker lives in the group
          table headers, which are hidden while the groups are collapsed. */}
      {(isMobile
        ? (isAdmin || compactMode) && (!compactMode || viewMode === "grouped")
        : isAdmin && !compactMode) && (
        <div className={`grid gap-2 mb-4 ${isAdmin && compactMode ? "grid-cols-2" : "grid-cols-1"} ${isMobile ? "" : "max-w-xs"}`}>
          {isAdmin && (
            <Select
              aria-label="按用户筛选"
              className="min-w-0"
              label="所属用户"
              selectedKeys={[searchParams.userId || "all"]}
              size="sm"
              variant="flat"
              onSelectionChange={(keys) => {
                const key = Array.from(keys)[0] as string | undefined;
                setSearchParams((prev) => ({ ...prev, userId: key || "all" }));
              }}
            >
              <SelectItem key="all" textValue="全部用户">全部用户</SelectItem>
              {uniqueUsers.map((user) => <SelectItem key={String(user.id)} textValue={user.name}>{user.name}</SelectItem>)}
            </Select>
          )}
          {compactMode && (
            <Select
              aria-label="按所属隧道筛选"
              className="min-w-0"
              label="隧道名称"
              selectedKeys={searchParams.tunnelId !== "all" ? tunnelPickerKey(filterTunnelSections, Number(searchParams.tunnelId), filterTunnelOptionKey) : ["all"]}
              size="sm"
              variant="flat"
              onSelectionChange={(keys) => {
                const key = Array.from(keys)[0] as string | undefined;
                setFilterTunnelOptionKey(key || "");
                setSearchParams((prev) => ({
                  ...prev,
                  tunnelId: key && tunnelPickerIds.has(key) ? String(tunnelPickerIds.get(key)) : "all",
                }));
              }}
            >
              <SelectItem key="all" textValue="全部隧道">全部隧道</SelectItem>
              {filterTunnelSections.map((section) => (
                <SelectSection
                  key={section.key}
                  description={isAdmin && section.region === "" ? "出口节点未设置地区，可在服务器页设置" : undefined}
                  title={section.label}
                  tooltip={section.region === MULTI_REGION ? exitRegionLabel(section.options.flatMap(({ tunnel }) => tunnel.exitRegions || [])) : undefined}
                >
                  {section.options.map(({ key, tunnel }) => (
                    <SelectItem key={key} textValue={`${tunnel.name}${tunnel.remark ? ` (${tunnel.remark})` : ""}${section.region === MULTI_REGION ? ` · ${exitRegionLabel(tunnel.exitRegions)}` : ""}`}>
                      {tunnel.name}
                    </SelectItem>
                  ))}
                </SelectSection>
              ))}
            </Select>
          )}
        </div>
      )}
      {batchProgress.active && (
        <div className="mb-4">
          <Alert
            color="primary"
            description={batchProgress.label}
            variant="flat"
          />
          <Progress
            aria-label={batchProgress.label}
            className="mt-3"
            color="primary"
            size="sm"
            value={batchProgress.percent}
          />
        </div>
      )}
      {/* 根据显示模式渲染不同内容 */}
      {compactMode ? (
        viewMode === "grouped" ? (
          sortedForwards.length > 0 ? (
            <>
              {/* 注释规则数量
              <div className="flex items-center justify-start px-1 mb-3">
                <span className="text-sm font-semibold text-foreground">
                  全部转发
                </span>
                <span className="text-xs text-default-600">
                  _{sortedForwards.length}条
                </span>
              </div> */}
              {paginationUI}
              <div className="overflow-hidden rounded-xl border border-divider bg-content1 shadow-md">
                <DndContext
                  collisionDetection={pointerWithin}
                  sensors={sensors}
                  onDragEnd={handleDragEnd}
                >
                  <SortableContext
                    items={sortableForwardIds}
                    strategy={verticalListSortingStrategy}
                  >
                    {isMobile ? (
                      <div className="space-y-3 p-2">
                        <div className="flex flex-wrap items-center justify-between gap-2 px-1 py-1 text-xs text-default-500">
                          <Checkbox aria-label="全选" isSelected={isAllSelected} onValueChange={handleSelectAllToggle}>全选</Checkbox>
                          <span>{sortedForwards.length} 条转发</span>
                        </div>
                        {paginatedForwards.map((forward) => (
                          <SortableForwardCard key={forward.id} forward={forward} renderCard={renderForwardCard} />
                        ))}
                      </div>
                    ) : (
                    <Table
                      aria-label="全部转发列表"
                      className={FORWARD_GROUPED_TABLE_MIN_WIDTH_CLASS}
                      classNames={{
                        th: "bg-default-100/50 text-default-600 text-foreground font-semibold text-sm border-b border-divider py-3 uppercase tracking-wider text-left align-middle",
                        td: "py-3 border-b border-divider/50 group-data-[last=true]:border-b-0",
                        tr: "hover:bg-default-50/50 transition-colors",
                      }}
                    >
                      <TableHeader>
                        {true && (
                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-14 text-left">
                            {/* @ts-ignore */}
                            <div className="flex items-center justify-center h-full">
                              <Checkbox
                                aria-label="全选"
                                isSelected={isAllSelected}
                                onValueChange={handleSelectAllToggle}
                              />
                            </div>
                          </TableColumn>
                        )}
                        <TableColumn className="whitespace-nowrap flex-shrink-0 w-16 pl-2 text-left">
                          排序
                        </TableColumn>
                        {/* <TableColumn className="whitespace-nowrap flex-shrink-0 w-[100px] text-left">用户名</TableColumn> */}
                        {isAdmin && (
                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-[100px] text-left">
                            <Select
                              aria-label="按用户筛选"
                              className="w-full min-w-[80px]"
                              classNames={{
                                trigger: "bg-transparent border-none shadow-none p-0 min-h-0 h-auto gap-1.5 hover:bg-default-100/50 transition-colors flex flex-row items-center justify-start",
                                value: "text-sm text-default-600 font-semibold uppercase tracking-wider p-0 order-last",
                                selectorIcon: "text-default-400 w-3.5 h-3.5 static order-first m-0",
                                innerWrapper: "w-fit flex-none",
                                placeholder: "text-sm text-default-600 font-semibold uppercase tracking-wider",
                              }}
                              size="sm"
                              variant="flat"
                              onSelectionChange={(keys) => {
                                const key = Array.from(keys)[0] as string | undefined;
                                setSearchParams((prev: any) => ({
                                  ...prev,
                                  userId: key || "all",
                                }));
                              }}
                              placeholder="所属用户"
                              // 🎯 逻辑对齐：如果是 "all" 或者空，传 [] 让它显示 placeholder ("所属用户")
                              selectedKeys={(!searchParams?.userId || searchParams.userId === "all") ? [] : [String(searchParams.userId)]}
                            >
                              <SelectItem key="all" textValue="全部用户">
                                全部用户
                              </SelectItem>
                              {(uniqueUsers || []).map((user: any) => (
                                <SelectItem
                                  key={user.id.toString()}
                                  textValue={user.name}
                                >
                                  {user.name}
                                </SelectItem>
                              ))}
                            </Select>
                          </TableColumn>
                        )}
                        <TableColumn className="whitespace-nowrap flex-shrink-0 w-[180px] text-left">
                          转发名称
                          <span className="text-xs text-primary-500 font-normal">
                            {sortedForwards.length}个
                          </span>
                        </TableColumn>
                        {/* <TableColumn className="whitespace-nowrap flex-shrink-0 w-[180px] text-left">隧道倍率</TableColumn> */}
                        <TableColumn className="whitespace-nowrap flex-shrink-0 w-[180px] text-left">
                          <Select
                            aria-label="按所属隧道筛选"
                            className="w-full"
                            classNames={{
                              trigger:
                                "bg-transparent border-none shadow-none p-0 min-h-0 h-auto gap-1 hover:bg-default-100/50 transition-colors",
                              value:
                                "text-sm text-default-600 font-semibold uppercase tracking-wider p-0",
                              selectorIcon:
                                "text-default-400 static w-3.5 h-3.5",
                            }}
                            placeholder="隧道名称"
                            selectedKeys={
                              searchParams.tunnelId &&
                              searchParams.tunnelId !== "all"
                                ? tunnelPickerKey(filterTunnelSections, Number(searchParams.tunnelId), filterTunnelOptionKey)
                                : []
                            }
                            size="sm"
                            variant="flat"
                            onSelectionChange={(keys) => {
                              const key = Array.from(keys)[0] as
                                | string
                                | undefined;

                              setFilterTunnelOptionKey(key || "");
                              setSearchParams((prev) => ({
                                ...prev,
                                tunnelId: key && tunnelPickerIds.has(key) ? String(tunnelPickerIds.get(key)) : "all",
                              }));
                            }}
                          >
                            <SelectItem key="all" textValue="全部隧道">
                              全部隧道
                            </SelectItem>
                            {filterTunnelSections.map((section) => (
                              <SelectSection
                                key={section.key}
                                description={isAdmin && section.region === "" ? "出口节点未设置地区，可在服务器页设置" : undefined}
                                title={section.label}
                                tooltip={section.region === MULTI_REGION ? exitRegionLabel(section.options.flatMap(({ tunnel }) => tunnel.exitRegions || [])) : undefined}
                              >
                                {section.options.map(({ key, tunnel }) => (
                                  <SelectItem key={key} textValue={`${tunnel.name}${tunnel.remark ? ` (${tunnel.remark})` : ""}${section.region === MULTI_REGION ? ` · ${exitRegionLabel(tunnel.exitRegions)}` : ""}`}>
                                    {tunnel.name}
                                  </SelectItem>
                                ))}
                              </SelectSection>
                            ))}
                          </Select>
                        </TableColumn>
                        <TableColumn className="whitespace-nowrap flex-shrink-0 w-[140px] text-left">
                          入口地址
                        </TableColumn>
                        <TableColumn className="whitespace-nowrap flex-shrink-0 w-[65px] text-left">
                          端口
                        </TableColumn>
                        <TableColumn className="whitespace-nowrap flex-shrink-0 w-[110px] text-left">
                          落地地址
                        </TableColumn>
                        <TableColumn className="whitespace-nowrap flex-shrink-0 w-[65px] text-left">
                          端口
                        </TableColumn>
                        <TableColumn className="whitespace-nowrap flex-shrink-0 w-[100px] text-left">
                          用量
                        </TableColumn>
                        <TableColumn className="whitespace-nowrap flex-shrink-0 w-[140px] text-left">
                          实时带宽
                        </TableColumn>
                        <TableColumn className="whitespace-nowrap flex-shrink-0 w-[80px] text-left">
                          状态
                        </TableColumn>
                        <TableColumn
                          align="left"
                          className="whitespace-nowrap flex-shrink-0 min-w-[220px] pl-4"
                        >
                          操作
                        </TableColumn>
                      </TableHeader>
                      <TableBody
                        emptyContent="暂无转发"
                        items={paginatedForwards}
                      >
                        {(forward) => (
                          <SortableCompactTableRow
                            copyToClipboard={copyToClipboard}
                            formatFlow={formatFlow}
                            formatInAddress={formatInAddress}
                            formatRemoteAddress={formatRemoteAddress}
                            formatSpeed={formatSpeed}
                            forward={forward}
                            getStrategyDisplay={getStrategyDisplay}
                            handleCopy={handleCopy}
                            handleDelete={handleDelete}
                            handleDiagnose={handleDiagnose}
                            handleEdit={handleEdit}
                            handleServiceToggle={handleServiceToggle}
                            handleViewTrafficResetLogs={
                              handleViewTrafficResetLogs
                            }
                            hasMultipleAddresses={hasMultipleAddresses}
                            isAdmin={isAdmin}
                            selectMode={selectMode}
                            selectedIds={selectedIds}
                            showAddressModal={showAddressModal}
                            toggleSelect={toggleSelect}
                            togglingIds={togglingIds}
                          />
                        )}
                      </TableBody>
                    </Table>
                    )}
                  </SortableContext>
                </DndContext>
              </div>
            </>
          ) : (
            <Card className="shadow-sm border border-gray-200 dark:border-gray-700 bg-default-50/50">
              <CardBody className="text-center py-20 flex flex-col items-center justify-center min-h-[240px]">
                <h3 className="text-xl font-medium text-foreground tracking-tight mb-2">
                  暂无转发
                </h3>
                <p className="text-default-500 text-sm max-w-xs mx-auto leading-relaxed">
                  还没有任何转发，点击新增按钮开始添加
                </p>
              </CardBody>
            </Card>
          )
        ) : sortedForwards.length > 0 ? (
          <>
            {paginationUI}
            <div className="overflow-hidden rounded-xl border border-divider bg-content1 shadow-md">
              <div className="flex items-center justify-between border-b border-divider bg-default-100/40 px-4 py-3 max-md:gap-2">
                <div className="flex items-center gap-2 max-md:min-w-0">
                  <span className="text-sm font-semibold text-foreground max-md:break-all">
                    {paginatedForwards[0]?.userRemark?.trim() ||
                      paginatedForwards[0]?.userName ||
                      "全部转发"}
                  </span>
                </div>
                <span className="text-xs text-default-500 max-md:shrink-0">
                  {sortedForwards.length} 条转发
                </span>
              </div>
              <div className="p-4">
                <DndContext
                  collisionDetection={pointerWithin}
                  sensors={sensors}
                  onDragEnd={handleDragEnd}
                  onDragStart={() => {}}
                >
                  <SortableContext
                    items={sortableForwardIds}
                    strategy={rectSortingStrategy}
                  >
                    <div className={isMobile ? "grid grid-cols-1 gap-4" : "grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5 gap-4"}>
                      {paginatedForwards.map((forward) =>
                        forward && forward.id ? (
                          <SortableForwardCard
                            key={forward.id}
                            forward={forward}
                            renderCard={renderForwardCard}
                          />
                        ) : null,
                      )}
                    </div>
                  </SortableContext>
                </DndContext>
              </div>
            </div>
          </>
        ) : (
          <Card className="shadow-sm border border-gray-200 dark:border-gray-700 bg-default-50/50">
            <CardBody className="text-center py-20 flex flex-col items-center justify-center min-h-[240px]">
              <h3 className="text-xl font-medium text-foreground tracking-tight mb-2">
                暂无转发
              </h3>
              <p className="text-default-500 text-sm max-w-xs mx-auto leading-relaxed">
                还没有添加任何转发，点击上方按钮开始添加
              </p>
            </CardBody>
          </Card>
        )
      ) : paginatedGroupedForwards.length > 0 ? (
        <>
          {groupPaginationUI}
          <div className="space-y-4">
            {paginatedGroupedForwards.map((group) => {
              const groupForwardCount = group.tunnels.reduce(
                (total, tunnel) => total + tunnel.items.length,
                0,
              );

              return (
                <div
                  key={`grouped-table-${group.userId}-${group.userName}`}
                  // Plan 173: clip (not hidden) so the open group header can stick.
                  className="overflow-hidden supports-[overflow:clip]:overflow-clip rounded-xl border border-divider bg-content1 shadow-md"
                >
                  <div className="flex items-center justify-between border-b border-divider bg-default-100/40 px-4 py-3 max-md:gap-2">
                    <div className="flex items-center gap-2 max-md:min-w-0">
                      <span className="text-sm font-semibold text-foreground max-md:break-all">
                        {group.userName}
                      </span>
                    </div>
                    <span className="text-xs text-default-500 max-md:shrink-0">
                      {groupForwardCount} 条转发
                    </span>
                  </div>
                  <div className={isMobile ? "space-y-4 p-2" : "space-y-5 p-4"}>
                    <DndContext
                      collisionDetection={pointerWithin}
                      sensors={sensors}
                      onDragEnd={handleDragEnd}
                    >
                      <SortableContext
                        items={group.tunnels.map((tunnel) =>
                          buildTunnelGroupSortableId(
                            group.userId,
                            tunnel.tunnelKey,
                          ),
                        )}
                        strategy={verticalListSortingStrategy}
                      >
                        {group.tunnels.map((tunnel) => {
                          const tunnelSortableForwardIds = tunnel.items
                            .map((item) => item.id)
                            .filter((id) => id > 0);
                          const collapsed = !isTunnelGroupExpanded(
                            buildTunnelGroupCollapseKey(
                              group.userId,
                              tunnel.tunnelKey,
                            ),
                          );

                          return (
                            <SortableTunnelGroupContainer
                              key={`grouped-table-${group.userId}-${tunnel.tunnelKey}`}
                              bodyClassName=""
                              groupKey={buildTunnelGroupCollapseKey(
                                group.userId,
                                tunnel.tunnelKey,
                              )}
                              collapsed={collapsed}
                              countClassName="whitespace-nowrap text-xs text-default-500"
                              groupUserId={group.userId}
                              // Plan 173: the open group's header sticks (solid
                              // tint); collapsed headers are unchanged.
                              headerClassName={treeGroupHeaderClass(collapsed)}
                              titleClassName={`${isMobile ? "min-w-0 break-words" : "truncate"} text-sm ${collapsed ? "font-semibold" : "font-bold"} text-foreground`}
                              tunnel={tunnel}
                              wrapperClassName={treeGroupWrapperClass(
                                collapsed,
                              )}
                              onToggleCollapsed={() =>
                                toggleTunnelGroupCollapsed(
                                  group.userId,
                                  tunnel.tunnelKey,
                                )
                              }
                            >
                              {/* Plan 163: collapsed groups build no rows at all. */}
                              {!collapsed && (
                                <DndContext
                                  collisionDetection={pointerWithin}
                                  sensors={sensors}
                                  onDragEnd={handleDragEnd}
                                >
                                  {(() => {
                                    const groupIds = tunnel.items.map(
                                      (f) => f.id,
                                    );
                                    const isGroupSelected = groupIds.every((id) =>
                                      selectedIds.has(id),
                                    );
                                    const handleGroupToggle = (
                                      isSelected: boolean,
                                    ) => {
                                      const next = new Set(selectedIds);

                                      groupIds.forEach((id) =>
                                        isSelected
                                          ? next.add(id)
                                          : next.delete(id),
                                      );
                                      setSelectedIds(next);
                                    };

                                    return isMobile ? (
                                      <SortableContext
                                        items={tunnelSortableForwardIds}
                                        strategy={verticalListSortingStrategy}
                                      >
                                        {/* Plan 175: rules hang off the header chevron (tree line + elbows, pure CSS). */}
                                        <div className="flvx-rule-tree-cards space-y-3 py-2 pr-2">
                                          <div className="flvx-rule-tree-node flvx-rule-tree-pass">
                                            <Checkbox
                                              aria-label="本组全选"
                                              className="px-1 py-1"
                                              isSelected={isGroupSelected}
                                              onValueChange={handleGroupToggle}
                                            >
                                              本组全选
                                            </Checkbox>
                                          </div>
                                          {tunnel.items.map((forward) => (
                                            <div
                                              key={forward.id}
                                              className="flvx-rule-tree-node"
                                            >
                                              <SortableForwardCard
                                                forward={forward}
                                                renderCard={
                                                  renderTunnelGroupForwardCard
                                                }
                                              />
                                            </div>
                                          ))}
                                        </div>
                                      </SortableContext>
                                    ) : (
                                      <Table
                                        aria-label={`${group.userName}-${tunnel.tunnelName}转发列表`}
                                        className={
                                          FORWARD_GROUPED_TABLE_MIN_WIDTH_CLASS
                                        }
                                        classNames={{
                                          th: "bg-default-100/50 text-default-600 font-semibold text-sm border-b border-divider py-3 uppercase tracking-wider text-left align-middle",
                                          td: "py-3 border-b border-divider/50 group-data-[last=true]:border-b-0",
                                          tr: "hover:bg-default-50/50 transition-colors",
                                          wrapper: "bg-content1",
                                        }}
                                      >
                                        <TableHeader>
                                          <TableColumn
                                            className={`flvx-rule-tree-cell whitespace-nowrap flex-shrink-0 ${FORWARD_GROUPED_TABLE_COLUMN_CLASS.select} text-left`}
                                          >
                                            <div className="flex h-full items-center">
                                              <Checkbox
                                                aria-label="本组全选"
                                                isSelected={isGroupSelected}
                                                onValueChange={handleGroupToggle}
                                              />
                                            </div>
                                          </TableColumn>
                                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-16 pl-2 text-left">
                                            排序
                                          </TableColumn>
                                          {/* <TableColumn className="whitespace-nowrap flex-shrink-0 w-[100px] text-left">用户名</TableColumn> */}
                                          {isAdmin && (
                                            <TableColumn className="whitespace-nowrap flex-shrink-0 w-[100px] text-left">
                                              <Select
                                                aria-label="按用户筛选"
                                                className="w-full min-w-[80px]"
                                                classNames={{
                                                  trigger:
                                                    "bg-transparent border-none shadow-none p-0 min-h-0 h-auto gap-1.5 hover:bg-default-100/50 transition-colors flex flex-row items-center justify-start",
                                                  value:
                                                    "text-sm text-default-600 font-semibold uppercase tracking-wider p-0 order-last",
                                                  selectorIcon:
                                                    "text-default-400 w-3.5 h-3.5 static order-first m-0",
                                                  innerWrapper: "w-fit flex-none",
                                                  placeholder:
                                                    "text-sm text-default-600 font-semibold uppercase tracking-wider",
                                                }}
                                                size="sm"
                                                variant="flat"
                                                onSelectionChange={(keys) => {
                                                  const key = Array.from(
                                                    keys,
                                                  )[0] as string | undefined;
                                                  setSearchParams(
                                                    (prev: any) => ({
                                                      ...prev,
                                                      userId: key || "all",
                                                    }),
                                                  );
                                                }}
                                                placeholder="所属用户"
                                                // 🎯 逻辑对齐：如果是 "all" 或者空，传 [] 让它显示 placeholder ("所属用户")
                                                selectedKeys={
                                                  !searchParams?.userId ||
                                                  searchParams.userId === "all"
                                                    ? []
                                                    : [
                                                        String(
                                                          searchParams.userId,
                                                        ),
                                                      ]
                                                }
                                              >
                                                <SelectItem
                                                  key="all"
                                                  textValue="全部用户"
                                                >
                                                  全部用户
                                                </SelectItem>
                                                {(uniqueUsers || []).map(
                                                  (user: any) => (
                                                    <SelectItem
                                                      key={user.id.toString()}
                                                      textValue={user.name}
                                                    >
                                                      {user.name}
                                                    </SelectItem>
                                                  ),
                                                )}
                                              </Select>
                                            </TableColumn>
                                          )}
                                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-[180px] text-left">
                                            转发名称
                                            <span className="text-xs text-primary-500 font-normal">
                                              {tunnel.items.length}个
                                            </span>
                                          </TableColumn>
                                          {/* {isAdmin && <TableColumn className="whitespace-nowrap flex-shrink-0 w-[100px] text-left">速度限制</TableColumn>} */}
                                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-[140px] text-left">
                                            入口地址
                                          </TableColumn>
                                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-[65px] text-left">
                                            端口
                                          </TableColumn>
                                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-[110px] text-left">
                                            落地地址
                                          </TableColumn>
                                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-[65px] text-left">
                                            端口
                                          </TableColumn>
                                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-[100px] text-left">
                                            用量
                                          </TableColumn>
                                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-[140px] text-left">
                                            实时带宽
                                          </TableColumn>
                                          <TableColumn className="whitespace-nowrap flex-shrink-0 w-[100px] text-left">
                                            状态
                                          </TableColumn>
                                          <TableColumn
                                            align="left"
                                            className="whitespace-nowrap flex-shrink-0 min-w-[220px] pl-4 text-left"
                                          >
                                            操作
                                          </TableColumn>
                                        </TableHeader>
                                        <TableBody
                                          emptyContent="暂无转发"
                                          items={tunnel.items}
                                        >
                                          {(forward) => (
                                            <SortableContext
                                              key={forward.id}
                                              items={tunnelSortableForwardIds}
                                              strategy={
                                                verticalListSortingStrategy
                                              }
                                            >
                                              <SortableTableRow
                                                copyToClipboard={copyToClipboard}
                                                showAddressModal={showAddressModal}
                                                formatFlow={formatFlow}
                                                formatSpeed={formatSpeed}
                                                forward={forward}
                                                getStrategyDisplay={
                                                  getStrategyDisplay
                                                }
                                                handleCopy={handleCopy}
                                                handleDelete={handleDelete}
                                                handleDiagnose={handleDiagnose}
                                                handleEdit={handleEdit}
                                                handleServiceToggle={
                                                  handleServiceToggle
                                                }
                                                handleViewTrafficResetLogs={
                                                  handleViewTrafficResetLogs
                                                }
                                                isAdmin={isAdmin}
                                                selectedIds={selectedIds}
                                                toggleSelect={toggleSelect}
                                                togglingIds={togglingIds}
                                              />
                                            </SortableContext>
                                          )}
                                        </TableBody>
                                      </Table>
                                    );
                                  })()}
                                </DndContext>
                              )}
                            </SortableTunnelGroupContainer>
                          );
                        })}
                      </SortableContext>
                    </DndContext>
                  </div>
                </div>
              );
            })}
          </div>
        </>
      ) : (
        <Card className="shadow-sm border border-gray-200 dark:border-gray-700 bg-default-50/50">
          <CardBody className="text-center py-20 flex flex-col items-center justify-center min-h-[240px]">
            <h3 className="text-xl font-medium text-foreground tracking-tight mb-2">
              暂无转发
            </h3>
            <p className="text-default-500 text-sm max-w-xs mx-auto leading-relaxed">
              还没有添加任何转发，点击上方按钮开始添加
            </p>
          </CardBody>
        </Card>
      )}
      {/* 新增/编辑弹窗 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={modalOpen}
        placement="center"
        scrollBehavior="outside"
        size="lg"
        onOpenChange={(open) => {
          if (!open) chainCancelRef.current = true;
          setModalOpen(open);
        }}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                <h2 className="text-xl font-bold">
                  {isCopy ? "复制转发" : isEdit ? "编辑转发" : "添加转发"}
                </h2>
              </ModalHeader>
              <ModalBody>
                <div className="space-y-4 pb-4">
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-2 mb-2">
                    <Input
                      errorMessage={errors.name}
                      isInvalid={!!errors.name}
                      label="转发名称"
                      placeholder="请输入转发名称"
                      value={form.name}
                      variant="bordered"
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, name: e.target.value }))
                      }
                    />
                    {/* 入口端口 */}
                    <Input
                      description={
                        currentTunnelPortRange
                          ? `可用 ${currentTunnelPortRange.min}–${currentTunnelPortRange.max}`
                          : undefined
                      }
                      errorMessage={errors.inPort}
                      isInvalid={!!errors.inPort}
                      label="入口端口"
                      placeholder="留空则自动分配可用端口"
                      type="number"
                      value={form.inPort !== null ? form.inPort.toString() : ""}
                      variant="bordered"
                      onChange={(e) => {
                        const value = e.target.value;

                        setForm((prev) => ({
                          ...prev,
                          inPort: value ? parseInt(value) : null,
                        }));
                      }}
                    />
                  </div>
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-2 mb-2">
                    {/* 线路分组 */}
                    {showTunnelGroups && (
                      <div className="md:col-span-2" data-testid="tunnel-group-pills">
                        <div className="mb-1.5 text-small font-medium text-foreground">线路分组</div>
                        <div aria-label="线路分组" className="flex flex-wrap gap-2" role="radiogroup">
                          {tunnelGroupPills.map((pill) => {
                            const selected = pill.key === activeTunnelGroup?.key;

                            return (
                              <button
                                key={pill.key}
                                aria-checked={selected}
                                className={`inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-sm transition-colors ${
                                  selected
                                    ? "border-primary-300 bg-primary-500/10 font-medium text-primary-600 dark:border-primary-500/40 dark:text-primary-400"
                                    : "border-default-200 bg-transparent text-default-600 hover:bg-default-100 dark:border-default-100"
                                }`}
                                role="radio"
                                type="button"
                                onClick={() => selectTunnelGroup(pill.key)}
                              >
                                {tunnelGroupDots && pill.color && (
                                  <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: pill.color }} />
                                )}
                                <span>{pill.label}</span>
                                <span className={selected ? "text-primary-500/80" : "text-default-400"}>· {pill.optionKeys.size}</span>
                              </button>
                            );
                          })}
                        </div>
                      </div>
                    )}
                    {/* 选择隧道 */}
                    {form.mode !== "wg_path" && (
                    <Select
                      aria-label="选择隧道"
                      // Plan 282: non-admins have no 转发模式 select, so the
                      // tunnel picker takes the whole row.
                      classNames={isAdmin ? { listbox: "md:w-[calc(200%+0.5rem)]" } : { base: "md:col-span-2" }}
                      description={
                        isEdit || entryBindHint?.bound ? (
                          <>
                            {isEdit && "换隧道会重新分配入口端口"}
                            {entryBindHint?.bound && (
                              <span
                                className={`${isEdit ? "mt-0.5 " : ""}block text-success-600 dark:text-success-400`}
                                data-testid="entry-bind-hint"
                              >
                                {`只在入口 ${entryBindHint.label} 上开放`}
                              </span>
                            )}
                          </>
                        ) : undefined
                      }
                      errorMessage={errors.tunnelId}
                      isInvalid={!!errors.tunnelId}
                      label={
                        <TipLabel
                          text="选择隧道"
                          tip={
                            <TipLines
                              lines={[
                                isAdmin
                                  ? "隧道 = 入口到出口的线路（你建好并授权给用户）。按地区、倍率和备注挑选。"
                                  : "隧道 = 管理员给你的线路（入口 → 出口）。按地区、倍率和备注挑选。",
                                isEdit &&
                                  "更改隧道会释放原入口端口，并在新隧道上分配端口。",
                                entryBindHint &&
                                  !entryBindHint.bound &&
                                  "当前在全部入口开放；选择分组里的隧道可改为只开该入口。",
                              ]}
                            />
                          }
                        />
                      }
                      listboxVariant="grouped"
                      placeholder="请选择关联的隧道"
                      selectedKeys={
                        tunnelPickerKey(formTunnelSections, form.tunnelId, formTunnelOptionKey)
                      }
                      variant="bordered"
                      onSelectionChange={(keys) => {
                        const selectedKey = Array.from(keys)[0] as string;

                        const tunnelId = tunnelPickerIds.get(selectedKey);

                        if (tunnelId !== undefined) {
                          setFormTunnelOptionKey(selectedKey);
                          setEntryTouched(true);
                          handleTunnelChange(String(tunnelId));
                        }
                      }}
                    >
                      {formTunnelSections.map((section) => (
                        <SelectSection
                          key={section.key}
                          description={isAdmin && section.region === "" ? "出口节点未设置地区，可在服务器页设置" : undefined}
                          title={section.label}
                          tooltip={section.region === MULTI_REGION ? exitRegionLabel(section.options.flatMap(({ tunnel }) => tunnel.exitRegions || [])) : undefined}
                        >
                          {section.options.map(({ key, tunnel, entryKey, name }) => {
                            const trafficRatio = allTunnels.find((item) => item.id === tunnel.id)?.trafficRatio;
                            const formattedRatio = formatTunnelTrafficRatio(trafficRatio);
                            const text = `${name}${section.region === MULTI_REGION ? ` · ${exitRegionLabel(tunnel.exitRegions)}` : ""}`;

                            return (
                              <SelectItem
                                key={key}
                                description={tunnel.remark ? `备注：${tunnel.remark}` : undefined}
                                endContent={<span className="rounded bg-default-100 px-1.5 py-0.5 text-xs font-normal text-default-500">{formattedRatio}</span>}
                                latency={optionLatency(tunnelLatency[tunnel.id], entryKey)}
                                textValue={text}
                              >
                                {text}
                              </SelectItem>
                            );
                          })}
                        </SelectSection>
                      ))}
                    </Select>
                    )}
                    {/* 转发模式选择 — plan 282: admins only; NFtables only for the admin's own rules */}
                    {isAdmin && (
                    <Select
                      aria-label="转发模式"
                      description={
                        nftAllowedForOwner && form.mode === "nftables"
                          ? "协议过滤不生效，不跨 IPv4 / IPv6"
                          : undefined
                      }
                      disabledKeys={nftAllowedForOwner ? undefined : ["nftables"]}
                      label={
                        <TipLabel
                          text="转发模式"
                          tip={
                            <TipLines
                              lines={[
                                "NFtables = 内核转发：不能在 IPv4 和 IPv6 之间转换，入口和目标类型不一致时会自动改用 gost；协议过滤不生效。",
                                !nftAllowedForOwner &&
                                  "NFtables 模式仅管理员自己的转发可用；普通用户的转发只能用 Gost 模式（协议过滤只在 Gost 模式生效）。",
                                "WG 隧道用于承载出入口和内网转发。",
                              ]}
                            />
                          }
                        />
                      }
                      selectedKeys={[form.mode]}
                      variant="bordered"
                      onSelectionChange={(keys) => {
                        const selectedKey = Array.from(keys)[0] as string;
                        const nextMode =
                          (selectedKey === "wg_path" && !isAdmin) ||
                          (selectedKey === "nftables" && !nftAllowedForOwner)
                            ? "gost"
                            : selectedKey;

                        setForm((prev) => ({
                          ...prev,
                          mode: nextMode as "gost" | "nftables" | "wg_path",
                          tunnelId:
                            nextMode === "wg_path" ? null : prev.tunnelId,
                        }));
                      }}
                    >
                      <SelectItem key="gost">Gost 模式</SelectItem>
                      <SelectItem key="nftables">NFtables 模式</SelectItem>
                      {isAdmin && <SelectItem key="wg_path">WG 隧道</SelectItem>}
                    </Select>
                    )}
                  </div>
                  {form.mode === "wg_path" && (
                    <div className="grid grid-cols-1 md:grid-cols-2 gap-2 mb-2">
                      <Select
                        errorMessage={errors.wgPathId}
                        isInvalid={!!errors.wgPathId}
                        label="WG 隧道"
                        placeholder="请选择 WG Path"
                        selectedKeys={
                          form.wgPathId ? [String(form.wgPathId)] : []
                        }
                        variant="bordered"
                        onSelectionChange={(keys) => {
                          const selectedKey = Array.from(keys)[0] as string;

                          setForm((prev) => ({
                            ...prev,
                            wgPathId: selectedKey ? Number(selectedKey) : null,
                          }));
                        }}
                      >
                        {wgPaths.map((path) => (
                          <SelectItem key={String(path.id)}>
                            {path.name}
                          </SelectItem>
                        ))}
                      </Select>
                      <Select
                        label="WG 转发类型"
                        selectedKeys={[form.wgRuleType]}
                        variant="bordered"
                        onSelectionChange={(keys) => {
                          const selectedKey = Array.from(keys)[0] as
                            | "port"
                            | "cidr"
                            | "local";

                          setForm((prev) => ({
                            ...prev,
                            wgRuleType: selectedKey || "port",
                          }));
                        }}
                      >
                        <SelectItem key="port">端口转发</SelectItem>
                        <SelectItem key="local">本机服务转发</SelectItem>
                        <SelectItem key="cidr">内网网段转发</SelectItem>
                      </Select>
                      {form.wgPathId && wgPathDetails[form.wgPathId] && (
                        <div className="md:col-span-2 rounded-xl border border-default-200 bg-default-50/70 px-3 py-2 text-sm text-default-600">
                          链路：
                          {[...wgPathDetails[form.wgPathId].segments]
                            .sort((a, b) => (a.sequence || 0) - (b.sequence || 0))
                            .map((segment, index) =>
                              index === 0
                                ? `${segment.fromNodeId} -> ${segment.toNodeId}`
                                : ` -> ${segment.toNodeId}`,
                            )
                            .join("") || "未生成链路"}
                        </div>
                      )}
                      {form.wgRuleType === "cidr" && (
                        <>
                          <Input
                            label="源网段"
                            placeholder="可选，例如 10.0.1.0/24"
                            value={form.sourceCidr}
                            variant="bordered"
                            onChange={(e) =>
                              setForm((prev) => ({
                                ...prev,
                                sourceCidr: e.target.value,
                              }))
                            }
                          />
                          <Input
                            errorMessage={errors.targetCidr}
                            isInvalid={!!errors.targetCidr}
                            label="目标网段"
                            placeholder="例如 192.168.50.0/24"
                            value={form.targetCidr}
                            variant="bordered"
                            onChange={(e) =>
                              {
                                setForm((prev) => ({
                                  ...prev,
                                  targetCidr: e.target.value,
                                }));
                                setErrors((current) => ({
                                  ...current,
                                  targetCidr: "",
                                }));
                              }
                            }
                          />
                        </>
                      )}
                      <Switch
                        isSelected={form.snatEnabled}
                        onValueChange={(value) =>
                          setForm((prev) => ({
                            ...prev,
                            snatEnabled: value,
                          }))
                        }
                      >
                        启用 SNAT
                      </Switch>
                    </div>
                  )}
                  <div className="space-y-4 pb-4">
                    {!(form.mode === "wg_path" && form.wgRuleType === "cidr") && (
                      <>
                    {form.mode !== "wg_path" && <RuleLandingTarget chainCurrentInbound={editingChain ? (editingChain.inboundProtocol === "anytls" ? "anytls" : "vless_reality_vision") : undefined} chainError={form.targetMode === "chain" ? errors.remoteAddr : undefined} chainSummary={editingChain?.summary} line={selectedLineTunnel} value={form} userId={form.userId || tokenUserId || 0} onChange={(target) => { setForm((prev) => ({ ...prev, ...target })); setErrors((prev) => ({ ...prev, remoteAddr: "" })); setChainError(""); }} />}
                    {form.mode !== "wg_path" && form.targetMode && form.targetMode !== "manual" && form.targetMode !== "chain" && errors.remoteAddr && <p className="text-sm text-danger">{errors.remoteAddr}</p>}
                    {(!form.targetMode || form.targetMode === "manual" || form.mode === "wg_path") && <Textarea
                      aria-label="落地地址"
                      errorMessage={errors.remoteAddr}
                      isInvalid={!!errors.remoteAddr}
                      label={
                        <TipLabel
                          text="落地地址"
                          tip="格式：IP:端口 或 域名:端口；可以填多个地址，每行一个。"
                        />
                      }
                      maxRows={6}
                      minRows={3}
                      placeholder="请输入落地地址，多个地址用换行分隔，例如:&#10;8.8.8.8:10000&#10;[2001:db8::10]:10086&#10;test.example.com:10010"
                      value={form.remoteAddr}
                      variant="bordered"
                      onChange={(e) =>
                        {
                          setForm((prev) => ({
                            ...prev,
                            remoteAddr: e.target.value,
                          }));
                          setErrors((current) => ({
                            ...current,
                            remoteAddr: "",
                          }));
                        }
                      }
                    />}
                        {showLineAck && (
                          <div className="rounded-lg bg-amber-500/10 px-3 py-2 dark:bg-amber-400/10">
                            <Checkbox
                              aria-label="已确认合规"
                              isSelected={form.lineComplianceAck === true}
                              size="sm"
                              onValueChange={(value) =>
                                setForm((prev) => ({
                                  ...prev,
                                  lineComplianceAck: value,
                                }))
                              }
                            >
                              已确认合规
                            </Checkbox>
                            <p className="mt-1 text-xs leading-snug text-default-500">
                              {LINE_ACK_SHORT}
                              <HelpTip className="-my-1 ml-1" label="已确认合规">
                                {LINE_ACK_HELP}
                              </HelpTip>
                            </p>
                          </div>
                        )}
                    {(!form.targetMode || form.targetMode === "manual" || form.mode === "wg_path") && getAddressCount(form.remoteAddr) > 1 && (
                      <Select
                        label="负载策略"
                        placeholder="请选择负载均衡策略"
                        selectedKeys={[form.strategy]}
                        variant="bordered"
                        onSelectionChange={(keys) => {
                          const selectedKey = Array.from(keys)[0] as string;

                          setForm((prev) => ({
                            ...prev,
                            strategy: selectedKey,
                          }));
                        }}
                      >
                        <SelectItem key="fifo">主备模式 - 自上而下</SelectItem>
                        <SelectItem key="round">轮询模式 - 依次轮换</SelectItem>
                        <SelectItem key="rand">随机模式 - 随机选择</SelectItem>
                        <SelectItem key="hash">哈希模式 - IP 哈希</SelectItem>
                      </Select>
                    )}
                      </>
                    )}
                  </div>
                  {/* 高级功能仅管理员可见 */}
                  {isAdmin && (
                    <div className="border border-divider rounded-lg overflow-hidden mt-4">
                    <button
                      className="w-full flex items-center justify-between px-4 py-3 bg-default-100/50 hover:bg-default-100 transition-colors"
                      type="button"
                      onClick={() =>
                        setAdvancedOptionsOpen(!advancedOptionsOpen)
                      }
                    >
                      <span className="text-sm font-semibold text-foreground">
                        高级功能
                      </span>
                      <svg
                        className={`w-5 h-5 text-default-400 transition-transform ${advancedOptionsOpen ? "rotate-180" : ""}`}
                        fill="none"
                        stroke="currentColor"
                        viewBox="0 0 24 24"
                      >
                        <path
                          d="M19 9l-7 7-7-7"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          strokeWidth={2}
                        />
                      </svg>
                    </button>
                    {advancedOptionsOpen && (
                      <div className="p-4 space-y-4 bg-content1">
                        {/* 连接/IP 限制与流量控制 */}
                        <div className="grid grid-cols-1 md:grid-cols-2 gap-2 mb-2">
                          <ConnectionLimitField
                            value={form.maxConnections}
                            onChange={(val) =>
                              setForm((prev) => ({
                                ...prev,
                                maxConnections: val,
                              }))
                            }
                          />
                          <ClientIPLimitField
                            value={form.maxClientIps}
                            onChange={(val) =>
                              setForm((prev) => ({
                                ...prev,
                                maxClientIps: val,
                              }))
                            }
                          />
                          <TrafficLimitField
                            value={form.trafficLimit}
                            onChange={(val) =>
                              setForm((prev) => ({
                                ...prev,
                                trafficLimit: val,
                              }))
                            }
                          />
                          {/* 监听ip */}
                          <Select
                            isDisabled={
                              !form.tunnelId ||
                              currentTunnelIpOptions.length === 0 ||
                              isCurrentTunnelMultiEntrance
                            }
                            label="监听IP"
                            placeholder={
                              isCurrentTunnelMultiEntrance
                                ? "多入口隧道使用节点默认IP"
                                : form.tunnelId
                                  ? currentTunnelIpOptions.length > 0
                                    ? "选择入口监听IP"
                                    : "当前隧道入口节点暂无可选IP"
                                  : "请先选择隧道"
                            }
                            selectedKeys={[form.inIp || "__default__"]}
                            variant="bordered"
                            onSelectionChange={(keys) => {
                              const selectedKey = Array.from(keys)[0] as string;

                              setInIpTouched(true);
                              setForm((prev) => ({
                                ...prev,
                                inIp:
                                  selectedKey === "__default__"
                                    ? ""
                                    : selectedKey,
                              }));
                            }}
                          >
                            <SelectItem key="__default__">
                              默认入口IP
                            </SelectItem>
                            {currentTunnelIpOptions.map((ip) => (
                              <SelectItem key={ip}>{ip}</SelectItem>
                            ))}
                          </Select>
                          {/* 有效期 */}
                          <ExpiryTimeField
                            value={form.expiryTime}
                            onChange={(val) =>
                              setForm((prev) => ({
                                ...prev,
                                expiryTime: val,
                              }))
                            }
                          />
                        </div>
                        {isEdit && form.id && (
                          <div className="rounded-lg border border-divider p-3 space-y-2">
                            <div className="flex items-center justify-between gap-2">
                              <div>
                                <div className="text-sm font-medium text-foreground">当前连接 IP</div>
                                <div className="text-xs text-default-500">
                                  {liveClientIPs
                                    ? `当前${liveClientIPs.truncated ? "至少" : ""} ${liveClientIPs.ipCount} 个 IP · ${liveClientIPs.connectionCount} 个连接`
                                    : liveClientIPsLoading ? "读取中..." : "当前无连接"}
                                </div>
                              </div>
                              <Button size="sm" variant="flat" isLoading={liveClientIPsLoading} onPress={() => void refreshLiveClientIPs()}>
                                刷新
                              </Button>
                            </div>
                            {liveClientIPsError && <div className="text-xs text-danger">{liveClientIPsError}</div>}
                            {liveClientIPs?.ips.length ? (
                              <div className="max-h-48 overflow-y-auto text-xs divide-y divide-divider">
                                <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] gap-2 py-1 text-default-500">
                                  <span>IP</span><span>连接数</span><span>入口节点</span>
                                </div>
                                {liveClientIPs.ips.map((item) => (
                                  <div key={item.ip} className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] gap-2 py-1.5 items-center">
                                    <span className="font-mono truncate" title={item.ip}>{item.ip}</span>
                                    <span>{item.connections} 连接</span>
                                    <span className="truncate text-default-500" title={item.nodes.join("、")}>{item.nodes.join("、")}</span>
                                  </div>
                                ))}
                              </div>
                            ) : !liveClientIPsLoading && !liveClientIPsError && <div className="text-xs text-default-500">当前无连接</div>}
                            {liveClientIPs?.truncated && <div className="text-xs text-default-500">仅显示前 500 个</div>}
                            {liveClientIPs?.nodeErrors.map((item) => (
                              <div key={item.nodeName} className="text-xs text-warning-600 dark:text-warning-400">
                                {item.nodeName}：{item.reason}
                              </div>
                            ))}
                          </div>
                        )}
                      </div>
                    )}
                    </div>
                  )}
                </div>
                {form.mode !== "wg_path" && form.targetMode === "chain" && (chainRunning || chainError) && (
                  <div className="flvx-landing-text mt-3 space-y-1 rounded-lg border border-divider p-3 text-sm">
                    {chainRunning && (
                      <div className="flex items-center gap-2 text-default-600">
                        <Spinner size="sm" />
                        <span>{chainProgress || "正在准备出口…"}</span>
                      </div>
                    )}
                    {chainRunning && (
                      <p className="text-xs text-default-500">
                        可以关闭弹窗，后台会继续完成
                      </p>
                    )}
                    {!chainRunning && chainError && (
                      <p className="text-danger">{chainError}</p>
                    )}
                  </div>
                )}
              </ModalBody>
              <ModalFooter>
                <Button variant="flat" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="primary"
                  isLoading={submitLoading}
                  onPress={handleSubmit}
                >
                  {isEdit ? "保存" : "创建"}
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
      {/* Plan 429: 全部重新开启转发最优 确认 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={ruleBestAllOpen}
        placement="center"
        size="md"
        onOpenChange={(open) => {
          if (!ruleBestAllBusy) setRuleBestAllOpen(open);
        }}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                <h2 className="text-lg font-bold">全部重新开启转发最优</h2>
              </ModalHeader>
              <ModalBody>
                <p
                  className="text-default-600"
                  data-rule-best-reenable-all-confirm="1"
                >
                  {`重新开启全部 ${ruleBestOffCount} 条转发最优？下一轮探测（约 1 分钟内）开始；落地仍连不上的会按原规则（1/3/10/60 分钟重试后）再次自动关闭。`}
                </p>
              </ModalBody>
              <ModalFooter>
                <Button
                  color="danger"
                  isDisabled={ruleBestAllBusy}
                  variant="flat"
                  onPress={onClose}
                >
                  取消
                </Button>
                <Button
                  color="success"
                  data-rule-best-reenable-all-ok="1"
                  isLoading={ruleBestAllBusy}
                  variant="flat"
                  onPress={confirmRuleBestReenableAll}
                >
                  全部重新开启
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
      {/* 删除确认弹窗 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={deleteModalOpen}
        placement="center"
        scrollBehavior="outside"
        size="md"
        onOpenChange={setDeleteModalOpen}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                <h2 className="text-lg font-bold text-danger">确认删除</h2>
              </ModalHeader>
              <ModalBody>
                <p className="text-default-600">
                  确定要删除转发{" "}
                  <span className="font-semibold text-foreground">
                    &quot;{forwardToDelete?.name}&quot;
                  </span>{" "}
                  吗？
                </p>
                <p className="text-small text-default-500 mt-2">
                  此操作无法撤销，删除后该转发将永久消失。
                </p>
              </ModalBody>
              <ModalFooter>
                <Button variant="flat" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="danger"
                  isLoading={deleteLoading}
                  onPress={confirmDelete}
                >
                  确认删除
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
      {/* 地址列表弹窗 */}
      <Modal
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={addressModalOpen}
        scrollBehavior="outside"
        size="lg"
        onClose={() => setAddressModalOpen(false)}
      >
        <ModalContent>
          <ModalHeader className="text-base">{addressModalTitle}</ModalHeader>
          <ModalBody className="pb-6">
            <div className="mb-4 text-right">
              <Button size="sm" onPress={copyAllAddresses}>
                复制
              </Button>
            </div>
            <div className="space-y-2 max-h-60 overflow-y-auto">
              {addressList.map((item) => (
                <div
                  key={item.id}
                  className="flex justify-between items-center p-3 border border-default-200 dark:border-default-100 rounded-lg"
                >
                  <code className="text-sm flex-1 mr-3 text-foreground max-md:min-w-0 max-md:break-all">
                    {item.address}
                  </code>
                  <Button
                    className="max-md:shrink-0"
                    isLoading={item.copying}
                    size="sm"
                    variant="flat"
                    onPress={() => copyAddress(item)}
                  >
                    复制
                  </Button>
                </div>
              ))}
            </div>
          </ModalBody>
        </ModalContent>
      </Modal>
      {/* 导出数据弹窗 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={exportModalOpen}
        placement="center"
        scrollBehavior="outside"
        size="md"
        onClose={() => {
          setExportModalOpen(false);
          setSelectedTunnelForExport(null);
          setExportData("");
        }}
      >
        <ModalContent>
          <ModalHeader className="flex flex-col gap-1">
            <h2 className="text-xl font-bold">导出转发数据</h2>
            <p className="text-small text-default-500">
              格式：落地地址|转发名称|入口端口
            </p>
          </ModalHeader>
          <ModalBody className="pb-6">
            <div className="space-y-4">
              {/* 隧道选择 */}
              <div>
                <Select
                  isRequired
                  label="选择导出隧道"
                  placeholder="请选择要导出的隧道"
                  selectedKeys={
                    selectedTunnelForExport
                      ? [selectedTunnelForExport.toString()]
                      : []
                  }
                  variant="bordered"
                  onSelectionChange={(keys) => {
                    const selectedKey = Array.from(keys)[0] as string;

                    setSelectedTunnelForExport(
                      selectedKey ? parseInt(selectedKey) : null,
                    );
                  }}
                >
                  {tunnels.map((tunnel) => (
                    <SelectItem
                      key={tunnel.id.toString()}
                      textValue={
                        tunnel.remark
                          ? `${tunnel.name} (${tunnel.remark})`
                          : tunnel.name
                      }
                    >
                      <span>
                        {tunnel.name}
                        {tunnel.remark && (
                          <span className="text-xs text-default-400 ml-1">
                            ({tunnel.remark})
                          </span>
                        )}
                      </span>
                    </SelectItem>
                  ))}
                </Select>
              </div>
              {/* 导出按钮和数据 */}
              {exportData && (
                <div className="flex justify-between items-center">
                  <Button
                    color="primary"
                    isDisabled={!selectedTunnelForExport}
                    isLoading={exportLoading}
                    size="sm"
                    startContent={
                      <svg
                        aria-hidden="true"
                        className="w-4 h-4"
                        fill="currentColor"
                        viewBox="0 0 20 20"
                      >
                        <path
                          clipRule="evenodd"
                          d="M3 17a1 1 0 011-1h12a1 1 0 110 2H4a1 1 0 01-1-1zM6.293 6.707a1 1 0 010-1.414l3-3a1 1 0 011.414 0l3 3a1 1 0 01-1.414 1.414L11 5.414V13a1 1 0 11-2 0V5.414L7.707 6.707a1 1 0 01-1.414 0z"
                          fillRule="evenodd"
                        />
                      </svg>
                    }
                    onPress={executeExport}
                  >
                    重新生成
                  </Button>
                  <Button
                    color="secondary"
                    size="sm"
                    startContent={
                      <svg
                        aria-hidden="true"
                        className="w-4 h-4"
                        fill="currentColor"
                        viewBox="0 0 20 20"
                      >
                        <path d="M8 3a1 1 0 011-1h2a1 1 0 110 2H9a1 1 0 01-1-1z" />
                        <path d="M6 3a2 2 0 00-2 2v11a2 2 0 002 2h8a2 2 0 002-2V5a2 2 0 00-2-2 3 3 0 01-3 3H9a3 3 0 01-3-3z" />
                      </svg>
                    }
                    onPress={copyExportData}
                  >
                    复制
                  </Button>
                </div>
              )}
              {/* 初始导出按钮 */}
              {!exportData && (
                <div className="text-right">
                  <Button
                    color="primary"
                    isDisabled={!selectedTunnelForExport}
                    isLoading={exportLoading}
                    size="sm"
                    startContent={
                      <svg
                        aria-hidden="true"
                        className="w-4 h-4"
                        fill="currentColor"
                        viewBox="0 0 20 20"
                      >
                        <path
                          clipRule="evenodd"
                          d="M3 17a1 1 0 011-1h12a1 1 0 110 2H4a1 1 0 01-1-1zM6.293 6.707a1 1 0 010-1.414l3-3a1 1 0 011.414 0l3 3a1 1 0 01-1.414 1.414L11 5.414V13a1 1 0 11-2 0V5.414L7.707 6.707a1 1 0 01-1.414 0z"
                          fillRule="evenodd"
                        />
                      </svg>
                    }
                    onPress={executeExport}
                  >
                    生成导出数据
                  </Button>
                </div>
              )}
              {/* 导出数据显示 */}
              {exportData && (
                <div className="relative">
                  <Textarea
                    readOnly
                    className="font-medium text-sm"
                    classNames={{
                      input: "font-medium text-sm",
                    }}
                    maxRows={20}
                    minRows={10}
                    placeholder="暂无数据"
                    value={exportData}
                    variant="bordered"
                  />
                </div>
              )}
            </div>
          </ModalBody>
          <ModalFooter>
            <Button variant="flat" onPress={() => setExportModalOpen(false)}>
              关闭
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>
      {/* 导入数据弹窗 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-2xl rounded-2xl overflow-hidden",
        }}
        isOpen={importModalOpen}
        placement="center"
        scrollBehavior="inside"
        size="lg"
        onClose={() => setImportModalOpen(false)}
      >
        <ModalContent>
          <ModalHeader className="flex flex-col gap-1">
            <h2 className="text-xl font-bold">导入转发数据</h2>
            {importFormat === "flvx" ? (
              <>
                <p className="text-small text-default-500">
                  格式：落地地址|转发名称|入口端口，每行一个，入口端口留空将自动分配可用端口
                </p>
                <p className="text-small text-default-400">
                  落地地址支持单个地址(如：example.com:8080)或多个地址用逗号分隔(如：3.3.3.3:3,4.4.4.4:4)
                </p>
              </>
            ) : (
              <>
                <p className="text-small text-default-500">
                  ny格式：JSON对象，支持多个落地地址（负载均衡），按所选隧道导入
                </p>
                <p className="text-small text-default-400">
                  格式：&#123;&quot;dest&quot;:[&quot;地址:端口&quot;],&quot;listen_port&quot;:端口,&quot;name&quot;:&quot;名称&quot;&#125;（listen_port可省略，自动分配端口）
                </p>
              </>
            )}
          </ModalHeader>
          <ModalBody className="pb-6 overflow-y-auto">
            <div className="space-y-4">
              {/* 格式选择 */}
              <Select
                isRequired
                label="导入格式"
                placeholder="请选择导入格式"
                selectedKeys={[importFormat]}
                variant="bordered"
                onSelectionChange={(keys) => {
                  const selectedKey = Array.from(keys)[0] as ImportFormat;

                  if (selectedKey) {
                    setImportFormat(selectedKey);
                    setSelectedTunnelForImport(null);
                    setImportData("");
                    setImportResults([]);
                  }
                }}
              >
                <SelectItem key="flvx" textValue="flvx格式">
                  flvx格式（管道分隔）
                </SelectItem>
                <SelectItem key="ny" textValue="ny格式">
                  ny格式（JSON）
                </SelectItem>
              </Select>
              {/* 隧道选择 - 两种格式都需要 */}
              <Select
                isRequired
                label="选择导入隧道"
                placeholder="请选择要导入的隧道"
                selectedKeys={
                  selectedTunnelForImport
                    ? [selectedTunnelForImport.toString()]
                    : []
                }
                variant="bordered"
                onSelectionChange={(keys) => {
                  const selectedKey = Array.from(keys)[0] as string;

                  setSelectedTunnelForImport(
                    selectedKey ? parseInt(selectedKey) : null,
                  );
                }}
              >
                {tunnels.map((tunnel) => (
                  <SelectItem
                    key={tunnel.id.toString()}
                    textValue={
                      tunnel.remark
                        ? `${tunnel.name} (${tunnel.remark})`
                        : tunnel.name
                    }
                  >
                    <span>
                      {tunnel.name}
                      {tunnel.remark && (
                        <span className="text-xs text-default-400 ml-1">
                          ({tunnel.remark})
                        </span>
                      )}
                    </span>
                  </SelectItem>
                ))}
              </Select>
              {/* 输入区域 */}
              <Textarea
                classNames={{
                  input: "font-medium text-sm",
                }}
                label="导入数据"
                maxRows={12}
                minRows={8}
                placeholder={
                  importFormat === "flvx"
                    ? "请输入要导入的转发数据，格式：落地地址|转发名称|入口端口"
                    : '请输入ny格式数据，每行一个JSON对象，如：{"dest":["1.2.3.4:80"],"listen_port":8080,"name":"转发1"}；listen_port可省略自动分配'
                }
                value={importData}
                variant="flat"
                onChange={(e) => setImportData(e.target.value)}
              />
              {/* 导入结果 */}
              {importResults.length > 0 && (
                <div>
                  <div className="flex items-center justify-between mb-2">
                    <h3 className="text-base font-semibold">导入结果</h3>
                    <span className="text-xs text-default-500">
                      成功：{importResults.filter((r) => r.success).length} /
                      总计：{importResults.length}
                    </span>
                  </div>
                  <div
                    className="max-h-40 sm:max-h-60 overflow-y-auto space-y-1"
                    style={{
                      scrollbarWidth: "thin",
                      scrollbarColor: "rgb(156 163 175) transparent",
                    }}
                  >
                    {importResults.map((result, index) => (
                      <div
                        key={index}
                        className={`p-2 rounded border ${
                          result.success
                            ? "bg-success-50 dark:bg-success-100/10 border-success-200 dark:border-success-300/20"
                            : "bg-danger-50 dark:bg-danger-100/10 border-danger-200 dark:border-danger-300/20"
                        }`}
                      >
                        <div className="flex items-center gap-2">
                          {result.success ? (
                            <svg
                              aria-hidden="true"
                              className="w-3 h-3 text-success-600 flex-shrink-0"
                              fill="currentColor"
                              viewBox="0 0 20 20"
                            >
                              <path
                                clipRule="evenodd"
                                d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z"
                                fillRule="evenodd"
                              />
                            </svg>
                          ) : (
                            <svg
                              aria-hidden="true"
                              className="w-3 h-3 text-danger-600 flex-shrink-0"
                              fill="currentColor"
                              viewBox="0 0 20 20"
                            >
                              <path
                                clipRule="evenodd"
                                d="M4.293 4.293a1 1 0 011.414 0L10 8.586l4.293-4.293a1 1 0 111.414 1.414L11.414 10l4.293 4.293a1 1 0 01-1.414 1.414L10 11.414l-4.293 4.293a1 1 0 01-1.414-1.414L8.586 10 4.293 5.707a1 1 0 010-1.414z"
                                fillRule="evenodd"
                              />
                            </svg>
                          )}
                          <div className="flex-1 min-w-0">
                            <div className="flex items-center gap-2 mb-0.5">
                              <span
                                className={`text-xs font-medium ${
                                  result.success
                                    ? "text-success-700 dark:text-success-300"
                                    : "text-danger-700 dark:text-danger-300"
                                }`}
                              >
                                {result.success ? "成功" : "失败"}
                              </span>
                              <span className="text-xs text-default-500">
                                |
                              </span>
                              <code className="text-xs font-medium text-default-600 truncate">
                                {result.line}
                              </code>
                            </div>
                            <div
                              className={`text-xs ${
                                result.success
                                  ? "text-success-600 dark:text-success-400"
                                  : "text-danger-600 dark:text-danger-400"
                              }`}
                            >
                              {result.message}
                            </div>
                          </div>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </ModalBody>
          <ModalFooter>
            <Button variant="flat" onPress={() => setImportModalOpen(false)}>
              关闭
            </Button>
            <Button
              color="warning"
              isDisabled={!importData.trim() || !selectedTunnelForImport}
              isLoading={importLoading}
              onPress={executeImport}
            >
              开始导入
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>
      {/* 诊断结果弹窗 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={diagnosisModalOpen}
        placement="center"
        scrollBehavior="inside"
        size="2xl"
        onOpenChange={(open) => {
          setDiagnosisModalOpen(open);
          if (!open) {
            diagnosisAbortRef.current?.abort();
            diagnosisAbortRef.current = null;
            setDiagnosisLoading(false);
          }
        }}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1 bg-content1">
                <h2 className="text-xl font-bold">转发诊断结果</h2>
                {currentDiagnosisForward && (
                  <div className="flex items-center gap-2 min-w-0">
                    <span className="text-small text-default-500 truncate flex-1 min-w-0">
                      {currentDiagnosisForward.name}
                    </span>
                    <div className="inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium bg-primary-500/10 text-primary-600 dark:text-primary-400">
                      转发服务
                    </div>
                  </div>
                )}
              </ModalHeader>
              <ModalBody className="bg-content1">
                {diagnosisResult ? (
                  <div className="space-y-4">
                    {diagnosisLoading && (
                      <div className="flex items-center justify-between rounded-lg border border-primary/20 bg-primary/5 px-3 py-2">
                        <div className="flex items-center gap-2 text-sm text-primary">
                          <Spinner size="sm" />
                          <span>
                            正在诊断 {diagnosisProgress.completed}/
                            {diagnosisProgress.total > 0
                              ? diagnosisProgress.total
                              : "?"}
                          </span>
                        </div>
                        <div className="inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium bg-primary-500/10 text-primary-600 dark:text-primary-400">
                          流式更新中
                        </div>
                      </div>
                    )}
                    {diagnosisProgress.timedOut && (
                      <Alert
                        color="warning"
                        description="诊断超时（单条30秒 / 整体2分钟），以下为当前已完成结果。"
                        title="诊断超时"
                        variant="flat"
                      />
                    )}
                    {/* 统计摘要 */}
                    <div className="grid grid-cols-3 gap-3">
                      <div className="text-center p-3 bg-default-100 dark:bg-gray-800 rounded-lg border border-divider">
                        <div className="text-2xl font-bold text-foreground">
                          {diagnosisProgress.total > 0
                            ? diagnosisProgress.total
                            : diagnosisResult.results.length}
                        </div>
                        <div className="text-xs text-default-500 mt-1">
                          总测试数
                        </div>
                      </div>
                      <div className="text-center p-3 bg-success-50 dark:bg-success-900/20 rounded-lg border border-success-200 dark:border-success-700">
                        <div className="text-2xl font-bold text-success-600 dark:text-success-400">
                          {diagnosisProgress.completed > 0 ||
                          diagnosisProgress.total > 0
                            ? diagnosisProgress.success
                            : diagnosisResult.results.filter((r) => r.success)
                                .length}
                        </div>
                        <div className="text-xs text-success-600 dark:text-success-400/80 mt-1">
                          成功
                        </div>
                      </div>
                      <div className="text-center p-3 bg-danger-50 dark:bg-danger-900/20 rounded-lg border border-danger-200 dark:border-danger-700">
                        <div className="text-2xl font-bold text-danger-600 dark:text-danger-400">
                          {diagnosisProgress.completed > 0 ||
                          diagnosisProgress.total > 0
                            ? diagnosisProgress.failed
                            : diagnosisResult.results.filter((r) => !r.success)
                                .length}
                        </div>
                        <div className="text-xs text-danger-600 dark:text-danger-400/80 mt-1">
                          失败
                        </div>
                      </div>
                    </div>
                    {/* 桌面端表格展示 */}
                    <div className="hidden md:block space-y-3">
                      {(() => {
                        // 使用后端返回的 chainType 和 inx 字段进行分组
                        const groupedResults = {
                          entry: diagnosisResult.results.filter(
                            (r) => r.fromChainType === 1,
                          ),
                          chains: {} as Record<
                            number,
                            typeof diagnosisResult.results
                          >,
                          exit: diagnosisResult.results.filter(
                            (r) => r.fromChainType === 3,
                          ),
                        };

                        // 按 inx 分组链路测试
                        diagnosisResult.results.forEach((r) => {
                          if (r.fromChainType === 2 && r.fromInx != null) {
                            if (!groupedResults.chains[r.fromInx]) {
                              groupedResults.chains[r.fromInx] = [];
                            }
                            groupedResults.chains[r.fromInx].push(r);
                          }
                        });
                        const renderTableSection = (
                          title: string,
                          results: typeof diagnosisResult.results,
                        ) => {
                          if (results.length === 0) return null;

                          return (
                            <div
                              key={title}
                              className="border border-divider rounded-lg overflow-hidden bg-white dark:bg-gray-800"
                            >
                              <div className="bg-primary/10 dark:bg-primary/20 px-3 py-2 border-b border-divider">
                                <h3 className="text-sm font-semibold text-primary">
                                  {title}
                                </h3>
                              </div>
                              <table className="w-full text-sm">
                                <thead className="bg-default-100 dark:bg-gray-700">
                                  <tr>
                                    <th className="px-3 py-2 text-left font-semibold text-xs">
                                      路径
                                    </th>
                                    <th className="px-3 py-2 text-center font-semibold text-xs w-20">
                                      状态
                                    </th>
                                    <th className="px-3 py-2 text-center font-semibold text-xs w-24">
                                      延迟(ms)
                                    </th>
                                    <th className="px-3 py-2 text-center font-semibold text-xs w-24">
                                      丢包率
                                    </th>
                                    <th className="px-3 py-2 text-center font-semibold text-xs w-20">
                                      质量
                                    </th>
                                  </tr>
                                </thead>
                                <tbody className="divide-y divide-divider bg-white dark:bg-gray-800">
                                  {results.map((result, index) => {
                                    const isDiagnosing = Boolean(
                                      result.diagnosing,
                                    );
                                    const isSuccess = result.success === true;
                                    const quality =
                                      getForwardDiagnosisQualityDisplay(
                                        result.averageTime,
                                        result.packetLoss,
                                      );

                                    return (
                                      <tr
                                        key={index}
                                        className={`hover:bg-default-50 dark:hover:bg-gray-700/50 ${
                                          isDiagnosing
                                            ? "bg-warning-50 dark:bg-warning-900/20"
                                            : isSuccess
                                              ? "bg-white dark:bg-gray-800"
                                              : "bg-danger-50 dark:bg-danger-900/30"
                                        }`}
                                      >
                                        <td className="px-3 py-2">
                                          <div className="flex items-center gap-2">
                                            {isDiagnosing ? (
                                              <Spinner size="sm" />
                                            ) : (
                                              <span
                                                className={`w-5 h-5 rounded-full flex items-center justify-center text-xs ${
                                                  isSuccess
                                                    ? "bg-success text-white"
                                                    : "bg-danger text-white"
                                                }`}
                                              >
                                                {isSuccess ? "✓" : "✗"}
                                              </span>
                                            )}
                                            <div className="flex-1 min-w-0">
                                              <div className="font-medium text-foreground truncate">
                                                {result.description}
                                              </div>
                                              {result.targetIp ? (
                                                <div className="text-xs text-default-500 truncate">
                                                  {result.targetIp}:
                                                  {result.targetPort}
                                                </div>
                                              ) : null}
                                            </div>
                                          </div>
                                        </td>
                                        <td className="px-3 py-2 text-center">
                                          <div
                                            className={`inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium ${isDiagnosing ? "bg-warning-500/10 text-warning-600 dark:text-warning-400" : isSuccess ? "bg-success-500/10 text-success-600 dark:text-success-400" : "bg-danger-500/10 text-danger-600 dark:text-danger-400"}`}
                                          >
                                            {isDiagnosing
                                              ? "诊断中"
                                              : isSuccess
                                                ? "成功"
                                                : "失败"}
                                          </div>
                                        </td>
                                        <td className="px-3 py-2 text-center">
                                          {isSuccess ? (
                                            <span className="font-semibold text-primary">
                                              {result.averageTime?.toFixed(0)}
                                            </span>
                                          ) : (
                                            <span className="text-default-400">
                                              -
                                            </span>
                                          )}
                                        </td>
                                        <td className="px-3 py-2 text-center">
                                          {isSuccess ? (
                                            <span
                                              className={`font-semibold ${
                                                (result.packetLoss || 0) > 0
                                                  ? "text-warning"
                                                  : "text-success"
                                              }`}
                                            >
                                              {result.packetLoss?.toFixed(1)}%
                                            </span>
                                          ) : (
                                            <span className="text-default-400">
                                              -
                                            </span>
                                          )}
                                        </td>
                                        <td className="px-3 py-2 text-center">
                                          {isSuccess && quality ? (
                                            <div
                                              className={`inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium ${quality.color === "success" ? "bg-success-500/10 text-success-600 dark:text-success-400" : quality.color === "warning" ? "bg-warning-500/10 text-warning-600 dark:text-warning-400" : "bg-danger-500/10 text-danger-600 dark:text-danger-400"}`}
                                            >
                                              {quality.text}
                                            </div>
                                          ) : (
                                            <span className="text-default-400">
                                              -
                                            </span>
                                          )}
                                        </td>
                                      </tr>
                                    );
                                  })}
                                </tbody>
                              </table>
                            </div>
                          );
                        };

                        return (
                          <>
                            {/* 入口测试 */}
                            {renderTableSection(
                              "🚪 入口测试",
                              groupedResults.entry,
                            )}
                            {/* 链路测试（按跳数排序） */}
                            {Object.keys(groupedResults.chains)
                              .map(Number)
                              .sort((a, b) => a - b)
                              .map((hop) =>
                                renderTableSection(
                                  `🔗 转发链 - 第${hop}跳`,
                                  groupedResults.chains[hop],
                                ),
                              )}
                            {/* 出口测试 */}
                            {renderTableSection(
                              "🚀 出口测试",
                              groupedResults.exit,
                            )}
                          </>
                        );
                      })()}
                    </div>
                    {/* 移动端卡片展示 */}
                    <div className="md:hidden space-y-3">
                      {(() => {
                        // 使用后端返回的 chainType 和 inx 字段进行分组
                        const groupedResults = {
                          entry: diagnosisResult.results.filter(
                            (r) => r.fromChainType === 1,
                          ),
                          chains: {} as Record<
                            number,
                            typeof diagnosisResult.results
                          >,
                          exit: diagnosisResult.results.filter(
                            (r) => r.fromChainType === 3,
                          ),
                        };

                        // 按 inx 分组链路测试
                        diagnosisResult.results.forEach((r) => {
                          if (r.fromChainType === 2 && r.fromInx != null) {
                            if (!groupedResults.chains[r.fromInx]) {
                              groupedResults.chains[r.fromInx] = [];
                            }
                            groupedResults.chains[r.fromInx].push(r);
                          }
                        });
                        const renderCardSection = (
                          title: string,
                          results: typeof diagnosisResult.results,
                        ) => {
                          if (results.length === 0) return null;

                          return (
                            <div key={title} className="space-y-2">
                              <div className="px-2 py-1.5 bg-primary/10 dark:bg-primary/20 rounded-lg border border-primary/30">
                                <h3 className="text-sm font-semibold text-primary">
                                  {title}
                                </h3>
                              </div>
                              {results.map((result, index) => {
                                const isDiagnosing = Boolean(result.diagnosing);
                                const isSuccess = result.success === true;
                                const quality =
                                  getForwardDiagnosisQualityDisplay(
                                    result.averageTime,
                                    result.packetLoss,
                                  );

                                return (
                                  <div
                                    key={index}
                                    className={`border rounded-lg p-3 ${
                                      isDiagnosing
                                        ? "border-warning-200 dark:border-warning-300/30 bg-warning-50 dark:bg-warning-900/20"
                                        : isSuccess
                                          ? "border-divider bg-white dark:bg-gray-800"
                                          : "border-danger-200 dark:border-danger-300/30 bg-danger-50 dark:bg-danger-900/30"
                                    }`}
                                  >
                                    <div className="flex items-start gap-2 mb-2">
                                      {isDiagnosing ? (
                                        <Spinner size="sm" />
                                      ) : (
                                        <span
                                          className={`w-6 h-6 rounded-full flex items-center justify-center text-xs flex-shrink-0 ${
                                            isSuccess
                                              ? "bg-success text-white"
                                              : "bg-danger text-white"
                                          }`}
                                        >
                                          {isSuccess ? "✓" : "✗"}
                                        </span>
                                      )}
                                      <div className="flex-1 min-w-0">
                                        <div className="font-semibold text-sm text-foreground break-words">
                                          {result.description}
                                        </div>
                                        {result.targetIp ? (
                                          <div className="text-xs text-default-500 mt-0.5 break-all">
                                            {result.targetIp}:{result.targetPort}
                                          </div>
                                        ) : null}
                                      </div>
                                      <div
                                        className={`inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium ${isDiagnosing ? "bg-warning-500/10 text-warning-600 dark:text-warning-400" : isSuccess ? "bg-success-500/10 text-success-600 dark:text-success-400" : "bg-danger-500/10 text-danger-600 dark:text-danger-400"}`}
                                      >
                                        {isDiagnosing
                                          ? "诊断中"
                                          : isSuccess
                                            ? "成功"
                                            : "失败"}
                                      </div>
                                    </div>
                                    {isSuccess ? (
                                      <div className="grid grid-cols-3 gap-2 mt-2 pt-2 border-t border-divider">
                                        <div className="text-center">
                                          <div className="text-lg font-bold text-primary">
                                            {result.averageTime?.toFixed(0)}
                                          </div>
                                          <div className="text-xs text-default-500">
                                            延迟(ms)
                                          </div>
                                        </div>
                                        <div className="text-center">
                                          <div
                                            className={`text-lg font-bold ${
                                              (result.packetLoss || 0) > 0
                                                ? "text-warning"
                                                : "text-success"
                                            }`}
                                          >
                                            {result.packetLoss?.toFixed(1)}%
                                          </div>
                                          <div className="text-xs text-default-500">
                                            丢包率
                                          </div>
                                        </div>
                                        <div className="text-center">
                                          {quality && (
                                            <>
                                              <div
                                                className={`inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium ${quality.color === "success" ? "bg-success-500/10 text-success-600 dark:text-success-400" : quality.color === "warning" ? "bg-warning-500/10 text-warning-600 dark:text-warning-400" : "bg-danger-500/10 text-danger-600 dark:text-danger-400"}`}
                                              >
                                                {quality.text}
                                              </div>
                                              <div className="text-xs text-default-500 mt-0.5">
                                                质量
                                              </div>
                                            </>
                                          )}
                                        </div>
                                      </div>
                                    ) : (
                                      <div className="mt-2 pt-2 border-t border-divider">
                                        <div
                                          className={`text-xs ${
                                            isDiagnosing
                                              ? "text-warning"
                                              : "text-danger"
                                          }`}
                                        >
                                          {isDiagnosing
                                            ? result.message || "诊断中..."
                                            : result.message || "连接失败"}
                                        </div>
                                      </div>
                                    )}
                                  </div>
                                );
                              })}
                            </div>
                          );
                        };

                        return (
                          <>
                            {/* 入口测试 */}
                            {renderCardSection(
                              "🚪 入口测试",
                              groupedResults.entry,
                            )}
                            {/* 链路测试（按跳数排序） */}
                            {Object.keys(groupedResults.chains)
                              .map(Number)
                              .sort((a, b) => a - b)
                              .map((hop) =>
                                renderCardSection(
                                  `🔗 转发链 - 第${hop}跳`,
                                  groupedResults.chains[hop],
                                ),
                              )}
                            {/* 出口测试 */}
                            {renderCardSection(
                              "🚀 出口测试",
                              groupedResults.exit,
                            )}
                          </>
                        );
                      })()}
                    </div>
                    {/* 失败详情（仅桌面端显示，移动端已在卡片中显示） */}
                    {diagnosisResult.results.some(
                      (r) => r.success === false && !r.diagnosing,
                    ) && (
                      <div className="space-y-2 hidden md:block">
                        <h4 className="text-sm font-semibold text-danger">
                          失败详情
                        </h4>
                        <div className="space-y-2">
                          {diagnosisResult.results
                            .filter((r) => r.success === false && !r.diagnosing)
                            .map((result, index) => (
                              <Alert
                                key={index}
                                className="text-xs"
                                color="danger"
                                description={result.message || "连接失败"}
                                title={result.description}
                                variant="flat"
                              />
                            ))}
                        </div>
                      </div>
                    )}
                  </div>
                ) : (
                  <div className="text-center py-16">
                    <div className="w-16 h-16 bg-default-100 rounded-full flex items-center justify-center mx-auto mb-4">
                      <svg
                        aria-hidden="true"
                        className="w-8 h-8 text-default-400"
                        fill="none"
                        stroke="currentColor"
                        viewBox="0 0 24 24"
                      >
                        <path
                          d="M9.75 9.75l4.5 4.5m0-4.5l-4.5 4.5M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          strokeWidth={1.5}
                        />
                      </svg>
                    </div>
                    <h3 className="text-lg font-semibold text-foreground">
                      暂无诊断数据
                    </h3>
                  </div>
                )}
              </ModalBody>
              <ModalFooter className="bg-content1">
                <Button variant="flat" onPress={onClose}>
                  关闭
                </Button>
                {currentDiagnosisForward && (
                  <Button
                    color="primary"
                    isLoading={diagnosisLoading}
                    onPress={() => handleDiagnose(currentDiagnosisForward)}
                  >
                    重新诊断
                  </Button>
                )}
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
      {/* 批量归零流量确认弹窗 */}
      <Modal
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={batchResetTrafficModalOpen}
        onOpenChange={setBatchResetTrafficModalOpen}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                <h2 className="text-xl font-bold">确认批量归零流量</h2>
              </ModalHeader>
              <ModalBody>
                <p>
                  确定要归零以下{" "}
                  <strong>{Array.from(selectedIds).length}</strong>{" "}
                  条转发的流量统计吗？
                </p>
                <p className="text-small text-default-500 mt-2">
                  归零后，当前周期流量将归档到历史，新周期从 0 开始统计。
                </p>
                <ul className="text-small text-default-500 mt-2 space-y-1">
                  {Array.from(selectedIds)
                    .slice(0, 5)
                    .map((id) => {
                      const forward = forwards.find((f) => f.id === id);

                      return forward ? (
                        <li key={id} className="truncate">
                          • {forward.name}
                        </li>
                      ) : null;
                    })}
                  {selectedIds.size > 5 && (
                    <li>... 还有 {selectedIds.size - 5} 条转发</li>
                  )}
                </ul>
              </ModalBody>
              <ModalFooter>
                <Button variant="flat" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="primary"
                  isLoading={batchResetTrafficLoading}
                  onPress={handleBatchResetTraffic}
                >
                  确认归零
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
      {/* 流量归零日志弹窗 */}
      <Modal
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={trafficResetLogModalOpen}
        size="md"
        onOpenChange={setTrafficResetLogModalOpen}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                <h2 className="text-xl font-bold">
                  流量归零日志 - {currentLogForward?.name}
                </h2>
              </ModalHeader>
              <ModalBody>
                {trafficResetLogsLoading ? (
                  <div className="flex items-center justify-center py-8">
                    <Spinner size="md" />
                  </div>
                ) : trafficResetLogs.length === 0 ? (
                  <div className="text-center text-default-500 py-8">
                    暂无归零记录
                  </div>
                ) : (
                  <div className="space-y-3 max-h-96 overflow-y-auto">
                    {trafficResetLogs.map((log) => (
                      <div
                        key={log.id}
                        className="p-3 rounded-lg border border-divider bg-default-50/50"
                      >
                        <div className="flex items-center justify-between mb-2">
                          <span className="text-sm font-medium text-foreground">
                            {log.operatorName}
                          </span>
                          <div className="flex items-center gap-2">
                            <span className="text-xs text-default-500">
                              {formatDateTime(log.createdTime)}
                            </span>
                            <Button
                              isIconOnly
                              className="w-6 h-6 min-w-6 text-danger hover:bg-danger/10"
                              size="sm"
                              variant="flat"
                              onPress={() => {
                                setLogToDelete(log.id);
                                setDeleteLogModalOpen(true);
                              }}
                            >
                              <svg
                                className="w-3.5 h-3.5"
                                fill="currentColor"
                                viewBox="0 0 20 20"
                              >
                                <path
                                  clipRule="evenodd"
                                  d="M9 2a1 1 0 00-.894.553L7.382 4H4a1 1 0 000 2v10a2 2 0 002 2h8a2 2 0 002-2V6a1 1 0 100-2h-3.382l-.724-1.447A1 1 0 0011 2H9zM7 8a1 1 0 012 0v6a1 1 0 11-2 0V8zm5-1a1 1 0 00-1 1v6a1 1 0 102 0V8a1 1 0 00-1-1z"
                                  fillRule="evenodd"
                                />
                              </svg>
                            </Button>
                          </div>
                        </div>
                        <div className="flex flex-col gap-1 w-full">
                          <div className="w-full">
                            <span className="text-default-500 text-sm block mb-1">
                              归零前流量
                            </span>
                            <div className="flex items-center justify-end gap-2 flex-wrap">
                              <span className="text-primary-600 text-sm whitespace-nowrap dark:text-primary-400">
                                ↑{formatFlow(log.inFlowBefore || 0)}
                              </span>
                              <span className="text-success-600 text-sm whitespace-nowrap dark:text-success-400">
                                ↓{formatFlow(log.outFlowBefore || 0)}
                              </span>
                              <span className="text-default-600 text-sm whitespace-nowrap font-medium">
                                总量{" "}
                                {formatFlow(
                                  (log.inFlowBefore || 0) +
                                    (log.outFlowBefore || 0),
                                )}
                              </span>
                            </div>
                          </div>
                          {log.reason && (
                            <div className="flex items-center justify-between w-full">
                              <span className="text-default-500 text-sm">
                                归零原因
                              </span>
                              <span className="text-red-500 text-sm">
                                {log.reason}
                              </span>
                            </div>
                          )}
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </ModalBody>
              <ModalFooter>
                <Button variant="flat" onPress={onClose}>
                  关闭
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>

      {/* 删除日志确认弹窗 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-[400px] rounded-xl",
        }}
        isOpen={deleteLogModalOpen}
        placement="center"
        onClose={() => setDeleteLogModalOpen(false)}
      >
        <ModalContent>
          <ModalHeader className="text-base font-semibold">
            确认删除
          </ModalHeader>
          <ModalBody className="py-4">
            <p className="text-sm text-default-600">
              确定要删除这条归零记录吗？此操作不可恢复。
            </p>
          </ModalBody>
          <ModalFooter>
            <Button variant="flat" onPress={() => setDeleteLogModalOpen(false)}>
              取消
            </Button>
            <Button color="danger" onPress={handleDeleteLog}>
              删除
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>

      {/* 批量删除确认弹窗 */}
      <Modal
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={batchDeleteModalOpen}
        onOpenChange={setBatchDeleteModalOpen}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader>确认删除</ModalHeader>
              <ModalBody>
                <p>
                  确定要删除选中的 {selectedIds.size} 条转发吗？此操作不可撤销。
                </p>
              </ModalBody>
              <ModalFooter>
                <Button variant="flat" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="danger"
                  isLoading={batchDeleteLoading}
                  onPress={handleBatchDelete}
                >
                  确认
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
      {/* 批量换隧道弹窗 */}
      <Modal
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={batchChangeTunnelModalOpen}
        onOpenChange={setBatchChangeTunnelModalOpen}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader>隧道</ModalHeader>
              <ModalBody>
                <p className="mb-4">
                  将选中的 {selectedIds.size} 条转发迁移到新隧道：
                </p>
                <Select
                  label="目标隧道"
                  placeholder="请选择目标隧道"
                  selectedKeys={
                    batchTargetTunnelId ? [String(batchTargetTunnelId)] : []
                  }
                  onSelectionChange={(keys) => {
                    const selected = Array.from(keys)[0];

                    setBatchTargetTunnelId(selected ? Number(selected) : null);
                  }}
                >
                  {tunnels.map((tunnel) => (
                    <SelectItem
                      key={tunnel.id.toString()}
                      textValue={
                        tunnel.remark
                          ? `${tunnel.name} (${tunnel.remark})`
                          : tunnel.name
                      }
                    >
                      <span>
                        {tunnel.name}
                        {tunnel.remark && (
                          <span className="text-xs text-default-400 ml-1">
                            ({tunnel.remark})
                          </span>
                        )}
                      </span>
                    </SelectItem>
                  ))}
                </Select>
              </ModalBody>
              <ModalFooter>
                <Button variant="flat" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="primary"
                  isDisabled={!batchTargetTunnelId}
                  isLoading={batchChangeTunnelLoading}
                  onPress={handleBatchChangeTunnel}
                >
                  确认换隧道
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
      {/* 搜索筛选弹窗 */}
      <Modal
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={isSearchModalOpen}
        placement="center"
        size="md"
        onOpenChange={setIsSearchModalOpen}
      >
        <ModalContent>
          {() => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                搜索筛选转发
              </ModalHeader>
              <ModalBody>
                <div className="flex flex-col gap-4 py-2">
                  <Input
                    label="转发名称 (模糊)"
                    placeholder="请输入转发名称关键字"
                    value={searchParams.name}
                    variant="bordered"
                    onChange={(e) =>
                      setSearchParams((prev) => ({
                        ...prev,
                        name: e.target.value,
                      }))
                    }
                  />
                  <Input
                    label="入口监听端口 (精确)"
                    placeholder="请输入具体端口号"
                    type="number"
                    value={searchParams.inPort}
                    variant="bordered"
                    onChange={(e) =>
                      setSearchParams((prev) => ({
                        ...prev,
                        inPort: e.target.value,
                      }))
                    }
                  />
                  <Input
                    label="落地地址或端口 (模糊)"
                    placeholder="请输入目标 IP、域名或端口"
                    value={searchParams.remoteAddr}
                    variant="bordered"
                    onChange={(e) =>
                      setSearchParams((prev) => ({
                        ...prev,
                        remoteAddr: e.target.value,
                      }))
                    }
                  />
                </div>
              </ModalBody>
              <ModalFooter>
                <Button
                  color="primary"
                  variant="flat"
                  onPress={() => {
                    setSearchParams({
                      name: "",
                      userId: tokenUserId ? tokenUserId.toString() : "all",
                      tunnelId: "all",
                      speedLimitId: undefined,
                      inPort: "",
                      remoteAddr: "",
                    });
                  }}
                >
                  归零
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
    </AnimatedPage>
  );
}
// ─── Connection Count Cell (list display) ──────────────────────────────────
// ─── Connection Limit Field (form input) ───────────────────────────────────
function ConnectionLimitField({
  value,
  onChange,
}: {
  value: number;
  onChange: (val: number) => void;
}) {
  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const raw = e.target.value.trim();

    if (raw === "") {
      onChange(0);

      return;
    }
    const num = parseInt(raw, 10);

    if (isNaN(num) || num < 0) {
      onChange(0);
    } else if (num > 9999) {
      onChange(9999);
    } else {
      onChange(num);
    }
  };

  return (
    <div className="space-y-2">
      <TipLabel
        className="text-sm font-medium text-foreground"
        text="连接数限制"
        tip="gost 与 nftables 都生效；留空 = 不限制。"
      />
      <Input
        aria-label="连接数限制"
        placeholder="不限制"
        type="number"
        value={value > 0 ? value.toString() : ""}
        variant="bordered"
        onChange={handleChange}
      />
    </div>
  );
}
// ─── Client IP Limit Field (form input) ────────────────────────────────────
function ClientIPLimitField({
  value,
  onChange,
}: {
  value: number;
  onChange: (val: number) => void;
}) {
  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const raw = e.target.value.trim();

    if (raw === "") {
      onChange(0);

      return;
    }
    const num = parseInt(raw, 10);

    if (isNaN(num) || num < 0) {
      onChange(0);
    } else if (num > 9999) {
      onChange(9999);
    } else {
      onChange(num);
    }
  };

  return (
    <div className="space-y-2">
      <TipLabel
        className="text-sm font-medium text-foreground"
        text="接入IP数限制"
        tip="gost 与 nftables 都生效（nftables 约每秒更新）；留空 = 不限制。"
      />
      <Input
        aria-label="接入IP数限制"
        placeholder="不限制"
        type="number"
        value={value > 0 ? value.toString() : ""}
        variant="bordered"
        onChange={handleChange}
      />
    </div>
  );
}
// ─── Traffic Limit Field (form input) ──────────────────────────────────────
function TrafficLimitField({
  value,
  onChange,
}: {
  value: number;
  onChange: (val: number) => void;
}) {
  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const raw = e.target.value.trim();

    if (raw === "") {
      onChange(0);

      return;
    }
    const num = parseFloat(raw);

    if (isNaN(num) || num < 0) {
      onChange(0);
    } else if (num > 1000000) {
      onChange(1000000);
    } else {
      onChange(num);
    }
  };

  return (
    <div className="space-y-2">
      <TipLabel
        className="text-sm font-medium text-foreground"
        text="流量控制（双向）"
        tip="按双向计算：(上传+下载)×倍率×2；留空 = 不限制。"
      />
      <Input
        aria-label="流量控制（双向）"
        description="单位 GB"
        placeholder="不限制"
        type="number"
        value={value > 0 ? value.toString() : ""}
        variant="bordered"
        onChange={handleChange}
      />
    </div>
  );
}
// ─── Expiry Time Field (form input) ────────────────────────────────────────
function ExpiryTimeField({
  value,
  onChange,
}: {
  value: number | null;
  onChange: (val: number | null) => void;
}) {
  return (
    <div className="space-y-2">
      <DatePicker
        showMonthAndYearPickers
        label={<TipLabel text="有效期" tip="留空 = 永不过期。" />}
        value={timestampToCalendarDate(value)}
        onChange={(date) => {
          onChange(calendarDateToTimestamp(date));
        }}
      >
        <DatePresets
          onChange={(timestamp) => {
            onChange(timestamp === 0 ? null : timestamp);
          }}
        />
      </DatePicker>
    </div>
  );
}
