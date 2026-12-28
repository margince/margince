// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { plantedFindings, srcDir } from "../tree";
import { rule } from "./company-page-style.census";

const companies = join(srcDir, "features", "companies");
const components = join(srcDir, "components");

describe("the company-page-style rule", () => {
  it("fails a second date or money spelling on the company page", () => {
    const text =
      'import { formatDateTime, formatMoney } from "../../format/format";\n' +
      "const sum = [1].map(formatMoney);\n";
    const findings = plantedFindings(rule, [
      { path: join(companies, "panel.tsx"), area: "src", text },
      { path: join(components, "historyentries.tsx"), area: "src", text },
      { path: join(components, "handoveroffer.tsx"), area: "src", text },
    ]);
    expect(findings).toEqual([
      "src/features/companies/panel.tsx: formatDateTime (use formatDateTimeAbbrev)",
      "src/features/companies/panel.tsx: formatMoney (use formatMoneyWhole)",
      "src/components/historyentries.tsx: formatDateTime (use formatDateTimeAbbrev)",
      "src/components/historyentries.tsx: formatMoney (use formatMoneyWhole)",
      "src/components/handoveroffer.tsx: formatDateTime (use formatDateTimeAbbrev)",
      "src/components/handoveroffer.tsx: formatMoney (use formatMoneyWhole)",
    ]);
  });

  it("spares the page's own spelling, comments, tests and other shared components", () => {
    const text = 'import { formatDate } from "../../format/format";\n';
    const findings = plantedFindings(rule, [
      {
        path: join(companies, "panel.tsx"),
        area: "src",
        text: "// formatDate is the numeric form.\nformatDateAbbrev(at, locale, zone);\n",
      },
      { path: join(companies, "panel.test.tsx"), area: "src", text },
      { path: join(components, "share.tsx"), area: "src", text },
    ]);
    expect(findings).toEqual([]);
  });
});
