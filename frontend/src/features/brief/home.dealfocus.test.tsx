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
import { DealFocus } from "./home.dealfocus";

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

function show(deal: HomeDealRow) {
  stubApi({ "GET /me": () => jsonResponse(me) });
  render(
    <DealFocus
      entry={{
        kind: "deal",
        key: "deal:d1",
        deal,
        task: {
          ...taskRow("t1", TITLE),
          owner: { kind: "user", id: me.user.id, label: "Sam" },
        },
      }}
      mailed={false}
      onDial={() => {}}
      onOpenTask={() => {}}
    />,
  );
}

const why = () => document.querySelector(".worklist-why-plain");

it("says the task once, in the step, and keeps where it came from", async () => {
  show(cited());
  await waitFor(() =>
    expect(document.querySelector(".task-home-title")?.textContent).toContain(
      wholeEnd(TITLE),
    ),
  );
  expect(screen.getAllByText(TITLE)).toHaveLength(1);
  expect(why()?.querySelector("[data-voice]")).toBeNull();
  expect(why()?.querySelector(".t-caption")).not.toBeNull();
});

it("draws no reason heading with nothing under it", async () => {
  const sentence = {
    made_at: "2026-08-31T06:42:00Z",
    made_by: "rule" as const,
    text: "",
  };
  show(cited({ sentence, source: { kind: "none" } }));
  await waitFor(() => expect(screen.getAllByText(TITLE)).toHaveLength(1));
  expect(why()).toBeNull();
});

it("keeps what the reason says besides the task", async () => {
  const text = "The buyer meets the board at noon.";
  show(
    cited({
      sentence: { made_at: "2026-08-31T06:42:00Z", made_by: "model", text },
    }),
  );
  await waitFor(() => expect(screen.getAllByText(TITLE)).toHaveLength(1));
  expect(why()?.textContent).toContain(en["worklist.why.title"]);
  expect(screen.getByText(text).closest("[data-voice]")).not.toBeNull();
  expect(why()?.textContent).not.toContain(TITLE);
});

it("keeps the sentence of a row that cites something other than its task", async () => {
  const deal = cited({ source: { kind: "none" } });
  show(deal);
  expect(await screen.findByText(deal.sentence.text)).toBeTruthy();
});
