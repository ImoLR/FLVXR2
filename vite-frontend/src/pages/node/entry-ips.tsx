// Plan 437: a node's entry IPs with their 运营商 tag (电信 / 移动 / 联通 /
// 未识别, decided by the panel from offline carrier lists) — the 附加 IP found
// on the machine's NIC are added by the panel and marked 自动; a NAT box
// (no public IPv4 on its NIC) gets a hint to type the vendor's entry IPs.
// Data stays visible; explanations sit in one ⓘ.
import { CarrierTag } from "@/components/entry-label";
import { HelpTip, TipLines } from "@/components/help-tip";
import { canonicalIp, carrierName, parseExtraIPs } from "@/utils/node-ips";

export interface NodeEntryIpSource {
  serverIp?: string;
  serverIpV4?: string;
  serverIpV6?: string;
  extraIPs?: string;
  ipCarriers?: Record<string, string>;
  extraIPsAuto?: string[];
  entryNat?: boolean;
  nicIps?: { v4?: string[]; v6?: string[] } | null;
}

export const NAT_HINT = "NAT 机器：入口 IP 请按商家后台手动填写到附加 IP";

/** ct / cm / cu / "" for a literal IP the panel looked up; undefined for a
 * domain or a node without data. */
export function carrierOfIp(
  node: NodeEntryIpSource | null | undefined,
  value?: string,
): string | undefined {
  const key = canonicalIp(value || "");

  if (!key || !node?.ipCarriers || !(key in node.ipCarriers)) return undefined;

  return node.ipCarriers[key] || "";
}

/** The small tag in front of an IP value (nothing for domains). */
export function NodeIpCarrierTag({
  node,
  value,
  className,
}: {
  node: NodeEntryIpSource;
  value?: string;
  className?: string;
}) {
  const code = carrierOfIp(node, value);

  if (code === undefined) return null;

  return <CarrierTag className={className} code={code} />;
}

const shortIp = (ip: string) => {
  const parts = ip.split(".");

  if (parts.length === 4 && canonicalIp(ip))
    return `${parts[0]}.${parts[1]}.*.*`;
  if (ip.includes(":")) return ip.split(":").slice(0, 3).join(":") + "::";

  return ip.length > 15 ? ip.slice(0, 15) + "..." : ip;
};

const extraLines = (node: NodeEntryIpSource) => {
  const auto = new Set(node.extraIPsAuto || []);

  return parseExtraIPs(node.extraIPs).map((ip) => {
    const code = carrierOfIp(node, ip);

    return `${code === undefined ? "域名" : carrierName(code)}  ${ip}  ${auto.has(ip) ? "自动（网卡上找到）" : "手动"}`;
  });
};

/** Card row 「附加 IP」: first extra (tag + short form) and +N; the full list
 * in the ⓘ. NAT boxes without extras show the hint there. */
export function NodeExtraIpsRow({ node }: { node: NodeEntryIpSource }) {
  const extras = parseExtraIPs(node.extraIPs);

  if (extras.length === 0 && !node.entryNat) return null;
  const lines = [
    ...extraLines(node),
    node.entryNat ? NAT_HINT : null,
    extras.length
      ? "附加 IP 只在建隧道时「选择入口 IP」可勾选；网卡上找到的公网 IP 由面板自动加入、消失后自动移除，手动填写的不会被改动。"
      : null,
  ];

  return (
    <div
      data-node-extra-ips
      className="flex justify-between items-center min-w-0"
    >
      <span className="text-default-500 text-xs flex-shrink-0 mr-2 inline-flex items-center">
        附加 IP
        <HelpTip
          className="-my-1 ml-0.5"
          label="附加 IP"
          panelClassName="max-w-[min(24rem,calc(100vw-2rem))]"
        >
          <TipLines lines={lines} />
        </HelpTip>
      </span>
      {extras.length ? (
        <span
          className="font-medium text-sm truncate shrink min-w-0 ml-auto inline-flex items-center gap-1"
          title={extras.join("\n")}
        >
          <NodeIpCarrierTag node={node} value={extras[0]} />
          <span className="truncate">{shortIp(extras[0])}</span>
          {extras.length > 1 && (
            <span className="text-xs text-default-500">
              +{extras.length - 1}
            </span>
          )}
        </span>
      ) : (
        <span className="text-xs text-default-400 ml-auto">
          NAT · 需手动填写
        </span>
      )}
    </div>
  );
}

/** Node dialog: every entry IP of the saved node with its tag, 主 / 附加,
 * 自动 / 手动; the auto ones cannot be edited here (the textarea holds the
 * manual list). */
export function NodeEntryIpsBlock({
  node,
}: {
  node?: NodeEntryIpSource | null;
}) {
  if (!node) return null;
  const auto = new Set(node.extraIPsAuto || []);
  const rows: { ip: string; role: string }[] = [];
  const seen = new Set<string>();
  const push = (ip: string | undefined, role: string) => {
    const v = (ip || "").trim();
    const key = canonicalIp(v) || v.toLowerCase();

    if (!v || seen.has(key)) return;
    seen.add(key);
    rows.push({ ip: v, role });
  };

  push(node.serverIpV4, "主 IPv4");
  push(node.serverIpV6, "主 IPv6");
  push(node.serverIp, "主地址");
  for (const ip of parseExtraIPs(node.extraIPs)) {
    push(ip, auto.has(ip) ? "附加 · 自动" : "附加 · 手动");
  }
  if (rows.length === 0 && !node.entryNat) return null;

  return (
    <div
      data-node-entry-ips
      className="rounded-lg border border-default-200 px-3 py-2 space-y-1.5"
    >
      <div className="text-xs font-medium text-default-600 inline-flex items-center">
        入口 IP
        <HelpTip
          className="-my-1 ml-1"
          label="入口 IP"
          panelClassName="max-w-[min(24rem,calc(100vw-2rem))]"
        >
          <TipLines
            lines={[
              "运营商由面板按 IP 归属自动判断（电信 / 移动 / 联通，其他为「未识别」），不用填写。",
              "机器网卡上的其他公网 IP 由面板自动加入附加 IP（标「自动」），IP 消失约 10 分钟后自动移除；上面输入框里只放手动填写的附加 IP，面板不会改动。",
              "附加 IP 只在建隧道时「选择入口 IP」里可勾选，不会自动用到已有隧道和转发。",
            ]}
          />
        </HelpTip>
      </div>
      {rows.map(({ ip, role }) => (
        <div key={ip} className="flex items-center gap-2 min-w-0 text-xs">
          {carrierOfIp(node, ip) !== undefined ? (
            <NodeIpCarrierTag node={node} value={ip} />
          ) : (
            <span className="text-[10px] text-default-400">域名</span>
          )}
          <span className="font-mono truncate min-w-0">{ip}</span>
          <span className="ml-auto shrink-0 text-default-500">{role}</span>
        </div>
      ))}
      {node.entryNat && (
        <p data-node-nat-hint className="text-xs text-warning">
          {NAT_HINT}
        </p>
      )}
    </div>
  );
}
