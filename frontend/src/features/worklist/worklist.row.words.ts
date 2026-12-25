// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What a row of the full Worklist says, in the words every list of work shares.
// Its second line says what the time and the title could not tell the reader.

import { formatActivityWhen } from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import { translatePlural } from "../../i18n";
import type { DealWords } from "../../lib/homedealrow";
import { valueFor } from "../../lib/labelfor";
import { itemKind } from "../../lib/workkind";
import {
  partyName,
  phrasedReasons,
  reasonText,
  saysReadOnly,
  whenText,
} from "../../lib/worklistcopy";
import { noticeDetail, sharedResponsibility } from "../../lib/worklistreader";
import { type KnownReason, known } from "../../lib/worklistreasoncensus";
import { detailWords } from "../../lib/worklistvoice";
import {
  entryWait,
  itemWorkWords,
  useWorkWords,
  type WorkRowWords,
  type WorkWords,
} from "../../lib/workrow";
import { businessReplyAccount } from "./worklist.businessreply";
import { consequenceLine } from "./worklist.consequence";
import { useDepartedOwner } from "./worklist.departedowner";
import { namedMembers } from "./worklist.destinations";
import { hostText } from "./worklist.meetingparties";
import { isPinned } from "./worklist.pinmark";
import type { WorklistItem } from "./worklist.queries";
import { preparationWords } from "./worklist.ready";
import { meetingAsk } from "./worklistask";

/**
 * Whether a reason says something the row's time, title and group do not.
 * An `untimed` one does only on a row that shows no time.
 */
const TELLS_MORE: Readonly<Record<KnownReason, boolean | "untimed">> = {
  buyer_wrote_last: "untimed",
  due_today: "untimed",
  first_asked: "untimed",
  meeting_soon: "untimed",
  met_days_ago: "untimed",
  no_reply_days: "untimed",
  overdue: "untimed",
  reminder_due: "untimed",
  response_due_soon: "untimed",
  response_overdue: "untimed",
  stale: "untimed",
  waiting_days: "untimed",
  you_wrote_last: "untimed",
  // How the row ranks.
  below_material: false,
  material: false,
  routine: false,
  // Said in words of their own on the same line.
  meeting_unprepared: false,
  pinned: false,
  account_termination: true,
  addressed_elsewhere: true,
  approved_and_failed: true,
  asks_nothing: true,
  bcc_from_stranger: true,
  blocks_customer_work: true,
  champion_unknown: true,
  closing_soon: true,
  could_not_send: true,
  earlier_requests: true,
  expected_revenue: true,
  legal_deadline: true,
  link_off_sender: true,
  meeting_booked: true,
  no_attendee_on_file: true,
  no_champion: true,
  no_next_step: true,
  no_reply_history: true,
  non_buyer_request: true,
  nothing_sent_since: true,
  opened_overdue: true,
  outcome_unrecorded: true,
  promised: true,
  quiet_days: true,
  read_only: true,
  repeated_failure: true,
  unassigned: true,
};

/** Where the sentence a source sends beside its title is read. */
const DETAIL_PLACE: Readonly<Record<WorklistItem["source"], "line" | "under">> =
  {
    // A fault or a question is decided on its sentence, so it is never cut.
    ai_work_health: "under",
    automation_run: "under",
    booking_health: "under",
    bounce: "under",
    capture_health: "under",
    domain_question: "under",
    failed_approval: "under",
    introduction_request: "under",
    undelivered: "under",
    approval: "line",
    awaiting_reply: "line",
    batch: "line",
    brief_item: "line",
    contact_case: "line",
    conversation_claim: "line",
    customer_waiting: "line",
    deal_at_risk: "line",
    deal_suggestion: "line",
    dedupe_candidate: "line",
    dsr: "line",
    lead_response: "line",
    meeting: "line",
    meeting_follow_up: "line",
    meeting_outcome: "line",
    notice: "line",
    notice_case: "line",
    recipient_suggestion: "line",
    relationship_decay: "line",
    tag_suggestion: "line",
    task: "line",
    weekly_commitment: "line",
  };

export type RowLine = Pick<WorkRowWords, "who" | "mark" | "time"> &
  Readonly<{
    /** The second line: what to do, then what else a reader must know. */
    detail?: string;
    /** The sentence that stands whole under the row. */
    note?: string;
  }>;

export function useRowLine(
  item: WorklistItem,
  {
    allowPin,
    opensMail,
    unavailable,
  }: Readonly<{
    allowPin: boolean;
    /** The row opens its message, which its preview would only repeat. */
    opensMail: boolean;
    unavailable: boolean;
  }>,
): RowLine {
  const words = useWorkWords();
  const { t, locale, viewer } = words;
  const departed = useDepartedOwner(item, t);
  const { who, what, mark, time } = itemWorkWords(item, words);
  const said = opensMail ? undefined : saidBeside(item, words);
  const under = valueFor(DETAIL_PLACE, item.source, "line") === "under";
  const parts = [
    item.business_reply ? businessReplyAccount(item, words) : what,
    aboutActivity(item),
    preparationWords(item, t),
    under ? undefined : said,
    namedMembers(item).join(" · "),
    item.move?.reason,
    // The one worth a glance. What a deal is worth is in its details.
    reasonsBeside(item, words, time !== undefined).find(({ money }) => !money)
      ?.text,
    time ? undefined : dateBeside(item, words),
    hostText(item, viewer?.id, t),
    sharedResponsibility(item, locale, t),
    departed,
    allowPin && isPinned(item) ? t("worklist.pinnedMark") : undefined,
    unavailable ? t("worklist.sourceUnavailable") : undefined,
  ].filter((part): part is string => tellsMoreThan({ who, mark }, part));
  return {
    who,
    mark,
    time,
    detail: [...new Set(parts)].join(" · ") || undefined,
    // A changed meeting asks its question whole.
    note: under ? said : meetingAsk(item, t),
  };
}

// A row's own title can hold what a part says. A record's name says nothing of the work.
const tellsMoreThan = (
  { who, mark }: Pick<WorkRowWords, "who" | "mark">,
  part: string | false | null | undefined,
) => Boolean(part) && (mark ? part !== who : !who.includes(part || " "));

/** Why the row is on the list, whole, for a drawer that is headed by its record. */
export type WhyNow = Readonly<{
  facts: readonly string[];
  late: boolean;
  /** The source's own sentence. */
  said: DealWords;
  /** The line counts the wait or the silence, so nothing below dates it again. */
  waits: boolean;
}>;

// Faults whose title says what happened, so the day beside it tells the event.
const TITLED_EVENTS: ReadonlySet<WorklistItem["source"]> = new Set([
  "automation_run",
  "bounce",
  "failed_approval",
  "undelivered",
]);

export function useWhyNow(item: WorklistItem): WhyNow {
  const words = useWorkWords();
  const { t, locale, viewer } = words;
  const departed = useDepartedOwner(item, t);
  const { who, step, mark, time } = itemWorkWords(item, words);
  const wait = entryWait({ kind: "other", item }, words);
  const quiet = quietFor(item, words);
  // The open message says its own subject and its own words.
  const message = opensMessage(item);
  // A quiet contact's date is among the facts, as the last contact.
  const dated =
    time || item.source === "relationship_decay"
      ? undefined
      : dateBeside(item, words);
  const facts = [
    item.business_reply && businessReplyAccount(item, words),
    quiet ?? (message ? undefined : step),
    wait?.text ?? (quiet ? undefined : time?.spoken),
    aboutActivity(item),
    preparationWords(item, t),
    item.move?.reason,
    ...reasonsBeside(item, words, time !== undefined).map(({ text }) => text),
    // The served reason for it already says that a legal deadline runs.
    item.because.some(({ kind }) => kind === "legal_deadline")
      ? undefined
      : consequenceLine(item, t),
    dated,
    hostText(item, viewer?.id, t),
    sharedResponsibility(item, locale, t),
    departed,
  ].filter((fact): fact is string => tellsMoreThan({ who, mark }, fact));
  const detail = message ? undefined : noticeDetail(item, viewer, t);
  return {
    facts: [...new Set(facts)],
    late: wait?.late ?? time?.late === true,
    said:
      detail && detail !== item.verdict?.line && !facts.includes(detail)
        ? detailWords(item, detail, t)
        : {},
    waits:
      Boolean(wait ?? quiet) ||
      item.source === "awaiting_reply" ||
      item.source === "relationship_decay" ||
      (dated !== undefined && TITLED_EVENTS.has(item.source)),
  };
}

/** A customer's message, which the details open in place. */
export const opensMessage = (item: WorklistItem): boolean =>
  item.source === "customer_waiting" && Boolean(item.email_summary);

// The deal's silence and its days, in one phrase.
function quietFor(
  { source, kind, deal }: WorklistItem,
  { locale }: WorkWords,
): string | undefined {
  const days = deal?.quiet_days;
  if (source !== "deal_at_risk" || kind === "close_overdue" || !days)
    return undefined;
  return translatePlural(locale, "workRow.quietFor", days, {
    days: formatNumber(days, locale),
  });
}

// The message or the meeting a row is about, which has no mark of its own.
const aboutActivity = ({ subject, title }: WorklistItem) =>
  subject?.type === "activity" && !title?.includes(subject.label ?? "")
    ? subject.label
    : undefined;

// The source's own sentence, in the reader's language and quoted where it is
// somebody's words. An assessment the row can open is not said here too.
function saidBeside(
  item: WorklistItem,
  { t, viewer }: WorkWords,
): string | undefined {
  const detail = noticeDetail(item, viewer, t);
  if (!detail || detail === item.verdict?.line) return undefined;
  const { said, plain, quote } = detailWords(item, detail, t);
  return said ?? plain ?? quote;
}

// A newer server can send a reason this build has no words for.
const tellsMore = (kind: WorklistItem["because"][number]["kind"]) =>
  known(kind) ? valueFor(TELLS_MORE, kind, false) : false;

// Why the row draws no verb comes first, then what the row says nowhere else, and
// last what a missing time would have said.
const reasonRank = (reason: WorklistItem["because"][number]) => {
  if (saysReadOnly(reason) || reason.kind === "no_attendee_on_file") return 0;
  return tellsMore(reason.kind) === true ? 1 : 2;
};

// The reasons that say what the time and the title do not, the first to know first.
function reasonsBeside(
  item: WorklistItem,
  { t, locale, zone }: WorkWords,
  timed: boolean,
): readonly Readonly<{ text: string; money: boolean }>[] {
  return phrasedReasons(item, timed)
    .filter(({ kind }) => {
      // A quiet deal's time is how long it has been quiet.
      if (kind === "quiet_days" && item.source === "deal_at_risk" && timed)
        return false;
      const tells = tellsMore(kind);
      return tells === "untimed" ? !timed : tells;
    })
    .sort((a, b) => reasonRank(a) - reasonRank(b))
    .flatMap((reason) => {
      const text = reasonText(reason, t, locale, zone, partyName(item));
      return text ? [{ text, money: reason.value?.kind === "money" }] : [];
    });
}

// A date that is no deadline of the reader's: when a notice's change was made, or
// when a run failed. That tells one failure from the next. An undated task says
// nothing.
function dateBeside(
  item: WorklistItem,
  { t, locale, zone, companyZone, now }: WorkWords,
): string | undefined {
  if (item.source === "task") return undefined;
  const when = whenText(item, t, locale, zone, companyZone, new Date(now));
  if (when) return when;
  return item.occurred_at && itemKind(item) === "upkeep"
    ? formatActivityWhen(
        item.occurred_at,
        item.occurred_precision,
        locale,
        zone,
      )
    : undefined;
}
