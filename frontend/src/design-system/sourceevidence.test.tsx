// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider, translate } from "../i18n";
import { SourceEvidence } from "./sourceevidence";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const ACTIVITY = "22222222-2222-4222-8222-222222222222";

function meeting(
  occurredPrecision: "day" | "instant",
  extra: Record<string, unknown> = {},
) {
  return {
    ...extra,
    id: ACTIVITY,
    kind: "meeting",
    subject: "Quarterly review",
    body: "",
    occurred_at: "2026-09-01T09:00:00Z",
    occurred_precision: occurredPrecision,
    is_done: true,
    source: "capture",
    captured_by: "connector:gmail",
    created_at: "2026-09-01T09:00:00Z",
    updated_at: "2026-09-01T09:00:00Z",
    links: [],
  };
}

function renderEvidence(
  occurredPrecision: "day" | "instant",
  extra: Record<string, unknown> = {},
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () =>
      Response.json(meeting(occurredPrecision, extra), { status: 200 }),
    ),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <SourceEvidence activityId={ACTIVITY} openerFor={() => () => {}} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("SourceEvidence for a meeting transcript", () => {
  it("names a meeting logged with its date alone by that date, with no time", async () => {
    renderEvidence("day");
    const caption = await screen.findByText(/Quarterly review/);
    expect(caption.textContent).toMatch(/\d{2}\/\d{2}\/\d{4}/);
    expect(caption.textContent).not.toMatch(/\d{1,2}:\d{2}/);
  });

  it("adds the time of day when the meeting was logged to the minute", async () => {
    renderEvidence("instant");
    const caption = await screen.findByText(/Quarterly review/);
    expect(caption.textContent).toMatch(/\d{1,2}:\d{2}/);
  });
});

describe("SourceEvidence subject", () => {
  it("marks a subject the model wrote as an AI summary", async () => {
    renderEvidence("day", {
      system_display: {
        locale: "en",
        generated_parts: ["subject"],
        subject_by_system: true,
      },
    });
    const caption = await screen.findByText(
      new RegExp(
        translate("en", "source.aiSummarySubject", {
          title: "Quarterly review",
        }),
      ),
    );
    expect(caption.textContent).toContain("Quarterly review");
  });

  it("shows the localized title a summary carries, not the stored one", async () => {
    renderEvidence("day", {
      system_display: {
        locale: "en",
        subject: "Localized title",
        generated_parts: ["subject"],
        subject_by_system: true,
      },
    });
    const caption = await screen.findByText(/Localized title/);
    expect(caption.textContent).toContain(
      translate("en", "source.aiSummarySubject", { title: "Localized title" }),
    );
    expect(caption.textContent).not.toContain("Quarterly review");
  });

  it("calls no template subject Margince filled in an AI summary", async () => {
    renderEvidence("day", {
      system_display: {
        locale: "en",
        subject: "Proposed meeting: Quarterly review",
        subject_by_system: true,
      },
    });
    const caption = await screen.findByText(/Proposed meeting/);
    expect(caption.textContent).not.toContain(
      translate("en", "source.aiSummarySubject", { title: "" }),
    );
  });

  it("leaves a subject someone typed as it is", async () => {
    renderEvidence("day");
    const caption = await screen.findByText(/Quarterly review/);
    expect(caption.textContent).not.toContain(
      translate("en", "source.aiSummarySubject", { title: "" }),
    );
  });
});
