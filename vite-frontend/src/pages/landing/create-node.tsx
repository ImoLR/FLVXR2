import { useEffect, useState } from "react";
import toast from "react-hot-toast";

import { getAllUsers } from "@/api";
import {
  LandingNode,
  LandingProtocol,
  LandingServer,
  MIERU_UDP_HINT,
  createLandingNode,
  isLandingExtraProtocol,
  isMieruUdp,
  landingCreatableProtocols,
  landingEntryBlockedReason,
  landingFeatureBlockedReason,
  landingProtocolLabel,
  landingProtocolSummary,
  VLESS_ENC_HINT,
  sharedProtocolCap,
} from "@/api/landing";
import { UserApiItem } from "@/api/types";
import {
  GatewayBlockedTip,
  ProtocolClientTip,
} from "@/components/protocol-client-tip";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Input } from "@/shadcn-bridge/heroui/input";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";
import { isAdmin } from "@/utils/auth";
import { NAME_FLAG_AUTO, NameFlagField } from "@/pages/landing/name-flag";

// The panel stores up to 100 bytes (about 33 Chinese characters).
export const LANDING_NAME_TOO_LONG = "名称太长：最多 100 字节（约 33 个汉字）";
export const landingNameTooLong = (name: string) =>
  new TextEncoder().encode(name.trim()).length > 100;

export function CreateLandingNodeDialog({
  servers,
  initialServer,
  ownerId,
  nodes = [],
  lineMachine = false,
  blockedFeatures = [],
  gatewayBlocked,
  onClose,
  onCreated,
  onUseNode,
}: {
  servers: LandingServer[];
  initialServer?: LandingServer;
  ownerId?: number;
  nodes?: LandingNode[];
  lineMachine?: boolean;
  /** Plan 224: opened from a rule on a tunnel blocking these features. */
  blockedFeatures?: string[];
  /** Plan 434: opened from a rule whose tunnel enters at a node with
   *  「入口协议限制」: protocol → why its gateway swallows it. */
  gatewayBlocked?: Record<string, string>;
  onClose: () => void;
  onCreated: (node: LandingNode) => void | Promise<void>;
  onUseNode?: (node: LandingNode) => void;
}) {
  const admin = isAdmin();
  // Plan 250: a 线路机 rule may use VLESS Reality Vision or AnyTLS only.
  const lineProtocols = (target?: LandingServer): LandingProtocol[] =>
    target
      ? landingCreatableProtocols(target).filter(
          (item) => item === "vless_reality_vision" || item === "anytls",
        )
      : [];
  const availableServers = servers.filter(
    (server) =>
      server.status === "active" &&
      server.sharedAvailable !== false &&
      (!server.availableUntil || server.availableUntil > Date.now()) &&
      !server.chainOnly &&
      (!lineMachine || lineProtocols(server).length > 0),
  );
  // Plan 224: protocols whose traffic the rule's tunnel would block.
  const protocolBlockedReason = (
    target: LandingServer | undefined,
    item: string,
  ) =>
    // Plan 434: the server's own entry gateway, then the rule's tunnel entry.
    landingEntryBlockedReason(target, item) ||
    gatewayBlocked?.[item] ||
    landingFeatureBlockedReason(
      blockedFeatures,
      target?.protocolFilterFeatures?.[item],
    );
  const firstProtocol = (target?: LandingServer): LandingProtocol => {
    if (lineMachine)
      return (
        lineProtocols(target).find(
          (item) => !protocolBlockedReason(target, item),
        ) ||
        lineProtocols(target)[0] ||
        "vless_reality_vision"
      );
    const list = target ? landingCreatableProtocols(target) : [];

    return (
      list.find((item) => !protocolBlockedReason(target, item)) ||
      list[0] ||
      "ss2022"
    );
  };
  const firstServer = initialServer || availableServers[0];
  const [serverId, setServerId] = useState(firstServer?.id);
  const [name, setName] = useState("");
  // Plan 406: new nodes get their server's 国旗 unless unticked.
  const [nameFlag, setNameFlag] = useState(NAME_FLAG_AUTO);
  const [protocol, setProtocol] = useState<LandingProtocol>(
    firstProtocol(firstServer),
  );
  const [userId, setUserId] = useState(ownerId || 0);
  const [ownerOptions, setOwnerOptions] = useState<UserApiItem[]>([]);
  const [saving, setSaving] = useState(false);
  const [allowDuplicate, setAllowDuplicate] = useState(false);
  // Plan 405 「入口」: only on servers whose node has IPv6, only from the
  // 落地 page (a rule / 线路机 reaches the node over IPv4 anyway).
  const [entry, setEntry] = useState<"v4" | "v6">("v4");
  const server = availableServers.find((item) => item.id === serverId);
  const ipv6Entry =
    !onUseNode && !lineMachine && server?.source !== "shared"
      ? server?.ipv6Entry
      : undefined;
  const entryV6 = Boolean(ipv6Entry) && entry === "v6";
  const existing = onUseNode
    ? nodes.find(
        (node) =>
          node.userId === userId &&
          node.landingServerId === serverId &&
          node.protocol === protocol &&
          node.status === "active" &&
          !node.deletePending &&
          node.serverAvailable !== false &&
          (!node.trafficLimitBytes ||
            node.billedIn + node.billedOut < node.trafficLimitBytes) &&
          (!node.effectiveExpiresAt || node.effectiveExpiresAt > Date.now()),
      )
    : undefined;
  const reuseHint = existing && !allowDuplicate;
  const protocolOptions = lineMachine
    ? lineProtocols(server)
    : server
      ? landingCreatableProtocols(server)
      : [];
  const blockedReason = protocolBlockedReason(server, protocol);
  const ownerName = nodes.find((node) => node.userId === userId)?.userName;

  useEffect(() => {
    if (!admin || ownerId !== undefined) return;
    let disposed = false;

    void getAllUsers({ size: 1000 }).then((res) => {
      if (!disposed && res.code === 0) setOwnerOptions(res.data || []);
    });

    return () => {
      disposed = true;
    };
  }, [admin, ownerId]);

  const create = async () => {
    if (!server || !name.trim() || reuseHint) return;
    setSaving(true);
    try {
      const res = await createLandingNode({
        landingServerId: server.id,
        nameFlag,
        name: name.trim(),
        protocol,
        ...(admin && userId > 0 ? { userId } : {}),
        ...(entryV6 ? { entryFamily: "v6" as const } : {}),
      });

      if (res.code !== 0) {
        toast.error(res.msg);

        return;
      }
      await onCreated(res.data);
      onClose();
    } catch {
      toast.error("创建落地节点失败，请重试");
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal isOpen scrollBehavior="inside" onClose={onClose}>
      <ModalContent className="flvx-landing">
        <ModalHeader>创建落地节点</ModalHeader>
        <ModalBody className="space-y-4">
          {initialServer ? (
            <p className="text-sm text-default-500">
              {initialServer.name} ·{" "}
              {initialServer.flowType === 2 ? "双向" : "单向"}{" "}
              {initialServer.trafficRatio}×
            </p>
          ) : (
            <Select
              label="落地服务器"
              placeholder="请选择服务器"
              selectedKeys={serverId ? [String(serverId)] : []}
              variant="bordered"
              onSelectionChange={(keys) => {
                const id = Number(Array.from(keys)[0]);
                const selected = availableServers.find(
                  (item) => item.id === id,
                );

                setServerId(id);
                setProtocol(firstProtocol(selected));
                setAllowDuplicate(false);
                setEntry("v4");
              }}
            >
              {availableServers.map((item) => (
                <SelectItem key={String(item.id)}>
                  {item.name} · {item.flowType === 2 ? "双向" : "单向"}{" "}
                  {item.trafficRatio}×
                </SelectItem>
              ))}
            </Select>
          )}
          {!availableServers.length && (
            <p className="text-sm text-default-500">
              {lineMachine
                ? "暂无可创建 VLESS Reality Vision 或 AnyTLS 节点的服务器"
                : "暂无可创建节点的服务器"}
            </p>
          )}
          <NameFlagField
            auto={server?.nameFlagAuto}
            errorMessage={
              landingNameTooLong(name) ? LANDING_NAME_TOO_LONG : undefined
            }
            isInvalid={landingNameTooLong(name)}
            mode={nameFlag}
            name={name}
            placeholder="起个你认得出的名字，如 台湾家宽-游戏"
            onModeChange={setNameFlag}
            onNameChange={setName}
          />
          {admin &&
            (ownerId !== undefined ? (
              <Input
                readOnly
                description="节点归转发所属用户，按该用户的服务器授权和节点上限检查"
                label="所属用户"
                value={ownerName || `用户 ${userId}`}
                variant="bordered"
              />
            ) : (
              <Select
                description="默认归自己；为其他用户创建时，按该用户的服务器授权和节点上限检查"
                label="所属用户"
                selectedKeys={[String(userId)]}
                variant="bordered"
                onSelectionChange={(keys) =>
                  setUserId(Number(Array.from(keys)[0] || 0))
                }
              >
                {[
                  <SelectItem key="0">自己（管理员）</SelectItem>,
                  ...ownerOptions.map((user) => (
                    <SelectItem key={String(user.id)}>
                      {user.name ? `${user.user}（${user.name}）` : user.user}
                    </SelectItem>
                  )),
                ]}
              </Select>
            ))}
          <Select
            description={
              lineMachine
                ? "线路机隧道只能使用 VLESS Reality Vision 或 AnyTLS；Surge 等不支持 VLESS 的客户端请选 AnyTLS"
                : undefined
            }
            disabledKeys={protocolOptions.filter((item) =>
              protocolBlockedReason(server, item),
            )}
            errorMessage={blockedReason || undefined}
            isDisabled={lineMachine && protocolOptions.length < 2}
            isInvalid={Boolean(blockedReason)}
            label={
              <span className="inline">
                协议模板
                <ProtocolClientTip protocol={protocol} />
                {/* Plan 434: what the entry gateway swallows (greyed below). */}
                <GatewayBlockedTip
                  reasons={protocolOptions.map(
                    (item) =>
                      landingEntryBlockedReason(server, item) ||
                      gatewayBlocked?.[item] ||
                      "",
                  )}
                />
              </span>
            }
            selectedKeys={[protocol]}
            variant="bordered"
            onSelectionChange={(keys) => {
              setProtocol(String(Array.from(keys)[0]) as LandingProtocol);
              setAllowDuplicate(false);
            }}
          >
            {protocolOptions.map((item) => (
              <SelectItem
                key={item}
                description={protocolBlockedReason(server, item) || undefined}
              >
                {landingProtocolLabel(item)}
                {landingEntryBlockedReason(server, item) ||
                gatewayBlocked?.[item]
                  ? "（入口网关会拦截）"
                  : ""}
              </SelectItem>
            ))}
          </Select>
          {ipv6Entry && (
            <div data-landing-entry-family className="space-y-1">
              <Select
                description={
                  entryV6
                    ? `直连链接和订阅用 IPv6${ipv6Entry.host ? `：${ipv6Entry.host}` : ""}，客户端设备需要有 IPv6`
                    : "直连链接和订阅用 IPv4 地址，和以前一样"
                }
                label="入口"
                selectedKeys={[entry]}
                variant="bordered"
                onSelectionChange={(keys) =>
                  setEntry(String(Array.from(keys)[0]) === "v6" ? "v6" : "v4")
                }
              >
                <SelectItem key="v4">IPv4（默认）</SelectItem>
                <SelectItem key="v6">IPv6</SelectItem>
              </Select>
              {entryV6 && (
                <p className="text-xs text-default-500">
                  创建后不能改；想换回 IPv4，删除后重新创建。
                </p>
              )}
              {entryV6 && admin && ipv6Entry.hasA && (
                <p className="text-xs font-medium text-warning-600 dark:text-warning-400">
                  {ipv6Entry.host} 也有 IPv4（A）记录，客户端可能不走 IPv6
                </p>
              )}
            </div>
          )}
          {server && isLandingExtraProtocol(protocol) && (
            <div className="space-y-1 rounded-lg border border-divider p-3 text-xs text-default-600">
              <p>
                {landingProtocolLabel(protocol)} ·{" "}
                {landingProtocolSummary(protocol, {
                  sni:
                    server.anytlsServerName ||
                    (/^[0-9.]+$/.test(server.publicHost) ||
                    server.publicHost.includes(":")
                      ? // Plan 274: native IP-only servers send the Reality name.
                        server.source === "shared"
                        ? ""
                        : server.realityServerNames?.[0] || ""
                      : server.publicHost),
                  version: server.snellVersion,
                  obfs: server.snellObfs,
                  obfsHost: server.snellObfsHost,
                  transport: server.mieruTransport,
                })}
              </p>
              {isMieruUdp(protocol, server.mieruTransport) && (
                <p className="font-medium text-warning-600 dark:text-warning-400">
                  {MIERU_UDP_HINT}
                </p>
              )}
              {server.source === "shared" &&
                !sharedProtocolCap(server, protocol)?.udp && (
                  <p>
                    该服务器的 {landingProtocolLabel(protocol)} 暂只支持 TCP。
                  </p>
                )}
              <p className="text-default-500">
                {
                  {
                    anytls: "密码与证书",
                    snell: "PSK ",
                    mieru: "用户名与密码",
                  }[protocol]
                }
                自动生成，创建后在「节点链接」查看客户端配置（Clash / mihomo
                {protocol === "snell" || protocol === "anytls" ? "、Surge" : ""}
                ）。
              </p>
            </div>
          )}
          {server && protocol === "vless_enc" && (
            <div
              data-vless-enc-info
              className="space-y-1 rounded-lg border border-divider p-3 text-xs text-default-600"
            >
              <p>
                {landingProtocolLabel(protocol)} ·{" "}
                {landingProtocolSummary(protocol)}
              </p>
              <p>{VLESS_ENC_HINT}。</p>
              <p className="text-default-500">
                UUID 与密钥自动生成，创建后在「节点链接」查看链接和 Clash /
                mihomo 配置。
              </p>
            </div>
          )}
          {reuseHint && (
            <div className="space-y-3 rounded-lg border border-divider p-3">
              <p className="text-sm">
                你在该服务器已有「{existing.name}」（
                {landingProtocolLabel(existing.protocol)}），可以直接使用
              </p>
              <div className="flex flex-wrap gap-2">
                <Button
                  color="success"
                  size="sm"
                  variant="flat"
                  onPress={() => {
                    onUseNode?.(existing);
                    onClose();
                  }}
                >
                  使用它
                </Button>
                <Button
                  size="sm"
                  variant="bordered"
                  onPress={() => setAllowDuplicate(true)}
                >
                  仍然新建
                </Button>
              </div>
            </div>
          )}
          {admin ? (
            <p className="text-xs text-default-500">
              端口自动分配
              {server?.source === "shared"
                ? `（${server.portMin}–${server.portMax}）`
                : ""}
              。连接数、流量上限、倍率和有效期由管理员设置。
            </p>
          ) : (
            <p className="text-xs text-default-500">
              端口自动分配。流量上限、倍率和有效期由管理员设置。
            </p>
          )}
        </ModalBody>
        <ModalFooter>
          <Button color="danger" variant="flat" onPress={onClose}>
            取消
          </Button>
          <Button
            color="success"
            isDisabled={
              !server ||
              !name.trim() ||
              landingNameTooLong(name) ||
              Boolean(reuseHint) ||
              Boolean(blockedReason)
            }
            isLoading={saving}
            variant="flat"
            onPress={() => void create()}
          >
            创建节点
          </Button>
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}
