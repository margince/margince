// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { WorklistItem } from "./worklist.queries";

/** Whether the reader pinned this row: the row's own `pinned` reason. */
export function isPinned(item: WorklistItem): boolean {
  return (item.because ?? []).some((why) => why.kind === "pinned");
}
