import type { FocusSignal } from "../../design-system/focuscard";
import {
  formatDateAbbrev,
  formatMoneyCompact,
  formatNumber,
} from "../../format/format";
import type { Locale, Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { Company360 } from "../../lib/company360";

type EngagementState = NonNullable<
  NonNullable<Company360["state_strip"]>["engagement"]
>["state"];

// Whose move it is, in words. The standing timeline's silence gap names the
// state with these, so one engagement reads one way across the page.
export const ENGAGEMENT_LABELS: Record<EngagementState, MessageKey> = {
  never_contacted: "co.strip.engagement.never_contacted",
  active: "co.strip.engagement.active",
  waiting_on_them: "co.strip.engagement.waiting_on_them",
  waiting_on_us: "co.strip.engagement.waiting_on_us",
  dormant: "co.strip.engagement.dormant",
};

/**
 * A median days-after-due as a sentence.
 *
 * Negative days mean they pay before the due date. "-4 days after due" is a
 * puzzle; "typically 4 days early" is the reading. The KPI slot and the
 * finance card share it, so the two cannot describe earliness differently.
 */
export function medianDaysLabel(
  median: number,
  locale: Locale,
  t: Translator,
): string {
  return median < 0
    ? t("finance.medianEarly", { days: formatNumber(Math.abs(median), locale) })
    : t("finance.medianAfterDue", { days: formatNumber(median, locale) });
}

type StripCommercial = NonNullable<
  NonNullable<Company360["state_strip"]>["commercial"]
>;

/**
 * The open deals, labelled as what they are: their summed value, never
 * "potential" and never "revenue". Unpriced when nothing on the account
 * carries a convertible figure. A €0 would claim deals worth nothing, when
 * the page in fact cannot price them.
 */
export function pipelineSignal(
  commercial: StripCommercial | null | undefined,
  {
    t,
    locale,
    zone,
  }: Readonly<{ t: Translator; locale: Locale; zone: string }>,
): FocusSignal {
  const base = { key: "pipeline", label: t("co.strip.pipeline") };
  // A null `commercial` means the caller has no deal grant. So this is the
  // reader's boundary, not an account with nothing running. "No open deals"
  // here would be a conclusion a rep acts on, made up from a permission.
  if (!commercial) {
    return { ...base, value: t("record.notShown"), absent: true };
  }
  // No open deals is not an unpriced one: nothing is running.
  if (commercial.open_count === 0) {
    return { ...base, value: t("co.strip.noOpenDeals"), absent: true };
  }
  const { open_pipeline_minor_base: value, base_currency: currency } =
    commercial;
  const stalled =
    commercial.stalled_count > 0
      ? t("co.strip.stalled", {
          count: formatNumber(commercial.stalled_count, locale),
        })
      : undefined;
  const tone = stalled ? ("warning" as const) : undefined;
  if (value == null || !currency) {
    // Open deals with no priceable figure still say how many there are. The
    // unpriced note stays beside the stalled one, because a reader told only
    // "1 stalled" cannot know nothing was priced.
    return {
      ...base,
      value: formatNumber(commercial.open_count, locale),
      detail: join(t("co.strip.unpriced"), stalled),
      tone,
    };
  }
  // A sum across currencies names its oldest rate date; a total over only
  // some open deals names its share.
  const partial = commercial.priced_count < commercial.open_count;
  const converted =
    commercial.converted_count > 0 && commercial.fx_as_of
      ? t("co.strip.convertedAsOf", {
          count: formatNumber(commercial.converted_count, locale),
          date: formatDateAbbrev(commercial.fx_as_of, locale, zone),
        })
      : undefined;
  return {
    ...base,
    value: formatMoneyCompact(value, currency, locale),
    tone,
    detail: join(
      partial
        ? t("co.strip.pricedPartly", {
            priced: formatNumber(commercial.priced_count, locale),
            total: formatNumber(commercial.open_count, locale),
          })
        : t("co.strip.openDeals", {
            count: formatNumber(commercial.open_count, locale),
          }),
      converted,
      stalled,
    ),
  };
}

// One detail line from the parts that apply. A card has room for one, and
// dropping a part because another is present loses a qualification when it
// matters most.
function join(...parts: (string | undefined)[]): string {
  return parts.filter(Boolean).join(" · ");
}
