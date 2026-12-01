// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { useCanWriteRecord } from "../../lib/capability";
import { confirmedContactRow, contactQuery } from "../../lib/contact.queries";
import { leadKey } from "../../lib/leadkeys";
import { unwrap } from "../../lib/problem";

const ACCESS_REFRESH_MS = 60_000;

/**
 * Whether this member may change the contact or lead the mail window is
 * about. The row's own `writable` flag answers it, as on the record page.
 * `readOnly` is the row's explicit "no", so a row not yet read does not shut
 * Send. A failed re-read is no answer either, and only the query for this
 * record's kind counts. Mail may go out on a contact the role cannot edit, so
 * a role gap is left to the server's refusal.
 */
export function useComposeAccess(
  open: boolean,
  entityType: string,
  entityId: string,
) {
  const asked = open && entityId !== "";
  const queries = useQueryClient();
  // A grant or revoke made elsewhere reaches this window by these reads. They
  // run on open, on return to the window and once a minute while it is open.
  const fresh = {
    refetchOnMount: "always",
    refetchOnWindowFocus: "always",
    refetchInterval: ACCESS_REFRESH_MS,
  } as const;
  const contact = useQuery({
    ...fresh,
    ...contactQuery(entityType === "contact" ? entityId : undefined),
    enabled: asked && entityType === "contact",
  });
  const lead = useQuery({
    ...fresh,
    queryKey: leadKey(entityId),
    queryFn: async () =>
      unwrap(
        await api.GET("/leads/{id}", { params: { path: { id: entityId } } }),
      ),
    enabled: asked && entityType === "lead",
  });
  const kind: "contact" | "lead" | null =
    entityType === "contact" || entityType === "lead" ? entityType : null;
  const contactRow =
    asked && kind === "contact" ? confirmedContactRow(contact) : undefined;
  const leadRow =
    asked && kind === "lead" ? confirmedContactRow(lead) : undefined;
  const record = contactRow ?? leadRow;
  const mayWrite = useCanWriteRecord(kind ?? "contact", record);
  return {
    kind,
    record,
    mayWrite,
    refresh: () => {
      if (kind !== null) {
        void queries.invalidateQueries({
          queryKey:
            kind === "contact"
              ? contactQuery(entityId).queryKey
              : leadKey(entityId),
        });
      }
    },
    readOnly: kind !== null && record?.writable === false,
  };
}

export type ComposeAccess = ReturnType<typeof useComposeAccess>;
