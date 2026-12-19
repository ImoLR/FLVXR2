// Plan 434 (kept by plan 437): which clients can use each landing protocol.
// Checked 2026-12-18 against official docs / changelogs / source (plan doc
// plans/437-entry-ip-auto-protocol-note.md has the matrix with links). The ⓘ
// next to a protocol shows this; nothing here decides anything.

export interface ProtocolClientSupport {
  /** Short protocol title for the tip (e.g. 「Snell（v4 / v5）」). */
  title: string;
  yes: string[];
  /** Works with a plugin / hand-written config / only some modes. */
  partial?: string[];
  no: string[];
  /** Vendor does not say which versions (unverified). */
  unknown?: string[];
  /** One extra line (version hints that matter for FLVX). */
  note?: string;
}

export const PROTOCOL_CLIENTS_CHECKED = "2026-12-18";

const CLASH_META = "Clash Meta 内核（Clash Verge Rev、ClashMetaForAndroid）";

export const PROTOCOL_CLIENTS: Record<string, ProtocolClientSupport> = {
  snell: {
    title: "Snell（v4 / v5）",
    yes: [
      "Surge",
      "Stash 3.6.1+",
      "Loon 3.5.4+",
      `${CLASH_META} 1.19.26+`,
      "FlClash",
      "sing-box 1.14+（选 v4）",
      "Hiddify（新版）",
    ],
    partial: ["v2rayN（只能手写自定义配置）"],
    no: ["Quantumult X", "NekoBox", "v2rayNG"],
    unknown: ["Shadowrocket（列表里有 Snell，没写支持哪一版）"],
    note: "v5 节点除 Surge 外都按 v4 连（v5 服务端兼容 v4 客户端），QUIC 代理模式只有 Surge 能用。",
  },
  mieru: {
    title: "Mieru",
    yes: [
      "Shadowrocket 2.2.82+",
      "Stash",
      "Loon（只走 TCP）",
      "Quantumult X 1.9.1+",
      `${CLASH_META} 1.19+`,
      "FlClash",
      "Hiddify 5.5.5+",
    ],
    partial: ["NekoBox（要装 mieru 插件）", "v2rayN（自定义配置）"],
    no: ["Surge", "sing-box 官方版（SFI / SFA）", "v2rayNG"],
  },
  anytls: {
    title: "AnyTLS",
    yes: [
      "Surge（iOS 5.17+ / Mac 6.4.3+）",
      "Shadowrocket 2.2.65+",
      "Stash",
      "Loon 3.4+",
      "Quantumult X 1.7+",
      `${CLASH_META} 1.19.3+`,
      "FlClash",
      "sing-box 1.12+",
      "NekoBox",
      "v2rayN（sing-box 内核）",
      "Hiddify",
    ],
    no: ["v2rayNG"],
  },
  vless_reality_vision: {
    title: "VLESS Reality Vision",
    yes: [
      "Surge（iOS 6.0+ / Mac 6.12+）",
      "Shadowrocket",
      "Stash",
      "Loon",
      "Quantumult X",
      CLASH_META,
      "FlClash",
      "sing-box",
      "NekoBox",
      "v2rayN",
      "v2rayNG",
      "Hiddify",
    ],
    no: [],
  },
  vless_enc: {
    title: "VLESS Encryption",
    yes: [
      "Surge（iOS 6.0+ / Mac 6.12+）",
      "Shadowrocket 2.2.79+",
      "Stash 3.6.1+",
      "Loon",
      `${CLASH_META} 1.19.13+`,
      "FlClash",
      "v2rayN（Xray 内核）",
      "v2rayNG",
      "Hiddify 5.5.5+",
    ],
    no: ["Quantumult X", "sing-box 官方版（SFI / SFA）", "NekoBox"],
  },
  ss2022: {
    title: "SS2022（2022-blake3-aes-128-gcm）",
    yes: [
      "Surge",
      "Stash",
      "Loon",
      "Quantumult X 1.5.2+",
      CLASH_META,
      "FlClash",
      "sing-box",
      "NekoBox",
      "v2rayN",
      "v2rayNG",
      "Hiddify",
    ],
    no: [],
    unknown: ["Shadowrocket（没公开加密方式列表，一般可用）"],
  },
};

export const protocolClients = (protocol: string) => PROTOCOL_CLIENTS[protocol];
