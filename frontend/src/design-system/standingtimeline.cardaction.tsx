// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "./applink";
import type { TimelineMark } from "./standingtimeline";

let release: (() => void) | undefined;

// A dialog an action opens unmounts the card, action and all. It then has no
// opener to return focus to, so the card's mark takes it back.
function returnFocusTo(owner: HTMLElement | null): void {
  release?.();
  if (!owner) {
    return;
  }
  const page = owner.ownerDocument;
  const stop = () => {
    page.removeEventListener("focusin", onIn);
    page.removeEventListener("focusout", onOut);
    release = undefined;
  };
  const onIn = (event: FocusEvent) => {
    const to = event.target;
    if (!(to instanceof Element) || !to.closest('[role="dialog"], [popover]')) {
      stop();
    }
  };
  const onOut = () => {
    requestAnimationFrame(() => {
      if (release !== stop) {
        return;
      }
      if (!owner.isConnected) {
        stop();
      } else if (
        page.activeElement === null ||
        page.activeElement === page.body
      ) {
        stop();
        owner.focus();
      }
    });
  };
  page.addEventListener("focusin", onIn);
  page.addEventListener("focusout", onOut);
  release = stop;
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
