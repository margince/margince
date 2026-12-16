// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { CircleAlert } from "lucide-react";
import { formatMoneyOrAbsent, formatNumber } from "../format/format";
import { listDay, listDayNear, listMoney } from "../format/listformat";
import { translatePlural, useLocale, useT } from "../i18n";
import { useCompanyZone } from "../lib/companyzone";
import { RATE_SHEET, useCoverageWords } from "../lib/coveragewords";
import { hasGap, type MoneyCoverage } from "../lib/moneycoverage";
import { AppLink } from "./applink";
import type { BoardMoneyColumn } from "./pipelineboard";
import { useDetailTooltip } from "./tooltip";

// What the total's tip says of the deals it leaves out.
function usePartialTip(coverage: MoneyCoverage | null | undefined) {
  const t = useT();
  const words = useCoverageWords();
  if (!hasGap(coverage)) return null;
  const reasons = Object.values(words(coverage)).filter(Boolean);
  return [t("coverage.partialTip"), ...reasons.map((r) => `${r}.`)].join(" ");
}

// A figure that leaves deals out: a warning glyph, its word spoken. The total's
// tip and the notes line say which deals and why.
function PartialMark() {
  const t = useT();
  return (
    <span className="board-col-partial">
      <CircleAlert aria-hidden="true" />
      <span className="sr-only"> {t("coverage.partial")}</span>
    </span>
  );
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
 * The day of the exchange rates the board's totals converted at, said once
 * under the board rather than in every band. Every stage reads one report, so
 * the first stage that converted names the day for all of them.
 */
export function BoardRates({
  columns,
}: Readonly<{ columns: readonly BoardMoneyColumn[] }>) {
  const t = useT();
  const { locale } = useLocale();
  // An older response names no zone for its rates; the rates day is the
  // company's, counted on its clock like every report figure.
  const companyZone = useCompanyZone();
  const converted = columns.find(
    (money) => money.asOf && !money.sumHidden && convertsMoney(money),
  );
  const zone = converted?.timezone ?? companyZone;
  // A converting stage holds a card, and the cards carry the board's clock.
  const measuredAt = converted?.deals[0]?.measuredAt;
  if (!converted?.asOf || !zone || measuredAt === undefined) {
    return null;
  }
  return (
    <p className="board-rates t-caption">
      {t("board.ratesOn", {
        date: listDayNear(converted.asOf, locale, zone, new Date(measuredAt)),
      })}
    </p>
  );
}

/**
 * Whether the bands draw a notes line. Bands line up only with the same lines,
 * so once one band has a note every band draws the line, and otherwise none.
 */
export function bandsHaveNotes<Column extends { sumHidden?: boolean }>(
  columns: readonly Column[],
  moneyFor: (column: Column) => BoardMoneyColumn | undefined,
): boolean {
  return columns.some(
    (column) => !column.sumHidden && hasGap(moneyFor(column)?.coverage),
  );
}

/**
 * A stage's money, as the band under its head: what is open and what the reader
 * can expect to win. A line under them names the deals a total left out. A
 * closed stage states what it holds instead.
 *
 * The figures are whole, as on the cards under them. The head states the
 * stage's chance, so the band draws no bar to say it a third time. The total's
 * tip says what "expected" means and the day the rates were read.
 */
export function ColumnTotals({
  money,
  label,
  notesRow,
}: Readonly<{
  money: BoardMoneyColumn;
  /** What the open figure is: the stage's open value, or the part of it a
   *  filter left, named by the caller that set the filter. */
  label: string;
  /** Whether any band on the board has a note, so this one keeps the line. */
  notesRow: boolean;
}>) {
  const t = useT();
  // An older response names no zone for its rates; the rates day is the
  // company's, counted on its clock like every report figure.
  const companyZone = useCompanyZone();
  const { locale } = useLocale();
  const whole = (minor: number | null) =>
    listMoney(minor, money.currency, locale);
  const exact = (minor: number | null) =>
    // list-format-exact: the tip states the exact figures the band rounds.
    formatMoneyOrAbsent(minor, money.currency, locale);
  const gap = hasGap(money.coverage);
  const partialTip = usePartialTip(money.coverage);
  const reportZone = money.timezone ?? companyZone;
  const { ref, trigger, tip } = useDetailTooltip<HTMLSpanElement>(
    [
      money.closed
        ? null
        : t("board.totalsTip", {
            total: exact(money.rawMinor),
            weighted: exact(money.weightedMinor),
          }),
      partialTip,
      money.asOf &&
        reportZone &&
        t("board.convertedTip", {
          date: listDay(money.asOf, locale, reportZone),
        }),
    ]
      .filter(Boolean)
      .join(" "),
  );
  return (
    <div className="board-band">
      {/* Spoken, not drawn: under the stage's name the large figure reads as
          its money, and the tip says what it sums. */}
      <span className="board-band-label sr-only">
        {money.closed ? t(CLOSED_LABEL[money.closed]) : label}
      </span>
      <span className="board-col-money" ref={ref} {...trigger}>
        {whole(money.rawMinor)}
        {gap && money.rawMinor != null && <PartialMark />}
        {tip}
      </span>
      <BandFoot money={money} figure={whole} gap={gap} />
      {notesRow && (
        <span className="board-col-notes">
          {gap && money.coverage && <GapNote coverage={money.coverage} />}
        </span>
      )}
    </div>
  );
}

const CLOSED_LABEL = { won: "board.won", lost: "board.lost" } as const;

/** The band's second line: the expected figure, or a closed stage's count of
 *  deals. */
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
        {gap && money.weightedMinor != null && <PartialMark />}
      </span>{" "}
      {t("board.expectedLabel")}
    </span>
  );
}
