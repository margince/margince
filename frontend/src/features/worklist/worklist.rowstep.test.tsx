/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { taskRow } from "../../testing/brief.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WorklistRow } from "./worklist.row";
import { rowMenuLines } from "./worklist.row.testing";

afterEach(cleanup);

type WorklistItem = components["schemas"]["WorklistItem"];

function queueRow(taskType: WorklistItem["task_type"]): WorklistItem {
  return {
    ...taskRow("task-1", "Write to Alice about the renewal"),
    contact: { id: "c-1", label: "Alice Brandt" },
    task_type: taskType,
  };
}

function stubReads(reads: string[]) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }, { roles: ["rep"] }),
    "GET /activities/task-1": () => {
      reads.push("task-1");
      return jsonResponse({
        id: "task-1",
        kind: "task",
        subject: "Write to Alice about the renewal",
        occurred_at: "2026-09-08T09:00:00Z",
        is_done: false,
        task_type: "reach_out",
        links: [{ entity_type: "contact", entity_id: "c-1" }],
        email_target: { entity_type: "contact", entity_id: "c-1" },
      });
    },
    "GET /contacts/c-1": () =>
      jsonResponse({
        id: "c-1",
        full_name: "Alice Brandt",
        primary_email: "alice@example.com",
      }),
  });
}

it("a queue row offers the step its task's type asks for, and Done in its menu", async () => {
  stubReads([]);
  render(
    <StoryProviders>
      <WorklistRow item={queueRow("reach_out")} owner="" />
    </StoryProviders>,
  );
  expect(
    await screen.findByRole("link", { name: en["record.verb.email"] }),
  ).toBeTruthy();
  expect(await rowMenuLines()).toContain(en["tasks.complete"]);
});

it("a do task has no step beyond Done, so its row reads nothing more", async () => {
  const reads: string[] = [];
  stubReads(reads);
  render(
    <StoryProviders>
      <WorklistRow item={queueRow("do")} owner="" />
    </StoryProviders>,
  );
  expect(
    await screen.findByRole("button", { name: en["tasks.complete"] }),
  ).toBeTruthy();
  expect(
    screen.queryByRole("link", { name: en["record.verb.email"] }),
  ).toBeNull();
  expect(reads).toEqual([]);
});
