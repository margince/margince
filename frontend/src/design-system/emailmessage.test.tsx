// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { formatActivityWhen } from "../format/activitywhen";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { EmailEnvelope } from "./emailmessage";

afterEach(cleanup);

type EmailPresentation = components["schemas"]["EmailPresentation"];

function presentation(
  overrides: Partial<EmailPresentation> = {},
): EmailPresentation {
  return {
    id: "act-1",
    lifecycle: "delivered",
    occurred_at: "2026-09-01T09:00:00Z",
    occurred_precision: "instant",
    version: 1,
    summary: {
      activity_id: "act-1",
      occurred_at: "2026-09-01T09:00:00Z",
      occurred_precision: "instant",
      version: 1,
      subject: "Pilot slots for the review",
      display_status: "team",
      move: "needs_reply",
      attachment_count: 0,
    },
    body: "",
    from: [{ address: "minh@example.com", display_name: "Minh" }],
    to: [{ address: "lars@example.com", display_name: "Lars" }],
    cc: [],
    bcc: [],
    bcc_withheld: false,
    attachments: [],
    links: [],
    thread: { members: [], next_cursor: null },
    can_reply: false,
    can_forward: true,
    can_relink: false,
    access: {
      content_state: "available",
      display_status: "team",
      audience: "workspace",
      can_change: false,
      change_mode: "none",
    },
    ...overrides,
  };
}

function when(shown: EmailPresentation) {
  render(
    <LocaleProvider initial="en">
      <EmailEnvelope
        presentation={shown}
        formatWhen={(at, precision) =>
          formatActivityWhen(at, precision, "en", UTC_ZONE)
        }
      />
    </LocaleProvider>,
  );
  return screen.getByText(en["email.detail.when"]).closest("p");
}

describe("the email envelope's date line", () => {
  it("names a message logged with only its day by that day, with no clock", () => {
    const line = when(
      presentation({
        occurred_at: "2026-09-01T12:00:00Z",
        occurred_precision: "day",
      }),
    );

    expect(line).toHaveTextContent("2026");
    expect(line?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
  });

  it("shows the clock of a message sent at a time", () => {
    const line = when(presentation());

    expect(line?.textContent).toMatch(/\d{1,2}:\d{2}/);
  });
});
