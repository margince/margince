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

it("gives one sentence no rest", () => {
  expect(oneSentence("Review the thread: Slots", "first")).toEqual({
    said: "Review the thread: Slots",
  });
});
