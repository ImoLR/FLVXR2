import type { WarmPoolState } from "@/pages/tunnel/warm-pool-tag";

/**
 * Plan 395: the 预热 saving of one forward from an engine's 1 h window — the
 * 利群 front's stats file (server entries; the panel builds that view in
 * go-backend leikwan_warm_ms.go) or the im.gamer App's getState
 * forwards[].warmStats (手机本地, built here). Keep both in step:
 *   现连 (cold) = coldMs = median of the LeiKwan client's own latest_tcp
 *     readings (one per TCP selection) — the pool's own dial is a loopback
 *     connect and shows nothing of the client's setup to the relay;
 *   预热 (extra) = (takeMs + lostMs + deadN × 现连) / warmN — take time, time
 *     lost on dead pooled conns and their redial;
 *   saved = 现连 − 预热; 命中 = warmN / (warmN + missN);
 *   ≥ 10 warm streams and ≥ 3 现连 readings, else 「预热中 · 数据不足」.
 */
export interface LkWarmStats {
  /** pool size on the engine now (0 = no pool) */
  size: number;
  warmN: number;
  missN: number;
  deadN: number;
  takeMs: number;
  lostMs: number;
  coldN: number;
  coldMs: number;
  windowS: number;
}

export const LK_WARM_MIN_WARM = 10;
export const LK_WARM_MIN_COLD = 3;
const DEAD_REASON_RATIO = 0.05;

const round1 = (v: number) => Math.round(v * 10) / 10;
const n = (v: unknown) => (typeof v === "number" && Number.isFinite(v) ? v : 0);

/** null = no pool / nothing usable → the caller keeps today's chip. */
export function lkWarmView(
  raw: LkWarmStats | null | undefined,
  opt: { from: string; to: string; phone?: boolean; poolSize?: number },
): WarmPoolState | null {
  if (!raw || typeof raw !== "object") return null;
  const size = n(raw.size);
  const warmN = Math.max(0, n(raw.warmN));
  const missN = Math.max(0, n(raw.missN));
  const deadN = Math.min(Math.max(0, n(raw.deadN)), warmN);
  const coldN = Math.max(0, n(raw.coldN));

  if (size <= 0) return null;
  const streams = warmN + missN;
  const hitPct = streams > 0 ? Math.round((warmN * 100) / streams) : 0;
  const coldMs = coldN > 0 ? round1(n(raw.coldMs)) : 0;
  const extraMs =
    warmN > 0
      ? round1((n(raw.takeMs) + n(raw.lostMs) + deadN * coldMs) / warmN)
      : 0;
  const enough = warmN >= LK_WARM_MIN_WARM && coldN >= LK_WARM_MIN_COLD;
  const savedMs = enough ? round1(coldMs - extraMs) : 0;
  const poolSize = opt.poolSize ?? size;
  const state: WarmPoolState = {
    status: !enough ? "warming" : savedMs >= 0 ? "faster" : "slower",
    savedMs,
    hitPct,
    coldMs,
    extraMs,
    warmN,
    kind: "leikwan",
    windowMin: n(raw.windowS) >= 60 ? Math.round(n(raw.windowS) / 60) : 60,
    streams,
    minWarm: LK_WARM_MIN_WARM,
    coldN,
    minCold: LK_WARM_MIN_COLD,
    poolSize,
    hostSize: size,
    hops: [
      {
        from: opt.from,
        to: opt.to,
        warmN,
        hitPct,
        coldMs,
        extraMs,
        savedMs: enough ? savedMs : undefined,
        deadN: raw.deadN ? deadN : undefined,
        enough,
        streams,
        coldN,
        lk: true,
        phone: opt.phone || undefined,
        poolSize,
      },
    ],
  };

  if (!enough && warmN >= LK_WARM_MIN_WARM) state.note = "现连读数不足";
  if (
    state.status === "slower" &&
    warmN > 0 &&
    deadN / warmN >= DEAD_REASON_RATIO
  )
    state.reason = "预热连接常被对方断开";

  return state;
}
