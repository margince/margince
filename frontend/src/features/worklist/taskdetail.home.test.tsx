/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { wholeEnd } from "../../design-system/voiceend";
import { en } from "../../i18n/en";
import { recordNamesRoutes } from "../../testing/recordnames.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { TaskDetailModal, TaskDetailPane } from "./taskdetailmodal";
import type { WorklistItem } from "./worklist.queries";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

// Home's drawer heads a queue task with its record. The deadline sits over the
// task's words, then the verbs and the facts. The rest is one fold.

const TASK = {
  id: "task-1",
  kind: "task",
  writable: true,
  subject: "Check whether the revised plan was accepted",
  task_type: "review",
  due_at: null,
  occurred_at: "2026-09-06T13:42:00Z",
  is_done: false,
  captured_by: "agent:mail-reader",
  links: [
    {
      activity_id: "task-1",
      entity_type: "contact",
      entity_id: "c-1",
      id: "l-1",
    },
    {
      activity_id: "task-1",
      entity_type: "company",
      entity_id: "o-1",
      id: "l-2",
    },
    { activity_id: "task-1", entity_type: "deal", entity_id: "d-1", id: "l-3" },
  ],
};

const ROW: WorklistItem = {
  id: "task-1",
  source: "task",
  category: "tasks",
  level: 2,
  consequence: "task_slips",
  occurred_precision: "instant",
  because: [],
  actions: ["complete", "snooze"],
};

const sentence = (nature: string, text: string, id: string, name: string) => ({
  nature,
  text,
  evidence: [{ entity_type: "activity", entity_id: id, name }],
});

const EXPLANATION = {
  task_id: "task-1",
  generated_at: "2026-09-06T14:00:00Z",
  generated_by: "model",
  sentences: [
    sentence(
      "fact",
      "A revised plan went out on Friday.",
      "a-2",
      "Revised plan sent",
    ),
    sentence(
      "fact",
      "The plan was promised for Monday.",
      "a-1",
      "Promise to send the plan",
    ),
    sentence(
      "assessment",
      "Acceptance is not confirmed yet.",
      "a-2",
      "Revised plan sent",
    ),
    sentence(
      "recommendation",
      "Check for a reply before you ask again.",
      "a-2",
      "Revised plan sent",
    ),
  ],
};

function openHome(
  home: Parameters<typeof TaskDetailPane>[0]["home"],
  task: object = TASK,
  explanation: object = EXPLANATION,
) {
  installFetchStub({
    ...recordNamesRoutes({
      contact: { "c-1": "Ana Weber" },
      company: { "o-1": "Weber Systems" },
      deal: { "d-1": "Rollout" },
    }),
    "GET /me": meRoute(
      {
        activity: ["read", "update"],
        contact: ["read"],
        company: ["read"],
        deal: ["read"],
      },
      { seat: "full" },
    ),
    "GET /activities/task-1": () => jsonResponse(task),
    "GET /activities/task-1/task-explanation": () => jsonResponse(explanation),
  });
  const Band = ({ children }: Readonly<{ children: ReactNode }>) => (
    <div>{children}</div>
  );
  return render(
    <StoryProviders>
      <TaskDetailPane
        activityId="task-1"
        item={ROW}
        readOnly={false}
        home={home}
        Head={Band}
        Body={Band}
        update={
          {
            mutate: () => {},
            isPending: false,
          } as unknown as Parameters<typeof TaskDetailPane>[0]["update"]
        }
      />
    </StoryProviders>,
  );
}

const onFace = () =>
  [...document.querySelectorAll("[data-voice]")].filter(
    (bubble) => !bubble.closest("details"),
  );

const STORY =
  "A revised plan went out on Friday. Check for a reply before you ask again.";

test("a task about a record is headed by it, with the task's words as the one bubble", async () => {
  openHome({
    title: "Check the plan acceptance",
    when: { text: "Due Friday", urgent: true },
  });

  expect(await screen.findByRole("link", { name: "Rollout" })).toBe(
    screen.getByRole("heading", { level: 2 }).firstElementChild,
  );
  expect(
    await screen.findByRole("link", { name: "Weber Systems" }),
  ).toBeTruthy();
  expect(screen.getByText("Due Friday").hasAttribute("data-late")).toBe(true);
  // The story is read, and waits in the fold.
  expect((await screen.findByText(STORY)).closest("details")).not.toBeNull();
  expect(onFace()).toHaveLength(1);
  expect(onFace()[0]?.textContent).toContain(
    wholeEnd("Check the plan acceptance"),
  );
});

test("a task about no record is headed by its own plain words, with the story as the one bubble", async () => {
  openHome({ title: "Check the plan acceptance" }, { ...TASK, links: [] });

  const title = await screen.findByRole("heading", {
    level: 2,
    name: "Check the plan acceptance",
  });
  expect(title.querySelector("[data-voice]")).toBeNull();
  await screen.findByText(STORY);
  expect(screen.getAllByText(STORY)).toHaveLength(1);
  expect(onFace()).toHaveLength(1);
  expect(onFace()[0]?.textContent).toContain("A revised plan went out");
});

test.each(["model", "deterministic"] as const)(
  "the story of a %s explanation is in the voice",
  async (writer) => {
    openHome({}, TASK, { ...EXPLANATION, generated_by: writer });
    const story = await screen.findByText(
      "A revised plan went out on Friday. Check for a reply before you ask again.",
    );
    expect(story.closest("[data-voice]")).not.toBeNull();
  },
);

test.each(["model", "deterministic"] as const)(
  "only a model's words arrive under the violet band, not a %s text's",
  async (writer) => {
    const words = `The buyer asked for terms, ${writer}.`;
    openHome({}, TASK, {
      ...EXPLANATION,
      generated_by: writer,
      sentences: [sentence("fact", words, "a-2", "Terms")],
    });
    const story = await screen.findByText(words);
    expect(story.closest("[data-ai-reveal]") !== null).toBe(writer === "model");
  },
);

test("an undated task shows no deadline, and an agent's task no badge in the head", async () => {
  openHome({ title: "Check the plan acceptance" });

  await screen.findByText(en["task.type.review"]);
  const line = document.querySelector(".work-detail-due");
  expect(line).toBeNull();
  expect(document.querySelectorAll(".badge")).toHaveLength(
    document.querySelectorAll("details .badge, [data-voice] .badge").length,
  );
});

test("two further records show, and the rest wait behind more", async () => {
  const link = (entity_type: string, entity_id: string) => ({
    activity_id: "task-1",
    entity_type,
    entity_id,
    id: `l-${entity_id}`,
  });
  openHome(
    {},
    {
      ...TASK,
      links: [
        link("contact", "c-3"),
        link("contact", "c-1"),
        link("contact", "c-2"),
        link("deal", "d-1"),
      ],
    },
  );

  const more = await screen.findByRole("button", {
    name: en["tasks.moreLinks_one"].replace("{count}", "1"),
  });
  const chips = () => document.querySelectorAll(".task-home-links .chip");
  await waitFor(() => expect(chips()).toHaveLength(2));
  fireEvent.click(more);
  await waitFor(() => expect(chips()).toHaveLength(3));
});

test("the reasons and sources are folded, and each sentence is said once", async () => {
  openHome({});

  const why = await screen.findByText(en["home.pane.why"]);
  expect(why.closest("details")?.hasAttribute("open")).toBe(false);
  // The source shows under Sources and beside the sentence it backs.
  expect(await screen.findAllByText("Revised plan sent")).toHaveLength(2);
  expect(screen.getAllByText("Promise to send the plan")).toHaveLength(2);
  // The story's two sentences lead the fold; the other two follow it.
  expect(screen.getByText("The plan was promised for Monday.")).toBeTruthy();
  expect(screen.getByText("Acceptance is not confirmed yet.")).toBeTruthy();
  expect(
    screen.queryAllByText("A revised plan went out on Friday."),
  ).toHaveLength(0);
});

test("drops the queue's deadline words once the task's own deadline moved", async () => {
  openHome({
    title: "Check the plan acceptance",
    when: { text: "Due Friday", urgent: true, at: "2026-09-11T23:59:59Z" },
  });

  await screen.findByRole("heading", { level: 2 });
  // The type label draws only once the task itself has loaded.
  await screen.findByText(en["task.type.review"]);
  expect(screen.queryByText("Due Friday")).toBeNull();
});

// Friday 9 January 2026 in Berlin, the company zone these tests run in.
const QUEUED_FRIDAY = {
  text: "Due Friday",
  urgent: false,
  at: "2026-01-09T22:59:59Z",
};

test("marks a deadline moved into the past as late from the task's own date", async () => {
  vi.setSystemTime(new Date("2026-01-06T05:00:00Z"));
  openHome(
    {
      title: "Check the plan acceptance",
      when: QUEUED_FRIDAY,
    },
    { ...TASK, due_at: "2026-01-05T09:00:00Z" },
  );

  await screen.findByText(en["task.type.review"]);
  const when = document.querySelector(".work-detail-due");
  expect(when?.textContent).not.toContain("Due Friday");
  expect(when?.hasAttribute("data-late")).toBe(true);
});

test("marks a dated deadline late by the day it names, not by its stored instant", async () => {
  // Monday's end in Honolulu, where it was set, is still ahead; in Berlin it has passed.
  vi.setSystemTime(new Date("2026-01-06T05:00:00Z"));
  openHome(
    { when: QUEUED_FRIDAY },
    {
      ...TASK,
      due_at: "2026-01-06T09:59:59Z",
      due_has_time: false,
      due_intent: {
        wall_clock: "2026-01-05T23:59:59",
        timezone: "Pacific/Honolulu",
      },
    },
  );

  await screen.findByText(en["task.type.review"]);
  expect(
    document.querySelector(".work-detail-due")?.hasAttribute("data-late"),
  ).toBe(true);
});

test("a question about who may read a conversation offers its answers, and no Done", async () => {
  installFetchStub({
    "GET /me": meRoute({
      activity: ["read", "update"],
      deal: ["read", "update"],
    }),
    "GET /activities/mail-1": () =>
      jsonResponse({ id: "mail-1", kind: "email", thread_key: "thread-a" }),
    "GET /activities/mail-1/email-presentation": () => jsonResponse({}, 404),
    "GET /activities/task-1/task-explanation": () => jsonResponse(EXPLANATION),
    "GET /deals/d-1": () =>
      jsonResponse({ id: "d-1", owner_id: "u-2", writable: true }),
    "GET /activities/task-1": () =>
      jsonResponse({
        ...TASK,
        source_system: "holder_review",
        source_activity_id: "mail-1",
        held_conversation_answers: ["share", "keep_private", "not_about_deal"],
      }),
  });
  render(
    <StoryProviders>
      <TaskDetailModal
        activityId="task-1"
        item={ROW}
        readOnly={false}
        onClose={() => {}}
        update={
          {
            mutate: () => {},
            isPending: false,
          } as unknown as Parameters<typeof TaskDetailModal>[0]["update"]
        }
      />
    </StoryProviders>,
  );
  const answer = await screen.findByRole("button", {
    name: en["task.held.keepPrivate"],
  });
  await screen.findByText(STORY);
  expect(answer.isConnected).toBe(true);
  expect(
    screen.queryByRole("button", { name: en["tasks.complete"] }),
  ).toBeNull();
});
