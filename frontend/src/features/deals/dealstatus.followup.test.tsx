// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { sessionOptions } from "../../lib/session";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../../testing/story-utils";
import { DealStatusCardPanel } from "./dealstatus";

const created = "00000000-0000-7000-8000-0000000000aa";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("names the follow-up it created and opens that task, not the deal", async () => {
  const task = {
    id: created,
    kind: "task",
    subject: "Agree the next step",
    is_done: false,
    writable: true,
    version: 1,
    occurred_at: "2026-08-24T12:00:00Z",
    created_at: "2026-08-24T12:00:00Z",
    updated_at: "2026-08-24T12:00:00Z",
  };
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "create", "update"] }),
    "GET /deals/demo-deal/status": () =>
      jsonResponse({
        deal_id: "demo-deal",
        story: { sentences: [] },
        next: {
          action: "create_task",
          reason: "Agree the next step",
          arguments: { subject: "Agree the next step", source: "manual" },
          evidence: [],
        },
        generated_at: "2026-08-24T12:00:00Z",
        generated_by: "deterministic",
      }),
    "GET /deals/demo-deal/coverage": () =>
      jsonResponse({ stakeholders: [], risks: [] }),
    "POST /tasks": () => jsonResponse(task, 201),
    [`GET /activities/${created}`]: () => jsonResponse(task),
  });
  const user = userEvent.setup();
  render(
    <StoryProviders>
      <DealStatusCardPanel
        deal={{ id: "demo-deal", name: "Demo deal" }}
        onOpenEmail={vi.fn()}
      />
    </StoryProviders>,
  );
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["deal360.createTask"],
    }),
  );
  expect(
    await screen.findByText(englishCopy["deal360.followUpCreated"]),
  ).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Open task" }));
  await waitFor(() =>
    expect(screen.getByRole("dialog")).toHaveTextContent("Agree the next step"),
  );
});

// The server's MoveRefusal is the one answer to whether a seat may take the
// move. The card draws its refusal, with its reason, as a control that is off.
it("states why the server refused the follow-up, offers no verb, and writes no task", async () => {
  const reason =
    "Your role can only read. Ask an administrator for another role.";
  const writes: string[] = [];
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /deals/demo-deal/status": () =>
      jsonResponse({
        deal_id: "demo-deal",
        story: { sentences: [] },
        next: {
          action: "create_task",
          blocked_reason: reason,
          reason: "Agree the next step",
          arguments: { subject: "Agree the next step", source: "manual" },
          evidence: [],
        },
        generated_at: "2026-08-24T12:00:00Z",
        generated_by: "deterministic",
      }),
    "GET /deals/demo-deal/coverage": () =>
      jsonResponse({ stakeholders: [], risks: [] }),
    "POST /tasks": () => {
      writes.push("POST /tasks");
      return jsonResponse({}, 201);
    },
  });
  render(
    <StoryProviders>
      <DealStatusCardPanel
        deal={{ id: "demo-deal", name: "Demo deal" }}
        onOpenEmail={vi.fn()}
      />
    </StoryProviders>,
  );

  expect(await screen.findByText("Agree the next step")).toBeVisible();
  expect(await screen.findByText(reason)).toBeVisible();
  expect(
    screen.queryByRole("button", { name: englishCopy["deal360.createTask"] }),
  ).toBeNull();
  expect(writes).toEqual([]);
});

it("states why the server refused the follow-up draft in place of its verb", async () => {
  const reason =
    "Your role can only read. Ask an administrator for another role.";
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /deals/demo-deal/status": () =>
      jsonResponse({
        deal_id: "demo-deal",
        story: { sentences: [] },
        next: {
          action: "draft_email",
          blocked_reason: reason,
          reason: "Follow up on the meeting",
          arguments: {
            activity_id: "m-1",
            links: [{ entity_type: "contact", entity_id: "p-1" }],
          },
          evidence: [],
        },
        generated_at: "2026-08-24T12:00:00Z",
        generated_by: "deterministic",
      }),
    "GET /deals/demo-deal/coverage": () =>
      jsonResponse({ stakeholders: [], risks: [] }),
  });
  render(
    <StoryProviders>
      <DealStatusCardPanel
        deal={{ id: "demo-deal", name: "Demo deal" }}
        onOpenEmail={vi.fn()}
      />
    </StoryProviders>,
  );

  expect(await screen.findByText("Follow up on the meeting")).toBeVisible();
  expect(await screen.findByText(reason)).toBeVisible();
  expect(
    screen.queryByRole("button", {
      name: new RegExp(englishCopy["worklist.verb.draft_follow_up_now"], "i"),
    }),
  ).toBeNull();
});

it("offers the follow-up the server did not refuse, whatever the session says", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /deals/demo-deal/status": () =>
      jsonResponse({
        deal_id: "demo-deal",
        story: { sentences: [] },
        next: {
          action: "create_task",
          reason: "Agree the next step",
          arguments: { subject: "Agree the next step", source: "manual" },
          evidence: [],
        },
        generated_at: "2026-08-24T12:00:00Z",
        generated_by: "deterministic",
      }),
    "GET /deals/demo-deal/coverage": () =>
      jsonResponse({ stakeholders: [], risks: [] }),
  });
  const client = storyQueryClient();
  render(
    <StoryProviders client={client}>
      <DealStatusCardPanel
        deal={{ id: "demo-deal", name: "Demo deal" }}
        onOpenEmail={vi.fn()}
      />
    </StoryProviders>,
  );
  await screen.findByText("Agree the next step");
  // Asserted once the session is in, when a client-side grant check would
  // already have hidden the verb.
  await waitFor(() =>
    expect(client.getQueryData(sessionOptions.queryKey)).toBeDefined(),
  );
  expect(
    screen.getByRole("button", { name: englishCopy["deal360.createTask"] }),
  ).toBeEnabled();
});

it("keeps a refused deal step blocked even when the task offers a draft", async () => {
  const reason =
    "Your role can only read. Ask an administrator for another role.";
  const writes: string[] = [];
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /deals/demo-deal/status": () =>
      jsonResponse({
        deal_id: "demo-deal",
        story: { sentences: [] },
        next: {
          action: "open_task",
          task_subject: "Check the offer",
          follow_up_move: {
            action: "draft_reply",
            intent: "follow_up",
            activity_id: "source",
            task_id: "review",
            task_version: 1,
            basis: { source_activity_id: "source", source_version: 1 },
          },
          blocked_reason: reason,
          reason: "Agree the next step",
          arguments: { subject: "Agree the next step", source: "manual" },
          evidence: [],
        },
        generated_at: "2026-08-24T12:00:00Z",
        generated_by: "deterministic",
      }),
    "GET /deals/demo-deal/coverage": () =>
      jsonResponse({ stakeholders: [], risks: [] }),
    "POST /tasks": () => {
      writes.push("POST /tasks");
      return jsonResponse({}, 201);
    },
  });
  render(
    <StoryProviders>
      <DealStatusCardPanel
        deal={{ id: "demo-deal", name: "Demo deal" }}
        onOpenEmail={vi.fn()}
      />
    </StoryProviders>,
  );

  expect(await screen.findByText(reason)).toBeVisible();
  expect(
    screen.queryByRole("button", {
      name: englishCopy["worklist.verb.draft_follow_up_now"],
    }),
  ).toBeNull();
  expect(writes).toEqual([]);
});
