import {
  LANDING_EXTRA_PROTOCOLS,
  LandingServer,
  MIERU_UDP_HINT,
  isMieruUdp,
  landingProtocolLabel,
  nativeExtraUnavailableReason,
  sharedProtocolCap,
} from "@/api/landing";
import { ProtocolClientTip } from "@/components/protocol-client-tip";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import { Input } from "@/shadcn-bridge/heroui/input";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";
import { entryGateOf } from "@/utils/entry-gate";

// Plan 121: AnyTLS / Snell / Mieru on 妙妙屋共享 servers. Hidden unless the
// share advertises them (contract landing-protocols-v1) or one is already
// enabled; defaults apply to nodes created afterwards. Plan 274: native
// servers get the same box with AnyTLS (their agent must run it); plan 317:
// Snell / Mieru too, with the same settings rows.
export function ExtraProtocolSettings({
  server,
  form,
  set,
}: {
  server: LandingServer;
  form: LandingServer;
  set: <K extends keyof LandingServer>(key: K, value: LandingServer[K]) => void;
}) {
  const shared = server.source === "shared";
  // Plan 317: on a native server each extra protocol needs its agent.
  const nativeReason = (protocol: string) =>
    shared ? "" : nativeExtraUnavailableReason(server, protocol);
  // usable: the share advertises it / the native agent runs it.
  const usable = (protocol: string) =>
    shared
      ? Boolean(sharedProtocolCap(server, protocol))
      : !nativeReason(protocol);
  // Plan 437: behind a vendor entry gateway only what passes it (an
  // already-enabled protocol stays so it can be removed).
  const gate = entryGateOf(server.entryGate);
  const extras = LANDING_EXTRA_PROTOCOLS.filter((protocol) =>
    shared ? usable(protocol) || form.protocols.includes(protocol) : true,
  ).filter(
    (protocol) =>
      !gate ||
      gate.protocols.includes(protocol) ||
      form.protocols.includes(protocol),
  );

  // Native protocols the agent cannot run yet: one line (same cause).
  const nativeBlocked = shared
    ? []
    : extras.filter((protocol) => Boolean(nativeReason(protocol)));

  if (!extras.length) return null;
  const snell = sharedProtocolCap(server, "snell");
  const mieru = sharedProtocolCap(server, "mieru");
  const versions = snell?.versions?.length ? snell.versions : [4, 5];
  const obfsModes = snell?.obfs?.length ? snell.obfs : ["none", "http", "tls"];
  const transports = mieru?.transports?.length
    ? mieru.transports
    : ["TCP", "UDP"];
  const obfs = form.snellObfs || "none";
  const mieruUdp = isMieruUdp("mieru", form.mieruTransport);

  return (
    <div className="space-y-3 rounded-lg border border-divider p-3">
      <div>
        <p className="text-sm font-medium">
          {shared ? "扩展协议（妙妙屋共享）" : "扩展协议"}
        </p>
        <p className="text-xs text-default-500">
          {shared
            ? "运行在 FLVX 独立的 Core 中，用户、连接数、在线 IP、流量和整机保护都由 FLVX 管理，不影响妙妙屋官方已有的入站。"
            : "和 SS2022 / Reality 节点运行在同一个落地 Core 中，连接数、在线 IP、流量和整机保护照常生效。AnyTLS 线路机可用，屏蔽 TLS 的隧道不可用；Snell / Mieru 不能用于线路机。"}
        </p>
      </div>
      <div className="flex flex-wrap gap-4">
        {extras.map((protocol) => {
          const cap = sharedProtocolCap(server, protocol);
          const enabled = form.protocols.includes(protocol);

          return (
            <span key={protocol} className="inline-flex items-center">
              <Checkbox
                isDisabled={!usable(protocol) && !enabled}
                isSelected={enabled}
                onValueChange={(checked) =>
                  set(
                    "protocols",
                    checked
                      ? [...form.protocols, protocol]
                      : form.protocols.filter((item) => item !== protocol),
                  )
                }
              >
                {landingProtocolLabel(protocol)}
                {cap && !cap.udp ? "（仅 TCP）" : ""}
              </Checkbox>
              <ProtocolClientTip protocol={protocol} />
            </span>
          );
        })}
      </div>
      {shared &&
        extras
          .filter(
            (protocol) =>
              form.protocols.includes(protocol) && !usable(protocol),
          )
          .map((protocol) => (
            <p
              key={protocol}
              className="rounded-lg bg-warning-50 p-2 text-xs text-warning"
            >
              {`妙妙屋端暂不支持 ${landingProtocolLabel(protocol)}（该服务器 Helper 需升级）：已有节点暂停下发，端口和凭据保留，恢复后自动重新下发。`}
            </p>
          ))}
      {!shared && nativeBlocked.length > 0 && (
        <p className="rounded-lg bg-warning-50 p-2 text-xs text-warning">
          {nativeBlocked.length === 1
            ? `${landingProtocolLabel(nativeBlocked[0])} 暂不可用：${nativeReason(nativeBlocked[0])}`
            : `${nativeBlocked.map(landingProtocolLabel).join(" / ")} 暂不可用：该服务器的节点程序版本过低，升级后才能使用`}
          {nativeBlocked.some((protocol) => form.protocols.includes(protocol))
            ? "（已有节点暂停下发，端口和凭据保留）"
            : ""}
        </p>
      )}
      {form.protocols.includes("anytls") && (
        <Input
          description={
            shared
              ? "留空时使用公网地址（域名才发送 SNI）；证书由面板自签，客户端用证书指纹校验"
              : "留空时：公网地址是域名就用它，否则用 Reality 伪装域名；证书由面板自签，客户端用证书指纹校验"
          }
          label="AnyTLS SNI（可留空）"
          value={form.anytlsServerName || ""}
          variant="bordered"
          onChange={(event) =>
            set("anytlsServerName", event.target.value.trim())
          }
        />
      )}
      {form.protocols.includes("snell") && (
        <div className="grid grid-cols-2 gap-3">
          <Select
            label="Snell 版本"
            selectedKeys={[String(form.snellVersion || 4)]}
            variant="bordered"
            onSelectionChange={(keys) =>
              set("snellVersion", Number(Array.from(keys)[0] || 4))
            }
          >
            {versions.map((version) => (
              <SelectItem key={String(version)}>{`v${version}`}</SelectItem>
            ))}
          </Select>
          <Select
            label="Snell 混淆"
            selectedKeys={[obfs]}
            variant="bordered"
            onSelectionChange={(keys) =>
              set("snellObfs", String(Array.from(keys)[0] || "none"))
            }
          >
            {obfsModes.map((mode) => (
              <SelectItem key={mode}>
                {mode === "none" ? "无" : mode.toUpperCase()}
              </SelectItem>
            ))}
          </Select>
        </div>
      )}
      {form.protocols.includes("snell") && obfs !== "none" && (
        <Input
          label="Snell 混淆域名"
          placeholder="例如 www.bing.com"
          value={form.snellObfsHost || ""}
          variant="bordered"
          onChange={(event) => set("snellObfsHost", event.target.value.trim())}
        />
      )}
      {form.protocols.includes("mieru") && (
        <div className="space-y-2">
          <Select
            description={`服务端同一端口同时支持 TCP 与 UDP；这里决定客户端配置默认用哪种${
              mieruUdp ? "" : `。${MIERU_UDP_HINT}`
            }`}
            label="Mieru 客户端传输"
            selectedKeys={[form.mieruTransport || "TCP"]}
            variant="bordered"
            onSelectionChange={(keys) =>
              set("mieruTransport", String(Array.from(keys)[0] || "TCP"))
            }
          >
            {transports.map((transport) => (
              <SelectItem key={transport}>{transport}</SelectItem>
            ))}
          </Select>
          {mieruUdp && (
            <p className="rounded-lg bg-warning-50 p-2 text-xs text-warning dark:bg-warning-500/10">
              {MIERU_UDP_HINT}。
            </p>
          )}
        </div>
      )}
      <p className="text-xs text-default-500">
        以上参数只用于之后新建的节点；已有节点保持创建时的配置。
      </p>
    </div>
  );
}
