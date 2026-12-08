// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { MailX } from "lucide-react";
import type { ReactNode } from "react";
import { LocaleProvider } from "../i18n";
import { Button } from "./atoms";
import { Callout } from "./callout";
import { FactList } from "./factlist";

const meta: Meta = {
  title: "Components/Messaging/Callout",
  component: Callout,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;
type Story = StoryObj;

/** Several notices read together, at the interval a screen stacks them on. */
function Stack({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        gap: "var(--space-3)",
      }}
    >
      {children}
    </div>
  );
}

/** One notice with the announcement it ends up with printed under it. */
function Derives({
  announces,
  children,
}: Readonly<{ announces: string; children: ReactNode }>) {
  return (
    <div>
      {children}
      <p className="t-caption" style={{ marginTop: "var(--space-1)" }}>
        {announces}
      </p>
    </div>
  );
}

/** Every tone together, which is the only way to judge that they differ.
 * No `icon` at any of them: the glyph comes from the tone, so shape carries the
 * claim as well as colour does. */
export const Tones: Story = {
  render: () => (
    <Stack>
      <Callout title="Capture is running">
        Every message to and from this mailbox is read every five minutes.
      </Callout>
      <Callout tone="warning" title="Reindex needed">
        Search is answering from an index that is behind the records.
      </Callout>
      <Callout tone="danger" title="Change not saved">
        The role changed while you were editing. Re-read it and try again.
      </Callout>
      <Callout tone="success" title="The mailbox is connected">
        The first read starts within five minutes.
      </Callout>
      <Callout tone="discovery" title="Deal Rooms are new here">
        A buyer can now read the price, the terms and the plan in one place.
      </Callout>
      <Callout tone="ai" title="Drafted from the last three calls">
        Read it before it goes out: the model has not met this buyer.
      </Callout>
    </Stack>
  ),
};

/**
 * The reference stack: every state, every one of them with a heading, in the
 * order a reader meets them — a notice with nothing to do about it, an ask with
 * its verb beside it, a failure that names what it refused, a confirmation the
 * reader can put away, a standing warning, and the bare heading with no body at
 * all, which is what most of this primitive's call sites actually are.
 */
export const AlertAnatomy: Story = {
  render: () => (
    <Stack>
      <Callout title="Capture is running">
        Every message to and from this mailbox is read every five minutes.
      </Callout>

      <Callout title="The index is behind" actions={<Button>Refresh</Button>}>
        Search is answering from the records as they stood an hour ago.
      </Callout>

      <Callout
        tone="danger"
        kind="outcome"
        title="Change not saved"
        actions={<Button variant="primary">Retry</Button>}
      >
        <p>The record changed while you were editing it:</p>
        <ul>
          <li>Owner — you set Mara Voss, the record now says Piet de Wit</li>
          <li>Stage — you set Won, the record now says Negotiating</li>
        </ul>
      </Callout>

      <Callout
        tone="success"
        kind="outcome"
        title="The mailbox is connected"
        dismiss={{ label: "Dismiss", onDismiss: () => {} }}
      />

      <Callout tone="warning" kind="standing" title="This licence is in grace">
        Seats stay writable until 31 March. After that the workspace keeps
        answering reads and refuses every write, including the ones the
        connectors make on their own.
      </Callout>

      <Callout
        tone="danger"
        kind="outcome"
        title="The invitation could not be sent"
      />
    </Stack>
  ),
};

/**
 * What `kind` buys: the caller says what the notice IS and the primitive
 * derives how loudly a screen reader hears it. The caption under each is the
 * role that lands on the element — the story's own annotation, not part of the
 * primitive.
 */
export const Kinds: Story = {
  render: () => (
    <Stack>
      <Derives announces='kind="outcome" + danger → role="alert"'>
        <Callout tone="danger" kind="outcome" title="Change not saved">
          The role changed while you were editing.
        </Callout>
      </Derives>

      <Derives announces='kind="outcome" + any other tone → role="status"'>
        <Callout tone="success" kind="outcome" title="The invitation is away">
          It expires in seven days if nobody opens it.
        </Callout>
      </Derives>

      <Derives announces='kind="event" → role="status"'>
        <Callout
          tone="warning"
          kind="event"
          title="The mailbox connector stopped"
        >
          It refused the last three reads. Nothing has been captured since
          09:12.
        </Callout>
      </Derives>

      <Derives announces='kind="standing" → no role at all'>
        <Callout kind="standing" title="Contacts arrive with the work">
          A contact is only visible here once a deal or a thread names them.
        </Callout>
      </Derives>
    </Stack>
  ),
};

/**
 * The state with a verb at a phone's width, where the verb drops BELOW the
 * words instead of sitting in a column at their end.
 *
 * `uat-phone` is what drives the capture gate's browser to 390px: Storybook's
 * own viewport is applied by the manager, which the gate's bare `iframe.html`
 * never runs, so without the tag this would be captured at desktop width and
 * would picture the very layout it exists to rule out.
 */
export const Narrow: Story = {
  render: () => (
    // The card's own inset, so the callout folds where it would on a real
    // surface rather than against the viewport edge. `fullscreen` keeps the
    // catalog's 2rem frame off it: 390px less two frames is not a width any
    // reader has.
    <div style={{ padding: "var(--padCard)" }}>
      <Callout title="The index is behind" actions={<Button>Refresh</Button>}>
        Search is answering from the records as they stood an hour ago.
      </Callout>
    </div>
  ),
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

/** With an action AND a dismiss, which is what most banners actually are: the
 * verbs right-aligned at the end of the heading's line, the dismiss after
 * them. */
export const WithActions: Story = {
  render: () => (
    <Callout
      tone="warning"
      kind="event"
      title="Connection interrupted"
      actions={<Button variant="primary">Resume</Button>}
      dismiss={{ label: "Dismiss", onDismiss: () => {} }}
    >
      Finish connecting Claude to pick up where you left off.
    </Callout>
  ),
};

/** A fixed width for the callout, standing in for the column it sits in. */
function Column({
  width,
  children,
}: Readonly<{ width: string; children: ReactNode }>) {
  return <div style={{ inlineSize: width }}>{children}</div>;
}

function ActionsAndDismiss() {
  return (
    <Callout
      title="Also tag contacts at this company with Product X?"
      actions={<Button>Choose contacts</Button>}
      dismiss={{ label: "Dismiss", onDismiss: () => {} }}
    />
  );
}

/** A verb and a dismiss in a 320px column on a wide window, the width of a
 * record's details panel. The verb drops below the words because the card is
 * narrow, whatever the window's width. */
export const ActionsInANarrowColumn: Story = {
  render: () => (
    <Column width="320px">
      <ActionsAndDismiss />
    </Column>
  ),
};

/** The same callout in a 720px column: the verb stays at the end of the
 * heading's line. */
export const ActionsInAWideColumn: Story = {
  render: () => (
    <Column width="720px">
      <ActionsAndDismiss />
    </Column>
  ),
};

/** Prose over one line, so the paragraph rhythm inside the body is visible. */
export const Prose: Story = {
  render: () => (
    <Callout tone="danger" title="This cannot be undone">
      <p>Erasure removes the contact and everything captured about them.</p>
      <p>A tombstone stays in the audit log. Nothing else survives.</p>
    </Callout>
  ),
};

/** Work still running elsewhere: the turning mark in place of the glyph.
 * The body says what is happening, so a long wait reads as progress. */
export const Busy: Story = {
  render: () => (
    <Callout tone="info" kind="event" busy title="Canceling your meeting…">
      <p>
        Margince is removing it from your calendar and telling your guest. This
        usually takes a few seconds.
      </p>
    </Callout>
  ),
};

/** Three paragraphs deep, where the icon has to stay on the heading's first
 * line rather than drifting to the middle of the box as the body grows. */
export const LongContent: Story = {
  render: () => (
    <Callout tone="danger" kind="standing" title="This workspace cannot import">
      <p>
        An import writes to every module that owns a record, and two of them are
        refusing writes while the licence sits in its grace period.
      </p>
      <p>
        The file itself is fine: 4,182 rows, 12 columns, every required column
        present, and the three columns nothing here maps to would have been
        dropped with a line in the report.
      </p>
      <p>
        Clear the licence and start the import again. Nothing from this attempt
        was written, so there is nothing to undo first.
      </p>
    </Callout>
  ),
};

/** A callout carrying facts rather than prose — the pairing this file is the
 * right home for, with an `icon` override, which is what that prop is for: a
 * notice about a nameable thing rather than about how bad the news is.
 * FactList's own states are catalogued under its own name in
 * `factlist.stories.tsx`; a primitive whose only story sits under a different
 * component's heading is a primitive nobody finds. */
export const WithFacts: Story = {
  render: () => (
    <Callout
      tone="warning"
      kind="standing"
      icon={MailX}
      title="Nobody has written back"
    >
      <FactList
        numeric
        facts={[
          { key: "in", term: "Last inbound", value: "3 Feb 2026" },
          { key: "out", term: "Last outbound", value: "Never" },
          {
            key: "spend",
            term: "Spend this month",
            value: "€1,204.00",
            note: "Partial — 12 of 28 days counted",
          },
        ]}
      />
    </Callout>
  ),
};
