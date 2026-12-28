// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../../testing/story-utils";
import { GrowthFitInputs } from "./companygrowthfitinputs";

type Company = components["schemas"]["Company"];
type DataCompleteness = components["schemas"]["DataCompleteness"];

afterEach(cleanup);

const company: Company = {
  id: "o-1",
  writable: true,
  display_name: "Brandt Automotive GmbH",
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

const completeness: DataCompleteness = {
  present: 5,
  expected: 7,
  needed: 4,
  inputs: [
    { input: "offer_summary", present: true },
    { input: "icp", present: true },
    { input: "industry", present: true },
    { input: "buying_center", present: false },
    { input: "buying_intents", present: true },
    { input: "employee_range", present: false },
    { input: "technology", present: true },
  ],
  missing: ["buying_center", "employee_range"],
};

function show(industry?: Company["industry"], writable = true) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read", "update"] }),
    "GET /companies/o-1/profile-fields": () =>
      jsonResponse({
        data: [
          {
            field: "industry",
            value: "Fleet logistics",
            source: "site_read",
            version: 1,
            updated_at: "2026-07-01T09:00:00Z",
          },
        ],
      }),
  });
  const client = storyQueryClient();
  render(
    <StoryProviders client={client}>
      <GrowthFitInputs
        company={{ ...company, industry, writable }}
        completeness={completeness}
      />
    </StoryProviders>,
  );
  return client;
}

it("shows the industry the site read when the record has none, and names the two gaps", async () => {
  show();

  expect(await screen.findByText(/Fleet logistics/)).toBeVisible();
  expect(screen.getAllByText("Missing")).toHaveLength(2);
});

it("names the record's own industry from the list", async () => {
  show("automotive");

  // The profile fields replace the node after the first paint: ask again.
  await waitFor(() => expect(screen.getByText("Automotive")).toBeVisible());
});

// The buying center is a profile field with an editor of its own, so the bare
// Add belongs to the missing size.
const addSize = en["co.narrative.add"];

it("offers Add on the missing size to a reader who may edit the company", async () => {
  show("automotive");
  expect(await screen.findByRole("button", { name: addSize })).toBeEnabled();
});

it("shows the gap and no Add to a reader who may not", async () => {
  const client = show("automotive", false);
  await waitFor(() =>
    expect(client.getQueryState(["me"])?.status).toBe("success"),
  );
  await waitFor(() => expect(screen.getByText("Automotive")).toBeVisible());
  expect(screen.getAllByText("Missing")).toHaveLength(2);
  expect(screen.queryByRole("button", { name: addSize })).toBeNull();
});
