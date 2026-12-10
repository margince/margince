// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { vi } from "vitest";
import type { components } from "../../../api/schema";

// Wire fixtures for the company contact list, typed against the generated
// contract rather than hand-shaped: a fixture that drifts off the contract lets
// every test go on passing while the screen reads a field the server stopped
// sending. JSX-free on purpose — `scripts/fe-uat.mjs` reads every `.tsx` under
// `src/` as a component that owes a story.

type CompanyContact = components["schemas"]["CompanyContact"];

/**
 * contactsFixture is one account holding all four engagement states.
 *
 * All four, because the states only matter in contrast: a fixture with one of
 * them proves a label renders, not that a reader can tell the four apart —
 * which is the whole job of this screen.
 */
export function contactsFixture(): CompanyContact[] {
  return [
    {
      contact_id: "p-dietmar",
      full_name: "Dietmar Rietsch",
      title: "Managing Director",
      engagement: "answered",
      last_inbound_at: "2026-08-22T09:00:00Z",
      last_outbound_at: "2026-08-28T09:00:00Z",
      strength: {
        score: 71,
        bucket: "strong",
        factors: {
          recency: 0.9,
          frequency: 0.7,
          reciprocity: 0.8,
          direction: 1,
        },
      },
    },
    {
      contact_id: "p-sabine",
      full_name: "Sabine Vogel",
      title: "Head of Partnerships",
      engagement: "waiting",
      last_inbound_at: "2026-08-30T09:00:00Z",
      strength: {
        score: 24,
        bucket: "weak",
        factors: { recency: 0.8, frequency: 0.1, reciprocity: 0, direction: 0 },
      },
    },
    {
      contact_id: "p-anne",
      full_name: "Anne Wiegert",
      title: "Head of Operations",
      engagement: "no_reply",
      last_outbound_at: "2026-07-30T09:00:00Z",
      strength: {
        score: 18,
        bucket: "weak",
        factors: { recency: 0.3, frequency: 0.2, reciprocity: 0, direction: 0 },
      },
    },
    {
      // The row the states were split for: a real exchange, all of it older
      // than the window. As "untried" it read "Not approached" beside its own
      // "They wrote", which is two contradictory claims on one line.
      contact_id: "p-annabelle",
      full_name: "Annabelle Malherbe",
      title: "Product Owner",
      engagement: "lapsed",
      last_inbound_at: "2026-06-01T09:00:00Z",
      strength: {
        score: 12,
        bucket: "weak",
        factors: {
          recency: 0.1,
          frequency: 0.1,
          reciprocity: 0.2,
          direction: 1,
        },
      },
    },
    {
      contact_id: "p-philipp",
      full_name: "Philipp Königs",
      title: "CFO",
      engagement: "untried",
      strength: {
        score: 0,
        bucket: "none",
        factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
      },
    },
  ];
}

const lastPage: { next_cursor: string | null } = { next_cursor: null };

/**
 * stubContacts answers the wire and records the URLs it was asked for, so a
 * test can assert the dials the screen actually sent rather than the ones it
 * meant to.
 */
export function stubContacts(
  rows: CompanyContact[],
  first: { next_cursor: string | null } = lastPage,
): string[] {
  const calls: string[] = [];
  // The api client hands fetch a Request, not a string — reading `.url` is what
  // the other screen fixtures do, and a `toString()` on the Request yields
  // "[object Request]", which matches no route and renders an empty list that
  // looks exactly like a screen with no data.
  vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
    const url =
      typeof input === "string"
        ? input
        : input instanceof URL
          ? input.href
          : input.url;
    calls.push(url);
    if (url.includes("/companies/") && url.includes("/contacts")) {
      const next = url.includes("cursor=") ? null : first.next_cursor;
      return Promise.resolve(
        new Response(
          JSON.stringify({
            data: rows,
            page: { has_more: next !== null, next_cursor: next },
          }),
          { status: 200, headers: { "content-type": "application/json" } },
        ),
      );
    }
    return Promise.resolve(
      new Response(JSON.stringify({ data: [], page: { has_more: false } }), {
        status: 200,
        headers: { "content-type": "application/json" },
      }),
    );
  });
  return calls;
}
