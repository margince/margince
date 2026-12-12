// The score bands, in one place. A lead score runs 0..100 and the lead list
// filters on its floors; a deal's opportunity score runs 0..1 and maps to a
// bar count. The deal floors mirror ScoreBandThreeBars, ScoreBandTwoBars and
// ScoreBandOneBar in backend/internal/compose/briefs/briefscore.go.

/**
 * Lead score floors, as the `min_score` filter values. Each band names the
 * bottom of a range, not a bucket: "60+" and "80+" overlap, because that is
 * what the parameter means.
 */
export const LEAD_SCORE_BANDS = [
  { value: "80", label: "lead.filterScoreHot" },
  { value: "60", label: "lead.filterScoreWarm" },
  { value: "40", label: "lead.filterScoreCool" },
] as const;

/** The floor of the hottest lead band: the "Hot" saved view filters on it. */
export const LEAD_HOT_MIN_SCORE = LEAD_SCORE_BANDS[0].value;

/** Deal opportunity score floors on the 0..1 composite. */
export const DEAL_SCORE_BAND_FLOORS = {
  threeBars: 0.7,
  twoBars: 0.5,
  oneBar: 0.3,
} as const;

/** Bars (0..3) for a deal's 0..1 composite score. */
export function dealScoreBars(composite: number): 0 | 1 | 2 | 3 {
  if (composite >= DEAL_SCORE_BAND_FLOORS.threeBars) return 3;
  if (composite >= DEAL_SCORE_BAND_FLOORS.twoBars) return 2;
  if (composite >= DEAL_SCORE_BAND_FLOORS.oneBar) return 1;
  return 0;
}
