// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The readings the Focus card draws for a deal, worked out from rows the deal
// page already holds. Nothing here formats a word: each reading says what it
// found, and dealhowitstands.tsx says it in the reader's language.

import type { components } from "../../../api/schema";
import type { ReadingTone } from "../../../design-system/readingtone";
import type { TimelineHistory } from "../../../design-system/standingtimeline.zoombar";
import {
  activityIsAhead,
  type OccurredPrecision,
} from "../../../format/activitywhen";
import { calendarDaysBetween } from "../../../format/format";
import { readerOpens } from "../../../lib/standingmarks";
import { committeeContacts, ghostCount } from "./dealcommittee";

type Deal = components["schemas"]["Deal"];
type Stage = components["schemas"]["Stage"];
type Offer = components["schemas"]["Offer"];
type Activity = components["schemas"]["Activity"];
type DealCoverage = components["schemas"]["DealCoverage"];
type DealStatusCard = components["schemas"]["DealStatusCard"];
type FieldHistoryEntry = components["schemas"]["FieldHistoryEntry"];

/** The ladder's write path, owned by the screen that holds the close dialog. */
export type DealLadderControl = Readonly<{
  advancing: boolean;
  advanceRefused: boolean;
  /** The deal's pipeline is retired, so its stages are shown and not offered. */
  pipelineRetired?: boolean;
  refusedReasonId?: string;
  onAdvance: (toStage: Stage) => void;
}>;

/** What the deal page already holds that the card reads from. */
export type DealStandingInputs = Readonly<{
  deal: Deal;
  // Sorted by position.
  stages: readonly Stage[];
  // The instant the page was read at: where today stands on the axis.
  asOf: string;
  activities: readonly Activity[];
  // The newest message the other side wrote, read by the server over every
  // row rather than off the loaded page.
  lastInbound?: Activity;
  // The list `activities` came from, which pages older rows in for the line.
  history?: TimelineHistory;
  offers: readonly Offer[] | undefined;
  coverage: Readonly<{
    coverage?: DealCoverage;
    withheld: boolean;
    pending: boolean;
  }>;
  card?: DealStatusCard;
  ladder: DealLadderControl;
}>;

/**
 * The tone of the model's standing. A word this build does not know is
 * neutral, never the all-clear.
 */
export function dealVerdictTone(standing: string | undefined): ReadingTone {
  switch (standing) {
    case "live":
      return "success";
    case "drifting":
      return "warning";
    case "blocked":
    case "cold":
      return "danger";
    default:
      return "neutral";
  }
}

/**
 * How many records the verdict's reasoning cites, each counted once however
 * many of its sentences cite it.
 */
export function verdictSourceCount(card: DealStatusCard): number {
  const cited = new Set<string>();
  for (const sentence of card.verdict?.because.sentences ?? []) {
    for (const evidence of sentence.evidence) {
      cited.add(`${evidence.entity_type}:${evidence.entity_id}`);
    }
  }
  return cited.size;
}

export type Momentum =
  | Readonly<{
      state: "stalled";
      since?: string;
      precision: OccurredPrecision;
    }>
  | Readonly<{ state: "on_hold"; until: string }>
  | Readonly<{ state: "active"; last: string; precision: OccurredPrecision }>
  | Readonly<{ state: "quiet" }>;

/**
 * Whether the buyer's wait date still pauses the deal at `now`. The server ends
 * the pause at `waitEndsAt`, the start of that day in the deal owner's zone.
 * The page reads that instant. It never re-cuts the date in the viewer's zone.
 * A server that sends no instant is read as UTC midnight.
 */
export function waitHolds(
  waitUntil: string | null | undefined,
  waitEndsAt: string | null | undefined,
  now: Date,
): waitUntil is string {
  if (!waitUntil) return false;
  return Date.parse(waitEndsAt ?? waitUntil) > now.getTime();
}

/**
 * Whether the deal is moving. `stalled` is the server's flag. The server
 * already lifts it while the buyer asked us to wait. So a wait date reads as
 * on hold only on a deal that is not stalled, and only until that day.
 */
export function momentumOf(
  deal: Pick<
    Deal,
    | "stalled"
    | "wait_until"
    | "wait_ends_at"
    | "last_activity_at"
    | "last_activity_precision"
  >,
  now: Date,
): Momentum {
  const precision = deal.last_activity_precision ?? "instant";
  if (deal.stalled) {
    return deal.last_activity_at
      ? { state: "stalled", since: deal.last_activity_at, precision }
      : { state: "stalled", precision };
  }
  if (waitHolds(deal.wait_until, deal.wait_ends_at, now)) {
    return { state: "on_hold", until: deal.wait_until };
  }
  if (deal.last_activity_at) {
    return { state: "active", last: deal.last_activity_at, precision };
  }
  return { state: "quiet" };
}

export function momentumTone(momentum: Momentum): ReadingTone {
  switch (momentum.state) {
    case "stalled":
      return "danger";
    case "active":
      return "success";
    default:
      return "neutral";
  }
}

export type Committee =
  | Readonly<{ state: "unknown" }>
  | Readonly<{ state: "read"; named: number; engaged: number; gaps: number }>;

/**
 * Who is named on the buying side, and how many seats the coverage rules say
 * are missing. There is no fixed list of roles to count against, so the
 * reading never says "of N". Withheld, pending and failed all read as
 * unknown: none of them says who is on the deal.
 */
export function committeeOf(
  coverage: DealCoverage | undefined,
  withheld: boolean,
): Committee {
  // A reply without its seats is not a reading of who is on the deal.
  if (!coverage?.stakeholders || withheld) {
    return { state: "unknown" };
  }
  const contacts = committeeContacts(coverage.stakeholders);
  return {
    state: "read",
    named: contacts.length,
    engaged: contacts.filter((contact) => contact.engaged).length,
    gaps: ghostCount(coverage.risks ?? []),
  };
}

// One seat or none is a deal that runs through one seat, which is the risk
// the committee reading exists to show.
export function committeeTone(committee: Committee): ReadingTone {
  if (committee.state === "unknown") {
    return "neutral";
  }
  if (committee.named <= 1) {
    return "danger";
  }
  return committee.gaps > 0 ? "warning" : "success";
}

/**
 * How far the close date can be believed. A machine-moved date and a date in
 * the past on an open deal both ask for a look. A closed deal's date is when
 * it closed.
 */
export function closeTone(
  deal: Pick<Deal, "expected_close_date" | "close_date_provisional" | "status">,
  daysLeft: number | undefined,
): ReadingTone {
  if (!deal.expected_close_date) {
    return "neutral";
  }
  if (deal.status !== "open") {
    return "success";
  }
  if (daysLeft !== undefined && daysLeft < 0) {
    return "danger";
  }
  return deal.close_date_provisional ? "warning" : "success";
}

/**
 * When the deal entered each stage, from the advance rows of its field
 * history. A stage visited twice keeps its latest entry, because the time
 * spent there now runs from the last arrival. A history may be whole but have
 * no creation row (an import). Then the deal's creation dates the stage the
 * first advance left, as it dates the stage of a deal that never moved. A cut
 * history dates nothing it cannot see.
 */
export function stageEntries(
  history: readonly FieldHistoryEntry[],
  deal: Pick<Deal, "created_at" | "stage_id">,
  complete: boolean,
): ReadonlyMap<string, string> {
  const entries = new Map<string, string>();
  const rows = history
    .filter((row) => row.field === "stage_id" && row.new_value)
    .sort((a, b) => Date.parse(a.changed_at) - Date.parse(b.changed_at));
  const first = rows[0];
  const startedIn = first ? first.old_value : deal.stage_id;
  if (complete && startedIn) {
    entries.set(startedIn, deal.created_at);
  }
  for (const row of rows) {
    if (row.new_value) {
      entries.set(row.new_value, row.changed_at);
    }
  }
  return entries;
}

export type StageTime = Readonly<{ days: number; current: boolean }>;

/**
 * Whole days spent in each open stage the deal has passed or stands in. They run from
 * its entry to the next stage's entry, and for the current one to `asOf`. A
 * stage with no known entry gets no reading rather than a guess.
 */
export function stageTimes({
  stages,
  currentId,
  entries,
  asOf,
  zone,
}: Readonly<{
  stages: readonly Pick<Stage, "id">[];
  currentId: string | null;
  entries: ReadonlyMap<string, string>;
  asOf: string;
  zone: string;
}>): ReadonlyMap<string, StageTime> {
  const times = new Map<string, StageTime>();
  const dated = stages
    .map((stage) => ({ id: stage.id, at: entries.get(stage.id) }))
    .filter((stage): stage is { id: string; at: string } => Boolean(stage.at))
    .sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  dated.forEach((stage, index) => {
    const current = stage.id === currentId;
    const next = dated[index + 1];
    const end = current || !next ? asOf : next.at;
    if (!current && !next) {
      return;
    }
    times.set(stage.id, {
      days: calendarDaysBetween(new Date(stage.at), new Date(end), zone),
      current,
    });
  });
  return times;
}

/**
 * The offer that stands is the accepted one, because accepting it set the
 * deal's value. Without one, it is the latest draft or sent offer.
 * A rejected or expired offer says nothing about what the deal will be.
 */
export function standingOffer(
  offers: readonly Offer[] | undefined,
): Offer | undefined {
  const live = (offers ?? []).filter((offer) => !offer.archived_at);
  const latest = (candidates: Offer[], at: (offer: Offer) => string) =>
    candidates.reduce<Offer | undefined>(
      (best, offer) =>
        !best || Date.parse(at(offer)) > Date.parse(at(best)) ? offer : best,
      undefined,
    );
  const accepted = live.filter((offer) => offer.status === "accepted");
  if (accepted.length > 0) {
    return latest(accepted, (offer) => offer.accepted_at ?? offer.created_at);
  }
  return latest(
    live.filter((offer) => offer.status === "draft" || offer.status === "sent"),
    (offer) => offer.created_at,
  );
}

export type NextStep = Readonly<{
  kind: "meeting" | "task";
  at: string;
  // A task's due time is a deadline; a meeting's is as exact as the meeting.
  precision: OccurredPrecision;
  subject?: string;
}>;

/**
 * The next dated thing on the deal: a booked meeting ahead of `asOf`, else
 * the open task due soonest. Read off the loaded page of the timeline, so a
 * step on an older page is not found. The figure then says none is on hand
 * rather than inventing one.
 */
export function nextStepOf(
  activities: readonly Activity[],
  asOf: string,
  record: string,
): NextStep | undefined {
  const now = Date.parse(asOf);
  const opened = activities.filter(readerOpens);
  const meeting = soonest(
    opened.filter(
      (row) =>
        row.kind === "meeting" &&
        row.meeting_status === "booked" &&
        activityIsAhead(row.occurred_at, row.occurred_precision, now, record),
    ),
    (row) => row.occurred_at,
  );
  if (meeting) {
    return stepOf(
      "meeting",
      meeting.occurred_at,
      meeting.occurred_precision,
      meeting,
    );
  }
  const task = soonest(
    opened.filter((row) => row.kind === "task" && !row.is_done),
    (row) => row.due_at ?? undefined,
  );
  return task?.due_at
    ? stepOf("task", task.due_at, "instant", task)
    : undefined;
}

function stepOf(
  kind: NextStep["kind"],
  at: string,
  precision: OccurredPrecision,
  row: Activity,
): NextStep {
  const step: NextStep = { kind, at, precision };
  return row.subject ? { ...step, subject: row.subject } : step;
}

function soonest(
  rows: readonly Activity[],
  dateOf: (row: Activity) => string | undefined,
): Activity | undefined {
  let best: Activity | undefined;
  for (const row of rows) {
    const at = dateOf(row);
    if (!at) {
      continue;
    }
    const bestAt = best ? dateOf(best) : undefined;
    if (!bestAt || Date.parse(at) < Date.parse(bestAt)) {
      best = row;
    }
  }
  return best;
}
