// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef } from "react";
import { useEndToastSession } from "../design-system/toast";
import { sessionRefused } from "../lib/session.read";

/**
 * Ends a reader's toasts once someone else, or no one, is signed in. The
 * provider sits above the sign-in boundary, so it would carry one reader's
 * messages over to the next.
 */
export function useToastsEndWithSession(
  me: Readonly<{ data?: { user?: { id: string } }; error: unknown }>,
) {
  const user = sessionRefused(me.error) ? undefined : me.data?.user?.id;
  const endToastSession = useEndToastSession();
  const holder = useRef(user);
  useEffect(() => {
    if (holder.current !== undefined && holder.current !== user) {
      endToastSession();
    }
    holder.current = user;
  }, [user, endToastSession]);
}
