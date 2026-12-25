// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";
import type { Toast } from "../../design-system/toast";
import type { useT } from "../../i18n";
import { problemMessageOf } from "../../lib/problem";
import { seatUndo } from "../../lib/seatundo";
import {
  deleteDraft,
  draftKey,
  type SavedDraftAnchor,
  type SavedDraftFields,
  writeDraft,
} from "./composesaveddraftcalls";
import { fieldsOfDraft } from "./composesaveddraftfields";

/**
 * The Undo of a deleted draft holds the only copy of its words, so its Retry
 * stays. The write only creates, so it never replaces a newer draft.
 */
export const KEEPS_THE_WORDS = { sticky: true } as const;

// The toast's Delete outlives the composer it came from. So it is a plain call
// on the client, not a mutation owned by a component that may be gone.
export function deleteFromToast(input: {
  queryClient: QueryClient;
  toast: Toast;
  anchor: SavedDraftAnchor;
  id: string;
  t: ReturnType<typeof useT>;
  fields: SavedDraftFields;
  where: DeletedFrom;
  onDeleted: () => void;
  onRestored: (fields: SavedDraftFields) => void;
}) {
  deleteDraft(input.id).then(
    () => {
      input.queryClient.setQueryData(draftKey(input.anchor), null);
      input.onDeleted();
      input.toast.show(input.t("compose.savedDraftDeleted"), {
        action: seatUndo(
          input,
          input.t("common.undo"),
          () => restoreDeleted(input),
          KEEPS_THE_WORDS,
        ),
      });
    },
    (error: unknown) => {
      input.toast.show(problemMessageOf(error, input.t), {
        tone: "danger",
        sticky: true,
      });
    },
  );
}

/** Where the composer stands now, so an Undo can tell whether its words still belong on screen. */
export type DeletedFrom = Readonly<{
  sends: number;
  now: () => Readonly<{ sends: number; here: boolean }>;
}>;

// A new draft with the same words: the server keeps no copy of a deleted one.
// A draft written meanwhile refuses this as a conflict, which the toast names.
// After a send nothing is written. A closed composer, or one on another record,
// gets the draft on the server only.
export function restoreDeleted(input: {
  queryClient: QueryClient;
  toast: Toast;
  t: ReturnType<typeof useT>;
  anchor: SavedDraftAnchor;
  fields: SavedDraftFields;
  where: DeletedFrom;
  onRestored: (fields: SavedDraftFields) => void;
}) {
  const before = input.where.now();
  if (before.sends !== input.where.sends) {
    input.toast.show(input.t("compose.savedDraftUndoSent"), { tone: "danger" });
    return;
  }
  writeDraft({
    anchor: input.anchor,
    fields: input.fields,
    version: undefined,
    sends: input.where.sends,
  }).then(
    (saved) => {
      const after = input.where.now();
      if (after.sends !== input.where.sends) return;
      input.queryClient.setQueryData(draftKey(input.anchor), saved);
      if (after.here) input.onRestored(fieldsOfDraft(saved));
      input.toast.show(input.t("compose.savedDraftRestored"));
    },
    (error: unknown) =>
      input.toast.show(problemMessageOf(error, input.t), { tone: "danger" }),
  );
}
