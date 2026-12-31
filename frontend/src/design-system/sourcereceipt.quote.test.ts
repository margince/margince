// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { tellingQuote } from "./sourcereceipt.quote";

it.each([
  {
    value: "HydraCore 400 valve block",
    snippet: "… HydraCore 400 valve block …",
  },
  { value: "Shop-Devs", snippet: "SHOP DEVS" },
  {
    value: "Contract manufacturing (series)",
    snippet: "Contract manufacturing",
  },
  { value: "Kassel", snippet: "…" },
  { value: "Kassel", snippet: null },
])("leaves out $snippet under $value", ({ value, snippet }) => {
  expect(tellingQuote(snippet, value)).toBeUndefined();
});

it.each([
  {
    value: "HydraCore 400 valve block",
    snippet: "HydraCore 400 valve block, tested to 400 bar",
  },
  { value: "1998", snippet: "Founded in 1998" },
  { value: "Müller", snippet: "Muller" },
])("keeps $snippet under $value, word for word", ({ value, snippet }) => {
  expect(tellingQuote(snippet, value)).toBe(snippet);
});
