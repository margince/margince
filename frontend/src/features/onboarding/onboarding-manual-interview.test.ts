// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { brandFromLegalName } from "./onboarding-manual-interview";

describe("the brand name offered from the legal name", () => {
  it("drops the legal form the name ends with", () => {
    expect(brandFromLegalName("Brandt Automotive GmbH")).toBe(
      "Brandt Automotive",
    );
    expect(brandFromLegalName("Nordwind Logistik GmbH & Co. KG")).toBe(
      "Nordwind Logistik",
    );
    expect(brandFromLegalName("Saigon Freight Co., Ltd.")).toBe(
      "Saigon Freight",
    );
  });

  it("drops the legal form the writer gave, even one it does not list", () => {
    expect(brandFromLegalName("Fjord Partners AS", "AS")).toBe(
      "Fjord Partners",
    );
  });

  it("drops the whole form when the writer gave only the end of it", () => {
    expect(brandFromLegalName("Saigon Freight Co., Ltd.", "Ltd.")).toBe(
      "Saigon Freight",
    );
    expect(brandFromLegalName("Nordwind Logistik GmbH & Co. KG", "KG")).toBe(
      "Nordwind Logistik",
    );
  });

  it("keeps a name whose last letters only look like a form", () => {
    expect(brandFromLegalName("Vintage")).toBe("Vintage");
    expect(brandFromLegalName("GmbH")).toBe("GmbH");
  });
});
