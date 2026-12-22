import type { useInteractionLabel } from "../../components/interactionchrome";
import { activityTimeline } from "../../design-system/activitytimeline";
import { markdownLines } from "../../design-system/markdown-text";
import type { ReadingTone } from "../../design-system/readingtone";
import { groupChronology } from "../../design-system/timelinegroups";
import {
  activityDay,
  activityHasHappened,
  type OccurredPrecision,
} from "../../format/activitywhen";
import { primaryPhone } from "../../format/contacturi";
import { formatDayMonth } from "../../format/format";
import type { Locale, Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { callOutcomeLabel } from "../../lib/calloutcome";
import {
  authorName,
  contactRole,
  owesOrIsOwed,
  writtenByPageContact,
  writtenByReader,
} from "../../lib/messagevoice";
import type { SourceRef } from "../../lib/opensource";
import type { Activity, Contact360 } from "./contactmemory";
import type { OverviewRow } from "./contactoverview.rows";

type InteractionLabel = ReturnType<typeof useInteractionLabel>;
type Entry = NonNullable<Contact360["conversation_memory"]>[number];
type Status = Entry["status"];

/** One conversation as a card row, with the source it opens, if any. */
export type MemoryRow = OverviewRow &
  Readonly<{
    kind: Activity["kind"];
    source: SourceRef | null;
    context?: string;
  }>;

type Said = Readonly<{
  key: string;
  kind: Activity["kind"];
  provider: string | null;
  row: Activity | null;
  occurredAt: string;
  occurredPrecision: OccurredPrecision;
  title: string;
  status: Status;
  source: SourceRef | null;
}>;

/**
 * What was said lately, newest first. It comes from the thread projection when
 * the server has filled it, else from the timeline the page already read. The
 * timeline is folded into conversations the way the History tab folds it.
 */
export function memoryRows(
  view: Contact360,
  t: Translator,
  interactionLabel: InteractionLabel,
  locale: Locale,
  recordZone: string,
): MemoryRow[] {
  const entries = view.conversation_memory ?? [];
  const timeline = folded(view, t, recordZone);
  const notes = timeline.filter(
    (row) => row.kind === "note" && row.row?.content_state === "available",
  );
  const projected = entries
    .filter(
      (entry) =>
        entry.channel !== "note" ||
        notes.some((row) => row.key === entry.first_activity_id),
    )
    .map((entry) => fromEntry(entry, view));
  const seen = new Set(projected.map((row) => row.source?.id));
  const said = (
    entries.length > 0
      ? [...projected, ...notes.filter((row) => !seen.has(row.key))]
      : timeline.filter(
          (row) =>
            row.kind !== "note" || row.row?.content_state === "available",
        )
  ).sort((a, b) => Date.parse(b.occurredAt) - Date.parse(a.occurredAt));
  return said.map((row) => {
    // A call with no subject is titled by how it ended, and says it only once.
    const outcome = outcomeOf(row, view, t);
    return {
      key: row.key,
      title: row.title || outcome || interactionLabel(row.kind, row.provider),
      sub: [
        interactionLabel(row.kind, row.provider),
        row.title ? outcome : undefined,
        directionWord(row, t),
        activityDay(
          row.occurredAt,
          row.occurredPrecision,
          locale,
          recordZone,
          formatDayMonth,
        ),
      ]
        .filter(Boolean)
        .join(" · "),
      pill: statusPill(row.status, t),
      kind: row.kind,
      source: row.source,
      context:
        row.kind === "note" && row.row?.content_state === "available"
          ? markdownLines(row.row.body ?? "")
              .join(" ")
              .slice(0, 280) || undefined
          : undefined,
    };
  });
}

// A thread entry carries no outcome, so it is read off the activity it opens.
function outcomeOf(
  said: Said,
  view: Contact360,
  t: Translator,
): string | undefined {
  const id = said.source?.id;
  const activity =
    said.row ?? view.activities?.data.find((row) => row.id === id);
  return activity ? callOutcomeLabel(activity, t) : undefined;
}

export function callBackNumber(
  kind: Activity["kind"],
  contact: Contact360["contact"] | undefined,
): string | undefined {
  if (kind !== "call" || !contact || contact.archived_at) {
    return undefined;
  }
  return primaryPhone(contact.phones)?.phone;
}

function fromEntry(entry: Entry, view: Contact360): Said {
  return {
    key: entry.key,
    kind: entry.channel,
    provider: entry.channel_provider ?? null,
    row:
      entry.channel === "note"
        ? (view.activities?.data.find(
            (row) => row.id === entry.first_activity_id,
          ) ?? null)
        : null,
    occurredAt: entry.occurred_at,
    occurredPrecision: entry.occurred_precision,
    title: entry.title,
    // An entry carries no author or page role, so nothing here overrides the
    // duty the server stated for it.
    status: entry.status ?? null,
    source: entrySource(entry, view),
  };
}

// An entry carries no content state, so its first activity opens only when the
// page read that activity and saw it readable. An email opens regardless,
// because the message reader checks the audience itself.
function entrySource(entry: Entry, view: Contact360): SourceRef | null {
  const id = entry.first_activity_id;
  if (!id) return null;
  const row = view.activities?.data.find((activity) => activity.id === id);
  if (row) return { id, kind: row.kind, contentState: row.content_state };
  return entry.channel === "email" ? { id, kind: "email" } : null;
}

function folded(view: Contact360, t: Translator, recordZone: string): Said[] {
  // A meeting still to come belongs on the Focus card, not among what was said.
  const now = Date.now();
  const rows = (view.activities?.data ?? []).filter(
    (row) => row.kind !== "task" && activityHasHappened(row, now, recordZone),
  );
  const byId = new Map(rows.map((row) => [row.id, row]));
  return groupChronology(activityTimeline(rows)).flatMap((group) => {
    // A folded run of withheld emails still lists each one here.
    const members =
      group.kind === "withheld" ? group.entries : group.entries.slice(0, 1);
    return members.flatMap((member): Said[] => {
      const row = byId.get(member.id);
      if (!row) return [];
      return [saidFrom(row, rows, t)];
    });
  });
}

function saidFrom(
  row: Activity,
  rows: readonly Activity[],
  t: Translator,
): Said {
  return {
    key: row.id,
    kind: row.kind,
    provider: row.channel_provider ?? null,
    row,
    occurredAt: row.occurred_at,
    occurredPrecision: row.occurred_precision,
    // Withheld is read from the row's own state rather than trusted to have
    // been stripped, so a subject the server forgot to null never prints.
    title:
      row.content_state === "withheld"
        ? t("email.withheldSubject")
        : (row.email_summary?.subject ?? row.subject ?? ""),
    status: statusOf(row, rows),
    source: { id: row.id, kind: row.kind, contentState: row.content_state },
  };
}

// Only an answer on this conversation settles it; a contact can owe several.
// A contact who was only copied owes and is owed nothing, as the server's
// email move already says.
function statusOf(row: Activity, rows: readonly Activity[]): Status {
  if (row.email_summary)
    return row.email_summary.move === "needs_reply" ? "unanswered" : null;
  if (!owesOrIsOwed(row)) {
    return null;
  }
  if (row.direction === "inbound") {
    const answered =
      row.thread_key != null &&
      rows.some(
        (other) =>
          other.thread_key === row.thread_key &&
          other.kind === row.kind &&
          other.channel_provider === row.channel_provider &&
          other.direction === "outbound" &&
          new Date(other.occurred_at) > new Date(row.occurred_at),
      );
    return answered ? "replied" : "unanswered";
  }
  return null;
}

// Notes name their recorded author. A meeting still names both sides, and a
// thread without a single recorded author makes no attribution.
function directionWord(said: Said, t: Translator): string {
  if (!said.row) {
    return "";
  }
  if (said.kind === "meeting") {
    return t("contact.card.bothSides");
  }
  if (
    said.kind !== "email" &&
    said.kind !== "message" &&
    said.kind !== "note"
  ) {
    return "";
  }
  return authorWord(said.row, t);
}

function authorWord(row: Activity, t: Translator): string {
  const copied =
    contactRole(row) === "cc" ? ` · ${t("contact.card.inCc")}` : "";
  if (writtenByPageContact(row)) {
    return t("contact.card.theyWrote");
  }
  if (writtenByReader(row)) {
    return t("contact.card.youWrote") + copied;
  }
  const who = authorName(row);
  return who ? t("contact.card.wroteBy", { who }) + copied : "";
}

const STATUS: Readonly<
  Record<NonNullable<Status>, { key: MessageKey; tone: ReadingTone }>
> = {
  unanswered: { key: "contact.memory.unanswered", tone: "warning" },
  replied: { key: "contact.memory.replied", tone: "success" },
  awaiting_them: { key: "contact.card.awaitingThem", tone: "neutral" },
};

function statusPill(status: Status, t: Translator): OverviewRow["pill"] {
  if (!status) {
    return undefined;
  }
  const word = STATUS[status];
  return { text: t(word.key), tone: word.tone };
}
