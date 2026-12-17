// Plan 419 round 4b: the 「线路状态」 order rule — problems first, but sorted
// ONLY when the page loads (or the account changes). Later answers (the 5 s
// refresh, a 诊断) keep every row where it is: new state shows in the pill
// only; rows that appear go to the end, rows that are gone drop out.

import type { TgLineState, TgLines, TgMyNode } from "@/api/tgpanel";

/** 不通 → 注意 → 正常 (unknown reads as 正常) → 已暂停. */
const RANK: Record<TgLineState, number> = {
  down: 0,
  warn: 1,
  ok: 2,
  unknown: 2,
  paused: 3,
};

export const stateRank = (s: TgLineState) => RANK[s] ?? 2;

/** Stable sort by state rank (the answer's order inside a group). */
export function sortByState<T>(
  items: readonly T[],
  state: (t: T) => TgLineState,
) {
  return items
    .map((t, i) => ({ t, i }))
    .sort((a, b) => stateRank(state(a.t)) - stateRank(state(b.t)) || a.i - b.i)
    .map((x) => x.t);
}

/** 我的节点 on load: grouped by server (servers with a problem first, by
 *  their worst node), problems first inside a server; stable otherwise. */
export function sortNodesOnce(data: TgLines): number[] {
  const nodes = data.nodes ?? [];
  const key = (n: TgMyNode) => data.servers[n.server]?.key ?? `#${n.server}`;
  const groups = new Map<string, TgMyNode[]>();

  nodes.forEach((n) => {
    const k = key(n);
    const g = groups.get(k);

    if (g) g.push(n);
    else groups.set(k, [n]);
  });
  const worst = (g: TgMyNode[]) =>
    Math.min(...g.map((n) => stateRank(n.status)));

  return [...groups.values()]
    .map((g, i) => ({ g, i }))
    .sort((a, b) => worst(a.g) - worst(b.g) || a.i - b.i)
    .flatMap(({ g }) => sortByState(g, (n) => n.status).map((n) => n.id));
}

/** Keep `prev`: drop ids that are gone, append new ones in the answer's order. */
export function keepOrder(prev: readonly number[], ids: readonly number[]) {
  const live = new Set(ids);
  const kept = prev.filter((id) => live.has(id));
  const known = new Set(kept);

  return [...kept, ...ids.filter((id) => !known.has(id))];
}

/** `items` in `order` (ids missing from it go last, in their own order). */
export function byOrder<T extends { id: number }>(
  items: readonly T[],
  order: readonly number[],
) {
  const pos = new Map(order.map((id, i) => [id, i]));

  return [...items].sort(
    (a, b) => (pos.get(a.id) ?? order.length) - (pos.get(b.id) ?? order.length),
  );
}

export interface TgOrder {
  /** the account it was sorted for (a switch sorts again) */
  who: string;
  lines: number[];
  nodes: number[];
}

/** The order after an answer: sorted on the first one (or another
 *  account), kept on every later one. */
export function nextOrder(
  prev: TgOrder | null,
  data: TgLines,
  who: string,
): TgOrder {
  const lineIds = data.lines.map((l) => l.id);
  const nodeIds = (data.nodes ?? []).map((n) => n.id);

  if (!prev || prev.who !== who) {
    return {
      who,
      lines: sortByState(data.lines, (l) => l.status).map((l) => l.id),
      nodes: sortNodesOnce(data),
    };
  }

  return {
    who,
    lines: keepOrder(prev.lines, lineIds),
    nodes: keepOrder(prev.nodes, nodeIds),
  };
}
