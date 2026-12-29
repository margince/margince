// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { withoutCalls } from "./css-selectors";

describe("withoutCalls", () => {
  it("takes out the named calls, with every parenthesis inside them", () => {
    expect(
      withoutCalls(".a:not(:is(.b, .c)):hover:has(+ .d)", ["not", "has"]),
    ).toBe(".a:hover");
  });

  it("reaches a named call inside one that stays", () => {
    expect(withoutCalls("input:where(:not([type=radio]))", ["not"])).toBe(
      "input:where()",
    );
  });

  it("leaves a compound with no such call as it is", () => {
    expect(withoutCalls(".a:not(.b)::before", ["has"])).toBe(
      ".a:not(.b)::before",
    );
  });
});
