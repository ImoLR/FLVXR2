import type {
  LeiKwanLine,
  LeiKwanLineList,
  LeiKwanRule,
} from "@/api/leikwan-line";

import { AlertTriangle, Copy, Plus } from "lucide-react";

import { HelpTip } from "@/components/help-tip";
import { EntryLabelPills } from "@/components/entry-label";
import { Pill } from "@/pages/landing/pill";
import { WarmPoolTag } from "@/pages/tunnel/warm-pool-tag";
import { BackupRebuildButton } from "@/pages/leikwan/panel/backup-tunnel";
import {
  EntryLimitPills,
  OfflinePill,
  limitOf,
} from "@/pages/leikwan/panel/entry-state";
import {
  LkChevron,
  LkExpandCard,
  LkField,
} from "@/pages/leikwan/panel/layout-parts";
import { LineChips } from "@/pages/leikwan/panel/line-pills";
import {
  PhoneEntryCopy,
  PhoneEntryField,
  PhoneWarmChip,
  phoneLimitsNote,
  usePhoneCtx,
  usePhoneRule,
} from "@/pages/leikwan/panel/phone-entry";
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
  UserBackupChip,
  blockedNote,
  copyText,
  externalNote,
  externalProtocol,
  protocolLabel,
  routeShort,
  type LeiKwanRuleActions,
} from "@/pages/leikwan/panel/rule-actions";
import { LK } from "@/pages/leikwan/panel/shared";
import { VendorFlowPill } from "@/pages/leikwan/panel/usage-parts";
import { Button } from "@/shadcn-bridge/heroui/button";
import { findGroupHeader } from "@/utils/group-accordion";
import { type LkAccItem } from "@/utils/lk-accordion";

/**
 * Plan 376 r3 (user 12-03 night): the 「专线 · 转发」 tree of 利群汇聚 —
 * moved out of the admin page so the user page shares it (「用户页 = 管理员
 * 的样子」). `admin` = the admin's view (owner, 预热, 入口不支持, 只开主入口,
 * 所有利群入口都可用, 备线 # / 加速 panels, 备线 rebuild); the user's view
 * drops those and never shows an entry IP (a user on an IP sub sees
 * 「入口名 :端口」, the copy button still copies the address).
 */

export interface LineGroup {
  id: number;
  /** admin: the full 专线 (备线 / 加速 panels, 端内, rebuild) */
  line?: LeiKwanLine;
  name: string;
  route: string;
  /** the user view's transport (admin: line.transport) */
  transport?: string;
  /** a 专线 that is switched off (admin) */
  off?: boolean;
  rules: LeiKwanRule[];
}

export const testNote = (r: LeiKwanRule) =>
  (r.accelOverride?.note || "").includes("测试")
    ? r.accelOverride?.note
    : undefined;

export function WarmChip({ rule }: { rule: LeiKwanRule }) {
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

  // Plan 395: the saving (「预热 −24 ms ▾」, tap → 预热条数 · 命中 · 现连 →
  // 预热) when the entry's agent + front report it; else 「预热 N」 as before.
  if (rule.accel.warmMain > 0 && rule.warmState)
    return <WarmPoolTag state={rule.warmState} />;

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
export function EntryClosedPill({ rule }: { rule: LeiKwanRule }) {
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
export const limitsNote = (r: LeiKwanRule) => {
  const list = r.entryLimits || [];
  const stable = list.some((l) => l.why.includes("稳定版"));

  return `主入口 ${r.entry?.nodeName || ""} 不支持 ${list.map((l) => l.label).join("、")}${stable ? "（利群客户端是稳定版）" : ""}`;
};

const IP_HOST = /^(\d{1,3}(\.\d{1,3}){3}|\[?[0-9a-fA-F:]+:[0-9a-fA-F:]*\]?)$/;

/** r3: the host part of an 「host:port」 address (IPv6 in brackets). */
const addressHost = (address: string) => {
  const i = address.lastIndexOf(":");

  return (i > 0 ? address.slice(0, i) : address).replace(/^\[|\]$/g, "");
};

/**
 * r3 (user 12-03 night): what a rule's entry cell shows. Admins: the
 * address. Users: the address when it is their entry name; on an IP sub
 * 「入口名 :端口」 (no IP on the page — the copy button still copies it).
 */
export function entryText(r: LeiKwanRule, admin: boolean): string {
  if (!r.entry) return "";
  if (admin || !IP_HOST.test(addressHost(r.entry.address)))
    return r.entry.address;

  return `${r.entry.nodeName} :${r.listenPort}`;
}

export function LandingCell({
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

function EntryCopy({ rule, admin }: { rule: LeiKwanRule; admin: boolean }) {
  if (!rule.entry)
    return <span className="text-xs text-default-400">授权没有主入口</span>;

  return (
    <div className="flex min-w-0 flex-col items-start gap-1">
      <EntryCopyButton admin={admin} rule={rule} />
      {/* Plan 321: 电信 / 联通 / IPv6 of the entry (the user's own view). */}
      {!admin && rule.entry.entryLabel && (
        <EntryLabelPills label={rule.entry.entryLabel} />
      )}
      {rule.entry.online === false && (
        <OfflinePill
          inline
          label={admin ? `${rule.entry.nodeName} 离线` : "主入口离线"}
          since={rule.entry.offlineSince}
        />
      )}
    </div>
  );
}

function EntryCopyButton({
  rule,
  admin,
}: {
  rule: LeiKwanRule;
  admin: boolean;
}) {
  if (!rule.entry) return null;

  return (
    <button
      className="inline-flex max-w-full items-center gap-1.5 rounded-lg bg-default-100 px-2 py-1 text-foreground hover:bg-default-200 dark:bg-default-100/50"
      data-leikwan-entry-address=""
      title={`入口 ${rule.entry.nodeName} · 点一下复制`}
      type="button"
      onClick={() => void copyText(rule.entry!.address, "入口地址")}
    >
      <span className="whitespace-nowrap font-mono text-xs">
        {entryText(rule, admin)}
      </span>
      <Copy className="shrink-0 text-default-400" size={12} />
    </button>
  );
}

// Plan 276 (F13): the 入口地址 column fits a 15-character IPv4 + port unbroken;
// r3: up to 216 px for an entry name (xxxxxxx.imgamer.top:port, 25 chars).
// Users: a wider action column (plan 272: 复制链接 · 诊断 · 换落地 · 删除 in
// one row).
// r4: the tree card is a size container (the right column takes 288 px from
// xl on, so at 1280–1430 px windows the tree is ~610–760 px): narrower than
// 760 px, the buttons leave the row for their own line under it (right
// aligned) instead of crushing the name and 落地 columns.
export const RULE_GRID =
  "grid grid-cols-[minmax(0,1.2fr)_minmax(184px,216px)_minmax(0,1fr)] @min-[760px]:grid-cols-[minmax(0,1.2fr)_minmax(184px,216px)_minmax(0,1fr)_184px] gap-2.5";
const USER_RULE_GRID =
  "grid grid-cols-[minmax(0,1.2fr)_minmax(184px,216px)_minmax(0,1fr)] @min-[760px]:grid-cols-[minmax(0,1.2fr)_minmax(184px,216px)_minmax(0,1fr)_236px] gap-2.5";
const ruleGrid = (admin: boolean) => (admin ? RULE_GRID : USER_RULE_GRID);

/** The tree card class that makes RULE_GRID follow its width. */
export const RULE_TREE_CONTAINER = "@container";

/** Desktop rule row (admin and the user's own rows). */
export function RuleRow({
  rule: r,
  actions,
  admin,
}: {
  rule: LeiKwanRule;
  actions: LeiKwanRuleActions;
  admin: boolean;
}) {
  const test = admin ? testNote(r) : undefined;
  // Plan 297: an own forward while 手机本地 is this phone's entry.
  const pv = usePhoneRule(r);

  return (
    <div
      className={`${ruleGrid(admin)} items-center rounded-xl border border-divider bg-default-50/60 px-2.5 py-2.5 dark:bg-default-50/30`}
      data-leikwan-rule={r.name}
    >
      <div className="min-w-0 space-y-1.5">
        <div className="flex items-start gap-1.5">
          <RuleDot rule={r} />
          {admin && r.backupError && (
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
          {admin ? (
            <>
              <AdminBackupChip rule={r} via={pv ? r.phoneVia : undefined} />
              {pv ? <PhoneWarmChip view={pv} /> : <WarmChip rule={r} />}
              <EntryLimitPills limits={pv ? pv.limits : r.entryLimits} />
              <EntryClosedPill rule={r} />
              {r.userName && <Pill tone={LK.person}>{r.userName}</Pill>}
              {test && (
                <Pill title={test} tone="amber">
                  测试
                </Pill>
              )}
            </>
          ) : (
            <UserBackupChip rule={r} />
          )}
          {r.userExpired && (
            <Pill
              title={admin ? "用户已到期：不能添加利群转发" : undefined}
              tone="red"
            >
              已到期
            </Pill>
          )}
          <BlockedPill rule={r} />
          <FlowPill rule={r} />
          <BackupFlowPill rule={r} />
          <VendorFlowPill rule={r} />
          {admin && <AllEntriesPill actions={actions} rule={r} />}
        </div>
        {r.blockReason && (
          <div className="text-[11px] text-red-700 dark:text-red-300">
            {blockedNote(r)}
          </div>
        )}
      </div>
      <div className="min-w-0">
        {pv ? (
          <PhoneEntryCopy view={pv} />
        ) : (
          <EntryCopy admin={admin} rule={r} />
        )}
      </div>
      <LandingCell actions={actions} rule={r} />
      <div
        className="col-span-3 flex flex-wrap justify-end gap-1.5 @min-[760px]:col-span-1"
        data-leikwan-rule-buttons=""
      >
        <RuleButtons compact actions={actions} admin={admin} rule={r} />
      </div>
    </div>
  );
}

// Plan 287 / 351: the 专线 wrapper key (data-group-key); plan 351 keeps the
// tapped header still on a tap (no glide to the top).
export const lineGroupKey = (id: number) => `lk-line:${id}`;

/** The user view's state chips of a 专线 (no 备线 / 加速 internals). */
function UserLineChips({ group: g }: { group: LineGroup }) {
  return <>{g.transport && <Pill tone="pink">{g.transport}</Pill>}</>;
}

/** Desktop: one 专线 of the tree (accordion row, plan 353 Δy 0). */
export function LineGroupBlock({
  group: g,
  item,
  onChanged,
  actions,
  data,
  admin,
  createDisabled = false,
}: {
  group: LineGroup;
  /** user: 利群转发数 used up (「添加转发」 greyed) */
  createDisabled?: boolean;
  /** Plan 376 r2: the 备线隧道 list (path + latency in the 备线 panel) */
  data: LeiKwanLineList | null;
  /** Plan 353: this 专线's row of the list accordion (useLkAccordion) */
  item: LkAccItem;
  onChanged: () => void;
  actions: LeiKwanRuleActions;
  admin: boolean;
}) {
  const line = admin ? g.line : undefined;
  const attention = admin && g.rules.some((r) => r.backupError);
  const { open, onTap, ...accAttrs } = item;
  const onToggle = () => onTap(findGroupHeader(lineGroupKey(g.id)));
  const transport = line?.transport || g.transport;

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
            {transport && <Pill tone="pink">{transport}</Pill>}
            {/* r4 (user 12-03 night): a bare count like the H5 header. */}
            <span data-leikwan-line-count={g.rules.length}>
              <Pill title={`${g.rules.length} 条转发`} tone="purple">
                {g.rules.length}
              </Pill>
            </span>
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
          <div
            className="flex flex-wrap gap-1.5 pl-6"
            data-leikwan-line-chips=""
          >
            {/* Plan 376 r2: states outside, details behind a tap. */}
            <LineChips data={data} line={line} rules={g.rules} />
          </div>
        )}
      </div>
      {/* Plan 353: while open, the closed summary stays as an invisible,
          out-of-flow twin (no layout / clicks) so the list knows exactly how
          much this 专线 shrinks when it closes. */}
      {/* r4: an empty 专线 has no summary line (its 「0」 says it). */}
      {g.rules.length > 0 && (
        <div
          aria-hidden={open || undefined}
          className={`px-4 pb-3 pl-10 text-xs leading-5 text-default-500 ${open ? "pointer-events-none invisible absolute inset-x-0 top-0" : ""}`}
          data-group-closed={open ? "" : undefined}
        >
          {g.rules.map((r) => r.name).join(" · ")}
        </div>
      )}
      {open && (
        <div className="space-y-2 pb-3 pl-8 pr-3 pt-1" data-group-body="">
          {/* Plan 315 r4 (user 11-26): 「端内」 left the header — the opened
              专线 shows it in the 转发 column, same pill size and left edge as
              the 到落地 tags of the rows below (1 px = their border). */}
          {g.rules.length > 0 && line?.endIn && (
            <div
              className={`${ruleGrid(admin)} px-[11px]`}
              data-leikwan-line-endin-row=""
            >
              <span className="flex">
                <LineEndInTag endIn={line.endIn} />
              </span>
            </div>
          )}
          {g.rules.length > 0 && (
            <div
              className={`${ruleGrid(admin)} px-2.5 text-xs text-default-500`}
            >
              <span>转发</span>
              <span>入口地址</span>
              <span>落地</span>
              <span className="hidden text-right @min-[760px]:block">操作</span>
            </div>
          )}
          {g.rules.map((r) => (
            <RuleRow key={r.id} actions={actions} admin={admin} rule={r} />
          ))}
          {g.rules.length === 0 && (
            <div
              className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-dashed border-divider px-4 py-3 text-sm text-default-500"
              data-leikwan-empty-line={g.id}
            >
              还没有转发
              <Button
                color="success"
                isDisabled={createDisabled}
                size="sm"
                startContent={<Plus size={14} />}
                variant="flat"
                onPress={() => actions.openCreate(g.id)}
              >
                添加转发
              </Button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

/** H5 rule row (＋ = details). Plan 297: own rows follow 手机本地. */
export function RuleCard({
  rule: r,
  actions,
  item,
  admin,
}: {
  rule: LeiKwanRule;
  actions: LeiKwanRuleActions;
  /** Plan 353: the card's row of the list accordion */
  item: LkAccItem;
  admin: boolean;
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
            {admin && r.backupError && (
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
            data-leikwan-entry-address=""
            type="button"
            onClick={() => void copyText(r.entry!.address, "入口地址")}
          >
            {entryText(r, admin)}
          </button>
        ) : (
          "授权没有主入口"
        )}
        {!admin && (
          <EntryLabelPills className="ml-1.5" label={r.entry?.entryLabel} />
        )}
        {!pv && r.entry?.online === false && (
          <OfflinePill
            inline
            label={admin ? `主入口 ${r.entry.nodeName} 离线` : "主入口离线"}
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
        {admin ? (
          <>
            <AdminBackupChip rule={r} via={pv ? r.phoneVia : undefined} />
            {pv ? <PhoneWarmChip view={pv} /> : <WarmChip rule={r} />}
            <EntryLimitPills limits={pv ? pv.limits : r.entryLimits} />
            {/* Plan 346: the old 「说明」 line, behind a ⓘ after its pill. */}
            {(pv ? pv.limits.length > 0 : (r.entryLimits || []).length > 0) && (
              <HelpTip label="入口不支持">
                {pv ? phoneLimitsNote(pv) : limitsNote(r)}
              </HelpTip>
            )}
            <EntryClosedPill rule={r} />
          </>
        ) : (
          <UserBackupChip rule={r} />
        )}
        <Pill tone={LK.proto}>
          {r.landing.kind === "manual"
            ? "手动落地"
            : r.landing.kind === "external"
              ? externalProtocol(r.landing.protocol) || "外部节点"
              : protocolLabel(r.landing.protocol)}
        </Pill>
        {admin && r.userName && <Pill tone={LK.person}>{r.userName}</Pill>}
        {admin && testNote(r) && <Pill tone="amber">测试</Pill>}
        {r.userExpired && <Pill tone="red">已到期</Pill>}
        <FlowPill rule={r} />
        <BackupFlowPill rule={r} />
        <VendorFlowPill rule={r} />
        {admin && <AllEntriesPill actions={actions} rule={r} />}
      </LkField>
      <div className="flex flex-wrap gap-2 pt-1">
        <RuleButtons fill actions={actions} admin={admin} rule={r} />
      </div>
    </LkExpandCard>
  );
}

/** H5: one 专线 of the list (accordion card) with its rule cards. */
export function PhoneLineBlock({
  group: g,
  item,
  ruleItem,
  actions,
  data,
  admin,
  createDisabled = false,
}: {
  group: LineGroup;
  /** user: 利群转发数 used up (「添加转发」 greyed) */
  createDisabled?: boolean;
  item: LkAccItem;
  /** the rule cards' rows of their list accordion */
  ruleItem: (id: number) => LkAccItem;
  actions: LeiKwanRuleActions;
  /** Plan 376 r2: the 备线隧道 list for the 专线 备线 panel (admin) */
  data: LeiKwanLineList | null;
  admin: boolean;
}) {
  const { open, onTap, ...accAttrs } = item;
  const line = admin ? g.line : undefined;

  return (
    <div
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
        {admin && g.rules.some((r) => r.backupError) && (
          <AlertTriangle className="shrink-0 text-red-700" size={14} />
        )}
        <span className="flex-1" />
        <span className="flex h-7 min-w-7 shrink-0 items-center justify-center rounded-full bg-purple-500/15 px-1.5 text-xs font-semibold text-purple-700 dark:bg-purple-400/20 dark:text-purple-300">
          {g.rules.length}
        </span>
      </div>
      {open && (
        <div className="space-y-2 px-2.5 pb-2.5" data-group-body="">
          {line ? (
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
              <LineChips data={data} line={line} rules={g.rules} />
              {line.endIn && (
                <span className="ml-auto mr-[47px] flex items-center gap-2">
                  <LineEndInTag endIn={line.endIn} />
                </span>
              )}
            </div>
          ) : (
            !admin &&
            g.transport && (
              <div
                className="flex flex-wrap items-center gap-1 px-0.5"
                data-leikwan-line-inner=""
              >
                <UserLineChips group={g} />
              </div>
            )
          )}
          {g.rules.map((r) => (
            <RuleCard
              key={r.id}
              actions={actions}
              admin={admin}
              item={ruleItem(r.id)}
              rule={r}
            />
          ))}
          {g.rules.length === 0 && (
            <div
              className="flex items-center justify-between gap-2 rounded-xl border border-dashed border-divider px-3 py-2.5 text-sm text-default-500"
              data-leikwan-empty-line={g.id}
            >
              还没有转发
              <Button
                color="success"
                isDisabled={createDisabled}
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
}
