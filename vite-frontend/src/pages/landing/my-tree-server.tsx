import type { ReactNode } from "react";
import type { ChipLineItem } from "./server-card";

import { ChevronDown, Info } from "lucide-react";

import { NODE_PROBLEMS, NodeProblemKey, NodeServerGroup } from "./admin-groups";
import { EgressPill, Pill } from "./pill";
import { TreeExternalCard } from "./my-tree";

import {
  LandingNode,
  LandingServer,
  landingCreatableProtocols,
  landingDate,
  landingGB,
  landingProtocolLabel,
  landingServerModeLabel,
} from "@/api/landing";
import {
  Dropdown,
  DropdownMenu,
  DropdownTrigger,
} from "@/shadcn-bridge/heroui/dropdown";
import { compareRegions, regionFlag, regionName } from "@/utils/region";

// Plan 333 — 我的节点 round 3. Levels: 地区 (or, admin 全部用户, 用户) →
// 服务器 → 节点 → 转发. The server row only carries what is informative
// (出站 when not plain 直连, 倍率 ≠ 1×, 单向, 妙妙屋共享, problems); the rest
// (来源, 计费, 协议, 流量, 连接, 每人最多, 可用至 …) sits behind the row's ⓘ.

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

/** Billing chip text: only 单向 and / or a ratio ≠ 1×. */
function billingText(server: LandingServer) {
  const oneWay = server.flowType !== 2;
  const ratio = Number(server.trafficRatio ?? 1);
  const parts = [
    ...(oneWay ? ["单向"] : []),
    ...(ratio !== 1 ? [`${ratio}×`] : []),
  ];

  return parts.join(" · ");
}

/** The informative chips of a server row (problems pinned first). */
export function serverRowChips(
  server: LandingServer,
  admin: boolean,
  problems: Map<NodeProblemKey, LandingNode[]>,
  now: number,
  /** card: 计费 and 可用至 go to the card's fact grid instead. */
  { facts = false }: { facts?: boolean } = {},
): ChipLineItem[] {
  const items: ChipLineItem[] = [];
  const pill = (
    key: string,
    tone: Parameters<typeof Pill>[0]["tone"],
    text: string,
    title: string,
    options: { pin?: boolean; short?: string } = {},
  ) =>
    items.push({
      key,
      label: title,
      pin: options.pin,
      node: (
        <Pill title={title} tone={tone}>
          {text}
        </Pill>
      ),
      short: options.short ? (
        <Pill title={title} tone={tone}>
          {options.short}
        </Pill>
      ) : undefined,
    });

  if (admin) {
    if (server.egress?.coreUpgradeRequired)
      pill(
        "core-upgrade",
        "amber",
        "Core 待升级",
        "落地 Core 待升级：新版落地 Core 已下载，在「设置」里确认重启一次后生效",
        { pin: true },
      );
    if (server.egress?.state === "error")
      pill("egress-error", "red", "路由应用失败", "出站与路由应用失败", {
        pin: true,
      });
    if (server.egress?.state === "restart_required")
      pill("egress-restart", "amber", "路由待重启", "出站与路由待重启生效", {
        pin: true,
      });
  }
  for (const { key, tone, label } of NODE_PROBLEMS) {
    const list = problems.get(key);

    if (!list?.length) continue;
    pill(
      `problem-${key}`,
      tone,
      `${label} ${list.length}`,
      `${label}：${list.map((node) => node.name).join("、")}`,
      { pin: true },
    );
  }
  const soon = facts ? "" : availableSoon(server, now);

  if (soon)
    pill(
      "available",
      "amber",
      soon,
      `服务器可用至 ${landingDate(server.availableUntil)}`,
      { pin: true },
    );
  const egress = server.egressLabel || "直连";

  // Round 2: the solid blue 出站 pill. Header rows: only when not plain 直连
  // (round 1); the empty-server card always says what the outbound is.
  if (facts || egress !== "直连") {
    const title = `出站：${egress}${admin && server.egressRouted ? "（部分流量按规则走其他出站）" : ""}`;

    items.push({
      key: "egress",
      label: title,
      node: <EgressPill label={egress} title={title} />,
    });
  }
  const billing = facts ? "" : billingText(server);

  if (billing)
    pill(
      "billing",
      "purple",
      billing,
      `计费：${server.flowType === 2 ? "双向" : "单向"} · 倍率 ${server.trafficRatio}×`,
    );
  if (admin && server.source === "shared")
    pill("source", "purple", "妙妙屋共享", "来源：妙妙屋共享", {
      short: "共享",
    });
  if (admin && server.chainOnly) {
    const n = server.chainNodeCount ?? 0;

    pill(
      "chain",
      "purple",
      n ? `链式 · ${n}` : "链式",
      `自动安装，只承载「我的外部节点」线路机加速，不对用户开放；在服务器页「启用为落地」可转为公开落地${n ? `；链式出口 ${n} 个` : ""}`,
    );
  }

  return items;
}

/**
 * The empty-server card's fact grid (round 2: always the same 4 cells, so
 * every card reads alike): 计费 · 还可创建 (users) / 全部用户节点 (admin) ·
 * 可用至 (date or 永久) · 地区. No traffic / connections — those belong to a
 * node and show once one exists.
 */
export function serverCardFacts(
  server: LandingServer,
  admin: boolean,
  region: string,
): { key: string; label: string; value: string; tone?: "warn" | "danger" }[] {
  const facts: {
    key: string;
    label: string;
    value: string;
    tone?: "warn" | "danger";
  }[] = [
    {
      key: "billing",
      label: "计费",
      value: `${server.flowType === 2 ? "双向" : "单向"} · ${server.trafficRatio ?? 1}×`,
    },
  ];

  if (admin) {
    if (!server.chainOnly)
      facts.push({
        key: "remaining",
        label: "全部用户节点",
        value: `${server.nodeCount ?? 0} 个 · 每人最多 ${server.maxNodesPerUser}`,
      });
  } else if (server.scanCreateBlocked)
    facts.push({
      key: "remaining",
      label: "还可创建",
      value: "暂不能新建",
      tone: "danger",
    });
  else if (server.myRemaining !== undefined)
    facts.push(
      server.myRemaining === 0
        ? {
            key: "remaining",
            label: "还可创建",
            value: "已达上限",
            tone: "warn",
          }
        : {
            key: "remaining",
            label: "还可创建",
            value: `${server.myRemaining} 个`,
          },
    );
  facts.push({
    key: "until",
    label: "可用至",
    value: server.availableUntil ? landingDate(server.availableUntil) : "永久",
    ...(server.availableUntil && server.availableUntil < Date.now()
      ? { tone: "danger" as const }
      : {}),
  });
  facts.push({
    key: "region",
    label: "地区",
    value: [regionFlag(region), regionName(region)].filter(Boolean).join(" "),
  });

  return facts;
}

/** Card label of a protocol: short, but 「VLESS Reality」 stays readable. */
const cardProtocolLabel = (protocol: string) =>
  protocol === "vless_reality_vision"
    ? "VLESS Reality"
    : protocol === "vless_enc"
      ? "VLESS Enc"
      : landingProtocolLabel(protocol);

/**
 * Round 2: the protocols this user can pick on the server (same list as the
 * 创建节点 dialog), one pink pill each; more than 4 → the first 4 + 「+N」
 * (tap / click lists them all).
 */
export function ServerProtocolPills({ server }: { server: LandingServer }) {
  const list = landingCreatableProtocols(server);

  if (!list.length)
    return (
      <p className="text-xs text-default-400" data-server-protocols="">
        暂无（服务器暂不可用）
      </p>
    );
  const shown = list.slice(0, 4);
  const rest = list.slice(4);

  return (
    <div
      className="flex min-w-0 flex-wrap items-center gap-1"
      data-server-protocols={list.join(",")}
    >
      {shown.map((protocol) => (
        <Pill key={protocol} title={landingProtocolLabel(protocol)} tone="pink">
          {cardProtocolLabel(protocol)}
        </Pill>
      ))}
      {rest.length > 0 && (
        <Dropdown>
          <DropdownTrigger>
            <button
              aria-label={`另外 ${rest.length} 种协议：${rest.map(landingProtocolLabel).join("、")}`}
              className="inline-flex shrink-0 items-center gap-0.5 whitespace-nowrap rounded-full bg-pink-500/10 px-2 text-xs font-semibold leading-[18px] text-pink-700 hover:bg-pink-500/20 dark:bg-pink-400/15 dark:text-pink-300"
              data-server-protocols-more=""
              title={list.map(landingProtocolLabel).join("、")}
              type="button"
            >
              +{rest.length} 种
              <ChevronDown aria-hidden className="h-3 w-3" />
            </button>
          </DropdownTrigger>
          <DropdownMenu aria-label="可选协议">
            <div className="flvx-landing max-w-[80vw] space-y-1.5 p-2">
              <p className="text-xs text-default-500">
                可选协议（{list.length}）
              </p>
              <div className="flex flex-wrap gap-1">
                {list.map((protocol) => (
                  <Pill key={protocol} tone="pink">
                    {landingProtocolLabel(protocol)}
                  </Pill>
                ))}
              </div>
            </div>
          </DropdownMenu>
        </Dropdown>
      )}
    </div>
  );
}

/** The facts the row no longer prints (admin: everything the old card had). */
export function serverInfoFacts(
  server: LandingServer,
  admin: boolean,
): [string, string][] {
  const facts: [string, string][] = [];
  const shared = server.source === "shared";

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
  facts.push([
    "计费",
    `${server.flowType === 2 ? "双向" : "单向"} · ${server.trafficRatio}×`,
  ]);
  facts.push([
    "出站",
    `${server.egressLabel || "直连"}${admin && server.egressRouted ? "（部分流量按规则走其他出站）" : ""}`,
  ]);
  const protocols = server.protocols || [];

  if (protocols.length)
    facts.push(["协议", protocols.map(landingProtocolLabel).join("、")]);
  if (admin) {
    const total = server.totalConnections ?? server.connections ?? 0;

    facts.push(["计费流量", `${landingGB(server.usedBytes)} GB`]);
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
  }
  facts.push(["可用至", landingDate(server.availableUntil)]);

  return facts;
}

/** ⓘ on the server row: the facts above in a small menu (tap / click). */
export function ServerInfoButton({
  server,
  admin,
}: {
  server: LandingServer;
  admin: boolean;
}) {
  const facts = serverInfoFacts(server, admin);

  return (
    <Dropdown placement="bottom-end">
      <DropdownTrigger>
        <button
          aria-label={`服务器信息：${server.name}`}
          className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-slate-500/10 text-slate-600 hover:bg-slate-500/20 dark:bg-slate-400/15 dark:text-slate-300"
          data-server-info=""
          title="服务器信息"
          type="button"
        >
          <Info size={15} />
        </button>
      </DropdownTrigger>
      <DropdownMenu>
        <div
          className="flvx-landing w-[min(20rem,86vw)] p-2.5"
          data-server-info-panel=""
        >
          <p className="mb-1.5 truncate text-sm font-bold">{server.name}</p>
          <dl className="grid grid-cols-[4.5rem_minmax(0,1fr)] gap-x-2 gap-y-1 text-xs">
            {facts.map(([label, value]) => (
              <InfoFact key={label} label={label} value={value} />
            ))}
          </dl>
        </div>
      </DropdownMenu>
    </Dropdown>
  );
}

function InfoFact({ label, value }: { label: string; value: ReactNode }) {
  return (
    <>
      <dt className="text-default-500">{label}</dt>
      <dd className="min-w-0 break-words text-foreground">{value}</dd>
    </>
  );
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

/** Round 2: the blocked 创建节点 button's own short label (why, in 2–5 字). */
export function createBlockShort(server: LandingServer, admin: boolean) {
  if (server.status !== "active") return "已停用";
  if (server.sharedAvailable === false) return "共享暂不可用";
  if (!admin && server.scanCreateBlocked) return "扫描禁用";
  if (!admin && server.myRemaining === 0) return "已达上限";

  return "";
}
