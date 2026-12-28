// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A mail row goes by who wrote it, says the subject under the name, and opens the mail.

/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { renderWithQueryClient } from "../../testing/queryrender";
import { row } from "./worklist.fixtures";
import { WorklistRow } from "./worklist.row";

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

it("goes by the sender, with the subject on its second line", () => {
  renderWithQueryClient(
    <WorklistRow item={waiting({})} owner="" onOpenEmail={() => undefined} />,
  );
  expect(screen.getByRole("button", { name: "Dana Buyer" })).toBeTruthy();
  expect(screen.getByText("Re: the renewal quote")).toBeTruthy();
});

it("opens the mail from its name", async () => {
  const opened = vi.fn();
  renderWithQueryClient(
    <WorklistRow item={waiting({})} owner="" onOpenEmail={opened} />,
  );
  await userEvent
    .setup()
    .click(screen.getByRole("button", { name: "Dana Buyer" }));
  expect(opened).toHaveBeenCalledExactlyOnceWith(MESSAGE_ID);
});

it("leaves the preview to the mail it opens", () => {
  renderWithQueryClient(
    <WorklistRow
      item={{ ...waiting({}), detail: "Can you hold the price until Friday?" }}
      owner=""
      onOpenEmail={() => undefined}
    />,
  );
  expect(screen.queryByText(/hold the price/)).toBeNull();
});
