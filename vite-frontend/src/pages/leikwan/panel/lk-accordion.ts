import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { flushSync } from "react-dom";

import { keepElementAt } from "@/hooks/use-keep-in-place";
import { findScrollParent } from "@/utils/group-accordion";

/**
 * Plan 353 (利群汇聚 only): one-open lists where the tapped row never moves.
 *
 * Plan 351 collapses the open row A above the tapped row B and scrolls back
 * by A's height in the same frame. That fails when A is taller than the
 * scroll offset (near the page top): the page tops out at 0 and B jumps up.
 * Here, when there is no room, A is NOT collapsed yet: B opens, A stays open
 * as a "pending close" and nothing above B changes (Δ 0). The same applies
 * to an open row BELOW whose collapse would make the page shorter than the
 * current scroll position (the browser would clamp and B would move down).
 *
 * Option C (shipped): a pending row closes silently at the next scroll stop
 * once its open part is entirely off-screen (above: same-frame scroll-back;
 * below: only if the page stays long enough). Never during a touch / mouse
 * drag or momentum: 150 ms without scroll events, or scrollend (where
 * supported) + a short settle — wheel notches fire scrollend between notches.
 * Listeners exist only while something is pending.
 * Option B: set this to false — a pending row then stays open until the next
 * tap in its list (same room check), no scroll listeners at all.
 */
export const LK_CLOSE_PENDING_ON_SCROLL_STOP = true;

const SCROLL_STOP_MS = 150;
const SCROLLEND_SETTLE_MS = 80;
const HEAD = ":scope > [data-expand-head], :scope > [data-group-header]";
const BODY = ":scope > [data-expand-body], :scope > [data-group-body]";
// What a closed row shows instead of its body (desktop 专线: the one-line
// forward summary), kept invisible while open so its height is known.
const CLOSED = ":scope > [data-group-closed]";

/** Where a row's open part is and how much the row shrinks when it closes. */
function collapseOf(el: HTMLElement | undefined) {
  const body = el?.querySelector<HTMLElement>(BODY);

  if (!el || !body) return null;
  const r = body.getBoundingClientRect();
  const closed = el.querySelector<HTMLElement>(CLOSED);

  return {
    top: r.top,
    bottom: r.bottom,
    h: Math.max(0, r.height - (closed ? closed.offsetHeight : 0)),
  };
}

let accSeq = 0;

/** Props for one row of the list (spread onto LkExpandCard / a group). */
export interface LkAccItem {
  open: boolean;
  onTap: (head?: HTMLElement | null) => void;
  "data-lk-acc": string;
  "data-lk-acc-key": string;
}

interface AccState<K> {
  /** the last tapped row (what 「专线」 preselect / jumps mean by "open") */
  open: K | null;
  /** rows still shown open whose close was deferred */
  pending: K[];
}

interface View {
  top: number;
  bottom: number;
  scroll: number;
  max: number;
}

// The visible area of the scroller (desktop <main>) or of the page (phone /
// App WebView). Taller of innerHeight / clientHeight = conservative bottom
// and max scroll (a dynamic toolbar never makes us under-estimate).
function viewOf(scroller: HTMLElement | null): View {
  if (scroller) {
    const top = scroller.getBoundingClientRect().top + scroller.clientTop;

    return {
      top,
      bottom: top + scroller.clientHeight,
      scroll: scroller.scrollTop,
      max: scroller.scrollHeight - scroller.clientHeight,
    };
  }
  const doc = document.scrollingElement || document.documentElement;
  const height = Math.max(window.innerHeight, doc.clientHeight);

  return {
    top: 0,
    bottom: height,
    scroll: window.scrollY,
    max: doc.scrollHeight - height,
  };
}

function scrollByInstant(scroller: HTMLElement | null, dy: number) {
  if (Math.abs(dy) < 0.5) return;
  (scroller ?? window).scrollBy({ top: dy, behavior: "instant" });
}

/**
 * `keys` (optional): rows that exist; a row that is gone is forgotten (like
 * useExpandOne). Leave it out when the rows may vanish during a reload.
 */
export function useLkAccordion<K extends string | number>(keys?: readonly K[]) {
  const [id] = useState(() => `lk-acc-${++accSeq}`);
  const [state, setState] = useState<AccState<K>>({ open: null, pending: [] });
  const stateRef = useRef(state);
  // After render 1 of a tap: decide which other open rows can close now.
  const decideRef = useRef<{ head: HTMLElement; top: number } | null>(null);
  // After the render that closed rows: scroll back so `el` stays at `top`.
  const keepRef = useRef<{ el: HTMLElement; top: number } | null>(null);

  const keysRef = useRef(keys);

  stateRef.current = state;
  keysRef.current = keys;

  const present = (k: K | null) => k !== null && (!keys || keys.includes(k));
  const stale =
    (state.open !== null && !present(state.open)) ||
    state.pending.some((k) => !present(k));

  useEffect(() => {
    if (!stale) return;
    const now = keysRef.current;
    const ok = (k: K | null) => k !== null && (!now || now.includes(k));

    setState((s) => ({
      open: ok(s.open) ? s.open : null,
      pending: s.pending.filter((k) => ok(k)),
    }));
  }, [stale]);

  const items = useCallback(() => {
    const map = new Map<string, HTMLElement>();

    document
      .querySelectorAll<HTMLElement>(`[data-lk-acc="${id}"]`)
      .forEach((el) => map.set(el.dataset.lkAccKey || "", el));

    return map;
  }, [id]);

  // Rows (other than the tapped one) whose open part can disappear now
  // without moving the tapped row: above it only while the scroller can
  // scroll back by that much, below it only while the page stays at least
  // as long as the current scroll position needs. Gone / unmounted rows
  // (closed 专线, other tab) close at once — nothing on screen changes.
  const closableNow = useCallback(
    (pending: K[], head: HTMLElement) => {
      const map = items();
      const scroller = findScrollParent(head);
      const view = viewOf(scroller);
      const above: { k: K; h: number; top: number }[] = [];
      const below: { k: K; h: number; top: number }[] = [];
      const out: K[] = [];

      pending.forEach((k) => {
        const el = map.get(String(k));
        const c = collapseOf(el);

        if (!el || !c || c.h < 0.5) {
          out.push(k);

          return;
        }
        const entry = { k, h: c.h, top: c.top };

        if (el.compareDocumentPosition(head) & Node.DOCUMENT_POSITION_FOLLOWING)
          above.push(entry);
        else below.push(entry);
      });
      let room = view.scroll;

      above
        .sort((a, b) => a.top - b.top)
        .forEach((c) => {
          if (c.h <= room + 0.5) {
            out.push(c.k);
            room -= c.h;
          }
        });
      let space = view.max - view.scroll;

      below
        .sort((a, b) => b.top - a.top)
        .forEach((c) => {
          if (c.h <= space + 0.5) {
            out.push(c.k);
            space -= c.h;
          }
        });

      return out;
    },
    [items],
  );

  useLayoutEffect(() => {
    const keep = keepRef.current;

    keepRef.current = null;
    if (keep) keepElementAt(keep.el, keep.top);
    const decide = decideRef.current;

    decideRef.current = null;
    if (!decide || !decide.head.isConnected) return;
    // Render 1 changed nothing above the tapped row (normally drift 0).
    keepElementAt(decide.head, decide.top);
    const close = closableNow(state.pending, decide.head);

    if (!close.length) return;
    keepRef.current = {
      el: decide.head,
      top: decide.head.getBoundingClientRect().top,
    };
    // Re-renders synchronously, before paint; the effect above then scrolls
    // back by what collapsed above.
    setState((s) => ({
      open: s.open,
      pending: s.pending.filter((k) => !close.includes(k)),
    }));
  }, [state, closableNow]);

  const tap = useCallback(
    (key: K, headEl?: HTMLElement | null) => {
      const cur = stateRef.current;
      const item = items().get(String(key));
      const head =
        headEl || item?.querySelector<HTMLElement>(HEAD) || item || null;

      if (!head) {
        // Not on screen (cannot happen for a tap): plain accordion.
        setState({
          open: cur.open === key ? null : key,
          pending: [],
        });

        return;
      }
      const top = head.getBoundingClientRect().top;

      if (cur.pending.includes(key)) {
        // An explicit close of a pending row: plan 351 keep-in-place (its
        // own open part is below its header; a clamp is allowed here).
        keepRef.current = { el: head, top };
        setState({
          open: cur.open,
          pending: cur.pending.filter((k) => k !== key),
        });

        return;
      }
      // Render 1: the tapped row opens (or closes, if it was the open one);
      // every other open row stays open for now, so nothing above moves.
      // The layout effect then closes whatever can close without a jump.
      decideRef.current = { head, top };
      setState({
        open: cur.open === key ? null : key,
        pending:
          cur.open !== null && cur.open !== key
            ? [...cur.pending, cur.open]
            : cur.pending,
      });
    },
    [items],
  );

  // Option C: close pending rows at a scroll stop once they are off-screen.
  const pendingSig = state.pending.map(String).join("\n");

  useEffect(() => {
    if (!LK_CLOSE_PENDING_ON_SCROLL_STOP || !pendingSig) return;
    const map = items();
    const first = stateRef.current.pending
      .map((k) => map.get(String(k)))
      .find(Boolean);

    if (!first) {
      // Not on screen any more (other tab / gone): close silently.
      setState((s) => ({ open: s.open, pending: [] }));

      return;
    }
    const scroller = findScrollParent(first);
    const target: HTMLElement | Window = scroller ?? window;
    let timer = 0;
    let touches = 0;
    let mouse = false;
    let moved = false;

    const closeOffscreen = () => {
      const s = stateRef.current;
      const rows = items();
      const view = viewOf(scroller);
      const gone: K[] = [];
      const below: { k: K; h: number; top: number }[] = [];
      // Everything on screen sits below the lowest row closing above the
      // screen: its bottom edge moves by exactly what disappears up there.
      let anchor: HTMLElement | null = null;
      let before = -Infinity;

      s.pending.forEach((k) => {
        const el = rows.get(String(k));
        const r = collapseOf(el);

        if (!el || !r) gone.push(k);
        else if (r.bottom <= view.top + 0.5) {
          gone.push(k);
          const bottom = el.getBoundingClientRect().bottom;

          if (bottom > before) {
            anchor = el;
            before = bottom;
          }
        } else if (r.top >= view.bottom - 0.5)
          below.push({ k, h: r.h, top: r.top });
      });
      let space = view.max - view.scroll;

      below
        .sort((a, b) => b.top - a.top)
        .forEach((c) => {
          if (c.h <= space + 0.5) {
            gone.push(c.k);
            space -= c.h;
          }
        });
      if (!gone.length) return;
      const kept = anchor as HTMLElement | null;

      // DOM change + scroll-back in this one task: no paint in between.
      flushSync(() =>
        setState((cur) => ({
          open: cur.open,
          pending: cur.pending.filter((k) => !gone.includes(k)),
        })),
      );
      if (kept?.isConnected)
        scrollByInstant(scroller, kept.getBoundingClientRect().bottom - before);
    };
    const check = () => {
      window.clearTimeout(timer);
      timer = 0;
      if (touches > 0 || mouse || !moved) return;
      moved = false;
      closeOffscreen();
    };
    const later = (ms = SCROLL_STOP_MS) => {
      window.clearTimeout(timer);
      timer = window.setTimeout(check, ms);
    };
    const onScrollEnd = () => later(SCROLLEND_SETTLE_MS);
    const onScroll = () => {
      moved = true;
      later();
    };
    const onTouch = (e: TouchEvent) => {
      touches = e.touches.length;
      if (touches) window.clearTimeout(timer);
      else later();
    };
    const onMouseDown = () => {
      mouse = true;
    };
    const onMouseUp = () => {
      mouse = false;
      later();
    };
    const opts: AddEventListenerOptions = { passive: true };

    target.addEventListener("scroll", onScroll, opts);
    // scrollend (where supported) = after the finger lifted and momentum /
    // smooth scrolling ended; the debounce above covers the rest.
    target.addEventListener("scrollend", onScrollEnd, opts);
    window.addEventListener("touchstart", onTouch, opts);
    window.addEventListener("touchend", onTouch, opts);
    window.addEventListener("touchcancel", onTouch, opts);
    window.addEventListener("mousedown", onMouseDown, opts);
    window.addEventListener("mouseup", onMouseUp, opts);

    return () => {
      window.clearTimeout(timer);
      target.removeEventListener("scroll", onScroll);
      target.removeEventListener("scrollend", onScrollEnd);
      window.removeEventListener("touchstart", onTouch);
      window.removeEventListener("touchend", onTouch);
      window.removeEventListener("touchcancel", onTouch);
      window.removeEventListener("mousedown", onMouseDown);
      window.removeEventListener("mouseup", onMouseUp);
    };
  }, [pendingSig, items]);

  const open = present(state.open) ? state.open : null;
  const isOpen = (key: K) =>
    present(key) && (key === open || state.pending.includes(key));

  return {
    /** the last tapped row (pending rows are not "the open one") */
    open,
    isOpen,
    tap,
    /** programmatic open (「去连接」 jumps): only this row, nothing pending */
    show: (key: K) => setState({ open: key, pending: [] }),
    close: () => setState({ open: null, pending: [] }),
    item: (key: K): LkAccItem => ({
      open: isOpen(key),
      onTap: (head?: HTMLElement | null) => tap(key, head),
      "data-lk-acc": id,
      "data-lk-acc-key": String(key),
    }),
  };
}
