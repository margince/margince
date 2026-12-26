// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { DealSay } from "../../components/dealsay";
import { FactLine } from "../../design-system/factline";
import { GeneratedText } from "../../design-system/generatedtext";
import { Heading } from "../../design-system/heading";
import { ChevronDown, ChevronUp } from "../../design-system/icons";
import { formatDate, formatDayMonth } from "../../format/format";
import { useActivity } from "../../lib/activityread";
import { useCompanyZone } from "../../lib/companyzone";
import {
  amountOf,
  dealStateWord,
  dealTaskInstructions,
  displayState,
  dueText,
  isUrgent,
  ownerText,
  type RowWords,
  readersOwn,
  whenText,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { DealCompany, DealGo, DealName } from "./daily.dealactions";
import { DueMark, dealOverdue, ownDealTask } from "./daily.due";
import { conciseDealName, dealCopy } from "./daily.pipeline";
import { HomeForecast } from "./home.forecast";
import { dealPriority, type Priorities } from "./home.queue";

export type RowKit = Readonly<{
  priorities: Priorities;
  words: RowWords;
  facts: ReadonlyMap<string, ReturnType<typeof dealCopy>>;
  opened: ReadonlySet<string>;
  toggle: (id: string) => void;
  /** The deal a mailed link selects. */
  linked: string | undefined;
  /** Deals the story or the list beside it already tells. */
  told: ReadonlySet<string>;
}>;

type RowProps = Readonly<{ row: HomeDealRow; kit: RowKit }>;

function checkOnTask(row: HomeDealRow, priorities: Priorities) {
  const pick = dealPriority(row, priorities);
  return pick?.action === "check" && !pick.independent;
}

const nameOf = (row: HomeDealRow) =>
  conciseDealName(row.name, row.company?.name);

function DealAmount({ row, kit }: RowProps) {
  const { t, locale } = kit.words;
  const amount = amountOf(row, locale);
  if (amount?.kind === "amount")
    return <span className="daily-deal-amount t-num">{amount.text}</span>;
  return (
    <span className="daily-deal-amount" data-none>
      {t(
        row.amount_masked ? "daily.deals.amountHidden" : "daily.deals.noAmount",
      )}
    </span>
  );
}

/** The day the deal is planned to close. The opened row says what a passed one asks. */
function CloseDay({ row, kit }: RowProps) {
  const zone = useCompanyZone();
  const close = row.expected_close_date;
  if (!close) return null;
  return (
    <span data-urgent={row.expected_close_past || undefined}>
      {kit.words.t(
        row.expected_close_past
          ? "daily.deals.closePast"
          : "daily.deals.closes",
        { date: formatDayMonth(close, kit.words.locale, zone) },
      )}
    </span>
  );
}

function CloseSentence({ row, kit }: RowProps) {
  const zone = useCompanyZone();
  const close = row.expected_close_date;
  if (!close) return null;
  return (
    <li data-urgent={row.expected_close_past || undefined}>
      {kit.words.t(
        !row.expected_close_past
          ? "daily.deals.close"
          : readersOwn(row)
            ? "daily.deals.past"
            : "daily.deals.pastOwner",
        { date: formatDate(close, kit.words.locale, zone) },
      )}
    </li>
  );
}

/** When the row is due, how it stands and whose it is. */
function DealFacts({ row, kit }: RowProps) {
  const { words } = kit;
  const { t, now } = words;
  const own = ownDealTask(row);
  const overdue = dealOverdue(row, now);
  const status =
    displayState(row) !== "act_now" ||
    !!row.pause_ends_at ||
    row.assessment_pending ||
    !!row.source.delivery_issue;
  const owner = ownerText(row, t);
  return (
    <>
      <DueMark
        own={own}
        text={
          own && row.due
            ? whenText(row.due.at, row.due.has_time, words)
            : dueText(row, words)
        }
        overdue={own && overdue}
        urgent={isUrgent(row, now) || (own && overdue)}
      />
      {status && <span>{dealStateWord(row, t)}</span>}
      {owner && <span>{owner}</span>}
    </>
  );
}

function DealWords({ row, kit }: RowProps) {
  const { said, bare } =
    kit.facts.get(row.id) ?? dealCopy(row, kit.words, kit.priorities);
  const task =
    row.source.task_title &&
    !dealTaskInstructions(row) &&
    row.action?.kind === "open_task" &&
    (!row.sentence.text || row.sentence.text === row.source.task_title)
      ? row.action.task_id
      : undefined;
  return (
    <div className="daily-deal-say">
      <DealSay words={said} source={bare} inline>
        {task && said.said && <TaskTitle id={task} title={said.said} />}
      </DealSay>
    </div>
  );
}

/** Whether a closed row leaves anything out, so that opening it shows more. */
export function hasDetails(
  row: HomeDealRow,
  { facts, told }: Pick<RowKit, "facts" | "told">,
): boolean {
  return (
    told.has(row.id) ||
    !!row.expected_close_date ||
    !!row.stage_label ||
    !!facts.get(row.id)?.details.length
  );
}

/** What the row leaves out while it is closed. */
function DealDetails({ row, kit, id }: RowProps & Readonly<{ id: string }>) {
  const { t } = kit.words;
  const details = kit.facts.get(row.id)?.details ?? [];
  return (
    <ul className="daily-deal-details" id={id}>
      <CloseSentence row={row} kit={kit} />
      {row.stage_label && (
        <li>
          {t("daily.lead.stage")}: {row.stage_label}
        </li>
      )}
      {details.map((facts) => (
        <li key={facts.join(" · ")}>
          <FactLine facts={facts} />
        </li>
      ))}
    </ul>
  );
}

function DealVerbs({ row, kit }: RowProps) {
  return (
    <span className="daily-deal-verbs">
      <DealGo
        taskId={kit.facts.get(row.id)?.related?.id}
        row={row}
        check={checkOnTask(row, kit.priorities)}
      />
    </span>
  );
}

/**
 * A deal on the front page: its name and amount, then one line of what it
 * asks and stands at. What the story above already tells is not told again;
 * the row opens to all of it.
 */
export function FrontDeal({ row, kit }: RowProps) {
  const { t } = kit.words;
  const open = kit.opened.has(row.id);
  const told = kit.told.has(row.id) && !open;
  const detailsId = useId();
  return (
    <li
      className="daily-deal"
      data-open={open || undefined}
      aria-current={kit.linked === row.id || undefined}
    >
      <div className="daily-deal-line">
        <Heading size="small" as="h3" className="daily-deal-name">
          <DealName row={row} check={checkOnTask(row, kit.priorities)} />
        </Heading>
        <DealAmount row={row} kit={kit} />
        {hasDetails(row, kit) && (
          <button
            type="button"
            className="daily-icon-button daily-deal-more"
            aria-label={t("daily.deals.detailsOf", { name: nameOf(row) })}
            aria-expanded={open}
            aria-controls={open ? detailsId : undefined}
            onClick={() => kit.toggle(row.id)}
          >
            {open ? (
              <ChevronUp aria-hidden="true" />
            ) : (
              <ChevronDown aria-hidden="true" />
            )}
          </button>
        )}
      </div>
      {!told && <DealWords row={row} kit={kit} />}
      <div className="daily-deal-foot">
        <div className="daily-deal-facts">
          <DealCompany row={row} />
          {!told && (
            <>
              <DealFacts row={row} kit={kit} />
              <DealVerbs row={row} kit={kit} />
            </>
          )}
        </div>
        <div className="daily-deal-figures">
          <HomeForecast row={row} words="plain" />
          <CloseDay row={row} kit={kit} />
        </div>
      </div>
      {open && <DealDetails id={detailsId} row={row} kit={kit} />}
    </li>
  );
}

/** A deal on the Deals page: who, then what it asks, then what it stands at. */
export function PageDeal({ row, kit }: RowProps) {
  const { t } = kit.words;
  const open = kit.opened.has(row.id);
  const detailsId = useId();
  return (
    <li
      className="daily-deal"
      data-page
      data-open={open || undefined}
      aria-current={kit.linked === row.id || undefined}
    >
      <div>
        <Heading size="small" as="h4" className="daily-deal-name">
          <DealName row={row} check={checkOnTask(row, kit.priorities)} />
        </Heading>
        <DealCompany row={row} />
      </div>
      <div className="daily-deal-reason">
        <DealWords row={row} kit={kit} />
        <div className="daily-deal-facts">
          <DealFacts row={row} kit={kit} />
        </div>
        <div className="daily-deal-facts">
          <DealVerbs row={row} kit={kit} />
          {hasDetails(row, kit) && (
            <button
              type="button"
              className="link-button daily-arrow-link daily-deal-more"
              aria-expanded={open}
              aria-controls={open ? detailsId : undefined}
              onClick={() => kit.toggle(row.id)}
            >
              {t("daily.deals.details")}
              {open ? (
                <ChevronUp aria-hidden="true" />
              ) : (
                <ChevronDown aria-hidden="true" />
              )}
            </button>
          )}
        </div>
        {open && <DealDetails id={detailsId} row={row} kit={kit} />}
      </div>
      <div className="daily-deal-side">
        <DealAmount row={row} kit={kit} />
        <HomeForecast row={row} words="plain" />
        <CloseDay row={row} kit={kit} />
      </div>
    </li>
  );
}

/** A task's title as the row's sentence, in the reader's language. */
function TaskTitle({
  id,
  title,
}: Readonly<{ id: string; title: string }>): ReactNode {
  const { data } = useActivity(id);
  return (
    <GeneratedText inline activityId={id} display={data?.system_display}>
      {title}
    </GeneratedText>
  );
}
