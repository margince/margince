// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  formatDate,
  formatDayMonth,
  formatMoneyOrAbsent,
  formatMoneyWhole,
  formatNumber,
  MONEY_ABSENT,
} from "../format/format";
import { formatMoneyOrWord } from "../format/moneyword";
import { translatePlural, useLocale, useT } from "../i18n";
import { useCompanyZone } from "../lib/companyzone";
import { RATE_SHEET, useCoverageWords } from "../lib/coveragewords";
import { hasGap, type MoneyCoverage } from "../lib/moneycoverage";
import { AppLink } from "./applink";
import type { BoardMoneyColumn } from "./pipelineboard";
import { Meter } from "./readings";
import { useDetailTooltip } from "./tooltip";

// What the total's tip says of the deals it leaves out.
function usePartialTip(coverage: MoneyCoverage | null | undefined) {
  const t = useT();
  const words = useCoverageWords();
  if (!hasGap(coverage)) return null;
  const reasons = Object.values(words(coverage)).filter(Boolean);
  return [t("coverage.partialTip"), ...reasons.map((r) => `${r}.`)].join(" ");
}

// The two reasons, worded apart. A missing rate links to the rate sheet.
function GapNote({ coverage }: Readonly<{ coverage: MoneyCoverage }>) {
  const { rate, value } = useCoverageWords()(coverage);
  return (
    <span>
      {rate && <AppLink href={RATE_SHEET}>{rate}</AppLink>}
      {rate && value && " · "}
      {value}
    </span>
  );
}

/**
 * Whether a stage's total converted any deal's money into the report's
 * currency. Only then is the exchange-rate day worth a line: a board in one
 * currency converts nothing. Read off the loaded cards, so a deal paged out of
 * view can leave the line off while the total's tip still names the day.
 */
function convertsMoney(money: BoardMoneyColumn): boolean {
  return money.deals.some(
    (deal) => deal.currency != null && deal.currency !== money.currency,
  );
}

/**
 * A stage's money, as the band under its head. It shows what is open, the
 * share of that the reader can expect to win, and one line of notes. A closed stage
 * states what it holds instead, and its bar is full or empty.
 *
 * The figures are whole, as on the cards under them. The probability and what
 * the notes stand for are in the total's tip.
 */
export function ColumnTotals({
  money,
  label,
}: Readonly<{
  money: BoardMoneyColumn;
  /** What the open figure is: the stage's open value, or the part of it a
   *  filter left, named by the caller that set the filter. */
  label: string;
}>) {
  const t = useT();
  // An older response names no zone for its rates; the rates day is the
  // company's, counted on its clock like every report figure.
  const companyZone = useCompanyZone();
  const { locale } = useLocale();
  const whole = (minor: number | null) =>
    formatMoneyOrWord(
      minor,
      money.currency,
      locale,
      MONEY_ABSENT,
      formatMoneyWhole,
    );
  const gap = hasGap(money.coverage);
  const partialTip = usePartialTip(money.coverage);
  const reportZone = money.timezone ?? companyZone;
  const rates =
    money.asOf && reportZone && convertsMoney(money)
      ? { at: money.asOf, zone: reportZone }
      : null;
  const { ref, trigger, tip } = useDetailTooltip<HTMLSpanElement>(
    [
      money.closed
        ? null
        : t("board.totalsTip", {
            total: formatMoneyOrAbsent(money.rawMinor, money.currency, locale),
            weighted: formatMoneyOrAbsent(
              money.weightedMinor,
              money.currency,
              locale,
            ),
          }),
      partialTip,
      money.asOf &&
        reportZone &&
        t("board.convertedTip", {
          date: formatDate(money.asOf, locale, reportZone),
        }),
    ]
      .filter(Boolean)
      .join(" "),
  );
  return (
    <div className="board-band">
      <span className="board-band-label">
        {money.closed ? t(CLOSED_LABEL[money.closed]) : label}
      </span>
      <span className="board-col-money" ref={ref} {...trigger}>
        {whole(money.rawMinor)}
        {gap && money.rawMinor != null && (
          <span className="board-col-partial"> {t("coverage.partial")}</span>
        )}
        {tip}
      </span>
      <BandMeter money={money} />
      <BandFoot money={money} figure={whole} gap={gap} />
      {/* Always drawn, empty or not, so every band on the board is one height. */}
      <span className="board-col-notes">
        {gap && money.coverage && <GapNote coverage={money.coverage} />}
        {rates && (
          <span>
            {t("board.ratesOn", {
              date: formatDayMonth(rates.at, locale, rates.zone),
            })}
          </span>
        )}
      </span>
    </div>
  );
}

const CLOSED_LABEL = { won: "board.won", lost: "board.lost" } as const;

/** What the band's bar adds up to: the expected figure, or a closed stage's
 *  count of deals. */
function BandFoot({
  money,
  figure,
  gap,
}: Readonly<{
  money: BoardMoneyColumn;
  figure: (minor: number | null) => string;
  gap: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  if (money.closed) {
    const count = money.count ?? money.deals.length;
    return (
      <span className="board-band-foot">
        {translatePlural(
          locale,
          money.closed === "won" ? "board.wonCount" : "board.lostCount",
          count,
          { count: formatNumber(count, locale) },
        )}
      </span>
    );
  }
  return (
    <span className="board-band-foot">
      <span className="board-col-weighted-figure">
        {figure(money.weightedMinor)}
      </span>{" "}
      {t("board.expectedLabel")}
      {gap && money.weightedMinor != null && (
        <span className="board-col-partial"> {t("coverage.partial")}</span>
      )}
    </span>
  );
}

/**
 * The band's bar: the expected share of the open value. A won stage is all
 * landed and a lost one none of it. The bar repeats the figures beside it, so
 * it stays out of the accessible tree; a missing figure draws no part.
 */
function BandMeter({ money }: Readonly<{ money: BoardMoneyColumn }>) {
  const t = useT();
  const label = t("board.expectedShare");
  if (money.closed) {
    return (
      <div aria-hidden="true">
        <Meter
          dense
          value={money.closed === "won" ? 1 : 0}
          max={1}
          part={money.closed === "won" ? 1 : 0}
          label={label}
        />
      </div>
    );
  }
  if (!money.rawMinor || money.weightedMinor == null) {
    return (
      <div aria-hidden="true">
        <Meter dense flat value={0} max={1} label={label} />
      </div>
    );
  }
  return (
    <div aria-hidden="true">
      <Meter
        dense
        value={money.rawMinor}
        max={money.rawMinor}
        part={money.weightedMinor}
        label={label}
      />
    </div>
  );
}
