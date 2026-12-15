// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { Button, SegmentedControl } from "./atoms";
import { IndexLine } from "./indexline";
import { Masthead } from "./masthead";
import { SheetColumns, type SheetPiece } from "./sheetcolumns";
import { SheetSection } from "./sheetsection";
import { SheetStory } from "./sheetstory";
import { Stack } from "./stack";

const EDITIONS: readonly ("daily" | "weekly")[] = ["daily", "weekly"];
const press = () => undefined;
const open = (name: string) => <button type="button">{name}</button>;

// A whole front page from the sheet primitives: the masthead, then the columns.
// The columns follow the sheet's width, so each story pins a window.
const meta: Meta<typeof SheetColumns> = {
  title: "Components/Layout and structure/Sheet columns",
  component: SheetColumns,
  parameters: {
    viewport: {
      options: {
        sheetWide: {
          name: "Sheet, three columns",
          styles: { width: "1440px", height: "1100px" },
        },
        sheetMiddle: {
          name: "Sheet, two columns",
          styles: { width: "900px", height: "1100px" },
        },
      },
    },
  },
  render: (args) => (
    <Stack gap="6">
      <Masthead
        earStart="Tuesday 15 December · Edition of 04:08"
        earEnd={
          <SegmentedControl
            label="Edition"
            options={EDITIONS}
            value="daily"
            onChange={press}
            labels={{ daily: "Daily", weekly: "Weekly" }}
          />
        }
        name="The Margince Daily"
        sub="Good morning, Demo. 10 deals, 19 leads and 5 other things need you. Margince suggests 3 follow-ups."
        index={
          <IndexLine
            label="Work by state"
            entries={[
              { key: "act", label: "Act now", count: 5, onPress: press },
              { key: "sug", label: "Suggested", count: 3, onPress: press },
              { key: "rev", label: "Review", count: 5, onPress: press },
              { key: "sch", label: "Scheduled", count: 4, onPress: press },
              { key: "wai", label: "Waiting", count: 4, onPress: press },
            ]}
            figure="€2.77m in play"
          />
        }
        actions={
          <>
            <Button variant="ghost">Add task</Button>
            <Button variant="primary">Work through</Button>
          </>
        }
      />
      <SheetColumns {...args} />
    </Stack>
  ),
};
export default meta;

type Story = StoryObj<typeof SheetColumns>;

const centre: readonly SheetPiece[] = [
  {
    key: "lead",
    phoneOrder: 1,
    node: (
      <SheetStory
        size="lead"
        mark="act_now"
        kicker="Act now · Brandt Logistik GmbH"
        headline={open("Fleet renewal 2027")}
        deck="Mira asked for the revised offer before the board meets on Thursday."
        byline="Mira Brandt · email · 08:12"
        dateline="Due today, 11:00 · €240,000"
        late="2 hours late"
        body={
          <>
            <p>
              The deal has stood in Negotiation since 2 December. Brandt
              answered every message within a day until last week, and the
              buying committee grew from two to four people after the pilot.
            </p>
            <p>
              The offer you sent on 9 December is still the last one they
              opened. Their procurement lead asked about a three-year term
              twice.
            </p>
          </>
        }
        action={
          <button type="button" className="quiet-link">
            Open task →
          </button>
        }
      />
    ),
  },
  {
    key: "sensors",
    phoneOrder: 2,
    node: (
      <SheetStory
        size="secondary"
        mark="suggested"
        kicker="Suggested · Hofmann & Söhne"
        headline={open("Warehouse sensors, phase two")}
        deck="Margince drafted a follow-up after Jonas went quiet for nine days."
        byline="Margince · draft · 07:40"
        dateline="€86,500"
      />
    ),
  },
  {
    key: "support",
    phoneOrder: 2,
    node: (
      <SheetStory
        size="secondary"
        mark="review"
        kicker="Review · Kessler AG"
        headline={open("Support renewal")}
        deck="The order form came back with a changed payment term."
        byline="Lena Kessler · email · yesterday"
        dateline="€12,000"
      />
    ),
  },
];

const left: readonly SheetPiece[] = [
  {
    key: "deals",
    phoneOrder: 4,
    node: (
      <SheetSection title="Your deals">
        <SheetStory
          size="brief"
          mark="act_now"
          kicker="Act now · Vogel Bau"
          headline={open("Site cameras")}
          deck="Asked for a call this week."
          dateline="€31,000"
        />
        <SheetStory
          size="brief"
          mark="waiting"
          kicker="Waiting · Lindner GmbH"
          headline={open("Cold chain pilot")}
          dateline="€54,000"
        />
      </SheetSection>
    ),
  },
  {
    key: "leads",
    phoneOrder: 5,
    node: (
      <SheetSection title="New leads">
        <SheetStory
          size="brief"
          kicker="New · Weber Transporte"
          headline={open("Anna Weber")}
          deck="Filled in the demo form at 06:55."
        />
      </SheetSection>
    ),
  },
];

const right: readonly SheetPiece[] = [
  {
    key: "tasks",
    phoneOrder: 3,
    node: (
      <SheetSection
        title="Your tasks"
        action={
          <button type="button" className="quiet-link">
            All tasks
          </button>
        }
      >
        <SheetStory
          size="brief"
          mark="act_now"
          kicker="Act now · Kessler AG"
          headline={open("Send the signed NDA")}
          dateline="Due today, 14:00"
        />
      </SheetSection>
    ),
  },
  {
    key: "payments",
    phoneOrder: 6,
    node: (
      <SheetSection title="Payments">
        <p className="t-num">Kessler AG · €12,400 · overdue 4 days</p>
      </SheetSection>
    ),
  },
  {
    key: "overnight",
    phoneOrder: 7,
    node: (
      <SheetSection title="Overnight">
        <p>Margince filed 14 emails and drafted 3 follow-ups.</p>
      </SheetSection>
    ),
  },
];

/** The pieces in the order they stand on the page: top to bottom, then left to right. */
function readingOrder(canvas: HTMLElement): string[] {
  const heads = [...canvas.querySelectorAll<HTMLElement>(".sheet-piece")].map(
    (piece) => ({
      name: piece.querySelector("h2, h3")?.textContent ?? "",
      box: piece.getBoundingClientRect(),
    }),
  );
  return heads
    .sort((a, b) => a.box.left - b.box.left || a.box.top - b.box.top)
    .map((piece) => piece.name);
}

export const Wide: Story = {
  globals: { viewport: { value: "sheetWide" } },
  tags: ["uat-wide"],
  args: { left, centre, right },
  play: async ({ canvasElement }) => {
    // browser: layout, left, centre and right stand side by side at 1:2:1
    await within(canvasElement).findByText("Your deals");
    await expect(readingOrder(canvasElement)).toEqual([
      "Your deals",
      "New leads",
      "Fleet renewal 2027",
      "Warehouse sensors, phase two",
      "Support renewal",
      "Your tasks",
      "Payments",
      "Overnight",
    ]);
    const [l, c, r] = ["left", "centre", "right"].map((name) =>
      canvasElement
        .querySelector(`.sheet-run[data-column="${name}"]`)
        ?.getBoundingClientRect(),
    );
    if (!l || !c || !r) throw new Error("a column is missing");
    // The document, and so the keyboard, keeps the phone's order.
    const headings = [...canvasElement.querySelectorAll(".sheet-piece")].map(
      (piece) => piece.querySelector("h2, h3")?.textContent,
    );
    await expect(headings.slice(0, 5)).toEqual([
      "Fleet renewal 2027",
      "Warehouse sensors, phase two",
      "Support renewal",
      "Your tasks",
      "Your deals",
    ]);
    await expect(Math.round(c.width / l.width)).toBe(2);
    await expect(Math.round(c.width / r.width)).toBe(2);
  },
};

export const WideDark: Story = {
  ...Wide,
  tags: ["uat-wide"],
  globals: { ...Wide.globals, theme: "dark" },
};

export const Middle: Story = {
  globals: { viewport: { value: "sheetMiddle" } },
  args: { left, centre, right },
  play: async ({ canvasElement }) => {
    // browser: layout, the centre beside one side column in the phone's order
    await within(canvasElement).findByText("Your deals");
    await expect(readingOrder(canvasElement)).toEqual([
      "Fleet renewal 2027",
      "Warehouse sensors, phase two",
      "Support renewal",
      "Your tasks",
      "Your deals",
      "New leads",
      "Payments",
      "Overnight",
    ]);
  },
};

export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  args: { left, centre, right },
  play: async ({ canvasElement }) => {
    // browser: layout, one column in the phone order the caller gave
    await within(canvasElement).findByText("Your deals");
    await expect(readingOrder(canvasElement)).toEqual([
      "Fleet renewal 2027",
      "Warehouse sensors, phase two",
      "Support renewal",
      "Your tasks",
      "Your deals",
      "New leads",
      "Payments",
      "Overnight",
    ]);
  },
};

// One side column left: the centre beside it, at any width.
export const OneSide: Story = {
  globals: { viewport: { value: "sheetWide" } },
  args: { centre, right },
};
