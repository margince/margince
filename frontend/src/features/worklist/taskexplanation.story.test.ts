// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { BriefSentence } from "../../components/citations";
import { storyParts } from "./taskexplanation";

const said = (
  nature: BriefSentence["nature"],
  text: string,
): BriefSentence => ({ nature, text, evidence: [] });

describe("storyParts", () => {
  it("leads with the source fact and the first next step, and folds the rest", () => {
    const first = said("fact", "The document was promised for Monday.");
    const latest = said("fact", "An updated version went out on Friday.");
    const stakes = said("assessment", "Acceptance is not confirmed yet.");
    const step = said("recommendation", "Check for a reply first.");
    const later = said("recommendation", "Then ask again.");

    const parts = storyParts([first, latest, stakes, step, later]);

    expect(parts.story).toEqual([first, step]);
    expect(parts.rest).toEqual([latest, stakes, later]);
  });

  it("leads an internal check with the fact alone, its step in the fold", () => {
    const latest = said("fact", "The close date passed on Friday.");
    const step = said("recommendation", "Write to the buyer today.");

    const parts = storyParts([latest, step], true);

    expect(parts.story).toEqual([latest]);
    expect(parts.rest).toEqual([step]);
  });

  it("reads a sentence with no nature as a fact", () => {
    const plain: BriefSentence = { text: "A reply came in.", evidence: [] };
    expect(storyParts([plain]).story).toEqual([plain]);
  });

  it("falls back to the stakes when nothing happened or is asked", () => {
    const stakes = said(
      "assessment",
      "The forecast counts it in the wrong month.",
    );
    const more = said("assessment", "The owner has not seen it.");

    const parts = storyParts([stakes, more]);

    expect(parts.story).toEqual([stakes]);
    expect(parts.rest).toEqual([more]);
  });

  it("tells no story from no explanation", () => {
    expect(storyParts([])).toEqual({ story: [], rest: [] });
  });
});
