import type { ReactNode } from "react";
import type { components } from "../api/schema";
import type { OccurredPrecision } from "../format/activitywhen";
import { formatNumber } from "../format/format";
import {
  type Locale,
  translatePlural,
  useLocale,
  usePlural,
  useT,
} from "../i18n";
import type { MessageKey } from "../i18n/en";
import { valueFor } from "../lib/labelfor";
import { Badge } from "./atoms";
import { moveLabel } from "./emailentry";
import { HiddenMailBadge } from "./hiddenmailbadge";
import type { ContactOn } from "./participants";
import { provenanceLabel } from "./provenance";
import { type Provenance, ProvenanceTag } from "./trust";
import "./composed.css";

/**
 * TimelineGroup is a run of entries the reader sees as one event: a
 * conversation, or one message sent to several contacts. It lives here with the
 * component that renders it. The rules that build one are a screen concern,
 * but the shape is the list's own vocabulary.
 */
export type TimelineGroup = {
  /** The newest member's id; the list keys on it. */
  id: string;
  kind: "thread" | "bulk" | "newsletters" | "withheld" | "single";
  /** Newest first, like the list itself. */
  entries: TimelineEntry[];
  /** This group may continue past what the page holds. */
  partial: boolean;
};

type EmailSummary = components["schemas"]["EmailSummary"];

type ActivityAudience = components["schemas"]["ActivityAudience"];

type AutomaticKind = NonNullable<
  components["schemas"]["Activity"]["automatic_kind"]
>;

export type TimelineEntry = {
  sourceVersion?: number;
  systemDisplay?: components["schemas"]["SystemDisplay"];
  id: string;
  // The backend's activity kinds, not a reduced set: collapsing call, task
  // and the chat kinds into "note" told the reader an email was a note.
  //
  // `change` is not an activity: it is a field edit projected from the audit
  // spine. It rides the same list because what was said to an account and
  // what was changed about it are one chronology to the reader. Kept apart, a
  // rep comparing "we told them X" against "someone set stage to Y" had to
  // hold two orderings in their head.
  //
  // `extension` and `signal` are a row of an installed extension's own kind and
  // one of its signals. Core builds them from a declaration, so the extension
  // draws no entry of its own.
  kind:
    | "email"
    | "meeting"
    | "note"
    | "call"
    | "task"
    | "message"
    | "change"
    | "extension"
    | "signal";
  title: string;
  isDone?: boolean;
  // An open task past its due moment, as the caller's clock and zone read it.
  overdue?: boolean;
  // A task's holder and due day, drawn by the caller, which can name a member.
  terms?: ReactNode;
  atIso: string;
  // `day` when only the date is known, so the row draws no time.
  atPrecision: OccurredPrecision;
  provenance: Provenance;
  commitmentReviewCount?: number;
  // A right-aligned per-row action slot (Reply / Relink). Absent on rows with
  // no affordance, which then draw no action slot.
  actions?: ReactNode;
  // The records this entry is about, as the backend's links[] reports them.
  // They are already pruned to what the reader may see.
  via?: ReactNode;
  /**
   * Which way it went, when the record knows: `outbound` is us reaching out,
   * `inbound` is them coming back.
   *
   * A single undifferentiated stream reads as "things happened here". It hides
   * the one shape a rep looks for before they reach out: whether the last few
   * moves were all ours. Absent on kinds that have no direction (a note, a
   * task), which render with no direction mark.
   */
  direction?: "inbound" | "outbound" | null;
  /**
   * Which side wrote it, when known. `direction` is only how the copy moved.
   * A colleague's inbound copy is still `ours`. The adapter fills it from
   * correspondenceSide (lib/messagevoice.ts); absent falls back to direction.
   */
  side?: "ours" | "theirs";
  /**
   * Who was on the other end, already resolved to names by the caller.
   *
   * "We sent" answers half a question. The half a reader came for is who it
   * went to. An account with four contacts has four meanings of "we sent". A
   * row that does not say which one is a row they have to open.
   */
  counterparts?: string;
  /**
   * The same contacts, key and name each, before they were joined into the
   * phrase above. A thread lists everyone it was with and draws each sender's
   * face, and both need a contact. A set of phrases counts "Ida Keller" and
   * "Ida Keller, Marc Dubois" as two, and a monogram of a phrase is nobody's.
   * With no name resolved, the server's phrase on the record it names.
   */
  counterpartContacts?: readonly ContactOn[];
  /**
   * The server's own row model for an email, present when and only when
   * `kind` is `email`. It is what EmailEntry draws. So the timeline hands the
   * canonical row its data rather than re-deriving a reading of the message
   * here. The canonical row exists to replace four independent readings, and
   * this component was one of them.
   */
  emailSummary?: EmailSummary;
  /**
   * Whose move a chat message is, the server's own reading by the rules the
   * mail badge follows. Present only on a readable `message` row.
   */
  messageMove?: EmailSummary["move"];
  /**
   * What became of the send that carried a chat message of ours, in the same
   * shape as a mail's. Absent on one captured from the chat.
   */
  messageDelivery?: EmailSummary["delivery"] | null;
  /** The files a readable chat message carried, which the thread draws. */
  messageFiles?: readonly components["schemas"]["EmailAttachmentSummary"][];
  /** The network a chat message went over, which words a refused credential. */
  channelProvider?: string | null;
  /**
   * Opens the canonical detail for this message; the screen that mounts the
   * drawer owns it. Absent, the row stays readable and cannot be opened.
   */
  onOpenEmail?: () => void;
  /**
   * The same drawer, opened on the commitments this message holds back for
   * review, so the row's count leads to what it counts.
   */
  onOpenCommitments?: () => void;
  /**
   * What kind of thing happened to the record, in the words a reader uses:
   * "field updated", "completed". It sits where an exchange's direction sits,
   * because it answers the same question. The badge says what sort of entry
   * this is, and this says what it did.
   */
  qualifier?: string;
  /**
   * The name of the channel that carried this message, as a reader says it:
   * "Email", "LinkedIn", "WhatsApp". Each message of a thread names its own,
   * because one conversation can move between channels. The caller resolves
   * it, since the names of the installation's channels are a server read.
   */
  channel?: string;
  /**
   * The provider's own conversation id, when capture stamped one. It is what
   * makes a thread a thread. A subject match would merge two unrelated
   * "Re: Update" exchanges and split one renamed mid-conversation.
   */
  threadKey?: string | null;
  /**
   * The sender declared this message bulk (RFC 2369 List-Unsubscribe). Per
   * message, never per sender: the same address sends a newsletter and a reply.
   */
  bulkAttested?: boolean;
  /**
   * How many colleagues' mailboxes hold a copy of this email that the reader
   * may open, this row included. The server shows the copies as one row, so
   * they count as one message and one recipient here too.
   */
  copies?: number;
  /** The other copies this row stands for. */
  copyIds?: readonly string[];
  /**
   * What sent a message no human wrote, as the server judged it: a calendar
   * invitation, a sending system or the product. Such a row counts on neither
   * side of a conversation.
   */
  automaticKind?: AutomaticKind | null;
  /** Hidden as not relevant: Restore is its one verb, and no drawer reads it. */
  mailHidden?: boolean;
  /** A model rewrote the words before a rep saved them (Polish wording). */
  aiAssisted?: boolean;
  /** The chat talk an AI summary note was written from. */
  chatEpisode?: components["schemas"]["ChatEpisode"] | null;
  chatUpdatedAt?: string;
  /**
   * The message's own subject, when it had one. This is not the rendered
   * `title`, which falls back to the body (or to the kind) so a subjectless
   * row still has something to show. Bulk grouping keys on this. Keyed on the
   * title, two subjectless messages that happen to render the same text would
   * fold into one summary and hide each other.
   */
  subject?: string | null;
  /**
   * What the message actually said.
   *
   * A timeline of subject lines is a list of things you cannot read. The rep
   * knows an email happened, and still has to leave for their mail client to
   * find out what was in it. The body rides along in the same composite read
   * the row came from, so showing it costs nothing.
   *
   * Absent on a row whose body was erased under retention or an Art. 17
   * request. That is why this is optional rather than empty string.
   */
  body?: string | null;
  /**
   * The language the activity is written in, as the server read it. Null when
   * it could not be told; absent on a row that is not an activity.
   */
  language?: "de" | "en" | "vi" | null;
  /** A pasted or uploaded transcript, drawn as its lines rather than markdown. */
  transcript?: boolean;
  /**
   * The row is discoverable but its content is not this reader's. A human
   * limited the activity's audience and the reader is not in it. The row keeps
   * its place (date, direction, kind) and says so. It does not vanish into
   * what reads as silence (the withheld state of README § "Absent, disabled,
   * or withheld").
   */
  withheld?: boolean;
  /**
   * Who may read this row's content, for a row that is not an email. An email
   * carries it inside `emailSummary` and the canonical row draws it. A note or
   * a logged call limited by a human carried it nowhere. So the one row on a
   * timeline a reader most needed to recognise as sealed looked like every
   * other. `workspace` draws nothing: it is the default, and a mark on every
   * open row is decoration a reader learns to skip.
   */
  audience?: ActivityAudience | null;
  /**
   * Rendered content for a row whose substance is not prose: the old→new
   * diff on a `change` row. Sits where the body would, so a change reads at
   * the same place in the row as a message does.
   */
  detail?: ReactNode;
  /**
   * Rendered above the body: the AI-written summary of a meeting, read before
   * the transcript it summarizes.
   */
  lead?: ReactNode;
};

// One icon per kind and one for all messaging transports. An extension unit's
// transport has no entry here, so the row names it in the label.
// The kind in a word beside the row, not an icon alone. A glyph is a thing to
// recognise and a word is a thing to read. A timeline that mixes mail,
// meetings and field edits is scanned by reading.
//
// The activity kinds' words are the one table every surface reads.
export const ACTIVITY_KIND_LABEL = {
  note: "timeline.kind.note",
  task: "timeline.kind.task",
  call: "timeline.kind.call",
  meeting: "timeline.kind.meeting",
  email: "timeline.kind.email",
  message: "timeline.kind.message",
} as const satisfies Record<
  components["schemas"]["Activity"]["kind"],
  MessageKey
>;

export const TIMELINE_KIND_LABEL = {
  ...ACTIVITY_KIND_LABEL,
  change: "timeline.kind.change",
  extension: "timeline.kind.extension",
  signal: "timeline.kind.signal",
} as const satisfies Record<TimelineEntry["kind"], MessageKey>;

/**
 * The mark on the axis: solid for something that was said, hollow for
 * something that merely changed.
 *
 * A reader following a conversation can then track the solid dots past the
 * field edits between them without reading either. That is why the two kinds
 * share one column instead of two tabs.
 */
// Indigo marks a change the agent made: the rail says who wrote before a
// reader reads a word of it.
export function dotClass(entry: TimelineEntry): string {
  if (entry.kind !== "change") {
    return "tl-dot";
  }
  return entry.provenance.kind === "agent"
    ? "tl-dot tl-dot-agent"
    : "tl-dot tl-dot-quiet";
}

export { TIMELINE_ICON } from "./timelineicons";

// A link inside a captured message, rendered as an element rather than as
// markup: the body is escaped text and stays that way. The visible label is
// the URL itself, so the destination a reader checks is the destination they
// get. A mail we did not write is not a place to render a friendly label over
// a different address.

// sideOf answers which side wrote an entry: known authorship first, then
// transport direction. Every authorship reading on the timeline goes through it.
export function sideOf(entry: TimelineEntry): "ours" | "theirs" | undefined {
  if (entry.side) {
    return entry.side;
  }
  if (entry.direction === "outbound") {
    return "ours";
  }
  return entry.direction === "inbound" ? "theirs" : undefined;
}

// sideClass tracks the row to one side of the spine: ours or theirs.
export function sideClass(entry: TimelineEntry): string {
  const side = sideOf(entry);
  if (side === "ours") {
    return "tl-out";
  }
  return side === "theirs" ? "tl-in" : "";
}

// A conversation is an exchange somebody can answer: mail, or a message on a
// connected transport. Calls, meetings and notes are events and asides. There
// is one spelling: the Conversations cut and the whose-move flag both ask it.
// Two copies would let a new transport join one answer and not the other.
const CONVERSATION_KINDS: ReadonlySet<string> = new Set(["email", "message"]);

export function isConversationKind(kind: string): boolean {
  return CONVERSATION_KINDS.has(kind);
}

/**
 * MoveFlag is whose move a conversation waits on: the server's move for its
 * newest message (moveLabel). A colleague's inbound invitation owes nobody a
 * reply, so the direction cannot say it. Only on the row that stands for the
 * conversation, never on the members of an expanded thread.
 */
export function entryMove(entry: TimelineEntry): MessageKey | undefined {
  const move = entryMoveValue(entry);
  return moveLabel(move ? { move } : undefined, entry.withheld === true);
}

// entryMoveValue is the server's move for a mail or a chat message alike.
function entryMoveValue(
  entry: TimelineEntry,
): EmailSummary["move"] | undefined {
  return entry.emailSummary?.move ?? entry.messageMove;
}

export function MoveFlag({ entry }: Readonly<{ entry: TimelineEntry }>) {
  const t = useT();
  if (entry.mailHidden) return <HiddenMailBadge />;
  // An open invitation's move is an RSVP, so it says so as EmailEntry does.
  if (entry.emailSummary?.calendar_invitation && entry.withheld !== true) {
    return <Badge tone="info">{t("email.invitation.badge")}</Badge>;
  }
  const move = entryMove(entry);
  if (!move) {
    return null;
  }
  return (
    <Badge
      tone={entryMoveValue(entry) === "needs_reply" ? "warning" : undefined}
    >
      {t(move)}
    </Badge>
  );
}

// groupCountLabel counts the group's members in words that read. A thread can
// have its other messages on another page, and a sender can attest a single
// message as a bulk send. The plural forms rendered "1 messages" for it.
export function groupCountLabel(group: TimelineGroup, locale: Locale): string {
  const count = group.entries.length;
  const base = {
    bulk: "timeline.group.bulk",
    newsletters: "timeline.group.newsletters",
    withheld: "timeline.group.withheld",
    thread: "timeline.group.thread",
    single: "timeline.group.thread",
  } as const satisfies Record<TimelineGroup["kind"], string>;
  // A withheld run at the page edge may hold more emails than were loaded.
  const more = group.kind === "withheld" && group.partial ? "+" : "";
  const shown = `${formatNumber(count, locale)}${more}`;
  return translatePlural(locale, base[group.kind], count, { count: shown });
}

// threadSides counts the messages a human wrote on each side.
export function threadSides(entries: readonly TimelineEntry[]): {
  theirs: number;
  ours: number;
} {
  let theirs = 0;
  let ours = 0;
  for (const entry of entries) {
    if (entry.automaticKind) {
      continue;
    }
    const side = sideOf(entry);
    if (side === "theirs") {
      theirs++;
    } else if (side === "ours") {
      ours++;
    }
  }
  return { theirs, ours };
}

const AUTOMATIC_LABEL: Record<AutomaticKind, MessageKey> = {
  calendar: "timeline.automatic.calendar",
  sending_system: "timeline.automatic.sending_system",
  product: "timeline.automatic.product",
  bulk: "timeline.automatic.bulk",
};

export function automaticLabel(entry: TimelineEntry): MessageKey | undefined {
  return entry.automaticKind
    ? valueFor(AUTOMATIC_LABEL, entry.automaticKind, undefined)
    : undefined;
}

// AutomaticFlag says a row is not a human's message, so it is not read as
// the contact writing. Words in the meta line: it qualifies who, not a state.
export function AutomaticFlag({ entry }: Readonly<{ entry: TimelineEntry }>) {
  const t = useT();
  // A relay send's own tag already says Margince sent it, and for whom.
  if (entry.provenance.kind === "system" && entry.provenance.relay) {
    return null;
  }
  const label = automaticLabel(entry);
  return label ? <span className="tl-head-part">{t(label)}</span> : null;
}

// SourceWords is where a row came from, in the meta line's words. A human's
// own entry is the default and says nothing; a model's or a relay's keeps its tag.
export function SourceWords({
  provenance,
}: Readonly<{ provenance: Provenance }>) {
  const t = useT();
  if (
    provenance.kind === "agent" ||
    (provenance.kind === "system" && provenance.relay)
  ) {
    return <ProvenanceTag provenance={provenance} />;
  }
  if (provenance.kind === "human" && !provenance.author) {
    return null;
  }
  return (
    <span className="tl-head-part">
      {provenanceLabel(provenance, t, undefined)}
    </span>
  );
}

// AiAssistedFlag marks words a model rewrote, as every AI-written text is marked.
export function AiAssistedFlag({
  entry,
}: Readonly<{ entry: Pick<TimelineEntry, "aiAssisted" | "withheld"> }>) {
  const t = useT();
  return entry.aiAssisted && !entry.withheld ? (
    <Badge tone="ai">{t("co.assistant.aiTag")}</Badge>
  ) : null;
}

// CopiesFlag says the row stands for the same mail in other colleagues'
// mailboxes, so a reader knows why only one row shows.
export function CopiesFlag({ entry }: Readonly<{ entry: TimelineEntry }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const others = (entry.copies ?? 1) - 1;
  return others > 0 ? (
    <Badge>
      {plural("timeline.copies", others, {
        count: formatNumber(others, locale),
      })}
    </Badge>
  ) : null;
}

// Open is a task's default, so only Completed and Overdue earn a chip.
export function TaskStateFlag({ entry }: Readonly<{ entry: TimelineEntry }>) {
  const t = useT();
  if (entry.kind !== "task" || entry.withheld) return null;
  if (entry.isDone) return <Badge tone="success">{t("tasks.isDone")}</Badge>;
  return entry.overdue ? (
    <Badge tone="danger">{t("co.next.overdue")}</Badge>
  ) : null;
}
