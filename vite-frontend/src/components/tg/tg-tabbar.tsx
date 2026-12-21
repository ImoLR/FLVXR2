// Plan 419 round 3: the Telegram Mini App has two pages — 「我的状态」
// (/tg: 流量 + 订阅 + 到期) and 「线路状态」 (/tg/lines) — and the full
// panel. One bottom tab bar (phone-first, thumb reach; the same in the small
// desktop Telegram window); it replaces the old 「打开完整面板」 bar.
// Plan 445: an admin also gets 「查看用户」 (/tg/users, the read-only view of
// any user's pages); while viewing a user the two tabs stay on that user
// (?view=<id>) and 完整面板 / 查看用户 are not offered.

import {
  ChartColumn,
  LayoutDashboard,
  Satellite,
  UserSearch,
} from "lucide-react";
import { useLocation, useNavigate } from "react-router-dom";

import {
  TG_USERS_PATH,
  tgViewPath,
  useTgViewId,
} from "@/components/tg/tg-view";
import { getAdminFlag, isRestricted } from "@/utils/session";

export const TG_STATUS_PATH = "/tg";
export const TG_LINES_PATH = "/tg/lines";

const TABS = [
  { path: TG_STATUS_PATH, label: "我的状态", icon: ChartColumn },
  { path: TG_LINES_PATH, label: "线路状态", icon: Satellite },
] as const;

const USERS_TAB = {
  path: TG_USERS_PATH,
  label: "查看用户",
  icon: UserSearch,
} as const;

export function TgTabBar() {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const viewId = useTgViewId();
  const tabs =
    !viewId && getAdminFlag() && !isRestricted() ? [...TABS, USERS_TAB] : TABS;
  const item =
    "flex min-w-0 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl py-1.5 text-xs font-semibold transition-colors";

  return (
    <nav
      data-tg-tabbar
      aria-label="页面"
      className="fixed inset-x-0 bottom-0 z-30 border-t border-divider bg-background/95 px-3 pb-[max(8px,env(safe-area-inset-bottom))] pt-1.5 backdrop-blur"
    >
      <div className="mx-auto flex max-w-md gap-1.5">
        {tabs.map((t) => {
          const active = pathname === t.path;
          const Icon = t.icon;

          return (
            <button
              key={t.path}
              aria-current={active ? "page" : undefined}
              className={`${item} ${
                active
                  ? "bg-teal-500/15 text-teal-700 dark:bg-teal-400/15 dark:text-teal-300"
                  : "text-default-500 hover:bg-default-100"
              }`}
              data-tg-tab={t.path}
              type="button"
              onClick={() => {
                // Two roots: switching never stacks history (BackButton).
                if (!active)
                  navigate(viewId ? tgViewPath(viewId, t.path) : t.path, {
                    replace: true,
                  });
              }}
            >
              <Icon aria-hidden className="h-5 w-5" />
              {t.label}
            </button>
          );
        })}
        {viewId ? null : (
          <button
            data-tg-open-panel
            className={`${item} text-blue-700 hover:bg-blue-500/10 dark:text-blue-300`}
            type="button"
            onClick={() => navigate(isRestricted() ? "/myhome" : "/dashboard")}
          >
            <LayoutDashboard aria-hidden className="h-5 w-5" />
            完整面板
          </button>
        )}
      </div>
    </nav>
  );
}
