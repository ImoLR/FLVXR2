import { useState } from "react";
import toast from "react-hot-toast";

import {
  syncNodeDDNS,
  type DDNSRecordPayload,
  type DDNSRecordType,
  type DDNSCarrier,
  type DDNSSource,
  type DDNSStatus,
  type DNSProviderView,
  type NodeDDNSPayload,
  type NodeDDNSView,
} from "@/api/ddns";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import { Input } from "@/shadcn-bridge/heroui/input";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";
import { Switch } from "@/shadcn-bridge/heroui/switch";

// Node form section 「DDNS」 (plan 142), placed under 附加 IP like the
// miaomiaowuX server form. Add-only: existing fields keep their layout.

export const MAX_DDNS_RECORDS = 8;

export const emptyDDNS = (): NodeDDNSPayload => ({
  enabled: false,
  providerId: 0,
  records: [],
  userSubdomain: false,
});

export const ddnsFromView = (view?: NodeDDNSView | null): NodeDDNSPayload =>
  view
    ? {
        enabled: view.enabled,
        providerId: view.providerId,
        records: view.records.map((r) => ({
          domain: r.domain,
          type: r.type,
          role: r.role,
          source: r.source,
          prefix: r.prefix || "",
          takeover: r.takeover,
          carrier: r.carrier || "",
        })),
        userSubdomain: Boolean(view.userSubdomain?.toggle),
        keepAddress: Boolean(view.keepAddress),
      }
    : emptyDDNS();

/** Plan 321: the 运营商标签 choices (auto = from the address source). */
const CARRIER_TEXT: Record<string, string> = {
  ct: "电信",
  cu: "联通",
  cm: "移动",
};
const carrierAutoText = (source: string) =>
  CARRIER_TEXT[source] ? `自动（${CARRIER_TEXT[source]}）` : "自动（不显示）";

/** Plan 305: how a DDNS record is named next to user names (like the panel). */
export const userSubRecordLabel = (source: string, role: string): string =>
  ({ ct: "电信", cu: "联通", cm: "移动" })[source] ||
  (role === "main" ? "主地址" : "附加地址");

/** Plan 303: the domain user names point at (AAAA 主地址 first, like the panel). */
export const userSubMainDomain = (ddns: NodeDDNSPayload): string =>
  ddnsMainDomain(ddns, "AAAA") || ddnsMainDomain(ddns, "A");

/**
 * Plan 307: the domain that owns (replaces) a node address field — none with
 * 「保持节点地址」, where the admin keeps typing the address himself.
 */
export const ddnsOwnedDomain = (
  ddns: NodeDDNSPayload,
  type: DDNSRecordType,
): string => (ddns.keepAddress ? "" : ddnsMainDomain(ddns, type));

/** Domain of the 主地址 record of a family while DDNS is on. */
export const ddnsMainDomain = (
  ddns: NodeDDNSPayload,
  type: DDNSRecordType,
): string =>
  ddns.enabled
    ? ddns.records
        .find((r) => r.role === "main" && r.type === type)
        ?.domain.trim() || ""
    : "";

export const SOURCE_LABELS: Record<DDNSSource, string> = {
  auto: "自动（首个公网 IPv6）",
  ct: "电信 240e",
  cu: "联通 2408",
  cm: "移动 2409",
  prefix: "自定义前缀",
  panel: "面板看到的出口 IPv4",
  iface: "网卡公网 IPv4",
  static: "固定 IP（手动填写）",
  reported: "节点上报的出口 IPv4",
};

const V6_SOURCES: DDNSSource[] = ["auto", "ct", "cu", "cm", "prefix", "static"];
const V4_SOURCES: DDNSSource[] = ["panel", "iface", "reported", "static"];

export const STATUS_META: Record<
  DDNSStatus,
  { label: string; color: "success" | "warning" | "danger" }
> = {
  synced: { label: "已同步", color: "success" },
  pending: { label: "待同步", color: "warning" },
  failed: { label: "失败", color: "danger" },
  noaddr: { label: "没有地址", color: "danger" },
  upgrade: { label: "需升级节点", color: "warning" },
};

const fmtTime = (ms: number) =>
  ms ? new Date(ms).toLocaleString("zh-CN", { hour12: false }) : "—";

/** Inline validation mirroring the backend. */
export const validateDDNS = (ddns: NodeDDNSPayload): string => {
  if (!ddns.enabled) return "";
  if (!ddns.providerId) return "请选择 DDNS 服务商";
  if (ddns.records.length === 0) return "开启 DDNS 时至少要有一条记录";
  const seen = new Set<string>();
  const mains = new Set<string>();

  for (const r of ddns.records) {
    const domain = r.domain.trim().toLowerCase().replace(/\.$/, "");

    if (
      !/^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]*$/.test(domain)
    ) {
      return `域名「${r.domain || "（空）"}」无效`;
    }
    if (seen.has(domain + r.type)) return `记录 ${domain}（${r.type}）重复`;
    seen.add(domain + r.type);
    if (r.role === "main") {
      if (mains.has(r.type)) return `${r.type} 记录只能有一条「主地址」`;
      mains.add(r.type);
    }
    if (r.source === "prefix" && !r.prefix.trim())
      return `${domain}：请填写自定义前缀`;
    if (r.source === "static") {
      const ip = r.prefix.trim().replace(/^\[|\]$/g, "");
      const v4 = /^(\d{1,3})(\.\d{1,3}){3}$/.test(ip);
      const v6 = ip.includes(":") && /^[0-9a-fA-F:.]+$/.test(ip);

      if (!ip) return `${domain}：请填写固定 IP`;
      if (r.type === "A" ? !v4 : !v6)
        return `${domain}：固定 IP 必须是${r.type === "A" ? " IPv4" : " IPv6"} 地址`;
    }
  }

  return "";
};

interface Props {
  value: NodeDDNSPayload;
  onChange: (next: NodeDDNSPayload) => void;
  providers: DNSProviderView[];
  view?: NodeDDNSView | null; // edit mode: saved state + live status
  nodeId?: number | null;
  error?: string;
  onSynced?: (view: NodeDDNSView) => void;
  // Plan 381: 「国内入口：不用域名」 (the switch lives in this section).
  noDomain?: boolean;
  onNoDomainChange?: (next: boolean) => void;
}

export function NodeDDNSSection({
  value,
  onChange,
  providers,
  view,
  nodeId,
  error,
  onSynced,
  noDomain = false,
  onNoDomainChange,
}: Props) {
  const [syncing, setSyncing] = useState(false);
  const saved = new Map(
    (view?.records || []).map((r) => [r.domain + "|" + r.type, r]),
  );
  const setRecord = (i: number, patch: Partial<DDNSRecordPayload>) =>
    onChange({
      ...value,
      records: value.records.map((r, j) => (j === i ? { ...r, ...patch } : r)),
    });
  const addRecord = () => {
    const hasMainV6 = value.records.some(
      (r) => r.role === "main" && r.type === "AAAA",
    );

    onChange({
      ...value,
      records: [
        ...value.records,
        {
          domain: "",
          type: "AAAA",
          role: hasMainV6 ? "extra" : "main",
          source: "auto",
          prefix: "",
          takeover: false,
        },
      ],
    });
  };
  const runSync = async () => {
    if (!nodeId) return;
    setSyncing(true);
    try {
      const res = await syncNodeDDNS(nodeId);

      if (res.code === 0 && res.data) {
        onSynced?.(res.data);
        const failed = res.data.records.filter(
          (r) => r.status === "failed" || r.status === "noaddr",
        );

        if (failed.length)
          toast.error(`同步失败：${failed[0].domain} ${failed[0].lastError}`);
        else toast.success("已同步");
      } else toast.error(res.msg || "同步失败");
    } catch {
      toast.error("网络错误，请重试");
    } finally {
      setSyncing(false);
    }
  };

  const agentLine = (() => {
    if (!view) return "";
    if (!view.online) return "节点离线：上线后会按网卡地址同步。";
    if (!view.addrReport) {
      return "当前节点版本不上报网卡地址：AAAA 和「网卡公网 IPv4」需要升级节点后生效；「面板看到的出口 IPv4」可直接用。";
    }
    const v6 = view.agentAddrs?.v6 || [];
    const v4 = view.agentAddrs?.v4 || [];

    if (!view.agentAddrs) return "等待节点上报网卡地址…";

    return `节点上报的网卡地址：${[...v6, ...v4].join("、") || "没有公网地址"}${view.panelIp ? `；面板看到的出口：${view.panelIp}` : ""}`;
  })();

  // Plan 381: which address source each node address keeps following
  // without DNS (the stored record rows, DDNS off).
  const followText = (view?.records || [])
    .filter((r) => r.source !== "static")
    .map(
      (r) =>
        `${r.role === "main" ? "主地址" : "附加地址"} ${SOURCE_LABELS[r.source as DDNSSource] || r.source}`,
    )
    .join("、");

  return (
    <div
      className="space-y-3 rounded-xl border border-divider p-3"
      data-testid="ddns-section"
    >
      {onNoDomainChange ? (
        <div className="flex items-start gap-3" data-testid="no-domain-switch">
          <Switch
            aria-label="国内入口：不用域名"
            isSelected={noDomain}
            onValueChange={onNoDomainChange}
          />
          <div className="min-w-0">
            <span className="text-sm font-medium">国内入口：不用域名</span>
            {noDomain ? (
              <span className="ml-2 rounded-full bg-default-100 px-2 py-0.5 text-[11px] text-default-600">
                不用域名
              </span>
            ) : null}
            <p className="text-xs text-default-500">
              中国大陆的机器打开：国内云厂商会因为未备案的域名指向本机 IP
              冻结账号。打开后面板不为它建任何域名（DDNS、用户专属域名、利群入口域名），已有的记录会删除，订阅和链接里都用
              IP。
              {noDomain && followText
                ? ` IP 变化时面板直接更新节点地址（${followText}）。`
                : ""}
            </p>
          </div>
        </div>
      ) : null}
      <div className="flex items-start gap-3">
        <Switch
          aria-label="DDNS"
          isDisabled={noDomain && !value.enabled}
          isSelected={value.enabled}
          onValueChange={(enabled) =>
            onChange({
              ...value,
              enabled,
              providerId:
                value.providerId ||
                (providers.length === 1 ? providers[0].id : 0),
              records:
                enabled && value.records.length === 0
                  ? [
                      {
                        domain: "",
                        type: "AAAA",
                        role: "main",
                        source: "auto",
                        prefix: "",
                        takeover: false,
                      },
                    ]
                  : value.records,
            })
          }
        />
        <div className="min-w-0">
          <span className="text-sm font-medium">DDNS</span>
          {noDomain ? (
            <p
              className="text-xs text-warning-600"
              data-testid="ddns-no-domain-reason"
            >
              国内入口不用域名，不能开启 DDNS 和用户专属域名。
            </p>
          ) : null}
          <p className="text-xs text-default-500">
            开启后节点网卡地址变化时自动更新 Cloudflare 的 A/AAAA 记录（TTL 2
            分钟，不开代理）；首次同步成功后，节点地址改用域名，之后隧道和转发里的地址不再变。关闭
            DDNS 或删除节点都不会删除 DNS 记录。
          </p>
        </div>
      </div>

      {value.enabled ? (
        <div className="space-y-3">
          <Select
            description={
              providers.length === 0
                ? "还没有 DNS 服务商：请先到「网站配置 → DNS 服务商」添加"
                : undefined
            }
            label="DDNS 服务商"
            placeholder="选择 DNS 服务商"
            selectedKeys={value.providerId ? [String(value.providerId)] : []}
            variant="bordered"
            onSelectionChange={(keys) => {
              const id = Number(Array.from(keys)[0] || 0);

              onChange({ ...value, providerId: id });
            }}
          >
            {providers.map((p) => (
              <SelectItem key={String(p.id)} textValue={p.name}>
                {p.name}
                {p.zones.length ? `（${p.zones.join("、")}）` : ""}
              </SelectItem>
            ))}
          </Select>

          {value.records.map((rec, i) => {
            const state = saved.get(
              rec.domain.trim().toLowerCase() + "|" + rec.type,
            );
            const sources = rec.type === "A" ? V4_SOURCES : V6_SOURCES;
            const meta = state ? STATUS_META[state.status] : null;

            return (
              <div
                key={i}
                className="space-y-2 rounded-lg border border-divider bg-default-50 p-2.5 dark:bg-default-100/40"
                data-testid="ddns-record"
              >
                <div className="grid grid-cols-1 gap-2 md:grid-cols-[minmax(0,1.6fr)_minmax(0,0.7fr)_minmax(0,0.9fr)]">
                  <Input
                    label="域名"
                    placeholder="例如：leikwan-hutai-ct.imgamer.top"
                    size="sm"
                    value={rec.domain}
                    variant="bordered"
                    onChange={(e) => setRecord(i, { domain: e.target.value })}
                  />
                  <Select
                    label="类型"
                    selectedKeys={[rec.type]}
                    size="sm"
                    variant="bordered"
                    onSelectionChange={(keys) => {
                      const type = (Array.from(keys)[0] ||
                        "AAAA") as DDNSRecordType;

                      setRecord(i, {
                        type,
                        source: type === "A" ? "panel" : "auto",
                        prefix: "",
                      });
                    }}
                  >
                    <SelectItem key="AAAA">AAAA（IPv6）</SelectItem>
                    <SelectItem key="A">A（IPv4）</SelectItem>
                  </Select>
                  <Select
                    label="用途"
                    selectedKeys={[rec.role]}
                    size="sm"
                    variant="bordered"
                    onSelectionChange={(keys) =>
                      setRecord(i, {
                        role: (Array.from(keys)[0] ||
                          "main") as DDNSRecordPayload["role"],
                      })
                    }
                  >
                    <SelectItem key="main">主地址</SelectItem>
                    <SelectItem key="extra">附加入口</SelectItem>
                  </Select>
                </div>
                <div className="grid grid-cols-1 gap-2 md:grid-cols-[minmax(0,1.6fr)_minmax(0,1.6fr)_minmax(0,1fr)]">
                  <Select
                    label="地址来源"
                    selectedKeys={[rec.source]}
                    size="sm"
                    variant="bordered"
                    onSelectionChange={(keys) =>
                      setRecord(i, {
                        source: (Array.from(keys)[0] ||
                          sources[0]) as DDNSSource,
                      })
                    }
                  >
                    {sources.map((s) => (
                      <SelectItem key={s}>{SOURCE_LABELS[s]}</SelectItem>
                    ))}
                  </Select>
                  {rec.source === "prefix" ? (
                    <Input
                      label="自定义前缀"
                      placeholder="例如：2408:820c 或 2408:820c::/32"
                      size="sm"
                      value={rec.prefix}
                      variant="bordered"
                      onChange={(e) => setRecord(i, { prefix: e.target.value })}
                    />
                  ) : rec.source === "static" ? (
                    <Input
                      data-testid="ddns-static-ip"
                      description="不随节点变化；节点离线也能同步"
                      label="固定 IP"
                      placeholder={
                        rec.type === "A" ? "例如：203.0.113.10" : "例如：2001:db8::10"
                      }
                      size="sm"
                      value={rec.prefix}
                      variant="bordered"
                      onChange={(e) => setRecord(i, { prefix: e.target.value })}
                    />
                  ) : (
                    <p className="self-center text-xs text-default-500">
                      {rec.role === "main"
                        ? `填入节点的${rec.type === "A" ? " IPv4" : " IPv6"} 地址`
                        : "加入节点的附加 IP（可在隧道里勾选为入口）"}
                    </p>
                  )}
                  {/* Plan 321: the 电信 / 联通 tag next to this entry. */}
                  <Select
                    data-testid="ddns-carrier"
                    description={
                      rec.type === "AAAA" ? "另带「IPv6」标签" : undefined
                    }
                    label="运营商标签"
                    selectedKeys={[rec.carrier || "auto"]}
                    size="sm"
                    variant="bordered"
                    onSelectionChange={(keys) => {
                      const k = String(Array.from(keys)[0] || "auto");

                      setRecord(i, {
                        carrier: (k === "auto" ? "" : k) as DDNSCarrier,
                      });
                    }}
                  >
                    <SelectItem key="auto">
                      {carrierAutoText(rec.source)}
                    </SelectItem>
                    <SelectItem key="ct">电信</SelectItem>
                    <SelectItem key="cu">联通</SelectItem>
                    <SelectItem key="cm">移动</SelectItem>
                    <SelectItem key="none">不显示</SelectItem>
                  </Select>
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <Checkbox
                    isSelected={rec.takeover}
                    onValueChange={(takeover) => setRecord(i, { takeover })}
                  >
                    <span className="text-xs">
                      接管已有记录（Cloudflare 里已有同名记录时才需要）
                    </span>
                  </Checkbox>
                  <Button
                    color="danger"
                    size="sm"
                    variant="flat"
                    onPress={() =>
                      onChange({
                        ...value,
                        records: value.records.filter((_, j) => j !== i),
                      })
                    }
                  >
                    删除
                  </Button>
                </div>
                {state && meta ? (
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-divider/60 pt-2 text-xs text-default-500">
                    <Chip color={meta.color} size="sm" variant="flat">
                      {meta.label}
                    </Chip>
                    <span className="min-w-0 break-all">
                      当前 IP：
                      <span className="font-mono text-foreground">
                        {state.currentIp || "—"}
                      </span>
                    </span>
                    <span>TTL：{state.ttl ? `${state.ttl} 秒` : "—"}</span>
                    <span>上次同步：{fmtTime(state.lastSyncAt)}</span>
                    {!state.applied &&
                    !value.keepAddress &&
                    state.status === "synced" ? (
                      <span>节点地址即将改为该域名</span>
                    ) : null}
                    {state.lastError ? (
                      <span className="w-full break-all text-danger">
                        {state.lastError}
                      </span>
                    ) : null}
                  </div>
                ) : null}
              </div>
            );
          })}

          <div className="flex flex-wrap items-center gap-2">
            <Button
              color="success"
              isDisabled={value.records.length >= MAX_DDNS_RECORDS}
              size="sm"
              variant="flat"
              onPress={addRecord}
            >
              添加记录
            </Button>
            {view?.enabled && nodeId ? (
              <Button
                color="success"
                isLoading={syncing}
                size="sm"
                variant="flat"
                onPress={runSync}
              >
                立即同步
              </Button>
            ) : null}
            <span className="text-xs text-default-500">
              最多 {MAX_DDNS_RECORDS}{" "}
              条；保存时会检查域名是否在服务商可管理的区域内
            </span>
          </div>
          {agentLine ? (
            <p
              className="text-xs text-default-500 [overflow-wrap:anywhere]"
              data-testid="ddns-agent-line"
            >
              {agentLine}
            </p>
          ) : null}
          <div data-testid="ddns-keep-address">
            <Checkbox
              isSelected={Boolean(value.keepAddress)}
              onValueChange={(keepAddress) => onChange({ ...value, keepAddress })}
            >
              <span className="text-sm">保持节点地址（不改成域名）</span>
            </Checkbox>
            <p className="ml-7 text-xs text-default-500">
              {value.keepAddress
                ? "节点地址、隧道和其他节点连它的方式都不变，只同步 DNS 记录；开了「用户专属域名」时，用户看到的这个节点地址换成他自己的域名。"
                : "不勾：首次同步成功后，节点地址改用域名（会重新下发经过它的隧道）。"}
            </p>
          </div>
          <UserSubdomainToggle value={value} view={view} onChange={onChange} />
          {error ? <p className="text-xs text-danger">{error}</p> : null}
        </div>
      ) : view?.records.length ? (
        noDomain ? (
          <p className="text-xs text-default-500">
            {view.records.map((r) => r.domain).join("、")} 的 Cloudflare
            记录已删除（只留作 IP 跟随的设置）。
          </p>
        ) : (
          <p className="text-xs text-default-500">
            DDNS 已关闭：{view.records.map((r) => r.domain).join("、")}{" "}
            不再自动更新，记录仍保留在 Cloudflare。
          </p>
        )
      ) : null}
    </div>
  );
}

/**
 * Plan 303 「用户专属域名」 (add-only, under the records): every user on this
 * node gets their own random name, a CNAME to the main domain. Needs a 主地址
 * record; the panel refuses it on a zone with a wildcard record.
 */
function UserSubdomainToggle({
  value,
  view,
  onChange,
}: {
  value: NodeDDNSPayload;
  view?: NodeDDNSView | null;
  onChange: (next: NodeDDNSPayload) => void;
}) {
  const main = userSubMainDomain(value).toLowerCase();
  const on = Boolean(value.userSubdomain);
  const live = view?.userSubdomain;
  const savedOn = Boolean(live?.toggle);
  // Plan 305: every DDNS domain of the node gets its own name per user.
  const domains = value.enabled
    ? Array.from(
        new Map(
          value.records
            .filter((r) => r.domain.trim())
            .map((r) => [r.domain.trim().toLowerCase(), r] as const),
        ).values(),
      )
    : [];
  const keep = value.userSubdomainKeep !== false;

  return (
    <div
      className="space-y-1.5 rounded-lg border border-divider bg-default-50 p-2.5 dark:bg-default-100/40"
      data-testid="user-subdomain-toggle"
    >
      <div className="flex items-start gap-3">
        <Switch
          aria-label="用户专属域名"
          isDisabled={!main && !on}
          isSelected={on}
          size="sm"
          onValueChange={(next) => onChange({ ...value, userSubdomain: next })}
        />
        <div className="min-w-0 space-y-1">
          <span className="text-sm font-medium">用户专属域名</span>
          <p className="text-xs text-default-500">
            每个用这台节点的用户各有一个随机名字（例如
            <span className="font-mono"> k7x2abc.imgamer.top</span>），CNAME
            指向
            {main ? (
              <span className="font-mono text-foreground"> {main}</span>
            ) : (
              " 主地址域名"
            )}
            ，速度不变。订阅、复制链接和转发地址里只显示他自己的名字（所有客户端都是，不给
            IP，也不给主域名）。新转发一建好就显示最终的名字，标「正在就绪」，几秒后可用；Cloudflare
            名额满了或创建失败时，用户看不到这台节点的地址，只看到「请联系管理员」。停用或到期时删除记录、保留名字，续期或启用后几秒内用原名恢复；只有删除用户时作废，永不复用。
          </p>
          {!on ? (
            <p className="text-xs text-default-500">
              关闭时（默认）：用户拿到这台节点的主域名或 IP，和现在一样。
            </p>
          ) : null}
          {!main ? (
            <p className="text-xs text-warning">
              需要一条「主地址」记录才能开启（专属域名都指向它）
            </p>
          ) : null}
          {domains.length > 1 ? (
            <p
              className="text-xs text-default-500"
              data-testid="user-subdomain-multi"
            >
              这台节点有 {domains.length} 个 DDNS
              域名：每个用户每个域名各一个名字（
              {domains
                .map(
                  (r) =>
                    `${userSubRecordLabel(r.source, r.role)} → ${r.domain.trim()}`,
                )
                .join("，")}
              ）。不是 DDNS 的入口地址（例如线路商自己的域名）保持原样。
            </p>
          ) : null}
          {on && !savedOn ? (
            <p className="text-xs text-default-500">
              保存后开始分配：Cloudflare 里有 *.区域 通配记录时不能开启。
            </p>
          ) : null}
          {on && !savedOn ? (
            <div data-testid="user-subdomain-keep">
              <Checkbox
                isSelected={keep}
                onValueChange={(next) =>
                  onChange({ ...value, userSubdomainKeep: next })
                }
              >
                <span className="text-xs">已有转发保持原地址</span>
              </Checkbox>
              <p className="pl-6 text-xs text-default-500">
                {keep
                  ? "打开时：现在已经在这台节点上的转发一直用原来的地址，订阅不变；只有以后新建的转发用专属域名（只给建了新转发的用户分配名字）。"
                  : "关闭时：现有转发也全部改用用户的专属域名（订阅会变，手动填地址的用户要换成新名字）。"}
              </p>
            </div>
          ) : null}
          {savedOn && on && (live?.kept || 0) > 0 ? (
            <p className="text-xs text-default-500">
              保持原地址：{live?.kept} 条开启前就有的转发 / 落地继续用原地址。
            </p>
          ) : null}
          {!on && savedOn && (live?.active || live?.paused) ? (
            <p className="text-xs text-warning">
              关闭后删除这台节点上 {live.active + live.paused}{" "}
              个专属域名的记录（名字保留，重新开启后恢复），用户改回用主域名（只有
              IPv6 的入口：NekoBox、Surge 等客户端拿到 IP）。
            </p>
          ) : null}
          {savedOn && on && live ? (
            <p className="text-xs text-default-500">
              生效 {live.active} · 记录已删除 {live.paused}
              {live.failed ? (
                <span className="text-danger"> · 同步失败 {live.failed}</span>
              ) : null}
              {live.capped ? (
                <span className="text-danger">
                  {" "}
                  · {live.capped} 个名字等 Cloudflare 名额
                </span>
              ) : null}
              {(live.hidden || 0) > 0 ? (
                <span className="text-danger">
                  {" "}
                  · {live.hidden} 个用户看不到地址
                </span>
              ) : null}
              {live.effective ? "" : " · 等待主地址同步"}
            </p>
          ) : null}
        </div>
      </div>
    </div>
  );
}

/** Description under an address field owned by a DDNS 主地址 record. */
export const ddnsOwnedHint = (
  ddns: NodeDDNSPayload,
  type: DDNSRecordType,
  stored: string,
  view?: NodeDDNSView | null,
): string => {
  const domain = ddnsMainDomain(ddns, type);
  const saved = view?.records.find(
    (r) =>
      r.type === type && r.role === "main" && r.domain === domain.toLowerCase(),
  );
  const family = type === "A" ? "IPv4" : "IPv6";

  if (
    saved?.applied ||
    (stored && stored.toLowerCase() === domain.toLowerCase())
  ) {
    return `由 DDNS 管理：节点 ${family} 变化时自动更新 DNS 记录，这里保持域名不变`;
  }

  return `由 DDNS 管理：首次同步成功后自动改为此域名${stored ? `（当前仍是 ${stored}）` : ""}`;
};
