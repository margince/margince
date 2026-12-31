// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import type { components } from "../../api/schema";
import { translate } from "../../i18n";
import { readFact } from "../../testing/company.fixtures";
import { keyFigures } from "./companyprofilefigures";

type CompanyFact = components["schemas"]["CompanyFact"];

const fact = (
  field: CompanyFact["field"],
  value: string,
  over: Partial<CompanyFact> = {},
): CompanyFact =>
  readFact({ field, value, category: "company", confidence: 0.8, ...over });

const read = (
  facts: readonly CompanyFact[],
  sizeBand: Parameters<typeof keyFigures>[0]["size_band"] = null,
) =>
  keyFigures(
    { size_band: sizeBand },
    facts,
    (key, params) => translate("en", key, params),
    "en",
  ).map(({ key, value }) => `${key} ${value}`);

it("prefers the company's own size band over what the website says", () => {
  const facts = [fact("employee_range", "about 700")];
  expect(read(facts)).toEqual(["employee_range about 700"]);
  expect(read(facts, "501-1000")).toEqual(["employee_range 501-1,000"]);
});

it("groups the digits of a read headcount as its chip does", () => {
  expect(read([fact("employee_range", "1001-5000")])).toEqual([
    "employee_range 1,001-5,000",
  ]);
});

it("counts one value spelled two ways once, and no suspect one", () => {
  expect(
    read([
      fact("location", "Ulm"),
      fact("location", "ULM."),
      fact("location", "Leipzig"),
      fact("location", "+49 40 5550 1288", {
        suspect_reason: "phone_shaped_location",
      }),
    ]),
  ).toEqual(["location 2"]);
});

it("lets a confirmed founding year win over a more confident read", () => {
  expect(
    read([
      fact("founded_year", "1975", { confidence: 0.9 }),
      fact("founded_year", "1974", { source: "human" }),
    ]),
  ).toEqual(["founded_year 1974"]);
});
