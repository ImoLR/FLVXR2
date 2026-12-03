import type { LeiKwanGrant } from "@/api/leikwan-line";

import { useCallback, useEffect, useRef } from "react";

/**
 * Plan 374: the 利群 pages follow a 换主入口 without a reload.
 *
 * While a grant shown is in transition — the old 主入口 kept open (grace),
 * the 入口域名 being reserved (pending) or re-pointed (repointing) — the page
 * re-reads its light state (panel DB reads only, never the vendor) every
 * few seconds, plus once right after the earliest grace end, and stops
 * once everything settled. Hidden tab = no reads; one read on return.
 */

/** Re-read cadence while something is in transition. */
const LK_LIVE_EVERY_MS = 5_000;
/** Same transition longer than this (re-point failing…) → slow cadence. */
const LK_LIVE_SLOW_AFTER_MS = 5 * 60_000;
const LK_LIVE_SLOW_EVERY_MS = 30_000;
/** After a grant save: fast reads until the transition shows (at most). */
const LK_LIVE_KICK_MS = 30_000;
/** The re-read after a grace end comes this much later (clock / pass). */
const LK_LIVE_END_SLACK_MS = 1_500;

type Grants = readonly (LeiKwanGrant | null | undefined)[];

/** A grant whose hints change by themselves (grace / pending / re-pointing;
 *  plan 376: an old entry winding down, a client dialing a closed entry). */
export function lkGrantTransitional(g?: LeiKwanGrant | null): boolean {
  if (!g) return false;
  if (g.grace) return true;
  if (g.live?.old?.length || g.live?.attempts?.length) return true;
  const ed = g.entryDomain;

  return (
    !!ed &&
    (ed.state === "pending" || (ed.state === "ready" && !!ed.repointing))
  );
}

/** Earliest known grace end (0 = none). */
function lkGraceEnd(gs: Grants): number {
  let end = 0;

  for (const g of gs) {
    const until = g?.grace && !g.grace.dnsWait ? g.grace.until : 0;

    if (until > 0 && (end === 0 || until < end)) end = until;
  }

  return end;
}

type LiveState = { busy: boolean; end: number; sig: string; since: number };

function lkLiveState(gs: Grants, prev?: LiveState): LiveState {
  const busy = gs.some(lkGrantTransitional);
  const end = lkGraceEnd(gs);
  // What is in transition (grant id + its hint); a change restarts the
  // fast cadence.
  const sig = gs
    .filter(lkGrantTransitional)
    .map(
      (g) =>
        `${g!.id}:${g!.grace ? `${g!.grace.dnsWait ? 1 : 0}${g!.grace.until}` : "-"}:${g!.entryDomain?.state || ""}${g!.entryDomain?.repointing ? "r" : ""}:${(g!.live?.old || []).map((o) => `${o.nodeId}${o.phase}`).join("")}:${(g!.live?.attempts || []).map((a) => a.nodeId).join("")}`,
    )
    .join(",");

  return {
    busy,
    end,
    sig,
    since: prev && prev.sig === sig ? prev.since : Date.now(),
  };
}

/**
 * `grants`: what the page shows now. `refresh`: one silent re-read that
 * stores the result and returns the fresh grants (null = failed, keep the
 * cadence). Returns `kick` — call after a grant save (fast reads for a
 * minute even if the reply does not show the transition yet).
 */
export function useLkLiveRefresh(
  grants: Grants,
  refresh: () => Promise<Grants | null>,
): () => void {
  const refreshRef = useRef(refresh);
  const stateRef = useRef<LiveState>(lkLiveState(grants));
  const kickUntilRef = useRef(0);
  const scheduleRef = useRef<(now?: boolean) => void>(() => {});

  refreshRef.current = refresh;
  // The transition a save started is visible → the state drives the
  // cadence from here (the kick ends; settled = no more reads).
  const setLive = useCallback((gs: Grants) => {
    stateRef.current = lkLiveState(gs, stateRef.current);
    if (stateRef.current.busy) kickUntilRef.current = 0;
  }, []);

  useEffect(() => {
    let timer = 0;
    let inFlight = false;
    let alive = true;

    const fast = () =>
      stateRef.current.busy || Date.now() < kickUntilRef.current;
    const tick = async () => {
      timer = 0;
      if (inFlight || !alive) return;
      inFlight = true;
      try {
        const gs = await refreshRef.current();

        if (gs && alive) setLive(gs);
      } catch {
        // keep the cadence; the next read tries again
      } finally {
        inFlight = false;
      }
      schedule();
    };
    // Plans the next read (`now`: read right away, e.g. back to visible).
    const schedule = (now = false) => {
      window.clearTimeout(timer);
      timer = 0;
      if (!alive || inFlight || document.visibilityState !== "visible") return;
      if (!fast()) return;
      if (now) {
        void tick();

        return;
      }
      const s = stateRef.current;
      const t = Date.now();
      let delay =
        s.busy &&
        t - s.since > LK_LIVE_SLOW_AFTER_MS &&
        t >= kickUntilRef.current
          ? LK_LIVE_SLOW_EVERY_MS
          : LK_LIVE_EVERY_MS;

      if (s.end > 0 && s.end + LK_LIVE_END_SLACK_MS > t)
        delay = Math.min(delay, s.end + LK_LIVE_END_SLACK_MS - t);
      timer = window.setTimeout(() => void tick(), Math.max(1_000, delay));
    };
    const onVisible = () => {
      if (document.visibilityState === "visible") schedule(true);
      else {
        window.clearTimeout(timer);
        timer = 0;
      }
    };

    scheduleRef.current = schedule;
    document.addEventListener("visibilitychange", onVisible);
    schedule();

    return () => {
      alive = false;
      window.clearTimeout(timer);
      scheduleRef.current = () => {};
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, []);

  // A render with a different transition (load(), pull-to-refresh, a save)
  // → re-plan from it.
  const next = lkLiveState(grants, stateRef.current);
  const key = `${next.busy ? 1 : 0}|${next.end}|${next.sig}`;

  useEffect(() => {
    setLive(grants);
    scheduleRef.current();
    // grants is read through `key` (what matters for the cadence).
  }, [key]);

  return useCallback(() => {
    kickUntilRef.current = Date.now() + LK_LIVE_KICK_MS;
    scheduleRef.current();
  }, []);
}
