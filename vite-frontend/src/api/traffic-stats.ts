import Network from "./network";

// Plan 212: 主页 traffic cards. Imported only by the lazy card chunks.

export interface ServerTrafficRow {
  serverKind: "node" | "landing";
  serverRefId: number;
  serverName: string;
  entry: boolean;
  landing: boolean;
  usedIn: number;
  usedOut: number;
  /** 0 = 不限 */
  limitBytes: number;
  exhausted: boolean;
  poolName?: string;
  /** Plan 339 r3: the 流量池 the server is in (0 / absent = 不限). */
  poolLimitBytes?: number;
  poolUsedIn?: number;
  poolUsedOut?: number;
  /** the pool is used up (every server in it is paused) */
  poolPaused?: boolean;
}

/** Plan 339 r3 (admin 我的节点 「全部用户」): one owner on one landing server. */
export interface LandingOwnerTrafficRow extends ServerTrafficRow {
  userId: number;
  landingServerId: number;
}

export interface ServerTrafficView {
  resetDay: number;
  /** YYYY-MM-DD; "" = the user's traffic never resets (one period) */
  periodStart: string;
  nextReset: string;
  servers: ServerTrafficRow[];
}

// Plan 212 fix: rankings list only 入口 and 落地 servers.
export type TrafficRole = "entry" | "landing";

export interface TrafficRankItem {
  userId?: number;
  user?: string;
  serverKind?: "node" | "landing";
  serverRefId?: number;
  roles?: TrafficRole[];
  name: string;
  deleted?: boolean;
  in: number;
  out: number;
}

export type TrafficWindowKey = "today" | "week" | "month";

export interface TrafficWindow {
  key: TrafficWindowKey;
  from: string;
  to: string;
  partial: boolean;
  users: TrafficRankItem[];
  servers: TrafficRankItem[];
}

export interface TrafficRankingView {
  /** unix ms when the daily statistics started */
  since: number;
  windows: TrafficWindow[];
  /** Plan 445: user id → 总额 (row tags); absent when unreadable */
  quotas?: Record<string, UserQuotaBrief>;
}

/** Plan 445: one user's account total + used-up server quotas (the same
 *  numbers as his TG 我的状态). */
export interface UserQuotaBrief {
  /** 99999 = 不限 */
  flowGb: number;
  /** in + out bytes */
  used: number;
  /** day of month, 0 = 不归零 */
  resetDay: number;
  /** servers shown 已用完 / 流量池已用完 */
  exhausted?: number;
}

export interface UserTrafficSplitView {
  userId: number;
  user: string;
  name: string;
  from: string;
  to: string;
  in: number;
  out: number;
  servers: TrafficRankItem[];
}

export const getServerTraffic = () =>
  Network.post<ServerTrafficView>("/traffic/servers", {});

export const getLandingUsersTraffic = () =>
  Network.post<{ rows: LandingOwnerTrafficRow[] }>(
    "/traffic/landing-users",
    {},
  );

export const getTrafficRanking = () =>
  Network.post<TrafficRankingView>("/traffic/ranking", {});

export const getUserTrafficSplit = (userId: number, window: TrafficWindowKey) =>
  Network.post<UserTrafficSplitView>("/traffic/ranking/user", {
    userId,
    window,
  });
