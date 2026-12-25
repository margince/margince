// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Badge, Button } from "../../../design-system/atoms";
import { Panel } from "../../../design-system/panel";
import { StoryProviders } from "../../../testing/story-utils";
import { MomentEvidence } from "./momentevidence";
import { FoundMove, TodoRow } from "./today";

// WHAT NEEDS A CONTACT TODAY, on its own — the pane four record pages draw, so
// what it claims has to be right on all four at once.
//
// The stories show the two row shapes: a found move with its own byline, and
// the record's own to-dos. The rows sit in the Tasks list (`co-tasklist`).
// Check both themes, since every violet is a color-mix() that lifts on dark.

const meta: Meta<typeof FoundMove> = {
  title: "Records/Record 360/What needs you",
  component: FoundMove,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof FoundMove>;

// What the day counts down to and what it was read from, exactly as
// companytoday.tsx assembles it: a commitment badge, then the read's own
// provenance and what it covered.
const foot = (
  <>
    <Badge tone="warning">1 overdue</Badge>
    <span className="co-scan-foot">
      <Badge tone="ai">Margince</Badge>
      <span className="co-row-meta">Read 14 exchanges and 2 deals</span>
    </span>
  </>
);

function Pane({
  width = 720,
  kicker,
  taskTitle = "Send the promised line-item 3 breakdown",
}: Readonly<{
  width?: number;
  kicker?: string;
  taskTitle?: string;
}>) {
  return (
    <StoryProviders>
      <div style={{ maxWidth: width }}>
        <Panel title="Tasks" className="co-tasklist" footer={foot}>
          <FoundMove
            when="06:52"
            kicker={kicker}
            title="Send the breakdown Lena promised on 5 August."
            why="Lena promised this breakdown in the 5 August session and it never went out. The sheet is generated, so this can go on its own."
            // The fourth line of the left column, and the reason it is here:
            // byline, ask, reason and basis are the interval this pane is
            // judged on, and a fixture that stops at the reason cannot show
            // whether the evidence still reads as part of the case for the move.
            basis="The 5 August session note, and the thread the promise was made in."
            // Two verbs and a defer, in the one column FoundMove itself owns:
            // the leading verb with the ✦, the second and the defer both
            // plain, every one the same width and stacked, never a verb
            // beside the defer in a row of its own.
            action={
              <>
                <span className="today-verb">
                  <Button variant="aiQuiet">Draft it</Button>
                </span>
                <span className="today-verb">
                  <Button variant="ghost">Open the thread</Button>
                </span>
              </>
            }
            defer={{ onDefer: () => {} }}
          />
          {/* The agent's own verb: it writes the draft, so the chip is tinted. */}
          <TodoRow
            who={{ name: "Lena Fischer", identity: "contact-lena" }}
            title={taskTitle}
            meta="Lena Fischer · promised 05/08"
            due={{ label: "19 days late", tone: "danger" }}
            verb={{ label: "Draft", onAct: () => {}, byMargince: true }}
          />
          {/* The same row shape for a commitment nobody automated: the verb
              opens the record and the hue stays out of it. */}
          <TodoRow
            who={{ name: "Tomas Beck", identity: "contact-tomas" }}
            title="Confirm the depot slot with facilities"
            meta="Tomas Beck · due 12/08"
            due={{ label: "in 3 days" }}
            verb={{ label: "Open", onAct: () => {} }}
          />
        </Panel>
      </div>
    </StoryProviders>
  );
}

export const FoundAndOwed: Story = { render: () => <Pane /> };

export const FoundAndOwedDark: Story = {
  ...FoundAndOwed,
  globals: { theme: "dark" },
};

// The rule the record was read against, as the byline's second clause. It
// qualifies the authorship claim — read against WHAT — so it sits beside
// "Margince suggests" rather than over the ask, which is the move itself.
export const FoundMoveWithKicker: Story = {
  render: () => <Pane kicker="Commitment overdue" />,
};

// The pane at phone measure, and the only story where the move's verbs sit
// UNDER its claim instead of opposite it — the two-column move and the to-do's
// three-part line both turn here, so this is where a regression in either one
// shows. The frame is the VIEWPORT rather than a capped div, because both folds
// are media queries: a narrow box inside a desktop window draws the WIDE layout
// and passes a story that has proved nothing.
//
// The to-do carries a title no phone column can hold on one line: it wraps to
// two and then ends in an ellipsis, rather than pushing the rows under it off
// the screen.
export const FoundAndOwedNarrow: Story = {
  globals: { viewport: { value: "phone" } },
  // And the tag beside it, because the two answer different readers: the global
  // moves the manager's frame for a reader opening the catalog, and the tag
  // moves the BROWSER for `make fe-uat`, which loads the iframe directly and
  // never runs the manager.
  tags: ["uat-phone"],
  render: () => (
    <Pane taskTitle="Send the promised line-item 3 breakdown for the Hamburg retrofit, including the depot slot Tomas confirmed" />
  ),
};

// A verb the record cannot back yet: `reason` bars the press and states why
// under the button, in the same column a working verb draws in — never a
// second control and never a caption floating loose beside it.
export const FoundMoveRefused: Story = {
  render: () => (
    <StoryProviders>
      <div style={{ maxWidth: 720 }}>
        <Panel title="Tasks" className="co-tasklist">
          <FoundMove
            when="06:52"
            title="Send the breakdown Lena promised on 5 August."
            why="Lena promised this breakdown in the 5 August session and it never went out."
            action={
              <span className="today-verb">
                <Button
                  variant="aiQuiet"
                  reason="Lena has no address on file to send this to."
                >
                  Draft it
                </Button>
              </span>
            }
          />
        </Panel>
      </div>
    </StoryProviders>
  ),
};

// The three things that can each push this row off a phone, in one story,
// because on the live record they arrive together.
//
// The basis is the REAL `MomentEvidence`, not a sentence standing in for it:
// what a source names is a record of ours, so its label is an email subject and
// nothing about its length is this pane's to choose. It has to give way inside
// its own row.
//
// The second verb is REFUSED, which is what the story above could not show.
// Its sentence is `contain: inline-size`, so it wraps at the verb's width and
// never widens the column; a verb per line keeps both on the panel.
export const FoundMoveNarrowRefusedAndLongBasis: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => (
    <StoryProviders>
      <Panel title="Tasks" className="co-tasklist">
        <FoundMove
          when="06:52"
          kicker="Gone quiet"
          title="No reply for 131 days"
          why="Follow up before the thread goes cold."
          basis={
            <MomentEvidence
              evidence={[
                {
                  type: "activity",
                  id: "0f1c6b4e-2f4a-4a5c-9f0e-7d2b8a3c1e55",
                  label: "Timeout behoben - Sammelabfrage ist live",
                },
              ]}
              onOpen={() => {}}
            />
          }
          action={
            <>
              <span className="today-verb">
                <Button variant="aiQuiet">Draft a follow-up</Button>
              </span>
              <span className="today-verb">
                <Button
                  variant="ghost"
                  reason="Asking a colleague for context is not available yet"
                >
                  Ask for context
                </Button>
              </span>
            </>
          }
        />
      </Panel>
    </StoryProviders>
  ),
};

// The ordinary case: one verb, no defer. The column is exactly as wide as
// this one button, never wider for a second verb that is not there.
export const FoundMoveOneVerb: Story = {
  render: () => (
    <StoryProviders>
      <div style={{ maxWidth: 720 }}>
        <Panel title="Tasks" className="co-tasklist">
          <FoundMove
            when="06:52"
            title="Send the breakdown Lena promised on 5 August."
            why="Lena promised this breakdown in the 5 August session and it never went out."
            action={
              <span className="today-verb">
                <Button variant="aiQuiet">Draft it</Button>
              </span>
            }
          />
        </Panel>
      </div>
    </StoryProviders>
  ),
};
