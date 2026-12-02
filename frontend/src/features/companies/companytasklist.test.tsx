// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  company360,
  emptySection,
  scanRoutes,
} from "../../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyTaskList } from "./companytasklist";

type Company360 = components["schemas"]["Company360"];
type DealSuggestion = components["schemas"]["DealSuggestion"];

beforeEach(() =>
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme"),
);
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const LATE = "Send Dana the signed renewal";

const lateAndNothingSuggested: Company360 = {
  ...company360,
  as_of: "2026-08-13T09:00:00Z",
  sections_omitted: [],
  suggestions: [],
  next_steps: {
    ...emptySection,
    data: [
      {
        activity_id: "a-1",
        subject: LATE,
        due_at: "2026-08-10T12:00:00Z",
        overdue: true,
      },
    ],
  },
};

function show(view: Company360, deals: DealSuggestion[] = []) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read", "update"] }),
    "GET /signals": () => jsonResponse({ data: [], page: emptySection.page }),
    "GET /deal-suggestions": () =>
      jsonResponse({ data: deals, page: emptySection.page }),
    ...scanRoutes(view),
  });
  render(
    <StoryProviders>
      <CompanyTaskList
        companyId={view.company.id}
        view={view}
        onPrepareMeeting={() => undefined}
        onDraftTo={() => undefined}
        onOpenRecord={() => undefined}
        onOpenReceipt={() => undefined}
        onOpenEmail={() => undefined}
        onPerform={() => undefined}
      />
    </StoryProviders>,
  );
}

it("says nothing about a quiet day beside a late task when nothing is suggested", async () => {
  show(lateAndNothingSuggested);

  expect(await screen.findByText(LATE)).toBeTruthy();
  await screen.findByText(en["co.signals.empty"], { exact: false });
  expect(screen.queryByText(en["today.quiet"])).toBeNull();
  expect(screen.queryByText(en["co.tasks.suggested"])).toBeNull();
});

it("heads what Margince suggests when there is a suggestion", async () => {
  show({
    ...lateAndNothingSuggested,
    suggestions: [
      {
        kind: "gone_dormant",
        title: "Get back in touch with Brandt Automotive",
        reason: "Nothing has happened with this company for 199 days.",
        fingerprint: "fp-2",
        evidence: [],
      },
    ],
  });

  expect(await screen.findByText(en["co.tasks.suggested"])).toBeTruthy();
  expect(
    screen.getByText("Get back in touch with Brandt Automotive"),
  ).toBeTruthy();
});
