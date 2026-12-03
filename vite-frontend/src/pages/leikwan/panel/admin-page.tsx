import type { ReactNode } from "react";
import type { LeiKwanAccount } from "@/api/leikwan";
import type {
  LeiKwanEntryCaps,
  LeiKwanGrant,
  LeiKwanHostList,
  LeiKwanHostManage,
  LeiKwanLine,
  LeiKwanLineList,
  LeiKwanPhoneReq,
  LeiKwanRule,
  LeiKwanRuleList,
  LeiKwanUsageView,
} from "@/api/leikwan-line";
import type { LeiKwanHostItem } from "@/pages/leikwan/panel/host-manage";

import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useNavigate } from "react-router-dom";
import {
  AlertTriangle,
  Copy,
  Link2,
  Plus,
  RefreshCw,
  Route,
  Settings,
} from "lucide-react";
import toast from "react-hot-toast";

import { getAllUsers } from "@/api";
import { deleteLeiKwanPipe, getLeiKwanAccounts } from "@/api/leikwan";
import {
  deleteLeiKwanGrant,
  getLeiKwanGrants,
  getLeiKwanHosts,
  getLeiKwanLines,
  getLeiKwanRules,
  getLeiKwanUsage,
} from "@/api/leikwan-line";
import { FlowStrip } from "@/components/flow-strip";
import { HelpTip, TipLines } from "@/components/help-tip";
import { useH5Mode } from "@/hooks/useH5Mode";
import { usePullToRefresh } from "@/hooks/usePullToRefresh";
import { AttentionIcon } from "@/pages/landing/admin-attention";
import { Pill } from "@/pages/landing/pill";
import { BackupRebuildButton } from "@/pages/leikwan/panel/backup-tunnel";
import {
  EntryDomainLine,
  EntryLimitPills,
  GraceNotice,
  OfflinePill,
  hostOnline,
  hostRunning,
  hostStatusText,
  HostStatusPill,
  limitOf,
} from "@/pages/leikwan/panel/entry-state";
import {
  LeiKwanGrantDialog,
  type LeiKwanGrantDialogMode,
} from "@/pages/leikwan/panel/grant-dialog";
import { HostDetails, HostDrawer } from "@/pages/leikwan/panel/host-drawer";
import {
  HostNameMarker,
  hostAttentionLevel,
  hostsAttentionLevel,
} from "@/pages/leikwan/panel/host-manage";
import {
  LkCard,
  LkCardTitle,
  LkChevron,
  LkDot,
  LkExpandCard,
  LkField,
  LkTab,
} from "@/pages/leikwan/panel/layout-parts";
import { LeiKwanLineDialog } from "@/pages/leikwan/panel/line-dialog";
import { useLkLiveRefresh } from "@/pages/leikwan/panel/live-state";
import {
  SwitchPills,
  TrafficPill,
  openConnsText,
} from "@/pages/leikwan/panel/live-switch";
import {
  dropLkFiller,
  type LkAccItem,
  trimLkFiller,
  useLkAccordion,
} from "@/utils/lk-accordion";
import {
  PhoneEntryCopy,
  PhoneEntryField,
  PhoneHostRow,
  PhoneHostTile,
  PhoneMainChip,
  PhoneProvider,
  PhoneWarmChip,
  phoneLimitsNote,
  usePhoneCtx,
  usePhonePlanSync,
  usePhoneEntry,
  usePhoneRule,
  type PhoneCtx,
} from "@/pages/leikwan/panel/phone-entry";
import {
  PhoneDrawer,
  PhoneEntryDetails,
} from "@/pages/leikwan/panel/phone-setup";
import {
  LineEndInTag,
  phoneArg,
  RuleLatencyField,
  RuleLatencyTag,
} from "@/pages/leikwan/panel/rule-latency";
import {
  AdminBackupChip,
  AllEntriesPill,
  BlockedPill,
  BackupFlowPill,
  FlowPill,
  PendingBlock,
  RuleButtons,
  RuleDot,
  blockedNote,
  copyText,
  externalNote,
  externalProtocol,
  protocolLabel,
  routeShort,
  useLeiKwanRuleActions,
  type LeiKwanRuleActions,
} from "@/pages/leikwan/panel/rule-actions";
import { LeiKwanSettingsModal } from "@/pages/leikwan/panel/settings-modal";
import { LeiKwanSubDialog } from "@/pages/leikwan/panel/sub-dialog";
import { LK, OnOff, QuotaPill, fmtBytes } from "@/pages/leikwan/panel/shared";
import {
  DevicesCard,
  DevicesPhoneList,
  PackageCard,
  PackagePhoneBlock,
  VendorFlowPill,
} from "@/pages/leikwan/panel/usage-parts";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";
import { findGroupHeader } from "@/utils/group-accordion";
import { getSessionName } from "@/utils/session";
import { appHas, isAppMode } from "@/utils/app-bridge";

// Plan 270: the admin view of 利群汇聚 — everything 利群 on one page (approved
// design 11-17, screens 01–05). Desktop: header chips, the 「专线 · 规则」
// tree (one 专线 open at a time) and a right column with 授权 / 入口机 (tiles
// → host drawer with the plan-269 面板接管 controls) / 旧管道. H5: summary
// chips + tabs 规则 / 授权 / 入口机 with ＋/− rows (one open per list).
// Plan 297 (im.gamer App, admin): the same page plus 「手机本地」 — first in
// 入口机, an option of 换主入口 on the admin's own grant (kept in the App),
// and while it is the entry: 授权 connect panel + own forward rows on the
// phone. Browsers: no phone context, the fork.162 page as is.

type Pipe = LeiKwanLineList["pipes"][number];

interface LineGroup {
  id: number;
  line?: LeiKwanLine;
  name: string;
  route: string;
  rules: LeiKwanRule[];
}

const testNote = (r: LeiKwanRule) =>
  (r.accelOverride?.note || "").includes("测试")
    ? r.accelOverride?.note
    : undefined;

function WarmChip({ rule }: { rule: LeiKwanRule }) {
  if (!rule.accel) return null;
  // Plan 295: the owner's 主入口 has no 预热池 → grey, with the reason.
  const noWarm = limitOf(rule.entryLimits, "warm");

  if (rule.accel.warmMain > 0 && noWarm)
    return (
      <Pill
        title={`设置是预热 ${rule.accel.warmMain}，但${noWarm.why}：这条转发现在不预热`}
        tone="slate"
      >
        预热 · 入口不支持
      </Pill>
    );

  // Plan 350: 预热 on = a feature that is on (green); 不预热 = grey.
  return rule.accel.warmMain > 0 ? (
    <Pill title={rule.accelOverride?.note} tone={LK.ok}>
      预热 {rule.accel.warmMain}
    </Pill>
  ) : (
    <Pill title={rule.accelOverride?.note} tone="slate">
      不预热
    </Pill>
  );
}

/** Plan 301: 「只开主入口」 keeps this forward closed on the shown entry. */
function EntryClosedPill({ rule }: { rule: LeiKwanRule }) {
  const phone = usePhoneCtx();

  if (!rule.entryClosed || phone?.local) return null;

  return (
    <Pill
      title="只开主入口：这条转发只在它主人的主入口上能连，这个入口上没开"
      tone="slate"
    >
      这个入口没开
    </Pill>
  );
}

/** Plan 295 (H5): one line naming what the shown entry cannot run. */
const limitsNote = (r: LeiKwanRule) => {
  const list = r.entryLimits || [];
  const stable = list.some((l) => l.why.includes("稳定版"));

  return `主入口 ${r.entry?.nodeName || ""} 不支持 ${list.map((l) => l.label).join("、")}${stable ? "（利群客户端是稳定版）" : ""}`;
};

/** The 利群加速 chips of a 专线 (group header line 2). */
function LineChips({
  line,
  compact = false,
}: {
  line: LeiKwanLine;
  compact?: boolean;
}) {
  const a = line.accel;
  const backup = line.backupTunnelName;

  if (compact)
    return (
      <>
        {backup ? (
          <Pill title={`备线隧道 · ${backup}`} tone="green">
            备线 {shortTunnel(backup)}
          </Pill>
        ) : (
          <Pill tone="slate">备线 不建</Pill>
        )}
        {a.warm.main > 0 ? (
          <Pill tone={LK.ok}>
            预热 {a.warm.main}/{a.warm.backup}/{a.warm.standby}
          </Pill>
        ) : (
          <Pill tone="slate">不预热</Pill>
        )}
        <Pill tone={a.logswitch ? "green" : "slate"}>
          快切 {a.logswitch ? "开" : "关"}
        </Pill>
      </>
    );

  return (
    <>
      <Pill
        wrap
        title={backup || "这条专线不建备线"}
        tone={backup ? "green" : "slate"}
      >
        备线隧道 · {backup || "不建"}
      </Pill>
      {a.warm.main > 0 ? (
        <Pill tone={LK.ok}>
          预热 主{a.warm.main} · 备{a.warm.backup} · 待{a.warm.standby}
        </Pill>
      ) : (
        <Pill tone="slate">不预热</Pill>
      )}
      {/* Plan 301: no 「N 台入口不支持预热」 here — the rows show the chosen entry only. */}
      <Pill tone={a.logswitch ? "green" : "slate"}>
        日志快切 {a.logswitch ? "开" : "关"}
      </Pill>
      <Pill tone={a.logswitch && a.returnCheck ? "green" : "slate"}>
        切回复查 {a.logswitch && a.returnCheck ? "开" : "关"}
      </Pill>
      {(line.flowMode !== undefined || line.trafficRatio !== undefined) && (
        <Pill
          title="利群流量计费：单向 (上传+下载)×倍率；双向 再 ×2"
          tone="purple"
        >
          {line.flowMode === 2 ? "双向" : "单向"} ×{line.trafficRatio || 1}
        </Pill>
      )}
    </>
  );
}

/** 「mk深港ixp1 -> HK(端口转发…)」 → 「mk深港ixp1 -> HK」 for the H5 chip. */
const shortTunnel = (name: string) =>
  name
    .replace(/[（(].*$/, "")
    .replace(/\s*->\s*/g, "→")
    .trim() || name;

function LandingCell({
  rule,
  actions,
}: {
  rule: LeiKwanRule;
  actions: LeiKwanRuleActions;
}) {
  const manual = rule.landing.kind === "manual";

  // Plan 272: a 外部节点 landing = its name + muted 「外部节点 · 协议」.
  if (rule.landing.kind === "external")
    return (
      <div className="min-w-0 space-y-1">
        <div
          className="break-words text-sm"
          title={`${rule.landing.host}:${rule.landing.port}`}
        >
          {rule.landing.name || `${rule.landing.host}:${rule.landing.port}`}
        </div>
        <div className="text-xs text-default-500">{externalNote(rule)}</div>
        <PendingBlock compact rule={rule} onSwap={actions.openSwap} />
        {rule.landingHint && !rule.pendingLanding && (
          <div className="text-[11px] text-amber-600 dark:text-amber-300">
            {rule.landingHint}
          </div>
        )}
      </div>
    );

  return (
    <div className="min-w-0 space-y-1">
      {manual ? (
        <div className="break-all font-mono text-xs text-default-700">
          {rule.landing.host}:{rule.landing.port}
        </div>
      ) : (
        <div
          className="break-words text-sm"
          title={`${rule.landing.host}:${rule.landing.port}`}
        >
          {rule.landing.serverName || "落地"} · {rule.landing.name}
        </div>
      )}
      <div className="flex flex-wrap gap-1">
        {manual ? (
          <Pill title={rule.landingHint} tone={LK.proto}>
            手动
          </Pill>
        ) : (
          <Pill tone="pink">{protocolLabel(rule.landing.protocol)}</Pill>
        )}
      </div>
      <PendingBlock compact rule={rule} onSwap={actions.openSwap} />
      {rule.landingHint && !rule.pendingLanding && (
        <div className="text-[11px] text-amber-600 dark:text-amber-300">
          {rule.landingHint}
        </div>
      )}
    </div>
  );
}

function EntryCopy({ rule }: { rule: LeiKwanRule }) {
  if (!rule.entry)
    return <span className="text-xs text-default-400">授权没有主入口</span>;

  return (
    <div className="flex min-w-0 flex-col items-start gap-1">
      <EntryCopyButton rule={rule} />
      {rule.entry.online === false && (
        <OfflinePill
          inline
          label={`${rule.entry.nodeName} 离线`}
          since={rule.entry.offlineSince}
        />
      )}
    </div>
  );
}

function EntryCopyButton({ rule }: { rule: LeiKwanRule }) {
  if (!rule.entry) return null;

  return (
    <button
      className="inline-flex max-w-full items-center gap-1.5 rounded-lg bg-default-100 px-2 py-1 text-foreground hover:bg-default-200 dark:bg-default-100/50"
      title={`入口 ${rule.entry.nodeName} · 点一下复制`}
      type="button"
      onClick={() => void copyText(rule.entry!.address, "入口地址")}
    >
      <span className="whitespace-nowrap font-mono text-xs">
        {rule.entry.address}
      </span>
      <Copy className="shrink-0 text-default-400" size={12} />
    </button>
  );
}

// Plan 346: the 授权 / 入口机 notes (desktop card footers + H5 tab lines),
// word for word, behind one ⓘ each (same text on desktop and H5).
const GRANT_TIP = (
  <TipLines
    lines={[
      "转发数、流量、到期跟用户自己的走；授权只选主入口和备线开关。",
      "授权后，用户侧边栏才出现「利群汇聚」。",
    ]}
  />
);
const HOSTS_TIP = (
  <TipLines
    lines={[
      "点一台看主机快照：厂商版本、更新锁、日志快切、首包合并，还有面板接管。",
      "加入口机 = 在服务器页把节点拉进这个组",
    ]}
  />
);

// Plan 276 (F13): the 入口地址 column fits a 15-character IPv4 + port unbroken.
const RULE_GRID =
  "grid grid-cols-[minmax(0,1.2fr)_184px_minmax(0,1fr)_184px] gap-2.5";

function AdminRuleRow({
  rule: r,
  actions,
}: {
  rule: LeiKwanRule;
  actions: LeiKwanRuleActions;
}) {
  const test = testNote(r);
  // Plan 297: an own forward while 手机本地 is this phone's entry.
  const pv = usePhoneRule(r);

  return (
    <div
      className={`${RULE_GRID} items-center rounded-xl border border-divider bg-default-50/60 px-2.5 py-2.5 dark:bg-default-50/30`}
      data-leikwan-rule={r.name}
    >
      <div className="min-w-0 space-y-1.5">
        <div className="flex items-start gap-1.5">
          <RuleDot rule={r} />
          {r.backupError && (
            <AlertTriangle
              aria-label="备线未建好"
              className="mt-0.5 shrink-0 text-red-700"
              size={15}
            />
          )}
          <span className="min-w-0 break-words text-sm font-semibold leading-5">
            {r.name}
          </span>
        </div>
        <div className="flex flex-wrap gap-1">
          {/* Plan 310 r3: 到落地 tag (the 利群 # number is in its hover
              text; 手机本地 rows: 本机 → 落地); none without a landing value. */}
          <RuleLatencyTag phone={phoneArg(pv)} rule={r} />
          <AdminBackupChip rule={r} />
          {pv ? <PhoneWarmChip view={pv} /> : <WarmChip rule={r} />}
          <EntryLimitPills limits={pv ? pv.limits : r.entryLimits} />
          <EntryClosedPill rule={r} />
          {r.userName && <Pill tone={LK.person}>{r.userName}</Pill>}
          {test && (
            <Pill title={test} tone="amber">
              测试
            </Pill>
          )}
          {r.userExpired && (
            <Pill title="用户已到期：不能添加利群转发" tone="red">
              已到期
            </Pill>
          )}
          <BlockedPill rule={r} />
          <FlowPill rule={r} />
          <BackupFlowPill rule={r} />
          <VendorFlowPill rule={r} />
          <AllEntriesPill actions={actions} rule={r} />
        </div>
        {r.blockReason && (
          <div className="text-[11px] text-red-700 dark:text-red-300">
            {blockedNote(r)}
          </div>
        )}
      </div>
      <div className="min-w-0">
        {pv ? <PhoneEntryCopy view={pv} /> : <EntryCopy rule={r} />}
      </div>
      <LandingCell actions={actions} rule={r} />
      <div className="flex flex-wrap justify-end gap-1.5">
        <RuleButtons admin compact actions={actions} rule={r} />
      </div>
    </div>
  );
}

// Plan 287 / 351: the 专线 wrapper key (data-group-key); plan 351 keeps the
// tapped header still on a tap (no glide to the top).
const lineGroupKey = (id: number) => `lk-line:${id}`;

function LineGroupBlock({
  group: g,
  item,
  onChanged,
  actions,
}: {
  group: LineGroup;
  /** Plan 353: this 专线's row of the list accordion (useLkAccordion) */
  item: LkAccItem;
  onChanged: () => void;
  actions: LeiKwanRuleActions;
}) {
  const line = g.line;
  const attention = g.rules.some((r) => r.backupError);
  const { open, onTap, ...accAttrs } = item;
  const onToggle = () => onTap(findGroupHeader(lineGroupKey(g.id)));

  return (
    <div
      className="flvx-group-anchor relative border-b border-divider last:border-b-0"
      data-group-key={lineGroupKey(g.id)}
      data-leikwan-line={g.name}
      data-open={open ? "" : undefined}
      {...accAttrs}
    >
      {}
      <div
        aria-expanded={open}
        className={`flex cursor-pointer flex-col gap-2 px-4 py-3.5 ${open ? "bg-teal-500/[0.06] dark:bg-teal-400/[0.07]" : "hover:bg-default-50 dark:hover:bg-default-50/30"}`}
        data-group-header=""
        role="button"
        tabIndex={0}
        onClick={onToggle}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            onToggle();
          }
        }}
      >
        <div className="flex items-center justify-between gap-3">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <LkChevron open={open} />
            <span className="text-[15px] font-semibold">{g.name}</span>
            <Pill title={g.route} tone="teal">
              {routeShort(g.route)}
            </Pill>
            {line && <Pill tone="pink">{line.transport}</Pill>}
            <Pill tone="purple">{g.rules.length} 条</Pill>
            {line && line.status !== 1 && <Pill tone="slate">已停用</Pill>}
            {attention && (
              <AlertTriangle
                aria-label="有备线未建好"
                className="text-red-700"
                size={15}
              />
            )}
          </div>
          {/* Plan 351: 「编辑专线」 moved into the top 「专线」 button (picker);
              only the 备线 rebuild stays in the header. */}
          {line && (line.backupStats?.stale || 0) > 0 && (
            // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions
            <span
              className="flex shrink-0 flex-wrap items-center justify-end gap-1.5"
              onClick={(e) => e.stopPropagation()}
            >
              <BackupRebuildButton line={line} onDone={onChanged} />
            </span>
          )}
        </div>
        {line && (
          <div className="flex flex-wrap gap-1.5 pl-6">
            <LineChips line={line} />
          </div>
        )}
      </div>
      {/* Plan 353: while open, the closed summary stays as an invisible,
          out-of-flow twin (no layout / clicks) so the list knows exactly how
          much this 专线 shrinks when it closes. */}
      <div
        aria-hidden={open || undefined}
        className={`px-4 pb-3 pl-10 text-xs leading-5 text-default-500 ${open ? "pointer-events-none invisible absolute inset-x-0 top-0" : ""}`}
        data-group-closed={open ? "" : undefined}
      >
        {g.rules.length ? g.rules.map((r) => r.name).join(" · ") : "还没有转发"}
      </div>
      {open && (
        <div className="space-y-2 pb-3 pl-8 pr-3 pt-1" data-group-body="">
          {/* Plan 315 r4 (user 11-26): 「端内」 left the header — the opened
              专线 shows it in the 转发 column, same pill size and left edge as
              the 到落地 tags of the rows below (1 px = their border). */}
          {g.rules.length > 0 && line?.endIn && (
            <div
              className={`${RULE_GRID} px-[11px]`}
              data-leikwan-line-endin-row=""
            >
              <span className="flex">
                <LineEndInTag endIn={line.endIn} />
              </span>
            </div>
          )}
          {g.rules.length > 0 && (
            <div className={`${RULE_GRID} px-2.5 text-xs text-default-500`}>
              <span>转发</span>
              <span>入口地址</span>
              <span>落地</span>
              <span className="text-right">操作</span>
            </div>
          )}
          {g.rules.map((r) => (
            <AdminRuleRow key={r.id} actions={actions} rule={r} />
          ))}
          {g.rules.length === 0 && (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-dashed border-divider px-4 py-3 text-sm text-default-500">
              这条专线还没有转发
              <Button
                color="success"
                size="sm"
                startContent={<Plus size={14} />}
                variant="flat"
                onPress={() => actions.openCreate(g.id)}
              >
                在这条专线添加转发
              </Button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

function HostTile({
  host,
  onOpen,
}: {
  host: LeiKwanHostItem;
  onOpen: () => void;
}) {
  return (
    <button
      className="flex min-w-0 flex-col gap-1.5 rounded-xl border border-divider bg-default-50/60 p-2.5 text-left transition-colors hover:border-teal-500/40 hover:bg-teal-500/5 dark:bg-default-50/30"
      data-leikwan-host-tile={host.node.id}
      type="button"
      onClick={onOpen}
    >
      <span className="flex min-w-0 items-center gap-1.5">
        <LkDot off={!hostOnline(host)} ok={hostRunning(host)} />
        <span className="min-w-0 break-words text-[13px] font-semibold">
          {host.node.name}
        </span>
        <HostNameMarker manage={host.manage} />
      </span>
      <span className="flex flex-wrap gap-1">
        {/* Plan 301: one status pill (就绪 / 离线), no 「主入口 N 人」. */}
        <HostStatusPill host={host} />
      </span>
    </button>
  );
}

const initial = (name?: string) => (name || "?").slice(0, 1);

/** Plan 295: the 主入口 chip — red when offline, click = 换主入口. */
function EntryChip({
  g,
  onEntry,
  prefix = "主入口 ",
}: {
  g: LeiKwanGrant;
  onEntry?: (g: LeiKwanGrant) => void;
  prefix?: string;
}) {
  const off = g.mainEntryOnline === false;
  const pill = (
    <Pill
      title={`${g.mainEntryHost || ""}${off ? " · 离线" : ""}${onEntry ? " · 点一下换主入口" : ""}`}
      tone={off ? "red" : g.mainEntryOutsideGroup ? "amber" : "teal"}
    >
      {prefix}
      {g.mainEntryName || "—"}
      {g.mainEntryOutsideGroup ? " · 不在入口组" : ""}
      {off ? " · 离线" : ""}
    </Pill>
  );

  if (!onEntry) return pill;

  return (
    <button
      className="inline-flex max-w-full rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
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

function GrantChips({
  g,
  onEntry,
  phoneMain = false,
}: {
  g: LeiKwanGrant;
  onEntry?: (g: LeiKwanGrant) => void;
  /** Plan 297: this phone's entry is 手机本地 (own grant, App) */
  phoneMain?: boolean;
}) {
  return (
    <>
      {phoneMain ? (
        <PhoneMainChip
          serverName={g.mainEntryName}
          onPress={onEntry ? () => onEntry(g) : undefined}
        />
      ) : (
        <EntryChip g={g} onEntry={onEntry} />
      )}
      <OnOff label="备线" on={g.backupLine} />
      <Pill tone="purple">转发 {g.ruleCount}</Pill>
      {g.status !== 1 && <Pill tone="slate">已停用</Pill>}
      {/* Plan 370: the user's fixed 利群 entry name. */}
      <EntryDomainLine admin ed={g.entryDomain} />
      {(g.backupFlow || 0) > 0 && (
        <Pill
          title="这个用户的利群转发走备线用掉的流量，从上次重置算起（共用的备线只算一次）"
          tone={LK.count}
        >
          备线流量 {fmtBytes(g.backupFlow)}
        </Pill>
      )}
    </>
  );
}

/** 「MM-DD HH:mm」 of a timestamp (ms, or s from older payloads). */
function shortTime(t: number) {
  const d = new Date(t < 1e12 ? t * 1000 : t);
  const p = (n: number) => String(n).padStart(2, "0");

  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

/** Plan 272: the old 主入口 kept open after a change (grace). */
function GracePill({ g }: { g: LeiKwanGrant }) {
  if (!g.grace) return null;
  // Plan 370: held until the entry name answers the new 主入口.
  if (g.grace.dnsWait)
    return (
      <Pill
        wrap
        title={
          g.grace.drainNext
            ? `入口域名正在改指到新主入口；改好后旧入口「${g.grace.prevEntryName}」继续保留，5 分钟没有新连接后不再接新连接，已有连接用完自动关闭`
            : `入口域名正在改指到新主入口；改好后旧入口「${g.grace.prevEntryName}」再保留 3 分钟`
        }
        tone="amber"
      >
        旧入口 {g.grace.prevEntryName || `#${g.grace.prevEntryNodeId}`} 保留中 ·
        等入口域名改指
      </Pill>
    );
  // Plan 376: no fixed end — open while the user's clients still open
  // connections there, then only the established ones (收尾).
  if (g.grace.byTraffic)
    return (
      <span data-leikwan-old="open">
        <Pill
          wrap
          title={`入口域名已指向新主入口。旧入口「${g.grace.prevEntryName}」还开着：5 分钟没有新连接后不再接新连接，已有连接用完自动关闭（最长各 2 小时）`}
          tone="amber"
        >
          旧入口 {g.grace.prevEntryName || `#${g.grace.prevEntryNodeId}`} 保留中
          {openConnsText(g)}
        </Pill>
      </span>
    );
  if (g.entryDomain?.state === "ready")
    return (
      <Pill
        wrap
        title={`入口域名已指向新主入口，旧入口「${g.grace.prevEntryName}」到 ${shortTime(g.grace.until)} 停用（刷新订阅不会提前停用）`}
        tone="amber"
      >
        旧入口 {g.grace.prevEntryName || `#${g.grace.prevEntryNodeId}`} 保留中 ·
        到 {shortTime(g.grace.until)}
      </Pill>
    );

  return (
    <Pill
      wrap
      title={`换主入口后旧入口「${g.grace.prevEntryName}」暂时保留：这个用户刷新任一订阅后就停用，最晚到 ${shortTime(g.grace.until)}`}
      tone="amber"
    >
      旧入口 {g.grace.prevEntryName || `#${g.grace.prevEntryNodeId}`} 保留中 ·
      最晚 {shortTime(g.grace.until)}
    </Pill>
  );
}

export function LeiKwanAdminView() {
  const h5 = useH5Mode();
  const navigate = useNavigate();
  const [data, setData] = useState<LeiKwanLineList | null>(null);
  const [hosts, setHosts] = useState<LeiKwanHostList | null>(null);
  const [grants, setGrants] = useState<LeiKwanGrant[]>([]);
  const [rules, setRules] = useState<LeiKwanRuleList | null>(null);
  const [accounts, setAccounts] = useState<LeiKwanAccount[]>([]);
  const [users, setUsers] = useState<{ id: number; name: string }[]>([]);
  const [loading, setLoading] = useState(false);
  const [loaded, setLoaded] = useState(false);
  // Plan 286 r2: every 专线 starts collapsed (no first-line auto-open).
  // Plan 353: one open 专线; one above that cannot collapse without moving
  // the tapped header stays open until it is off-screen (lk-accordion).
  const lineAcc = useLkAccordion<number>();
  const [lineOpen, setLineOpen] = useState(false);
  // Plan 351: the 专线 dialog's first pick (a line id; null = 新建专线).
  const [linePick, setLinePick] = useState<number | null>(null);
  const [grantOpen, setGrantOpen] = useState(false);
  const [editGrant, setEditGrant] = useState<LeiKwanGrant | null>(null);
  // Plan 295: 换主入口 (grant row / 主入口 chip / host drawer 「设为主入口…」).
  const [grantMode, setGrantMode] = useState<LeiKwanGrantDialogMode>("grant");
  const [presetEntry, setPresetEntry] = useState<number | undefined>();
  const [revoke, setRevoke] = useState<number | null>(null);
  const [drawerHost, setDrawerHost] = useState<number | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [tab, setTab] = useState<"rules" | "grants" | "hosts">("rules");
  // Plan 273: 套餐流量 + 利群在线设备 (the panel's snapshot of the vendor).
  const [usage, setUsage] = useState<LeiKwanUsageView | null>(null);
  const [pipeBusy, setPipeBusy] = useState<number | null>(null);
  // Plan 272: 「生成订阅」 dialog.
  const [subOpen, setSubOpen] = useState(false);
  const me = getSessionName();
  // Plan 297 (im.gamer App): 手机本地 drawer + 「设为入口…」 preset.
  const [phoneDrawer, setPhoneDrawer] = useState(false);
  const [presetPhone, setPresetPhone] = useState(false);
  // Plan 344: H5 「去连接」 → 入口机 tab with the 手机本地 row open (bumped).
  const [phoneOpenSeq, setPhoneOpenSeq] = useState(0);

  const loadAccounts = useCallback(async () => {
    const res = await getLeiKwanAccounts();

    if (res.code === 0) setAccounts(res.data || []);
  }, []);
  // Plan 301: the App's capability (features) for phoneLimits.
  const phoneReqRef = useRef<LeiKwanPhoneReq | null>(null);
  // Plan 374: bumped by every grants read; an older reply is dropped.
  const grantsSeq = useRef(0);
  const load = useCallback(async () => {
    const seq = ++grantsSeq.current;

    setLoading(true);
    const [l, hst, g, r, u] = await Promise.all([
      getLeiKwanLines(),
      getLeiKwanHosts(),
      getLeiKwanGrants(),
      // Plan 297: the App also asks what 手机本地 cannot run (own rules).
      getLeiKwanRules(
        0,
        isAppMode() ? phoneReqRef.current || { warm: false } : undefined,
      ),
      getLeiKwanUsage(),
      loadAccounts(),
    ]);

    setLoading(false);
    setLoaded(true);
    if (l.code === 0) setData(l.data);
    else toast.error(l.msg || "读取利群专线失败");
    if (hst.code === 0) setHosts(hst.data);
    if (g.code === 0 && seq === grantsSeq.current)
      setGrants(g.data.grants || []);
    if (r.code === 0) setRules(r.data);
    if (u.code === 0) setUsage(u.data);
  }, [loadAccounts]);
  const reloadRules = useCallback(() => {
    void load();
  }, [load]);

  useEffect(() => {
    void load();
  }, [load]);
  usePullToRefresh(load);
  // Plan 374: 「正在改指 / 正在就绪 / 旧入口保留中」 follow the backend
  // without a reload — a silent grants-only re-read (panel DB) while one
  // is in transition; `liveKick` after a grant save.
  const liveKick = useLkLiveRefresh(grants, async () => {
    const seq = ++grantsSeq.current;
    const g = await getLeiKwanGrants();

    // A load() started meanwhile carries newer grants (e.g. a save).
    if (g.code !== 0 || seq !== grantsSeq.current) return null;
    const next = g.data.grants || [];

    setGrants(next);

    return next;
  });
  const onGrantSaved = () => {
    void load();
    liveKick();
  };

  // Plan 355: the bottom filler (lk-accordion) does not follow a tab switch;
  // after any other re-render (data reload) only its part below the screen
  // goes — what is on screen never moves.
  useLayoutEffect(() => dropLkFiller(), [tab]);
  useLayoutEffect(() => trimLkFiller());
  // Plan 273: the card follows the 5 min vendor reads while the page is open
  // (a panel-memory read, never a vendor call).
  useEffect(() => {
    const t = window.setInterval(() => {
      if (document.visibilityState !== "visible") return;
      void getLeiKwanUsage().then((u) => {
        if (u.code === 0) setUsage(u.data);
      });
    }, 120_000);

    return () => window.clearInterval(t);
  }, []);
  useEffect(() => {
    if (!grantOpen || users.length) return;
    void getAllUsers({}).then((res) => {
      if (res.code === 0 && Array.isArray(res.data))
        setUsers(res.data.map((u) => ({ id: u.id, name: u.user })));
    });
  }, [grantOpen, users.length]);

  // Plan 272: global 「只开主入口」 (rule list; the setting as a fallback).
  const entryLock = !!(rules?.entryLock ?? data?.setting.global.entryLock);
  // Plan 297: 手机本地 — App only, on the admin's own grant.
  const phone = usePhoneEntry();
  const features = (phone.info?.features || []).join(",");

  phoneReqRef.current = phone.app ? phone.req : null;
  // Plan 301: once the App says what it runs (1.0.10-panel: 日志快切 / 备线),
  // the rows' 手机本地 limits follow it (one rules re-read, no polling).
  useEffect(() => {
    if (!phone.app || !features) return;
    void getLeiKwanRules(0, phoneReqRef.current || undefined).then((r) => {
      if (r.code === 0) setRules(r.data);
    });
  }, [phone.app, features]);
  const myGrant = grants.find((g) => !!me && g.userName === me);
  // Plan 366: the admin's own 换主入口 keeps the old entry only for the
  // normal grace (like every user) → the same amber notice as the user page.
  const graceNotice = <GraceNotice entryLock={entryLock} grant={myGrant} />;
  const phoneOn = phone.app && !!myGrant;
  const phoneLocal = phoneOn && phone.local;

  // Plan 301: the App's 日志快切 / 备线 / 预热池 values (whenever the list reloads).
  usePhonePlanSync(phoneOn && appHas(phone.info, "plan"), rules);
  // Plan 344 (user 11-29): connecting / setting up 手机本地 lives in
  // 入口机 → 手机本地 (desktop: its drawer; H5: the 入口机 tab, row open) — the
  // 授权 「我的入口」 card is gone; 换主入口 is the only entry picker.
  const openConnect = () => {
    if (h5) setPhoneOpenSeq((n) => n + 1);
    else setPhoneDrawer(true);
  };
  const ownRules = (rules?.rules || []).filter(
    (r) => r.userId === myGrant?.userId,
  );
  const phoneCtx: PhoneCtx | null = phoneOn
    ? {
        state: phone.state,
        info: phone.info,
        local: phoneLocal,
        ownerId: myGrant?.userId,
        req: phone.req,
        openDrawer: () => setPhoneDrawer(true),
        openConnect,
        rules: ownRules,
        usage,
        onSub: () => setSubOpen(true),
      }
    : null;
  const actions = useLeiKwanRuleActions({
    admin: true,
    reload: reloadRules,
    entryLock,
    // Plan 301: every row follows the chosen entry (手机本地 included).
    localFor: phoneLocal ? () => true : undefined,
  });

  const groups = useMemo<LineGroup[]>(() => {
    const byLine = new Map<number, LeiKwanRule[]>();

    (rules?.rules || []).forEach((r) => {
      byLine.set(r.lineId, [...(byLine.get(r.lineId) || []), r]);
    });
    const out: LineGroup[] = (data?.lines || []).map((line) => ({
      id: line.id,
      line,
      name: line.name,
      route: line.routeLabel,
      rules: byLine.get(line.id) || [],
    }));

    byLine.forEach((list, id) => {
      if (!out.some((g) => g.id === id))
        out.push({
          id,
          name: list[0].lineName,
          route: list[0].routeLabel,
          rules: list,
        });
    });

    return out;
  }, [data, rules]);
  // Plan 351: no glide; the tapped 专线 header stays under the finger.
  // Plan 353: 「open」 = the last tapped 专线 (a pending one is not it).
  const currentOpen = lineAcc.open;

  // Plan 269: one host's new 面板接管 view (from a host/* action reply).
  const patchHost = (nodeId: number, view: LeiKwanHostManage) =>
    setHosts((cur) => {
      if (!cur) return cur;
      const list = cur.hosts.map((x) =>
        x.node.id === nodeId ? { ...x, manage: view } : x,
      );

      return {
        ...cur,
        hosts: list,
        attention: list.filter((x) => hostAttentionLevel(x.manage)).length,
      };
    });
  const hostList = hosts?.hosts || [];
  const running = hostList.filter(hostRunning).length;
  // Plan 295: what each entry can run (grant dialog) + entries without 预热池.
  const capsById = useMemo(() => {
    const out: Record<number, LeiKwanEntryCaps> = {};

    (hosts?.hosts || []).forEach((h) => {
      if (h.caps) out[h.node.id] = h.caps;
    });

    return out;
  }, [hosts]);
  const entryLevel = hostsAttentionLevel(hosts);
  const entries = data?.entryNodes || [];
  const account =
    accounts.find((a) => a.id === data?.setting.accountId) || accounts[0];
  const ruleCount = rules?.rules.length || 0;
  const lineCount = data?.lines.length || 0;
  const pipes = data?.pipes || [];
  const nightOnly = !!hosts?.global?.nightOnly;
  const drawer = hostList.find((h) => h.node.id === drawerHost) || null;

  // Plan 351: one 「专线」 button; the dialog starts on the open group's line
  // (a listed line only), otherwise on 新建专线.
  const openLineDialog = (openGroupId: number | null) => {
    const line = (data?.lines || []).find((l) => l.id === openGroupId);

    setLinePick(line ? line.id : null);
    setLineOpen(true);
  };
  const openGrantDialog = (
    g: LeiKwanGrant | null,
    mode: LeiKwanGrantDialogMode = "grant",
  ) => {
    setEditGrant(g);
    setGrantMode(mode);
    setPresetEntry(undefined);
    setPresetPhone(false);
    setGrantOpen(true);
  };
  const openEntryDialog = (g: LeiKwanGrant) => openGrantDialog(g, "entry");
  // Host drawer 「设为主入口…」: pick a granted user, this entry preselected.
  const openSetMain = (nodeId: number) => {
    setDrawerHost(null);
    setEditGrant(null);
    setGrantMode("entry");
    setPresetEntry(nodeId);
    setPresetPhone(false);
    setGrantOpen(true);
  };
  const doRevoke = async (g: LeiKwanGrant) => {
    if (revoke !== g.userId) {
      setRevoke(g.userId);

      return;
    }
    setRevoke(null);
    const res = await deleteLeiKwanGrant(g.userId);

    if (res.code !== 0) toast.error(res.msg || "取消失败");
    else {
      toast.success("已取消授权");
      void load();
    }
  };
  const removePipe = async (p: Pipe) => {
    if (p.tunnelId) {
      // The regular 隧道 delete dialog (plan 094 pipe handling there).
      navigate("/tunnel", {
        state: {
          leikwanPipe: { id: p.id, forwardId: p.forwardId },
          leikwanDeleteTunnelId: p.tunnelId,
        },
      });

      return;
    }
    if (!p.id || !p.etag) return;
    if (pipeBusy !== -p.id) {
      setPipeBusy(-p.id); // first click = arm

      return;
    }
    setPipeBusy(p.id);
    const res = await deleteLeiKwanPipe({
      pipeId: p.id,
      etag: p.etag,
      confirmed: true,
    });

    setPipeBusy(null);
    if (res.code !== 0) toast.error(res.msg || "删除失败");
    else {
      toast.success("管道已删除，名额已腾出");
      void load();
    }
  };

  const headerChips = (
    <>
      {!h5 &&
        (account ? (
          <Pill title={account.name} tone={LK.person}>
            账号 服务 {account.serviceId}
          </Pill>
        ) : (
          <Pill tone="amber">还没有利群账号</Pill>
        ))}
      {h5 && data?.quota && !data.quota.error ? (
        <Pill
          tone={
            data.quota.limit > 0 && data.quota.active >= data.quota.limit
              ? "amber"
              : "purple"
          }
        >
          名额 {data.quota.active} / {data.quota.limit}
          {data.quota.limit > 0 && data.quota.active >= data.quota.limit
            ? " · 已满"
            : ""}
        </Pill>
      ) : (
        <QuotaPill quota={data?.quota} />
      )}
      <Pill tone={LK.count}>专线 {lineCount}</Pill>
      <Pill tone="purple">转发 {ruleCount}</Pill>
      {!h5 && (
        <Pill
          icon={
            grants.some(
              (g) => g.entryDomain?.attention || !!g.live?.attempts?.length,
            ) ? (
              <AttentionIcon level="error" />
            ) : undefined
          }
          tone="purple"
        >
          授权 {grants.length} 人
        </Pill>
      )}
      <Pill
        icon={entryLevel ? <AttentionIcon level={entryLevel} /> : undefined}
        tone={hostList.length && running < hostList.length ? "amber" : "green"}
      >
        入口机 {running} / {hostList.length}
        {h5 ? "" : " 运行中"}
      </Pill>
    </>
  );

  const pipeCard = pipes.length > 0 && (
    <LkCard className="space-y-2.5 p-4" data-leikwan-pipes="">
      <LkCardTitle
        chip={
          <Pill tone="amber">
            {pipes.length} 条 · 占 {pipes.length} 个名额
          </Pill>
        }
        title="旧管道"
      />
      {pipes.map((p) => (
        <div key={p.forwardId} className="space-y-2">
          <div className="flex flex-wrap items-center gap-1">
            {/* Plan 350: the LeiKwan number is a name, not a chip. */}
            <span className="font-mono text-xs font-semibold">
              利群 #{p.forwardId}
            </span>
            <Pill title={p.routeLabel} tone={LK.place}>
              {routeShort(p.routeLabel)}
            </Pill>
            <Pill wrap tone={p.tunnelId ? LK.place : LK.off}>
              {p.tunnelId
                ? `隧道「${p.tunnelName || `#${p.tunnelId}`}」${p.tunnelRules ?? 0} 条转发`
                : "管道没绑隧道"}
            </Pill>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              color="danger"
              isDisabled={!p.tunnelId && (!p.id || !p.etag)}
              isLoading={pipeBusy === p.id}
              size="sm"
              variant="flat"
              onPress={() => void removePipe(p)}
            >
              {!p.tunnelId && p.id && pipeBusy === -p.id
                ? "确认删除（利群转发一起删）"
                : "删掉，腾出名额"}
            </Button>
            {p.tunnelId && (
              <span className="text-xs text-default-500">
                在隧道页确认删除（可选连利群转发一起删）
              </span>
            )}
          </div>
        </div>
      ))}
    </LkCard>
  );

  const grantRows = grants.map((g) => (
    <div
      key={g.id}
      className="space-y-2.5 rounded-xl border border-divider bg-default-50/60 p-3 dark:bg-default-50/30"
      data-leikwan-grant-row={g.userName}
    >
      <div className="flex min-w-0 items-center gap-2.5">
        <span className="flex h-[30px] w-[30px] shrink-0 items-center justify-center rounded-full bg-blue-500/15 text-[13px] font-semibold text-blue-700 dark:bg-blue-400/20 dark:text-blue-300">
          {initial(g.userName)}
        </span>
        <span className="min-w-0 break-words font-semibold">{g.userName}</span>
        {g.userName && g.userName === me && (
          <Pill tone={LK.person}>管理员</Pill>
        )}
      </div>
      <div className="flex flex-wrap gap-1">
        <GrantChips
          g={g}
          phoneMain={phoneLocal && g.userId === myGrant?.userId}
          onEntry={openEntryDialog}
        />
        <GracePill g={g} />
        {/* Plan 376: 流量正在走 / 旧入口收尾 / 客户端还在连已停用的入口 */}
        <SwitchPills g={g} />
        <TrafficPill live={g.live} />
      </div>
      {/* Plan 350 (user 11-30): 「修改」 is gone — it opened the same
          dialog as 换主入口 (主入口 + 备线 only). */}
      <div className="flex flex-wrap gap-1.5" data-leikwan-grant-buttons="">
        <Button
          color="secondary"
          data-leikwan-switch-entry={g.userName}
          size="sm"
          variant="flat"
          onPress={() => openEntryDialog(g)}
        >
          换主入口
        </Button>
        <Button
          color="danger"
          isDisabled={g.ruleCount > 0}
          size="sm"
          title={g.ruleCount > 0 ? "先删掉这个用户的利群转发" : undefined}
          variant="flat"
          onPress={() => void doRevoke(g)}
        >
          {revoke === g.userId ? "确认取消授权" : "取消授权"}
        </Button>
      </div>
      {revoke === g.userId && (
        <p className="mt-1.5 text-xs text-amber-700 dark:text-amber-300">
          取消后这个用户看不到利群汇聚，利群汇聚订阅里的利群节点会消失
        </p>
      )}
    </div>
  ));

  const dialogs = (
    <>
      {actions.modals}
      <LeiKwanLineDialog
        data={data}
        initialLineId={linePick}
        isOpen={lineOpen}
        onClose={() => setLineOpen(false)}
        onSaved={() => void load()}
      />
      <LeiKwanGrantDialog
        caps={capsById}
        entries={entries}
        entryLock={entryLock}
        grant={editGrant}
        grants={presetEntry !== undefined ? grants : undefined}
        isOpen={grantOpen}
        lineNames={(data?.lines || []).map((l) => l.name)}
        liveGrants={grants}
        mode={grantMode}
        phone={phoneOn && !!editGrant && editGrant.userId === myGrant?.userId}
        presetEntry={presetEntry}
        presetPhone={presetPhone}
        quota={data?.quota}
        users={users}
        onClose={() => setGrantOpen(false)}
        onGoConnect={phoneOn ? openConnect : undefined}
        onSaved={onGrantSaved}
      />
      <HostDrawer
        host={drawer}
        nightOnly={nightOnly}
        onClose={() => setDrawerHost(null)}
        onSetMain={grants.length > 0 ? openSetMain : undefined}
        onView={patchHost}
      />
      <LeiKwanSettingsModal
        accounts={accounts}
        data={data}
        open={settingsOpen}
        onAccountsChanged={() => void load()}
        onClose={() => setSettingsOpen(false)}
      />
      <LeiKwanSubDialog
        admin
        app={phone.app}
        grants={grants}
        me={me}
        open={subOpen}
        phoneLocal={phoneLocal}
        onClose={() => setSubOpen(false)}
      />
      {phoneOn && (
        <PhoneDrawer open={phoneDrawer} onClose={() => setPhoneDrawer(false)} />
      )}
    </>
  );

  if (!loaded)
    return (
      <div className="flex justify-center py-16">
        <Spinner />
      </div>
    );

  if (h5)
    return (
      <PhoneProvider value={phoneCtx}>
        <AdminPhone
          actions={actions}
          dialogs={dialogs}
          grace={graceNotice}
          grants={grants}
          groups={groups}
          headerChips={headerChips}
          hostList={hostList}
          hosts={hosts}
          me={me}
          myGrantId={myGrant?.userId}
          nightOnly={nightOnly}
          phoneOpenSeq={phoneOpenSeq}
          pipeCard={pipeCard}
          revoke={revoke}
          setTab={setTab}
          tab={tab}
          usage={usage}
          onEntryGrant={openEntryDialog}
          onHostView={patchHost}
          onLineDialog={openLineDialog}
          onNewGrant={() => openGrantDialog(null)}
          onRevoke={(g) => void doRevoke(g)}
          onSettings={() => setSettingsOpen(true)}
          onSub={() => setSubOpen(true)}
        />
      </PhoneProvider>
    );

  return (
    <PhoneProvider value={phoneCtx}>
      <div className="space-y-5" data-leikwan-admin="">
        <header className="flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0 space-y-2.5">
            <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <h1 className="text-2xl font-bold">利群汇聚</h1>
            </div>
            <div className="flex flex-wrap gap-1.5">{headerChips}</div>
          </div>
          <div className="flex gap-2">
            <Button
              color="primary"
              isDisabled={grants.length === 0}
              startContent={<Link2 size={15} />}
              title={
                grants.length === 0
                  ? "还没有授权用户"
                  : "一条订阅链接带上全部利群转发（可选用户）"
              }
              onPress={() => setSubOpen(true)}
            >
              生成订阅
            </Button>
            <Button
              color="primary"
              isLoading={loading}
              startContent={!loading && <RefreshCw size={15} />}
              variant="flat"
              onPress={() => void load()}
            >
              刷新
            </Button>
            <Button
              color="warning"
              startContent={<Settings size={15} />}
              variant="flat"
              onPress={() => setSettingsOpen(true)}
            >
              设置
            </Button>
          </div>
        </header>
        {/* Plan 346: one picture instead of the header line (341's strip). */}
        <FlowStrip admin page="leikwan" />
        {graceNotice}
        <div className="grid grid-cols-1 items-start gap-5 xl:grid-cols-[minmax(0,1fr)_288px]">
          <LkCard className="min-w-0 overflow-hidden" data-leikwan-tree="">
            <div className="border-b border-divider px-4 py-3.5">
              <LkCardTitle
                chip={
                  <Pill tone="purple">
                    {lineCount} 条专线 · {ruleCount} 条转发
                  </Pill>
                }
                right={
                  <div className="flex flex-wrap gap-2">
                    <Button
                      color="success"
                      isDisabled={!data?.accountReady && lineCount === 0}
                      size="sm"
                      startContent={<Route size={14} />}
                      title="新建专线，或改一条专线"
                      variant="flat"
                      onPress={() => openLineDialog(currentOpen)}
                    >
                      专线
                    </Button>
                    <Button
                      color="success"
                      isDisabled={lineCount === 0}
                      size="sm"
                      startContent={<Plus size={14} />}
                      variant="flat"
                      onPress={() => actions.openCreate()}
                    >
                      添加转发
                    </Button>
                  </div>
                }
                title="专线 · 转发"
              />
            </div>
            {groups.map((g) => (
              <LineGroupBlock
                key={g.id}
                actions={actions}
                group={g}
                item={lineAcc.item(g.id)}
                onChanged={() => void load()}
              />
            ))}
            {groups.length === 0 && (
              <div className="px-4 py-8 text-center text-sm text-default-500">
                {data?.accountReady
                  ? "还没有利群专线：点「专线」新建"
                  : "先在「设置」里添加利群账号和 API Token"}
              </div>
            )}
          </LkCard>
          <div className="flex min-w-0 flex-col gap-4">
            <PackageCard data={usage} />
            <LkCard className="space-y-3 p-4" data-leikwan-grants="">
              <LkCardTitle
                chip={<Pill tone="purple">{grants.length} 人</Pill>}
                right={
                  <Button
                    color="success"
                    isDisabled={!entries.length}
                    size="sm"
                    startContent={<Plus size={14} />}
                    variant="flat"
                    onPress={() => openGrantDialog(null)}
                  >
                    授权用户
                  </Button>
                }
                tip={GRANT_TIP}
                title="授权"
              />
              {grantRows}
              {grants.length === 0 && (
                <p className="rounded-xl border border-dashed border-divider px-3 py-4 text-center text-sm text-default-500">
                  还没有授权
                </p>
              )}
            </LkCard>
            <LkCard className="space-y-3 p-4" data-leikwan-hosts="">
              <LkCardTitle
                chip={
                  <>
                    <Pill tone="teal">
                      分组「{hosts?.entryGroupName || "利群入口"}」
                    </Pill>
                    {entryLevel && <AttentionIcon level={entryLevel} />}
                  </>
                }
                tip={HOSTS_TIP}
                title="入口机"
              />
              {(hosts?.attention || 0) > 0 && (
                <div
                  data-attention-notice
                  className={`flex items-center gap-2 rounded-lg px-3 py-2 text-xs ${
                    entryLevel === "error"
                      ? "bg-red-500/15 text-red-700 dark:bg-red-400/20 dark:text-red-300"
                      : "bg-amber-500/15 text-amber-700 dark:bg-amber-400/15 dark:text-amber-300"
                  }`}
                >
                  <AttentionIcon level={entryLevel || "warn"} />
                  <span className="min-w-0 flex-1">
                    {hosts?.attention} 台需要处理：
                    {hostList
                      .filter((h) => hostAttentionLevel(h.manage))
                      .map((h) => h.node.name)
                      .join("、")}
                  </span>
                </div>
              )}
              <div className="grid grid-cols-2 gap-2">
                {phoneOn && (
                  <PhoneHostTile onOpen={() => setPhoneDrawer(true)} />
                )}
                {hostList.map((h) => (
                  <HostTile
                    key={h.node.id}
                    host={h}
                    onOpen={() => setDrawerHost(h.node.id)}
                  />
                ))}
              </div>
              {hostList.length === 0 && (
                <p className="text-sm text-default-500">
                  分组里还没有节点：在服务器页把节点拉进这个组
                </p>
              )}
            </LkCard>
            <DevicesCard data={usage} />
            {pipeCard}
          </div>
        </div>
        {dialogs}
      </div>
    </PhoneProvider>
  );
}

/** H5 rule row (＋ = details). Plan 297: own rows follow 手机本地. */
function AdminRuleCard({
  rule: r,
  actions,
  item,
}: {
  rule: LeiKwanRule;
  actions: LeiKwanRuleActions;
  /** Plan 353: the card's row of the list accordion */
  item: LkAccItem;
}) {
  const pv = usePhoneRule(r);

  return (
    <LkExpandCard
      data-leikwan-rule={r.name}
      dot={<RuleDot rule={r} />}
      name={
        // Plan 315: the name is never squeezed by the 到落地 tag — words stay
        // whole (CJK too) and the tag drops under the name when the row has
        // no room (360 px / big WebView text); right of the name otherwise.
        <span className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
          <span className="[word-break:keep-all]">
            {r.backupError && (
              <AlertTriangle className="mr-1 inline text-red-700" size={13} />
            )}
            {r.name}
          </span>
          <span className="ml-auto inline-flex font-normal">
            <RuleLatencyTag phone={phoneArg(pv)} rule={r} />
          </span>
        </span>
      }
      {...item}
    >
      <LkField label="入口">
        {pv ? (
          <PhoneEntryField view={pv} />
        ) : r.entry ? (
          <button
            className="font-mono text-xs"
            type="button"
            onClick={() => void copyText(r.entry!.address, "入口地址")}
          >
            {r.entry.address}
          </button>
        ) : (
          "授权没有主入口"
        )}
        {!pv && r.entry?.online === false && (
          <OfflinePill
            inline
            label={`主入口 ${r.entry.nodeName} 离线`}
            since={r.entry.offlineSince}
          />
        )}
      </LkField>
      <LkField label="落地">
        <span
          className={r.landing.kind === "manual" ? "font-mono text-xs" : ""}
        >
          {r.landing.kind === "manual"
            ? `${r.landing.host}:${r.landing.port}`
            : r.landing.kind === "external"
              ? r.landing.name || `${r.landing.host}:${r.landing.port}`
              : `${r.landing.serverName || "落地"} · ${r.landing.name}`}
        </span>
        {r.landing.kind === "external" && (
          <span className="text-xs text-default-500">{externalNote(r)}</span>
        )}
      </LkField>
      {/* Plan 310 r3: the 到落地 parts (none without a landing value). */}
      <RuleLatencyField phone={phoneArg(pv)} rule={r} />
      {r.pendingLanding && (
        <LkField label="待切换">
          <PendingBlock compact inField rule={r} onSwap={actions.openSwap} />
        </LkField>
      )}
      {r.blockReason && (
        <LkField label="状态">
          <span className="text-red-700 dark:text-red-300">
            {blockedNote(r)}
          </span>
        </LkField>
      )}
      <LkField label="标签">
        <AdminBackupChip rule={r} />
        {pv ? <PhoneWarmChip view={pv} /> : <WarmChip rule={r} />}
        <EntryLimitPills limits={pv ? pv.limits : r.entryLimits} />
        {/* Plan 346: the old 「说明」 line, behind a ⓘ after its pill. */}
        {(pv ? pv.limits.length > 0 : (r.entryLimits || []).length > 0) && (
          <HelpTip label="入口不支持">
            {pv ? phoneLimitsNote(pv) : limitsNote(r)}
          </HelpTip>
        )}
        <EntryClosedPill rule={r} />
        <Pill tone={LK.proto}>
          {r.landing.kind === "manual"
            ? "手动落地"
            : r.landing.kind === "external"
              ? externalProtocol(r.landing.protocol) || "外部节点"
              : protocolLabel(r.landing.protocol)}
        </Pill>
        {r.userName && <Pill tone={LK.person}>{r.userName}</Pill>}
        {testNote(r) && <Pill tone="amber">测试</Pill>}
        {r.userExpired && <Pill tone="red">已到期</Pill>}
        <FlowPill rule={r} />
        <BackupFlowPill rule={r} />
        <VendorFlowPill rule={r} />
        <AllEntriesPill actions={actions} rule={r} />
      </LkField>
      <div className="flex flex-wrap gap-2 pt-1">
        <RuleButtons admin fill actions={actions} rule={r} />
      </div>
    </LkExpandCard>
  );
}

/** H5 (screens 03–05): chips, tabs 规则 / 授权 / 入口机 + 设置. */
function AdminPhone({
  headerChips,
  tab,
  setTab,
  groups,
  actions,
  grants,
  hosts,
  hostList,
  nightOnly,
  pipeCard,
  me,
  revoke,
  dialogs,
  onLineDialog,
  onEntryGrant,
  onNewGrant,
  onRevoke,
  onHostView,
  onSettings,
  onSub,
  usage,
  myGrantId,
  phoneOpenSeq = 0,
  grace,
}: {
  /** Plan 366: the admin's own 换主入口 grace notice (amber) */
  grace?: ReactNode;
  /** Plan 297: the admin's own grant (手机本地 lives there) */
  myGrantId?: number;
  /** Plan 344: bumped by 「去连接」 → 入口机 tab, 手机本地 row open */
  phoneOpenSeq?: number;
  headerChips: ReactNode;
  tab: "rules" | "grants" | "hosts";
  setTab: (t: "rules" | "grants" | "hosts") => void;
  groups: LineGroup[];
  actions: LeiKwanRuleActions;
  grants: LeiKwanGrant[];
  hosts: LeiKwanHostList | null;
  hostList: LeiKwanHostItem[];
  nightOnly: boolean;
  pipeCard: ReactNode;
  me: string | null;
  revoke: number | null;
  dialogs: ReactNode;
  /** Plan 351: the 专线 dialog (picker preset = the open 专线, if any) */
  onLineDialog: (openGroupId: number | null) => void;
  /** Plan 295: 换主入口 */
  onEntryGrant: (g: LeiKwanGrant) => void;
  onNewGrant: () => void;
  onRevoke: (g: LeiKwanGrant) => void;
  onHostView: (nodeId: number, view: LeiKwanHostManage) => void;
  onSettings: () => void;
  /** Plan 272: 「生成订阅」 */
  onSub: () => void;
  /** Plan 273: 套餐流量 block + 利群在线设备 under the 入口机 tab */
  usage: LeiKwanUsageView | null;
}) {
  const [usageOpen, setUsageOpen] = useState(false);
  // Plan 286 r2: every 专线 starts collapsed (no first-line auto-open).
  // Plan 351: no glide; the tapped 专线 stays under the finger. Plan 353:
  // also near the page top (an open 专线 above that cannot collapse yet
  // stays open until it is off-screen); 「open」 = the last tapped one.
  const lineAcc = useLkAccordion<number>();
  const currentLine = lineAcc.open;
  const ruleAcc = useLkAccordion(
    groups.flatMap((g) => g.rules.map((r) => r.id)),
  );
  const grantAcc = useLkAccordion(grants.map((g) => g.userId));
  // Plan 297: 手机本地 = key -1 (App only, first row).
  const phoneCtx = usePhoneCtx();
  const hostAcc = useLkAccordion([
    ...(phoneCtx ? [-1] : []),
    ...hostList.map((h) => h.node.id),
  ]);

  // Plan 344: 「去连接」 (换主入口 dialog / a row's 「手机本地未连接」) opens
  // 入口机 → 手机本地 and brings it into view.
  useEffect(() => {
    if (!phoneOpenSeq || !phoneCtx) return;
    setTab("hosts");
    hostAcc.show(-1);
    window.setTimeout(
      () =>
        document
          .querySelector('[data-leikwan-host-row="phone"]')
          ?.scrollIntoView({ behavior: "smooth", block: "start" }),
      80,
    );
  }, [phoneOpenSeq]);
  const ruleCount = groups.reduce((n, g) => n + g.rules.length, 0);
  const entryLevel = hostsAttentionLevel(hosts);

  return (
    <div className="space-y-3" data-leikwan-admin="h5">
      <FlowStrip admin page="leikwan" />
      <div className="flex flex-wrap gap-1.5">{headerChips}</div>
      {grace}
      <PackagePhoneBlock
        data={usage}
        open={usageOpen}
        onToggle={() => setUsageOpen((o) => !o)}
      />
      <Button
        className="h-10 w-full"
        color="primary"
        isDisabled={grants.length === 0}
        startContent={<Link2 size={16} />}
        onPress={onSub}
      >
        生成订阅
      </Button>
      <div className="flex items-center gap-2">
        <div className="flex min-w-0 flex-1 gap-2 overflow-x-auto">
          <LkTab active={tab === "rules"} onPress={() => setTab("rules")}>
            转发 {ruleCount}
          </LkTab>
          <LkTab active={tab === "grants"} onPress={() => setTab("grants")}>
            <span className="inline-flex items-center gap-1">
              授权 {grants.length}
              {/* Plan 370: an entry name needs the admin (cap / failing);
                  plan 376: a client still dials a closed entry. */}
              {grants.some(
                (g) => g.entryDomain?.attention || !!g.live?.attempts?.length,
              ) && <AttentionIcon level="error" />}
            </span>
          </LkTab>
          <LkTab active={tab === "hosts"} onPress={() => setTab("hosts")}>
            <span className="inline-flex items-center gap-1">
              入口机 {hostList.length}
              {entryLevel && <AttentionIcon level={entryLevel} />}
            </span>
          </LkTab>
        </div>
        <button
          aria-label="利群设置"
          className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-amber-500/20 text-amber-700 dark:bg-amber-400/20 dark:text-amber-300"
          type="button"
          onClick={onSettings}
        >
          <Settings size={18} />
        </button>
      </div>

      {tab === "rules" && (
        <div className="space-y-3">
          <div className="flex gap-2">
            <Button
              className="h-11 flex-1"
              color="success"
              startContent={<Plus size={16} />}
              variant="flat"
              onPress={() => actions.openCreate()}
            >
              添加转发
            </Button>
            <Button
              className="h-11"
              color="success"
              startContent={<Route size={16} />}
              variant="flat"
              onPress={() => onLineDialog(currentLine)}
            >
              专线
            </Button>
          </div>
          {groups.map((g) => {
            const { open, onTap, ...accAttrs } = lineAcc.item(g.id);

            return (
              <div
                key={g.id}
                className="flvx-group-anchor rounded-2xl border border-divider bg-content1"
                data-group-key={lineGroupKey(g.id)}
                data-leikwan-line={g.name}
                {...accAttrs}
              >
                {/* eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions */}
                <div
                  className="flex min-h-[52px] cursor-pointer items-center gap-2 px-3 py-2"
                  data-group-header=""
                  onClick={(e) => onTap(e.currentTarget)}
                >
                  {/* Plan 315 r4 (user 11-26): the header is fork.173's again
                      (name as stored, route pill, count); 端内 sits in the
                      opened 专线 below. */}
                  <LkChevron open={open} />
                  <span
                    className="min-w-0 break-words text-[15px] font-semibold"
                    data-leikwan-line-name=""
                  >
                    {g.name}
                  </span>
                  <Pill title={g.route} tone="teal">
                    {routeShort(g.route)}
                  </Pill>
                  {g.rules.some((r) => r.backupError) && (
                    <AlertTriangle
                      className="shrink-0 text-red-700"
                      size={14}
                    />
                  )}
                  <span className="flex-1" />
                  <span className="flex h-7 min-w-7 shrink-0 items-center justify-center rounded-full bg-purple-500/15 px-1.5 text-xs font-semibold text-purple-700 dark:bg-purple-400/20 dark:text-purple-300">
                    {g.rules.length}
                  </span>
                </div>
                {open && (
                  <div className="space-y-2 px-2.5 pb-2.5" data-group-body="">
                    {g.line && (
                      // Plan 315 r4: 「端内」 at the right end of the chip row
                      // (wrapping under the chips when they do not fit); its
                      // right edge on the 到落地 tags of the forward cards
                      // below (their border 1 + padding 8 + ＋/− 32 + gap 8 =
                      // 49 px = row padding 2 + 47 margin). Plan 351: 「编辑
                      // 专线」 left this row (top 「专线」 button, picker).
                      <div
                        className="flex flex-wrap items-center gap-1 px-0.5"
                        data-leikwan-line-inner=""
                      >
                        <LineChips compact line={g.line} />
                        {g.line.endIn && (
                          <span className="ml-auto mr-[47px] flex items-center gap-2">
                            <LineEndInTag endIn={g.line.endIn} />
                          </span>
                        )}
                      </div>
                    )}
                    {g.rules.map((r) => (
                      <AdminRuleCard
                        key={r.id}
                        actions={actions}
                        item={ruleAcc.item(r.id)}
                        rule={r}
                      />
                    ))}
                    {g.rules.length === 0 && (
                      <div className="flex items-center justify-between gap-2 rounded-xl border border-dashed border-divider px-3 py-2.5 text-sm text-default-500">
                        还没有转发
                        <Button
                          color="success"
                          size="sm"
                          variant="flat"
                          onPress={() => actions.openCreate(g.id)}
                        >
                          ＋ 添加转发
                        </Button>
                      </div>
                    )}
                  </div>
                )}
              </div>
            );
          })}
          {pipeCard}
        </div>
      )}

      {tab === "grants" && (
        <div className="space-y-3">
          <div className="flex items-center gap-2">
            <Button
              className="h-11 min-w-0 flex-1"
              color="success"
              startContent={<Plus size={16} />}
              variant="flat"
              onPress={onNewGrant}
            >
              授权用户
            </Button>
            <HelpTip label="授权">{GRANT_TIP}</HelpTip>
          </div>
          {grants.map((g) => (
            <LkExpandCard
              key={g.id}
              chip={
                phoneCtx?.local && g.userId === myGrantId ? (
                  <PhoneMainChip prefix="" />
                ) : (
                  <EntryChip g={g} prefix="" />
                )
              }
              data-leikwan-grant-row={g.userName}
              leading={
                <span className="flex h-[30px] w-[30px] shrink-0 items-center justify-center rounded-full bg-blue-500/15 text-[13px] font-semibold text-blue-700 dark:bg-blue-400/20 dark:text-blue-300">
                  {initial(g.userName)}
                </span>
              }
              name={g.userName}
              {...grantAcc.item(g.userId)}
            >
              <LkField label="主入口">
                {phoneCtx?.local && g.userId === myGrantId ? (
                  <PhoneMainChip
                    prefix=""
                    serverName={g.mainEntryName}
                    onPress={() => onEntryGrant(g)}
                  />
                ) : (
                  <>
                    <EntryChip g={g} prefix="" onEntry={onEntryGrant} />
                    <span className="font-mono text-xs">{g.mainEntryHost}</span>
                  </>
                )}
              </LkField>
              {g.entryDomain && g.entryDomain.state !== "none" && (
                <LkField label="域名">
                  <EntryDomainLine admin bare ed={g.entryDomain} />
                </LkField>
              )}
              <LkField label="备线">
                <Pill tone={g.backupLine ? LK.ok : LK.off}>
                  {g.backupLine ? "开 · 每条转发自动带备线" : "关"}
                </Pill>
                {/* Plan 350: the used traffic sits in this row (its own
                    「备线流量」 label wrapped at 125 %); purple = an amount. */}
                {(g.backupFlow || 0) > 0 && (
                  <Pill
                    title="这个用户的利群转发走备线用掉的流量，从上次重置算起（共用的备线只算一次）"
                    tone={LK.count}
                  >
                    已用 {fmtBytes(g.backupFlow)}
                  </Pill>
                )}
              </LkField>
              <LkField label="转发">
                <Pill tone={LK.count}>{g.ruleCount} 条</Pill>
                {/* Plan 350: the old grey 「数量 / 到期跟账号」 chip was an
                    explanation, not data → ⓘ. */}
                <HelpTip label="转发">
                  利群转发的数量和到期跟用户账号走：数量在用户编辑里设，用户到期后不能再添加。
                </HelpTip>
                {g.userName === me && <Pill tone={LK.person}>管理员</Pill>}
                {g.status !== 1 && <Pill tone={LK.off}>已停用</Pill>}
              </LkField>
              {(g.grace ||
                !!g.live?.old?.length ||
                !!g.live?.attempts?.length) && (
                <LkField label="旧入口">
                  <GracePill g={g} />
                  <SwitchPills g={g} />
                </LkField>
              )}
              {g.live?.known && (
                <LkField label="流量">
                  <TrafficPill live={g.live} />
                </LkField>
              )}
              {/* Plan 350: 「修改」 is gone (same dialog as 换主入口). */}
              <div className="flex gap-2 pt-1" data-leikwan-grant-buttons="">
                <Button
                  className="min-w-0 flex-1"
                  color="secondary"
                  data-leikwan-switch-entry={g.userName}
                  size="sm"
                  variant="flat"
                  onPress={() => onEntryGrant(g)}
                >
                  换主入口
                </Button>
                <Button
                  className="min-w-0 flex-1"
                  color="danger"
                  isDisabled={g.ruleCount > 0}
                  size="sm"
                  variant="flat"
                  onPress={() => onRevoke(g)}
                >
                  {revoke === g.userId ? "确认取消" : "取消授权"}
                </Button>
              </div>
              {revoke === g.userId && (
                <p className="text-xs text-amber-700 dark:text-amber-300">
                  取消后利群汇聚订阅里的利群节点会消失
                </p>
              )}
            </LkExpandCard>
          ))}
          {grants.length === 0 && (
            <p className="rounded-xl border border-dashed border-divider px-3 py-4 text-center text-sm text-default-500">
              还没有授权
            </p>
          )}
        </div>
      )}

      {tab === "hosts" && (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-2 px-0.5">
            <Pill tone="teal">
              分组「{hosts?.entryGroupName || "利群入口"}」
            </Pill>
            <HelpTip label="入口机">{HOSTS_TIP}</HelpTip>
          </div>
          {phoneCtx && (
            <PhoneHostRow item={hostAcc.item(-1)}>
              <PhoneEntryDetails compact />
            </PhoneHostRow>
          )}
          {hostList.map((h) => (
            <LkExpandCard
              key={h.node.id}
              chip={
                // Plan 301: one status pill (就绪 / 离线), no 「主入口 N」.
                <span className="inline-flex shrink-0 items-center gap-1">
                  <HostStatusPill host={h} />
                </span>
              }
              data-leikwan-host-row={h.node.id}
              dot={
                <LkDot
                  off={!hostOnline(h)}
                  ok={hostRunning(h)}
                  title={hostStatusText(h)}
                />
              }
              name={
                <span className="inline-flex items-center gap-1">
                  {h.node.name}
                  <HostNameMarker manage={h.manage} />
                </span>
              }
              {...hostAcc.item(h.node.id)}
            >
              <HostDetails
                compact
                host={h}
                nightOnly={nightOnly}
                onView={onHostView}
              />
            </LkExpandCard>
          ))}
          <DevicesPhoneList data={usage} />
        </div>
      )}
      {dialogs}
    </div>
  );
}
