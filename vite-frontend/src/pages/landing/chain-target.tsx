import { useEffect, useRef, useState } from "react";

import { landingToneClass } from "./pill";

import {
  ChainInbound,
  ChainParseResult,
  parseChainLink,
} from "@/api/line-chain";
import { HelpTip, TipLabel } from "@/components/help-tip";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import { Textarea } from "@/shadcn-bridge/heroui/input";

// Plan 250: the exit inbound the user's client speaks — VLESS Reality
// (default, recommended) or AnyTLS (Surge has no VLESS). Two tinted pills.
const INBOUND_OPTIONS: {
  key: ChainInbound;
  label: string;
  tag?: string;
  tone: "green" | "purple";
}[] = [
  {
    key: "vless_reality_vision",
    label: "VLESS Reality",
    tag: "推荐",
    tone: "green",
  },
  { key: "anytls", label: "AnyTLS", tone: "purple" },
];

/** Plan 341: what happens after saving a 线路机 chain — one line + ⓘ. */
export function ChainSaveNote() {
  return (
    <p className="flex items-start gap-1 text-xs text-default-500">
      <span>保存后（首次约几十秒）在转发行点「复制链接」导入客户端</span>
      <HelpTip label="保存后">
        保存后会在隧道出口为你准备专属节点（首次可能需要几十秒），完成后在转发行点「复制链接」导入客户端。按普通转发计费。
      </HelpTip>
    </p>
  );
}

export function ChainInboundPicker({
  value,
  current,
  anytlsReason,
  onChange,
}: {
  value: ChainInbound;
  /** The edited rule's protocol (edit only). */
  current?: ChainInbound;
  /** Why AnyTLS is unavailable on this tunnel ("" = available). */
  anytlsReason?: string;
  onChange: (value: ChainInbound) => void;
}) {
  return (
    <div className="space-y-1">
      <div className="flex flex-wrap items-center gap-2">
        <TipLabel
          className="shrink-0 text-sm text-default-500"
          text="连接协议"
          tip="Surge 等不支持 VLESS 的客户端请选 AnyTLS。"
        />
        <div
          aria-label="连接协议"
          className="flex flex-wrap gap-1.5"
          role="radiogroup"
        >
          {INBOUND_OPTIONS.map((option) => {
            const selected = value === option.key;
            const disabled =
              option.key === "anytls" &&
              Boolean(anytlsReason) &&
              current !== "anytls";

            return (
              <button
                key={option.key}
                aria-checked={selected}
                aria-disabled={disabled}
                className={`inline-flex items-center gap-1 whitespace-nowrap rounded-full px-3 py-1 text-xs font-semibold transition-colors ${
                  selected
                    ? `${landingToneClass[option.tone]} ring-1 ring-inset ring-current`
                    : "bg-slate-500/10 text-default-600 hover:bg-slate-500/20 dark:bg-slate-400/15 dark:text-slate-300"
                }${disabled ? " cursor-not-allowed opacity-50 hover:bg-slate-500/10" : ""}`}
                disabled={disabled}
                role="radio"
                title={disabled ? anytlsReason : undefined}
                type="button"
                onClick={() => onChange(option.key)}
              >
                {selected && <span aria-hidden>✓</span>}
                {option.label}
                {option.tag && (
                  <span className="font-normal opacity-80">· {option.tag}</span>
                )}
              </button>
            );
          })}
        </div>
      </div>
      {anytlsReason && current !== "anytls" && (
        <p className="text-xs text-default-500">
          AnyTLS 暂不可用：{anytlsReason}
        </p>
      )}
      {current && value !== current && (
        <p className="text-xs font-medium text-warning-600 dark:text-warning-400">
          换协议后链接会变，保存后请重新「复制链接」
        </p>
      )}
    </div>
  );
}

// 「我自己的节点」: the user pastes their own node link; the server parses and
// validates it and only the protocol and address are shown back.
export function ChainTargetInput({
  value,
  currentSummary,
  error,
  onChange,
}: {
  value: string;
  currentSummary?: string;
  error?: string;
  onChange: (value: string) => void;
}) {
  const [parsed, setParsed] = useState<ChainParseResult | null>(null);
  const [parseError, setParseError] = useState("");
  const [checking, setChecking] = useState(false);
  const seq = useRef(0);

  useEffect(() => {
    const link = value.trim();

    setParsed(null);
    setParseError("");
    if (!link) {
      setChecking(false);

      return;
    }
    const current = ++seq.current;

    setChecking(true);
    const timer = window.setTimeout(() => {
      void parseChainLink(link).then((res) => {
        if (current !== seq.current) return;
        setChecking(false);
        if (res.code === 0 && res.data) setParsed(res.data);
        else setParseError(res.msg || "链接无法解析");
      });
    }, 600);

    return () => window.clearTimeout(timer);
  }, [value]);

  return (
    <div className="space-y-2">
      {currentSummary && (
        <div className="flex min-w-0 items-center gap-2 text-sm">
          <span className="shrink-0 text-default-500">当前节点</span>
          {/* Plan 225 (P2-4): a long host must not widen the dialog. The
              w-0 + flex-1 wrapper adds nothing to the form's min-content
              width (a truncated chip still would), and takes the rest of
              the row; the chip keeps its natural size up to that. */}
          <span className="flex w-0 min-w-0 flex-1">
            <Chip
              className="min-w-0 max-w-full text-default-600"
              size="sm"
              title={currentSummary}
              variant="bordered"
            >
              <span className="block min-w-0 truncate">{currentSummary}</span>
            </Chip>
          </span>
        </div>
      )}
      <Textarea
        aria-label="我的节点链接"
        description={
          currentSummary ? "留空 = 保持当前节点，链接不变" : undefined
        }
        errorMessage={error}
        isInvalid={!!error}
        label={
          <TipLabel
            text="我的节点链接"
            tip="支持 ss://（含 SS2022）、vless://（含 VLESS Encryption）、vmess://、trojan://、hysteria2://、socks5://、http(s)://"
          />
        }
        maxRows={4}
        minRows={2}
        placeholder="粘贴你自己的节点链接，例如 ss://… 或 vless://…"
        value={value}
        variant="bordered"
        onChange={(e) => onChange(e.target.value)}
      />
      {checking && <p className="text-xs text-default-500">正在解析链接…</p>}
      {parseError && !checking && (
        <p className="text-xs text-danger">{parseError}</p>
      )}
      {parsed && !checking && (
        <div className="flex min-w-0 flex-wrap items-center gap-2 rounded-lg border border-divider p-2 text-sm">
          <span className="text-default-500">将连接到</span>
          <Chip color="secondary" size="sm" variant="flat">
            {parsed.protocolLabel}
          </Chip>
          <span className="min-w-0 max-w-full break-all font-mono text-foreground">
            {parsed.summary.split(" · ").slice(1).join(" · ")}
          </span>
          {parsed.name && (
            <span className="text-xs text-default-500">（{parsed.name}）</span>
          )}
          {parsed.udp && (
            <span className="w-full text-xs text-default-500">
              UDP 节点无法预先检测，保存后请用客户端实测
            </span>
          )}
        </div>
      )}
      <ChainSaveNote />
    </div>
  );
}
