// Plan 417 round 2 「我的状态」 (/tg): the light page the Telegram Mini App
// opens first. Plan 419 redesign in the panel's 主页 look, top → bottom:
// 账号 header (role / state / small 到期 / an eye-catching 切换账号) →
// 订阅 (copy per client) → 流量 (总流量 → 入口服务器 → 落地服务器 → 节点) →
// 状态 → 接收通知 → 管理 (admins) → 「打开完整面板」.
// One API call (POST /api/v1/tg/status) on open + a manual 刷新, no timers;
// its own lazy chunk; existing pages are not touched.

import type { TgStatus } from "@/api/tgpanel";

import { Suspense, lazy, useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import toast from "react-hot-toast";
import {
  Activity,
  ArrowLeftRight,
  Bell,
  CalendarClock,
  ChartColumn,
  Copy,
  LayoutDashboard,
  Link2,
  Megaphone,
  RefreshCw,
  Send,
  Shield,
  Users,
} from "lucide-react";

import { getTgStatus } from "@/api/tgpanel";
import { subLinkURL } from "@/api/sub-link";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody } from "@/shadcn-bridge/heroui/card";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { TgNotifyRow, tgWho } from "@/components/tg/tg-bind-panel";
import { ServerTraffic, TotalFlow } from "@/components/tg/tg-traffic";
import {
  Avatar,
  Section,
  Tag,
  accountState,
  expiryInfo,
} from "@/components/tg/tg-ui";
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
    <div
      className="rounded-lg border border-divider bg-content1 p-2.5"
      data-tg-status-sub={sub.id}
    >
      <div className="flex items-center gap-1.5">
        <Link2
          aria-hidden
          className="h-4 w-4 shrink-0 text-violet-600 dark:text-violet-400"
        />
        <span className="min-w-0 truncate text-sm font-semibold text-foreground">
          {sub.name || "订阅"}
        </span>
      </div>
      <div className="mt-2 flex gap-2">
        <select
          aria-label="客户端"
          className="h-9 min-w-0 flex-1 rounded-lg border-0 bg-violet-500/10 px-2.5 text-sm font-medium text-violet-800 outline-none focus:ring-2 focus:ring-violet-400/50 dark:bg-violet-400/15 dark:text-violet-200"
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
          className="h-9 shrink-0 gap-1.5 px-3.5 font-semibold"
          color="primary"
          size="sm"
          startContent={<Copy className="h-4 w-4" />}
          onPress={() => void copy()}
        >
          复制订阅
        </Button>
      </div>
    </div>
  );
}

const HEADER_CARD =
  "border border-teal-200/80 bg-gradient-to-br from-teal-50/90 via-background to-sky-50/80 shadow-md dark:border-teal-500/25 dark:from-teal-950/30 dark:via-background dark:to-sky-950/20";

export default function TgStatusPage() {
  const navigate = useNavigate();
  const [st, setSt] = useState<TgStatus | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [dialog, setDialog] = useState<"" | "broadcast" | "links">("");

  const load = useCallback(async () => {
    setBusy(true);
    const res = await getTgStatus();

    setBusy(false);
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
              <Button
                color="primary"
                size="sm"
                variant="flat"
                onPress={() => void load()}
              >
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
  const accounts = isTelegramMode() ? tgLinkedAccounts() : [];
  const multi = accounts.length > 1;
  const state = accountState(u.status, u.expTime);
  const exp = expiryInfo(u.expTime);
  const f = st.forwards;
  const l = st.landings;
  const admin = u.roleId === 0;

  return (
    <div
      data-tg-status-page
      className="min-h-screen bg-background text-foreground"
    >
      <div className="mx-auto max-w-md space-y-3 px-3 pb-28 pt-3">
        {/* 1. 账号 */}
        <Card className={HEADER_CARD} data-tg-status-card="account">
          <CardBody className="p-3.5">
            <div className="flex items-start gap-3">
              <Avatar id={u.id} name={u.name} />
              <div className="min-w-0 flex-1">
                <div className="truncate text-lg font-semibold leading-6">
                  {u.name}
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-1.5">
                  <Tag tone={admin ? "blue" : "teal"}>
                    {admin ? "管理员" : "用户"}
                  </Tag>
                  <Tag tone={state.tone}>{state.text}</Tag>
                </div>
              </div>
              {multi ? (
                <Button
                  data-tg-switch
                  className="shrink-0 gap-1.5 font-semibold ring-1 ring-secondary-300/70 dark:ring-secondary-500/40"
                  color="secondary"
                  size="sm"
                  startContent={<ArrowLeftRight className="h-4 w-4" />}
                  variant="flat"
                  onPress={requestAccountSwitch}
                >
                  切换账号
                </Button>
              ) : null}
            </div>
            <div className="mt-3 flex flex-wrap gap-1.5">
              <Tag icon={<CalendarClock />} tone={exp.tone}>
                {exp.text}
              </Tag>
              {multi ? (
                <Tag icon={<Users />} tone="violet">
                  此 TG 绑定 {accounts.length} 个账号
                </Tag>
              ) : null}
              {st.tg.bound ? (
                <Tag icon={<Send />} tone="sky">
                  {tgWho(st.tg.tgUsername, st.tg.tgName)}
                </Tag>
              ) : null}
            </div>
          </CardBody>
        </Card>

        {/* 2. 订阅 */}
        {st.subEnabled ? (
          <Section
            extra={
              st.subs.length > 0 ? (
                <Tag tone="violet">{st.subs.length} 条</Tag>
              ) : null
            }
            icon={<Link2 />}
            name="subs"
            title="订阅"
            tone="violet"
          >
            {st.subs.length === 0 ? (
              <p className="text-sm text-default-500">
                还没有订阅链接，可以在完整面板「订阅」页生成。
              </p>
            ) : (
              <div className="space-y-2">
                {st.subs.map((s) => (
                  <SubRow key={s.id} sub={s} />
                ))}
              </div>
            )}
          </Section>
        ) : null}

        {/* 3. 流量 */}
        <Section
          action={
            <Button
              isIconOnly
              aria-label="刷新"
              className="h-8 w-8 min-w-8"
              color="primary"
              isDisabled={busy}
              size="sm"
              variant="flat"
              onPress={() => void load()}
            >
              <RefreshCw className={`h-4 w-4 ${busy ? "animate-spin" : ""}`} />
            </Button>
          }
          extra={
            st.traffic?.periodStart ? (
              <Tag tone="cyan">本期 {st.traffic.periodStart.slice(5)} 起</Tag>
            ) : null
          }
          icon={<ChartColumn />}
          name="flow"
          title="流量"
          tone="teal"
        >
          <TotalFlow st={st} />
          <div className="mt-4">
            <ServerTraffic st={st} />
          </div>
        </Section>

        {/* 4. 状态 */}
        <Section icon={<Activity />} name="state" title="状态" tone="orange">
          {f.total + l.total === 0 ? (
            <p className="text-sm text-default-500">还没有转发规则和落地节点</p>
          ) : (
            <div className="space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-sm">
                  转发规则 <span className="font-semibold">{f.total}</span> 条
                </span>
                <span className="flex flex-wrap justify-end gap-1">
                  <Tag tone="green">运行 {f.running}</Tag>
                  {f.offline ? <Tag tone="red">离线 {f.offline}</Tag> : null}
                  {f.paused ? <Tag tone="slate">暂停 {f.paused}</Tag> : null}
                  {f.abnormal ? (
                    <Tag tone="amber">异常 {f.abnormal}</Tag>
                  ) : null}
                </span>
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-sm">
                  落地节点 <span className="font-semibold">{l.total}</span> 个
                </span>
                <span className="flex flex-wrap justify-end gap-1">
                  <Tag tone="green">在线 {l.online}</Tag>
                  {l.offline ? <Tag tone="red">离线 {l.offline}</Tag> : null}
                  {l.disabled ? (
                    <Tag tone="slate">停用 {l.disabled}</Tag>
                  ) : null}
                </span>
              </div>
            </div>
          )}
        </Section>

        {/* 5. 通知 */}
        {st.tg.bound ? (
          <Section
            extra={
              <Tag tone={st.tg.notify ? "green" : "slate"}>
                {st.tg.notify ? "已开启" : "已关闭"}
              </Tag>
            }
            icon={<Bell />}
            name="notify"
            title="通知"
            tone="amber"
          >
            <TgNotifyRow
              className=""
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
          </Section>
        ) : st.tg.enabled ? (
          <Section icon={<Bell />} name="unbound" title="通知" tone="amber">
            <div className="flex items-center justify-between gap-3">
              <p className="text-sm text-default-600">
                还没有绑定 Telegram，绑定后可以在 Telegram 里收通知。
              </p>
              <Button
                className="shrink-0"
                color="primary"
                size="sm"
                variant="flat"
                onPress={() => navigate("/profile")}
              >
                去绑定
              </Button>
            </div>
          </Section>
        ) : null}

        {/* 6. 管理（只有管理员） */}
        {st.admin ? (
          <Section icon={<Shield />} name="admin" title="管理" tone="blue">
            <div className="flex flex-wrap gap-1.5">
              <Tag tone="sky">已绑定 {st.admin.people} 人</Tag>
              <Tag tone="teal">{st.admin.boundAccounts} 个账号</Tag>
              {st.admin.notifyOff ? (
                <Tag tone="amber">关闭通知 {st.admin.notifyOff}</Tag>
              ) : null}
              {st.admin.blocked ? (
                <Tag tone="red">屏蔽机器人 {st.admin.blocked}</Tag>
              ) : null}
            </div>
            <div className="mt-3 grid grid-cols-2 gap-2">
              <Button
                className="gap-1.5 font-semibold"
                color="success"
                startContent={<Megaphone className="h-4 w-4" />}
                variant="flat"
                onPress={() => setDialog("broadcast")}
              >
                发送通知
              </Button>
              <Button
                className="gap-1.5 font-semibold"
                color="secondary"
                startContent={<Users className="h-4 w-4" />}
                variant="flat"
                onPress={() => setDialog("links")}
              >
                用户 TG 绑定
              </Button>
            </div>
          </Section>
        ) : null}
      </div>

      <div className="fixed inset-x-0 bottom-0 border-t border-divider bg-background/95 px-4 pb-[max(12px,env(safe-area-inset-bottom))] pt-3 backdrop-blur">
        <div className="mx-auto max-w-md">
          <Button
            data-tg-open-panel
            className="w-full gap-2 font-semibold"
            color="primary"
            size="lg"
            startContent={<LayoutDashboard className="h-5 w-5" />}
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
