// Plan 417 round 2 「我的状态」 (/tg): the light page the Telegram Mini App
// opens first — account, traffic, expiry, subscriptions (copy per client),
// forwards / landing nodes, 接收通知, an admin card, and 「打开完整面板」.
// One API call (POST /api/v1/tg/status), its own lazy chunk, the panel's
// own tokens (follows light / dark); existing pages are not touched.

import type { TgStatus } from "@/api/tgpanel";

import { Suspense, lazy, useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import toast from "react-hot-toast";

import { getTgStatus } from "@/api/tgpanel";
import { subLinkURL } from "@/api/sub-link";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { TgNotifyRow, tgWho } from "@/components/tg/tg-bind-panel";
import { copyToClipboard } from "@/pages/landing/link-card";
import { isRestricted } from "@/utils/session";
import {
  isTelegramMode,
  requestAccountSwitch,
  tgLinkedAccounts,
} from "@/utils/tg-webapp";

const TgBroadcastDialog = lazy(() =>
  import("@/components/tg/tg-broadcast-dialog").then((m) => ({
    default: m.TgBroadcastDialog,
  })),
);
const TgLinksDialog = lazy(() => import("@/components/tg/tg-links-dialog"));

const GB = 1024 * 1024 * 1024;
const DAY = 86_400_000;

const CARD = "rounded-2xl border border-divider bg-content1 p-4 shadow-sm";
const LABEL = "text-xs text-default-500";
const PILL =
  "inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-xs font-medium leading-4";
const TONE = {
  green:
    "bg-emerald-500/15 text-emerald-700 dark:bg-emerald-400/20 dark:text-emerald-300",
  red: "bg-red-500/15 text-red-700 dark:bg-red-400/20 dark:text-red-300",
  amber:
    "bg-amber-500/15 text-amber-700 dark:bg-amber-400/20 dark:text-amber-300",
  slate:
    "bg-slate-500/10 text-slate-600 dark:bg-slate-400/15 dark:text-slate-300",
  sky: "bg-sky-500/15 text-sky-700 dark:bg-sky-400/20 dark:text-sky-300",
};

function Pill({
  tone,
  children,
}: {
  tone: keyof typeof TONE;
  children: React.ReactNode;
}) {
  return <span className={`${PILL} ${TONE[tone]}`}>{children}</span>;
}

/** Same units as the 主页 cards: B / KB / MB / GB, 2 decimals. */
function bytes(v: number) {
  if (!v || v <= 0) return "0 B";
  if (v < 1024) return `${v} B`;
  if (v < 1024 * 1024) return `${(v / 1024).toFixed(2)} KB`;
  if (v < GB) return `${(v / (1024 * 1024)).toFixed(2)} MB`;

  return `${(v / GB).toFixed(2)} GB`;
}

/** yyyy-mm-dd in Taiwan time (the panel's dates). */
function twDate(ms: number) {
  const p = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Taipei",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).formatToParts(new Date(ms));
  const g = (t: string) => p.find((x) => x.type === t)?.value ?? "";

  return `${g("year")}-${g("month")}-${g("day")}`;
}

/** 「x 天后重置」 like the 主页 card (day of month, 0 = 不重置). */
function resetText(day: number) {
  if (!day) return "不重置";
  const now = new Date();
  let days: number;

  if (day > now.getDate()) days = day - now.getDate();
  else {
    const next = new Date(now.getFullYear(), now.getMonth() + 1, day);

    days = Math.ceil((next.getTime() - now.getTime()) / DAY);
  }
  const when =
    days <= 0 ? "今天重置" : days === 1 ? "明天重置" : `${days} 天后重置`;

  return `每月 ${day} 号 · ${when}`;
}

/** Client formats of a subscription link (?t=, as the panel serves them). */
const CLIENTS: { t: string; label: string }[] = [
  { t: "clash", label: "Clash / Mihomo / Stash" },
  { t: "singbox", label: "sing-box" },
  { t: "base64", label: "Shadowrocket / v2rayN / v2rayNG" },
  { t: "surge", label: "Surge" },
  { t: "surfboard", label: "Surfboard" },
  { t: "loon", label: "Loon" },
  { t: "qx", label: "Quantumult X" },
];

function SubRow({ sub }: { sub: TgStatus["subs"][number] }) {
  const [t, setT] = useState("");
  const copy = async () => {
    const url = subLinkURL(sub.token) + (t ? `?t=${t}` : "");

    if (await copyToClipboard(url)) toast.success("订阅链接已复制");
    else toast.error("复制失败，请到完整面板「订阅」页复制");
  };

  return (
    <div className="space-y-2" data-tg-status-sub={sub.id}>
      <div className="truncate text-base font-medium">{sub.name || "订阅"}</div>
      <div className="flex gap-2">
        <select
          aria-label="客户端"
          className="h-10 min-w-0 flex-1 rounded-xl border border-default-200 bg-default-100 px-3 text-sm text-foreground outline-none focus:border-primary"
          value={t}
          onChange={(e) => setT(e.target.value)}
        >
          <option value="">自动识别客户端</option>
          {CLIENTS.map((c) => (
            <option key={c.t} value={c.t}>
              {c.label}
            </option>
          ))}
        </select>
        <Button
          className="h-10 shrink-0 px-4"
          color="primary"
          onPress={() => void copy()}
        >
          复制订阅
        </Button>
      </div>
    </div>
  );
}

export default function TgStatusPage() {
  const navigate = useNavigate();
  const [st, setSt] = useState<TgStatus | null>(null);
  const [error, setError] = useState("");
  const [dialog, setDialog] = useState<"" | "broadcast" | "links">("");

  const load = useCallback(async () => {
    const res = await getTgStatus();

    if (res.code === 0 && res.data) {
      setSt(res.data);
      setError("");
    } else setError(res.msg || "读取失败");
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const openPanel = () => navigate(isRestricted() ? "/myhome" : "/dashboard");

  if (!st) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background px-6 text-foreground">
        {error ? (
          <div className="text-center">
            <p className="text-sm text-danger">{error}</p>
            <div className="mt-4 flex justify-center gap-2">
              <Button size="sm" variant="flat" onPress={() => void load()}>
                重试
              </Button>
              <Button color="primary" size="sm" onPress={openPanel}>
                打开完整面板
              </Button>
            </div>
          </div>
        ) : (
          <Spinner size="lg" />
        )}
      </div>
    );
  }

  const u = st.user;
  const used = u.inFlow + u.outFlow;
  const unlimited = u.flowGb >= 99999;
  const total = u.flowGb * GB;
  const pct = !unlimited && total > 0 ? (used / total) * 100 : 0;
  const now = Date.now();
  const daysLeft = u.expTime > 0 ? Math.ceil((u.expTime - now) / DAY) : 0;
  const multi = isTelegramMode() && tgLinkedAccounts().length > 1;
  const f = st.forwards;
  const l = st.landings;

  return (
    <div
      data-tg-status-page
      className="min-h-screen bg-background text-foreground"
    >
      <div className="mx-auto max-w-md space-y-3 px-4 pb-28 pt-4">
        {/* 账号 */}
        <section className={CARD} data-tg-status-card="account">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="truncate text-xl font-semibold">{u.name}</div>
              <div className="mt-1 flex flex-wrap items-center gap-1.5">
                <Pill tone={u.roleId === 0 ? "sky" : "slate"}>
                  {u.roleId === 0 ? "管理员" : "用户"}
                </Pill>
                {u.status === 0 ? (
                  <Pill tone="slate">已停用</Pill>
                ) : u.expired ? (
                  <Pill tone="red">已过期</Pill>
                ) : (
                  <Pill tone="green">正常</Pill>
                )}
              </div>
              {st.tg.bound ? (
                <div className="mt-1.5 truncate text-xs text-default-500">
                  Telegram：{tgWho(st.tg.tgUsername, st.tg.tgName)}
                </div>
              ) : null}
            </div>
            {multi ? (
              <Button size="sm" variant="flat" onPress={requestAccountSwitch}>
                切换账号
              </Button>
            ) : null}
          </div>
        </section>

        {/* 流量 */}
        <section className={CARD} data-tg-status-card="flow">
          <div className={LABEL}>流量</div>
          <div className="mt-1 flex items-baseline justify-between gap-2">
            <span className="text-2xl font-semibold">{bytes(used)}</span>
            <span className="text-sm text-default-500">
              / {unlimited ? "无限制" : `${u.flowGb} GB`}
            </span>
          </div>
          {!unlimited ? (
            <div className="mt-2 h-2 overflow-hidden rounded-full bg-default-100">
              <div
                className={`h-full rounded-full ${
                  pct >= 90
                    ? "bg-danger"
                    : pct >= 75
                      ? "bg-warning"
                      : "bg-primary"
                }`}
                style={{ width: `${Math.min(100, pct)}%` }}
              />
            </div>
          ) : null}
          <div className="mt-2 flex items-center justify-between gap-2 text-sm text-default-600">
            <span>{!unlimited ? `已用 ${pct.toFixed(1)}%` : "已用"}</span>
            <span>{resetText(u.resetDay)}</span>
          </div>
          <div className="mt-1 flex items-center justify-between gap-2 text-sm text-default-500">
            <span>上传 / 下载</span>
            <span>
              ↑{bytes(u.inFlow)} ↓{bytes(u.outFlow)}
            </span>
          </div>
        </section>

        {/* 到期 */}
        <section className={CARD} data-tg-status-card="expiry">
          <div className={LABEL}>到期</div>
          <div className="mt-1 flex items-baseline justify-between gap-2">
            <span className="text-lg font-semibold">
              {u.expTime > 0 ? twDate(u.expTime) : "永久"}
            </span>
            {u.expTime > 0 ? (
              u.expired ? (
                <span className="text-sm font-medium text-danger">已过期</span>
              ) : (
                <span
                  className={`text-sm ${daysLeft <= 7 ? "font-medium text-warning-600 dark:text-warning-400" : "text-default-500"}`}
                >
                  {daysLeft <= 1 ? "1 天内到期" : `${daysLeft} 天后到期`}
                </span>
              )
            ) : null}
          </div>
        </section>

        {/* 订阅 */}
        {st.subEnabled ? (
          <section className={CARD} data-tg-status-card="subs">
            <div className={`${LABEL} mb-2`}>订阅</div>
            {st.subs.length === 0 ? (
              <p className="text-sm text-default-500">
                还没有订阅链接，可以在完整面板「订阅」页生成。
              </p>
            ) : (
              <div className="space-y-4">
                {st.subs.map((s) => (
                  <SubRow key={s.id} sub={s} />
                ))}
              </div>
            )}
          </section>
        ) : null}

        {/* 状态 */}
        <section className={CARD} data-tg-status-card="state">
          <div className={`${LABEL} mb-2`}>状态</div>
          {f.total + l.total === 0 ? (
            <p className="text-sm text-default-500">还没有转发规则和落地节点</p>
          ) : (
            <div className="space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-sm">转发规则 {f.total} 条</span>
                <span className="flex flex-wrap justify-end gap-1">
                  <Pill tone="green">运行 {f.running}</Pill>
                  {f.offline ? <Pill tone="red">离线 {f.offline}</Pill> : null}
                  {f.paused ? <Pill tone="slate">暂停 {f.paused}</Pill> : null}
                  {f.abnormal ? (
                    <Pill tone="amber">异常 {f.abnormal}</Pill>
                  ) : null}
                </span>
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-sm">落地节点 {l.total} 个</span>
                <span className="flex flex-wrap justify-end gap-1">
                  <Pill tone="green">在线 {l.online}</Pill>
                  {l.offline ? <Pill tone="red">离线 {l.offline}</Pill> : null}
                  {l.disabled ? (
                    <Pill tone="slate">停用 {l.disabled}</Pill>
                  ) : null}
                </span>
              </div>
            </div>
          )}
        </section>

        {/* 通知 */}
        {st.tg.bound ? (
          <TgNotifyRow
            className={CARD}
            self={true}
            view={st.tg}
            onChanged={(v) =>
              setSt((cur) =>
                cur
                  ? {
                      ...cur,
                      tg: {
                        ...cur.tg,
                        notify: v.notify !== false,
                        blocked: v.blocked,
                      },
                    }
                  : cur,
              )
            }
          />
        ) : st.tg.enabled ? (
          <section className={CARD} data-tg-status-card="unbound">
            <div className={LABEL}>通知</div>
            <p className="mt-1 text-sm text-default-600">
              还没有绑定 Telegram，绑定后可以在 Telegram 里收通知。
            </p>
            <div className="mt-2 flex justify-end">
              <Button
                size="sm"
                variant="flat"
                onPress={() => navigate("/profile")}
              >
                去绑定
              </Button>
            </div>
          </section>
        ) : null}

        {/* 管理（只有管理员） */}
        {st.admin ? (
          <section className={CARD} data-tg-status-card="admin">
            <div className={LABEL}>管理</div>
            <p className="mt-1 text-sm text-default-600">
              已绑定 {st.admin.people} 人（{st.admin.boundAccounts} 个账号）
              {st.admin.notifyOff ? ` · 关闭通知 ${st.admin.notifyOff}` : ""}
              {st.admin.blocked ? ` · 屏蔽机器人 ${st.admin.blocked}` : ""}
            </p>
            <div className="mt-3 grid grid-cols-2 gap-2">
              <Button
                color="primary"
                variant="flat"
                onPress={() => setDialog("broadcast")}
              >
                发送通知
              </Button>
              <Button variant="flat" onPress={() => setDialog("links")}>
                用户 TG 绑定
              </Button>
            </div>
          </section>
        ) : null}
      </div>

      <div className="fixed inset-x-0 bottom-0 border-t border-divider bg-background/95 px-4 pb-[max(12px,env(safe-area-inset-bottom))] pt-3 backdrop-blur">
        <div className="mx-auto max-w-md">
          <Button
            data-tg-open-panel
            className="w-full"
            color="primary"
            size="lg"
            onPress={openPanel}
          >
            打开完整面板
          </Button>
        </div>
      </div>

      {st.admin && dialog ? (
        <Suspense fallback={null}>
          {dialog === "broadcast" ? (
            <TgBroadcastDialog isOpen onClose={() => setDialog("")} />
          ) : (
            <TgLinksDialog isOpen onClose={() => setDialog("")} />
          )}
        </Suspense>
      ) : null}
    </div>
  );
}
