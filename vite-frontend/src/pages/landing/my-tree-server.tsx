import { NodeProblemKey, NodeServerGroup } from "./admin-groups";
import { Pill } from "./pill";
import { TreeExternalCard } from "./my-tree";

import {
  LandingNode,
  LandingServer,
  landingDate,
  landingGB,
  landingProtocolLabel,
  landingServerModeLabel,
} from "@/api/landing";
import { compareRegions, regionFlag, regionName } from "@/utils/region";

// Plan 333 — 我的节点 round 3. Levels: 地区 (or, admin 全部用户, 用户) →
// 服务器 → 节点 → 转发. Plan 339: the server card itself lives in
// my-tree-card.tsx (4 rows, ⚠ popover, 「⋯」 menu); grouping helpers here.

/**
 * When the user / admin 只看我的 list gets the 地区 layer: at least
 * `minServers` servers (granted-but-empty ones included) in at least
 * `minRegions` regions. Fewer = the flat server list (e.g. 2 servers).
 */
export const REGION_LAYER = { minServers: 4, minRegions: 2 } as const;

export const regionKeyOf = (region: string) => `region:${region || "none"}`;

export function regionLayerOn(regions: string[]): boolean {
  return (
    regions.length >= REGION_LAYER.minServers &&
    new Set(regions).size >= REGION_LAYER.minRegions
  );
}

/** One 地区 of the tree: its servers with nodes first, then the empty ones. */
export interface TreeRegion {
  key: string;
  region: string;
  withNodes: NodeServerGroup[];
  empty: NodeServerGroup[];
  nodeCount: number;
}

const byName = (a: NodeServerGroup, b: NodeServerGroup) =>
  a.name.localeCompare(b.name, "zh-CN") || a.serverId - b.serverId;

/** Same region order as the old 落地服务器 region groups (plan 286). */
export function groupServersIntoRegions(
  withNodes: NodeServerGroup[],
  empty: NodeServerGroup[],
): TreeRegion[] {
  const regions = new Map<string, TreeRegion>();
  const add = (group: NodeServerGroup, list: "withNodes" | "empty") => {
    const key = regionKeyOf(group.region);
    let region = regions.get(key);

    if (!region) {
      region = {
        key,
        region: group.region,
        withNodes: [],
        empty: [],
        nodeCount: 0,
      };
      regions.set(key, region);
    }
    region[list].push(group);
    region.nodeCount += group.nodes.length;
  };

  for (const group of withNodes) add(group, "withNodes");
  for (const group of empty) add(group, "empty");
  for (const region of regions.values()) {
    region.withNodes.sort(byName);
    region.empty.sort(byName);
  }

  return [...regions.values()].sort((a, b) =>
    compareRegions(a.region, b.region),
  );
}

/** Admin 全部用户: one user → their servers (with nodes) → nodes, + 外部节点. */
export interface TreeUser {
  key: string;
  userId: number;
  name: string;
  admin: boolean;
  servers: NodeServerGroup[];
  externals: TreeExternalCard[];
  nodeCount: number;
  used: number;
  problems: Map<NodeProblemKey, LandingNode[]>;
}

export const userKeyOf = (userId: number) => `user:${userId}`;
export const userServerKey = (userId: number, serverId: number) =>
  `user:${userId}/server:${serverId}`;
export const userExternalKey = (userId: number) => `user:${userId}/externals`;

export function groupTreeByUser(
  nodes: LandingNode[],
  servers: LandingServer[],
  externals: TreeExternalCard[],
  currentUserId: number,
  problemsOf: (node: LandingNode) => NodeProblemKey[],
): TreeUser[] {
  const byId = new Map(servers.map((server) => [server.id, server]));
  const users = new Map<number, TreeUser>();
  const userOf = (userId: number, name?: string, admin?: boolean) => {
    let user = users.get(userId);

    if (!user) {
      user = {
        key: userKeyOf(userId),
        userId,
        name: name || `用户 ${userId}`,
        admin: Boolean(admin) || userId === currentUserId,
        servers: [],
        externals: [],
        nodeCount: 0,
        used: 0,
        problems: new Map(),
      };
      users.set(userId, user);
    }
    if (admin) user.admin = true;

    return user;
  };

  for (const node of nodes) {
    const user = userOf(node.userId, node.userName, node.userAdmin);
    const key = userServerKey(node.userId, node.landingServerId);
    let group = user.servers.find((item) => item.key === key);

    if (!group) {
      const server = byId.get(node.landingServerId);

      group = {
        key,
        serverId: node.landingServerId,
        name:
          server?.name || node.serverName || `服务器 ${node.landingServerId}`,
        region: (server?.region || "").toUpperCase(),
        nodes: [],
        used: 0,
        problems: new Map(),
      };
      user.servers.push(group);
    }
    const used = (node.billedIn || 0) + (node.billedOut || 0);

    group.nodes.push(node);
    group.used += used;
    user.nodeCount += 1;
    user.used += used;
    for (const problem of new Set(problemsOf(node))) {
      for (const map of [group.problems, user.problems]) {
        map.set(problem, [...(map.get(problem) || []), node]);
      }
    }
  }
  for (const card of externals) {
    userOf(card.userId, card.userName).externals.push(card);
  }
  for (const user of users.values()) {
    user.servers.sort(
      (a, b) => compareRegions(a.region, b.region) || byName(a, b),
    );
  }
  // The signed-in admin first, then other admin accounts, then by name.
  const rank = (user: TreeUser) =>
    user.userId === currentUserId ? 0 : user.admin ? 1 : 2;

  return [...users.values()].sort(
    (a, b) =>
      rank(a) - rank(b) ||
      a.name.localeCompare(b.name, "zh-CN") ||
      a.userId - b.userId,
  );
}

// ------------------------------------------------------------- server row

/** The fork.179 card status pill: 在线 green, 离线 red, 已停用 slate. */
export function ServerStatusPill({ server }: { server: LandingServer }) {
  const disabled = server.status !== "active";
  const online = !disabled && Boolean(server.online);

  return (
    <span
      className="flex shrink-0"
      data-server-status={disabled ? "disabled" : online ? "online" : "offline"}
    >
      <Pill tone={disabled ? "slate" : online ? "green" : "red"}>
        {disabled ? "已停用" : online ? "在线" : "离线"}
      </Pill>
    </span>
  );
}

const DAY_MS = 86_400_000;

/** 可用至 shown on the row only when it is a real date ≤ 30 days away. */
export function availableSoon(server: LandingServer, now: number) {
  const until = server.availableUntil;

  if (!until || until - now > 30 * DAY_MS) return "";
  const days = Math.ceil((until - now) / DAY_MS);

  return days <= 0 ? "已过可用期" : `${days} 天后到期`;
}

/**
 * The server's facts in its 「⋯」 menu (plan 339; the old ⓘ). Admin:
 * 「全部用户已用」 = every user's nodes on the server (fork.180's 「计费流量」);
 * the card's own line counts only the viewer's nodes.
 */
export function serverInfoFacts(
  server: LandingServer,
  admin: boolean,
  cap?: { used: number; limit: number; pool?: string },
): [string, string][] {
  const facts: [string, string][] = [];
  const shared = server.source === "shared";
  const region = (server.region || "").toUpperCase();

  if (admin) {
    const mode = shared
      ? landingServerModeLabel(server.sharedCaps?.server_mode)
      : "";

    facts.push([
      "来源",
      server.chainOnly
        ? "链式出口（自动安装，不对用户开放）"
        : shared
          ? `妙妙屋共享${mode ? ` · 妙妙屋模式 ${mode}` : ""}`
          : "FLVX 自有落地",
    ]);
  }
  if (region)
    facts.push([
      "地区",
      [regionFlag(region), regionName(region)].filter(Boolean).join(" "),
    ]);
  facts.push([
    "计费",
    `${server.flowType === 2 ? "双向" : "单向"} · ${server.trafficRatio}×`,
  ]);
  facts.push([
    "出口",
    `${server.egressLabel || "直连"}${admin && server.egressRouted ? "（部分流量按规则走其他出站）" : ""}`,
  ]);
  const protocols = server.protocols || [];

  if (protocols.length)
    facts.push(["协议", protocols.map(landingProtocolLabel).join("、")]);
  if (admin) {
    const total = server.totalConnections ?? server.connections ?? 0;

    facts.push(["全部用户已用", `${landingGB(server.usedBytes)} GB`]);
    facts.push([
      "实时连接",
      server.inboundKnown
        ? `入站 ${server.inboundConnections ?? 0} / 总 ${total}`
        : `总 ${total}`,
    ]);
    facts.push([
      "节点",
      `全部用户共 ${server.nodeCount ?? 0} 个 · 每人最多 ${server.maxNodesPerUser}`,
    ]);
    if (!server.chainOnly && (server.chainNodeCount ?? 0) > 0)
      facts.push(["链式节点", `${server.chainNodeCount} 个`]);
  } else {
    facts.push([
      "我的节点",
      `${server.nodeCount ?? 0} 个${
        server.scanCreateBlocked
          ? " · 暂不能新建"
          : server.myRemaining === undefined
            ? ""
            : server.myRemaining === 0
              ? " · 已达上限"
              : ` · 还可创建 ${server.myRemaining}`
      }`,
    ]);
    if (cap && cap.limit > 0)
      facts.push([
        "本期流量",
        `${landingGB(cap.used)} / ${landingGB(cap.limit)} GB${cap.pool ? `（流量池「${cap.pool}」）` : ""}`,
      ]);
  }
  facts.push(["可用至", landingDate(server.availableUntil)]);

  return facts;
}

/** Why 创建节点 cannot be used here ("" = it can). */
export function createBlockReason(server: LandingServer, admin: boolean) {
  if (server.status !== "active") return "这台服务器已停用，暂不能创建节点";
  if (server.sharedAvailable === false)
    return "妙妙屋共享暂不可用，暂不能创建节点";
  if (!admin && server.scanCreateBlocked) return server.scanCreateBlocked;
  if (!admin && server.myRemaining === 0)
    return `已达上限：这台服务器每人最多 ${server.maxNodesPerUser} 个节点`;

  return "";
}

/** The blocked 「＋ 节点」 pill's own short label (why, ≤ 4 字: fits 360 px). */
export function createBlockShort(server: LandingServer, admin: boolean) {
  if (server.status !== "active") return "已停用";
  if (server.sharedAvailable === false) return "共享暂停";
  if (!admin && server.scanCreateBlocked) return "扫描禁用";
  if (!admin && server.myRemaining === 0) return "已达上限";

  return "";
}
