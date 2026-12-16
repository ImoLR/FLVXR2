// Plan 417 「TG 面板」: what runs before the panel inside Telegram — load
// Telegram's script, ready() + expand(), log in with the signed initData,
// pick an account when one Telegram owns several, or say it is not bound.
// Only rendered in Telegram mode (admin-main.tsx); browsers never get here.

import { useCallback, useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";

import { Button } from "@/shadcn-bridge/heroui/button";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { useThemeContext } from "@/themes/context";
import { setTelegramColorScheme } from "@/themes/registry";
import { isRestricted } from "@/utils/session";
import {
  cleanLaunchHash,
  installTelegramBehaviour,
  lastPickedUserId,
  loadTelegramScript,
  syncTelegramColors,
  takePickRequest,
  telegramLogin,
  tgApp,
  type TgAccount,
  type TgWebApp,
} from "@/utils/tg-webapp";

type Phase =
  | { kind: "loading" }
  | { kind: "ready" }
  | { kind: "pick"; accounts: TgAccount[]; busy?: number }
  | { kind: "unbound"; msg: string }
  | { kind: "error"; msg: string };

/** Round 2: the Mini App's own first page 「我的状态」. */
export const TG_HOME = "/tg";
/** Root pages of the full panel: Telegram's BackButton leads to 我的状态. */
const PANEL_ROOTS = new Set(["/dashboard", "/myhome"]);

/** BackButton + colours while the panel runs inside Telegram. */
function TelegramBridge() {
  const location = useLocation();
  const navigate = useNavigate();
  const { effectiveMode } = useThemeContext();

  useEffect(() => {
    const app = tgApp();

    if (!app || !app.isVersionAtLeast("6.1")) return;
    if (location.pathname === TG_HOME || location.pathname === "/")
      app.BackButton.hide();
    else app.BackButton.show();
  }, [location.pathname]);

  useEffect(() => {
    const app = tgApp();

    if (!app || !app.isVersionAtLeast("6.1")) return;
    const onBack = () => {
      const idx = (window.history.state as { idx?: number } | null)?.idx ?? 0;

      if (PANEL_ROOTS.has(window.location.pathname)) navigate(TG_HOME);
      else if (idx > 0) navigate(-1);
      else
        navigate(isRestricted() ? "/myhome" : "/dashboard", { replace: true });
    };

    app.BackButton.onClick(onBack);

    return () => app.BackButton.offClick(onBack);
  }, [navigate]);

  useEffect(() => {
    const app = tgApp();

    if (app) syncTelegramColors(app);
  }, [effectiveMode]);

  return null;
}

function Shell({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-6 text-foreground">
      <div className="w-full max-w-sm text-center">{children}</div>
    </div>
  );
}

export function TelegramGate({ children }: { children: React.ReactNode }) {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [app, setApp] = useState<TgWebApp | null>(null);

  const login = useCallback(async (a: TgWebApp, userId?: number) => {
    const res = await telegramLogin(a.initData, userId);

    if (res.state === "ok") {
      // Round 2: opened from the menu button (/?tgapp=1) → 「我的状态」
      // first; a deep link (/dashboard?tgapp=1 from /me) keeps its page.
      if (window.location.pathname === "/") {
        try {
          sessionStorage.setItem("login_redirect", TG_HOME);
        } catch {
          /* ignore */
        }
      }
      setPhase({ kind: "ready" });
    } else if (res.state === "pick")
      setPhase({ kind: "pick", accounts: res.accounts });
    else if (res.state === "unbound")
      setPhase({ kind: "unbound", msg: res.msg });
    else setPhase({ kind: "error", msg: res.msg });
  }, []);

  const start = useCallback(async () => {
    setPhase({ kind: "loading" });
    const a = await loadTelegramScript();

    if (!a || !a.initData) {
      setPhase({
        kind: "error",
        msg: "没有拿到 Telegram 登录信息，请从机器人里重新打开面板",
      });

      return;
    }
    setApp(a);
    try {
      a.ready();
      a.expand();
    } catch {
      /* ignore */
    }
    installTelegramBehaviour(a, setTelegramColorScheme);
    cleanLaunchHash();
    await login(a, takePickRequest() ? undefined : lastPickedUserId());
  }, [login]);

  useEffect(() => {
    void start();
  }, [start]);

  if (phase.kind === "ready") {
    return (
      <>
        <TelegramBridge />
        {children}
      </>
    );
  }

  if (phase.kind === "loading") {
    return (
      <Shell>
        <Spinner className="mx-auto" size="lg" />
        <p className="mt-3 text-sm text-default-500">正在登录…</p>
      </Shell>
    );
  }

  if (phase.kind === "pick") {
    return (
      <Shell>
        <h1 className="text-lg font-semibold">选择账号</h1>
        <p className="mt-1 text-sm text-default-500">
          这个 Telegram 绑定了 {phase.accounts.length} 个面板账号
        </p>
        <div className="mt-5 flex flex-col gap-2">
          {phase.accounts.map((acc) => (
            <button
              key={acc.userId}
              className="flex items-center justify-between rounded-xl border border-default-200 bg-content1 px-4 py-3 text-left transition-colors hover:bg-default-100 disabled:opacity-60"
              data-tg-account={acc.userId}
              disabled={phase.busy !== undefined}
              type="button"
              onClick={() => {
                if (!app) return;
                setPhase({ ...phase, busy: acc.userId });
                void login(app, acc.userId);
              }}
            >
              <span className="min-w-0">
                <span className="block truncate text-base font-medium">
                  {acc.name}
                </span>
                <span className="text-xs text-default-500">
                  {acc.roleId === 0 ? "管理员" : "用户"}
                  {acc.status === 0 ? " · 已停用" : ""}
                </span>
              </span>
              {phase.busy === acc.userId ? (
                <Spinner size="sm" />
              ) : (
                <span aria-hidden className="text-default-400">
                  ›
                </span>
              )}
            </button>
          ))}
        </div>
      </Shell>
    );
  }

  const unbound = phase.kind === "unbound";

  return (
    <Shell>
      <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-default-100 text-2xl">
        {unbound ? "🔗" : "⚠️"}
      </div>
      <h1 className="mt-4 text-lg font-semibold">
        {unbound ? "还没有绑定" : "登录失败"}
      </h1>
      <p className="mt-2 text-sm text-default-600">{phase.msg}</p>
      <div className="mt-6 flex justify-center gap-2">
        {!unbound ? (
          <Button color="primary" size="sm" onPress={() => void start()}>
            重试
          </Button>
        ) : null}
        {app ? (
          <Button size="sm" variant="flat" onPress={() => app.close()}>
            关闭
          </Button>
        ) : null}
      </div>
    </Shell>
  );
}
