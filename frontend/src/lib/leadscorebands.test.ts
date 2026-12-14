import { describe, expect, it } from "vitest";
import { de } from "../i18n/de";
import { en } from "../i18n/en";
import { vi } from "../i18n/vi";
import {
  LEAD_HOT_MIN_SCORE,
  LEAD_SCORE_BANDS,
  leadBandOf,
} from "./leadscorebands";

describe("lead score bands", () => {
  it("keeps the floors descending and the hot view on the top floor", () => {
    const floors = LEAD_SCORE_BANDS.map((b) => Number(b.value));
    expect(floors).toEqual([80, 60, 40]);
    expect(LEAD_HOT_MIN_SCORE).toBe(LEAD_SCORE_BANDS[0].value);
  });

  it("names each band's own floor in every language", () => {
    for (const catalog of [en, de, vi]) {
      for (const band of LEAD_SCORE_BANDS) {
        const label = catalog[band.label];
        expect(label.match(/\d+/)?.[0]).toBe(band.value);
      }
    }
  });

  it("reads three, two and one bars from the floors, and none below", () => {
    expect(
      [100, 80, 79, 60, 59, 40, 39, 0].map((n) => leadBandOf(n)?.bars),
    ).toEqual([3, 3, 2, 2, 1, 1, undefined, undefined]);
  });

  it("names each band with a word in every language", () => {
    for (const catalog of [en, de, vi]) {
      for (const band of LEAD_SCORE_BANDS) {
        expect(catalog[band.word]).toBeTruthy();
      }
    }
  });
});
