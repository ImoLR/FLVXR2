import { useEffect, useState } from "react";
import toast from "react-hot-toast";

import {
  LandingNode,
  LandingServer,
  landingFeatureBlockedReason,
  landingNodes,
  landingProtocolLabel,
  landingServers,
  tunnelBlockedHint,
} from "@/api/landing";
import {
  OnboardingAnchor,
  useOnboardingHint,
} from "@/components/onboarding-ring";
import { ChainInbound } from "@/api/line-chain";
import {
  ChainInboundPicker,
  ChainSaveNote,
  ChainTargetInput,
} from "@/pages/landing/chain-target";
import { CreateLandingNodeDialog } from "@/pages/landing/create-node";
import { ExternalTargetPicker } from "@/pages/landing/external-target";
import { TipLabel, TipLines } from "@/components/help-tip";
import { GatewayBlockedTip } from "@/components/protocol-client-tip";
import { Button } from "@/shadcn-bridge/heroui/button";
import {
  Select,
  SelectItem,
  SelectSection,
} from "@/shadcn-bridge/heroui/select";

export interface LandingTargetValue {
  /** Plan 284: "external" = 「我的外部节点」 on a normal tunnel (plain port
   *  forward to the node); "chain" = the same choice on a 线路机 tunnel. */
  targetMode?: "manual" | "node" | "chain" | "external";
  landingNodeId?: number;
  /** Plan 284: the owner's 外部节点 (normal tunnels). */
  externalNodeId?: number;
  /** Plan 284: 线路机 chain from a 外部节点 of the list (else chainLink). */
  chainExternalId?: number;
  chainLink?: string;
  /** Plan 250: exit inbound of 「我自己的节点」 (default VLESS Reality). */
  chainInbound?: ChainInbound;
}

// 线路机 tunnels (plan 108) only allow VLESS Reality Vision or (plan 250)
// AnyTLS landings, or the user's own node through the tunnel exit; manual
// targets are hidden.
export interface LineTunnelInfo {
  lineMachine?: boolean;
  chainAvailable?: boolean;
  chainUnavailableReason?: string;
  chainAnyTLSAvailable?: boolean;
  chainAnyTLSUnavailableReason?: string;
  /** Plan 224: features the tunnel's entry filter blocks ("tls" / "http"). */
  blockedFeatures?: string[];
  /** Plan 284: every filter kind it blocks (tls / quic / http / socks / other). */
  blockedFilters?: string[];
  /** Plan 434: landing protocol → why the gateway of one of the tunnel's
   *  entry nodes swallows it (「入口协议限制」). */
  gatewayBlocked?: Record<string, string>;
}

export function RuleLandingTarget({
  value,
  userId,
  onChange,
  line,
  chainSummary,
  chainError,
  chainCurrentInbound,
}: {
  value: LandingTargetValue;
  userId: number;
  onChange: (value: LandingTargetValue) => void;
  line?: LineTunnelInfo;
  chainSummary?: string;
  chainError?: string;
  /** Plan 250: the edited chain rule's current inbound (edit only). */
  chainCurrentInbound?: ChainInbound;
}) {
  const [nodes, setNodes] = useState<LandingNode[]>([]);
  const [servers, setServers] = useState<LandingServer[]>([]);
  const [loading, setLoading] = useState(false);
  const [creating, setCreating] = useState(false);
  // Plan 284: a full 外部节点 list on a 线路机 tunnel → paste box fallback.
  const [externalFull, setExternalFull] = useState(false);
  const lineMachine = Boolean(line?.lineMachine);
  const mode = value.targetMode || "manual";

  useEffect(() => {
    if (mode !== "node") return;
    let disposed = false;

    setLoading(true);
    setNodes([]);
    setServers([]);
    void Promise.all([landingNodes(), landingServers(userId)]).then(
      ([nodeRes, serverRes]) => {
        if (disposed) return;
        if (nodeRes.code === 0)
          setNodes(
            (nodeRes.data || []).filter((node) => node.userId === userId),
          );
        else toast.error(nodeRes.msg);
        if (serverRes.code === 0) setServers(serverRes.data || []);
        else toast.error(serverRes.msg);
        setLoading(false);
      },
    );

    return () => {
      disposed = true;
    };
  }, [mode, userId]);

  const blocked = line?.blockedFeatures || [];
  const disabledReason = (node: LandingNode) => {
    const server = servers.find((item) => item.id === node.landingServerId);

    if (
      node.serverAvailable === false ||
      !server ||
      server.status !== "active" ||
      server.sharedAvailable === false ||
      (server.availableUntil && server.availableUntil <= Date.now())
    )
      return "服务器不可用";
    if (
      node.status !== "active" ||
      node.deletePending ||
      (node.trafficLimitBytes > 0 &&
        node.billedIn + node.billedOut >= node.trafficLimitBytes) ||
      (node.effectiveExpiresAt && node.effectiveExpiresAt <= Date.now())
    )
      return "已停用";
    if (
      lineMachine &&
      node.protocol !== "vless_reality_vision" &&
      node.protocol !== "anytls"
    )
      return "线路机需要 VLESS Reality Vision 或 AnyTLS";
    // Plan 434: the entry gateway swallows this protocol.
    if (line?.gatewayBlocked?.[node.protocol])
      return line.gatewayBlocked[node.protocol];

    return landingFeatureBlockedReason(blocked, node.filterFeatures);
  };
  // Plan 224: 「此隧道屏蔽了 TLS 协议特征」 whenever 屏蔽 TLS is on; 屏蔽 HTTP
  // (on most tunnels) is named only when it rules out one of the nodes.
  const hintFeatures = blocked.filter(
    (feature) =>
      feature === "tls" ||
      nodes.some((node) => node.filterFeatures?.includes(feature)),
  );
  const blockedHint = tunnelBlockedHint(hintFeatures);
  const selectedNode = nodes.find((node) => node.id === value.landingNodeId);
  const selectedReason =
    (selectedNode && line?.gatewayBlocked?.[selectedNode.protocol]) ||
    landingFeatureBlockedReason(blocked, selectedNode?.filterFeatures);
  const groups = Array.from(new Set(nodes.map((node) => node.landingServerId)));
  // Plan 146/169: hint on 「目标类型」 until the user has opened it once.
  const targetHint = useOnboardingHint("targetType");
  const selectNode = (node: LandingNode) =>
    onChange({ ...value, targetMode: "node", landingNodeId: node.id });

  return (
    <div
      className={`min-w-0 w-full max-w-full space-y-3 break-words [overflow-wrap:anywhere]${lineMachine ? " flvx-landing-text" : ""}`}
    >
      <Select
        aria-label="落地（目标）"
        disabledKeys={lineMachine && !line?.chainAvailable ? ["chain"] : []}
        // Plan 341: the target IS the 落地 — say so in the label.
        label={
          <TipLabel
            text="落地（目标）"
            tip={
              <TipLines
                lines={[
                  "落地 = 流量最后出去的那台节点。可以手动填写地址，选你在面板里的节点，或选你自己的外部节点。",
                  lineMachine &&
                    "线路机隧道只能转发到 VLESS Reality Vision 或 AnyTLS 落地，或经隧道出口连接你自己的节点。",
                ]}
              />
            }
          />
        }
        selectedKeys={[mode]}
        triggerOverlay={<OnboardingAnchor hint={targetHint} />}
        variant="bordered"
        onClick={targetHint.complete}
        onSelectionChange={(keys) => {
          targetHint.complete();
          onChange({
            targetMode: String(
              Array.from(keys)[0],
            ) as LandingTargetValue["targetMode"],
            landingNodeId: undefined,
            externalNodeId: undefined,
            chainExternalId: undefined,
            chainLink: "",
          });
        }}
      >
        {[
          ...(lineMachine
            ? []
            : [<SelectItem key="manual">手动填写</SelectItem>]),
          <SelectItem key="node">我的面板节点</SelectItem>,
          lineMachine ? (
            <SelectItem key="chain">我的外部节点</SelectItem>
          ) : (
            <SelectItem key="external">我的外部节点</SelectItem>
          ),
        ]}
      </Select>
      {lineMachine && !line?.chainAvailable && line?.chainUnavailableReason && (
        <p className="text-xs text-default-500">
          「我的外部节点」暂不可用：{line.chainUnavailableReason}
        </p>
      )}
      {mode === "external" && !lineMachine && (
        <ExternalTargetPicker
          blockedFilters={line?.blockedFilters}
          userId={userId}
          value={value.externalNodeId}
          onChange={(externalNodeId) => onChange({ ...value, externalNodeId })}
        />
      )}
      {mode === "node" && (
        <>
          <Select
            aria-label="我的面板节点"
            classNames={{
              base: "min-w-0 max-w-full",
              trigger: "max-w-full [&>span]:whitespace-normal",
              listbox: "static min-w-0 max-w-full !max-h-52",
            }}
            disabledKeys={nodes
              .filter(disabledReason)
              .map((node) => String(node.id))}
            isDisabled={loading}
            label={
              <span className="inline">
                <TipLabel
                  text="我的面板节点"
                  tip={
                    <TipLines
                      lines={[
                        "只能选择转发所属用户自己的节点。",
                        "删除转发不会删除落地节点；一个节点可以同时直连，也可以被多条转发使用。",
                        "本人落地不重复计入用户总流量，按隧道与落地较贵的费率计费。此转发只使用一个落地目标。",
                      ]}
                    />
                  }
                />
                {/* Plan 434: what the tunnel entry's gateway swallows. */}
                <GatewayBlockedTip
                  reasons={Object.values(line?.gatewayBlocked || {})}
                />
              </span>
            }
            listboxVariant="grouped"
            placeholder={loading ? "正在加载…" : "请选择落地节点"}
            selectedKeys={
              nodes.some((node) => node.id === value.landingNodeId)
                ? [String(value.landingNodeId)]
                : []
            }
            variant="bordered"
            onSelectionChange={(keys) =>
              onChange({ ...value, landingNodeId: Number(Array.from(keys)[0]) })
            }
          >
            {groups.map((id) => {
              const server = servers.find((item) => item.id === id);
              const serverNodes = nodes.filter(
                (node) => node.landingServerId === id,
              );
              const first = serverNodes[0];
              const flowType = server?.flowType ?? first.effectiveFlowType;
              const ratio =
                server?.trafficRatio ?? first.effectiveTrafficRatio ?? 1;

              return (
                <SelectSection
                  key={id}
                  title={`${server?.name || first.serverName || "落地服务器"} · ${flowType === 2 ? "双向" : "单向"} ${ratio}×`}
                >
                  {serverNodes.map((node) => (
                    <SelectItem
                      key={String(node.id)}
                      description={disabledReason(node)}
                    >
                      {node.name} · {landingProtocolLabel(node.protocol)} ·{" "}
                      {node.port}
                    </SelectItem>
                  ))}
                </SelectSection>
              );
            })}
          </Select>
          {blockedHint && (
            <p className="text-xs text-default-500">{blockedHint}</p>
          )}
          {selectedReason && (
            <p className="text-sm text-danger">{selectedReason}</p>
          )}
          {!loading && !nodes.some((node) => !disabledReason(node)) && (
            <p className="text-sm text-default-500">
              暂无可用的落地节点，可先新建一个。
            </p>
          )}
          <Button
            color="success"
            isDisabled={loading || userId <= 0}
            size="sm"
            variant="flat"
            onPress={() => setCreating(true)}
          >
            ＋ 新建落地节点
          </Button>
          <p className="text-xs text-default-500">
            按隧道和落地中较贵的倍率计费
          </p>
        </>
      )}
      {mode === "chain" && (
        <ChainInboundPicker
          anytlsReason={
            line?.chainAnyTLSAvailable === false
              ? line.chainAnyTLSUnavailableReason || "暂不可用"
              : ""
          }
          current={chainCurrentInbound}
          value={value.chainInbound || "vless_reality_vision"}
          onChange={(chainInbound) => onChange({ ...value, chainInbound })}
        />
      )}
      {mode === "chain" && (
        <ExternalTargetPicker
          chain
          userId={userId}
          value={value.chainExternalId}
          onChange={(chainExternalId) =>
            onChange({ ...value, chainExternalId, chainLink: "" })
          }
          onListLoaded={(count, cap) => setExternalFull(cap > 0 && count >= cap)}
        />
      )}
      {mode === "chain" && chainSummary && !value.chainExternalId && !externalFull && (
        <p className="text-xs text-default-500" data-chain-current>
          当前节点：{chainSummary}（不选则不变）
        </p>
      )}
      {mode === "chain" && chainError && !(externalFull && !value.chainExternalId) && (
        <p className="text-sm text-danger">{chainError}</p>
      )}
      {mode === "chain" && externalFull && !value.chainExternalId && (
        <ChainTargetInput
          currentSummary={chainSummary}
          error={chainError}
          value={value.chainLink || ""}
          onChange={(chainLink) => onChange({ ...value, chainLink })}
        />
      )}
      {mode === "chain" && !(externalFull && !value.chainExternalId) && (
        <ChainSaveNote />
      )}
      {creating && (
        <CreateLandingNodeDialog
          key={`${userId}-${lineMachine}`}
          blockedFeatures={blocked}
          gatewayBlocked={line?.gatewayBlocked}
          lineMachine={lineMachine}
          nodes={nodes}
          ownerId={userId}
          servers={servers}
          onClose={() => setCreating(false)}
          onCreated={async (node) => {
            const res = await landingNodes();

            if (res.code === 0) {
              setNodes(
                (res.data || []).filter((item) => item.userId === userId),
              );
            } else {
              setNodes((previous) => [...previous, node]);
              toast.error(res.msg);
            }
            selectNode(node);
            toast.success("已创建落地节点，也会显示在「我的节点」");
          }}
          onUseNode={selectNode}
        />
      )}
    </div>
  );
}
