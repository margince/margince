import "./partialmark.css";
import { AppLink } from "../design-system/applink";
import { useT } from "../i18n";
import { RATE_SHEET, useCoverageWords } from "../lib/coveragewords";
import { hasGap, type MoneyCoverage } from "../lib/moneycoverage";

// The word that marks a figure adding only the deals that convert. It stands
// beside the raw and the weighted figure alike, since both leave the deals out.
// As a star, the word moves to one footnote under the table it marks, so a
// column of figures keeps one line per row.
export function PartialMark({
  coverage,
  star = false,
}: Readonly<{ coverage: MoneyCoverage | null | undefined; star?: boolean }>) {
  const t = useT();
  if (!hasGap(coverage)) return null;
  return star ? (
    <sup className="partial-mark partial-star" title={t("coverage.partial")}>
      <span aria-hidden>*</span>
      <span className="sr-only">{t("coverage.partial")}</span>
    </sup>
  ) : (
    <span className="t-caption partial-mark"> {t("coverage.partial")}</span>
  );
}

// The two reasons a deal is left out of a figure, worded apart. The rate note
// links to the rates, the one cause a reader can fix.
export function CoverageNote({
  coverage,
}: Readonly<{ coverage: MoneyCoverage }>) {
  const { rate, value } = useCoverageWords()(coverage);
  return (
    <>
      {rate && <AppLink href={RATE_SHEET}>{rate}</AppLink>}
      {rate && value && " · "}
      {value}
    </>
  );
}
