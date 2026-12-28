// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type Ref,
  type RefObject,
  useCallback,
  useEffect,
  useRef,
} from "react";

/**
 * One ref for a node that a component and its caller both hold. A caller's
 * callback ref keeps its own cleanup, which React runs in place of a `null`.
 */
export function useSharedRef<T>(
  own: RefObject<T | null>,
  callers: Ref<T> | undefined,
) {
  return useCallback(
    (node: T | null) => {
      handOn(own, node);
      return handOn(callers, node);
    },
    [own, callers],
  );
}

/**
 * `useSharedRef` for a button whose node is swapped for a new one as its refusal
 * comes or goes. Focus on the old node moves to the new one, unless something
 * else has taken it. No other swap counts: a new verb in the same place is not
 * the control the reader was on.
 */
export function useRefKeepingFocus<T extends HTMLElement>(
  own: RefObject<T | null>,
  callers: Ref<T> | undefined,
  refused: boolean,
) {
  const hold = useSharedRef(own, callers);
  const dropped = useRef(false);
  const wasRefused = useRef(refused);
  useEffect(() => {
    const changed = wasRefused.current !== refused;
    const mine = dropped.current;
    wasRefused.current = refused;
    dropped.current = false;
    if (changed && mine && document.activeElement === document.body) {
      own.current?.focus({ preventScroll: true });
    }
  });
  return useCallback(
    (node: T | null) => {
      if (node === null) {
        // React lets go of a node while it is still in the page.
        dropped.current = own.current === document.activeElement;
      }
      return hold(node);
    },
    [own, hold],
  );
}

function handOn<T>(ref: Ref<T> | undefined, node: T | null) {
  if (typeof ref === "function") {
    return ref(node);
  }
  if (ref) {
    ref.current = node;
  }
}
