/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import type { components } from "../api/schema";
import { en } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { TaskNextSteps } from "./tasknextsteps";

type Activity = components["schemas"]["Activity"];

afterEach(cleanup);

const TASK: Activity = {
  occurred_precision: "instant",
  offers_email: false,
  id: "task-1",
  kind: "task",
  subject: "Decide who can read a conversation on this deal",
  occurred_at: "2026-09-08T09:00:00Z",
  is_done: false,
  task_type: "review",
  source_system: "holder_review",
  source_activity_id: "mail-1",
  links: [{ entity_type: "deal", entity_id: "d-1" }],
  source: "automation",
  captured_by: "system:deal-standing",
  created_at: "2026-09-08T09:00:00Z",
  updated_at: "2026-09-08T09:00:00Z",
};

const ALL: Activity["held_conversation_answers"] = [
  "share",
  "keep_private",
  "not_about_deal",
];

function show(answers: Activity["held_conversation_answers"]) {
  const calls: string[] = [];
  const record = (key: string) => (body: unknown) => {
    calls.push(`${key} ${JSON.stringify(body)}`);
    return jsonResponse({});
  };
  installFetchStub({
    "GET /me": meRoute({
      activity: ["read", "update"],
      deal: ["read", "update"],
    }),
    "GET /activities/mail-1": () =>
      jsonResponse({
        ...TASK,
        id: "mail-1",
        kind: "email",
        thread_key: "thread-a",
      }),
    "GET /deals/d-1": () =>
      jsonResponse({ id: "d-1", owner_id: "u-2", writable: true }),
    "POST /activities/threads/thread-a/audience": record("audience"),
    "POST /activities/mail-1/deal-decline": record("decline"),
  });
  render(
    <StoryProviders>
      <TaskNextSteps task={{ ...TASK, held_conversation_answers: answers }} />
    </StoryProviders>,
  );
  return calls;
}

it("a held conversation offers the three answers and no Done", async () => {
  show(ALL);

  expect(
    await screen.findByRole("button", { name: en["task.held.share"] }),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: en["task.held.notThisDeal"] }),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: en["task.held.keepPrivate"] }),
  ).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: en["tasks.complete"] }),
  ).toBeNull();
});

it("A shared-mailbox holder is offered only the answers the server names", async () => {
  show(["not_about_deal"]);

  await screen.findByRole("button", { name: en["task.held.notThisDeal"] });
  expect(
    screen.queryByRole("button", { name: en["task.held.share"] }),
  ).toBeNull();
  expect(
    screen.queryByRole("button", { name: en["task.held.keepPrivate"] }),
  ).toBeNull();
});

it("Share and Keep private write the conversation's audience, and Not about this deal declines it whole", async () => {
  const user = userEvent.setup();
  const calls = show(ALL);

  await user.click(
    await screen.findByRole("button", { name: en["task.held.share"] }),
  );
  await waitFor(() => expect(calls).toContain('audience {"share":true}'));
  await user.click(
    screen.getByRole("button", { name: en["task.held.keepPrivate"] }),
  );
  await waitFor(() => expect(calls).toContain('audience {"share":false}'));
  await user.click(
    screen.getByRole("button", { name: en["task.held.notThisDeal"] }),
  );
  await waitFor(() =>
    expect(calls).toContain('decline {"deal_id":"d-1","conversation":true}'),
  );
});
