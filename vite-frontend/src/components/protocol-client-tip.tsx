// Plan 434: one ⓘ per landing protocol — which clients can use it (details
// only on tap, never as small text on the card). With `warn` (the node's
// entry gateway swallows this protocol) the sign is the amber ⚠ and the
// reason comes first.
import { HelpTip, TipLines } from "@/components/help-tip";
import { AttentionIcon } from "@/pages/landing/admin-attention";
import { cn } from "@/lib/utils";
import {
  PROTOCOL_CLIENTS_CHECKED,
  protocolClients,
} from "@/utils/protocol-clients";

export function ProtocolClientLines({
  protocol,
  warn,
}: {
  protocol: string;
  warn?: string;
}) {
  const info = protocolClients(protocol);
  const lines = [
    warn ? (
      <span className="font-medium text-amber-700 dark:text-amber-400">
        {warn}
      </span>
    ) : null,
    info ? <span className="font-medium">{info.title} 客户端支持</span> : null,
    info?.yes.length ? `能用：${info.yes.join("、")}` : null,
    info?.partial?.length
      ? `要插件 / 自定义：${info.partial.join("、")}`
      : null,
    info?.no.length ? `不能用：${info.no.join("、")}` : null,
    info?.unknown?.length ? `未确认：${info.unknown.join("、")}` : null,
    info?.note || null,
    info ? (
      <span className="text-default-500">
        按各客户端官方文档 / 源码核对（{PROTOCOL_CLIENTS_CHECKED}）
      </span>
    ) : null,
  ];

  return <TipLines lines={lines} />;
}

export function ProtocolClientTip({
  protocol,
  warn,
  className,
}: {
  protocol: string;
  warn?: string;
  className?: string;
}) {
  const info = protocolClients(protocol);

  if (!info && !warn) return null;

  return (
    <HelpTip
      className={cn("-my-1 ml-1", className)}
      icon={
        warn ? (
          <AttentionIcon className="h-3.5 w-3.5" level="warn" />
        ) : undefined
      }
      label={`${info?.title || protocol} 客户端支持`}
      panelClassName="max-w-[min(22rem,calc(100vw-2rem))]"
    >
      <ProtocolClientLines protocol={protocol} warn={warn} />
    </HelpTip>
  );
}

/** Plan 434: one ⚠ listing why the entry gateway swallows some protocols
 *  (next to a picker whose blocked options are greyed out). */
export function GatewayBlockedTip({
  reasons,
  className,
}: {
  reasons: string[];
  className?: string;
}) {
  const unique = Array.from(new Set(reasons.filter(Boolean)));

  if (!unique.length) return null;

  return (
    <HelpTip
      className={cn("-my-1 ml-1", className)}
      icon={<AttentionIcon className="h-3.5 w-3.5" level="warn" />}
      label="入口协议限制"
      panelClassName="max-w-[min(22rem,calc(100vw-2rem))]"
    >
      <TipLines lines={unique} />
    </HelpTip>
  );
}
