// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../../api/schema";
import {
  HowItStands,
  type StandingSources,
  type StandingVerdict,
} from "../../../design-system/howitstands";
import type { ReadingTone } from "../../../design-system/readingtone";
import {
  type StandingDim,
  StandingDims,
} from "../../../design-system/standingdims";
import type { StatusKind } from "../../../design-system/statusbadge";
import { activityDay } from "../../../format/activitywhen";
import { dealOutcomeKind } from "../../../format/dealstatus";
import {
  formatDayMonth,
  formatDayMonthNearYear,
  formatNumber,
} from "../../../format/format";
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
  useLossReasons,
} from "../../../lib/lossreasons.queries";
import { dealRoleLabel } from "../../../lib/recordlabels";
import { routeHash } from "../../../lib/router";
import { latestWord } from "../../../lib/standinglatest";
import { useViewerZone } from "../../../lib/viewerzone";
import { DealStageLadder } from "../deals.stepper";
import { wonReasonParts } from "../dealwinreason";
import { DealFigures, DealTimeline } from "./dealfigures";
import { closeWords } from "./dealheaderfacts";
import { committeeRows } from "./dealoverviewrows";
import { useStageTimes } from "./dealstagehistory";
import {
  type Committee,
  closeTone,
  committeeOf,
  committeeTone,
  type DealStandingInputs,
  momentumOf,
  momentumTone,
} from "./dealstanding";
import { openDealVerdict } from "./dealverdict";
import { currentReplyTarget } from "./dealwaiting";

type Deal = components["schemas"]["Deal"];

export type DealStandingHead = Readonly<{
  verdict: StandingVerdict;
  // The card's own call, when it made one; the verdict says it in words.
  standing?: string;
  sources: StandingSources;
  // The instant the verdict describes; absent, the page's own read.
  readAt?: string;
}>;

// The ladder sits under the readings rather than beside them: seven stages
// do not fit beside the verdict word.
export function DealHowItStands({
  head,
  inputs,
  onOpenHistory,
}: Readonly<{
  head: DealStandingHead;
  inputs: DealStandingInputs;
  onOpenHistory?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const { deal, stages, ladder } = inputs;
  const subs = useStageSubs(inputs);
  const closed = deal.status !== "open";
  const open = openDealVerdict(head.verdict, head.standing, inputs, {
    t,
    locale,
    zone,
  });
  const reasons = useLossReasons(deal.status === "lost").data;
  const verdict = closedVerdict(deal, { t, locale, zone }, reasons) ?? open;
  // A closed deal, or a fact that replaced the card's call, is read off the
  // record now, not off the card's last read.
  const fromRecords =
    closed ||
    open.word !== head.verdict.word ||
    open.sentence !== head.verdict.sentence;
  const readAt = fromRecords ? inputs.asOf : (head.readAt ?? inputs.asOf);
  return (
    <HowItStands
      date={formatDayMonth(readAt, locale, zone)}
      sources={fromRecords ? { by: "records" } : head.sources}
      verdict={verdict}
      latest={latestWord(inputs.activities, {
        t,
        locale,
        zone,
        record: zone,
        asOf: inputs.asOf,
        onOpen: onOpenHistory,
      })}
      heroLayout="below"
      hero={
        <DealStageLadder
          deal={deal}
          stages={stages}
          variant="bars"
          tone={ladderTone(deal, verdict.tone)}
          subs={subs}
          advancing={ladder.advancing}
          advanceRefused={ladder.advanceRefused}
          pipelineRetired={ladder.pipelineRetired}
          refusedReasonId={ladder.refusedReasonId}
          onAdvance={ladder.onAdvance}
        />
      }
      dims={
        <StandingDims
          label={t("deal.standing.dims")}
          dims={dealDims(inputs, { t, locale, zone })}
        />
      }
      timeline={<DealTimeline inputs={inputs} onOpenHistory={onOpenHistory} />}
      figures={<DealFigures inputs={inputs} />}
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

// A closed deal's outcome in the reading words, so the verdict and the ladder
// colour it as its status badge does.
const OUTCOME_TONE: Readonly<Record<StatusKind, ReadingTone>> = {
  done: "success",
  neutral: "neutral",
  attention: "warning",
  failure: "danger",
};

function outcomeTone(status: string): ReadingTone {
  return OUTCOME_TONE[dealOutcomeKind(status)];
}

// A closed deal stands in its outcome's colour, whatever the last reading
// said. An open deal stands in the verdict's colour.
function ladderTone(deal: Deal, verdictTone: ReadingTone): ReadingTone {
  const closed = deal.status === "won" || deal.status === "lost";
  return closed ? outcomeTone(deal.status) : verdictTone;
}

// The line under each rung: how many days the deal spent there. The history
// is a human's read only, so for any other reader no rung has a line.
function useStageSubs(
  inputs: DealStandingInputs,
): ReadonlyMap<string, ReactNode> {
  const { locale } = useLocale();
  const times = useStageTimes(inputs);
  return new Map(
    [...(times ?? [])].map(([id, time]) => [
      id,
      translatePlural(
        locale,
        time.current ? "standing.daysNow" : "standing.days",
        time.days,
        { count: formatNumber(time.days, locale) },
      ),
    ]),
  );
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
  return [
    momentumDim(deal, new Date(inputs.asOf), words),
    riskDim(inputs, words),
    committee,
  ];
}

// What the records already flag, counted rather than scored: nothing on the
// wire rates a deal's risk, so the reading is the findings themselves. A
// finding the page cannot see is not "none found".
export function riskDim(
  { deal, card, coverage }: DealStandingInputs,
  { t, locale, zone }: Words,
): StandingDim {
  const base = { key: "risk", label: t("deal.standing.risk") };
  const closeDays = closeWords(deal, locale, zone, t).daysLeft;
  const signals = [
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
  if (signals.length > 0) {
    return {
      ...base,
      value: translatePlural(
        locale,
        "deal.standing.risk.found",
        signals.length,
        {
          count: formatNumber(signals.length, locale),
        },
      ),
      sub: signals
        .slice(0, 2)
        .map((signal) => signal.title)
        .join(" · "),
      tone: "warning",
      peek: { head: t("deal.standing.peek.risk"), items: signals },
    };
  }
  // "None found" is a finding only about a committee somebody has named. On a
  // deal nobody sits on, no rule has anything to flag, which is no all-clear.
  const committee = committeeOf(coverage.coverage, coverage.withheld);
  if (card !== undefined && committee.state === "read" && committee.named > 0) {
    return { ...base, value: t("deal.standing.risk.none"), tone: "success" };
  }
  return {
    ...base,
    value: t(
      coverage.withheld
        ? "record.notShown"
        : committee.state === "read" && card !== undefined
          ? "standing.notAssessed"
          : "deal.standing.committee.unread",
    ),
    tone: "neutral",
  };
}

function momentumDim(
  deal: Deal,
  asOf: Date,
  { t, locale, zone }: Words,
): StandingDim {
  const momentum = momentumOf(deal, asOf);
  const day = (iso: string) => formatDayMonth(iso, locale, zone);
  const base = {
    key: "momentum",
    label: t("deal.standing.momentum"),
    tone: momentumTone(momentum),
  };
  switch (momentum.state) {
    case "stalled":
      return {
        ...base,
        value: t("deal.stalledBadge"),
        sub: momentum.since
          ? t("deal.standing.momentum.stalledSub", {
              date: activityDay(
                momentum.since,
                momentum.precision,
                locale,
                zone,
                formatDayMonth,
              ),
            })
          : undefined,
      };
    case "on_hold":
      return {
        ...base,
        value: t("deal.standing.momentum.onHold"),
        sub: t("deal.standing.momentum.onHoldSub", {
          date: day(momentum.until),
        }),
      };
    case "active":
      return {
        ...base,
        value: t("deal.standing.momentum.active"),
        sub: t("deal.standing.momentum.activeSub", {
          date: activityDay(
            momentum.last,
            momentum.precision,
            locale,
            zone,
            formatDayMonth,
          ),
        }),
      };
    default:
      return { ...base, value: t("deal.standing.momentum.quiet") };
  }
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
