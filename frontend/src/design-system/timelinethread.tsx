import { Lock, Send } from "lucide-react";
import { useId, useState } from "react";
import { formatNumber } from "../format/format";
import { type Locale, translatePlural, useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { Avatar, Badge, Button } from "./atoms";
import {
  attachmentCount,
  DeliveryTrouble,
  EmailFiles,
  EmailWords,
  type OutboundState,
  outboundState,
  troubleReason,
} from "./emailentry";
import { isFilePlaceholder, MessageFiles } from "./messagefiles";
import { type ContactOn, withWhom } from "./participants";
import { type Visibility, VisibilityBadge } from "./visibility";
import "./composed.css";

import { activityDayNearYear } from "../format/activitywhen";
import { useHistoryEntry } from "../lib/historyentry";
import {
  automaticLabel,
  CommitmentReviewFlag,
  CopiesFlag,
  groupCountLabel,
  MoveFlag,
  SourceWords,
  sideClass,
  sideOf,
  TIMELINE_ICON,
  TIMELINE_KIND_LABEL,
  type TimelineEntry,
  type TimelineGroup,
  threadSides,
} from "./timelineentry";
import { TimelineBody } from "./timelinetext";
import { entryDay, entryTimeOfDay, TimelineWhen } from "./timelinewhen";
import "./timeline.css";
import "./timelinebody.css";

// A thread shows its newest message and folds the rest behind a count. The
// row is one event on the chronology; the reader opens the conversation when
// it is the one they came for.
const THREAD_OPEN_MEMBERS = 1;

// Who was on the other side of a message, for the row's lead line and the
// thread's participant list. The server's own counterparty comes first (it is
// the row model EmailEntry draws), then the resolved link names. Never for a
// withheld row: the name beside a message a reader may not open is the thing
// the audience limited. EmailEntry and TimelineRow both drop it there.
function otherSideOf(entry: TimelineEntry): string | undefined {
  if (entry.withheld) {
    return undefined;
  }
  return entry.emailSummary?.counterparty?.trim() || entry.counterparts;
}

// The server's summary of every member that has one, for the files the whole
// conversation carried. A chat member has none and adds nothing.
function memberSummaries(
  entries: readonly TimelineEntry[],
): NonNullable<TimelineEntry["emailSummary"]>[] {
  return entries.flatMap((entry) =>
    entry.emailSummary ? [entry.emailSummary] : [],
  );
}

// The same contacts one at a time, for a set and for a face. The adapter's
// when it had any; otherwise the one phrase the row shows, the best name there
// is and its own key. Nothing on a withheld row, as above.
function otherSide(entry: TimelineEntry): readonly ContactOn[] {
  if (entry.withheld) {
    return [];
  }
  if (entry.counterpartContacts?.length) {
    return entry.counterpartContacts;
  }
  const who = otherSideOf(entry);
  return who ? [{ key: who, name: who }] : [];
}

// Who a thread was with, as one phrase: the other side's names, each once,
// joined once at the end. Joining per message and then collecting the
// phrases listed one contact under two spellings. Our own seats are not
// listed. Every thread on this record is with us, and a name that appears
// on all of them tells a reader nothing.
function threadParticipants(
  entries: readonly TimelineEntry[],
  t: ReturnType<typeof useT>,
  locale: Locale,
): string | undefined {
  const names = new Set<string>();
  for (const entry of entries) {
    for (const contact of otherSide(entry)) {
      names.add(contact.name);
    }
  }
  return withWhom([...names], t, locale);
}

// Our message's verb per delivery state, named and bare. A withheld row keeps
// the verb it had, because it says nothing about the send at all.
const THREAD_OUTBOUND: Record<
  OutboundState,
  readonly [MessageKey, MessageKey]
> = {
  sent_by_hand: ["timeline.thread.sentByHandTo", "timeline.thread.sentByHand"],
  pending: ["timeline.thread.sendingTo", "timeline.thread.sending"],
  sent: ["timeline.thread.sentTo", "timeline.thread.sent"],
  parked: ["timeline.thread.notSentTo", "timeline.thread.notSent"],
  unconfirmed: ["timeline.thread.unconfirmedTo", "timeline.thread.unconfirmed"],
  bounced: ["timeline.thread.bouncedTo", "timeline.thread.bounced"],
  withheld: ["timeline.thread.sentTo", "timeline.thread.sent"],
};

// The send behind a message of ours, mail or chat. A withheld message tells
// none, as the mail row tells none.
function deliveryOf(entry: TimelineEntry) {
  if (entry.withheld) {
    return undefined;
  }
  return entry.emailSummary?.delivery ?? entry.messageDelivery ?? undefined;
}

// The lead of a message in a thread: who, and what they did. Inbound carries
// their name. Outbound is ours and says "we" unless the reader logged it
// themselves. A captured mail names the other side, not which seat sent it.
// So "you" on a colleague's mail would be a claim the row cannot make.
function messageLead(
  entry: TimelineEntry,
  t: ReturnType<typeof useT>,
): { actor: string; verb?: string } {
  const automatic = automaticLabel(entry);
  if (automatic) {
    return { actor: t(automatic) };
  }
  const who = otherSideOf(entry);
  // Authorship, not transport: a contact's reply is their word whichever way
  // the copy travelled, and a colleague's inbound copy is still ours.
  const side = sideOf(entry);
  if (side === "theirs") {
    return { actor: who ?? t("timeline.thread.them") };
  }
  if (side === "ours") {
    // An imported row knows who sent it, and neither "we" nor "you" is that
    // colleague. The import ran as one administrator, so every row it wrote
    // reads as that seat's own sending. The author is asked first for the same
    // reason the provenance tag asks it first.
    const author =
      entry.provenance.kind === "human"
        ? entry.provenance.author?.display_name
        : undefined;
    const self = entry.provenance.kind === "human" && entry.provenance.self;
    const [named, bare] = THREAD_OUTBOUND[outboundState(deliveryOf(entry))];
    return {
      actor:
        author ?? (self ? t("timeline.thread.you") : t("timeline.thread.we")),
      verb: who ? t(named, { who }) : t(bare),
    };
  }
  // No direction recorded: the row names who it was with, or failing that
  // what it was, and claims nothing about who spoke.
  return { actor: who ?? t(TIMELINE_KIND_LABEL[entry.kind]) };
}

// Who may read a message in a thread, when that differs from the open
// default (`team` or `workspace`): sealed rows and withheld ones. A mark on
// every open row is decoration a reader learns to skip.
function messageVisibilityState(entry: TimelineEntry): Visibility | null {
  if (entry.withheld) {
    return "withheld";
  }
  const status = entry.emailSummary?.display_status ?? entry.audience;
  return status && status !== "team" && status !== "workspace" ? status : null;
}

// Only a message drawn from the server's summary opens, because its words are
// one span. A folded body carries controls that cannot sit inside a button.
function threadMessageOpener(entry: TimelineEntry): (() => void) | undefined {
  return entry.emailSummary ? entry.onOpenEmail : undefined;
}

// The mark beside a message: the sender's face on their word, a send mark on
// ours, a lock on one the reader may not open. A monogram of "Your team"
// would be a face nobody has.
function MessageMark({ entry }: Readonly<{ entry: TimelineEntry }>) {
  if (entry.withheld) {
    return (
      <span className="tl-msg-mark">
        <Lock aria-hidden />
      </span>
    );
  }
  // The sender's face, named as the lead line names them. A linked contact of
  // that name lends its record's key, so the face is their colour everywhere.
  const sender = otherSideOf(entry);
  const side = sideOf(entry);
  if (side === "theirs" && sender) {
    const contact = entry.counterpartContacts?.find(
      (linked) => linked.name === sender,
    );
    return <Avatar name={sender} identity={contact?.key ?? sender} />;
  }
  const Icon = side === "ours" ? Send : TIMELINE_ICON[entry.kind];
  return (
    <span className="tl-msg-mark">
      <Icon aria-hidden />
    </span>
  );
}

// A mail with the server's summary draws through EmailWords, where the
// withheld rule lives; any other message draws its body through TimelineBody.
function MessageWords({
  entry,
  t,
}: Readonly<{ entry: TimelineEntry; t: ReturnType<typeof useT> }>) {
  if (entry.withheld) {
    return <span className="tl-withheld">{t("timeline.withheld")}</span>;
  }
  if (entry.emailSummary) {
    return <EmailWords summary={entry.emailSummary} />;
  }
  // Beside the file it carried, the kind in brackets would say nothing.
  const namesItsFile =
    entry.messageFiles?.length && isFilePlaceholder(entry.body ?? "");
  return entry.body && !namesItsFile ? (
    <TimelineBody entry={entry} body={entry.body} />
  ) : null;
}

/**
 * ThreadMessage is one message inside a thread's row: who wrote it, what it
 * said, and when. The row has already placed the conversation on the axis, so
 * a member carries no gutter, rail or kind. It carries a chip only where it
 * differs from the conversation (another channel, a sealed audience, files).
 *
 * The opener and expandable words are siblings so the toggle stays a separate control.
 */
function ThreadMessage({
  entry,
  zone,
  rowDay,
  threadChannel,
  showWords,
}: Readonly<{
  entry: TimelineEntry;
  zone: string;
  // The day over the row; a member from that day says only its time.
  rowDay: string;
  threadChannel?: string;
  showWords: boolean;
}>) {
  const { locale } = useLocale();
  const t = useT();
  const wordsId = useId();
  const dateId = useId();
  const lead = messageLead(entry, t);
  const trouble = troubleReason(
    deliveryOf(entry),
    t,
    entry.channelProvider ?? undefined,
  );
  const visibility = messageVisibilityState(entry);
  const onOpen = threadMessageOpener(entry);
  const [now] = useState(() => new Date());
  const time = entryTimeOfDay(entry, locale, zone);
  // One rule for every member: the time alone on the row's day, else the day
  // with its year only when it is not this one.
  const when =
    entryDay(entry, locale, zone) === rowDay
      ? time
      : [
          activityDayNearYear(
            entry.atIso,
            entry.atPrecision,
            locale,
            zone,
            now,
          ),
          time,
        ]
          .filter(Boolean)
          .join(" · ");
  const content = (
    <>
      <MessageMark entry={entry} />
      <span id={wordsId} className="tl-msg-body">
        <span className="tl-msg-lead">
          <b className="tl-msg-who">{lead.actor}</b>
          {lead.verb && <span>{lead.verb}</span>}
          {entry.channel && entry.channel !== threadChannel && (
            <Badge>{entry.channel}</Badge>
          )}
          {visibility && <VisibilityBadge state={visibility} />}
          {entry.emailSummary && (
            <EmailFiles summaries={[entry.emailSummary]} />
          )}
          <CopiesFlag entry={entry} />
          <CommitmentReviewFlag
            count={entry.withheld ? 0 : entry.commitmentReviewCount}
          />
        </span>
        {trouble && <DeliveryTrouble reason={trouble} />}
        {showWords && <MessageWords entry={entry} t={t} />}
        {!entry.withheld && entry.messageFiles?.length ? (
          <MessageFiles files={entry.messageFiles} />
        ) : null}
      </span>
      <span id={dateId} className="tl-msg-when t-num">
        {when}
      </span>
    </>
  );
  return (
    <div className={`tl-msg tl-msg-shell${onOpen ? " tl-msg-open" : ""}`}>
      {content}
      {onOpen && (
        <button
          type="button"
          className="tl-msg-opener"
          aria-labelledby={`${wordsId} ${dateId}`}
          onClick={onOpen}
          aria-haspopup="dialog"
        />
      )}
    </div>
  );
}

// How many messages each side wrote, in the meta line's words. Four from them
// and five from the team never read as nine from one contact.
function ThreadSides({
  entries,
}: Readonly<{ entries: readonly TimelineEntry[] }>) {
  const t = useT();
  const { locale } = useLocale();
  const { theirs, ours } = threadSides(entries);
  // One message says its own direction; the figure is for a conversation.
  if (entries.length < 2 || theirs + ours === 0) {
    return null;
  }
  return (
    <span className="tl-head-part t-num">
      {t("timeline.group.sides", {
        theirs: formatNumber(theirs, locale),
        ours: formatNumber(ours, locale),
      })}
    </span>
  );
}

/**
 * ThreadRow is a conversation on the chronology: one row, however its messages
 * fall among the record's other events, at the place of its newest message.
 * It reads as its subject, a line of who and how many, and the newest message;
 * the earlier ones open in place.
 */
export function ThreadRow({
  group,
  zone,
  onOpenThread,
  anchorPrefix,
}: Readonly<{
  group: TimelineGroup;
  zone: string;
  onOpenThread?: (threadKey: string) => void;
  anchorPrefix?: string;
}>) {
  const { locale } = useLocale();
  const t = useT();
  const linked = useHistoryEntry();
  // A thread opens whole when the address names one of its folded messages.
  const [allOpen, setAllOpen] = useState(() =>
    group.entries
      .slice(THREAD_OPEN_MEMBERS)
      .some((entry) => entry.id === linked),
  );
  const ownPrefix = useId();
  const prefix = anchorPrefix ?? ownPrefix;
  const [newest] = group.entries;
  if (newest === undefined) {
    return null;
  }
  const Icon = TIMELINE_ICON[newest.kind];
  const threadKey = newest.threadKey;
  const participants = threadParticipants(group.entries, t, locale);
  const folded = group.entries.length - THREAD_OPEN_MEMBERS;
  const shown = allOpen
    ? group.entries
    : group.entries.slice(0, THREAD_OPEN_MEMBERS);
  // The row's total is for files the messages in view do not already say.
  const carriers = group.entries.filter(
    (entry) => entry.emailSummary && attachmentCount(entry.emailSummary) > 0,
  );
  const [carrier] = carriers;
  const filesAreOnOneShownMessage =
    carriers.length === 1 && carrier !== undefined && shown.includes(carrier);
  const { subject, chatTitle, titledByWords, source, sourceInTitle } =
    threadHeading(group.entries, newest, participants, t);
  const rowDay = entryDay(newest, locale, zone);
  return (
    <li
      id={`${prefix}-${group.id}`}
      className={sideClass(newest)}
      tabIndex={-1}
    >
      <TimelineWhen entry={newest} zone={zone} />
      {/* The kind's icon rather than a ring: a conversation is several
          messages, and a ring would say it was one. */}
      <span className="tl-rail" aria-hidden="true">
        <span className="tl-icon">
          <Icon aria-hidden />
        </span>
      </span>
      <div className="tl-body">
        {subject ? (
          <span className="tl-title">{subject}</span>
        ) : (
          <span className="tl-title tl-withheld">
            <Lock aria-hidden />
            {t("timeline.withheld")}
          </span>
        )}
        <span className="tl-head">
          <span className="tl-head-part">{groupCountLabel(group, locale)}</span>
          {participants && !chatTitle && (
            <span className="tl-head-part">{participants}</span>
          )}
          {!sourceInTitle && <SourceWords provenance={source} />}
          <ThreadSides entries={group.entries} />
          {/* Whose move the conversation waits on, read off its newest
              message; never on the members inside. */}
          <MoveFlag entry={newest} />
          <CommitmentReviewFlag
            count={group.entries.reduce(
              (count, entry) =>
                count +
                (entry.withheld ? 0 : (entry.commitmentReviewCount ?? 0)),
              0,
            )}
          />
          {!filesAreOnOneShownMessage && (
            <EmailFiles summaries={memberSummaries(group.entries)} />
          )}
        </span>
        <ul className="tl-thread-messages">
          {shown.map((entry) => (
            <li key={entry.id} data-entry={entry.id} tabIndex={-1}>
              <ThreadMessage
                entry={entry}
                zone={zone}
                rowDay={rowDay}
                threadChannel={newest.channel}
                showWords={entry !== titledByWords}
              />
            </li>
          ))}
        </ul>
        {(folded > 0 || (group.partial && threadKey && onOpenThread)) && (
          <span className="tl-expanders">
            {folded > 0 && (
              <Button
                variant="link"
                className="tl-expander"
                aria-expanded={allOpen}
                onClick={() => setAllOpen(!allOpen)}
              >
                {allOpen
                  ? t("timeline.group.hideEarlier")
                  : translatePlural(locale, "timeline.group.earlier", folded, {
                      count: formatNumber(folded, locale),
                    })}
              </Button>
            )}
            {/* A thread cut by the page edge can be completed when the page
                passed a handler. */}
            {group.partial && threadKey && onOpenThread && (
              <Button
                variant="link"
                className="tl-expander"
                onClick={() => onOpenThread(threadKey)}
              >
                {t("timeline.group.openThread")}
              </Button>
            )}
          </span>
        )}
        {/* The newest member's verbs stand for the conversation: Reply
            answers it, and Relink on it offers to move the rest. */}
        {newest.actions && <span className="tl-actions">{newest.actions}</span>}
      </div>
    </li>
  );
}

type ThreadHeading = Readonly<{
  subject: string | undefined;
  chatTitle: string | undefined;
  titledByWords: TimelineEntry | undefined;
  source: TimelineEntry["provenance"];
  sourceInTitle: boolean;
}>;

// The title, from a member whose words the reader may read. A thread every
// member of which is withheld says so where its subject would go.
function threadHeading(
  entries: readonly TimelineEntry[],
  newest: TimelineEntry,
  participants: string | undefined,
  t: ReturnType<typeof useT>,
): ThreadHeading {
  const titled = entries.find((entry) => !entry.withheld);
  // A chat has no subject, and one message's words as its title would empty
  // that message's row and change with every reply. Where and with whom stay.
  const chatTitle =
    titled?.kind === "message" && !titled.subject?.trim()
      ? [titled.channel ?? t(TIMELINE_KIND_LABEL.message), participants]
          .filter(Boolean)
          .join(" · ")
      : undefined;
  // A chat came in through its channel, whoever wrote last. The title already
  // says so when it names the channel, so the head does not repeat it.
  const source = chatTitle
    ? (entries.find((entry) => entry.provenance.kind === "connector")
        ?.provenance ?? newest.provenance)
    : newest.provenance;
  return {
    subject: chatTitle ?? titled?.title,
    chatTitle,
    // Any other conversation with no subject is titled by its words. Its
    // message then says only who and when, not those words again.
    titledByWords: chatTitle || titled?.subject?.trim() ? undefined : titled,
    source,
    sourceInTitle:
      chatTitle !== undefined &&
      Boolean(titled?.channel) &&
      source.kind === "connector",
  };
}
