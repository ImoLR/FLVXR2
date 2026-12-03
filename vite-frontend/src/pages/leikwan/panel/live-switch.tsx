import type {
  LeiKwanGrant,
  LeiKwanGrantLive,
  LeiKwanLiveOld,
} from "@/api/leikwan-line";

import { AlertTriangle } from "lucide-react";

import { HelpTip, TipLines } from "@/components/help-tip";
import { Pill } from "@/pages/landing/pill";
import { fmtBytes } from "@/pages/leikwan/panel/shared";

/**
 * Plan 376: 换主入口 without a break. The old 主入口 stays open while the
 * user's clients still open connections there, then only keeps the
 * established ones (no live page or stream is cut) and closes when none is
 * left. These pieces show where the traffic goes now, the old entries
 * winding down and clients still dialing an entry already closed for them.
 * Add-only: existing chips and notices keep their place.
 */

/** ⓘ: why the switch is not instant everywhere. */
export const LK_SWITCH_TIP_LINES = [
  "换主入口靠 DNS：入口域名约 1 分钟改指到新入口。",
  "运营商的 DNS 和客户端会缓存旧地址，一般几分钟；有的客户端要断开重连才换。这部分面板控制不了。",
  "所以旧入口不会马上关：还有新连接进来就继续开着；5 分钟没有新连接后不再接新连接，已有连接用完才关（最长各 2 小时），正在打开的网页和视频不会断。",
];

export function SwitchTip({ className }: { className?: string }) {
  return (
    <HelpTip className={className} label="换主入口">
      <TipLines lines={LK_SWITCH_TIP_LINES} />
    </HelpTip>
  );
}

const conns = (o: LeiKwanLiveOld) =>
  o.connsKnown ? `还有 ${o.conns} 个连接` : "";

/** 「流量正在走 阿里广州」 (bytes of the user's 利群 ports, last 5 min). */
export function TrafficPill({ live }: { live?: LeiKwanGrantLive | null }) {
  if (!live?.known) return null;
  if (!live.traffic.length)
    return (
      <span data-leikwan-traffic="none">
        <Pill
          title="最近 5 分钟这个用户的利群转发在各个入口都没有流量"
          tone="slate"
        >
          最近 5 分钟没有流量
        </Pill>
      </span>
    );
  const top = live.traffic[0];
  const names = live.traffic.map((t) => t.name).join(" · ");
  const title = live.traffic
    .map(
      (t) =>
        `${t.name}${t.main ? "（主入口）" : "（不是主入口）"}：最近 5 分钟 ${fmtBytes(t.bytes)}`,
    )
    .join("\n");

  return (
    <span data-leikwan-traffic={top.main ? "main" : "other"}>
      <Pill wrap title={title} tone={top.main ? "green" : "amber"}>
        流量正在走 {names}
      </Pill>
    </span>
  );
}

/** Admin chips: old entries winding down + the red ⚠ (compact).
 *  withOpen: also the old entry still open (the grant dialog; the cards
 *  show it as the grace chip). */
export function SwitchPills({
  g,
  withOpen = false,
}: {
  g: LeiKwanGrant;
  withOpen?: boolean;
}) {
  const live = g.live;
  const open = withOpen
    ? (live?.old || []).filter((o) => o.phase === "open")
    : [];
  const draining = (live?.old || []).filter((o) => o.phase === "draining");
  const attempts = live?.attempts || [];

  if (!open.length && !draining.length && !attempts.length) return null;

  return (
    <>
      {open.map((o) => (
        <span key={`o${o.nodeId}`} data-leikwan-old="open">
          <Pill
            wrap
            title={`旧入口「${o.name}」还开着：5 分钟没有新连接后不再接新连接，已有连接用完自动关闭`}
            tone="amber"
          >
            旧入口 {o.name} 保留中{o.connsKnown ? ` · ${o.conns} 个连接` : ""}
          </Pill>
        </span>
      ))}
      {draining.map((o) => (
        <span key={`d${o.nodeId}`} data-leikwan-old="draining">
          <Pill
            wrap
            title={`旧入口「${o.name}」不再接新连接，已有连接用完自动关闭（最长 2 小时）`}
            tone="amber"
          >
            旧入口 {o.name} 收尾中{o.connsKnown ? ` · ${conns(o)}` : ""}
          </Pill>
        </span>
      ))}
      {attempts.map((a) => (
        <span key={`a${a.nodeId}`} data-leikwan-attempts={a.nodeId}>
          <Pill
            wrap
            icon={<AlertTriangle size={12} />}
            title={`10 分钟内 ${a.count} 次：这个用户的客户端还在连已停用的入口「${a.name}」。请他在客户端断开重连；节点地址是 IP 的要重新选利群汇聚订阅里的节点。`}
            tone="red"
          >
            客户端还在连已停用的 {a.name}
          </Pill>
        </span>
      ))}
    </>
  );
}

/** Text after 「旧入口 X 保留中」 on the admin chip (open phase). */
export function openConnsText(g: LeiKwanGrant): string {
  const o = g.live?.old?.find((x) => x.phase === "open");

  return o?.connsKnown ? ` · ${o.conns} 个连接` : "";
}

const amberBox =
  "flex items-start gap-2 rounded-xl border border-amber-500/40 bg-amber-500/10 px-3.5 py-2.5 text-sm text-amber-800 dark:border-amber-400/40 dark:bg-amber-400/10 dark:text-amber-200";
const redBox =
  "flex items-start gap-2 rounded-xl border border-red-500/50 bg-red-500/10 px-3.5 py-2.5 text-sm text-red-800 dark:border-red-400/50 dark:bg-red-400/10 dark:text-red-200";

/**
 * Banners for the user page (and the admin's own grant): old entries
 * draining and clients dialing a closed entry. The open phase stays in
 * GraceNotice.
 */
export function SwitchNotices({
  grant: g,
  entryLock,
}: {
  grant?: LeiKwanGrant | null;
  entryLock: boolean;
}) {
  if (!g || !entryLock) return null;
  const draining = (g.live?.old || []).filter((o) => o.phase === "draining");
  const attempts = g.live?.attempts || [];

  if (!draining.length && !attempts.length) return null;

  return (
    <>
      {draining.map((o) => (
        <div
          key={`d${o.nodeId}`}
          className={amberBox}
          data-leikwan-drain-notice={o.nodeId}
          role="status"
        >
          <AlertTriangle className="mt-0.5 shrink-0" size={16} />
          <span className="min-w-0 break-words">
            旧入口 <b>{o.name}</b> 不再接新连接
            {o.connsKnown ? (
              <>
                ，还有 <b>{o.conns}</b> 个连接
              </>
            ) : (
              "，只保留已有连接"
            )}
            ，用完自动关闭；正在用的不会断。
            <SwitchTip className="-my-1 ml-0.5" />
          </span>
        </div>
      ))}
      {attempts.map((a) => (
        <div
          key={`a${a.nodeId}`}
          className={redBox}
          data-leikwan-attempt-notice={a.nodeId}
          role="alert"
        >
          <AlertTriangle className="mt-0.5 shrink-0" size={16} />
          <span className="min-w-0 break-words">
            客户端还在连已停用的入口 <b>{a.name}</b>（10 分钟内 {a.count}{" "}
            次）：请在客户端断开重连；节点地址是 IP
            的请重新选利群汇聚订阅里的节点。
            <SwitchTip className="-my-1 ml-0.5" />
          </span>
        </div>
      ))}
    </>
  );
}
