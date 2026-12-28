// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import { meFixture } from "../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { EditHeldMeeting, MeetingOutcome } from "./meetingoutcome";
import { MeetingOutcomeDialog } from "./meetingoutcome.dialog";

// Canceling writes at once; saying how a meeting went opens the composer bound to it.

const MEETING_ID = "01a05500-0000-7000-8000-0000000000b1";

// The meeting as its own endpoint answers it. The body is the calendar's own
// excerpt — the shape capture/meetingmap composes — because amending that text
// without losing the attendee record is what the dialog is for.
const CAPTURED_MEETING = {
  id: MEETING_ID,
  kind: "meeting",
  subject: "Discovery call with Turbinenbau",
  body: "Organizer: greta@turbinenbau.example\nAttendees: lars@gradion.com, greta@turbinenbau.example\n\nFirst look at the retrofit line.",
  occurred_at: "2026-08-31T08:00:00Z",
  meeting_status: "booked",
  version: 3,
  source: "gcal",
  captured_by: "connector:gcal",
  created_at: "2026-08-31T08:00:00Z",
  updated_at: "2026-08-31T08:00:00Z",
};

// Every story routes the session probe: unrouted, `useMe` reads the list-shaped
// fallback as a malformed session, every grant fails closed, and the card draws
// a branch the story is not named for — with the render gate none the wiser.
function stubRoutes(meeting: unknown = CAPTURED_MEETING): void {
  installFetchStub({
    "GET /me": () =>
      jsonResponse(
        meFixture({ allow: { activity: ["read", "update", "create"] } }),
      ),
    [`GET /activities/${MEETING_ID}`]: () => jsonResponse(meeting),
    [`PATCH /activities/${MEETING_ID}`]: () =>
      jsonResponse({ ...CAPTURED_MEETING, version: 4 }),
  });
}

const meta: Meta<typeof MeetingOutcome> = {
  title: "Records/Meeting outcome",
  component: MeetingOutcome,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof MeetingOutcome>;

// Opening the composer is the same act in both stories below, so it is one
// function rather than two copies that can drift apart.
const openComposer: Story["play"] = async ({ canvasElement }) => {
  // state: the notes dialog opens after choosing It happened
  const canvas = within(canvasElement);
  await userEvent.click(
    await canvas.findByRole("button", {
      name: "It happened: Discovery call with Turbinenbau",
    }),
  );
  await within(document.body).findByRole("dialog");
};

/**
 * The card's three verbs, closed.
 *
 * None is filled: a meeting the product knows nothing about has no expected
 * answer, and leading the line with any of them would claim one.
 */
export const FourAnswers: Story = {
  render: () => {
    stubRoutes();
    return (
      <StoryProviders>
        <div>
          <MeetingOutcome
            id={MEETING_ID}
            version={3}
            title="Discovery call with Turbinenbau"
            invalidateKeys={[]}
          />
        </div>
      </StoryProviders>
    );
  },
};

/**
 * THE COMPOSER, open on the meeting, seeded from what was captured.
 *
 * The subject and the calendar's own notes are already in the boxes: the reader
 * is amending what arrived, not writing it again from nothing. A form that
 * opened blank would invite them to save an empty body over the attendee list.
 */
export const ComposerOpen: Story = {
  render: () => {
    stubRoutes();
    return (
      <StoryProviders>
        <div>
          <MeetingOutcome
            id={MEETING_ID}
            version={3}
            title="Discovery call with Turbinenbau"
            invalidateKeys={[]}
          />
        </div>
      </StoryProviders>
    );
  },
  play: openComposer,
};

export const EditHeldMeetingDetails: Story = {
  render: () => {
    const held = {
      ...CAPTURED_MEETING,
      kind: "meeting",
      meeting_status: "held",
      occurred_precision: "instant",
      writable: true,
      offers_email: false,
      is_done: false,
    } satisfies Parameters<typeof EditHeldMeeting>[0]["activity"];
    stubRoutes(held);
    return (
      <StoryProviders>
        <EditHeldMeeting activity={held} invalidateKeys={[]} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the editor opens from the held meeting’s menu action
    await userEvent.click(
      await within(canvasElement).findByRole("button", { name: "Edit" }),
    );
    await within(document.body).findByRole("dialog");
  },
};

/** "It happened": the notes above the next step, seeded from the meeting. */
export const HeldDialog: Story = {
  render: () => {
    stubRoutes();
    return (
      <StoryProviders>
        <MeetingOutcomeDialog
          id={MEETING_ID}
          title="Discovery call with Turbinenbau"
          invalidateKeys={[]}
          mode="held"
          onClose={() => undefined}
        />
      </StoryProviders>
    );
  },
  play: async () => {
    // browser: portal-focus, the notes take focus once the meeting is read
    const dialog = await within(document.body).findByRole("dialog");
    const notes = await within(dialog).findByRole("textbox", { name: "Notes" });
    await waitFor(() => expect(notes).toHaveFocus());
    // The stubbed read answers before the dialog's fade-in leaves opacity 0.
    await waitFor(() =>
      expect(
        within(dialog).getByRole("heading", {
          name: "Discovery call with Turbinenbau",
        }),
      ).toBeVisible(),
    );
    await expect(
      within(dialog).getAllByRole("button", {
        name: englishCopy["worklist.verb.meetingSaveHeld"],
      }),
    ).toHaveLength(1);
  },
};

/** "Edit notes" on a meeting already held: the notes alone. */
export const HeldNotesDialog: Story = {
  render: () => {
    stubRoutes({ ...CAPTURED_MEETING, meeting_status: "held" });
    return (
      <StoryProviders>
        <MeetingOutcomeDialog
          id={MEETING_ID}
          title="Discovery call with Turbinenbau"
          invalidateKeys={[]}
          mode="notes"
          onClose={() => undefined}
        />
      </StoryProviders>
    );
  },
};

/**
 * A MEETING THAT CARRIES NO NOTES, which is the ordinary case for one booked
 * from a bare calendar invitation: the body box stands empty and the reader
 * types the outcome into it.
 */
export const NothingCapturedYet: Story = {
  render: () => {
    stubRoutes({ ...CAPTURED_MEETING, body: null });
    return (
      <StoryProviders>
        <div>
          <MeetingOutcome
            id={MEETING_ID}
            version={3}
            title="Discovery call with Turbinenbau"
            invalidateKeys={[]}
          />
        </div>
      </StoryProviders>
    );
  },
  play: openComposer,
};

/**
 * A meeting with a live calendar invitation: the invitation owns its subject,
 * notes and date, and is canceled through itself. The card offers no cancel,
 * and the composer asks only how it went.
 */
export const CalendarManaged: Story = {
  render: () => {
    stubRoutes({
      ...CAPTURED_MEETING,
      invitation_status: "confirmed",
      calendar_managed: true,
    });
    return (
      <StoryProviders>
        <div>
          <MeetingOutcome
            id={MEETING_ID}
            version={3}
            title="Discovery call with Turbinenbau"
            invalidateKeys={[]}
          />
        </div>
      </StoryProviders>
    );
  },
  play: async (context) => {
    // state: the notes dialog opens after choosing It happened
    await openComposer?.(context);
  },
};

export const HeldNextStep: Story = {
  ...FourAnswers,
  play: async ({ canvasElement }) => {
    // state: the next-step box exists only after the dialog opens and its box is ticked
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: "It happened: Discovery call with Turbinenbau",
      }),
    );
    const dialog = await within(document.body).findByRole("dialog");
    await userEvent.click(
      within(dialog).getByRole("checkbox", {
        name: englishCopy["log.addFollowUp"],
      }),
    );
    const step = within(dialog).getByRole("textbox", { name: "Next step" });
    await userEvent.type(step, "Send revised quote");
    await waitFor(() => expect(step).toHaveValue("Send revised quote"));
  },
};

export const HeldNextStepDark: Story = {
  ...HeldNextStep,
  globals: { theme: "dark" },
};
