// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { heldThreadList } from "../../testing/heldthreads.fixtures";
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider, translate } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { linkedInReachFixture } from "../../testing/reachfixture";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
} from "../../testing/story-utils";
import { ConnectionOutcomesCard } from "./connection-outcomes";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const HELD: components["schemas"]["HeldThread"] = {
  thread_key: "t-1",
  activity_id: "01a05500-0000-7000-8000-0000000000a1",
  subject: "Held mail",
  status: "held",
  pending: false,
  attempts: 1,
  has_message: true,
  kind: "legal",
};

function routes(overrides: RouteMap = {}): RouteMap {
  return {
    "GET /me": () => jsonResponse(meFixture()),
    "GET /capture/senders": () => jsonResponse({ data: [] }),
    "GET /capture/contacts-awaiting-decision": () => jsonResponse({ data: [] }),
    "GET /capture/held-threads": () => jsonResponse(heldThreadList()),
    "GET /me/linkedin-reach": () => jsonResponse(linkedInReachFixture()),
    ...overrides,
  };
}

function renderCard(client = new QueryClient()) {
  client.setDefaultOptions({ queries: { retry: false } });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ConnectionOutcomesCard />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return client;
}

it("counts every account the network reaches, not the page the drawer lists", async () => {
  const page = linkedInReachFixture([
    {
      company_id: "018f3a1b-0000-7000-8000-0000000000a1",
      display_name: "Nordwind Logistik GmbH",
      connections: 4,
      contacts_on_file: 1,
    },
  ]);
  installFetchStub(
    routes({
      "GET /me/linkedin-reach": () =>
        jsonResponse({ ...page, accounts_total: 250 }),
    }),
  );
  renderCard();

  expect(await screen.findByText("250 companies")).toBeVisible();
});

it("keeps the waiting row on screen when its read fails, with a retry", async () => {
  let failing = true;
  installFetchStub(
    routes({
      "GET /capture/contacts-awaiting-decision": () =>
        failing
          ? jsonResponse({ title: "Internal Server Error" }, 500)
          : jsonResponse({ data: [] }),
    }),
  );
  const user = userEvent.setup();
  renderCard();

  const retry = await screen.findByRole("button", {
    name: "Retry Waiting on a decision",
  });
  expect(
    screen.getByText(englishCopy["connectionOutcomes.unread"]),
  ).toBeVisible();

  failing = false;
  await user.click(retry);
  await waitFor(() =>
    expect(
      screen.queryByRole("button", { name: "Retry Waiting on a decision" }),
    ).not.toBeInTheDocument(),
  );
});

it("says None yet on every row of a fresh seat, with no list to open", async () => {
  installFetchStub(
    routes({
      "GET /me/linkedin-reach": () => jsonResponse(linkedInReachFixture([])),
    }),
  );
  renderCard();

  await waitFor(() => expect(screen.getAllByText("None yet")).toHaveLength(3));
  // Hidden mail and Hide rules have no count to be empty by, so they open.
  expect(
    screen
      .getAllByRole("button")
      .map((verb) => verb.getAttribute("aria-label")),
  ).toEqual(["View Hidden mail", "View Hide rules"]);
});

it("counts each list and opens a drawer from its row", async () => {
  installFetchStub(
    routes({
      "GET /capture/senders": () =>
        jsonResponse({
          data: Array.from({ length: 24 }, (_, i) => ({
            address: `sender${i}@example.com`,
            kind: "contact",
            overruled: false,
            record_exists: false,
            message_count: 1,
          })),
        }),
      "GET /capture/contacts-awaiting-decision": () =>
        jsonResponse({
          data: [0, 1].map((i) => ({
            contact_id: `0190b7a2-0000-7000-8000-00000000003${i}`,
            emails: [`waiting${i}@example.com`],
            addresses: [
              { email: `waiting${i}@example.com`, state: "classifying" },
            ],
            captured_at: "2026-09-10T14:40:00Z",
          })),
        }),
      "GET /capture/held-threads": () =>
        jsonResponse(
          heldThreadList(
            [1, 2, 3].map((i) => ({ ...HELD, thread_key: `t-${i}` })),
          ),
        ),
      "GET /me/linkedin-reach": () =>
        jsonResponse(
          linkedInReachFixture([
            {
              company_id: "018f3a1b-0000-7000-8000-0000000000b1",
              display_name: "Company 1",
              connections: 3,
              contacts_on_file: 1,
            },
          ]),
        ),
    }),
  );
  renderCard();

  expect(await screen.findByText("24 senders")).toBeVisible();
  await waitFor(() =>
    expect(screen.getAllByRole("button", { name: /^View / })).toHaveLength(6),
  );

  await userEvent.click(
    screen.getByRole("button", {
      name: translate("en", "connectionOutcomes.viewNamed", {
        name: englishCopy["senders.title"],
      }),
    }),
  );
  expect(
    await screen.findByRole("dialog", { name: englishCopy["senders.title"] }),
  ).toBeVisible();
});

it("opens the hide rules from their row and gives focus back to it", async () => {
  installFetchStub(
    routes({ "GET /capture/hide-rules": () => jsonResponse({ data: [] }) }),
  );
  const user = userEvent.setup();
  renderCard();

  const view = await screen.findByRole("button", { name: "View Hide rules" });
  await user.click(view);
  expect(
    await screen.findByRole("dialog", {
      name: englishCopy["hideRules.title"],
    }),
  ).toBeVisible();
  await user.keyboard("{Escape}");
  await waitFor(() => expect(view).toHaveFocus());
});

it("keeps the held row on screen when its read fails, with a retry", async () => {
  installFetchStub(
    routes({
      "GET /capture/held-threads": () =>
        jsonResponse({ title: "Internal Server Error" }, 500),
    }),
  );
  renderCard();

  expect(
    await screen.findByRole("button", {
      name: "Retry Mail not shared with the team",
    }),
  ).toBeVisible();
  expect(
    screen.getByText(englishCopy["connectionOutcomes.unread"]),
  ).toBeVisible();
});

it("claims no figure while a list is still loading", async () => {
  installFetchStub(
    routes({ "GET /capture/held-threads": () => new Promise(() => {}) }),
  );
  renderCard();

  await waitFor(() => expect(screen.getAllByText("None yet")).toHaveLength(2));
  expect(document.querySelectorAll(".settingrow .skeleton")).toHaveLength(1);
});

it("returns focus to the card when the drawer's list empties before it closes", async () => {
  let held = [HELD];
  installFetchStub(
    routes({
      "GET /capture/held-threads": () => jsonResponse(heldThreadList(held)),
    }),
  );
  const user = userEvent.setup();
  const client = renderCard();

  await user.click(
    await screen.findByRole("button", {
      name: "View Mail not shared with the team",
    }),
  );
  held = [];
  await client.invalidateQueries({ queryKey: ["held-threads"] });
  await waitFor(() =>
    expect(
      screen.queryByRole("button", {
        name: "View Mail not shared with the team",
      }),
    ).not.toBeInTheDocument(),
  );
  await user.keyboard("{Escape}");

  await waitFor(() =>
    expect(document.activeElement).toBe(
      screen.getByText(englishCopy["connectionOutcomes.title"]),
    ),
  );
});

it("returns focus to the card while the drawer's list is still re-reading", async () => {
  let reads = 0;
  installFetchStub(
    routes({
      "GET /capture/held-threads": () => {
        reads += 1;
        return reads === 1
          ? jsonResponse(heldThreadList([HELD]))
          : new Promise<Response>(() => {});
      },
    }),
  );
  const user = userEvent.setup();
  const client = renderCard();

  await user.click(
    await screen.findByRole("button", {
      name: "View Mail not shared with the team",
    }),
  );
  void client.invalidateQueries({ queryKey: ["held-threads"] });
  await waitFor(() => expect(reads).toBe(2));
  await user.keyboard("{Escape}");

  await waitFor(() =>
    expect(document.activeElement).toBe(
      screen.getByText(englishCopy["connectionOutcomes.title"]),
    ),
  );
});

it("opens the held-mail controls from health and clears only the review parameter on close", async () => {
  window.location.hash = "#/settings/capture-activity?review=held&keep=1";
  installFetchStub(
    routes({
      "GET /capture/held-threads": () => jsonResponse(heldThreadList([HELD])),
    }),
  );
  const user = userEvent.setup();
  renderCard();
  expect(
    await screen.findByRole("dialog", {
      name: englishCopy["heldThreads.title"],
    }),
  ).toBeVisible();
  await user.keyboard("{Escape}");
  await waitFor(() =>
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
  );
  expect(window.location.hash).toContain("keep=1");
  expect(window.location.hash).not.toContain("review=");
});
