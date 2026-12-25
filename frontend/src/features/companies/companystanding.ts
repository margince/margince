import {
  HEALTH_DIMENSION_LABEL,
  HEALTH_RATING_LABEL,
  worstOf,
} from "../../components/companylookups";
import {
  type HealthRating,
  type ReadingTone,
  ratingTone,
} from "../../design-system/readingtone";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";

/** One of the three health dimensions, as the page has rated it. `reason` is
 *  already in the reader's words; absent with no rating. */
export type RatedDimension = Readonly<{
  key: "relationship" | "commercial" | "payment";
  rating?: HealthRating;
  reason?: string;
}>;

export type CompanyVerdict = Readonly<{
  word: MessageKey;
  tone: ReadingTone;
  sentence?: string;
  // The sentence says nothing is recorded, which is not Margince speaking.
  absent?: boolean;
  // The rated dimension the word is, when a rating made the call.
  dimension?: RatedDimension["key"];
}>;

// One rating alone is that dimension's word, not the account's.
const RATED_FOR_A_CALL = 2;

/**
 * The account's call: the worst rated dimension's word, never an average, and
 * that dimension's reason as the sentence. Below RATED_FOR_A_CALL ratings it
 * reads the account's activity, or as unrated; the rows still show the one
 * rating. What is owed is the Focus card's step, never the sentence.
 */
export function companyVerdict({
  dimensions,
  withheld,
  unrated,
}: Readonly<{
  dimensions: readonly RatedDimension[];
  // The health section was not shown to this reader, which is not the same
  // fact as nothing rated yet.
  withheld: boolean;
  // The account's activity, read when nobody has rated it.
  unrated?: CompanyVerdict;
}>): CompanyVerdict {
  const worst = worstOf(dimensions);
  const overall = worst.rated >= RATED_FOR_A_CALL ? worst.overall : undefined;
  if (!overall && !withheld && unrated) {
    return unrated;
  }
  if (!overall) {
    return {
      word: withheld ? "record.notShown" : "standing.notAssessed",
      tone: "neutral",
    };
  }
  const named = dimensions.find((dimension) => dimension.rating === overall);
  return {
    word: labelFor(HEALTH_RATING_LABEL, overall),
    tone: ratingTone(overall),
    sentence: named?.reason,
    dimension: named?.key,
  };
}

export type CompanyDimRow = Readonly<{
  key: RatedDimension["key"];
  label: MessageKey;
  value: MessageKey;
  sub?: string;
  tone: ReadingTone;
}>;

/** The three rows beside the ring, in the ring's own order, so a dot and its
 *  arc always share a colour. */
export function companyDimRows(
  dimensions: readonly RatedDimension[],
  withheld: boolean,
): CompanyDimRow[] {
  return dimensions.map((dimension) => ({
    key: dimension.key,
    label: HEALTH_DIMENSION_LABEL[dimension.key],
    value: dimension.rating
      ? labelFor(HEALTH_RATING_LABEL, dimension.rating)
      : withheld
        ? "record.notShown"
        : "standing.notAssessed",
    sub: dimension.rating ? dimension.reason : undefined,
    tone: ratingTone(dimension.rating),
  }));
}
