// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { type CSSProperties, useState } from "react";
import { LocaleProvider } from "../i18n";
import { Button, Checkbox } from "./atoms";
import { IconAction } from "./iconaction";
import {
  Building2,
  ClipboardCheck,
  Euro,
  FileSignature,
  Reply,
  Send,
  ShieldCheck,
  Timer,
} from "./icons";
import { OverflowMenu } from "./overflowmenu";
import { WorkGroup, WorkRow, type WorkRowProps } from "./workrow";

// One piece of work in a list: who, what, when. The same row is a button in a
// list beside its detail, and a row with its own actions in the full Worklist.
const meta: Meta = {
  title: "Components/Text and data display/Work row",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider>
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj;

type Listed = Pick<
  WorkRowProps,
  "mark" | "title" | "detail" | "detailTone" | "time"
> &
  Readonly<{ id: string }>;

const late = (days: number) => ({
  text: `${days} d late`,
  spoken: `${days} days late, due Monday 21 December`,
  late: true,
});

const LEADS: readonly Listed[] = [
  {
    id: "l1",
    mark: { kind: "lead", name: "Mareike Kessler", identity: "l1" },
    title: "Mareike Kessler",
    detail: "Contentsquare",
    time: {
      text: "5 d",
      spoken: "They wrote 5 days ago, on Sunday 20 December",
      late: true,
    },
  },
  {
    id: "l2",
    mark: { kind: "lead", name: "Trang Phạm", identity: "l2" },
    title: "Trang Phạm",
    detail: "SORA",
    time: { text: "today", spoken: "They wrote today" },
  },
];

const DEALS: readonly Listed[] = [
  "Fulfilment-Integration Phase 2",
  "Conversion-Optimierung Retainer für das nächste Jahr",
  "Pimcore",
  "Affiliate-Tracking Migration",
  "Qonto",
  "TeamOne",
  "ERP-Anbindung Pilotprojekt",
  "GXO",
].map((title, at) => ({
  id: `d${at}`,
  mark: { kind: "company", name: title, identity: `d${at}` },
  title,
  detail: "Follow up on the pricing feedback from procurement",
  time: late(8 - at),
}));

const TASKS: readonly Listed[] = [
  {
    id: "t1",
    title: "Update the forecast before the weekly pipeline review",
    time: late(4),
  },
  {
    id: "t2",
    title: "Book the room",
    time: { text: "14:00", spoken: "due 14:00" },
  },
  {
    id: "t3",
    mark: { kind: "company", name: "Ratepay", identity: "t3" },
    title: "Ratepay",
    detail: "Sending failed",
    detailTone: "warning",
    time: { text: "28 Dec", spoken: "due Monday 28 December" },
  },
];

function Column({ open = false }: Readonly<{ open?: boolean }>) {
  const [picked, setPicked] = useState("l1");
  const rows = (listed: readonly Listed[]) =>
    listed.map(({ id, ...row }) => (
      <WorkRow
        key={id}
        {...row}
        rowKey={id}
        current={picked === id}
        onPress={() => setPicked(id)}
      />
    ));
  return (
    <div style={{ maxInlineSize: "20rem" }}>
      <WorkGroup heading="Waiting for your reply" sticky>
        {rows(LEADS)}
      </WorkGroup>
      <WorkGroup heading="Deals to move" sticky open={open}>
        {rows(DEALS)}
      </WorkGroup>
      <WorkGroup heading="Tasks" sticky>
        {rows(TASKS)}
      </WorkGroup>
    </div>
  );
}

/** A list beside its detail: the row is one button, and a long group folds. */
export const BesideADetail: Story = { render: () => <Column /> };

/** The selected row is in the folded part, so the caller opened the group. */
export const GroupHeldOpen: Story = { render: () => <Column open /> };

function Full({ picking = false }: Readonly<{ picking?: boolean }>) {
  const actions = (
    <>
      <Button variant="ghost">Done</Button>
      <OverflowMenu glyphs="action" label="More actions">
        <Button variant="ghost" action="snooze">
          Move to tomorrow
        </Button>
      </OverflowMenu>
    </>
  );
  const rows = (listed: readonly Listed[]) =>
    listed.map(({ id, ...row }) => (
      <WorkRow
        key={id}
        {...row}
        href={row.mark ? "#/home" : undefined}
        actions={actions}
        pick={
          picking ? (
            <Checkbox label={`Select ${row.title}`} labelHidden />
          ) : undefined
        }
      />
    ));
  return (
    <>
      <WorkGroup heading="Waiting for your reply">{rows(LEADS)}</WorkGroup>
      <WorkGroup heading="Tasks" count="12">
        {rows(TASKS)}
      </WorkGroup>
    </>
  );
}

/** Rows with actions. Under 36rem the actions go below the words. */
export const WithActions: Story = { render: () => <Full /> };

export const Selecting: Story = { render: () => <Full picking /> };

/** Rows a tab names already: no heading, on the same columns. */
export const NoHeading: Story = {
  render: () => (
    <WorkGroup open>
      <WorkRow title="Update the forecast" href="#/home" />
      <WorkRow
        mark={{ kind: "company", name: "Arvato", identity: "c2" }}
        title="Phase 2"
        detail="Has gone quiet"
        time={{ text: "9 d", spoken: "no activity for 9 days" }}
        href="#/home"
      />
    </WorkGroup>
  ),
};

const KINDS: readonly Listed[] = [
  {
    id: "k1",
    mark: { icon: Send, tone: "danger", label: "Reach out" },
    title: "Send the marketplace case study",
    detail: "Jan asked for a reference of similar size",
    time: {
      text: "16 days late",
      spoken: "16 days late, due Monday 14 December",
      tone: "danger",
    },
  },
  {
    id: "k2",
    mark: { icon: Reply, label: "Reply" },
    title: "Call Katrin about the framework contract",
    time: { text: "14:00", spoken: "due today at 14:00", tone: "warning" },
  },
  {
    id: "k3",
    mark: { icon: ClipboardCheck, label: "Review" },
    title: "Prepare the pricing page for the board",
    detail: "Arvato rollout",
    time: { text: "Sun 3 Jan", spoken: "due Sunday 3 January" },
  },
  {
    id: "k4",
    mark: { icon: FileSignature, tone: "warning" },
    title: "Current contract ends on 31 March",
    detail: "Contract ending",
    time: { text: "27 Dec", spoken: "27 December" },
  },
  {
    id: "k5",
    mark: { icon: Building2 },
    title: "Opens a second office in Hamburg",
    detail: "Expansion",
    time: { text: "22 Dec", spoken: "22 December" },
  },
];

const SUGGESTED: readonly Listed[] = [
  {
    id: "s1",
    mark: { icon: Reply, tone: "ai" },
    title: "Answer Katrin on the price for 200 seats",
    detail: "Katrin asked what 200 seats would cost",
  },
  {
    id: "s2",
    mark: { icon: ShieldCheck, tone: "ai" },
    title: "Address the data residency concern",
    detail: "Jan wrote that hosting outside the EU would end the evaluation",
  },
  {
    id: "s3",
    mark: { icon: Timer, tone: "ai" },
    title: "Move the stalled deal",
    detail: "No activity for 100 days",
  },
  {
    id: "s4",
    mark: { icon: Euro },
    title: "Asked for a price",
    detail: "Buying intent",
  },
];

const TINTED: CSSProperties & Readonly<{ "--workTileGround": string }> = {
  background: "var(--aiLight)",
  "--workTileGround": "var(--ground)",
};

/** Rows of one record, marked by kind. On the tint a tile takes the page's ground. */
export const MarkedByKind: Story = {
  render: () => {
    const rows = (listed: readonly Listed[]) =>
      listed.map(({ id, ...row }) => (
        <WorkRow
          key={id}
          {...row}
          href="#/home"
          actions={<Button variant="ghost">Done</Button>}
        />
      ));
    return (
      <>
        <WorkGroup heading="By kind">{rows(KINDS)}</WorkGroup>
        <div style={TINTED}>
          <WorkGroup heading="Suggested, on the tint">
            {rows(SUGGESTED)}
          </WorkGroup>
        </div>
        <WorkGroup heading="Suggested, on the page">
          {rows(SUGGESTED)}
        </WorkGroup>
      </>
    );
  },
};

/**
 * A page's own list: headings a step larger, and verbs that are glyphs alone.
 * Under 36rem they stand under the time, so no row grows a line for them.
 */
export const GlyphActions: Story = {
  render: () => (
    <WorkGroup heading="Due this week" headingSize="xsmall">
      {[
        ...KINDS.slice(0, 3),
        { id: "k6", title: "Find a second contact", time: undefined },
      ].map(({ id, ...row }) => (
        <WorkRow
          key={id}
          {...row}
          onOpen={() => undefined}
          untimed="Set date"
          glyphActions
          actions={
            <>
              <IconAction variant="bare" action="snooze" label="Snooze" />
              <IconAction variant="bare" action="dismiss" label="Dismiss" />
            </>
          }
        />
      ))}
    </WorkGroup>
  ),
};

export const GlyphActionsPhone: Story = {
  ...GlyphActions,
  globals: { viewport: { value: "phone" } },
};

/** Content that holds everything starts level with the row's mark. */
export const ContentAlone: Story = {
  render: () => (
    <WorkGroup>
      <WorkRow mark={{ icon: Euro, tone: "ai" }} title={null}>
        <div style={{ border: "1px solid var(--groundEdge)" }}>
          A deal this company may be ready for.
        </div>
      </WorkRow>
    </WorkGroup>
  ),
};

/** What a decision needs stays open under the row's words. */
export const WithContent: Story = {
  render: () => (
    <WorkGroup heading="Decisions">
      <WorkRow
        mark={{ kind: "company", name: "Neocom", identity: "c1" }}
        title="Neocom"
        detail="Possible duplicate records"
        onOpen={() => undefined}
        actions={<Button variant="ghost">Merge</Button>}
      >
        Neocom GmbH and Neocom share the domain neocom.example.
      </WorkRow>
    </WorkGroup>
  ),
};
