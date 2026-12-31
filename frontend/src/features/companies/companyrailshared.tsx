// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { EvidenceMark } from "../../design-system/evidencemark";
import { roleOf } from "../../lib/provider-status";

// Small pieces the company page's sections draw off, kept in a leaf so the
// files that import them do not import each other.

// A paged section's rows are its count only when the page is the whole set.
// Most sections omit the optional `PageInfo.total`. A cut page is a floor and not
// a count — "25" beside sixty contacts is not a smaller truth but a wrong one.
// Past the cut the count is absent, and a reader who sees no number goes and
// looks, which is the outcome a wrong number prevents.
export function wholeCount(section?: {
  data: readonly unknown[];
  page: components["schemas"]["PageInfo"];
}): number | undefined {
  if (!section || section.page.has_more) {
    return undefined;
  }
  return section.data.length;
}

// A contact's role as both company surfaces draw it: the title the server
// chose, wearing its receipt when the title was bought rather than typed.
// Null when there is no title at all — a function rather than a component so
// that absence reaches the caller as nothing, where an element that renders
// null still reads as a value and leaves an empty, padded line behind it.
//
// The rail and the glance had each been on their way to spelling this — one
// with the mark, one without — which would have made a purchased title look
// like a typed one on the card a click away from the row.
export function contactRole(
  contact: Pick<
    components["schemas"]["Company360Contact"],
    "title" | "provider_title" | "title_source"
  >,
): ReactNode {
  const role = roleOf(contact);
  if (!role) {
    return null;
  }
  // Branched on the VALUE, not on title_source: that field is optional, and a
  // server sending a purchased title without it would otherwise leave an
  // unmarked claim standing as the installation's own.
  if (contact.title_source !== "provider") {
    return role;
  }
  return (
    <EvidenceMark
      value={role}
      source={{ provenance: { kind: "connector", connector: "provider" } }}
    />
  );
}
