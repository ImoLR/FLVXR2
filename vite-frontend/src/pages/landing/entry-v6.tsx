import { LandingNode } from "@/api/landing";
import { AttentionIcon } from "@/pages/landing/admin-attention";
import { Pill } from "@/pages/landing/pill";

/**
 * Plan 405: the 「IPv6 入口」 tag of a node created with 入口 IPv6 (nothing
 * for IPv4 nodes). Admins see it red with ⚠ while the server's node has no
 * IPv6 any more (its 直连 uses IPv4 meanwhile).
 */
export function EntryV6Pill({ node }: { node: LandingNode }) {
  if (node.entryFamily !== "v6") return null;
  const lost = Boolean(node.ipv6EntryLost);

  return (
    <span className="shrink-0" data-landing-entry-v6={lost ? "lost" : "ok"}>
      <Pill
        icon={
          lost ? <AttentionIcon className="h-3 w-3" level="error" /> : undefined
        }
        title={
          lost
            ? "IPv6 入口已失效：服务器节点没有 IPv6 地址了，直连暂用 IPv4"
            : "入口 IPv6：直连链接和订阅用服务器的 IPv6 地址"
        }
        tone={lost ? "red" : "slate"}
      >
        {lost ? "IPv6 已失效" : "IPv6 入口"}
      </Pill>
    </span>
  );
}
