/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { wholeEnd } from "../../design-system/voiceend";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { dealRow, taskRow } from "../../testing/home.fixtures";
import { meFixture, WRITES_RECORDS } from "../../testing/mefixture";
import { DealFocus, DealMore } from "./home.dealfocus";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const me = meFixture({ rowScope: "all", allow: WRITES_RECORDS });
const TITLE = "Follow up on the price";

const cited = (over: Partial<HomeDealRow> = {}) =>
  dealRow("d1", "act_now", {
    source: {
      kind: "task",
      task_title: TITLE,
      ref: { type: "activity", id: "t1" },
    },
    action: {
      kind: "open_task",
      task_id: "t1",
      label: { verb: "Open", object: "task" },
    },
    ...over,
  });

function show(deal: HomeDealRow, mailed = false, known = Promise.resolve()) {
  stubApi({ "GET /me": () => known.then(() => jsonResponse(me)) });
  const entry = {
    kind: "deal",
    key: "deal:d1",
    deal,
    task: {
      ...taskRow("t1", TITLE),
      owner: { kind: "user", id: me.user.id, label: "Sam" },
    },
  } as const;
  render(
    <>
      <DealFocus
        entry={entry}
        mailed={mailed}
        onDial={() => {}}
        onOpenTask={() => {}}
      />
      <DealMore entry={entry} mailed={mailed} />
    </>,
  );
}

const fold = () =>
  screen.getByText(en["home.pane.why"]).closest<HTMLElement>("details");
const bubblesOnFace = () =>
  [...document.querySelectorAll("[data-voice]")].filter(
    (bubble) => !bubble.closest("details"),
  );

it("heads the pane with the deal and says the task once, as the one bubble", async () => {
  let readerKnown = () => {};
  show(
    cited(),
    false,
    new Promise((resolve) => {
      readerKnown = resolve;
    }),
  );
  const heading = await screen.findByRole("heading", { level: 2 });
  expect(heading.textContent).toBe("Deal d1");
  const saysItOnce = () => {
    expect(bubblesOnFace()).toHaveLength(1);
    expect(document.body.textContent?.split(wholeEnd(TITLE))).toHaveLength(2);
  };
  // Before the reader is known the deal says it, and then their own task does.
  saysItOnce();
  readerKnown();
  await screen.findByText(en["task.type.label"]);
  saysItOnce();
});

it("draws the facts and the reasons once while a mail holds the pane", async () => {
  show(cited(), true);
  await screen.findByText(en["home.pane.why"]);
  expect(screen.getAllByText(en["home.pane.why"])).toHaveLength(1);
  expect(document.querySelectorAll(".work-detail-facts")).toHaveLength(1);
});

it("offers no fold with nothing in it", async () => {
  const sentence = {
    made_at: "2026-08-31T06:42:00Z",
    made_by: "rule" as const,
    text: "",
  };
  show(cited({ sentence, source: { kind: "none" } }), true);
  await screen.findByRole("heading", { level: 2 });
  expect(screen.queryByText(en["home.pane.why"])).toBeNull();
});

it("folds what the reason says besides the task", async () => {
  const text = "The buyer meets the board at noon.";
  show(
    cited({
      sentence: { made_at: "2026-08-31T06:42:00Z", made_by: "model", text },
    }),
  );
  await waitFor(() => expect(screen.getAllByText(TITLE)).toHaveLength(1));
  await screen.findByText(en["home.pane.why"]);
  expect(fold()?.contains(screen.getByText(text))).toBe(true);
  expect(screen.getByText(text).closest("[data-voice]")).not.toBeNull();
  expect(bubblesOnFace()).toHaveLength(1);
});

it("keeps the sentence of a row that cites something other than its task", async () => {
  const deal = cited({ source: { kind: "none" } });
  show(deal);
  expect(await screen.findByText(deal.sentence.text)).toBeTruthy();
});
