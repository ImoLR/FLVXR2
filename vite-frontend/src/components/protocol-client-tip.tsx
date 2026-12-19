// Plan 434 / 437: one ⓘ per landing protocol — which clients can use it
// (details only on tap, never as small text on the card).
import { HelpTip, TipLines } from "@/components/help-tip";
import { cn } from "@/lib/utils";
import { AttentionIcon } from "@/pages/landing/admin-attention";
import { entryGateOf } from "@/utils/entry-gate";
import {
  PROTOCOL_CLIENTS_CHECKED,
  protocolClients,
} from "@/utils/protocol-clients";

export function ProtocolClientLines({ protocol }: { protocol: string }) {
  const info = protocolClients(protocol);

  if (!info) return null;
  const lines = [
    <span key="t" className="font-medium">
      {info.title} 客户端支持
    </span>,
    info.yes.length ? `能用：${info.yes.join("、")}` : null,
    info.partial?.length ? `要插件 / 自定义：${info.partial.join("、")}` : null,
    info.no.length ? `不能用：${info.no.join("、")}` : null,
    info.unknown?.length ? `未确认：${info.unknown.join("、")}` : null,
    info.note || null,
    <span key="s" className="text-default-500">
      按各客户端官方文档 / 源码核对（{PROTOCOL_CLIENTS_CHECKED}）
    </span>,
  ];

  return <TipLines lines={lines} />;
}

export function ProtocolClientTip({
  protocol,
  className,
}: {
  protocol: string;
  className?: string;
}) {
  const info = protocolClients(protocol);

  if (!info) return null;

  return (
    <HelpTip
      className={cn("-my-1 ml-1", className)}
      label={`${info.title} 客户端支持`}
      panelClassName="max-w-[min(22rem,calc(100vw-2rem))]"
    >
      <ProtocolClientLines protocol={protocol} />
    </HelpTip>
  );
}

/** Plan 437: the one ⚠ next to a machine name whose vendor entry gateway
 *  only lets some protocols through (Nobrand IPLC). */
export function EntryGateTip({
  gate,
  className,
}: {
  gate?: string | null;
  className?: string;
}) {
  const preset = entryGateOf(gate);

  if (!preset) return null;

  return (
    <HelpTip
      className={cn("-my-1 ml-1", className)}
      icon={<AttentionIcon className="h-4 w-4" level="warn" />}
      label={preset.name}
      panelClassName="max-w-[min(24rem,calc(100vw-2rem))]"
    >
      <TipLines
        lines={[
          <span key="t" className="font-medium">
            {preset.name}
          </span>,
          ...preset.lines,
        ]}
      />
    </HelpTip>
  );
}
