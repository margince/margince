// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { Employers } from "./contactemployers";

afterEach(cleanup);

// Bought episodes still waiting for a company match are work history, so the
// panel lists them and does not also call itself empty.
it("lists a provider's job history when the contact holds no employment of its own", async () => {
  const view: components["schemas"]["Contact360"] = {
    as_of: "2026-09-01T00:00:00Z",
    sections_omitted: [],
    contact: {
      id: "sample",
      full_name: "Sample Contact",
      writable: true,
      source: "manual",
      captured_by: "human:sample",
      created_at: "2026-09-01T00:00:00Z",
      updated_at: "2026-09-01T00:00:00Z",
    },
    employments: { data: [], page: { has_more: false } },
    provider_profiles: [
      {
        provider: "surfe",
        state: "completed",
        categories_not_requested: [],
        emails: [],
        mobile_phones: [],
        departments: [],
        seniorities: [],
        job_history: [
          { company_name: "Bought History Company", job_title: "Advisor" },
        ],
      },
    ],
  };
  installFetchStub({
    "GET /me": meRoute({
      contact: ["read", "update"],
      relationship: ["read", "update", "create", "delete"],
      company: ["read"],
    }),
    "GET /contacts/sample/employment-import": () =>
      jsonResponse({
        contact_id: "sample",
        items: [
          {
            key: "bought",
            company_name: "Bought History Company",
            role: "Advisor",
            provider: "surfe",
            employment_status: "former",
            state: "needs_match",
            started: "2015-01",
            ended: "2019-12",
          },
        ],
      }),
  });
  render(
    <StoryProviders>
      <Employers view={view} />
    </StoryProviders>,
  );

  expect(await screen.findByText("Bought History Company")).toBeVisible();
  expect(
    screen.queryByText(englishCopy["contact.rail.noEmployment"]),
  ).toBeNull();
  expect(
    await screen.findByRole("button", { name: "Add company" }),
  ).toBeVisible();
});
