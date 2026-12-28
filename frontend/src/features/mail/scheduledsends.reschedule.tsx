// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useState } from "react";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { isoOrBlank } from "../../design-system/dateinput";
import { Popover } from "../../design-system/popover";
import { clockOrBlank } from "../../design-system/timeinput";
import { QuietVerbs } from "../../design-system/verbvolume";
import { localDateTimeValue } from "../../format/calendarday";
import { useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";
import {
  momentInZone,
  type ScheduleFields,
  scheduleFields,
} from "./composeschedule";
import {
  type MomentChoice,
  MomentFields,
  MomentPicker,
  messageZone,
  useMomentChoice,
} from "./scheduledmoment";
import type { ScheduledSend } from "./scheduledqueue";
import { Named } from "./scheduledsends.parts";

/** The write: the row's identity and version travel with the new moment. */
export type Move = Readonly<{
  id: string;
  version: number;
  at: string;
  /** The zone to store; the reader's own when absent. */
  tz?: string;
  intent?: components["schemas"]["IntentTime"];
}>;

/**
 * Rescheduling in one press: the composer's own moment picker, with a day and
 * a time of the sender's own under it.
 *
 * Only the time can change, because the approval is bound to the content.
 * The picker reads back through `scheduleFields`, as the composer does.
 */
export function RescheduleMenu({
  send,
  now,
  pending,
  waiting = false,
  onMove,
  onClose,
}: Readonly<{
  send: ScheduledSend;
  now: Date;
  /** This message's own move or undo is running. */
  pending: boolean;
  /** Another move is running. */
  waiting?: boolean;
  /** `from` is the message as it stood when the picker opened. */
  onMove: (move: Move, from: ScheduledSend) => void;
  /** The picker closed, `moved` when a save closed it. */
  onClose?: (moved: boolean) => void;
}>) {
  const readerZone = useViewerZone();
  const t = useT();
  const [open, setOpen] = useState(false);
  // The row as it stood when the picker opened: a save moves that version.
  const [opened, setOpened] = useState(send);
  const choiceZone = messageZone(send, readerZone);
  // The button refuses half a moment or a past one, which the server would 422.
  const choice = useMomentChoice(choiceZone, now);

  const move = (chosen: ScheduleFields) => {
    if (chosen.scheduled_at === undefined) return;
    onMove(
      {
        id: opened.id,
        version: opened.version,
        at: chosen.scheduled_at,
        tz: chosen.scheduled_tz,
        intent: chosen.scheduled_intent,
      },
      opened,
    );
    onClose?.(true);
    setOpen(false);
  };

  return (
    <Popover
      dialog
      variant="ghost"
      pending={pending}
      waiting={waiting}
      open={open}
      onOpenChange={(next) => {
        if (next) {
          setOpened(send);
          // An overdue message starts empty: its own time is in the past and
          // the button refuses it, so the sender chooses a new one.
          const overdue =
            new Date(send.scheduled_at).getTime() <= now.getTime();
          // The stored wall clock is read in its own zone only. Read in a
          // fallback zone, an unchanged prefill would move the message.
          const ownWall =
            send.scheduled_intent?.timezone === choiceZone
              ? send.scheduled_intent.wall_clock
              : undefined;
          const [shownDay, shownTime] = overdue
            ? []
            : (
                ownWall ?? localDateTimeValue(send.scheduled_at, choiceZone)
              ).split("T");
          choice.setDay(isoOrBlank(shownDay));
          choice.setTime(clockOrBlank(shownTime));
        } else {
          onClose?.(false);
        }
        setOpen(next);
      }}
      width="wide"
      align="end"
      label={
        <span data-reschedule-label>
          <Named
            word={t("sched.move")}
            name={t("sched.moveFor", { subject: send.subject })}
          />
        </span>
      }
    >
      <MomentPanel
        now={now}
        zone={choiceZone}
        choice={choice}
        pending={pending}
        waiting={waiting}
        onChoose={move}
      />
    </Popover>
  );
}

/**
 * The picker's panel: the presets, then a day and a time of the sender's own
 * and the button that saves them. `onChoose` hears the moment read in `zone`.
 */
export function MomentPanel({
  now,
  zone,
  choice,
  pending,
  waiting,
  onChoose,
}: Readonly<{
  now: Date;
  zone: string;
  choice: MomentChoice;
  pending: boolean;
  waiting: boolean;
  onChoose: (chosen: ScheduleFields) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const sentenceId = useId();
  return (
    // The panel is the surface in hand, so its save keeps its fill in a quiet row.
    <QuietVerbs quiet={false}>
      <MomentPicker
        now={now}
        zone={zone}
        waiting={pending || waiting}
        onPick={(local) => onChoose(scheduleFields(local, undefined, zone))}
      >
        <div className="momentpicker-custom">
          <MomentFields
            choice={choice}
            dayLabel={t("compose.scheduleDate")}
            timeLabel={t("compose.scheduleTime")}
          />
          {(choice.ready || choice.past) && (
            <p
              id={sentenceId}
              className="t-caption momentpicker-sentence"
              role="status"
            >
              {choice.ready && choice.fields.scheduled_at
                ? t("sched.willSend", {
                    when: momentInZone(
                      new Date(choice.fields.scheduled_at),
                      locale,
                      zone,
                      now,
                    ),
                  })
                : t("compose.schedulePast")}
            </p>
          )}
          <div className="momentpicker-commit">
            <Button
              variant="primary"
              disabled={!choice.ready}
              reasonId={choice.past ? sentenceId : undefined}
              pending={pending}
              waiting={waiting}
              onClick={() => {
                if (choice.ready) onChoose(choice.fields);
              }}
            >
              {t("sched.moveSave")}
            </Button>
          </div>
        </div>
      </MomentPicker>
    </QuietVerbs>
  );
}
