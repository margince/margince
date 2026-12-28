// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import type { Relationship } from "../../components/relationships";
import { scopeQueryKey } from "../../components/relationships.edges";
import {
  EditRelationshipAction,
  useEdgeVerbs,
} from "../../components/relationshipverbs";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { unwrap } from "../../lib/problem";

type DealRole = NonNullable<
  components["schemas"]["Contact360"]["deal_roles"]
>["data"][number];

/**
 * SeatEdit is one seat's Edit, for a reader who may change it. The deal's
 * Committee card lists only current seats, so an ended seat's dates are
 * corrected here. Every card shares one read of the contact's seat edges.
 */
export function SeatEdit({
  contactId,
  role,
}: Readonly<{ contactId: string; role: DealRole }>) {
  const t = useT();
  const canUpdate = useCanWrite("relationship", "update");
  const { mayEdit } = useEdgeVerbs();
  const scope = { contact_id: contactId };
  const edges = useQuery({
    queryKey: [...scopeQueryKey(scope), "deal_stakeholder", "every-page"],
    queryFn: () => fetchEverySeat(scope),
    enabled: canUpdate,
  });
  const edge = edges.data?.find((seat) => seat.id === role.relationship_id);
  // A grant withdrawn after the read keeps the cached edges, not the verb.
  if (!canUpdate || !edge || !mayEdit(edge)) {
    return null;
  }
  return (
    <span className="ct-seat-edit">
      <EditRelationshipAction
        rel={edge}
        scope={scope}
        label={t("contact.deals.editSeat", {
          deal: role.deal_title ?? t("contact.deals.untitled"),
        })}
      />
    </span>
  );
}

// Every seat edge of the contact, page by page. A seat whose edge sits past
// the first page still gets its Edit.
async function fetchEverySeat(scope: {
  contact_id: string;
}): Promise<Relationship[]> {
  const seats: Relationship[] = [];
  let cursor: string | undefined;
  do {
    const page = unwrap(
      await api.GET("/relationships", {
        params: {
          query: { ...scope, kind: "deal_stakeholder", limit: 200, cursor },
        },
      }),
    );
    seats.push(...page.data);
    cursor = page.page.has_more
      ? (page.page.next_cursor ?? undefined)
      : undefined;
  } while (cursor);
  return seats;
}
