import type { components } from "../../api/schema";
import type { FocusSignal } from "../../design-system/focuscard";
import type { ReadingTone } from "../../design-system/readingtone";
import { activityDay } from "../../format/activitywhen";
import { formatDateAbbrev, formatNumber } from "../../format/format";
import type { Locale, Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import { daysAgo } from "./company360health";

type Company360 = components["schemas"]["Company360"];

/**
 * The last contact with the account, as days since it happened and what it
 * was. The server picks it (`last_contact`), so this signal and the timeline's
 * last-contact stop name the same activity. `tone` is the relationship
 * rating's, so the date is never louder or calmer than the rating read from
 * the same exchanges.
 */
export function lastTouchSignal(
  view: Company360,
  withheld: boolean,
  tone: ReadingTone | undefined,
  {
    t,
    locale,
    zone,
  }: Readonly<{ t: Translator; locale: Locale; zone: string }>,
): FocusSignal {
  const base = { key: "lastContact", label: t("co.strip.lastTouch") };
  if (withheld) {
    return { ...base, value: t("record.notShown"), absent: true };
  }
  const last = view.last_contact;
  if (!last) {
    return { ...base, value: t("co.strip.lastTouch.never"), absent: true };
  }
  const at = last.at;
  const precision = last.occurred_precision;
  const days = daysAgo({ at, precision }, view.as_of, zone);
  const day = activityDay(at, precision, locale, zone, formatDateAbbrev);
  return {
    ...base,
    tone,
    value:
      days === undefined
        ? t("co.strip.lastTouch.today")
        : t("co.strip.lastTouch.ago", { count: formatNumber(days, locale) }),
    detail: `${t(labelFor(LAST_CONTACT_KIND, last.kind))} · ${day}`,
  };
}

const LAST_CONTACT_KIND = {
  email: "co.spine.kind.email",
  call: "co.spine.kind.call",
  meeting: "co.spine.kind.meeting",
  message: "co.spine.kind.message",
} as const satisfies Record<
  NonNullable<Company360["last_contact"]>["kind"],
  MessageKey
>;
