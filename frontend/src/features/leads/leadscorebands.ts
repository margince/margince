// The lead score bands, in one place. A lead score runs 0..100 and the lead
// list filters on these floors. The deal opportunity bands are owned by the
// backend (briefs/briefscore.go), which sends the bar count.

/**
 * Lead score floors, as the `min_score` filter values. Each band names the
 * bottom of a range, not a bucket: "60+" and "80+" overlap, because that is
 * what the parameter means. Each label says its floor in every language, and
 * the test holds the two together.
 */
export const LEAD_SCORE_BANDS = [
  { value: "80", label: "lead.filterScoreHot" },
  { value: "60", label: "lead.filterScoreWarm" },
  { value: "40", label: "lead.filterScoreCool" },
] as const;

/** The floor of the hottest lead band: the "Hot" saved view filters on it. */
export const LEAD_HOT_MIN_SCORE = LEAD_SCORE_BANDS[0].value;
