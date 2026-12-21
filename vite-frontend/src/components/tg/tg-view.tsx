// Plan 445: the admin's read-only view of a user's Telegram pages.
// `/tg?view=<id>` and `/tg/lines?view=<id>` render 我的状态 / 线路状态 of that
// user from the admin view API (no token of his, nothing written, no 诊断).
// Only an admin session honours the parameter (the API says 403 to anyone
// else anyway). A banner on top says whose pages these are, with 退出.

import { Eye, LogOut } from "lucide-react";
import { useSearchParams, type NavigateFunction } from "react-router-dom";

import { Button } from "@/shadcn-bridge/heroui/button";
import { getAdminFlag } from "@/utils/session";
import { isTelegramMode } from "@/utils/tg-webapp";

export const TG_USERS_PATH = "/tg/users";
const VIEW_PARAM = "view";
const RECENT_KEY = "flvx:tg-view-recent";
const RECENT_MAX = 6;

/** `/tg?view=<id>` (or another TG page of that user). */
export function tgViewPath(userId: number, path = "/tg") {
  return `${path}?${VIEW_PARAM}=${userId}`;
}

/** The viewed user's id, or null (own pages / not an admin). */
export function useTgViewId(): number | null {
  const [params] = useSearchParams();
  const id = Number(params.get(VIEW_PARAM) || 0);

  return Number.isInteger(id) && id > 0 && getAdminFlag() ? id : null;
}

/** Leave the view: back where the admin came from (picker / 主页 / 用户). */
export function exitTgView(navigate: NavigateFunction) {
  const idx = (window.history.state as { idx?: number } | null)?.idx ?? 0;

  if (idx > 0) navigate(-1);
  else navigate(isTelegramMode() ? TG_USERS_PATH : "/dashboard");
}

/** Most recently viewed users first (this device only). */
export function recentViewed(): number[] {
  try {
    const v = JSON.parse(localStorage.getItem(RECENT_KEY) || "[]");

    return Array.isArray(v)
      ? v.filter((x) => Number.isInteger(x) && x > 0).slice(0, RECENT_MAX)
      : [];
  } catch {
    return [];
  }
}

export function rememberViewed(userId: number) {
  try {
    const next = [userId, ...recentViewed().filter((x) => x !== userId)];

    localStorage.setItem(RECENT_KEY, JSON.stringify(next.slice(0, RECENT_MAX)));
  } catch {
    // storage full / blocked: the list just stays as it was
  }
}

/** 「正在查看 xxx（只读）」 + 退出, on top of both pages. */
export function TgViewBanner({
  name,
  onExit,
}: {
  name: string;
  onExit: () => void;
}) {
  return (
    <div
      className="sticky top-[env(safe-area-inset-top,0px)] z-30 border-b border-amber-500/30 bg-amber-50/95 px-3 py-2 backdrop-blur dark:border-amber-400/25 dark:bg-amber-950/90"
      data-tg-view-banner=""
    >
      <div className="mx-auto flex max-w-md items-center gap-2">
        <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-amber-500/20 text-amber-700 dark:bg-amber-400/20 dark:text-amber-300">
          <Eye aria-hidden className="h-4 w-4" />
        </span>
        {/* one line (the open 线路 header sticks right under it) */}
        <span className="flex min-w-0 flex-1 items-baseline whitespace-nowrap text-sm leading-5 text-amber-900 dark:text-amber-100">
          <span className="shrink-0">正在查看&nbsp;</span>
          <span className="min-w-0 truncate font-semibold">{name}</span>
          <span className="shrink-0">（只读）</span>
        </span>
        <Button
          className="h-8 shrink-0 gap-1 px-3 font-semibold"
          color="danger"
          data-tg-view-exit=""
          size="sm"
          startContent={<LogOut className="h-4 w-4" />}
          variant="flat"
          onPress={onExit}
        >
          退出
        </Button>
      </div>
    </div>
  );
}
