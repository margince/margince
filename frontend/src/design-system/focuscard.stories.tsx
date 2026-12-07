// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../i18n";
import {
  expectNextBarHoldsItsText,
  FOCUS_STEP,
} from "../testing/nextbarchecks";
import { UNBROKEN_SUBJECT } from "../testing/unbrokentext";
import { Button } from "./atoms";
import { FocusCard, type FocusSignal, type FocusStep } from "./focuscard";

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
  sub: "The last recorded exchange was 19 days ago and no meeting is recorded.",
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
  { key: "meeting", label: "Next meeting", value: "None booked" },
  {
    key: "people",
    label: "Engaged",
    value: "1 of 4",
    detail: "Annabelle Malherbe",
    tone: "danger",
  },
];

const details = (
  <p>The stage ladder, the readings, the timeline and every figure.</p>
);

/** A deal with everything on hand: the status with its driver, the step with
 *  its verbs, the evidence, four signals with the driving one lit, Details. */
export const Rich: Story = {
  args: {
    status: {
      word: "Slipping",
      tone: "warning",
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
    details,
  },
};
export const RichPhone: Story = { ...Rich, ...PHONE };
export const RichDark: Story = { ...Rich, globals: { theme: "dark" } };

/** A record with little on it: no evidence, no signals with nothing to say,
 *  and the card shrinks to the status and the step. */
export const Sparse: Story = {
  args: {
    status: {
      word: "No activity yet",
      tone: "neutral",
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
      driver: "Last activity 2 Dec",
    },
    add: <Button onClick={noop}>Add task</Button>,
    signals,
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the empty step keeps its sentence clear of its verb
    await expectNextBarHoldsItsText(
      canvasElement,
      "No next step set",
      FOCUS_STEP,
    );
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

/** A closed record heads with its outcome and has no step slot. */
export const Closed: Story = {
  args: {
    status: { word: "Won", tone: "success", driver: "Closed 12 Aug" },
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
    details,
  },
};

/** What just came in loses the slot to a due move and waits behind "+1 more",
 *  with its own verbs. */
export const NoticesRanked: Story = {
  args: {
    status: { word: "Your move", tone: "warning", driver: "Waiting 3 days" },
    steps: [
      {
        key: "inbound",
        kind: "inbound",
        title: "Re: retrofit timeline",
        late: { label: "New email", tone: "success" },
        detail: "Could you send the revised plan before Friday?",
        action: <Button onClick={noop}>Create task</Button>,
      },
      meetingStep,
    ],
    signals,
  },
};

/** A status a model wrote names its sources; the rules' own needs no label. */
export const WrittenByModel: Story = {
  args: { ...Rich.args, modelSources: 4 },
};

/** Margince's AI is off: the same card from the records alone, unlabelled. */
export const AiOff: Story = {
  args: { ...Rich.args, modelSources: undefined },
};

/** A subject with no space in it wraps inside the step, clear of its verbs. */
export const UnbrokenSubjectPhone: Story = {
  ...PHONE,
  args: {
    status: { word: "Your move", tone: "warning" },
    steps: [{ ...meetingStep, title: UNBROKEN_SUBJECT }],
  },
  play: async ({ canvasElement }) => {
    // browser: layout, an unbroken word wraps inside the step
    await expectNextBarHoldsItsText(
      canvasElement,
      UNBROKEN_SUBJECT,
      FOCUS_STEP,
    );
  },
};
