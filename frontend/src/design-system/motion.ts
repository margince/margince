import { useEffect, useState } from "react";

/**
 * Motion primitives for the design system.
 *
 * One rule governs everything here, and it is the interesting half: under
 * `prefers-reduced-motion` an animation jumps to its **end** state, never to
 * nothing. Where the UI waits on a completion, the end state includes having
 * FIRED that completion, or the sequence stops dead for exactly the users who
 * asked for less motion (ADR-0076 Decision 5c).
 */

/**
 * Whether the viewer has asked for reduced motion.
 *
 * Subscribed rather than read once: the preference can change while the page is
 * open (a system setting, or a screen recorder turning it on), and a component
 * that read it at mount would keep animating for the rest of the session.
 */
export function usePrefersReducedMotion(): boolean {
  const [reduced, setReduced] = useState(() => matches());

  useEffect(() => {
    const query = globalThis.matchMedia?.("(prefers-reduced-motion: reduce)");
    if (!query) {
      return;
    }
    const listen = () => setReduced(query.matches);
    query.addEventListener("change", listen);
    return () => query.removeEventListener("change", listen);
  }, []);

  return reduced;
}

function matches(): boolean {
  return (
    globalThis.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false
  );
}

/**
 * How long an entry choreography owns the screen. Past this the document has
 * been introduced, and anything that mounts later renders in its end state.
 *
 * It is a ceiling over the longest sequence any surface runs, not a
 * per-surface number:
 * an intro that is still mid-flight when a remount lands should finish where it
 * was going rather than be cut off by a shorter budget.
 */
export const INTRO_MS = 2400;

/**
 * Whether an entry animation should PLAY, which is true once per document load
 * and not once per mount.
 *
 * The distinction is the whole point. A React remount is not a page load — a
 * background refetch, a notice appearing, a parent re-branching all replace the
 * subtree — and a surface that keys its intro to the mount replays the whole
 * choreography on every one of them. Copy that types itself out again, after
 * the reader has already read it, reads as the page reloading under them.
 *
 * What is recorded is a DEADLINE, stamped by the first mount: the moment the
 * document stops being newly loaded. Anything mounting before it plays, anything
 * after it renders the end state.
 *
 * A deadline rather than a "spent" flag set on a timer, and the difference is a
 * real hole: a timer belongs to the mount that started it, so an unmount cancels
 * it and the next mount starts a fresh one — a surface that remounts every couple
 * of seconds would keep pushing the finish line out and replay its intro every
 * time. An absolute instant cannot be pushed. It also needs no timer at all,
 * which is one fewer thing to cancel.
 *
 * It is kept on the document element rather than in a module variable because
 * the document is what the rule is about: a real page load builds a new one and
 * the intro comes back with it, which is exactly when a reader expects to see
 * it. It is also then observable — a test or a browser can read when this
 * document stopped being new.
 */
const INTRO_UNTIL = "marginceIntroUntil";

export function useDocumentIntro(): boolean {
  // Decided once, at mount, and held: the deadline passes while this component is
  // alive, and a surface whose intro is mid-flight must not lose its animation
  // halfway through it.
  const [play] = useState(() => {
    const root = document.documentElement;
    const until = Number(root.dataset[INTRO_UNTIL]);
    if (Number.isFinite(until)) {
      return performance.now() < until;
    }
    // The first mount in this document is the one that starts the clock.
    root.dataset[INTRO_UNTIL] = String(performance.now() + INTRO_MS);
    return true;
  });

  return play;
}
