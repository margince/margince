// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createContext, type ReactNode, useContext } from "react";
import { createPortal } from "react-dom";

// The line under a timeline row's words that RowLine draws into; undefined
// outside a row, null until the row has drawn it.
export const RowLineSlot = createContext<HTMLElement | null | undefined>(
  undefined,
);

/**
 * RowLine draws its children on a line of their own under a timeline row's
 * words, wherever in the row they are mounted. A row's verbs show on hover; a
 * question the reader owes an answer to (how a meeting went) does not hide.
 * Outside a row it draws them where they stand.
 */
export function RowLine({ children }: Readonly<{ children: ReactNode }>) {
  const slot = useContext(RowLineSlot);
  if (slot === undefined) {
    return <>{children}</>;
  }
  return slot ? createPortal(children, slot) : null;
}
