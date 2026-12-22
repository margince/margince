// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Mail } from "lucide-react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { Button } from "./atoms";
import { FocusCard } from "./focuscard";
import { SourceLink } from "./sourcelink";
import { StandingCitations } from "./standingcitations";
import { StandingDims } from "./standingdims";

const meta: Meta<typeof FocusCard> = {
  title: "Components/Layout and structure/Focus card step",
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
const DARK = { globals: { theme: "dark" } };

const measures = (
  <StandingDims
    dims={[
      { key: "strength", label: "Strength", value: "Weak", tone: "danger" },
      { key: "messages", label: "Messages", value: "None", tone: "neutral" },
    ]}
  />
);

/** The step states a fact, so it takes the status line and its verbs follow.
 *  The reason and the driver it took the place of wait in the Breakdown. A
 *  rule wrote all of it, so all of it is plain. */
export const Fact: Story = {
  args: {
    status: {
      word: "Gone quiet",
      tone: "danger",
      writtenBy: "deterministic",
      driver: "Only your team has written so far.",
    },
    steps: [
      {
        key: "quiet",
        kind: "task",
        title: "No reply to the last message for 132 days",
        writtenBy: "deterministic",
        why: "Your team wrote 132 days ago. Margince flags this after 7 days.",
        says: "fact",
        action: (
          <Button variant="aiQuiet" onClick={noop}>
            Draft a follow-up
          </Button>
        ),
        snooze: { onSnooze: noop },
      },
    ],
    evidence: { head: "Email · 12 Aug", quote: "The report is in production." },
    measures,
  },
};
export const FactPhone: Story = { ...Fact, ...PHONE };
export const FactDark: Story = { ...Fact, ...DARK };

export const FactBreakdown: Story = {
  args: Fact.args,
  play: async ({ canvasElement }) => {
    // state: the Breakdown open, which no prop opens
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { name: /Breakdown/ }));
    const page = within(canvasElement.ownerDocument.body);
    await expect(await page.findByText("Strength")).toBeVisible();
  },
};

/** A promise past its day: the badge follows the fact, and the day and the
 *  message it was read from stay on the card, since the reader acts on them. */
export const FactWithItsDay: Story = {
  args: {
    status: {
      word: "Commitment overdue",
      tone: "danger",
      writtenBy: "deterministic",
    },
    steps: [
      {
        key: "promise",
        kind: "urgent",
        title: "You owe Dana: the revised price list",
        writtenBy: "deterministic",
        sub: "Due nine days ago and still open.",
        says: "fact",
        late: { label: "9 days late", tone: "danger" },
        insight: (
          <>
            <span>Based on</span>{" "}
            <SourceLink icon={<Mail aria-hidden="true" />} onOpen={noop}>
              Re: rollout prices
            </SourceLink>
          </>
        ),
        action: <Button onClick={noop}>Open the contact</Button>,
        snooze: { onSnooze: noop },
      },
    ],
    measures,
  },
};
export const FactWithItsDayPhone: Story = { ...FactWithItsDay, ...PHONE };

/** A rule's suggestion: plain words after the neutral badge, which keeps it
 *  apart from a task somebody holds. */
export const Suggestion: Story = {
  args: {
    status: {
      word: "Slipping",
      tone: "danger",
      writtenBy: "deterministic",
      driver: "No meeting in 19 days, no engaged champion",
    },
    steps: [
      {
        key: "meet",
        kind: "urgent",
        title: "Book a meeting with Dana Buyer, the champion.",
        writtenBy: "deterministic",
        why: "The last recorded exchange was 19 days ago.",
        says: "suggestion",
        action: (
          <Button variant="primary" onClick={noop}>
            Book meeting
          </Button>
        ),
        snooze: { onSnooze: noop },
      },
    ],
    measures,
  },
};
export const SuggestionPhone: Story = { ...Suggestion, ...PHONE };
export const SuggestionDark: Story = { ...Suggestion, ...DARK };

const asModel = (story: Story): Story["args"] => ({
  ...story.args,
  steps: story.args?.steps?.map((step) => ({ ...step, writtenBy: "model" })),
});

/** The same two steps in a model's words: the fact in the inline bubble, the
 *  suggestion in the labelled one. */
export const ModelFact: Story = { args: asModel(Fact) };
export const ModelFactBreakdown: Story = {
  args: ModelFact.args,
  play: FactBreakdown.play,
};
export const ModelSuggestion: Story = { args: asModel(Suggestion) };
export const ModelSuggestionPhone: Story = { ...ModelSuggestion, ...PHONE };
export const ModelSuggestionDark: Story = { ...ModelSuggestion, ...DARK };

/** A model wrote the driver too: the suggestion keeps the card's one bubble, and
 *  the driver waits in the Breakdown with its own. */
export const ModelSuggestionAndDriver: Story = {
  args: {
    ...ModelSuggestion.args,
    status: {
      word: "Slipping",
      tone: "danger",
      driver: "They asked for the terms in writing.",
      writtenBy: "model",
    },
    modelSources: 2,
  },
};
export const ModelSuggestionAndDriverPhone: Story = {
  ...ModelSuggestionAndDriver,
  ...PHONE,
};
export const ModelSuggestionAndDriverBreakdown: Story = {
  args: ModelSuggestionAndDriver.args,
  play: FactBreakdown.play,
};

/** A task somebody typed stands alone: no badge calls it a suggestion. */
export const SomebodysTask: Story = {
  args: {
    status: {
      word: "At risk",
      tone: "danger",
      writtenBy: "deterministic",
      driver: "No reply from them and no meeting in 61 days.",
    },
    steps: [
      {
        key: "task",
        kind: "urgent",
        title: "Review the partner referral",
        writtenBy: "typed",
        sub: "You · Due one day ago and still open.",
        late: { label: "1 day late", tone: "danger" },
        action: <Button onClick={noop}>Open task</Button>,
      },
    ],
    measures,
  },
};

/** The verb says the step's words, so no line repeats them. */
export const VerbSaysIt: Story = {
  args: {
    status: {
      word: "Act now",
      tone: "warning",
      driver: "Send the revised proposal",
      writtenBy: "typed",
    },
    steps: [
      {
        key: "home",
        kind: "urgent",
        title: "Open task",
        writtenBy: "typed",
        titleInVerb: true,
        action: (
          <Button variant="primary" onClick={noop}>
            Open task
          </Button>
        ),
      },
    ],
    measures,
  },
};

/** With no Breakdown to hold them, the reason and the driver stand under the
 *  status line. */
export const NoBreakdown: Story = {
  args: { ...Fact.args, measures: undefined },
};

/** A model's sentence keeps its bubble, its receipt and its source count when a
 *  rule's fact takes its place. */
export const WrittenDriverBehind: Story = {
  args: {
    ...Fact.args,
    status: {
      word: "Gone quiet",
      tone: "danger",
      driver: "They asked for the terms in writing.",
      writtenBy: "model",
    },
    modelSources: 1,
    receipts: (
      <StandingCitations
        citations={[{ id: "a-2", label: "Call · 2 Dec", onOpen: noop }]}
      />
    ),
  },
  play: FactBreakdown.play,
};

/** The steps behind "+N more" keep their reason in their own row. */
export const MoreSteps: Story = {
  args: {
    ...SomebodysTask.args,
    steps: [
      ...(SomebodysTask.args?.steps ?? []),
      ...(Suggestion.args?.steps ?? []).map((step) => ({
        ...step,
        kind: "task" as const,
      })),
    ],
  },
  play: async ({ canvasElement }) => {
    // state: the fold open, which no prop opens
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { name: /more/ }));
    const reason = await canvas.findByText(/last recorded exchange/);
    await waitFor(() => expect(reason).toBeVisible());
  },
};
