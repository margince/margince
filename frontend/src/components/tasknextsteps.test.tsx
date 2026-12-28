/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import type { components } from "../api/schema";
import { en } from "../i18n/en";
import { routeHash } from "../lib/router";
import { WriteToProvider } from "../lib/writeto";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../testing/story-utils";
import { TaskNextSteps, useTaskNextSteps } from "./tasknextsteps";

type Activity = components["schemas"]["Activity"];

afterEach(() => {
  cleanup();
  globalThis.location.hash = "";
});

const TASK: Activity = {
  occurred_precision: "instant",
  offers_email: false,
  id: "task-1",
  kind: "task",
  subject: "Book the site visit with Alice",
  occurred_at: "2026-09-08T09:00:00Z",
  is_done: false,
  links: [
    { entity_type: "deal", entity_id: "d-1" },
    { entity_type: "contact", entity_id: "c-1" },
  ],
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-09-08T09:00:00Z",
  updated_at: "2026-09-08T09:00:00Z",
};

function show(task: Activity, routes: Parameters<typeof installFetchStub>[0]) {
  const client = storyQueryClient();
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /contacts/c-1": () =>
      jsonResponse({ id: "c-1", full_name: "Alice Brandt", archived_at: null }),
    ...routes,
  });
  render(
    <StoryProviders client={client}>
      <TaskNextSteps task={task} />
    </StoryProviders>,
  );
  return client;
}

const BOOKER = ["read", "create"] as const;

const bookingRoutes = (
  activity: readonly ("read" | "create")[],
  attachable: boolean,
) => ({
  "GET /me": meRoute({ activity: [...activity] }),
  "GET /contacts/c-1": () =>
    jsonResponse({
      id: "c-1",
      full_name: "Alice Brandt",
      archived_at: null,
      attachable,
    }),
});

it("a meeting task links to the booking for the contact it is filed on", async () => {
  const user = userEvent.setup();
  show({ ...TASK, task_type: "meet" }, bookingRoutes(BOOKER, true));
  const book = routeHash({ screen: "book", id: "contact-c-1" });

  const link = await screen.findByRole("link", {
    name: en["scheduling.bookContact"],
  });
  expect(link.getAttribute("href")).toContain(book);
  await user.click(link);
  expect(globalThis.location.hash).toBe(book);
});

it.each([
  ["a contact the reader may not book", BOOKER, false],
  ["a role that may not create activities", ["read"], true],
] as const)(
  "a meeting task links to no booking for %s",
  async (_, activity, attachable) => {
    const client = show(
      { ...TASK, task_type: "meet" },
      bookingRoutes(activity, attachable),
    );

    await waitFor(() => {
      expect(client.getQueryState(["contact", "c-1"])?.status).toBe("success");
      expect(client.getQueryState(["me"])?.status).toBe("success");
    });
    expect(
      screen.queryByRole("link", { name: en["scheduling.bookContact"] }),
    ).toBeNull();
  },
);

it("a review task links to the most specific record it is filed on", async () => {
  const user = userEvent.setup();
  show({ ...TASK, task_type: "review" }, {});
  const deal = routeHash({ screen: "deals", id: "d-1" });

  const link = await screen.findByRole("link", {
    name: en["task.next.reviewDeal"],
  });
  expect(link.getAttribute("href")).toContain(deal);
  await user.click(link);
  expect(globalThis.location.hash).toBe(deal);
});

it("a task to do has no step: Done is the whole of it", async () => {
  show({ ...TASK, task_type: "do" }, {});

  expect(screen.queryByRole("button")).toBeNull();
  expect(screen.queryByRole("link")).toBeNull();
});

function PrimaryStep({ task }: { task: Activity }) {
  return useTaskNextSteps(task, false, true).steps;
}

it.each([
  ["Call Alice about the rollout", true],
  ["Alice zum Rollout anrufen", true],
  ["Gọi Alice về triển khai", true],
  ["Call notes: send to Alice", false],
  ["Call for proposals: reply to Alice", false],
  ["Call off the review", false],
  ["Alice nicht anrufen", false],
  ["Call Ben", false],
] as const)(
  "the primary action follows the named contact in %s",
  async (subject, callback) => {
    const task: Activity = {
      ...TASK,
      subject,
      task_type: "reach_out",
      reply_channel: "email",
      email_target: { entity_type: "contact", entity_id: "c-1" },
    };
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      "GET /contacts/c-1": () =>
        jsonResponse({
          id: "c-1",
          full_name: "Alice Brandt",
          primary_email: "alice@example.com",
          phones: [{ phone: "+12025550141", is_primary: true }],
        }),
    });
    render(
      <StoryProviders>
        <WriteToProvider writeTo={() => undefined}>
          <PrimaryStep task={task} />
        </WriteToProvider>
      </StoryProviders>,
    );
    expect(
      await screen.findByText(
        en[callback ? "record.verb.call" : "task.next.draftEmail"],
      ),
    ).toBeTruthy();
  },
);
