// Plan 417 「TG 面板」: the panel opened inside Telegram as a Mini App.
//
// Detection happens once at boot (main.tsx) from Telegram's launch hash
// (#tgWebAppData=…); only then is telegram-web-app.js loaded — a normal
// browser never loads it and nothing below runs there.

import { TG_TOKEN_KEY, writeLoginSession } from "@/utils/session";

const TG_FLAG = "flvx:tg"; // sessionStorage: this tab is a Telegram Mini App
const TG_ACCOUNTS = "flvx:tg-accounts"; // sessionStorage: linked accounts
const TG_PICK = "flvx:tg-pick"; // sessionStorage: show the account picker
// sessionStorage: Telegram's launch parameters (the URL hash), for the
// fallback below when telegram.org cannot be reached.
const TG_LAUNCH = "flvx:tg-launch";

export const TG_LAST_UID = "flvx:tg-last-uid"; // localStorage: last pick
const TG_SCRIPT = "https://telegram.org/js/telegram-web-app.js";

/** Telegram apps that show the Mini App in a desktop window / web tab. */
const DESKTOP_PLATFORMS = new Set([
  "tdesktop",
  "macos",
  "weba",
  "webk",
  "unigram",
]);

export interface TgBackButton {
  isVisible: boolean;
  show(): void;
  hide(): void;
  onClick(cb: () => void): void;
  offClick(cb: () => void): void;
}

export interface TgWebApp {
  initData: string;
  initDataUnsafe?: {
    user?: { id: number; first_name?: string; username?: string };
  };
  platform: string;
  version: string;
  colorScheme: "light" | "dark";
  isExpanded?: boolean;
  isFullscreen?: boolean;
  ready(): void;
  expand(): void;
  close(): void;
  isVersionAtLeast(v: string): boolean;
  setHeaderColor(c: string): void;
  setBackgroundColor(c: string): void;
  requestFullscreen?(): void;
  exitFullscreen?(): void;
  openLink(url: string): void;
  openTelegramLink(url: string): void;
  onEvent(event: string, cb: (...args: unknown[]) => void): void;
  offEvent(event: string, cb: (...args: unknown[]) => void): void;
  BackButton: TgBackButton;
}

declare global {
  interface Window {
    Telegram?: { WebApp?: TgWebApp };
  }
}

let tgMode: boolean | null = null;
// Plan 419: this page load IS a launch by Telegram (its launch hash was in
// the address at boot) — not an in-app reload — and the path it opened.
let launchedNow = false;
let launchPath = "";

/** Called first thing at boot: remembers (for this Mini App session) that
 * the page was launched by Telegram. */
export function captureTelegramLaunch(): boolean {
  try {
    const hash = window.location.hash || "";

    if (hash.includes("tgWebAppData=")) {
      sessionStorage.setItem(TG_FLAG, "1");
      sessionStorage.setItem(TG_LAUNCH, hash.slice(1));
      launchedNow = true;
      launchPath = window.location.pathname;
    }
    tgMode = sessionStorage.getItem(TG_FLAG) === "1";
  } catch {
    tgMode = false;
  }

  return tgMode;
}

/**
 * Plan 419: opened right now from the chat menu button / 「📱 打开面板」
 * (`/?tgapp=1`) — with several linked accounts that always shows the
 * account picker. Deep links into a page (`/tg?tgapp=1`,
 * `/dashboard?tgapp=1` from /me) and in-app reloads (no launch hash) keep
 * the last pick.
 */
export function isMenuLaunch(): boolean {
  return launchedNow && (launchPath === "/" || launchPath === "");
}

export function isTelegramMode(): boolean {
  if (tgMode === null) {
    try {
      tgMode = sessionStorage.getItem(TG_FLAG) === "1";
    } catch {
      tgMode = false;
    }
  }

  return tgMode;
}

let fallback: TgWebApp | null = null;

export function tgApp(): TgWebApp | null {
  if (!isTelegramMode()) return null;

  return window.Telegram?.WebApp ?? fallback;
}

/** Which bridge is in use: Telegram's script, or the fallback. */
export function tgBridgeKind(): "script" | "fallback" | "none" {
  if (window.Telegram?.WebApp) return "script";

  return fallback ? "fallback" : "none";
}

const versionAtLeast = (have: string, want: string) => {
  const a = have.split(".").map(Number);
  const b = String(want).split(".").map(Number);

  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    const x = a[i] || 0;
    const y = b[i] || 0;

    if (x !== y) return x > y;
  }

  return true;
};

// Telegram's documented bridge (core.telegram.org/api/web-events): mobile
// apps inject TelegramWebviewProxy, desktop apps external.notify, the web
// clients listen for postMessage from the iframe.
function postEvent(type: string, data?: Record<string, unknown>) {
  const w = window as unknown as {
    TelegramWebviewProxy?: { postEvent(t: string, d: string): void };
    external?: { notify?: (d: string) => void };
  };

  try {
    if (w.TelegramWebviewProxy?.postEvent) {
      w.TelegramWebviewProxy.postEvent(type, data ? JSON.stringify(data) : "");
    } else if (typeof w.external?.notify === "function") {
      w.external.notify(
        JSON.stringify({ eventType: type, eventData: data ?? "" }),
      );
    } else if (window.parent !== window) {
      window.parent.postMessage(
        JSON.stringify({ eventType: type, eventData: data ?? "" }),
        "https://web.telegram.org",
      );
    }
  } catch {
    /* ignore */
  }
}

/** Plan 417: when telegram-web-app.js cannot load (telegram.org is blocked in
 * mainland China and a Mini App does not use Telegram's in-app proxy), log in
 * with the launch data Telegram put in the URL hash and talk to Telegram
 * through the same documented events (ready, expand, links, colours). */
function makeFallback(): TgWebApp | null {
  let p: URLSearchParams;

  try {
    p = new URLSearchParams(sessionStorage.getItem(TG_LAUNCH) || "");
  } catch {
    return null;
  }
  const initData = p.get("tgWebAppData") || "";

  if (!initData) return null;
  const version = p.get("tgWebAppVersion") || "6.0";
  let scheme: "light" | "dark" = "light";

  try {
    const bg = JSON.parse(p.get("tgWebAppThemeParams") || "{}").bg_color;

    if (typeof bg === "string" && /^#[0-9a-f]{6}$/i.test(bg)) {
      const n = parseInt(bg.slice(1), 16);
      const lum =
        0.299 * (n >> 16) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255);

      scheme = lum < 128 ? "dark" : "light";
    }
  } catch {
    /* light */
  }
  const noop = () => undefined;

  return {
    initData,
    platform: p.get("tgWebAppPlatform") || "unknown",
    version,
    colorScheme: scheme,
    ready: () => postEvent("web_app_ready"),
    expand: () => postEvent("web_app_expand"),
    close: () => postEvent("web_app_close"),
    isVersionAtLeast: (v: string) => versionAtLeast(version, v),
    setHeaderColor: (color: string) =>
      postEvent("web_app_set_header_color", { color }),
    setBackgroundColor: (color: string) =>
      postEvent("web_app_set_background_color", { color }),
    openLink: (url: string) => postEvent("web_app_open_link", { url }),
    openTelegramLink: (url: string) => {
      const u = new URL(url);

      postEvent("web_app_open_tg_link", { path_full: u.pathname + u.search });
    },
    onEvent: noop,
    offEvent: noop,
    BackButton: {
      isVisible: false,
      show: noop,
      hide: noop,
      onClick: noop,
      offClick: noop,
    },
  };
}

let scriptPromise: Promise<TgWebApp | null> | null = null;

/** Loads telegram-web-app.js once (Telegram mode only). */
export function loadTelegramScript(timeoutMs = 6000): Promise<TgWebApp | null> {
  if (!isTelegramMode()) return Promise.resolve(null);
  if (window.Telegram?.WebApp) return Promise.resolve(window.Telegram.WebApp);
  if (scriptPromise) return scriptPromise;
  scriptPromise = new Promise((resolve) => {
    const s = document.createElement("script");
    const done = () => {
      if (!window.Telegram?.WebApp) fallback = makeFallback();
      resolve(window.Telegram?.WebApp ?? fallback);
    };
    const timer = window.setTimeout(done, timeoutMs);

    s.src = TG_SCRIPT;
    s.async = true;
    s.onload = () => {
      window.clearTimeout(timer);
      done();
    };
    s.onerror = () => {
      window.clearTimeout(timer);
      done();
    };
    document.head.appendChild(s);
  });

  return scriptPromise;
}

/** Drops Telegram's launch data from the address (the script keeps its
 * own copy in sessionStorage). */
export function cleanLaunchHash() {
  if (!window.location.hash.includes("tgWebApp")) return;
  try {
    window.history.replaceState(
      window.history.state,
      "",
      window.location.pathname + window.location.search,
    );
  } catch {
    /* ignore */
  }
}

// ─── login ───────────────────────────────────────────────────────────

export interface TgAccount {
  userId: number;
  name: string;
  roleId: number;
  status: number;
  /** plan 419: ms, 0 = 永久 (absent on older panels) */
  expTime?: number;
}

export type TgLoginResult =
  | { state: "ok" }
  | { state: "pick"; accounts: TgAccount[] }
  | { state: "unbound"; msg: string }
  | { state: "error"; msg: string };

const apiBase = (
  (import.meta.env.VITE_API_BASE as string | undefined) || ""
).replace(/\/$/, "");

/** POST /api/v1/tg/webapp/login with Telegram's signed initData. */
export async function telegramLogin(
  initData: string,
  userId?: number,
): Promise<TgLoginResult> {
  let body: {
    code: number;
    msg: string;
    data?: {
      state: "ok" | "pick";
      token?: string;
      user_id?: number;
      name?: string;
      role_id?: number;
      restricted?: boolean;
      accounts?: TgAccount[];
    };
  };

  try {
    const res = await fetch(`${apiBase}/api/v1/tg/webapp/login`, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ initData, userId: userId || 0 }),
    });

    body = await res.json();
  } catch {
    return { state: "error", msg: "连不上面板，请检查网络后重试" };
  }
  if (body.code === 40410) return { state: "unbound", msg: body.msg };
  if (body.code !== 0 || !body.data) {
    return { state: "error", msg: body.msg || "登录失败" };
  }
  const d = body.data;

  if (d.state === "pick") return { state: "pick", accounts: d.accounts || [] };
  try {
    sessionStorage.setItem(TG_TOKEN_KEY, d.token || "");
    sessionStorage.setItem(TG_ACCOUNTS, JSON.stringify(d.accounts || []));
    if (d.user_id) localStorage.setItem(TG_LAST_UID, String(d.user_id));
  } catch {
    /* ignore */
  }
  writeLoginSession({
    user_id: d.user_id,
    role_id: d.role_id ?? 1,
    name: d.name || "",
    restricted: d.restricted,
  });

  return { state: "ok" };
}

export function lastPickedUserId(): number | undefined {
  try {
    const v = Number(localStorage.getItem(TG_LAST_UID) || "");

    return v > 0 ? v : undefined;
  } catch {
    return undefined;
  }
}

/** The panel accounts of this Telegram user (from the last login). */
export function tgLinkedAccounts(): TgAccount[] {
  try {
    const v = JSON.parse(sessionStorage.getItem(TG_ACCOUNTS) || "[]");

    return Array.isArray(v) ? v : [];
  } catch {
    return [];
  }
}

export function takePickRequest(): boolean {
  try {
    const on = sessionStorage.getItem(TG_PICK) === "1";

    sessionStorage.removeItem(TG_PICK);

    return on;
  } catch {
    return false;
  }
}

/** 「切换账号」: reload into the account picker. */
export function requestAccountSwitch() {
  try {
    sessionStorage.setItem(TG_PICK, "1");
  } catch {
    /* ignore */
  }
  window.location.replace("/");
}

// ─── look & behaviour inside Telegram ───────────────────────────────

/** #rrggbb of a CSS colour (computed), "" when it cannot be read. */
function cssHex(color: string): string {
  const c = color.trim();

  if (/^#[0-9a-f]{6}$/i.test(c)) return c.toLowerCase();
  if (/^#[0-9a-f]{3}$/i.test(c)) {
    return (
      "#" +
      c
        .slice(1)
        .split("")
        .map((x) => x + x)
        .join("")
    ).toLowerCase();
  }
  const m = c.match(/^rgba?\((\d+)[ ,]+(\d+)[ ,]+(\d+)/i);

  if (!m) return "";

  return (
    "#" +
    [m[1], m[2], m[3]]
      .map((v) =>
        Math.max(0, Math.min(255, Number(v)))
          .toString(16)
          .padStart(2, "0"),
      )
      .join("")
  );
}

/** Telegram's header / background = the panel's own --background token. */
export function syncTelegramColors(app: TgWebApp) {
  if (!app.isVersionAtLeast("6.1")) return;
  window.requestAnimationFrame(() => {
    const bg = cssHex(
      getComputedStyle(document.documentElement).getPropertyValue(
        "--background",
      ),
    );

    if (!bg) return;
    try {
      app.setHeaderColor(bg);
      app.setBackgroundColor(bg);
    } catch {
      /* older clients */
    }
  });
}

export function isTelegramDesktop(app: TgWebApp | null = tgApp()): boolean {
  return !!app && DESKTOP_PLATFORMS.has(app.platform);
}

export function canTelegramFullscreen(app: TgWebApp | null = tgApp()): boolean {
  return (
    !!app &&
    isTelegramDesktop(app) &&
    app.isVersionAtLeast("8.0") &&
    typeof app.requestFullscreen === "function"
  );
}

function isExternal(href: string): URL | null {
  try {
    const u = new URL(href, window.location.href);

    if (u.protocol !== "http:" && u.protocol !== "https:") return null;
    if (u.origin === window.location.origin) return null;

    return u;
  } catch {
    return null;
  }
}

/** Opens a link the way Telegram allows: t.me inside Telegram, the rest in
 * the browser (a WebView cannot open new windows). */
export function openExternal(href: string): boolean {
  const app = tgApp();

  if (!app) return false;
  let u: URL;

  try {
    u = new URL(href, window.location.href);
  } catch {
    return false;
  }
  if (u.protocol !== "http:" && u.protocol !== "https:") return false;
  try {
    if (u.hostname === "t.me" || u.hostname === "telegram.me") {
      app.openTelegramLink(u.toString());
    } else {
      app.openLink(u.toString());
    }

    return true;
  } catch {
    return false;
  }
}

function copyFallback(text: string): boolean {
  const ta = document.createElement("textarea");

  ta.value = text;
  ta.setAttribute("readonly", "");
  ta.style.position = "fixed";
  ta.style.top = "-1000px";
  document.body.appendChild(ta);
  ta.select();
  let ok = false;

  try {
    ok = document.execCommand("copy");
  } catch {
    ok = false;
  }
  document.body.removeChild(ta);

  return ok;
}

let installed = false;

/** Telegram-only fixes, installed once after the script loaded:
 * - links to other sites (target=_blank, window.open) → Telegram's openLink
 *   / openTelegramLink (a WebView has no new windows);
 * - clipboard writes the WebView refuses → execCommand fallback;
 * - colour scheme / colours follow Telegram (themeChanged). */
export function installTelegramBehaviour(
  app: TgWebApp,
  onScheme: (scheme: "light" | "dark") => void,
) {
  if (installed) return;
  installed = true;

  document.addEventListener(
    "click",
    (e) => {
      if (e.defaultPrevented || e.button !== 0) return;
      const a = (e.target as Element | null)?.closest?.(
        "a[href]",
      ) as HTMLAnchorElement | null;

      if (!a) return;
      const href = a.getAttribute("href") || "";
      const ext = isExternal(href);

      if (!ext && a.target !== "_blank") return;
      if (!ext && a.hasAttribute("download")) return;
      e.preventDefault();
      openExternal(ext ? ext.toString() : href);
    },
    true,
  );

  const origOpen = window.open.bind(window);

  window.open = ((url?: string | URL, target?: string, features?: string) => {
    const href = url ? String(url) : "";

    if (href && openExternal(href)) return null;

    return origOpen(url, target, features);
  }) as typeof window.open;

  const clip = navigator.clipboard;

  if (clip && typeof clip.writeText === "function") {
    const orig = clip.writeText.bind(clip);

    try {
      Object.defineProperty(clip, "writeText", {
        configurable: true,
        value: (text: string) =>
          orig(text).catch((err: unknown) => {
            if (copyFallback(text)) return undefined;
            throw err;
          }),
      });
    } catch {
      /* read-only in this WebView: callers keep their own fallbacks */
    }
  }

  onScheme(app.colorScheme === "dark" ? "dark" : "light");
  syncTelegramColors(app);
  app.onEvent("themeChanged", () => {
    onScheme(app.colorScheme === "dark" ? "dark" : "light");
    syncTelegramColors(app);
  });
}
