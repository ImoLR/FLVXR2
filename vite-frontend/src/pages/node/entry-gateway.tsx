// Plan 434 (owner 12-18): 「入口协议限制」 and 「入口运营商标签」 in the node
// dialog, and the card chip with the admin ⚠ for existing objects the gateway
// would swallow (never changed by the panel). Explanations only behind ⓘ.
import type { EntryGatewayIssue } from "@/api/landing";

import { HelpTip, TipLines } from "@/components/help-tip";
import { AttentionIcon } from "@/pages/landing/admin-attention";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";
import { Switch } from "@/shadcn-bridge/heroui/switch";

export const ENTRY_GATEWAY_LANDING = [
  ["ss2022", "SS2022"],
  ["vless_reality_vision", "VLESS Reality"],
  ["vless_enc", "VLESS Encryption"],
  ["anytls", "AnyTLS"],
  ["snell", "Snell"],
  ["mieru", "Mieru"],
] as const;
export const ENTRY_GATEWAY_TRANSPORT = [
  ["tcp", "TCP"],
  ["mtcp", "MTCP"],
  ["tls", "TLS"],
  ["mtls", "MTLS"],
  ["wss", "WSS"],
  ["mwss", "MWSS"],
] as const;
/** 「Nobrand 网关：仅 Snell / Mieru / TCP」 (plan 431 measurements). */
export const ENTRY_GATEWAY_PRESET_NOBRAND = ["snell", "mieru", "tcp"];

const ORDER = [...ENTRY_GATEWAY_LANDING, ...ENTRY_GATEWAY_TRANSPORT].map(
  ([key]) => key as string,
);
const LABEL: Record<string, string> = Object.fromEntries([
  ...ENTRY_GATEWAY_LANDING,
  ...ENTRY_GATEWAY_TRANSPORT,
]);

export const sortGatewayItems = (items: string[]) =>
  ORDER.filter((key) => items.includes(key));

const sameSet = (a: string[], b: string[]) =>
  a.length === b.length && a.every((item) => b.includes(item));

export const isNobrandPreset = (items: string[]) =>
  sameSet(items, ENTRY_GATEWAY_PRESET_NOBRAND);

/** Short summary for the card chip title: 「只放行 Snell / Mieru / TCP」. */
export const gatewaySummary = (items: string[]) =>
  items.length
    ? `只放行 ${sortGatewayItems(items)
        .map((key) => LABEL[key] || key)
        .join(" / ")}`
    : "";

export function EntryGatewayField({
  value,
  onChange,
}: {
  value: string[];
  onChange: (items: string[]) => void;
}) {
  const on = value.length > 0;
  const preset = on && isNobrandPreset(value) ? "nobrand" : "custom";
  const toggle = (key: string, checked: boolean) => {
    const next = checked
      ? [...value, key]
      : value.filter((item) => item !== key);

    // At least one item stays ticked while the limit is on.
    if (next.length) onChange(sortGatewayItems(next));
  };

  return (
    <div className="space-y-2" data-testid="node-entry-gateway">
      <div className="flex items-center gap-2 text-sm">
        <Switch
          aria-label="入口协议限制"
          data-testid="node-entry-gateway-switch"
          isSelected={on}
          onValueChange={(checked) =>
            onChange(checked ? [...ENTRY_GATEWAY_PRESET_NOBRAND] : [])
          }
        />
        <span>入口协议限制</span>
        <HelpTip label="入口协议限制">
          <TipLines
            lines={[
              "这台的入口前面有厂商网关，会按连接的第一个包拦协议（如 Nobrand IPLC：TLS、SS、QUIC、全加密首包都会被吞，只有 Snell、Mieru、隧道「TCP」能过）。",
              "打开后：这台的落地只能建放行的协议；从这台进的转发只能选放行协议的落地；别的节点往这台建隧道只能选放行的隧道协议。",
              "已经建好的落地 / 隧道 / 转发不会被改动，不合规的会在这台节点卡片上显示 ⚠。",
            ]}
          />
        </HelpTip>
      </div>
      {on && (
        <div className="space-y-2 rounded-lg border border-divider p-2.5">
          <Select
            aria-label="入口协议限制方案"
            data-testid="node-entry-gateway-preset"
            selectedKeys={[preset]}
            size="sm"
            variant="bordered"
            onSelectionChange={(keys) => {
              const key = String(Array.from(keys)[0] || "");

              if (key === "nobrand")
                onChange([...ENTRY_GATEWAY_PRESET_NOBRAND]);
            }}
          >
            <SelectItem key="nobrand">
              Nobrand 网关：仅 Snell / Mieru / TCP
            </SelectItem>
            <SelectItem key="custom">自定义</SelectItem>
          </Select>
          {[
            ["落地协议", ENTRY_GATEWAY_LANDING],
            ["隧道协议（进这台的一跳）", ENTRY_GATEWAY_TRANSPORT],
          ].map(([title, items]) => (
            <div key={title as string} className="space-y-1">
              <p className="text-xs font-medium text-default-600">
                {title as string}
              </p>
              <div className="flex flex-wrap gap-x-4 gap-y-1">
                {(
                  items as
                    | typeof ENTRY_GATEWAY_LANDING
                    | typeof ENTRY_GATEWAY_TRANSPORT
                ).map(([key, label]) => (
                  <Checkbox
                    key={key}
                    isSelected={value.includes(key)}
                    size="sm"
                    onValueChange={(checked) => toggle(key, checked)}
                  >
                    {label}
                  </Checkbox>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

const CARRIERS = [
  ["none", "不标"],
  ["cm", "移动"],
  ["ct", "电信"],
  ["cu", "联通"],
] as const;

/** IP literals only: a DDNS name keeps its record's 运营商标签 (plan 321). */
const isIPLiteral = (address: string) =>
  /^\d{1,3}(\.\d{1,3}){3}$/.test(address) ||
  (address.includes(":") && /^[\[\]0-9a-fA-F:.]+$/.test(address));

export const carrierAddressKey = (address: string) =>
  address
    .trim()
    .replace(/^\[|\]$/g, "")
    .toLowerCase();

export function EntryCarrierField({
  addresses,
  value,
  onChange,
}: {
  addresses: string[];
  value: Record<string, string>;
  onChange: (value: Record<string, string>) => void;
}) {
  const list = Array.from(
    new Set(
      addresses
        .map(carrierAddressKey)
        .filter((address) => address && isIPLiteral(address)),
    ),
  );
  const tagged = list.some((address) => value[address]);

  // One address and no tag: nothing to tell apart.
  if (list.length < 2 && !tagged) return null;

  return (
    <div className="space-y-1.5" data-testid="node-entry-carriers">
      <div className="flex items-center gap-1 text-sm">
        <span>入口运营商标签</span>
        <HelpTip label="入口运营商标签">
          {
            "同一台节点有几个入口（如移动、电信各一个 IP）时，给每个地址标上运营商：转发入口、隧道入口、落地直连链接、订阅里都会带上「移动 / 电信」，直连会每个入口各给一条。只影响显示和直连链接，不改任何地址。"
          }
        </HelpTip>
      </div>
      <div className="space-y-1.5 rounded-lg border border-divider p-2.5">
        {list.map((address) => (
          <div key={address} className="flex items-center gap-2">
            <span className="min-w-0 flex-1 break-all font-mono text-sm">
              {address}
            </span>
            <div className="w-28 shrink-0">
              <Select
                aria-label={`${address} 运营商`}
                data-testid="node-entry-carrier"
                selectedKeys={[value[address] || "none"]}
                size="sm"
                variant="bordered"
                onSelectionChange={(keys) => {
                  const code = String(Array.from(keys)[0] || "");
                  const next = { ...value };

                  if (code && code !== "none") next[address] = code;
                  else delete next[address];
                  onChange(next);
                }}
              >
                {CARRIERS.map(([code, label]) => (
                  <SelectItem key={code}>{label}</SelectItem>
                ))}
              </Select>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

/** Payload: only tags of the node's current IP addresses. */
export const carrierPayload = (
  value: Record<string, string>,
  addresses: string[],
) => {
  const own = new Set(addresses.map(carrierAddressKey));

  return Object.fromEntries(
    Object.entries(value).filter(([address, code]) => code && own.has(address)),
  );
};

export function EntryGatewayChip({
  items,
  issues,
}: {
  items?: string[] | null;
  issues?: EntryGatewayIssue[];
}) {
  if (!items?.length) return null;

  return (
    <span className="inline-flex shrink-0 items-center">
      <Chip
        className="shrink-0"
        color="default"
        data-testid="entry-gateway-tag"
        size="sm"
        title={`入口协议限制：${gatewaySummary(items)}`}
        variant="flat"
      >
        {isNobrandPreset(items) ? "仅 Snell / Mieru / TCP" : "入口协议限制"}
      </Chip>
      {issues && issues.length > 0 && (
        <HelpTip
          className="ml-0.5"
          icon={<AttentionIcon className="h-3.5 w-3.5" level="warn" />}
          label="入口协议限制：需要处理"
          panelClassName="max-w-[min(22rem,calc(100vw-2rem))]"
        >
          <TipLines
            lines={[
              <span key="t" className="font-medium">
                {issues.length} 处会被入口网关拦截（面板没有改动它们）
              </span>,
              ...issues.map((issue) => issue.text),
            ]}
          />
        </HelpTip>
      )}
    </span>
  );
}
