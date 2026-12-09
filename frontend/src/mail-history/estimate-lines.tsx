import type { components } from "../api/schema";
import { formatMoney, formatNumber } from "../format/format";
import { type Locale, useLocale, usePlural, useT } from "../i18n";

// The contract leaves `currency` optional and pins v1 estimates to USD minor
// units, so USD is the fallback. onboarding-backread.tsx names it the same way.
const FALLBACK_CURRENCY = "USD";

// Null for a total that rounded to zero: the server sends whole minor units,
// so that total can hide any real rate and no bound can be stated for it.
export function perThousand(
  costMinor: number,
  messages: number,
  currency: string,
  locale: Locale,
  t: ReturnType<typeof useT>,
): string | null {
  if (costMinor < 1) return null;
  const rateMinor = Math.round(
    // money-scale-exempt: a rate per 1,000 emails, not a currency scale.
    (costMinor * 1000) / messages,
  );
  if (rateMinor < 1) {
    return t("backfill.estimateRateUnder", {
      rate: formatMoney(1, currency, locale),
    });
  }
  return t("backfill.estimateRate", {
    rate: formatMoney(rateMinor, currency, locale),
  });
}

/** The count, the AI cost and their caveats, for any import's consent surface. */
export function EstimateLines({
  preview,
}: {
  preview: components["schemas"]["BackfillPreview"] | undefined;
}) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const costMinor = preview?.estimated_cost_minor;
  // The server sends whole cents, so a rate under one cent per 1,000 emails
  // reads "under" and never a flat zero.
  const rate =
    preview &&
    costMinor !== undefined &&
    typeof preview.estimated_messages === "number" &&
    preview.estimated_messages > 0
      ? perThousand(
          costMinor,
          preview.estimated_messages,
          preview.currency ?? FALLBACK_CURRENCY,
          locale,
          t,
        )
      : null;
  return (
    <>
      {/* The count is its own line and its own condition. `estimated_messages`
          is required on the wire, so an answer without it is a server too old
          to send one or a response nothing routed: and the scope sentence
          above is still true in both cases, which is the whole reason the
          window leads. Rendering a count nobody produced is how `~undefined`
          reaches a consent surface. */}
      {typeof preview?.estimated_messages === "number" && (
        <p className="t-caption">
          {/* Selected on the raw count and printed with the formatted one: a
              mailbox with a single message in the window is a real answer, and
              "1 messages" is the sentence a reader trusts least. */}
          {plural(
            preview.estimate_is_floor
              ? "backfill.estimateMessagesAtLeast"
              : "backfill.estimateMessagesExact",
            preview.estimated_messages,
            { count: formatNumber(preview.estimated_messages, locale) },
          )}
        </p>
      )}
      {preview?.folders && preview.folders.length > 0 && (
        <p className="t-caption">
          {t("backfill.estimateFolders", {
            folders: preview.folders
              .map(
                (folder) =>
                  `${folder.name} (${formatNumber(folder.count, locale)})`,
              )
              .join(", "),
          })}
        </p>
      )}
      {preview && costMinor !== undefined && (
        <p className="t-caption">
          {t("backfill.estimateCost", {
            cost: formatMoney(
              costMinor,
              preview.currency ?? FALLBACK_CURRENCY,
              locale,
            ),
          })}
        </p>
      )}
      {rate && <p className="t-caption">{rate}</p>}
      {preview?.estimate_is_floor && costMinor !== undefined && (
        <p className="t-caption">{t("backfill.costFloorNote")}</p>
      )}
      <p className="t-caption">{t("backfill.estimateNote")}</p>
    </>
  );
}
