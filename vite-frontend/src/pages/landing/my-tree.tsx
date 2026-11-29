import type { ReactNode } from "react";
import type { EntryLabelMap } from "@/components/entry-label";
import type { ForwardChainInfo, ForwardExternalInfo } from "@/api/line-chain";
import type { TreeExternal } from "@/api/landing-tree";

import { useEffect, useState } from "react";
import { ChevronRight, CornerDownRight, Link2 } from "lucide-react";

import { ChainLinkButton } from "./chain-links";
import { LandingTone, Pill } from "./pill";

import { formatInAddress } from "@/pages/forward/address";

// Plan 327 — 我的节点 tree. Under a node card hang its children (every
// forward whose target is the node, and 「链式出口 → 外部节点」 when 链式代理
// is on); under an 外部节点 card the 线路机加速 (plan 108 chain) and 端口转发
// (plan 284) forwards that use it. A thin violet line with ├ ticks and a └ on
// the last row (CSS `flvx-mytree-*` in globals.css, mmwx relay-row style);
// up to 3 rows show, the rest fold behind 「再显示 N 条」. Round 2: the
// 链式出口 row (orange, ⤷) is always the last row and never folds away —
// 链式代理 is a catch-all on the node's inbound (plan 177), so the direct link
// and every forward above leave through the external node, fail closed.

/** The forward-list fields the tree reads (GET /forward/list items). */
export interface TreeForward {
  id: number;
  name: string;
  userId?: number;
  userName?: string;
  tunnelName?: string;
  inIp?: string;
  inPort?: number;
  status: number;
  mode?: string;
  landingNodeId?: number;
  chain?: ForwardChainInfo;
  externalNode?: ForwardExternalInfo;
  entryLabels?: EntryLabelMap;
}

export type TreeKidKind = "forward" | "chain-exit" | "line" | "port";

export interface TreeKid {
  /** forward:<id> or exit:<node id> — also the focus target key. */
  key: string;
  kind: TreeKidKind;
  forward?: TreeForward;
  /** chain-exit: the 外部节点 the node exits through (state applied /
   * syncing / error, reason = why it is not in effect). */
  exit?: {
    id: number;
    name: string;
    protocolLabel?: string;
    state?: string;
    reason?: string;
  };
}

/** 外部节点 card of the tree; virtual = a pasted 线路机 link not in the list. */
export interface TreeExternalCard extends TreeExternal {
  key: string;
  virtual?: boolean;
}

export const KID_LIMIT = 3;

const KID_META: Record<TreeKidKind, { label: string; tone: LandingTone }> = {
  forward: { label: "转发", tone: "purple" },
  // rendered by ChainExitRow (orange, CSS flvx-mytree-kid-chain)
  "chain-exit": { label: "链式出口", tone: "amber" },
  line: { label: "线路机加速", tone: "cyan" },
  port: { label: "端口转发", tone: "purple" },
};

/** 入口 text like the forward row (专属域名 / IP in inIp, + N more). */
export function forwardEntryText(forward: TreeForward): string {
  const ip = (forward.inIp || "").replace(/\s/g, "");

  if (!ip) return "";

  return formatInAddress(ip, forward.inPort || 0);
}

function KidStatus({ forward }: { forward: TreeForward }) {
  if (forward.chain && forward.chain.state !== "active") {
    return forward.chain.state === "failed" ? (
      <Pill title={forward.chain.error} tone="red">
        未生效
      </Pill>
    ) : (
      <Pill tone="amber">准备中</Pill>
    );
  }
  if (forward.status === 1) return <Pill tone="green">正常</Pill>;
  if (forward.status === 0) return <Pill tone="amber">暂停</Pill>;

  return <Pill tone="red">异常</Pill>;
}

/**
 * 「全部流量从「X」出去（本节点 + 上面 N 条转发）›」 — the last row under a
 * chained node (N = forwards to the node). Failed = red: the node's inbound is
 * blocked (never direct), so the node and those forwards do not connect.
 */
function ChainExitRow({
  kid,
  forwards,
  glow,
  compact,
  onLocateExit,
}: {
  kid: TreeKid;
  forwards: number;
  glow: boolean;
  /** phones: 「（本节点 + 上面 N 条转发）」 on its own smaller line */
  compact: boolean;
  onLocateExit?: (externalId: number) => void;
}) {
  const exit = kid.exit;

  if (!exit) return null;
  const failed = exit.state === "error";
  const syncing = exit.state === "syncing";
  const name = <span className="font-bold">{exit.name}</span>;
  const text = failed ? (
    forwards > 0 ? (
      `⚠ 链式代理未生效：本节点和 ${forwards} 条转发都不通`
    ) : (
      "⚠ 链式代理未生效：本节点暂时不通"
    )
  ) : forwards > 0 ? (
    <>
      全部流量从「{name}」出去
      <span
        className={compact ? "block text-xs font-medium" : "whitespace-nowrap"}
      >
        （本节点 + 上面 {forwards} 条转发）
      </span>
    </>
  ) : (
    <>本节点的流量从「{name}」出去</>
  );
  const via = `我的外部节点「${exit.name}」${exit.protocolLabel ? `（${exit.protocolLabel}）` : ""}`;
  const title = failed
    ? `链式代理未生效：${exit.reason || "外部节点暂时不能用"}。本节点${forwards > 0 ? `和经它的 ${forwards} 条转发` : ""}的连接会失败，不会改走直连`
    : `本节点的直连链接${forwards > 0 ? `和上面 ${forwards} 条转发` : ""}都从${via}出去；外部节点不通时连接会失败，不会改走直连`;

  return (
    <div
      className={`flvx-mytree-kid flvx-mytree-kid-chain${failed ? " flvx-mytree-kid-chain-failed" : ""}`}
      data-mytree-chain-exit={failed ? "failed" : syncing ? "syncing" : "on"}
      data-mytree-kid={kid.key}
    >
      <button
        className={`flvx-mytree-kid-box flvx-mytree-chain-row flex min-h-9 w-full items-center gap-1.5 rounded-md px-2.5 py-1.5 text-left text-sm font-semibold${glow ? " flvx-mytree-glow" : ""}`}
        disabled={!onLocateExit}
        title={title}
        type="button"
        onClick={() => onLocateExit?.(exit.id)}
      >
        <CornerDownRight aria-hidden className="h-4 w-4 shrink-0" />
        <span className="min-w-0 flex-1 leading-snug">{text}</span>
        {syncing && <Pill tone="amber">同步中</Pill>}
        {onLocateExit && (
          <ChevronRight aria-hidden className="h-4 w-4 shrink-0" />
        )}
      </button>
    </div>
  );
}

function KidRow({
  kid,
  glow,
  compact,
  onGlowEnd,
}: {
  kid: TreeKid;
  glow: boolean;
  compact: boolean;
  onGlowEnd: () => void;
}) {
  const meta = KID_META[kid.kind];
  const forward = kid.forward;
  const tag = <Pill tone={meta.tone}>{meta.label}</Pill>;

  if (!forward) return null;
  const entry = forwardEntryText(forward);
  const label =
    kid.kind === "line" ? forward.tunnelName || forward.name : forward.name;
  const sub =
    kid.kind === "line"
      ? forward.name !== label
        ? forward.name
        : ""
      : forward.tunnelName || "";

  return (
    <div className="flvx-mytree-kid" data-mytree-kid={kid.key}>
      <div
        className={`flvx-mytree-kid-box rounded-md px-2.5 py-1.5${glow ? " flvx-mytree-glow" : ""}`}
      >
        <div className="flex min-h-6 items-center gap-2">
          {tag}
          <span
            className="min-w-0 flex-1 truncate text-sm font-medium"
            title={label}
          >
            {label}
            {!compact && sub && (
              <span className="ml-1.5 text-xs font-normal text-default-500">
                · {sub}
              </span>
            )}
          </span>
          {!compact && entry && (
            <span
              className="hidden max-w-[40%] shrink truncate text-xs tabular-nums text-default-600 md:inline"
              title={`入口 ${entry}`}
            >
              入口 {entry}
            </span>
          )}
          {!compact && <KidStatus forward={forward} />}
          <span className="shrink-0">
            {/* Plan 339: 「复制链接 | ▦」 — every child row has its own QR. */}
            <ChainLinkButton
              qr
              className="h-7 min-h-7 px-2"
              forward={forward}
              ring={glow}
              onPressed={onGlowEnd}
            />
          </span>
        </div>
        {compact && (
          <div className="mt-0.5 flex min-w-0 items-center gap-1.5 text-xs text-default-500">
            <span className="min-w-0 flex-1 truncate tabular-nums">
              {entry ? `入口 ${entry}` : "入口准备中"}
              {sub ? ` · ${sub}` : ""}
            </span>
            <KidStatus forward={forward} />
          </div>
        )}
      </div>
    </div>
  );
}

/**
 * The child rows under one card. `forceOpen` = a focus target is folded
 * away (the fold opens by itself on arrival). `folded` (plan 339 r2) = the
 * card was tapped shut: only a 「展开 N 条」 row stays.
 */
export function TreeKids({
  kids,
  glowKey,
  compact,
  forceOpen = false,
  folded = false,
  onUnfold,
  onGlowEnd,
  onLocateExit,
  tone = "forward",
}: {
  kids: TreeKid[];
  glowKey: string;
  compact: boolean;
  forceOpen?: boolean;
  folded?: boolean;
  onUnfold?: () => void;
  onGlowEnd: () => void;
  onLocateExit?: (externalId: number) => void;
  tone?: "forward" | "external";
}) {
  const [all, setAll] = useState(false);

  // An arrival on a folded row opens the fold (and it stays open).
  useEffect(() => {
    if (forceOpen) setAll(true);
  }, [forceOpen]);
  if (!kids.length) return null;
  if (folded)
    return (
      <div
        className={`flvx-mytree-kids${tone === "external" ? " flvx-mytree-kids-ext" : ""}`}
        data-mytree-kids=""
        data-mytree-kids-folded=""
      >
        <div className="flvx-mytree-kid flvx-mytree-kid-fold">
          <button
            className="flvx-mytree-fold inline-flex h-7 items-center gap-1 rounded-full px-3 text-xs font-semibold"
            data-mytree-fold="folded"
            type="button"
            onClick={onUnfold}
          >
            {`展开 ${kids.length} 条`}
          </button>
        </div>
      </div>
    );
  // The 链式出口 row stays last and outside the fold.
  const pinned = kids.filter((kid) => kid.kind === "chain-exit");
  const foldable = kids.filter((kid) => kid.kind !== "chain-exit");
  const forwards = kids.filter((kid) => kid.kind === "forward").length;
  const shown = all ? foldable : foldable.slice(0, KID_LIMIT);
  const rest = foldable.length - KID_LIMIT;

  return (
    <div
      className={`flvx-mytree-kids${tone === "external" ? " flvx-mytree-kids-ext" : ""}`}
      data-mytree-kids=""
    >
      {shown.map((kid) => (
        <KidRow
          key={kid.key}
          compact={compact}
          glow={glowKey === kid.key}
          kid={kid}
          onGlowEnd={onGlowEnd}
        />
      ))}
      {rest > 0 && (
        <div className="flvx-mytree-kid flvx-mytree-kid-fold">
          <button
            className="flvx-mytree-fold inline-flex h-7 items-center gap-1 rounded-full px-3 text-xs font-semibold"
            data-mytree-fold={all ? "less" : "more"}
            type="button"
            onClick={() => setAll(!all)}
          >
            {all ? "收起" : `再显示 ${rest} 条`}
          </button>
        </div>
      )}
      {pinned.map((kid) => (
        <ChainExitRow
          key={kid.key}
          compact={compact}
          forwards={forwards}
          glow={glowKey === kid.key}
          kid={kid}
          onLocateExit={onLocateExit}
        />
      ))}
    </div>
  );
}

/** 外部节点 card (name, protocol, address, owner, uses). */
export function ExternalNodeCard({
  card,
  owner,
  chainUsers,
  glow,
  compact,
  onLocateNode,
}: {
  card: TreeExternalCard;
  owner?: ReactNode;
  /** names of the panel nodes exiting through it (链式代理). */
  chainUsers: { id: number; name: string }[];
  glow: boolean;
  compact: boolean;
  onLocateNode: (nodeId: number) => void;
}) {
  const full =
    card.host && card.port
      ? `${card.host.includes(":") ? `[${card.host}]` : card.host}:${card.port}`
      : "";
  // Round 2: a pasted (virtual) card is named after its forward, so the
  // address line is never a repeat of the name any more.
  const address = full;

  return (
    <div
      className={`rounded-xl border border-divider bg-content1 px-3 py-2.5 shadow-sm${glow ? " flvx-mytree-glow" : ""}`}
      data-mytree-external={card.key}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-1.5">
        <Link2
          aria-hidden
          className="h-4 w-4 shrink-0 text-indigo-500 dark:text-indigo-300"
        />
        <span
          className="min-w-0 max-w-full truncate text-sm font-bold"
          title={card.name}
        >
          {card.name}
        </span>
        {card.protocolLabel && <Pill tone="pink">{card.protocolLabel}</Pill>}
        {owner}
        {card.virtual && (
          <Pill
            title="线路机转发里直接粘贴的节点链接，不在「外部节点」列表里"
            tone="slate"
          >
            未加入外部节点列表
          </Pill>
        )}
        {!compact && address && (
          <span className="min-w-0 truncate text-xs tabular-nums text-default-500">
            {address}
          </span>
        )}
        {chainUsers.length > 0 && (
          <button
            className="inline-flex max-w-full shrink-0 items-center gap-1 whitespace-nowrap rounded-full bg-orange-500/15 px-2 text-xs font-semibold leading-[18px] text-orange-700 hover:brightness-95 dark:bg-orange-400/15 dark:text-orange-300"
            data-mytree-chain-users=""
            title={`链式出口：${chainUsers.map((n) => n.name).join("、")}`}
            type="button"
            onClick={() => onLocateNode(chainUsers[0].id)}
          >
            被 {chainUsers.length} 个面板节点用作链式出口
            <ChevronRight aria-hidden className="h-3 w-3" />
          </button>
        )}
      </div>
      {compact && address && (
        <p className="mt-1 truncate text-xs tabular-nums text-default-500">
          {address}
        </p>
      )}
    </div>
  );
}
