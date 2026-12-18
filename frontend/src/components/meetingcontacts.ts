// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

type Activity = components["schemas"]["Activity"];

/**
 * The contacts a meeting is filed under whose names the page already holds.
 * A contact the page holds no name for is left out rather than shown unnamed.
 */
export function namedContactsOf(
  activity: Pick<Activity, "links">,
  knownContacts: ReadonlyMap<string, string>,
): { id: string; name: string }[] {
  return (activity.links ?? []).flatMap((link) => {
    const name =
      link.entity_type === "contact"
        ? knownContacts.get(link.entity_id)
        : undefined;
    return name ? [{ id: link.entity_id, name }] : [];
  });
}
