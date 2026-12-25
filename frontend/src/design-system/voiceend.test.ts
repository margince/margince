// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { wholeEnd } from "./voiceend";

const drawn = (words: string) => wholeEnd(words).replaceAll("\u00a0", "~");

describe("wholeEnd", () => {
  it.each([
    ["Waiting for a first reply.", "Waiting for a first~reply."],
    ["Call Anna", "Call~Anna"],
    ["No reply since 5 Dec", "No reply since~5~Dec"],
    ["Khách đã mở đề xuất hai lần.", "Khách đã mở đề xuất~hai~lần."],
  ])("ties a short end to what stands before it: %s", (words, tied) => {
    expect(drawn(words)).toBe(tied);
  });

  it.each([
    "Ask about the retrofitting",
    "Das Infrastrukturprojekt prüfen",
    "Reply",
    "",
  ])("leaves a long end or a single word as it is: %s", (words) => {
    expect(drawn(words)).toBe(words);
  });
});
