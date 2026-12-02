import type {
  LeiKwanLineEndIn,
  LeiKwanRule,
  LeiKwanRuleLatency,
} from "@/api/leikwan-line";
import type { PhoneRuleView } from "@/pages/leikwan/panel/phone-entry";
import type { PhoneForward } from "@/utils/app-bridge";

import { HelpTip } from "@/components/help-tip";
import { MsTag } from "@/components/latency-tag";
import { Pill } from "@/pages/landing/pill";
import { LkField } from "@/pages/leikwan/panel/layout-parts";
import { latencyText, latencyTone } from "@/utils/latency-tone";

// Plan 310 r3 (user 11-26): the rule row tag is 「到落地」 = 全程 (入口机 →
// 利群专线出口, the LeiKwan client's UDP probe, from the entry's report) + 专线
// 出口 → 落地. Plan 359 (user 12-02): 出口 → 落地 = the landing's TCP rtt of
// the 利群 connections − 端内 (≥ 0, each minute; no exit ping). No landing value
// (手动落地 / 外部节点 / landing offline / no exit known) or no UDP 全程 → NO
// tag (「没有落地的就不用显示」). The forward number lives only in the admin
// hover text. 手机本地 rows (App): 本机 → 落地 = the phone client's own 全程
// (from the App's state, when the App reports it — no handshake) + the same
// 出口 → 落地. The 专线 header shows 「端内」 (全程 − 入口段, amber like 诊断).

/** 「12 秒前」 / 「5 分钟前」 / 「3 小时前」 / 「2 天前」 (floored). */
const ageText = (s: number) => {
  const v = Math.max(0, Math.floor(s));

  if (v < 60) return `${v} 秒前`;
  if (v < 3600) return `${Math.floor(v / 60)} 分钟前`;
  if (v < 86400) return `${Math.floor(v / 3600)} 小时前`;

  return `${Math.floor(v / 86400)} 天前`;
};

/** 「0.4」 / 「4.7」 under 10 ms (one decimal), 「19」 above (like 诊断). */
const fineMs = (v: number) =>
  v < 9.95 ? String(Math.round(v * 10) / 10) : String(Math.round(v));

/** One decimal at any size (the two parts of 出口 → 落地 are often close:
 * 112.3 − 112.1, not 112 − 112 = 0.2). */
const ms1 = (v: number) => String(Math.round(v * 10) / 10);

/** Plan 359: 「落地机上利群连接 116.7 ms − 端内 112.1 ms」 (C − 端内); the
 * 端内 is this forward's own reading, or the 专线's when it has none. */
const landSrc = (l: LeiKwanRuleLatency) =>
  l.connMs !== undefined && l.endInMs !== undefined
    ? `落地机上利群连接 ${ms1(l.connMs)} ms − ${l.endInSrc === "line" ? "专线端内" : "端内"} ${ms1(l.endInMs)} ms，每分钟`
    : "每分钟";

/** The phone's own 全程 from the App state (an App that reports it). */
const phoneTotal = (f?: PhoneForward | null) => {
  const t = f?.total;

  if (!t || t.source !== "udp" || !(t.rttMs > 0) || t.rttMs > 2000) return null;

  return t;
};

/** The `phone` prop of a row: undefined = server row; 手机本地 → its ready
 * forward (false = not ready / not on the phone → no tag). */
export const phoneArg = (pv: PhoneRuleView | null) =>
  pv ? (pv.status ? false : (pv.forward ?? false)) : undefined;

/** What a row shows: server rows r.latency, 手机本地 rows phone + landing. */
function rowValue(r: LeiKwanRule, phone?: PhoneForward | null | false) {
  if (phone === undefined) {
    const l = r.latency;

    return l ? { l, local: false } : null;
  }
  const t = phoneTotal(phone || null);
  const land = r.landLatency;

  if (!t || !land) return null;
  const l: LeiKwanRuleLatency = {
    ms: Math.round((t.rttMs + land.ms) * 10) / 10,
    src: "udp",
    ageS: t.ageS,
    totalMs: t.rttMs,
    landMs: land.ms,
    landAgeS: land.ageS,
    connMs: land.connMs,
    endInMs: land.endInMs,
    endInSrc: land.endInSrc,
  };

  return { l, local: true };
}

/** The hover text of a row's tag (the forward number lives only here). */
export function ruleLatencyTitle(
  r: LeiKwanRule,
  l: LeiKwanRuleLatency,
  local = false,
): string {
  const from = local
    ? "本机"
    : r.entry?.nodeName
      ? `入口机 ${r.entry.nodeName}`
      : "入口机";
  const head = `${local ? "本机 → 落地" : "到落地"} ${latencyText(l.ms)}`;
  const parts = `${from} → 利群专线出口 ${fineMs(l.totalMs)} ms（UDP，${local ? "手机上的利群客户端" : "利群客户端"}选线时测的 · ${ageText(l.ageS)}）+ 出口 → 落地 ${fineMs(l.landMs)} ms（${landSrc(l)}）`;
  const tail = [
    r.forwardId ? `利群 #${r.forwardId}` : "",
    r.source === "import" ? "导入时登记的利群转发" : "",
  ].filter(Boolean);

  return [`${head} = ${parts}`, ...tail].join(" · ");
}

/**
 * 「24 ms」 — nothing when there is no landing value. phone: the 手机本地 forward (false = 手机本地
 * without this forward) → 本机 → 落地; undefined = a server row.
 */
export function RuleLatencyTag({
  rule: r,
  phone,
}: {
  rule: LeiKwanRule;
  phone?: PhoneForward | null | false;
}) {
  const v = rowValue(r, phone);

  if (!v) return null;
  const { l, local } = v;
  const tone = latencyTone(l.ms);

  return (
    <span
      className="inline-flex shrink-0"
      data-leikwan-latency={tone}
      data-leikwan-latency-local={local ? "" : undefined}
      title={ruleLatencyTitle(r, l, local)}
    >
      <MsTag size="chip" text={latencyText(l.ms)} tone={tone} />
    </span>
  );
}

/** H5 open card: the tag + its parts (touch screens have no hover text);
 * nothing when there is no value. */
export function RuleLatencyField({
  rule: r,
  phone,
}: {
  rule: LeiKwanRule;
  phone?: PhoneForward | null | false;
}) {
  const v = rowValue(r, phone);

  if (!v) return null;
  const { l, local } = v;

  return (
    <LkField label="到落地">
      <RuleLatencyTag phone={phone} rule={r} />
      {/* Plan 346: the breakdown behind a ⓘ (the tag keeps the number). */}
      <HelpTip label="到落地">
        {`${local ? "本机" : "入口机"} → 利群专线出口 ${fineMs(l.totalMs)} ms（UDP · ${ageText(l.ageS)}）+ 出口 → 落地 ${fineMs(l.landMs)} ms（${landSrc(l)}）`}
      </HelpTip>
    </LkField>
  );
}

/** 「端内 X ms」 (plan 315 r4: in the opened 专线, lined up with the 到落地
 * tags; plan 350: coloured by the latency scale like them) — nothing
 * without a reading. */
export function LineEndInTag({
  endIn: e,
}: {
  endIn?: LeiKwanLineEndIn | null;
}) {
  if (!e) return null;
  const title = [
    `端内 ${fineMs(e.ms)} ms = 全程 ${fineMs(e.totalMs)} ms − 入口段 ${fineMs(e.segMs)} ms（利群专线入口 → 专线出口）`,
    `入口机 ${e.nodeName}`,
    e.ruleName
      ? `${e.ruleName}${e.forwardId ? `（利群 #${e.forwardId}）` : ""}`
      : "",
    e.ingress ? `入口 ${e.ingress}` : "",
    `全程 ${ageText(e.ageS)}测的（UDP）`,
    "入口段 = 入口机到这个入口已有连接的内核延迟，每分钟读",
    e.readings > 1 ? `这条专线现在有 ${e.readings} 个读数，显示其中一个` : "",
  ].filter(Boolean);

  return (
    <span
      className="inline-flex shrink-0"
      data-leikwan-line-endin=""
      title={title.join(" · ")}
    >
      {/* Plan 350: the latency scale (was always amber). */}
      <Pill tone={latencyTone(e.ms)}>端内 {fineMs(e.ms)} ms</Pill>
    </span>
  );
}
