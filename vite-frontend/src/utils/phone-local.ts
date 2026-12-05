// Plan 396 「手机本地」 for FLVX forwards (hot-pluggable module; the master
// switch phone_local_enabled is ON by default since plan 397; "false" = off). In a browser nothing here
// runs or shows. Inside the im.gamer App (1.0.13-panel, feature
// "phonelocal"), when the module is on for this user:
//   - bootPhoneLocal() registers this phone (AppInfo.device.id) and hands the
//     App its plan (setLocalPlan): per forward a 127.0.0.1 port, per entry the
//     phone-access port + certificate pin, the pool values;
//   - the App nav gains 「转发」, whose rows show the 📱 预热 tag (phone hop
//     first, plan 395 contract) and 「手机端口 xxxx」 when remapped;
//   - a port another app holds on the phone is reported (port-busy) and the
//     panel gives the next free one (「请刷新订阅」).
import type { WarmPoolHop, WarmPoolState } from "@/pages/tunnel/warm-pool-tag";

import { useEffect, useState, useSyncExternalStore } from "react";

import Network from "@/api/network";
import { lkWarmView, type LkWarmStats } from "@/pages/leikwan/panel/warm-ms";
import {
  appCall,
  appHas,
  isAppMode,
  onPhoneState,
  type AppInfo,
} from "@/utils/app-bridge";

export interface PhoneLocalPlan {
  v: 1;
  enabled: boolean;
  updatedAt: number;
  token?: string;
  params?: {
    floor: number;
    ceil: number;
    idleSleepS: number;
    ageMinS: number;
    ageMaxS: number;
    maxDials: number;
  };
  entries?: {
    nodeId: number;
    name: string;
    host: string;
    port: number;
    pin: string;
  }[];
  forwards?: {
    forwardId: number;
    name: string;
    nodeId: number;
    entryPort: number;
    localPort: number;
    remapped: boolean;
    udp: boolean;
  }[];
  reserved?: number[];
}

/** getState().local of the App (1.0.13-panel). */
export interface LocalState {
  on: boolean;
  running: boolean;
  entries: {
    nodeId: number;
    name: string;
    connected: boolean;
    pool: number;
    dialing: number;
    want: number;
    sleep: boolean;
    coldMs?: number;
    lastError?: string;
  }[];
  forwards: {
    forwardId: number;
    localPort: number;
    state: "ready" | "failed" | "off";
    busy?: boolean;
    reason?: string;
    streams: number;
    warmStats?: LkWarmStats;
  }[];
}

export interface PhoneLocalApiState {
  enabled: boolean;
  module: boolean;
  admin: boolean;
}

// ---- nav flag (App only; cached so the nav does not jump on reload) --------

const NAV_KEY = "flvx_phone_local_nav";
const NAV_EVENT = "flvxPhoneLocalNav";

export function phoneLocalNavCached(): boolean {
  if (!isAppMode()) return false;
  try {
    return localStorage.getItem(NAV_KEY) === "1";
  } catch {
    return false;
  }
}

function setNav(on: boolean) {
  try {
    if ((localStorage.getItem(NAV_KEY) === "1") === on) return;
    if (on) localStorage.setItem(NAV_KEY, "1");
    else localStorage.removeItem(NAV_KEY);
  } catch {
    // ignore
  }
  window.dispatchEvent(new Event(NAV_EVENT));
}

/** App nav shows 「转发」 (the module is on for this user, App mode only). */
export function usePhoneLocalNav(): boolean {
  const [on, setOn] = useState(phoneLocalNavCached);

  useEffect(() => {
    if (!isAppMode()) return;
    const fn = () => setOn(phoneLocalNavCached());

    window.addEventListener(NAV_EVENT, fn);

    return () => window.removeEventListener(NAV_EVENT, fn);
  }, []);

  return on;
}

// ---- plan store --------------------------------------------------------------

let planNow: PhoneLocalPlan | null = null;
const planListeners = new Set<() => void>();

function publishPlan(p: PhoneLocalPlan | null) {
  planNow = p && p.enabled ? p : null;
  planListeners.forEach((fn) => fn());
}

export function usePhoneLocalPlan(): PhoneLocalPlan | null {
  return useSyncExternalStore(
    (fn) => {
      planListeners.add(fn);

      return () => planListeners.delete(fn);
    },
    () => planNow,
  );
}

let infoNow: AppInfo | null = null;
let booting: Promise<PhoneLocalPlan | null> | null = null;

async function deviceInfo(): Promise<AppInfo | null> {
  if (infoNow) return infoNow;
  try {
    infoNow = await appCall<AppInfo>("getInfo");
  } catch {
    infoNow = null;
  }

  return infoNow;
}

async function pushPlan(plan: PhoneLocalPlan) {
  try {
    await appCall("setLocalPlan", plan as unknown as Record<string, unknown>);
  } catch {
    // an App without the module ignores it (feature checked before)
  }
  publishPlan(plan);
  setNav(plan.enabled);
}

/**
 * App start / forward page: register this phone and hand the App its plan.
 * Nothing in a browser or in an App without "phonelocal". One run at a time.
 */
export function bootPhoneLocal(force = false): Promise<PhoneLocalPlan | null> {
  if (!isAppMode()) return Promise.resolve(null);
  if (booting && !force) return booting;
  booting = (async () => {
    const info = await deviceInfo();
    const id = info?.device?.id;

    if (!info || !appHas(info, "phonelocal") || !id) {
      setNav(false);

      return null;
    }
    const st = await Network.post<PhoneLocalApiState>("/phone-local/state");

    if (st.code !== 0 || !st.data?.enabled) {
      if (st.code === 0) {
        await pushPlan({ v: 1, enabled: false, updatedAt: Date.now() });
      }

      return null;
    }
    const res = await Network.post<PhoneLocalPlan>("/phone-local/plan", {
      deviceId: id,
      deviceName: info.device.name,
    });

    if (res.code !== 0 || !res.data) return planNow;
    await pushPlan(res.data);

    return res.data;
  })().finally(() => {
    window.setTimeout(() => {
      booting = null;
    }, 0);
  });

  return booting;
}

/** A forward's phone port is held by another app → the next free one. */
export async function reportPortBusy(
  forwardId: number,
  port: number,
): Promise<{ moved: boolean; port: number } | null> {
  const info = await deviceInfo();

  if (!info?.device?.id) return null;
  const res = await Network.post<{
    moved: boolean;
    port: number;
    plan: PhoneLocalPlan;
  }>("/phone-local/port-busy", {
    deviceId: info.device.id,
    deviceName: info.device.name,
    forwardId,
    port,
  });

  if (res.code !== 0 || !res.data) return null;
  await pushPlan(res.data.plan);

  return { moved: res.data.moved, port: res.data.port };
}

export interface PhoneLocalSub {
  id: number;
  name: string;
  token: string;
  entryMode: string;
  nodes: number;
}

export async function phoneLocalSub(
  create: boolean,
): Promise<{ sub: PhoneLocalSub | null; error?: string }> {
  const res = await Network.post<{ sub: PhoneLocalSub | null }>(
    "/phone-local/sub",
    { action: create ? "create" : "get" },
  );

  if (res.code !== 0) return { sub: null, error: res.msg };

  return { sub: res.data?.sub ?? null };
}

// ---- per forward view ----------------------------------------------------------

export interface PhoneLocalForwardView {
  forwardId: number;
  localPort: number;
  entryPort: number;
  remapped: boolean;
  entryName: string;
  /** plan 395 view of the phone hop (null = no stats yet / 转发预热 off) */
  view: WarmPoolState | null;
}

// One store for getState().local, fed by the App's state events and the
// forward card's periodic getState (no bridge call per forward row).
let localNow: LocalState | null = null;
const localListeners = new Set<() => void>();
let localWired = false;

function wireLocal() {
  if (localWired || !isAppMode()) return;
  localWired = true;
  onPhoneState((st) => {
    const next = (st as { local?: LocalState }).local ?? null;

    if (next === localNow) return;
    localNow = next;
    localListeners.forEach((fn) => fn());
  });
}

/** The App's local state (getState().local), null in a browser. */
export function useLocalState(): LocalState | null {
  return useSyncExternalStore(
    (fn) => {
      wireLocal();
      localListeners.add(fn);

      return () => localListeners.delete(fn);
    },
    () => localNow,
  );
}

/** This forward on the phone (null: browser / module off / not in the plan). */
export function usePhoneLocalForward(
  forwardId?: number,
): PhoneLocalForwardView | null {
  const plan = usePhoneLocalPlan();
  const local = useLocalState();

  if (!plan || !forwardId) return null;
  const f = plan.forwards?.find((x) => x.forwardId === forwardId);

  if (!f) return null;
  const entry = plan.entries?.find((e) => e.nodeId === f.nodeId);
  const lf = local?.forwards?.find((x) => x.forwardId === forwardId);
  const le = local?.entries?.find((e) => e.nodeId === f.nodeId);
  let view: WarmPoolState | null = null;

  if (local?.on && lf?.warmStats) {
    // The phone pool sleeps (0 conns) when idle; the hour's numbers still
    // count, so the tag stays (size ≥ 1 for the view, 预热条数 = the pool's want).
    const s = lf.warmStats;

    view = lkWarmView(
      { ...s, size: Math.max(1, s.size) },
      {
        from: "手机",
        to: entry?.name ?? "入口",
        phone: true,
        poolSize: le?.want || s.size || plan.params?.floor || 0,
      },
    );
  }

  return {
    forwardId,
    localPort: f.localPort,
    entryPort: f.entryPort,
    remapped: f.remapped,
    entryName: entry?.name ?? "",
    view,
  };
}

const enough = (s?: WarmPoolState | null) =>
  !!s && (s.status === "faster" || s.status === "slower");

/**
 * Plan 395 contract: the phone hop FIRST, the summary = the FLVX rule view +
 * the phone hop. No server view (or no hops) → the phone view alone.
 */
export function mergePhoneWarm(
  server: WarmPoolState | null | undefined,
  phone: WarmPoolState,
): WarmPoolState {
  const hop: WarmPoolHop = {
    ...(phone.hops[0] ?? {
      from: "手机",
      to: "入口",
      warmN: phone.warmN ?? 0,
      hitPct: phone.hitPct ?? 0,
      coldMs: phone.coldMs ?? 0,
      extraMs: phone.extraMs ?? 0,
      enough: enough(phone),
    }),
    phone: true,
    lk: true,
  };

  if (!server || !server.hops || server.hops.length === 0) {
    return { ...phone, hops: [hop] };
  }
  // Summary = the hops with enough data (a hop still 「样本不足」 shows only
  // in its own row).
  const parts = [phone, server].filter(enough);
  const sum = (f: (s: WarmPoolState) => number | undefined) =>
    Math.round(parts.reduce((a, s) => a + (f(s) ?? 0), 0) * 10) / 10;
  const savedMs = sum((s) => s.savedMs);
  const status: WarmPoolState["status"] =
    parts.length === 0 ? "warming" : savedMs >= 0 ? "faster" : "slower";

  return {
    ...server,
    status,
    savedMs,
    reason: status === "slower" ? (server.reason ?? phone.reason) : undefined,
    hitPct:
      parts.length > 0
        ? Math.min(...parts.map((s) => s.hitPct ?? 100))
        : server.hitPct,
    coldMs: parts.length > 0 ? sum((s) => s.coldMs) : server.coldMs,
    extraMs: parts.length > 0 ? sum((s) => s.extraMs) : server.extraMs,
    warmN: (phone.warmN ?? 0) + (server.warmN ?? 0),
    streams: (phone.streams ?? 0) + (server.streams ?? 0),
    hops: [hop, ...server.hops],
  };
}
