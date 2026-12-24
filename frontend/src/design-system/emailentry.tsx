// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AlertTriangle, CalendarClock, Mail, Paperclip } from "lucide-react";

import { type ReactNode, useState } from "react";

import type { components } from "../api/schema";
import { formatActivityWhen } from "../format/activitywhen";
import { formatNumber } from "../format/format";
import { translatePlural, useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import {
  deliveryReasonSentence,
  deliveryUnconfirmed,
} from "../lib/deliveryreason";
import { useViewerZone } from "../lib/viewerzone";
import { Badge, Button } from "./atoms";
import { HiddenMailBadge } from "./hiddenmailbadge";
import { useLineClamped } from "./lineclamp";
import { MeetingChange } from "./meetingchange";
import { VisibilityBadge } from "./visibility";
import "./emailentry.css";

type EmailSummary = components["schemas"]["EmailSummary"];
type EmailCalendarInvitation = components["schemas"]["EmailCalendarInvitation"];

const MOVE_LABEL: Record<string, MessageKey> = {
  needs_reply: "email.move.needsReply",
  waiting_for_them: "email.move.waitingForThem",
};

/**
 * The label for whose move a message is waiting on, from the server's own
 * reading of it, or undefined when it waits on nobody. The message row, the
 * thread card and the detail view all draw their chip from this, so they
 * cannot disagree about one message. A withheld message claims no move.
 */
export function moveLabel(
  summary: Pick<EmailSummary, "move" | "calendar_change"> | undefined,
  withheld: boolean,
): MessageKey | undefined {
  if (withheld || !summary) {
    return undefined;
  }
  // A meeting change is seen, not replied to; only a proposed time may be.
  const change = summary.calendar_change;
  if (change && change.kind !== "proposed") return undefined;
  return MOVE_LABEL[summary.move];
}

// The row's direction line, as one whole sentence.
//
// Each direction has a form WITH a name and a form without, and the STRING
// owns the sentence rather than being glued to a name in the browser. Gluing
// is what produced "Received from" with nothing after it on every row whose
// counterparty is absent — which is every withheld row, and every row the
// summary carries no counterparty for. A preposition with no object reads as
// an unfinished render rather than as a deliberate absence.
//
// It also does not translate: German and Vietnamese put the name somewhere a
// `${direction} ${name}` template cannot.
//
// Direction is nullable, and an unknown one is not an outbound one — saying
// "Sent to" about a message nobody recorded a direction for is a claim the row
// does not have, so it answers null and the caller says "A message".
//
// The OUTBOUND verb comes from the delivery, not from the direction. "Sent"
// was drawn from direction alone, which made it a claim the row could not
// support: a message parked because the channel refused its files, or one the
// receiving system handed straight back, read exactly like one the provider
// confirmed, and the rep was told their mail went. Direction says which way a
// message points; only the delivery says whether it arrived.
function directionLine(
  direction: EmailSummary["direction"],
  counterparty: string | null | undefined,
  outbound: OutboundState,
  t: ReturnType<typeof useT>,
): string | null {
  // TRIMMED, and blank counts as absent: the server sends "" for a
  // counterparty it could not resolve, and "" is not null — so a bare presence
  // check picked the named form and rendered "Received from " with a trailing
  // space. That is the same dangling preposition this function exists to
  // remove, one character longer.
  const name = counterparty?.trim() ?? "";
  if (direction === "inbound") {
    return name ? t("email.receivedFrom", { who: name }) : t("email.received");
  }
  if (direction === "outbound") {
    const [named, bare] = OUTBOUND_PHRASE[outbound];
    return name ? t(named, { who: name }) : t(bare);
  }
  return null;
}

/**
 * What an outbound row may say about itself: the delivery's own state, or
 * `withheld` for a reader the message is not for.
 *
 * Withheld is a state here rather than a branch elsewhere because it answers
 * the same question — which verb this row has earned. A withheld row keeps the
 * direction and loses everything the delivery says, so it can claim neither
 * that the message went nor that it did not.
 */
export type OutboundState =
  | NonNullable<EmailSummary["delivery"]>["state"]
  | "unconfirmed"
  | "sent_by_hand"
  | "withheld";

// The outbound verb per state, named and bare.
//
// A message with NO delivery row falls on `sent`, and that is not a guess: it
// was logged rather than handed to a provider — somebody recording a mail they
// sent from their own client — and the record of it is the rep's own claim
// that it went.
const OUTBOUND_PHRASE: Record<
  OutboundState,
  readonly [MessageKey, MessageKey]
> = {
  sent_by_hand: ["email.sentByHandTo", "email.sentByHand"],
  pending: ["email.sendingTo", "email.sending"],
  sent: ["email.sentTo", "email.sent"],
  parked: ["email.notSentTo", "email.notSent"],
  unconfirmed: ["email.unconfirmedTo", "email.unconfirmed"],
  bounced: ["email.bouncedFrom", "email.bounced"],
  withheld: ["email.outgoingTo", "email.outgoing"],
};

// A parked send the provider may have accepted reads as unconfirmed, not as unsent.
export function outboundState(
  delivery: EmailSummary["delivery"],
): OutboundState {
  if (delivery?.reason_code === "sent_by_hand") return "sent_by_hand";
  if (
    delivery?.state === "parked" &&
    deliveryUnconfirmed(delivery.reason_code)
  ) {
    return "unconfirmed";
  }
  return delivery?.state ?? "sent";
}

// Why a message did not arrive, as a sentence in the reader's language that
// says who can fix it. The stored reason is operator text and is not shown.
//
// Only for a state that HAS one. A sent message's reason would be the last
// park it recovered from, and a pending one has not been attempted, so there
// is nothing yet to say about why it stopped.
export function troubleReason(
  delivery: EmailSummary["delivery"],
  t: ReturnType<typeof useT>,
  channelProvider?: string,
): string | null {
  if (delivery?.reason_code === "sent_by_hand") return null;
  if (delivery?.state !== "parked" && delivery?.state !== "bounced") {
    return null;
  }
  // A mail names no network, so a refused credential there is a mailbox's.
  return deliveryReasonSentence(t, delivery.reason_code, channelProvider);
}

/** Why a message did not arrive, drawn the same on a mail row and a chat message. */
export function DeliveryTrouble({ reason }: Readonly<{ reason: string }>) {
  return (
    <span className="emailentry__trouble">
      <AlertTriangle aria-hidden="true" />
      {reason}
    </span>
  );
}

/**
 * How many files a message carried, preferring the snapshot the send froze over
 * the live attachment list. Archiving or superseding a document later changes
 * what the library holds. It must change nothing about what the timeline says
 * went out with a message that already left. The live count still answers for
 * an inbound message and for one that was only logged, neither of which was
 * ever staged. A message the reader may not open carries none.
 */
export function attachmentCount(summary: EmailSummary): number {
  if (summary.display_status === "withheld") {
    return 0;
  }
  return summary.delivery?.files?.length ?? summary.attachment_count;
}

// What the row draws, decided in one place.
//
// Every field the withheld status governs is settled here TOGETHER, from the
// row's own reading of the status rather than from trusting the payload to
// have been stripped. The server does strip it; this is the second lock, and
// it exists because a response assembled by a path that forgot would otherwise
// print a counterparty's name beside a message the reader may not open.
function rowFields(summary: EmailSummary, t: ReturnType<typeof useT>) {
  const withheld = summary.display_status === "withheld";
  const counterparty = withheld ? null : summary.counterparty;
  // A withheld row says nothing about delivery, for the reason it says nothing
  // about attachments: "this message you may not read was parked because the
  // recipient blocked us" is the content it just refused, in smaller print.
  // The server already strips it; this is the second lock, as everywhere here.
  const delivery = withheld ? undefined : summary.delivery;
  const direction = directionLine(
    summary.direction,
    counterparty,
    withheld ? "withheld" : outboundState(delivery),
    t,
  );
  const staged = delivery?.files;
  return {
    trouble: troubleReason(delivery, t),
    // The names of the files, for the chip's tooltip.
    stagedNames: staged?.map((file) => file.filename) ?? null,
    withheld,
    // A withheld row keeps its shape and loses its words. Drawing it as absent
    // would leave a reader unable to tell a limited conversation from one that
    // never happened; drawing it as empty would say there was nothing to read,
    // which is a claim about the message rather than about them.
    subject: withheld
      ? t("email.withheldSubject")
      : summary.subject?.trim() || t("email.noSubject"),
    who: direction ?? t("email.aMessage"),
    // An invitation names an event; its body is the calendar's boilerplate,
    // so the row draws the event instead of the words.
    invitation: withheld ? undefined : summary.calendar_invitation,
    // A later calendar mail is drawn as its meeting and what changed, which
    // takes the place of the subject and the words.
    change: withheld ? undefined : summary.calendar_change,
    preview:
      withheld || summary.calendar_invitation || summary.calendar_change
        ? null
        : summary.preview,
    move: moveLabel(summary, withheld) ?? null,
  };
}

/**
 * Why a row does not open, for the two cases where that is the honest answer.
 *
 * `noDetail` — the row has no message to open: a thread projection standing
 * for several messages, or an entry the server gave no activity id.
 * `noReader` — the surface itself mounts no drawer, so there is nowhere to
 * open INTO. The Brief is the one such surface.
 * `withheld` — the message exists and its content is not this reader's. The
 * row keeps its shape and loses its words, which is what `rowFields` already
 * does to every field the status governs; this makes the OPENER honest about
 * the same fact. Borrowing `noDetail` here would say there is no message,
 * and `noReader` would blame the surface for a limit that belongs to the
 * message — both are the wrong sentence about a row a reader will ask about.
 * `hidden` — the thread is hidden as not relevant, so the drawer cannot read
 * it, and no `onOpen` handed along with this reason opens the row.
 *
 * Naming the reason is the point. An optional opener could not tell these
 * apart from a surface that simply forgot to pass one, and a forgotten opener
 * renders a full-fidelity preview that does nothing — the defect this union
 * exists to make unwritable.
 */
type NoOpenReason = "noDetail" | "noReader" | "withheld" | "hidden";

// Thread cards reuse rowFields so withheld messages lose their words here too.
export function EmailWords({ summary }: Readonly<{ summary: EmailSummary }>) {
  const t = useT();
  const { preview } = rowFields(summary, t);
  const [open, setOpen] = useState(false);
  const [setEl, clipped] = useLineClamped(open, preview);
  // Nothing drawn rather than an empty line: the server composes this, so no
  // preview means the sender wrote none — not that the row is still loading.
  if (!preview) {
    return null;
  }
  return (
    <span className="emailentry__text">
      <span
        ref={setEl}
        className={open ? "emailentry__full" : "emailentry__words"}
      >
        {preview}
      </span>
      <EmailExpand
        open={open}
        clipped={clipped}
        onToggle={() => setOpen(!open)}
      />
    </span>
  );
}

function EmailExpand({
  open,
  clipped,
  onToggle,
}: Readonly<{ open: boolean; clipped: boolean; onToggle: () => void }>) {
  const t = useT();
  if (!clipped && !open) return null;
  return (
    <Button
      variant="link"
      aria-expanded={open}
      onClick={(event) => {
        event.stopPropagation();
        onToggle();
      }}
    >
      {t(open ? "timeline.textLess" : "timeline.textMore")}
    </Button>
  );
}

/** When an invitation's event starts, the line a row and the drawer both draw. */
export function InvitationStarts({
  invitation,
}: Readonly<{ invitation: EmailCalendarInvitation }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (!invitation.starts_at) {
    return null;
  }
  return (
    <span className="emailentry__starts">
      {t("email.invitation.startsAt", {
        when: formatActivityWhen(
          invitation.starts_at,
          invitation.starts_precision ?? "instant",
          locale,
          zone,
        ),
      })}
    </span>
  );
}

/**
 * EmailFiles is what messages CARRIED, as one paperclip and a count: for a row,
 * and summed for a thread card that stands for several messages.
 *
 * It lives beside `rowFields`. The withheld rule (a message the reader may
 * not open carries zero) and the frozen send snapshot are then read in one
 * place. A thread card counting `attachment_count` itself would show files on a message
 * whose existence the reader is not told.
 */
export function EmailFiles({
  summaries,
}: Readonly<{ summaries: readonly EmailSummary[] }>) {
  const t = useT();
  const { locale } = useLocale();
  const rows = summaries.map((summary) => rowFields(summary, t));
  const count = summaries.reduce(
    (total, summary) => total + attachmentCount(summary),
    0,
  );
  if (count === 0) {
    return null;
  }
  const names = rows.flatMap((row) => row.stagedNames ?? []);
  return (
    <span
      className="emailentry__files"
      // The names, for a reader who wants to know which files without opening
      // the message. Only when every file is named: a live count knows how
      // many and not what, and a partial list would read as the whole.
      title={names.length === count ? names.join(", ") : undefined}
    >
      <Paperclip aria-hidden="true" />
      {translatePlural(locale, "email.detail.attachments", count, {
        count: formatNumber(count, locale),
      })}
    </span>
  );
}

function StatusBadges({ summary }: Readonly<{ summary: EmailSummary }>) {
  const t = useT();
  const { invitation, move } = rowFields(summary, t);
  return (
    <>
      {invitation && <Badge tone="info">{t("email.invitation.badge")}</Badge>}
      {move && (
        <Badge tone={summary.move === "needs_reply" ? "warning" : undefined}>
          {t(move)}
        </Badge>
      )}
    </>
  );
}

export function EmailEntry({
  summary,
  timestamp,
  ...opener
}: Readonly<{
  /** The server's own row model. Nothing here is derived in the browser. */
  summary: EmailSummary;
  /**
   * Formatted by the caller, which owns the reader's timezone. Absent where
   * the host already prints the time in a column of its own (the memory
   * card), so one row never carries the same figure twice.
   */
  timestamp?: string;
}> &
  Readonly<
    /**
     * Openable, or explicitly not — never silently neither.
     *
     * A caller threading a callback it cannot guarantee (an optional prop, a
     * row that may carry no activity id) takes the first branch and states the
     * fallback reason too: `onOpen` undefined then means what the caller says
     * it means, rather than meaning nobody thought about it.
     */
    | { onSelect: () => void; selected: boolean; disabled?: boolean }
    | { onOpen: () => void }
    | { onOpen: undefined; whyNotOpenable: NoOpenReason }
    | { whyNotOpenable: NoOpenReason }
  >) {
  const t = useT();
  const row = rowFields(summary, t);
  const [open, setOpen] = useState(false);
  const [setEl, clipped] = useLineClamped(open, row.preview);
  const wrap = (child: ReactNode) => (
    <div className="emailentry-shell">
      {child}
      <EmailExpand
        open={open && !!row.preview}
        clipped={clipped && !!row.preview}
        onToggle={() => setOpen(!open)}
      />
    </div>
  );
  const Kind = row.invitation || row.change ? CalendarClock : Mail;
  const hidden =
    "whyNotOpenable" in opener && opener.whyNotOpenable === "hidden";

  const content = (
    <>
      <span className="emailentry__lead">
        <Kind aria-hidden="true" />
        {/* The envelope is hidden from a screen reader, which hears the kind. */}
        <span className="sr-only">{t("timeline.kind.email")}</span>
        <span className="emailentry__who">{row.who}</span>
        {timestamp && <span className="emailentry__when">{timestamp}</span>}
      </span>
      {row.change ? (
        <MeetingChange change={row.change} fallbackTitle={row.subject} />
      ) : (
        <span className="emailentry__subject">{row.subject}</span>
      )}
      {/* The server composes this line, so an empty one means the sender
          wrote nothing, not that the row is loading. */}
      {row.preview && (
        <span
          ref={setEl}
          className={open ? "emailentry__full" : "emailentry__preview"}
        >
          {row.preview}
        </span>
      )}
      {row.invitation && <InvitationStarts invitation={row.invitation} />}
      <span className="emailentry__marks">
        {/* Who may read it, as the one mark the drawer and the contact panel
            draw too. `display_status` is the server's word and the mark's
            vocabulary contains every value of it, so the row prints the state
            it was sent and never re-derives one. */}
        <VisibilityBadge state={summary.display_status} />
        {hidden ? <HiddenMailBadge /> : <StatusBadges summary={summary} />}
        <EmailFiles summaries={[summary]} />
      </span>
      {/* The lead line says it did not arrive; this is the part a rep can act on. */}
      {row.trouble && <DeliveryTrouble reason={row.trouble} />}
    </>
  );

  if ("onSelect" in opener && summary.display_status !== "withheld") {
    return wrap(
      <button
        type="button"
        className="emailentry emailentry--open"
        onClick={opener.onSelect}
        aria-pressed={opener.selected}
        disabled={opener.disabled}
      >
        {content}
      </button>,
    );
  }
  const onOpen = "onOpen" in opener && !hidden ? opener.onOpen : undefined;
  if (!onOpen) {
    return wrap(<div className="emailentry">{content}</div>);
  }
  return wrap(
    <button
      type="button"
      className="emailentry emailentry--open"
      onClick={onOpen}
      aria-haspopup="dialog"
    >
      {content}
    </button>,
  );
}
