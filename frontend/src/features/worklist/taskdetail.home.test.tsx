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
import { TaskDetailPane } from "./taskdetailmodal";
import type { WorklistItem } from "./worklist.queries";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

// Home's drawer shows a queue task as the queue names it. The kind and the
// deadline sit over the step, then the story Margince wrote and one filled
// verb. The reasons and sources stay folded until asked for.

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

test("the head reads as the queue row, with the story under it", async () => {
  openHome({
    title: "Check the plan acceptance",
    when: { text: "Due Friday", urgent: true },
  });

  const title = await screen.findByRole("heading", {
    level: 2,
    name: wholeEnd("Check the plan acceptance"),
  });
  expect(title.querySelector("[data-voice]")).not.toBeNull();
  expect(await screen.findByText(en["task.type.review"])).toBeTruthy();
  expect(screen.getByText("Due Friday").hasAttribute("data-urgent")).toBe(true);
  expect(
    await screen.findByText(
      "A revised plan went out on Friday. Check for a reply before you ask again.",
    ),
  ).toBeTruthy();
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
  const line = document.querySelector(".task-home-line");
  expect(line?.children).toHaveLength(1);
  expect(document.querySelector(".task-detail-head .badge")).toBeNull();
});

test("two linked records show, and the rest wait behind more", async () => {
  openHome({});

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

  const why = await screen.findByText(en["worklist.why.title"]);
  expect(why.closest("details")?.hasAttribute("open")).toBe(false);
  // The source shows in the Sources fold and beside the sentence it backs.
  expect(await screen.findAllByText("Revised plan sent")).toHaveLength(2);
  expect(screen.getAllByText("Promise to send the plan")).toHaveLength(2);
  // The story's two sentences stand above; the fold keeps the other two.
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
  const when = document.querySelector(".task-home-when");
  expect(when?.textContent).not.toContain("Due Friday");
  expect(when?.hasAttribute("data-urgent")).toBe(true);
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
    document.querySelector(".task-home-when")?.hasAttribute("data-urgent"),
  ).toBe(true);
});
