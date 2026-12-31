/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps } from "react";
import { describe, expect, it, vi } from "vitest";

import type { components } from "../../api/schema";
import type { Cited } from "../../components/citations";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import { EvidenceSources } from "./evidencesources";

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
  props: Partial<ComponentProps<typeof EvidenceSources>> = {},
) {
  return render(
    <LocaleProvider initial="en">
      <EvidenceSources
        evidence={evidence}
        said="Offer two pilot slots"
        now={new Date("2026-08-01T09:00:00Z")}
        {...props}
      />
    </LocaleProvider>,
  );
}

describe("the basis under a suggested action", () => {
  it("draws nothing for a suggestion that cites nothing", () => {
    expect(show([]).container.childElementCount).toBe(0);
  });

  it("names a cited message by its sender and day, and opens it", async () => {
    const user = userEvent.setup();
    const onOpenEmail = vi.fn();
    show([message()], { onOpenEmail });

    await user.click(
      screen.getByRole("button", { name: "Dana Buyer, 11 Jul" }),
    );

    expect(onOpenEmail).toHaveBeenCalledExactlyOnceWith("a-1");
  });

  it("shows the message's subject and words to the keyboard", async () => {
    const user = userEvent.setup();
    show([message()], { onOpenEmail: vi.fn() });

    await user.tab();

    expect(
      await screen.findByText("Pilot slots before the review"),
    ).toBeTruthy();
    expect(screen.getByText(/Two slots next week/)).toBeTruthy();
  });

  it("says a withheld message exists without its words or a way in", () => {
    const view = show([message({ display_status: "withheld" })], {
      onOpenEmail: vi.fn(),
    });

    expect(view.container.textContent).toContain(en["email.withheldSubject"]);
    expect(view.container.textContent).not.toMatch(
      /Pilot slots|Two slots|Dana Buyer/,
    );
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("keeps other records beside the message, each with its own way in", async () => {
    const user = userEvent.setup();
    const onOpenRecord = vi.fn();
    show([message(), deal], { onOpenRecord });

    expect(screen.getByText("Dana Buyer, 11 Jul")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Fleet renewal" }));

    expect(onOpenRecord).toHaveBeenCalledExactlyOnceWith("deal", "d-1");
  });

  it("names a cited record with the name the page already holds", () => {
    show([{ entity_type: "deal", entity_id: "d-2" }], {
      nameOf: (type, id) => `${type} ${id} on this page`,
    });

    expect(screen.getByText("deal d-2 on this page")).toBeTruthy();
  });

  it("names an unnamed record by its kind once, whatever the words say", () => {
    show([{ entity_type: "deal", entity_id: "d-2" }], {
      said: "Stalled deal",
      onOpenRecord: vi.fn(),
    });

    expect(
      screen.getByRole("button", { name: en["co.brief.cite.deal"] }),
    ).toBeTruthy();
  });

  it("counts records it can neither name nor open, each once", () => {
    const at = (entity_id: string): Cited => ({
      entity_type: "activity",
      entity_id,
    });
    show([at("a-7"), at("a-8"), at("a-8"), at("a-9")], {
      onOpenEmail: vi.fn(),
    });

    expect(screen.getByText("3 activities")).toBeTruthy();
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

  it("dates a day entry by its own day, however far ahead the reader is", () => {
    pretendReaderZone("Pacific/Kiritimati");
    const at = "2026-07-12T12:00:00Z";
    show([{ ...deal, at }], { dated: { at, precision: "day" } });

    expect(screen.getByText("Fleet renewal, 12 Jul")).toBeTruthy();
  });
});
