import type { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
/**
 * Lead score floors, as the `min_score` filter values. Each band names the
 * bottom of a range, not a bucket: "60+" and "80+" overlap, because that is
 * what the parameter means. Each label says its floor in every language, and
 * the test holds the two together.
 */
export const LEAD_SCORE_BANDS = [
  { value: "80", label: "lead.filterScoreHot", word: "lead.band.hot" },
  {
    value: "60",
    label: "lead.filterScoreWarm",
    word: "lead.band.warm",
  },
  {
    value: "40",
    label: "lead.filterScoreCool",
    word: "lead.band.cool",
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

// The factor names the server's lead scorer writes (`GET /leads/{id}/score`):
// who the lead is, and what they did. Manual signals are neither.
const FIT_FACTORS = new Set([
  "decision_maker_title",
  "high_intent_source",
  "low_intent_source",
]);
const ENGAGEMENT_FACTORS = new Set(["reply", "meeting_held", "meeting_booked"]);

export function isFitFactor(factor: string): boolean {
  return FIT_FACTORS.has(factor);
}

export function isEngagementFactor(factor: string): boolean {
  return ENGAGEMENT_FACTORS.has(factor);
}

// The message key for one §3 factor name, falling back to the raw name for
// a factor the catalog does not know yet.
export function scoreFactorLabel(
  factor: string,
  t: ReturnType<typeof useT>,
): string {
  const key = `lead.factor.${factor}` as MessageKey;
  const label = t(key);
  return label === key ? factor : label;
}
