import { Lock } from "lucide-react";
import type { ReactNode } from "react";
import { useId, useState } from "react";
import { useLocale, useT } from "../i18n";
import { useHistoryEntry } from "../lib/historyentry";
import { Button } from "./atoms";
import { CommitmentReviewFlag } from "./commitmentreview";
import { EmailEntry } from "./emailentry";
import { GeneratedText } from "./generatedtext";
import { isFilePlaceholder, MessageFiles } from "./messagefiles";
import { ProvenanceTag } from "./trust";
import { VisibilityBadge } from "./visibility";
import "./composed.css";

import { ChatEpisodeLine, ChatSummaryFlag } from "./timelinechat";
import {
  AiAssistedFlag,
  AutomaticFlag,
  CopiesFlag,
  dotClass,
  groupCountLabel,
  MoveFlag,
  SourceWords,
  sideClass,
  sideOf,
  TaskStateFlag,
  TIMELINE_ICON,
  TIMELINE_KIND_LABEL,
  type TimelineEntry,
  type TimelineGroup,
} from "./timelineentry";
import { RowVerbs, RunVerbs, useOpenedRuns } from "./timelinehidden";
import { RowLineSlot } from "./timelinerowline";
import { TimelineBody } from "./timelinetext";
import { ThreadRow } from "./timelinethread";
import { dayRepeats, TimelineDay, TimelineWhen } from "./timelinewhen";
import "./timeline.css";
import "./timelinebody.css";

type Moment = Pick<TimelineEntry, "atIso" | "atPrecision">;

// The heading before each row that opens a day, so the gutter holds one line.
function useDayHeads(moments: readonly (Moment | undefined)[], zone: string) {
  const { locale } = useLocale();
  const [now] = useState(() => new Date());
  const repeats = dayRepeats(moments, locale, zone);
  return (index: number, key: string): ReactNode => {
    const moment = moments[index];
    return moment && !repeats[index] ? (
      <TimelineDay key={`day:${key}`} entry={moment} zone={zone} now={now} />
    ) : null;
  };
}

export function TimelineList({
  entries,
  zone,
}: Readonly<{ entries: TimelineEntry[]; zone: string }>) {
  const dayHead = useDayHeads(entries, zone);
  return (
    <ul className="timeline">
      {entries.flatMap((entry, index) => [
        dayHead(index, entry.id),
        <TimelineRow key={entry.id} entry={entry} zone={zone} />,
      ])}
    </ul>
  );
}

/**
 * GroupedTimelineList renders conversations rather than messages.
 *
 * A thread is one row at its newest message. It shows the subject, a line of
 * what it is ("3 messages", who with, whose move), then that message, with the
 * earlier ones behind an expander. A bulk send folds the same way. Expanding it
 * shows the flat list's rows from the same component, so the two cannot drift.
 * A group that may continue past the page says so.
 */
export function GroupedTimelineList({
  groups,
  zone,
  onOpenThread,
}: Readonly<{
  groups: readonly TimelineGroup[];
  zone: string;
  // Fetches the rest of a conversation the page holds only part of. Absent for
  // a caller that cannot complete it: a bulk group has no thread to ask for.
  onOpenThread?: (threadKey: string) => void;
}>) {
  const anchorPrefix = useId();
  const runs = useOpenedRuns(groups);
  const dayHead = useDayHeads(
    groups.map((group) => group.entries[0]),
    zone,
  );
  return (
    <ul className="timeline">
      {groups.flatMap((group, index) => [
        dayHead(index, group.id),
        group.kind === "single" ? (
          group.entries[0] && (
            <TimelineRow
              key={group.id}
              entry={group.entries[0]}
              zone={zone}
              flag={<MoveFlag entry={group.entries[0]} />}
            />
          )
        ) : group.kind === "thread" ? (
          <ThreadRow
            key={group.id}
            group={group}
            zone={zone}
            onOpenThread={onOpenThread}
            anchorPrefix={anchorPrefix}
          />
        ) : group.kind === "withheld" ? (
          <WithheldRunRow key={group.id} group={group} zone={zone} />
        ) : (
          <BulkGroupRow key={group.id} group={group} zone={zone} runs={runs} />
        ),
      ])}
    </ul>
  );
}

// BulkGroupRow is one send to several contacts, or a run of newsletters the
// team received, folded. While closed, the newest message stands for the
// group; opening it lists every copy through the ordinary row. A thread is not
// drawn here: it is a conversation, and ThreadRow draws it.
function BulkGroupRow({
  group,
  zone,
  runs,
}: Readonly<{
  group: TimelineGroup;
  zone: string;
  runs: ReturnType<typeof useOpenedRuns>;
}>) {
  const { locale } = useLocale();
  const t = useT();
  const linked = useHistoryEntry();
  // A group opens when the address names one of its copies.
  const [open, setOpen] = useState(
    () =>
      runs.wasOpened(group) ||
      group.entries.some((entry) => entry.id === linked),
  );
  const [newest] = group.entries;
  if (newest === undefined) {
    return null;
  }
  const toggle = () => {
    setOpen(!open);
    runs.mark(group, !open);
  };
  const Icon = TIMELINE_ICON[newest.kind];
  return (
    // The copies folded in it have no row of their own for focus to land on.
    <li
      className={sideClass(newest)}
      data-holds={group.entries.map((entry) => entry.id).join(" ")}
      tabIndex={-1}
    >
      {/* The kind's icon rather than a ring: the group is one event made of
          several messages, and a ring would say it was one. */}
      <TimelineWhen entry={newest} zone={zone} />
      <span className="tl-rail" aria-hidden="true">
        <span className="tl-icon">
          <Icon aria-hidden />
        </span>
      </span>
      <div className="tl-body">
        {/* The newest copy stands for the send, drawn by the same component a
            lone one is. Opened, the members draw themselves below, and a
            summary above them would say the newest one twice. */}
        {open ? (
          <span className="tl-title">{newest.title}</span>
        ) : newest.kind === "email" && newest.emailSummary ? (
          <EmailEntry
            summary={newest.emailSummary}
            onOpen={newest.onOpenEmail}
            whyNotOpenable={newest.mailHidden ? "hidden" : "noReader"}
          />
        ) : (
          <>
            <span className="tl-title">{newest.title}</span>
            {/* Never for a withheld entry: a summary row must not show a
                reader words the row itself refuses. */}
            {newest.body && !newest.withheld && (
              <TimelineBody body={newest.body} entry={newest} />
            )}
          </>
        )}
        <span className="tl-head">
          <span className="tl-head-part">{groupCountLabel(group, locale)}</span>
          <SourceWords provenance={newest.provenance} />
        </span>
        <Button
          variant="link"
          className="tl-expander"
          aria-expanded={open}
          onClick={toggle}
        >
          {open ? t("timeline.group.collapse") : t("timeline.group.expand")}
        </Button>
        {open && (
          <ul className="timeline tl-group-members">
            {group.entries.map((entry) => (
              <TimelineRow key={entry.id} entry={entry} zone={zone} />
            ))}
          </ul>
        )}
        {/* The newest copy's verbs stand for the send: Relink on it offers to
            move the rest, so a mis-filed send is fixed from its summary row. */}
        <RunVerbs entries={group.entries} open={open} />
      </div>
    </li>
  );
}

// WithheldRunRow is a run of emails the reader may not open, on one line. It
// prints the count and the newest time and nothing of the messages. Opened,
// each email draws through the ordinary row, with its holders and its ask.
function WithheldRunRow({
  group,
  zone,
}: Readonly<{ group: TimelineGroup; zone: string }>) {
  const { locale } = useLocale();
  const t = useT();
  const linked = useHistoryEntry();
  const target = group.entries.some((entry) => entry.id === linked)
    ? linked
    : undefined;
  const [open, setOpen] = useState(target !== undefined);
  // The address may name an email only after mount, name another one, or a
  // later page may merge it in. A hand-closed group stays shut on the same one.
  const [shownTarget, setShownTarget] = useState(target);
  if (target !== shownTarget) {
    setShownTarget(target);
    if (target !== undefined) {
      setOpen(true);
    }
  }
  const [newest] = group.entries;
  if (newest === undefined) {
    return null;
  }
  const label = groupCountLabel(group, locale);
  return (
    <li>
      <TimelineWhen entry={newest} zone={zone} />
      <span className="tl-rail" aria-hidden="true">
        <span className="tl-icon">
          <Lock aria-hidden />
        </span>
      </span>
      <div className="tl-body">
        <span className="tl-title tl-withheld">
          <Lock aria-hidden />
          {label}
        </span>
        <Button
          variant="link"
          className="tl-expander"
          aria-label={label}
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? t("timeline.group.collapse") : t("timeline.group.expand")}
        </Button>
        {open && (
          <ul className="timeline tl-group-members">
            {group.entries.map((entry) => (
              <TimelineRow key={entry.id} entry={entry} zone={zone} />
            ))}
          </ul>
        )}
      </div>
    </li>
  );
}

// Which way it went, and with whom.
//
// The name is dropped, not guessed at, when nothing resolved it. A row that
// says "Sent to" and stops loses the reader's trust more than one that only
// says "Sent".
function directionPhrase(
  entry: TimelineEntry,
  t: ReturnType<typeof useT>,
): string {
  const who = entry.counterparts;
  const side = sideOf(entry);
  if (!who) {
    return side === "ours" ? t("timeline.sent") : t("timeline.received");
  }
  if (side === "ours") {
    return t("timeline.sentTo", { who });
  }
  if (side === "theirs") {
    return t("timeline.receivedFrom", { who });
  }
  // A meeting or a note has no side. It still has contacts in it, and naming
  // them is the whole reason this line exists.
  return t("timeline.withWhom", { who });
}

// A row whose title is its text: nothing had a subject, so the title was cut
// from the body. Drawing both would print the same words twice.
function titledByBody(entry: TimelineEntry): boolean {
  return (
    !entry.withheld && Boolean(entry.body?.trim()) && !entry.subject?.trim()
  );
}

// The row's first line: what happened, in its own words.
function RowTitle({ entry }: Readonly<{ entry: TimelineEntry }>) {
  const t = useT();
  if (entry.withheld) {
    return (
      <span className="tl-title tl-withheld">
        <Lock aria-hidden />
        {t("timeline.withheld")}
      </span>
    );
  }
  if (titledByBody(entry)) {
    return null;
  }
  return (
    <span className="tl-title">
      <GeneratedText activityId={entry.id} display={entry.systemDisplay} inline>
        {entry.title}
      </GeneratedText>
    </span>
  );
}

// The row's words: a lead such as a meeting's summary, then the body. Never
// for a withheld entry: the title already refused them.
function TimelineRowText({ entry }: Readonly<{ entry: TimelineEntry }>) {
  if (entry.withheld) {
    return null;
  }
  // A message outside any thread, such as a captured chat, shows its files too.
  const files = entry.messageFiles?.length ? entry.messageFiles : undefined;
  const body = files && isFilePlaceholder(entry.body ?? "") ? "" : entry.body;
  return (
    <>
      {entry.lead}
      {body && <TimelineBody entry={entry} body={body} />}
      {files && <MessageFiles files={files} />}
    </>
  );
}

/**
 * The meta line under a row's title. It says what kind of thing it was, which
 * way it went and with whom, and where it came from. Then comes the one state
 * worth a chip: plain words for the facts, chips only for what differs.
 */
function RowMeta({
  entry,
  flag,
}: Readonly<{ entry: TimelineEntry; flag?: ReactNode }>) {
  const t = useT();
  return (
    <span className="tl-head">
      <span className="tl-head-part">{t(TIMELINE_KIND_LABEL[entry.kind])}</span>
      {entry.qualifier && (
        <span className="tl-head-part">{entry.qualifier}</span>
      )}
      {/* A WITHHELD row keeps the direction and loses the name: who this
          record is talking to is the thing the audience limited. */}
      {(entry.direction || entry.counterparts) && (
        <span className="tl-head-part">
          {directionPhrase(
            entry.withheld ? { ...entry, counterparts: undefined } : entry,
            t,
          )}
        </span>
      )}
      {entry.terms && !entry.withheld && (
        <span className="tl-head-part">{entry.terms}</span>
      )}
      <SourceWords provenance={entry.provenance} />
      <AutomaticFlag entry={entry} />
      {entry.via}
      <TaskStateFlag entry={entry} />
      {/* A sealed row says who may read it; the open default and a withheld
          row (whose title already says so) draw nothing. */}
      {!entry.withheld && entry.audience && entry.audience !== "workspace" && (
        <VisibilityBadge state={entry.audience} />
      )}
      <AiAssistedFlag entry={entry} />
      <ChatSummaryFlag entry={entry} />
      <CopiesFlag entry={entry} />
      <CommitmentReviewFlag
        count={entry.withheld ? 0 : entry.commitmentReviewCount}
        onOpen={entry.onOpenCommitments}
      />
      {flag}
    </span>
  );
}

/**
 * TimelineRow is one entry. It is split out of the list so a grouped view can
 * render the same row inside an expanded send. A second rendering of a message
 * would drift from this one the first time either changed.
 */
export function TimelineRow({
  entry,
  zone,
  flag,
}: Readonly<{
  entry: TimelineEntry;
  zone: string;
  // A chip qualifying the whole exchange this row stands for: the whose-move
  // flag on a lone message. A member of an expanded send carries no verdict
  // about the conversation it is one copy in.
  flag?: ReactNode;
}>) {
  const rowClass = sideClass(entry);
  const [line, setLine] = useState<HTMLElement | null>(null);
  // An email draws the canonical row, the one reading of a message in the
  // product; the gutter and rail place it on the chronology. Every other kind
  // keeps the row below: a note, a change or a meeting has no email's shape.
  if (entry.kind === "email" && entry.emailSummary) {
    return (
      <li className={rowClass} data-entry={entry.id} tabIndex={-1}>
        <TimelineWhen entry={entry} zone={zone} />
        <span className="tl-rail" aria-hidden="true">
          <span className={dotClass(entry)} />
        </span>
        <div className="tl-body">
          {/* No time here: the gutter prints it, and the whose-move mark is
              EmailEntry's own, so neither shows twice on one row. */}
          <EmailEntry
            summary={entry.emailSummary}
            onOpen={entry.onOpenEmail}
            // Absent on the reply composer, whose rows are the thread being
            // answered rather than a place to act from.
            whyNotOpenable={entry.mailHidden ? "hidden" : "noReader"}
          />
          <span className="tl-head">
            <RelayTag entry={entry} />
            <AutomaticFlag entry={entry} />
            <CopiesFlag entry={entry} />
            <CommitmentReviewFlag
              count={entry.withheld ? 0 : entry.commitmentReviewCount}
              onOpen={entry.onOpenCommitments}
            />
          </span>
          <RowVerbs entry={entry} />
        </div>
      </li>
    );
  }
  return (
    <li className={rowClass} data-entry={entry.id} tabIndex={-1}>
      <TimelineWhen entry={entry} zone={zone} />
      {/* The axis, and this row's place on it: a ring for something said, a
          quieter one for something that merely changed. */}
      <span className="tl-rail" aria-hidden="true">
        <span className={dotClass(entry)} />
      </span>
      {/* A div, not a span: a change row's detail is a field diff whose
          long-value side is a focusable region, flow content. */}
      <div
        className={titledByBody(entry) ? "tl-body tl-body-titled" : "tl-body"}
      >
        <RowTitle entry={entry} />
        {titledByBody(entry) && <TimelineRowText entry={entry} />}
        <RowMeta entry={entry} flag={flag} />
        {!titledByBody(entry) && <TimelineRowText entry={entry} />}
        {entry.detail}
        <ChatEpisodeLine entry={entry} />
        <div className="tl-line" ref={setLine} />
        {entry.actions && (
          <span className="tl-actions">
            <RowLineSlot.Provider value={line}>
              {entry.actions}
            </RowLineSlot.Provider>
          </span>
        )}
      </div>
    </li>
  );
}

// A relay send names its sender, or it reads as the rep's own mail.
function RelayTag({ entry }: Readonly<{ entry: TimelineEntry }>) {
  if (entry.provenance.kind !== "system" || !entry.provenance.relay) {
    return null;
  }
  return <ProvenanceTag provenance={entry.provenance} />;
}
