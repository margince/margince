// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import type { components } from "../api/schema";
import { bestFact } from "./bestfact";

type CompanyFact = components["schemas"]["CompanyFact"];

const phone = (
  value: string,
  over: Partial<CompanyFact> = {},
): CompanyFact => ({
  id: value,
  category: "company",
  field: "phone",
  value,
  value_key: value,
  source: "site_read",
  captured_by: "agent:site-read",
  updated_at: "2026-06-01T08:00:00Z",
  ...over,
});
const verified_at = "2026-06-02T08:00:00Z";

it.each<[string, CompanyFact[], string | undefined]>([
  [
    "the more confident of two reads",
    [phone("low", { confidence: 0.4 }), phone("high", { confidence: 0.8 })],
    "high",
  ],
  [
    "a confirmed one over a more confident read",
    [
      phone("read", { confidence: 0.9 }),
      phone("confirmed", { confidence: 0.3, verified_at }),
    ],
    "confirmed",
  ],
  [
    "a read with a confidence over one without",
    [phone("unrated"), phone("rated", { confidence: 0.1 })],
    "rated",
  ],
  [
    "no suspect, however sure it is",
    [
      phone("suspect", { confidence: 1, suspect_reason: "not_a_phone" }),
      phone("sound", { confidence: 0.2 }),
    ],
    "sound",
  ],
  [
    "nothing from another field",
    [phone("mail", { field: "contact_email" })],
    undefined,
  ],
])("picks %s", (_name, facts, value) => {
  expect(bestFact(facts, "phone")?.value).toBe(value);
});

it("leaves the caller's list in its order", () => {
  const facts = [
    phone("low", { confidence: 0.1 }),
    phone("high", { confidence: 0.9 }),
  ];
  bestFact(facts, "phone");
  expect(facts.map((fact) => fact.value)).toEqual(["low", "high"]);
});
