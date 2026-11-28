import type { MouseEvent, ReactNode } from "react";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import {
  Link2,
  Minus,
  Pencil,
  Plug,
  Plus,
  RefreshCw,
  Settings2,
} from "lucide-react";
import toast from "react-hot-toast";

import {
  ChipLine,
  SharedDetailsButton,
  SharedDetailsDialog,
} from "./landing/server-card";
import { LandingLinkCard } from "./landing/link-card";
import { LandingTone, Pill } from "./landing/pill";
import {
  NODE_PROBLEMS,
  NodeProblemKey,
  NodeProblemPills,
  NodeServerGroup,
  groupNodesByServer,
  LandingCardTree,
  useGroupOpenState,
} from "./landing/admin-groups";
import {
  ServerInfoButton,
  ServerStatusPill,
  serverCardFacts,
  TreeRegion,
  TreeUser,
  createBlockReason,
  groupServersIntoRegions,
  groupTreeByUser,
  regionKeyOf,
  regionLayerOn,
  serverRowChips,
  userExternalKey,
  userKeyOf,
  userServerKey,
} from "./landing/my-tree-server";
import {
  ExternalNodeCard,
  KID_LIMIT,
  TreeExternalCard,
  TreeForward,
  TreeKid,
  TreeKids,
} from "./landing/my-tree";

import {
  LandingLink,
  LandingNode,
  LandingServer,
  MIERU_UDP_HINT,
  deleteLandingNode,
  isMieruUdp,
  renameLandingNode,
  landingDate,
  landingGB,
  landingLinks,
  landingNodes,
  landingProtocolLabel,
  landingProtocolShortLabel,
  landingProtocolSummary,
  VLESS_ENC_HINT,
  landingServers,
  landingStatus,
} from "@/api/landing";
import { getForwardList } from "@/api";
import { LandingTreeData, landingTree } from "@/api/landing-tree";
import { AnimatedPage } from "@/components/animated-page";
import {
  OnboardingRing,
  useOnboardingHint,
} from "@/components/onboarding-ring";
import {
  TreeGroupChevron,
  TreeGroupFooter,
  TreeGroupHeader,
  treeGroupHeaderClass,
  treeGroupWrapperClass,
} from "@/components/tree-group";
import { useH5Mode } from "@/hooks/useH5Mode";
import { usePullToRefresh } from "@/hooks/usePullToRefresh";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody, CardHeader } from "@/shadcn-bridge/heroui/card";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { isAdmin } from "@/utils/auth";
import { JwtUtil } from "@/utils/jwt";
import {
  compareRegions,
  regionFlag,
  regionName,
  regionTone,
} from "@/utils/region";
import { CreateLandingNodeDialog } from "@/pages/landing/create-node";
import { NodeDetails } from "@/pages/landing/node-details";
import {
  NODE_TOTAL_NAME,
  NODE_TOTAL_UNIT,
  connLevel,
  nodeTotalPendingText,
} from "@/pages/landing/conn-mode";
import { NodeRulesDialog } from "@/pages/landing/node-rules";
import { ScanBlockNote } from "@/pages/landing/scan-guard";
import {
  ChainNote,
  ChainPill,
  ChainProxyDialog,
} from "@/pages/landing/chain-proxy";
import { ServerSettings } from "@/pages/landing/server-settings";
import { SubExternalsDialog } from "@/pages/sub-link/externals";
import {
  AdminAttention,
  AttentionCorner,
  AttentionIcon,
  AttentionNameMarker,
  attentionTitle,
  serverAdminAttention,
  useAttentionPeek,
} from "@/pages/landing/admin-attention";

// Plan 218: the card's 「设置」 button; with an admin-attention state it gets
// the corner ⚠, the reasons as hover title and a long-press bubble. Without
// one it renders exactly the original button.
// Plan 327: on the 我的节点 server group header; compact = phones (icon only).
function ServerSettingsButton({
  attention,
  onPress,
  compact = false,
}: {
  attention: AdminAttention | null;
  onPress: () => void;
  compact?: boolean;
}) {
  const { handlers, bubble } = useAttentionPeek(attention);
  const size = compact ? " h-7 min-w-7 px-1.5" : " h-7";

  return (
    <>
      <Button
        aria-label="服务器设置"
        className={`${attention ? "relative select-none overflow-visible [-webkit-touch-callout:none]" : ""}${size}`}
        color="warning"
        data-server-settings=""
        size="sm"
        startContent={<Settings2 size={15} />}
        variant="flat"
        onPress={onPress}
        {...(attention
          ? {
              title: attentionTitle(attention),
              "data-attention-settings": attention.level,
              ...handlers,
            }
          : {})}
      >
        {compact ? null : "设置"}
        {attention && <AttentionCorner level={attention.level} />}
      </Button>
      {bubble}
    </>
  );
}

// Plan 211: the node's live 入站 / 总 and (admins) its 节点总连接数, e.g.
// 「入站 12 · 总 87/400」; amber from 80 % of the cap, red at the cap.
function nodeConnText(node: LandingNode, admin: boolean) {
  const total = node.totalConnections ?? node.connections ?? 0;
  const cap = node.maxTotalConnections ?? 0;
  const totalText = admin
    ? `总 ${total}/${cap > 0 ? cap : "不限"}`
    : `总 ${total}`;

  return node.inboundKnown
    ? `入站 ${node.inboundConnections ?? 0} · ${totalText}`
    : totalText;
}

function nodeConnTitle(node: LandingNode, admin: boolean) {
  const cap = node.maxTotalConnections ?? 0;

  return `${node.inboundKnown ? `入站 ${node.inboundConnections ?? 0}（客户端连接）· ` : ""}总 ${node.totalConnections ?? node.connections ?? 0}（${NODE_TOTAL_UNIT}）${
    admin
      ? `\n${NODE_TOTAL_NAME} ${cap > 0 ? cap : "不限"}${node.maxConnections > 0 ? ` · 入站上限 ${node.maxConnections}` : ""}`
      : ""
  }`;
}

const connTone = (node: LandingNode, admin: boolean): LandingTone => {
  if (!admin) return "purple";
  const level = connLevel(
    node.totalConnections ?? node.connections ?? 0,
    node.maxTotalConnections,
  );

  return level === "full" ? "red" : level === "warn" ? "amber" : "purple";
};

// Plan 211: admins see when the 节点总连接数 waits for an agent / 妙妙屋 upgrade.
function NodeTotalPending({
  node,
  shared,
}: {
  node: LandingNode;
  shared: boolean;
}) {
  if (!node.nodeTotalPending) return null;

  return (
    <span
      className="ml-1 text-xs text-warning"
      title={nodeTotalPendingText(shared)}
    >
      总上限待升级
    </span>
  );
}

const DAY_MS = 86_400_000;
const GRACE_MS = 7 * DAY_MS;

function nodeStatusTone(status: string): LandingTone {
  if (status === "active") return "green";
  if (status === "disabled") return "slate";

  return "amber";
}

function NodeStatusPill({ node }: { node: LandingNode }) {
  // Plan 202: disabled by 禁止端口扫描 (only an admin lifts it).
  if (node.scanBlock) return <Pill tone="red">因端口扫描已禁用</Pill>;

  return (
    <Pill tone={nodeStatusTone(node.status)}>
      {landingStatus[node.status] || node.status}
    </Pill>
  );
}

// Plan 149: 「剩余 N 天」 (green > 7 days, amber ≤ 7), 「长期有效」, red
// 「宽限期 N 天」 / 「已过期」; the exact date (and 跟随用户) in the title.
// Plan 286: the pill's state as data, so the 全部节点 user-group header reads
// the same decision (red = 已过期 / 宽限期, days = 剩余 N 天).
function expiryView(
  node: LandingNode,
  now: number,
): { tone: LandingTone; text: string; title: string; days?: number } {
  const expires = node.effectiveExpiresAt;
  const follow = node.expiryMode === "follow_user" ? " · 跟随用户" : "";

  if (node.expiredAt) {
    const left = Math.ceil((node.expiredAt + GRACE_MS - now) / DAY_MS);

    return {
      tone: "red",
      text: left > 0 ? `宽限期 ${left} 天` : "已过期",
      title: `已到期：${landingDate(expires || node.expiredAt)}；宽限期结束：${landingDate(node.expiredAt + GRACE_MS)}${follow}`,
    };
  }
  if (!expires) {
    return {
      tone: "green",
      text: "长期有效",
      title: `长期有效，不会到期${follow}`,
    };
  }
  if (expires <= now) {
    return {
      tone: "red",
      text: "已过期",
      title: `到期：${landingDate(expires)}${follow}`,
    };
  }
  const days = Math.ceil((expires - now) / DAY_MS);

  return {
    tone: days <= 7 ? "amber" : "green",
    text: `剩余 ${days} 天`,
    title: `到期：${landingDate(expires)}${follow}`,
    days,
  };
}

function ExpiryPill({ node, now }: { node: LandingNode; now: number }) {
  const view = expiryView(node, now);

  return (
    <Pill title={view.title} tone={view.tone}>
      {view.text}
    </Pill>
  );
}

// Plan 149: plug + current connections. Users see the count only (plan 132
// hid the limits); admins also see the limit and the 计算方式 tag.
function ConnPill({
  node,
  admin,
  shared = false,
}: {
  node: LandingNode;
  admin: boolean;
  shared?: boolean;
}) {
  const icon = <Plug aria-hidden className="h-3 w-3 shrink-0" />;

  return (
    <span className="inline-flex items-center">
      <Pill
        icon={icon}
        title={nodeConnTitle(node, admin)}
        tone={connTone(node, admin)}
      >
        {nodeConnText(node, admin)}
      </Pill>
      {admin && <NodeTotalPending node={node} shared={shared} />}
    </span>
  );
}

// Plan 149: 已用 / 上限 text plus a thin bar when there is a limit (amber
// ≥ 80 %, red at 100 %).
function UsageBar({
  node,
  slim = false,
}: {
  node: LandingNode;
  slim?: boolean;
}) {
  const limit = node.trafficLimitBytes;

  if (!limit) return null;
  const used = node.billedIn + node.billedOut;
  const ratio = Math.min(1, Math.max(0, used / limit));
  const color =
    ratio >= 1 ? "bg-red-500" : ratio >= 0.8 ? "bg-amber-500" : "bg-green-500";

  return (
    <div
      aria-label={`已用 ${Math.round(ratio * 100)}%`}
      className={`${slim ? "h-1" : "mt-1.5 h-1.5"} w-full overflow-hidden rounded-full bg-slate-500/15 dark:bg-slate-400/20`}
      role="img"
    >
      <div
        className={`h-full rounded-full ${color}`}
        style={{ width: `${Math.max(ratio * 100, used > 0 ? 2 : 0)}%` }}
      />
    </div>
  );
}

// Plan 286: what a 全部节点 user-group header counts for one node — read from
// the same helpers as the row (status pill, sync notes, expiry pill, usage
// bar, connection tone); 即将到期 = the expiry pill's 剩余 ≤ 3 天.
// Round 2: users' headers skip 连接满 (they never see the caps).
function nodeProblems(
  node: LandingNode,
  now: number,
  admin: boolean,
): NodeProblemKey[] {
  const out: NodeProblemKey[] = [];

  if (node.deletePending) return out;
  if (node.scanBlock) out.push("scan");
  else if (node.status === "error") out.push("error");
  else if (node.status === "pending") out.push("pending");
  else if (
    node.status === "paused_quota" ||
    node.status === "paused_server_quota"
  )
    out.push("quota");
  else if (node.status === "paused_expired") out.push("expired");
  // A sync error explains 节点异常; count the node once.
  if ((node.syncError || node.sharedSyncError) && !out.includes("error"))
    out.push("sync");
  const expiry = expiryView(node, now);

  if (expiry.tone === "red") out.push("expired");
  else if (expiry.days !== undefined && expiry.days <= 3) out.push("expiring");
  const limit = node.trafficLimitBytes;

  if (limit > 0) {
    const ratio = (node.billedIn + node.billedOut) / limit;

    if (ratio >= 1) out.push("quota");
    else if (ratio >= 0.9) out.push("quota90");
  }
  if (admin && connTone(node, true) === "red") out.push("conn");

  return out;
}

// Plan 286: the phone row's status dot = the status pill's colour.
const NODE_DOT_CLASS: Record<string, string> = {
  green: "bg-green-500",
  slate: "bg-slate-400",
  amber: "bg-amber-500",
  red: "bg-red-500",
};

function NodeStatusDot({ node }: { node: LandingNode }) {
  const tone = node.scanBlock ? "red" : nodeStatusTone(node.status);

  return (
    <span
      aria-label={
        node.scanBlock
          ? "因端口扫描已禁用"
          : landingStatus[node.status] || node.status
      }
      className={`inline-block h-2 w-2 shrink-0 rounded-full ${NODE_DOT_CLASS[tone] || "bg-slate-400"}`}
      role="img"
    />
  );
}

// Plan 333: the node card's status at the right — dot + text (no chip).
function NodeStatusText({ node }: { node: LandingNode }) {
  const tone = node.scanBlock ? "red" : nodeStatusTone(node.status);
  const text = node.scanBlock
    ? "因端口扫描已禁用"
    : landingStatus[node.status] || node.status;
  const ink: Record<string, string> = {
    green: "text-green-700 dark:text-green-300",
    slate: "text-slate-500 dark:text-slate-400",
    amber: "text-amber-700 dark:text-amber-300",
    red: "text-red-600 dark:text-red-400",
  };

  return (
    <span
      className={`inline-flex shrink-0 items-center gap-1.5 text-xs font-semibold ${ink[tone] || ink.slate}`}
      data-node-status={node.status}
    >
      <NodeStatusDot node={node} />
      {text}
    </span>
  );
}

type FocusTarget =
  | { kind: "forward"; id: number }
  | { kind: "node"; id: number }
  | { kind: "server"; id: number }
  | { kind: "external"; id: number };

const parseFocus = (value: string | null): FocusTarget | null => {
  const match = /^(forward|node|server|external):(\d+)$/.exec(value || "");

  if (!match) return null;

  return { kind: match[1] as FocusTarget["kind"], id: Number(match[2]) };
};

const EXTERNAL_GROUP_KEY = "externals";
const GLOW_MS = 15000;

export default function LandingPage() {
  const admin = isAdmin();
  const h5 = useH5Mode();
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const [servers, setServers] = useState<LandingServer[]>([]);
  const [nodes, setNodes] = useState<LandingNode[]>([]);
  const [forwards, setForwards] = useState<TreeForward[]>([]);
  const [tree, setTree] = useState<LandingTreeData | null>(null);
  const [loading, setLoading] = useState(true);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");
  // Plan 327 (admin): 只看我的 (default on every visit) / 全部用户.
  const [scope, setScope] = useState<"mine" | "all">("mine");
  const [search, setSearch] = useState("");
  const [settings, setSettings] = useState<LandingServer | null>(null);
  const [details, setDetails] = useState<LandingNode | null>(null);
  const [creating, setCreating] = useState<LandingServer | null>(null);
  const [deleting, setDeleting] = useState<LandingNode | null>(null);
  // Plan 333: 改名 (owner or admin; name only).
  const [renaming, setRenaming] = useState<LandingNode | null>(null);
  const [renameValue, setRenameValue] = useState("");
  const [renameError, setRenameError] = useState("");
  const startRename = (node: LandingNode) => {
    setRenameValue(node.name);
    setRenameError("");
    setRenaming(node);
  };
  const [deleteError, setDeleteError] = useState("");
  const [linksFor, setLinksFor] = useState<LandingNode | null>(null);
  const [links, setLinks] = useState<LandingLink[]>([]);
  const [linkError, setLinkError] = useState("");
  const [linksLoading, setLinksLoading] = useState(false);
  const [qr, setQR] = useState("");
  const [saving, setSaving] = useState(false);
  const [rulesFor, setRulesFor] = useState<LandingNode | null>(null);
  const [chainFor, setChainFor] = useState<LandingNode | null>(null);
  const [externalsOpen, setExternalsOpen] = useState(false);
  const [sharedDetails, setSharedDetails] = useState<LandingServer | null>(
    null,
  );
  const [focusNote, setFocusNote] = useState("");
  const currentUserId = JwtUtil.getUserIdFromToken() ?? 0;
  // Plan 218: which servers need the admin (one helper decides).
  const attentionById = useMemo(
    () =>
      new Map(
        admin
          ? servers.map((server) => [server.id, serverAdminAttention(server)])
          : [],
      ),
    [admin, servers],
  );
  // Plan 287/289: one open group per level, never remembered, no position
  // correction. Plan 333 levels: top = 地区 / 用户 (or the flat server list)
  // + 我的外部节点; mid = the servers (+ a user's 外部节点) inside one.
  const topOpen = useGroupOpenState();
  const midOpen = useGroupOpenState();
  const openTop = topOpen.open;
  const openMid = midOpen.open;
  const rulesStale = useRef(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    const [serverRes, nodeRes, forwardRes, treeRes] = await Promise.all([
      landingServers(),
      landingNodes(),
      getForwardList(),
      // Admins read every user's 外部节点 once; the scope filters locally.
      landingTree(admin),
    ]);

    if (serverRes.code === 0) setServers(serverRes.data || []);
    else setError(serverRes.msg);
    if (nodeRes.code === 0) setNodes(nodeRes.data || []);
    else setError(nodeRes.msg);
    if (forwardRes.code === 0)
      setForwards(
        ((forwardRes.data?.items || []) as unknown as TreeForward[]).filter(
          (forward) => forward.mode !== "wg_path",
        ),
      );
    if (treeRes.code === 0 && treeRes.data) setTree(treeRes.data);
    setLoading(false);
    setLoaded(true);
  }, [admin]);

  useEffect(() => {
    void load();
  }, [load]);
  usePullToRefresh(load);
  // While a node shows 「正在同步，请稍后」, re-read only the node list every 5 s
  // so it flips to 正常 by itself. Bounded: stops when nothing is pending, after
  // 2 min per set of pending nodes, on unmount, and skips ticks while hidden.
  const pendingKey = nodes
    .filter((node) => node.status === "pending")
    .map((node) => node.id)
    .join(",");

  useEffect(() => {
    if (!pendingKey) return;
    const until = Date.now() + 2 * 60 * 1000;
    let busy = false;
    let disposed = false;
    const timer = window.setInterval(() => {
      if (Date.now() > until) {
        window.clearInterval(timer);

        return;
      }
      if (busy || document.hidden) return;
      busy = true;
      void landingNodes()
        .then((res) => {
          if (!disposed && res.code === 0) setNodes(res.data || []);
        })
        .catch(() => undefined)
        .finally(() => {
          busy = false;
        });
    }, 5000);

    return () => {
      disposed = true;
      window.clearInterval(timer);
    };
  }, [pendingKey]);
  useEffect(() => {
    if (!linksFor) return;
    let disposed = false;

    setLinks([]);
    setLinkError("");
    setQR("");
    setLinksLoading(true);
    void landingLinks(linksFor.id).then((res) => {
      if (disposed) return;
      if (res.code === 0) setLinks(res.data || []);
      else setLinkError(res.msg);
      setLinksLoading(false);
    });

    return () => {
      disposed = true;
    };
  }, [linksFor]);

  // ------------------------------------------------------------ tree data
  const mineOnly = !admin || scope === "mine";
  const ownerOf = (userId?: number) => !mineOnly || userId === currentUserId;
  const query = search.trim().toLowerCase();
  const serverById = useMemo(
    () => new Map(servers.map((server) => [server.id, server])),
    [servers],
  );
  const regionOfServer = (serverId: number) =>
    (serverById.get(serverId)?.region || "").toUpperCase();
  const scopedNodes = useMemo(
    () => nodes.filter((node) => !admin || ownerOf(node.userId)),
    [nodes, admin, scope, currentUserId],
  );
  const chainExternal = useMemo(
    () =>
      new Map(
        (tree?.chains || []).map((chain) => [
          chain.forwardId,
          chain.externalId,
        ]),
      ),
    [tree],
  );
  const externalsById = useMemo(
    () => new Map((tree?.externals || []).map((ext) => [ext.id, ext])),
    [tree],
  );
  // Node children: forwards to the node (+ 链式出口 when 链式代理 is on).
  const kidsByNode = useMemo(() => {
    const map = new Map<number, TreeKid[]>();

    for (const forward of forwards) {
      if (!forward.landingNodeId || forward.chain) continue;
      const list = map.get(forward.landingNodeId) || [];

      list.push({ key: `forward:${forward.id}`, kind: "forward", forward });
      map.set(forward.landingNodeId, list);
    }
    for (const node of nodes) {
      if (!node.chain) continue;
      const ext = externalsById.get(node.chain.externalId);
      const list = map.get(node.id) || [];

      list.push({
        key: `exit:${node.id}`,
        kind: "chain-exit",
        exit: {
          id: node.chain.externalId,
          name: node.chain.name || ext?.name || "外部节点",
          protocolLabel: node.chain.protocolLabel || ext?.protocolLabel,
          state: node.chain.state,
          reason: node.chain.reason,
        },
      });
      map.set(node.id, list);
    }

    return map;
  }, [forwards, nodes, externalsById]);
  // 外部节点 cards + children (线路机加速 / 端口转发); pasted 线路机 links
  // that are not in the list get one card per address, named after the
  // (first) forward: 「朋友的香港节点 #18」 / 「… #18 等 2 条」.
  const externalCards = useMemo(() => {
    const cards = new Map<string, TreeExternalCard>();
    const kids = new Map<string, TreeKid[]>();
    const add = (key: string, kid: TreeKid) =>
      kids.set(key, [...(kids.get(key) || []), kid]);

    for (const ext of tree?.externals || []) {
      if (!ownerOf(ext.userId)) continue;
      cards.set(`ext:${ext.id}`, { ...ext, key: `ext:${ext.id}` });
    }
    for (const forward of forwards) {
      if (!ownerOf(forward.userId)) continue;
      if (forward.chain) {
        const extId = chainExternal.get(forward.id) || 0;
        let key = `ext:${extId}`;

        if (!extId || !cards.has(key)) {
          const c = forward.chain;

          key = `paste:${forward.userId}:${c.upstreamProtocol}:${c.upstreamHost}:${c.upstreamPort}`;
          if (!cards.has(key))
            cards.set(key, {
              key,
              id: 0,
              userId: forward.userId || 0,
              userName: forward.userName,
              name: `${forward.name} #${forward.id}`,
              protocol: c.upstreamProtocol,
              protocolLabel: c.upstreamProtocol,
              host: c.upstreamHost,
              port: c.upstreamPort,
              summary: c.summary,
              virtual: true,
            });
        }
        add(key, { key: `forward:${forward.id}`, kind: "line", forward });
      } else if (forward.externalNode && !forward.landingNodeId) {
        const key = `ext:${forward.externalNode.id}`;

        if (cards.has(key))
          add(key, { key: `forward:${forward.id}`, kind: "port", forward });
      }
    }

    for (const card of cards.values()) {
      const n = card.virtual ? (kids.get(card.key) || []).length : 0;

      if (n > 1) card.name = `${card.name} 等 ${n} 条`;
    }

    return { cards: [...cards.values()], kids };
  }, [tree, forwards, chainExternal, scope, currentUserId, admin]);
  const chainUsersOf = (extId: number) =>
    nodes
      .filter((node) => node.chain && node.chain.externalId === extId)
      .map((node) => ({ id: node.id, name: node.name }));
  // Search (admin): user / server / node / child names.
  const nodeMatches = (node: LandingNode) =>
    !query ||
    [
      node.name,
      node.userName,
      node.serverName,
      serverById.get(node.landingServerId)?.name,
      regionOfServer(node.landingServerId) &&
        regionName(regionOfServer(node.landingServerId)),
      ...(kidsByNode.get(node.id) || []).map(
        (kid) => kid.forward?.name || kid.exit?.name,
      ),
    ].some((text) => (text || "").toLowerCase().includes(query));
  const externalMatches = (card: TreeExternalCard) =>
    !query ||
    [
      card.name,
      card.userName,
      card.host,
      ...(externalCards.kids.get(card.key) || []).map(
        (kid) => `${kid.forward?.name} ${kid.forward?.tunnelName}`,
      ),
    ].some((text) => (text || "").toLowerCase().includes(query));
  const visibleNodes = scopedNodes.filter(nodeMatches);
  const visibleExternals = externalCards.cards.filter(externalMatches);
  const now = Date.now();
  const problemsOf = (node: LandingNode) => nodeProblems(node, now, admin);
  const emptyGroup = (server: LandingServer): NodeServerGroup => ({
    key: `server:${server.id}`,
    serverId: server.id,
    name: server.name,
    region: (server.region || "").toUpperCase(),
    nodes: [],
    used: 0,
    problems: new Map(),
  });
  const byRegionName = (a: NodeServerGroup, b: NodeServerGroup) =>
    compareRegions(a.region, b.region) ||
    a.name.localeCompare(b.name, "zh-CN") ||
    a.serverId - b.serverId;
  // 只看我的 / users: the servers listed (users: granted ones; admin: every
  // server but chain-only 线路机 exits) and whether the list is big enough
  // for the 地区 layer — decided on the whole list, never the search result.
  const mineServers = useMemo(
    () => servers.filter((server) => !admin || !server.chainOnly),
    [servers, admin],
  );
  const mineRegionMode = useMemo(() => {
    const ids = new Set(mineServers.map((server) => server.id));

    for (const node of nodes)
      if (!admin || node.userId === currentUserId)
        ids.add(node.landingServerId);

    return regionLayerOn([...ids].map(regionOfServer));
  }, [mineServers, nodes, admin, currentUserId, serverById]);
  const mineTree = (() => {
    const withNodes = mineOnly
      ? groupNodesByServer(visibleNodes, servers, problemsOf)
      : [];
    const used = new Set(withNodes.map((group) => group.serverId));
    const empty =
      !mineOnly || query
        ? []
        : mineServers
            .filter((server) => !used.has(server.id))
            .map(emptyGroup)
            .sort(byRegionName);
    const regions: TreeRegion[] = mineRegionMode
      ? groupServersIntoRegions(withNodes, empty)
      : [];

    return { withNodes, empty, regions };
  })();
  // Admin 全部用户: 用户 → 服务器 → 节点 (+ the user's 外部节点); servers
  // nobody has a node on (incl. chain-only exits) as one-line rows below.
  const allTree = (() => {
    if (mineOnly) return { users: [] as TreeUser[], bare: [] };
    const users = groupTreeByUser(
      visibleNodes,
      servers,
      visibleExternals,
      currentUserId,
      problemsOf,
    );
    const used = new Set(nodes.map((node) => node.landingServerId));
    const bare = query
      ? []
      : servers
          .filter((server) => !used.has(server.id))
          .map(emptyGroup)
          .sort(byRegionName);

    return { users, bare };
  })();
  // A search opens every matching group (taps still close one).
  const [searchClosed, setSearchClosed] = useState<Set<string>>(new Set());

  useEffect(() => setSearchClosed(new Set()), [query]);
  const isOpen = (level: "top" | "mid", key: string) =>
    query
      ? !searchClosed.has(key)
      : (level === "top" ? topOpen : midOpen).isOpen(key);
  const toggleOpen = (level: "top" | "mid", key: string) => {
    if (query) {
      setSearchClosed((prev) => {
        const next = new Set(prev);

        if (next.has(key)) next.delete(key);
        else next.add(key);

        return next;
      });

      return;
    }
    (level === "top" ? topOpen : midOpen).toggle(key);
  };

  // --------------------------------------------------------------- focus
  const [glowKey, setGlowKey] = useState("");
  const glowTimer = useRef(0);
  const glow = useCallback((key: string, ms = GLOW_MS) => {
    window.clearTimeout(glowTimer.current);
    setGlowKey(key);
    glowTimer.current = window.setTimeout(() => setGlowKey(""), ms);
  }, []);
  const endGlow = useCallback(() => {
    window.clearTimeout(glowTimer.current);
    setGlowKey("");
  }, []);

  useEffect(() => () => window.clearTimeout(glowTimer.current), []);
  // The glow ends after its time or at the next click / tap anywhere.
  useEffect(() => {
    if (!glowKey) return;
    const end = () => endGlow();
    const arm = window.setTimeout(
      () => document.addEventListener("pointerdown", end, { once: true }),
      300,
    );

    return () => {
      window.clearTimeout(arm);
      document.removeEventListener("pointerdown", end);
    };
  }, [glowKey, endGlow]);
  // The open path to a target: [top key, mid key?] in the given scope.
  const pathOfServer = (serverId: number, mine: boolean): string[] => {
    if (!mine) return [];
    const key = `server:${serverId}`;

    return mineRegionMode
      ? [regionKeyOf(regionOfServer(serverId)), key]
      : [key];
  };
  const pathOfNode = (
    node: Pick<LandingNode, "userId" | "landingServerId">,
    mine: boolean,
  ) =>
    mine
      ? pathOfServer(node.landingServerId, true)
      : [
          userKeyOf(node.userId),
          userServerKey(node.userId, node.landingServerId),
        ];
  const pathOfExternal = (userId: number, mine: boolean) =>
    mine ? [EXTERNAL_GROUP_KEY] : [userKeyOf(userId), userExternalKey(userId)];
  // Opens the target's groups, then (after render) scrolls it to the middle.
  const reveal = useCallback(
    (path: string[], selector: string, key: string, ms = GLOW_MS) => {
      if (path[0]) openTop([path[0]]);
      if (path[1]) openMid([path[1]]);
      glow(key, ms);
      let tries = 0;
      const tick = () => {
        const element = document.querySelector(selector);

        if (element) {
          element.scrollIntoView({ behavior: "smooth", block: "center" });

          return;
        }
        if (++tries < 20) window.setTimeout(tick, 60);
      };

      window.setTimeout(tick, 60);
    },
    [openTop, openMid, glow],
  );
  const locateNode = (nodeId: number, ms = 2400) => {
    const node = nodes.find((item) => item.id === nodeId);

    if (!node) return;
    const mine = admin
      ? scope === "mine" && node.userId === currentUserId
      : true;

    if (admin && !mine) setScope("all");
    setSearch("");
    reveal(
      pathOfNode(node, mine),
      `[data-landing-node-row="${node.id}"]`,
      `node:${node.id}`,
      ms,
    );
  };
  const locateExternal = (extId: number, ms = 2400) => {
    const ext = externalsById.get(extId);
    const mine = admin
      ? scope === "mine" && (!ext || ext.userId === currentUserId)
      : true;

    if (admin && !mine) setScope("all");
    setSearch("");
    reveal(
      pathOfExternal(ext?.userId ?? currentUserId, mine),
      `[data-mytree-external="ext:${extId}"]`,
      `ext:${extId}`,
      ms,
    );
  };
  const focusParam = params.get("focus");

  useEffect(() => {
    const target = parseFocus(focusParam);

    if (!target || !loaded) return;
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);

        next.delete("focus");

        return next;
      },
      { replace: true },
    );
    setFocusNote("");
    if (target.kind === "node") {
      locateNode(target.id, GLOW_MS);

      return;
    }
    if (target.kind === "external") {
      locateExternal(target.id, GLOW_MS);

      return;
    }
    if (target.kind === "server") {
      const server = serverById.get(target.id);

      if (!server) return;
      // Chain-only exits are listed in 全部用户 only.
      const mine = !admin || !server.chainOnly;

      if (admin) setScope(mine ? "mine" : "all");
      setSearch("");
      reveal(
        pathOfServer(server.id, mine),
        `[data-landing-server-group="server:${server.id}"]`,
        `server:${server.id}`,
      );

      return;
    }
    const forward = forwards.find((item) => item.id === target.id);
    const key = `forward:${target.id}`;

    if (!forward) {
      setFocusNote("没有找到这条转发，可能已被删除。");

      return;
    }
    const mine = !admin || forward.userId === currentUserId;

    if (admin) setScope(mine ? "mine" : "all");
    setSearch("");
    if (forward.landingNodeId && !forward.chain) {
      const node = nodes.find((item) => item.id === forward.landingNodeId);

      if (!node) {
        setFocusNote("这条转发的落地节点不在列表里。");

        return;
      }
      // The node's owner decides the branch (an admin's forward to another
      // user's node shows under that user in 全部用户).
      const nodeMine = mine && (!admin || node.userId === currentUserId);

      if (admin && !nodeMine) setScope("all");
      reveal(pathOfNode(node, nodeMine), `[data-mytree-kid="${key}"]`, key);

      return;
    }
    if (forward.chain || forward.externalNode) {
      reveal(
        pathOfExternal(forward.userId ?? currentUserId, mine),
        `[data-mytree-kid="${key}"]`,
        key,
      );

      return;
    }
    setFocusNote(
      "这条转发是手动填写的目标，没有节点链接，请在转发页「复制地址」。",
    );
  }, [focusParam, loaded]);
  // 设置 from the 服务器 page (?server=id): open its settings + group.
  useEffect(() => {
    const serverId = Number(params.get("server"));

    if (!admin || !serverId || !servers.length) return;
    const server = servers.find((item) => item.id === serverId);

    if (server) {
      setSettings(server);
      setScope(server.chainOnly ? "all" : "mine");
      const path = pathOfServer(server.id, !server.chainOnly);

      if (path[0]) openTop([path[0]]);
      if (path[1]) openMid([path[1]]);
      setParams({}, { replace: true });
    }
  }, [admin, servers, params, setParams, openTop, openMid, mineRegionMode]);
  // A server whose group must open once the reloaded list arrives (设置 saved).
  const revealServer = useRef(0);

  useEffect(() => {
    const id = revealServer.current;

    if (!id || !servers.some((item) => item.id === id)) return;
    revealServer.current = 0;
    if (!mineOnly) return;
    const path = pathOfServer(id, true);

    if (path[0]) openTop([path[0]]);
    if (path[1]) openMid([path[1]]);
  }, [servers, openTop, openMid]);

  // Plan 146/169: hint on 「添加转发」 of the user's newest own active node until clicked once.
  const hintNode = nodes.reduce<LandingNode | null>(
    (newest, node) =>
      node.userId === currentUserId &&
      !node.deletePending &&
      (!newest || node.id > newest.id)
        ? node
        : newest,
    null,
  );
  const useNodeHint = useOnboardingHint("useNode", {
    enabled: hintNode?.status === "active",
  });
  const [openRow, setOpenRow] = useState(0);
  const nodeServer = (node: LandingNode) =>
    servers.find((server) => server.id === node.landingServerId);
  // Plan 333: the node's actions a little tighter (same functions).
  const BTN = h5 ? "" : "h-7 px-2.5 text-xs";
  const actions = (node: LandingNode) => (
    <div className="flex flex-wrap gap-1.5" data-node-actions="">
      <Button
        className={BTN}
        color="success"
        size="sm"
        title="这个节点自己的链接（不经转发）；经转发的链接在下面各条转发里"
        variant="flat"
        onPress={() => setLinksFor(node)}
      >
        直连链接 / 二维码
      </Button>
      {h5 && !node.deletePending && (
        <Button
          className={BTN}
          color="primary"
          data-node-rename=""
          size="sm"
          startContent={<Pencil size={14} />}
          variant="flat"
          onPress={() => startRename(node)}
        >
          改名
        </Button>
      )}
      {admin && !node.deletePending && (
        <Button
          className={BTN}
          color="primary"
          size="sm"
          variant="flat"
          onPress={() => setDetails(node)}
        >
          节点详情
        </Button>
      )}
      {!node.deletePending && (
        <Button
          className={BTN}
          color="warning"
          size="sm"
          variant="flat"
          onPress={() => setRulesFor(node)}
        >
          {node.routeRuleCount
            ? `设置路由（${node.routeRuleCount}）`
            : "设置路由"}
        </Button>
      )}
      {/* Plan 177: 链式代理; muted (but tappable, shows the reason) where the
          server cannot carry it and the node is not chained. */}
      {!node.deletePending && node.chainSupport && (
        <Button
          data-chain-button
          className={BTN}
          color={
            node.chainSupport.supported || node.chain ? "primary" : "default"
          }
          size="sm"
          variant="flat"
          onPress={() => setChainFor(node)}
        >
          链式代理
        </Button>
      )}
      <Button
        ref={node.id === hintNode?.id ? useNodeHint.ref : undefined}
        className={`relative ${BTN}`}
        color="secondary"
        isDisabled={node.status !== "active"}
        size="sm"
        variant="flat"
        onPress={() => {
          useNodeHint.complete();
          navigate(
            `/forward?landingNodeId=${node.id}&landingUserId=${node.userId}`,
          );
        }}
      >
        添加转发
        {node.id === hintNode?.id && (
          <OnboardingRing active={useNodeHint.active} />
        )}
      </Button>
      <Button
        className={BTN}
        color="danger"
        size="sm"
        variant="flat"
        onPress={() => {
          setDeleteError("");
          setDeleting(node);
        }}
      >
        删除
      </Button>
    </div>
  );
  // Sync errors / pending reason lines (unchanged wording).
  const nodeNotes = (node: LandingNode) => (
    <>
      {node.syncError && (
        <span className="w-full text-xs text-danger">{node.syncError}</span>
      )}
      {node.status === "pending" && node.pendingReason && (
        <span className="w-full text-xs text-warning">
          {node.pendingReason}
        </span>
      )}
      {node.sharedSyncError && (
        <span className="w-full text-xs text-warning">
          同步异常 · {node.sharedSyncError}
        </span>
      )}
    </>
  );
  const status = (node: LandingNode) => (
    <div className="flex flex-wrap gap-1">
      <NodeStatusPill node={node} />
      {(node.forwardCount || 0) > 0 && (
        <Pill tone="purple">转发 {node.forwardCount}</Pill>
      )}
      {node.deletePending && <Pill tone="amber">删除中</Pill>}
      {nodeNotes(node)}
      <ScanBlockNote
        compact
        admin={admin}
        node={node}
        onUnblocked={() => void load()}
      />
    </div>
  );
  const usage = (node: LandingNode) =>
    `${landingGB(node.billedIn + node.billedOut)} / ${node.trafficLimitBytes ? landingGB(node.trafficLimitBytes) : "不限"} GB`;
  const nodeConn = (node: LandingNode) => (
    <>
      <span
        className={`inline-flex items-center gap-1 ${connTone(node, admin) === "red" ? "font-semibold text-danger" : connTone(node, admin) === "amber" ? "text-warning" : ""}`}
        title={nodeConnTitle(node, admin)}
      >
        <Plug
          aria-hidden
          className="h-3.5 w-3.5 shrink-0 text-purple-600 dark:text-purple-300"
        />
        {nodeConnText(node, admin)}
      </span>
      {admin && (
        <NodeTotalPending
          node={node}
          shared={nodeServer(node)?.source === "shared"}
        />
      )}
    </>
  );

  // Plan 333: node card = one header line (name · protocol · 端口 · status),
  // one chip line (剩余 / 连接 / 转发 / 出站 only when it differs from the
  // server's / 链式代理), a slim usage bar with its numbers; actions right.
  const egressDiffers = (node: LandingNode) =>
    (node.egressLabel || "直连") !== (nodeServer(node)?.egressLabel || "直连");
  const renderNodeCard = (node: LandingNode) => {
    const limit = node.trafficLimitBytes;
    const protocolTitle = node.protocolOpts
      ? `${landingProtocolLabel(node.protocol)} · ${landingProtocolSummary(node.protocol, node.protocolOpts)}`
      : landingProtocolLabel(node.protocol);

    return (
      <Card
        data-landing-node-card
        className={`flvx-mytree-node${glowKey === `node:${node.id}` ? " flvx-mytree-glow" : ""}`}
        data-landing-node-row={node.id}
      >
        <CardBody className="gap-1.5 px-3.5 py-2.5">
          <div className="flex min-w-0 items-center gap-2">
            <h3
              className="min-w-0 truncate text-[15px] font-bold leading-6"
              title={node.name}
            >
              {node.name}
            </h3>
            {!node.deletePending && (
              <button
                aria-label={`改名：${node.name}`}
                className="inline-flex h-6 shrink-0 items-center gap-0.5 rounded-full bg-primary-100/70 px-1.5 text-xs font-medium text-primary-700 hover:bg-primary-200/70 dark:bg-primary-900/30 dark:text-primary-300"
                data-node-rename=""
                title="改名"
                type="button"
                onClick={() => startRename(node)}
              >
                <Pencil aria-hidden className="h-3 w-3" />
                改名
              </button>
            )}
            <Pill title={protocolTitle} tone="pink">
              {landingProtocolLabel(node.protocol)}
            </Pill>
            {admin && (
              <span className="shrink-0 text-xs tabular-nums text-default-500">
                端口 {node.port}
              </span>
            )}
            <span className="ml-auto flex shrink-0 items-center gap-1.5">
              {node.deletePending && <Pill tone="amber">删除中</Pill>}
              <NodeStatusText node={node} />
            </span>
          </div>
          {isMieruUdp(node.protocol, node.protocolOpts?.transport) && (
            <p className="text-xs text-warning-600 dark:text-warning-400">
              {MIERU_UDP_HINT}
            </p>
          )}
          <ScanBlockNote
            admin={admin}
            node={node}
            onUnblocked={() => void load()}
          />
          {(node.syncError ||
            node.sharedSyncError ||
            node.chain?.state === "error" ||
            (node.status === "pending" && node.pendingReason)) && (
            <div className="flex flex-wrap gap-1">
              {nodeNotes(node)}
              <ChainNote node={node} />
            </div>
          )}
          <div className="flex flex-col gap-2 md:flex-row md:items-end md:justify-between md:gap-4">
            <div className="min-w-0 space-y-1.5 md:flex-1">
              <div
                data-landing-node-chips
                className="flex flex-wrap items-center gap-1"
              >
                <ExpiryPill node={node} now={now} />
                <ConnPill
                  admin={admin}
                  node={node}
                  shared={nodeServer(node)?.source === "shared"}
                />
                {(node.forwardCount || 0) > 0 && (
                  <Pill tone="purple">转发 {node.forwardCount}</Pill>
                )}
                {node.chain ? (
                  <ChainPill node={node} />
                ) : (
                  egressDiffers(node) && (
                    <Pill
                      title={`出站：${node.egressLabel || "直连"}（服务器默认：${nodeServer(node)?.egressLabel || "直连"}）`}
                      tone="teal"
                    >
                      出站：{node.egressLabel || "直连"}
                    </Pill>
                  )
                )}
              </div>
              <div
                className="flex max-w-[26rem] items-center gap-2"
                data-node-usage=""
              >
                {limit ? (
                  <div className="min-w-0 flex-1">
                    <UsageBar slim node={node} />
                  </div>
                ) : null}
                <span
                  className="shrink-0 whitespace-nowrap text-xs tabular-nums text-default-600"
                  title="已用 / 上限"
                >
                  {limit
                    ? usage(node)
                    : `已用 ${landingGB(node.billedIn + node.billedOut)} GB · 不限流量`}
                </span>
              </div>
              {node.expiredAt && (
                <p className="text-xs text-warning">
                  宽限期结束：
                  {landingDate(node.expiredAt + GRACE_MS)}
                  ；期内续期可恢复原链接。
                </p>
              )}
            </div>
            <div className="md:flex md:max-w-[60%] md:shrink-0 md:justify-end [&>div]:md:justify-end">
              {actions(node)}
            </div>
          </div>
        </CardBody>
      </Card>
    );
  };
  const nodeDetail = (label: string, value: ReactNode) => (
    <>
      <dt className="pt-0.5 text-xs text-default-500">{label}</dt>
      <dd className="min-w-0 break-words text-sm">{value}</dd>
    </>
  );
  // Phones / H5: name + protocol + ＋/− row (memory h5-expand-row), details
  // and actions on expand; the children always show under the row.
  const renderNodeRow = (node: LandingNode) => {
    const open = openRow === node.id;
    const toggle = () => setOpenRow(open ? 0 : node.id);

    return (
      <div
        className={`rounded-lg border border-divider bg-content1${glowKey === `node:${node.id}` ? " flvx-mytree-glow" : ""}`}
        data-landing-node-row={node.id}
        data-open={open ? "true" : "false"}
      >
        <div
          aria-expanded={open}
          className="flex min-h-[50px] cursor-pointer select-none items-center gap-2 pl-3 pr-2"
          role="button"
          tabIndex={0}
          onClick={toggle}
          onKeyDown={(event) => {
            if (event.key === "Enter" || event.key === " ") {
              event.preventDefault();
              toggle();
            }
          }}
        >
          <NodeStatusDot node={node} />
          <span
            className="min-w-0 flex-1 truncate text-sm font-medium"
            title={node.name}
          >
            {node.name}
          </span>
          <Pill title={landingProtocolLabel(node.protocol)} tone="pink">
            {landingProtocolShortLabel(node.protocol)}
          </Pill>
          <span
            aria-label={open ? "收起详情" : "展开详情"}
            className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-full ${open ? "bg-slate-500/15 text-slate-600 dark:bg-slate-400/20 dark:text-slate-300" : "bg-teal-500/15 text-teal-700 dark:bg-teal-400/15 dark:text-teal-300"}`}
            data-landing-node-toggle={open ? "minus" : "plus"}
            role="img"
          >
            {open ? <Minus size={16} /> : <Plus size={16} />}
          </span>
        </div>
        {open && (
          <div
            className="space-y-3 border-t border-divider px-3 pb-3 pt-2.5"
            data-landing-node-details=""
          >
            <dl className="grid grid-cols-[4.5rem_minmax(0,1fr)] gap-x-2 gap-y-2">
              {admin &&
                nodeDetail(
                  "端口",
                  <span className="tabular-nums">{node.port}</span>,
                )}
              {nodeDetail(
                "协议",
                <>
                  {/* Plan 333: a pill like every other row's value. */}
                  <Pill title={landingProtocolLabel(node.protocol)} tone="pink">
                    {landingProtocolLabel(node.protocol)}
                  </Pill>
                  {node.protocolOpts && (
                    <div className="mt-1 text-xs text-default-500">
                      {landingProtocolSummary(node.protocol, node.protocolOpts)}
                    </div>
                  )}
                  {isMieruUdp(node.protocol, node.protocolOpts?.transport) && (
                    <div className="mt-1 text-xs text-warning-600 dark:text-warning-400">
                      {MIERU_UDP_HINT}
                    </div>
                  )}
                </>,
              )}
              {node.chain
                ? nodeDetail(
                    "出站",
                    <div className="flex flex-wrap gap-1">
                      <ChainPill node={node} />
                      <ChainNote node={node} />
                    </div>,
                  )
                : nodeDetail(
                    "出站",
                    <Pill
                      title={`出站：${node.egressLabel || "直连"}`}
                      tone="teal"
                    >
                      {node.egressLabel || "直连"}
                    </Pill>,
                  )}
              {nodeDetail("状态", status(node))}
              {nodeDetail(
                "已用 / 上限",
                <>
                  <span className="tabular-nums">{usage(node)}</span>
                  <UsageBar node={node} />
                </>,
              )}
              {nodeDetail("连接", nodeConn(node))}
              {nodeDetail(
                "到期",
                <>
                  <ExpiryPill node={node} now={now} />
                  {node.expiredAt && (
                    <p className="mt-1 text-xs text-warning">
                      宽限期结束：
                      {landingDate(node.expiredAt + GRACE_MS)}
                      ；期内续期可恢复原链接。
                    </p>
                  )}
                </>,
              )}
            </dl>
            {actions(node)}
          </div>
        )}
      </div>
    );
  };
  const kidsOf = (
    key: string,
    kids: TreeKid[],
    tone: "forward" | "external",
  ) => (
    <TreeKids
      key={key}
      compact={h5}
      forceOpen={
        Boolean(glowKey) &&
        kids.findIndex((kid) => kid.key === glowKey) >= KID_LIMIT
      }
      glowKey={glowKey}
      kids={kids}
      tone={tone}
      onGlowEnd={() => {
        if (glowKey.startsWith("forward:")) endGlow();
      }}
      onLocateExit={tone === "forward" ? (id) => locateExternal(id) : undefined}
    />
  );
  // One node = its card (desktop) / row (phone) + the child rows below it.
  const renderNodeItem = (node: LandingNode) => (
    <div className="min-w-0" data-mytree-node={node.id}>
      {h5 ? renderNodeRow(node) : renderNodeCard(node)}
      {kidsOf(`kids-${node.id}`, kidsByNode.get(node.id) || [], "forward")}
    </div>
  );

  // ---------------------------------------------------------- group header
  const stop = (event: { stopPropagation: () => void }) =>
    event.stopPropagation();
  // Taps on the chip line's 「+N」 menu (also inside the menu portal, which
  // bubbles through React) must not toggle the group.
  const stopButtons = (event: MouseEvent<HTMLElement>) => {
    const target = event.target as HTMLElement;

    if (!event.currentTarget.contains(target) || target.closest("button"))
      event.stopPropagation();
  };
  // 「＋ 创建节点」: always a labelled tinted button (also on phones —
  // addendum 3: the icon-only ＋ was easy to miss). Blocked (已达上限 / 停用 …)
  // = muted, and a tap / hover says why instead of opening the dialog.
  const createButton = (server: LandingServer, card = false) => {
    if (server.chainOnly) return null;
    const blocked = createBlockReason(server, admin);

    return (
      <Button
        aria-disabled={blocked ? true : undefined}
        aria-label="创建节点"
        className={`${card ? "min-w-0 flex-1" : "h-7 shrink-0 px-2.5 text-xs"}${blocked ? " cursor-not-allowed opacity-50" : ""}`}
        color="success"
        data-create-blocked={blocked ? "" : undefined}
        data-create-node=""
        size="sm"
        startContent={<Plus size={card ? 16 : 15} />}
        title={blocked || "在这台服务器上创建节点"}
        variant={card ? "solid" : "flat"}
        onPress={() => {
          if (blocked) toast(blocked, { icon: "ℹ️" });
          else setCreating(server);
        }}
      >
        创建节点
      </Button>
    );
  };
  const serverButtons = (
    server: LandingServer | undefined,
    { create = true }: { create?: boolean } = {},
  ) => {
    if (!server) return null;
    const attention = attentionById.get(server.id) ?? null;

    return (
      <div
        className="flex shrink-0 items-center gap-1.5"
        data-server-actions=""
        role="presentation"
        onClick={stop}
        onKeyDown={stop}
      >
        {create && createButton(server)}
        {admin && (
          <ServerSettingsButton
            attention={attention}
            compact={h5}
            onPress={() => setSettings(server)}
          />
        )}
        {admin && server.source === "shared" && !h5 && (
          <SharedDetailsButton
            server={server}
            onPress={() => setSharedDetails(server)}
          />
        )}
        <ServerInfoButton admin={admin} server={server} />
      </div>
    );
  };
  // Server name + ⚠ (+ flag) in the fork.179 card typography.
  const serverName = (
    group: NodeServerGroup,
    server: LandingServer | undefined,
  ) => {
    const flag = regionFlag(group.region);
    const attention = server ? (attentionById.get(server.id) ?? null) : null;

    return (
      <div className="flex min-w-0 items-center gap-1.5">
        {flag && (
          <span
            aria-hidden
            className="shrink-0 text-base leading-none"
            title={regionName(group.region)}
          >
            {flag}
          </span>
        )}
        <h2
          className="min-w-0 truncate text-sm font-bold text-foreground"
          title={group.name}
        >
          {group.name}
        </h2>
        {attention && server && (
          <span
            className="flex shrink-0"
            role="presentation"
            onClick={stop}
            onKeyDown={stop}
          >
            <AttentionNameMarker
              attention={attention}
              onOpen={() => setSettings(server)}
            />
          </span>
        )}
      </div>
    );
  };
  const chipLineOf = (items: ReturnType<typeof serverRowChips>) =>
    items.length > 0 ? (
      <div className="min-w-0 flex-1" role="presentation" onClick={stopButtons}>
        <ChipLine items={items} />
      </div>
    ) : null;
  // Plan 333: the header of a server that has nodes — the fork.179 card
  // header look (bold name, status pill) + only informative chips +
  // 「N 个节点 · X GB」 + 「＋ 创建节点」 / 设置 / ⓘ.
  const renderServerLine = (
    group: NodeServerGroup,
    server: LandingServer | undefined,
    collapsed: boolean,
  ) => {
    const chips = server
      ? serverRowChips(server, admin, group.problems, now)
      : [];
    const meta = `${group.nodes.length} 个节点 · ${landingGB(group.used)} GB`;
    const metaText = (
      <span className="shrink-0 whitespace-nowrap text-xs tabular-nums text-default-500">
        {meta}
      </span>
    );
    const status = server ? <ServerStatusPill server={server} /> : null;

    if (h5)
      return (
        <div className="flex min-w-0 flex-1 items-start gap-1.5">
          <TreeGroupChevron collapsed={collapsed} />
          <div className="min-w-0 flex-1 space-y-1.5">
            <div className="flex min-h-7 min-w-0 items-center gap-1.5">
              <div className="min-w-0 flex-1">{serverName(group, server)}</div>
              {status}
              {serverButtons(server, { create: false })}
            </div>
            {chips.length > 0 && chipLineOf(chips)}
            <div
              className="flex min-w-0 items-center justify-between gap-2"
              role="presentation"
              onClick={stop}
              onKeyDown={stop}
            >
              {metaText}
              {server && createButton(server)}
            </div>
          </div>
        </div>
      );

    return (
      <div className="flex min-w-0 flex-1 items-center gap-2.5">
        <TreeGroupChevron collapsed={collapsed} />
        <div className="min-w-0 shrink">{serverName(group, server)}</div>
        {status}
        {chipLineOf(chips) || <span className="flex-1" />}
        {metaText}
        {serverButtons(server)}
      </div>
    );
  };
  const renderServerGroup = (group: NodeServerGroup, level: "top" | "mid") => {
    const server = serverById.get(group.serverId);
    const collapsed = !isOpen(level, group.key);
    const toggle = () => toggleOpen(level, group.key);

    return (
      <div
        key={group.key}
        className={`${treeGroupWrapperClass(collapsed)} flvx-landing-user-group flvx-mytree-server${glowKey === group.key || glowKey === `server:${group.serverId}` ? " flvx-mytree-glow" : ""}`}
        data-group-key={group.key}
        data-landing-server-group={group.key}
        data-mytree-server={group.serverId}
        {...(server && attentionById.get(server.id)
          ? { "data-attention-card": String(server.id) }
          : {})}
      >
        <TreeGroupHeader
          className={`${treeGroupHeaderClass(collapsed)} flvx-mytree-server-head`}
          collapsed={collapsed}
          onToggle={toggle}
        >
          {renderServerLine(group, server, collapsed)}
        </TreeGroupHeader>
        {!collapsed && (
          <LandingCardTree
            cols="one"
            gridClassName="grid gap-3"
            items={group.nodes.map((node) => ({
              key: node.id,
              node: renderNodeItem(node),
            }))}
          />
        )}
        {!collapsed && <TreeGroupFooter name={group.name} onToggle={toggle} />}
      </div>
    );
  };
  // Plan 333 addendum 3: a server you can create on but have no node on yet
  // = the fork.179 card again — header (flag + bold name, status pill), one
  // chip line, a small fact grid (≤ 4) and the obvious 「创建节点」 button.
  const renderServerCard = (group: NodeServerGroup) => {
    const server = serverById.get(group.serverId);

    if (!server) return null;
    const chips = serverRowChips(server, admin, group.problems, now, {
      facts: true,
    });
    const facts = serverCardFacts(server, admin);

    return (
      <Card
        key={group.key}
        className={`flex h-full min-w-0 flex-col${glowKey === `server:${group.serverId}` ? " flvx-mytree-glow" : ""}`}
        data-landing-server-card={server.source}
        data-landing-server-group={group.key}
        data-mytree-empty-server={group.serverId}
        {...(attentionById.get(server.id)
          ? { "data-attention-card": String(server.id) }
          : {})}
      >
        <CardHeader className="flex flex-row items-center justify-between gap-2 pb-1.5 md:pb-1.5 md:pt-[18px]">
          {serverName(group, server)}
          <span className="flex shrink-0 items-center gap-1.5">
            <ServerStatusPill server={server} />
            <span role="presentation" onClick={stop} onKeyDown={stop}>
              <ServerInfoButton admin={admin} server={server} />
            </span>
          </span>
        </CardHeader>
        <CardBody className="flex flex-1 flex-col gap-3 pb-3.5 md:pb-3.5">
          {chips.length > 0 && <ChipLine items={chips} />}
          {facts.length > 0 && (
            <dl className="grid grid-cols-2 gap-x-3 gap-y-2">
              {facts.map((fact) => (
                <div key={fact.label} className="min-w-0">
                  <dt className="text-xs text-default-500">{fact.label}</dt>
                  <dd
                    className={`mt-0.5 truncate text-sm${fact.tone === "warn" ? " text-warning" : fact.tone === "danger" ? " text-danger" : ""}`}
                    title={fact.value}
                  >
                    {fact.value}
                  </dd>
                </div>
              ))}
            </dl>
          )}
          <div className="mt-auto flex flex-nowrap gap-2 pt-1">
            {createButton(server, true)}
            {admin && (
              <ServerSettingsButton
                attention={attentionById.get(server.id) ?? null}
                onPress={() => setSettings(server)}
              />
            )}
            {admin && server.source === "shared" && (
              <SharedDetailsButton
                server={server}
                onPress={() => setSharedDetails(server)}
              />
            )}
          </div>
        </CardBody>
      </Card>
    );
  };
  // The empty servers' card grid (two columns from md, like fork.179).
  const serverCardGrid = (empty: NodeServerGroup[]) => (
    <div
      className="grid auto-rows-fr gap-4 md:grid-cols-2"
      data-mytree-cards=""
    >
      {empty.map((group) => renderServerCard(group))}
    </div>
  );
  const divider = (text: string) => (
    <div
      className="flvx-mytree-divider flex items-center gap-2 py-0.5 text-xs text-default-500"
      data-mytree-divider=""
    >
      <span className="h-px flex-1 bg-divider" />
      <span className="shrink-0">{text}</span>
      <span className="h-px flex-1 bg-divider" />
    </div>
  );
  // Servers of one list: with nodes, then the quiet divider and the cards.
  const serverItems = (
    withNodes: NodeServerGroup[],
    empty: NodeServerGroup[],
    level: "top" | "mid",
    emptyText = "以下服务器还没有节点",
  ) => [
    ...withNodes.map((group) => ({
      key: group.key,
      node: renderServerGroup(group, level),
    })),
    // The divider only separates: no servers with nodes above → no divider.
    ...(empty.length && withNodes.length
      ? [
          {
            key: `divider:${emptyText}`,
            node: divider(emptyText),
            className: "flvx-landing-tree-divider",
          },
        ]
      : []),
    ...(empty.length
      ? [
          {
            key: `cards:${emptyText}`,
            node: serverCardGrid(empty),
            className: "flvx-landing-tree-leaf-cards",
          },
        ]
      : []),
  ];
  // Plan 333 addendum 3: 地区 (and 全部用户 用户) = the fork.179 region group
  // look — slim header tinted in the section colour with the accent edge,
  // sticky when open, the line from the chevron, 「收起 · 名称」 footer.
  const renderSection = ({
    sectionKey,
    tone,
    collapsed,
    onToggle,
    icon,
    title,
    marks,
    meta,
    metaPhone,
    footerName,
    items,
    data,
  }: {
    sectionKey: string;
    tone: string;
    collapsed: boolean;
    onToggle: () => void;
    icon: ReactNode;
    title: ReactNode;
    marks?: ReactNode;
    meta: ReactNode;
    metaPhone?: ReactNode;
    footerName: string;
    items: { key: string | number; node: ReactNode; className?: string }[];
    data: Record<string, string>;
  }) => (
    <section
      key={sectionKey}
      className={`flvx-landing-region flvx-mytree-section${collapsed ? "" : " flvx-mytree-section-open"}${glowKey === sectionKey ? " flvx-mytree-glow" : ""}`}
      data-group-key={sectionKey}
      data-region-tone={tone}
      {...data}
    >
      <TreeGroupHeader
        className={`flvx-landing-region-head${collapsed ? "" : " flvx-landing-region-head-open"} flex items-center gap-2 px-2 py-1.5 md:px-3`}
        collapsed={collapsed}
        onToggle={onToggle}
      >
        <TreeGroupChevron collapsed={collapsed} />
        {icon}
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 items-center gap-2">
            <span className="min-w-0 truncate text-sm font-semibold text-foreground">
              {title}
            </span>
            <span className="flvx-landing-region-count shrink-0 whitespace-nowrap text-xs font-medium">
              {meta}
            </span>
          </div>
          {h5 && metaPhone && (
            <div className="mt-0.5 flex min-w-0 flex-wrap items-center gap-1 text-xs text-default-500">
              {metaPhone}
            </div>
          )}
        </div>
        {marks && (
          <span
            className="flex shrink-0 items-center gap-1.5"
            data-region-summary=""
          >
            {marks}
          </span>
        )}
      </TreeGroupHeader>
      {!collapsed && (
        <LandingCardTree cols="rows" gridClassName="grid gap-3" items={items} />
      )}
      {!collapsed && (
        <TreeGroupFooter
          name={footerName}
          variant="region"
          onToggle={onToggle}
        />
      )}
    </section>
  );
  const renderRegion = (region: TreeRegion) => {
    const collapsed = !isOpen("top", region.key);
    const list = [...region.withNodes, ...region.empty]
      .map((group) => serverById.get(group.serverId))
      .filter((server): server is LandingServer => Boolean(server));
    const attention = list.filter((server) => attentionById.get(server.id));
    const level = attention.some(
      (server) => attentionById.get(server.id)?.level === "error",
    )
      ? "error"
      : "warn";
    const offline = list.filter(
      (server) => server.status === "active" && !server.online,
    );
    const flag = regionFlag(region.region);
    const count = `${list.length} 台${region.nodeCount ? ` · ${region.nodeCount} 个节点` : ""}`;
    // Problems only on the right (fork.179): ⚠ and 离线 N.

    return renderSection({
      sectionKey: region.key,
      tone: regionTone(region.region),
      collapsed,
      onToggle: () => toggleOpen("top", region.key),
      icon: flag ? (
        <span aria-hidden className="shrink-0 text-base leading-none">
          {flag}
        </span>
      ) : null,
      title: regionName(region.region),
      marks: (
        <>
          {attention.length > 0 && (
            <span
              className="inline-flex shrink-0 items-center"
              data-region-attention={level}
              title={`${attention.length} 台需要处理：${attention.map((server) => server.name).join("、")}`}
            >
              <AttentionIcon level={level} />
            </span>
          )}
          {offline.length > 0 && (
            <Pill
              title={`离线：${offline.map((server) => server.name).join("、")}`}
              tone="red"
            >
              离线 {offline.length}
            </Pill>
          )}
        </>
      ),
      meta: count,
      footerName: regionName(region.region),
      items: serverItems(region.withNodes, region.empty, "mid"),
      data: { "data-mytree-region": region.key },
    });
  };
  const userInitial = (name: string) => Array.from(name.trim() || "?")[0];
  const renderUser = (user: TreeUser) => {
    const collapsed = !isOpen("top", user.key);
    const me = user.userId === currentUserId;
    const red = NODE_PROBLEMS.filter(
      (problem) => problem.tone === "red" && user.problems.has(problem.key),
    );
    const parts = [
      ...(user.nodeCount ? [`${user.nodeCount} 个节点`] : []),
      ...(user.servers.length ? [`${user.servers.length} 台服务器`] : []),
      ...(user.externals.length ? [`${user.externals.length} 个外部节点`] : []),
    ];
    const used = user.nodeCount ? `已用 ${landingGB(user.used)} GB` : "";
    const problems =
      user.problems.size > 0 ? <NodeProblemPills group={user} /> : null;
    const items = [
      ...user.servers.map((group) => ({
        key: group.key,
        node: renderServerGroup(group, "mid"),
      })),
      ...(user.externals.length
        ? [
            {
              key: userExternalKey(user.userId),
              node: renderExternalGroup(
                user.externals,
                userExternalKey(user.userId),
                "mid",
                me,
              ),
            },
          ]
        : []),
    ];

    return renderSection({
      sectionKey: user.key,
      tone: me ? "lime" : user.admin ? "blue" : "violet",
      collapsed,
      onToggle: () => toggleOpen("top", user.key),
      icon: (
        <span
          aria-hidden
          className="flvx-mytree-avatar flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-xs font-bold"
        >
          {userInitial(user.name)}
        </span>
      ),
      title: user.name,
      // Right side = problems only (like the region header) + 管理员.
      marks: (
        <>
          {red.length > 0 && (
            <span
              className="inline-flex shrink-0 items-center"
              data-user-attention=""
              title={red
                .map(
                  (problem) =>
                    `${problem.label}：${(user.problems.get(problem.key) || []).map((node) => node.name).join("、")}`,
                )
                .join("\n")}
            >
              <AttentionIcon level="error" />
            </span>
          )}
          {!h5 && problems}
          {user.admin && (
            <Pill title="管理员账号" tone="cyan">
              管理员
            </Pill>
          )}
        </>
      ),
      meta: h5
        ? user.nodeCount
          ? `${user.nodeCount} 个节点`
          : ""
        : [...parts, ...(used ? [used] : [])].join(" · "),
      // Phones: 「M 台服务器 · 已用 X GB」 + problems under the name.
      metaPhone: (
        <>
          <span>
            {[
              ...(user.servers.length
                ? [`${user.servers.length} 台服务器`]
                : []),
              ...(used ? [used] : []),
            ].join(" · ") ||
              (user.externals.length
                ? `${user.externals.length} 个外部节点`
                : "")}
          </span>
          {problems}
        </>
      ),
      footerName: user.name,
      items,
      data: { "data-mytree-user": user.key },
    });
  };
  // 外部节点 (indigo): 只看我的 = the last top-level group; 全部用户 = the
  // last group under each user (「管理」 only on the signed-in account's own).
  const renderExternalGroup = (
    cards: TreeExternalCard[],
    key: string,
    level: "top" | "mid",
    manage: boolean,
  ) => {
    if (!cards.length) return null;
    const collapsed = !isOpen(level, key);
    const toggle = () => toggleOpen(level, key);
    const title = level === "top" ? "我的外部节点" : "外部节点";
    const kidCount = cards.reduce(
      (sum, card) => sum + (externalCards.kids.get(card.key)?.length || 0),
      0,
    );

    return (
      <div
        key={key}
        className={`${treeGroupWrapperClass(collapsed)} flvx-mytree-ext`}
        data-group-key={key}
        data-mytree-external-group={key}
      >
        <TreeGroupHeader
          className={`${treeGroupHeaderClass(collapsed)} flvx-mytree-server-head`}
          collapsed={collapsed}
          onToggle={toggle}
        >
          <div className="flex min-w-0 flex-1 items-center gap-2.5">
            <TreeGroupChevron collapsed={collapsed} />
            <Link2
              aria-hidden
              className="h-4 w-4 shrink-0 text-indigo-600 dark:text-indigo-300"
            />
            <span className="min-w-0 flex-1 truncate text-[15px] font-bold text-foreground">
              {title}
            </span>
            <span className="shrink-0 whitespace-nowrap text-xs text-default-500">
              {`${cards.length} 个${kidCount ? ` · ${kidCount} 条转发` : ""}`}
            </span>
            {manage && (
              <div
                className="flex shrink-0 items-center"
                role="presentation"
                onClick={stop}
                onKeyDown={stop}
              >
                <Button
                  className="h-7 px-2.5 text-xs"
                  color="secondary"
                  size="sm"
                  variant="flat"
                  onPress={() => setExternalsOpen(true)}
                >
                  管理
                </Button>
              </div>
            )}
          </div>
        </TreeGroupHeader>
        {!collapsed && (
          <LandingCardTree
            cols="one"
            gridClassName="grid gap-3"
            items={cards.map((card) => ({
              key: card.key,
              node: (
                <div className="min-w-0">
                  <ExternalNodeCard
                    card={card}
                    chainUsers={card.id ? chainUsersOf(card.id) : []}
                    compact={h5}
                    glow={glowKey === card.key}
                    onLocateNode={(id) => locateNode(id)}
                  />
                  {kidsOf(
                    `kids-${card.key}`,
                    externalCards.kids.get(card.key) || [],
                    "external",
                  )}
                </div>
              ),
            }))}
          />
        )}
        {!collapsed && <TreeGroupFooter name={title} onToggle={toggle} />}
      </div>
    );
  };

  const myNodeCount = admin
    ? nodes.filter((node) => node.userId === currentUserId).length
    : nodes.length;
  const myExternalCount = (tree?.externals || []).filter(
    (ext) => !admin || ext.userId === currentUserId,
  ).length;
  // Plan 333: the page header keeps one count line (no long sub-text).
  const countLine = mineOnly
    ? [
        `${mineServers.length} 台服务器`,
        `${myNodeCount} 个节点`,
        ...(myExternalCount ? [`${myExternalCount} 个外部节点`] : []),
      ].join(" · ")
    : [
        `${new Set(nodes.map((node) => node.userId)).size} 个用户的节点`,
        `${nodes.length} 个节点`,
        `${servers.length} 台服务器`,
      ].join(" · ");
  const mineEmpty =
    !mineTree.withNodes.length &&
    !mineTree.empty.length &&
    !visibleExternals.length;
  const noTree =
    !loading &&
    (mineOnly ? mineEmpty : !allTree.users.length && !allTree.bare.length);
  // Plan 272: 利群汇聚 rule links (kind leikwan) after the direct link.
  const directLinks = links.filter((link) => link.kind === "direct");
  const leikwanLinks = links.filter((link) => link.kind === "leikwan");
  const forwardLinkCount = links.filter(
    (link) => link.kind === "forward",
  ).length;

  return (
    <AnimatedPage className="px-3 py-8 lg:px-6">
      <div className="flvx-landing space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0">
            <h1 className="text-xl font-semibold">我的节点</h1>
            {loaded && (
              <p className="mt-1 text-sm text-default-500" data-mytree-count="">
                {countLine}
              </p>
            )}
          </div>
          <div
            className={`flex items-center gap-2 ${h5 && admin ? "w-full" : "shrink-0"}`}
            data-mytree-toolbar=""
          >
            {admin && (
              <div
                aria-label="显示范围"
                className="inline-flex h-8 items-center rounded-lg bg-default-100 p-0.5 dark:bg-default-50/20"
                data-mytree-scope={scope}
                role="radiogroup"
              >
                {(
                  [
                    ["mine", "只看我的"],
                    ["all", "全部用户"],
                  ] as const
                ).map(([key, label]) => (
                  <button
                    key={key}
                    aria-checked={scope === key}
                    className={`h-7 rounded-md px-3 text-xs transition-colors ${scope === key ? "bg-content1 font-semibold text-foreground shadow-sm" : "font-medium text-default-500 hover:text-foreground"}`}
                    role="radio"
                    type="button"
                    onClick={() => setScope(key)}
                  >
                    {label}
                  </button>
                ))}
              </div>
            )}
            {admin && (
              <input
                aria-label="搜索节点"
                className={`h-8 rounded-lg border border-divider bg-content1 px-2.5 text-sm outline-none placeholder:text-default-400 focus:border-primary ${h5 ? "w-0 min-w-0 flex-1" : "w-56"}`}
                data-mytree-search=""
                placeholder={
                  h5
                    ? "搜索用户 / 节点"
                    : "搜索用户 / 服务器 / 地区 / 节点 / 转发"
                }
                value={search}
                onChange={(event) => setSearch(event.target.value)}
              />
            )}
            <Button
              isIconOnly
              aria-label="刷新"
              isLoading={loading}
              size="sm"
              variant="flat"
              onPress={load}
            >
              <RefreshCw size={16} />
            </Button>
          </div>
        </div>
        {error && (
          <p className="rounded-lg bg-danger-50 p-2 text-sm text-danger">
            {error}
          </p>
        )}
        {focusNote && (
          <p
            className="flex items-center gap-2 rounded-lg bg-amber-500/15 px-3 py-2 text-sm text-amber-700 dark:bg-amber-400/15 dark:text-amber-300"
            data-mytree-focus-note=""
          >
            <span className="min-w-0 flex-1">{focusNote}</span>
            <Button
              className="h-7"
              color="danger"
              size="sm"
              variant="flat"
              onPress={() => setFocusNote("")}
            >
              关闭
            </Button>
          </p>
        )}
        <div
          className="space-y-3"
          data-mytree=""
          data-mytree-layout={
            !mineOnly ? "users" : mineRegionMode ? "regions" : "flat"
          }
        >
          {mineOnly &&
            mineRegionMode &&
            mineTree.regions.map((region) => renderRegion(region))}
          {mineOnly && !mineRegionMode && (
            <>
              {mineTree.withNodes.map((group) =>
                renderServerGroup(group, "top"),
              )}
              {mineTree.empty.length > 0 && mineTree.withNodes.length > 0 && (
                <div className="px-1 pt-1">
                  {divider("以下服务器还没有节点")}
                </div>
              )}
              {mineTree.empty.length > 0 && serverCardGrid(mineTree.empty)}
            </>
          )}
          {mineOnly &&
            renderExternalGroup(
              visibleExternals,
              EXTERNAL_GROUP_KEY,
              "top",
              true,
            )}
          {!mineOnly && allTree.users.map((user) => renderUser(user))}
          {!mineOnly && allTree.bare.length > 0 && (
            <>
              <div className="px-1 pt-1">
                {divider(`以下服务器没有用户节点 · ${allTree.bare.length} 台`)}
              </div>
              {serverCardGrid(allTree.bare)}
            </>
          )}
        </div>
        {noTree && (
          <Card>
            <CardBody className="py-12 text-center text-sm text-default-500">
              {query
                ? "没有符合搜索的节点。"
                : admin
                  ? "暂无落地服务器，请在「服务器」页选择「启用为落地」。节点程序需要支持落地功能。"
                  : "暂无获授权的落地服务器，请联系管理员授权。"}
            </CardBody>
          </Card>
        )}
        {loading && !loaded && (
          <div className="flex justify-center p-4">
            <Spinner />
          </div>
        )}
        <SharedDetailsDialog
          server={sharedDetails}
          onClose={() => setSharedDetails(null)}
        />
        {settings && (
          <ServerSettings
            key={settings.id}
            server={settings}
            onClose={() => setSettings(null)}
            onProbed={() => void load()}
            onSaved={() => {
              revealServer.current = settings.id;
              void load();
            }}
          />
        )}
        {details && (
          <NodeDetails
            key={details.id}
            node={details}
            server={servers.find((item) => item.id === details.landingServerId)}
            onClose={() => setDetails(null)}
            onSaved={() => void load()}
          />
        )}
        {chainFor && (
          <ChainProxyDialog
            key={chainFor.id}
            admin={admin}
            forwardCount={
              (kidsByNode.get(chainFor.id) || []).filter(
                (kid) => kid.kind === "forward",
              ).length
            }
            node={chainFor}
            onClose={() => setChainFor(null)}
            onSaved={() => void load()}
          />
        )}
        {externalsOpen && (
          <SubExternalsDialog
            isH5={h5}
            onChanged={() => void load()}
            onClose={() => setExternalsOpen(false)}
          />
        )}
        {rulesFor && (
          <NodeRulesDialog
            key={rulesFor.id}
            chainName={rulesFor.chain?.name}
            nodeId={rulesFor.id}
            onClose={() => {
              setRulesFor(null);
              if (rulesStale.current) {
                rulesStale.current = false;
                void load();
              }
            }}
            onSaved={() => void load()}
            onScanState={(state) => {
              const card = servers.find(
                (server) => server.id === rulesFor.landingServerId,
              );

              if (
                admin &&
                card?.scanGuard &&
                state &&
                state !== card.scanGuard.state
              )
                rulesStale.current = true;
            }}
          />
        )}
        {creating && (
          <CreateLandingNodeDialog
            initialServer={creating}
            servers={servers}
            onClose={() => setCreating(null)}
            onCreated={async (node) => {
              toast.success("节点已创建");
              await load();
              // Open its server group and flash the new card.
              if (node?.id)
                reveal(
                  pathOfNode(
                    {
                      userId: node.userId ?? currentUserId,
                      landingServerId: node.landingServerId,
                    },
                    mineOnly,
                  ),
                  `[data-landing-node-row="${node.id}"]`,
                  `node:${node.id}`,
                  1600,
                );
            }}
          />
        )}
        <Modal
          isOpen={Boolean(linksFor)}
          scrollBehavior="inside"
          size="lg"
          onClose={() => setLinksFor(null)}
        >
          <ModalContent className="flvx-landing">
            <ModalHeader>直连链接 · {linksFor?.name}</ModalHeader>
            <ModalBody className="space-y-4">
              {linksFor &&
                isMieruUdp(
                  linksFor.protocol,
                  linksFor.protocolOpts?.transport,
                ) && (
                  <p className="rounded-lg bg-warning-50 p-2 text-xs text-warning dark:bg-warning-500/10">
                    该节点客户端配置使用 UDP 传输：{MIERU_UDP_HINT}。
                  </p>
                )}
              {linksLoading && <Spinner />}
              {linkError && <p className="text-danger">{linkError}</p>}
              {[...directLinks, ...leikwanLinks].map((link, index) => (
                <LandingLinkCard
                  key={`${link.kind}-${index}`}
                  link={link}
                  qrOpen={qr === link.url}
                  onToggleQR={() => setQR(qr === link.url ? "" : link.url)}
                >
                  {linksFor?.protocol === "anytls" && link.url && (
                    <p className="text-xs text-default-500">
                      链接导入（v2rayN、NekoBox、Shadowrocket
                      等）需允许自签证书；下方 Clash / mihomo
                      配置已固定证书指纹，更安全。
                    </p>
                  )}
                  {linksFor?.protocol === "vless_enc" && link.url && (
                    <p className="text-xs text-default-500">
                      {VLESS_ENC_HINT}。链接已包含加密参数，Clash Meta 请用
                      mihomo 1.19.13 或更新版本。
                    </p>
                  )}
                  {linksFor?.protocol === "snell" && !link.url && (
                    <p className="text-xs text-default-500">
                      Snell 没有通用的分享链接，请使用下方
                      {link.surge ? " Surge 或 " : " "}Clash / mihomo 配置。
                    </p>
                  )}
                </LandingLinkCard>
              ))}
              {!linksLoading && !linkError && (
                <p data-links-summary className="text-xs text-default-500">
                  {forwardLinkCount > 0
                    ? `经转发的链接（${forwardLinkCount} 条）在「我的节点」里这个节点下面，每条转发右侧「复制链接」。`
                    : "用此节点添加转发后，转发会显示在这个节点下面，每条转发都有自己的「复制链接」。"}
                </p>
              )}
            </ModalBody>
            <ModalFooter>
              <Button
                color="danger"
                variant="flat"
                onPress={() => setLinksFor(null)}
              >
                关闭
              </Button>
            </ModalFooter>
          </ModalContent>
        </Modal>
        <Modal isOpen={Boolean(renaming)} onClose={() => setRenaming(null)}>
          <ModalContent className="flvx-landing">
            <ModalHeader>节点改名</ModalHeader>
            <ModalBody className="space-y-2">
              <input
                aria-label="节点名称"
                className="h-10 w-full rounded-lg border border-divider bg-content1 px-3 text-sm outline-none placeholder:text-default-400 focus:border-primary"
                data-node-rename-input=""
                maxLength={100}
                placeholder="起个你认得出的名字，如 台湾家宽-游戏"
                value={renameValue}
                onChange={(event) => {
                  setRenameValue(event.target.value);
                  setRenameError("");
                }}
                onKeyDown={(event) => {
                  if (event.key === "Enter")
                    document
                      .querySelector<HTMLButtonElement>(
                        "[data-node-rename-save]",
                      )
                      ?.click();
                }}
              />
              <p className="text-xs text-default-500">
                只改名字：端口、密钥和链接不变；直连链接、订阅里这个节点的名字跟着变。
              </p>
              {renameError && (
                <p className="text-sm text-danger" data-node-rename-error="">
                  {renameError}
                </p>
              )}
            </ModalBody>
            <ModalFooter>
              <Button
                color="danger"
                variant="flat"
                onPress={() => setRenaming(null)}
              >
                取消
              </Button>
              <Button
                color="primary"
                data-node-rename-save=""
                isLoading={saving}
                variant="flat"
                onPress={async () => {
                  if (!renaming) return;
                  const name = renameValue.trim();

                  if (!name) {
                    setRenameError("请填写节点名称");

                    return;
                  }
                  if (name === renaming.name) {
                    setRenaming(null);

                    return;
                  }
                  setSaving(true);
                  const res = await renameLandingNode(renaming.id, name);

                  setSaving(false);
                  if (res.code !== 0) {
                    setRenameError(res.msg);

                    return;
                  }
                  setRenaming(null);
                  toast.success("已改名");
                  void load();
                }}
              >
                保存
              </Button>
            </ModalFooter>
          </ModalContent>
        </Modal>
        <Modal isOpen={Boolean(deleting)} onClose={() => setDeleting(null)}>
          <ModalContent className="flvx-landing">
            <ModalHeader>删除落地节点</ModalHeader>
            <ModalBody>
              <p>
                删除「{deleting?.name}」将停用入站并释放端口，原链接无法再使用。
              </p>
              {deleteError && <p className="mt-3 text-danger">{deleteError}</p>}
            </ModalBody>
            <ModalFooter>
              <Button
                color="danger"
                variant="flat"
                onPress={() => setDeleting(null)}
              >
                取消
              </Button>
              <Button
                color="danger"
                isLoading={saving}
                onPress={async () => {
                  if (!deleting) return;
                  setSaving(true);
                  setDeleteError("");
                  const res = await deleteLandingNode(deleting.id);

                  setSaving(false);
                  if (res.code !== 0) {
                    setDeleteError(res.msg);
                    toast.error(res.msg);

                    return;
                  }
                  setDeleting(null);
                  toast.success(res.data?.pending ? res.msg : "节点已删除");
                  void load();
                }}
              >
                删除节点
              </Button>
            </ModalFooter>
          </ModalContent>
        </Modal>
      </div>
    </AnimatedPage>
  );
}
