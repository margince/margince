// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Mail } from "lucide-react";
import { expect, userEvent, within } from "storybook/test";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { ScreenAddress } from "../lib/screenaddress";
import { expectFocusStepHoldsItsText } from "../testing/focusstepchecks";
import { UNBROKEN_SUBJECT } from "../testing/unbrokentext";
import { Button } from "./atoms";
import {
  FocusCard,
  type FocusSignal,
  type FocusStatus,
  type FocusStep,
} from "./focuscard";
import { SourceLink } from "./sourcelink";
import { StandingCitations } from "./standingcitations";
import { StandingDims } from "./standingdims";
import { StandingTimeline } from "./standingtimeline";

const meta: Meta<typeof FocusCard> = {
  title: "Components/Layout and structure/Focus card",
  component: FocusCard,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <div style={{ maxWidth: "48rem" }}>
          <Story />
        </div>
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof FocusCard>;

const noop = () => undefined;
const PHONE = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

const meetingStep: FocusStep = {
  key: "move",
  kind: "urgent",
  title: "Book a meeting with Annabelle Malherbe, the champion",
  writtenBy: "deterministic",
  why: "The last recorded exchange was 19 days ago and no meeting is recorded.",
  says: "suggestion",
  action: (
    <Button variant="primary" onClick={noop}>
      Create follow-up
    </Button>
  ),
  snooze: { onSnooze: noop },
};

const signals: FocusSignal[] = [
  {
    key: "value",
    label: "Value",
    value: "€185k · 75%",
    detail: "in 16 days · 23 Dec",
  },
  {
    key: "stage",
    label: "Stage",
    value: "Negotiation",
    detail: "5 days in this stage",
  },
  { key: "meeting", label: "Next meeting", value: "None booked", absent: true },
  {
    key: "committee",
    label: "Engaged",
    value: "1 of 4",
    detail: "Annabelle Malherbe",
    tone: "danger",
  },
];

const measures = (
  <StandingDims
    dims={[
      {
        key: "momentum",
        label: "Momentum",
        value: "Active",
        sub: "last activity 2 Dec",
        tone: "success",
      },
      { key: "risk", label: "Risk", value: "2 signals", tone: "warning" },
      { key: "coverage", label: "Coverage", value: "4 named", tone: "warning" },
    ]}
  />
);

const timeline = (
  <StandingTimeline
    label="Fleet retrofit over time"
    asOf="2026-12-08T09:00:00Z"
    record={UTC_ZONE}
    events={[
      {
        key: "k",
        at: "2026-10-02",
        precision: "day",
        title: "Kickoff call",
        kind: "done",
      },
      {
        key: "c",
        at: "2026-12-23",
        precision: "day",
        title: "Close",
        kind: "end",
      },
    ]}
    marks={[
      {
        key: "m1",
        at: "2026-11-16T09:00:00Z",
        precision: "instant",
        kind: "email",
        side: "theirs",
        what: "Email",
        title: "Re: rollout plan",
        when: "16 Nov",
      },
      {
        key: "m2",
        at: "2026-12-01T09:00:00Z",
        precision: "instant",
        kind: "email",
        side: "ours",
        what: "Email",
        title: "Follow-up",
        when: "1 Dec",
      },
    ]}
  />
);

/** A deal with everything on hand: the status with its driver, the step with
 *  its verbs, the evidence, four signals with the driving one lit, the
 *  Breakdown of its measures and the timeline across its foot. */
export const Rich: Story = {
  args: {
    status: {
      word: "Slipping",
      tone: "warning",
      writtenBy: "deterministic",
      driver: "No meeting in 19 days · no engaged champion",
    },
    steps: [meetingStep],
    more: { count: 2, onOpen: noop },
    evidence: {
      head: "Email · 16 Nov",
      quote: "Detailabstimmung Rollout-Plan",
      onOpen: noop,
      openLabel: "Open message",
    },
    signals,
    driving: "meeting",
    measures,
    timeline,
  },
};
export const RichPhone: Story = { ...Rich, ...PHONE };

/** A record's first read: the light grows from the centre of the edge, the
 *  contents arrive in reading order and the timeline builds, Today last. It
 *  plays once per record per page load, so a second visit shows it still. */
export const Reveal: Story = {
  ...Rich,
  decorators: [
    (Story) => (
      <ScreenAddress.Provider value="#/deals/focus-card-reveal">
        <Story />
      </ScreenAddress.Provider>
    ),
  ],
};
export const RichDark: Story = { ...Rich, globals: { theme: "dark" } };

/** The Breakdown opens the measures in a panel off the status line; the
 *  timeline stays on the card either way. */
export const BreakdownOpen: Story = {
  args: Rich.args,
  play: async ({ canvasElement }) => {
    // state: the Breakdown open, which no prop opens
    const canvas = within(canvasElement);
    const toggle = canvas.getByRole("button", { name: /Breakdown/ });
    await userEvent.click(toggle);
    await expect(toggle).toHaveAttribute("aria-expanded", "true");
    const panel = within(canvasElement.ownerDocument.body);
    await expect(await panel.findByText("Momentum")).toBeVisible();
  },
};

/** A record with little on it: no evidence, no signals with nothing to say,
 *  and the card shrinks to the status and the step. */
export const Sparse: Story = {
  args: {
    status: {
      word: "No activity yet",
      tone: "neutral",
      writtenBy: "deterministic",
      driver: "Nothing has been filed on this deal yet.",
    },
    add: <Button onClick={noop}>Add task</Button>,
    signals: [{ key: "stage", label: "Stage", value: "Proposal" }],
  },
};
export const SparsePhone: Story = { ...Sparse, ...PHONE };

/** No step set: one sentence and the verb that adds one. */
export const NoNextStep: Story = {
  args: {
    status: {
      word: "On track",
      tone: "success",
      writtenBy: "deterministic",
      driver: "Last activity 2 Dec",
    },
    add: <Button onClick={noop}>Add task</Button>,
    signals,
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the empty step keeps its sentence clear of its verb
    await expectFocusStepHoldsItsText(canvasElement, "No next step set");
  },
};

/** A reader who may not act: a statement where the verbs were, and no Add. */
export const ReadOnly: Story = {
  args: {
    ...Rich.args,
    statement:
      "You can view this deal but not change it or add to it. Ask its owner to share it with you.",
  },
};
export const ReadOnlyPhone: Story = { ...ReadOnly, ...PHONE };

/** A reader who may not change the record: the verb is locked, and the
 *  set-aside says on hover and focus that it hides the step for them alone. */
export const SetAsideForMe: Story = {
  args: {
    status: {
      word: "Cooling",
      tone: "warning",
      writtenBy: "deterministic",
      driver: "No reply in 40 days",
    },
    steps: [
      {
        key: "quiet",
        kind: "task",
        title: "Dana has gone quiet",
        writtenBy: "deterministic",
        why: "Your last message went out 40 days ago.",
        says: "fact",
        action: (
          <Button
            variant="aiQuiet"
            reason="Only Lena Fischer can act on Dana. Ask Lena for edit access."
          >
            Draft email
          </Button>
        ),
        snooze: {
          onSnooze: noop,
          label: "Hide for me",
          hint: "Only hidden for you",
        },
      },
    ],
  },
};
export const SetAsideForMeDark: Story = {
  ...SetAsideForMe,
  globals: { theme: "dark" },
};

/** A closed record heads with its outcome and has no step slot. */
export const Closed: Story = {
  args: {
    status: {
      word: "Won",
      tone: "success",
      writtenBy: "deterministic",
      driver: "Closed 12 Aug",
    },
    empty: null,
    evidence: {
      head: "Note on the close",
      quote: "Signed after the pilot; procurement asked for a two-year term.",
    },
    signals: [
      { key: "value", label: "Value", value: "€48k" },
      { key: "closed", label: "Closed on", value: "12 Aug" },
      { key: "cycle", label: "Time to close", value: "71 days" },
      { key: "project", label: "Project", value: "Fleet retrofit delivery" },
    ],
    timeline,
  },
};

/** What just came in loses the slot to a due move and waits behind "+1 more",
 *  with its own verbs. */
/** A lost deal: its word stays quiet, while the card's light is danger. */
export const LostLightsDanger: Story = {
  args: {
    ...Closed.args,
    status: {
      word: "Lost",
      tone: "neutral",
      writtenBy: "deterministic",
      driver: "Closed 2 Dec",
    },
    light: "danger",
  },
};

export const NoticesRanked: Story = {
  args: {
    status: {
      word: "Your move",
      tone: "warning",
      writtenBy: "deterministic",
      driver: "Waiting 3 days",
    },
    steps: [
      {
        key: "inbound",
        kind: "inbound",
        title: "Re: retrofit timeline",
        writtenBy: "typed",
        late: { label: "New email", tone: "success" },
        detail: "Could you send the revised plan before Friday?",
        action: <Button onClick={noop}>Create task</Button>,
      },
      meetingStep,
    ],
    signals,
  },
};

/** A task past its day: the badge names the day it fell due, as the
 *  timeline's own label does, so no line under the title says it again. The
 *  first touch not made yet drives the status: an absence, in the figures'
 *  face and the state's ink. */
export const OverdueOnItsDay: Story = {
  args: {
    status: {
      word: "No first touch",
      tone: "warning",
      writtenBy: "deterministic",
      driver: "Added 7 days ago",
    },
    steps: [
      {
        key: "task",
        kind: "urgent",
        title: "Follow up with the new lead",
        writtenBy: "typed",
        late: { label: "Overdue", tone: "danger", on: "3 Dec" },
        action: <Button onClick={noop}>Log call</Button>,
      },
    ],
    signals: [
      { key: "touch", label: "First touch", value: "None yet", absent: true },
      {
        key: "score",
        label: "Score",
        value: "15",
        detail: "Decision-maker title",
      },
      {
        key: "meeting",
        label: "Next meeting",
        value: "None booked",
        absent: true,
      },
    ],
    driving: "touch",
  },
  play: async ({ canvasElement }) => {
    // browser: resolved-value, every signal figure resolves to one size
    const badge = canvasElement.querySelector(".focus-card-move .badge");
    await expect(badge).toHaveTextContent("Overdue 3 Dec");
    await expect(canvasElement.querySelector(".focus-card-sub")).toBeNull();
    const sizes = [
      ...canvasElement.querySelectorAll(".focus-card-signal .stat-card-value"),
    ].map((value) => getComputedStyle(value).fontSize);
    await expect(new Set(sizes).size).toBe(1);
  },
};

const writtenStatus: FocusStatus = {
  word: "Slipping",
  tone: "warning",
  driver: "They wait for the revised rollout plan.",
  writtenBy: "model",
};

/** The rows a written driver rests on follow it on the status line. */
export const WithReceipts: Story = {
  args: {
    ...Rich.args,
    status: writtenStatus,
    modelSources: 1,
    receipts: (
      <StandingCitations
        citations={[{ id: "a-2", label: "Call · 2 Dec", onOpen: noop }]}
      />
    ),
    receiptIds: ["a-2"],
  },
};
export const WithReceiptsPhone: Story = { ...WithReceipts, ...PHONE };

/** The evidence already quotes the one row the driver cites, so the status
 *  line does not name it again. */
export const ReceiptQuoted: Story = {
  args: {
    ...WithReceipts.args,
    evidence: { ...Rich.args?.evidence, activityId: "a-2" },
  },
};

const basedOnStep: FocusStep = {
  ...meetingStep,
  insight: (
    <>
      <span>Based on</span>{" "}
      <SourceLink icon={<Mail aria-hidden="true" />} onOpen={noop}>
        Neuer Terminvorschlag für die Abstimmung zum Rollout
      </SourceLink>
    </>
  ),
  insightIds: ["a-3"],
};

/** The step links the row it was read from under its bubble. */
export const BasedOn: Story = {
  args: { ...Rich.args, steps: [basedOnStep] },
};
export const BasedOnPhone: Story = { ...BasedOn, ...PHONE };

/** The evidence quotes the row the step was read from, so the step does not
 *  link it a second time. */
export const BasedOnQuoted: Story = {
  args: {
    ...BasedOn.args,
    evidence: { ...Rich.args?.evidence, activityId: "a-3" },
  },
};

/** Evidence with no words to quote is its byline alone, with no quote rule. */
export const BylineOnly: Story = {
  args: {
    ...Closed.args,
    evidence: { head: "Meeting · 3 Oct", onOpen: noop },
  },
};

/** A status a model wrote names its sources; the rules' own needs no label. */
export const WrittenByModel: Story = {
  args: { ...Rich.args, status: writtenStatus, modelSources: 4 },
};

/** Margince's AI is off: the same card from the records alone, unlabelled. */
export const AiOff: Story = {
  args: { ...Rich.args, modelSources: undefined },
};

/** A subject with no space in it wraps inside the step, clear of its verbs. */
export const UnbrokenSubjectPhone: Story = {
  ...PHONE,
  args: {
    status: { word: "Your move", tone: "warning", writtenBy: "deterministic" },
    steps: [{ ...meetingStep, title: UNBROKEN_SUBJECT }],
  },
  play: async ({ canvasElement }) => {
    // browser: layout, an unbroken word wraps inside the step
    await expectFocusStepHoldsItsText(canvasElement, UNBROKEN_SUBJECT);
  },
};
