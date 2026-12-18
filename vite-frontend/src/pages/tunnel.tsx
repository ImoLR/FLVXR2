import type { LeiKwanNodeDetection } from "@/api/types";
import type {
  BatchOperationFailure,
  PathTunnelApiItem,
  PathTunnelDetailApiItem,
  TunnelBatchDeletePreviewApiData,
  TunnelDeletePreviewApiData,
} from "@/api/types";
import type { TunnelGroupNewApiItem } from "@/api/types";
import type { LeiKwanPipe } from "@/api/leikwan";

import { verticalListSortingStrategy } from "@dnd-kit/sortable";
import {
  useState,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useCallback,
} from "react";
import toast from "react-hot-toast";
import { PenLine } from "lucide-react";
import {
  DndContext,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  type DragEndEvent,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import {
  SortableContext,
  arrayMove,
  rectSortingStrategy,
  sortableKeyboardCoordinates,
  useSortable,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { useLocation, useNavigate } from "react-router-dom";

import { TunnelGroupManager } from "./tunnel/tunnel-group-manager";
import { WGPathManager } from "./tunnel/wg-path-manager";

import { formatLeiKwanTarget, leiKwanNodeHost } from "@/api/leikwan";
import { LeiKwanProgressModal } from "@/pages/leikwan/progress-modal";
import { SearchBar } from "@/components/search-bar";
import { usePullToRefresh } from "@/hooks/usePullToRefresh";
import { AnimatedPage } from "@/components/animated-page";
import { FlowStrip } from "@/components/flow-strip";
import { HelpTip, TipLabel, TipLines } from "@/components/help-tip";
import { AttentionIcon } from "@/pages/landing/admin-attention";
import { BatchActionResultModal } from "@/components/batch-action-result-modal";
import { Card, CardBody, CardHeader } from "@/shadcn-bridge/heroui/card";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Input, Textarea } from "@/shadcn-bridge/heroui/input";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";
import {
  Dropdown,
  DropdownTrigger,
  DropdownMenu,
  DropdownItem,
} from "@/shadcn-bridge/heroui/dropdown";
import {
  Modal,
  ModalContent,
  ModalHeader,
  ModalBody,
  ModalFooter,
} from "@/shadcn-bridge/heroui/modal";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { Divider } from "@/shadcn-bridge/heroui/divider";
import { Alert } from "@/shadcn-bridge/heroui/alert";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import { Switch } from "@/shadcn-bridge/heroui/switch";
import { Progress } from "@/shadcn-bridge/heroui/progress";
import { Radio, RadioGroup } from "@/shadcn-bridge/heroui/radio";
import {
  getTunnelGroupNewList,
  createTunnel,
  batchDeleteTunnelsWithForwards,
  getTunnelList,
  updateTunnel,
  updateTunnelRegion,
  updateTunnelWarmPool,
  deleteTunnelWithForwards,
  getNodeList,
  diagnoseTunnel,
  updateTunnelOrder,
  batchRedeployTunnels,
  previewBatchTunnelDelete,
  previewTunnelDelete,
  tunnelFilterAffected,
  type TunnelFilterAffectedRule,
  applyPathTunnel,
  deletePathTunnel,
  getPathTunnelDetail,
  getPathTunnelList,
  getPathTunnelStatus,
  removePathTunnel,
} from "@/api";
import { PageLoadingState } from "@/components/page-state";
import {
  TreeGroupChevron,
  TreeGroupFooter,
  TreeGroupHeader,
  treeGroupHeaderClass,
  treeGroupWrapperClass,
} from "@/components/tree-group";
import {
  buildDiagnosisFallbackResult,
  type DiagnosisEntry,
  getDiagnosisQualityDisplay,
  type DiagnosisResult,
} from "@/pages/tunnel/diagnosis";
import { diagnoseTunnelStream } from "@/api/diagnosis-stream";
import {
  createTunnelFormDefaults,
  getTunnelFlowDisplay,
  getTunnelTypeDisplay,
  validateTunnelForm,
} from "@/pages/tunnel/form";
import { useLocalStorageState } from "@/hooks/use-local-storage-state";
import { EntryIpPicker } from "@/pages/tunnel/entry-ip-picker";
import { landingToneClass } from "@/pages/landing/pill";
import {
  addressKey,
  nodeIpOptions,
  parseExtraIPs,
  splitEntryAddresses,
} from "@/utils/node-ips";
import { getRoleId } from "@/utils/session";
import {
  buildPendingGroupScroll,
  settleGroupScroll,
  type PendingGroupScroll,
} from "@/utils/group-accordion";
import { loadStoredOrder, saveOrder } from "@/utils/order-storage";
import {
  MULTI_REGION,
  REGION_CODES,
  compareRegions,
  exitRegionKey,
  exitRegionLabel,
  regionLabel,
  regionTone,
  type RegionTone,
} from "@/utils/region";
import {
  BEST_PATH_HINT,
  BestPathChips,
  type BestPathState,
  normalizeBestPathState,
} from "@/pages/tunnel/best-path-chips";
import { WarmPoolTag, type WarmPoolState } from "@/pages/tunnel/warm-pool-tag";
import {
  buildBatchFailureMessage,
  extractBatchFailures,
  extractApiErrorMessage,
} from "@/api/error-message";
interface ChainTunnel {
  nodeId: number;
  protocol?: string;
  strategy?: string;
  chainType?: number;
  inx?: number;
  port?: number;
  connectIpType?: string;
  connectIp?: string;
}
interface Tunnel {
  // Raw name with the {入口} placeholder (admin list only, plan 152).
  nameTemplate?: string;
  id: number;
  leikwanPipeId?: number;
  leikwanPipe?: LeiKwanPipe | null;
  wgPathId?: number;
  isWGPath?: boolean;
  wgStatus?: string;
  inx?: number;
  name: string;
  type: number;
  entryNodes?: Array<{
    id: number;
    name: string;
    region: string;
    regionCity: string;
  }>;
  exitRegions?: string[];
  // Plan 184 (admin list): 「显示地区」 override ('' = automatic) and the real
  // exit regions behind it.
  regionOverride?: string;
  autoExitRegions?: string[];
  inNodeId: ChainTunnel[];
  outNodeId?: ChainTunnel[];
  chainNodes?: ChainTunnel[][];
  inIp: string;
  outIp?: string;
  protocol?: string;
  flow: number;
  trafficRatio: number;
  ipPreference?: string;
  ruleBest?: number; // plan 180 「规则最优」
  warmPool?: number; // plan 244 「预热池」 (0 = off)
  warmPoolState?: WarmPoolState | null; // plan 244 speed-up tag (admin)
  status: number;
  createdTime: string;
  tunnelGroupId?: number | null;
  remark?: string;
  bestPathState?: BestPathState | null;
  // Plan 434 (admin): hops a node's entry gateway would swallow (⚠).
  gatewayHopIssues?: string[];
  http?: number;
  tls?: number;
  socks?: number;
  blockOther?: number;
  speedId?: number | null;
  speedLimitName?: string | null;
}
interface Node extends LeiKwanNodeDetection {
  id: number;
  name: string;
  status: number; // 1: 在线, 0: 离线
  intranetIp?: string; // 内网 IP
  serverIp?: string;
  serverIpV4?: string;
  serverIpV6?: string;
  egressIpFamily?: string;
  egressDetected?: "" | "v4" | "v6" | "dual";
  egressDetectedAt?: number;
  extraIPs?: string;
  remark?: string;
  isRemote?: number;
  region?: string;
  regionCity?: string;
  // Plan 434 (admins): 「入口协议限制」 + 「入口运营商标签」.
  entryProtocolAllow?: string[] | null;
  entryCarriers?: Record<string, string> | null;
}
// Plan 434: the tunnel transports of the hop pickers, in menu order.
const HOP_TRANSPORTS = [
  ["tcp", "TCP"],
  ["mtcp", "MTCP"],
  ["tls", "TLS"],
  ["mtls", "MTLS"],
  ["wss", "WSS"],
  ["mwss", "MWSS"],
] as const;

/** Plan 434: transport → why the gateway of one of these nodes swallows it
 *  (same wording as the backend refusal). */
function hopTransportBlocked(nodeIds: number[], nodes: Node[]) {
  const out: Record<string, string> = {};

  for (const id of nodeIds) {
    const node = nodes.find((item) => item.id === id);
    const allow = node?.entryProtocolAllow;

    if (!node || !allow?.length) continue;
    const passes = HOP_TRANSPORTS.filter(([key]) => allow.includes(key)).map(
      ([, label]) => label,
    );

    for (const [key, label] of HOP_TRANSPORTS)
      if (!allow.includes(key) && !out[key])
        out[key] = `「${node.name}」的入口网关会拦截 ${label} 隧道${
          passes.length
            ? `（只放行 ${passes.join(" / ")}）`
            : "（不放行任何隧道协议）"
        }`;
  }

  return out;
}
// Apply only the entry selection delta, preserving custom address tokens.
function syncEntryAddresses(
  value: string,
  oldIds: number[],
  newIds: number[],
  nodes: Node[],
  preference: string,
): string {
  const oldSet = new Set(oldIds);
  const newSet = new Set(newIds);

  if (oldSet.size === newSet.size && oldIds.every((id) => newSet.has(id))) {
    return value;
  }
  const normalize = (address: string) =>
    address.trim().replace(/^\[|\]$/g, "").toLowerCase();
  const removed = new Set<string>();
  const kept = new Set<string>();

  for (const node of nodes) {
    const target = newSet.has(node.id)
      ? kept
      : oldSet.has(node.id)
        ? removed
        : null;

    for (const address of [
      node.serverIpV4,
      node.serverIpV6,
      node.serverIp,
      ...parseExtraIPs(node.extraIPs),
    ]) {
      if (address?.trim()) target?.add(normalize(address));
    }
  }
  const addresses = (ids: number[]) =>
    ids.flatMap((id) => {
      const node = nodes.find((item) => item.id === id);

      if (!node) return [];
      const families = (
        preference.trim() === "v6"
          ? [node.serverIpV6, node.serverIpV4]
          : [node.serverIpV4, node.serverIpV6]
      )
        .map((address) => address?.trim() || "")
        .filter(Boolean);

      return families.length ? families : [node.serverIp?.trim() || ""];
    });
  const tokens = value
    .split(/[,\r\n]/)
    .map((token) => token.trim())
    .filter(
      (token) =>
        token && (!removed.has(normalize(token)) || kept.has(normalize(token))),
    );
  const seen = new Set(tokens.map(normalize));

  for (const address of addresses(newIds.filter((id) => !oldSet.has(id)))) {
    if (address && !seen.has(normalize(address))) {
      tokens.push(address);
      seen.add(normalize(address));
    }
  }
  return (tokens.length ? tokens : [...new Set(addresses(newIds))])
    .filter(Boolean)
    .join("\n");
}

interface TunnelForm {
  id?: number;
  leikwanPipeId?: number;
  name: string;
  type: number;
  inNodeId: ChainTunnel[];
  outNodeId?: ChainTunnel[];
  chainNodes?: ChainTunnel[][];
  flow: number;
  trafficRatio: number;
  inIp: string;
  ipPreference: string;
  status: number;
  tunnelGroupId: number | null;
  remark: string;
  http: number;
  tls: number;
  socks: number;
  blockOther: number;
  speedId: number | null;
  // Plan 180 「规则最优」: 1 on (default), 0 off.
  ruleBest?: number;
  warmPool?: number; // plan 244 「预热池」
  // Plan 184 「显示地区」: '' = automatic.
  regionOverride: string;
}
interface BatchProgressState {
  active: boolean;
  label: string;
  percent: number;
}
interface BatchResultModalState {
  failures: BatchOperationFailure[];
  open: boolean;
  summary: string;
  title: string;
}
type TunnelGroupingMode = "region" | "custom" | "none";
// Plan 178: grouped views (region / custom) as a tree like the rules page:
// top-level groups (入口 / 隧道分组) → in region mode exit-region sub-groups →
// tunnels. A multi-entry tunnel is listed under each of its entries.
interface TunnelTreeSub {
  key: string;
  label: string;
  region: string;
  title?: string;
  tunnels: Tunnel[];
}
interface TunnelTreeGroup {
  key: string;
  label: string;
  color?: string;
  // region mode only
  subs: TunnelTreeSub[] | null;
  // every tunnel of the group, in display order (one entry per tunnel)
  tunnels: Tunnel[];
}
interface TunnelListRowOptions {
  key: string;
  sortableId: number | string;
  sortDisabled: boolean;
  // tree view: classes for the first (checkbox) cell
  treeCellClassName?: string;
  hideRegionChip?: boolean;
}
interface TunnelCardOptions {
  key: string;
  sortableId: number | string;
  sortDisabled: boolean;
  className?: string;
  hideRegionChip?: boolean;
  hideGroupChip?: boolean;
}
// Plan 178 r3: region boxes get one colour per exit region ("multi",
// utils/region.ts regionTone). "amber" = the round-2 look (one amber for
// every region). A build-time choice, not a user setting.
const TUNNEL_REGION_COLORS = "multi" as "multi" | "amber";
const tunnelRegionTone = (region: string): RegionTone =>
  TUNNEL_REGION_COLORS === "amber" ? "amber" : regionTone(region);

type TunnelDeleteAction = "replace" | "delete_forwards";
const EMPTY_BATCH_RESULT_MODAL_STATE: BatchResultModalState = {
  failures: [],
  open: false,
  summary: "",
  title: "",
};
const SortableListRowItem = ({
  id,
  disabled = false,
  children,
}: {
  id: number | string;
  disabled?: boolean;
  children: (props: any) => any;
}) => {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id, disabled });
  const style: React.CSSProperties = {
    transform: transform
      ? CSS.Transform.toString({
          ...transform,
          x: 0,
          y: Math.round(transform.y),
        })
      : undefined,
    transition: isDragging ? undefined : transition || undefined,
    opacity: isDragging ? 0.9 : 1,
    zIndex: isDragging ? 50 : 1,
    position: isDragging ? "relative" : undefined,
    backgroundColor: isDragging ? "var(--heroui-content2)" : undefined,
    boxShadow: isDragging ? "0 10px 15px -3px rgba(0, 0, 0, 0.1)" : undefined,
  };

  return children({ setNodeRef, style, attributes, listeners });
};
const SortableItem = ({
  id,
  disabled = false,
  className,
  children,
}: {
  id: number | string;
  disabled?: boolean;
  className?: string;
  children: (listeners: any) => any;
}) => {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id, disabled });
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
      className={className}
      style={style}
      {...(disabled ? {} : attributes)}
    >
      {children(listeners)}
    </div>
  );
};
const DEFAULT_TUNNEL_DELETE_ACTION: TunnelDeleteAction = "replace";
const TUNNEL_ORDER_KEY = "tunnel-order";
const TUNNEL_VIEW_MODE_KEY = "tunnel_view_mode";
const mapChainNodes = (nodes: any[]) =>
  (nodes || []).map((n) => ({
    ...n,
    connectIpType: n.connectIpType ?? n.connect_ip_type ?? "",
    connectIp: n.connectIp ?? n.connect_ip ?? "",
    port: n.port || n.allocatedPort || n.allocated_port || 0,
  }));

// Plan 184 「显示地区」 options: 自动 + the node region editor's list.
const REGION_OVERRIDE_AUTO = "auto";
const REGION_OVERRIDE_OPTIONS = [...REGION_CODES].sort(compareRegions);

// Plan 184: the edit form minus 显示地区 (and plan 244 预热池) — equal to the
// opened form means only those changed (saved without a redeploy).
const tunnelFormSignature = (form: TunnelForm) =>
  JSON.stringify({ ...form, regionOverride: "", warmPool: 0 });

const mapTunnelApiItems = (items: any[]): Tunnel[] => {
  return (items || []).map((tunnel) => ({
    ...tunnel,
    inx: tunnel.inx ?? 0,
    inNodeId: Array.isArray(tunnel.inNodeId)
      ? mapChainNodes(tunnel.inNodeId)
      : Array.isArray(tunnel.in_node_id)
        ? mapChainNodes(tunnel.in_node_id)
        : [],
    outNodeId: Array.isArray(tunnel.outNodeId)
      ? mapChainNodes(tunnel.outNodeId)
      : Array.isArray(tunnel.out_node_id)
        ? mapChainNodes(tunnel.out_node_id)
        : [],
    chainNodes: Array.isArray(tunnel.chainNodes)
      ? tunnel.chainNodes.map(mapChainNodes)
      : Array.isArray(tunnel.chain_nodes)
        ? tunnel.chain_nodes.map(mapChainNodes)
        : [],
    inIp: tunnel.inIp || tunnel.in_ip || "",
    flow: tunnel.flow ?? 1,
    trafficRatio: tunnel.trafficRatio ?? 1,
    status: typeof tunnel.status === "number" ? tunnel.status : 0,
    createdTime: tunnel.createdTime || "",
    tunnelGroupId: tunnel.tunnelGroupId ?? null,
    remark: tunnel.remark || "",
    speedId: tunnel.speedId ?? null,
    speedLimitName: tunnel.speedLimitName ?? null,
    bestPathState: normalizeBestPathState(tunnel.bestPathState),
  }));
};

const orderedWGPathNodeIds = (detail: PathTunnelDetailApiItem) => {
  const segments = [...(detail.segments || [])].sort(
    (a, b) => (a.sequence || 0) - (b.sequence || 0),
  );

  if (segments.length === 0) return [] as number[];
  const ids = [Number(segments[0].fromNodeId)];

  segments.forEach((segment) => {
    const id = Number(segment.toNodeId);

    if (Number.isFinite(id) && !ids.includes(id)) ids.push(id);
  });

  return ids.filter((id) => Number.isFinite(id) && id > 0);
};

const mapWGPathToTunnel = (detail: PathTunnelDetailApiItem): Tunnel => {
  const path = detail.path;
  const nodeIds = orderedWGPathNodeIds(detail);
  const entryNodeId = nodeIds[0] || 0;
  const exitNodeId = nodeIds[nodeIds.length - 1] || 0;
  const chainNodeIds = nodeIds.slice(1, -1);

  return {
    id: -Number(path.id),
    wgPathId: Number(path.id),
    isWGPath: true,
    wgStatus: path.status,
    inx: 0,
    name: path.name,
    type: 3,
    inNodeId: entryNodeId ? [{ nodeId: entryNodeId, chainType: 1 }] : [],
    outNodeId: exitNodeId ? [{ nodeId: exitNodeId, chainType: 2 }] : [],
    chainNodes: chainNodeIds.map((nodeId) => [{ nodeId, chainType: 2 }]),
    inIp: "",
    flow: path.flow ?? 1,
    trafficRatio: path.trafficRatio ?? 1,
    status: path.status === "active" ? 1 : 0,
    createdTime: path.createdTime ? String(path.createdTime) : "",
    tunnelGroupId: path.tunnelGroupId ?? null,
    remark: path.remark || "",
    bestPathState: null,
  };
};

export default function TunnelPage() {
  const isAdmin = getRoleId() === 0;
  const location = useLocation();
  const navigate = useNavigate();
  const [editingPipe, setEditingPipe] = useState<LeiKwanPipe | null>(null);
  const [pipeConfirmOpen, setPipeConfirmOpen] = useState(false);
  const [progressPipeId, setProgressPipeId] = useState<number | null>(null);
  const [deleteLeikwanForward, setDeleteLeikwanForward] = useState(false);
  const [batchDeleteLeikwanForward, setBatchDeleteLeikwanForward] =
    useState(false);
  const pipeNavigationHandled = useRef("");
  const [loading, setLoading] = useState(true);
  const [tunnels, setTunnels] = useState<Tunnel[]>([]);
  const [tunnelOrder, setTunnelOrder] = useState<number[]>([]);
  const [nodes, setNodes] = useState<Node[]>([]);
  const [searchKeyword, setSearchKeyword] = useLocalStorageState(
    "tunnel-search-keyword",
    "",
  );
  const [isSearchVisible, setIsSearchVisible] = useState(false);
  // 弹窗状态
  const [modalOpen, setModalOpen] = useState(false);
  const [deleteModalOpen, setDeleteModalOpen] = useState(false);
  const [diagnosisModalOpen, setDiagnosisModalOpen] = useState(false);
  const [isEdit, setIsEdit] = useState(false);
  const [wgTunnelMode, setWGTunnelMode] = useState(false);
  const [wgEditPathId, setWGEditPathId] = useState<number | null>(null);
  const [submitLoading, setSubmitLoading] = useState(false);
  const editBaselineRef = useRef<{
    signature: string;
    regionOverride: string;
    warmPool: number;
  } | null>(null);
  const [deleteLoading, setDeleteLoading] = useState(false);
  const [deletePreviewLoading, setDeletePreviewLoading] = useState(false);
  const [diagnosisLoading, setDiagnosisLoading] = useState(false);
  const [tunnelToDelete, setTunnelToDelete] = useState<Tunnel | null>(null);
  const [tunnelDeletePreview, setTunnelDeletePreview] =
    useState<TunnelDeletePreviewApiData | null>(null);
  const [deleteAction, setDeleteAction] = useState<TunnelDeleteAction>(
    DEFAULT_TUNNEL_DELETE_ACTION,
  );
  const [deleteTargetTunnelId, setDeleteTargetTunnelId] = useState<
    number | null
  >(null);
  const [currentDiagnosisTunnel, setCurrentDiagnosisTunnel] =
    useState<Tunnel | null>(null);
  const [diagnosisResult, setDiagnosisResult] =
    useState<DiagnosisResult | null>(null);
  const [diagnosisProgress, setDiagnosisProgress] = useState({
    total: 0,
    completed: 0,
    success: 0,
    failed: 0,
    timedOut: false,
  });
  const diagnosisAbortRef = useRef<AbortController | null>(null);
  // 表单状态
  const [form, setForm] = useState<TunnelForm>(createTunnelFormDefaults());
  // Plan 224: rules the newly turned-on 屏蔽 TLS / HTTP would break.
  const [filterAffected, setFilterAffected] = useState<
    TunnelFilterAffectedRule[]
  >([]);
  const savedFilter = tunnels.find((tunnel) => tunnel.id === form.id);
  const turningOnTLS = form.tls === 1 && savedFilter?.tls !== 1;
  const turningOnHTTP = form.http === 1 && savedFilter?.http !== 1;

  useEffect(() => {
    if (
      !modalOpen ||
      !isEdit ||
      !form.id ||
      (!turningOnTLS && !turningOnHTTP)
    ) {
      setFilterAffected([]);

      return;
    }
    let disposed = false;

    void tunnelFilterAffected({
      id: form.id,
      tls: turningOnTLS ? 1 : 0,
      http: turningOnHTTP ? 1 : 0,
    }).then((res) => {
      if (!disposed && res.code === 0) setFilterAffected(res.data?.rules || []);
    });

    return () => {
      disposed = true;
    };
  }, [modalOpen, isEdit, form.id, turningOnTLS, turningOnHTTP]);
  // 表单验证错误
  const [errors, setErrors] = useState<{ [key: string]: string }>({});
  // 👇 新增这行：用于暂存正在编辑中的文本框内容，防止逗号被吞
  const [focusedInputs, setFocusedInputs] = useState<Record<string, string>>(
    {},
  );
  // 批量操作相关状态
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [batchDeleteModalOpen, setBatchDeleteModalOpen] = useState(false);
  const [batchDeletePreviewLoading, setBatchDeletePreviewLoading] =
    useState(false);
  const [batchDeletePreview, setBatchDeletePreview] =
    useState<TunnelBatchDeletePreviewApiData | null>(null);
  const [batchDeleteAction, setBatchDeleteAction] =
    useState<TunnelDeleteAction>(DEFAULT_TUNNEL_DELETE_ACTION);
  const [batchDeleteTargetTunnelId, setBatchDeleteTargetTunnelId] = useState<
    number | null
  >(null);
  const [batchLoading, setBatchLoading] = useState(false);
  const [batchProgress, setBatchProgress] = useState<BatchProgressState>({
    active: false,
    label: "",
    percent: 0,
  });
  const [batchResultModal, setBatchResultModal] =
    useState<BatchResultModalState>(EMPTY_BATCH_RESULT_MODAL_STATE);
  // 视图模式状态
  const [viewMode, setViewMode] = useState<"card" | "list">(() => {
    const stored = localStorage.getItem(TUNNEL_VIEW_MODE_KEY);

    return stored === "list" || stored === "card" ? stored : "card";
  });
  const [groupingMode, setGroupingMode] =
    useLocalStorageState<TunnelGroupingMode>("tunnel-grouping-mode", "region");
  const [regionFilters, setRegionFilters] = useLocalStorageState<string[]>(
    "tunnel-region-filters",
    [],
  );
  // Plan 178: groups start collapsed and at most one is open (accordion, like
  // the rules page); one open key per grouping mode. Plan 289: kept in memory
  // only — every visit starts with every group collapsed (old stored keys:
  // utils/forget-group-open). Exit-region sub-groups are open whenever their
  // entry opens (closing one lasts until the entry closes). While a filter is
  // active every match is open and clicks only apply to that filter session.
  const [savedOpenTunnelGroups, setSavedOpenTunnelGroups] = useState<
    Partial<Record<TunnelGroupingMode, string>>
  >({});
  const [closedTunnelSubGroups, setClosedTunnelSubGroups] = useState<
    Set<string>
  >(() => new Set());
  const [filterClosedTunnelGroups, setFilterClosedTunnelGroups] = useState<
    Set<string>
  >(() => new Set());
  const pendingGroupScrollRef = useRef<PendingGroupScroll | null>(null);
  const [groupScrollSeq, setGroupScrollSeq] = useState(0);
  // 视图模式切换
  const handleViewModeToggle = useCallback(() => {
    const newMode = viewMode === "card" ? "list" : "card";

    setViewMode(newMode);
    localStorage.setItem(TUNNEL_VIEW_MODE_KEY, newMode);
  }, [viewMode, setViewMode]);
  // 隧道分组状态
  const [tunnelGroupsNew, setTunnelGroupsNew] = useState<
    TunnelGroupNewApiItem[]
  >([]);
  const [groupManagerOpen, setGroupManagerOpen] = useState(false);
  // 筛选状态
  const [tunnelFilterMode] = useLocalStorageState<
    "all" | "enabled" | "disabled"
  >("tunnel-filter-mode", "all");
  const [filterGroupId, setFilterGroupId] = useLocalStorageState<number | null>(
    "tunnel-filter-group-id",
    null,
  );
  const activeFilterCount =
    (groupingMode === "custom" && filterGroupId !== null ? 1 : 0) +
    (searchKeyword.trim() ? 1 : 0) +
    regionFilters.length;
  // 列表模式选中行
  const [selectedTunnelIds, setSelectedTunnelIds] = useState<Set<number>>(
    new Set(),
  );

  useEffect(() => {
    return () => {
      diagnosisAbortRef.current?.abort();
      diagnosisAbortRef.current = null;
    };
  }, []);
  const applyTunnelList = useCallback((items: Tunnel[]) => {
    setTunnels(items);
    const hasDbOrdering = items.some(
      (tunnel) => tunnel.inx !== undefined && tunnel.inx !== 0,
    );

    if (hasDbOrdering) {
      const dbOrder = [...items]
        .sort((a, b) => (a.inx ?? 0) - (b.inx ?? 0))
        .map((tunnel) => tunnel.id);

      setTunnelOrder(dbOrder);

      return;
    }
    setTunnelOrder(
      loadStoredOrder(
        TUNNEL_ORDER_KEY,
        items.map((tunnel) => tunnel.id),
      ),
    );
  }, []);
  const refreshTunnelList = useCallback(
    async (withLoading = true) => {
      if (withLoading) {
        setLoading(true);
      }
      try {
        const [tunnelsRes, wgPathsRes] = await Promise.all([
          getTunnelList(),
          isAdmin
            ? getPathTunnelList()
            : Promise.resolve({ code: 0, msg: "", data: [] }),
        ]);

        if (tunnelsRes.code === 0) {
          const normalTunnels = mapTunnelApiItems(tunnelsRes.data || []);
          let wgTunnels: Tunnel[] = [];

          if (wgPathsRes.code === 0 && Array.isArray(wgPathsRes.data)) {
            const details = await Promise.all(
              (wgPathsRes.data as PathTunnelApiItem[]).map((path) =>
                getPathTunnelDetail(path.id),
              ),
            );

            wgTunnels = details
              .filter((res) => res.code === 0 && res.data)
              .map((res) => mapWGPathToTunnel(res.data));
          }
          applyTunnelList([...normalTunnels, ...wgTunnels]);
        } else {
          toast.error(tunnelsRes.msg || "获取隧道列表失败");
        }
      } catch {
        toast.error("获取隧道列表失败");
      } finally {
        if (withLoading) {
          setLoading(false);
        }
      }
    },
    [applyTunnelList, isAdmin],
  );
  const refreshNodes = useCallback(async () => {
    try {
      const nodesRes = await getNodeList();

      if (nodesRes.code === 0) {
        setNodes(nodesRes.data || []);
      }
    } catch {}
  }, []);
  // 加载隧道分组
  const loadTunnelGroupsNew = useCallback(async () => {
    const res = await getTunnelGroupNewList();

    if (res.code === 0) {
      setTunnelGroupsNew(res.data);
    }
  }, []);
  // 加载所有数据
  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      await Promise.all([
        refreshTunnelList(false),
        refreshNodes(),
        loadTunnelGroupsNew(),
      ]);
    } catch {
      toast.error("加载数据失败");
    } finally {
      setLoading(false);
    }
  }, [refreshNodes, refreshTunnelList, loadTunnelGroupsNew]);

  useEffect(() => {
    loadData();
  }, [loadData]);
  usePullToRefresh(loadData);
  const resetDeleteState = useCallback(() => {
    setDeleteLoading(false);
    setDeletePreviewLoading(false);
    setTunnelToDelete(null);
    setTunnelDeletePreview(null);
    setDeleteAction(DEFAULT_TUNNEL_DELETE_ACTION);
    setDeleteTargetTunnelId(null);
  }, []);
  const handleDeleteModalOpenChange = useCallback(
    (open: boolean) => {
      setDeleteModalOpen(open);
      if (!open) {
        resetDeleteState();
      }
    },
    [resetDeleteState],
  );
  const resetBatchDeleteState = useCallback(() => {
    setBatchDeletePreviewLoading(false);
    setBatchDeletePreview(null);
    setBatchDeleteAction(DEFAULT_TUNNEL_DELETE_ACTION);
    setBatchDeleteTargetTunnelId(null);
  }, []);
  const handleBatchDeleteModalOpenChange = useCallback(
    (open: boolean) => {
      setBatchDeleteModalOpen(open);
      if (!open) {
        resetBatchDeleteState();
      }
    },
    [resetBatchDeleteState],
  );
  // 🎯 智能检测1：计算当前选中节点“理应”对应的最新域名/IP
  const expectedInIps = useMemo(() => {
    const ips = form.inNodeId
      .map((ct) => {
        const n = nodes.find((item) => item.id === ct.nodeId);

        if (!n) return "";

        return (
          n.serverIpV4 ||
          n.serverIpV6 ||
          n.intranetIp ||
          n.serverIp ||
          ""
        ).trim();
      })
      .filter(Boolean);

    return ips.join("\n");
  }, [form.inNodeId, nodes]);
  // 🎯 智能检测2：判断隧道当前地址是否已经过期（与节点最新配置不符）
  const isInIpOutdated = useMemo(() => {
    if (!form.inIp || !expectedInIps) return false;
    const current = form.inIp
      .split("\n")
      .map((s) => s.trim())
      .filter(Boolean)
      .join("\n");

    if (current === expectedInIps) return false;
    // A selection made only of the entry nodes' current IPs is a deliberate pick.
    const known = new Set(
      form.inNodeId.flatMap((ct) => {
        const n = nodes.find((item) => item.id === ct.nodeId);

        return n
          ? [...nodeIpOptions(n).map((option) => option.ip), n.intranetIp || ""]
              .filter((ip) => ip.trim())
              .map(addressKey)
          : [];
      }),
    );
    const tokens = splitEntryAddresses(form.inIp);

    return !(
      tokens.length > 0 && tokens.every((token) => known.has(addressKey(token)))
    );
  }, [form.inIp, expectedInIps, form.inNodeId, nodes]);
  // 表单验证
  const validateForm = (): boolean => {
    const newErrors = validateTunnelForm(form, nodes);

    setErrors(newErrors);

    return Object.keys(newErrors).length === 0;
  };
  const copyToClipboard = (text: string, label: string) => {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard
          .writeText(text)
          .then(() => {
            toast.success(`${label}已复制到剪贴板`);
          })
          .catch(() => {
            toast.error("复制失败，请手动选择文本复制");
          });
      } else {
        const textArea = document.createElement("textarea");

        textArea.value = text;
        textArea.style.position = "fixed";
        textArea.style.top = "0";
        textArea.style.left = "-9999px";
        textArea.style.opacity = "0";
        const modalElement = document.querySelector('[role="dialog"]');
        const targetContainer = modalElement || document.body;

        targetContainer.appendChild(textArea);
        textArea.focus();
        textArea.select();
        textArea.setSelectionRange(0, 99999);
        const successful = document.execCommand("copy");

        if (successful) {
          toast.success(`${label}已复制到剪贴板`);
        } else {
          toast.error("复制失败，请手动选择文本复制");
        }
        targetContainer.removeChild(textArea);
      }
    } catch {
      toast.error("复制失败，请手动选择文本复制");
    }
  };
  // 新增隧道
  const handleAdd = () => {
    setEditingPipe(null);
    setIsEdit(false);
    setWGTunnelMode(false);
    setForm(createTunnelFormDefaults());
    setErrors({});
    setModalOpen(true);
  };
  // 编辑隧道 - 只能修改部分字段
  const handleEdit = (tunnel: Tunnel) => {
    setEditingPipe(tunnel.leikwanPipe || null);
    if (tunnel.isWGPath) {
      setIsEdit(false);
      setWGTunnelMode(true);
      setWGEditPathId(tunnel.wgPathId || null);
      setModalOpen(true);
      return;
    }
    setIsEdit(true);
    setWGTunnelMode(false);
    const editForm: TunnelForm = {
      id: tunnel.id,
      leikwanPipeId: tunnel.leikwanPipeId,
      // Plan 152 (placeholder hidden by plan 155): an old raw template survives a save.
      name: tunnel.nameTemplate || tunnel.name,
      type: tunnel.type,
      inNodeId: tunnel.inNodeId || [],
      outNodeId: tunnel.outNodeId || [],
      chainNodes: tunnel.chainNodes || [],
      flow: tunnel.flow,
      trafficRatio: tunnel.trafficRatio,
      inIp: tunnel.inIp
        ? tunnel.inIp
            .split(",")
            .map((ip: string) => ip.trim())
            .join("\n")
        : "",
      ipPreference: tunnel.ipPreference || "",
      status: tunnel.status,
      tunnelGroupId: tunnel.tunnelGroupId ?? null,
      remark: tunnel.remark || "",
      http: typeof tunnel.http === "number" ? tunnel.http : 0,
      tls: typeof tunnel.tls === "number" ? tunnel.tls : 0,
      socks: typeof tunnel.socks === "number" ? tunnel.socks : 0,
      blockOther: typeof tunnel.blockOther === "number" ? tunnel.blockOther : 0,
      speedId: tunnel.speedId ?? null,
      ruleBest: tunnel.ruleBest === 0 ? 0 : 1,
      warmPool: tunnel.warmPool === 0 ? 0 : 1,
      regionOverride: tunnel.regionOverride || "",
    };

    // Plan 184: what the dialog opened with, to save a 显示地区-only change
    // through /tunnel/region (no redeploy).
    editBaselineRef.current = {
      signature: tunnelFormSignature(editForm),
      regionOverride: editForm.regionOverride,
      warmPool: editForm.warmPool === 0 ? 0 : 1,
    };
    setForm(editForm);
    setErrors({});
    setModalOpen(true);
  };

  useEffect(() => {
    const state = location.state as {
      leikwanPipe?: LeiKwanPipe;
      leikwanEditTunnelId?: number;
      leikwanDeleteTunnelId?: number;
    } | null;

    if (
      !isAdmin ||
      !state?.leikwanPipe ||
      loading ||
      pipeNavigationHandled.current === location.key
    )
      return;
    pipeNavigationHandled.current = location.key;
    if (state.leikwanDeleteTunnelId) {
      // From 利群汇聚 「利群侧已删除」: the regular delete dialog.
      const tunnel = tunnels.find(
        (item) => item.id === state.leikwanDeleteTunnelId,
      );

      if (tunnel) void handleDelete(tunnel);
      else toast.error("未找到管道关联的隧道，请刷新利群页面");
    } else if (state.leikwanEditTunnelId) {
      const tunnel = tunnels.find(
        (item) => item.id === state.leikwanEditTunnelId,
      );

      if (tunnel) {
        handleEdit(tunnel);
        setEditingPipe(state.leikwanPipe);
      } else toast.error("未找到管道关联的隧道，请刷新利群页面");
    } else {
      const pipe = state.leikwanPipe;

      setIsEdit(false);
      setWGTunnelMode(false);
      setEditingPipe(pipe);
      setForm({
        ...createTunnelFormDefaults(),
        name: `利群 ${pipe.routeLabel}`,
        leikwanPipeId: pipe.id,
        outNodeId: [
          {
            nodeId: pipe.landingNodeId,
            port: pipe.landingPort,
            protocol: "tls",
            strategy: "round",
          },
        ],
      });
      setErrors({});
      setModalOpen(true);
    }
    navigate(location.pathname + location.search, {
      replace: true,
      state: null,
    });
  }, [
    isAdmin,
    loading,
    location.key,
    location.pathname,
    location.search,
    location.state,
    navigate,
    tunnels,
  ]);

  // 删除隧道
  const handleDelete = async (tunnel: Tunnel) => {
    if (tunnel.isWGPath && tunnel.wgPathId) {
      try {
        const res = await deletePathTunnel(tunnel.wgPathId);

        if (res.code === 0) {
          toast.success("WG 隧道已删除");
          refreshTunnelList(false);
        } else {
          toast.error(res.msg || "删除失败");
        }
      } catch (error) {
        toast.error(extractApiErrorMessage(error, "删除失败"));
      }
      return;
    }
    setDeleteLeikwanForward(false);
    setTunnelToDelete(tunnel);
    setDeleteModalOpen(true);
    setDeletePreviewLoading(true);
    setTunnelDeletePreview(null);
    setDeleteAction(DEFAULT_TUNNEL_DELETE_ACTION);
    setDeleteTargetTunnelId(null);
    try {
      const response = await previewTunnelDelete(tunnel.id);

      if (response.code !== 0 || !response.data) {
        toast.error(response.msg || "获取删除依赖失败");
        setDeleteModalOpen(false);
        resetDeleteState();

        return;
      }
      setTunnelDeletePreview(response.data);
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "获取删除依赖失败"));
      setDeleteModalOpen(false);
      resetDeleteState();
    } finally {
      setDeletePreviewLoading(false);
    }
  };
  const confirmDelete = async () => {
    if (!tunnelToDelete) return;
    const forwardCount = tunnelDeletePreview?.forwardCount ?? 0;
    const action: TunnelDeleteAction =
      forwardCount > 0 ? deleteAction : "delete_forwards";

    if (
      action === "replace" &&
      forwardCount > 0 &&
      (!deleteTargetTunnelId ||
        !deleteReplacementTunnels.some(
          (tunnel) => tunnel.id === deleteTargetTunnelId,
        ))
    ) {
      toast.error("请选择替换转发的目标隧道");

      return;
    }
    setDeleteLoading(true);
    try {
      const response = await deleteTunnelWithForwards({
        id: tunnelToDelete.id,
        deleteLeikwanForward,
        action,
        targetTunnelId:
          action === "replace"
            ? (deleteTargetTunnelId ?? undefined)
            : undefined,
      });

      if (response.code === 0) {
        const deleteResult = (response.data || null) as {
          warnings?: string[];
        } | null;

        if ((deleteResult?.warnings?.length ?? 0) > 0) {
          toast.success(
            `删除成功，另有 ${deleteResult?.warnings?.length ?? 0} 条节点清理提示`,
          );
        } else {
          toast.success("删除成功");
        }
        setDeleteModalOpen(false);
        setTunnels((prev) =>
          prev.filter((tunnel) => tunnel.id !== tunnelToDelete.id),
        );
        setTunnelOrder((prev) => {
          const next = prev.filter((id) => id !== tunnelToDelete.id);

          saveOrder(TUNNEL_ORDER_KEY, next);

          return next;
        });
        setSelectedIds((prev) => {
          const next = new Set(prev);

          next.delete(tunnelToDelete.id);

          return next;
        });
        resetDeleteState();
      } else if (
        response.data &&
        typeof response.data === "object" &&
        Number((response.data as { failCount?: number }).failCount ?? 0) > 0
      ) {
        const result = response.data as {
          failCount?: number;
          successCount?: number;
        };
        const failures = extractBatchFailures(response.data);

        if (failures.length > 0) {
          setBatchResultModal({
            failures,
            open: true,
            summary: `成功 ${Number(result.successCount ?? 0)} 项，失败 ${Number(result.failCount ?? failures.length)} 项`,
            title: "转发处理失败",
          });
        }
        toast.error(response.msg || "删除失败");
      } else {
        toast.error(response.msg || "删除失败");
      }
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "删除失败"));
    } finally {
      setDeleteLoading(false);
    }
  };
  // 隧道类型改变时的处理
  const handleTypeChange = (type: number) => {
    setForm((prev) => ({
      ...prev,
      type,
      outNodeId: type === 1 ? [] : prev.outNodeId,
      chainNodes: type === 1 ? [] : prev.chainNodes,
    }));
  };
  // 删除转发链中的某一跳（删除整个分组）
  const removeChainNode = (groupIndex: number) => {
    setForm((prev) => ({
      ...prev,
      chainNodes: (prev.chainNodes || []).filter(
        (_, index) => index !== groupIndex,
      ),
    }));
  };
  const toSelectedNodeIds = (keys: Iterable<unknown>): number[] => {
    return Array.from(keys)
      .map((key) => Number.parseInt(String(key), 10))
      .filter((nodeId) => Number.isFinite(nodeId));
  };
  // 更新某一跳的所有节点的传输层协议
  const updateChainProtocol = (groupIndex: number, protocol: string) => {
    setForm((prev) => {
      const chainNodes = [...(prev.chainNodes || [])];

      chainNodes[groupIndex] = (chainNodes[groupIndex] || []).map((node) => ({
        ...node,
        protocol,
      }));

      return { ...prev, chainNodes };
    });
  };
  // 更新某一跳的所有节点的策略
  const updateChainStrategy = (groupIndex: number, strategy: string) => {
    setForm((prev) => {
      const chainNodes = [...(prev.chainNodes || [])];

      chainNodes[groupIndex] = (chainNodes[groupIndex] || []).map((node) => ({
        ...node,
        strategy,
      }));

      return { ...prev, chainNodes };
    });
  };
  // 🎯 多端口支持：解析逗号分隔的端口字符串
  const parsePortsFromInput = (value: string): number[] => {
    if (!value || value.trim() === "") return [];

    return value
      .split(",")
      .map((p) => p.trim())
      .map((p) => {
        if (p === "") return 0;
        const port = parseInt(p, 10);

        return isNaN(port) ? 0 : port;
      });
  };
  // 🎯 多端口支持：格式化端口数组为显示文本
  // 出口连接端口输入框不再自动填充逗号，让用户手动输入
  const formatOutNodePortsToDisplay = (
    outNodes?: typeof form.outNodeId,
  ): string => {
    const nodes = outNodes || form.outNodeId || [];

    if (!nodes || nodes.length === 0) return "";
    const ports = nodes.map((n: any) => (n.port > 0 ? n.port.toString() : ""));

    if (ports.every((p) => p === "")) return "";

    const uniquePorts = ports
      .filter((p) => p !== "")
      .filter((p, i, arr) => arr.indexOf(p) === i);

    if (
      uniquePorts.length === 1 &&
      ports.filter((p) => p !== "").length === nodes.length
    ) {
      return uniquePorts[0];
    }

    return ports.join(",");
  };
  // 🎯 多端口支持：将端口应用到出口节点
  const applyPortsToOutNodes = (value: string) => {
    const ports = parsePortsFromInput(value);

    setForm((prev) => {
      const outNodes = prev.outNodeId || [];

      return {
        ...prev,
        outNodeId: outNodes.map((node, idx) => ({
          ...node,
          port: idx < ports.length && ports[idx] > 0 ? ports[idx] : undefined, // 留空让后端自动分配
        })),
      };
    });
  };
  // 🎯 多端口支持：格式化转发链端口为显示文本
  const formatChainPortsToDisplay = (chainGroup: ChainTunnel[]): string => {
    if (!chainGroup || chainGroup.length === 0) return "";
    const ports = chainGroup.map((n: any) =>
      n.port > 0 ? n.port.toString() : "",
    );

    if (ports.every((p) => p === "")) return "";

    const uniquePorts = ports
      .filter((p) => p !== "")
      .filter((p, i, arr) => arr.indexOf(p) === i);

    if (
      uniquePorts.length === 1 &&
      ports.filter((p) => p !== "").length === chainGroup.length
    ) {
      return uniquePorts[0];
    }

    // 只连接有值的端口，忽略尾随的空值
    return ports.join(",");
  };
  // 🎯 多端口支持：将端口应用到转发链节点
  const applyPortsToChainGroup = (groupIndex: number, value: string) => {
    const ports = parsePortsFromInput(value);

    setForm((prev) => {
      const chainNodes = [...(prev.chainNodes || [])];
      const currentGroup = chainNodes[groupIndex] || [];

      chainNodes[groupIndex] = currentGroup.map((node, idx) => ({
        ...node,
        port: idx < ports.length && ports[idx] > 0 ? ports[idx] : undefined,
      }));

      return { ...prev, chainNodes };
    });
  };
  const nodeCanEgress = (node: Node, family: string): boolean => {
    if (node.egressIpFamily) {
      return node.egressIpFamily === "dual" || node.egressIpFamily === family;
    }
    if (node.egressDetected === "dual" || node.egressDetected === family) return true;
    const v4 = node.serverIpV4?.trim();
    const v6 = node.serverIpV6?.trim();

    if (v4 || v6) return family === "v4" ? !!v4 : !!v6;
    const legacy = node.serverIp?.trim().replace(/^\[|\]$/g, "") || "";

    if (!legacy) return false;
    if (legacy.includes(":")) return family === "v6";
    if (/^\d{1,3}(\.\d{1,3}){3}$/.test(legacy)) return family === "v4";

    return true; // Legacy hostnames are treated as dual-stack by the backend.
  };
  const renderConnectIpSelectors = (
    targets: ChainTunnel[],
    previousHop: ChainTunnel[],
    groupIndex?: number,
  ) => (
    <div className="space-y-2">
      {targets.filter((target) => target.nodeId > 0).map((target) => {
        const family = target.connectIpType || "";
        const targetNode = nodes.find((node) => node.id === target.nodeId);
        const unmarked = !target.connectIp?.trim() && (family === "v4" || family === "v6") &&
          previousHop.some((previous) => {
            const node = nodes.find((item) => item.id === previous.nodeId);

            return node && !nodeCanEgress(node, family);
          });

        return (
          <div key={target.nodeId} className="grid grid-cols-1 sm:grid-cols-2 gap-2">
          <Select
            aria-label={`连接 IP 类型 · ${targetNode?.name || target.nodeId}`}
            description={unmarked
              ? `上一跳未标记 ${family === "v4" ? "IPv4" : "IPv6"} 出站，请确认其可通过 ${family === "v4" ? "IPv4" : "IPv6"} 出网`
              : undefined}
            label={
              <TipLabel
                text={`连接 IP 类型 · ${targetNode?.name || target.nodeId}`}
                tip="上一跳连接此节点使用的地址。"
              />
            }
            selectedKeys={[family || "auto"]}
            size="sm"
            variant="bordered"
            onSelectionChange={(keys) => {
              const value = Array.from(keys)[0] as string;
              const connectIpType = value === "auto" ? "" : value;
              const update = (items: ChainTunnel[]) => items.map((item) =>
                item.nodeId === target.nodeId ? { ...item, connectIpType } : item,
              );

              setForm((prev) => {
                if (groupIndex === undefined) {
                  return { ...prev, outNodeId: update(prev.outNodeId || []) };
                }
                const chainNodes = [...(prev.chainNodes || [])];

                chainNodes[groupIndex] = update(chainNodes[groupIndex] || []);

                return { ...prev, chainNodes };
              });
            }}
          >
            <SelectItem key="auto">自动</SelectItem>
            <SelectItem key="v4">IPv4</SelectItem>
            <SelectItem key="v6">IPv6</SelectItem>
            <SelectItem key="lan">内网</SelectItem>
          </Select>
          {targets.filter((item) => item.nodeId > 0).length === 1 && (() => {
            const setConnectIp = (connectIp: string) => {
              const update = (items: ChainTunnel[]) => items.map((item) =>
                item.nodeId === target.nodeId ? { ...item, connectIp } : item,
              );

              setForm((prev) => {
                if (groupIndex === undefined) {
                  return { ...prev, outNodeId: update(prev.outNodeId || []) };
                }
                const chainNodes = [...(prev.chainNodes || [])];

                chainNodes[groupIndex] = update(chainNodes[groupIndex] || []);

                return { ...prev, chainNodes };
              });
            };
            const input = (
            <Input
              aria-label="自定义连接 IP（可选）"
              label={
                <TipLabel
                  text="自定义连接 IP（可选）"
                  tip="填写 IPv4 或 IPv6 地址，将覆盖连接 IP 类型；端口保持不变。"
                />
              }
              maxLength={45}
              placeholder="例如：192.0.2.10 或 2001:db8::10"
              size="sm"
              value={target.connectIp || ""}
              variant="bordered"
              onChange={(event) => setConnectIp(event.target.value)}
            />
            );

            // Only nodes with 附加 IP get quick-fill chips; others keep the plain input.
            if (parseExtraIPs(targetNode?.extraIPs).length === 0) return input;
            const current = addressKey(target.connectIp || "");

            return (
              <div className="space-y-1.5">
                {input}
                <div className="flex flex-wrap items-center gap-1.5" data-testid="connect-ip-options">
                  <span className="text-[11px] text-default-500">快速填入：</span>
                  {nodeIpOptions(targetNode).map((option) => {
                    const active = !!target.connectIp?.trim() && current === addressKey(option.ip);

                    return (
                      <Button
                        key={option.ip}
                        aria-pressed={active}
                        className="h-6 min-h-0 px-2 text-[11px] gap-1 rounded-full"
                        color={active ? "success" : "default"}
                        size="sm"
                        variant={active ? "flat" : "bordered"}
                        onPress={() => setConnectIp(active ? "" : option.ip)}
                      >
                        <span className="opacity-80">{option.label}</span>
                        <span className="font-mono">{option.ip}</span>
                      </Button>
                    );
                  })}
                </div>
              </div>
            );
          })()}
          </div>
        );
      })}
    </div>
  );
  // 获取所有转发链中已选择的节点 ID 列表
  const getSelectedChainNodeIds = (): number[] => {
    return (form.chainNodes || []).flatMap((group) =>
      group.map((node) => node.nodeId),
    );
  };
  // 获取转发链分组（已经是二维数组）
  const getChainGroups = (): ChainTunnel[][] => {
    return form.chainNodes || [];
  };
  const mergeOrderedNodes = (
    currentNodes: ChainTunnel[],
    selectedNodeIds: number[],
    buildDefault: (nodeId: number) => ChainTunnel,
  ): ChainTunnel[] => {
    const selectedSet = new Set(selectedNodeIds);
    const kept = currentNodes.filter((node) => selectedSet.has(node.nodeId));
    const keptIds = new Set(kept.map((node) => node.nodeId));
    const added = selectedNodeIds
      .filter((nodeId) => !keptIds.has(nodeId))
      .map((nodeId) => buildDefault(nodeId));

    return [...kept, ...added];
  };
  const syncChainGroupNodes = (
    groupIndex: number,
    selectedNodeIds: number[],
  ) => {
    setForm((prev) => {
      const chainNodes = [...(prev.chainNodes || [])];
      const currentGroup = chainNodes[groupIndex] || [];
      const protocol = currentGroup[0]?.protocol || "tls";
      const strategy = currentGroup[0]
        ? currentGroup[0].strategy || "round"
        : "best";
      const realNodes = currentGroup.filter((node) => node.nodeId !== -1);
      const mergedNodes = mergeOrderedNodes(
        realNodes,
        selectedNodeIds,
        (nodeId) => ({
          nodeId,
          chainType: 2,
          protocol,
          strategy,
        }),
      );

      chainNodes[groupIndex] =
        mergedNodes.length > 0
          ? mergedNodes
          : [{ nodeId: -1, chainType: 2, protocol, strategy }];

      return { ...prev, chainNodes };
    });
  };
  // 验证连接端口
  const validatePorts = (value: string, nodeCount: number): string | null => {
    if (!value || value.trim() === "") return null; // 允许全空（全自动分配）
    if (!/^[\d,\-]+$/.test(value))
      return "端口格式错误，只允许数字、逗号和连字符";
    const parts = value.split(",");

    if (parts.length !== nodeCount)
      return `节点数为 ${nodeCount}，需要输入 ${nodeCount} 个端口（用逗号分隔）`;
    for (const part of parts) {
      if (part && part.trim() !== "") {
        // 只验证非空值
        if (part.includes("-")) {
          const [start, end] = part.split("-").map(Number);

          if (start < 1 || end > 65535 || start > end)
            return "端口范围无效（1-65535）";
        } else {
          const port = Number(part);

          if (port < 1 || port > 65535) return "端口无效（1-65535）";
        }
      }
      // 空值表示由后端自动分配，允许
    }

    return null;
  };

  // 提交表单
  // Plan 184: 显示地区 is display only. When it is the only change of an
  // edit, save it through /tunnel/region (one column, no node push) — a full
  // /tunnel/update redeploys the tunnel and every rule (connections drop).
  const saveRegionOnly = async (): Promise<boolean> => {
    const base = editBaselineRef.current;

    const warmPool = form.warmPool === 0 ? 0 : 1;
    const regionChanged = !!base && base.regionOverride !== form.regionOverride;
    const warmChanged = !!base && base.warmPool !== warmPool;

    if (
      !isEdit ||
      !form.id ||
      editingPipe ||
      !base ||
      (!regionChanged && !warmChanged) ||
      base.signature !== tunnelFormSignature(form)
    ) {
      return false;
    }
    setSubmitLoading(true);
    try {
      if (regionChanged) {
        const res = await updateTunnelRegion({
          id: form.id,
          regionOverride: form.regionOverride,
        });

        if (res.code !== 0) {
          toast.error(res.msg || "保存显示地区失败");

          return true;
        }
      }
      if (warmChanged) {
        // Plan 244: 「预热池」 only — one column + live pool update, no redeploy.
        const res = await updateTunnelWarmPool({ id: form.id, warmPool });

        if (res.code !== 0) {
          toast.error(res.msg || "保存预热池开关失败");

          return true;
        }
      }
      toast.success(
        warmChanged
          ? "已保存（预热池几秒内生效，线路与转发未重新下发）"
          : "显示地区已保存（只改显示，线路未重新下发）",
      );
      setModalOpen(false);
      refreshTunnelList(false);
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "保存失败"));
    } finally {
      setSubmitLoading(false);
    }

    return true;
  };
  const handleSubmit = async (pipeConfirmed = false) => {
    if (await saveRegionOnly()) return;
    if (!validateForm()) return;
    if (editingPipe) {
      const groups = (form.chainNodes || [])
        .map((group) => group.filter((node) => node.nodeId > 0))
        .filter((group) => group.length);
      const landing =
        groups[0] || (form.outNodeId || []).filter((node) => node.nodeId > 0);

      if (form.type !== 2 || landing.length !== 1 || !landing[0].port) {
        toast.error(
          "利群管道的第一跳必须恰好选择一个落地节点，并填写明确的服务端口",
        );

        return;
      }
      const landingNode = nodes.find((node) => node.id === landing[0].nodeId);

      if (!landingNode || landingNode.isRemote || !leiKwanNodeHost(landingNode)) {
        toast.error("管道落地请选择本面板配置了公网 IP 的节点");

        return;
      }
      if (!pipeConfirmed) {
        setPipeConfirmOpen(true);

        return;
      }
    }

    // 验证转发链
    for (let i = 0; i < (form.chainNodes || []).length; i++) {
      const group = (form.chainNodes || [])[i].filter(
        (node) => node.nodeId !== -1,
      );

      if (group.length === 0) continue;

      const portValue = formatChainPortsToDisplay(group);
      const portError = validatePorts(portValue, group.length);

      if (portError) {
        toast.error(`转发链第${i + 1}跳：${portError}`);

        return;
      }
    }

    // 验证出口节点
    const outNodes = (form.outNodeId || []).filter(
      (node) => node.nodeId !== -1,
    );

    if (outNodes.length > 0) {
      const outPortValue = formatOutNodePortsToDisplay(outNodes);
      const outPortError = validatePorts(outPortValue, outNodes.length);

      if (outPortError) {
        toast.error(`出口节点：${outPortError}`);

        return;
      }
    }

    setSubmitLoading(true);
    try {
      // 过滤掉占位节点（nodeId === -1 的节点）
      const cleanedChainNodes = (form.chainNodes || [])
        .map((group) =>
          group
            .filter((node) => node.nodeId !== -1)
            .map((n) => {
              const { port, allocatedPort, allocated_port, ...rest } = n as any;

              return {
                ...rest,
                port: n.port, // 保留用户设置的端口（undefined 或 0 表示自动分配）
                connectIpType: n.connectIpType || "",
                connectIp: group.filter((item) => item.nodeId > 0).length === 1 ? (n.connectIp || "").trim() : "",
                connect_ip_type: n.connectIpType || "",
              };
            }),
        )
        .filter((group) => group.length > 0); // 移除空组
      // 过滤掉出口节点中的占位节点
      const cleanedOutNodeId = (form.outNodeId || [])
        .filter((node) => node.nodeId !== -1)
        .map((n) => {
          const { port, allocatedPort, allocated_port, ...rest } = n as any;

          return {
            ...rest,
            port: n.port, // 保留用户设置的端口（undefined 或 0 表示自动分配）
            connectIpType: n.connectIpType || "",
            connectIp: outNodes.length === 1 ? (n.connectIp || "").trim() : "",
            connect_ip_type: n.connectIpType || "",
          };
        });
      // 将换行符分隔的 IP 转换为逗号分隔
      let inIpString = form.inIp
        .split("\n")
        .map((ip) => ip.trim())
        .filter((ip) => ip)
        .join(",");

      // 🎯 前端强拦截：如果留空，自动提取域名
      if (!inIpString && form.inNodeId && form.inNodeId.length > 0) {
        const autoIps = form.inNodeId
          .map((ct) => {
            const n = nodes.find((item) => item.id === ct.nodeId);

            if (!n) return "";

            return (
              n.serverIpV4 ||
              n.serverIpV6 ||
              n.intranetIp ||
              n.serverIp ||
              ""
            ).trim();
          })
          .filter(Boolean);

        inIpString = autoIps.join(",");
      }
      // 🎯 终极杀招：同时发送驼峰和下划线字段，专治后端更新接口“挑食”！
      const data = {
        ...form,
        // 驼峰命名，给新增接口看
        inIp: inIpString,
        outNodeId: cleanedOutNodeId,
        chainNodes: cleanedChainNodes,
        tunnelGroupId: form.tunnelGroupId,
        // Plan 170: 隧道限速 retired — never sent.
        speedId: null,
        // 下划线命名，给更新接口看 (强制绑定)
        in_ip: inIpString,
        in_node_id: (form.inNodeId || []).map((n) => ({
          ...n,
          connectIpType: n.connectIpType || "",
          connect_ip_type: n.connectIpType || "",
        })),
        out_node_id: cleanedOutNodeId,
        chain_nodes: cleanedChainNodes,
        tunnel_group_id: form.tunnelGroupId,
        speed_id: null,
      };
      const response = isEdit
        ? await updateTunnel(data)
        : await createTunnel(data);

      if (response.code === 0) {
        const warnings = (
          response.data as { warnings?: string[] } | null
        )?.warnings;

        if (warnings?.length) {
          toast(`${isEdit ? "更新" : "创建"}成功；${warnings.join("；")}`, {
            icon: "⚠️",
          });
        } else {
          toast.success(isEdit ? "更新成功" : "创建成功");
        }
        setPipeConfirmOpen(false);
        setModalOpen(false);
        if (editingPipe) setProgressPipeId(editingPipe.id);
        if (isEdit) {
          // 后端返回更新后的完整隧道数据，直接使用
          if (response.data) {
            const updatedTunnel = mapTunnelApiItems([response.data])[0];

            setTunnels((prev) =>
              prev.map((t) => (t.id === form.id ? updatedTunnel : t)),
            );
          } else {
            // 兜底：如果后端没有返回数据，刷新列表
            refreshTunnelList(false);
          }
        } else {
          // 新增时才需要刷新以获取新分配的 ID
          refreshTunnelList(false);
        }
      } else {
        toast.error(response.msg || (isEdit ? "更新失败" : "创建失败"));
      }
    } catch (error) {
      toast.error("网络错误，请重试");
    } finally {
      setSubmitLoading(false);
    }
  };
  const handleWGDeploy = async (tunnel: Tunnel) => {
    if (!tunnel.wgPathId) return;
    try {
      const res = await applyPathTunnel(tunnel.wgPathId);

      if (res.code === 0) {
        toast.success("WG 隧道部署已下发");
        refreshTunnelList(false);
      } else {
        toast.error(res.msg || "部署失败");
      }
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "部署失败"));
    }
  };
  const handleWGRemove = async (tunnel: Tunnel) => {
    if (!tunnel.wgPathId) return;
    try {
      const res = await removePathTunnel(tunnel.wgPathId);

      if (res.code === 0) {
        toast.success("WG 隧道已从节点移除");
        refreshTunnelList(false);
      } else {
        toast.error(res.msg || "移除失败");
      }
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "移除失败"));
    }
  };

  const buildWGDiagnosisResult = (
    tunnel: Tunnel,
    statusData: Record<string, unknown> | undefined,
  ): DiagnosisResult => {
    const nodeNameById = new Map(nodes.map((node) => [Number(node.id), node.name]));
    const chainIds = (tunnel.chainNodes || [])
      .flat()
      .map((item) => Number(item.nodeId))
      .filter((id) => Number.isFinite(id) && id > 0);
    const orderedNodeIds = [
      ...(tunnel.inNodeId || []).map((item) => Number(item.nodeId)),
      ...chainIds,
      ...(tunnel.outNodeId || []).map((item) => Number(item.nodeId)),
    ].filter((id, index, arr) => Number.isFinite(id) && id > 0 && arr.indexOf(id) === index);

    const formatPayload = (payload: unknown) => {
      if (!payload || typeof payload !== "object") {
        return payload == null ? "" : String(payload);
      }

      const item = payload as Record<string, unknown>;
      const message = item.message || item.error || item.status || item.state;

      if (typeof message === "string" && message.trim()) {
        return message;
      }

      try {
        return JSON.stringify(item);
      } catch {
        return "已返回状态信息";
      }
    };

    const results: DiagnosisEntry[] = orderedNodeIds.map((nodeId, index) => {
      const payload = statusData?.[String(nodeId)] as Record<string, unknown> | undefined;
      const success = payload?.success === false ? false : true;
      const isEntry = index === 0;
      const isExit = index === orderedNodeIds.length - 1;
      const role = isEntry ? "入口" : isExit ? "出口" : `中转 ${index}`;
      const nodeName = nodeNameById.get(nodeId) || `节点 ${nodeId}`;

      return {
        success,
        description: `WG ${role}节点状态`,
        nodeName,
        nodeId: String(nodeId),
        targetIp: `wg-path-${tunnel.wgPathId || tunnel.id}`,
        targetPort: 0,
        actualTarget: nodeName,
        message: formatPayload(payload),
        fromChainType: isEntry ? 1 : isExit ? 3 : 2,
        fromInx: isEntry || isExit ? undefined : index,
      };
    });

    return {
      tunnelName: tunnel.name,
      tunnelType: "WG 隧道",
      timestamp: Date.now(),
      results:
        results.length > 0
          ? results
          : [
              {
                success: false,
                description: "WG 隧道状态",
                nodeName: "-",
                nodeId: "-",
                targetIp: `wg-path-${tunnel.wgPathId || tunnel.id}`,
                targetPort: 0,
                message: "没有可诊断的节点链路",
              },
            ],
    };
  };

  const handleWGDiagnose = async (tunnel: Tunnel) => {
    if (!tunnel.wgPathId) return;
    setCurrentDiagnosisTunnel(tunnel);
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
      tunnelName: tunnel.name,
      tunnelType: "WG 隧道",
      timestamp: Date.now(),
      results: [],
    });

    try {
      const res = await getPathTunnelStatus(tunnel.wgPathId);

      if (res.code === 0) {
        const result = buildWGDiagnosisResult(tunnel, res.data);
        const successCount = result.results.filter((item) => item.success).length;
        const failedCount = result.results.length - successCount;

        setDiagnosisResult(result);
        setDiagnosisProgress({
          total: result.results.length,
          completed: result.results.length,
          success: successCount,
          failed: failedCount,
          timedOut: false,
        });
      } else {
        toast.error(res.msg || "诊断失败");
        const result = buildDiagnosisFallbackResult({
          tunnelName: tunnel.name,
          tunnelType: tunnel.type,
          description: "WG 诊断失败",
          message: res.msg || "WG 状态接口返回失败",
        });

        setDiagnosisResult({ ...result, tunnelType: "WG 隧道" });
        setDiagnosisProgress({
          total: 1,
          completed: 1,
          success: 0,
          failed: 1,
          timedOut: false,
        });
      }
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "诊断失败"));
      setDiagnosisResult(
        buildDiagnosisFallbackResult({
          tunnelName: tunnel.name,
          tunnelType: tunnel.type,
          description: "WG 诊断失败",
          message: extractApiErrorMessage(error, "无法连接到服务器"),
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
      setDiagnosisLoading(false);
    }
  };
  // 诊断隧道
  const handleDiagnose = async (tunnel: Tunnel) => {
    diagnosisAbortRef.current?.abort();
    const abortController = new AbortController();

    diagnosisAbortRef.current = abortController;
    setCurrentDiagnosisTunnel(tunnel);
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
      tunnelName: tunnel.name,
      tunnelType: tunnel.type === 1 ? "端口转发" : "隧道转发",
      timestamp: Date.now(),
      results: [],
    });
    try {
      let streamErrorMessage = "";
      const streamResult = await diagnoseTunnelStream(
        tunnel.id,
        {
          onStart: (payload) => {
            const startTunnelName =
              typeof payload.tunnelName === "string" &&
              payload.tunnelName.trim() !== ""
                ? payload.tunnelName
                : tunnel.name;
            const startTunnelType =
              typeof payload.tunnelType === "string" &&
              payload.tunnelType.trim() !== ""
                ? payload.tunnelType
                : tunnel.type === 1
                  ? "端口转发"
                  : "隧道转发";
            const startTotal = Number(payload.total);
            const startItems = Array.isArray(payload.items)
              ? (payload.items as DiagnosisResult["results"])
              : [];

            setDiagnosisResult((prev) => ({
              tunnelName: startTunnelName,
              tunnelType: startTunnelType,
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
              const base: DiagnosisResult = prev || {
                tunnelName: tunnel.name,
                tunnelType: tunnel.type === 1 ? "端口转发" : "隧道转发",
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
        const response = await diagnoseTunnel(tunnel.id);

        if (response.code === 0) {
          const resultData = response.data as DiagnosisResult;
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
            buildDiagnosisFallbackResult({
              tunnelName: tunnel.name,
              tunnelType: tunnel.type,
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
        buildDiagnosisFallbackResult({
          tunnelName: tunnel.name,
          tunnelType: tunnel.type,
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
  // 处理拖拽结束
  const handleDragEnd = async (event: DragEndEvent) => {
    const { active, over } = event;

    if (groupingMode === "region" || !active || !over || active.id === over.id)
      return;
    if (!tunnelOrder || tunnelOrder.length === 0) return;
    const activeId = Number(active.id);
    const overId = Number(over.id);

    if (isNaN(activeId) || isNaN(overId)) return;
    if (groupingMode === "custom") {
      // Plan 178: tunnels are sorted inside their group; a drop on another
      // group would not move the tunnel there, so it is ignored.
      const groupOf = (id: number) => {
        const groupId = tunnels.find(
          (tunnel) => tunnel.id === id,
        )?.tunnelGroupId;

        return groupId && tunnelGroupsNew.some((group) => group.id === groupId)
          ? groupId
          : 0;
      };

      if (groupOf(activeId) !== groupOf(overId)) return;
    }
    const oldIndex = tunnelOrder.indexOf(activeId);
    const newIndex = tunnelOrder.indexOf(overId);

    if (oldIndex === -1 || newIndex === -1 || oldIndex === newIndex) return;
    const newOrder = arrayMove(tunnelOrder, oldIndex, newIndex);

    setTunnelOrder(newOrder);
    saveOrder(TUNNEL_ORDER_KEY, newOrder);
    // 持久化到数据库
    try {
      const tunnelsToUpdate = newOrder
        .filter((id) => id > 0)
        .map((id, index) => ({ id, inx: index }));
      if (tunnelsToUpdate.length === 0) return;
      const response = await updateTunnelOrder({ tunnels: tunnelsToUpdate });

      if (response.code === 0) {
        setTunnels((prev) =>
          prev.map((tunnel) => {
            const updated = tunnelsToUpdate.find((t) => t.id === tunnel.id);

            return updated ? { ...tunnel, inx: updated.inx } : tunnel;
          }),
        );
      } else {
        toast.error("保存排序失败：" + (response.msg || "未知错误"));
      }
    } catch {
      toast.error("保存排序失败，请重试");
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
  const selectAll = () => {
    const allIds = sortedTunnels.map((t) => t.id);

    setSelectedIds(new Set(allIds));
  };
  const deselectAll = () => {
    setSelectedIds(new Set());
  };
  const openBatchResultModal = useCallback(
    (title: string, summary: string, failures: BatchOperationFailure[]) => {
      setBatchResultModal({
        failures,
        open: true,
        summary,
        title,
      });
    },
    [],
  );
  const handleOpenBatchDeleteModal = async () => {
    if (selectedTunnelIdList.length === 0) return;
    setBatchDeleteLeikwanForward(false);
    setBatchDeleteModalOpen(true);
    setBatchDeletePreviewLoading(true);
    setBatchDeletePreview(null);
    setBatchDeleteAction(DEFAULT_TUNNEL_DELETE_ACTION);
    setBatchDeleteTargetTunnelId(null);
    try {
      const response = await previewBatchTunnelDelete(selectedTunnelIdList);

      if (response.code !== 0 || !response.data) {
        toast.error(response.msg || "获取批量删除依赖失败");
        setBatchDeleteModalOpen(false);
        resetBatchDeleteState();

        return;
      }
      setBatchDeletePreview(response.data);
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "获取批量删除依赖失败"));
      setBatchDeleteModalOpen(false);
      resetBatchDeleteState();
    } finally {
      setBatchDeletePreviewLoading(false);
    }
  };
  const handleBatchDelete = async () => {
    if (selectedTunnelIdList.length === 0) return;
    if (
      batchDeleteHasForwardDependencies &&
      batchDeleteAction === "replace" &&
      (!batchDeleteTargetTunnelId || batchDeleteReplaceUnavailable)
    ) {
      toast.error("请选择替换转发的目标隧道");

      return;
    }
    setBatchLoading(true);
    setBatchProgress({
      active: true,
      label: `正在删除 ${selectedTunnelIdList.length} 条隧道...`,
      percent: 30,
    });
    try {
      const res = await batchDeleteTunnelsWithForwards({
        ids: selectedTunnelIdList,
        deleteLeikwanForward: batchDeleteLeikwanForward,
        action: batchDeleteHasForwardDependencies
          ? batchDeleteAction
          : "delete_forwards",
        targetTunnelId:
          batchDeleteHasForwardDependencies && batchDeleteAction === "replace"
            ? (batchDeleteTargetTunnelId ?? undefined)
            : undefined,
      });

      if (res.code === 0) {
        const result = (res.data || {
          successCount: 0,
          failCount: 0,
          warnings: [],
        }) as {
          successCount: number;
          failCount: number;
          warnings?: string[];
        };
        const warningCount = result?.warnings?.length ?? 0;

        if (result.failCount === 0 && warningCount === 0) {
          toast.success(`成功删除 ${result.successCount} 项`);
        } else if (result.failCount > 0) {
          const failures = extractBatchFailures(result);

          if (failures.length > 0) {
            openBatchResultModal(
              "批量删除结果",
              `成功 ${result.successCount} 项，失败 ${result.failCount} 项`,
              failures,
            );
          } else {
            toast.error(
              buildBatchFailureMessage(
                result,
                `成功 ${result.successCount} 项，失败 ${result.failCount} 项`,
              ),
            );
          }
        } else {
          toast.success(
            `删除完成：成功 ${result.successCount} 项，${warningCount} 项有警告`,
          );
        }
        if (viewMode === "list") {
          setSelectedTunnelIds(new Set());
        } else {
          setSelectedIds(new Set());
        }
        setTunnels((prev) =>
          prev.filter((t) => !selectedTunnelIdList.includes(t.id)),
        );
        setBatchProgress({
          active: true,
          label: `删除完成：成功 ${result.successCount} 项`,
          percent: 100,
        });
      } else {
        toast.error(res.msg || "删除失败");
      }
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "删除失败"));
    } finally {
      setBatchLoading(false);
      setBatchProgress({ active: false, label: "", percent: 0 });
    }
  };
  const handleBatchRedeploy = async () => {
    const idsToRedeploy =
      viewMode === "list"
        ? Array.from(selectedTunnelIds)
        : Array.from(selectedIds);

    if (idsToRedeploy.length === 0) return;
    setBatchLoading(true);
    setBatchProgress({
      active: true,
      label: `正在重新下发 ${idsToRedeploy.length} 条隧道...`,
      percent: 30,
    });
    try {
      const res = await batchRedeployTunnels(idsToRedeploy);

      if (res.code === 0) {
        const result = res.data;

        if (result.failCount === 0) {
          toast.success(`成功重新下发 ${result.successCount} 项`);
        } else {
          const failures = extractBatchFailures(result);

          if (failures.length > 0) {
            openBatchResultModal(
              "批量下发结果",
              `成功 ${result.successCount} 项，失败 ${result.failCount} 项`,
              failures,
            );
          } else {
            toast.error(
              buildBatchFailureMessage(
                result,
                `成功 ${result.successCount} 项，失败 ${result.failCount} 项`,
              ),
            );
          }
        }
        if (viewMode === "list") {
          setSelectedTunnelIds(new Set());
        } else {
          setSelectedIds(new Set());
        }
        setBatchProgress({
          active: true,
          label: `重新下发完成：成功 ${result.successCount} 项`,
          percent: 100,
        });
      } else {
        toast.error(res.msg || "下发失败");
      }
    } catch (error) {
      toast.error(extractApiErrorMessage(error, "下发失败"));
    } finally {
      setBatchLoading(false);
      setBatchProgress({ active: false, label: "", percent: 0 });
    }
  };
  // 传感器配置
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
  // Plan 184: 「自动（按出口：香港）」 — what 自动 means for the form's current
  // nodes (exit nodes; entry nodes for 端口转发).
  const autoRegionText = useMemo(() => {
    const regionOf = new Map(nodes.map((node) => [node.id, node.region || ""]));
    const ids = (form.type === 1 ? form.inNodeId : form.outNodeId || [])
      .map((item) => item.nodeId)
      .filter((id) => id > 0);
    const basis = form.type === 1 ? "按入口" : "按出口";

    if (ids.length === 0) return `自动（${basis}）`;

    return `自动（${basis}：${exitRegionLabel(ids.map((id) => regionOf.get(id) || ""))}）`;
  }, [nodes, form.type, form.inNodeId, form.outNodeId]);
  const tunnelRegions = useMemo(() => {
    const nodeById = new Map(nodes.map((node) => [node.id, node]));

    return new Map(
      tunnels.map((tunnel) => {
        const entryNodes = tunnel.entryNodes?.length
          ? tunnel.entryNodes
          : (tunnel.inNodeId || []).map(({ nodeId }) => ({
              id: nodeId,
              name: nodeById.get(nodeId)?.name || "默认入口",
            }));
        const entries = Array.from(
          new Map(
            entryNodes.map((node) => [
              node.id,
              { key: `entry:${node.id}`, label: node.name || "默认入口" },
            ]),
          ).values(),
        );
        const autoRegions =
          tunnel.exitRegions ??
          Array.from(
            new Set(
              (tunnel.type === 1
                ? tunnel.inNodeId
                : tunnel.outNodeId || []
              ).map(({ nodeId }) => nodeById.get(nodeId)?.region || ""),
            ),
          );
        // Plan 184: a 「显示地区」 override wins (the server already sends it
        // as exitRegions; the node-derived fallback must respect it too).
        const exitRegions = tunnel.regionOverride
          ? [tunnel.regionOverride]
          : autoRegions;

        return [
          tunnel.id,
          {
            entries: entries.length
              ? entries
              : [{ key: "entry:unknown", label: "默认入口" }],
            exitRegions,
            regionKey: exitRegionKey(exitRegions),
          },
        ] as const;
      }),
    );
  }, [tunnels, nodes]);
  const availableRegions = useMemo(() => {
    const counts = new Map<string, number>();

    tunnelRegions.forEach(({ regionKey }) => {
      counts.set(regionKey, (counts.get(regionKey) || 0) + 1);
    });
    regionFilters.forEach((code) => {
      if (!counts.has(code)) counts.set(code, 0);
    });

    return [...counts].sort(([a], [b]) => compareRegions(a, b));
  }, [tunnelRegions, regionFilters]);
  // 根据排序顺序获取隧道列表
  const sortedTunnels = useMemo((): Tunnel[] => {
    if (!tunnels || tunnels.length === 0) return [];
    let filteredTunnels = tunnels;

    // 按分组筛选
    if (groupingMode === "custom" && filterGroupId !== null) {
      if (filterGroupId === -1) {
        // -1 表示未分组
        filteredTunnels = filteredTunnels.filter(
          (t) => !t.tunnelGroupId || t.tunnelGroupId === 0,
        );
      } else {
        filteredTunnels = filteredTunnels.filter(
          (t) => t.tunnelGroupId === filterGroupId,
        );
      }
    }
    if (regionFilters.length) {
      filteredTunnels = filteredTunnels.filter((tunnel) =>
        regionFilters.includes(tunnelRegions.get(tunnel.id)?.regionKey || ""),
      );
    }
    // 按状态筛选
    if (tunnelFilterMode !== "all") {
      if (tunnelFilterMode === "enabled") {
        filteredTunnels = filteredTunnels.filter((t) => t.status === 1);
      } else if (tunnelFilterMode === "disabled") {
        filteredTunnels = filteredTunnels.filter((t) => t.status === 0);
      }
    }
    // 按关键词搜索
    if (searchKeyword.trim()) {
      const lowerKeyword = searchKeyword.toLowerCase();

      filteredTunnels = filteredTunnels.filter(
        (t) =>
          (t.name && t.name.toLowerCase().includes(lowerKeyword)) ||
          (t.inIp && t.inIp.toLowerCase().includes(lowerKeyword)) ||
          (t.remark && t.remark.toLowerCase().includes(lowerKeyword)),
      );
    }
    const sortedByDb = [...filteredTunnels].sort((a, b) => {
      const aInx = a.inx ?? 0;
      const bInx = b.inx ?? 0;

      return aInx - bInx;
    });

    // 如果数据库中没有排序信息，则使用本地存储的顺序
    if (
      tunnelOrder &&
      tunnelOrder.length > 0 &&
      sortedByDb.every((t) => t.inx === undefined || t.inx === 0)
    ) {
      const tunnelMap = new Map(filteredTunnels.map((t) => [t.id, t] as const));
      const localSorted: Tunnel[] = [];

      tunnelOrder.forEach((id) => {
        const tunnel = tunnelMap.get(id);

        if (tunnel) localSorted.push(tunnel);
      });
      filteredTunnels.forEach((tunnel) => {
        if (!tunnelOrder.includes(tunnel.id)) {
          localSorted.push(tunnel);
        }
      });

      return localSorted;
    }

    return sortedByDb;
  }, [
    tunnels,
    tunnelOrder,
    searchKeyword,
    tunnelFilterMode,
    filterGroupId,
    groupingMode,
    regionFilters,
    tunnelRegions,
  ]);
  const selectAllTunnels = useCallback(() => {
    const allIds = sortedTunnels.map((t) => t.id);

    setSelectedTunnelIds(new Set(allIds));
  }, [sortedTunnels]);
  const deselectAllTunnels = useCallback(() => {
    setSelectedTunnelIds(new Set());
  }, []);
  const isAllTunnelsSelected = useMemo(() => {
    return (
      sortedTunnels.length > 0 &&
      sortedTunnels.every((tunnel) => selectedTunnelIds.has(tunnel.id))
    );
  }, [sortedTunnels, selectedTunnelIds]);
  const handleSelectAllTunnelsToggle = useCallback(
    (isSelected: boolean) => {
      if (isSelected) {
        selectAllTunnels();
      } else {
        deselectAllTunnels();
      }
    },
    [selectAllTunnels, deselectAllTunnels],
  );

  // Plan 178: the grouped views as a tree. Region: 入口 → 出口地区 → 隧道 (a
  // multi-entry tunnel under each entry); custom: 隧道分组 (manager order) →
  // 隧道, 「未分组」 last. Built from the filtered list, so a filter only shows
  // the groups with matches.
  const tunnelTree = useMemo((): TunnelTreeGroup[] => {
    if (groupingMode === "none") return [];
    if (groupingMode === "custom") {
      const known = new Set(tunnelGroupsNew.map((group) => group.id));
      const buckets = new Map<number, Tunnel[]>();

      sortedTunnels.forEach((tunnel) => {
        const groupId =
          tunnel.tunnelGroupId && known.has(tunnel.tunnelGroupId)
            ? tunnel.tunnelGroupId
            : 0;
        const list = buckets.get(groupId) || [];

        list.push(tunnel);
        buckets.set(groupId, list);
      });
      const groups: TunnelTreeGroup[] = [];

      tunnelGroupsNew.forEach((group) => {
        const list = buckets.get(group.id);

        if (list?.length) {
          groups.push({
            key: `group:${group.id}`,
            label: group.name,
            color: group.color,
            subs: null,
            tunnels: list,
          });
        }
      });
      const ungrouped = buckets.get(0);

      if (ungrouped?.length) {
        groups.push({
          key: "group:none",
          label: "未分组",
          color: "#94a3b8",
          subs: null,
          tunnels: ungrouped,
        });
      }

      return groups;
    }
    const entries = new Map<
      string,
      { label: string; regions: Map<string, Tunnel[]>; tunnels: Tunnel[] }
    >();

    sortedTunnels.forEach((tunnel) => {
      const metadata = tunnelRegions.get(tunnel.id)!;

      metadata.entries.forEach((entry) => {
        if (!entries.has(entry.key)) {
          entries.set(entry.key, {
            label: entry.label,
            regions: new Map(),
            tunnels: [],
          });
        }
        const group = entries.get(entry.key)!;
        const regionTunnels = group.regions.get(metadata.regionKey) || [];

        regionTunnels.push(tunnel);
        group.regions.set(metadata.regionKey, regionTunnels);
        group.tunnels.push(tunnel);
      });
    });

    return Array.from(entries, ([entryKey, entry]) => ({
      key: entryKey,
      label: entry.label,
      tunnels: entry.tunnels,
      subs: [...entry.regions]
        .sort(([a], [b]) => compareRegions(a, b))
        .map(([code, regionTunnels]) => ({
          key: `${entryKey}/region:${code}`,
          label: regionLabel(code),
          region: code,
          title:
            code === MULTI_REGION
              ? exitRegionLabel(
                  regionTunnels.flatMap(
                    (tunnel) => tunnelRegions.get(tunnel.id)?.exitRegions || [],
                  ),
                )
              : undefined,
          tunnels: regionTunnels,
        })),
    }));
  }, [sortedTunnels, groupingMode, tunnelRegions, tunnelGroupsNew]);
  const groupFilterActive = groupingMode !== "none" && activeFilterCount > 0;
  const groupFilterSignature = groupFilterActive
    ? JSON.stringify([
        groupingMode,
        filterGroupId,
        searchKeyword.trim(),
        regionFilters,
      ])
    : "";

  useEffect(() => {
    setFilterClosedTunnelGroups((prev) => (prev.size === 0 ? prev : new Set()));
  }, [groupFilterSignature]);
  const savedOpenTunnelGroupKey = savedOpenTunnelGroups[groupingMode] || "";
  const openTunnelGroupKey = tunnelTree.some(
    (group) => group.key === savedOpenTunnelGroupKey,
  )
    ? savedOpenTunnelGroupKey
    : null;
  const isTunnelGroupOpen = (key: string): boolean =>
    groupFilterActive
      ? !filterClosedTunnelGroups.has(key)
      : key === openTunnelGroupKey;
  const isTunnelSubGroupOpen = (key: string): boolean =>
    groupFilterActive
      ? !filterClosedTunnelGroups.has(key)
      : !closedTunnelSubGroups.has(key);
  const queueTunnelGroupScroll = (
    key: string,
    open: boolean,
    toTop: boolean,
  ) => {
    pendingGroupScrollRef.current = buildPendingGroupScroll(
      key,
      open,
      toTop,
      true,
    );
    setGroupScrollSeq((seq) => seq + 1);
  };
  const toggleKeyIn =
    (key: string) =>
    (prev: Set<string>): Set<string> => {
      const next = new Set(prev);

      if (!next.delete(key)) next.add(key);

      return next;
    };
  const toggleTunnelGroup = (key: string) => {
    if (groupFilterActive) {
      // Filter mode: every match open, clicks only for this filter session,
      // no accordion and no scroll to the top (rules page behaviour).
      queueTunnelGroupScroll(key, filterClosedTunnelGroups.has(key), false);
      setFilterClosedTunnelGroups(toggleKeyIn(key));

      return;
    }
    const open = key !== openTunnelGroupKey;

    queueTunnelGroupScroll(key, open, true);
    // Exit-region sub-groups start open again whenever an entry opens.
    setClosedTunnelSubGroups((prev) => (prev.size === 0 ? prev : new Set()));
    setSavedOpenTunnelGroups((prev) => ({
      ...prev,
      [groupingMode]: open ? key : "",
    }));
  };
  const toggleTunnelSubGroup = (key: string) => {
    queueTunnelGroupScroll(key, !isTunnelSubGroupOpen(key), false);
    if (groupFilterActive) {
      setFilterClosedTunnelGroups(toggleKeyIn(key));
    } else {
      setClosedTunnelSubGroups(toggleKeyIn(key));
    }
  };

  // Plan 173 behaviour: after a header / footer click keep the tapped header
  // where it was, then bring an opened group's header to the top. Runs once
  // per click (no scroll listeners).
  useLayoutEffect(() => {
    const pending = pendingGroupScrollRef.current;

    if (!pending) return;
    pendingGroupScrollRef.current = null;
    settleGroupScroll(pending);
  }, [groupScrollSeq]);
  const renderExitRegion = (tunnel: Tunnel) => (
    <Chip
      className="bg-default-100 text-default-700 whitespace-normal"
      color="default"
      size="sm"
      title={exitRegionLabel(tunnelRegions.get(tunnel.id)?.exitRegions)}
      variant="flat"
    >
      {exitRegionLabel(tunnelRegions.get(tunnel.id)?.exitRegions)}
    </Chip>
  );
  // Plan 184: admin marker of a 「显示地区」 override — a tiny 「手动」 pill
  // next to the region chip (alone inside region-tree boxes, where the chip is
  // hidden); a tap shows the real exit (tap only, plan 156). Users never get
  // this data.
  // Plan 434 (admin ⚠): a hop enters a node whose entry gateway swallows its
  // transport; the panel never changes it — the admin picks 「TCP」.
  const renderGatewayMark = (tunnel: Tunnel) =>
    tunnel.gatewayHopIssues?.length ? (
      <HelpTip
        icon={<AttentionIcon className="h-3.5 w-3.5" level="warn" />}
        label="入口协议限制：需要处理"
        panelClassName="max-w-[min(22rem,calc(100vw-2rem))]"
      >
        <TipLines
          lines={[
            <span key="t" className="font-medium">
              这条隧道有一跳会被入口网关拦截（面板没有改动它），编辑隧道把这一跳改成放行的协议
            </span>,
            ...tunnel.gatewayHopIssues,
          ]}
        />
      </HelpTip>
    ) : null;
  const renderRegionOverrideMark = (tunnel: Tunnel) => {
    if (!isAdmin || !tunnel.regionOverride) return null;
    const real = exitRegionLabel(
      tunnel.autoExitRegions?.length ? tunnel.autoExitRegions : [""],
    );

    return (
      <Dropdown>
        <DropdownTrigger>
          <button
            aria-label={`显示地区为手动设置（${regionLabel(tunnel.regionOverride)}），实际出口：${real}，点按查看`}
            className={`inline-flex shrink-0 cursor-pointer items-center gap-0.5 whitespace-nowrap rounded-full px-1.5 text-[11px] font-semibold leading-[18px] ${landingToneClass.slate} hover:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-1 dark:hover:brightness-110`}
            data-region-override={tunnel.regionOverride}
            type="button"
            onClick={(e) => e.stopPropagation()}
          >
            <PenLine aria-hidden className="h-3 w-3" />
            手动
          </button>
        </DropdownTrigger>
        <DropdownMenu aria-label="显示地区">
          <div className="max-w-[86vw] space-y-1 p-2 text-left text-xs sm:max-w-xs">
            <p className="font-semibold text-foreground">
              显示地区：{regionLabel(tunnel.regionOverride)}（手动）
            </p>
            <p className="text-default-600">实际出口：{real}</p>
            <p className="text-default-500">
              用户选隧道时按这个地区分组；不影响实际线路。改回「自动」请编辑隧道。
            </p>
          </div>
        </DropdownMenu>
      </Dropdown>
    );
  };
  // Plan 178: one tunnel row / card, shared by the flat ("none") view and the
  // grouped tree views.
  const renderTunnelListRow = (tunnel: Tunnel, opts: TunnelListRowOptions) => {
    const typeDisplay = getTunnelTypeDisplay(tunnel.type);
    const inCount = tunnel.inNodeId?.length || 0;
    const outCount = tunnel.outNodeId?.length || 0;
    const chainCount = tunnel.chainNodes?.length || 0;

    return (
      <SortableListRowItem
        key={opts.key}
        disabled={opts.sortDisabled}
        id={opts.sortableId}
      >
        {({ setNodeRef, style, attributes, listeners }) => (
          <tr
            ref={setNodeRef}
            className={`cursor-pointer transition-colors border-b border-divider/50 last:border-b-0 hover:bg-default-50/50 ${selectedTunnelIds.has(tunnel.id) ? "bg-primary-50 dark:bg-primary-900/30" : ""}${opts.treeCellClassName ? " flvx-rule-tree-row" : ""}`}
            data-selected={
              opts.treeCellClassName && selectedTunnelIds.has(tunnel.id)
                ? ""
                : undefined
            }
            style={style}
          >
            <td
              className={
                opts.treeCellClassName ?? "py-3 px-4 text-center align-middle"
              }
            >
              <div
                className={
                  opts.treeCellClassName
                    ? "flex h-full items-center"
                    : "flex items-center justify-center h-full"
                }
              >
                <Checkbox
                  aria-label="选择"
                  isSelected={selectedTunnelIds.has(tunnel.id)}
                  onValueChange={(isSelected) => {
                    if (isSelected) {
                      setSelectedTunnelIds((prev) =>
                        new Set(prev).add(tunnel.id),
                      );
                    } else {
                      setSelectedTunnelIds((prev) => {
                        const next = new Set(prev);

                        next.delete(tunnel.id);

                        return next;
                      });
                    }
                  }}
                />
              </div>
            </td>
            <td className="py-3 px-4 text-center align-middle">
              {!opts.sortDisabled && (
                <div
                  {...attributes}
                  {...listeners}
                  className="cursor-grab active:cursor-grabbing inline-flex p-1 text-default-400 hover:text-default-600 transition-colors touch-manipulation"
                  style={{ touchAction: "none" }}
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
              )}
            </td>
            <td className="py-3 px-4 align-middle">
              <span
                className="font-medium text-foreground truncate cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors w-fit"
                role="button"
                tabIndex={0}
                title={tunnel.name}
                onClick={(e) => {
                  e.stopPropagation();
                  copyToClipboard(tunnel.name, "隧道名称");
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    e.stopPropagation();
                    copyToClipboard(tunnel.name, "隧道名称");
                  }
                }}
              >
                {tunnel.name}
              </span>
              <div className="mt-1 flex flex-wrap gap-1.5">
                {!!tunnel.leikwanPipeId && (
                  <Chip color="primary" size="sm" variant="flat">
                    利群汇聚
                  </Chip>
                )}
                {!opts.hideRegionChip && renderExitRegion(tunnel)}
                {renderRegionOverrideMark(tunnel)}
                {renderGatewayMark(tunnel)}
              </div>
            </td>
            <td className="py-3 px-4 align-middle">
              {tunnel.tunnelGroupId && tunnel.tunnelGroupId > 0 ? (
                (() => {
                  const group = tunnelGroupsNew.find(
                    (g) => g.id === tunnel.tunnelGroupId,
                  );

                  return group ? (
                    <div
                      className="inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium"
                      style={{
                        backgroundColor: `${group.color}1A`,
                        color: group.color,
                      }}
                    >
                      {group.name}
                    </div>
                  ) : (
                    <div className="inline-flex items-center justify-center bg-default-500/10 text-default-500 px-2 py-0.5 rounded text-xs font-medium">
                      未分组
                    </div>
                  );
                })()
              ) : (
                <div className="inline-flex items-center justify-center bg-default-500/10 text-default-500 px-2 py-0.5 rounded text-xs font-medium">
                  未分组
                </div>
              )}
            </td>
            <td className="py-3 px-4 align-middle">
              <div
                className={
                  typeDisplay.color === "primary"
                    ? "inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium bg-primary-500/10 text-primary-600 dark:text-primary-400"
                    : "inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium bg-success-500/10 text-success-600 dark:text-success-400"
                }
              >
                {typeDisplay.text}
              </div>
            </td>
            <td className="py-3 px-4 text-center align-middle">
              <span className="font-medium text-foreground">{inCount}个</span>
            </td>
            <td className="py-3 px-4 text-center align-middle">
              <span className="font-medium text-foreground">
                {chainCount}跳
              </span>
            </td>
            <td className="py-3 px-4 text-center align-middle">
              <span className="font-medium text-foreground">{outCount}个</span>
              {renderBestAndWarm(tunnel, "mt-1")}
            </td>
            <td className="py-3 px-4 text-center align-middle">
              <span className="font-medium text-foreground">
                {getTunnelFlowDisplay(tunnel.flow)}
              </span>
            </td>
            <td className="py-3 px-4 text-center align-middle">
              <span className="font-medium text-foreground">
                {tunnel.trafficRatio}x
              </span>
            </td>
            <td className="py-3 px-4 text-center align-middle">
              <span className="font-medium text-foreground">
                {tunnel.ipPreference === "v6" ? "IPv6" : "IPv4"}
              </span>
            </td>
            <td className="py-3 px-4 align-middle">
              {tunnel.remark ? (
                <div
                  className="text-sm text-default-600 truncate max-w-[140px] cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors w-fit inline-block"
                  role="button"
                  tabIndex={0}
                  title={tunnel.remark}
                  onClick={(e) => {
                    e.stopPropagation();
                    copyToClipboard(tunnel.remark!, "备注");
                  }}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      e.stopPropagation();
                      copyToClipboard(tunnel.remark!, "备注");
                    }
                  }}
                >
                  {tunnel.remark}
                </div>
              ) : (
                <span className="text-sm text-default-400">-</span>
              )}
            </td>
            <td className="py-3 px-4 align-middle">
              <div className="flex flex-wrap gap-1.5">
                <Button
                  className="min-h-7 px-2"
                  color="primary"
                  size="sm"
                  variant="flat"
                  onPress={() => handleEdit(tunnel)}
                >
                  编辑
                </Button>
                <Button
                  className="min-h-7 px-2"
                  color="secondary"
                  size="sm"
                  variant="flat"
                  onPress={() =>
                    tunnel.isWGPath
                      ? handleWGDiagnose(tunnel)
                      : handleDiagnose(tunnel)
                  }
                >
                  诊断
                </Button>
                {tunnel.isWGPath && (
                  <>
                    <Button
                      className="min-h-7 px-2"
                      color="success"
                      size="sm"
                      variant="flat"
                      onPress={() => handleWGDeploy(tunnel)}
                    >
                      部署
                    </Button>
                    <Button
                      className="min-h-7 px-2"
                      color="warning"
                      size="sm"
                      variant="flat"
                      onPress={() => handleWGRemove(tunnel)}
                    >
                      移除
                    </Button>
                  </>
                )}
                <Button
                  className="min-h-7 px-2"
                  color="danger"
                  size="sm"
                  variant="flat"
                  onPress={() => handleDelete(tunnel)}
                >
                  删除
                </Button>
              </div>
            </td>
          </tr>
        )}
      </SortableListRowItem>
    );
  };
  // Plan 244: the 最优 chips as before, plus the 「预热」 tag on its own small
  // line under them (user 2026-11-12: layout B).
  const renderBestAndWarm = (tunnel: Tunnel, className: string) => {
    const warm = tunnel.warmPoolState;

    if (!warm) {
      return (
        <BestPathChips className={className} state={tunnel.bestPathState} />
      );
    }

    return (
      <div className={`space-y-1 ${className}`} data-warm-pool-placement="line">
        <BestPathChips state={tunnel.bestPathState} />
        <div className="flex justify-center">
          <WarmPoolTag state={warm} />
        </div>
      </div>
    );
  };

  const renderTunnelCard = (tunnel: Tunnel, opts: TunnelCardOptions) => {
    const typeDisplay = getTunnelTypeDisplay(tunnel.type);
    const tunnelTypeChipClassName =
      tunnel.type === 1
        ? "inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium bg-primary-500/10 text-primary-600 dark:text-primary-400"
        : "inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium bg-success-500/10 text-success-600 dark:text-success-400";

    return (
      <SortableItem
        key={opts.key}
        className={opts.className}
        disabled={opts.sortDisabled}
        id={opts.sortableId}
      >
        {(listeners) => (
          <Card
            key={tunnel.id}
            className="group shadow-sm border border-divider hover:shadow-md transition-shadow duration-200 overflow-hidden h-full"
            data-tunnel-card="true"
          >
            <CardHeader className="pb-0 md:pb-0">
              {/* 顶部工具栏：选择框 + 拖拽 */}
              <div className="flex justify-between items-center w-full mb-2">
                <Checkbox
                  aria-label="选择"
                  isSelected={selectedIds.has(tunnel.id)}
                  onValueChange={() => toggleSelect(tunnel.id)}
                />
                {!opts.sortDisabled && (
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
                      viewBox="0 0 20 20"
                    >
                      <path d="M7 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 2zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 7 14zm6-8a2 2 0 1 1-.001-4.001A2 2 0 0 1 13 6zm0 2a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 8zm0 6a2 2 0 1 1 .001 4.001A2 2 0 0 1 13 14z" />
                    </svg>
                  </div>
                )}
              </div>
              {/* 隧道名称和类型 */}
              <div className="flex-1 min-w-0">
                {/* Plan 248 (a11y): a div button (was h3); data-card-title keeps the card-title CSS of h3. */}
                <div
                  data-card-title
                  className="font-semibold text-foreground truncate text-sm cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors w-fit max-w-full"
                  role="button"
                  tabIndex={0}
                  title={tunnel.name}
                  onClick={(e) => {
                    e.stopPropagation();
                    copyToClipboard(tunnel.name, "隧道名称");
                  }}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      e.stopPropagation();
                      copyToClipboard(tunnel.name, "隧道名称");
                    }
                  }}
                >
                  {tunnel.name}
                </div>
                <div className="flex flex-wrap items-center gap-1.5 mt-1">
                  {!!tunnel.leikwanPipeId && (
                    <Chip color="primary" size="sm" variant="flat">
                      利群汇聚
                    </Chip>
                  )}
                  {!opts.hideRegionChip && renderExitRegion(tunnel)}
                  {renderRegionOverrideMark(tunnel)}
                  {renderGatewayMark(tunnel)}
                  <div className={tunnelTypeChipClassName}>
                    {typeDisplay.text}
                  </div>
                  {!opts.hideGroupChip &&
                  tunnel.tunnelGroupId &&
                  tunnel.tunnelGroupId > 0
                    ? (() => {
                        const group = tunnelGroupsNew.find(
                          (g) => g.id === tunnel.tunnelGroupId,
                        );

                        return group ? (
                          <div
                            className="inline-flex items-center justify-center px-2 py-0.5 rounded text-xs font-medium"
                            style={{
                              backgroundColor: `${group.color}1A`,
                              color: group.color,
                            }}
                          >
                            {group.name}
                          </div>
                        ) : null;
                      })()
                    : null}
                </div>
              </div>
            </CardHeader>
            <CardBody className="pt-0 pb-3 md:pt-0 md:pb-3">
              <div className="space-y-3">
                {/* 拓扑结构 */}
                <div className="pt-2 border-t border-divider">
                  <div
                    className="flex items-center justify-center gap-2 text-xs"
                    data-tunnel-chain=""
                  >
                    {/* 入口节点 */}
                    <div className="flex items-center gap-1 px-2 py-1 bg-primary-50 dark:bg-primary-100/20 rounded border border-primary-200 dark:border-primary-300/20">
                      <svg
                        aria-hidden="true"
                        className="w-3 h-3 text-primary-600"
                        fill="currentColor"
                        viewBox="0 0 20 20"
                      >
                        <path
                          clipRule="evenodd"
                          d="M3 4a1 1 0 011-1h12a1 1 0 011 1v12a1 1 0 01-1 1H4a1 1 0 01-1-1V4zm2 2v8h10V6H5z"
                          fillRule="evenodd"
                        />
                      </svg>
                      <span className="font-semibold text-primary-700 dark:text-primary-400">
                        {tunnel.inNodeId?.length || 0}入口
                      </span>
                    </div>
                    {/* 箭头 */}
                    <svg
                      aria-hidden="true"
                      className="w-4 h-4 text-default-400"
                      fill="none"
                      stroke="currentColor"
                      viewBox="0 0 24 24"
                    >
                      <path
                        d="M9 5l7 7-7 7"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        strokeWidth={2}
                      />
                    </svg>
                    {/* 转发链 */}
                    <div className="flex items-center gap-1 px-2 py-1 bg-secondary-50 dark:bg-secondary-100/20 rounded border border-secondary-200 dark:border-secondary-300/20">
                      <svg
                        aria-hidden="true"
                        className="w-3 h-3 text-secondary-600"
                        fill="currentColor"
                        viewBox="0 0 20 20"
                      >
                        <path
                          clipRule="evenodd"
                          d="M12.586 4.586a2 2 0 112.828 2.828l-3 3a2 2 0 01-2.828 0 1 1 0 00-1.414 1.414 4 4 0 005.656 0l3-3a4 4 0 00-5.656-5.656l-1.5 1.5a1 1 0 101.414 1.414l1.5-1.5zm-5 5a2 2 0 012.828 0 1 1 0 101.414-1.414 4 4 0 00-5.656 0l-3 3a4 4 0 105.656 5.656l1.5-1.5a1 1 0 10-1.414-1.414l-1.5 1.5a2 2 0 11-2.828-2.828l3-3z"
                          fillRule="evenodd"
                        />
                      </svg>
                      <span className="font-semibold text-secondary-700 dark:text-secondary-400">
                        {tunnel.type === 2 ? tunnel.chainNodes?.length || 0 : 0}
                        跳
                      </span>
                    </div>
                    {/* 箭头 */}
                    <svg
                      aria-hidden="true"
                      className="w-4 h-4 text-default-400"
                      fill="none"
                      stroke="currentColor"
                      viewBox="0 0 24 24"
                    >
                      <path
                        d="M9 5l7 7-7 7"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        strokeWidth={2}
                      />
                    </svg>
                    {/* 出口节点 */}
                    <div className="flex items-center gap-1 px-2 py-1 bg-success-50 dark:bg-success-100/20 rounded border border-success-200 dark:border-success-300/20">
                      <svg
                        aria-hidden="true"
                        className="w-3 h-3 text-success-600"
                        fill="currentColor"
                        viewBox="0 0 20 20"
                      >
                        <path
                          clipRule="evenodd"
                          d="M10 18a8 8 0 100-16 8 8 0 000 16zm3.707-8.707l-3-3a1 1 0 00-1.414 0l-3 3a1 1 0 001.414 1.414L9 9.414V13a1 1 0 102 0V9.414l1.293 1.293a1 1 0 001.414-1.414z"
                          fillRule="evenodd"
                        />
                      </svg>
                      <span className="font-semibold text-success-700 dark:text-success-400">
                        {tunnel.type === 2
                          ? tunnel.outNodeId?.length || 0
                          : tunnel.inNodeId?.length || 0}
                        出口
                      </span>
                    </div>
                  </div>
                </div>
                {renderBestAndWarm(tunnel, "")}
                {/* 流量配置 */}
                <div
                  className={`grid gap-2 ${tunnel.type === 2 && tunnel.ipPreference ? "grid-cols-3" : "grid-cols-2"}`}
                >
                  <div className="text-center p-1.5 bg-default-50 dark:bg-default-100/30 rounded">
                    <div className="text-xs text-default-500">流量计算</div>
                    <div className="text-sm font-semibold text-foreground mt-0.5">
                      {getTunnelFlowDisplay(tunnel.flow)}
                    </div>
                  </div>
                  <div className="text-center p-1.5 bg-default-50 dark:bg-default-100/30 rounded">
                    <div className="text-xs text-default-500">流量倍率</div>
                    <div className="text-sm font-semibold text-foreground mt-0.5">
                      {tunnel.trafficRatio}x
                    </div>
                  </div>
                  {tunnel.type === 2 && tunnel.ipPreference && (
                    <div className="text-center p-1.5 bg-default-50 dark:bg-default-100/30 rounded">
                      <div className="text-xs text-default-500">连接偏好</div>
                      <div className="text-sm font-semibold text-foreground mt-0.5">
                        {tunnel.ipPreference === "v4" ? "IPv4" : "IPv6"}
                      </div>
                    </div>
                  )}
                </div>
              </div>
              <div className="flex flex-wrap gap-1.5 mt-3">
                <Button
                  className="flex-1 min-h-8"
                  color="primary"
                  size="sm"
                  variant="flat"
                  onPress={() => handleEdit(tunnel)}
                >
                  编辑
                </Button>
                <Button
                  className="flex-1 min-h-8"
                  color="warning"
                  size="sm"
                  variant="flat"
                  onPress={() =>
                    tunnel.isWGPath
                      ? handleWGDiagnose(tunnel)
                      : handleDiagnose(tunnel)
                  }
                >
                  诊断
                </Button>
                {tunnel.isWGPath && (
                  <>
                    <Button
                      className="flex-1 min-h-8"
                      color="success"
                      size="sm"
                      variant="flat"
                      onPress={() => handleWGDeploy(tunnel)}
                    >
                      部署
                    </Button>
                    <Button
                      className="flex-1 min-h-8"
                      color="secondary"
                      size="sm"
                      variant="flat"
                      onPress={() => handleWGRemove(tunnel)}
                    >
                      移除
                    </Button>
                  </>
                )}
                <Button
                  className="flex-1 min-h-8"
                  color="danger"
                  size="sm"
                  variant="flat"
                  onPress={() => handleDelete(tunnel)}
                >
                  删除
                </Button>
              </div>
              {/* 备注 */}
              {tunnel.remark && (
                <div className="mt-2 pt-2 border-t border-divider">
                  <div className="flex items-center text-xs text-default-500">
                    <span className="font-medium text-red-500 flex-shrink-0">
                      备注：
                    </span>
                    <span
                      className="truncate ml-1 cursor-pointer hover:bg-default-200/50 rounded px-1 transition-colors w-fit inline-block"
                      role="button"
                      tabIndex={0}
                      title={tunnel.remark}
                      onClick={(e) => {
                        e.stopPropagation();
                        copyToClipboard(tunnel.remark!, "备注");
                      }}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" || e.key === " ") {
                          e.preventDefault();
                          e.stopPropagation();
                          copyToClipboard(tunnel.remark!, "备注");
                        }
                      }}
                    >
                      {tunnel.remark}
                    </span>
                  </div>
                </div>
              )}
            </CardBody>
          </Card>
        )}
      </SortableItem>
    );
  };
  // 分组 column header of the table view (group filter in custom mode).
  const groupColumnHead =
    groupingMode === "custom" ? (
      <Select
        aria-label="按分组筛选"
        className="w-full min-w-[100px]"
        classNames={{
          trigger:
            "bg-transparent border-none shadow-none p-0 min-h-0 h-auto gap-1.5 hover:bg-default-100/50 transition-colors flex flex-row items-center justify-start",
          value:
            "text-sm text-default-600 font-semibold uppercase tracking-wider p-0 order-last",
          selectorIcon: "text-default-400 w-3.5 h-3.5 static order-first m-0",
          innerWrapper: "w-fit flex-none",
        }}
        placeholder="隧道分组"
        selectedKeys={
          filterGroupId === null
            ? []
            : [filterGroupId === -1 ? "-1" : String(filterGroupId)]
        }
        size="sm"
        variant="flat"
        onSelectionChange={(keys) => {
          const selected = Array.from(keys)[0] as string | undefined;

          if (!selected || selected === "all") {
            setFilterGroupId(null);
          } else if (selected === "-1") {
            setFilterGroupId(-1);
          } else {
            setFilterGroupId(parseInt(selected));
          }
        }}
      >
        <SelectItem key="all" textValue="全部分组">
          全部分组
        </SelectItem>
        <SelectItem key="-1" textValue="未分组">
          未分组
        </SelectItem>
        {tunnelGroupsNew.map((group) => (
          <SelectItem key={String(group.id)} textValue={group.name}>
            <div className="flex items-center gap-2">
              <div
                className="w-2 h-2 rounded-full"
                style={{ backgroundColor: group.color }}
              />
              <span>{group.name}</span>
              <span className="text-default-400 text-xs ml-auto">
                {group.tunnelCount}
              </span>
            </div>
          </SelectItem>
        ))}
      </Select>
    ) : (
      "自定义分组"
    );
  // Plan 178: grouped views get the rules-page group look — collapsed header
  // with name + count, accordion, sticky tinted open header, teal accent bar,
  // tree line and a 「收起 · 组名」 footer. Collapsed groups render no rows.
  // Round 2 (region mode): every exit region of an open entry is its own box;
  // the region header sticks right below the pinned entry header (CSS only).
  // Round 3: region boxes sit almost flush in the teal entry box (no teal
  // elbows), each region has its own colour (data-region-tone) and its tunnels
  // hang off a line in that colour from the region chevron (clear indent).
  const renderTunnelTreeTable = (
    tunnels: Tunnel[],
    opts: {
      keyPrefix: string;
      sortable: boolean;
      hideRegionChip: boolean;
      selectLabel: string;
    },
  ) => {
    const ids = Array.from(new Set(tunnels.map((t) => t.id)));
    const isAllSelected =
      ids.length > 0 && ids.every((id) => selectedTunnelIds.has(id));
    const handleSelectAll = (isSelected: boolean) =>
      setSelectedTunnelIds((prev) => {
        const next = new Set(prev);

        ids.forEach((id) => (isSelected ? next.add(id) : next.delete(id)));

        return next;
      });

    return (
      <div className="overflow-x-auto">
        <table className="w-full text-sm text-left border-collapse whitespace-nowrap">
          <thead className="bg-default-100/50 text-default-600 text-foreground font-semibold text-sm border-b border-divider uppercase tracking-wider">
            <tr>
              <th className="flvx-rule-tree-cell py-3 pr-2 align-middle">
                <div className="flex h-full items-center">
                  <Checkbox
                    aria-label={opts.selectLabel}
                    isSelected={isAllSelected}
                    onValueChange={handleSelectAll}
                  />
                </div>
              </th>
              <th className="py-3 px-4 w-[56px] text-center align-middle">
                {opts.sortable ? "排序" : ""}
              </th>
              <th className="py-3 px-4 w-[200px] align-middle">
                隧道名称
                <span className="text-xs text-primary-500 font-normal">
                  ^{ids.length}个
                </span>
              </th>
              <th className="py-3 px-4 w-[140px] align-middle">
                {groupColumnHead}
              </th>
              <th className="py-3 px-4 w-[100px] align-middle">类型</th>
              <th className="py-3 px-4 w-[100px] text-center align-middle">
                入口
              </th>
              <th className="py-3 px-4 w-[80px] text-center align-middle">
                跳数
              </th>
              <th className="py-3 px-4 w-[100px] text-center align-middle">
                出口
              </th>
              <th className="py-3 px-4 w-[100px] text-center align-middle">
                流量
              </th>
              <th className="py-3 px-4 w-[80px] text-center align-middle">
                倍率
              </th>
              <th className="py-3 px-4 w-[80px] text-center align-middle">
                偏好
              </th>
              <th className="py-3 px-4 w-[150px] align-middle">备注</th>
              <th className="py-3 px-4 w-[280px] align-middle">操作</th>
            </tr>
          </thead>
          <SortableContext
            items={opts.sortable ? ids : []}
            strategy={verticalListSortingStrategy}
          >
            <tbody>
              {tunnels.map((tunnel) => {
                const key = `${opts.keyPrefix}/tunnel:${tunnel.id}`;

                return renderTunnelListRow(tunnel, {
                  key,
                  sortableId: opts.sortable ? tunnel.id : key,
                  sortDisabled: !opts.sortable,
                  hideRegionChip: opts.hideRegionChip,
                  treeCellClassName:
                    "flvx-rule-tree-cell py-3 pr-2 align-middle",
                });
              })}
            </tbody>
          </SortableContext>
        </table>
      </div>
    );
  };
  const renderTunnelRegionHeader = (sub: TunnelTreeSub, open: boolean) => (
    <TreeGroupHeader
      className={`flvx-tunnel-region-head${open ? " flvx-tunnel-region-head-open" : ""} flex items-center justify-between gap-2 px-1.5 md:px-3`}
      collapsed={!open}
      onToggle={() => toggleTunnelSubGroup(sub.key)}
    >
      <span className="flex min-w-0 items-center gap-2" title={sub.title}>
        <TreeGroupChevron collapsed={!open} />
        <span className="shrink-0 text-sm font-semibold text-foreground">
          {sub.label}
        </span>
        {isAdmin && sub.region === "" && (
          <span className="min-w-0 truncate text-xs font-normal text-default-500">
            出口节点未设置地区，可在服务器页设置
          </span>
        )}
      </span>
      <span className="flvx-tunnel-region-count shrink-0 whitespace-nowrap text-xs">
        {sub.tunnels.length} 个隧道
      </span>
    </TreeGroupHeader>
  );
  const renderTunnelRegionList = (subs: TunnelTreeSub[]) => (
    <div className="flvx-tunnel-region-list">
      {subs.map((sub) => {
        const open = isTunnelSubGroupOpen(sub.key);
        const hideRegionChip = sub.region !== MULTI_REGION;

        return (
          <section
            key={sub.key}
            className={`flvx-tunnel-region-box ${viewMode === "list" ? "flvx-tunnel-region-box-table" : "flvx-tunnel-region-box-cards"}`}
            data-group-key={sub.key}
            data-region-tone={tunnelRegionTone(sub.region)}
          >
            {renderTunnelRegionHeader(sub, open)}
            {open &&
              (viewMode === "list" ? (
                renderTunnelTreeTable(sub.tunnels, {
                  keyPrefix: sub.key,
                  sortable: false,
                  hideRegionChip,
                  selectLabel: "本地区全选",
                })
              ) : (
                <div className="flvx-tunnel-tree-grid-wrap">
                  <div className="flvx-tunnel-tree-grid">
                    {sub.tunnels.map((tunnel) => {
                      const key = `${sub.key}/tunnel:${tunnel.id}`;

                      return renderTunnelCard(tunnel, {
                        key,
                        sortableId: key,
                        sortDisabled: true,
                        className: "flvx-tunnel-tree-leaf",
                        hideRegionChip,
                      });
                    })}
                  </div>
                </div>
              ))}
          </section>
        );
      })}
    </div>
  );
  const renderTunnelGroupCards = (group: TunnelTreeGroup) => (
    <SortableContext
      items={group.tunnels.map((tunnel) => tunnel.id)}
      strategy={rectSortingStrategy}
    >
      <div className="flvx-tunnel-tree-grid-wrap">
        <div className="flvx-tunnel-tree-grid">
          {group.tunnels.map((tunnel) =>
            renderTunnelCard(tunnel, {
              key: `${group.key}/tunnel:${tunnel.id}`,
              sortableId: tunnel.id,
              sortDisabled: false,
              className: "flvx-tunnel-tree-leaf",
              hideGroupChip: true,
            }),
          )}
        </div>
      </div>
    </SortableContext>
  );
  const renderTunnelTreeGroup = (group: TunnelTreeGroup) => {
    const collapsed = !isTunnelGroupOpen(group.key);
    const toggle = () => toggleTunnelGroup(group.key);

    return (
      <div
        key={group.key}
        className={`${treeGroupWrapperClass(collapsed)} flvx-tunnel-tree-group${group.subs ? " flvx-tunnel-tree-group-region" : ""}`}
        data-group-key={group.key}
      >
        <TreeGroupHeader
          className={treeGroupHeaderClass(collapsed)}
          collapsed={collapsed}
          onToggle={toggle}
        >
          <div className="flex min-w-0 items-center gap-2">
            <TreeGroupChevron collapsed={collapsed} />
            {group.color && (
              <span
                aria-hidden="true"
                className="h-2.5 w-2.5 shrink-0 rounded-full"
                style={{ backgroundColor: group.color }}
              />
            )}
            <span
              className={`min-w-0 ${group.subs && !collapsed ? "truncate" : "break-words md:truncate"} text-sm ${collapsed ? "font-semibold" : "font-bold"} text-foreground`}
              title={group.subs && !collapsed ? group.label : undefined}
            >
              {group.label}
            </span>
          </div>
          <span className="shrink-0 whitespace-nowrap text-xs text-default-500">
            {group.tunnels.length} 个隧道
          </span>
        </TreeGroupHeader>
        {!collapsed &&
          (group.subs
            ? renderTunnelRegionList(group.subs)
            : viewMode === "list"
              ? renderTunnelTreeTable(group.tunnels, {
                  keyPrefix: group.key,
                  sortable: true,
                  hideRegionChip: false,
                  selectLabel: "本组全选",
                })
              : renderTunnelGroupCards(group))}
        {!collapsed && <TreeGroupFooter name={group.label} onToggle={toggle} />}
      </div>
    );
  };
  const renderGroupedTunnels = () => (
    // Plan 173: clip (not hidden) so the open group header can stick.
    <div className="overflow-hidden supports-[overflow:clip]:overflow-clip rounded-xl border border-divider bg-content1 shadow-md">
      <div className="flex items-center justify-between border-b border-divider bg-default-100/40 px-4 py-3">
        <div className="flex items-center gap-2">
          <span className="text-sm font-semibold text-foreground">
            隧道数量
          </span>
        </div>
        <span className="text-xs text-default-500">
          {sortedTunnels.length} 个隧道
        </span>
      </div>
      {tunnelTree.length === 0 ? (
        <div className="flex flex-col items-center justify-center px-4 py-12 text-center">
          <p className="mb-3 text-sm text-default-500">
            未找到匹配的隧道，请调整筛选条件
          </p>
          <Button
            color="warning"
            size="sm"
            variant="flat"
            onPress={() => {
              setFilterGroupId(null);
              setSearchKeyword("");
              setRegionFilters([]);
            }}
          >
            归零筛选
          </Button>
        </div>
      ) : (
        <DndContext
          sensors={sensors}
          onDragEnd={groupingMode === "custom" ? handleDragEnd : undefined}
        >
          <div className="space-y-4 p-2 md:space-y-5 md:p-4">
            {tunnelTree.map(renderTunnelTreeGroup)}
          </div>
        </DndContext>
      )}
    </div>
  );
  const sortableTunnelIds = useMemo(
    () => (groupingMode === "region" ? [] : sortedTunnels.map((t) => t.id)),
    [sortedTunnels, groupingMode],
  );
  const deleteReplacementTunnels = useMemo(() => {
    if (!tunnelToDelete) {
      return [] as Tunnel[];
    }

    // Only tunnels every rule owner may use (backend preview); older backends
    // without the field keep the previous behaviour.
    const allowed = tunnelDeletePreview?.allowedTargetTunnelIds;
    const allowedSet = Array.isArray(allowed) ? new Set(allowed) : null;

    return tunnels
      .filter(
        (tunnel) =>
          tunnel.id !== tunnelToDelete.id &&
          tunnel.status === 1 &&
          (!allowedSet || allowedSet.has(tunnel.id)),
      )
      .sort((a, b) => {
        const aInx = a.inx ?? 0;
        const bInx = b.inx ?? 0;

        return aInx - bInx;
      });
  }, [tunnelToDelete, tunnels, tunnelDeletePreview?.allowedTargetTunnelIds]);

  useEffect(() => {
    if (!deleteModalOpen) {
      return;
    }
    if ((tunnelDeletePreview?.forwardCount ?? 0) <= 0) {
      return;
    }
    if (deleteReplacementTunnels.length === 0) {
      setDeleteAction("delete_forwards");
      setDeleteTargetTunnelId(null);

      return;
    }
    if (deleteAction !== "replace") {
      return;
    }
    setDeleteTargetTunnelId((prev) => {
      if (
        prev &&
        deleteReplacementTunnels.some((tunnel) => tunnel.id === prev)
      ) {
        return prev;
      }

      return deleteReplacementTunnels[0]?.id ?? null;
    });
  }, [
    deleteAction,
    deleteModalOpen,
    deleteReplacementTunnels,
    tunnelDeletePreview?.forwardCount,
  ]);
  const deletePreviewForwardCount = tunnelDeletePreview?.forwardCount ?? 0;
  const deleteHasForwardDependencies = deletePreviewForwardCount > 0;
  const deleteReplaceUnavailable =
    deleteHasForwardDependencies && deleteReplacementTunnels.length === 0;
  const deleteConfirmLabel = deleteHasForwardDependencies
    ? deleteAction === "replace"
      ? "迁移后删除"
      : "直接删除"
    : "确认";
  const selectedTunnelIdList = useMemo(
    () =>
      viewMode === "list"
        ? Array.from(selectedTunnelIds)
        : Array.from(selectedIds),
    [viewMode, selectedTunnelIds, selectedIds],
  );
  const batchDeleteReplacementTunnels = useMemo(() => {
    if (selectedIds.size === 0) {
      return [] as Tunnel[];
    }

    const allowed = batchDeletePreview?.allowedTargetTunnelIds;
    const allowedSet = Array.isArray(allowed) ? new Set(allowed) : null;

    return tunnels
      .filter(
        (tunnel) =>
          !selectedIds.has(tunnel.id) &&
          tunnel.status === 1 &&
          (!allowedSet || allowedSet.has(tunnel.id)),
      )
      .sort((a, b) => {
        const aInx = a.inx ?? 0;
        const bInx = b.inx ?? 0;

        return aInx - bInx;
      });
  }, [selectedIds, tunnels, batchDeletePreview?.allowedTargetTunnelIds]);

  useEffect(() => {
    if (!batchDeleteModalOpen) {
      return;
    }
    if ((batchDeletePreview?.totalForwardCount ?? 0) <= 0) {
      return;
    }
    if (batchDeleteReplacementTunnels.length === 0) {
      setBatchDeleteAction("delete_forwards");
      setBatchDeleteTargetTunnelId(null);

      return;
    }
    if (batchDeleteAction !== "replace") {
      return;
    }
    setBatchDeleteTargetTunnelId((prev) => {
      if (
        prev &&
        batchDeleteReplacementTunnels.some((tunnel) => tunnel.id === prev)
      ) {
        return prev;
      }

      return batchDeleteReplacementTunnels[0]?.id ?? null;
    });
  }, [
    batchDeleteAction,
    batchDeleteModalOpen,
    batchDeletePreview?.totalForwardCount,
    batchDeleteReplacementTunnels,
  ]);
  const batchDeleteTotalForwardCount =
    batchDeletePreview?.totalForwardCount ?? 0;
  const batchDeleteHasForwardDependencies = batchDeleteTotalForwardCount > 0;
  const batchDeleteDependentTunnelCount =
    batchDeletePreview?.items?.filter((item) => item.forwardCount > 0).length ??
    0;
  const batchDeleteDirectDeleteTunnelCount = Math.max(
    selectedTunnelIdList.length - batchDeleteDependentTunnelCount,
    0,
  );
  const batchDeletePreviewItems = useMemo(() => {
    return [...(batchDeletePreview?.items ?? [])].sort((a, b) => {
      if (a.forwardCount > 0 === b.forwardCount > 0) {
        return a.tunnelName.localeCompare(b.tunnelName, "zh-CN");
      }

      return a.forwardCount > 0 ? -1 : 1;
    });
  }, [batchDeletePreview?.items]);
  const batchDeleteDependentItems = useMemo(
    () => batchDeletePreviewItems.filter((item) => item.forwardCount > 0),
    [batchDeletePreviewItems],
  );
  const batchDeleteReplaceUnavailable =
    batchDeleteHasForwardDependencies &&
    batchDeleteReplacementTunnels.length === 0;
  const batchDeleteConfirmLabel = batchDeleteHasForwardDependencies
    ? batchDeleteAction === "replace"
      ? `迁移转发后删除这 ${selectedTunnelIdList.length} 条隧道`
      : `删除转发并删除 ${selectedTunnelIdList.length} 条隧道`
    : `删除这 ${selectedTunnelIdList.length} 条隧道`;

  if (loading) {
    return <PageLoadingState message="正在加载..." />;
  }

  return (
    <AnimatedPage className="px-3 lg:px-6 py-8">
      {/* Plan 341: 用户设备 → 入口 → 中转 → 出口 → 落地, in one line. */}
      <FlowStrip admin={isAdmin} page="tunnel" />
      <div className="flex flex-row flex-wrap items-center mb-6 gap-3">
        <div className="flex items-center gap-2">
          <SearchBar
            isVisible={isSearchVisible}
            placeholder="隧道名称或IP"
            value={searchKeyword}
            onChange={setSearchKeyword}
            onClose={() => setIsSearchVisible(false)}
            onOpen={() => {
              setIsSearchVisible(true);
              setTimeout(() => {
                const searchInput = document.querySelector(
                  'input[placeholder*="搜索"]',
                );

                if (searchInput) (searchInput as HTMLElement).focus();
              }, 150);
            }}
          />
        </div>
        {(viewMode === "list" && selectedTunnelIds.size > 0) ||
        (viewMode === "card" && selectedIds.size > 0) ? (
          <>
            <Button
              color="primary"
              size="sm"
              variant="flat"
              onPress={viewMode === "list" ? selectAllTunnels : selectAll}
            >
              全选
            </Button>
            <Button
              color="warning"
              size="sm"
              variant="flat"
              onPress={viewMode === "list" ? deselectAllTunnels : deselectAll}
            >
              清空
            </Button>
            <Button
              color="secondary"
              isDisabled={
                viewMode === "list"
                  ? selectedTunnelIds.size === 0
                  : selectedIds.size === 0
              }
              isLoading={batchLoading}
              size="sm"
              variant="flat"
              onPress={handleBatchRedeploy}
            >
              下发
            </Button>
            <Button
              color="danger"
              isDisabled={
                viewMode === "list"
                  ? selectedTunnelIds.size === 0
                  : selectedIds.size === 0
              }
              size="sm"
              variant="flat"
              onPress={handleOpenBatchDeleteModal}
            >
              删除
            </Button>
            <span className="text-sm text-danger-400 shrink-0">
              已选{" "}
              {viewMode === "list" ? selectedTunnelIds.size : selectedIds.size}{" "}
              项
            </span>
          </>
        ) : (
          <>
            {/* 视图模式切换按钮 */}
            <Button
              color={viewMode === "card" ? "primary" : "warning"}
              size="sm"
              variant="flat"
              onPress={() => handleViewModeToggle()}
            >
              {viewMode === "card" ? "卡片" : "列表"}
            </Button>
            <Dropdown>
              <DropdownTrigger>
                <Button
                  aria-label="隧道分组方式"
                  color={viewMode === "card" ? "primary" : "warning"}
                  size="sm"
                  variant="flat"
                >
                  {groupingMode === "region"
                    ? "按入口/地区"
                    : groupingMode === "custom"
                      ? "自定义分组"
                      : "不分组"}
                </Button>
              </DropdownTrigger>
              <DropdownMenu aria-label="隧道分组方式">
                <DropdownItem onPress={() => setGroupingMode("region")}>
                  按入口/地区
                </DropdownItem>
                <DropdownItem onPress={() => setGroupingMode("custom")}>
                  自定义分组
                </DropdownItem>
                <DropdownItem onPress={() => setGroupingMode("none")}>
                  不分组
                </DropdownItem>
              </DropdownMenu>
            </Dropdown>
            {/* 分组管理按钮 */}
            <Button
              className="bg-purple-100 text-purple-700 hover:bg-purple-200 dark:bg-purple-900/30 dark:text-purple-300 dark:hover:bg-purple-900/45"
              size="sm"
              variant="flat"
              onPress={() => setGroupManagerOpen(true)}
            >
              分组
            </Button>
            {/* 新增按钮 */}
            <Button
              color="primary"
              size="sm"
              variant="flat"
              onPress={handleAdd}
            >
              新增
            </Button>
            {activeFilterCount > 0 && (
              <Button
                color="warning"
                size="sm"
                variant="flat"
                onPress={() => {
                  setFilterGroupId(null);
                  setSearchKeyword("");
                  setRegionFilters([]);
                }}
              >
                重置
              </Button>
            )}
          </>
        )}
      </div>
      {tunnels.length > 0 && (
        <div
          aria-label="出口地区筛选"
          className="mb-4 flex flex-wrap items-center gap-2"
        >
          <span className="text-sm text-default-500">出口地区</span>
          <Button
            aria-pressed={regionFilters.length === 0}
            color={regionFilters.length === 0 ? "primary" : "default"}
            size="sm"
            variant="flat"
            onPress={() => setRegionFilters([])}
          >
            全部
          </Button>
          {availableRegions.map(([code, count]) => (
            <Button
              key={code || "unknown"}
              aria-pressed={regionFilters.includes(code)}
              color={regionFilters.includes(code) ? "primary" : "default"}
              size="sm"
              variant="flat"
              onPress={() =>
                setRegionFilters((previous) =>
                  previous.includes(code)
                    ? previous.filter((item) => item !== code)
                    : [...previous, code],
                )
              }
            >
              {regionLabel(code)} {count}
            </Button>
          ))}
        </div>
      )}
      {groupingMode === "region" && (
        <p
          className="mb-4 text-xs text-default-500"
          title="多入口隧道会在每个入口下显示，批量操作按隧道去重。请切换到自定义分组或不分组进行拖拽排序。"
        >
          此模式不支持拖拽排序
        </p>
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
      {/* 隧道列表 */}
      {tunnels.length > 0 ? (
        groupingMode !== "none" ? (
          renderGroupedTunnels()
        ) : viewMode === "list" ? (
          <DndContext sensors={sensors} onDragEnd={handleDragEnd}>
            <SortableContext
              items={sortableTunnelIds}
              strategy={verticalListSortingStrategy}
            >
              <div className="overflow-x-auto rounded-xl border border-divider bg-content1 shadow-md">
                <table className="w-full text-sm text-left border-collapse whitespace-nowrap">
                  <thead className="bg-default-100/50 text-default-600 text-foreground font-semibold text-sm border-b border-divider uppercase tracking-wider">
                    <tr>
                      <th className="py-3 px-4 w-[56px] text-center align-middle">
                        <div className="flex items-center justify-center h-full">
                          <Checkbox
                            aria-label="全选"
                            isSelected={isAllTunnelsSelected}
                            onValueChange={handleSelectAllTunnelsToggle}
                          />
                        </div>
                      </th>
                      <th className="py-3 px-4 w-[56px] text-center align-middle">
                        排序
                      </th>
                      <th className="py-3 px-4 w-[200px] align-middle">
                        隧道名称
                        <span className="text-xs text-primary-500 font-normal">
                          ^{sortedTunnels.length}个
                        </span>
                      </th>
                      {/* <th className="py-3 px-4 w-[120px] align-middle">分组名</th> */}
                      <th className="py-3 px-4 w-[140px] align-middle">
                        {groupColumnHead}
                      </th>
                      <th className="py-3 px-4 w-[100px] align-middle">类型</th>
                      <th className="py-3 px-4 w-[100px] text-center align-middle">
                        入口
                      </th>
                      <th className="py-3 px-4 w-[80px] text-center align-middle">
                        跳数
                      </th>
                      <th className="py-3 px-4 w-[100px] text-center align-middle">
                        出口
                      </th>
                      <th className="py-3 px-4 w-[100px] text-center align-middle">
                        流量
                      </th>
                      <th className="py-3 px-4 w-[80px] text-center align-middle">
                        倍率
                      </th>
                      <th className="py-3 px-4 w-[80px] text-center align-middle">
                        偏好
                      </th>
                      <th className="py-3 px-4 w-[150px] align-middle">备注</th>
                      <th className="py-3 px-4 w-[280px] align-middle">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {sortedTunnels.length === 0 ? (
                      <tr>
                        <td className="py-16 text-center" colSpan={12}>
                          <div className="flex flex-col items-center justify-center">
                            <h3 className="text-base font-medium text-foreground mb-1">
                              未找到匹配的隧道
                            </h3>
                            <p className="text-default-500 text-sm mb-3">
                              没有符合条件的隧道配置，请调整筛选条件
                            </p>
                            <Button
                              color="warning"
                              size="sm"
                              variant="flat"
                              onPress={() => {
                                setFilterGroupId(null);
                                setSearchKeyword("");
                                setRegionFilters([]);
                              }}
                            >
                              归零筛选
                            </Button>
                          </div>
                        </td>
                      </tr>
                    ) : (
                      sortedTunnels.map((tunnel) =>
                        renderTunnelListRow(tunnel, {
                          key: String(tunnel.id),
                          sortableId: tunnel.id,
                          sortDisabled: false,
                        }),
                      )
                    )}
                  </tbody>
                </table>
              </div>
            </SortableContext>
          </DndContext>
        ) : (
          <>
            <div className="overflow-hidden rounded-xl border border-divider bg-content1 shadow-md">
              <div className="flex items-center justify-between border-b border-divider bg-default-100/40 px-4 py-3">
                <div className="flex items-center gap-2">
                  <span className="text-sm font-semibold text-foreground">
                    隧道数量
                  </span>
                </div>
                <span className="text-xs text-default-500">
                  {sortedTunnels.length} 个隧道
                </span>
              </div>
              <div className="p-4">
                <DndContext sensors={sensors} onDragEnd={handleDragEnd}>
                  <SortableContext
                    items={sortableTunnelIds}
                    strategy={rectSortingStrategy}
                  >
                    <div className="flvx-card-grid grid gap-4">
                      {sortedTunnels.length === 0 && (
                        <p className="col-span-full py-8 text-center text-sm text-default-500">
                          未找到匹配的隧道，请调整筛选条件
                        </p>
                      )}
                      {sortedTunnels.map((tunnel) =>
                        renderTunnelCard(tunnel, {
                          key: String(tunnel.id),
                          sortableId: tunnel.id,
                          sortDisabled: false,
                        }),
                      )}
                    </div>
                  </SortableContext>
                </DndContext>
              </div>
            </div>
          </>
        )
      ) : (
        <Card className="shadow-sm border border-gray-200 dark:border-gray-700 bg-default-50/50">
          <CardBody className="text-center py-20 flex flex-col items-center justify-center min-h-[240px]">
            <h3 className="text-xl font-medium text-foreground tracking-tight mb-2">
              暂无隧道配置
            </h3>
            <p className="text-default-500 text-sm max-w-xs mx-auto leading-relaxed">
              还没有任何隧道配置，点击新增按钮开始创建
            </p>
          </CardBody>
        </Card>
      )}
      <LeiKwanProgressModal
        pipeId={progressPipeId}
        onClose={() => setProgressPipeId(null)}
      />
      <Modal
        isDismissable={!submitLoading}
        isOpen={pipeConfirmOpen}
        placement="center"
        scrollBehavior="inside"
        size="lg"
        onOpenChange={(open) => {
          if (!submitLoading) setPipeConfirmOpen(open);
        }}
      >
        <ModalContent>
          <ModalHeader>确认利群管道目标</ModalHeader>
          <ModalBody className="space-y-3">
            <Alert
              color="warning"
              description="包括 VPS 和手机。目标变化时平台会重建连接，现有连接可能中断。"
              title="影响所有共用转发的设备"
            />
            <p className="text-sm">
              转发 #{editingPipe?.forwardId} · {editingPipe?.routeLabel}
            </p>
            <p className="break-all text-sm">
              原目标：
              {editingPipe &&
                formatLeiKwanTarget(
                  editingPipe.targetHost,
                  editingPipe.landingPort,
                )}
            </p>
            <p className="break-all text-sm">
              新目标：
              {(() => {
                const groups = (form.chainNodes || [])
                  .map((group) => group.filter((node) => node.nodeId > 0))
                  .filter((group) => group.length);
                const landing = (groups[0] || form.outNodeId || [])[0];

                return landing
                  ? formatLeiKwanTarget(
                      leiKwanNodeHost(
                        nodes.find((node) => node.id === landing.nodeId),
                      ),
                      landing.port || "未指定",
                    )
                  : "未选择";
              })()}
            </p>
          </ModalBody>
          <ModalFooter>
            <Button
              isDisabled={submitLoading}
              variant="flat"
              onPress={() => setPipeConfirmOpen(false)}
            >
              返回修改
            </Button>
            <Button
              color="warning"
              isLoading={submitLoading}
              onPress={() => void handleSubmit(true)}
            >
              确认保存
            </Button>
          </ModalFooter>
        </ModalContent>
      </Modal>
      {/* 新增/编辑弹窗 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={modalOpen}
        placement="center"
        scrollBehavior="inside"
        size="xl"
        onOpenChange={(open) => {
          setModalOpen(open);
          if (!open) {
            setWGTunnelMode(false);
            setWGEditPathId(null);
          }
        }}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-row items-start justify-between gap-4">
                <h2 className="text-xl font-bold">
                  {isEdit ? "编辑隧道" : "新增隧道"}
                </h2>
                <p className="text-small text-default-500">
                  {
                    isEdit
                      ? "改节点会中断现有连接"
                      : "" /* "创建新的隧道配置" */
                  }
                </p>
                {!isEdit && isAdmin && !editingPipe && (
                  <Switch
                    isSelected={wgTunnelMode}
                    className="mt-1 shrink-0"
                    onValueChange={setWGTunnelMode}
                  >
                    WG 隧道
                  </Switch>
                )}
              </ModalHeader>
              <ModalBody>
                {wgTunnelMode && !isEdit ? (
                  <WGPathManager
                    groups={tunnelGroupsNew}
                    pathId={wgEditPathId}
                    nodes={nodes}
                    onCreated={() => {
                      setModalOpen(false);
                      setWGTunnelMode(false);
                      setWGEditPathId(null);
                      refreshTunnelList(false);
                    }}
                  />
                ) : (
                  <>
                    <div className="space-y-4">
                      {editingPipe && (
                        <Alert
                          color="primary"
                          description="保存会同步平台目标并重建连接"
                          title={
                            <TipLabel
                              text={`利群管道 #${editingPipe.forwardId} · ${editingPipe.routeLabel}`}
                              tip="入口可选择多台运行利群客户端的 VPS。第一跳（无转发链时为出口）须为单个落地节点；入口通过本机利群监听端口连接。可将落地节点设为第一跳，再添加后续转发链和出口。保存会同步平台目标并重建连接。"
                            />
                          }
                        />
                      )}
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                    <Input
                      errorMessage={errors.name}
                      isInvalid={!!errors.name}
                      label="隧道名称"
                      placeholder="请输入隧道名称"
                      value={form.name}
                      variant="bordered"
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, name: e.target.value }))
                      }
                    />
                    <Textarea
                      classNames={{
                        inputWrapper: "!min-h-[20px] py-1.5",
                        input: "!min-h-[20px]",
                      }}
                      description=""
                      label="备注"
                      placeholder="可备注隧道使用说明"
                      rows={1}
                      value={form.remark}
                      variant="bordered"
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, remark: e.target.value }))
                      }
                    />
                  </div>
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                    <Select
                      label="分组"
                      placeholder="选择分组"
                      selectedKeys={
                        form.tunnelGroupId ? [String(form.tunnelGroupId)] : []
                      }
                      variant="bordered"
                      onSelectionChange={(keys) => {
                        const selected = Array.from(keys)[0] as string;

                        setForm((prev) => ({
                          ...prev,
                          tunnelGroupId: selected ? parseInt(selected) : null,
                        }));
                      }}
                    >
                      <SelectItem key="none">未分组</SelectItem>
                      {tunnelGroupsNew.map((group) => (
                        <SelectItem
                          key={String(group.id)}
                          textValue={group.name}
                        >
                          <div className="flex items-center gap-2">
                            <div
                              className="w-3 h-3 rounded-full"
                              style={{ backgroundColor: group.color }}
                            />
                            <span>{group.name}</span>
                          </div>
                        </SelectItem>
                      ))}
                    </Select>
                    <Select
                      errorMessage={errors.type}
                          isDisabled={isEdit || !!editingPipe}
                      isInvalid={!!errors.type}
                      label="隧道类型"
                      placeholder="请选择隧道类型"
                      selectedKeys={[form.type.toString()]}
                      variant="bordered"
                      onSelectionChange={(keys) => {
                        const selectedKey = Array.from(keys)[0] as string;

                        if (selectedKey) {
                          handleTypeChange(parseInt(selectedKey));
                        }
                      }}
                    >
                      <SelectItem key="1">端口转发</SelectItem>
                      <SelectItem key="2">隧道转发</SelectItem>
                    </Select>
                  </div>
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                    <Select
                      aria-label="流量计算"
                      errorMessage={errors.flow}
                      isInvalid={!!errors.flow}
                      label={
                        <TipLabel
                          text="流量计算"
                          tip="单向：(上传+下载)×倍率；双向：(上传+下载)×倍率×2"
                        />
                      }
                      placeholder="请选择流量计算方式"
                      selectedKeys={[form.flow.toString()]}
                      variant="bordered"
                      onSelectionChange={(keys) => {
                        const selectedKey = Array.from(keys)[0] as string;

                        if (selectedKey) {
                          setForm((prev) => ({
                            ...prev,
                            flow: parseInt(selectedKey),
                          }));
                        }
                      }}
                    >
                      <SelectItem key="1">单向计算（上传+下载）</SelectItem>
                      <SelectItem key="2">双向计算（上传+下载）×2</SelectItem>
                    </Select>
                    <Input
                      errorMessage={errors.trafficRatio}
                      isInvalid={!!errors.trafficRatio}
                      label="流量倍率"
                      max={100}
                      min={0.01}
                      placeholder="例如：0.5 或 1 或 2"
                      step="any"
                      type="number"
                      value={form.trafficRatio.toString()}
                      variant="bordered"
                      onChange={(e) =>
                        setForm((prev) => ({
                          ...prev,
                          trafficRatio: parseFloat(e.target.value) || 0,
                        }))
                      }
                    />
                  </div>
                  {/* Plan 184: 「显示地区」 — display only, default 自动. */}
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                    <Select
                      isSearchable
                      aria-label="显示地区"
                      label={
                        <TipLabel
                          text="显示地区"
                          tip="用户选隧道时按这个地区分组；不影响实际线路。"
                        />
                      }
                      searchPlaceholder="搜索地区名称或代码"
                      selectedKeys={[
                        form.regionOverride || REGION_OVERRIDE_AUTO,
                      ]}
                      variant="bordered"
                      onSelectionChange={(keys) => {
                        const selected = Array.from(keys)[0];

                        if (selected === undefined) return;
                        setForm((prev) => ({
                          ...prev,
                          regionOverride:
                            String(selected) === REGION_OVERRIDE_AUTO
                              ? ""
                              : String(selected),
                        }));
                      }}
                    >
                      <SelectItem
                        key={REGION_OVERRIDE_AUTO}
                        textValue={autoRegionText}
                      >
                        {autoRegionText}
                      </SelectItem>
                      {REGION_OVERRIDE_OPTIONS.map((code) => (
                        <SelectItem
                          key={code}
                          textValue={`${regionLabel(code)} (${code})`}
                        >
                          {regionLabel(code)} ({code})
                        </SelectItem>
                      ))}
                    </Select>
                        {/* Plan 244 「预热池」 (admin, default on). */}
                        {isAdmin && !editingPipe && !wgTunnelMode && (
                          <div
                            className="flex items-start justify-between gap-3 self-start rounded-lg bg-amber-500/10 px-3 py-2 dark:bg-amber-400/10"
                            data-warm-pool-switch={
                              form.warmPool === 0 ? "off" : "on"
                            }
                          >
                            <div className="min-w-0">
                              <TipLabel
                                className="text-sm font-semibold text-foreground"
                                text="预热池"
                                tip="有转发时提前备好到下一跳的连接，新连接首包更快（端口转发预热到每条转发的目标）。切换不会重新下发线路。"
                              />
                            </div>
                            <Switch
                              aria-label="预热池"
                              className="mt-0.5 shrink-0"
                              isSelected={form.warmPool !== 0}
                              onValueChange={(on) =>
                                setForm((prev) => ({
                                  ...prev,
                                  warmPool: on ? 1 : 0,
                                }))
                              }
                            />
                          </div>
                        )}
                  </div>
                  <Divider />
                  <h3 className="text-lg font-semibold">
                    {editingPipe ? (
                      <TipLabel
                        text="入口配置"
                        tip="已检测到运行利群客户端的节点优先显示。也可手动选择尚未上报的节点。"
                      />
                    ) : (
                      "入口配置"
                    )}
                  </h3>
                  <div className="grid grid-cols-1 md:grid-cols-4 gap-2">
                    {/* 节点选择 - 移动端100%，桌面端100% */}
                    <div className="col-span-1 md:col-span-4">
                      <Select
                        disabledKeys={
                          isEdit
                            ? (() => {
                                console.log(
                                  "编辑模式，disabledKeys 应该为空数组:",
                                  [],
                                );

                                return [];
                              })()
                            : [
                                // 新建时禁用离线节点
                                ...nodes
                                  .filter((node) => node.status !== 1)
                                  .map((node) => node.id.toString()),
                                ...(form.outNodeId || []).map((ct) =>
                                  ct.nodeId.toString(),
                                ),
                                ...getSelectedChainNodeIds().map((id) =>
                                  id.toString(),
                                ),
                              ]
                        }
                        dropdownPlacement="top"
                        errorMessage={errors.inNodeId}
                        isInvalid={!!errors.inNodeId}
                        label={`入口节点${form.inNodeId.length > 0 ? ` (已选 ${form.inNodeId.length} 个)` : ""}`}
                        placeholder="请选择入口节点（可多选）"
                        selectedKeys={form.inNodeId.map((ct) =>
                          ct.nodeId.toString(),
                        )}
                        selectionMode="multiple"
                        variant="bordered"
                        onSelectionChange={(keys) => {
                          const selectedIds = toSelectedNodeIds(keys);

                          setForm((prev) => {
                            let nextInIp = prev.inIp;

                            if (isEdit) {
                              nextInIp = syncEntryAddresses(
                                prev.inIp,
                                prev.inNodeId.map((entry) => entry.nodeId),
                                mergeOrderedNodes(
                                  prev.inNodeId,
                                  selectedIds,
                                  (nodeId) => ({ nodeId, chainType: 1 }),
                                ).map((entry) => entry.nodeId),
                                nodes,
                                prev.ipPreference,
                              );
                            } else {
                              const autoIps = selectedIds
                                .map((id) => {
                                  const n = nodes.find(
                                    (item) => item.id === id,
                                  );

                                  if (!n) return "";

                                  // 优先级：公网IPv4 → 公网IPv6 → 内网IP → 兼容IP
                                  return (
                                    n.serverIpV4 ||
                                    n.serverIpV6 ||
                                    n.intranetIp ||
                                    n.serverIp ||
                                    ""
                                  ).trim();
                                })
                                .filter(Boolean);

                              nextInIp = autoIps.join("\n");
                            }

                            return {
                              ...prev,
                              inIp: nextInIp, // 自动填入入口地址框
                              inNodeId: mergeOrderedNodes(
                                prev.inNodeId,
                                selectedIds,
                                (nodeId) => ({ nodeId, chainType: 1 }),
                              ),
                            };
                          });
                        }}
                      >
                        {(editingPipe
                          ? [...nodes].sort(
                              (a, b) =>
                                Number(b.leikwanStatus === "running") -
                                Number(a.leikwanStatus === "running"),
                            )
                          : nodes).map((node) => (
                          <SelectItem
                            key={node.id}
                            textValue={
                              editingPipe && node.leikwanStatus === "running"
                                ? `${node.name} · 利群`
                                : node.remark
                                  ? `${node.name} (${node.remark})`
                                  : node.name
                            }
                          >
                            <div className="flex items-center justify-between">
                              <span>
                                {node.name}
                                {editingPipe &&
                                  (node.leikwanStatus === "running" ||
                                    node.leikwanStatus === "present") && (
                                    <span className="ml-1 text-xs text-success">
                                      利群{node.leikwanStatus === "present" ? "（未运行）" : ""}
                                    </span>
                                  )}
                                {node.remark && (
                                  <span className="text-xs text-default-400 ml-1">
                                    ({node.remark})
                                  </span>
                                )}
                              </span>
                              <div className="flex items-center gap-2">
                                <div
                                  className={`inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium ${node.status === 1 ? "bg-success-500/10 text-success-600 dark:text-success-400" : "bg-default-500/10 text-default-500"}`}
                                >
                                  {node.status === 1 ? "在线" : "离线"}
                                </div>
                                {form.outNodeId &&
                                  form.outNodeId.some(
                                    (ct) => ct.nodeId === node.id,
                                  ) && (
                                    <div className="inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium bg-danger-500/10 text-danger-600 dark:text-danger-400">
                                      已选为出口
                                    </div>
                                  )}
                                {getSelectedChainNodeIds().includes(
                                  node.id,
                                ) && (
                                  <div className="inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium bg-primary-500/10 text-primary-600 dark:text-primary-400">
                                    已选为转发链
                                  </div>
                                )}
                              </div>
                            </div>
                          </SelectItem>
                        ))}
                      </Select>
                    </div>
                  </div>
                  <div className="space-y-2">
                    <Textarea
                      classNames={{
                        inputWrapper: "!min-h-[20px] py-1.5",
                        input: "!min-h-[20px]",
                      }}
                      description=""
                      errorMessage={errors.inIp}
                      isInvalid={!!errors.inIp}
                      label="入口地址"
                      placeholder="支持多个地址，每行一个地址，留空则自动获取入口节点地址"
                      rows={2}
                      value={form.inIp}
                      variant="bordered"
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, inIp: e.target.value }))
                      }
                    />
                    <EntryIpPicker
                      nodes={form.inNodeId
                        .map((ct) => nodes.find((item) => item.id === ct.nodeId))
                        .filter((item): item is Node => !!item)}
                      value={form.inIp}
                      onChange={(inIp) => setForm((prev) => ({ ...prev, inIp }))}
                    />
                    {/* 🎯 预警 UI：只要发现地址过期，立刻显示同步按钮 */}
                    {isEdit && isInIpOutdated && (
                      <div className="flex items-center justify-between bg-warning-50 dark:bg-warning-900/20 px-3 py-2 rounded-lg border border-warning-200 dark:border-warning-700/50 transition-all animate-appearance-in">
                        <span className="text-xs text-warning-600 dark:text-warning-400 font-medium flex items-center gap-1.5">
                          <svg
                            aria-hidden="true"
                            className="w-4 h-4"
                            fill="none"
                            stroke="currentColor"
                            viewBox="0 0 24 24"
                          >
                            <path
                              d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
                              strokeLinecap="round"
                              strokeLinejoin="round"
                              strokeWidth="2"
                            />
                          </svg>
                          检测到隧道入口 域名/IP 有变动
                        </span>
                        <Button
                          className="h-6 min-h-0 text-xs px-2.5 rounded-md"
                          color="warning"
                          size="sm"
                          variant="flat"
                          onPress={() =>
                            setForm((prev) => ({
                              ...prev,
                              inIp: expectedInIps,
                            }))
                          }
                        >
                          一键同步
                        </Button>
                      </div>
                    )}
                  </div>
                  {/* 隧道转发时显示转发链配置 */}
                  {form.type === 2 && (
                    <>
                      <Divider />
                      <div className="space-y-3">
                        <div className="flex items-center justify-between px-1">
                          <h3 className="text-md text-foreground font-medium font-semibold">
                            转发链配置
                          </h3>
                          <span className="text-sm">
                            已配置{" "}
                            <span className="text-red-500 font-medium">
                              {getChainGroups().length}
                            </span>{" "}
                            跳
                          </span>
                        </div>
                        {getChainGroups().length > 0 ? (
                          getChainGroups().map((groupNodes, groupIndex) => {
                            const protocol =
                              groupNodes.length > 0
                                ? groupNodes[0].protocol || "tls"
                                : "tls";
                            const strategy =
                              groupNodes.length > 0
                                ? groupNodes[0].strategy || "round"
                                : "best";

                            return (
                              <div
                                key={groupIndex}
                                className="border border-default-200 rounded-lg p-3"
                              >
                                <div className="flex items-center justify-between mb-2">
                                  <span className="text-sm font-medium text-default-600">
                                    第{groupIndex + 1}跳
                                  </span>
                                  <Button
                                    isIconOnly
                                    aria-label={`删除第${groupIndex + 1}跳`}
                                    color="danger"
                                    size="sm"
                                    variant="flat"
                                    onPress={() => removeChainNode(groupIndex)}
                                  >
                                    <svg
                                      aria-hidden="true"
                                      className="w-4 h-4"
                                      fill="none"
                                      stroke="currentColor"
                                      viewBox="0 0 24 24"
                                    >
                                      <path
                                        d="M6 18L18 6M6 6l12 12"
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                        strokeWidth={2}
                                      />
                                    </svg>
                                  </Button>
                                </div>
                                <div className="grid grid-cols-1 md:grid-cols-3 gap-2 mb-2">
                                  {/* 节点选择 - 移动端 100%，桌面端 100% */}
                                  <div className="col-span-1 md:col-span-3">
                                    <Select
                                      classNames={{
                                        base: "w-full",
                                        label: "text-xs",
                                        value: "text-sm",
                                      }}
                                      disabledKeys={
                                        isEdit
                                          ? [
                                              ...form.inNodeId.map((ct) =>
                                                ct.nodeId.toString(),
                                              ),
                                              ...(form.outNodeId || []).map(
                                                (ct) => ct.nodeId.toString(),
                                              ),
                                              ...(form.chainNodes || [])
                                                .flatMap((group, idx) =>
                                                  idx !== groupIndex
                                                    ? group.map(
                                                        (ct) => ct.nodeId,
                                                      )
                                                    : [],
                                                )
                                                .filter((id) => id !== -1)
                                                .map((id) => id.toString()),
                                            ]
                                          : [
                                              ...nodes
                                                .filter(
                                                  (node) => node.status !== 1,
                                                )
                                                .map((node) =>
                                                  node.id.toString(),
                                                ),
                                              ...form.inNodeId.map((ct) =>
                                                ct.nodeId.toString(),
                                              ),
                                              ...(form.outNodeId || []).map(
                                                (ct) => ct.nodeId.toString(),
                                              ),
                                              ...(form.chainNodes || [])
                                                .flatMap((group, idx) =>
                                                  idx !== groupIndex
                                                    ? group.map(
                                                        (ct) => ct.nodeId,
                                                      )
                                                    : [],
                                                )
                                                .filter((id) => id !== -1)
                                                .map((id) => id.toString()),
                                            ]
                                      }
                                      dropdownPlacement="top"
                                      label={`节点选择${groupNodes.filter((ct) => ct.nodeId !== -1).length > 0 ? ` (已选 ${groupNodes.filter((ct) => ct.nodeId !== -1).length} 个)` : ""}`}
                                      placeholder="选择节点（可多选）"
                                      selectedKeys={groupNodes
                                        .filter((ct) => ct.nodeId !== -1)
                                        .map((ct) => ct.nodeId.toString())}
                                      selectionMode="multiple"
                                      size="sm"
                                      variant="bordered"
                                      onSelectionChange={(keys) => {
                                        syncChainGroupNodes(
                                          groupIndex,
                                          toSelectedNodeIds(keys),
                                        );
                                      }}
                                    >
                                      {nodes.map((node) => (
                                        <SelectItem
                                          key={node.id}
                                          textValue={
                                            node.remark
                                              ? `${node.name} (${node.remark})`
                                              : node.name
                                          }
                                        >
                                          <div className="flex items-center justify-between">
                                            <span className="text-sm">
                                              {node.name}
                                              {node.remark && (
                                                <span className="text-xs text-default-400 ml-1">
                                                  ({node.remark})
                                                </span>
                                              )}
                                            </span>
                                            <div className="flex items-center gap-2">
                                              <Chip
                                                color={
                                                  node.status === 1
                                                    ? "success"
                                                    : "default"
                                                }
                                                size="sm"
                                                variant="flat"
                                              >
                                                {node.status === 1
                                                  ? "在线"
                                                  : "离线"}
                                              </Chip>
                                              {form.inNodeId.some(
                                                (ct) => ct.nodeId === node.id,
                                              ) && (
                                                <div className="inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium bg-warning-500/10 text-warning-600 dark:text-warning-400">
                                                  已选为入口
                                                </div>
                                              )}
                                              {form.outNodeId &&
                                                form.outNodeId.some(
                                                  (ct) => ct.nodeId === node.id,
                                                ) && (
                                                  <div className="inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium bg-danger-500/10 text-danger-600 dark:text-danger-400">
                                                    已选为出口
                                                  </div>
                                                )}
                                              {(form.chainNodes || []).some(
                                                (group, idx) =>
                                                  idx !== groupIndex &&
                                                  group.some(
                                                    (ct) =>
                                                      ct.nodeId === node.id &&
                                                      ct.nodeId !== -1,
                                                  ),
                                              ) && (
                                                <div className="inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium bg-primary-500/10 text-primary-600 dark:text-primary-400">
                                                  已选为其他跳
                                                </div>
                                              )}
                                            </div>
                                          </div>
                                        </SelectItem>
                                      ))}
                                    </Select>
                                  </div>
                                </div>
                                <div className="grid grid-cols-1 md:grid-cols-2 gap-2 mb-2">
                                  {/* 传输层协议选择 - 50% */}
                                  <Select
                                    aria-label="传输层协议"
                                    classNames={{
                                      label: "text-xs",
                                      value: "text-sm",
                                    }}
                                    label={<TipLabel text="传输层协议" tip="不懂的就默认，不要选！" />}
                                    placeholder="选择传输层协议"
                                    selectedKeys={[protocol]}
                                    size="sm"
                                    variant="bordered"
                                    {...(() => {
                                      // Plan 434: 「入口协议限制」 of this hop's nodes.
                                      const blocked = hopTransportBlocked(
                                        groupNodes.map((ct) => ct.nodeId),
                                        nodes,
                                      );

                                      return {
                                        disabledKeys: Object.keys(blocked),
                                        errorMessage: blocked[protocol],
                                        isInvalid: Boolean(blocked[protocol]),
                                      };
                                    })()}
                                    onSelectionChange={(keys) => {
                                      const selectedKey = Array.from(
                                        keys,
                                      )[0] as string;

                                      if (selectedKey) {
                                        updateChainProtocol(
                                          groupIndex,
                                          selectedKey,
                                        );
                                      }
                                    }}
                                  >
                                    {HOP_TRANSPORTS.map(([key, label]) => (
                                      <SelectItem key={key}>
                                        {label}
                                        {hopTransportBlocked(
                                          groupNodes.map((ct) => ct.nodeId),
                                          nodes,
                                        )[key]
                                          ? "（入口网关会拦截）"
                                          : ""}
                                      </SelectItem>
                                    ))}
                                  </Select>
                                  {/* 负载策略 - 50% */}
                                  <Select
                                    classNames={{
                                      label: "text-xs",
                                      value: "text-sm",
                                    }}
                                    label={<TipLabel text="负载策略" tip={BEST_PATH_HINT} />}
                                    placeholder="选择策略"
                                    selectedKeys={[strategy]}
                                    size="sm"
                                    variant="bordered"
                                    onSelectionChange={(keys) => {
                                      const selectedKey = Array.from(
                                        keys,
                                      )[0] as string;

                                      if (selectedKey) {
                                        updateChainStrategy(
                                          groupIndex,
                                          selectedKey,
                                        );
                                      }
                                    }}
                                  >
                                    <SelectItem key="fifo">主备</SelectItem>
                                    <SelectItem key="best">最优</SelectItem>
                                    <SelectItem key="round">轮询</SelectItem>
                                    <SelectItem key="rand">随机</SelectItem>
                                  </Select>
                                </div>
                                {/* 连接 IP 和连接端口 - 转发链节点 */}
                                <div className="grid grid-cols-1 md:grid-cols-2 gap-2 mt-3">
                                  <Input
                                    aria-label="连接端口"
                                    errorMessage={
                                      errors[`chainNodes_${groupIndex}_port`]
                                    }
                                    isInvalid={
                                      !!errors[`chainNodes_${groupIndex}_port`]
                                    }
                                    label={
                                      <TipLabel
                                        text="连接端口"
                                        tip="指定当前级被上一级连接的端口，多节点可用逗号分隔，按选择节点顺序匹配，留空按节点端口范围自动分配。"
                                      />
                                    }
                                    placeholder="例：11111,22222"
                                    size="sm"
                                    type="text"
                                    value={
                                      focusedInputs[
                                        `chain_port_${groupIndex}`
                                      ] ?? formatChainPortsToDisplay(groupNodes)
                                    }
                                    variant="bordered"
                                    onBlur={() => {
                                      const finalValue =
                                        focusedInputs[
                                          `chain_port_${groupIndex}`
                                        ] ??
                                        formatChainPortsToDisplay(groupNodes);

                                      setFocusedInputs((prev) => {
                                        const next = { ...prev };

                                        delete next[`chain_port_${groupIndex}`];

                                        return next;
                                      });
                                      if (finalValue) {
                                        applyPortsToChainGroup(
                                          groupIndex,
                                          finalValue,
                                        );
                                      } else {
                                        applyPortsToChainGroup(groupIndex, "");
                                      }
                                    }}
                                    onChange={(e) => {
                                      setFocusedInputs((prev) => ({
                                        ...prev,
                                        [`chain_port_${groupIndex}`]:
                                          e.target.value,
                                      }));
                                    }}
                                    onFocus={() => {
                                      const displayValue =
                                        formatChainPortsToDisplay(groupNodes);

                                      if (displayValue) {
                                        setFocusedInputs((prev) => ({
                                          ...prev,
                                          [`chain_port_${groupIndex}`]:
                                            displayValue,
                                        }));
                                      }
                                    }}
                                  />
                                  {renderConnectIpSelectors(
                                    groupNodes,
                                    groupIndex > 0
                                      ? (form.chainNodes || []).slice(0, groupIndex).filter((group) => group.some((node) => node.nodeId > 0)).slice(-1)[0] || form.inNodeId
                                      : form.inNodeId,
                                    groupIndex,
                                  )}
                                </div>
                                <div className="mt-2 flex justify-end">
                                  <Button
                                    color="primary"
                                    size="sm"
                                    variant="flat"
                                    onPress={(e) => {
                                      e.stopPropagation();
                                      setForm((prev) => ({
                                        ...prev,
                                        chainNodes: [
                                          ...(prev.chainNodes || []),
                                          [
                                            {
                                              nodeId: -1,
                                              chainType: 2,
                                              protocol: "tls",
                                              strategy: "best",
                                            },
                                          ],
                                        ],
                                      }));
                                    }}
                                  >
                                    再加一跳
                                  </Button>
                                </div>
                              </div>
                            );
                          })
                        ) : (
                          <div className="text-center py-4 bg-default-50 dark:bg-default-100/50 rounded border border-dashed border-default-300">
                            <Button
                              color="primary"
                              size="sm"
                              variant="flat"
                              onPress={(e) => {
                                e.stopPropagation();
                                setForm((prev) => ({
                                  ...prev,
                                  chainNodes: [
                                    ...(prev.chainNodes || []),
                                    [
                                      {
                                        nodeId: -1,
                                        chainType: 2,
                                        protocol: "tls",
                                        strategy: "best",
                                      },
                                    ],
                                  ],
                                }));
                              }}
                            >
                              添加一跳
                            </Button>
                          </div>
                        )}
                      </div>
                    </>
                  )}
                  {/* 隧道转发时显示隧道连接地址偏好 */}
                  {form.type === 2 && (
                    <>
                      <Divider />
                      <h3 className="text-lg font-semibold">出口配置</h3>
                      {(() => {
                        return (
                          <>
                            {/* Row 1: Node selection + Load balancing strategy */}
                            <div className="grid grid-cols-1 md:grid-cols-3 gap-2">
                              {/* 节点选择 - 移动端 100%，桌面端 100% */}
                              <div className="col-span-1 md:col-span-3">
                                <Select
                                  classNames={{
                                    base: "w-full",
                                    label: "text-xs",
                                    value: "text-sm",
                                  }}
                                  disabledKeys={
                                    isEdit
                                      ? [
                                          // 编辑时【不禁用】离线节点，仅排除入口和转发链冲突节点
                                          ...form.inNodeId.map((ct) =>
                                            ct.nodeId.toString(),
                                          ),
                                          ...getSelectedChainNodeIds().map(
                                            (id) => id.toString(),
                                          ),
                                        ]
                                      : [
                                          // 新建时【禁用】离线节点，并排除冲突节点
                                          ...nodes
                                            .filter((node) => node.status !== 1)
                                            .map((node) => node.id.toString()),
                                          ...form.inNodeId.map((ct) =>
                                            ct.nodeId.toString(),
                                          ),
                                          ...getSelectedChainNodeIds().map(
                                            (id) => id.toString(),
                                          ),
                                        ]
                                  }
                                  dropdownPlacement="top"
                                  errorMessage={errors.outNodeId}
                                  isInvalid={!!errors.outNodeId}
                                  label={`出口节点${form.outNodeId && form.outNodeId.filter((ct) => ct.nodeId !== -1).length > 0 ? ` (已选 ${form.outNodeId.filter((ct) => ct.nodeId !== -1).length} 个)` : ""}`}
                                  placeholder="请选择出口节点（可多选）"
                                  selectedKeys={
                                    form.outNodeId
                                      ? form.outNodeId
                                          .filter((ct) => ct.nodeId !== -1)
                                          .map((ct) => ct.nodeId.toString())
                                      : []
                                  }
                                  selectionMode="multiple"
                                  variant="bordered"
                                  onSelectionChange={(keys) => {
                                    const selectedIds = toSelectedNodeIds(keys);

                                    setForm((prev) => {
                                      const currentOutNodes =
                                        prev.outNodeId || [];
                                      const protocol =
                                        currentOutNodes[0]?.protocol || "tls";
                                      const strategy =
                                        currentOutNodes[0]
                                          ? currentOutNodes[0].strategy || "round"
                                          : "best";
                                      const realNodes = currentOutNodes.filter(
                                        (ct) => ct.nodeId !== -1,
                                      );

                                      return {
                                        ...prev,
                                        outNodeId: mergeOrderedNodes(
                                          realNodes,
                                          selectedIds,
                                          (nodeId) => ({
                                            nodeId,
                                            chainType: 3,
                                            protocol,
                                            strategy,
                                          }),
                                        ),
                                      };
                                    });
                                  }}
                                >
                                  {nodes.map((node) => (
                                    <SelectItem
                                      key={node.id}
                                      textValue={
                                        node.remark
                                          ? `${node.name} (${node.remark})`
                                          : node.name
                                      }
                                    >
                                      <div className="flex items-center justify-between">
                                        <span>
                                          {node.name}
                                          {node.remark && (
                                            <span className="text-xs text-default-400 ml-1">
                                              ({node.remark})
                                            </span>
                                          )}
                                        </span>
                                        <div className="flex items-center gap-2">
                                          <Chip
                                            color={
                                              node.status === 1
                                                ? "success"
                                                : "default"
                                            }
                                            size="sm"
                                            variant="flat"
                                          >
                                            {node.status === 1
                                              ? "在线"
                                              : "离线"}
                                          </Chip>
                                          {form.inNodeId.some(
                                            (ct) => ct.nodeId === node.id,
                                          ) && (
                                            <div className="inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium bg-warning-500/10 text-warning-600 dark:text-warning-400">
                                              已选为入口
                                            </div>
                                          )}
                                          {getSelectedChainNodeIds().includes(
                                            node.id,
                                          ) && (
                                            <div className="inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium bg-primary-500/10 text-primary-600 dark:text-primary-400">
                                              已选为转发链
                                            </div>
                                          )}
                                        </div>
                                      </div>
                                    </SelectItem>
                                  ))}
                                </Select>
                              </div>
                            </div>
                            {/* Row 2: Protocol + Forward Protocol */}
                            <div className="grid grid-cols-1 md:grid-cols-2 gap-2 mt-3">
                              {/* 传输层协议选择 - 50% */}
                              <Select
                                aria-label="传输层协议"
                                classNames={{
                                  label: "text-xs",
                                  value: "text-sm",
                                }}
                                disabledKeys={Object.keys(
                                  hopTransportBlocked(
                                    (form.outNodeId || []).map((ct) => ct.nodeId),
                                    nodes,
                                  ),
                                )}
                                errorMessage={
                                  errors.protocol ||
                                  hopTransportBlocked(
                                    (form.outNodeId || []).map((ct) => ct.nodeId),
                                    nodes,
                                  )[form.outNodeId?.[0]?.protocol || "tls"]
                                }
                                isInvalid={
                                  !!errors.protocol ||
                                  Boolean(
                                    hopTransportBlocked(
                                      (form.outNodeId || []).map(
                                        (ct) => ct.nodeId,
                                      ),
                                      nodes,
                                    )[form.outNodeId?.[0]?.protocol || "tls"],
                                  )
                                }
                                label={<TipLabel text="传输层协议" tip="不懂的就默认，不要选！" />}
                                placeholder="选择传输层协议"
                                selectedKeys={[
                                  (() => {
                                    if (
                                      !form.outNodeId ||
                                      form.outNodeId.length === 0
                                    )
                                      return "tls";

                                    return form.outNodeId[0].protocol || "tls";
                                  })(),
                                ]}
                                variant="bordered"
                                onSelectionChange={(keys) => {
                                  const selectedKey = Array.from(
                                    keys,
                                  )[0] as string;

                                  if (selectedKey) {
                                    setForm((prev) => {
                                      const currentOutNodes =
                                        prev.outNodeId || [];
                                      const currentStrategy =
                                        currentOutNodes.length > 0
                                          ? currentOutNodes[0].strategy ||
                                            "round"
                                          : "best";

                                      if (currentOutNodes.length === 0) {
                                        // 如果还没有出口节点，创建一个占位节点保存设置
                                        return {
                                          ...prev,
                                          outNodeId: [
                                            {
                                              nodeId: -1,
                                              chainType: 3,
                                              protocol: selectedKey,
                                              strategy: currentStrategy,
                                            },
                                          ],
                                        };
                                      }

                                      // 更新所有出口节点的传输层协议
                                      return {
                                        ...prev,
                                        outNodeId: currentOutNodes.map(
                                          (ct) => ({
                                            ...ct,
                                            protocol: selectedKey,
                                          }),
                                        ),
                                      };
                                    });
                                  }
                                }}
                              >
                                {HOP_TRANSPORTS.map(([key, label]) => (
                                  <SelectItem key={key}>
                                    {label}
                                    {hopTransportBlocked(
                                      (form.outNodeId || []).map(
                                        (ct) => ct.nodeId,
                                      ),
                                      nodes,
                                    )[key]
                                      ? "（入口网关会拦截）"
                                      : ""}
                                  </SelectItem>
                                ))}
                              </Select>
                              {/* 负载策略 - 50% */}
                              <Select
                                classNames={{
                                  label: "text-xs",
                                  value: "text-sm",
                                }}
                                label={<TipLabel text="负载策略" tip={BEST_PATH_HINT} />}
                                placeholder="选择策略"
                                selectedKeys={[
                                  (() => {
                                    if (
                                      !form.outNodeId ||
                                      form.outNodeId.length === 0
                                    )
                                      return "best";

                                    return (
                                      form.outNodeId[0].strategy || "round"
                                    );
                                  })(),
                                ]}
                                variant="bordered"
                                onSelectionChange={(keys) => {
                                  const selectedKey = Array.from(
                                    keys,
                                  )[0] as string;

                                  if (selectedKey) {
                                    setForm((prev) => {
                                      const currentOutNodes =
                                        prev.outNodeId || [];
                                      const currentProtocol =
                                        currentOutNodes.length > 0
                                          ? currentOutNodes[0].protocol || "tls"
                                          : "tls";

                                      if (currentOutNodes.length === 0) {
                                        return {
                                          ...prev,
                                          outNodeId: [
                                            {
                                              nodeId: -1,
                                              chainType: 3,
                                              protocol: currentProtocol,
                                              strategy: selectedKey,
                                            },
                                          ],
                                        };
                                      }

                                      return {
                                        ...prev,
                                        outNodeId: currentOutNodes.map(
                                          (ct) => ({
                                            ...ct,
                                            strategy: selectedKey,
                                          }),
                                        ),
                                      };
                                    });
                                  }
                                }}
                              >
                                <SelectItem key="fifo">主备</SelectItem>
                                <SelectItem key="best">最优</SelectItem>
                                <SelectItem key="round">轮询</SelectItem>
                                <SelectItem key="rand">随机</SelectItem>
                              </Select>
                            </div>
                            {!editingPipe &&
                              (!form.outNodeId?.length ||
                                form.outNodeId[0].strategy === "best") && (
                                <div
                                  className="mt-2 flex items-start justify-between gap-3 rounded-lg bg-teal-500/10 px-3 py-2 dark:bg-teal-400/10"
                                  data-rule-best-switch={
                                    form.ruleBest === 0 ? "off" : "on"
                                  }
                                >
                                  <div className="min-w-0">
                                    <TipLabel
                                      className="text-sm font-semibold text-foreground"
                                      text="转发最优"
                                      tip="开启后，转发会把出口到落地的延迟也算进最优选路（出口至少 2 个节点时生效）。"
                                    />
                                    {(form.outNodeId?.filter(
                                      (n) => n.nodeId > 0,
                                    ).length ?? 0) < 2 && (
                                      <p className="text-xs text-default-500">
                                        出口至少 2 个节点时生效
                                      </p>
                                    )}
                                  </div>
                                  <Switch
                                    aria-label="转发最优"
                                    className="mt-0.5 shrink-0"
                                    isSelected={form.ruleBest !== 0}
                                    onValueChange={(on) =>
                                      setForm((prev) => ({
                                        ...prev,
                                        ruleBest: on ? 1 : 0,
                                      }))
                                    }
                                  />
                                </div>
                              )}
                            {/* 连接端口和连接 IP 类型 - 出口节点 */}
                            <div className="grid grid-cols-1 md:grid-cols-2 gap-2 mt-3">
                              <Input
                                aria-label="连接端口"
                                label={
                                  <TipLabel
                                    text="连接端口"
                                    tip="指定出口节点被上一级连接的端口，多节点可用逗号分隔，按选择节点顺序匹配，留空按节点端口范围自动分配。"
                                  />
                                }
                                placeholder="例：33333,55555"
                                size="sm"
                                type="text"
                                value={
                                  focusedInputs[`out_port`] ??
                                  formatOutNodePortsToDisplay()
                                }
                                variant="bordered"
                                onBlur={() => {
                                  const finalValue =
                                    focusedInputs[`out_port`] ??
                                    formatOutNodePortsToDisplay();

                                  setFocusedInputs((prev) => {
                                    const next = { ...prev };

                                    delete next[`out_port`];

                                    return next;
                                  });
                                  if (finalValue) {
                                    applyPortsToOutNodes(finalValue);
                                  } else {
                                    applyPortsToOutNodes("");
                                  }
                                }}
                                onChange={(e) => {
                                  setFocusedInputs((prev) => ({
                                    ...prev,
                                    [`out_port`]: e.target.value,
                                  }));
                                }}
                                onFocus={() => {
                                  const displayValue =
                                    formatOutNodePortsToDisplay();

                                  if (displayValue) {
                                    setFocusedInputs((prev) => ({
                                      ...prev,
                                      [`out_port`]: displayValue,
                                    }));
                                  }
                                }}
                              />
                              {renderConnectIpSelectors(
                                form.outNodeId || [],
                                (form.chainNodes || []).filter((group) => group.some((node) => node.nodeId > 0)).slice(-1)[0] || form.inNodeId,
                              )}
                            </div>
                          </>
                        );
                      })()}
                    </>
                  )}
                </div>
                <div className="mt-4">
                  <div className="text-md text-foreground font-medium font-semibold mb-2">
                    <TipLabel
                      text="协议过滤"
                      tip={
                        <TipLines
                          lines={[
                            "屏蔽协议会在入口节点生效，用于拦截对应协议的流量。",
                            "「屏蔽其它协议」：仅放行第 1 行未勾选的协议，其余全部拦截。",
                            "仅对 GOST 模式生效；屏蔽 TLS 同时屏蔽 UDP 上的 QUIC（hy2 / TUIC / HTTP3 等）；SS 等 UDP 不受影响。nftables 模式转发不会过滤，普通用户转发只能用 Gost 模式。",
                          ]}
                        />
                      }
                    />
                  </div>
                  <div className="bg-default-50 dark:bg-default-100 p-3 rounded-md border border-default-200 dark:border-default-100/30">
                    <div className="flex flex-wrap gap-x-6 gap-y-2">
                      <Checkbox
                        isSelected={form.socks === 1}
                        onValueChange={(v) =>
                          setForm((prev) => ({ ...prev, socks: v ? 1 : 0 }))
                        }
                      >
                        SOCKS
                      </Checkbox>
                      <Checkbox
                        isSelected={form.http === 1}
                        onValueChange={(v) =>
                          setForm((prev) => ({ ...prev, http: v ? 1 : 0 }))
                        }
                      >
                        HTTP
                      </Checkbox>
                      <Checkbox
                        isSelected={form.tls === 1}
                        onValueChange={(v) =>
                          setForm((prev) => ({ ...prev, tls: v ? 1 : 0 }))
                        }
                      >
                        TLS
                      </Checkbox>
                    </div>
                    <div className="mt-2">
                      <Checkbox
                        isSelected={form.blockOther === 1}
                        onValueChange={(v) =>
                          setForm((prev) => ({
                            ...prev,
                            blockOther: v ? 1 : 0,
                          }))
                        }
                      >
                        屏蔽其它协议
                      </Checkbox>
                    </div>
                    <div className="text-xs text-warning-600 dark:text-warning-400 mt-2">
                      仅 Gost 模式生效；屏蔽 TLS 也会挡 QUIC（hy2 / TUIC / HTTP3）
                    </div>
                        {filterAffected.length > 0 && (
                          <div
                            data-filter-affected
                            className="text-xs font-medium text-warning-600 dark:text-warning-400 mt-2"
                          >
                            ⚠ 开启后此隧道上 {filterAffected.length}{" "}
                            条转发将无法连接（落地节点协议带{" "}
                            {Array.from(
                              new Set(
                                filterAffected.map((rule) =>
                                  rule.feature.toUpperCase(),
                                ),
                              ),
                            ).join(" / ")}{" "}
                            特征）：
                            {filterAffected
                              .slice(0, 10)
                              .map((rule) =>
                                rule.userName
                                  ? `${rule.name}（${rule.userName}）`
                                  : rule.name,
                              )
                              .join("、")}
                            {filterAffected.length > 10 ? " 等" : ""}
                            。仍可保存，转发不会被修改或删除。
                          </div>
                        )}
                  </div>
                </div>
                  </>
                )}
              </ModalBody>
              <ModalFooter>
                <Button variant="flat" onPress={onClose}>
                  取消
                </Button>
                {!(wgTunnelMode && !isEdit) && (
                <Button
                  color="primary"
                  isLoading={submitLoading}
                    onPress={() => void handleSubmit()}
                >
                  {submitLoading
                    ? isEdit
                      ? "更新中..."
                      : "创建中..."
                    : isEdit
                      ? "保存"
                      : "创建"}
                </Button>
                )}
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
        size="xl"
        onOpenChange={handleDeleteModalOpenChange}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                <h2 className="text-lg font-bold sm:text-xl">删除隧道</h2>
                <p className="text-xs font-normal leading-5 text-default-500 sm:text-sm">
                  {tunnelDeletePreview?.tunnelName || tunnelToDelete?.name
                    ? `即将删除“${tunnelDeletePreview?.tunnelName || tunnelToDelete?.name}”，删除前会先检查是否有关联转发。`
                    : "删除前会先检查是否有关联转发。"}
                </p>
              </ModalHeader>
              <ModalBody className="space-y-3 sm:space-y-4">
                {!!tunnelToDelete?.leikwanPipeId && (
                  <div className="space-y-2 rounded-xl border border-warning/40 p-3">
                    <Checkbox
                      aria-label="同时删除利群转发"
                      isSelected={deleteLeikwanForward}
                      onValueChange={setDeleteLeikwanForward}
                    >
                      同时删除利群转发 #{tunnelToDelete.leikwanPipe?.forwardId}
                    </Checkbox>
                    <p className="text-xs text-default-500">
                      默认保留管道。删除利群转发会影响所有共用设备，且仍占用平台每服务
                      512 条历史记录额度，无法恢复原转发 ID。
                    </p>
                  </div>
                )}
                {deletePreviewLoading ? (
                  <div className="flex items-center gap-3 rounded-xl border border-divider bg-content2/40 px-3 py-5 text-sm text-default-600 sm:px-4 sm:py-6">
                    <Spinner size="sm" />
                    正在检查是否有转发正在使用该隧道...
                  </div>
                ) : deleteHasForwardDependencies ? (
                  <>
                    <Alert
                      color="warning"
                      description={`隧道 \"${tunnelDeletePreview?.tunnelName || tunnelToDelete?.name || ""}\" 当前被 ${deletePreviewForwardCount} 条转发使用。删除前需要先处理这些转发。`}
                      title="发现关联转发"
                      variant="flat"
                    />
                    {(tunnelDeletePreview?.sampleForwards?.length ?? 0) > 0 ? (
                      <div className="space-y-3 rounded-xl border border-divider bg-content2/40 p-3 sm:p-4">
                        <div className="flex items-center justify-between gap-3">
                          <h3 className="text-sm font-semibold text-foreground">
                            关联转发预览
                          </h3>
                          <span className="text-xs text-default-500">
                            前{" "}
                            {tunnelDeletePreview?.sampleForwards?.length ?? 0}{" "}
                            条
                          </span>
                        </div>
                        <div className="space-y-2">
                          {tunnelDeletePreview?.sampleForwards?.map(
                            (forward) => (
                              <div
                                key={forward.id}
                                className="rounded-lg border border-divider/70 bg-background/80 px-2.5 py-2 sm:px-3"
                              >
                                <div className="flex items-center justify-between gap-3">
                                  <span className="truncate text-sm font-medium text-foreground">
                                    {forward.name}
                                  </span>
                                  <span className="shrink-0 font-mono text-xs text-default-500">
                                    :{forward.inPort || 0}
                                  </span>
                                </div>
                                <p className="mt-1 text-xs text-default-500">
                                  用户：
                                  {forward.userName || `#${forward.userId}`}
                                </p>
                              </div>
                            ),
                          )}
                        </div>
                        {deletePreviewForwardCount >
                        (tunnelDeletePreview?.sampleForwards?.length ?? 0) ? (
                          <p className="text-xs text-default-500">
                            还有{" "}
                            {deletePreviewForwardCount -
                              (tunnelDeletePreview?.sampleForwards?.length ??
                                0)}{" "}
                            条转发未展开显示。
                          </p>
                        ) : null}
                      </div>
                    ) : null}
                    <RadioGroup
                      label="处理方式"
                      value={deleteAction}
                      onValueChange={(value) => {
                        const nextAction = value as TunnelDeleteAction;

                        setDeleteAction(nextAction);
                        if (nextAction !== "replace") {
                          setDeleteTargetTunnelId(null);

                          return;
                        }
                        setDeleteTargetTunnelId(
                          deleteReplacementTunnels[0]?.id ?? null,
                        );
                      }}
                    >
                      <Radio value="replace">
                        保留转发，迁移到其他隧道
                        {deleteReplaceUnavailable
                          ? "（当前无可用目标）"
                          : "（推荐）"}
                      </Radio>
                      <Radio value="delete_forwards">
                        直接删除这些关联转发
                      </Radio>
                    </RadioGroup>
                    {deleteReplaceUnavailable ? (
                      <Alert
                        color="warning"
                        description="没有所有转发主人都有权限的其他启用隧道，只能删除关联转发后再删除该隧道。"
                        variant="flat"
                      />
                    ) : null}
                    {deleteAction === "replace" && !deleteReplaceUnavailable ? (
                      <div className="space-y-2">
                        <Select
                          label="目标隧道"
                          placeholder="请选择目标隧道"
                          selectedKeys={
                            deleteTargetTunnelId
                              ? [String(deleteTargetTunnelId)]
                              : []
                          }
                          variant="bordered"
                          onSelectionChange={(keys) => {
                            const selected = Array.from(keys)[0];

                            setDeleteTargetTunnelId(
                              selected ? Number(selected) : null,
                            );
                          }}
                        >
                          {deleteReplacementTunnels.map((tunnel) => (
                            <SelectItem key={String(tunnel.id)}>
                              {tunnel.name}
                            </SelectItem>
                          ))}
                        </Select>
                        <p className="text-xs text-default-500">
                          关联转发会迁移到这里。只列出所有转发主人都有权限的隧道，当前要删除的隧道不会出现在可选项里。
                        </p>
                      </div>
                    ) : null}
                  </>
                ) : (
                  <Alert
                    color="warning"
                    description={`当前未发现关联转发。确认后将直接删除“${tunnelToDelete?.name || "该隧道"}”，此操作不可撤销。`}
                    title="可以直接删除"
                    variant="flat"
                  />
                )}
              </ModalBody>
              <ModalFooter>
                <Button variant="flat" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="danger"
                  isDisabled={
                    deletePreviewLoading ||
                    (deleteHasForwardDependencies &&
                      deleteAction === "replace" &&
                      (!deleteTargetTunnelId || deleteReplaceUnavailable))
                  }
                  isLoading={deleteLoading}
                  onPress={confirmDelete}
                >
                  {deleteLoading ? "删除中..." : deleteConfirmLabel}
                </Button>
              </ModalFooter>
            </>
          )}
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
        scrollBehavior="outside"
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
                <h2 className="text-xl font-bold">隧道诊断结果</h2>
                {currentDiagnosisTunnel && (
                  <div className="flex items-center gap-2">
                    <span className="text-small text-default-500">
                      {currentDiagnosisTunnel.name}
                    </span>
                    <Chip
                      color={
                        currentDiagnosisTunnel.isWGPath
                          ? "success"
                          : currentDiagnosisTunnel.type === 1
                          ? "primary"
                          : "secondary"
                      }
                      size="sm"
                      variant="flat"
                    >
                      {currentDiagnosisTunnel.isWGPath
                        ? "WG 隧道"
                        : currentDiagnosisTunnel.type === 1
                        ? "端口转发"
                        : "隧道转发"}
                    </Chip>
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
                        <div className="inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium bg-primary-500/10 text-primary-600 dark:text-primary-400">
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
                                    const quality = getDiagnosisQualityDisplay(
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
                                              <div className="text-xs text-default-500 truncate">
                                                {result.actualTarget
                                                  ? `${result.actualTarget}:${result.targetPort}`
                                                  : `${result.targetIp}:${result.targetPort}`}
                                              </div>
                                            </div>
                                          </div>
                                        </td>
                                        <td className="px-3 py-2 text-center">
                                          <div
                                            className={`inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium ${isDiagnosing ? "bg-warning-500/10 text-warning-600 dark:text-warning-400" : isSuccess ? "bg-success-500/10 text-success-600 dark:text-success-400" : "bg-danger-500/10 text-danger-600 dark:text-danger-400"}`}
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
                                              className={`inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium whitespace-nowrap ${quality.color === "success" ? "bg-success-500/10 text-success-600 dark:text-success-400" : quality.color === "warning" ? "bg-warning-500/10 text-warning-600 dark:text-warning-400" : "bg-danger-500/10 text-danger-600 dark:text-danger-400"}`}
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
                                const quality = getDiagnosisQualityDisplay(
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
                                        <div className="text-xs text-default-500 mt-0.5 break-all">
                                          {result.actualTarget
                                            ? `${result.actualTarget}:${result.targetPort}`
                                            : `${result.targetIp}:${result.targetPort}`}
                                        </div>
                                      </div>
                                      <div
                                        className={`flex-shrink-0 inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium ${isDiagnosing ? "bg-warning-500/10 text-warning-600 dark:text-warning-400" : isSuccess ? "bg-success-500/10 text-success-600 dark:text-success-400" : "bg-danger-500/10 text-danger-600 dark:text-danger-400"}`}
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
                                                className={`inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium whitespace-nowrap ${quality.color === "success" ? "bg-success-500/10 text-success-600 dark:text-success-400" : quality.color === "warning" ? "bg-warning-500/10 text-warning-600 dark:text-warning-400" : "bg-danger-500/10 text-danger-600 dark:text-danger-400"}`}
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
                {currentDiagnosisTunnel && (
                  <Button
                    color="primary"
                    isLoading={diagnosisLoading}
                    onPress={() =>
                      currentDiagnosisTunnel.isWGPath
                        ? handleWGDiagnose(currentDiagnosisTunnel)
                        : handleDiagnose(currentDiagnosisTunnel)
                    }
                  >
                    重新诊断
                  </Button>
                )}
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={batchDeleteModalOpen}
        onOpenChange={handleBatchDeleteModalOpenChange}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                <h2 className="text-lg font-bold sm:text-xl">批量删除隧道</h2>
                <p className="text-xs font-normal leading-5 text-default-500 sm:text-sm">
                  即将删除这 {selectedTunnelIdList.length}{" "}
                  条隧道，删除前会先检查是否有关联转发。
                </p>
              </ModalHeader>
              <ModalBody className="space-y-3 sm:space-y-4">
                {tunnels.some(
                  (tunnel) =>
                    selectedTunnelIdList.includes(tunnel.id) &&
                    tunnel.leikwanPipeId,
                ) && (
                  <div className="space-y-2 rounded-xl border border-warning/40 p-3">
                    <Checkbox
                      aria-label="同时删除所选隧道的利群转发"
                      isSelected={batchDeleteLeikwanForward}
                      onValueChange={setBatchDeleteLeikwanForward}
                    >
                      同时删除所选隧道的利群转发
                    </Checkbox>
                    <p className="text-xs text-default-500">
                      默认保留。删除影响所有共用设备，仍占用每服务 512
                      条历史记录额度。
                    </p>
                  </div>
                )}
                {batchDeletePreviewLoading ? (
                  <div className="flex items-center gap-3 rounded-xl border border-divider bg-content2/40 px-3 py-5 text-sm text-default-600 sm:px-4 sm:py-6">
                    <Spinner size="sm" />
                    正在检查选中隧道是否有关联转发...
                  </div>
                ) : batchDeleteHasForwardDependencies ? (
                  <>
                    <Alert
                      color="warning"
                      description={`已选 ${selectedTunnelIdList.length} 条隧道，其中 ${batchDeleteDependentTunnelCount} 条仍被转发使用，共 ${batchDeleteTotalForwardCount} 条转发待处理。${batchDeleteDirectDeleteTunnelCount > 0 ? `其余 ${batchDeleteDirectDeleteTunnelCount} 条会直接删除。` : ""}`}
                      title="发现关联转发"
                      variant="flat"
                    />
                    <div className="max-h-64 space-y-3 overflow-y-auto rounded-xl border border-divider bg-content2/40 p-3 sm:max-h-72 sm:p-4">
                      {batchDeleteDependentItems.map((item) => (
                        <div
                          key={item.tunnelId}
                          className="rounded-lg border border-divider/70 bg-background/80 p-2.5 sm:p-3"
                        >
                          <div className="flex items-center justify-between gap-3">
                            <div className="min-w-0">
                              <p className="truncate text-sm font-medium text-foreground">
                                {item.tunnelName}
                              </p>
                              <p className="mt-1 text-xs text-default-500">
                                {item.forwardCount} 条转发依赖
                              </p>
                            </div>
                            <div className="inline-flex items-center justify-center px-1.5 py-0.5 rounded text-[11px] font-medium bg-warning-500/10 text-warning-600 dark:text-warning-400">
                              有关联
                            </div>
                          </div>
                          {item.sampleForwards.length > 0 ? (
                            <div className="mt-3 space-y-2">
                              {item.sampleForwards.map((forward) => (
                                <div
                                  key={forward.id}
                                  className="rounded-md bg-content1/70 px-2.5 py-2 sm:px-3"
                                >
                                  <div className="flex items-center justify-between gap-3">
                                    <span className="truncate text-xs font-medium text-foreground">
                                      {forward.name}
                                    </span>
                                    <span className="shrink-0 font-mono text-[11px] text-default-500">
                                      :{forward.inPort || 0}
                                    </span>
                                  </div>
                                  <p className="mt-1 text-[11px] text-default-500">
                                    用户：
                                    {forward.userName || `#${forward.userId}`}
                                  </p>
                                </div>
                              ))}
                              {item.forwardCount >
                              item.sampleForwards.length ? (
                                <p className="text-[11px] text-default-500">
                                  还有{" "}
                                  {item.forwardCount -
                                    item.sampleForwards.length}{" "}
                                  条转发未展开显示。
                                </p>
                              ) : null}
                            </div>
                          ) : null}
                        </div>
                      ))}
                    </div>
                    <RadioGroup
                      label="处理方式"
                      value={batchDeleteAction}
                      onValueChange={(value) => {
                        const nextAction = value as TunnelDeleteAction;

                        setBatchDeleteAction(nextAction);
                        if (nextAction !== "replace") {
                          setBatchDeleteTargetTunnelId(null);

                          return;
                        }
                        setBatchDeleteTargetTunnelId(
                          batchDeleteReplacementTunnels[0]?.id ?? null,
                        );
                      }}
                    >
                      <Radio value="replace">
                        保留转发，统一迁移到其他隧道
                        {batchDeleteReplaceUnavailable
                          ? "（当前无可用目标）"
                          : "（推荐）"}
                      </Radio>
                      <Radio value="delete_forwards">
                        直接删除这些关联转发
                      </Radio>
                    </RadioGroup>
                    {batchDeleteReplaceUnavailable ? (
                      <Alert
                        color="warning"
                        description="没有所有转发主人都有权限的启用隧道，只能删除关联转发后再删除所选隧道。"
                        variant="flat"
                      />
                    ) : null}
                    {batchDeleteAction === "replace" &&
                    !batchDeleteReplaceUnavailable ? (
                      <div className="space-y-2">
                        <Select
                          label="目标隧道"
                          placeholder="请选择目标隧道"
                          selectedKeys={
                            batchDeleteTargetTunnelId
                              ? [String(batchDeleteTargetTunnelId)]
                              : []
                          }
                          variant="bordered"
                          onSelectionChange={(keys) => {
                            const selected = Array.from(keys)[0];

                            setBatchDeleteTargetTunnelId(
                              selected ? Number(selected) : null,
                            );
                          }}
                        >
                          {batchDeleteReplacementTunnels.map((tunnel) => (
                            <SelectItem key={String(tunnel.id)}>
                              {tunnel.name}
                            </SelectItem>
                          ))}
                        </Select>
                        <p className="text-xs text-default-500">
                          所有关联转发都会迁移到这里。只列出所有转发主人都有权限的隧道，删除列表中的隧道不会出现在可选项里。
                        </p>
                      </div>
                    ) : null}
                  </>
                ) : (
                  <Alert
                    color="warning"
                    description={`已选 ${selectedTunnelIdList.length} 条隧道，当前未发现关联转发。确认后将直接删除这些隧道，此操作不可撤销。`}
                    title="可以直接删除"
                    variant="flat"
                  />
                )}
              </ModalBody>
              <ModalFooter>
                <Button variant="flat" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="danger"
                  isDisabled={
                    batchDeletePreviewLoading ||
                    (batchDeleteHasForwardDependencies &&
                      batchDeleteAction === "replace" &&
                      (!batchDeleteTargetTunnelId ||
                        batchDeleteReplaceUnavailable))
                  }
                  isLoading={batchLoading}
                  onPress={handleBatchDelete}
                >
                  {batchLoading ? "删除中..." : batchDeleteConfirmLabel}
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
      {/* 分组管理组件 */}
      <TunnelGroupManager
        isOpen={groupManagerOpen}
        onGroupChange={() => {
          // 分组变化时，同时刷新分组和隧道列表
          refreshTunnelList(false);
        }}
        onOpenChange={setGroupManagerOpen}
      />
      <BatchActionResultModal
        failures={batchResultModal.failures}
        isOpen={batchResultModal.open}
        summary={batchResultModal.summary}
        title={batchResultModal.title}
        onOpenChange={(open) => {
          if (open) {
            setBatchResultModal((prev) => ({ ...prev, open: true }));

            return;
          }
          setBatchResultModal(EMPTY_BATCH_RESULT_MODAL_STATE);
        }}
      />
    </AnimatedPage>
  );
}
