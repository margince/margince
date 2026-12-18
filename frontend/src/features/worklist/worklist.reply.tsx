// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// ANSWERING THE BUYER, from the row that named the wait.
//
// ONE control, and that is the whole point of this file. The move a rule
// prepared and the reply a rep presses are the SAME ACT on a waiting message —
// write back to them — so the row draws one button: the agent's face and mark,
// because a rule worked the move out, over the composer the reply has always
// opened. Drawn apart they were two buttons asking for one answer, and the
// prepared one kept a promise its route could not: a link away from the page,
// or a read of the very message it offered to draft.
//
// Beside the row rather than in it, because the row's file is at the length
// the tree allows and this is one idea that reads whole on its own.

import { useQueryClient } from "@tanstack/react-query";
import { Fragment, useState } from "react";
import { Button } from "../../design-system/atoms";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import {
  followUpGuard,
  useChannelReply,
  useHostedCompose,
} from "../../lib/channelreply";
import { intentAbout } from "../../lib/compose.intent";
import { RELINK_KINDS, type RelinkKind } from "../../lib/recordtargets";
import {
  conversationLabel,
  panelFor,
  threadMove,
} from "../../lib/salesactions";
import { useViewerZone } from "../../lib/viewerzone";
import { partyName, phrasedReasons, reasonText } from "../../lib/worklistcopy";
import { type WorklistItem, worklistKey } from "./worklist.queries";

/**
 * The record a reply would be filed against, or nothing.
 *
 * Both halves must hold. The verb says the server judged this wait answerable —
 * it is mail, not a channel message the mail composer would answer in the wrong
 * place. The subject says WHICH record the sent message links to, and its type
 * has to be one the composer can file against: the row's own vocabulary is
 * wider than RELINK_KINDS, so an `activity` subject would type-check as a
 * string and fail at the composer.
 */
export function replyTarget(
  item: WorklistItem,
): { type: RelinkKind; id: string } | undefined {
  if (
    item.move?.intent &&
    (panelFor(item) !== "conversation" ||
      (item.move.intent === "new_email" && item.source !== "meeting_follow_up"))
  )
    return undefined;
  if (
    item.move?.task_id &&
    (!item.move.activity_id ||
      !followUpGuard(item.move) ||
      (item.source === "task" && item.move.task_id !== item.id) ||
      item.move.activity_id !== item.move.basis?.source_activity_id ||
      item.move.action !== "draft_reply")
  )
    return undefined;
  if (
    (item.move?.blocker &&
      (item.move.task_id || item.move.blocker !== "answered_on_calendar")) ||
    !item.actions.includes("reply") ||
    !item.subject
  ) {
    return undefined;
  }
  const type = item.subject.type;
  if (!RELINK_KINDS.includes(type as RelinkKind)) {
    return undefined;
  }
  return { type: type as RelinkKind, id: item.subject.id };
}

/**
 * Whether this row's prepared move IS its reply.
 *
 * Asked from both sides of one invariant, which is why it is a function rather
 * than a condition written twice: the verb line asks it to WITHHOLD its own
 * copy of the move, and the control below asks it to wear the agent's face.
 * Answered apart, the row would draw the move twice or draw it in neither
 * place.
 */
export function replyIsTheMove(item: WorklistItem): boolean {
  return item.move?.action === "draft_reply" && replyTarget(item) !== undefined;
}

/**
 * Whether the reply follows up on our own unanswered mail. A reminder row does,
 * and so does the promise task that carries the reminder.
 */
function followsUp(item: WorklistItem): boolean {
  if (item.move?.intent) return item.move.intent === "follow_up";
  return item.source === "awaiting_reply" || item.source === "task";
}

/**
 * The message the reply answers. A task's own id names the task, so its
 * follow-up answers the mail the promise was read out of. A task with no such
 * mail has nothing to answer.
 */
export function repliedMessage(item: WorklistItem): string | undefined {
  return item.source === "task" || item.move?.task_id
    ? (item.move?.activity_id ?? undefined)
    : item.id;
}

/**
 * Answering the buyer, over the row that named the wait.
 *
 * Its own component so it can hold the hook that refreshes the queue. The
 * composer invalidates the RECORD timelines it knows about, and the worklist is
 * not one of them — nor does the queue poll — so without the callback the row
 * keeps saying nobody has replied, and keeps offering to reply again, over a
 * message the reader has already answered.
 */
export function WaitingReply({
  item,
  to,
}: Readonly<{
  item: WorklistItem;
  to: { type: RelinkKind; id: string };
}>) {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const channelReply = useChannelReply();
  if (item.source === "meeting_follow_up") {
    return <MeetingFollowUp item={item} />;
  }
  const message = repliedMessage(item);
  if (!message || !channelReply) {
    return null;
  }
  const prepared = replyIsTheMove(item)
    ? {
        label: t(conversationLabel(item.move?.intent, followsUp(item))),
        intent: replyIntent(item, t, locale, readerZone),
        guard: followUpGuard(item.move),
      }
    : undefined;
  // The server refused this reader the reply; it is drawn with its reason.
  const refused = prepared && item.move?.blocked_reason;
  if (refused) {
    return (
      <Button variant="ai" reason={refused}>
        {prepared.label}
      </Button>
    );
  }
  return channelReply({
    activityId: message,
    kind: "email",
    entityType: to.type,
    entityId: to.id,
    invitation: item.email_summary?.calendar_invitation,
    prepared,
    // `worklistKey`, not `[worklistKey]`. The key is the segment array.
    // Wrapping it once more asks for a query whose first segment is an
    // array, which nothing in the cache is. The invalidation then matched
    // nothing, and the answered row stayed in the waiting lane until a
    // reload.
    onSent: () => void queryClient.invalidateQueries({ queryKey: worklistKey }),
  });
}

/**
 * What the draft should be about, from the row's own reason for standing here.
 *
 * The composer is already anchored to the message, so the thread needs no
 * saying; what it cannot read is WHY this one was ranked — "waiting 13 days" is
 * the queue's judgement and not a fact in the mail. That reason is the steer,
 * which is what the field is for.
 *
 * The FIRST reason the row phrases, because the ranking put it first. A reason
 * this build has no sentence for yields none (`reasonText`), so the steer falls
 * back to the bare phrase rather than to a raw key.
 */
function replyIntent(
  item: WorklistItem,
  t: Translator,
  locale: Locale,
  zone: string,
): string {
  // The composer's own phrase for answering a message, not a second spelling
  // of it: one sentence reaches the model whichever surface opened the drawer.
  // A follow-up is anchored on OUR message, which has nothing of theirs to
  // reply to.
  const phrase = followsUp(item)
    ? t("contact.composer.intentFollowUp")
    : t("contact.composer.intentReply");
  // A promise names what the follow-up is for; the queue's reason does not.
  if (item.source === "task" && item.title) {
    return intentAbout(phrase, item.title);
  }
  const why = phrasedReasons(item, false).flatMap(
    (reason) => reasonText(reason, t, locale, zone, partyName(item)) ?? [],
  )[0];
  return intentAbout(phrase, why);
}

/**
 * Following up after a meeting: a FRESH message to everyone the reader met.
 * A meeting is not a message to answer, so there is nothing to thread a reply
 * onto; the composer is told what to write instead.
 */
// Filed to the first CONTACT, never the row's subject. A meeting on a deal
// names the deal, and a deal cannot be drafted to. The message has to reach an
// attendee for the reminder to clear.
function MeetingFollowUp({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const queryClient = useQueryClient();
  const compose = useHostedCompose();
  const [open, setOpen] = useState<number | null>(null);
  const [contact, ...alsoTo] = followUpRecipients(item);
  if (!contact || !compose) {
    return null;
  }
  return (
    <>
      <Button variant="ai" onClick={() => setOpen((seq) => (seq ?? 0) + 1)}>
        {t(conversationLabel("new_email", true))}
      </Button>
      {open !== null && (
        <Fragment key={open}>
          {compose({
            entityType: "contact",
            entityId: contact,
            contactId: contact,
            followUp: { alsoTo, aboutActivityId: item.id },
            intent: intentAbout(
              t("contact.composer.intentFollowUp"),
              item.title ?? undefined,
            ),
            draftOnOpen: true,
            open: true,
            onClose: () => setOpen(null),
            onSent: () =>
              void queryClient.invalidateQueries({ queryKey: worklistKey }),
          })}
        </Fragment>
      )}
    </>
  );
}

// Everyone the follow-up goes to, best first. A server that sends no list
// still names the one contact on `contact`.
function followUpRecipients(item: WorklistItem): string[] {
  const listed = item.recipients?.map((recipient) => recipient.id) ?? [];
  if (listed.length > 0) {
    return listed;
  }
  return item.contact ? [item.contact.id] : [];
}

export function taskConversation(item: WorklistItem) {
  const move = item.move;
  if (
    item.source !== "task" ||
    item.batch ||
    !item.actions.includes("complete") ||
    move?.task_id !== item.id ||
    !threadMove(move) ||
    item.subject?.type !== "deal" ||
    !(move.blocker || replyTarget(item))
  )
    return undefined;
  return { dealId: item.subject.id, move };
}
