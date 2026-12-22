// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../../api/schema";
import type { ReadingTone } from "../../../design-system/readingtone";
import {
  type StandingDim,
  StandingDims,
} from "../../../design-system/standingdims";
import type { StatusKind } from "../../../design-system/statusbadge";
import { dealOutcomeKind } from "../../../format/dealstatus";
import { formatDayMonthNearYear, formatNumber } from "../../../format/format";
import {
  type Locale,
  type Translator,
  translatePlural,
  useLocale,
  useT,
} from "../../../i18n";
import {
  type LossReason,
  lostReasonParts,
} from "../../../lib/lossreasons.queries";
import { dealRoleLabel } from "../../../lib/recordlabels";
import { routeHash } from "../../../lib/router";
import type {
  StandingSources,
  StandingVerdict,
} from "../../../lib/standingverdict";
import { useViewerZone } from "../../../lib/viewerzone";
import { wonReasonParts } from "../dealwinreason";
import {
  championQuestion,
  engagedQuestion,
  obligationQuestion,
} from "./dealfacts";
import { closeWords } from "./dealheaderfacts";
import { committeeRows } from "./dealoverviewrows";
import {
  type Committee,
  closeTone,
  committeeOf,
  committeeTone,
  type DealStandingInputs,
} from "./dealstanding";
import { currentReplyTarget } from "./dealwaiting";

type Deal = components["schemas"]["Deal"];

export type DealStandingHead = Readonly<{
  verdict: StandingVerdict;
  // The sentence is a task's title or the buyer's words, not Margince's.
  typed?: boolean;
  // The records a written verdict's sentence cites, drawn under it.
  receipts?: ReactNode;
  // The rows those receipts name.
  receiptIds?: readonly string[];
  // The card's own call, when it made one; the verdict says it in words.
  standing?: string;
  sources: StandingSources;
  // The instant the verdict describes; absent, the page's own read.
  readAt?: string;
  // The head is Home's row for the deal. Nothing on the record overrides it.
  fromHome?: boolean;
}>;

/**
 * What the deal's status rests on, behind the Focus card's Breakdown: the
 * three readings, each with what it counts. The stage ladder opens from the
 * stage chip in the head.
 */
export function DealMeasures({
  inputs,
}: Readonly<{ inputs: DealStandingInputs }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <StandingDims
      label={t("deal.standing.dims")}
      dims={dealDims(inputs, { t, locale, zone })}
    />
  );
}

/**
 * Won and lost are final, so a closed deal heads the card with its outcome and
 * the day it came. That holds whatever the last reading of the open deal said.
 * A loss, or a win without a contract, names its reason beside the day, and
 * what the rep wrote goes under both. An open deal has no outcome to head with.
 */
export function closedVerdict(
  deal: Pick<
    Deal,
    | "status"
    | "closed_at"
    | "lost_reason"
    | "lost_reason_code"
    | "won_without_contract_reason"
    | "won_without_contract_detail"
  >,
  { t, locale, zone }: Words,
  reasons?: readonly LossReason[],
): StandingVerdict | undefined {
  if (deal.status === "open") {
    return undefined;
  }
  const why = closeReason(deal, t, reasons);
  const lines = [
    deal.closed_at
      ? t("deal.standing.closedOn", {
          date: formatDayMonthNearYear(
            deal.closed_at,
            locale,
            zone,
            new Date(),
          ),
        })
      : undefined,
    why.label,
  ].filter(Boolean);
  return {
    word: t(deal.status === "won" ? "deals.statusWon" : "deals.statusLost"),
    sentence: lines.length > 0 ? lines.join(" · ") : undefined,
    ...(why.note ? { note: why.note } : {}),
    tone: outcomeTone(deal.status),
  };
}

function closeReason(
  deal: Parameters<typeof closedVerdict>[0],
  t: Translator,
  reasons?: readonly LossReason[],
): { label?: string; note?: string } {
  if (deal.status === "lost") {
    return lostReasonParts(deal, reasons);
  }
  const { label, detail } = wonReasonParts(deal, t);
  return { label, note: detail };
}

// A closed deal's outcome in the reading words, so the verdict and the stage
// ladder colour it as its status badge does.
const OUTCOME_TONE: Readonly<Record<StatusKind, ReadingTone>> = {
  done: "success",
  neutral: "neutral",
  attention: "warning",
  failure: "danger",
};

export function outcomeTone(status: string): ReadingTone {
  return OUTCOME_TONE[dealOutcomeKind(status)];
}

type Words = Readonly<{ t: Translator; locale: Locale; zone: string }>;

// Momentum and risk read a deal still to be decided. Once it is won or lost
// neither has anything left to say, and who sat on the deal is what remains.
export function dealDims(
  inputs: DealStandingInputs,
  words: Words,
): StandingDim[] {
  const { deal, coverage } = inputs;
  const committee = coverageDim(
    committeeOf(coverage.coverage, coverage.withheld),
    coverage,
    words,
  );
  if (deal.status !== "open") {
    return [committee];
  }
  // Three questions in place of one verdict. Each answers from its own fact
  // and names the source beside it.
  const owed = dealRisks(inputs, words)
    .filter((risk) => risk.key === "reply" || risk.key === "close")
    .map((risk) => risk.title);
  return [
    engagedQuestion(inputs, words),
    championQuestion(inputs, words),
    obligationQuestion(inputs, words, owed),
  ];
}

/** The findings that name a dated obligation: a reply owed, a passed close, and
 *  the coverage rules' risks unless they were withheld. The Focus card names the
 *  first as its driver. */
export function dealRisks(
  { deal, card, coverage }: DealStandingInputs,
  { t, locale, zone }: Words,
): { key: string; title: string; sub?: string }[] {
  const closeDays = closeWords(deal, locale, zone, t).daysLeft;
  return [
    ...(card && currentReplyTarget(card)
      ? [{ key: "reply", title: t("deal.standing.risk.replyOwed") }]
      : []),
    ...(closeTone(deal, closeDays) === "danger"
      ? [{ key: "close", title: t("deal.standing.risk.closePassed") }]
      : []),
    ...(coverage.withheld ? [] : (coverage.coverage?.risks ?? [])).map(
      (risk, index) => ({
        key: `${risk.kind}-${index}`,
        title: t(`coverage.risk.${risk.kind}`),
        sub: risk.summary,
      }),
    ),
  ];
}

function coverageDim(
  committee: Committee,
  { coverage, withheld }: DealStandingInputs["coverage"],
  { t, locale }: Words,
): StandingDim {
  const base = {
    key: "coverage",
    label: t("deal.standing.coverage"),
    tone: committeeTone(committee),
  };
  if (committee.state === "unknown") {
    return {
      ...base,
      value: t(withheld ? "record.notShown" : "deal.standing.committee.unread"),
    };
  }
  const { seats, gaps } = committeeRows(coverage, t, (role) =>
    dealRoleLabel(role, t),
  );
  return {
    ...base,
    peek:
      seats.length + gaps.length > 0
        ? {
            on: "both",
            head: t("deal.standing.peek.committee"),
            items: [
              ...seats.map((seat) => ({
                key: seat.key,
                title: seat.name ?? t("coverage.seatWithheld"),
                sub: seat.sub,
                href: seat.name
                  ? routeHash({ screen: "contacts", id: seat.key })
                  : undefined,
              })),
              ...gaps.map((gap) => ({
                key: gap.key,
                title: gap.title,
                right: t("deal.committee.legendGap"),
              })),
            ],
          }
        : undefined,
    value:
      committee.named === 0
        ? t("deal.standing.committee.none")
        : translatePlural(
            locale,
            "deal.standing.committee.named",
            committee.named,
            { count: formatNumber(committee.named, locale) },
          ),
    sub:
      committee.gaps > 0
        ? translatePlural(
            locale,
            "deal.standing.committee.gaps",
            committee.gaps,
            { count: formatNumber(committee.gaps, locale) },
          )
        : translatePlural(
            locale,
            "deal.standing.committee.engaged",
            committee.engaged,
            { count: formatNumber(committee.engaged, locale) },
          ),
  };
}
