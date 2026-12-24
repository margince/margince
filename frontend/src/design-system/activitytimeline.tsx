// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../api/schema";
import { emailSummaryText } from "../format/emailtext";
import type { Locale, useT } from "../i18n";
import { callOutcomeLabel } from "../lib/calloutcome";
import { meetingInvitationLabel } from "../lib/meetinginvitation";
import { correspondenceSide } from "../lib/messagevoice";
import { displayedBody, displayedSubject } from "../lib/systemdisplay";
import { markdownLines } from "./markdown-text";
import { isFilePlaceholder } from "./messagefiles";
import {
  type ContactOn,
  contactsOn,
  type NameOf,
  namesOf,
  withWhom,
} from "./participants";
import {
  activityRecordedByAgent,
  provenanceOf,
  withAgentOrigin,
  withControllerSend,
  withCreator,
} from "./provenanceof";
import { TIMELINE_KIND_LABEL, type TimelineEntry } from "./timelineentry";
import { MeetingNotesText } from "./timelinetext";
import { isTranscriptActivity, TranscriptReadCard } from "./transcriptread";
import { TranscriptSummary } from "./transcriptsummary";

type Activity = components["schemas"]["Activity"];

// The adapter that turns the contract's activities into the shell's timeline
// rows. It lives beside the shell that renders them rather than on the contact
// screen, where five other screens had to import it from — a screen exporting
// a primitive is how the design system grows a second copy of one.

// TIMELINE_KINDS is the backend's activity vocabulary, and the adapter
// passes a kind straight through when the timeline can draw it. Collapsing
// everything but email and meeting into "note" told the reader a call was a
// note; anything genuinely outside the set still falls back to note rather
// than rendering no icon at all.
const TIMELINE_KINDS: readonly TimelineEntry["kind"][] = [
  "email",
  "meeting",
  "note",
  "call",
  "task",
  "message",
];

// What a rep writes is markdown, for the timeline row and the activity panel
// alike; a mail, a chat and a transcript stay text.
const WRITTEN_KINDS = new Set(["note", "call", "meeting", "task"]);
export function writtenAsMarkdown(
  entry: Pick<TimelineEntry, "kind" | "transcript">,
): boolean {
  return WRITTEN_KINDS.has(entry.kind) && !entry.transcript;
}

function timelineKind(kind: string): TimelineEntry["kind"] {
  const known = TIMELINE_KINDS.find((candidate) => candidate === kind);
  return known ?? "note";
}

// A timeline row is one line, so a body used as its title has its whitespace
// collapsed and is cut at this many characters.
const TIMELINE_TITLE_MAX = 140;

// timelineTitle is what the row says the activity WAS. A subject is the natural
// title, but a channel message has none — a chat carries text, not a subject
// line — so a subject-only title rendered the literal word "message" on every
// row and made the conversation invisible on the record it belongs to. The
// body is the title for anything that has no subject, which is also why the
// connector fills it for a wordless message ("photo", "voice"): capture's
// messageBody names the kind precisely so this row has something to show.
function timelineTitle(activity: Activity): string {
  const subject = displayedSubject(activity)?.trim();
  if (subject) {
    return subject;
  }
  // Collapsed rather than trusted: a pasted multi-line message would otherwise
  // break the row's single-line layout. A mail is read for its message first:
  // titling the row from the raw body puts the From/To preamble, or a sign-off,
  // where the reason for the mail should be.
  const raw = activity.body ?? "";
  const body = titleText(activity, raw);
  return body.length > TIMELINE_TITLE_MAX
    ? `${body.slice(0, TIMELINE_TITLE_MAX - 1)}…`
    : body;
}

// A call with no words is titled by how it ended, which is then not repeated
// beside the kind. How a call ended, or who a meeting's folded invitation
// reached, otherwise sits where a direction sits.
function headline(
  activity: Activity,
  t: ReturnType<typeof useT> | undefined,
  locale: Locale | undefined,
): Pick<TimelineEntry, "title" | "qualifier"> {
  // A message whose words only name the file it carried is titled by its kind.
  const written =
    activity.message_files?.length && isFilePlaceholder(activity.body ?? "")
      ? ""
      : timelineTitle(activity);
  const outcome = callOutcomeLabel(activity, t);
  return {
    title: written || outcome || kindWord(activity.kind, t),
    qualifier:
      (written ? outcome : undefined) ??
      meetingInvitationLabel(activity, locale),
  };
}

function kindWord(kind: string, t: ReturnType<typeof useT> | undefined) {
  return t ? t(TIMELINE_KIND_LABEL[timelineKind(kind)]) : kind;
}

// A written body is markdown, so its title is the text it renders, not its
// syntax.
function titleText(activity: Activity, raw: string): string {
  if (activity.kind === "email") {
    return emailSummaryText(raw, activity.subject ?? "");
  }
  const written = writtenAsMarkdown({
    kind: timelineKind(activity.kind),
    transcript: isTranscriptActivity(activity),
  });
  return written
    ? markdownLines(raw).join(" ")
    : raw.replace(/\s+/g, " ").trim();
}

// The deal a row is filed against, as a chip. Absent when the row names none,
// and absent when the resolver cannot name the one it does: a chip reading as
// an id places nothing.
function dealChip(activity: Activity, nameOf: NameOf): ReactNode {
  const deal = activity.links?.find((link) => link.entity_type === "deal");
  const name = deal && nameOf("deal", deal.entity_id);
  return name ? <span className="tl-about">{name}</span> : undefined;
}

// With no name resolved, the server's phrase — keyed on the CONTACT the server
// says it names, so one contact draws one face wherever the phrase differs.
// Absent when the far side resolved to no contact, and the row then keys the
// phrase on itself, which is all the words can honestly key.
function phraseContact(activity: Activity): ContactOn[] | undefined {
  const name = activity.email_summary?.counterparty?.trim();
  const key = activity.email_summary?.counterparty_contact_id;
  return name && key ? [{ key, name }] : undefined;
}

export function activityTimeline(
  // Optional because a 200 with no body is a shape the contract permits and
  // the mirror actually returns: `isSuccess` is true while `data.data` is
  // undefined, and a caller that trusted the flag crashed the record page it
  // was rendering. An absent list is an empty timeline, not an error.
  activities: Activity[] | undefined,
  // Who is reading, so a row this user logged reads as theirs and a
  // colleague's does not. Absent while the session is still resolving.
  viewerUserId?: string,
  renderActions?: (activity: Activity) => ReactNode,
  // What the row's links are CALLED. Handed in, because the names live in the
  // sections around the timeline and this adapter holds no read of its own.
  // Absent leaves a row saying which way it went and nothing about whom, which
  // is what it said before anybody could resolve a name at all.
  who?: Readonly<{
    nameOf?: NameOf;
    t: ReturnType<typeof useT>;
    locale: Locale;
    // What the installation calls a channel or capture source, from its
    // channel directory (useProviderLabel). Absent leaves every row unnamed.
    channelName?: (key: string) => string;
  }>,
): TimelineEntry[] {
  return (activities ?? []).map((activity) => {
    // Resolved once: the phrase the row shows and the names a thread counts
    // are two readings of ONE list, and resolving it twice is how they drift.
    const contacts = who ? contactsOn(activity.links, who.nameOf) : undefined;
    return {
      id: activity.id,
      systemDisplay: activity.system_display,
      sourceVersion: activity.version ?? undefined,
      kind: timelineKind(activity.kind),
      isDone: activity.is_done,
      commitmentReviewCount: commitmentReviewCount(activity),
      ...headline(activity, who?.t, who?.locale),
      // Carried beside the rendered title, which may be the body or the kind:
      // bulk grouping needs the message's OWN subject or it folds unrelated
      // subjectless rows together.
      subject: activity.subject,
      // The body is already in the composite read this row came from, so a
      // timeline of unreadable subject lines was a rendering choice, not a
      // limit of what the page knew.
      body: displayedBody(activity),
      language: activity.language,
      transcript: isTranscriptActivity(activity),
      direction: activity.direction,
      // Who wrote it, by the shared rule: known authorship over transport.
      side: correspondenceSide(activity),
      counterparts:
        contacts && who
          ? withWhom(namesOf(contacts), who.t, who.locale)
          : undefined,
      counterpartContacts: contacts?.length
        ? contacts
        : phraseContact(activity),
      // What this exchange was ABOUT, when it is filed against a deal. A
      // chronology of an account runs several deals through one list, and the
      // row that does not say which one is a row a reader has to open to place.
      via: who?.nameOf ? dealChip(activity, who.nameOf) : undefined,
      // The server's own row model, carried rather than re-derived. Present
      // exactly when kind=email, so the row branches on the field and every
      // other kind keeps the reading it had.
      emailSummary: activity.email_summary ?? undefined,
      messageMove: activity.message_move ?? undefined,
      messageDelivery: activity.message_delivery,
      messageFiles: activity.message_files,
      channelProvider: activity.channel_provider,
      audience: activity.audience,
      withheld: activity.content_state === "withheld",
      threadKey: activity.thread_key,
      channel: who?.channelName
        ? channelOf(activity, who.channelName, who.t)
        : undefined,
      bulkAttested: activity.bulk_mail_attested,
      copies: activity.copies,
      copyIds: activity.copy_ids,
      mailHidden: activity.mail_hidden,
      automaticKind: activity.automatic_kind,
      aiAssisted: activity.ai_assisted,
      chatEpisode: activity.chat_episode,
      chatUpdatedAt: activity.updated_at,
      atIso: activity.occurred_at,
      atPrecision: activity.occurred_precision,
      provenance: withControllerSend(
        withCreator(
          withAgentOrigin(
            provenanceOf(
              activity.captured_by,
              viewerUserId,
              activity.author,
              activity.source,
              activity.imported_from,
            ),
            activityRecordedByAgent(activity),
          ),
          activity.created_by,
        ),
        activity.controller_send,
        viewerUserId,
      ),
      ...transcriptSlots(activity),
      actions: renderActions?.(activity),
    };
  });
}

// Offered on the row rather than by each caller, so a transcript is readable
// wherever it is listed. A per-screen opt-in left it on the deal and missing
// on the contact who was in the meeting. The summary sits above the
// transcript and the reading below it.
function transcriptSlots(
  activity: Activity,
): Pick<TimelineEntry, "detail" | "lead"> {
  if (!isTranscriptActivity(activity)) {
    return activity.kind === "meeting" &&
      activity.meeting_notes &&
      activity.meeting_notes !== activity.body
      ? { detail: <MeetingNotesText notes={activity.meeting_notes} /> }
      : {};
  }
  return {
    detail: <TranscriptReadCard activityId={activity.id} />,
    lead: <TranscriptSummary activityId={activity.id} />,
  };
}

// The channel a message came by. A unit's message is named by the unit's
// capture source, which carries the unit's own name. Its channel id is only
// an internal key. Core's own channels are named by their provider. A mail is
// a mail whichever mailbox it came through.
function channelOf(
  activity: Activity,
  channelName: (key: string) => string,
  t: ReturnType<typeof useT>,
): string | undefined {
  if (activity.kind === "email") {
    return t("compose.transportEmail");
  }
  if (activity.kind !== "message") {
    return undefined;
  }
  const key = activity.source?.startsWith("ext:")
    ? activity.source
    : activity.channel_provider;
  return key ? channelName(key) : undefined;
}

function commitmentReviewCount(activity: Activity): number {
  // The count opens the drawer, which reads neither withheld nor hidden mail.
  return activity.content_state === "withheld" || activity.mail_hidden
    ? 0
    : (activity.commitment_admissions?.filter(
        (decision) => !decision.current_work,
      ).length ?? 0);
}
