// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import type { Relationship } from "../../components/relationships";
import { scopeQueryKey } from "../../components/relationships.edges";
import { EditRelationshipAction } from "../../components/relationshipverbs";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { unwrap } from "../../lib/problem";

type DealRole = NonNullable<
  components["schemas"]["Contact360"]["deal_roles"]
>["data"][number];

// Each seat's Edit, for a reader who may change one. The deal's Committee card
// lists only current seats, so an ended seat's dates are corrected here.
export function useSeatEdit(
  contactId: string | undefined,
  anySeat: boolean,
): (role: DealRole) => ReactNode {
  const t = useT();
  const canUpdate = useCanWrite("relationship", "update");
  const scope = { contact_id: contactId ?? "" };
  const edges = useQuery({
    queryKey: [...scopeQueryKey(scope), "deal_stakeholder", "every-page"],
    queryFn: () => fetchEverySeat(scope),
    enabled: canUpdate && anySeat && contactId != null,
  });
  const byId = new Map((edges.data ?? []).map((edge) => [edge.id, edge]));
  return (role) => {
    const edge = byId.get(role.relationship_id);
    // A grant withdrawn after the read keeps the cached edges, not the verb.
    if (!canUpdate || !edge) {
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
  };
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
