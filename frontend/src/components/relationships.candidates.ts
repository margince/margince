// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the Add form's picker lists: who is searched, the caption a row carries,
// and why a row cannot be picked.

import type { QueryClient } from "@tanstack/react-query";
import type { MessageKey } from "../i18n/en";
import {
  type Candidate,
  searchContactCandidates,
} from "../lib/relationshipcandidates";
import { companyReferenceQuery } from "./entityref.queries";
import { anchoredOnPick, type EdgeOption } from "./relationships.edges";

// The server refuses an edge that hangs on a record the reader may not change,
// so such a row says so before it is picked.
export function pickRefusal(
  option: EdgeOption,
  candidate: Candidate,
  t: (key: MessageKey) => string,
): string | undefined {
  if (candidate.writable === true || !anchoredOnPick(option)) {
    return undefined;
  }
  return t(
    option.entity === "contact"
      ? "contact.attachRefused"
      : "record.attachRefused",
  );
}

export async function withCompanyCaption(
  client: QueryClient,
  candidate: Candidate,
  failedName: string,
): Promise<Candidate> {
  if (!candidate.companyId) return candidate;
  try {
    const reference = await client.fetchQuery(
      companyReferenceQuery(candidate.companyId),
    );
    return { ...candidate, detail: reference?.name ?? undefined };
  } catch {
    // Company captions must not withhold readable deal choices.
    return { ...candidate, detail: failedName };
  }
}

export async function searchUnseatedContacts(
  query: string,
  dealCompany: string,
  seated?: readonly string[],
) {
  const [own, all] = await Promise.all([
    searchContactCandidates(query, dealCompany),
    query.trim() ? searchContactCandidates(query) : [],
  ]);
  const skip = new Set(query.trim() ? [] : seated);
  return [...own, ...all].filter((contact) => {
    if (skip.has(contact.id)) return false;
    skip.add(contact.id);
    return true;
  });
}
