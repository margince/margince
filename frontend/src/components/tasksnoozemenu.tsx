// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ActionGlyph } from "../design-system/actionicons";
import { Button, OverflowMenu } from "../design-system/atoms";
import { middayInstant } from "../format/calendarday";
import { formatDayMonthNearYear } from "../format/format";
import { useNow } from "../format/now";
import { type Locale, useLocale, useT } from "../i18n";
import { useTaskDueClocks } from "../lib/companyzone";
import { currentDueFields, useMoveTask } from "./taskduedatepick";
import {
  type SnoozeChoice,
  snoozeChoices,
  type TaskDeadline,
} from "./tasksnooze";
import type { useTaskUpdate } from "./taskwrite";

const MINUTE_MS = 60_000;

/** The task a snooze menu moves, at the version the reader sees. */
export type SnoozableTask = TaskDeadline &
  Readonly<{ id: string; subject: string; version: number | undefined }>;

type SnoozeProps = Readonly<{
  task: SnoozableTask;
  update: ReturnType<typeof useTaskUpdate>;
  /** Opens the caller's `TaskDueDatePick`. */
  onPick: () => void;
}>;

/**
 * A task row's snooze: a day on, a week on, or a date to pick. A task with no
 * date reads "Set date" on the same menu.
 */
export function TaskSnoozeMenu(props: SnoozeProps) {
  const t = useT();
  const { task, update } = props;
  const { subject } = task;
  const face = task.due_at
    ? { label: t("tasks.snoozeNamed", { subject }) }
    : {
        label: t("tasks.setDateNamed", { subject }),
        word: t("tasks.setDate"),
        text: t("tasks.setDate"),
        face: "button" as const,
      };
  return (
    <OverflowMenu
      {...face}
      icon={<ActionGlyph action="snooze" />}
      glyphs="none"
      pending={update.isPending && update.variables?.id === task.id}
    >
      <SnoozeLines {...props} />
    </OverflowMenu>
  );
}

function SnoozeLines({ task, update, onPick }: SnoozeProps) {
  const t = useT();
  const { locale } = useLocale();
  const dueClocks = useTaskDueClocks();
  const now = new Date(useNow(MINUTE_MS));
  const move = useMoveTask(update);
  const hasTime = task.due_has_time === true;
  // A date with no time is the company's day, so its next day is too.
  const zone = dueClocks(hasTime, task.due_intent).day;
  return (
    <>
      {snoozeChoices(task, zone, now).map((choice) => (
        <Button
          key={choice.key}
          disabled={update.isPending}
          onClick={() =>
            void move({
              id: task.id,
              version: task.version,
              to: choice.to,
              back: currentDueFields(
                task.due_at,
                hasTime,
                zone,
                task.due_intent,
              ),
            })
          }
        >
          {t(`tasks.snoozeTo.${choice.key}`, {
            when: dayWord(choice, locale),
          })}
        </Button>
      ))}
      <Button disabled={update.isPending} onClick={onPick}>
        {t("tasks.snoozeTo.pick")}
      </Button>
    </>
  );
}

// "Sat 2 Jan". The words beside it say how far off it is, so it needs no year.
function dayWord({ day, zone }: SnoozeChoice, locale: Locale): string {
  const at = middayInstant(day, zone);
  return formatDayMonthNearYear(at, locale, zone, new Date(at), true);
}
