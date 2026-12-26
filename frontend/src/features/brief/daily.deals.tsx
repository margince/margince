// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useState } from "react";
import { ChevronDown, ChevronUp } from "../../design-system/icons";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { useRowWords } from "../../lib/rowwords";
import { FrontDeal, hasDetails, PageDeal, type RowKit } from "./daily.dealrows";
import { ownDeals, useShownDeals } from "./daily.deals.shown";
import { dealOverdue } from "./daily.due";
import { DailyAdd, DailyEmptyLine, DailyStrip } from "./daily.empty";
import { dealCopy, pipelineValue } from "./daily.pipeline";
import {
  PageOpening,
  SectionHead,
  SeeSection,
  ShowMore,
} from "./daily.section";
import type { DealTasks } from "./daily.tasks";
import { useSectionView } from "./home.currency";
import { useLinkedDeal } from "./home.focuslink";
import { dealPriority, homePriorities, type Priorities } from "./home.queue";

type SectionRead = Parameters<typeof useSectionView>[2];

function useRowKit(
  priorities: Priorities,
  rows: readonly HomeDealRow[],
  linked: string | undefined,
  told: ReadonlySet<string>,
  tasks?: DealTasks,
) {
  const words = useRowWords();
  const [opened, setOpened] = useState<ReadonlySet<string>>(() => new Set());
  const facts = new Map(
    rows.map((row) => [row.id, dealCopy(row, words, priorities, tasks)]),
  );
  const openable = rows.filter((row) => hasDetails(row, { facts, told }));
  const allOpen =
    openable.length > 0 && openable.every((row) => opened.has(row.id));
  const toggle = (id: string) => {
    const next = new Set(opened);
    if (!next.delete(id)) next.add(id);
    setOpened(next);
  };
  const kit: RowKit = {
    priorities,
    words,
    facts,
    opened,
    toggle,
    linked,
    told,
  };
  return {
    kit,
    allOpen,
    openable: openable.length > 0,
    toggleAll: () =>
      setOpened(new Set(allOpen ? [] : openable.map((row) => row.id))),
  };
}

function pipelineGroups(data: HomeDeals | undefined, priorities: Priorities) {
  const rows = data?.deals ?? [];
  const mine = ownDeals(rows);
  const rank = (row: HomeDealRow) =>
    dealPriority(row, priorities)?.rank ?? Infinity;
  const others = rows
    .filter((row) => row.reader_role === "account_owner")
    .sort((a, b) => rank(a) - rank(b) || a.rank - b.rank);
  const routine = new Set(
    data?.review?.decisions
      .filter((d) => d.action === "routine")
      .map((d) => d.obligation),
  );
  const background = new Set(
    others
      .filter(
        (row) =>
          rank(row) === Infinity &&
          routine.has(`deal:${row.id}`) &&
          !row.due &&
          !row.source.delivery_issue,
      )
      .map((row) => row.id),
  );
  return { mine, others, background };
}

const NONE_TOLD: ReadonlySet<string> = new Set();

type DealsProps = Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  tasks?: DealTasks;
  priorities?: Priorities;
}>;

/** What both views of the deals read: the groups, the rows' words and the state. */
function useDeals(
  { data, read, tasks, priorities = homePriorities(data) }: DealsProps,
  full: boolean,
  told: ReadonlySet<string>,
) {
  const plural = usePlural();
  const { locale } = useLocale();
  const deals = data?.deals ?? [];
  const { mine, others, background } = pipelineGroups(data, priorities);
  const linked = useLinkedDeal(data);
  const [whole, setWhole] = useState(false);
  const [allOthers, setAllOthers] = useState(false);
  const [pressed, setPressed] = useState<boolean>();
  // A link to one of the others, or no deal of one's own, opens them at once.
  const showOthers =
    full ||
    (pressed ?? (mine.length === 0 || others.some((row) => row.id === linked)));
  const { shownMine, shownOthers } = useShownDeals(
    mine,
    others,
    full,
    background,
    linked,
    allOthers,
  );
  const listed = whole ? mine : shownMine;
  const rows = useRowKit(
    priorities,
    [...listed, ...(showOthers ? shownOthers : [])],
    linked,
    told,
    tasks,
  );
  const view = useSectionView(data?.sections.deals, deals.length, read);
  const value =
    (data &&
      view.currency === "current" &&
      pipelineValue(data, mine, locale, plural)) ||
    undefined;
  return {
    ...rows,
    deals,
    mine,
    others,
    listed,
    shownOthers,
    linked,
    view,
    value,
    hidden: mine.length - shownMine.length,
    whole,
    toggleWhole: () => setWhole(!whole),
    showOthers,
    toggleOthers: () => setPressed(!showOthers),
    hiddenOthers: allOthers ? 1 : others.length - shownOthers.length,
    allOthers,
    toggleAllOthers: () => setAllOthers(!allOthers),
  };
}

function DetailsToggle({
  allOpen,
  onToggle,
}: Readonly<{ allOpen: boolean; onToggle: () => void }>) {
  const t = useT();
  return (
    <button
      type="button"
      className="link-button daily-quiet-link"
      onClick={onToggle}
    >
      {allOpen ? t("daily.deals.hideDetails") : t("daily.deals.allDetails")}
    </button>
  );
}

/**
 * The reader's own deals on the front page, set like a price list, and the
 * other deals at their companies behind one press.
 */
export function DailyDeals({
  told = NONE_TOLD,
  ...props
}: DealsProps & Readonly<{ told?: ReadonlySet<string> }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const titleId = useId();
  const othersId = useId();
  const all = useDeals(props, false, told);
  const { others, listed, shownOthers, showOthers, deals, view, kit } = all;
  if (view.currency === "confirmed_empty")
    return (
      <section
        className="daily-section"
        id="home-deals"
        aria-labelledby={titleId}
      >
        <SectionHead id={titleId} title={t("daily.deals.mine")} />
        <EmptyDeals full={false} />
      </section>
    );
  return (
    <section
      className="daily-section"
      id="home-deals"
      aria-labelledby={titleId}
    >
      <SectionHead
        id={titleId}
        title={t("daily.deals.mine")}
        note={all.value}
        more={
          deals.length > 0 && (
            <SeeSection
              page="deals"
              label={plural("daily.deals.seeAll", deals.length, {
                count: formatNumber(deals.length, locale),
              })}
            />
          )
        }
      />
      <SurfaceState
        state={view.state}
        emptyLabel={t("daily.deals.empty")}
        loadingLabel={t("daily.page.deals")}
        detail={view.detail}
      >
        {listed.length > 0 && (
          <ul className="daily-deal-list" data-group="mine">
            {listed.map((row) => (
              <FrontDeal key={row.id} row={row} kit={kit} />
            ))}
          </ul>
        )}
        {deals.length > 0 && (
          <p className="daily-deals-more">
            <ShowMore
              hidden={all.hidden}
              open={all.whole}
              onToggle={all.toggleWhole}
            />
            {others.length > 0 && (
              <button
                type="button"
                className="link-button daily-arrow-link"
                aria-expanded={showOthers}
                aria-controls={othersId}
                onClick={all.toggleOthers}
              >
                {plural("daily.deals.othersCount", others.length, {
                  count: formatNumber(others.length, locale),
                })}
                {showOthers ? (
                  <ChevronUp aria-hidden="true" />
                ) : (
                  <ChevronDown aria-hidden="true" />
                )}
              </button>
            )}
            {all.openable && (
              <DetailsToggle allOpen={all.allOpen} onToggle={all.toggleAll} />
            )}
          </p>
        )}
        {showOthers && shownOthers.length > 0 && (
          <div id={othersId}>
            <ul className="daily-deal-list" data-group="other">
              {shownOthers.map((row) => (
                <FrontDeal key={row.id} row={row} kit={kit} />
              ))}
            </ul>
            <ShowMore
              hidden={all.hiddenOthers}
              open={all.allOthers}
              onToggle={all.toggleAllOthers}
            />
          </div>
        )}
      </SurfaceState>
    </section>
  );
}

/** One group on the Deals page: the reader's own, or the others at their companies. */
function DealGroup({
  group,
  title,
  rows,
  kit,
  note,
  more,
}: Readonly<{
  group: "mine" | "other";
  title: string;
  rows: readonly HomeDealRow[];
  kit: RowKit;
  note?: ReactNode;
  more?: ReactNode;
}>) {
  const titleId = useId();
  if (rows.length === 0) return null;
  return (
    <section
      className="daily-section"
      aria-labelledby={titleId}
      data-group={group}
    >
      <SectionHead as="h3" id={titleId} title={title} note={note} more={more} />
      <ul className="daily-deal-list">
        {rows.map((row) => (
          <PageDeal key={row.id} row={row} kit={kit} />
        ))}
      </ul>
    </section>
  );
}

/** The Deals page: how the deals stand in a sentence, every deal, and what Margince changed. */
export function DealsPage({
  aside,
  ...props
}: DealsProps & Readonly<{ aside?: ReactNode }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const titleId = useId();
  const all = useDeals(props, true, NONE_TOLD);
  const { mine, others, view, kit } = all;
  const { now } = kit.words;
  const count = (n: number) => formatNumber(n, locale);
  const late = mine.filter((row) => dealOverdue(row, now)).length;
  const none = view.currency === "confirmed_empty";
  // A reader who owns none reads how many deals the page lists.
  const open = mine.length || others.length;
  const toggle = all.openable && (
    <DetailsToggle allOpen={all.allOpen} onToggle={all.toggleAll} />
  );
  return (
    <section id="home-deals" aria-labelledby={titleId}>
      {none ? (
        <EmptyDeals full titleId={titleId} />
      ) : (
        <PageOpening
          id={titleId}
          scene="bridge"
          title={
            view.answered
              ? plural("daily.deals.open", open, {
                  count: count(open),
                })
              : t("daily.page.deals")
          }
          note={
            view.answered && mine.length > 0
              ? [
                  all.value && `${all.value}.`,
                  late
                    ? plural("daily.deals.late", late, { count: count(late) })
                    : t("daily.deals.noneLate"),
                ]
                  .filter(Boolean)
                  .join(" ")
              : undefined
          }
        />
      )}
      <div className="daily-deals-cols">
        <div className="daily-deals-main">
          {!none && (
            <SurfaceState
              state={view.state}
              emptyLabel={t("daily.deals.empty")}
              loadingLabel={t("daily.page.deals")}
              detail={view.detail}
            >
              <DealGroup
                group="mine"
                title={t("daily.deals.mine")}
                rows={mine}
                kit={kit}
                more={toggle}
              />
              <DealGroup
                group="other"
                title={t("daily.deals.others")}
                rows={others}
                kit={kit}
                note={count(others.length)}
                more={mine.length === 0 && toggle}
              />
            </SurfaceState>
          )}
        </div>
        {aside && (
          <aside
            className="daily-deals-side"
            aria-label={t("brief.done.title")}
          >
            {aside}
          </aside>
        )}
      </div>
    </section>
  );
}

function EmptyDeals({
  full,
  titleId,
}: Readonly<{ full: boolean; titleId?: string }>) {
  const t = useT();
  const title = t("daily.deals.empty");
  const action = <DailyAdd kind="deal" />;
  return full ? (
    <DailyStrip
      titleId={titleId}
      title={title}
      words={{ said: t("daily.deals.emptyNote"), step: true }}
      action={action}
    />
  ) : (
    <DailyEmptyLine
      text={`${title} ${t("daily.deals.emptyNote")}`}
      action={action}
    />
  );
}
