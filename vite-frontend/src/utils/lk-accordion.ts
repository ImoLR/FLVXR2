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
 * Plan 353 (利群汇聚): one-open lists where the tapped row never moves.
 * Plan 372: shared — 我的节点 (pages/landing.tsx 地区 / 用户 / 服务器 / 外部节点
 * groups) uses the same lists (moved here from pages/leikwan/panel/).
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
 *
 * Plan 355: closing a row by its own header (the open one or a pending one)
 * near the page bottom no longer moves it either — see the bottom filler
 * below (works the same with option B or C).
 *
 * Plan 365 (one direction per tap): a tap never changes anything visible
 * above/below except the tapped row. Another open row closes on the tap only
 * when its open part is entirely off-screen (above the screen + room to
 * scroll back, or below the screen + page long enough); one that is still
 * partly on screen stays pending and closes later (option C scroll stop once
 * off-screen, or a later tap). So a tap only opens the tapped row downward or
 * closes it upward — nothing above it slides at the same time.
 */
export const LK_CLOSE_PENDING_ON_SCROLL_STOP = true;

const SCROLL_STOP_MS = 150;
const SCROLLEND_SETTLE_MS = 80;
const HEAD = ":scope > [data-expand-head], :scope > [data-group-header]";
const BODY = ":scope > [data-expand-body], :scope > [data-group-body]";
// What a closed row shows instead of its body (desktop 专线: the one-line
// forward summary), kept invisible while open so its height is known.
const CLOSED = ":scope > [data-group-closed]";
// Plan 372 (opt-in, 我的节点 groups): the row's open part runs from its body
// to the row's own bottom edge — the 「收起」 footer and the frame padding /
// border below the body exist only while open. Rows without it (利群汇聚)
// measure the body alone, as before.
const REST = "data-lk-acc-rest";

/** Where a row's open part is and how much the row shrinks when it closes. */
function collapseOf(el: HTMLElement | undefined) {
  const body = el?.querySelector<HTMLElement>(BODY);

  if (!el || !body) return null;
  const r = body.getBoundingClientRect();
  const closed = el.querySelector<HTMLElement>(CLOSED);
  const rest = el.hasAttribute(REST)
    ? Math.max(0, el.getBoundingClientRect().bottom - r.bottom)
    : 0;

  return {
    top: r.top,
    bottom: r.bottom + rest,
    h: Math.max(0, r.height + rest - (closed ? closed.offsetHeight : 0)),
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

/*
 * Plan 355: the bottom filler. Closing a row removes its open part BELOW its
 * header, so the page gets shorter. Near the page bottom the scroll position
 * would then be past the new end: the browser clamps it and the tapped
 * header jumps DOWN (the bottom twin of the 353 top case). A transparent
 * extra bit at the end of the page (利群 <LkBottomFiller/>, 我的节点; 页面底部补一段
 * （同背景）) takes the missing height in the same frame, before paint, so the
 * header stays put and the page background simply continues below the list.
 * It only ever shrinks by its part below the visible
 * area (never by anything on screen): while the user scrolls up, after any
 * re-render (more content above pushes it down), on resize. At the top of
 * the page nothing can clamp, so it goes completely; also on a tab switch
 * (dropLkFiller) and with the page (unmount). Listeners only while > 0.
 */
let fillerEl: HTMLElement | null = null;
let fillerH = 0;
let fillerListening = false;

function onFillerScroll() {
  trimLkFiller();
}

function setFiller(h: number) {
  fillerH = fillerEl && h > 0.5 ? h : 0;
  if (fillerEl) fillerEl.style.height = fillerH ? `${fillerH}px` : "";
  if (fillerH && !fillerListening) {
    fillerListening = true;
    // capture: <main> (desktop) scroll events do not bubble to window
    window.addEventListener("scroll", onFillerScroll, {
      capture: true,
      passive: true,
    });
    window.addEventListener("resize", onFillerScroll, { passive: true });
  } else if (!fillerH && fillerListening) {
    fillerListening = false;
    window.removeEventListener("scroll", onFillerScroll, { capture: true });
    window.removeEventListener("resize", onFillerScroll);
  }
}

/** Ref of the filler element (the end of the 利群 / 我的节点 page content). */
export function lkFillerRef(el: HTMLElement | null) {
  // Mount: starts at height 0. Unmount (route change): gone, listeners off.
  setFiller(0);
  fillerEl = el;
}

/** Tab switch: the other tab never inherits the extra bit (补的一段). */
export function dropLkFiller() {
  if (fillerH) setFiller(0);
}

/** The filler under the same scroller as `el` (else it cannot help). */
function fillerFor(el: HTMLElement) {
  const f = fillerEl;

  return f?.isConnected && findScrollParent(f) === findScrollParent(el)
    ? f
    : null;
}

/** Drop the part of the filler that is below the visible area. */
export function trimLkFiller() {
  const f = fillerEl;

  if (!fillerH || !f) return;
  if (!f.isConnected) {
    setFiller(0);

    return;
  }
  const view = viewOf(findScrollParent(f));
  // Never more than the room below the screen: the scroll stays valid.
  const cut =
    view.scroll <= 0.5
      ? fillerH
      : Math.min(
          fillerH,
          f.getBoundingClientRect().bottom - view.bottom,
          view.max - view.scroll,
        );

  if (cut > 0.5) setFiller(fillerH - cut);
}

/**
 * Before a render that removes `h` px below `head` (a row closing by its own
 * header): grow the filler so the page stays long enough for the current
 * scroll position (no clamp, `head` keeps its place).
 */
function roomBelow(head: HTMLElement, h: number) {
  if (h < 0.5 || !fillerFor(head)) return;
  const view = viewOf(findScrollParent(head));

  if (view.scroll <= 0.5) return;
  const need = h - (view.max - view.scroll);

  if (need > 0.5) setFiller(fillerH + Math.ceil(need));
}

/**
 * keepElementAt after a render, plus a safety net: if `el` moved DOWN because
 * the page got shorter below it and the scroller clamped (a collapse that
 * roomBelow under-estimated), the filler gives the room back first so the
 * same-frame scroll can restore it.
 */
function holdAt(el: HTMLElement, top: number) {
  if (!el.isConnected) return;
  const drift = el.getBoundingClientRect().top - top;

  if (drift > 0.5 && fillerFor(el)) {
    const view = viewOf(findScrollParent(el));
    const need = drift - (view.max - view.scroll);

    if (need > 0.5) setFiller(fillerH + Math.ceil(need));
  }
  keepElementAt(el, top);
}

/**
 * Plan 351's keep-in-place for a single LkExpandCard (not in a one-open
 * list) with the plan 355 filler: call `keep(head, closing)` right before
 * the open state changes.
 */
export function useLkKeep() {
  const pending = useRef<{ el: HTMLElement; top: number } | null>(null);
  const [seq, setSeq] = useState(0);

  useLayoutEffect(() => {
    const next = pending.current;

    if (!next) return;
    pending.current = null;
    holdAt(next.el, next.top);
    trimLkFiller();
  }, [seq]);

  return useCallback(
    (head: HTMLElement | null | undefined, closing: boolean) => {
      if (!head) return;
      if (closing)
        roomBelow(head, collapseOf(head.parentElement ?? undefined)?.h ?? 0);
      pending.current = { el: head, top: head.getBoundingClientRect().top };
      setSeq((value) => value + 1);
    },
    [],
  );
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
  // Plan 365: and only when that open part is entirely off-screen (above:
  // its bottom at/above the screen top; below: its top at/below the screen
  // bottom). Anything still visible stays pending (closes at a scroll stop
  // once off-screen, option C, or on a later tap).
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

        if (
          el.compareDocumentPosition(head) & Node.DOCUMENT_POSITION_FOLLOWING
        ) {
          if (c.bottom <= view.top + 0.5) above.push(entry);
        } else if (c.top >= view.bottom - 0.5) below.push(entry);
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
    if (keep) holdAt(keep.el, keep.top);
    const decide = decideRef.current;

    decideRef.current = null;
    if (!decide || !decide.head.isConnected) {
      trimLkFiller();

      return;
    }
    // Render 1 changed nothing above the tapped row (normally drift 0).
    holdAt(decide.head, decide.top);
    const close = closableNow(state.pending, decide.head);

    if (!close.length) {
      trimLkFiller();

      return;
    }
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
        // An explicit close of a pending row: its own open part is below its
        // header; plan 355: the filler keeps the page long enough.
        roomBelow(head, collapseOf(item)?.h ?? 0);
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
      // Plan 355: closing the open row itself shrinks the page below it.
      if (cur.open === key) roomBelow(head, collapseOf(item)?.h ?? 0);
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
  // Plan 372: stable identities (我的节点 jump effects list them as deps).
  const show = useCallback(
    (key: K) => setState({ open: key, pending: [] }),
    [],
  );
  const close = useCallback(() => setState({ open: null, pending: [] }), []);

  return {
    /** the last tapped row (pending rows are not "the open one") */
    open,
    isOpen,
    tap,
    /** programmatic open (「去连接」 jumps): only this row, nothing pending */
    show,
    close,
    item: (key: K): LkAccItem => ({
      open: isOpen(key),
      onTap: (head?: HTMLElement | null) => tap(key, head),
      "data-lk-acc": id,
      "data-lk-acc-key": String(key),
    }),
  };
}
