import type { ServerCap } from "./my-tree-card";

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
import {
  formatHandshakeBytes,
  hasHandshake,
} from "@/components/reality-handshake-tip";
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

// Plan 448: admin 全部用户 「按服务器」 = 服务器 → 用户 → 节点 (+ one 外部节点
// group → 用户 → cards). Two lk-accordion levels only, so no 地区 layer: the
// servers are one flat list (地区 → name), the flag sits on the row.

/** One user's nodes on one server (按服务器 mid level). */
export interface TreeServerUser {
  key: string;
  userId: number;
  name: string;
  admin: boolean;
  /** the user's nodes here (key = `key`) */
  group: NodeServerGroup;
}

/** One server with every user's nodes on it (按服务器 top level). */
export interface TreeServer {
  key: string;
  serverId: number;
  /** every user's nodes here (key = `server:<id>`, problems of all users) */
  group: NodeServerGroup;
  users: TreeServerUser[];
}

/** One user's 外部节点 (按服务器 「外部节点」 group). */
export interface TreeExternalUser {
  key: string;
  userId: number;
  name: string;
  admin: boolean;
  cards: TreeExternalCard[];
}

export const BYSRV_EXTERNALS_KEY = "bysrv:externals";
export const bysrvServerKey = (serverId: number) => `bysrv:server:${serverId}`;
export const bysrvUserKey = (serverId: number, userId: number) =>
  `bysrv:server:${serverId}/user:${userId}`;
export const bysrvExternalUserKey = (userId: number) =>
  `bysrv:externals/user:${userId}`;

export function groupTreeByServer(
  nodes: LandingNode[],
  servers: LandingServer[],
  externals: TreeExternalCard[],
  currentUserId: number,
  problemsOf: (node: LandingNode) => NodeProblemKey[],
): { servers: TreeServer[]; externals: TreeExternalUser[] } {
  const byId = new Map(servers.map((server) => [server.id, server]));
  const result = new Map<number, TreeServer>();
  const admins = new Set<number>([currentUserId]);
  const names = new Map<number, string>();
  const emptyGroup = (
    key: string,
    serverId: number,
    name: string,
    region: string,
  ): NodeServerGroup => ({
    key,
    serverId,
    name,
    region,
    nodes: [],
    used: 0,
    problems: new Map(),
  });
  const add = (group: NodeServerGroup, node: LandingNode, keys: string[]) => {
    group.nodes.push(node);
    group.used += (node.billedIn || 0) + (node.billedOut || 0);
    for (const problem of keys as NodeProblemKey[])
      group.problems.set(problem, [
        ...(group.problems.get(problem) || []),
        node,
      ]);
  };

  for (const node of nodes) {
    if (node.userAdmin) admins.add(node.userId);
    if (node.userName && !names.has(node.userId))
      names.set(node.userId, node.userName);
  }
  for (const node of nodes) {
    const serverId = node.landingServerId;
    let entry = result.get(serverId);

    if (!entry) {
      const server = byId.get(serverId);
      const name = server?.name || node.serverName || `服务器 ${serverId}`;
      const region = (server?.region || "").toUpperCase();

      entry = {
        key: bysrvServerKey(serverId),
        serverId,
        group: emptyGroup(`server:${serverId}`, serverId, name, region),
        users: [],
      };
      result.set(serverId, entry);
    }
    const userKey = bysrvUserKey(serverId, node.userId);
    let user = entry.users.find((item) => item.key === userKey);

    if (!user) {
      user = {
        key: userKey,
        userId: node.userId,
        name: names.get(node.userId) || `用户 ${node.userId}`,
        admin: admins.has(node.userId),
        group: emptyGroup(
          userKey,
          serverId,
          entry.group.name,
          entry.group.region,
        ),
      };
      entry.users.push(user);
    }
    const problems = [...new Set(problemsOf(node))];

    add(entry.group, node, problems);
    add(user.group, node, problems);
  }
  // Same order as 按用户 inside a server: the signed-in admin, other admin
  // accounts, then by name (landing.tsx puts users with problems first).
  const rank = (user: { userId: number; admin: boolean }) =>
    user.userId === currentUserId ? 0 : user.admin ? 1 : 2;
  const byUser = (
    a: { userId: number; admin: boolean; name: string },
    b: { userId: number; admin: boolean; name: string },
  ) =>
    rank(a) - rank(b) ||
    a.name.localeCompare(b.name, "zh-CN") ||
    a.userId - b.userId;

  for (const entry of result.values()) entry.users.sort(byUser);
  const extUsers = new Map<number, TreeExternalUser>();

  for (const card of externals) {
    let user = extUsers.get(card.userId);

    if (!user) {
      user = {
        key: bysrvExternalUserKey(card.userId),
        userId: card.userId,
        name: card.userName || names.get(card.userId) || `用户 ${card.userId}`,
        admin: admins.has(card.userId),
        cards: [],
      };
      extUsers.set(card.userId, user);
    }
    user.cards.push(card);
  }

  return {
    servers: [...result.values()].sort(
      (a, b) =>
        compareRegions(a.group.region, b.group.region) ||
        byName(a.group, b.group),
    ),
    externals: [...extUsers.values()].sort(byUser),
  };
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
 * the card's traffic chip (plan 339 r3) shows the owner's own 本期 number.
 */
export function serverInfoFacts(
  server: LandingServer,
  admin: boolean,
  cap?: ServerCap,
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
    // Plan 422: the Reality handshake part of it (already counted).
    if (hasHandshake(server.handshakeIn, server.handshakeOut))
      facts.push([
        "其中 Reality 握手",
        `↑${formatHandshakeBytes(server.handshakeIn ?? 0)} ↓${formatHandshakeBytes(server.handshakeOut ?? 0)}（已计入）`,
      ]);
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
    if (cap)
      facts.push([
        "本期流量",
        `${landingGB(cap.used)} GB${cap.limit > 0 ? ` / ${landingGB(cap.limit)} GB` : " · 不限"}`,
      ]);
    if (cap?.pool)
      facts.push([
        "流量池",
        `「${cap.pool.name}」${landingGB(cap.pool.used)} GB${cap.pool.limit > 0 ? ` / ${landingGB(cap.pool.limit)} GB` : " · 不限"}${cap.pool.paused ? " · 已用完" : ""}`,
      ]);
  }
  facts.push(["可用至", landingDate(server.availableUntil)]);

  return facts;
}
