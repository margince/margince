// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { reviewCopy } from "./reviewcopy";

it("keeps the evidence under an account decision and preserves a named instruction", () => {
  const text =
    "Check Atlas whether to revise or wait\nNo signature is on file.";
  expect(reviewCopy(text, undefined, "Atlas")).toBe(
    "Atlas — should we revise or wait?\nNo signature is on file.",
  );
  expect(reviewCopy(text, undefined, "Other")).toBe(text);
  expect(
    reviewCopy(
      text.replace("\n", "\nNo inbound messages yet.\n"),
      undefined,
      "Atlas",
    ),
  ).toBe(reviewCopy(text, undefined, "Atlas"));
  const request = "Check with Jo whether to revise or wait";
  expect(reviewCopy(request, undefined, "Atlas")).toBe(request);
});

it("retains paragraphs and names the deal just once", () => {
  expect(reviewCopy("One.\n\nTwo.")).toBe("One.\n\nTwo.");
  expect(
    reviewCopy(
      "Atlas pilot — Check Atlas whether to revise or wait",
      "Atlas pilot",
      "Atlas",
    ),
  ).toBe("Atlas pilot — should we revise or wait?");
});
