// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A waiting email's line names when it arrived only as precisely as it is known.

/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { renderWithQueryClient } from "../../testing/queryrender";
import { WaitingEmailLine } from "./worklist.emailtitle";
import { row } from "./worklist.fixtures";

type EmailSummary = components["schemas"]["EmailSummary"];

const MESSAGE_ID = "01a05500-0000-7000-8000-0000000000e1";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function waiting(over: Partial<EmailSummary>) {
  return row({
    id: MESSAGE_ID,
    source: "customer_waiting",
    category: "customer_waiting",
    level: 1,
    consequence: "buyer_waits",
    title: "Re: the renewal quote",
    email_summary: {
      activity_id: MESSAGE_ID,
      occurred_at: "2026-08-29T09:15:00Z",
      occurred_precision: "instant",
      version: 4,
      subject: "Re: the renewal quote",
      preview: "Can you hold the price until Friday?",
      counterparty: "Dana Buyer",
      direction: "inbound",
      display_status: "team",
      move: "needs_reply",
      attachment_count: 0,
      ...over,
    },
  });
}

const lineOf = (over: Partial<EmailSummary>, chipDated = false) => {
  renderWithQueryClient(
    <WaitingEmailLine
      item={waiting(over)}
      onOpen={() => undefined}
      chipDated={chipDated}
    />,
  );
  return screen.getByRole("button", { name: /the renewal quote/ });
};

it("names the clock time of an email received at an instant", () => {
  expect(lineOf({}).textContent).toMatch(/\d{1,2}:\d{2}/);
});

it("names no clock time for an email whose day alone is known", () => {
  const line = lineOf({
    occurred_at: "2026-08-29T12:00:00Z",
    occurred_precision: "day",
  });
  expect(line.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it("names no date where the card's chips already date the message", () => {
  const line = lineOf({}, true);
  expect(line.textContent).not.toMatch(/\d{1,2}:\d{2}/);
  expect(line.querySelector(".emailentry__when")).toBeNull();
  expect(line.textContent).toContain("Dana Buyer");
});
