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
}

export interface TgBindLink {
  link: string;
  expiresAt: number;
  text: string;
}

export interface TgDirUser {
  id: number;
  name: string;
  roleId: number;
  status: number;
  bound: boolean;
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
}

export interface TgRecipients {
  targets: TgTarget[];
  unbound: TgDirUser[];
}

export interface TgBroadcastResult {
  tgUserId: number;
  tgUsername: string;
  tgName: string;
  users: string[];
  state: "pending" | "sent" | "failed";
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
  results: TgBroadcastResult[];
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
