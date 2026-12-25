// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { oneSentence } from "./sentences";

it("takes the first sentence and leaves the rest", () => {
  expect(oneSentence("You wrote. They read. Nobody spoke.", "first")).toEqual({
    said: "You wrote.",
    rest: "They read. Nobody spoke.",
  });
});

it("takes the last sentence and leaves what came before", () => {
  expect(oneSentence("You wrote. They read. Call them.", "last")).toEqual({
    said: "Call them.",
    rest: "You wrote. They read.",
  });
});

it("does not end a sentence at a title before a name", () => {
  expect(oneSentence("It is quiet. Write to Dr. Meyer.", "last")).toEqual({
    said: "Write to Dr. Meyer.",
    rest: "It is quiet.",
  });
});

it("does not end a sentence at an initial in a name", () => {
  expect(
    oneSentence("Nobody is contacted yet. Open with John A. Smith.", "last"),
  ).toEqual({
    said: "Open with John A. Smith.",
    rest: "Nobody is contacted yet.",
  });
});

it.each(["first", "last"] as const)(
  "never ends a sentence inside a subject after a colon, asked for the %s",
  (which) => {
    const reason = "Review whether this thread needs a follow-up: Offer v2. Q3";
    expect(oneSentence(reason, which)).toEqual({ said: reason });
  },
);

it("still splits before the colon", () => {
  expect(
    oneSentence("You replied today. Still asked: Price v2. Q3", "first"),
  ).toEqual({
    said: "You replied today.",
    rest: "Still asked: Price v2. Q3",
  });
});

it("gives one sentence no rest", () => {
  expect(oneSentence("Review the thread: Slots", "first")).toEqual({
    said: "Review the thread: Slots",
  });
});
