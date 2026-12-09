/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { en } from "../i18n/en";
import { taskWriteKeys } from "../lib/activitykeys";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../testing/story-utils";
import { TaskDetailDialog, useTaskUpdate } from "./taskactions";

afterEach(cleanup);

const SUBJECT = "Prepare for your first meeting with Ada";

function Dialog() {
  const update = useTaskUpdate(taskWriteKeys("contact", "c-9"));
  return (
    <TaskDetailDialog
      activityId="task-1"
      readOnly={false}
      onClose={() => {}}
      update={update}
      openerFor={() => undefined}
    />
  );
}

function showTask(
  source: string,
  guest: { entity_type: "contact" | "lead"; entity_id: string } = {
    entity_type: "contact",
    entity_id: "c-9",
  },
) {
  installFetchStub({
    "GET /me": meRoute({
      activity: ["read", "update"],
      contact: ["read"],
      lead: ["read"],
    }),
    "GET /activities/task-1": () =>
      jsonResponse({
        id: "task-1",
        kind: "task",
        writable: true,
        subject: SUBJECT,
        occurred_at: "2026-12-10T09:00:00Z",
        is_done: false,
        version: 1,
        source_system: source,
        source_activity_id: "m-1",
        links: [guest],
      }),
    "GET /activities/m-1": () =>
      jsonResponse({ title: "Not found", status: 404 }, 404),
    "GET /contacts/c-9": () =>
      jsonResponse({ id: "c-9", full_name: "Ada Lovelace", version: 1 }),
  });
  render(
    <StoryProviders client={storyQueryClient()}>
      <Dialog />
    </StoryProviders>,
  );
}

test("a first meeting's preparation task opens that meeting's brief on the guest's record", async () => {
  showTask("first_meeting_prep");
  await screen.findAllByText(SUBJECT);

  const link = await screen.findByRole("link", {
    name: en["deal360.openBrief"],
  });
  expect(link.getAttribute("href")).toContain("contacts/c-9?prep=m-1");
});

test("a lead's preparation task opens the same brief on the lead's record", async () => {
  showTask("first_meeting_prep", { entity_type: "lead", entity_id: "l-4" });
  await screen.findAllByText(SUBJECT);

  const link = await screen.findByRole("link", {
    name: en["deal360.openBrief"],
  });
  expect(link.getAttribute("href")).toContain("leads/l-4?prep=m-1");
});

test("another task about a meeting offers no brief", async () => {
  showTask("no_activity_reminder");
  await screen.findAllByText(SUBJECT);

  expect(
    screen.queryByRole("link", { name: en["deal360.openBrief"] }),
  ).toBeNull();
});
