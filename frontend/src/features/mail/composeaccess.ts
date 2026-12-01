// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import { useCanWriteRecord } from "../../lib/capability";
import { contactQuery } from "../../lib/contact.queries";
import { leadKey } from "../../lib/leadkeys";
import { unwrap } from "../../lib/problem";

/**
 * Whether this member may change the contact or lead the mail window is
 * about. The row's own `writable` flag answers it, as on the record page.
 * `readOnly` is the row's explicit "no", so a row not yet read does not shut
 * Send. Mail may go out on a contact the role cannot edit, so a role gap is
 * left to the server's refusal.
 */
export function useComposeAccess(
  open: boolean,
  entityType: string,
  entityId: string,
) {
  const asked = open && entityId !== "";
  const contact = useQuery({
    ...contactQuery(entityType === "contact" ? entityId : undefined),
    enabled: asked && entityType === "contact",
  });
  const lead = useQuery({
    queryKey: leadKey(entityId),
    queryFn: async () =>
      unwrap(
        await api.GET("/leads/{id}", { params: { path: { id: entityId } } }),
      ),
    enabled: asked && entityType === "lead",
  });
  const kind =
    entityType === "contact" || entityType === "lead" ? entityType : null;
  const record = asked ? (contact.data ?? lead.data) : undefined;
  const mayWrite = useCanWriteRecord(kind ?? "contact", record);
  return {
    kind,
    record,
    mayWrite,
    readOnly: kind !== null && record?.writable === false,
  };
}

export type ComposeAccess = ReturnType<typeof useComposeAccess>;
