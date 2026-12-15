// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { AppLink } from "../design-system/applink";
import { Badge, Button, EmptyState } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { formatNumber } from "../format/format";
import { type PluralBase, useLocale, usePlural, useT } from "../i18n";
import { useCan, useCanWrite } from "../lib/capability";
import { navigate, routeHash } from "../lib/router";
import { settingsHref } from "../lib/settingsrouting";
import { CardRow, OUTCOMES } from "./vcardimport.card";
import "./vcardimport.css";

type VCardReport = components["schemas"]["VCardImportReport"];
type VCardResult = components["schemas"]["VCardImportResult"];

/** Moves focus to an answer's head as it lands, so a screen reader reads it.
 * Kept at module scope: a stable callback runs once per mount, never per render. */
export function takeAnswerFocus(head: HTMLElement | null) {
  head?.focus();
}

/** Every card appears, in the file's order, including the ones nothing was
 * written for: a file half-ignored under a success message hides who is missing. */
export function VCardImportReport({
  report,
  machineRead,
}: Readonly<{
  report: VCardReport;
  // The cards came from a photo a model read, not from their owner's vCard.
  machineRead: boolean;
}>) {
  const cards = report.results ?? [];
  if (cards.length === 0) {
    return <NoCards />;
  }
  return (
    <div className="vcard-import-result">
      <StagedForReview
        count={report.staged_for_review ?? 0}
        machineRead={machineRead}
      />
      <div>
        <ReportSummary cards={cards} />
        <ul className="vcard-import-report" data-testid="vcard-import-report">
          {cards.map((card) => (
            <CardRow key={card.index} card={card} />
          ))}
        </ul>
      </div>
    </div>
  );
}

/** One line of counts: the cards read, then each outcome that occurred. */
function ReportSummary({ cards }: Readonly<{ cards: readonly VCardResult[] }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const counted = (base: PluralBase, count: number) =>
    plural(base, count, { count: formatNumber(count, locale) });
  return (
    <p
      className="vcard-import-summary vcard-import-landing"
      data-testid="vcard-import-summary"
      role="status"
      tabIndex={-1}
      ref={takeAnswerFocus}
    >
      <span className="t-name t-num">
        {counted("vcardImport.total", cards.length)}
      </span>
      {Object.entries(OUTCOMES).map(([outcome, { count: base, tone }]) => {
        const count = cards.filter((card) => card.outcome === outcome).length;
        if (count === 0) return null;
        return (
          <Badge key={outcome} job="status" tone={tone}>
            {counted(base, count)}
          </Badge>
        );
      })}
    </p>
  );
}

/** StagedForReview says how many cards wait for an answer in the Worklist, and
 * opens it. A card nobody answers expires there after 30 days. */
function StagedForReview({
  count,
  machineRead,
}: Readonly<{ count: number; machineRead: boolean }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  if (count === 0) return null;
  return (
    <div data-testid="vcard-import-staged">
      <Callout
        tone={machineRead ? "ai" : "info"}
        kind="outcome"
        title={plural("vcardImport.staged", count, {
          count: formatNumber(count, locale),
        })}
        actions={
          <Button
            type="button"
            onClick={() => navigate({ screen: "worklist" })}
          >
            {t("vcardImport.staged.open")}
          </Button>
        }
      >
        {t("vcardImport.staged.expiry")}
      </Callout>
    </div>
  );
}

/** A file that held no card, with where a spreadsheet goes instead for a seat
 * that may run the CSV import. */
function NoCards() {
  const t = useT();
  const mayStart = useCanWrite("import_run", "create");
  const mayAdvance = useCan("import_run", "update");
  const mayImport = mayStart && mayAdvance;
  return (
    <div
      data-testid="vcard-import-none"
      className="vcard-import-landing"
      tabIndex={-1}
      ref={takeAnswerFocus}
    >
      <EmptyState>
        {t("vcardImport.noCards")}
        {mayImport && (
          <>
            {" "}
            <AppLink href={routeHash(settingsHref("import"))}>
              {t("vcardImport.csvImport")}
            </AppLink>
          </>
        )}
      </EmptyState>
    </div>
  );
}
