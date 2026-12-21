// Plan 417 「TG 面板」: what runs before the panel inside Telegram — load
// Telegram's script, ready() + expand(), log in with the signed initData,
// pick an account when one Telegram owns several, or say it is not bound.
// Only rendered in Telegram mode (admin-main.tsx); browsers never get here.

import { useCallback, useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { ChevronRight, History as HistoryIcon } from "lucide-react";

import { Button } from "@/shadcn-bridge/heroui/button";
import { Card } from "@/shadcn-bridge/heroui/card";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import {
  Avatar,
  CARD_CLASS,
  Tag,
  accountState,
  expiryInfo,
} from "@/components/tg/tg-ui";
import { useThemeContext } from "@/themes/context";
import { setTelegramColorScheme } from "@/themes/registry";
import { isRestricted } from "@/utils/session";
import {
  cleanLaunchHash,
  installTelegramBehaviour,
  isMenuLaunch,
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
/** Round 3: the Mini App's own pages (no BackButton; the tab bar switches). */
// plan 445: /tg/users (查看用户) is a tab too
const TG_ROOTS = new Set(["/", TG_HOME, "/tg/lines", "/tg/users"]);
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
    if (TG_ROOTS.has(location.pathname)) app.BackButton.hide();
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
    // Plan 419: opened from the menu button / 「📱 打开面板」 (/?tgapp=1) or
    // 「切换账号」 → no remembered account is sent, so several linked
    // accounts always get the picker (one account still logs in directly).
    // Deep links (/tg, /dashboard from /me) and in-app reloads keep the
    // last pick.
    const pick = takePickRequest() || isMenuLaunch();

    await login(a, pick ? undefined : lastPickedUserId());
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
    // Plan 419: the last used account first, tagged 「上次使用」.
    const last = lastPickedUserId();
    const accounts = [...phase.accounts].sort(
      (a, b) => Number(b.userId === last) - Number(a.userId === last),
    );

    return (
      <div className="min-h-screen bg-background px-4 pb-8 pt-8 text-foreground">
        <div data-tg-picker className="mx-auto w-full max-w-sm">
          <div className="text-center">
            <h1 className="text-xl font-semibold">选择账号</h1>
            <div className="mt-2 flex justify-center">
              <Tag tone="violet">
                这个 Telegram 绑定了 {phase.accounts.length} 个面板账号
              </Tag>
            </div>
          </div>
          <div className="mt-5 flex flex-col gap-2.5">
            {accounts.map((acc) => {
              const st = accountState(acc.status, acc.expTime ?? 0);
              const exp = expiryInfo(acc.expTime ?? 0);
              const isLast = acc.userId === last;

              return (
                <Card
                  key={acc.userId}
                  className={`${CARD_CLASS} ${isLast ? "ring-2 ring-teal-400/60 dark:ring-teal-400/40" : ""}`}
                >
                  <button
                    className="flex w-full items-center gap-3 px-3.5 py-3 text-left transition-colors hover:bg-default-100/60 disabled:opacity-60"
                    data-tg-account={acc.userId}
                    disabled={phase.busy !== undefined}
                    type="button"
                    onClick={() => {
                      if (!app) return;
                      setPhase({ ...phase, busy: acc.userId });
                      void login(app, acc.userId);
                    }}
                  >
                    <Avatar id={acc.userId} name={acc.name} size={40} />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-base font-semibold">
                        {acc.name}
                      </span>
                      <span className="mt-1 flex flex-wrap gap-1">
                        <Tag tone={acc.roleId === 0 ? "blue" : "teal"}>
                          {acc.roleId === 0 ? "管理员" : "用户"}
                        </Tag>
                        {exp.expired && acc.status !== 0 ? null : (
                          <Tag tone={st.tone}>{st.text}</Tag>
                        )}
                        {exp.warn && acc.status !== 0 ? (
                          <Tag tone={exp.tone}>{exp.text}</Tag>
                        ) : null}
                        {isLast ? (
                          <Tag icon={<HistoryIcon />} tone="amber">
                            上次使用
                          </Tag>
                        ) : null}
                      </span>
                    </span>
                    {phase.busy === acc.userId ? (
                      <Spinner size="sm" />
                    ) : (
                      <ChevronRight
                        aria-hidden
                        className="h-5 w-5 shrink-0 text-teal-600 dark:text-teal-400"
                      />
                    )}
                  </button>
                </Card>
              );
            })}
          </div>
          <p className="mt-4 text-center text-xs text-default-500">
            从菜单「打开面板」进来都会先选账号；进去以后也可以在「我的状态」右上角切换。
          </p>
        </div>
      </div>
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
