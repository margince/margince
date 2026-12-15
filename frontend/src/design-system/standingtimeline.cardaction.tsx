// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "./applink";
import type { TimelineMark } from "./standingtimeline";

// Keyed by chip, so arming one card's return never ends another's.
const returning = new WeakMap<HTMLElement, AbortController>();

// With no overlay holding focus by then, the action opened nothing to return from.
const OPENS_WITHIN_MS = 1000;

const inOverlay = (node: Element | null): boolean =>
  Boolean(node?.closest('[role="dialog"], [popover]'));

// A dialog an action opens unmounts the card, action and all. It then has no
// opener to return focus to, so the card's mark takes it back.
function returnFocusTo(owner: HTMLElement | null): void {
  if (!owner) {
    return;
  }
  returning.get(owner)?.abort();
  const watch = new AbortController();
  returning.set(owner, watch);
  const { signal } = watch;
  const page = owner.ownerDocument;
  const stop = () => {
    watch.abort();
    if (returning.get(owner) === watch) {
      returning.delete(owner);
    }
  };
  const settle = () => {
    if (signal.aborted) {
      return;
    }
    const at = page.activeElement;
    if (!owner.isConnected) {
      stop();
    } else if (at === null || at === page.body) {
      stop();
      owner.focus();
    }
  };
  page.addEventListener(
    "focusin",
    (event) => {
      if (!(event.target instanceof Element) || !inOverlay(event.target)) {
        stop();
      }
    },
    { signal },
  );
  page.addEventListener("focusout", () => requestAnimationFrame(settle), {
    signal,
  });
  const late = setTimeout(() => {
    if (!owner.isConnected || !inOverlay(page.activeElement)) {
      stop();
    }
  }, OPENS_WITHIN_MS);
  signal.addEventListener("abort", () => clearTimeout(late));
}

export function CardAction({
  mark,
  owner,
}: Readonly<{ mark: TimelineMark; owner: () => HTMLElement | null }>) {
  const { action, onOpen, href } = mark;
  if (onOpen) {
    return (
      <button
        type="button"
        className="cell-link standing-timeline-action"
        onClick={() => {
          returnFocusTo(owner());
          onOpen();
        }}
      >
        {action}
      </button>
    );
  }
  return href ? (
    <AppLink className="cell-link standing-timeline-action" href={href}>
      {action}
    </AppLink>
  ) : null;
}
