import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import {
  decidingRecipient,
  SendPermission,
} from "../../components/sendpermission";
import { Badge, Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import {
  CircleAlert,
  Globe,
  SendHorizontal,
  ShieldAlert,
  ShieldQuestion,
  TriangleAlert,
} from "../../design-system/icons";
import type { RowFocusProps } from "../../design-system/listgrid.rowfocus";
import { PanelRow } from "../../design-system/panel";
import { Popover } from "../../design-system/popover";
import { useToast } from "../../design-system/toast";
import { calendarDay } from "../../format/calendarday";
import { dateTileParts } from "../../format/datetile";
import {
  formatDayMonth,
  formatTimeOfDay,
  formatWeekdayTime,
} from "../../format/format";
import { zoneNameAndOffset } from "../../format/timezone";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { SCHEDULED_SENDS_KEY } from "../../lib/activitykeys";
import {
  deliveryReasonSentence,
  deliveryUnconfirmed,
} from "../../lib/deliveryreason";
import { valueFor } from "../../lib/labelfor";
import { useOpenSource } from "../../lib/opensource";
import { useViewerZone } from "../../lib/viewerzone";
import { DirectSendAction } from "./directsendaction";
import { directSendOutcomeKey } from "./directsendmodal";
import { ReviewRefusals, useHeldReview } from "./reviewrefusals";
import { messageZone, otherZone } from "./scheduledmoment";
import {
  type QueueTab,
  type ScheduledSend,
  STILL_MOVABLE,
  sendTitle,
} from "./scheduledqueue";
import type { SendCheckAnswer } from "./scheduledsends.checks";
import { isParkedRelease } from "./scheduledsends.parked";
import { RowNote } from "./scheduledsends.parts";
import { Recipient } from "./scheduledsends.recipient";
import type { Move } from "./scheduledsends.reschedule";
import { SendStatusBadge, statusOf } from "./scheduledsends.status";
import {
  isStoppedBeforeSending,
  isUndelivered,
  UndeliveredLine,
} from "./scheduledsends.undelivered";
import { RowVerbs } from "./scheduledsends.verbs";
import { rowMoment } from "./scheduledtimeline";
import { heldSendReview, isCommunicationReview } from "./sendreview";

// Why a human has to look at it, in the contract's own closed set. Keyed by the
// contract's own type, so a reason the contract adds fails the build here.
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
  sent_by_hand: "sched.held.sentByHand",
};

/**
 * The moment in the zone the message was scheduled in, when that is not the
 * reader's. The weekday joins the time when that zone's calendar is a day off.
 */
function ZoneNote({
  send,
  readerZone,
}: Readonly<{ send: ScheduledSend; readerZone: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = otherZone(send, readerZone);
  if (!zone) return null;
  const at = new Date(send.scheduled_at);
  const sameDay = calendarDay(at, zone) === calendarDay(at, readerZone);
  const time = sameDay
    ? formatTimeOfDay(send.scheduled_at, locale, zone)
    : formatWeekdayTime(send.scheduled_at, locale, zone);
  return (
    <RowNote icon={Globe}>
      {t("sched.zoneNote", {
        time,
        zone: zoneNameAndOffset(locale, at, zone),
      })}
    </RowNote>
  );
}

/**
 * The review a held message's refusal opened, for a reader the server lets
 * confirm it. The message is already due, so the sender picks now or a new
 * moment, and the toast says what came of it.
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
    <div className="scheduledsends-review">
      <p className="t-caption">{t("sched.held.confirmChoosesWhen")}</p>
      <DirectSendAction
        review={review}
        laterZone={messageZone(send, readerZone)}
        onSent={(outcome) => {
          toast.show(t(directSendOutcomeKey(outcome)));
          void queryClient.invalidateQueries({ queryKey: SCHEDULED_SENDS_KEY });
        }}
      />
    </div>
  );
}

/**
 * Why a held message stopped, said once: the hold's reason, then what the
 * review under it names. The exception dialog draws the same review.
 */
function HeldExplanation({ send }: Readonly<{ send: ScheduledSend }>) {
  const t = useT();
  const review = useHeldReview(send.review_id);
  const reasonKey = send.held_reason
    ? valueFor(HELD_REASON_LABEL, send.held_reason, undefined)
    : undefined;
  return (
    <>
      {reasonKey && (
        <RowNote icon={TriangleAlert} tone="warning">
          {t(reasonKey)}
        </RowNote>
      )}
      {review.data && isCommunicationReview(review.data) && (
        <ReviewRefusals review={review.data} />
      )}
    </>
  );
}

/** Where a message that already fired stands: on its way, or not delivered. */
function DeliveryLine({ send }: Readonly<{ send: ScheduledSend }>) {
  const t = useT();
  if (isUndelivered(send)) return <UndeliveredLine send={send} />;
  if (send.status === "released" && send.delivery_status === "in_progress") {
    return <RowNote icon={SendHorizontal}>{t("sched.sending")}</RowNote>;
  }
  if (send.delivery_status !== "parked") return null;
  return (
    <RowNote icon={CircleAlert} tone="warning">
      {t(
        deliveryUnconfirmed(send.delivery_reason_code)
          ? "sched.unconfirmed"
          : "sched.parked",
        {
          outcome: deliveryReasonSentence(
            t,
            send.delivery_reason_code,
            send.channel_provider,
          ),
        },
      )}
      {isParkedRelease(send) && !send.can_send_again && (
        <>
          {" "}
          <span>{t("sched.noSendAgain")}</span>
        </>
      )}
    </RowNote>
  );
}

/** The first line of a message, so the row says what it is about. */
function previewOf(body: string | undefined): string | null {
  const line = body
    ?.trim()
    .split("\n")
    .map((part) => part.trim())[0];
  return line ? line : null;
}

/** The subject, which opens the message's saved copy once there is one. */
function Subject({ send, id }: Readonly<{ send: ScheduledSend; id: string }>) {
  const t = useT();
  const openSource = useOpenSource();
  const title = sendTitle(send, t);
  const copyId = send.activity_id;
  if (!copyId || !openSource || isStoppedBeforeSending(send)) {
    return (
      <strong id={id} className="scheduledsends-subject">
        {title}
      </strong>
    );
  }
  return (
    <Button
      variant="link"
      align="start"
      className="scheduledsends-subject btn-valuelabel"
      aria-label={t(
        send.status === "sent" ? "sched.openSentFor" : "sched.openMessageFor",
        { subject: title },
      )}
      onClick={() => openSource(copyId)}
    >
      <span id={id}>{title}</span>
    </Button>
  );
}

/** Only a stop is drawn; a check that did not complete is one quiet note. */
function SendCheck({ answer }: Readonly<{ answer?: SendCheckAnswer }>) {
  const t = useT();
  if (!answer) return null;
  if (answer === "unanswered") {
    return (
      <RowNote icon={ShieldQuestion}>{t("sendPermission.unanswered")}</RowNote>
    );
  }
  const { state } = decidingRecipient(answer.preview);
  if (state !== "unproven" && state !== "refused") return null;
  return (
    <RowNote
      icon={state === "refused" ? ShieldAlert : ShieldQuestion}
      tone={state === "refused" ? "warning" : undefined}
    >
      <Popover
        label={t(
          state === "refused"
            ? "sendPermission.refused"
            : "sendPermission.unproven",
        )}
        width="wide"
        dialog
      >
        {/* Read-only here: an override belongs where the message is written. */}
        <SendPermission preview={answer.preview} namesRecipients />
      </Popover>
    </RowNote>
  );
}

type RowProps = Readonly<{
  send: ScheduledSend;
  readerZone: string;
  now: Date;
  tab: QueueTab;
  isNext: boolean;
  /** This message's own move or undo is running. */
  movePending: boolean;
  /** Another move is running. */
  moveWaiting?: boolean;
  /** The row just moved here, so it arrives with a short slide. */
  arrived?: boolean;
  /** What a failed write on this row says, already in the reader's language. */
  error?: string | null;
  /** What the engine says about a waiting message, once it has answered. */
  check?: SendCheckAnswer;
  onMove: (move: Move, from: ScheduledSend) => void;
  onEdit: (send: ScheduledSend) => void;
  onDelete: (send: ScheduledSend) => void;
  /** The row's leading box, on a tab whose rows can be ticked. */
  pick?: ReactNode;
  /** The row's place in the page's key walk. */
  focus?: RowFocusProps<HTMLLIElement>;
  onMoveClose?: (moved: boolean) => void;
}>;

export function SendRow({
  send,
  readerZone,
  now,
  tab,
  isNext,
  movePending,
  moveWaiting,
  arrived = false,
  error = null,
  check,
  onMove,
  onEdit,
  onDelete,
  pick,
  focus,
  onMoveClose,
}: RowProps) {
  const t = useT();
  const { locale } = useLocale();
  const timeId = useId();
  const subjectId = useId();
  const at = rowMoment(send, tab);
  // History reads as a log: who it went to, not what it said.
  const preview = tab === "history" ? null : previewOf(send.body);
  return (
    <li
      data-send={send.id}
      aria-labelledby={focus ? `${timeId} ${subjectId}` : undefined}
      {...focus}
    >
      <PanelRow
        record
        className={[
          "scheduledsends-send",
          tab === "history" && "scheduledsends-send-log",
          arrived && "scheduledsends-send-arrived",
        ]
          .filter(Boolean)
          .join(" ")}
      >
        <span
          className="scheduledsends-rail"
          data-dot={isNext ? "next" : (statusOf(send)?.kind ?? "waiting")}
          aria-hidden="true"
        />
        {pick && <span className="scheduledsends-pickcell">{pick}</span>}
        <time id={timeId} className="scheduledsends-time" dateTime={at}>
          {tab === "history" ? (
            <>
              <span>
                {dateTileParts(at, locale, readerZone).weekday}{" "}
                {formatDayMonth(at, locale, readerZone)}
              </span>
              <span className="scheduledsends-clock t-caption">
                {formatTimeOfDay(at, locale, readerZone)}
              </span>
            </>
          ) : (
            formatTimeOfDay(at, locale, readerZone)
          )}
        </time>
        <div className="scheduledsends-head">
          <Subject send={send} id={subjectId} />
          {isNext ? (
            <Badge tone="accent">{t("sched.nextBadge")}</Badge>
          ) : (
            <SendStatusBadge send={send} />
          )}
        </div>
        <p className="scheduledsends-caption t-caption">
          <Recipient send={send} />
          {preview && (
            <>
              {" "}
              <span aria-hidden="true">·</span> <span>{preview}</span>
            </>
          )}
        </p>
        <div className="scheduledsends-notes">
          {STILL_MOVABLE.has(send.status) && (
            <ZoneNote send={send} readerZone={readerZone} />
          )}
          {send.status === "held" && <HeldExplanation send={send} />}
          {send.status === "held" && <HeldReview send={send} />}
          <DeliveryLine send={send} />
          <SendCheck answer={check} />
          <ErrorLine>{error}</ErrorLine>
        </div>
        <RowVerbs
          send={send}
          now={now}
          movePending={movePending}
          moveWaiting={moveWaiting}
          onMove={onMove}
          onMoveClose={onMoveClose}
          onEdit={onEdit}
          onDelete={onDelete}
        />
      </PanelRow>
    </li>
  );
}
