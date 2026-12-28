/** @vitest-environment jsdom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  act,
  cleanup,
  fireEvent,
  render,
  waitFor,
} from "@testing-library/react";
import { StrictMode } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { stubFontSet } from "./fontsloaded-testing";
import { MIN_COLUMN_WIDTH } from "./listheader";
import {
  AbsentCell,
  CellAside,
  CellGloss,
  CellStrip,
  type ListColumn,
  ListTable,
  PendingCell,
  WithheldCell,
} from "./listtable";
import { ASIDE_FLOOR_CAP } from "./listtable.floors";
import { columns, type Row, testRows } from "./listtable.testkit";

afterEach(() => {
  cleanup();
  Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  Reflect.deleteProperty(Range.prototype, "getClientRects");
});

// jsdom lays nothing out, so every text run is given the width of a long
// figure. happy-dom has no `rows` on a table section, which the walk reads.
const INK = 150;

function laidOutText(inkOf: (text: string) => number = () => INK) {
  Object.defineProperty(Range.prototype, "getBoundingClientRect", {
    configurable: true,
    value(this: Range): DOMRect {
      const width = inkOf(this.toString());
      return {
        ...{ x: 0, y: 0, top: 0, left: 0, width, height: 16 },
        ...{ right: width, bottom: 16, toJSON: () => ({}) },
      };
    },
  });
}

/** Ten pixels a character, so a long figure inks wider than a short one. */
const PER_CHARACTER = 10;

/** Drags the Value column's right edge from nothing out to `width`. */
function dragValueTo(container: HTMLElement, width: number) {
  const grip = container
    .querySelectorAll("thead th")[1]
    ?.querySelector(".lt-grip");
  if (!(grip instanceof HTMLElement)) {
    throw new Error("the Value column has no grip");
  }
  // jsdom has no pointer capture, so the grip's own calls need a stand-in.
  grip.setPointerCapture = () => undefined;
  grip.releasePointerCapture = () => undefined;
  fireEvent.pointerDown(grip, { clientX: 0, pointerId: 1 });
  fireEvent.pointerMove(grip, { clientX: width, pointerId: 1 });
  fireEvent.pointerUp(grip, { pointerId: 1 });
}

function table(
  rows: Row[],
  shown: readonly ListColumn<Row>[] = columns,
  widthsKey?: string,
) {
  return (
    <StrictMode>
      <LocaleProvider initial="en">
        <ListTable
          rows={rows}
          pending={rows.length === 0}
          columns={shown}
          rowKey={(row) => row.id}
          unit="rows"
          widthsKey={widthsKey}
        />
      </LocaleProvider>
    </StrictMode>
  );
}

function widthOfColumn(container: HTMLElement, index: number) {
  return container.querySelectorAll("col")[index]?.style.width;
}

describe("a numeric column's floor", () => {
  // Strict Mode mounts effects twice, and the rows land after the first paint,
  // as they do on every screen that fetches them.
  it("takes the widest figure from rows that arrive after the table mounts", async () => {
    laidOutText();
    const { container, rerender } = render(table([]));
    rerender(table(testRows(3)));
    // Past the 110px numeric default: the ink, then the cell's own padding.
    await waitFor(() =>
      expect(
        Number.parseFloat(widthOfColumn(container, 1) ?? ""),
      ).toBeGreaterThan(INK),
    );
  });

  // A floor set a frame late paints the new page with its figures cut short.
  it("widens the column before the rows that need it can paint", async () => {
    laidOutText();
    const { container, rerender } = render(table([]));
    rerender(table(testRows(3)));
    // The mutation observer runs as a microtask, ahead of the next frame.
    await Promise.resolve();
    expect(
      Number.parseFloat(widthOfColumn(container, 1) ?? ""),
    ).toBeGreaterThan(INK);
  });

  // A figure read before the web font lands is read in the fallback face.
  it("lets go of a figure's width once a late font draws it narrower", async () => {
    const { land } = stubFontSet();
    let ink = 2 * INK;
    laidOutText(() => ink);
    const { container } = render(table(testRows(3)));
    await waitFor(() =>
      expect(
        Number.parseFloat(widthOfColumn(container, 1) ?? ""),
      ).toBeGreaterThan(2 * INK),
    );

    ink = INK;
    act(land);

    const width = Number.parseFloat(widthOfColumn(container, 1) ?? "");
    expect(width).toBeGreaterThan(INK);
    expect(width).toBeLessThan(2 * INK);
  });

  it("lets a drag go under a figure that is no longer on screen", async () => {
    laidOutText((text) => text.length * PER_CHARACTER);
    const wide = { ...testRows(1)[0], value: 1_234_567_890_123_456 };
    const { container, rerender } = render(table([wide]));
    await waitFor(() =>
      expect(
        Number.parseFloat(widthOfColumn(container, 1) ?? ""),
      ).toBeGreaterThan(160),
    );
    rerender(table(testRows(3)));
    dragValueTo(container, 100);
    await waitFor(() => expect(widthOfColumn(container, 1)).toBe("100px"));
  });

  it("sets no floor from a cell that holds a strip", async () => {
    laidOutText();
    const strip: ListColumn<Row> = {
      key: "value",
      header: "Value",
      numeric: true,
      cell: (row) => (
        <CellStrip>
          <span>{String(row.value)}</span>
        </CellStrip>
      ),
    };
    const name: ListColumn<Row> = {
      key: "name",
      header: "Name",
      fixed: true,
      cell: (row) => row.name,
    };
    const { container } = render(table(testRows(3), [name, strip]));
    await waitFor(() => expect(widthOfColumn(container, 1)).toBe("110px"));
  });

  it("takes its floor from the figure and not from the gloss under it", async () => {
    laidOutText((text) => text.length * PER_CHARACTER);
    const glossed: ListColumn<Row> = {
      key: "value",
      header: "Value",
      numeric: true,
      cell: () => (
        <>
          <span>€9,000</span>
          <CellGloss>About US$9,876,543,210</CellGloss>
        </>
      ),
    };
    const name: ListColumn<Row> = {
      key: "name",
      header: "Name",
      fixed: true,
      cell: (row) => row.name,
    };
    const { container } = render(table(testRows(3), [name, glossed]));
    // "€9,000" inks 63px, so the column is drawn at its narrowest; the gloss
    // would ink 220px.
    await waitFor(() =>
      expect(widthOfColumn(container, 1)).toBe(`${MIN_COLUMN_WIDTH}px`),
    );
  });

  describe("with an aside before its figure", () => {
    const beside = (figure: string, aside: string): ListColumn<Row>[] => [
      { key: "name", header: "Name", fixed: true, cell: (row) => row.name },
      {
        key: "value",
        header: "Value",
        numeric: true,
        cell: () => (
          <CellAside figure={figure}>
            <span>{aside}</span>
          </CellAside>
        ),
      },
      // The last column draws no grip, and the drag below needs Value's.
      { key: "note", header: "Note", cell: () => "-" },
    ];

    it("widens the column to the figure and the whole of a short aside", async () => {
      laidOutText((text) => text.length * PER_CHARACTER);
      const { container } = render(
        table(testRows(3), beside("€9,000,000", "Ines")),
      );
      // The figure inks 100px, jsdom pads a cell 1px a side and rounding adds
      // 1px: 103px, and the aside's 40px beside it.
      await waitFor(() => expect(widthOfColumn(container, 1)).toBe("143px"));
    });

    it("raises the floor by no more than the cap for a long aside", async () => {
      laidOutText((text) => text.length * PER_CHARACTER);
      const { container } = render(
        table(testRows(3), beside("12", "Rep One, Rep Two and Rep Three")),
      );
      // The aside would ink 300px; "12" takes 23px.
      await waitFor(() =>
        expect(widthOfColumn(container, 1)).toBe(`${23 + ASIDE_FLOOR_CAP}px`),
      );
    });

    // The aside can hold a focusable control, which a narrower drag would cut.
    it("holds a drag at the figure and its aside, up to the cap", async () => {
      laidOutText((text) => text.length * PER_CHARACTER);
      const { container } = render(
        table(testRows(3), beside("€9,000,000", "Rep One, Rep Two")),
      );
      await waitFor(() =>
        expect(widthOfColumn(container, 1)).toBe(`${103 + ASIDE_FLOOR_CAP}px`),
      );
      dragValueTo(container, 60);
      await waitFor(() =>
        expect(widthOfColumn(container, 1)).toBe(`${103 + ASIDE_FLOOR_CAP}px`),
      );
    });
  });

  it("sets no floor from an empty, withheld or pending value", async () => {
    laidOutText(() => 400);
    const marks = [AbsentCell, WithheldCell, PendingCell];
    const marked: ListColumn<Row> = {
      key: "value",
      header: "Value",
      numeric: true,
      cell: (row) => {
        const Mark = marks[(row.value - 1) % marks.length];
        return Mark && <Mark />;
      },
    };
    const name: ListColumn<Row> = {
      key: "name",
      header: "Name",
      fixed: true,
      cell: (row) => row.name,
    };
    const { container } = render(table(testRows(3), [name, marked]));
    await waitFor(() =>
      expect(widthOfColumn(container, 1)).toBe(`${MIN_COLUMN_WIDTH}px`),
    );
  });
});

describe("a fitted column's width", () => {
  const signalled = (signal: string): ListColumn<Row>[] => [
    { key: "name", header: "Name", fixed: true, cell: (row) => row.name },
    { key: "signal", header: "Signal", holds: "signal", cell: () => signal },
    { key: "note", header: "Note", cell: () => "-" },
  ];

  // jsdom lays out no box, so the body is given room for the long value.
  beforeEach(() => {
    Object.defineProperty(HTMLDivElement.prototype, "clientWidth", {
      configurable: true,
      get: () => 1800,
    });
  });
  afterEach(() => {
    Reflect.deleteProperty(HTMLDivElement.prototype, "clientWidth");
  });

  // A new page or search rewrites the cells in place, with the table mounted.
  it("gives the room back once a long value is replaced by short ones", async () => {
    laidOutText((text) => text.length * PER_CHARACTER);
    const { container, rerender } = render(
      table(testRows(3), signalled("Reply owed for nine days")),
    );
    await waitFor(() =>
      expect(
        Number.parseFloat(widthOfColumn(container, 1) ?? ""),
      ).toBeGreaterThan(200),
    );

    rerender(table(testRows(3), signalled("Won")));

    // The signal's 140px least width, far under the long value's.
    await waitFor(() => expect(widthOfColumn(container, 1)).toBe("140px"));
  });

  it("keeps its width while the next page loads", async () => {
    laidOutText((text) => text.length * PER_CHARACTER);
    const shown = signalled("Reply owed for nine days");
    const { container, rerender } = render(table(testRows(3), shown));
    await waitFor(() =>
      expect(
        Number.parseFloat(widthOfColumn(container, 1) ?? ""),
      ).toBeGreaterThan(200),
    );
    const loaded = widthOfColumn(container, 1);

    rerender(table([], shown));
    // The mutation observer reads the placeholder rows as a microtask.
    await Promise.resolve();

    expect(container.querySelector("tr.lt-loading")).not.toBeNull();
    expect(widthOfColumn(container, 1)).toBe(loaded);
  });

  // A bone has no ink, and read as a value it would hold the column at 140px.
  it("takes its kind's first width while no rows have been read", () => {
    laidOutText((text) => text.length * PER_CHARACTER);
    const { container } = render(table([], signalled("Won")));
    expect(widthOfColumn(container, 1)).toBe("280px");
  });
});

describe("a list opened again", () => {
  it("loads into the widths its rows gave the last time", async () => {
    laidOutText();
    const { container, unmount } = render(
      table(testRows(3), columns, "floors-reopened"),
    );
    await waitFor(() =>
      expect(
        Number.parseFloat(widthOfColumn(container, 1) ?? ""),
      ).toBeGreaterThan(INK),
    );
    const loaded = Array.from(container.querySelectorAll("col"), (col) =>
      col.style.getPropertyValue("width"),
    );
    unmount();

    const again = render(table([], columns, "floors-reopened"));

    expect(again.container.querySelector("tr.lt-loading")).not.toBeNull();
    expect(
      Array.from(again.container.querySelectorAll("col"), (col) =>
        col.style.getPropertyValue("width"),
      ),
    ).toEqual(loaded);
  });

  it("leaves another list's widths alone", async () => {
    laidOutText();
    const { container, unmount } = render(
      table(testRows(3), columns, "floors-measured"),
    );
    await waitFor(() =>
      expect(
        Number.parseFloat(widthOfColumn(container, 1) ?? ""),
      ).toBeGreaterThan(INK),
    );
    unmount();

    const other = render(table([], columns, "floors-never-loaded"));

    // The numeric column's 110px default: no figure has been read for this list.
    expect(widthOfColumn(other.container, 1)).toBe("110px");
  });
});

/** A header inks `perCharacter()` a letter, on one line. */
function laidOutHeaders(perCharacter = () => PER_CHARACTER) {
  Object.defineProperty(Range.prototype, "getClientRects", {
    configurable: true,
    value(this: Range): DOMRect[] {
      const width = this.toString().length * perCharacter();
      return [
        {
          ...{ x: 0, y: 0, top: 0, left: 0, width, height: 16 },
          ...{ right: width, bottom: 16, toJSON: () => ({}) },
        },
      ];
    },
  });
}

describe("a header's floor", () => {
  const titled = (header: string): ListColumn<Row>[] => [
    { key: "name", header: "Name", fixed: true, cell: (row) => row.name },
    { key: "note", header, cell: () => "-" },
  ];

  it("widens a column to the whole label of its header", async () => {
    laidOutHeaders();
    const label = "Vermittelndes Partnerunternehmen";
    const { container } = render(table(testRows(1), titled(label)));
    await waitFor(() =>
      expect(
        Number.parseFloat(widthOfColumn(container, 1) ?? ""),
      ).toBeGreaterThanOrEqual(label.length * PER_CHARACTER),
    );
  });

  // A locale switch rewrites the header in place, with the table mounted.
  it("lets go of a long header's width once the header turns short", async () => {
    laidOutHeaders();
    const { container, rerender } = render(
      table(testRows(1), titled("Vermittelndes Partnerunternehmen")),
    );
    await waitFor(() =>
      expect(
        Number.parseFloat(widthOfColumn(container, 1) ?? ""),
      ).toBeGreaterThanOrEqual("Partnerunternehmen".length * PER_CHARACTER),
    );

    rerender(table(testRows(1), titled("Partner")));

    await waitFor(() => expect(widthOfColumn(container, 1)).toBe("120px"));
  });

  it("widens a column to a header word a late font draws wider", async () => {
    const { land } = stubFontSet();
    let perCharacter = PER_CHARACTER;
    laidOutHeaders(() => perCharacter);
    const word = "Partnerunternehmen";
    const { container } = render(table(testRows(1), titled(word)));
    await waitFor(() =>
      expect(
        Number.parseFloat(widthOfColumn(container, 1) ?? ""),
      ).toBeGreaterThanOrEqual(word.length * PER_CHARACTER),
    );

    perCharacter = 2 * PER_CHARACTER;
    act(land);

    expect(
      Number.parseFloat(widthOfColumn(container, 1) ?? ""),
    ).toBeGreaterThanOrEqual(word.length * perCharacter);
  });

  it("reads no header once the table is gone and a font lands", async () => {
    const { land } = stubFontSet();
    let reads = 0;
    laidOutHeaders(() => {
      reads += 1;
      return PER_CHARACTER;
    });
    const { unmount } = render(
      table(testRows(1), titled("Partnerunternehmen")),
    );
    await waitFor(() => expect(reads).toBeGreaterThan(0));

    unmount();
    reads = 0;
    land();

    expect(reads).toBe(0);
  });

  it("leaves a column whose header fits at its minimum", async () => {
    laidOutHeaders();
    const { container } = render(table(testRows(1), titled("Owner")));
    await waitFor(() => expect(widthOfColumn(container, 1)).toBe("120px"));
  });
});
