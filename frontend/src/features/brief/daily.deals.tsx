// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useState } from "react";
import { DealSay } from "../../components/dealsay";
import { AppLink } from "../../design-system/applink";
import { Badge } from "../../design-system/atoms";
import { FactLine } from "../../design-system/factline";
import { GeneratedText } from "../../design-system/generatedtext";
import { Heading } from "../../design-system/heading";
import { Minus, Plus } from "../../design-system/icons";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatDate, formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { useActivity } from "../../lib/activityread";
import { useCompanyZone } from "../../lib/companyzone";
import { recordRoute } from "../../lib/entity";
import {
  amountOf,
  dealStateWord,
  dealTaskInstructions,
  dealWords,
  displayState,
  dueText,
  exchangeNotes,
  heldText,
  isUrgent,
  ownerText,
  type RowWords,
  readersOwn,
  softNotes,
  sourceFacts,
} from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useRowWords } from "../../lib/rowwords";
import { DealGo, DealName } from "./daily.dealactions";
import { useShownDeals } from "./daily.deals.shown";
import { DailyAdd, DailyEmptyLine, DailyStrip } from "./daily.empty";
import { pipelineValue } from "./daily.pipeline";
import { SectionHead, SeeSection } from "./daily.section";
import { useSectionView } from "./home.currency";
import { useLinkedDeal } from "./home.focuslink";
import { HomeForecast } from "./home.forecast";
import { dealPriority, homePriorities, type Priorities } from "./home.queue";

type SectionRead = Parameters<typeof useSectionView>[2];

function dealCopy(row: HomeDealRow, words: RowWords) {
  const sentence = dealWords(row, words.t);
  const source = sourceFacts(row, words);
  const notes = [
    ...exchangeNotes(row, words).map((note) => note.text),
    ...softNotes(row, words.t).map((note) => note.text),
    heldText(row, words),
  ].filter((note): note is string => !!note);
  const lines = [source, ...[...new Set(notes)].map((note) => [note])];
  const spoken = sentence.said ?? sentence.plain;
  const details = lines.filter(
    (facts) => facts.length > 0 && facts.join(" · ") !== spoken,
  );
  // The dated source stays current when a meeting's relative date has expired.
  const speaks = sentence.said || sentence.plain || sentence.quote;
  return {
    said: sentence,
    bare: speaks ? undefined : details.shift(),
    details,
  };
}

/**
 * What every row of the section reads from it: the words, each row's facts,
 * and which rows the reader has opened.
 */
type RowKit = Readonly<{
  priorities: Priorities;
  words: RowWords;
  facts: ReadonlyMap<string, ReturnType<typeof dealCopy>>;
  opened: ReadonlySet<string>;
  toggle: (id: string) => void;
  /** The deal a mailed link selects. */
  linked: string | undefined;
}>;

function checkOnTask(row: HomeDealRow, priorities: Priorities) {
  const pick = dealPriority(row, priorities);
  return pick?.action === "check" && !pick.independent;
}

function DealSide({ row, kit }: Readonly<{ row: HomeDealRow; kit: RowKit }>) {
  const amount = amountOf(row, kit.words.locale);
  return (
    <div className="daily-deal-side">
      {amount?.kind === "amount" && (
        <span className="daily-deal-amount t-num">{amount.text}</span>
      )}
      {row.win_probability != null && (
        <span className="daily-deal-forecast">
          <HomeForecast row={row} compact />
        </span>
      )}
      <DealGo row={row} check={checkOnTask(row, kit.priorities)} />
    </div>
  );
}

function DealCompany({ row }: Readonly<{ row: HomeDealRow }>) {
  const company = row.company;
  const route = company ? recordRoute("company", company.id) : null;
  if (!company || !route) return null;
  return (
    <AppLink className="daily-deal-company" href={routeHash(route)}>
      {company.name}
    </AppLink>
  );
}

function CloseDate({
  row,
  words,
}: Readonly<{ row: HomeDealRow; words: RowWords }>) {
  const companyZone = useCompanyZone();
  const close = row.expected_close_date;
  if (!close) return null;
  const past = row.expected_close_past;
  return (
    <span data-urgent={past || undefined}>
      {words.t(
        !past
          ? "daily.deals.close"
          : readersOwn(row)
            ? "daily.deals.past"
            : "daily.deals.pastOwner",
        {
          date: formatDate(close, words.locale, companyZone),
        },
      )}
    </span>
  );
}

/** The row's deadline and the control that opens what the face leaves out. */
function DealMeta({
  row,
  kit,
  open,
  opens,
  controls,
}: Readonly<{
  row: HomeDealRow;
  kit: RowKit;
  open: boolean;
  opens: boolean;
  controls: string;
}>) {
  const { t, now } = kit.words;
  const due = dueText(row, kit.words);
  return (
    <span className="daily-deal-meta">
      <CloseDate row={row} words={kit.words} />
      {due && <span data-urgent={isUrgent(row, now) || undefined}>{due}</span>}
      {opens && (
        <button
          type="button"
          className="link-button daily-deal-more"
          aria-expanded={open}
          aria-controls={open ? controls : undefined}
          onClick={() => kit.toggle(row.id)}
        >
          {t("daily.deals.details")}
          {open ? <Minus aria-hidden="true" /> : <Plus aria-hidden="true" />}
        </button>
      )}
    </span>
  );
}

function DealRow({ row, kit }: Readonly<{ row: HomeDealRow; kit: RowKit }>) {
  const { t } = kit.words;
  const { said, bare, details } =
    kit.facts.get(row.id) ?? dealCopy(row, kit.words);
  const task =
    row.source.task_title &&
    !dealTaskInstructions(row) &&
    row.action?.kind === "open_task" &&
    (!row.sentence.text || row.sentence.text === row.source.task_title)
      ? row.action.task_id
      : undefined;
  const opens = details.length > 0;
  const open = opens && kit.opened.has(row.id);
  const detailsId = useId();
  const state = displayState(row);
  return (
    <li
      className="daily-deal"
      aria-current={kit.linked === row.id || undefined}
    >
      <div className="daily-deal-main">
        <Heading size="small" as="h4" className="daily-deal-name">
          <DealName row={row} check={checkOnTask(row, kit.priorities)} />
        </Heading>
        <DealCompany row={row} />
        <p className="daily-deal-who">
          <Badge job="status" tone={state === "act_now" ? "accent" : "default"}>
            {dealStateWord(row, t)}
          </Badge>
          <span>{ownerText(row, t) ?? t("daily.deals.yours")}</span>
        </p>
      </div>
      <div className="daily-deal-reason">
        <div className="daily-deal-say">
          <DealSay
            words={said}
            source={bare}
            inline
            meta={
              <DealMeta
                row={row}
                kit={kit}
                open={open}
                opens={opens}
                controls={detailsId}
              />
            }
          >
            {task && said.said && <TaskTitle id={task} title={said.said} />}
          </DealSay>
        </div>
        {open && (
          <ul className="daily-deal-details" id={detailsId}>
            {details.map((facts) => (
              <li key={facts.join(" · ")}>
                <FactLine facts={facts} />
              </li>
            ))}
          </ul>
        )}
      </div>
      <DealSide row={row} kit={kit} />
    </li>
  );
}

function DealGroup({
  group,
  title,
  rows,
  total,
  kit,
  tools,
}: Readonly<{
  /** The reader's own deals, or the deals at companies they own. */
  group: "mine" | "other";
  title: string;
  rows: readonly HomeDealRow[];
  total: number;
  kit: RowKit;
  tools?: ReactNode;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (rows.length === 0) return null;
  return (
    <div className="daily-deal-group" data-group={group}>
      <div className="daily-deal-group-head">
        <Heading size="xxsmall" as="h3">
          {title}{" "}
          <span className="daily-count t-num">
            {rows.length < total
              ? plural("daily.deals.shown", total, {
                  shown: formatNumber(rows.length, locale),
                  count: formatNumber(total, locale),
                })
              : formatNumber(total, locale)}
          </span>
        </Heading>
        {tools}
      </div>
      <ul className="daily-deal-list">
        {rows.map((row) => (
          <DealRow key={row.id} row={row} kit={kit} />
        ))}
      </ul>
    </div>
  );
}

/**
 * The rows' shared reading and which of them are open. The section's command
 * opens every row with more to say, or closes every row, whatever each was.
 */
function useRowKit(
  priorities: Priorities,
  rows: readonly HomeDealRow[],
  linked: string | undefined,
) {
  const words = useRowWords();
  const [opened, setOpened] = useState<ReadonlySet<string>>(() => new Set());
  const facts = new Map(rows.map((row) => [row.id, dealCopy(row, words)]));
  const expandable = rows
    .filter((row) => (facts.get(row.id)?.details.length ?? 0) > 0)
    .map((row) => row.id);
  const allOpen =
    expandable.length > 0 && expandable.every((id) => opened.has(id));
  const toggle = (id: string) => {
    const next = new Set(opened);
    if (!next.delete(id)) next.add(id);
    setOpened(next);
  };
  const kit: RowKit = { priorities, words, facts, opened, toggle, linked };
  return {
    kit,
    anyFacts: expandable.length > 0,
    allOpen,
    toggleAll: () => setOpened(new Set(allOpen ? [] : expandable)),
  };
}

function pipelineGroups(data: HomeDeals | undefined, priorities: Priorities) {
  const ordered = [...(data?.deals ?? [])].sort((a, b) => a.rank - b.rank);
  const mine = ordered.filter(readersOwn);
  const rank = (row: HomeDealRow) =>
    dealPriority(row, priorities)?.rank ?? Infinity;
  const others = ordered
    .filter((row) => row.reader_role === "account_owner")
    .sort((a, b) => rank(a) - rank(b));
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

/**
 * Deals: the reader's own, then the deals at the companies the reader owns.
 * The front page lists the first few beside its summary column; the Deals
 * page lists them all across the paper.
 */
export function DailyDeals({
  data,
  read,
  aside,
  full = false,
  priorities = homePriorities(data),
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  /** The front page's summary column; it is drawn only when it holds something. */
  aside?: ReactNode;
  full?: boolean;
  priorities?: Priorities;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const titleId = useId();
  const deals = data?.deals ?? [];
  const { mine, others, background } = pipelineGroups(data, priorities);
  const linked = useLinkedDeal(data);
  const { shownMine, shownOthers } = useShownDeals(
    mine,
    others,
    full,
    background,
    linked,
  );
  const { kit, anyFacts, allOpen, toggleAll } = useRowKit(
    priorities,
    [...shownMine, ...shownOthers],
    linked,
  );
  const view = useSectionView(data?.sections.deals, deals.length, read);
  const value =
    data &&
    view.currency === "current" &&
    pipelineValue(data, mine, locale, plural);
  const detailsToggle = anyFacts && (
    <button type="button" className="link-button" onClick={toggleAll}>
      {allOpen ? t("daily.deals.hideDetails") : t("daily.deals.allDetails")}
    </button>
  );
  const none = view.currency === "confirmed_empty";
  return (
    <section
      className="daily-section"
      id="home-deals"
      aria-labelledby={titleId}
      data-full={full || undefined}
    >
      <div className={aside ? "daily-deals-cols" : undefined}>
        <SectionHead
          id={titleId}
          title={t("daily.page.deals")}
          more={
            value && (
              <span className="daily-foot t-num">
                {t("daily.deals.mine")} · {value}
              </span>
            )
          }
        />
        <div className="daily-deals-main">
          {none ? (
            <EmptyDeals full={full} />
          ) : (
            <SurfaceState
              state={view.state}
              emptyLabel={t("daily.deals.empty")}
              loadingLabel={t("daily.page.deals")}
              detail={view.detail}
            >
              <DealGroup
                group="mine"
                title={t("daily.deals.mine")}
                rows={shownMine}
                total={mine.length}
                kit={kit}
                tools={shownMine.length > 0 && detailsToggle}
              />
              <DealGroup
                group="other"
                title={t("daily.deals.others")}
                rows={shownOthers}
                total={others.length}
                kit={kit}
                tools={shownMine.length === 0 && detailsToggle}
              />
              {!full && deals.length > 0 && (
                <p className="daily-deals-more">
                  <SeeSection
                    page="deals"
                    label={plural("daily.deals.seeAll", deals.length, {
                      count: formatNumber(deals.length, locale),
                    })}
                  />
                </p>
              )}
            </SurfaceState>
          )}
        </div>
        {aside && (
          <aside
            className="daily-deals-side"
            aria-label={t(full ? "brief.done.title" : "daily.deals.side")}
          >
            {aside}
          </aside>
        )}
      </div>
    </section>
  );
}

function EmptyDeals({ full }: Readonly<{ full: boolean }>) {
  const t = useT();
  const title = t("daily.deals.empty");
  const action = <DailyAdd kind="deal" />;
  return full ? (
    <DailyStrip
      title={title}
      words={{ said: t("daily.deals.emptyNote"), step: true }}
      action={action}
    />
  ) : (
    <DailyEmptyLine text={title} action={action} />
  );
}

/** A task's title as the row's sentence, in the reader's language. */
function TaskTitle({ id, title }: Readonly<{ id: string; title: string }>) {
  const { data } = useActivity(id);
  return (
    <GeneratedText inline activityId={id} display={data?.system_display}>
      {title}
    </GeneratedText>
  );
}
