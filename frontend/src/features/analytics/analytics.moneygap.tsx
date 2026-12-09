import { CoverageNote } from "../../components/partialmark";
import { useT } from "../../i18n";
import {
  addCoverage,
  hasGap,
  type MoneyCoverage,
} from "../../lib/moneycoverage";

// The star of PartialMark for a figure a stat card holds as text. The
// footnote under the same panel says what it stands for.
export function withPartial(
  figure: string,
  coverage: MoneyCoverage | null | undefined,
): string {
  return hasGap(coverage) ? `${figure}*` : figure;
}

// The footnote under a money figure that leaves deals out: how many, and why.
// Nothing when every deal is in the figure.
export function CoverageFootnote({
  coverage,
}: Readonly<{ coverage: MoneyCoverage | null }>) {
  if (!hasGap(coverage)) {
    return null;
  }
  return (
    <span className="t-caption">
      <CoverageNote coverage={coverage} />
    </span>
  );
}

// The one note under a panel whose figures carry the star: the deals the
// starred rows leave out, summed, and why. A row that states no coverage
// carries no star, so it adds nothing here either.
export function PartialFootnote({
  coverages,
}: Readonly<{ coverages: readonly (MoneyCoverage | null)[] }>) {
  const t = useT();
  const coverage = addCoverage(
    coverages.filter((part): part is MoneyCoverage => part != null),
  );
  if (!hasGap(coverage)) {
    return null;
  }
  return (
    <p className="t-caption analytics-footnote">
      {`* ${t("coverage.partial")}: `}
      <CoverageNote coverage={coverage} />
    </p>
  );
}
