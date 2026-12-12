import { describe, expect, it } from "vitest";
import {
  dealScoreBars,
  LEAD_HOT_MIN_SCORE,
  LEAD_SCORE_BANDS,
} from "./scorebands";

describe("score bands", () => {
  it("maps a deal composite to bars at the floors", () => {
    expect(
      [0, 0.29, 0.3, 0.49, 0.5, 0.69, 0.7, 1].map(dealScoreBars),
    ).toEqual([0, 0, 1, 1, 2, 2, 3, 3]);
  });

  it("keeps the lead floors descending and the hot view on the top floor", () => {
    const floors = LEAD_SCORE_BANDS.map((b) => Number(b.value));
    expect(floors).toEqual([80, 60, 40]);
    expect(LEAD_HOT_MIN_SCORE).toBe("80");
  });
});
