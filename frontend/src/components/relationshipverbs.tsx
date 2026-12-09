// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The two verbs one relationship edge carries, Edit and Remove. The panel rows
// and the deal's committee both draw them, so both write an edge one way.

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api } from "../api/client";
import { ifMatch, requireVersion } from "../api/version";
import { ConfirmModal } from "../design-system/confirmmodal";
import { ErrorLine } from "../design-system/errorline";
import { useT } from "../i18n";
import { unwrap } from "../lib/problem";
import { EditAction } from "./edit";
import {
  invalidateAfterEdge,
  orNull,
  type Relationship,
  type RelationshipScope,
  relationshipEditFields,
  roleEditable,
  roleSent,
  scopeCopy,
} from "./relationships";

/** EditRelationshipAction opens the edge's role and dates, prefilled. */
export function EditRelationshipAction({
  rel,
  scope,
  refusedReasonId,
  label,
}: Readonly<{
  rel: Relationship;
  scope: RelationshipScope;
  refusedReasonId?: string;
  // The verb's name where the scope's own word is not enough, as on a row
  // that holds several edges.
  label?: string;
}>) {
  const t = useT();
  return (
    <EditAction
      disabledReasonId={refusedReasonId}
      label={label ?? t(scopeCopy(scope).edit)}
      savedMessage={t("rel.saveDone")}
      fields={relationshipEditFields}
      record={{
        id: rel.id,
        version: rel.version,
        role: roleEditable(rel, t),
        stored_role: rel.role ?? "",
        started_at: rel.started_at ?? "",
        ended_at: rel.ended_at ?? "",
      }}
      update={async (values, _rows, opened) => {
        // The stored role, so a shown label saved untouched keeps its spelling.
        const stored = opened?.stored_role;
        const typed = typeof values.role === "string" ? values.role : "";
        return unwrap(
          await api.PATCH("/relationships/{id}", {
            params: {
              path: { id: rel.id },
              ...ifMatch(requireVersion(opened?.version)),
            },
            body: {
              role: orNull(
                roleSent(
                  rel.kind,
                  typed,
                  t,
                  typeof stored === "string" ? [stored] : [],
                ),
              ),
              started_at: orNull(values.started_at),
              ended_at: orNull(values.ended_at),
            },
          }),
        );
      }}
      invalidate="relationships"
      recordKey="relationship"
    />
  );
}

/**
 * useRelationshipRemoval asks before an edge is removed: `ask` opens the
 * confirmation for one edge, and `dialog` is the confirmation to render.
 */
export function useRelationshipRemoval(scope: RelationshipScope): Readonly<{
  ask: (rel: Relationship) => void;
  dialog: ReactNode;
}> {
  const t = useT();
  const queryClient = useQueryClient();
  // The ROW, not its id: what the write invalidates depends on whether the edge
  // names a deal, and an id alone cannot answer that.
  const [removing, setRemoving] = useState<Relationship | null>(null);
  const remove = useMutation({
    mutationFn: async (doomed: Relationship) =>
      unwrap(
        await api.DELETE("/relationships/{id}", {
          params: { path: { id: doomed.id } },
        }),
      ),
    onSuccess: (_removed, doomed) => {
      invalidateAfterEdge(queryClient, doomed.deal_id != null);
      setRemoving(null);
    },
  });
  const dialog = (
    <ConfirmModal
      open={removing !== null}
      // The mutation is reset with the dialog, not just the row it was aimed
      // at, so the next edge's dialog never opens on an earlier refusal.
      onClose={() => {
        setRemoving(null);
        remove.reset();
      }}
      title={t(scopeCopy(scope).remove)}
      confirmLabel={t("rel.remove")}
      confirmVariant="danger"
      onConfirm={() => {
        if (removing) {
          remove.mutate(removing);
        }
      }}
      pending={remove.isPending}
    >
      <p>{t("rel.removeConfirm")}</p>
      <ErrorLine error={remove.error} />
    </ConfirmModal>
  );
  return { ask: setRemoving, dialog };
}
