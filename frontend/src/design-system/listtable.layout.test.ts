// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import {
  columnLayout,
  columnsPastEnd,
  type SizedColumn,
} from "./listtable.layout";
import { crowdedOut } from "./listtable.sizes";

const catalogue: SizedColumn[] = [
  { key: "name", fixed: true },
  { key: "price", numeric: true },
  { key: "billing" },
  { key: "status" },
  { key: "actions", verbs: "menu" },
];

const px = (width: string | undefined) => Number.parseFloat(width ?? "NaN");

const figures = (price: number) => ({
  held: { price },
  onScreen: { price },
});

describe("columnLayout", () => {
  it("clamps a stored width narrower than the drag minimum", () => {
    const layout = columnLayout(catalogue, { billing: 40 }, 900);
    expect(px(layout.widthOf(catalogue[2]))).toBe(96);
  });

  it("holds a selectable list's name column wide enough for the box beside the chip", () => {
    const stored = { name: 100, billing: 100 };
    const ticked = columnLayout(catalogue, stored, 900, undefined, true);
    expect(px(ticked.widthOf(catalogue[0]))).toBe(124);
    expect(px(ticked.widthOf(catalogue[2]))).toBe(100);
    const plain = columnLayout(catalogue, stored, 900);
    expect(px(plain.widthOf(catalogue[0]))).toBe(100);
  });

  it("keeps the declared width of a row menu after a resize stored it", () => {
    const layout = columnLayout(catalogue, { actions: 56 }, 900);
    expect(layout.widthOf(catalogue[4])).toBe("56px");
  });

  it("gives a row menu its narrow fixed width", () => {
    const layout = columnLayout(catalogue, {}, 707);
    expect(layout.widthOf(catalogue[4])).toBe("56px");
  });

  it("fits a settings column when one share falls under its minimum", () => {
    const layout = columnLayout(catalogue, {}, 707);
    expect(layout.floor).toBeCloseTo(707);
    expect(px(layout.widthOf(catalogue[1]))).toBe(110);
    expect(px(layout.widthOf(catalogue[0]))).toBeGreaterThan(180);
  });

  it("draws the identity column at 180px by default when the box has no room", () => {
    const layout = columnLayout(catalogue, {}, 0);
    expect(layout.widthOf(catalogue[0])).toBe("180px");
  });

  it("holds every column at its minimum when the box has no room for them", () => {
    const layout = columnLayout(catalogue, {}, 400);
    expect(catalogue.map((column) => px(layout.widthOf(column)))).toEqual([
      180, 110, 120, 120, 56,
    ]);
    expect(layout.floor).toBe(586);
  });

  it("gives the room past every minimum to the identity column first", () => {
    const layout = columnLayout(catalogue, {}, 786);
    expect(catalogue.map((column) => px(layout.widthOf(column)))).toEqual([
      380, 110, 120, 120, 56,
    ]);
    expect(layout.floor).toBeCloseTo(786);
  });

  it("lets the other columns grow by their shares once the identity column holds 400px", () => {
    const layout = columnLayout(catalogue, {}, 1000);
    expect(px(layout.widthOf(catalogue[0]))).toBe(400);
    expect(px(layout.widthOf(catalogue[2]))).toBeGreaterThan(120);
    expect(layout.floor).toBeCloseTo(1000);

    const wide = columnLayout(catalogue, {}, 1400);
    expect(px(wide.widthOf(catalogue[0]))).toBeGreaterThan(400);
  });

  it("splits the room past every minimum between two identity columns", () => {
    const pair: SizedColumn[] = [
      { key: "name", fixed: true },
      { key: "alias", fixed: true },
      { key: "status" },
    ];
    const layout = columnLayout(pair, {}, 620);
    expect(pair.map((column) => px(layout.widthOf(column)))).toEqual([
      250, 250, 120,
    ]);
  });

  it("splits only the room a measured figure leaves between two identity columns", () => {
    const pair: SizedColumn[] = [
      { key: "name", fixed: true, numeric: true },
      { key: "alias", fixed: true },
      { key: "status" },
    ];
    const floors = { held: { name: 350 }, onScreen: { name: 350 } };
    const layout = columnLayout(pair, {}, 730, floors);
    expect(px(layout.widthOf(pair[0]))).toBeGreaterThanOrEqual(350);
    expect(layout.floor).toBeCloseTo(730);
  });

  it("gives a dragged identity column no room ahead of the others", () => {
    const layout = columnLayout(catalogue, { name: 300 }, 806);
    expect(layout.widthOf(catalogue[0])).toBe("300px");
    expect(px(layout.widthOf(catalogue[2]))).toBeGreaterThan(120);
  });

  const contacts: SizedColumn[] = [
    { key: "name", fixed: true },
    { key: "email" },
    { key: "owner", holds: "colleague" },
    { key: "lastActivity", holds: "date" },
    { key: "created", holds: "date" },
  ];

  it("gives a wide page's spare width to the text columns, not the dates", () => {
    const layout = columnLayout(contacts, {}, 1800);
    expect(contacts.map((column) => px(layout.widthOf(column)))).toEqual([
      expect.any(Number),
      expect.any(Number),
      240,
      150,
      150,
    ]);
    expect(px(layout.widthOf(contacts[1]))).toBeGreaterThan(300);
    expect(layout.floor).toBeCloseTo(1800);
    expect(layout.slack).toBe("0px");
  });

  it("keeps a date's warning badge whole, wider than a plain date, even when squeezed", () => {
    const deals: SizedColumn[] = [
      { key: "name", fixed: true },
      { key: "close", holds: "flaggedDate" },
      { key: "created", holds: "date" },
    ];
    const tight = columnLayout(deals, {}, 400);
    expect(px(tight.widthOf(deals[1]))).toBe(150);
    expect(px(tight.widthOf(deals[2]))).toBe(120);
    expect(px(columnLayout(deals, {}, 1800).widthOf(deals[1]))).toBe(290);
  });

  it("leaves the trailing gap the width a lone date column cannot use", () => {
    const dragged = { name: 300, email: 200, owner: 250, lastActivity: 130 };
    const layout = columnLayout(contacts, dragged, 1800);
    expect(layout.widthOf(contacts[4])).toBe("150px");
    expect(layout.floor).toBe(1030);
    expect(layout.slack).toBeUndefined();
  });

  // 1024px less the folded rail, the page's edges and a 10px scrollbar. The
  // header floors are what German "Lebenszyklus" and "Beziehungstyp" measure.
  it("fits the seven default Companies columns of a 1024px window in German", () => {
    const defaults: SizedColumn[] = [
      { key: "name", fixed: true },
      { key: "openDeals", numeric: true },
      { key: "lifecycle" },
      { key: "relationship" },
      { key: "owner", holds: "colleague" },
      { key: "lastActivity", holds: "date" },
      { key: "created", holds: "date" },
    ];
    const headers = {
      held: { lifecycle: 137, relationship: 129 },
      onScreen: {},
    };
    const layout = columnLayout(defaults, {}, 950, headers);
    expect(layout.floor).toBeCloseTo(950);
    expect(px(layout.widthOf(defaults[2]))).toBe(137);
  });

  const contactDefaults: SizedColumn[] = [
    { key: "name", fixed: true },
    { key: "email", holds: "email" },
    { key: "company" },
    { key: "tags" },
    { key: "owner", holds: "colleague" },
    { key: "lastActivity", holds: "date" },
    { key: "created", holds: "date" },
  ];

  it("grows the email column beside the name before the plain columns", () => {
    const layout = columnLayout(contactDefaults, {}, 1176);
    expect(contactDefaults.map((column) => px(layout.widthOf(column)))).toEqual(
      [306, 240, 120, 120, 150, 120, 120],
    );
    const wide = columnLayout(contactDefaults, {}, 1800);
    expect(px(wide.widthOf(contactDefaults[1]))).toBeGreaterThan(
      px(wide.widthOf(contactDefaults[3])),
    );
  });

  // The name and the email column share the room past both their minimums.
  it("fits the seven default Contacts columns of a 1024px window in German", () => {
    const headers = { held: { company: 130 }, onScreen: {} };
    const layout = columnLayout(contactDefaults, {}, 950, headers);
    expect(contactDefaults.map((column) => px(layout.widthOf(column)))).toEqual(
      [185, 125, 130, 120, 150, 120, 120],
    );
    expect(layout.floor).toBeCloseTo(950);
    // Ten pixels to spare: a scrollbar or a wider header still fits the row.
    const tighter = columnLayout(contactDefaults, {}, 940, headers);
    expect(px(tighter.widthOf(contactDefaults[1]))).toBe(120);
    expect(tighter.floor).toBeCloseTo(940);
  });

  it("never settles a column that grows first below a minimum its header raised", () => {
    const columns: SizedColumn[] = [
      { key: "name", fixed: true },
      { key: "email", holds: "email" },
      { key: "status" },
    ];
    const headers = { held: { email: 300 }, onScreen: {} };
    const layout = columnLayout(columns, {}, 760, headers);
    expect(columns.map((column) => px(layout.widthOf(column)))).toEqual([
      340, 300, 120,
    ]);
    expect(layout.floor).toBeCloseTo(760);
  });

  it("holds a date at its minimum on a narrow page and fits the row", () => {
    const layout = columnLayout(contacts, {}, 900);
    expect(px(layout.widthOf(contacts[3]))).toBe(120);
    expect(px(layout.widthOf(contacts[2]))).toBe(150);
    expect(layout.floor).toBeCloseTo(900);
  });

  it("keeps a dragged width and lets the shares divide the rest", () => {
    const layout = columnLayout(catalogue, { name: 300 }, 1000);
    expect(layout.widthOf(catalogue[0])).toBe("300px");
    expect(layout.floor).toBeCloseTo(1000);
  });

  it("keeps a score column at 80px on any page, and the rest take the width", () => {
    const leads: SizedColumn[] = [
      { key: "name", fixed: true },
      { key: "score", numeric: true, holds: "score" },
      { key: "status" },
    ];
    for (const available of [300, 900, 1800]) {
      const layout = columnLayout(leads, {}, available);
      expect(layout.widthOf(leads[1])).toBe("80px");
    }
    const wide = columnLayout(leads, {}, 900);
    expect(wide.floor).toBeCloseTo(900);
  });

  it("widens a score column to a figure wider than its score", () => {
    const score: SizedColumn = { key: "price", numeric: true, holds: "score" };
    const layout = columnLayout([score], {}, 900, figures(96));
    expect(layout.widthOf(score)).toBe("96px");
  });

  // "₫450,000,000,000" is wider than a numeric column's share; cut short, it
  // reads as a different number.
  it("never sets a numeric column narrower than the widest figure it holds", () => {
    const layout = columnLayout(catalogue, {}, 400, figures(150));
    expect(px(layout.widthOf(catalogue[1]))).toBe(150);
    expect(layout.floor).toBe(626);
  });

  it("lets a figure wider than the numeric cap widen its column past it", () => {
    const layout = columnLayout(catalogue, {}, 1800, figures(260));
    expect(px(layout.widthOf(catalogue[1]))).toBe(260);
    expect(layout.floor).toBeCloseTo(1800);
  });

  it("holds a dragged numeric column at its figure, not under it", () => {
    const layout = columnLayout(catalogue, { price: 90 }, 1000, figures(150));
    expect(layout.widthOf(catalogue[1])).toBe("150px");
  });

  // A search showed a wide figure and was cleared; the narrow page now on
  // screen does not hold the reader's drag at that figure.
  it("holds a dragged numeric column only at the figures on screen now", () => {
    const floors = { held: { price: 160 }, onScreen: { price: 80 } };
    const layout = columnLayout(catalogue, { price: 100 }, 1000, floors);
    expect(layout.widthOf(catalogue[1])).toBe("100px");
    expect(
      px(columnLayout(catalogue, {}, 400, floors).widthOf(catalogue[1])),
    ).toBe(160);
  });

  // A reader may drag any column under its default minimum; the cell then ends
  // its text in an ellipsis.
  it("keeps a width the reader set under the column's default minimum", () => {
    const layout = columnLayout(catalogue, { name: 100, price: 96 }, 1000);
    expect(layout.widthOf(catalogue[0])).toBe("100px");
    expect(layout.widthOf(catalogue[1])).toBe("96px");
  });
});

describe("the sizes a list's own columns ask for", () => {
  it("keeps a deal's long title at 250px however tight the page", () => {
    const deals: SizedColumn[] = [
      { key: "name", fixed: true, holds: "longName" },
      { key: "stage" },
    ];
    const layout = columnLayout(deals, {}, 300);
    expect(px(layout.widthOf(deals[0]))).toBe(250);
  });

  it("keeps two tags and their count readable, and a whole phone number", () => {
    const columns: SizedColumn[] = [
      { key: "name", fixed: true },
      { key: "tags", holds: "tags" },
      { key: "phone", holds: "phone" },
    ];
    const layout = columnLayout(columns, {}, 400);
    expect(px(layout.widthOf(columns[1]))).toBe(200);
    expect(px(layout.widthOf(columns[2]))).toBe(160);
  });

  it("lets a row's signal read whole before the name grows past it", () => {
    const columns: SizedColumn[] = [
      { key: "name", fixed: true },
      { key: "status" },
      { key: "signal", holds: "signal" },
    ];
    const layout = columnLayout(columns, {}, 700);
    expect(px(layout.widthOf(columns[2]))).toBeGreaterThanOrEqual(240);
    expect(px(layout.widthOf(columns[0]))).toBeGreaterThan(180);
  });

  const contactsWithSignal: SizedColumn[] = [
    { key: "name", fixed: true },
    { key: "email", holds: "email" },
    { key: "phone", holds: "phone" },
    { key: "company", holds: "company" },
    { key: "signal", holds: "signal" },
    { key: "owner", holds: "colleague" },
  ];
  const shortSignals = { held: {}, onScreen: {}, fit: { signal: 126 } };

  it("stops a signal column at its widest value and hands the rest to the names", () => {
    const layout = columnLayout(contactsWithSignal, {}, 1176, shortSignals);
    expect(
      contactsWithSignal.map((column) => px(layout.widthOf(column))),
    ).toEqual([283, 223, 160, 220, 140, 150]);
  });

  it("shares the first room with a signal column before its values are measured", () => {
    const layout = columnLayout(contactsWithSignal, {}, 1176);
    expect(px(layout.widthOf(contactsWithSignal[4]))).toBeCloseTo(216.5);
  });

  it("lets a signal column grow to a value wider than its minimum, and no wider", () => {
    const wide = { held: {}, onScreen: {}, fit: { signal: 200 } };
    const layout = columnLayout(contactsWithSignal, {}, 1800, wide);
    expect(px(layout.widthOf(contactsWithSignal[4]))).toBe(200);
  });

  it("keeps a company's name beside the contact's at 1024px, every column at its floor or past it", () => {
    const layout = columnLayout(contactsWithSignal, {}, 960, shortSignals);
    expect(
      contactsWithSignal.map((column) => px(layout.widthOf(column))),
    ).toEqual([210, 150, 160, 150, 140, 150]);
    expect(layout.floor).toBeCloseTo(960);
  });

  // The deals table at 1440px and 1024px less the rail: "Touched 210 days ago"
  // takes 167px, and "Overdue 40 days 7 Nov 2026" 216px.
  const deals: SizedColumn[] = [
    { key: "name", fixed: true, holds: "longName" },
    { key: "company", holds: "company" },
    { key: "stage" },
    { key: "amount", numeric: true },
    { key: "close", holds: "flaggedDate" },
    { key: "signal", holds: "signal" },
    { key: "owner", holds: "colleague" },
  ];
  const dealsOnScreen = {
    held: { amount: 120 },
    onScreen: { amount: 117 },
    fit: { signal: 167, close: 216 },
  };
  const widthsOf = (columns: SizedColumn[], available: number) => {
    const layout = columnLayout(columns, {}, available, dealsOnScreen);
    return columns.map((column) => px(layout.widthOf(column)));
  };

  it("reads a deal's signal and overdue close whole before the names grow", () => {
    expect(widthsOf(deals, 1176)).toEqual([
      266.5, 136.5, 120, 120, 216, 167, 150,
    ]);
  });

  it("cuts the overdue close date, not the signal, when the names are at their floor", () => {
    const narrow = deals.filter((column) => column.key !== "owner");
    expect(widthsOf(narrow, 960)).toEqual([250, 120, 120, 120, 183, 167]);
  });

  it("lets a column of short counts give its room to the signal beside it", () => {
    const columns: SizedColumn[] = [
      { key: "name", fixed: true },
      { key: "open", numeric: true },
      { key: "signal", holds: "signal" },
    ];
    const counts = {
      held: { open: 100 },
      onScreen: { open: 33 },
      fit: { signal: 161 },
    };
    const layout = columnLayout(columns, {}, 441, counts);
    expect(columns.map((column) => px(layout.widthOf(column)))).toEqual([
      180, 100, 161,
    ]);
    const unmeasured = columnLayout(columns, {}, 441);
    expect(px(unmeasured.widthOf(columns[1]))).toBe(110);
  });

  it("gives a column the list only offers half the share of a default one", () => {
    const columns: SizedColumn[] = [
      { key: "name", fixed: true },
      { key: "industry" },
      { key: "website", initiallyHidden: true },
    ];
    const layout = columnLayout(columns, {}, 1400);
    const offered = px(layout.widthOf(columns[2]));
    const drawn = px(layout.widthOf(columns[1]));
    expect(offered).toBeCloseTo(drawn / 2, 0);
  });
});

describe("crowdedOut", () => {
  const deals: SizedColumn[] = [
    { key: "name", fixed: true, holds: "longName" },
    { key: "stage" },
    { key: "owner", holds: "colleague", narrowHidden: 2 },
    { key: "tags", holds: "tags", initiallyHidden: true },
    { key: "created", holds: "date", narrowHidden: 1 },
  ];

  it("gives up nothing where the defaults fit at their smallest widths", () => {
    expect(crowdedOut(deals, 250 + 120 + 150 + 120)).toEqual([]);
  });

  it("gives up the lowest number first, then the next", () => {
    expect(crowdedOut(deals, 250 + 120 + 150)).toEqual(["created"]);
    expect(crowdedOut(deals, 250 + 120)).toEqual(["created", "owner"]);
  });

  it("gives up the later column first where two share a number", () => {
    const tied = deals.map((column) =>
      column.key === "owner" ? { ...column, narrowHidden: 1 } : column,
    );
    expect(crowdedOut(tied, 250 + 120 + 150)).toEqual(["created"]);
  });

  it("gives a column up as soon as the table would scroll sideways", () => {
    expect(crowdedOut(deals, 250 + 120 + 150 + 119)).toEqual(["created"]);
  });

  it("gives up nothing before the table has been measured", () => {
    expect(crowdedOut(deals, 0)).toEqual([]);
  });

  it("counts the room a column the reader unticked has freed", () => {
    expect(crowdedOut(deals, 250 + 150 + 120, { stage: true })).toEqual([]);
  });

  it("makes room for a column the reader ticked by giving way first", () => {
    expect(crowdedOut(deals, 250 + 120 + 150 + 120, { tags: false })).toEqual([
      "created",
      "owner",
    ]);
  });

  it("never gives up a column the reader ticked", () => {
    expect(crowdedOut(deals, 250, { created: false })).toEqual(["owner"]);
  });

  it("keeps the room a signal's short values ask before a column comes back", () => {
    const withSignal = [...deals, { key: "signal", holds: "signal" } as const];
    expect(crowdedOut(withSignal, 250 + 120 + 150 + 120 + 180)).toEqual([]);
    expect(crowdedOut(withSignal, 250 + 120 + 150 + 120 + 179)).toEqual([
      "created",
    ]);
  });
});

describe("columnsPastEnd", () => {
  const box = { scrollWidth: 1200, clientWidth: 1000 };

  it("sees columns past the end until the row is scrolled to it", () => {
    expect(columnsPastEnd({ ...box, scrollLeft: 0 })).toBe(true);
    expect(columnsPastEnd({ ...box, scrollLeft: 199 })).toBe(false);
    expect(columnsPastEnd({ ...box, scrollLeft: 200 })).toBe(false);
  });

  it("sees none in a row that fits", () => {
    expect(
      columnsPastEnd({ scrollWidth: 1000, clientWidth: 1000, scrollLeft: 0 }),
    ).toBe(false);
  });

  it("reads a right-to-left scroll, which counts down from zero", () => {
    expect(columnsPastEnd({ ...box, scrollLeft: -100 })).toBe(true);
  });
});
