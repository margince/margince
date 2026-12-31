// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { readFact } from "../../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../../testing/story-utils";
import { GrowthFitInputs } from "./companygrowthfitinputs";

type Company = components["schemas"]["Company"];
type GrowthFitInput = components["schemas"]["GrowthFitInput"];
type ProfileField = components["schemas"]["CompanyProfileField"];
type Fact = components["schemas"]["CompanyFact"];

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

const GAPS: GrowthFitInput[] = [
  "icp",
  "industry",
  "employee_range",
  "technology",
];

const agedField: ProfileField = {
  field: "icp",
  value: "Regional logistics firms",
  source: "site_read",
  captured_by: "agent-1",
  retrieved_at: "2025-01-01T09:00:00Z",
  version: 1,
  updated_at: "2025-01-01T09:00:00Z",
};

const agedSize: Fact = readFact({
  category: "company",
  field: "employee_range",
  value: "201-500",
  value_key: "",
  updated_at: "2025-01-01T09:00:00Z",
});

const answerOf = (rows: readonly unknown[] | null) =>
  rows
    ? jsonResponse({ data: rows })
    : jsonResponse({ title: "Unavailable", status: 403 }, 403);

function show({
  gaps = GAPS,
  fields = [],
  facts = [],
  writable = true,
}: Readonly<{
  gaps?: readonly GrowthFitInput[];
  fields?: readonly ProfileField[] | null;
  // Null for a read the server refused.
  facts?: readonly Fact[] | null;
  writable?: boolean;
}> = {}) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read", "update"] }),
    "GET /companies/o-1/profile-fields": () => answerOf(fields),
    "GET /companies/o-1/facts": () => answerOf(facts),
  });
  return mountInputs(gaps, writable);
}

function mountInputs(gaps: readonly GrowthFitInput[], writable = true) {
  const client = storyQueryClient();
  render(
    <StoryProviders client={client}>
      <GrowthFitInputs
        company={{ ...company, writable }}
        completeness={{
          present: 7 - gaps.length,
          expected: 7,
          needed: 4,
          missing: [...gaps],
          inputs: (
            [
              "offer_summary",
              "icp",
              "industry",
              "buying_center",
              "buying_intents",
              "employee_range",
              "technology",
            ] as const
          ).map((input) => ({ input, present: !gaps.includes(input) })),
        }}
      />
    </StoryProviders>,
  );
  return client;
}

const adding = (field: string) => `Add ${field}`;
const icp = en["co.profileField.icp"];

const missingList = () =>
  screen.findByRole("list", { name: en["co.growthFit.missingList"] });

it("names the inputs that do not count, and no others", async () => {
  show();
  const items = within(await missingList()).getAllByRole("listitem");
  expect(items).toHaveLength(4);
  expect(items[3]).toHaveTextContent(en["co.growthFit.fromSiteRead"]);
  expect(screen.queryByText(en["co.profileField.offer_summary"])).toBeNull();
});

it("draws nothing when every input counts", async () => {
  const client = show({ gaps: [] });
  await waitFor(() =>
    expect(client.getQueryState(["me"])?.status).toBe("success"),
  );
  expect(screen.queryByRole("list")).toBeNull();
});

it("opens a missing profile field as a paragraph", async () => {
  const user = userEvent.setup();
  show();
  await user.click(await screen.findByRole("button", { name: adding(icp) }));
  const box = await screen.findByRole("textbox", { name: icp });
  await user.type(box, "City fleets.{Enter}Ports.");
  expect(box).toHaveValue("City fleets.\nPorts.");
});

it("opens the company's own form for a missing industry", async () => {
  const user = userEvent.setup();
  show();
  await user.click(
    await screen.findByRole("button", { name: adding("Industry") }),
  );
  expect(await screen.findByRole("dialog")).toBeVisible();
});

it("states a missing size in place, and gives focus back on cancel", async () => {
  const user = userEvent.setup();
  show();
  const opener = await screen.findByRole("button", {
    name: adding("Employees"),
  });
  await user.click(opener);
  expect(screen.getByRole("textbox")).toHaveFocus();
  await user.click(
    screen.getByRole("button", { name: en["co.facts.addCancel"] }),
  );
  expect(screen.queryByRole("textbox")).toBeNull();
  expect(opener).toHaveFocus();
});

it("asks for a verdict on a recorded value that is out of date", async () => {
  show({
    gaps: ["icp", "employee_range"],
    fields: [agedField],
    facts: [agedSize],
  });
  const stale = await screen.findByRole("list", {
    name: en["co.growthFit.staleList"],
  });
  const [size, field] = [/201-500/, /Regional logistics/].map((value) =>
    within(stale)
      .getAllByRole("listitem")
      .find((row) => value.test(row.textContent ?? "")),
  );
  for (const row of [size, field]) {
    expect(row).toBeDefined();
    expect(within(row ?? stale).getAllByRole("button").length).toBeGreaterThan(
      1,
    );
  }
  expect(
    screen.queryByRole("list", { name: en["co.growthFit.missingList"] }),
  ).toBeNull();
});

it("asks for a verdict on an out-of-date value an agent set", async () => {
  show({
    gaps: ["icp", "employee_range"],
    fields: [{ ...agedField, source: "agent" }],
    facts: [{ ...agedSize, source: "agent" }],
  });
  const stale = await screen.findByRole("list", {
    name: en["co.growthFit.staleList"],
  });
  for (const verb of ["evidence.confirm", "evidence.correct"] as const) {
    expect(
      within(stale).getAllByRole("button", { name: en[verb] }),
    ).toHaveLength(2);
  }
});

const namesIn = (list: HTMLElement) =>
  within(list)
    .getAllByRole("listitem")
    .map((item) => item.textContent);
const unreadList = () =>
  screen.findByRole("list", { name: en["connectionOutcomes.unread"] });

it("names the inputs of a failed facts read apart, with no verb but Retry", async () => {
  show({ gaps: ["icp", "employee_range", "technology"], facts: null });
  expect(namesIn(await unreadList())).toEqual(["Employees", "Technology"]);
  expect(namesIn(await missingList())).toEqual([icp]);
  expect(
    screen.queryByRole("button", { name: adding("Employees") }),
  ).toBeNull();
  expect(screen.getByRole("alert")).toBeVisible();
});

it("still offers a missing industry when the profile read failed", async () => {
  show({ gaps: ["icp", "industry"], fields: null });
  expect(namesIn(await unreadList())).toEqual([icp]);
  expect(screen.queryByRole("button", { name: adding(icp) })).toBeNull();
  expect(
    await screen.findByRole("button", { name: adding("Industry") }),
  ).toBeInTheDocument();
});

it("asks for the verdict once a retry has read the value", async () => {
  const user = userEvent.setup();
  let refused = true;
  installFetchStub({
    "GET /me": meRoute({ company: ["read", "update"] }),
    "GET /companies/o-1/profile-fields": () =>
      answerOf(refused ? null : [agedField]),
    "GET /companies/o-1/facts": () => answerOf([]),
  });
  mountInputs(["icp"]);
  await unreadList();
  refused = false;
  await user.click(screen.getByRole("button", { name: en["common.retry"] }));
  expect(await screen.findByText("Regional logistics firms")).toBeVisible();
  expect(
    screen.queryByRole("list", { name: en["connectionOutcomes.unread"] }),
  ).toBeNull();
});

it("gives a reader who may not edit the names and no verb", async () => {
  const client = show({ writable: false, fields: [agedField] });
  await missingList();
  await waitFor(() =>
    expect(client.getQueryState(["me"])?.status).toBe("success"),
  );
  expect(screen.getByText("Regional logistics firms")).toBeVisible();
  expect(screen.queryByRole("button")).toBeNull();
});
