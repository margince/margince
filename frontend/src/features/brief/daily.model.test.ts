// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { browserZone } from "../../format/timezone";
import { type Translator, translate } from "../../i18n";
import {
  dailyDay,
  dailyQuiet,
  dailyUnreviewed,
} from "../../testing/daily.fixtures";
import { dealRow } from "../../testing/home.fixtures";
import {
  dailyFront,
  dealSaid,
  entryHeadline,
  UP_NEXT_ROWS,
} from "./daily.model";
import { buildQueue, reviewKey } from "./home.queue";

const t: Translator = (key, params) => translate("en", key, params);
const queueOf = (data: typeof dailyDay) =>
  buildQueue(data, 0, "en", browserZone());

it("leads with the review's first obligation and gives its reason", () => {
  const front = dailyFront(dailyDay, queueOf(dailyDay));
  expect(front.lead.kind).toBe("reviewed");
  if (front.lead.kind !== "reviewed") return;
  expect(reviewKey(front.lead.entry)).toBe(dailyDay.review?.first);
  expect(front.lead.why).toContain("Mara has not replied");
});

it("lists the rows after the lead once each, and the Focus round in that order", () => {
  const queue = queueOf(dailyDay);
  const front = dailyFront(dailyDay, queue);
  const leadKey = "entry" in front.lead ? front.lead.entry.key : "";
  expect(front.upNext.map((e) => e.key)).not.toContain(leadKey);
  expect(front.upNext.length).toBeLessThanOrEqual(UP_NEXT_ROWS);
  expect(front.round).toEqual([leadKey, ...front.upNext.map((e) => e.key)]);
});

it("follows the queue's own order when no review ranks the day", () => {
  const queue = queueOf(dailyUnreviewed);
  const front = dailyFront(dailyUnreviewed, queue);
  expect(front.lead).toEqual({ kind: "ordered", entry: queue[0] });
});

it("promotes nothing when the review names no first obligation", () => {
  expect(dailyFront(dailyQuiet, queueOf(dailyQuiet)).lead.kind).toBe("quiet");
});

it("lets the reviewed row's advice go when the row has left the queue", () => {
  const queue = queueOf(dailyDay).filter(
    (entry) => reviewKey(entry) !== dailyDay.review?.first,
  );
  const front = dailyFront(dailyDay, queue);
  expect(front.lead).toEqual({ kind: "ordered", entry: queue[0] });
});

it("sets a mail step in Margince's voice and a bare record name in the reader's", () => {
  const write = dealRow("a", "act_now", {
    action: { kind: "email", label: { verb: "Write", object: "Ana" } },
  });
  const plain = dealRow("b", "review", { action: undefined });
  expect(
    entryHeadline({ kind: "deal", key: "deal:a", deal: write }, t, "en"),
  ).toEqual({ text: "Write to Ana", voice: true });
  expect(
    entryHeadline({ kind: "deal", key: "deal:b", deal: plain }, t, "en"),
  ).toEqual({ text: plain.name, voice: false });
});

it("keeps the buyer's quoted words out of Margince's voice", () => {
  const quoted = dealRow("a", "act_now", {
    source: {
      kind: "request",
      ref: { type: "activity", id: "m" },
      email_excerpt: "Can we move the start to February?",
    },
  });
  expect(dealSaid(quoted, t)?.voice).toBe(false);
  expect(dealSaid(dealRow("b", "act_now"), t)?.voice).toBe(true);
});
