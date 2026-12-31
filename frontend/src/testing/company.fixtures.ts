// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { meFixture, READS_RECORDS } from "./mefixture";

type Company = components["schemas"]["Company"];
type Company360 = components["schemas"]["Company360"];
type CompanyFact = components["schemas"]["CompanyFact"];

// What the server answers a company record with, in ONE place.
//
// Mounting `CompanyScreen` fires the same reads on every render — the ones
// `backstopAnswer` below answers — before a suite can assert anything about the
// one card or tab it is actually about. A suite that carries its own copy of
// those answers is making a second claim about the same wire, free to drift
// from this one, and the next read the screen grows reaches only the copy whose
// file the author happened to have open.
//
// This module answers the WIRE and nothing else: response bodies for real
// endpoints, and which one a request is answered with. It never stands in for
// what the screen does with them — a fixture that reimplemented the page's own
// logic would prove the fixture right rather than the page. Mounting is the
// suite's own business, and keeping it out is what lets this file stay JSX-free:
// `scripts/fe-uat.mjs` reads every `.tsx` under `src/` as a component and asks
// for a story that renders it, which a set of response bodies cannot have.
// It imports no test runner, because stories load it.

export function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

/** A fact the website reader found, as the server stores it. */
export function readFact(
  over: Partial<CompanyFact> & Pick<CompanyFact, "field" | "value">,
): CompanyFact {
  const key = over.value.toLowerCase();
  return {
    id: `f-${over.field}-${key}`,
    category: "offering",
    value_key: key,
    source: "site_read",
    captured_by: "agent:deepread",
    evidence_snippet: `Read more about ${over.value} on this page.`,
    source_url: "https://brandt.example/services",
    confidence: 0.9,
    retrieved_at: "2026-07-17T08:04:00Z",
    updated_at: "2026-07-17T08:04:00Z",
    version: 3,
    ...over,
  };
}

/**
 * An empty, terminal collection page — the body every list read returns when
 * there is nothing to list, and the shape each section of the 360 carries.
 */
export const emptySection = {
  data: [],
  page: { has_more: false, next_cursor: null },
};

/** The same empty page as a ready `Response`, for a fetch stub's fall-through. */
export function emptyPage(): Response {
  return jsonResponse(emptySection);
}

export const company: Company = {
  id: "o-1",
  display_name: "Brandt Automotive GmbH",
  industry: "automotive",
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  // Stated rather than omitted: an ABSENT `writable` means NOT writable (the
  // contract fails closed), so a fixture without it models a record nobody may
  // edit — a different record from the ordinary one these suites describe.
  writable: true,
  // The server's per-row archive answer, stated for the same reason.
  archivable: true,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

/**
 * The 360 backstop: an assembled account with every section present and empty.
 *
 * Assembled-but-empty is the state that lets a suite about one card render the
 * whole page without asserting anything about the rest of it — and it is a
 * different fact from a section the reader's role cannot read, which comes back
 * absent and named in `sections_omitted`. A suite that IS about a section
 * spreads its own over this one.
 */
export const company360: Company360 = {
  as_of: "2026-06-01T09:00:00Z",
  company,
  sections_omitted: [],
  contacts: emptySection,
  deals: {
    ...emptySection,
    won: [],
    won_page: emptySection.page,
    won_lifetime: { amount_minor: 0, currency: "EUR" },
    lost_count: 0,
  },
  activities: emptySection,
  next_steps: emptySection,
  pending_approvals: emptySection,
  tags: [],
  since_last_visit: {
    baseline_at: null,
    new_activities: 0,
    deal_stage_moves: 0,
    pending_proposals: 0,
  },
  suggestions: [],
  suggestions_dropped: 0,
};

/**
 * The roll-up backstop. It sits in the company view's left rail rather than
 * behind a tab, so every test that renders the page fires this GET.
 */
export const emptyRollup = {
  root_id: "o-1",
  scope: "tree",
  weighted_pipeline: { amount_minor: 0, currency: "EUR" },
  closed_won: { amount_minor: 0, currency: "EUR" },
  activity_count_30d: 0,
  aggregated_account_count: 1,
  restricted_excluded: [],
  computed_at: "2026-06-01T09:00:00Z",
  pipeline_state_at: "2026-06-01T09:00:00Z",
  closed_won_period: {
    grain: "quarter",
    label: "2026-Q2",
    start_at: "2026-04-01T00:00:00Z",
    end_at: "2026-07-01T00:00:00Z",
    anchor: "closed_at",
    chosen: false,
    previous: "2026-Q1",
    next: null,
  },
  activity_window: {
    start_at: "2026-06-01T09:00:00Z",
    end_at: "2026-06-01T09:00:00Z",
  },
  current_periods: {
    period_year: "2026",
    period_quarter: "2026-Q2",
    period_month: "2026-06",
  },
};

/** A deterministic brief with nothing to say, in its quietest real state. */
export const emptyBrief = {
  company_id: "o-1",
  generated_at: "2026-06-01T09:00:00Z",
  generated_by: "deterministic",
  sentences: [],
};

/**
 * Answers the record read the page shell needs and an empty page for everything
 * else, so a suite exercising one card does not have to plumb every other
 * request the screen fires.
 */
export async function companyBackstop(url: string): Promise<Response> {
  return url.endsWith("/companies/o-1") ? jsonResponse(company) : emptyPage();
}

// rollupResponse lets a suite hand back either a body or a whole Response,
// because one of them asserts the honest 422 rather than a payload.
function rollupResponse(rollup: unknown): Response {
  if (rollup instanceof Response) {
    return rollup;
  }
  return jsonResponse(rollup ?? emptyRollup);
}

// A reader who has never asked for this account's scan: the state the page
// meets on a first open, before its own ensure answers. The server merges
// the rules' live advice into every scan it wires, a never-read one included,
// so a never-scanned account still carries the 360's own rows.
export const neverScanned: {
  company_id: string;
  state: string;
  findings: unknown[];
  findings_dropped: number;
} = {
  company_id: "o-1",
  state: "never",
  findings: [],
  findings_dropped: 0,
};

// The rows a scan echoes from a 360 body: the server merges the rules' advice
// into the scan, so the fixture's default scan reads them from the 360 the
// same suite handed in rather than answering an empty list the server never
// would.
export function neverScannedEchoing(view: unknown): typeof neverScanned {
  if (typeof view !== "object" || view === null) {
    return neverScanned;
  }
  const findings =
    "suggestions" in view && Array.isArray(view.suggestions)
      ? view.suggestions
      : [];
  const dropped =
    "suggestions_dropped" in view &&
    typeof view.suggestions_dropped === "number"
      ? view.suggestions_dropped
      : 0;
  return { ...neverScanned, findings, findings_dropped: dropped };
}

/** A fetch stub's two account-scan routes for `view`'s company, echoing its rows. */
export function scanRoutes(view: Company360): Record<string, () => Response> {
  const answer = () => jsonResponse(neverScannedEchoing(view));
  return {
    [`POST /companies/${view.company.id}/scan`]: answer,
    [`GET /companies/${view.company.id}/scan`]: answer,
  };
}

// The reads every company-page test meets and few of them are about,
// answered from the fixtures unless a suite hands in its own. Named routes
// rather than a chain in the mock, so a suite reads what the backstop
// answers as a table.
export type BackstopOptions = Readonly<{
  company360?: unknown;
  scan?: unknown;
  rollup?: unknown;
  brief?: unknown;
  // The reader's own mail connections, which decide whether an address on the
  // page is the composer's or their mail client's. None unless a suite is
  // about writing to somebody.
  connectors?: unknown;
  // The company types installed extensions declare: none unless a suite is
  // about showing or filtering on one.
  companyTypes?: unknown;
}>;

export function backstopAnswer(
  pathname: string,
  options?: BackstopOptions,
): Response | undefined {
  if (pathname.endsWith("/context")) {
    return jsonResponse({
      anchor: { type: "company", id: "o-1" },
      sections: [],
    });
  }
  if (pathname.endsWith("/360")) {
    return jsonResponse(options?.company360 ?? company360);
  }
  if (pathname.endsWith("/hierarchy-rollup")) {
    return rollupResponse(options?.rollup);
  }
  if (pathname.endsWith("/brief")) {
    return jsonResponse(options?.brief ?? emptyBrief);
  }
  if (pathname.endsWith("/connectors")) {
    return jsonResponse(options?.connectors ?? { data: [] });
  }
  if (pathname.endsWith("/company-types")) {
    return jsonResponse({ data: options?.companyTypes ?? [] });
  }
  if (pathname.endsWith("/activities/latest-inbound")) {
    return jsonResponse({ data: [] });
  }
  // The partner ladder the company list's partner dials name.
  if (pathname.endsWith("/partner-stages")) {
    return jsonResponse({ data: [] });
  }
  // The account scan the page asks for on open: `never`, echoing the 360's
  // rows, unless a suite hands in one, so a page test is not also a scan test.
  if (pathname.endsWith("/scan")) {
    return jsonResponse(
      options?.scan ?? neverScannedEchoing(options?.company360 ?? company360),
    );
  }
  return undefined;
}

// The session a responder that never named one gets: a full seat holding
// the grants a rep working their own accounts holds. Every write control on
// the page asks the grant before it draws, so a responder that answered /me
// with the COMPANY body (the catch-all most specs end in) would otherwise
// describe a reader every verb is withheld from. A spec about a refusal
// answers /me itself, with a `user`, and is passed through untouched.
export async function withSession(answer: Response): Promise<Response> {
  // A refusal is a session too — the 401 the boundary tells apart from an
  // unavailable server — and stays exactly as the responder answered it.
  if (!answer.ok) {
    return answer;
  }
  const body: unknown = await answer.clone().json();
  if (typeof body === "object" && body !== null && "user" in body) {
    return answer;
  }
  return jsonResponse(
    meFixture({
      allow: {
        ...READS_RECORDS,
        company: ["read", "create", "update", "delete"],
        contact: ["read", "update"],
        deal: ["read", "create", "update"],
        relationship: ["read", "create", "update", "delete"],
        activity: ["read", "create"],
        partner: ["read"],
      },
    }),
  );
}
