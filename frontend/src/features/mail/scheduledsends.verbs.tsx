// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button, OverflowMenu } from "../../design-system/atoms";
import { QuietVerbs } from "../../design-system/verbvolume";
import { type Translator, useT } from "../../i18n";
import { dropsOperatorReason, isEditable } from "./schedulededit";
import type { ScheduledSend } from "./scheduledqueue";
import { isParkedRelease, ParkedVerbs } from "./scheduledsends.parked";
import { type Move, RescheduleMenu } from "./scheduledsends.reschedule";
import { offersTryAgain, UndeliveredVerbs } from "./scheduledsends.undelivered";

// Holds a new moment cannot lift: the message would only be held again.
const TIME_CANNOT_FIX: ReadonlySet<ScheduledSend["held_reason"]> = new Set<
  ScheduledSend["held_reason"]
>([
  "consent_withdrawn",
  "sender_inactive",
  "passport_revoked",
  "recipient_stopped",
]);

function subjectOf(send: ScheduledSend, t: Translator): string {
  return send.channel_provider ? t("sched.channelReply") : send.subject;
}

/** A verb's word on screen and its name with the row's subject for a screen reader. */
function Named({ word, name }: Readonly<{ word: string; name: string }>) {
  return (
    <>
      <span aria-hidden>{word}</span>
      <span className="sr-only">{name}</span>
    </>
  );
}

/** Reschedule, or the reason a new moment would not help. */
function MoveVerb({
  send,
  now,
  pending,
  onMove,
}: Readonly<{
  send: ScheduledSend;
  now: Date;
  pending: boolean;
  onMove: (move: Move) => void;
}>) {
  const t = useT();
  if (send.channel_provider) return null;
  if (send.status === "held" && TIME_CANNOT_FIX.has(send.held_reason)) {
    return (
      <Button variant="ghost" reason={t("sched.moveRefused")}>
        <Named
          word={t("sched.move")}
          name={t("sched.moveFor", { subject: send.subject })}
        />
      </Button>
    );
  }
  return (
    <RescheduleMenu send={send} now={now} pending={pending} onMove={onMove} />
  );
}

/** Edit and Delete for a message that still waits, behind the row's menu. */
function WaitingMenu({
  send,
  onEdit,
  onDelete,
}: Readonly<{
  send: ScheduledSend;
  onEdit: (send: ScheduledSend) => void;
  onDelete: (send: ScheduledSend) => void;
}>) {
  const t = useT();
  const subject = subjectOf(send, t);
  const refused = dropsOperatorReason(send);
  return (
    <OverflowMenu
      label={t("table.rowActions", { name: subject })}
      glyphs="action"
    >
      {(refused || isEditable(send)) && (
        <Button
          action="edit"
          reason={refused ? t("sched.editRefused.operatorReason") : undefined}
          onClick={() => onEdit(send)}
        >
          <Named
            word={t("sched.edit")}
            name={t("sched.editFor", { subject })}
          />
        </Button>
      )}
      <Button
        action="delete"
        variant="danger"
        aria-haspopup="dialog"
        onClick={() => onDelete(send)}
      >
        <Named
          word={t("sched.delete")}
          name={t("sched.deleteFor", { subject })}
        />
      </Button>
    </OverflowMenu>
  );
}

/**
 * Every face a row's leading verb can take, drawn unseen in each panel's grid.
 * The verb column then fits the widest face, so every panel matches.
 */
export function VerbFaces() {
  const t = useT();
  return (
    <li className="scheduledsends-sizer" aria-hidden="true" inert>
      <QuietVerbs>
        <Button variant="primary" tabIndex={-1}>
          {t("sched.retryNow")}
        </Button>
        <Button variant="primary" tabIndex={-1}>
          {t("sched.sendAgain")}
        </Button>
        <Button tabIndex={-1}>{t("sched.move")}</Button>
        <Button reason={t("sched.moveRefused")}>{t("sched.move")}</Button>
      </QuietVerbs>
    </li>
  );
}

/**
 * The verbs a row offers: its one likely verb in view, the rest behind the
 * row's menu, and what removes a message always last there.
 */
export function RowVerbs({
  send,
  now,
  movePending,
  onMove,
  onEdit,
  onDelete,
}: Readonly<{
  send: ScheduledSend;
  now: Date;
  movePending: boolean;
  onMove: (move: Move) => void;
  onEdit: (send: ScheduledSend) => void;
  onDelete: (send: ScheduledSend) => void;
}>) {
  const t = useT();
  const subject = subjectOf(send, t);
  const waiting = send.status === "scheduled" || send.status === "held";
  if (!waiting && !isParkedRelease(send) && !offersTryAgain(send)) return null;
  return (
    <div className="scheduledsends-verbs">
      <QuietVerbs>
        {isParkedRelease(send) && (
          <ParkedVerbs send={send} subject={subject} onDiscard={onDelete} />
        )}
        {offersTryAgain(send) && (
          <UndeliveredVerbs send={send} subject={subject} />
        )}
        {waiting && (
          <>
            <MoveVerb
              send={send}
              now={now}
              pending={movePending}
              onMove={onMove}
            />
            <WaitingMenu send={send} onEdit={onEdit} onDelete={onDelete} />
          </>
        )}
      </QuietVerbs>
    </div>
  );
}
