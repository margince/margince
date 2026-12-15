// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { AppLink } from "../../design-system/applink";
import { SheetSection } from "../../design-system/sheetsection";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { listFormat } from "../../format/formatters";
import { useNow } from "../../format/now";
import { type Locale, useLocale, usePlural, useT } from "../../i18n";
import { dealFoldKey } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { useSectionView } from "./home.currency";
import { DealStory } from "./home.dailystory";
import { useLinkedDeal } from "./home.focuslink";
import { dealsAtGlance, type Folded, foldAlike, glanceOf } from "./home.glance";
import { HomeFoldLine } from "./home.row";
import { HomeWorkNext } from "./home.worknext";

type SectionRead = Parameters<typeof useSectionView>[2];

/** The deals the side column briefs: those that need the reader and are no story, then the waiting and scheduled. */
export function dealsForSheet(
  data: HomeDeals,
  stories: ReadonlySet<string>,
  now: number,
  locale: Locale,
  zone: string,
): Readonly<{ needYou: HomeDealRow[]; quiet: HomeDealRow[]; any: boolean }> {
  const { needYou, quiet } = dealsAtGlance(data, now, locale, zone);
  return {
    needYou: needYou.filter((deal) => !stories.has(`deal:${deal.id}`)),
    quiet,
    any: needYou.length > 0,
  };
}

function useFoldNames(): (names: readonly string[]) => string {
  const plural = usePlural();
  const { locale } = useLocale();
  return (names) => {
    const rest = names.length - 3;
    const listed =
      rest > 0
        ? [
            ...names.slice(0, 3),
            plural("home.fold.more", rest, {
              count: formatNumber(rest, locale),
            }),
          ]
        : names;
    return listFormat(locale, { type: "conjunction" }).format(listed);
  };
}

/** "4 waiting and 4 scheduled": the deals that owe nothing today, by state. */
function useQuietWords(): (quiet: readonly HomeDealRow[]) => string {
  const plural = usePlural();
  const { locale } = useLocale();
  return (quiet) => {
    const count = (state: HomeDealRow["state"]) =>
      quiet.filter((deal) => deal.state === state).length;
    const parts = (
      [
        ["waiting", "home.deals.waitingCount"],
        ["scheduled", "home.deals.scheduledCount"],
      ] as const
    )
      .filter(([state]) => count(state) > 0)
      .map(([state, key]) =>
        plural(key, count(state), {
          count: formatNumber(count(state), locale),
        }),
      );
    return listFormat(locale, { type: "conjunction" }).format(parts);
  };
}

/**
 * Your deals: a brief for each deal that needs the reader and is not a story,
 * alike ones folded, then one line for the waiting and the scheduled. A deal a
 * morning email links to is shown and marked.
 */
export function DealsSection({
  data,
  needYou,
  quiet,
  any,
  read,
  onOpenActivity,
}: Readonly<{
  data: HomeDeals;
  needYou: readonly HomeDealRow[];
  quiet: readonly HomeDealRow[];
  /** Whether any deal needs the reader, a story or not. */
  any: boolean;
  read: SectionRead;
  onOpenActivity: (id: string) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const names = useFoldNames();
  const quietWords = useQuietWords();
  const selected = useLinkedDeal();
  const [revealed, setRevealed] = useState<ReadonlySet<string>>(new Set());
  const reveal = (key: string) => setRevealed((was) => new Set([...was, key]));
  const view = useSectionView(data.sections.deals, needYou.length, read);
  const keyOf = (deal: HomeDealRow) =>
    dealFoldKey(deal, { t, locale, zone, now });
  const open = new Set(revealed);
  const linked = data.deals.find((deal) => deal.id === selected);
  if (linked) open.add(keyOf(linked));
  const folded = foldAlike(needYou, keyOf, open);
  const linkedAt = folded.findIndex(
    (entry) => entry.kind === "row" && entry.row.id === selected,
  );
  const glance = glanceOf(folded, revealed.has("more") || linkedAt >= 5);
  const quietOpen =
    revealed.has("quiet") || quiet.some((deal) => deal.id === selected);
  const brief = (row: HomeDealRow) => (
    <DealStory
      key={row.id}
      row={row}
      size="brief"
      selected={row.id === selected}
      onOpenActivity={onOpenActivity}
    />
  );
  const lines = (entries: readonly Folded<HomeDealRow>[]) =>
    entries.map((entry) =>
      entry.kind === "row" ? (
        brief(entry.row)
      ) : (
        <HomeFoldLine
          key={entry.key}
          text={plural("home.deals.fold", entry.rows.length, {
            count: formatNumber(entry.rows.length, locale),
            sentence: entry.rows[0]?.sentence.text ?? "",
          })}
          names={names(entry.rows.map((deal) => deal.name))}
          onShow={() => reveal(entry.key)}
        />
      ),
    );
  return (
    <SheetSection
      title={t("home.deals.title")}
      action={
        <AppLink className="quiet-link" href={routeHash({ screen: "deals" })}>
          {t("home.deals.openPipeline")}
        </AppLink>
      }
    >
      {view.state !== "empty" && (
        <SurfaceState
          state={view.state}
          emptyLabel={view.emptyLabel}
          loadingLabel={t("home.deals.title")}
          detail={view.detail}
        >
          {lines(glance.shown)}
          {glance.hiddenRows > 0 && (
            <HomeFoldLine
              text={plural("home.deals.moreNeedYou", glance.hiddenRows, {
                count: formatNumber(glance.hiddenRows, locale),
              })}
              onShow={() => reveal("more")}
            />
          )}
        </SurfaceState>
      )}
      {!any && <HomeWorkNext items={data.work_next} />}
      {quiet.length > 0 &&
        (quietOpen ? (
          quiet.map(brief)
        ) : (
          <HomeFoldLine text={quietWords(quiet)} onShow={() => reveal("quiet")} />
        ))}
    </SheetSection>
  );
}
