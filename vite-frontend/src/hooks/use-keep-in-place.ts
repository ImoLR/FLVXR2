import { useCallback, useLayoutEffect, useRef, useState } from "react";

import { findScrollParent } from "@/utils/group-accordion";

/**
 * Plan 351 (利群汇聚): the tapped row stays exactly under the finger.
 *
 * Call `keep(el)` in the tap handler, right before the open state changes
 * (`el` = the tapped header). When an open group / row ABOVE it collapses in
 * the same render (accordion: one open at a time), the header would jump up
 * by that height; the layout effect scrolls the page back by the same amount
 * in the same frame, before paint, with no animation. Opening / closing
 * something below or the tapped row itself needs no scroll (drift 0).
 * Near the top of the page the scroll clamps at 0 (one instant move, no
 * jitter). No glide to the top (that is the 转发 / 隧道 settle, not used here)
 * and no scroll listeners: one measurement per tap.
 */
export function keepElementAt(el: HTMLElement, top: number) {
  if (!el.isConnected) return;
  const drift = el.getBoundingClientRect().top - top;

  if (Math.abs(drift) < 0.5) return;
  const scroller = findScrollParent(el);

  // "instant" ignores any CSS scroll-behavior: smooth.
  (scroller ?? window).scrollBy({ top: drift, behavior: "instant" });
}

export function useKeepInPlace() {
  const pending = useRef<{ el: HTMLElement; top: number } | null>(null);
  const [seq, setSeq] = useState(0);

  useLayoutEffect(() => {
    const next = pending.current;

    if (!next) return;
    pending.current = null;
    keepElementAt(next.el, next.top);
  }, [seq]);

  return useCallback((el: HTMLElement | null | undefined) => {
    if (!el) return;
    pending.current = { el, top: el.getBoundingClientRect().top };
    // Batched with the caller's open-state change: one render, then the
    // layout effect above (after every DOM change of that render).
    setSeq((value) => value + 1);
  }, []);
}
