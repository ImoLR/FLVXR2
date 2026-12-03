import type { LeiKwanGrant } from "@/api/leikwan-line";
import type { LkAccItem } from "@/utils/lk-accordion";

import { AttentionIcon } from "@/pages/landing/admin-attention";
import { HelpTip, TipLines } from "@/components/help-tip";
import { Pill } from "@/pages/landing/pill";
import {
  AllowedEntriesPill,
  EntryDomainLine,
  GrantLimitPills,
  MainEntryPill,
} from "@/pages/leikwan/panel/entry-state";
import {
  LkCard,
  LkCardTitle,
  LkExpandCard,
  LkField,
} from "@/pages/leikwan/panel/layout-parts";
import {
  SwitchPills,
  TrafficPill,
  lkClock,
  lkSwitchingFrom,
  openConnsText,
} from "@/pages/leikwan/panel/live-switch";
import { PhoneMainChip } from "@/pages/leikwan/panel/phone-entry";
import { LK, fmtBytes } from "@/pages/leikwan/panel/shared";
import { UsageBar } from "@/pages/leikwan/panel/usage-parts";
import { Button } from "@/shadcn-bridge/heroui/button";

// Plan 376 r4 (user 12-03 night, r3 gallery): one 授权 card everywhere — the
// phone card the user liked (header: avatar + name + 主入口 chip; then label /
// value rows 主入口 · 限额 · 域名 · 备线 · 转发 · 旧入口 · 流量; then the
// buttons). Desktop shows it always open (`fixed`), H5 as the ＋/− row. The
// user's own 入口 card (his 利群汇聚 page) uses the same rows, names only —
// never an entry address. The user's 「流量」 card follows the admin's
// 「套餐流量 x / y ＋」 block.
// r5 (user 12-04, r4 gallery): the header is avatar + name (+ the orange
// 「管理员」 badge on the admin's own grant) — no 主入口 chip there, the 主入口
// row has it; that row keeps 「[百度云广州] 106.13.17.23」 on one line.

const initial = (name?: string) => (name || "?").slice(0, 1);

function GrantAvatar({ name }: { name?: string }) {
  return (
    <span className="flex h-[30px] w-[30px] shrink-0 items-center justify-center rounded-full bg-blue-500/15 text-[13px] font-semibold text-blue-700 dark:bg-blue-400/20 dark:text-blue-300">
      {initial(name)}
    </span>
  );
}

/** Plan 295: the 主入口 chip — red when offline, click = 换主入口; r3: amber
 *  「主入口 百度云广州 ➜ 阿里广州」 while the entry name is re-pointed. */
export function EntryChip({
  g,
  onEntry,
  prefix = "主入口 ",
}: {
  g: LeiKwanGrant;
  onEntry?: (g: LeiKwanGrant) => void;
  prefix?: string;
}) {
  const pill = (
    <MainEntryPill
      g={g}
      hint={onEntry ? " · 点一下换主入口" : ""}
      host={g.mainEntryHost}
      prefix={prefix}
    />
  );

  if (!onEntry) return pill;

  return (
    <button
      className="inline-flex min-w-0 max-w-full rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
      data-leikwan-entry-chip={g.userName}
      type="button"
      onClick={(e) => {
        e.stopPropagation();
        onEntry(g);
      }}
    >
      {pill}
    </button>
  );
}

/** 「MM-DD HH:mm」 of a timestamp (ms, or s from older payloads). */
function shortTime(t: number) {
  const d = new Date(t < 1e12 ? t * 1000 : t);
  const p = (n: number) => String(n).padStart(2, "0");

  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

/** Plan 272: the old 主入口 kept open after a change (grace). r4: `self` =
 *  the user's own card (「你」 in the hover text). */
export function GracePill({
  g,
  self = false,
}: {
  g: LeiKwanGrant;
  self?: boolean;
}) {
  if (!g.grace) return null;
  const name = g.grace.prevEntryName || `#${g.grace.prevEntryNodeId}`;

  // Plan 370: held until the entry name answers the new 主入口.
  if (g.grace.dnsWait)
    return (
      <span className="inline-flex min-w-0 max-w-full" data-leikwan-old="wait">
        <Pill
          wrap
          title={
            g.grace.drainNext
              ? `入口域名正在改指到新主入口；改好后旧入口「${g.grace.prevEntryName}」继续保留，5 分钟没有新连接后不再接新连接，已有连接用完自动关闭（最长各 2 小时，到点一定关闭）`
              : `入口域名正在改指到新主入口；改好后旧入口「${g.grace.prevEntryName}」再保留 3 分钟`
          }
          tone="amber"
        >
          {name} 保留中 · 等改指
        </Pill>
      </span>
    );
  // Plan 376: no fixed end — open while the user's clients still open
  // connections there, then only the established ones (收尾).
  if (g.grace.byTraffic)
    return (
      <span className="inline-flex min-w-0 max-w-full" data-leikwan-old="open">
        <Pill
          wrap
          title={`入口域名已指向新主入口。旧入口「${g.grace.prevEntryName}」还开着：5 分钟没有新连接后不再接新连接，已有连接用完自动关闭（最长各 2 小时${g.grace.closeBy ? `，最晚 ${lkClock(g.grace.closeBy)} 一定关闭` : ""}）`}
          tone="amber"
        >
          {name} 保留中
          {openConnsText(g)}
        </Pill>
      </span>
    );
  if (g.entryDomain?.state === "ready")
    return (
      <span className="inline-flex min-w-0 max-w-full" data-leikwan-old="grace">
        <Pill
          wrap
          title={`入口域名已指向新主入口，旧入口「${g.grace.prevEntryName}」到 ${shortTime(g.grace.until)} 停用（刷新订阅不会提前停用）`}
          tone="amber"
        >
          {name} 保留中 · 到 {shortTime(g.grace.until)}
        </Pill>
      </span>
    );

  return (
    <span className="inline-flex min-w-0 max-w-full" data-leikwan-old="grace">
      <Pill
        wrap
        title={`换主入口后旧入口「${g.grace.prevEntryName}」暂时保留：${self ? "你" : "这个用户"}刷新任一订阅后就停用，最晚到 ${shortTime(g.grace.until)}`}
        tone="amber"
      >
        {name} 保留中 · 最晚 {shortTime(g.grace.until)}
      </Pill>
    </span>
  );
}

/** The 备线 row: 开 / 关 (+ the 备线流量 used, purple = an amount). */
function BackupRow({ g, self }: { g: LeiKwanGrant; self: boolean }) {
  return (
    <LkField compact label="备线">
      <Pill
        title={
          g.backupLine
            ? "每条利群转发自动带一条备线：专线断了自动走备线，地址不变"
            : "利群转发不带备线"
        }
        tone={g.backupLine ? LK.ok : LK.off}
      >
        {g.backupLine ? "开" : "关"}
      </Pill>
      {(g.backupFlow || 0) > 0 && (
        <Pill
          title={`${self ? "你" : "这个用户"}的利群转发走备线用掉的流量，从上次重置算起（共用的备线只算一次）`}
          tone={LK.count}
        >
          已用 {fmtBytes(g.backupFlow)}
        </Pill>
      )}
    </LkField>
  );
}

/** 旧入口 (grace / winding down / clients still dialing a closed one). */
function OldRow({ g, self }: { g: LeiKwanGrant; self: boolean }) {
  if (!g.grace && !g.live?.old?.length && !g.live?.attempts?.length)
    return null;

  return (
    <LkField compact label="旧入口">
      <GracePill g={g} self={self} />
      <SwitchPills bare g={g} self={self} />
    </LkField>
  );
}

/** r3 variant B: one 「»»» X」 chip per entry with traffic. */
function FlowRow({ g }: { g: LeiKwanGrant }) {
  if (!g.live?.known) return null;

  return (
    <LkField compact label="流量">
      <TrafficPill live={g.live} />
    </LkField>
  );
}

/**
 * r5: the admin's 主入口 row — 「[百度云广州] 106.13.17.23」 on ONE line (the
 * IP 13 px, never wrapped or cut; a long entry name is cut with 「…」, the
 * full name in the hover text). Only while the name is re-pointed (the long
 * amber 「A ➜ B」 chip) may the IP drop under the chip.
 */
function MainEntryLine({
  g,
  onEntry,
}: {
  g: LeiKwanGrant;
  onEntry: (g: LeiKwanGrant) => void;
}) {
  const switching = g.mainEntryOnline !== false && !!lkSwitchingFrom(g);

  return (
    <span
      className={`flex min-w-0 max-w-full items-center gap-x-1.5 gap-y-0.5 ${switching ? "flex-wrap" : ""}`}
      data-leikwan-main-line={switching ? "wrap" : "one"}
    >
      <EntryChip g={g} prefix="" onEntry={onEntry} />
      {!!g.mainEntryHost && (
        <span
          className="shrink-0 whitespace-nowrap font-mono text-[13px] leading-5"
          data-leikwan-main-ip=""
        >
          {g.mainEntryHost}
        </span>
      )}
    </span>
  );
}

/** r5: why a grant's header carries the red ⚠ (the admin has to act). The
 *  collapsed H5 row lost its red 「主入口 离线」 chip, so the header says it. */
function grantAttention(g: LeiKwanGrant): string[] {
  const why: string[] = [];

  if (g.mainEntryOnline === false) why.push("主入口离线");
  if (g.entryDomain?.attention) why.push("入口域名要处理");
  if (g.live?.attempts?.length) why.push("客户端还在连已停用的旧入口");

  return why;
}

/** r5: the header's right side — the orange 「管理员」 badge (the signed-in
 *  admin's own grant). Other grants: nothing (avatar + name only). */
function GrantHeadBadge({ show }: { show: boolean }) {
  if (!show) return null;

  return (
    <span className="inline-flex shrink-0" data-leikwan-admin-badge="">
      <Pill title="这是你自己（管理员）的授权" tone={LK.admin}>
        管理员
      </Pill>
    </span>
  );
}

/**
 * The admin's 授权 card (desktop: `fixed`, always open; H5: a ＋/− row of
 * the grant list accordion).
 */
export function AdminGrantCard({
  g,
  me,
  phoneMain = false,
  item,
  revoking,
  onEntry,
  onRevoke,
}: {
  g: LeiKwanGrant;
  /** the signed-in admin's name (「管理员」 pill on his own grant) */
  me: string | null;
  /** Plan 297: this phone's entry is 手机本地 (own grant, App) */
  phoneMain?: boolean;
  /** H5: the row of the grant list accordion; absent = desktop (fixed) */
  item?: LkAccItem;
  revoking: boolean;
  onEntry: (g: LeiKwanGrant) => void;
  onRevoke: (g: LeiKwanGrant) => void;
}) {
  const showLimits = (g.flowLimitGb || 0) > 0 || (g.expireAt || 0) > 0;
  const showDomain = !!g.entryDomain && g.entryDomain.state !== "none";
  const isMe = !!me && g.userName === me;
  const attention = grantAttention(g);

  return (
    <LkExpandCard
      chip={isMe ? <GrantHeadBadge show /> : undefined}
      data-leikwan-grant-row={g.userName}
      fixed={!item}
      leading={<GrantAvatar name={g.userName} />}
      name={
        attention.length ? (
          <span className="inline-flex items-center gap-1">
            {g.userName}
            <span
              className="inline-flex"
              data-leikwan-grant-attention=""
              title={attention.join("；")}
            >
              <AttentionIcon level="error" />
            </span>
          </span>
        ) : (
          g.userName
        )
      }
      {...(item || { open: true })}
    >
      <LkField compact label="主入口">
        {phoneMain ? (
          <PhoneMainChip
            prefix=""
            serverName={g.mainEntryName}
            onPress={() => onEntry(g)}
          />
        ) : (
          <MainEntryLine g={g} onEntry={onEntry} />
        )}
        {/* r3: entries the user may switch to himself. */}
        <AllowedEntriesPill g={g} />
      </LkField>
      {/* r3: the grant's own 利群流量 / 到期 (only when set). */}
      {showLimits && (
        <LkField compact label="限额">
          <GrantLimitPills g={g} />
        </LkField>
      )}
      {showDomain && (
        <LkField compact label="域名">
          <EntryDomainLine
            admin
            bare
            ed={g.entryDomain}
            mainNodeId={g.mainEntryNodeId}
          />
        </LkField>
      )}
      <BackupRow g={g} self={false} />
      <LkField compact label="转发">
        <Pill tone={LK.count}>{g.ruleCount} 条</Pill>
        {/* Plan 350: the old grey 「数量 / 到期跟账号」 chip was an
            explanation, not data → ⓘ. */}
        <HelpTip label="转发">
          利群转发的数量跟用户账号走（在用户编辑里设）；账号或利群授权到期后不能再添加。
        </HelpTip>
        {g.status !== 1 && <Pill tone={LK.off}>已停用</Pill>}
      </LkField>
      <OldRow g={g} self={false} />
      <FlowRow g={g} />
      {/* Plan 350: 「修改」 is gone (same dialog as 换主入口). */}
      <div className="flex gap-2 pt-1" data-leikwan-grant-buttons="">
        <Button
          className="min-w-0 flex-1"
          color="secondary"
          data-leikwan-switch-entry={g.userName}
          size="sm"
          variant="flat"
          onPress={() => onEntry(g)}
        >
          换主入口
        </Button>
        <Button
          className="min-w-0 flex-1"
          color="danger"
          isDisabled={g.ruleCount > 0}
          size="sm"
          title={g.ruleCount > 0 ? "先删掉这个用户的利群转发" : undefined}
          variant="flat"
          onPress={() => onRevoke(g)}
        >
          {revoking ? "确认取消" : "取消授权"}
        </Button>
      </div>
      {revoking && (
        <p className="text-xs text-amber-700 dark:text-amber-300">
          取消后利群汇聚订阅里的利群节点会消失
        </p>
      )}
    </LkExpandCard>
  );
}

/** Whether the user's 入口 card has something that needs him (red ⚠ on
 *  the 入口 tab): a client still dialing a closed entry. */
export const userEntryAttention = (g?: LeiKwanGrant | null) =>
  !!g?.live?.attempts?.length;

/**
 * The user's 入口 card (his 利群汇聚 page: desktop right column, H5 「入口」
 * tab) — the admin card's rows for his own grant, names only.
 */
export function UserEntryCard({
  g,
  onSwitch,
}: {
  g: LeiKwanGrant;
  /** 换入口 (only when the admin allowed more than one entry) */
  onSwitch?: () => void;
}) {
  const ed = g.entryDomain;
  const showDomain =
    !!ed && ["pending", "ready", "paused"].includes(ed.state || "");
  const canSwitch = !!g.canSwitch && !!onSwitch;
  const pill = (
    <MainEntryPill
      g={g}
      hint={
        g.mainEntryOnline === false
          ? canSwitch
            ? "：你的利群转发现在连不上，换一个入口试试"
            : "：你的利群转发现在连不上，请联系管理员"
          : canSwitch
            ? " · 点一下换入口"
            : ""
      }
      prefix=""
    />
  );

  return (
    <LkCard className="space-y-3 p-4" data-leikwan-entry-card="">
      <LkCardTitle
        chip={
          userEntryAttention(g) ? <AttentionIcon level="error" /> : undefined
        }
        tip={
          <TipLines
            lines={[
              "推荐用订阅：换入口时刷新订阅即可，不用改地址。",
              canSwitch ? "「换入口」= 自己换主入口，旧入口不会马上断。" : "",
            ].filter(Boolean)}
          />
        }
        title="入口"
      />
      <div className="space-y-2">
        <LkField compact label="主入口">
          {canSwitch ? (
            <button
              className="inline-flex min-w-0 max-w-full rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              data-leikwan-entry-chip="self"
              type="button"
              onClick={onSwitch}
            >
              {pill}
            </button>
          ) : (
            pill
          )}
          {canSwitch && (
            <Button
              className="h-6 min-w-0 rounded-full px-2.5 text-xs"
              color="secondary"
              data-leikwan-self-switch=""
              size="sm"
              variant="flat"
              onPress={onSwitch}
            >
              换入口
            </Button>
          )}
        </LkField>
        {/* Plan 370: the user's own fixed entry name; r3: + where it points
            (entry names only, amber while re-pointing). */}
        {showDomain && (
          <LkField compact label="域名">
            <EntryDomainLine bare ed={ed} mainNodeId={g.mainEntryNodeId} />
          </LkField>
        )}
        <BackupRow self g={g} />
        <OldRow self g={g} />
        <FlowRow g={g} />
      </div>
    </LkCard>
  );
}

/** 「YYYY-MM-DD」 (to the day; the 到期 line of the 流量 card). */
const fullDay = (ms: number) => {
  const d = new Date(ms);
  const p = (n: number) => String(n).padStart(2, "0");

  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
};

/**
 * r4: the user's 「流量」 card (the admin's 「套餐流量 x / y ＋」 block): closed
 * = 「流量 332 MB / 不限」; open = 已用, 总量, 到期 (the earlier of the grant's
 * and the account's, the date only), 周期 (when the account resets).
 */
export function UserFlowCard({
  g,
  open,
  onToggle,
  className = "",
}: {
  g: LeiKwanGrant;
  open: boolean;
  onToggle: () => void;
  className?: string;
}) {
  const limit = g.flowLimitGb || 0;
  const used = g.flowUsed || 0;
  const pct = limit > 0 ? (used * 100) / (limit * 1024 ** 3) : null;
  const ex = g.expiry;
  const expired = !!ex?.expired;
  const days = ex?.at ? Math.ceil((ex.at - Date.now()) / 86_400_000) : null;
  const reset = g.flowResetDay || 0;
  const total = limit > 0 ? `${limit} GB` : "不限";
  const tone =
    expired || (pct ?? 0) >= 100
      ? "red"
      : (pct ?? 0) >= 80
        ? "amber"
        : "purple";

  return (
    <LkExpandCard
      chip={
        <span className="inline-flex shrink-0" data-leikwan-flow-chip="">
          <Pill tone={tone}>
            {expired ? "已到期" : `${fmtBytes(used)} / ${total}`}
          </Pill>
        </span>
      }
      className={className}
      data-leikwan-flow-card=""
      name="流量"
      open={open}
      onToggle={onToggle}
    >
      {pct !== null && (
        <div className="flex items-center gap-2 pb-0.5">
          <span className="min-w-0 flex-1">
            <UsageBar percent={pct} />
          </span>
          <span className="shrink-0 text-xs font-semibold text-default-600">
            {pct >= 10 ? Math.round(pct) : pct.toFixed(1)}%
          </span>
        </div>
      )}
      <LkField compact label="已用">
        <span title="你的利群转发用掉的流量，从上次重置算起（也算进账号的总流量）">
          {fmtBytes(used)}
        </span>
      </LkField>
      <LkField compact label="总量">
        <span
          title={
            limit > 0
              ? "管理员给你的利群流量；用完后利群转发暂停"
              : "利群转发不另外限量（账号的总流量照常算）"
          }
        >
          {total}
        </span>
      </LkField>
      <LkField compact label="到期">
        {ex?.at ? (
          <span
            title={`账号和利群授权先到期的那个算（现在是${ex.by === "grant" ? "利群授权" : "账号"}）`}
          >
            <span className={expired ? "text-red-700 dark:text-red-300" : ""}>
              {fullDay(ex.at)}
            </span>
            {days !== null && (
              <span
                className={
                  expired
                    ? "text-red-700 dark:text-red-300"
                    : days <= 7
                      ? "text-amber-700 dark:text-amber-300"
                      : "text-default-500"
                }
              >
                （{expired ? "已到期" : `还有 ${days} 天`}）
              </span>
            )}
          </span>
        ) : (
          <span title="账号和利群授权都没有到期时间">不限</span>
        )}
      </LkField>
      {reset > 0 && (
        <LkField compact label="周期">
          <span title="利群流量跟账号的流量一起重置">每月 {reset} 号重置</span>
        </LkField>
      )}
    </LkExpandCard>
  );
}
