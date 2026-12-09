import { useQueryClient } from "@tanstack/react-query";
import { useId } from "react";
import { SendPermission } from "../../components/sendpermission";
import { Badge, Button, Card } from "../../design-system/atoms";
import { useToast } from "../../design-system/toast";
import {
  formatDateTime,
  formatNumber,
  formatTimeOfDay,
  isRenderableZone,
} from "../../format/format";
import { zoneNameAndOffset } from "../../format/timezone";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { deliveryReasonSentence } from "../../lib/deliveryreason";
import { labelFor, valueFor } from "../../lib/labelfor";
import { useOpenSource } from "../../lib/opensource";
import { logUnexpectedError } from "../../lib/problem";
import { useSendPermission } from "../../lib/usesendpermission";
import { useViewerZone } from "../../lib/viewerzone";
import { DirectSendAction } from "./directsendaction";
import { directSendOutcomeKey } from "./directsendmodal";
import { ReviewRefusals, useHeldReview } from "./reviewrefusals";
import { dropsOperatorReason, isEditable } from "./schedulededit";
import { messageZone } from "./scheduledmoment";
import type { ScheduledSend, Status } from "./scheduledqueue";
import { isParkedRelease, ParkedVerbs } from "./scheduledsends.parked";
import { type Move, RescheduleMenu } from "./scheduledsends.reschedule";
import { heldSendReview, isCommunicationReview } from "./sendreview";

// What each status says, in the five-state vocabulary. `scheduled` is work
// still in flight, `sent` is the favourable outcome, `held` needs a human
// before it can go, and `cancelled` is a send that will never happen. Each has
// its own tone, so a send that landed and one a rep withdrew never look alike.
const STATUS_TONE: Record<Status, "info" | "success" | "warning" | undefined> =
  {
    scheduled: "info",
    released: "info",
    sent: "success",
    cancelled: undefined,
    held: "warning",
  };

const STATUS_LABEL: Record<Status, MessageKey> = {
  scheduled: "sched.status.scheduled",
  released: "sched.status.released",
  sent: "sched.status.sent",
  cancelled: "sched.status.cancelled",
  held: "sched.status.held",
};

// Why a human has to look at it, in the contract's own closed set. Rendered as
// words because `held_reason` is a wire token and a rep cannot act on
// `timer_exhausted`.
// Keyed by the contract's own type, so a reason the contract adds fails the
// build here until it has words.
const HELD_REASON_LABEL: Record<
  NonNullable<ScheduledSend["held_reason"]>,
  MessageKey
> = {
  consent_withdrawn: "sched.held.consentWithdrawn",
  sender_inactive: "sched.held.senderInactive",
  missed_window: "sched.held.missedWindow",
  timer_exhausted: "sched.held.timerExhausted",
  send_refused: "sched.held.sendRefused",
  passport_revoked: "sched.held.passportRevoked",
  followup_settled: "sched.held.followupSettled",
  meeting_canceled: "sched.held.meetingCanceled",
  recipient_stopped: "sched.held.recipientStopped",
  recipient_replied: "sched.held.recipientReplied",
};

// Which statuses the server will still let a rep move or delete. It mirrors
// the store's own `status IN ('scheduled','held')` predicate, and it is spelled
// here so a row cannot offer a verb the write is about to refuse.
const STILL_MOVABLE: ReadonlySet<Status> = new Set<Status>([
  "scheduled",
  "held",
]);

/**
 * The zone a send's moment is rendered in.
 *
 * The wire carries the IANA zone the human picked the moment in, kept so it
 * re-renders as meant. `formatDateTime` throws on anything that is not an IANA
 * name, a fixed offset included. An offset freezes the DST rules of the day it
 * was picked. On this page that throw would take the whole list down over one row.
 *
 * So a zone this runtime cannot resolve falls back to the reader's own and is
 * logged. That is a claim about the server, not the reader: a conforming one
 * cannot produce it. Without the log, a fork's malformed zone would go
 * unnoticed while every moment on the page shifted.
 *
 * The question is asked with `isRenderableZone`, the formatter's own predicate,
 * and not by probing Intl here. Probing Intl asks whether the name resolves,
 * which every fixed offset does. So `Etc/GMT-1`, `GMT` and `+01:00` would pass
 * that probe and then throw inside `formatDateTime`, in the case the fallback
 * exists for.
 */
function renderZone(wireZone: string, readerZone: string): string {
  if (isRenderableZone(wireZone)) {
    return wireZone;
  }
  logUnexpectedError(
    new Error(`scheduled_tz is not a renderable IANA zone: "${wireZone}"`),
  );
  return readerZone;
}

/**
 * One row's moment, in the zone it was chosen in, naming that zone when it is
 * not the reader's own.
 *
 * A rep schedules 09:00 from Berlin and reads the page from Hanoi. Told 14:00
 * with no explanation, they read a bug. Told 09:00 with no zone, they read a
 * message that will land at the wrong end of the recipient's morning.
 *
 * `timeOnly` is for a row under a day heading, where the date is already said.
 */
function Moment({
  send,
  readerZone,
  timeOnly,
  labelled,
}: Readonly<{
  send: ScheduledSend;
  readerZone: string;
  timeOnly: boolean;
  /** Says what the time is, for a row that is no longer waiting for it. */
  labelled: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = renderZone(send.scheduled_tz, readerZone);
  const when =
    timeOnly && zone === readerZone
      ? formatTimeOfDay(send.scheduled_at, locale, zone)
      : formatDateTime(send.scheduled_at, locale, zone);
  return (
    <span className="scheduledsends-moment">
      {labelled ? t("sched.scheduledFor", { when }) : when}
      {zone !== readerZone && (
        <span className="t-caption">
          {t("sched.inZone", {
            zone: zoneNameAndOffset(locale, new Date(send.scheduled_at), zone),
          })}
        </span>
      )}
    </span>
  );
}

/** What the row is called: the subject, or a channel reply's own name. */
export function sendTitle(send: ScheduledSend, t: Translator): string {
  return send.channel_provider ? t("sched.channelReply") : send.subject;
}

/** The To line, with the rest counted rather than listed. */
function recipientLine(
  send: ScheduledSend,
  t: Translator,
  locale: Locale,
): string {
  // A channel reply names no address; it answers its conversation.
  if (send.channel_provider) return t("sched.channelReplyTo");
  const [first, ...rest] = send.to;
  if (!first) {
    // Required on the wire and non-empty in every path that writes it. Stated
    // rather than rendered as an empty cell, which reads as a message addressed
    // to nobody.
    return t("sched.recipientsUnknown");
  }
  return rest.length === 0
    ? first
    : t("sched.recipientsMore", {
        first,
        count: formatNumber(rest.length, locale),
      });
}

/** Why the row's Edit is refused, as one line the button points at. */
function EditRefusalLine({
  send,
  id,
}: Readonly<{ send: ScheduledSend; id: string }>) {
  const t = useT();
  if (!dropsOperatorReason(send)) {
    return null;
  }
  return (
    <span id={id} className="t-caption">
      {t("sched.editRefused.operatorReason")}
    </span>
  );
}

function EditVerb({
  send,
  refusalId,
  onEdit,
}: Readonly<{
  send: ScheduledSend;
  refusalId: string;
  onEdit: (send: ScheduledSend) => void;
}>) {
  const t = useT();
  const refused = dropsOperatorReason(send);
  if (!refused && !isEditable(send)) {
    return null;
  }
  return (
    <Button
      variant="ghost"
      reasonId={refused ? refusalId : undefined}
      onClick={() => onEdit(send)}
    >
      <span aria-hidden>{t("sched.edit")}</span>
      <span className="sr-only">
        {t("sched.editFor", { subject: sendTitle(send, t) })}
      </span>
    </Button>
  );
}

/**
 * The review a held message's refusal opened, for a reader the server lets
 * confirm it. The message is already due, so the row says the sender picks
 * now or a new moment, and tells them what came of it.
 */
function HeldReview({ send }: Readonly<{ send: ScheduledSend }>) {
  const t = useT();
  const toast = useToast();
  const readerZone = useViewerZone();
  const queryClient = useQueryClient();
  const review =
    send.status === "held"
      ? heldSendReview(send.review_id, send.review_actions)
      : null;
  if (!review?.actions.includes("direct_send")) {
    return null;
  }
  return (
    <>
      <p className="t-caption">{t("sched.held.confirmChoosesWhen")}</p>
      <DirectSendAction
        review={review}
        laterZone={messageZone(send, readerZone)}
        onSent={(outcome) => {
          toast.show(t(directSendOutcomeKey(outcome)));
          void queryClient.invalidateQueries({ queryKey: ["scheduled-sends"] });
        }}
      />
    </>
  );
}

/**
 * What a held message needs, said once. The sentence is the hold's own reason.
 * Under it, when a review stands over the refusal, come the recipients, the
 * consent basis and the missing footer details. The exception dialog draws the
 * same review the same way, so the row and the dialog name the same recipients.
 */
function HeldExplanation({
  send,
  reasonKey,
}: Readonly<{ send: ScheduledSend; reasonKey: MessageKey | undefined }>) {
  const t = useT();
  const review = useHeldReview(send.review_id);
  return (
    <>
      {reasonKey && <p className="scheduledsends-held">{t(reasonKey)}</p>}
      {review.data && isCommunicationReview(review.data) && (
        <ReviewRefusals review={review.data} />
      )}
    </>
  );
}

/** Where a message that already fired stands: sent, on its way, or not delivered. */
function DeliveryLine({
  send,
  readerZone,
}: Readonly<{ send: ScheduledSend; readerZone: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const openSource = useOpenSource();
  const zone = renderZone(send.scheduled_tz, readerZone);
  const copyId = send.activity_id;
  return (
    <>
      {send.sent_at && (
        <p className="t-caption">
          {t("sched.sentAt", {
            when: formatDateTime(send.sent_at, locale, zone),
          })}
        </p>
      )}
      {send.status === "released" && send.delivery_status === "in_progress" && (
        <p className="t-caption">{t("sched.sending")}</p>
      )}
      {send.delivery_status === "parked" && (
        <p className="scheduledsends-held">
          {t("sched.parked", {
            outcome: deliveryReasonSentence(t, send.delivery_reason_code),
          })}
        </p>
      )}
      {copyId && openSource && (
        <Button variant="ghost" onClick={() => openSource(copyId)}>
          {t("sched.openSent")}
        </Button>
      )}
    </>
  );
}

/** The first line of a message, for a row that says what the message is. */
function previewOf(body: string | undefined): string | null {
  const line = body
    ?.trim()
    .split("\n")
    .map((part) => part.trim())[0];
  return line ? line : null;
}

/**
 * What became of a message that is no longer waiting. A parked delivery reads
 * "Not delivered" until the sender discards it, and "Not sent" after.
 */
function StatusBadge({ send }: Readonly<{ send: ScheduledSend }>) {
  const t = useT();
  if (send.delivery_status !== "parked") {
    return (
      <Badge tone={STATUS_TONE[send.status]}>
        {t(labelFor(STATUS_LABEL, send.status))}
      </Badge>
    );
  }
  return send.status === "cancelled" ? (
    <Badge>{t("sched.status.notSent")}</Badge>
  ) : (
    <Badge tone="warning">{t("sched.status.parked")}</Badge>
  );
}

/** The badge and the verbs a row offers, which depend on whether it still waits for the sender. */
function RowSide({
  send,
  now,
  isNext,
  movePending,
  refusalId,
  onMove,
  onEdit,
  onDelete,
}: Readonly<{
  send: ScheduledSend;
  now: Date;
  isNext: boolean;
  movePending: boolean;
  refusalId: string;
  onMove: (move: Move) => void;
  onEdit: (send: ScheduledSend) => void;
  onDelete: (send: ScheduledSend) => void;
}>) {
  const t = useT();
  return (
    <div className="scheduledsends-side">
      {isNext ? (
        <Badge tone="accent">{t("sched.nextBadge")}</Badge>
      ) : (
        send.status !== "scheduled" && <StatusBadge send={send} />
      )}
      {isParkedRelease(send) && (
        <ParkedVerbs
          send={send}
          subject={sendTitle(send, t)}
          onDiscard={onDelete}
        />
      )}
      {STILL_MOVABLE.has(send.status) && (
        <div className="scheduledsends-verbs">
          {!send.channel_provider && (
            <RescheduleMenu
              send={send}
              now={now}
              pending={movePending}
              onMove={onMove}
            />
          )}
          <EditVerb send={send} refusalId={refusalId} onEdit={onEdit} />
          {send.status === "held" && !send.channel_provider && (
            <span className="t-caption">{t("sched.retryNote")}</span>
          )}
          <Button variant="danger" onClick={() => onDelete(send)}>
            <span aria-hidden>{t("sched.delete")}</span>
            <span className="sr-only">
              {t("sched.deleteFor", { subject: sendTitle(send, t) })}
            </span>
          </Button>
        </div>
      )}
    </div>
  );
}

export function SendRow({
  send,
  readerZone,
  now,
  timeOnly,
  isNext,
  movePending,
  onMove,
  onEdit,
  onDelete,
}: Readonly<{
  send: ScheduledSend;
  readerZone: string;
  now: Date;
  timeOnly: boolean;
  isNext: boolean;
  movePending: boolean;
  onMove: (move: Move) => void;
  onEdit: (send: ScheduledSend) => void;
  onDelete: (send: ScheduledSend) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const refusalId = useId();
  const actionable = STILL_MOVABLE.has(send.status);
  const held = send.status === "held";
  const fired = !actionable;
  const heldReasonKey = send.held_reason
    ? valueFor(HELD_REASON_LABEL, send.held_reason, undefined)
    : undefined;
  const preview = previewOf(send.body);
  // What the engine says about this message now, for a message that will still
  // go. It is asked the way the fire asks: every addressee, the frozen claim and
  // the frozen records. So the row cannot say "will send" about a message the
  // fire then holds. A closed row is not asked: nothing about it will change on
  // its own, and a verdict on a cancelled message is noise.
  const permission = useSendPermission({
    recipients: [...send.to, ...(send.cc ?? []), ...(send.bcc ?? [])],
    anchorActivityId: send.anchor_activity_id ?? undefined,
    links: send.links,
    context: send.communication_context,
    marketingPurpose: send.marketing_purpose,
    consentPurpose: send.consent_purpose,
    evidence: send.evidence,
    recipientCountries: send.recipient_countries,
    draft: {
      subject: send.subject,
      body: send.body,
      htmlBody: send.html_body,
      attachmentIds: send.attachments?.map((file) => file.id),
    },
    enabled: actionable && !held && !send.channel_provider,
  });
  return (
    <Card
      as="li"
      className={[
        "scheduledsends-send",
        isNext && "scheduledsends-send-next",
        send.status === "held" && "scheduledsends-send-held",
      ]
        .filter(Boolean)
        .join(" ")}
    >
      <Moment
        send={send}
        readerZone={readerZone}
        timeOnly={timeOnly}
        labelled={held || fired}
      />
      <div className="scheduledsends-summary">
        <strong>{sendTitle(send, t)}</strong>
        <span className="t-caption">{recipientLine(send, t, locale)}</span>
        {preview && (
          <span className="scheduledsends-preview t-caption">{preview}</span>
        )}
        {/* A held message says why on the row rather than in a tooltip, once:
            the hold's reason, then what the review under it names. The live
            permission preview is not drawn beside it, because it is asked
            about the message as it stands now and can say something else. */}
        {held && <HeldExplanation send={send} reasonKey={heldReasonKey} />}
        {held && <HeldReview send={send} />}
        {fired && <DeliveryLine send={send} readerZone={readerZone} />}
        {actionable && <EditRefusalLine send={send} id={refusalId} />}
        {/* What the engine says about a waiting message now: whose decision
            a stop would be, in the words the composer uses. Read-only: the
            queue moves or deletes a message, and an override belongs where the
            message is written. */}
        {actionable && !held && (
          <SendPermission
            preview={permission.preview}
            asking={permission.asking}
            unanswered={permission.unanswered}
            namesRecipients
          />
        )}
      </div>
      <RowSide
        send={send}
        now={now}
        isNext={isNext}
        movePending={movePending}
        refusalId={refusalId}
        onMove={onMove}
        onEdit={onEdit}
        onDelete={onDelete}
      />
    </Card>
  );
}
