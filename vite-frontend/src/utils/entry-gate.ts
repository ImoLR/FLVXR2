// Plan 437: vendor entry gateways in front of a few machines (node.entry_gate,
// set by us, admins only). Display only: the server settings list just the
// landing protocols that pass and one ⚠ next to the machine name says why.
// Nothing is refused by the panel.

export interface EntryGatePreset {
  /** Who runs the gateway (⚠ title). */
  name: string;
  /** Landing protocols that pass the gateway as an entry. */
  protocols: string[];
  /** The ⚠ lines. */
  lines: string[];
}

export const ENTRY_GATES: Record<string, EntryGatePreset> = {
  nobrand: {
    name: "Nobrand IPLC 入口网关",
    protocols: ["snell", "mieru"],
    lines: [
      "当入口用：用户只能用 Snell / Mieru 的落地（网关按客户端第一个包拦 TLS / SS / Reality / AnyTLS / Hy2 / TUIC …）。",
      "被别的机器连进来（中间跳 / 出口）：隧道协议只能选「TCP」。",
    ],
  },
};

export const entryGateOf = (gate?: string | null) =>
  (gate && ENTRY_GATES[gate]) || undefined;
