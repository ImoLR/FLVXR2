// Plan 146: a 15 s "new" hint — a thin ring with a small comet dot running around an element.
// Cost model: the ring is a static, masked 2px band; only the inner conic-gradient layer rotates
// (CSS transform/opacity animation, compositor thread) one lap at a time with a rest in between.
// One IntersectionObserver while waiting to play, a 15 s setTimeout plus one rest timer per lap
// while playing, nothing at all after the 15 s (the ring is unmounted).
// Plan 169: plays on every page visit until the element was clicked once (no create trigger).
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";

import {
  ONBOARDING_HINT_EVENT,
  OnboardingHintKey,
  completeOnboardingHint,
  pendingOnboardingHint,
} from "@/utils/onboarding-hints";

export const ONBOARDING_RING_MS = 15000;

const subscribe = (listener: () => void) => {
  window.addEventListener(ONBOARDING_HINT_EVENT, listener);
  window.addEventListener("storage", listener);

  return () => {
    window.removeEventListener(ONBOARDING_HINT_EVENT, listener);
    window.removeEventListener("storage", listener);
  };
};

// At most one ring plays at a time: a newly starting ring stops the previous one.
let stopCurrent: (() => void) | null = null;

// One element per hint plays per page visit (e.g. the first visible 「复制链接」 of many rule rows).
// The claim is released when that element unmounts, so the next visit plays again.
const claims = new Map<OnboardingHintKey, object>();

const setClaim = (hint: OnboardingHintKey, owner: object | null) => {
  if (owner) claims.set(hint, owner);
  else claims.delete(hint);
  window.dispatchEvent(new Event(ONBOARDING_HINT_EVENT));
};

export function useOnboardingHint(
  hint: OnboardingHintKey,
  { enabled = true }: { enabled?: boolean } = {},
) {
  const self = useRef({}).current;
  const open = useSyncExternalStore(
    subscribe,
    () =>
      pendingOnboardingHint(hint) &&
      (!claims.has(hint) || claims.get(hint) === self),
    () => false,
  );
  const [element, setElement] = useState<HTMLElement | null>(null);
  const [active, setActive] = useState(false);
  const [played, setPlayed] = useState(false);
  const eligible = enabled && open && !played;

  useEffect(() => {
    if (!eligible || !element) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (!entries.some((entry) => entry.isIntersecting)) return;
        observer.disconnect();
        // Another copy of the element (table + card view) may have claimed it already.
        if (claims.has(hint) || !pendingOnboardingHint(hint)) return;
        setPlayed(true);
        setActive(true);
        setClaim(hint, self);
      },
      { threshold: 0.6 },
    );

    observer.observe(element);

    return () => observer.disconnect();
  }, [eligible, element, hint, self]);

  useEffect(
    () => () => {
      if (claims.get(hint) === self) setClaim(hint, null);
    },
    [hint, self],
  );

  useEffect(() => {
    if (!active) return;
    const stop = () => setActive(false);

    stopCurrent?.();
    stopCurrent = stop;
    const timer = window.setTimeout(stop, ONBOARDING_RING_MS);

    return () => {
      window.clearTimeout(timer);
      if (stopCurrent === stop) stopCurrent = null;
    };
  }, [active]);

  const complete = useCallback(() => {
    setActive(false);
    completeOnboardingHint(hint);
  }, [hint]);

  // The ref is only attached while the hint can play, so once one element has claimed the hint
  // the other rule rows don't re-render or get observed.
  return { ref: eligible || active ? setElement : undefined, active, complete };
}

// Render inside a `position: relative` element; it hugs that element's rounded border.
// Plan 390: `strong` (opt-in, only the 手机本地 first-run cards) = a thicker, brighter band with a
// soft glow and a comet that laps without rests while the ring is on (the cards move it from card
// to card, so it has no 15 s cut-off of its own); paused while off-screen. Every other ring keeps
// the plan 146 look.
export function OnboardingRing({
  active,
  strong = false,
}: {
  active: boolean;
  strong?: boolean;
}) {
  if (!active) return null;

  return <OnboardingRingPlaying strong={strong} />;
}

// The comet runs one lap, then rests (static band only, no animation running) and starts again.
// While nothing animates the compositor stays idle, so the 15 s cost is roughly halved.
const ONBOARDING_LAP_REST_MS = 2600;

function OnboardingRingPlaying({ strong }: { strong: boolean }) {
  const ringRef = useRef<HTMLSpanElement | null>(null);
  const [ratio, setRatio] = useState(1);
  const [lap, setLap] = useState(true);
  // Plan 390: the strong ring's endless lap stops while the ring is off-screen.
  const [hidden, setHidden] = useState(false);
  const restTimer = useRef<number | undefined>(undefined);

  // One size read when the ring starts: the rotating layer is stretched to the element's aspect
  // ratio so the dot travels around wide buttons and selects at an even pace.
  useLayoutEffect(() => {
    const ring = ringRef.current;

    if (!ring || !ring.offsetHeight) return;
    setRatio(Math.max(1, ring.offsetWidth / ring.offsetHeight));
  }, []);
  useEffect(() => () => window.clearTimeout(restTimer.current), []);
  useEffect(() => {
    const ring = ringRef.current;

    if (!strong || !ring || typeof IntersectionObserver !== "function") return;
    const observer = new IntersectionObserver((entries) => {
      const last = entries[entries.length - 1];

      if (last) setHidden(!last.isIntersecting);
    });

    observer.observe(ring);

    return () => observer.disconnect();
  }, [strong]);

  return (
    <span
      ref={ringRef}
      aria-hidden
      className={`flvx-onboarding-ring${strong ? " flvx-onboarding-ring--strong" : ""}`}
      data-ring-paused={strong && hidden ? "" : undefined}
    >
      <span className="flvx-onboarding-ring__band">
        <span
          className="flvx-onboarding-ring__scale"
          style={{ transform: `translate(-50%, -50%) scaleX(${ratio})` }}
        >
          <span
            className="flvx-onboarding-ring__spin"
            data-lap={strong || lap ? "" : undefined}
            onAnimationEnd={
              strong
                ? undefined
                : () => {
                    setLap(false);
                    restTimer.current = window.setTimeout(
                      () => setLap(true),
                      ONBOARDING_LAP_REST_MS,
                    );
                  }
            }
          />
        </span>
      </span>
    </span>
  );
}

// For elements that can't take a ref or children (the bridge's native select): an always-present
// box over the element that is both the observed anchor and the ring host.
export function OnboardingAnchor({
  hint,
}: {
  hint: Pick<ReturnType<typeof useOnboardingHint>, "ref" | "active">;
}) {
  return (
    <span
      ref={hint.ref}
      aria-hidden
      className="pointer-events-none absolute inset-0 rounded-[inherit]"
    >
      <OnboardingRing active={hint.active} />
    </span>
  );
}
