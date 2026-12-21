// Plan 445: 「查看用户」 (/tg/users) — the admin picks a user and opens his
// 我的状态 / 线路状态 read-only (/tg?view=<id>). Admin only (anyone else is
// sent to /tg; the API answers 403). One request on open + a manual 刷新, no
// timers. Rows: avatar + login name + 「总额 已用 / 总量」 + a red dot when a
// quota is used up (total or a server). 最近查看 (this device) first, then
// everyone, most recently active first (the same day: used up first, then
// the most used). A search box filters by name / id.

import type { TgViewUser } from "@/api/tgpanel";

import { useCallback, useEffect, useMemo, useState } from "react";
import { Navigate, useNavigate } from "react-router-dom";
import { ChevronRight, RefreshCw, Search, UserSearch } from "lucide-react";

import { getTgViewUsers } from "@/api/tgpanel";
import { HelpTip } from "@/components/help-tip";
import { TgSectionCard } from "@/components/tg/tg-cards";
import {
  anyUsedUp,
  ServersUsedUpTag,
  TotalQuotaTag,
} from "@/components/tg/tg-quota";
import { TgTabBar } from "@/components/tg/tg-tabbar";
import {
  Avatar,
  INNER_CARD_CLASS,
  Tag,
  TitlePill,
  accountState,
} from "@/components/tg/tg-ui";
import {
  recentViewed,
  rememberViewed,
  tgViewPath,
} from "@/components/tg/tg-view";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { getAdminFlag, isRestricted } from "@/utils/session";

function UserRow({ u, onOpen }: { u: TgViewUser; onOpen: () => void }) {
  const used = anyUsedUp(u);
  const state = accountState(u.status, u.expTime);
  // only an account that does not work says so (正常 is the default)
  const off = u.status === 0 || (u.expTime > 0 && u.expTime <= Date.now());

  return (
    <button
      className={`${INNER_CARD_CLASS} flex w-full items-center gap-2.5 px-3 py-2.5 text-left transition-opacity active:opacity-70`}
      data-tg-view-pick={u.id}
      type="button"
      onClick={onOpen}
    >
      <span className="relative shrink-0">
        <Avatar id={u.id} name={u.name} size={36} />
        {used ? (
          <span
            aria-label="有额度已用完"
            className="absolute -right-0.5 -top-0.5 h-3 w-3 rounded-full bg-red-500 ring-2 ring-white dark:ring-zinc-900"
            data-tg-view-used-up=""
          />
        ) : null}
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="flex min-w-0 items-center gap-1.5">
          <span className="min-w-0 truncate text-[15px] font-semibold leading-5">
            {u.name}
          </span>
          {off ? (
            <Tag className="shrink-0" tone={state.tone}>
              {state.text}
            </Tag>
          ) : null}
        </span>
        <span className="flex min-w-0 flex-wrap gap-1">
          <TotalQuotaTag b={u} />
          <ServersUsedUpTag b={u} />
        </span>
      </span>
      <ChevronRight aria-hidden className="h-4 w-4 shrink-0 text-default-400" />
    </button>
  );
}

export default function TgUsersPage() {
  const navigate = useNavigate();
  const admin = getAdminFlag() && !isRestricted();
  const [users, setUsers] = useState<TgViewUser[] | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [q, setQ] = useState("");
  const [recent] = useState(() => recentViewed());

  const load = useCallback(async () => {
    setBusy(true);
    const res = await getTgViewUsers();

    setBusy(false);
    if (res.code === 0 && res.data) {
      setUsers(res.data.users || []);
      setError("");
    } else setError(res.msg || "读取失败");
  }, []);

  useEffect(() => {
    if (admin) void load();
  }, [admin, load]);

  const { recentRows, rest } = useMemo(() => {
    const list = users ?? [];
    const key = q.trim().toLowerCase();
    const match = (u: TgViewUser) =>
      !key || u.name.toLowerCase().includes(key) || String(u.id) === key;
    const byId = new Map(list.map((u) => [u.id, u]));
    const top = key
      ? []
      : recent.map((id) => byId.get(id)).filter((u): u is TgViewUser => !!u);
    const topIds = new Set(top.map((u) => u.id));

    return {
      recentRows: top,
      rest: list.filter((u) => match(u) && !topIds.has(u.id)),
    };
  }, [users, q, recent]);

  if (!admin) return <Navigate replace to="/tg" />;

  const open = (id: number) => {
    rememberViewed(id);
    navigate(tgViewPath(id));
  };

  return (
    <div
      data-tg-users-page
      className="min-h-screen bg-background text-foreground"
    >
      <div className="mx-auto max-w-md space-y-3 px-3 pb-28 pt-3">
        <div className="flex items-center gap-2 px-0.5">
          <TitlePill icon={<UserSearch />} tone="violet">
            查看用户
          </TitlePill>
          <HelpTip label="查看用户">
            点一个用户，打开他的「我的状态」和「线路状态」，和他自己看到的一样，只读：不能改他的设置，也不会诊断他的线路。红点
            = 总额或某台服务器的额度已用完。
          </HelpTip>
          <span className="flex-1" />
          <button
            aria-label="刷新"
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-teal-100 text-teal-600 transition-opacity active:opacity-70 disabled:opacity-60 dark:bg-teal-500/20 dark:text-teal-400"
            disabled={busy}
            type="button"
            onClick={() => void load()}
          >
            <RefreshCw className={`h-4 w-4 ${busy ? "animate-spin" : ""}`} />
          </button>
        </div>

        <label className="flex h-10 items-center gap-2 rounded-xl bg-default-100 px-3 dark:bg-default-50">
          <Search aria-hidden className="h-4 w-4 shrink-0 text-default-400" />
          <input
            className="min-w-0 flex-1 bg-transparent text-sm outline-none placeholder:text-default-400"
            data-tg-view-search=""
            placeholder="搜索用户名"
            type="search"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
        </label>

        {!users ? (
          <div className="flex justify-center py-10">
            {error ? (
              <div className="text-center">
                <p className="text-sm text-danger">{error}</p>
                <Button
                  className="mt-3"
                  color="primary"
                  size="sm"
                  variant="flat"
                  onPress={() => void load()}
                >
                  重试
                </Button>
              </div>
            ) : (
              <Spinner size="lg" />
            )}
          </div>
        ) : (
          <>
            {recentRows.length > 0 ? (
              <TgSectionCard
                data-tg-view-recent=""
                icon={<UserSearch />}
                section="recent"
                tip="这台设备上最近查看过的用户，最近的在前。"
                title="最近查看"
                tone="violet"
              >
                <div className="mt-2.5 space-y-2">
                  {recentRows.map((u) => (
                    <UserRow key={u.id} u={u} onOpen={() => open(u.id)} />
                  ))}
                </div>
              </TgSectionCard>
            ) : null}
            <TgSectionCard
              data-tg-view-all=""
              icon={<UserSearch />}
              section="all"
              tip="最近有流量的在前；同一天的，有额度用完的在前，再按已用多少。总额 = 他的账号总流量（和他「我的状态」一样）。"
              title={q.trim() ? `搜索结果 · ${rest.length}` : "全部用户"}
              tone="teal"
            >
              {rest.length === 0 ? (
                <p className="py-6 text-center text-sm text-default-500">
                  {q.trim() ? "没有匹配的用户" : "还没有用户"}
                </p>
              ) : (
                <div className="mt-2.5 space-y-2">
                  {rest.map((u) => (
                    <UserRow key={u.id} u={u} onOpen={() => open(u.id)} />
                  ))}
                </div>
              )}
            </TgSectionCard>
          </>
        )}
      </div>
      <TgTabBar />
    </div>
  );
}
