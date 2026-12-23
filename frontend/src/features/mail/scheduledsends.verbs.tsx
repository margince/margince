// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button, OverflowMenu } from "../../design-system/atoms";
import { QuietVerbs } from "../../design-system/verbvolume";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { dropsOperatorReason, isEditable } from "./schedulededit";
import {
  offersReschedule,
  type ScheduledSend,
  STILL_MOVABLE,
  sendTitle,
} from "./scheduledqueue";
import { isParkedRelease, ParkedVerbs } from "./scheduledsends.parked";
import { Named } from "./scheduledsends.parts";
import { type Move, RescheduleMenu } from "./scheduledsends.reschedule";
import { offersTryAgain, UndeliveredVerbs } from "./scheduledsends.undelivered";

// The words a row's leading verb can show: Try again now, Send again, Reschedule.
const LEADING_VERBS = [
  "sched.retryNow",
  "sched.sendAgain",
  "sched.move",
] as const satisfies readonly MessageKey[];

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
  const subject = sendTitle(send, t);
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
      {LEADING_VERBS.map((key) => (
        <Button key={key} tabIndex={-1}>
          {t(key)}
        </Button>
      ))}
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
  moveWaiting,
  onMove,
  onMoveClose,
  onEdit,
  onDelete,
}: Readonly<{
  send: ScheduledSend;
  now: Date;
  movePending: boolean;
  moveWaiting?: boolean;
  onMove: (move: Move, from: ScheduledSend) => void;
  onMoveClose?: (moved: boolean) => void;
  onEdit: (send: ScheduledSend) => void;
  onDelete: (send: ScheduledSend) => void;
}>) {
  const t = useT();
  const subject = sendTitle(send, t);
  const waiting = STILL_MOVABLE.has(send.status);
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
            {offersReschedule(send) && (
              <RescheduleMenu
                send={send}
                now={now}
                pending={movePending}
                waiting={moveWaiting}
                onMove={onMove}
                onClose={onMoveClose}
              />
            )}
            <WaitingMenu send={send} onEdit={onEdit} onDelete={onDelete} />
          </>
        )}
      </QuietVerbs>
    </div>
  );
}
