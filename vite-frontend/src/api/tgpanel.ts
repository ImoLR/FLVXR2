import type { UserQuotaBrief } from "@/api/traffic-stats";

import axios from "axios";

import Network from "./network";

import { extractApiErrorMessage } from "@/api/error-message";
import { getToken } from "@/utils/session";

// Plan 417 「TG 面板」: user ↔ Telegram binding and 「发送通知」.

export interface TgFeature {
  enabled: boolean;
  botUsername: string;
}

export interface TgLinkView {
  enabled: boolean;
  botUsername: string;
  userId: number;
  userName: string;
  bound: boolean;
  tgUsername?: string;
  tgName?: string;
  boundTime?: number;
  lastSeen?: number;
  /** 有一个还没用的绑定链接（链接本身不会再显示） */
  codeExpiresAt?: number;
  /** 第二轮：这个 Telegram 的「接收通知」（一个人所有账号共用） */
  notify?: boolean;
  /** 发通知时 Telegram 说对方屏蔽了机器人（他再给机器人发消息就清除） */
  blocked?: boolean;
}

export interface TgBindLink {
  link: string;
  /** 授权码 ABCD-2345（链接里也是它，可以直接发给机器人） */
  code: string;
  expiresAt: number;
  text: string;
}

export interface TgDirUser {
  id: number;
  name: string;
  roleId: number;
  status: number;
  /** ms，0 = 永久 */
  expTime?: number;
  bound: boolean;
  /** 接收通知（只看，管理员不能改） */
  notify?: boolean;
  blocked?: boolean;
  tgUserId?: number;
  tgUsername?: string;
  tgName?: string;
  boundTime?: number;
  lastSeen?: number;
}

export interface TgDirectory {
  users: TgDirUser[];
  servers: { id: number; name: string }[];
  enabled: boolean;
  botUsername: string;
}

export type TgRecipientMode = "all" | "servers" | "manual";

export interface TgTarget {
  tgUserId: number;
  tgUsername: string;
  tgName: string;
  users: TgDirUser[];
  /** 为什么现在发不了（空 = 将发送）；发送时每一条前面还会再查一次 */
  skip?: string;
  notify?: boolean;
}

export interface TgRecipients {
  targets: TgTarget[];
  unbound: TgDirUser[];
  /** 将发送 send 人 · 跳过 skip 人（含没绑定 TG 的账号） */
  send: number;
  skip: number;
}

export interface TgBroadcastResult {
  tgUserId: number;
  tgUsername: string;
  tgName: string;
  users: string[];
  state: "pending" | "sent" | "skipped" | "failed";
  error?: string;
  at?: number;
}

export interface TgBroadcastLog {
  id: number;
  createdTime: number;
  finishedAt: number;
  createdBy: string;
  mode: TgRecipientMode;
  text: string;
  hasImage: boolean;
  status: "sending" | "done" | "stopped";
  total: number;
  sent: number;
  failed: number;
  skipped?: number;
  includeExpired?: boolean;
  results: TgBroadcastResult[];
}

/** 第二轮「我的状态」(/tg) 一次拿全 */
/** Plan 419: one of the user's landing nodes (我的节点) — 本期已用 / 限额. */
export interface TgTrafficNode {
  id: number;
  name: string;
  used: number;
  /** 0 = 不限 */
  limit: number;
}

/** Plan 419: one 入口 / 落地 server row (= the 主页 「服务器流量」 numbers). */
export interface TgTrafficRow {
  kind: "node" | "landing";
  refId: number;
  name: string;
  entry?: boolean;
  landing?: boolean;
  used: number;
  /** 0 = 不限 */
  limit: number;
  exhausted?: boolean;
  poolName?: string;
  poolLimit?: number;
  poolUsed?: number;
  poolPaused?: boolean;
  /** 落地: the user's nodes there, most used first */
  nodes?: TgTrafficNode[];
}

export interface TgTraffic {
  /** YYYY-MM-DD; "" = never resets */
  periodStart: string;
  nextReset: string;
  entries: TgTrafficRow[];
  landings: TgTrafficRow[];
  nodeCount: number;
  hiddenEntries?: number;
  hiddenLandings?: number;
}

export interface TgStatus {
  /** plan 419 (absent on older panels) */
  traffic?: TgTraffic;
  user: {
    id: number;
    name: string;
    roleId: number;
    status: number;
    expTime: number;
    expired: boolean;
    flowGb: number;
    inFlow: number;
    outFlow: number;
    resetDay: number;
  };
  subEnabled: boolean;
  subs: { id: number; name: string; token: string; format: string }[];
  forwards: {
    total: number;
    running: number;
    offline: number;
    paused: number;
    abnormal: number;
  };
  landings: {
    total: number;
    online: number;
    offline: number;
    disabled: number;
  };
  tg: {
    enabled: boolean;
    botUsername: string;
    bound: boolean;
    tgUsername?: string;
    tgName?: string;
    notify: boolean;
    blocked?: boolean;
  };
  admin?: {
    boundAccounts: number;
    people: number;
    notifyOff: number;
    blocked: number;
  };
}

export const getTgStatus = () => Network.post<TgStatus>("/tg/status", {});

/** Plan 419 r3 「线路状态」: hop / link / line states. */
export type TgLineState = "ok" | "warn" | "down" | "unknown" | "paused";

export interface TgLineHop {
  role: "entry" | "relay" | "landing";
  /** landing: panel = a 落地 node of the panel, own = the user's own target */
  kind?: "panel" | "own";
  name: string;
  /** panel landing: the node's name */
  sub?: string;
  nodes: { name: string; status: TgLineState }[];
  status: TgLineState;
  /** index into servers (landing hops), -1 = none */
  server: number;
}

export interface TgLineLink {
  status: TgLineState;
  ms?: number;
  /** 诊断 only, % */
  loss?: number;
}

export interface TgLine {
  id: number;
  name: string;
  state: "running" | "paused" | "abnormal";
  status: TgLineState;
  /** the whole path, only when every link is known */
  ms?: number;
  /** one plain sentence (none when fine) */
  note?: string;
  hops: TgLineHop[];
  /** links[i] = hops[i] → hops[i+1] */
  links: TgLineLink[];
  /** 诊断 offered */
  diag: boolean;
  diagnosed?: boolean;
  at?: number;
}

export interface TgLineServer {
  key: string;
  name: string;
  role: "entry" | "landing" | "both";
  online: boolean;
  cpu: number | null;
  mem: number | null;
  /** bytes/s */
  rx: number | null;
  tx: number | null;
  /** round 4: the 监控 整机连接 — the whole machine (every user), null =
   *  unknown; the 整机兜底 cap (null = none / off); refusing new ones now */
  conns: number | null;
  connCap: number | null;
  connFull?: boolean;
}

/** Round 4b 「我的节点」: one of the user's landing nodes as the panel sees
 *  it (server / Core / config state; the user → node hop is not tested). */
export interface TgMyNode {
  id: number;
  name: string;
  /** protocol label: SS2022 / VLESS Reality / AnyTLS … */
  protocol: string;
  /** 「仅中转」: 禁止大陆直连 covers the node */
  relayOnly?: boolean;
  /** index into servers */
  server: number;
  status: TgLineState;
  /** one plain reason, absent = 正常 */
  reason?: string;
  inUse: boolean;
  /** live client connections / online IPs / ↑+↓ bytes/s (absent = unknown) */
  conns?: number;
  onlineIps?: number;
  rate?: number;
  /** 本期已用 / the node's limit (0 = 不限), as 我的状态 */
  used: number;
  limit: number;
}

export interface TgLines {
  generatedAt: number;
  refreshMs: number;
  lines: TgLine[];
  servers: TgLineServer[];
  /** round 4b (absent from an older panel) */
  nodes?: TgMyNode[];
}

/** Short timeout: the page asks again every few seconds while visible. */
export const getTgLines = (signal?: AbortSignal) =>
  Network.post<TgLines>("/tg/lines", {}, { timeout: 10000, signal });

// ─── Plan 445: the admin's read-only view of a user's pages ───────────

/** One row of the 「查看用户」 list (non-admin users, most recently active
 *  first). */
export interface TgViewUser extends UserQuotaBrief {
  id: number;
  /** login name */
  name: string;
  status: number;
  expTime: number;
  /** latest day with traffic, YYYYMMDD (UTC+8); absent = none kept */
  lastDay?: number;
}

/** 线路状态 of the viewed user (+ who it is; 诊断 always off). */
export interface TgViewLines extends TgLines {
  user: { id: number; name: string };
}

export const getTgViewUsers = () =>
  Network.post<{ users: TgViewUser[] }>("/tg/admin/view/users", {});

export const getTgViewStatus = (userId: number) =>
  Network.post<TgStatus>("/tg/admin/view/status", { userId });

export const getTgViewLines = (userId: number, signal?: AbortSignal) =>
  Network.post<TgViewLines>(
    "/tg/admin/view/lines",
    { userId },
    { timeout: 10000, signal },
  );

/** The existing per-forward 诊断 (owner only; once per 10 s per line; the
 *  panel gives up after 2 minutes). */
export const diagnoseTgLine = (id: number) =>
  Network.post<TgLine>("/tg/lines/diagnose", { id }, { timeout: 130000 });

/** 自己的「接收通知」（管理员也不能改别人的） */
export const setTgNotify = (on: boolean) =>
  Network.post<TgLinkView>("/tg/notify", { on });

/** 发送通知被跳过 / 失败的原因 → 管理员看得懂的一行 */
export function tgResultLabel(r: Pick<TgBroadcastResult, "state" | "error">) {
  if (r.state === "sent") return "已发送";
  if (r.state === "pending") return "等待发送";
  if (r.state === "skipped") return `跳过：${r.error || "不符合条件"}`;

  return `发送失败（${r.error || "未知原因"}）`;
}

export const getTgFeature = () => Network.post<TgFeature>("/tg/feature", {});

/** userId 不填 = 自己（管理员可以填任何用户） */
export const getTgLink = (userId?: number) =>
  Network.post<TgLinkView>("/tg/link/status", userId ? { userId } : {});

export const newTgBindLink = (userId?: number) =>
  Network.post<TgBindLink>("/tg/link/code", userId ? { userId } : {});

export const unbindTg = (userId?: number) =>
  Network.post<TgLinkView>("/tg/link/unbind", userId ? { userId } : {});

export const getTgDirectory = () =>
  Network.post<TgDirectory>("/tg/admin/directory", {});

export const getTgRecipients = (body: {
  mode: TgRecipientMode;
  serverIds?: number[];
  userIds?: number[];
  includeExpired?: boolean;
}) => Network.post<TgRecipients>("/tg/admin/recipients", body);

export const getTgBroadcasts = () =>
  Network.post<{ logs: TgBroadcastLog[]; running: boolean }>(
    "/tg/admin/broadcast/list",
    {},
  );

// Multipart (text + optional image): Network.post always sends JSON, so this
// one goes through axios directly (the browser sets the boundary).
export const sendTgBroadcast = async (
  form: FormData,
): Promise<{
  code: number;
  msg: string;
  data: { id: number; total: number; unbound: TgDirUser[] } | null;
}> => {
  const token = getToken();

  try {
    const res = await axios.post("tg/admin/broadcast", form, {
      timeout: 60000,
      withCredentials: true,
      headers: token ? { Authorization: token } : {},
    });

    return res.data;
  } catch (error) {
    return { code: -1, msg: extractApiErrorMessage(error), data: null };
  }
};
