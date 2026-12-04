import type { LandingTone } from "@/pages/landing/pill";
import type {
  LeiKwanEntryCaps,
  LeiKwanEntryDomain,
  LeiKwanEntryLimit,
  LeiKwanGrant,
  LeiKwanHostList,
} from "@/api/leikwan-line";

import { AlertTriangle, ArrowRight } from "lucide-react";

import { Pill } from "@/pages/landing/pill";
import { LK, fmtBytes } from "@/pages/leikwan/panel/shared";
import {
  SwitchNotices,
  SwitchTip,
  lkClock,
  lkSwitchingFrom,
} from "@/pages/leikwan/panel/live-switch";

// Plan 295: one place for a 利群入口's state. Offline (node.online false)
// wins over the last-known LeiKwan client snapshot: red dot + red 「离线」
// everywhere (tile, H5 row, drawer, grant dialog, user rows).
// Plan 301: an 入口机 row / tile has one status pill only — 「就绪」 (online,
// client running) or 「离线」 (same size and place); no 「主入口 N」 pill.

type HostItem = LeiKwanHostList["hosts"][number];

export const hostOnline = (h: HostItem) => !!h.node.online;

export const hostRunning = (h: HostItem) =>
  hostOnline(h) && h.node.leikwanStatus === "running";

export const hostStatusText = (h: HostItem) =>
  !hostOnline(h)
    ? "离线"
    : hostRunning(h)
      ? "运行中"
      : h.node.leikwanStatus || "未检测到";

export const hostStatusTone = (h: HostItem): LandingTone =>
  !hostOnline(h) ? LK.bad : hostRunning(h) ? LK.ok : LK.off;

/** 「11-22 23:58」 in 台湾 time. */
export function twShort(ms?: number) {
  if (!ms) return "";
  const parts = new Intl.DateTimeFormat("zh-CN", {
    timeZone: "Asia/Taipei",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).formatToParts(new Date(ms));
  const get = (t: string) => parts.find((p) => p.type === t)?.value || "";

  return `${get("month")}-${get("day")} ${get("hour")}:${get("minute")}`;
}

/** 「离线 · 自 11-22 23:58 台湾」 (or just 「离线」). */
export const offlineText = (since?: number) =>
  since ? `离线 · 自 ${twShort(since)} 台湾` : "离线";

/** Red 「离线」 pill; the since-when sits in the tooltip (or inline). */
export function OfflinePill({
  since,
  inline = false,
  label = "离线",
}: {
  since?: number;
  inline?: boolean;
  label?: string;
}) {
  return (
    <Pill title={offlineText(since)} tone={LK.bad} wrap={inline}>
      {inline && since ? `${label} · 自 ${twShort(since)}` : label}
    </Pill>
  );
}

// Plan 301: 首包过滤 stays on the hosts but is never shown (no pill, no 「无」).
// Plan 344 (user 11-29): 手机备线 (the old 利群原版 App's host ports) is retired —
// no pill anywhere; 手机本地's 备线 is part of its 日志快切.
const CAP_ITEMS: { key: keyof LeiKwanEntryCaps; label: string }[] = [
  { key: "warm", label: "预热池" },
  { key: "triggers", label: "快切触发" },
];

/** Plan 301: 手机本地's own list (it runs 日志快切 only from 1.0.10-panel). */
const PHONE_CAP_ITEMS: { key: keyof LeiKwanEntryCaps; label: string }[] = [
  { key: "warm", label: "预热池" },
  { key: "logswitch", label: "日志快切" },
  { key: "triggers", label: "快切触发" },
];

/** Keys of entry limits that are never rendered (plan 301). */
export const HIDDEN_LIMIT_KEYS = ["ssfilter"];

/** What a host can run: green = has it, slate 「无 …」 = missing. */
export function CapPills({
  caps,
  phone = false,
}: {
  caps?: LeiKwanEntryCaps;
  /** 手机本地 (plan 301: + 日志快切) */
  phone?: boolean;
}) {
  if (!caps) return null;
  if (!caps.known)
    return (
      <Pill title="这台还没采用主机现值，面板不知道它能跑什么" tone={LK.off}>
        能力未知
      </Pill>
    );

  return (
    <>
      {(phone ? PHONE_CAP_ITEMS : CAP_ITEMS).map((c) =>
        caps[c.key] ? (
          <Pill key={c.key} tone={LK.ok}>
            {c.label}
          </Pill>
        ) : (
          <Pill key={c.key} title={`${caps.name} 没有${c.label}`} tone={LK.off}>
            无{c.label}
          </Pill>
        ),
      )}
    </>
  );
}

/**
 * Plan 350: the one-chip form of CapPills for the 换主入口 options (user
 * 11-30: on the phone the first option filled the whole list) — green
 * 「功能齐全」, or one grey 「无 预热池 · 快切触发」 naming what is missing.
 * The full CapPills stay under the select for the picked entry.
 */
export function CapSummary({
  caps,
  phone = false,
}: {
  caps?: LeiKwanEntryCaps;
  phone?: boolean;
}) {
  if (!caps) return null;
  if (!caps.known)
    return (
      <Pill title="这台还没采用主机现值，面板不知道它能跑什么" tone={LK.off}>
        能力未知
      </Pill>
    );
  const items = phone ? PHONE_CAP_ITEMS : CAP_ITEMS;
  const missing = items.filter((c) => !caps[c.key]);
  const has = items.filter((c) => caps[c.key]);

  if (!missing.length)
    return (
      <Pill title={`有 ${has.map((c) => c.label).join("、")}`} tone={LK.ok}>
        功能齐全
      </Pill>
    );

  return (
    <Pill
      title={`${caps.name} 没有${missing.map((c) => c.label).join("、")}${has.length ? `；有 ${has.map((c) => c.label).join("、")}` : ""}`}
      tone={LK.off}
    >
      无 {missing.map((c) => c.label).join(" · ")}
    </Pill>
  );
}

/** 「稳定版」 / 「测试版」 pill of the host's LeiKwan front (plan 350: the
 * client colour for both — the text says which; 「未知」 = grey). */
export function ClientPill({ caps }: { caps?: LeiKwanEntryCaps }) {
  if (!caps) return null;

  return (
    <Pill
      title={caps.frontBuild ? `利群客户端 ${caps.frontBuild}` : undefined}
      tone={caps.client === "未知" || !caps.client ? LK.off : LK.client}
    >
      {caps.client}
    </Pill>
  );
}

/** Plan 295: the rule's entry limits, by key. */
export const limitOf = (limits: LeiKwanEntryLimit[] | undefined, key: string) =>
  (limits || []).find((l) => l.key === key);

/** One grey 「入口不支持 快切触发 · …」 pill of a rule (预热 is shown by the
 * warm chip itself); the tooltip names the entry and why. */
export function EntryLimitPills({
  limits,
  skip = ["warm"],
}: {
  limits?: LeiKwanEntryLimit[];
  skip?: string[];
}) {
  const list = (limits || []).filter(
    (l) => !skip.includes(l.key) && !HIDDEN_LIMIT_KEYS.includes(l.key),
  );

  if (!list.length) return null;

  return (
    <Pill
      wrap
      title={list.map((l) => `${l.label}：${l.why}`).join("\n")}
      tone={LK.off}
    >
      入口不支持 {list.map((l) => l.label).join(" · ")}
    </Pill>
  );
}

/** Plan 301: the one status pill of an 入口机 row / tile. */
export function HostStatusPill({ host }: { host: HostItem }) {
  if (!hostOnline(host)) return <OfflinePill since={host.node.offlineSince} />;
  if (hostRunning(host))
    return (
      <Pill title="在线，利群客户端在跑" tone={LK.ok}>
        就绪
      </Pill>
    );

  return (
    <Pill title="节点在线，但没检测到利群客户端在跑" tone={LK.off}>
      {hostStatusText(host)}
    </Pill>
  );
}

// Plan 276 (F04): MM-DD HH:mm in the viewer's time zone.
function fmtGraceUntil(ms: number) {
  const d = new Date(ms);
  const p = (n: number) => String(n).padStart(2, "0");

  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

/**
 * Plan 276 (F04): amber notice while the old 主入口 is still open after a
 * 换主入口. Plan 366: also on the admin page for the admin's own grant.
 * Plan 376: no fixed end when the old entry winds down by traffic; the old
 * entries draining and the red ⚠ (client dialing a closed entry) follow it.
 */
export function GraceNotice({
  grant: g,
  entryLock,
}: {
  grant?: LeiKwanGrant | null;
  entryLock: boolean;
}) {
  return (
    <>
      <GraceOpenNotice entryLock={entryLock} grant={g} />
      <SwitchNotices entryLock={entryLock} grant={g} />
    </>
  );
}

function GraceOpenNotice({
  grant: g,
  entryLock,
}: {
  grant?: LeiKwanGrant | null;
  entryLock: boolean;
}) {
  const gr = g?.grace;

  if (
    !g ||
    !gr ||
    !entryLock ||
    (!gr.dnsWait && !gr.byTraffic && gr.until <= Date.now())
  )
    return null;
  const from = gr.prevEntryName || "原入口";
  const to = g.mainEntryName || "新入口";
  // Plan 370: the user's clients dial the fixed entry name — nothing to do
  // on the client.
  const named = g.entryDomain?.state === "ready";
  const old = g.live?.old?.find((o) => o.phase === "open");
  const conns = old?.connsKnown ? `（还有 ${old.conns} 个连接）` : "";
  // r2 (user 12-03): the old entry always closes in the end.
  const closeBy = old?.closeBy || gr.closeBy;

  if (named)
    return (
      <div
        className="flex items-start gap-2 rounded-xl border border-amber-500/40 bg-amber-500/10 px-3.5 py-2.5 text-sm text-amber-800 dark:border-amber-400/40 dark:bg-amber-400/10 dark:text-amber-200"
        data-leikwan-grace="named"
        role="status"
      >
        <AlertTriangle className="mt-0.5 shrink-0" size={16} />
        <span className="min-w-0 break-words">
          主入口已从 <b>{from}</b> 换到 <b>{to}</b>；
          {gr.dnsWait ? (
            gr.drainNext ? (
              "入口域名正在改指到新入口（约 1 分钟），改好后旧入口继续保留，用完自动关闭（保留、收尾最长各 2 小时，到点一定关闭）。"
            ) : (
              "入口域名正在改指到新入口（约 1 分钟），改好后旧入口再保留 3 分钟。"
            )
          ) : gr.byTraffic ? (
            <>
              入口域名已指向新入口。旧入口还在用{conns}，没有新连接 5
              分钟后不再接新连接，已有连接用完自动关闭
              {closeBy ? (
                <>
                  （最晚 <b>{lkClock(closeBy)}</b> 一定关闭）
                </>
              ) : (
                ""
              )}
              ，正在用的不会断。
            </>
          ) : (
            <>
              入口域名已指向新入口，旧入口最晚 <b>{fmtGraceUntil(gr.until)}</b>{" "}
              停用。
            </>
          )}
          客户端不用改。
          {(gr.byTraffic || gr.drainNext) && (
            <SwitchTip className="-my-1 ml-0.5" />
          )}
        </span>
      </div>
    );

  return (
    <div
      className="flex items-start gap-2 rounded-xl border border-amber-500/40 bg-amber-500/10 px-3.5 py-2.5 text-sm text-amber-800 dark:border-amber-400/40 dark:bg-amber-400/10 dark:text-amber-200"
      data-leikwan-grace=""
      role="status"
    >
      <AlertTriangle className="mt-0.5 shrink-0" size={16} />
      <span className="min-w-0 break-words">
        主入口已从 <b>{from}</b> 换到 <b>{to}</b>；旧地址最晚{" "}
        <b>{fmtGraceUntil(gr.until)}</b>{" "}
        {gr.drainNext ? "不再接新连接（已有连接用完再关）" : "停用"}
        。用订阅的刷新一次即可，用节点链接的请重新复制
      </span>
    </div>
  );
}

const lkDomainStateText: Record<LeiKwanEntryDomain["state"], string> = {
  none: "还没分配",
  pending: "正在就绪",
  ready: "已就绪",
  paused: "已停用 · 记录已删除",
  capped: "名额已满",
  failed: "创建失败",
};

/**
 * Plan 376 r2 (user 12-03): 「当前指向 X」 reads as a pointer — an arrow tag
 * right after the name: 「gxccuh7.imgamer.top [➜ 阿里广州]」. Teal = the
 * 主入口; amber = the name still answers another entry (re-pointing).
 * r3: variant B (no flow mark on it); users see it too (entry names only,
 * the record target stays admin-only).
 */
function PointerPill({
  ed,
  mainNodeId,
  admin,
}: {
  ed: LeiKwanEntryDomain;
  mainNodeId?: number;
  admin?: boolean;
}) {
  const isMain = !mainNodeId || ed.pointsToNodeId === mainNodeId;
  const where =
    admin && ed.target ? `（${ed.recordType || ""} → ${ed.target}）` : "";

  return (
    <span
      className="inline-flex max-w-full"
      data-leikwan-pointer={isMain ? "main" : "other"}
    >
      <Pill
        icon={
          <ArrowRight
            aria-hidden
            className="h-3 w-3 shrink-0"
            strokeWidth={2.75}
          />
        }
        title={`入口域名现在指向 ${ed.pointsTo}${where}${isMain ? "" : "，正在改指到新主入口"}`}
        tone={isMain ? LK.place : LK.wait}
      >
        <span className="sr-only">当前指向 </span>
        {ed.pointsTo}
      </Pill>
    </span>
  );
}

/**
 * r3 (user 12-03 night): the 主入口 chip (admin grant card, user header). Right
 * after 换主入口 it is amber with an arrow 「主入口 百度云广州 ➜ 阿里广州」 until
 * the entry name answers the new entry, then the normal 「主入口 阿里广州」.
 * Red while the 主入口 is offline. `host` (admin) goes into the hover text —
 * users never get an address here.
 */
export function MainEntryPill({
  g,
  prefix = "主入口 ",
  host,
  hint = "",
}: {
  g: LeiKwanGrant;
  prefix?: string;
  /** admin: the entry address for the hover text */
  host?: string;
  /** appended to the hover text (「 · 点一下换主入口」) */
  hint?: string;
}) {
  const off = g.mainEntryOnline === false;
  const from = off ? "" : lkSwitchingFrom(g);
  const to = g.mainEntryName || "—";

  if (from)
    return (
      <span
        className="inline-flex min-w-0 max-w-full"
        data-leikwan-main="switching"
      >
        <Pill
          wrap
          title={`正在换主入口：${from} → ${to}。入口域名改指到 ${to}（约 1 分钟）后变回正常${host ? ` · ${host}` : ""}${hint}`}
          tone={LK.wait}
        >
          <span className="inline-flex flex-wrap items-center gap-x-1">
            {prefix}
            {from}
            <ArrowRight
              aria-label="换到"
              className="h-3 w-3 shrink-0"
              strokeWidth={2.75}
            />
            {to}
          </span>
        </Pill>
      </span>
    );

  return (
    <span
      className="inline-flex min-w-0 max-w-full"
      data-leikwan-main={off ? "offline" : "ok"}
    >
      {/* r5: the name leads the hover text — a long name is cut with 「…」
          in the narrow 主入口 row (the IP never is). */}
      <Pill
        title={`${[to, host, off ? offlineText(g.mainEntryOfflineSince) : ""].filter(Boolean).join(" · ")}${hint}`}
        tone={off ? LK.bad : g.mainEntryOutsideGroup ? LK.wait : LK.place}
      >
        {prefix}
        {to}
        {g.mainEntryOutsideGroup ? " · 不在入口组" : ""}
        {off ? " · 离线" : ""}
      </Pill>
    </span>
  );
}

/**
 * Plan 370: 「入口域名 xxx.imgamer.top」 + its state. Admin: the arrow tag
 * (where the name points, plan 376 r2) and a red ⚠ when the admin has to act
 * (cap full / creating or re-pointing keeps failing). Users: their name and
 * state only; nothing while it cannot be handed out (they keep the IP).
 */
export function EntryDomainLine({
  ed,
  admin,
  bare,
  className = "",
  mainNodeId,
}: {
  ed?: LeiKwanEntryDomain | null;
  admin?: boolean;
  /** the row already says 「域名」 (H5 grant card field) */
  bare?: boolean;
  className?: string;
  /** Plan 376 r2: the grant's 主入口 (arrow tag teal vs amber) */
  mainNodeId?: number;
}) {
  if (!ed) return null;
  if (!admin && !["pending", "ready", "paused"].includes(ed.state)) return null;
  if (ed.state === "none" && !ed.attention) return null;
  const bad = ed.state === "capped" || ed.state === "failed";
  const tone: LandingTone = bad
    ? LK.bad
    : ed.state === "ready"
      ? ed.repointing
        ? LK.wait
        : LK.ok
      : ed.state === "pending"
        ? LK.wait
        : LK.off;
  // Plan 381: the 主入口 is a 「国内入口：不用域名」 node.
  const noDomain = ed.state === "paused" && ed.reason === "cn_no_domain";
  const stateText =
    ed.state === "ready" && ed.repointing
      ? "正在改指到新入口"
      : noDomain
        ? "国内入口不用域名"
        : lkDomainStateText[ed.state];
  const tip = bad
    ? `入口域名${ed.state === "capped" ? "名额已满" : "创建失败"}${ed.error ? `：${ed.error}` : ""}。这个用户的订阅和链接暂时还用入口 IP。`
    : ed.state === "pending"
      ? "入口域名刚分配，记录生效后（几秒）订阅和链接就会换成这个域名；在这之前还用入口 IP。"
      : noDomain
        ? "主入口是国内入口（不用域名）：不建 DNS 记录，订阅和链接里用入口 IP。"
        : ed.state === "paused"
        ? "授权停用或账号到期时删除 DNS 记录，名字保留；恢复后同一个名字自动重建。"
        : "订阅和链接里的利群入口都是这个域名。换主入口只改它指向哪台入口，客户端不用改。";

  return (
    <span
      className={`inline-flex max-w-full flex-wrap items-center gap-1 text-xs ${className}`}
      data-leikwan-entry-domain={ed.state}
      title={tip}
    >
      {!bare && <span className="text-default-500">入口域名</span>}
      {ed.domain && (
        <span className="break-all font-mono text-xs text-foreground">
          {ed.domain}
        </span>
      )}
      {ed.pointsTo && (
        <PointerPill admin={admin} ed={ed} mainNodeId={mainNodeId} />
      )}
      <Pill tone={tone}>
        {bad && admin && (
          <AlertTriangle className="-mt-px mr-0.5 inline" size={12} />
        )}
        {stateText}
      </Pill>
      {admin && ed.attention && ed.state === "ready" && (
        <Pill title={ed.error || ""} tone={LK.bad}>
          <AlertTriangle className="-mt-px mr-0.5 inline" size={12} />
          改指失败，重试中
        </Pill>
      )}
    </span>
  );
}

/** r3: 「MM-DD」 this year, else 「YYYY-MM-DD」 (the viewer's clock). */
export function lkDay(ms: number): string {
  const d = new Date(ms);
  const p = (n: number) => String(n).padStart(2, "0");
  const md = `${p(d.getMonth() + 1)}-${p(d.getDate())}`;

  return d.getFullYear() === new Date().getFullYear()
    ? md
    : `${d.getFullYear()}-${md}`;
}

/**
 * r3 (user 12-03 night): the entries the user may pick his own 主入口 from
 * (admin card; only when there is more than the 主入口).
 */
export function AllowedEntriesPill({ g }: { g: LeiKwanGrant }) {
  const list = g.allowedEntries || [];

  if (list.length <= 1) return null;

  return (
    <span className="inline-flex max-w-full" data-leikwan-allowed={list.length}>
      <Pill
        title={`用户可以自己在这些入口里换主入口：${list.map((e) => e.name).join("、")}`}
        tone={LK.place}
      >
        可自己换 {list.length} 个入口
      </Pill>
    </span>
  );
}

/**
 * r3 (user 12-03 night): 利群流量 used / granted and 到期 (the earlier of the
 * account's and the grant's — 「先碰到哪个用哪个」, labelled 跟账号 / 跟授权) —
 * the admin card's 限额 row, only what the grant sets itself. r4: users get
 * the 「流量」 card instead (grant-card.tsx UserFlowCard).
 */
export function GrantLimitPills({ g }: { g: LeiKwanGrant }) {
  const limit = g.flowLimitGb || 0;
  const used = g.flowUsed || 0;
  const ratio = limit > 0 ? used / (limit * 1024 ** 3) : 0;
  const ex = g.expiry;
  const showFlow = limit > 0;
  const showExp = !!ex && (g.expireAt || 0) > 0;
  const by =
    ex?.by === "grant" ? "跟授权" : ex?.by === "account" ? "跟账号" : "";

  return (
    <>
      {showFlow && (
        <span className="inline-flex max-w-full" data-leikwan-lk-flow="">
          <Pill
            wrap
            title={
              limit > 0
                ? `利群流量：已用 ${fmtBytes(used)}，授权 ${limit} GB（从上次重置算起；用完后利群转发暂停）`
                : `利群流量：已用 ${fmtBytes(used)}，授权不限（总流量照常算）`
            }
            tone={ratio >= 1 ? LK.bad : ratio >= 0.8 ? LK.wait : LK.count}
          >
            {/* r4: the 限额 row says 利群 already — short label. */}
            流量 {fmtBytes(used)}
            {limit > 0 ? ` / ${limit} GB` : " · 不限"}
          </Pill>
        </span>
      )}
      {showExp && ex && (
        <span
          className="inline-flex max-w-full"
          data-leikwan-expiry={ex.by || "none"}
        >
          <Pill
            wrap
            title={
              ex.at
                ? `利群汇聚到期：账号和利群授权先到期的那个算（现在是${ex.by === "grant" ? "利群授权" : "账号"}）${g.expireAt ? `；利群授权到 ${lkDay(g.expireAt)}` : ""}`
                : "账号和利群授权都没有到期时间"
            }
            tone={ex.expired ? LK.bad : LK.count}
          >
            {ex.at
              ? `${ex.expired ? "已到期" : "到期"} ${lkDay(ex.at)}${by ? ` · ${by}` : ""}`
              : "到期 不限"}
          </Pill>
        </span>
      )}
    </>
  );
}
