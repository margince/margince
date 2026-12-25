/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps } from "react";
import { describe, expect, it, vi } from "vitest";

import type { components } from "../../api/schema";
import type { Cited } from "../../components/citations";
import { formatActivityWhen } from "../../format/activitywhen";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { EvidenceSources, fromCitations } from "./evidencesources";

type EmailSummary = components["schemas"]["EmailSummary"];

const sentOn = "2026-07-11T12:00:00Z";

function message(overrides: Partial<EmailSummary> = {}): Cited {
  return {
    entity_type: "activity",
    entity_id: "a-1",
    email_summary: {
      activity_id: "a-1",
      occurred_at: sentOn,
      occurred_precision: "day",
      version: 1,
      subject: "Pilot slots before the review",
      preview: "Two slots next week would work on our side.",
      counterparty: "Dana Buyer",
      direction: "inbound",
      display_status: "team",
      move: "needs_reply",
      attachment_count: 0,
      ...overrides,
    },
  };
}

const deal: Cited = {
  entity_type: "deal",
  entity_id: "d-1",
  name: "Fleet renewal",
};

function show(
  evidence: Cited[],
  doors: Omit<ComponentProps<typeof EvidenceSources>, "sources"> = {},
) {
  return render(
    <LocaleProvider initial="en">
      <EvidenceSources sources={fromCitations(evidence)} {...doors} />
    </LocaleProvider>,
  );
}

const subject = /Pilot slots before the review/;
const from = en["email.receivedFrom"].replace("{who}", "Dana Buyer");

describe("the basis under a suggested action", () => {
  it("draws nothing for a suggestion that cites nothing", () => {
    const view = show([]);

    expect(view.container.textContent).toBe("");
    expect(view.container.childElementCount).toBe(0);
  });

  it("shows a cited message with its sender, date and words, and opens it", async () => {
    const user = userEvent.setup();
    const onOpenEmail = vi.fn();
    show([message()], { onOpenEmail });

    const row = screen.getByRole("button", { name: subject });
    expect(row.textContent).toContain(from);
    expect(row.textContent).toContain(
      formatActivityWhen(sentOn, "day", "en", browserZone()),
    );
    expect(row.textContent).toContain("Two slots next week");
    await user.click(row);

    expect(onOpenEmail).toHaveBeenCalledExactlyOnceWith("a-1");
  });

  it("shows a message as unopenable where the page has no reader for it", () => {
    show([message()]);

    expect(screen.getByText("Pilot slots before the review")).toBeTruthy();
    expect(screen.queryByRole("button", { name: subject })).toBeNull();
  });

  it("says a withheld message exists without its words or a way in", () => {
    const view = show([message({ display_status: "withheld" })], {
      onOpenEmail: vi.fn(),
    });

    expect(screen.getByText(en["email.withheldSubject"])).toBeTruthy();
    expect(view.container.textContent).not.toMatch(
      /Pilot slots|Two slots|Dana Buyer/,
    );
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("keeps other records beside the message as citations that open", async () => {
    const user = userEvent.setup();
    const onOpenRecord = vi.fn();
    show([message(), deal], { onOpenRecord });

    expect(screen.getByText("Pilot slots before the review")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Fleet renewal" }));

    expect(onOpenRecord).toHaveBeenCalledExactlyOnceWith("deal", "d-1");
  });

  it("names a cited record with the name the page already holds", () => {
    show([{ entity_type: "deal", entity_id: "d-2" }], {
      nameOf: (type, id) => `${type} ${id} on this page`,
    });

    expect(screen.getByText("deal d-2 on this page")).toBeTruthy();
  });

  it("cites an activity with no message summary by its kind", () => {
    show([{ entity_type: "activity", entity_id: "a-9" }], {
      onOpenEmail: vi.fn(),
    });

    expect(screen.getByText(en["co.brief.cite.activity"])).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("opens the receipt behind a cited fact", async () => {
    const user = userEvent.setup();
    const onOpenReceipt = vi.fn();
    show([{ entity_type: "fact", entity_id: "f-1" }], { onOpenReceipt });

    await user.click(
      screen.getByRole("button", { name: en["co.brief.cite.fact"] }),
    );

    const fact = { entityType: "fact", entityId: "f-1" };
    expect(onOpenReceipt).toHaveBeenCalledExactlyOnceWith(fact, [fact]);
  });
});
