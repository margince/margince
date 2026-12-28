/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { render } from "../../testing/brief.testkit";
import { row } from "./worklist.fixtures";
import type { WorklistItem } from "./worklist.queries";
import { WorklistRow } from "./worklist.row";

afterEach(cleanup);

// A list is an index: the bubble stands once, in the details a row opens.
const rows: [string, WorklistItem][] = [
  ["a task", row({ title: "Call Ana" })],
  [
    "a promise",
    row({
      source: "conversation_claim",
      title: "Send the referral list",
      detail: "You get the list by Tuesday.",
    }),
  ],
  [
    "a deal the brief names",
    row({
      source: "brief_item",
      title: "Agree a next step",
      subject: { type: "deal", id: "d-1", label: "Fleet retrofit" },
    }),
  ],
];

it.each(rows)("draws no bubble for %s", (_, item) => {
  const { container } = render(<WorklistRow item={item} owner="" />);
  expect(container.querySelector("[data-voice]")).toBeNull();
});

it("quotes a promise's message beside its title", () => {
  render(<WorklistRow item={rows[1][1]} owner="" />);
  expect(screen.getByText("“You get the list by Tuesday.”")).toBeTruthy();
});
