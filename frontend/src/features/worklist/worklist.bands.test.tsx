// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  day,
  renderWorklist,
  row,
  stub,
  stubWalk,
} from "../../testing/worklist.testkit";

// Today's headings: the bands the server ranked the rows in, in its order.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// By role rather than by text: "Review" is also a verb on a row.
const headings = () =>
  screen.getAllByRole("heading", { level: 3 }).map((node) => node.textContent);

const titles = () =>
  [...document.querySelectorAll(".work-row-title")].map(
    (node) => node.textContent,
  );

it("draws a band that holds rows, and nothing for an empty one", async () => {
  stub(
    day({
      bands: [
        { band: "now", shown: 0 },
        { band: "build_pipeline", shown: 0 },
        { band: "keep_momentum", shown: 1 },
      ],
      queue: [row({ title: "Send the quote", band: "keep_momentum" })],
    }),
  );
  renderWorklist("en");

  await screen.findByText("Send the quote");
  expect(headings()).toContain(en["worklist.band.keep_momentum"]);
  expect(headings()).not.toContain(en["worklist.band.now"]);
  expect(headings()).not.toContain(en["worklist.band.build_pipeline"]);
});

// The page never re-sorts, so where the declared bands and the rows disagree
// the rows win.
it("follows the queue where the declared order disagrees", async () => {
  stub(
    day({
      bands: [
        { band: "now", shown: 1 },
        { band: "review", shown: 1 },
      ],
      queue: [
        row({ id: "first", title: "A duplicate to judge", band: "review" }),
        row({ id: "second", title: "A buyer waiting", band: "now" }),
      ],
    }),
  );
  renderWorklist("en");

  await screen.findByText("A buyer waiting");
  expect(titles()).toEqual(["A duplicate to judge", "A buyer waiting"]);
  expect(headings().slice(0, 2)).toEqual(["Review", "Now"]);
});

describe("a page that loads only appends", () => {
  async function loadSecondPage(second: ReturnType<typeof row>[]) {
    vi.stubGlobal("IntersectionObserver", undefined);
    stubWalk([
      day({
        queue: [
          row({ id: "a", title: "Call the buyer", band: "now" }),
          row({ id: "b", title: "Send the quote", band: "keep_momentum" }),
        ],
        next_cursor: "page-2",
      }),
      day({ queue: second }),
    ]);
    renderWorklist("en");
    await screen.findByText("Send the quote");
    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: en["list.loadMore"] }));
    await screen.findByText(second[0].title ?? "");
  }

  it("draws the rows past the ranking last, under their own heading", async () => {
    await loadSecondPage([
      row({ id: "c", title: "An older overdue task", band: "more" }),
    ]);
    expect(titles()).toEqual([
      "Call the buyer",
      "Send the quote",
      "An older overdue task",
    ]);
    expect(headings().slice(0, 3)).toEqual([
      "Now",
      en["worklist.band.keep_momentum"],
      en["worklist.band.more"],
    ]);
  });

  // A frozen walk re-reads each row's facts, so a later page can still name a
  // band drawn above.
  it("never moves a drawn row for a band a later page names again", async () => {
    await loadSecondPage([
      row({ id: "c", title: "Became urgent", band: "now" }),
    ]);
    expect(titles()).toEqual([
      "Call the buyer",
      "Send the quote",
      "Became urgent",
    ]);
  });
});

it("draws rows a server sent with no band last, not dropped", async () => {
  stub(
    day({
      queue: [
        row({ id: "one", title: "No band", band: undefined }),
        row({ id: "two", title: "A buyer waiting", band: "now" }),
      ],
    }),
  );
  renderWorklist("en");

  await screen.findByText("No band");
  expect(titles()).toEqual(["A buyer waiting", "No band"]);
});
