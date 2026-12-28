// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type Ref, type RefObject, useCallback, useRef } from "react";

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
 * `useSharedRef` for a control whose node can be swapped for a new one, as when
 * a wrapper around it comes or goes. Focus on the old node moves to the new one.
 */
export function useFocusKeepingRef<T extends HTMLElement>(
  own: RefObject<T | null>,
  callers: Ref<T> | undefined,
) {
  const hold = useSharedRef(own, callers);
  const hadFocus = useRef(false);
  return useCallback(
    (node: T | null) => {
      if (node === null) {
        // React lets go of a node while it is still in the page.
        hadFocus.current = own.current === document.activeElement;
      }
      const release = hold(node);
      if (node !== null && hadFocus.current) {
        hadFocus.current = false;
        node.focus({ preventScroll: true });
      }
      return release;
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
