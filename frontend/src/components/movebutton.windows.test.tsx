// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The windows a next step opens: each comes up over the button, gives focus
// back to it, and tells the button what happened in it.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as mountBare,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import {
  activity202,
  installComposeClock,
  jsonResponse,
  pickWhy,
  pressSend,
  render,
  stubRoutes,
  WHY_LABEL,
} from "../testing/compose.testkit";
import {
  ACTIVITY as MAIL,
  presentation,
} from "../testing/emailpresentation.fixtures";
import { storyQueryClient } from "../testing/story-utils";
import { briefReady } from "./meetingbrief/fixtures";
import { MoveButton, type PerformableMove } from "./movebutton";
import { DEAL } from "./movebutton.testkit";
import "../testing/shellwindows.preload";

const TASK = "01a05500-0000-7000-8000-0000000000e1";
const MEETING = "01a05500-0000-7000-8000-0000000000e2";
const BUYER = "01a05500-0000-7000-8000-0000000000d1";

const task = {
  id: TASK,
  kind: "task",
  subject: "Send the revised offer",
  is_done: false,
  writable: true,
  version: 4,
  occurred_at: "2026-10-12T09:00:00Z",
  occurred_precision: "instant",
  source: "manual",
  links: [],
};

const OPEN_TASK = { action: "open_task", arguments: { activity_id: TASK } };
const CREATE_TASK = {
  action: "create_task",
  arguments: { subject: task.subject, deal_id: DEAL },
};
const FOLLOW_UP = {
  action: "draft_email",
  arguments: {
    activity_id: MEETING,
    links: [{ entity_type: "contact", entity_id: BUYER }],
  },
};
const BRIEF = {
  action: "open_meeting_brief",
  arguments: { activity_id: MEETING },
};

const citesTheMail = {
  ...briefReady,
  plan: null,
  sections: [
    {
      kind: "goal",
      sentences: [
        {
          text: "Dana sent the signed contract.",
          nature: "fact",
          evidence: [
            {
              entity_type: "activity",
              entity_id: MAIL,
              email_summary: presentation().summary,
            },
          ],
        },
      ],
    },
  ],
};

function stub() {
  return stubRoutes({
    [`GET /activities/${TASK}`]: () => jsonResponse(task),
    [`PATCH /activities/${TASK}`]: () =>
      jsonResponse({ ...task, is_done: true, version: 5 }),
    "POST /tasks": () => jsonResponse(task, 201),
    [`GET /activities/${MEETING}/meeting-brief`]: () =>
      jsonResponse(citesTheMail),
    [`GET /activities/${MAIL}/email-presentation`]: () =>
      jsonResponse(presentation()),
    [`POST /contacts/${BUYER}/draft-email`]: () =>
      jsonResponse({
        subject: "Thanks for the review",
        body: "Hello Dana,",
        to: ["dana@acme.test"],
        generated_by: "deterministic",
      }),
    "POST /emails": () => jsonResponse({ ...activity202, id: "a-sent" }, 202),
  });
}

const reader = () => userEvent.setup({ advanceTimers: vi.advanceTimersByTime });

function show(move: PerformableMove) {
  const sent = stub();
  const { queryClient } = render(<MoveButton dealId={DEAL} move={move} />);
  const cardKey = ["deal-status", DEAL];
  const readCard = () => queryClient.setQueryData(cardKey, {});
  readCard();
  return {
    sent,
    readCard,
    stale: () => queryClient.getQueryState(cardKey)?.isInvalidated,
  };
}

const press = async (user: ReturnType<typeof reader>, name: string) => {
  const button = await screen.findByRole("button", { name });
  await user.click(button);
  return button;
};

const closeButton = (dialog: HTMLElement) =>
  within(dialog).getByRole("button", { name: en["common.close"] });

beforeEach(installComposeClock);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the window a next step opens", () => {
  it("is the task's own, and closing it returns to the button", async () => {
    const user = reader();
    show(OPEN_TASK);
    const button = await press(user, en["deal360.openTask"]);

    const dialog = await screen.findByRole("dialog");
    expect(await within(dialog).findByText(task.subject)).toBeVisible();
    expect(dialog).toContainElement(document.activeElement as HTMLElement);

    await user.click(closeButton(dialog));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() => expect(button).toHaveFocus());
  });

  it("reads the deal's card again once the task it created is done there", async () => {
    const user = reader();
    const { sent, stale, readCard } = show(CREATE_TASK);
    await press(user, en["deal360.createTask"]);
    const link = await press(user, en["deal360.openTask"]);
    const dialog = await screen.findByRole("dialog");
    const done = await within(dialog).findByRole("button", {
      name: en["tasks.complete"],
    });
    // The create refreshed the card once already.
    readCard();
    expect(stale()).toBe(false);

    await user.click(done);
    await waitFor(() => expect(stale()).toBe(true));
    expect(
      sent.find((each) => each.key === `PATCH /activities/${TASK}`)?.body,
    ).toEqual({ is_done: true });

    await user.click(closeButton(dialog));
    await waitFor(() => expect(link).toHaveFocus());
  });

  it("shows a message the brief cites beside the brief, and returns to the citation", async () => {
    const user = reader();
    show(BRIEF);
    await press(user, en["deal360.openBrief"]);
    const cited = await screen.findByRole("button", {
      name: /The signed contract/,
    });
    await user.click(cited);

    const mail = await screen.findByText("Attached, as agreed.");
    const drawer = mail.closest<HTMLElement>("[role=dialog]");
    if (!drawer) throw new Error("the message opened outside a dialog");
    expect(cited).toBeInTheDocument();

    await user.click(closeButton(drawer));
    await waitFor(() =>
      expect(screen.queryByText("Attached, as agreed.")).toBeNull(),
    );
    await waitFor(() => expect(cited).toHaveFocus());
  });

  it("is the composer for a follow-up, and closing it returns to the button", async () => {
    const user = reader();
    const { stale } = show(FOLLOW_UP);
    const button = await press(user, en["worklist.verb.draft_follow_up_now"]);
    await screen.findByDisplayValue("Thanks for the review");

    await user.click(closeButton(screen.getByRole("dialog")));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() => expect(button).toHaveFocus());
    expect(stale()).toBe(false);
  });

  it("reads the deal's card again once the follow-up has gone", async () => {
    const user = reader();
    const { sent, stale } = show(FOLLOW_UP);
    await press(user, en["worklist.verb.draft_follow_up_now"]);
    await screen.findByDisplayValue("Thanks for the review");
    await pickWhy(user, WHY_LABEL.requestedFollowup);
    await pressSend(user);

    await waitFor(() => expect(stale()).toBe(true));
    expect(sent.map((each) => each.key)).toContain("POST /emails");
  });
});

describe("a next step with no shell to host its windows", () => {
  function showBare(move: PerformableMove) {
    stub();
    mountBare(
      <QueryClientProvider client={storyQueryClient()}>
        <LocaleProvider initial="en">
          <MoveButton dealId={DEAL} move={move} />
        </LocaleProvider>
      </QueryClientProvider>,
    );
  }

  it.each([
    ["open the task", OPEN_TASK],
    ["draft the follow-up", FOLLOW_UP],
  ])("draws no button to %s", (_, move) => {
    showBare(move);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("still creates the task, and offers no way into it", async () => {
    const user = reader();
    showBare(CREATE_TASK);
    await press(user, en["deal360.createTask"]);
    expect(await screen.findByRole("status")).toHaveTextContent(
      en["deal360.followUpCreated"],
    );
    expect(screen.queryByRole("button")).toBeNull();
  });
});
