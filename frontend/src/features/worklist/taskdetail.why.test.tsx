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
import { afterEach, expect, test } from "vitest";
import { en } from "../../i18n/en";
import { OpenSourceProvider } from "../../lib/opensource";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { TaskDetailModal } from "./taskdetailmodal";
import type { WorklistItem } from "./worklist.queries";

afterEach(cleanup);

// A bubble keeps its last two words together with a no-break space.
const plain = (element: HTMLElement) =>
  element.textContent?.replace(/\s+/g, " ") ?? "";

// A task opened from the list says what made it and why it is on the list.
//
// A reminder an automation wrote has a title, a record and a date, and no body.
// A drawer showing only those three cannot say what the reminder wants. Nor
// can it say why the reminder outranks the rest of the day.

const QUIET_REMINDER = {
  id: "task-1",
  kind: "task",
  writable: true,
  subject: "Check in: no activity since 2026-06-30",
  body: null,
  due_at: "2026-09-10T21:59:59Z",
  occurred_at: "2026-09-06T13:42:00Z",
  is_done: false,
  source_system: "no_activity_reminder",
  captured_by: "system:automation",
};

const ROW: WorklistItem = {
  id: "task-1",
  source: "task",
  category: "tasks",
  level: 2,
  consequence: "task_slips",
  occurred_precision: "instant",
  because: [{ kind: "due_today" }, { kind: "unassigned" }],
  actions: ["complete", "snooze"],
};

// What the server wrote about this task, each part citing the reminder itself.
const EXPLANATION = {
  task_id: "task-1",
  generated_at: "2026-09-06T14:00:00Z",
  generated_by: "model",
  sentences: [
    {
      text: "Nothing has been logged on Acme since 30 June, when Anna asked for the renewal terms.",
      nature: "fact",
      evidence: [{ entity_type: "activity", entity_id: "task-1" }],
    },
    {
      text: "Acme renews in October, and the terms are still unsent.",
      nature: "assessment",
      evidence: [{ entity_type: "activity", entity_id: "task-1" }],
    },
    {
      text: "Send Anna the renewal terms and ask who signs on her side.",
      nature: "recommendation",
      evidence: [{ entity_type: "activity", entity_id: "task-1" }],
    },
  ],
};

function openTask(
  task: Record<string, unknown>,
  item?: WorklistItem,
  openSource: (id: string) => void = () => {},
  explanation: Record<string, unknown> = EXPLANATION,
) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "update"] }, { seat: "full" }),
    "GET /activities/task-1": () => jsonResponse(task),
    "GET /activities/task-1/task-explanation": () => jsonResponse(explanation),
  });
  return render(
    <StoryProviders>
      <OpenSourceProvider openSource={openSource}>
        <TaskDetailModal
          activityId="task-1"
          item={item}
          readOnly={false}
          onClose={() => {}}
          update={
            {
              mutate: () => {},
              isPending: false,
            } as unknown as Parameters<typeof TaskDetailModal>[0]["update"]
          }
        />
      </OpenSourceProvider>
    </StoryProviders>,
  );
}

test("a reminder an automation wrote says which one and what it asks", async () => {
  openTask(QUIET_REMINDER, ROW);

  expect(
    await screen.findByText(en["tasks.origin.no_activity_reminder"]),
  ).toBeTruthy();
  expect(screen.getByText(en["home.pane.why"])).toBeTruthy();
  expect(
    screen.getByText(`due today, ${en["worklist.because.unassigned"]}`),
  ).toBeTruthy();
});

test("the details leave out how the row ranks against the queue", async () => {
  openTask(QUIET_REMINDER, {
    ...ROW,
    because: [{ kind: "due_today" }, { kind: "material" }, { kind: "routine" }],
  });

  const now = await screen.findByText(en["worklist.why.now"]);
  expect(now.closest("section")?.querySelector("p")?.textContent).toBe(
    "due today",
  );
});

test("an automation with no family of its own still says it was one", async () => {
  openTask({ ...QUIET_REMINDER, source_system: null });

  expect(await screen.findByText(en["tasks.origin.system"])).toBeTruthy();
});

test("a task a colleague typed claims no automation", async () => {
  openTask({
    ...QUIET_REMINDER,
    subject: "Send the renewal paperwork",
    source_system: null,
    captured_by: "human:u-1",
  });

  // The positive control: the task has drawn before anything is ruled out.
  await screen.findByText("Send the renewal paperwork");
  expect(screen.queryByText(en["tasks.origin.system"])).toBeNull();
  expect(
    screen.queryByText(en["tasks.origin.no_activity_reminder"]),
  ).toBeNull();
});

test("a task's details say what happened, what it costs and what to do, from its own records", async () => {
  openTask(QUIET_REMINDER, ROW);

  const words = EXPLANATION.sentences.map(({ text }) => text);
  const drawer = screen.getByRole("dialog");
  // The fact and the next step lead; what it costs waits in the fold.
  await waitFor(() =>
    expect(plain(drawer)).toContain(`${words[0]} ${words[2]}`),
  );
  expect(plain(drawer)).toContain(words[1]);
});

test("a task's details never fall back to a sentence any task would get", async () => {
  openTask(QUIET_REMINDER, ROW, () => {}, {
    ...EXPLANATION,
    generated_by: "deterministic",
    sentences: EXPLANATION.sentences.slice(0, 1),
  });

  const line = await screen.findByText(EXPLANATION.sentences[0]?.text ?? "");
  expect(line.closest("[data-voice]")).not.toBeNull();
  expect(screen.queryByText(/stays undone|mark it done/)).toBeNull();
});

test("an overdue task says so once, over its words", async () => {
  openTask(QUIET_REMINDER, {
    ...ROW,
    due_at: "2026-09-10T21:59:59Z",
    overdue: true,
    because: [{ kind: "overdue" }, { kind: "unassigned" }],
  });

  expect(
    await screen.findByText(en["worklist.because.unassigned"]),
  ).toBeTruthy();
  const due = document.querySelector(".work-detail-due");
  expect(due?.textContent).toMatch(/due/);
  expect(due?.hasAttribute("data-late")).toBe(true);
  expect(screen.queryByText(/overdue/)).toBeNull();
});

test("a task opened from a record page has no list to explain it", async () => {
  openTask(QUIET_REMINDER);

  await screen.findByText(en["tasks.origin.no_activity_reminder"]);
  expect(screen.queryByText(en["home.pane.why"])).toBeNull();
});

test("a row with no reasons still says what to do", async () => {
  openTask(QUIET_REMINDER, { ...ROW, because: [], consequence: "none" });

  await waitFor(() =>
    expect(plain(screen.getByRole("dialog"))).toContain(
      EXPLANATION.sentences[2]?.text,
    ),
  );
  expect(screen.queryByText(en["worklist.why.now"])).toBeNull();
});

const REQUEST_REMINDER = {
  ...QUIET_REMINDER,
  subject: "Please send the offer",
  source_system: "email_request",
};

test("a reminder Margince cannot check says so and opens our last reply", async () => {
  const opened: string[] = [];
  openTask(
    REQUEST_REMINDER,
    {
      ...ROW,
      request_check: {
        state: "text_not_checked",
        our_last_reply: {
          activity_id: "reply-1",
          occurred_at: "2026-09-05T10:00:00Z",
          occurred_precision: "day",
        },
      },
    },
    (id) => opened.push(id),
  );

  expect(await screen.findByText(en["worklist.ask.task_partial"])).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /^Latest reply sent: / }));
  expect(opened).toEqual(["reply-1"]);
});

test("a reminder Margince cannot check names no reply the reader cannot open", async () => {
  openTask(REQUEST_REMINDER, {
    ...ROW,
    request_check: { state: "text_not_checked" },
  });

  expect(await screen.findByText(en["worklist.ask.task_partial"])).toBeTruthy();
  expect(screen.queryByText(/^Latest reply sent: /)).toBeNull();
});

test("a reminder Margince cannot check keeps its ask outside a heading no recommendation fills", async () => {
  openTask(
    REQUEST_REMINDER,
    {
      ...ROW,
      request_check: { state: "text_not_checked" },
    },
    () => {},
    { ...EXPLANATION, sentences: EXPLANATION.sentences.slice(0, 1) },
  );

  expect(await screen.findByText(en["worklist.ask.task_partial"])).toBeTruthy();
});

test("a partial source has one warning and a named deal link", async () => {
  openTask(
    REQUEST_REMINDER,
    { ...ROW, request_check: { state: "text_not_checked" } },
    () => {},
    {
      ...EXPLANATION,
      sentences: [
        {
          text: "The customer asked for terms.",
          nature: "fact",
          evidence: [
            { entity_type: "deal", entity_id: "deal-1", name: "Acme renewal" },
          ],
        },
      ],
    },
  );
  await screen.findByText(en["worklist.ask.task_partial"]);
  expect(screen.queryByText(en["worklist.ask.task_unchecked"])).toBeNull();
  const chip = screen.getByText(/Acme renewal/);
  expect(chip.closest("button,a")).toBeTruthy();
});
