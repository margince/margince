// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, fn, userEvent, waitFor, within } from "storybook/test";
import { Button } from "../../design-system/atoms";
import { Panel, PanelRow } from "../../design-system/panel";
import { useT } from "../../i18n";
import { en, type MessageKey } from "../../i18n/en";
import { rowHref } from "../../lib/worklistcopy";
import { openedMenuLines } from "../../testing/overflowmenu.play";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { useBriefAnswer } from "./worklist.briefverbs";
import type { WorklistItem } from "./worklist.queries";
import { WaitingReply } from "./worklist.reply";
import { rowAnswer } from "./worklist.row.answer";
import { RowActs } from "./worklist.rowverbs";
// The line's own sheet. `.worklist-row-acts` is where its trailing alignment,
// its wrapping and its `--gapActions` interval live, so a story without it
// draws the verbs as a bare inline run on the leading edge with no gap between
// them — a picture of markup rather than of the row.
import "./worklist.row.css";

// THE LINE OF VERBS, on its own.
//
// The row's own stories draw it through `WorklistRow`. The states worth checking
// here differ only in which verbs are on the line, and in what order. A whole
// row buries that under its rank, kind, title and facts.
//
// In every frame the line stands on the trailing edge. Done and the lane's
// answer come before the row's menu, the line's last control.
//
// Framed as a `PanelRow` and nothing else, so the line gets the width a row
// gives it without the rank and kind columns standing beside it. The row's own
// arrangement is `Records/Worklist/Row`.

// THE READER'S OWN SESSION, routed rather than left to the stub's fallback.
//
// One verb on this line asks who is holding the work: the hand-off names the
// contact a reassignment moves a task AWAY from, and on the reader's own queue
// that is whoever `/me` says. Unrouted, the stub answers a list-shaped body,
// which reads as a malformed session — every capability then fails closed and
// the frame draws a branch no story here is named for. The grants are empty on
// purpose: a rep's own queue needs none of them to offer these verbs.
function withSession() {
  installFetchStub({ "GET /me": meRoute({}, { roles: ["rep"] }) });
}

const meta: Meta<typeof RowActs> = {
  title: "Records/Worklist/Row verbs",
  component: RowActs,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      withSession();
      return (
        <StoryProviders>
          <Panel>
            <PanelRow>
              <Story />
            </PanelRow>
          </Panel>
        </StoryProviders>
      );
    },
  ],
};
export default meta;

type Story = StoryObj<typeof RowActs>;

/**
 * One verb a LANE hands to the line, drawn the way the contract says it
 * arrives: a node the caller computes.
 *
 * `primary` and `equals` are `ReactNode`, because what answers a lane is the
 * lane's business — a task's completion writes, a meeting's outcome writes
 * somewhere else, and a reply opens a composer. None of that belongs to the
 * line. So the story hands it a button, which is what every lane hands it.
 *
 * The WORDS come from the catalog rather than being typed here: a story showing
 * a verb the product does not use is worse than no story, and these are the
 * same keys the lanes read.
 */
function Verb({
  message,
  answer,
}: Readonly<{ message: MessageKey; answer?: boolean }>) {
  const t = useT();
  return <Button variant={answer ? "primary" : "ghost"}>{t(message)}</Button>;
}

function taskRow(): WorklistItem {
  return {
    occurred_precision: "instant",
    id: "01a05500-0000-7000-8000-0000000000t1",
    source: "task",
    category: "tasks",
    level: 3,
    consequence: "task_slips",
    title: "Send the retrofit quote",
    because: [],
    actions: ["complete", "open"],
    version: 3,
    subject: {
      type: "contact",
      id: "01a05500-0000-7000-8000-0000000000aa",
      label: "Kirsten Vogel",
    },
  };
}

function waitingRow(): WorklistItem {
  return {
    occurred_precision: "instant",
    id: "01a05500-0000-7000-8000-0000000000a1",
    source: "customer_waiting",
    category: "customer_waiting",
    level: 1,
    consequence: "buyer_waits",
    title: "Re: pricing for the retrofit",
    because: [],
    actions: ["open", "reply"],
    dispositions: ["handled", "snooze", "not_mine", "not_sales"],
    version: 2,
    subject: {
      type: "deal",
      id: "01a05500-0000-7000-8000-0000000000bb",
      label: "Acme Expansion",
    },
    move: {
      action: "draft_reply",
      activity_id: "01a05500-0000-7000-8000-0000000000a1",
    },
  };
}

function meetingOutcomeRow(): WorklistItem {
  return {
    occurred_precision: "instant",
    id: "01a05500-0000-7000-8000-0000000000m1",
    source: "meeting_outcome",
    category: "meetings",
    level: 1,
    consequence: "data_drifts",
    title: "Quarterly review with Turbinenbau",
    occurred_at: "2026-09-02T09:00:00Z",
    because: [],
    actions: ["decide", "cancel"],
    version: 4,
  };
}

/**
 * A task: the answer, then the row's menu.
 *
 * The fill and the position say the same thing here, which is the easy case.
 * The waiting row below is the one worth checking: there only the position
 * says which verb is the answer.
 */
export const ATaskAnsweredLast: Story = {
  args: {
    item: taskRow(),
    title: taskRow().title ?? "",
    href: rowHref(taskRow()),
    owner: "",
    titled: true,
    primary: <Verb message="tasks.complete" answer />,
  },
};

/**
 * The same task's menu, opened: the pin, then the hand-off. Only a task carries
 * an assignee, so this is the one lane whose menu offers the hand-off.
 */
export const ATasksMenu: Story = {
  ...ATaskAnsweredLast,
  play: async ({ canvasElement }) => {
    // state: the menu opens only from the row's own button.
    const trigger = await within(canvasElement).findByRole("button", {
      name: en["worklist.rowMenu"].replace("{title}", taskRow().title ?? ""),
    });
    await userEvent.click(trigger);
    await waitFor(() =>
      expect(trigger).toHaveAttribute("aria-expanded", "true"),
    );
  },
};

/**
 * A waiting row's menu, opened: the snoozes, the pin and the two hand-backs,
 * each run its own group, every line led by its glyph.
 */
export const AWaitingRowsMenuInGroups: Story = {
  args: {
    item: waitingRow(),
    title: waitingRow().title ?? "",
    href: rowHref(waitingRow()),
    owner: "",
    titled: true,
    primary: <Verb message="compose.reply" answer />,
  },
  play: async ({ canvasElement }) => {
    // browser: css-visibility, a separator shows only between two runs of lines
    const trigger = await within(canvasElement).findByRole("button", {
      name: en["worklist.rowMenu"].replace("{title}", waitingRow().title ?? ""),
    });
    await expect(await openedMenuLines(trigger)).toEqual([
      en["worklist.disposition.verb.snooze"],
      en["worklist.disposition.snoozeForDays_other"].replace("{value}", "3"),
      en["worklist.disposition.snoozeForDays_other"].replace("{value}", "7"),
      en["worklist.disposition.snoozeUntil.reply"],
      "|",
      en["worklist.verb.pin"],
      "|",
      en["worklist.disposition.verb.not_mine"],
      en["worklist.disposition.verb.not_sales"],
    ]);
    const panel = document.getElementById(
      trigger.getAttribute("aria-controls") ?? "",
    );
    await expect(
      panel?.querySelectorAll(".btn:not(:has(> .action-glyph))"),
    ).toHaveLength(0);
  },
};

/** A task nobody holds that the reader may change: Take it stands before Done. */
export const AnUnheldTask: Story = {
  args: {
    ...ATaskAnsweredLast.args,
    item: { ...taskRow(), actions: ["complete", "snooze", "take"] },
  },
};

/**
 * A buyer waiting: the row with the most verbs, on one line.
 *
 * Done, the prepared move, Reply, then the menu. Everything else the row
 * offers is a line of that menu, so the line no longer wraps at this width.
 *
 * What to look for: Reply just before the menu, the menu on the trailing edge.
 */
export const AWaitingRowWithEveryVerb: Story = {
  args: {
    item: waitingRow(),
    title: waitingRow().title ?? "",
    href: rowHref(waitingRow()),
    owner: "",
    titled: true,
    primary: <Verb message="compose.reply" answer />,
  },
};

/** A message the reader sent that nobody answered: the follow-up is the answer. */
export const AFollowUpRow: Story = {
  args: {
    item: {
      ...waitingRow(),
      source: "awaiting_reply",
      category: "tasks",
      consequence: "none",
      title: "The proposal we discussed",
      because: [
        { kind: "you_wrote_last" },
        { kind: "no_reply_days", value: { kind: "days", days: 3 } },
      ],
    },
    title: "The proposal we discussed",
    href: rowHref(waitingRow()),
    owner: "",
    titled: true,
    primary: <Verb message="worklist.verb.draft_follow_up_now" answer />,
  },
};

/** A meeting with nothing sent since: the follow-up is a fresh message. */
export const AMeetingFollowUpRow: Story = {
  args: {
    item: {
      ...waitingRow(),
      source: "meeting_follow_up",
      category: "meetings",
      consequence: "none",
      title: "Discovery workshop",
      move: undefined,
      because: [
        { kind: "met_days_ago", value: { kind: "days", days: 3 } },
        { kind: "nothing_sent_since" },
      ],
    },
    title: "Discovery workshop",
    href: rowHref(waitingRow()),
    owner: "",
    titled: true,
    primary: <Verb message="worklist.verb.draft_follow_up_now" answer />,
  },
};

/** The same follow-up, owed to three attendees of a meeting filed on a deal. */
export const AMeetingFollowUpToThreeAttendees: Story = {
  args: {
    item: {
      ...waitingRow(),
      source: "meeting_follow_up",
      category: "meetings",
      consequence: "none",
      title: "Pricing review",
      move: undefined,
      contact: {
        id: "01a05500-0000-7000-8000-0000000000d1",
        label: "Ana Brandt",
      },
      recipients: [
        { id: "01a05500-0000-7000-8000-0000000000d1", label: "Ana Brandt" },
        { id: "01a05500-0000-7000-8000-0000000000d2", label: "Ben Ortiz" },
        { id: "01a05500-0000-7000-8000-0000000000d3", label: "Cleo Nguyen" },
      ],
      because: [
        { kind: "met_days_ago", value: { kind: "days", days: 3 } },
        { kind: "nothing_sent_since" },
      ],
    },
    title: "Pricing review",
    href: rowHref(waitingRow()),
    owner: "",
    titled: true,
    primary: <Verb message="worklist.verb.draft_follow_up_now" answer />,
  },
};

/** A follow-up with no attendee on file: the row opens the deal instead. */
export const AMeetingFollowUpWithNoAttendee: Story = {
  args: {
    item: {
      ...waitingRow(),
      source: "meeting_follow_up",
      category: "meetings",
      consequence: "none",
      title: "Pricing review",
      move: undefined,
      actions: ["open"],
      contact: undefined,
      because: [
        { kind: "met_days_ago", value: { kind: "days", days: 3 } },
        { kind: "nothing_sent_since" },
        { kind: "no_attendee_on_file" },
      ],
    },
    title: "Pricing review",
    href: rowHref(waitingRow()),
    owner: "",
    titled: true,
  },
};

/**
 * A LANE WHOSE VERBS ARE EQUAL has no answer, and nothing on the line is
 * filled.
 *
 * Held, notes and called off are answers of equal standing about a meeting
 * the product knows nothing about. They arrive as `equals`, not `primary`, so
 * nothing is filled and nothing claims the end of the line.
 */
export const EqualVerbsHaveNoAnswer: Story = {
  args: {
    item: meetingOutcomeRow(),
    title: meetingOutcomeRow().title ?? "",
    href: rowHref(meetingOutcomeRow()),
    owner: "",
    titled: true,
    equals: (
      <>
        <Verb message="worklist.verb.meetingHeld" />
        <Verb message="worklist.verb.meetingAddNotes" />
        <Verb message="worklist.verb.meetingCanceled" />
      </>
    ),
  },
};

/**
 * The same line in dark, where every ghost control stands on a darker panel.
 *
 * A hairline and an ink tell one verb from the next, both derived off a ground
 * that is no longer the brightest thing on screen. Only the frame can say
 * whether the answer still reads as the answer and the menu as a control.
 */
export const TheLineInDark: Story = {
  ...AWaitingRowWithEveryVerb,
  globals: { theme: "dark" },
};

/**
 * The same line at 390px, inside the row's own box.
 *
 * Done joins the menu below 720px, so the line is the move, the answer and the
 * menu. Every control rises to a 44px target, the row's rule rather than the
 * line's, which is why this frame is drawn inside the row's box. The thumb's
 * path to the judgements is the row's story: the gesture wraps the whole row.
 */
export const TheLineOnAPhone: Story = {
  ...AWaitingRowWithEveryVerb,
  globals: { viewport: { value: "phone" } },
  // `uat-phone` is what makes the capture gate drive the browser to 390px. The
  // viewport global alone moves Storybook's own frame and not the gate's, so
  // without the tag this frame was captured at the desktop width — which draws
  // the band this story exists to show folded away.
  tags: ["uat-phone"],
  decorators: [
    (Story) => (
      <div className="worklist-row">
        <Story />
      </div>
    ),
  ],
};

/**
 * A waiting message whose row names itself with the message. Its title links
 * nothing, so the way to the deal stays a line of the menu.
 */
export const ReplyToANamedDealConversation: Story = {
  args: {
    onOpenEmail: fn(),
    item: {
      ...waitingRow(),
      subject: {
        type: "deal",
        id: "01a00000-0000-7000-8000-000000000001",
        label: "Northstar renewal",
      },
      move: {
        action: "draft_reply",
        activity_id: "01a00000-0000-7000-8000-000000000002",
      },
    },
    title: waitingRow().title ?? "",
    href: "#/deals/01a00000-0000-7000-8000-000000000001",
    owner: "",
  },
};

/**
 * The same verbs on the Brief's card in hand, in the queue's own order.
 *
 * The card names and links the record, so the way to it is withheld from the
 * menu. The card takes no pin, because its order is the queue's.
 */
export const TheLineOnTheCardInHand: Story = {
  args: {
    item: waitingRow(),
    title: waitingRow().title ?? "",
    href: rowHref(waitingRow()),
    owner: "",
    framed: true,
    allowPin: false,
    primary: <Verb message="compose.reply" answer />,
  },
};

/**
 * The answer a rule prepared, which is the reply itself and not a button
 * beside it.
 *
 * A waiting message whose move is `draft_reply` gets one marked control on the
 * line: the composer's own reply. It wears the agent's face, because a machine
 * ranked it and wrote the steer. The frames above show the bare Reply instead.
 *
 * What to look for: one marked control and not two, just before the menu.
 */
export const ThePreparedReplyIsTheAnswer: Story = {
  render: () => {
    const item = waitingRow();
    return (
      <RowActs
        item={item}
        title={item.title ?? ""}
        href={rowHref(item)}
        owner=""
        titled
        primary={
          <WaitingReply
            item={item}
            to={{ type: "deal", id: "01a05500-0000-7000-8000-0000000000bb" }}
          />
        }
      />
    );
  },
};

function bounceRow(actions: WorklistItem["actions"]): WorklistItem {
  return {
    occurred_precision: "instant",
    id: "01a05500-0000-7000-8000-0000000000b2",
    source: "bounce",
    category: "customer_waiting",
    level: 3,
    consequence: "buyer_waits",
    title: "Retrofit quote",
    because: [],
    actions,
  };
}

// The line with the row's own answer. The story shows what the server's verbs
// make of a bounce, not a button handed in by hand.
function BounceLine({ item }: Readonly<{ item: WorklistItem }>) {
  const brief = useBriefAnswer(item);
  return (
    <RowActs
      item={item}
      title="Retrofit quote"
      href={undefined}
      owner=""
      primary={rowAnswer(item, brief).primary}
    />
  );
}

/** A bounce that may be sent once more: Send again opens the address field. */
export const ABounceThatMayBeSentAgain: Story = {
  render: () => <BounceLine item={bounceRow(["open", "send_again"])} />,
  play: async ({ canvasElement }) => {
    // state: the address field opens only from the Send again button.
    await userEvent.click(
      await within(canvasElement).findByRole("button", { name: "Send again" }),
    );
    const address = await within(document.body).findByRole("textbox", {
      name: en["worklist.verb.sendAgainAddress"],
    });
    await waitFor(() => expect(address).toBeVisible());
  },
};

/** A bounce already sent again, or a repeat that bounced, keeps no button. */
export const ABounceAlreadySentAgain: Story = {
  render: () => <BounceLine item={bounceRow(["open"])} />,
};
