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
import { IconAction } from "../design-system/iconaction";
import { useT } from "../i18n";
import { useCanMutate, useCanWrite } from "../lib/capability";
import { unwrap } from "../lib/problem";
import { EditAction } from "./edit";
import { useEntityName } from "./entityref";
import {
  type counterpartyRef,
  invalidateAfterEdge,
  orNull,
  type Relationship,
  type RelationshipScope,
  relationshipEditFields,
  roleEditable,
  roleSent,
  scopeCopy,
} from "./relationships";

/**
 * useEdgeVerbs says which verbs one edge offers this reader. An edge may hang on
 * the record at its other end, so the server answers per edge and the page's own
 * write right does not. `refusedReasonId` names an archived page's sentence:
 * there the verbs the role holds stay, disabled, whatever each edge answers.
 */
export function useEdgeVerbs(refusedReasonId?: string): Readonly<{
  mayEdit: (rel: Relationship) => boolean;
  mayRemove: (rel: Relationship) => boolean;
}> {
  const canMutate = useCanMutate();
  const roleEdits = useCanWrite("relationship", "update");
  const roleRemoves = useCanWrite("relationship", "delete");
  if (refusedReasonId) {
    return { mayEdit: () => roleEdits, mayRemove: () => roleRemoves };
  }
  return {
    mayEdit: (rel) => canMutate && rel.can_update === true,
    mayRemove: (rel) => canMutate && rel.can_archive === true,
  };
}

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

// A row's glyph says nothing about which row, so its name carries the record.
export function RemoveRelationshipAction({
  counterparty,
  refusedReasonId,
  onRemove,
}: Readonly<{
  counterparty: ReturnType<typeof counterpartyRef>;
  refusedReasonId?: string;
  onRemove: () => void;
}>) {
  const t = useT();
  const { name } = useEntityName(
    counterparty?.kind ?? "company",
    counterparty?.id,
  );
  const verb = t("rel.remove");
  return (
    <IconAction
      action="remove"
      label={name ? t("table.rowVerb", { verb, name }) : verb}
      reasonId={refusedReasonId}
      opensDialog
      onClick={onRemove}
      testId="remove-relationship"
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
      // The mutation is reset with the dialog, not just the row it aimed at.
      // So the next edge's dialog never opens on an earlier refusal.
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
