// Plan 417 round 2 「我的状态」 (/tg): the light page the Telegram Mini App
// opens first. Plan 419 redesign in the panel's 主页 look, top → bottom:
// 账号 header (role / state / small 到期 / an eye-catching 切换账号) →
// 订阅 (copy per client) → 流量 (总流量 → 入口服务器 → 落地服务器 → 节点;
// round 2: three separate cards, see tg-traffic.tsx) →
// 状态 → 接收通知 → 管理 (admins); round 3: a bottom tab bar 我的状态 ·
// 线路状态 · 完整面板 (components/tg/tg-tabbar.tsx).
// One API call (POST /api/v1/tg/status) on open + a manual 刷新, no timers;
// its own lazy chunk; existing pages are not touched.
// Plan 435: 账号 + 总流量 as two small tiles side by side (主页 MetricCard
// look; 切换账号 = the purple ⇄ in the 账号 tile), one slim 订阅 strip
// (tg-status-top.tsx); 入口服务器 / 落地服务器 in the 线路状态 section look.
// 状态 / 通知 as two tiles = a gallery variant (BOTTOM_TILES).
// Plan 445: `?view=<id>` (admin only) = that user's page, read-only — the
// 「正在查看」 banner on top; no 接收通知 switch, 去绑定, 切换账号, 管理 or
// 完整面板 (复制订阅 stays).

import type { TgStatus } from "@/api/tgpanel";

import { Suspense, lazy, useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Activity, Bell, Megaphone, Shield, Users } from "lucide-react";

import { getTgStatus, getTgViewStatus } from "@/api/tgpanel";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { TgNotifyRow, tgNotifyHint } from "@/components/tg/tg-bind-panel";
import { Tile, TileHead } from "@/components/tg/tg-cards";
import { AccountTile, SubStrip } from "@/components/tg/tg-status-top";
import { TgTabBar } from "@/components/tg/tg-tabbar";
import { EntryCard, FlowTile, LandingCard } from "@/components/tg/tg-traffic";
import { IconTile, Section, Tag } from "@/components/tg/tg-ui";
import {
  TgViewBanner,
  exitTgView,
  rememberViewed,
  useTgViewId,
} from "@/components/tg/tg-view";
import { isRestricted } from "@/utils/session";
import { isTelegramMode, tgLinkedAccounts } from "@/utils/tg-webapp";

const TgBroadcastDialog = lazy(() =>
  import("@/components/tg/tg-broadcast-dialog").then((m) => ({
    default: m.TgBroadcastDialog,
  })),
);
const TgLinksDialog = lazy(() => import("@/components/tg/tg-links-dialog"));

/** Plan 435 gallery variant: 状态 and 通知 as two small tiles side by side
 *  (only when both are shown); false = the full-width cards as before. */
const BOTTOM_TILES: boolean = false;

/** 转发规则 / 落地节点 counts with tinted state tags. */
function StateRows({ st, tile }: { st: TgStatus; tile: boolean }) {
  const f = st.forwards;
  const l = st.landings;

  if (f.total + l.total === 0) {
    return <p className="text-sm text-default-500">还没有转发规则和落地节点</p>;
  }
  // tile: the tags go under their count (a half-width tile is too narrow)
  const row = tile
    ? "flex flex-col items-start gap-1"
    : "flex flex-wrap items-center justify-between gap-2";
  const tags = tile
    ? "flex flex-wrap gap-1"
    : "flex flex-wrap justify-end gap-1";

  return (
    <div className={tile ? "space-y-2" : "space-y-2.5"}>
      <div className={row}>
        <span className="text-sm">
          {tile ? "转发" : "转发规则"}{" "}
          <span className="font-semibold">{f.total}</span> 条
        </span>
        <span className={tags}>
          <Tag tone="green">运行 {f.running}</Tag>
          {f.offline ? <Tag tone="red">离线 {f.offline}</Tag> : null}
          {f.paused ? <Tag tone="slate">暂停 {f.paused}</Tag> : null}
          {f.abnormal ? <Tag tone="amber">异常 {f.abnormal}</Tag> : null}
        </span>
      </div>
      <div className={row}>
        <span className="text-sm">
          {tile ? "落地" : "落地节点"}{" "}
          <span className="font-semibold">{l.total}</span> 个
        </span>
        <span className={tags}>
          <Tag tone="green">在线 {l.online}</Tag>
          {l.offline ? <Tag tone="red">离线 {l.offline}</Tag> : null}
          {l.disabled ? <Tag tone="slate">停用 {l.disabled}</Tag> : null}
        </span>
      </div>
    </div>
  );
}

export default function TgStatusPage() {
  const navigate = useNavigate();
  const viewId = useTgViewId();
  const viewing = viewId !== null;
  const [st, setSt] = useState<TgStatus | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [dialog, setDialog] = useState<"" | "broadcast" | "links">("");

  const load = useCallback(async () => {
    setBusy(true);
    const res = viewId ? await getTgViewStatus(viewId) : await getTgStatus();

    setBusy(false);
    if (res.code === 0 && res.data) {
      setSt(res.data);
      setError("");
    } else setError(res.msg || "读取失败");
  }, [viewId]);

  useEffect(() => {
    setSt(null);
    void load();
    if (viewId) rememberViewed(viewId);
  }, [load, viewId]);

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
              {viewing ? (
                <Button
                  color="danger"
                  size="sm"
                  variant="flat"
                  onPress={() => exitTgView(navigate)}
                >
                  退出查看
                </Button>
              ) : (
                <Button color="primary" size="sm" onPress={openPanel}>
                  打开完整面板
                </Button>
              )}
            </div>
          </div>
        ) : (
          <Spinner size="lg" />
        )}
      </div>
    );
  }

  const accounts = isTelegramMode() && !viewing ? tgLinkedAccounts() : [];
  const multi = accounts.length > 1;
  const onNotify = (v: { notify?: boolean; blocked?: boolean }) =>
    setSt((cur) =>
      cur
        ? {
            ...cur,
            tg: { ...cur.tg, notify: v.notify !== false, blocked: v.blocked },
          }
        : cur,
    );
  const notifyTag = (
    <Tag tone={st.tg.notify ? "green" : "slate"}>
      {st.tg.notify ? "已开启" : "已关闭"}
    </Tag>
  );
  const bottomTiles = BOTTOM_TILES && st.tg.bound && !viewing;

  return (
    <div
      data-tg-status-page
      className="min-h-screen bg-background text-foreground"
      data-tg-viewing={viewing ? "" : undefined}
    >
      {viewing ? (
        <TgViewBanner name={st.user.name} onExit={() => exitTgView(navigate)} />
      ) : null}
      <div className="mx-auto max-w-md space-y-3 px-3 pb-28 pt-3">
        {/* 1. 账号 + 总流量 (plan 435: two tiles), 订阅 strip */}
        <div className="grid grid-cols-2 gap-3" data-tg-status-top="">
          <AccountTile multi={multi} st={st} />
          <FlowTile busy={busy} st={st} onRefresh={() => void load()} />
        </div>
        {st.subEnabled ? <SubStrip st={st} /> : null}

        {/* 2. 入口服务器 / 落地服务器 (plan 435: 线路状态 section look) */}
        <EntryCard st={st} />
        <LandingCard st={st} />

        {/* 3. 状态 + 4. 通知 */}
        {bottomTiles ? (
          <div className="grid grid-cols-2 gap-3" data-tg-status-bottom="">
            <Tile name="state">
              <TileHead
                corner={<IconTile icon={<Activity />} tone="orange" />}
                title="状态"
              />
              <div className="mt-1.5">
                <StateRows tile st={st} />
              </div>
            </Tile>
            <Tile name="notify">
              <TileHead
                corner={<IconTile icon={<Bell />} tone="amber" />}
                tip={tgNotifyHint(st.tg.notify)}
                title="通知"
              />
              <div className="mt-1.5 flex">{notifyTag}</div>
              <TgNotifyRow
                className="mt-auto items-center pt-2.5"
                hint={false}
                self={true}
                view={st.tg}
                onChanged={onNotify}
              />
            </Tile>
          </div>
        ) : (
          <>
            <Section
              icon={<Activity />}
              name="state"
              title="状态"
              tone="orange"
            >
              <StateRows st={st} tile={false} />
            </Section>
            {viewing ? (
              // Plan 445: his 通知 state, read only (no switch, no 去绑定).
              <Section
                extra={
                  st.tg.bound ? (
                    notifyTag
                  ) : (
                    <Tag tone="slate">未绑定 Telegram</Tag>
                  )
                }
                icon={<Bell />}
                name="notify"
                title="通知"
                tone="amber"
              >
                <p className="text-sm text-default-600">
                  {st.tg.bound
                    ? `已绑定 Telegram${st.tg.tgUsername ? ` @${st.tg.tgUsername}` : st.tg.tgName ? `（${st.tg.tgName}）` : ""}${st.tg.blocked ? "，已屏蔽机器人" : ""}`
                    : "还没有绑定 Telegram"}
                </p>
              </Section>
            ) : st.tg.bound ? (
              <Section
                extra={notifyTag}
                icon={<Bell />}
                name="notify"
                title="通知"
                tone="amber"
              >
                <TgNotifyRow
                  className=""
                  self={true}
                  view={st.tg}
                  onChanged={onNotify}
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
          </>
        )}

        {/* 5. 管理（只有管理员） */}
        {st.admin && !viewing ? (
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

      {/* Round 3: 我的状态 · 线路状态 · 完整面板 */}
      <TgTabBar />

      {st.admin && !viewing && dialog ? (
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
