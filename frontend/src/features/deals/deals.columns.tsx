import type { ReactNode } from "react";
import { ArchivedBadge } from "../../components/archivedbadge";
import { dealSignalFacts, toBoardDeal } from "../../components/boarddeal";
import { DealStatusBadge } from "../../components/dealstatusbadge";
import { EntityRef, type OwnerNaming } from "../../components/entityref";
import {
  ownerColumn,
  signalColumn,
  tagsColumn,
} from "../../components/recordlist";
import { CellStack } from "../../design-system/cellstack";
import { DealSignalBadge } from "../../design-system/dealcard";
import {
  AbsentCell,
  CellGloss,
  CellStrip,
  type ListColumn,
  ListName,
  PendingCell,
  WithheldCell,
} from "../../design-system/listtable";
import type { BoardMoneyColumn } from "../../design-system/pipelineboard";
import { StatusBadge } from "../../design-system/statusbadge";
import { dealOutcomeKind } from "../../format/dealstatus";
import { formatPercent } from "../../format/format";
import { listDay, listMoney } from "../../format/listformat";
import type { Locale, useT } from "../../i18n";
import { closeDayOf } from "../../lib/closeday";
import { dealAmountWithheld } from "../../lib/dealamount";
import type { StageTotals } from "../../lib/deals.queries";
import { dealRowSignal, overdueSignal } from "../../lib/dealsignal";
import { inPositionOrder } from "../../lib/pipelines.queries";
import { lastActivityMoment } from "../../lib/rowsignal";
import type { CompanyNaming } from "./dealcompanymarks";
import { lastMailColumn } from "./dealmailaside";
import type { Deal, Stage } from "./deals";

export function buildColumns(
  stages: Stage[],
  deals: Deal[],
  totals: Map<string, StageTotals>,
  naming: CompanyNaming,
  // What to say where a stage total would go when the totals query was not
  // asked at all (see measuresTheSamePopulation). Undefined when totals are in
  // play, which is the ordinary case.
  totalsWithheld?: string,
  owners?: OwnerNaming,
  uncounted: ReadonlySet<string> = new Set(),
  ownerPhotos?: ReadonlyMap<string, string>,
  // Why a card's deal has its probability, shown on hover over its ring.
  probabilityReason?: (deal: Deal, stageName: string) => string | undefined,
): BoardMoneyColumn[] {
  return inPositionOrder(stages).map((stage) => {
    const stageDeals = deals.filter((deal) => deal.stage_id === stage.id);
    const stageTotals = totals.get(stage.id);
    return {
      stage: stage.id,
      label: stage.name,
      probabilityPct: stage.win_probability,
      closed: stage.semantic === "open" ? undefined : stage.semantic,
      // No totals row yet: the report is still in flight, or this stage was
      // not in it. Either way the figure is unknown rather than zero, and the
      // column draws it as absent while still stating the count below.
      rawMinor: stageTotals?.baseMinor ?? null,
      weightedMinor: stageTotals?.weightedBaseMinor ?? null,
      currency: stageTotals?.currency ?? null,
      deals: stageDeals.map((deal) => ({
        ...toBoardDeal(deal, naming, owners, ownerPhotos),
        probabilityReason: probabilityReason?.(deal, stage.name),
      })),
      count: columnCount(
        stageTotals,
        uncounted.has(stage.id) ? null : stageDeals.length,
      ),
      asOf: stageTotals?.asOf ?? null,
      timezone: stageTotals?.timezone ?? null,
      coverage: stageTotals?.coverage ?? null,
      sumHidden: totalsWithheld !== undefined,
      sumHiddenReason: totalsWithheld,
    };
  });
}

// The report's count over every matching deal. While the report is pending,
// withheld or refused, the loaded cards count; before a first read, none do.
function columnCount<Loaded extends number | null>(
  stageTotals: StageTotals | undefined,
  loaded: Loaded,
): number | Loaded {
  return stageTotals?.count ?? loaded;
}

export function boardDealCount(
  stages: readonly Stage[],
  totals: Map<string, StageTotals> | null | undefined,
  deals: readonly Deal[],
): number {
  return stages.reduce(
    (sum, stage) =>
      sum +
      columnCount(
        totals?.get(stage.id),
        deals.filter((deal) => deal.stage_id === stage.id).length,
      ),
    0,
  );
}

/**
 * One of a deal's company references, as a table cell.
 *
 * A withheld one is a null the wire names in `masked_fields`: a refusal, which
 * the dash for a deal with no company would deny.
 *
 * `asText` because the row is already the link to the deal. A control nested
 * inside one is invalid markup, and the second route would go where the first
 * one already goes.
 */
function companyCell(
  deal: Deal,
  field: "company_id" | "partner_company_id",
): ReactNode {
  if (deal.masked_fields?.includes(field)) {
    return <WithheldCell />;
  }
  const id = deal[field];
  if (!id) {
    return <AbsentCell />;
  }
  return <EntityRef kind="company" id={id} asText />;
}

// A withheld company orders the row by nothing, as an absent one does.
function companySortValue(
  deal: Deal,
  field: "company_id" | "partner_company_id",
): string | null | undefined {
  return deal.masked_fields?.includes(field) ? null : deal[field];
}

// The amount's three readings, in one place because both the list and the
// board draw them. Withheld is not empty: reading a refused amount as an
// unpriced deal is the defect this cell exists to prevent.
function amountCell(
  deal: Deal,
  locale: Locale,
  zone: string,
  t: ReturnType<typeof useT>,
): ReactNode {
  if (dealAmountWithheld(deal)) {
    return <WithheldCell />;
  }
  if (deal.amount_minor == null || !deal.currency) {
    return <AbsentCell />;
  }
  const amount = (
    <span className="t-num">
      {listMoney(deal.amount_minor, deal.currency, locale)}
    </span>
  );
  // The figure the Value sort orders by. A row in the base currency has
  // nothing to add.
  if (
    deal.amount_base_minor == null ||
    !deal.amount_base_currency ||
    deal.amount_base_currency === deal.currency
  ) {
    return amount;
  }
  const rateDay = deal.amount_base_rate_date;
  return (
    <CellStack>
      {amount}
      <CellGloss
        title={
          rateDay
            ? t("deals.amountBaseRate", {
                day: listDay(rateDay, locale, zone),
              })
            : undefined
        }
      >
        {t("deals.amountBase", {
          amount: listMoney(
            deal.amount_base_minor,
            deal.amount_base_currency,
            locale,
          ),
        })}
      </CellGloss>
    </CellStack>
  );
}

/** A stage as the table names it: its words, and whether it closes a deal. */
export type StageLabel = Pick<Stage, "name" | "semantic">;

// Every deal has a stage, so a name not loaded yet is a wait, not a dash. A
// closing stage is a status badge, so Won and Lost do not read as one more step.
function stageCell(
  deal: Deal,
  stageLabels: ReadonlyMap<string, StageLabel> | undefined,
): ReactNode {
  if (!deal.stage_id) {
    return null;
  }
  if (!stageLabels) {
    return <PendingCell />;
  }
  const stage = stageLabels.get(deal.stage_id);
  if (!stage || stage.semantic === "open") {
    return stage?.name;
  }
  return (
    <StatusBadge kind={dealOutcomeKind(stage.semantic)} label={stage.name} />
  );
}

/** The close day, led by the warning when an open deal is past it. */
function closeCell(deal: Deal, locale: Locale, zone: string): ReactNode {
  const day = closeDayOf(deal);
  if (!day) {
    return <AbsentCell />;
  }
  const overdue = overdueSignal(dealSignalFacts(deal), Date.now(), zone);
  const date = listDay(day, locale, zone);
  return overdue ? (
    <CellStrip>
      <DealSignalBadge signal={overdue} />
      <span>{date}</span>
    </CellStrip>
  ) : (
    date
  );
}

// The table-view column set, module-level because DealsScreen is already at
// the cognitive-complexity ceiling.
export function dealColumns(
  t: ReturnType<typeof useT>,
  locale: Locale,
  recordZone: string,
  // Undefined while the pipeline's stages are still loading.
  stageLabels: ReadonlyMap<string, StageLabel> | undefined,
  owner: readonly ListColumn<Deal>[] = [ownerColumn<Deal>(t)],
): ListColumn<Deal>[] {
  return [
    {
      key: "name",
      header: t("contacts.name"),
      cell: (deal) => (
        <ListName kind="deal" identity={deal.id} name={deal.name}>
          {deal.archived_at && <ArchivedBadge />}
        </ListName>
      ),
      // Alphabetical, which a list of deals had no way to offer until the
      // API's sort vocabulary took the columns this list draws.
      sort: "name",
      fixed: true,
      holds: "longName",
    },
    {
      // The company the deal is with. Withheld is not empty. When the reader
      // may not read that company, the wire sends a null `company_id` and names
      // the field in `masked_fields`. A blank cell cannot be told apart from a
      // deal nobody has linked.
      //
      // Ordered by the company's name, not by the id the field is called
      // after. The sort vocabulary names the reference, and the server decides
      // what ordering it means. A company this reader may not open sorts last,
      // with the rest, because ordering by a name is reading it.
      key: "company",
      header: t("create.relatedCompany"),
      sort: "company_id",
      sortValue: (deal) => companySortValue(deal, "company_id"),
      cell: (deal) => companyCell(deal, "company_id"),
      phone: "caption",
      holds: "company",
    },
    {
      key: "stage",
      header: t("deals.stage"),
      // Ordered by the stage's place in its PIPELINE. Alphabetical stages are
      // the funnel shuffled, which is never what somebody sorting by stage
      // means.
      sort: "stage_id",
      sortValue: (deal) => deal.stage_id,
      cell: (deal) => stageCell(deal, stageLabels),
      phone: "caption",
    },
    {
      key: "amount",
      header: t("deals.amountColumn"),
      // The full label is too long for a header that must fit a 1024px table.
      sortLabel: t("deals.amount"),
      numeric: true,
      sort: "amount_minor",
      // The server orders by the base-currency figure, absent without a rate.
      sortValue: (deal) => deal.amount_base_minor,
      cell: (deal) => amountCell(deal, locale, recordZone, t),
      phone: "end",
    },
    {
      // The deal's own probability where one is set, else its stage's: the
      // chance the forecast weights the amount beside it by.
      key: "probability",
      header: t("deal.winProbability"),
      numeric: true,
      // Gives way on a narrow table before Owner and Expected close, whose
      // cell carries the Overdue badge.
      narrowHidden: 2,
      cell: (deal) =>
        deal.win_probability == null ? (
          <AbsentCell />
        ) : (
          <span className="t-num">
            {formatPercent(deal.win_probability / 100, locale)}
          </span>
        ),
    },
    {
      key: "close",
      header: t("deals.close"),
      holds: "flaggedDate",
      sort: "close_day",
      sortValue: closeDayOf,
      phone: "caption",
      cell: (deal) => closeCell(deal, locale, recordZone),
    },
    {
      // How long since anything happened on this deal. A forecast argument rests
      // on it: an amount with no recent signal behind it is a number nobody can
      // defend.
      ...signalColumn<Deal>(
        t,
        recordZone,
        (deal, now, zone) => {
          const signal = dealRowSignal(
            dealSignalFacts(deal),
            lastActivityMoment(deal),
            now,
            zone,
          );
          // A won or lost deal asks nothing more of anyone, so an untouched one
          // warns of nothing.
          return signal.kind === "neverTouched" && deal.status !== "open"
            ? null
            : signal;
        },
        { key: "last_signal" },
      ),
      phone: "caption",
    },
    ...owner,
    { ...tagsColumn<Deal>(t), initiallyHidden: true },
    {
      // Which partner brought the deal, when one did. Optional: a workspace
      // that runs no partner programme has an empty column. Hiding it per-row
      // is worse in a list than an empty cell, since a column that comes and
      // goes cannot be scanned down.
      key: "partner",
      initiallyHidden: true,
      header: t("deal.partnerCompany"),
      sort: "partner_company_id",
      sortValue: (deal) => companySortValue(deal, "partner_company_id"),
      cell: (deal) => companyCell(deal, "partner_company_id"),
      holds: "company",
    },
    { ...lastMailColumn(t, recordZone), initiallyHidden: true },
    {
      key: "status",
      header: t("lead.status"),
      initiallyHidden: true,
      cell: (deal) => <DealStatusBadge status={deal.status} />,
      // By the stored value, so the three groups sit together. Alphabetical
      // (`lost`, `open`, `won`) rather than by lifecycle, because `deal.status`
      // is a text column. The machinery orders by the column, not by a
      // vocabulary this side would have to keep a second copy of.
      sort: "status",
    },
  ];
}
