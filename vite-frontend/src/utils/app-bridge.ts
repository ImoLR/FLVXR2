import type { LkWarmStats } from "@/pages/leikwan/panel/warm-ms";
// Plan 294 / 297: the im.gamer Android App bridge (contract:
// docs/panel-app-bridge.md, the same file lives in the Android repo).
//
// App vs browser is decided by the injected bridge object, never by the
// User-Agent: the App injects `window.panelApp` (androidx.webkit
// addWebMessageListener, allowed origin = exactly the saved panel origin) into
// the panel's main frame only. Browsers (desktop or phone) never have it, so
// every App-only piece (手机本地, the App nav) stays hidden there.
//
// Plan 297: the page is the web page (fork.162) plus one entry 「手机本地」.
// Which entry THIS phone uses is the App's own choice (getEntry / setEntry,
// "local" | "server"); it is never written to the server grant, so the
// server 主入口 keeps serving the user's other devices.
//
// Plan 415 (App 1.0.15-panel): the App shows the whole panel (the same menu
// and pages as a phone browser for that account); 利群汇聚 stays the App's
// start page for admins and users who have it. The 商家账号 dialog's 「连接」
// only checks the account (credentials.verified, feature "credVerify").
//
// Wire format: JSON strings both ways, protocol version 1.
//   page → App   {"v":1,"id":7,"method":"connect","params":{}}
//   App → page   {"v":1,"id":7,"ok":true,"result":{…}} | {"v":1,"id":7,"ok":false,"error":{"code":"…","message":"…"}}
//   App → page   {"v":1,"event":"state","data":PhoneState}   (push, no id)

import { useEffect, useState } from "react";

export const APP_BRIDGE_VERSION = 1;

/** One LeiKwan forward as the phone's local client runs it. */
export interface PhoneForward {
  forwardId: number;
  /** vendor name / route of the forward, when the core knows it */
  name?: string;
  route?: string;
  /** local listen port on 127.0.0.1 (= the vendor port, no offset) */
  localPort: number;
  /** ready = listening and has a lease; connecting; failed (see reason); off = not started on the phone */
  state: "ready" | "connecting" | "failed" | "off";
  /** Chinese, user-facing (connect failure, port in use …) */
  reason?: string;
  /** 预热池 for this forward: true on, false off / auto-off, null = not supported */
  warm?: boolean | null;
  /** native UDP on this forward */
  udp?: boolean;
  /** Plan 301 (1.0.10-panel): what runs in front of the core on that port */
  protect?: "logswitch" | "warm" | "off";
  /** 日志快切: new connections go to the 备线 now */
  switched?: boolean;
  /** a 备线 is set for it (from the phone plan) */
  backup?: boolean;
  /**
   * Plan 310 r3 (panel side ready; needs an App that fills it): the phone
   * client's own 全程 from its status (the core's active_udp / latest_tcp,
   * read like the panel's 诊断 — NO handshake). The 手机本地 rows show
   * 本机 → 落地 = this (UDP) + the panel's 专线出口 → 落地; absent → no tag.
   */
  total?: { source: "udp" | "tcp"; rttMs: number; ageS: number; loss?: number };
  /**
   * Plan 395 (1.0.12-panel, feature "warmms"): this forward's 预热池 window
   * of the last hour, kept by the App's engine (warm / miss / dead streams,
   * 现连 = median of the core's own latest_tcp readings) — same object as the
   * 利群 front's warm-ms.json; the page turns it into 「📱 预热 −N ms」
   * (pages/leikwan/panel/warm-ms.ts). Absent = older App or no pool.
   */
  warmStats?: LkWarmStats;
}

export interface PhoneState {
  /** idle = 未连接; partial = some forwards ready, some not */
  connection:
    | "idle"
    | "connecting"
    | "connected"
    | "partial"
    | "failed"
    | "disconnecting";
  /** the local link's service is running (断开 available; also while it retries) */
  running?: boolean;
  /** Chinese stage text while connecting (读取账号 / 连接商家 / …) */
  stage?: string;
  ready: number;
  total: number;
  /** last failure, Chinese (shown on the red tile and in the drawer) */
  error?: string;
  /** short machine code of the failure (diag code) */
  errorCode?: string;
  startedAt?: number;
  updatedAt: number;
  forwards: PhoneForward[];
  /**
   * Plan 297: this phone's entry — "local" = 手机本地 (picked in 换主入口,
   * stored in the App only), "server" = the grant's 主入口 (default).
   */
  entry: PhoneEntry;
  /** 「打开 App 自动连接」 (default off since plan 297; per phone) */
  autoConnect: boolean;
  /** why auto-connect did not run, Chinese (e.g. 电池没设成无限制) */
  autoConnectBlocked?: string;
  warm: { on: boolean; supported: boolean };
  /** hint = the phone brand's own extra switch (Chinese), when known */
  battery: { unrestricted: boolean; hint?: string };
  /**
   * 客户端 ID / Agent Token entered on the phone (never sent to the panel);
   * set = those two are saved (what a connect needs).
   * Plan 415 (1.0.15-panel, "credVerify", ADDENDUM-1): the App's dialog holds
   * three keys — 客户端 ID, Agent Token and the 转发管理 API 令牌 (only
   * apiTokenSaved reaches the page, never the token); verified = the dialog's
   * 「连接」 checked all three (a real connect does not set it); failure = why
   * the last check of these keys did not pass (code names the key:
   * bad_client_id / bad_agent_token / bad_api_token). verifiedAt / forwards
   * are the App's own (internal, never shown: the page shows 「已认证」 only).
   * Older Apps send set + hint only.
   */
  credentials: {
    set: boolean;
    clientIdHint?: string;
    verified?: boolean;
    apiTokenSaved?: boolean;
    verifiedAt?: number;
    forwards?: number;
    failure?: { code: string; message: string; at: number };
  };
  /** run log size (bytes, ≤ 2 MiB) */
  logBytes: number;
  /** Plan 301: the phone plan the App runs with (null = none, 预热池 only) */
  plan?: { ref: string; updatedAt: number; forwards: number } | null;
}

export type PhoneEntry = "local" | "server";

/**
 * Plan 415: the editCredentials answer. Every App: saved (保存 / 连接 pressed).
 * 1.0.15-panel ("credVerify"): verified, or code + message (the check of the
 * three keys did not pass; the keys stay saved; the message names the key),
 * changed = other keys than before.
 */
export interface CredReply {
  saved?: boolean;
  verified?: boolean;
  changed?: boolean;
  code?: string;
  message?: string;
}

export interface AppInfo {
  app: { name: string; version: string; versionCode: number; flavor: string };
  core: { version: string; agentVersion?: string };
  /** Plan 396 (1.0.13-panel, "phonelocal"): id = stable random install id */
  device: { name: string; id?: string };
  bridge: number;
  /** panel origin the App is locked to */
  origin: string;
  /** reserved calls the App knows but does not implement yet (v0: speedTest) */
  reserved?: string[];
  /**
   * Plan 301 (1.0.10-panel): what the App runs / answers —
   * "warm","logswitch","triggers","backup","plan","diag","tcpPing".
   * Plan 344 (1.0.11-panel): "keep" — setEntry("server") keeps 手机本地
   * connected (only 断开 disconnects) and 自动连接 no longer depends on the entry.
   */
  features?: string[];
}

/** Plan 301: the values the App's 日志快切 / 备线 / 预热池 run with. */
export interface PhonePlan {
  v: 1;
  ref: string;
  updatedAt: number;
  global: {
    triggers: Record<string, "switch" | "record" | "off">;
    holdS?: number;
    leaseSettleS?: number;
    returnCheckS?: number;
    warm: {
      standby: number;
      paceMs: number;
      bytes4: boolean;
      zeroFin: boolean;
      burst: boolean;
    };
    coalesce: boolean;
  };
  forwards: {
    forwardId: number;
    port: number;
    logswitch: boolean;
    backup: string;
    warm: number;
    backupWarm: number;
    returnCheck: boolean;
    /** Plan 431: the 利群入口 relaying an IXP 备线 (the App ignores it) */
    via?: string;
  }[];
  entries: { name: string; host: string }[];
}

/** Plan 301: TCP handshakes the App made (bridge diag / tcpPing). */
export interface PhoneHop {
  ok: boolean;
  avgMs: number;
  loss: number;
  inUse?: boolean;
  count?: number;
}

export interface PhoneDiag {
  forwardId: number;
  found: boolean;
  state?: string;
  ingress?: PhoneHop;
  total?: { source: "udp" | "tcp"; rttMs: number; ageS: number; loss?: number };
  backup?: PhoneHop;
}

/** The App announces a plan-301 call / module. */
export const appHas = (info: AppInfo | null | undefined, f: string) =>
  !!info?.features?.includes(f);

export interface PhoneLog {
  text: string;
  bytes: number;
  truncated: boolean;
}

export type AppMethod =
  | "getInfo"
  | "getState"
  | "connect"
  | "disconnect"
  | "setAutoConnect"
  | "setWarm"
  | "getLog"
  | "copyLog"
  | "shareLog"
  | "openBatterySettings"
  | "editCredentials"
  | "changePanel"
  // Plan 297: this phone's entry (手机本地 / the server 主入口).
  | "getEntry"
  | "setEntry"
  // Plan 301 (1.0.10-panel): phone plan + 诊断 measurements.
  | "setPlan"
  | "diag"
  | "tcpPing"
  // Plan 396 (1.0.13-panel): 手机本地 for FLVX forwards.
  | "setLocalPlan"
  | "setLocalWarm"
  // Plan 415 (1.0.15-panel, "saveFile"): a panel export → 「保存到」.
  | "saveFile"
  // Reserved for 本机测速 (not in v0: the App answers not_implemented).
  | "speedTest";

interface InjectedBridge {
  postMessage: (msg: string) => void;
  addEventListener?: (
    type: "message",
    fn: (e: { data: unknown }) => void,
  ) => void;
  onmessage?: ((e: { data: unknown }) => void) | null;
}

declare global {
  interface Window {
    panelApp?: InjectedBridge;
  }
}

const injected = (): InjectedBridge | null => {
  const b = typeof window !== "undefined" ? window.panelApp : undefined;

  return b && typeof b.postMessage === "function" ? b : null;
};

/** True only inside the im.gamer App (bridge object injected). */
export const isAppMode = (): boolean => injected() !== null;

type Pending = {
  resolve: (v: unknown) => void;
  reject: (e: Error) => void;
  timer: number;
};

let seq = 0;
let wired = false;
const pending = new Map<number, Pending>();
const stateListeners = new Set<(s: PhoneState) => void>();
let lastState: PhoneState | null = null;

function onMessage(e: { data: unknown }) {
  let msg: {
    v?: number;
    id?: number;
    ok?: boolean;
    result?: unknown;
    error?: { code?: string; message?: string };
    event?: string;
    data?: unknown;
  };

  try {
    msg = typeof e.data === "string" ? JSON.parse(e.data) : (e.data as never);
  } catch {
    return;
  }
  if (!msg || msg.v !== APP_BRIDGE_VERSION) return;
  if (msg.event === "state" && msg.data) {
    lastState = msg.data as PhoneState;
    stateListeners.forEach((fn) => fn(lastState!));

    return;
  }
  if (typeof msg.id !== "number") return;
  const p = pending.get(msg.id);

  if (!p) return;
  pending.delete(msg.id);
  window.clearTimeout(p.timer);
  if (msg.ok) p.resolve(msg.result);
  else {
    const err = new Error(msg.error?.message || "App 没有完成这个操作");

    (err as Error & { code?: string }).code = msg.error?.code;
    p.reject(err);
  }
}

function wire(b: InjectedBridge) {
  if (wired) return;
  wired = true;
  if (b.addEventListener) b.addEventListener("message", onMessage);
  else b.onmessage = onMessage;
}

/** Calls the App; rejects outside the App or after `timeoutMs`. */
export function appCall<T = unknown>(
  method: AppMethod,
  params: Record<string, unknown> = {},
  timeoutMs = 15000,
): Promise<T> {
  const b = injected();

  if (!b) return Promise.reject(new Error("不在 App 里"));
  wire(b);
  const id = ++seq;

  return new Promise<T>((resolve, reject) => {
    const timer = window.setTimeout(() => {
      pending.delete(id);
      reject(new Error("App 没有回应"));
    }, timeoutMs);

    pending.set(id, {
      resolve: resolve as (v: unknown) => void,
      reject,
      timer,
    });
    b.postMessage(
      JSON.stringify({ v: APP_BRIDGE_VERSION, id, method, params }),
    );
  });
}

function publish(v: unknown) {
  const st = v as PhoneState | null;

  if (st && typeof st === "object" && Array.isArray(st.forwards)) {
    lastState = st;
    stateListeners.forEach((fn) => fn(st));
  }
}

/**
 * Plan 297: a call whose answer is the new PhoneState (connect, disconnect,
 * setAutoConnect, setWarm, setEntry) — every listener sees it at once (the
 * push event follows anyway).
 */
export async function appStateCall(
  method: AppMethod,
  params: Record<string, unknown> = {},
  timeoutMs = 15000,
): Promise<PhoneState> {
  const v = await appCall<PhoneState>(method, params, timeoutMs);

  publish(v);

  return v;
}

/**
 * Plan 297: pick this phone's entry. "local" connects at once only when the
 * App's 「打开 App 自动连接」 is on (and the battery is 无限制). Plan 344:
 * "server" only stores the choice — 手机本地 stays connected (an App with the
 * "keep" feature; 1.0.10-panel and older still disconnect).
 */
export const setPhoneEntry = (entry: PhoneEntry) =>
  appStateCall("setEntry", { entry }, 30000);

/** Push updates of the phone's local link (also seeds from getState). */
export function onPhoneState(fn: (s: PhoneState) => void): () => void {
  const b = injected();

  if (!b) return () => {};
  wire(b);
  stateListeners.add(fn);

  return () => {
    stateListeners.delete(fn);
  };
}

/** The phone's local link state; null in a browser or before the first answer. */
export function usePhoneState(): PhoneState | null {
  const [s, setS] = useState<PhoneState | null>(() =>
    isAppMode() ? lastState : null,
  );

  useEffect(() => {
    if (!isAppMode()) return;
    const off = onPhoneState(setS);

    void appCall<PhoneState>("getState")
      .then((v) => {
        lastState = v;
        setS(v);
      })
      .catch(() => {});

    return off;
  }, []);

  return s;
}

/** App + core versions (null in a browser). */
export function useAppInfo(): AppInfo | null {
  const [info, setInfo] = useState<AppInfo | null>(null);

  useEffect(() => {
    if (!isAppMode()) return;
    void appCall<AppInfo>("getInfo")
      .then(setInfo)
      .catch(() => {});
  }, []);

  return info;
}

/**
 * Plan 294: the App's start page. Plan 415: the App shows the whole panel;
 * this stays the start for admins and users with 利群汇聚 (App.tsx sends
 * everyone else on to 仪表盘, like a browser).
 */
export const APP_HOME = "/leikwan";

let infoCall: Promise<AppInfo | null> | null = null;

/** The App's getInfo, asked once per page load (null in a browser). */
export function appInfoOnce(): Promise<AppInfo | null> {
  if (!isAppMode()) return Promise.resolve(null);
  if (!infoCall)
    infoCall = appCall<AppInfo>("getInfo").catch(() => {
      infoCall = null;

      return null;
    });

  return infoCall;
}

/** Plan 415: the App can't save this file (an App older than 1.0.15-panel). */
export class AppSaveUnsupported extends Error {}

const toBase64 = (blob: Blob) =>
  new Promise<string>((resolve, reject) => {
    const r = new FileReader();

    r.onload = () => {
      const url = String(r.result || "");

      resolve(url.slice(url.indexOf(",") + 1));
    };
    r.onerror = () => reject(r.error || new Error("文件读不出来"));
    r.readAsDataURL(blob);
  });

/**
 * Plan 415: a panel export inside the App (a WebView has no downloads): the
 * App's 「保存到」 page (saveFile). true = saved, false = the user backed out;
 * AppSaveUnsupported on an App without "saveFile".
 */
export async function appSaveFile(
  name: string,
  mime: string,
  blob: Blob,
): Promise<boolean> {
  const info = await appInfoOnce();

  if (!appHas(info, "saveFile"))
    throw new AppSaveUnsupported(
      "这个 App 版本还不能保存文件：请更新 App，或在电脑浏览器里导出",
    );
  const data = await toBase64(blob);
  const r = await appCall<{ saved?: boolean }>(
    "saveFile",
    { name, mime, data },
    600000,
  );

  return !!r?.saved;
}
