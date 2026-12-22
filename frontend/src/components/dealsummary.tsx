// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type Fact, FactList } from "../design-system/factlist";
import { SurfaceState } from "../design-system/surfacestate";
import { activityAgo } from "../format/activitywhen";
import { formatMoneyWhole } from "../format/format";
import { formatDayMonthNearYear } from "../format/format.dates";
import { useNow } from "../format/now";
import { UTC_ZONE } from "../format/timezone";
import { type Locale, type Translator, useLocale, useT } from "../i18n";
import { dealAmountWithheld } from "../lib/dealamount";
import { useDeal } from "../lib/dealread";
import { usePipeline } from "../lib/deals.queries";
import { useViewerZone } from "../lib/viewerzone";

type Deal = NonNullable<ReturnType<typeof useDeal>["data"]>;

/** The deal's facts alone, for a pane that already draws its own heading. */
export function DealSummary({ id }: Readonly<{ id: string }>) {
  const t = useT();
  const read = useDeal(id);
  const state = read.isPending
    ? "loading"
    : read.isError
      ? "failed"
      : ("ready" as const);
  return (
    <SurfaceState
      state={state}
      emptyLabel={t("worklist.pane.nothing")}
      loadingLabel={t("worklist.pane.loading")}
      detail={{ onRetry: () => void read.refetch() }}
    >
      {read.data && <DealFacts deal={read.data} />}
    </SurfaceState>
  );
}

function DealFacts({ deal }: Readonly<{ deal: Deal }>) {
  const t = useT();
  const { locale } = useLocale();
  const pipeline = usePipeline(deal.pipeline_id);
  const stage = pipeline.data?.stages?.find(
    (candidate) => candidate.id === deal.stage_id,
  );
  const zone = useViewerZone();
  const now = useNow(60_000);
  return (
    <FactList
      facts={dealFacts(deal, stage?.name, t, locale, zone, new Date(now))}
    />
  );
}

// A fact the deal does not carry is left out rather than drawn blank.
function dealFacts(
  deal: Deal,
  stageName: string | undefined,
  t: Translator,
  locale: Locale,
  zone: string,
  now: Date,
): Fact[] {
  const facts: Fact[] = [];
  // A withheld amount says so, so it never reads as a deal with no price.
  if (dealAmountWithheld(deal)) {
    facts.push({
      key: "value",
      term: t("create.amount"),
      value: t("record.notShown"),
    });
  } else if (deal.amount_minor != null && deal.currency) {
    facts.push({
      key: "value",
      term: t("create.amount"),
      value: formatMoneyWhole(deal.amount_minor, deal.currency, locale),
    });
  }
  if (stageName) {
    facts.push({
      key: "stage",
      term: t("create.stage"),
      value: stageName,
    });
  }
  if (deal.expected_close_date) {
    // A close date is a calendar day, so it is read in UTC and never shifts.
    facts.push({
      key: "close",
      term: t("create.expectedClose"),
      value: formatDayMonthNearYear(
        deal.expected_close_date,
        locale,
        UTC_ZONE,
        now,
      ),
      note: deal.close_date_provisional
        ? t("deal.strip.close.provisional")
        : undefined,
    });
  }
  if (deal.last_activity_at) {
    facts.push({
      key: "last",
      term: t("list.lastActivity"),
      value: activityAgo(
        {
          at: deal.last_activity_at,
          precision: deal.last_activity_precision ?? "instant",
        },
        now.getTime(),
        t,
        locale,
        zone,
      ),
    });
  }
  return facts;
}
