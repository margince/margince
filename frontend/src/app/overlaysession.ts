// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useContext, useEffect, useRef } from "react";
import { BulkUndoContext } from "../components/bulkundo";
import { useFilePreview } from "../design-system/filepreview";
import { useEndToastSession } from "../design-system/toast";

/**
 * Ends a reader's toasts, open file and bulk undo once someone else, or no
 * one, is signed in. Their providers sit above the sign-in boundary, so each
 * would stay on screen for the next reader.
 */
export function useOverlaysEndWithSession(
  me: Readonly<{ data?: { user?: { id: string } }; error: unknown }>,
) {
  // `useMe` reports an error beside data only once that answer is over.
  const user = me.error ? undefined : me.data?.user?.id;
  const endToastSession = useEndToastSession();
  const preview = useFilePreview();
  const setUndoQueue = useContext(BulkUndoContext);
  const holder = useRef(user);
  useEffect(() => {
    if (holder.current !== undefined && holder.current !== user) {
      endToastSession();
      preview?.close();
      setUndoQueue?.([]);
    }
    holder.current = user;
  }, [user, endToastSession, preview, setUndoQueue]);
}
