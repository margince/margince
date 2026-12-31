// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import {
  jsonResponse,
  meRoute,
  type RouteMap,
} from "../../testing/story-utils";

type Company = components["schemas"]["Company"];
type ProfileField = components["schemas"]["CompanyProfileField"];
type CompanyFact = components["schemas"]["CompanyFact"];
type Dossier = components["schemas"]["CompanyDossier"];

const COMPANY_ID = "o-profile";
const READ_AT = "2026-06-01T08:00:00Z";

export const profiledCompany: Company = {
  id: COMPANY_ID,
  writable: true,
  display_name: "Brandt Automotive GmbH",
  legal_name: "Brandt Automotive GmbH",
  status: "customer",
  industry: "automotive",
  size_band: "51-200",
  website_url: "https://www.brandt.example",
  description: "Family-owned supplier of charging systems.",
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  created_at: READ_AT,
  updated_at: READ_AT,
};

export function profileField(
  field: ProfileField["field"],
  value: string,
): ProfileField {
  return {
    id: `pf-${field}`,
    field,
    value,
    source: "site_read",
    captured_by: "agent:site-read",
    evidence_snippet: value,
    source_url: "https://brandt.example/about",
    updated_at: READ_AT,
    version: 3,
  };
}

export const profileFields: ProfileField[] = [
  profileField(
    "offer_summary",
    "Charging systems for commercial electric fleets, from the first site survey to the service contract. The range covers depot chargers from 22 to 350 kW, load management, metering and billing. Installation teams work from Berlin, Leipzig and Hamburg, and every site gets a spare part store with delivery in 24 hours.",
  ),
  profileField(
    "value_proposition",
    "Depots go electric without a new grid connection.",
  ),
  profileField(
    "history",
    "Founded in 1998 as an electrical workshop in Berlin.",
  ),
  profileField(
    "icp",
    "Haulage companies and city fleets with 50 to 500 vehicles.",
  ),
  profileField(
    "customer_pains",
    "Grid limits, long approval times and missing metering.",
  ),
];

export function companyFact(
  field: CompanyFact["field"],
  value: string,
  category: CompanyFact["category"] = "company",
): CompanyFact {
  return {
    id: `fact-${field}-${value}`,
    category,
    field,
    value,
    value_key: value.toLowerCase(),
    source: "site_read",
    captured_by: "agent:site-read",
    evidence_snippet: value,
    source_url: "https://brandt.example/about",
    confidence: 0.9,
    updated_at: READ_AT,
  };
}

export const companyFacts: CompanyFact[] = [
  companyFact("founded_year", "1998"),
  companyFact("location", "Berlin"),
  companyFact("location", "Leipzig"),
  companyFact("location", "Hamburg"),
  companyFact("certification", "ISO 9001"),
];

export const writtenDossier: Dossier = {
  company_id: COMPANY_ID,
  generated_at: "2026-08-08T09:00:00Z",
  generated_by: "model",
  sections: [
    {
      kind: "summary",
      sentences: [
        {
          text: "Family-owned supplier of depot charging systems in Berlin.",
          nature: "fact",
          evidence: [{ entity_type: "profile_field", entity_id: "pf-1" }],
        },
      ],
    },
    {
      kind: "differentiation",
      sentences: [
        {
          text: "Wins where the grid connection is the limit.",
          nature: "assessment",
          evidence: [{ entity_type: "profile_field", entity_id: "pf-2" }],
        },
      ],
    },
  ],
};

/** Every read the Profile and Record keeping chapters make, answered. */
export function profileRoutes(over: RouteMap = {}): RouteMap {
  const at = (path: string) => `GET /companies/${COMPANY_ID}/${path}`;
  return {
    "GET /me": meRoute({ company: ["read", "update"] }),
    "GET /installation/setup": () =>
      jsonResponse({
        complete: true,
        steps: [{ step: "ai_models", configured: true, blocking: true }],
      }),
    "GET /company-types": () => jsonResponse({ data: [] }),
    "GET /capture/counterparty-holds": () => jsonResponse({ data: [] }),
    [at("profile-fields")]: () => jsonResponse({ data: profileFields }),
    [at("facts")]: () => jsonResponse({ data: companyFacts }),
    [at("dossier")]: () =>
      jsonResponse({ ...writtenDossier, generated_by: "deterministic" }),
    [at("site-reads/latest")]: () => new Response(null, { status: 204 }),
    [at("technical-enrich/latest")]: () => new Response(null, { status: 204 }),
    [at("capture-triage")]: () =>
      jsonResponse({ company_id: COMPANY_ID, domains: [] }),
    ...over,
  };
}
