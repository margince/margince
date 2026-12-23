// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { ViewerZoneProvider } from "../lib/viewerzone";
import { FIXTURE_TIMEZONE, meFixture } from "../testing/mefixture";
import { LeadArrival, LeadInquiry } from "./leadinquiry";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
const at = "2026-06-05T03:38:00Z";

it("omits a lead arrival when the date cannot be read", () => {
  const { container } = render(
    <LocaleProvider initial="en">
      <ViewerZoneProvider zone={FIXTURE_TIMEZONE}>
        <LeadArrival lead={{ arrived_at: "unknown" }} />
      </ViewerZoneProvider>
    </LocaleProvider>,
  );
  expect(container.querySelector("time")).toBeNull();
});

it("shows the latest inquiry on the viewer's clock and adds no hour to date-only records", () => {
  render(
    <LocaleProvider initial="en">
      <ViewerZoneProvider zone={FIXTURE_TIMEZONE}>
        <LeadArrival
          lead={{ created_at: "2025-01-01T00:00:00Z", last_inbound_at: at }}
        />
        <LeadArrival
          lead={{ last_inbound_at: at, last_inbound_precision: "day" }}
        />
        <LeadArrival lead={{ arrived_at: at }} />
      </ViewerZoneProvider>
    </LocaleProvider>,
  );
  const [latest, day, added] = screen.getAllByRole("time");
  expect(latest?.textContent).toMatch(/Latest inquiry.*05:38/);
  expect(day?.getAttribute("datetime")).toBe("2026-06-05");
  expect(day?.textContent).not.toContain(":");
  expect(added?.textContent).toMatch(/Added.*05:38/);
});

it("opens and translates the exact receipt on demand, keeping the original available", async () => {
  const id = "01a05500-0000-7000-8000-0000000000a1";
  const original = "採用のご提案";
  const translated = "We offer recruiting services.";
  const requests: string[] = [];
  vi.stubGlobal("fetch", async (input: Request) => {
    const path = new URL(input.url).pathname;
    requests.push(path);
    if (path.endsWith("/me"))
      return Response.json(meFixture({ allow: { activity: ["read"] } }));
    if (path.endsWith(`/activities/${id}`))
      return Response.json({
        id,
        kind: "note",
        body: original,
        version: 2,
        occurred_at: at,
        occurred_precision: "instant",
        links: [],
        source: "webform",
        is_done: false,
      });
    if (path.endsWith(`/activities/${id}/reader-rendering`))
      return Response.json({
        activity_id: id,
        source_version: 2,
        target_language: "en",
        body: translated,
        unchanged: false,
        generated_at: at,
      });
    throw new Error(path);
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <LeadInquiry id={id} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  expect(requests).toHaveLength(0);
  await userEvent.click(screen.getByText(en["lead.inquiryMessage"]));
  expect(await screen.findByText(original)).toBeTruthy();
  await userEvent.click(
    screen.getByRole("button", { name: en["readerRendering.show"] }),
  );
  expect(await screen.findByText(translated)).toBeTruthy();
  await userEvent.click(
    screen.getByRole("button", { name: en["readerRendering.showOriginal"] }),
  );
  expect(screen.getByText(original)).toBeTruthy();
});
