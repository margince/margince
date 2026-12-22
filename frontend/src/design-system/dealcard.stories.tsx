// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import { lastEmailAgo } from "../testing/dealmail";
import { Button } from "./button";
import { DealCard } from "./dealcard";
import { DealCardContact } from "./dealcardcontact";
import { EmailReference } from "./emailreference";
import { Eyebrow } from "./eyebrow";
import type { BoardDeal } from "./pipelineboard";

// The card on its own, for the states the board canvases
// (pipelineboard.stories.tsx) cannot hold still: a flyout open under a settled
// pointer.
const meta: Meta<typeof DealCard> = {
  title: "Components/Text and data display/Deal card",
  component: DealCard,
  parameters: { layout: "padded" },
};
export default meta;

const DAY_MS = 24 * 60 * 60 * 1000;

function boardDeal(extra?: Partial<BoardDeal>): BoardDeal {
  return {
    id: "d2",
    name: "Fabrikam expansion",
    company: "Acme GmbH",
    companyId: "o-1",
    valueMinor: 33_000,
    currency: "EUR",
    idleSince: new Date(
      Date.parse("2026-09-15T12:00:00Z") - 9 * DAY_MS,
    ).toISOString(),
    measuredAt: Date.parse("2026-09-15T12:00:00Z"),
    ...extra,
  };
}

// Each state a card can be in, at the board's column width. Its slots stay
// level card to card, and only a card that needs the reader carries colour.
const menu = (
  <>
    <Button>Move to Proposal</Button>
    <Button>Move to stage</Button>
    <Button>Mark won</Button>
    <Button>Deal summary</Button>
    <Button>Copy link</Button>
    <Button variant="danger">Archive deal</Button>
  </>
);
const verbs = {
  onSummary: () => undefined,
  onEmail: () => undefined,
  onAddTask: () => undefined,
  menu,
};
const archivedVerbs = {
  onSummary: verbs.onSummary,
  menu: (
    <>
      <Button>Deal summary</Button>
      <Button>Copy link</Button>
    </>
  ),
};
// The signal slot reads stalled first, then a missed close day, then the day,
// and stays empty on an open deal with none of them.
// `showOwner` is the board's call: false where every card has one owner.
const states: { label: string; deal: BoardDeal; showOwner?: boolean }[] = [
  {
    label: "With a close date, several owners on the board",
    deal: boardDeal({
      name: "ERP connector, phase 2",
      closeDate: "2026-12-17",
      probabilityPct: 40,
      owner: { id: "u-2", name: "Jonas Ritter" },
      lastEmail: lastEmailAgo(2 * DAY_MS, "inbound"),
    }),
  },
  {
    label: "One owner on the board",
    showOwner: false,
    deal: boardDeal({
      name: "ERP connector, phase 2",
      closeDate: "2026-12-17",
      probabilityPct: 40,
      owner: { id: "u-2", name: "Jonas Ritter" },
    }),
  },
  {
    label: "Stalled",
    deal: boardDeal({
      stalled: true,
      idleSince: new Date(
        Date.parse("2026-09-15T12:00:00Z") - 24 * DAY_MS,
      ).toISOString(),
      closeDate: "2026-12-17",
      probabilityPct: 25,
    }),
  },
  {
    label: "Overdue",
    deal: boardDeal({
      closeDate: "2026-09-10",
      probabilityPct: 50,
      owner: { id: "u-3", name: "Mia Wolf" },
    }),
  },
  {
    label: "No close date, so no signal",
    deal: boardDeal({
      name: "Warehouse sensors pilot",
      probabilityPct: 20,
    }),
  },
  {
    label: "A long deal name",
    deal: boardDeal({
      name: "Fabrikam Logistics Europe: warehouse management rollout across the Benelux sites",
      company: "Fabrikam Logistics Europe Holding GmbH & Co. KG",
      closeDate: "2026-12-17",
      probabilityPct: 60,
    }),
  },
  {
    label: "A long imported name",
    deal: boardDeal({
      name: "deal-de-lumenhealth-x-gradion-dataplatform-migration-2026",
      valueMinor: 12_500_000,
      probabilityPct: 85,
      lastEmail: lastEmailAgo(5 * DAY_MS, "outbound"),
    }),
  },
  {
    label: "Everything wrong",
    deal: boardDeal({
      stalled: true,
      singleThreaded: true,
      idleSince: new Date(
        Date.parse("2026-09-15T12:00:00Z") - 23 * DAY_MS,
      ).toISOString(),
      measuredAt: Date.parse("2026-09-15T12:00:00Z"),
      closeDate: "2027-04-30",
      closeDateProvisional: true,
      probabilityPct: 10,
      lastEmail: lastEmailAgo(23 * DAY_MS, "outbound"),
    }),
  },
  {
    // The widest mail chip: a date-only email from another year.
    label: "Mail dated last year",
    deal: boardDeal({
      stalled: true,
      singleThreaded: true,
      idleSince: new Date(
        Date.parse("2026-09-15T12:00:00Z") - 23 * DAY_MS,
      ).toISOString(),
      measuredAt: Date.parse("2026-09-15T12:00:00Z"),
      lastEmail: {
        at: "2025-09-14T12:00:00Z",
        precision: "day",
        measuredAt: Date.parse("2026-09-15T12:00:00Z"),
        direction: "outbound",
      },
    }),
  },
  {
    label: "The same calendar age on both badges",
    deal: boardDeal({
      stalled: true,
      idleSince: "2025-01-01T22:30:00Z",
      measuredAt: Date.parse("2025-03-12T10:00:00Z"),
      lastEmail: {
        at: "2025-01-01T22:30:00Z",
        precision: "instant",
        measuredAt: Date.parse("2025-03-12T10:00:00Z"),
        direction: "inbound",
      },
    }),
  },
  {
    label: "Unpriced, unmailed",
    deal: boardDeal({ valueMinor: null, currency: null, probabilityPct: 0 }),
  },
  {
    label: "Company and amount hidden for this role",
    deal: boardDeal({
      company: "",
      companyId: "",
      companyWithheld: true,
      valueMinor: null,
      currency: null,
      valueWithheld: true,
    }),
  },
  { label: "Staged", deal: boardDeal({ staged: true }) },
  { label: "Archived", deal: boardDeal({ archived: true }) },
];

function StatesColumn() {
  return (
    <div
      style={{
        display: "grid",
        gap: "var(--space-3)",
        width: 300,
        maxWidth: "100%",
      }}
    >
      {states.map(({ label, deal, showOwner }) => (
        <div key={label} style={{ display: "grid", gap: "var(--space-1)" }}>
          <Eyebrow>{label}</Eyebrow>
          <DealCard
            deal={{ ...deal, id: label }}
            href="#/deals/d2"
            zone="Europe/Berlin"
            actions={deal.archived ? archivedVerbs : verbs}
            showOwner={showOwner}
          />
        </div>
      ))}
    </div>
  );
}

export const BoardCardStates: StoryObj = { render: () => <StatesColumn /> };
export const BoardCardStatesDark: StoryObj = {
  globals: { theme: "dark" },
  render: () => <StatesColumn />,
};

// A card's mail line with the flyout a caller gave it: the last few subjects,
// read on hover, without opening the deal. The aside's content is the
// caller's. Here it is the stacked citations features/deals/dealmailaside.tsx
// reads from the timeline, handed in as fixtures. So this canvas holds the
// trigger, the panel and where it sits against the card.
export const BoardCardMailFlyout: StoryObj = {
  render: () => (
    <div style={{ maxWidth: 280 }}>
      <DealCard
        deal={boardDeal({
          stalled: true,
          closeDate: "2026-09-30",
          lastEmail: lastEmailAgo(10 * DAY_MS, "outbound"),
        })}
        href="#/deals/d2"
        zone="Europe/Berlin"
        mailAside={() => (
          <div
            style={{ display: "grid", gap: "var(--space-2)", width: "18rem" }}
          >
            <Eyebrow>Previous emails</Eyebrow>
            <EmailReference
              subject="AW: Ausbildungsoffensive Bayern"
              occurredAt="Sent 10 d ago"
              stacked
            />
            <EmailReference
              subject="Ausbildungsoffensive Bayern, final"
              occurredAt="Sent 11 d ago"
              stacked
            />
            <EmailReference
              subject="AW: RetrieverClub MVP"
              occurredAt="Received 61 d ago"
              stacked
            />
          </div>
        )}
      />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // state: the flyout opens only while the pointer rests on the trigger.
    const canvas = within(canvasElement);
    await userEvent.hover(canvas.getByRole("button", { name: /Last email/ }));
    await waitFor(() =>
      expect(document.body.querySelector(".popover-panel")).toBeInTheDocument(),
    );
  },
};

// A name past its two lines: focus on the link shows the whole of it in a tip.
const LONG_NAME =
  "Group-wide ERP connector rollout for the northern distribution centres, phase two of three, incl. data migration";

export const BoardCardLongNameTip: StoryObj = {
  render: () => (
    <div style={{ width: 300, maxWidth: "100%", paddingTop: "var(--space-8)" }}>
      <DealCard
        deal={boardDeal({
          name: LONG_NAME,
          closeDate: "2026-09-30",
          owner: { id: "u-2", name: "Jonas Ritter" },
        })}
        href="#/deals/d2"
        zone="Europe/Berlin"
      />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a name past two real lines raises its whole text in a tip
    within(canvasElement).getByRole("link", { name: LONG_NAME }).focus();
    await waitFor(() =>
      expect(
        within(canvasElement.ownerDocument.body).getByRole("tooltip"),
      ).toHaveTextContent(LONG_NAME),
    );
  },
};

// A card whose company and amount this role may not read: each eye still
// raises its own tip, though the deal's link covers the card.
export const BoardCardWithheldMarks: StoryObj = {
  render: () => (
    <div style={{ width: 300, maxWidth: "100%" }}>
      <DealCard
        deal={boardDeal({
          company: "",
          companyId: "",
          companyWithheld: true,
          valueMinor: null,
          currency: null,
          valueWithheld: true,
        })}
        href="#/deals/d2"
        zone="Europe/Berlin"
      />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, each eye is hit above the stretched link, not the link
    const marks = canvasElement.querySelectorAll(".withheld-mark");
    await expect(marks).toHaveLength(2);
    for (const mark of marks) {
      const box = mark.getBoundingClientRect();
      const hit = document.elementFromPoint(
        box.x + box.width / 2,
        box.y + box.height / 2,
      );
      await expect(mark.contains(hit)).toBe(true);
    }
  },
};

// The card's menu open: the card keeps its focus ring and lifts on a firmer
// edge while the panel, portalled beside it, holds focus.
function MenuCard() {
  return (
    <div style={{ width: 300, maxWidth: "100%" }}>
      <DealCard
        deal={boardDeal({
          closeDate: "2027-03-14",
          probabilityPct: 40,
          owner: { id: "u-2", name: "Jonas Ritter" },
          lastEmail: lastEmailAgo(2 * DAY_MS, "inbound"),
        })}
        href="#/deals/d2"
        zone="Europe/Berlin"
        actions={verbs}
      />
    </div>
  );
}

const openMenu: StoryObj["play"] = async ({ canvasElement }) => {
  // state: the menu opens only from its trigger, in a portal beside the card.
  const trigger = within(canvasElement).getByRole("button", {
    name: "More actions for Fabrikam expansion",
  });
  await userEvent.click(trigger);
  await within(canvasElement.ownerDocument.body).findByRole("button", {
    name: englishCopy["deals.bulkStage"],
  });
};

export const BoardCardMenuOpen: StoryObj = {
  render: () => <MenuCard />,
  play: openMenu,
};
export const BoardCardMenuOpenDark: StoryObj = {
  globals: { theme: "dark" },
  render: () => <MenuCard />,
  play: openMenu,
};

export const CalendarAgeAgreement: StoryObj = {
  render: () => (
    <DealCard
      deal={boardDeal({
        stalled: true,
        idleSince: "2025-01-01T22:30:00Z",
        measuredAt: Date.parse("2025-03-12T10:00:00Z"),
        lastEmail: {
          at: "2025-01-01T22:30:00Z",
          precision: "instant",
          measuredAt: Date.parse("2025-03-12T10:00:00Z"),
          direction: "inbound",
        },
      })}
      href="#/deals/d2"
      zone="Europe/Berlin"
    />
  ),
};

// The contact line alone: a champion with more on the committee, a contact with
// no recorded role, and a reader who may not write mail.
function ContactLines() {
  return (
    <div style={{ display: "grid", gap: "var(--space-3)", width: 280 }}>
      <DealCardContact
        deal={boardDeal({
          mainContact: { name: "Lena Hoffmann", role: "champion", others: 2 },
        })}
        onEmail={() => undefined}
      />
      <DealCardContact
        deal={boardDeal({
          mainContact: { name: "Jonas Becker", role: null, others: 0 },
        })}
        onEmail={() => undefined}
      />
      <DealCardContact
        deal={boardDeal({
          mainContact: { name: "Mia Wolf", role: "economic_buyer", others: 1 },
        })}
      />
    </div>
  );
}

export const BoardCardContactLines: StoryObj = {
  render: () => <ContactLines />,
};
