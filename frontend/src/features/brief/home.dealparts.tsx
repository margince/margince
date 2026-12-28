// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { DealSay } from "../../components/dealsay";
import { DealSummary } from "../../components/dealsummary";
import {
  DealAmountMark,
  WorkDetailHead,
  WorkDetailWhy,
  type WorkDue,
} from "../../components/workdetail";
import { AppLink } from "../../design-system/applink";
import { Badge } from "../../design-system/atoms";
import { FactLine } from "../../design-system/factline";
import type { Fact } from "../../design-system/factlist";
import { instantAgo } from "../../format/activitywhen";
import { formatDateTime } from "../../format/format";
import { useT } from "../../i18n";
import {
  amountOf,
  colleagueNotes,
  dealHref,
  dealSentence,
  dealStateWord,
  dealWords,
  displayState,
  type RowWords,
  sourceFacts,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { subjectHref } from "../../lib/worklistcopy";
import { checkLabel } from "./home.check";
import { SoftSignalLine } from "./home.draftstart";
import { HomeForecast } from "./home.forecast";

// The parts Home's two views of a deal share: one to work on, one to read.

/** The state as a pill. Act now is filled, and a suggestion is plain, never indigo. */
function StatePill({
  deal,
  check,
}: Readonly<{ deal: HomeDealRow; check: boolean }>) {
  const t = useT();
  const state = displayState(deal);
  const tone = deal.source.delivery_issue
    ? "warning"
    : state === "suggested"
      ? "default"
      : "accent";
  return (
    <Badge
      job="status"
      variant={state === "act_now" ? "primary" : "soft"}
      tone={tone}
    >
      {check ? checkLabel(deal, t) : dealStateWord(deal, t)}
    </Badge>
  );
}

/** The state, the company and the deadline over the deal's name and its amount. */
export function DealHead({
  deal,
  check = false,
  due,
}: Readonly<{ deal: HomeDealRow; check?: boolean; due?: WorkDue }>) {
  const t = useT();
  const { company } = deal;
  return (
    <WorkDetailHead
      above={
        <>
          <StatePill deal={deal} check={check} />
          {company && (
            <AppLink
              href={subjectHref({
                subject: { type: "company", id: company.id },
              })}
            >
              {company.name}
            </AppLink>
          )}
          {deal.new_since_brief && (
            <span className="home-row-new">{t("home.row.new")}</span>
          )}
          {deal.unchanged_since_brief && (
            <span className="home-row-new">{t("home.row.unchanged")}</span>
          )}
        </>
      }
      title={<AppLink href={dealHref(deal)}>{deal.name}</AppLink>}
      mark={!deal.amount_masked && <DealAmountMark amount={deal.amount} />}
      due={due}
    />
  );
}

/** What the row rests on, linked to it where the reader can open it. */
function SourceLine({
  deal,
  words,
}: Readonly<{ deal: HomeDealRow; words: RowWords }>) {
  const facts = sourceFacts(deal, words);
  if (facts.length === 0) return null;
  const line = <FactLine facts={facts} />;
  const href = deal.source.ref && subjectHref({ subject: deal.source.ref });
  return <div>{href ? <AppLink href={href}>{line}</AppLink> : line}</div>;
}

// A meeting's own time is when it starts, not when the evidence arrived.
// A booked meeting is dated by its booking; an unbooked one has no age.
function sourceAge(deal: HomeDealRow, words: RowWords): string | undefined {
  const { source } = deal;
  const meeting =
    source.kind === "meeting" || source.activity_kind === "meeting";
  const at = source.booked_at ?? (meeting ? undefined : source.at);
  if (!at || source.kind === "none") return undefined;
  const since = words.now - new Date(at).getTime();
  if (since < 0) return undefined;
  return words.t("home.focus.sourceAge", {
    age: instantAgo(at, words),
  });
}

/** The chance to win and what colleagues did, as facts of the pane. */
function dealFactsOf(deal: HomeDealRow, words: RowWords): Fact[] {
  const { t } = words;
  const notes = colleagueNotes(deal, words);
  const facts: Fact[] = [];
  if (deal.win_probability != null)
    facts.push({
      key: "chance",
      term: t("deal.winProbability"),
      value: <HomeForecast row={deal} />,
      block: true,
    });
  if (notes.length > 0)
    facts.push({
      key: "colleagues",
      term: t("home.detail.colleagues"),
      value: notes.map((note) => <div key={note.text}>{note.text}</div>),
    });
  return facts;
}

/** The deal's own facts, read as the pane opens, with what its row knows. */
export function DealPaneFacts({
  deal,
  words,
  own = [],
}: Readonly<{
  deal: HomeDealRow;
  words: RowWords;
  own?: readonly Fact[];
}>) {
  return (
    <DealSummary
      id={deal.id}
      pane={{
        shown: amountOf(deal, words.locale)?.kind === "amount" ? ["value"] : [],
        more: [...dealFactsOf(deal, words), ...own],
      }}
    />
  );
}

/** Why the deal is listed: what the row says, what that rests on, and how old it is. */
export function DealWhy({
  deal,
  words,
  age = true,
}: Readonly<{ deal: HomeDealRow; words: RowWords; age?: boolean }>) {
  const said = dealWords(deal, words.t, words.locale);
  const reasons = dealReasons(deal, words, true, age);
  if (!said.said && !said.plain && !said.quote && !reasons && !deal.soft_signal)
    return null;
  return (
    <WorkDetailWhy>
      <div className="home-lead-say">
        <DealSay words={said} />
      </div>
      {reasons}
      {deal.soft_signal && (
        <div className="t-caption">
          <SoftSignalLine row={deal} />
        </div>
      )}
    </WorkDetailWhy>
  );
}

/** What the deal's row rests on, how old that is and who wrote its sentence. */
export function dealReasons(
  deal: HomeDealRow,
  words: RowWords,
  source: boolean,
  age = true,
): ReactNode {
  const lines = [
    source && sourceFacts(deal, words).length > 0 && (
      <SourceLine key="source" deal={deal} words={words} />
    ),
    age && sourceAge(deal, words),
    ...madeBy(deal, words),
  ].filter(Boolean);
  if (lines.length === 0) return null;
  return (
    <div className="work-detail-captions t-caption">
      {lines.map((line) =>
        typeof line === "string" ? <p key={line}>{line}</p> : line,
      )}
    </div>
  );
}

function madeBy(
  row: HomeDealRow,
  { t, locale, zone }: RowWords,
): (string | false)[] {
  const { sentence, source } = row;
  const rule = sentence.made_by === "rule";
  if (
    !sentence.text ||
    !dealSentence(row, t) ||
    (rule && source.email_excerpt) ||
    (rule && source.task_title && !row.pause_ends_at)
  )
    return [];
  return [
    row.mail_coverage_partial && t("home.detail.mailScope"),
    t(rule ? "home.detail.madeByRule" : "home.detail.madeByModel", {
      when: formatDateTime(sentence.made_at, locale, zone),
    }),
  ];
}
