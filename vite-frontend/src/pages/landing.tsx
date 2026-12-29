import type { MouseEvent, ReactNode } from "react";

import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import {
  Link2,
  Lock,
  Minus,
  Plug,
  Plus,
  RefreshCw,
  Server,
  Users,
} from "lucide-react";
import toast from "react-hot-toast";

import { SharedDetailsDialog } from "./landing/server-card";
import { LandingLinkCard } from "./landing/link-card";
import { SharedDeleteDialog } from "./landing/shared-delete";
import { EgressPill, LandingTone, Pill } from "./landing/pill";
import {
  NODE_PROBLEMS,
  NodeProblemKey,
  NodeServerGroup,
  groupNodesByServer,
  LandingCardTree,
} from "./landing/admin-groups";
import {
  BYSRV_EXTERNALS_KEY,
  ServerStatusPill,
  TreeExternalUser,
  TreeRegion,
  TreeServer,
  TreeServerUser,
  TreeUser,
  bysrvServerKey,
  bysrvUserKey,
  bysrvExternalUserKey,
  groupServersIntoRegions,
  groupTreeByServer,
  groupTreeByUser,
  regionKeyOf,
  regionLayerOn,
  userExternalKey,
  userKeyOf,
  userServerKey,
} from "./landing/my-tree-server";
import {
  AggregateWarnMark,
  NodeSlots,
  ServerCap,
  ServerEgressChip,
  ServerInfoChips,
  ServerMenuAction,
  ServerMoreMenu,
  ServerTrafficBar,
  ServerWarning,
  ServerWarningMark,
  SlotPips,
  TrafficMeter,
  createBlock,
  nodeSlots,
  serverWarnings,
  slotsText,
  trafficMeter,
  warningLevel,
} from "./landing/my-tree-card";
import { SubBar } from "./landing/sub-bar";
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
  deleteLandingNode,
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
import { SubListData, subList } from "@/api/sub-link";
import {
  ServerTrafficRow,
  getLandingUsersTraffic,
  getServerTraffic,
} from "@/api/traffic-stats";
import { LandingTreeData, landingTree } from "@/api/landing-tree";
import { AnimatedPage } from "@/components/animated-page";
import { RealityHandshakeTip } from "@/components/reality-handshake-tip";
import {
  OnboardingRing,
  useOnboardingHint,
} from "@/components/onboarding-ring";
import {
  TreeGroupChevron,
  TreeGroupFooter,
  TreeGroupHeader,
  isCardTap,
  treeGroupHeaderClass,
  treeGroupWrapperClass,
} from "@/components/tree-group";
import { useH5Mode } from "@/hooks/useH5Mode";
import { usePullToRefresh } from "@/hooks/usePullToRefresh";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody } from "@/shadcn-bridge/heroui/card";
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
  dropLkFiller,
  lkFillerRef,
  trimLkFiller,
  useLkAccordion,
} from "@/utils/lk-accordion";
import {
  compareRegions,
  regionFlag,
  regionName,
  regionTone,
} from "@/utils/region";
import { CreateLandingNodeDialog } from "@/pages/landing/create-node";
import { EntryV6Pill } from "@/pages/landing/entry-v6";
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
import { serverAdminAttention } from "@/pages/landing/admin-attention";
import { NodeFlagDialog, flaggedName } from "@/pages/landing/name-flag";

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
// Plan 333 round 2 / 339: 「＋ 节点」 = the solid main action of a server
// (white on green-700 ≈ 5:1); blocked = muted grey that says why.
const FLVX_CREATE_SOLID =
  "bg-green-700 font-semibold text-white shadow-sm shadow-green-700/30 hover:bg-green-800 dark:bg-green-700 dark:text-white dark:shadow-black/30 dark:hover:bg-green-800";
// Plan 339 r3: blocked is a state, not a dead grey button. 已满 = solid
// amber #b45309 (white 5.0:1); 停用 / 已到期 / 共享暂停 / 扫描禁用 = a rose
// pill with a rose ring (rose-700 #be123c on rose-50, 6.1:1).
const FLVX_CREATE_FULL =
  "bg-[#b45309] font-semibold text-white shadow-sm shadow-amber-800/30 hover:bg-[#9a4508] dark:bg-[#b45309] dark:text-white dark:shadow-none dark:ring-1 dark:ring-inset dark:ring-amber-200/40 dark:hover:bg-[#9a4508]";
const FLVX_CREATE_OFF =
  "bg-rose-50 font-semibold text-[#be123c] shadow-none ring-1 ring-inset ring-rose-300 hover:bg-rose-100 dark:bg-rose-500/15 dark:text-rose-200 dark:ring-rose-400/45 dark:hover:bg-rose-500/25";
// 全部用户 (another user's card): their slots, read only (the button would
// create a node for the admin).
const FLVX_SLOTS_SOFT =
  "bg-green-500/12 text-green-800 ring-1 ring-inset ring-green-600/25 dark:bg-green-400/12 dark:text-green-200 dark:ring-green-300/25";
const FLVX_SLOTS_SOFT_FULL =
  "bg-amber-500/15 text-amber-800 ring-1 ring-inset ring-amber-600/35 dark:bg-amber-400/15 dark:text-amber-200 dark:ring-amber-300/35";

/** Whose card it is: the viewer (只看我的 / own user section) or another user (全部用户). */
interface CardOwner {
  userId: number;
  name: string;
  own: boolean;
  /** an admin account (no traffic limits) */
  accountAdmin: boolean;
}

function nodeStatusTone(status: string): LandingTone {
  if (status === "active") return "green";
  if (status === "disabled") return "slate";

  return "amber";
}

function NodeStatusPill({ node }: { node: LandingNode }) {
  // Plan 202: disabled by 禁止端口扫描 (only an admin lifts it).
  if (node.scanBlock)
    return (
      <Pill tone="red">
        {node.scanBlock.type === "flood"
          ? "因单目标洪水已禁用"
          : "因端口扫描已禁用"}
      </Pill>
    );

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
          ? node.scanBlock.type === "flood"
            ? "因单目标洪水已禁用"
            : "因端口扫描已禁用"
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
  // Plan 330 (fork.185 merge): a 单目标洪水 block names itself here too.
  const text = node.scanBlock
    ? node.scanBlock.type === "flood"
      ? "因单目标洪水已禁用"
      : "因端口扫描已禁用"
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

// Plan 348 round 2: the 我的节点 server boxes (and the 外部节点 groups) keep
// the fork.188 card + green open look — without the thick accent bar on the
// left of an open box (styles/globals.css `flvx-mytree-box`). "thin" = the box
// keeps its thin outline (fork.190–198); "none" = no outline inside the thick
// 地区 / 用户 frame (plan 372, user 12-03: no second box line inside the
// frame; a box that is itself the outermost frame keeps its outline).
const SERVER_OUTLINE: "thin" | "none" = "none";

// Plan 348 round 2 C: the outermost frame of 我的节点 (an open 地区 frame in
// 只看我的, an open 用户 frame in 全部用户). "normal" = 1.5 px declared, drawn
// 1 px by Chromium (gallery variant A); "thick" = 3 px in the same region /
// user colour (variant C, shipped — user pick 11-30; the line grows inwards,
// so every box inside stays where it is).
const OUTER_FRAME: "normal" | "thick" = "thick";

// Plan 448: admin 全部用户 「按用户 | 按服务器」, remembered per browser
// (只看我的 stays the default on every visit).
type AllArrange = "user" | "server";
const ARRANGE_KEY = "flvx.mytree.allArrange";
const readArrange = (): AllArrange => {
  try {
    return localStorage.getItem(ARRANGE_KEY) === "server" ? "server" : "user";
  } catch {
    return "user";
  }
};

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
  const [arrange, setArrange] = useState<AllArrange>(readArrange);
  const chooseArrange = (next: AllArrange) => {
    setArrange(next);
    try {
      localStorage.setItem(ARRANGE_KEY, next);
    } catch {
      // private mode: the choice lasts for this page only
    }
  };
  const [search, setSearch] = useState("");
  const [settings, setSettings] = useState<LandingServer | null>(null);
  const [details, setDetails] = useState<LandingNode | null>(null);
  const [creating, setCreating] = useState<LandingServer | null>(null);
  const [deleting, setDeleting] = useState<LandingNode | null>(null);
  const [deleteError, setDeleteError] = useState("");
  const [linksFor, setLinksFor] = useState<LandingNode | null>(null);
  const [links, setLinks] = useState<LandingLink[]>([]);
  const [linkError, setLinkError] = useState("");
  const [linksLoading, setLinksLoading] = useState(false);
  const [qr, setQR] = useState("");
  const [saving, setSaving] = useState(false);
  const [rulesFor, setRulesFor] = useState<LandingNode | null>(null);
  const [chainFor, setChainFor] = useState<LandingNode | null>(null);
  // Plan 406: the node whose 「节点国旗」 dialog is open.
  const [flagFor, setFlagFor] = useState<LandingNode | null>(null);
  const [externalsOpen, setExternalsOpen] = useState(false);
  // Plan 338: the shared server whose 「删除」 confirm is open.
  const [sharedDeleting, setSharedDeleting] = useState<LandingServer | null>(
    null,
  );
  const [sharedDetails, setSharedDetails] = useState<LandingServer | null>(
    null,
  );
  const [focusNote, setFocusNote] = useState("");
  // Plan 339: the viewer's subscriptions (订阅 bar) and, for users, their
  // traffic caps per server (「已用 U / L GB」 on the card's last row), keyed
  // like /traffic/servers: native = `node:<node id>`, shared = `landing:<id>`.
  const [subData, setSubData] = useState<SubListData | null>(null);
  const [caps, setCaps] = useState<Map<string, ServerCap>>(new Map());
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
  // Plan 287/289: one open group per level, never remembered, no glide.
  // Plan 333 levels: top = 地区 / 用户 (or the flat server list) + 我的外部节点;
  // mid = the servers (+ a user's 外部节点) inside one. Plan 372: both levels
  // are 利群汇聚 lists (utils/lk-accordion) — the tapped header never moves;
  // another open group that is still on screen stays open until it has
  // scrolled off (closes at the scroll stop) or the next tap (353 C / 365);
  // closing near the page bottom keeps the header still too (355 filler).
  const topAcc = useLkAccordion<string>();
  const midAcc = useLkAccordion<string>();
  const showTop = topAcc.show;
  const showMid = midAcc.show;
  // Jumps (⚠ 查看, ?focus=, ?server=, 设置 saved) open their group path only.
  const openTop = useCallback(
    (keys: string[]) => {
      if (keys[0]) showTop(keys[0]);
    },
    [showTop],
  );
  const openMid = useCallback(
    (keys: string[]) => {
      if (keys[0]) showMid(keys[0]);
    },
    [showMid],
  );
  // The row attributes of one group (wrapper): its list + key; the open part
  // runs to the group's bottom edge (「收起」 footer, frame).
  const accAttrs = (level: "top" | "mid", key: string) => {
    const item = (level === "top" ? topAcc : midAcc).item(key);

    return {
      "data-lk-acc": item["data-lk-acc"],
      "data-lk-acc-key": item["data-lk-acc-key"],
      "data-lk-acc-rest": "",
    };
  };

  // Plan 372 (plan 355 filler): shrink it after every render; a scope switch
  // (只看我的 ↔ 全部用户, plan 448: 按用户 ↔ 按服务器) never inherits it.
  useLayoutEffect(() => trimLkFiller());
  useLayoutEffect(() => dropLkFiller(), [scope, arrange]);
  const rulesStale = useRef(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    const [serverRes, nodeRes, forwardRes, treeRes, subRes, capRes] =
      await Promise.all([
        landingServers(),
        landingNodes(),
        getForwardList(),
        // Admins read every user's 外部节点 once; the scope filters locally.
        landingTree(admin),
        // Plan 339: two small reads (own subscriptions; users' caps).
        subList().catch(() => null),
        (admin ? getLandingUsersTraffic() : getServerTraffic()).catch(
          () => null,
        ),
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
    if (subRes?.code === 0 && subRes.data) setSubData(subRes.data);
    // Plan 339 r3: users = their own 「服务器流量」 rows; admins = every
    // owner's rows (全部用户). Key = owner + quota key (native =
    // node:<node id>, shared = landing:<id>).
    if (capRes?.code === 0 && capRes.data) {
      const rows: (ServerTrafficRow & { userId?: number })[] =
        "rows" in capRes.data
          ? capRes.data.rows
          : capRes.data.servers.map((row) => ({
              ...row,
              userId: currentUserId,
            }));

      setCaps(
        new Map(
          rows.map((row) => [
            `${row.userId}:${row.serverKind}:${row.serverRefId}`,
            {
              used: row.usedIn + row.usedOut,
              limit: row.limitBytes,
              ...(row.poolName
                ? {
                    pool: {
                      name: row.poolName,
                      used: (row.poolUsedIn ?? 0) + (row.poolUsedOut ?? 0),
                      limit: row.poolLimitBytes ?? 0,
                      paused: Boolean(row.poolPaused),
                    },
                  }
                : {}),
            },
          ]),
        ),
      );
    }
    setLoading(false);
    setLoaded(true);
  }, [admin, currentUserId]);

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
  // Plan 448: 全部用户 按服务器 = 服务器 → 用户 → 节点.
  const byServer = !mineOnly && arrange === "server";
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
    const users = byServer
      ? []
      : groupTreeByUser(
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
  // Plan 448: 按服务器 = 服务器 → 用户 → 节点 (+ 外部节点 → 用户); the same
  // bare servers below.
  const srvTree: { servers: TreeServer[]; externals: TreeExternalUser[] } =
    byServer
      ? groupTreeByServer(
          visibleNodes,
          servers,
          visibleExternals,
          currentUserId,
          problemsOf,
        )
      : { servers: [], externals: [] };
  // A search opens every matching group (taps still close one).
  const [searchClosed, setSearchClosed] = useState<Set<string>>(new Set());

  useEffect(() => setSearchClosed(new Set()), [query]);
  const isOpen = (level: "top" | "mid", key: string) =>
    query
      ? !searchClosed.has(key)
      : (level === "top" ? topAcc : midAcc).isOpen(key);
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
    (level === "top" ? topAcc : midAcc).tap(key);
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
  // Plan 339 r2 (item 14): a desktop node card folds / unfolds its child rows
  // on a tap anywhere on the card (open by default). An arrival on a row of a
  // folded node opens that node again.
  const [foldedNodes, setFoldedNodes] = useState<Set<number>>(new Set());
  const toggleFold = (id: number) =>
    setFoldedNodes((prev) => {
      const next = new Set(prev);

      if (!next.delete(id)) next.add(id);

      return next;
    });

  useEffect(() => {
    if (!glowKey) return;
    setFoldedNodes((prev) => {
      const hit = [...prev].find((id) =>
        (kidsByNode.get(id) || []).some((kid) => kid.key === glowKey),
      );

      if (hit === undefined) return prev;
      const next = new Set(prev);

      next.delete(hit);

      return next;
    });
  }, [glowKey, kidsByNode]);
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
  // Plan 448: outside 只看我的 the path follows the 全部用户 arrangement
  // (read from `arrange`: a jump may switch the scope in the same tick).
  const pathOfServer = (serverId: number, mine: boolean): string[] => {
    if (!mine)
      return arrange === "server" &&
        nodes.some((node) => node.landingServerId === serverId)
        ? [bysrvServerKey(serverId)]
        : [];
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
      : arrange === "server"
        ? [
            bysrvServerKey(node.landingServerId),
            bysrvUserKey(node.landingServerId, node.userId),
          ]
        : [
            userKeyOf(node.userId),
            userServerKey(node.userId, node.landingServerId),
          ];
  const pathOfExternal = (userId: number, mine: boolean) =>
    mine
      ? [EXTERNAL_GROUP_KEY]
      : arrange === "server"
        ? [BYSRV_EXTERNALS_KEY, bysrvExternalUserKey(userId)]
        : [userKeyOf(userId), userExternalKey(userId)];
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
    // Plan 448: 按服务器 reopens the server box (按用户: the user frames stay
    // as they were).
    if (!mineOnly) {
      if (byServer) openTop(pathOfServer(id, false));

      return;
    }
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
      {/* Plan 406: the node's 国旗 (before its name in links / subscriptions). */}
      {!node.deletePending && (
        <Button
          data-node-flag-button
          className={BTN}
          size="sm"
          title="链接和订阅里节点名前的国旗"
          variant="flat"
          onPress={() => setFlagFor(node)}
        >
          {node.nameFlagRegion
            ? `国旗 ${regionFlag(node.nameFlagRegion)}`
            : "国旗"}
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
    // Plan 339 r2: with child rows, the whole card folds / unfolds them.
    const foldable = (kidsByNode.get(node.id) || []).length > 0;
    const folded = foldedNodes.has(node.id);
    const toggle = () => toggleFold(node.id);

    return (
      <Card
        data-landing-node-card
        aria-expanded={foldable ? !folded : undefined}
        className={`flvx-mytree-node${foldable ? " cursor-pointer" : ""}${glowKey === `node:${node.id}` ? " flvx-mytree-glow" : ""}`}
        data-landing-node-row={node.id}
        data-open={foldable ? (folded ? "false" : "true") : undefined}
        role={foldable ? "button" : undefined}
        tabIndex={foldable ? 0 : undefined}
        onClick={
          foldable
            ? (event) => {
                if (isCardTap(event)) toggle();
              }
            : undefined
        }
        onKeyDown={
          foldable
            ? (event) => {
                if (event.target !== event.currentTarget) return;
                if (event.key === "Enter" || event.key === " ") {
                  event.preventDefault();
                  toggle();
                }
              }
            : undefined
        }
      >
        <CardBody className="gap-1.5 px-3.5 py-2.5">
          <div className="flex min-w-0 items-center gap-2">
            <h3
              className="min-w-0 truncate text-[15px] font-bold leading-6"
              title={flaggedName(node)}
            >
              {flaggedName(node)}
            </h3>
            <Pill title={protocolTitle} tone="pink">
              {landingProtocolLabel(node.protocol)}
            </Pill>
            <EntryV6Pill node={node} />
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
                    <EgressPill
                      prefix
                      label={node.egressLabel}
                      title={`出口：${node.egressLabel || "直连"}（服务器默认：${nodeServer(node)?.egressLabel || "直连"}）`}
                    />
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
                <RealityHandshakeTip
                  className="-my-1 ml-0"
                  down={node.handshakeBilledOut}
                  up={node.handshakeBilledIn}
                />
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

    // Plan 339 r2 (item 14): a tap anywhere on the row (its open details
    // too) toggles it; buttons / links inside keep their own action.
    return (
      <div
        className={`cursor-pointer rounded-lg border border-divider bg-content1${glowKey === `node:${node.id}` ? " flvx-mytree-glow" : ""}`}
        data-landing-node-row={node.id}
        data-open={open ? "true" : "false"}
        role="presentation"
        onClick={(event) => {
          if (isCardTap(event)) toggle();
        }}
      >
        <div
          aria-expanded={open}
          className="flex min-h-[50px] select-none items-center gap-2 pl-3 pr-2"
          data-card-toggle=""
          role="button"
          tabIndex={0}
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
            title={flaggedName(node)}
          >
            {flaggedName(node)}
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
                </>,
              )}
              {node.entryFamily === "v6" &&
                nodeDetail("入口", <EntryV6Pill node={node} />)}
              {node.chain
                ? nodeDetail(
                    "出口",
                    <div className="flex flex-wrap gap-1">
                      <ChainPill node={node} />
                      <ChainNote node={node} />
                    </div>,
                  )
                : nodeDetail("出口", <EgressPill label={node.egressLabel} />)}
              {nodeDetail("状态", status(node))}
              {nodeDetail(
                "已用 / 上限",
                <>
                  <span className="tabular-nums">{usage(node)}</span>
                  <RealityHandshakeTip
                    down={node.handshakeBilledOut}
                    up={node.handshakeBilledIn}
                  />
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
    fold?: { folded: boolean; onUnfold: () => void },
  ) => (
    <TreeKids
      key={key}
      compact={h5}
      folded={fold?.folded}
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
      onUnfold={fold?.onUnfold}
    />
  );
  // One node = its card (desktop) / row (phone) + the child rows below it.
  const renderNodeItem = (node: LandingNode) => (
    <div className="min-w-0" data-mytree-node={node.id}>
      {h5 ? renderNodeRow(node) : renderNodeCard(node)}
      {kidsOf(
        `kids-${node.id}`,
        kidsByNode.get(node.id) || [],
        "forward",
        h5
          ? undefined
          : {
              folded: foldedNodes.has(node.id),
              onUnfold: () => toggleFold(node.id),
            },
      )}
    </div>
  );

  // ---------------------------------------------------------- group header
  // Plan 339 r3: every owner's node count per server (the slots; the whole
  // list, never the search result).
  const ownerNodeCount = new Map<string, number>();

  for (const node of nodes) {
    const key = `${node.userId}:${node.landingServerId}`;

    ownerNodeCount.set(key, (ownerNodeCount.get(key) || 0) + 1);
  }
  const meOwner: CardOwner = {
    userId: currentUserId,
    name: "我",
    own: true,
    accountAdmin: admin,
  };
  const stop = (event: { stopPropagation: () => void }) =>
    event.stopPropagation();
  // Taps on the chip line's 「+N」 menu (also inside the menu portal, which
  // bubbles through React) must not toggle the group.
  const stopButtons = (event: MouseEvent<HTMLElement>) => {
    const target = event.target as HTMLElement;

    if (!event.currentTarget.contains(target) || target.closest("button"))
      event.stopPropagation();
  };
  // Plan 339: 「＋ 节点」 — a compact solid green pill at the top right of
  // every server card (white on green-700 ≈ 5:1, WCAG AA), a clear level above
  // the node row's light round ＋. Phones say 「＋ 节点」, desktop 「＋ 创建
  // 节点」. Round 3: the button carries the owner's slots on this server
  // (round 4: a vertical bar meter, filled from the bottom = used; > 5 slots:
  // 「1/6」).
  // Blocked is a deliberate state, not grey: 已满 = solid amber 「已满 3/3」 /
  // 「总数已满」; 已停用 / 已到期 / 共享暂停 / 扫描禁用 = rose 🔒 pill; a tap
  // gives the full reason instead of the dialog. 全部用户: another user's
  // card shows that user's slots read only.
  const createButton = (
    server: LandingServer,
    slots: NodeSlots,
    owner: CardOwner,
  ) => {
    if (server.chainOnly) return null;
    if (!owner.own) {
      const full = slots.left === 0;

      return (
        <span
          aria-label={`${owner.name} 在这台服务器上已建 ${slots.used} 个节点，每人最多 ${slots.per} 个`}
          className={`inline-flex h-7 shrink-0 items-center gap-1 rounded-full text-xs font-semibold ${h5 ? "px-2" : "px-2.5"} ${full ? FLVX_SLOTS_SOFT_FULL : FLVX_SLOTS_SOFT}`}
          data-create-slots-readonly={slotsText(slots)}
          role="img"
          title={`${owner.name}：已建 ${slots.used} 个 / 每人最多 ${slots.per} 个`}
        >
          {full ? (
            `已满 ${slotsText(slots)}`
          ) : (
            <>
              节点
              <SlotPips slots={slots} tone="soft" />
            </>
          )}
        </span>
      );
    }
    const block = createBlock(server, admin, now, slots);

    return (
      <Button
        aria-disabled={block ? true : undefined}
        aria-label={
          block
            ? `不能创建节点：${block.reason}`
            : `创建节点（已建 ${slots.used} 个，还可创建 ${slots.left} 个，每人最多 ${slots.per} 个）`
        }
        className={`h-7 min-h-7 shrink-0 rounded-full text-xs ${h5 ? "gap-0.5 px-1.5" : "gap-1 px-2.5"} ${!block ? FLVX_CREATE_SOLID : block.kind === "full" ? FLVX_CREATE_FULL : FLVX_CREATE_OFF}`}
        color="success"
        data-create-blocked={block ? block.kind : undefined}
        data-create-node=""
        data-create-slots={slotsText(slots)}
        size="sm"
        startContent={
          block ? (
            <Lock aria-hidden size={13} strokeWidth={2.6} />
          ) : (
            <Plus aria-hidden size={h5 ? 13 : 15} strokeWidth={h5 ? 3 : 2.8} />
          )
        }
        title={
          block?.reason ||
          `在这台服务器上创建节点 · 已建 ${slots.used} / 每人最多 ${slots.per}`
        }
        variant="solid"
        onPress={() => {
          if (block) toast(block.reason, { icon: "ℹ️" });
          else setCreating(server);
        }}
      >
        {block ? (
          block.short
        ) : (
          <>
            {h5 ? "节点" : "创建节点"}
            <SlotPips slots={slots} tone="on" />
          </>
        )}
      </Button>
    );
  };
  // The 「⋯」 menu's admin actions (设置 / 共享详情 / 删除).
  const serverMenuActions = (server: LandingServer): ServerMenuAction[] =>
    admin
      ? [
          {
            key: "settings",
            label: "设置",
            tone: "amber",
            onPress: () => setSettings(server),
          },
          ...(server.source === "shared"
            ? [
                {
                  key: "shared",
                  label:
                    server.sharedSyncError || server.sharedNotice
                      ? "共享详情 · 异常"
                      : "共享详情",
                  tone: "purple" as const,
                  onPress: () => setSharedDetails(server),
                },
              ]
            : []),
          ...(server.deletable
            ? [
                {
                  key: "delete",
                  label: "删除这台共享服务器",
                  tone: "red" as const,
                  onPress: () => setSharedDeleting(server),
                },
              ]
            : []),
        ]
      : [];
  // Plan 339 r3: the card owner's numbers — traffic (same as their 主页
  // 「服务器流量」 card) and node slots (unfiltered by the search).
  const capOf = (owner: CardOwner, server?: LandingServer) =>
    server
      ? caps.get(
          `${owner.userId}:${server.source === "shared" ? `landing:${server.id}` : `node:${server.nodeId}`}`,
        )
      : undefined;
  // Plan 422: Σ the nodes' Reality handshake this period (inside used).
  const handshakeOf = (nodes: LandingNode[]) =>
    nodes.reduce(
      (sum, n) => ({
        in: sum.in + (n.handshakeBilledIn ?? 0),
        out: sum.out + (n.handshakeBilledOut ?? 0),
      }),
      { in: 0, out: 0 },
    );
  const meterOf = (
    group: NodeServerGroup,
    owner: CardOwner,
    server?: LandingServer,
  ): TrafficMeter => trafficMeter(capOf(owner, server), group.used);
  const slotsOf = (server: LandingServer, owner: CardOwner) =>
    nodeSlots(
      server,
      !admin && owner.own
        ? (server.nodeCount ?? 0)
        : ownerNodeCount.get(`${owner.userId}:${server.id}`) || 0,
      !admin && owner.own,
    );
  const warningsOf = (
    group: NodeServerGroup,
    owner: CardOwner,
    server?: LandingServer,
  ) =>
    server
      ? serverWarnings({
          server,
          admin,
          attention: attentionById.get(server.id) ?? null,
          problems: group.problems,
          now,
          meter: meterOf(group, owner, server),
        })
      : [];
  const onWarning = (warning: ServerWarning, server: LandingServer) => {
    if (warning.action === "settings") setSettings(server);
    else if (warning.action === "shared") setSharedDetails(server);
    else if (warning.action === "server") navigate("/node");
    else if (warning.action === "node" && warning.nodeId)
      locateNode(warning.nodeId);
  };
  // Plan 339: ONE server card for every server. Round 3 rows, information as
  // chips / controls only (no small text): ① flag · name · status · ⚠ …
  // 「＋ 节点」 with the slots · 「⋯」, ② info chips (+ desktop: 出口 chip),
  // ③ phones: the 出口 chip, ④ the traffic chip + bar. A server without
  // nodes has the same card; only the 0 used slots and the missing chevron
  // (a spacer keeps the names aligned) differ.
  const renderServerHead = (
    group: NodeServerGroup,
    server: LandingServer | undefined,
    state: "open" | "closed" | "none",
    owner: CardOwner,
    // Plan 448 (全部用户 按服务器): the server-wide row — every user's
    // warnings, no owner 「＋ 节点」, row ④ = the users summary chip.
    agg?: { warnings: ServerWarning[]; summary: ReactNode },
  ) => {
    const flag = regionFlag(group.region);
    const warnings = agg ? agg.warnings : warningsOf(group, owner, server);
    const egress = server ? (
      <ServerEgressChip admin={admin} nodes={group.nodes} server={server} />
    ) : null;

    return (
      <div
        className="flex min-w-0 flex-1 items-start gap-1.5 md:gap-2.5"
        data-server-card={group.serverId}
        data-server-card-state={state}
      >
        {state === "none" ? (
          <span
            aria-hidden
            className="h-7 w-7 shrink-0"
            data-server-no-chevron=""
          />
        ) : (
          <TreeGroupChevron collapsed={state === "closed"} />
        )}
        <div className="min-w-0 flex-1 space-y-1.5">
          <div
            className={`flex min-h-7 min-w-0 items-center ${h5 ? "gap-1" : "gap-1.5"}`}
            data-server-row="head"
          >
            {flag && (
              <span
                aria-hidden
                className="shrink-0 text-base leading-none"
                title={regionName(group.region)}
              >
                {flag}
              </span>
            )}
            {/* Phones: a long name wraps (balanced lines, no lone last word) instead of 「Boil …」 (360 px). */}
            <h2
              className={`min-w-0 text-sm font-bold text-foreground ${h5 ? "line-clamp-3 leading-[18px] [overflow-wrap:anywhere] [text-wrap:balance] [word-break:keep-all]" : "truncate"}`}
              title={group.name}
            >
              {group.name}
            </h2>
            {server && <ServerStatusPill server={server} />}
            {server && warnings.length > 0 && (
              <span
                className="flex shrink-0"
                role="presentation"
                onClick={stop}
                onKeyDown={stop}
              >
                <ServerWarningMark
                  name={group.name}
                  warnings={warnings}
                  onAction={(warning) => onWarning(warning, server)}
                />
              </span>
            )}
            {server && (
              <span
                className={`ml-auto flex shrink-0 items-center ${h5 ? "gap-1" : "gap-1.5 pl-1"}`}
                data-server-actions=""
                role="presentation"
                onClick={stop}
                onKeyDown={stop}
              >
                {!agg && createButton(server, slotsOf(server, owner), owner)}
                <ServerMoreMenu
                  actions={serverMenuActions(server)}
                  admin={admin}
                  cap={admin ? undefined : capOf(owner, server)}
                  server={server}
                />
              </span>
            )}
          </div>
          {server && (
            <div role="presentation" onClick={stopButtons}>
              <ServerInfoChips admin={admin} server={server}>
                {!h5 && egress}
              </ServerInfoChips>
            </div>
          )}
          {server && h5 && (
            <div className="flex min-w-0" data-server-row="egress">
              {egress}
            </div>
          )}
          {server &&
            (agg ? (
              agg.summary
            ) : (
              <ServerTrafficBar
                handshake={handshakeOf(group.nodes)}
                meter={meterOf(group, owner, server)}
              />
            ))}
        </div>
      </div>
    );
  };
  const renderServerGroup = (
    group: NodeServerGroup,
    level: "top" | "mid",
    owner: CardOwner,
  ) => {
    const server = serverById.get(group.serverId);
    const collapsed = !isOpen(level, group.key);
    const toggle = () => toggleOpen(level, group.key);

    return (
      <div
        key={group.key}
        className={`${treeGroupWrapperClass(collapsed)} flvx-landing-user-group flvx-mytree-server flvx-mytree-box${glowKey === group.key || glowKey === `server:${group.serverId}` ? " flvx-mytree-glow" : ""}`}
        data-group-key={group.key}
        data-landing-server-group={group.key}
        data-mytree-server={group.serverId}
        {...accAttrs(level, group.key)}
        {...(server && attentionById.get(server.id)
          ? { "data-attention-card": String(server.id) }
          : {})}
      >
        <TreeGroupHeader
          guardTaps
          className={`${treeGroupHeaderClass(collapsed)} flvx-mytree-server-head`}
          collapsed={collapsed}
          onToggle={toggle}
        >
          {renderServerHead(
            group,
            server,
            collapsed ? "closed" : "open",
            owner,
          )}
        </TreeGroupHeader>
        {!collapsed && (
          <LandingCardTree
            body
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
  // Same frame + header as a collapsed server with nodes (no hover: it does
  // not open).
  const renderServerEmpty = (group: NodeServerGroup, owner: CardOwner) => {
    const server = serverById.get(group.serverId);

    if (!server) return null;

    return (
      <div
        key={group.key}
        className={`${treeGroupWrapperClass(true)} flvx-mytree-server flvx-mytree-server-empty flvx-mytree-box${glowKey === `server:${group.serverId}` ? " flvx-mytree-glow" : ""}`}
        data-group-key={group.key}
        data-landing-server-card={server.source}
        data-landing-server-group={group.key}
        data-mytree-empty-server={group.serverId}
        {...(attentionById.get(server.id)
          ? { "data-attention-card": String(server.id) }
          : {})}
      >
        <div
          className={`${treeGroupHeaderClass(true).replace("hover:bg-default-200/50", "")} flvx-mytree-server-head`}
          data-group-header-static=""
        >
          {renderServerHead(group, server, "none", owner)}
        </div>
      </div>
    );
  };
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
  // Servers of one list: with nodes first, then the servers without nodes
  // (same card). Plan 339: one column, no indent, no lines. Plan 348 r2: no
  // 「以下服务器还没有节点」 divider — an empty server's ＋节点 and slot pips
  // already say it; only a list with a `label` (全部用户 「以下服务器没有用户
  // 节点」, servers outside every user frame) keeps its quiet divider.
  const serverItems = (
    withNodes: NodeServerGroup[],
    empty: NodeServerGroup[],
    level: "top" | "mid",
    label = "",
    owner: CardOwner = meOwner,
  ) => [
    ...withNodes.map((group) => ({
      key: group.key,
      node: renderServerGroup(group, level, owner),
    })),
    ...(label && empty.length
      ? [{ key: `divider:${label}`, node: divider(label) }]
      : []),
    ...empty.map((group) => ({
      key: group.key,
      node: renderServerEmpty(group, owner),
    })),
  ];
  const serverList = (
    items: { key: string | number; node: ReactNode }[],
    className = "",
    body = false,
  ) => (
    <div
      className={`flvx-mytree-servers grid gap-3 ${className}`}
      data-group-body={body ? "" : undefined}
      data-mytree-servers=""
    >
      {items.map((item) => (
        <div key={item.key} className="min-w-0">
          {item.node}
        </div>
      ))}
    </div>
  );
  // Region / user header: one aggregated ⚠ = how many servers have one.
  // A user header (全部用户) counts only that user's own node problems — a
  // server-wide admin reason would repeat on every user with a node there.
  const aggregateWarn = (
    list: { group: NodeServerGroup; server?: LandingServer }[],
    ownOnly = false,
    owner: CardOwner = meOwner,
  ) => {
    const hits = list
      .map(({ group, server }) => ({
        name: group.name,
        warnings: warningsOf(group, owner, server).filter(
          (warning) =>
            !ownOnly ||
            warning.key.startsWith("node-") ||
            warning.key === "cap",
        ),
      }))
      .filter((hit) => hit.warnings.length > 0);

    if (!hits.length) return null;

    return (
      <AggregateWarnMark
        count={hits.length}
        level={warningLevel(hits.flatMap((hit) => hit.warnings))}
        title={`${hits.length} 台需要注意（展开后点服务器上的 ⚠ 查看）：${hits.map((hit) => hit.name).join("、")}`}
      />
    );
  };
  // Plan 333 addendum 3: 地区 (and 全部用户 用户) = the fork.179 region group
  // look — slim header tinted in the section colour with the accent edge,
  // sticky when open, 「收起 · 名称」 footer. Plan 339: the server cards sit
  // right under it — no indent, no connector lines (the 隧道 page entry →
  // region look); server → node → forward keeps its line.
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
    items: { key: string | number; node: ReactNode }[];
    data: Record<string, string>;
  }) => (
    <section
      key={sectionKey}
      className={`flvx-landing-region flvx-mytree-section${collapsed ? "" : " flvx-mytree-section-open"}${glowKey === sectionKey ? " flvx-mytree-glow" : ""}`}
      data-group-key={sectionKey}
      data-region-tone={tone}
      {...accAttrs("top", sectionKey)}
      {...data}
    >
      <TreeGroupHeader
        guardTaps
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
      {!collapsed && serverList(items, "pt-3", true)}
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
          {aggregateWarn(
            [...region.withNodes, ...region.empty].map((group) => ({
              group,
              server: serverById.get(group.serverId),
            })),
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
    const owner: CardOwner = {
      userId: user.userId,
      name: user.name,
      own: me,
      accountAdmin: user.admin,
    };
    const parts = [
      ...(user.nodeCount ? [`${user.nodeCount} 个节点`] : []),
      ...(user.servers.length ? [`${user.servers.length} 台服务器`] : []),
      ...(user.externals.length ? [`${user.externals.length} 个外部节点`] : []),
    ];
    const used = user.nodeCount ? `已用 ${landingGB(user.used)} GB` : "";
    // Plan 422: the Reality handshake inside 已用 (ⓘ, only when any).
    const hs = handshakeOf(user.servers.flatMap((group) => group.nodes));
    const usedTip = used ? (
      <RealityHandshakeTip down={hs.out} up={hs.in} />
    ) : null;
    const items = [
      ...user.servers.map((group) => ({
        key: group.key,
        node: renderServerGroup(group, "mid", owner),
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
      // Right side = one aggregated ⚠ (like the region header) + 管理员.
      marks: (
        <>
          {aggregateWarn(
            user.servers.map((group) => ({
              group,
              server: serverById.get(group.serverId),
            })),
            true,
            owner,
          )}
          {user.admin && (
            <Pill title="管理员账号" tone="cyan">
              管理员
            </Pill>
          )}
        </>
      ),
      meta: h5 ? (
        user.nodeCount ? (
          `${user.nodeCount} 个节点`
        ) : (
          ""
        )
      ) : (
        <>
          {[...parts, ...(used ? [used] : [])].join(" · ")}
          {usedTip}
        </>
      ),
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
          {usedTip}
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
        className={`${treeGroupWrapperClass(collapsed)} flvx-mytree-ext flvx-mytree-box`}
        data-group-key={key}
        data-mytree-external-group={key}
        {...accAttrs(level, key)}
      >
        <TreeGroupHeader
          guardTaps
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
            body
            cols="one"
            gridClassName="grid gap-3"
            items={externalCardItems(cards)}
          />
        )}
        {!collapsed && <TreeGroupFooter name={title} onToggle={toggle} />}
      </div>
    );
  };
  // 外部节点 cards + their child rows (我的外部节点, a user's 外部节点).
  const externalCardItems = (cards: TreeExternalCard[]) =>
    cards.map((card) => ({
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
    }));

  // ------------------------------------------- plan 448: 全部用户 按服务器
  // A user inside an open server box (or the 外部节点 group): the 全部用户
  // user-row look (user colour: lime = me, blue = admins, violet = users;
  // avatar) as a box row with that user's numbers on THIS server; open = the
  // user's node cards hanging off a line in the user colour + 「收起」.
  const userTone = (userId: number, accountAdmin: boolean) =>
    userId === currentUserId ? "lime" : accountAdmin ? "blue" : "violet";
  const renderSrvUserRow = ({
    rowKey,
    userId,
    name,
    accountAdmin,
    count,
    marks,
    right,
    below,
    items,
  }: {
    rowKey: string;
    userId: number;
    name: string;
    accountAdmin: boolean;
    /** desktop always; phones only without a right-side control (the
     *  slots pill already shows the user's node count there) */
    count: string;
    marks?: ReactNode;
    right?: ReactNode;
    below?: ReactNode;
    items: { key: string | number; node: ReactNode }[];
  }) => {
    const collapsed = !isOpen("mid", rowKey);
    const toggle = () => toggleOpen("mid", rowKey);
    // Desktop: one line (the traffic chip right of the name, so a server's
    // users read like a list); phones: the chip on a second line.
    const oneLine = !h5;

    return (
      <div
        key={rowKey}
        className="flvx-landing-region flvx-mytree-bysrv-user"
        data-group-key={rowKey}
        data-mytree-bysrv-user={rowKey}
        data-region-tone={userTone(userId, accountAdmin)}
        {...accAttrs("mid", rowKey)}
      >
        <TreeGroupHeader
          guardTaps
          className={`flvx-landing-region-head flvx-mytree-bysrv-head${oneLine ? " flvx-mytree-bysrv-head-one items-center" : " items-start"}${collapsed ? "" : " flvx-mytree-bysrv-head-open"} relative flex gap-2 px-2 py-1.5 md:px-3`}
          collapsed={collapsed}
          onToggle={toggle}
        >
          <TreeGroupChevron collapsed={collapsed} />
          <div className="min-w-0 flex-1 space-y-1.5">
            <div
              className={`flex min-h-7 min-w-0 items-center ${h5 ? "gap-1" : "gap-1.5"}`}
              data-bysrv-user-row="head"
            >
              <span
                aria-hidden
                className="flvx-mytree-avatar flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-xs font-bold"
              >
                {userInitial(name)}
              </span>
              <span
                className="min-w-0 truncate text-sm font-semibold text-foreground"
                title={name}
              >
                {name}
              </span>
              {(!h5 || !right) && (
                <span className="flvx-landing-region-count shrink-0 whitespace-nowrap text-xs font-medium">
                  {count}
                </span>
              )}
              {accountAdmin && !h5 && (
                <Pill title="管理员账号" tone="cyan">
                  管理员
                </Pill>
              )}
              {marks}
              {oneLine && below && (
                <div
                  className="ml-auto w-[21rem] min-w-[10rem] shrink pl-2"
                  data-bysrv-user-traffic=""
                >
                  {below}
                </div>
              )}
              {right && (
                <span
                  className={`${oneLine && below ? "min-w-[7rem] justify-end " : "ml-auto "}flex shrink-0 items-center ${h5 ? "gap-1" : "gap-1.5 pl-1"}`}
                  data-bysrv-user-actions=""
                  role="presentation"
                  onClick={stop}
                  onKeyDown={stop}
                >
                  {right}
                </span>
              )}
            </div>
            {!oneLine && below}
          </div>
        </TreeGroupHeader>
        {!collapsed && (
          <LandingCardTree
            body
            cols="one"
            gridClassName="grid gap-3"
            items={items}
          />
        )}
        {!collapsed && (
          <TreeGroupFooter name={name} variant="region" onToggle={toggle} />
        )}
      </div>
    );
  };
  // The user rows of an open server box / 外部节点 group: right under the
  // header, no indent and no connector lines (like a 用户 frame holds its
  // servers in 按用户); a user's node cards hang off the user's own line.
  const srvUserList = (rows: ReactNode[]) => (
    <div
      className="flvx-mytree-bysrv-users grid gap-3 p-3 max-md:p-2"
      data-group-body=""
    >
      {rows}
    </div>
  );
  // The card owner of a 按服务器 user row (another user's = read-only slots).
  const srvOwner = (user: {
    userId: number;
    name: string;
    admin: boolean;
  }): CardOwner => ({
    userId: user.userId,
    name: user.name,
    own: user.userId === currentUserId,
    accountAdmin: user.admin,
  });
  // A user row's ⚠ = their own node problems + their quota here (like the
  // 按用户 user header); server-wide admin reasons stay on the server row.
  const ownWarning = (warning: ServerWarning) =>
    warning.key.startsWith("node-") || warning.key === "cap";
  const capSpent = (meter: TrafficMeter) => meter.limit > 0 && meter.ratio >= 1;
  const renderSrvServer = (entry: TreeServer) => {
    const server = serverById.get(entry.serverId);
    const collapsed = !isOpen("top", entry.key);
    const toggle = () => toggleOpen("top", entry.key);
    // Users with a red problem (incl. 已用完) first, then amber, then the
    // 按用户 order (me → admins → name; stable sort).
    const rows = entry.users
      .map((user) => {
        const owner = srvOwner(user);
        const warnings = server
          ? warningsOf(user.group, owner, server).filter(ownWarning)
          : [];

        return {
          user,
          owner,
          warnings,
          meter: meterOf(user.group, owner, server),
          tier: !warnings.length
            ? 2
            : warningLevel(warnings) === "error"
              ? 0
              : 1,
        };
      })
      .sort((a, b) => a.tier - b.tier);
    const spent = rows.filter((row) => capSpent(row.meter));
    // The server row's ⚠: its own reasons + every user's node problems +
    // one line per user at ≥ 80 % of their quota here (查看节点 → that
    // user's node on this server).
    const warnings: ServerWarning[] = server
      ? [
          ...serverWarnings({
            server,
            admin,
            attention: attentionById.get(server.id) ?? null,
            problems: entry.group.problems,
            now,
          }).map((warning) => {
            // Several users' nodes here: name the owner of each node.
            const problem = NODE_PROBLEMS.find(
              (item) => `node-${item.key}` === warning.key,
            );
            const list = problem ? entry.group.problems.get(problem.key) : [];

            return problem && list?.length
              ? {
                  ...warning,
                  text: `${problem.label} ${list.length} 个：${list.map((node) => `${node.userName || `用户 ${node.userId}`}「${node.name}」`).join("、")}`,
                }
              : warning;
          }),
          ...rows.flatMap(({ user, warnings: own }) => {
            const cap = own.find((warning) => warning.key === "cap");

            return cap
              ? [
                  {
                    ...cap,
                    key: `cap-${user.userId}`,
                    text: `${user.name}：${cap.text}`,
                    action: "node" as const,
                    nodeId: user.group.nodes[0]?.id,
                  },
                ]
              : [];
          }),
        ]
      : [];
    const hs = handshakeOf(entry.group.nodes);
    const summary = (
      <div
        className="flex min-w-0 flex-wrap items-center gap-1.5"
        data-server-row="users"
      >
        <div
          className="flvx-traffic flvx-mytree-bysrv-sum"
          data-traffic-level="none"
          title="这台服务器上有节点的用户 · 节点 · 这些节点本期已用（计费流量）"
        >
          <div className="flvx-traffic-text">
            <Users aria-hidden className="h-3.5 w-3.5 shrink-0 opacity-70" />
            <span className="min-w-0 truncate">
              {entry.users.length} 个用户
              <span className="flvx-traffic-sep"> · </span>
              {entry.group.nodes.length} 个节点
              {/* Phones: the two counts only (全部用户已用 is in 「⋯」). */}
              {!h5 && (
                <>
                  <span className="flvx-traffic-sep"> · </span>
                  已用 {landingGB(entry.group.used)} GB
                </>
              )}
            </span>
            {!h5 && (
              <RealityHandshakeTip
                className="-my-1 ml-0.5 shrink-0"
                down={hs.out}
                up={hs.in}
              />
            )}
          </div>
        </div>
        {spent.length > 0 && (
          <Pill
            title={`本期流量已用完：${spent.map((row) => row.user.name).join("、")}`}
            tone="red"
          >
            {spent.length} 人已用完
          </Pill>
        )}
      </div>
    );

    return (
      <div
        key={entry.key}
        className={`${treeGroupWrapperClass(collapsed)} flvx-landing-user-group flvx-mytree-server flvx-mytree-box flvx-mytree-bysrv-box${glowKey === `server:${entry.serverId}` ? " flvx-mytree-glow" : ""}`}
        data-group-key={entry.key}
        data-landing-server-group={`server:${entry.serverId}`}
        data-mytree-bysrv-server={entry.serverId}
        data-mytree-server={entry.serverId}
        {...accAttrs("top", entry.key)}
        {...(server && attentionById.get(server.id)
          ? { "data-attention-card": String(server.id) }
          : {})}
      >
        <TreeGroupHeader
          guardTaps
          className={`${treeGroupHeaderClass(collapsed)} flvx-mytree-server-head`}
          collapsed={collapsed}
          onToggle={toggle}
        >
          {renderServerHead(
            entry.group,
            server,
            collapsed ? "closed" : "open",
            meOwner,
            { warnings, summary },
          )}
        </TreeGroupHeader>
        {!collapsed &&
          srvUserList(
            rows.map(({ user, owner, warnings: own, meter }) =>
              renderSrvUser(user, owner, own, meter, server),
            ),
          )}
        {!collapsed && (
          <TreeGroupFooter name={entry.group.name} onToggle={toggle} />
        )}
      </div>
    );
  };
  const renderSrvUser = (
    user: TreeServerUser,
    owner: CardOwner,
    warnings: ServerWarning[],
    meter: TrafficMeter,
    server?: LandingServer,
  ) =>
    renderSrvUserRow({
      rowKey: user.key,
      userId: user.userId,
      name: user.name,
      accountAdmin: user.admin,
      count: `${user.group.nodes.length} 个节点`,
      marks: (
        <>
          {capSpent(meter) && (
            <Pill title="本期流量已用完（这台服务器）" tone="red">
              已用完
            </Pill>
          )}
          {server && warnings.length > 0 && (
            <span
              className="flex shrink-0"
              role="presentation"
              onClick={stop}
              onKeyDown={stop}
            >
              <ServerWarningMark
                name={`${user.name} · ${user.group.name}`}
                warnings={warnings}
                onAction={(warning) => onWarning(warning, server)}
              />
            </span>
          )}
        </>
      ),
      right: server
        ? createButton(server, slotsOf(server, owner), owner)
        : undefined,
      below: server ? (
        <ServerTrafficBar
          handshake={handshakeOf(user.group.nodes)}
          meter={meter}
        />
      ) : undefined,
      items: user.group.nodes.map((node) => ({
        key: node.id,
        node: renderNodeItem(node),
      })),
    });
  // Users' 外部节点 (on no landing server): one indigo group at the end of
  // the servers → 用户 → cards (「管理」 only on the signed-in account's own).
  const renderSrvExternals = (users: TreeExternalUser[]) => {
    if (!users.length) return null;
    const key = BYSRV_EXTERNALS_KEY;
    const collapsed = !isOpen("top", key);
    const toggle = () => toggleOpen("top", key);
    const kidsOfUser = (user: TreeExternalUser) =>
      user.cards.reduce(
        (sum, card) => sum + (externalCards.kids.get(card.key)?.length || 0),
        0,
      );
    const cardCount = users.reduce((sum, user) => sum + user.cards.length, 0);
    const kidCount = users.reduce((sum, user) => sum + kidsOfUser(user), 0);

    return (
      <div
        key={key}
        className={`${treeGroupWrapperClass(collapsed)} flvx-mytree-ext flvx-mytree-box flvx-mytree-bysrv-box`}
        data-group-key={key}
        data-mytree-external-group={key}
        {...accAttrs("top", key)}
      >
        <TreeGroupHeader
          guardTaps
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
              外部节点
            </span>
            <span className="shrink-0 whitespace-nowrap text-xs text-default-500">
              {`${users.length} 个用户 · ${cardCount} 个外部节点${kidCount ? ` · ${kidCount} 条转发` : ""}`}
            </span>
          </div>
        </TreeGroupHeader>
        {!collapsed &&
          srvUserList(
            users.map((user) => {
              const kids = kidsOfUser(user);

              return renderSrvUserRow({
                rowKey: user.key,
                userId: user.userId,
                name: user.name,
                accountAdmin: user.admin,
                count: `${user.cards.length} 个外部节点${kids ? ` · ${kids} 条转发` : ""}`,
                right:
                  user.userId === currentUserId ? (
                    <Button
                      className="h-7 px-2.5 text-xs"
                      color="secondary"
                      size="sm"
                      variant="flat"
                      onPress={() => setExternalsOpen(true)}
                    >
                      管理
                    </Button>
                  ) : undefined,
                items: externalCardItems(user.cards),
              });
            }),
          )}
        {!collapsed && <TreeGroupFooter name="外部节点" onToggle={toggle} />}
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
    (mineOnly
      ? mineEmpty
      : byServer
        ? !srvTree.servers.length &&
          !srvTree.externals.length &&
          !allTree.bare.length
        : !allTree.users.length && !allTree.bare.length);
  // Plan 448: 「按用户 | 按服务器」 — only in 全部用户 (desktop: next to the
  // scope switch; phones: its own full-width row under the toolbar).
  const arrangeToggle = (
    <div
      aria-label="排列方式"
      className={`inline-flex h-8 items-center rounded-lg bg-default-100 p-0.5 dark:bg-default-50/20 ${h5 ? "w-full" : "shrink-0"}`}
      data-mytree-arrange={arrange}
      role="radiogroup"
    >
      {(
        [
          ["user", "按用户", Users],
          ["server", "按服务器", Server],
        ] as const
      ).map(([key, label, Icon]) => (
        <button
          key={key}
          aria-checked={arrange === key}
          className={`inline-flex h-7 items-center justify-center gap-1 rounded-md px-3 text-xs transition-colors ${h5 ? "flex-1" : ""} ${arrange === key ? "bg-content1 font-semibold text-foreground shadow-sm" : "font-medium text-default-500 hover:text-foreground"}`}
          role="radio"
          type="button"
          onClick={() => chooseArrange(key)}
        >
          <Icon aria-hidden className="h-3.5 w-3.5 shrink-0" />
          {label}
        </button>
      ))}
    </div>
  );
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
            {admin && !mineOnly && !h5 && arrangeToggle}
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
          {admin && !mineOnly && h5 && arrangeToggle}
        </div>
        {/* Plan 339: 推荐用订阅 (users + admin 只看我的; never 全部用户). */}
        {mineOnly && loaded && (
          <SubBar data={subData} h5={h5} userId={currentUserId} />
        )}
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
          data-mytree-frame={OUTER_FRAME}
          data-mytree-layout={
            !mineOnly
              ? byServer
                ? "servers"
                : "users"
              : mineRegionMode
                ? "regions"
                : "flat"
          }
          data-mytree-outline={SERVER_OUTLINE}
        >
          {mineOnly &&
            mineRegionMode &&
            mineTree.regions.map((region) => renderRegion(region))}
          {mineOnly &&
            !mineRegionMode &&
            (mineTree.withNodes.length > 0 || mineTree.empty.length > 0) &&
            serverList(serverItems(mineTree.withNodes, mineTree.empty, "top"))}
          {mineOnly &&
            renderExternalGroup(
              visibleExternals,
              EXTERNAL_GROUP_KEY,
              "top",
              true,
            )}
          {!mineOnly &&
            !byServer &&
            allTree.users.map((user) => renderUser(user))}
          {/* Plan 448: 按服务器 — servers with nodes, the users' 外部节点, then
              the same bare servers as 按用户. */}
          {byServer && srvTree.servers.map((entry) => renderSrvServer(entry))}
          {byServer && renderSrvExternals(srvTree.externals)}
          {!mineOnly &&
            allTree.bare.length > 0 &&
            serverList(
              serverItems(
                [],
                allTree.bare,
                "mid",
                `以下服务器没有用户节点 · ${allTree.bare.length} 台`,
              ),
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
        {admin && (
          <SharedDeleteDialog
            server={sharedDeleting}
            onClose={() => setSharedDeleting(null)}
            onDeleted={() => void load()}
          />
        )}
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
        {flagFor && (
          <NodeFlagDialog
            key={flagFor.id}
            node={flagFor}
            onClose={() => setFlagFor(null)}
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
      {/* Plan 372 (plan 355): 页面底部补一段（同背景）— height 0 unless closing a
          group near the page bottom needs it; outside the space-y list. */}
      <div ref={lkFillerRef} aria-hidden="true" data-lk-filler="" />
    </AnimatedPage>
  );
}
