// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import {
  company360,
  companyBackstop,
  emptySection,
} from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import { CompanyScreen } from "./companies";

type Company360 = components["schemas"]["Company360"];
type Company360Deal = components["schemas"]["Company360Deal"];
type Company360Project = components["schemas"]["Company360Project"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const DEAL: Company360Deal = {
  deal_id: "d-1",
  name: "Fleet retrofit",
  status: "open",
  stalled: false,
};

const PROJECT: Company360Project = {
  project_id: "p-1",
  name: "Depot rollout",
  phase: "delivering",
  quiet: false,
};

const ONE_DEAL: Company360["deals"] = {
  data: [DEAL],
  page: emptySection.page,
  won: [],
  won_page: { has_more: false, next_cursor: null },
  won_lifetime: { amount_minor: 0, currency: "EUR" },
  lost_count: 0,
};

function renderWith(view: Company360) {
  stubFetch(async (url) => companyBackstop(url), { company360: view });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <CompanyScreen id="o-1" />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("CompanyScreen: what the tab strip counts", () => {
  it("counts the history from the server's total, past the page it sent", async () => {
    renderWith({
      ...company360,
      activities: {
        data: [],
        page: { has_more: true, next_cursor: "c1", total: 42 },
      },
    });

    expect(
      await screen.findByRole("button", { name: /^History\W+42$/ }),
    ).toBeTruthy();
  });

  const task = { activity_id: "a-1", subject: "Call Dana", overdue: false };

  it("counts the open tasks from the server's total, past the rows it sent", async () => {
    renderWith({
      ...company360,
      next_steps: {
        data: [task],
        page: { has_more: true, next_cursor: null, total: 28 },
      },
    });

    expect(
      await screen.findByRole("button", { name: /^Tasks\W+28$/ }),
    ).toBeTruthy();
  });

  it("counts the task rows of a server that sends no total, while they are all of them", async () => {
    renderWith({
      ...company360,
      next_steps: { data: [task], page: emptySection.page },
    });

    expect(
      await screen.findByRole("button", { name: /^Tasks\W+1$/ }),
    ).toBeTruthy();
  });

  it("draws no task figure for a cut list with no total", async () => {
    renderWith({
      ...company360,
      next_steps: {
        data: [task],
        page: { has_more: true, next_cursor: null },
      },
    });

    expect(await screen.findByRole("button", { name: "Tasks" })).toBeTruthy();
  });

  it("counts deals and projects together while both lists are whole", async () => {
    renderWith({
      ...company360,
      deals: ONE_DEAL,
      projects: [PROJECT, { ...PROJECT, project_id: "p-2" }],
      projects_page: { has_more: false, next_cursor: null },
    });

    expect(
      await screen.findByRole("button", { name: /^Deals and projects\W+3$/ }),
    ).toBeTruthy();
  });

  it("draws no figure when the project list was cut short", async () => {
    renderWith({
      ...company360,
      deals: ONE_DEAL,
      projects: [PROJECT],
      projects_page: { has_more: true, next_cursor: "c1" },
    });

    expect(
      await screen.findByRole("button", {
        name: englishCopy["tab.dealsProjects"],
      }),
    ).toBeTruthy();
  });

  it("counts won deals with the open ones and the projects", async () => {
    renderWith({
      ...company360,
      deals: {
        ...ONE_DEAL,
        won: [{ ...DEAL, deal_id: "d-w", status: "won" }],
        won_page: { has_more: false, next_cursor: null },
      },
      projects: [PROJECT],
      projects_page: { has_more: false, next_cursor: null },
    });

    expect(
      await screen.findByRole("button", { name: /^Deals and projects\W+3$/ }),
    ).toBeTruthy();
  });

  it("draws no figure when the won list was cut short", async () => {
    renderWith({
      ...company360,
      deals: {
        ...ONE_DEAL,
        won: [],
        won_page: { has_more: true, next_cursor: "c1" },
      },
      projects: [PROJECT],
      projects_page: { has_more: false, next_cursor: null },
    });

    expect(
      await screen.findByRole("button", {
        name: englishCopy["tab.dealsProjects"],
      }),
    ).toBeTruthy();
  });

  it("draws no figure when the server sent no won list", async () => {
    renderWith({
      ...company360,
      deals: { ...ONE_DEAL, won: undefined, won_page: undefined },
      projects: [PROJECT],
      projects_page: { has_more: false, next_cursor: null },
    });

    expect(
      await screen.findByRole("button", {
        name: englishCopy["tab.dealsProjects"],
      }),
    ).toBeTruthy();
  });
});
