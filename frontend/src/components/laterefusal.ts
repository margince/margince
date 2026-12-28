// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRef } from "react";
import { useToast } from "../design-system/toast";

/**
 * A refusal its surface draws itself, unless that surface has unmounted, or
 * sits in a dialog playing its exit, by the time the server answers. Then it
 * is a toast. `anchor` goes on an element drawn for as long as the surface is.
 * `refused` goes on the mutation hook: `mutate` drops its own after unmount.
 */
export function useLateRefusal<Anchor extends Element>(
  say: (error: Error) => string,
) {
  const toast = useToast();
  const anchor = useRef<Anchor>(null);
  const refused = (error: Error) => {
    if (!anchor.current || anchor.current.closest("[inert]")) {
      toast.show(say(error), { tone: "danger", sticky: true });
    }
  };
  return { anchor, refused };
}
