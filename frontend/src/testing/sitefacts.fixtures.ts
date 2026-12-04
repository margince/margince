// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

type SiteFact = components["schemas"]["CompanySiteReadFact"];

export const SERVICE_FACT: SiteFact = {
  category: "offering",
  field: "service",
  value: "Revenue software for industrial companies",
  value_key: "service:revenue-software",
  evidence_snippet: "Revenue operations built for industrial sales teams",
  evidence_url: "https://gradion.com/services",
  confidence: 0.86,
};

/** One fact of each type a site read finds, as the onboarding stories draw them. */
export const SITE_FACTS: SiteFact[] = [
  SERVICE_FACT,
  {
    category: "company",
    field: "location",
    value: "Frankfurt, Germany",
    value_key: "location:frankfurt",
    evidence_snippet: "Gradion GmbH, Frankfurt am Main",
    evidence_url: "https://gradion.com/impressum",
    confidence: 0.93,
  },
  {
    category: "market",
    field: "served_industry",
    value: "Industrial manufacturing",
    value_key: "served_industry:manufacturing",
    evidence_snippet:
      "We serve industrial manufacturers across the DACH region",
    evidence_url: "https://gradion.com/customers",
    confidence: 0.79,
  },
];
