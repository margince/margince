// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type Ref, type RefObject, useCallback } from "react";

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

function handOn<T>(ref: Ref<T> | undefined, node: T | null) {
  if (typeof ref === "function") {
    return ref(node);
  }
  if (ref) {
    ref.current = node;
  }
}
