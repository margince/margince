// The lead score bands, in one place. A lead score runs 0..100. The lead list
// filters on these floors and Home draws its three-bar mark from them. The deal opportunity bands are owned by the
// backend (briefs/briefscore.go), which sends the bar count.

/**
 * Lead score floors, as the `min_score` filter values. Each band names the
 * bottom of a range, not a bucket: "60+" and "80+" overlap, because that is
 * what the parameter means. Each label says its floor in every language, and
 * the test holds the two together.
 */
export const LEAD_SCORE_BANDS = [
  { value: "80", label: "lead.filterScoreHot", word: "lead.band.hot", bars: 3 },
  {
    value: "60",
    label: "lead.filterScoreWarm",
    word: "lead.band.warm",
    bars: 2,
  },
  {
    value: "40",
    label: "lead.filterScoreCool",
    word: "lead.band.cool",
    bars: 1,
  },
] as const;

/** The band a lead score falls in, or undefined below the lowest floor. */
export function leadBandOf(
  score: number,
): (typeof LEAD_SCORE_BANDS)[number] | undefined {
  return LEAD_SCORE_BANDS.find((band) => score >= Number(band.value));
}

/** The floor of the hottest lead band: the lead list's Hot quick filter narrows to it. */
export const LEAD_HOT_MIN_SCORE = LEAD_SCORE_BANDS[0].value;
