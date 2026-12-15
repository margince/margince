// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { describedByIds } from "../../design-system/describedby";
import { QueryStates } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import {
  type SettingControlProps,
  SettingRow,
} from "../../design-system/settingrow";
import { Switch } from "../../design-system/switch";
import { identifierNumber } from "../../format/format";
import { useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import { useMe } from "../../lib/session";
import { useTeams, weekTeamsFor } from "./teams.queries";

type Delivery = components["schemas"]["BriefDelivery"];
type Control = (props: SettingControlProps) => ReactNode;

/** What one summaries row hands its `SettingRow`, so every row reads the same. */
export type SummaryRowProps = Readonly<{
  settings: Delivery;
  save: (patch: Delivery) => void;
  /** A yes-or-no answer is a `Switch`, so it writes when turned. */
  write: (patch: Delivery) => void;
  /** The answer still being written, which its switch shows as pending. */
  writing?: Delivery;
  /** Email is off: each row shows the value it holds and offers no control. */
  readOnly: boolean;
  refusalFor?: (field: keyof Delivery) => string | undefined;
}>;

/**
 * A row's answer: its control, or its value as words while email is off. A
 * control there would change mail that never goes out.
 */
export function answerOf(readOnly: boolean, value: string, control: Control) {
  return readOnly ? { value, control: null } : { control };
}

const weekdayKeys = [
  "delivery.weekday1",
  "delivery.weekday2",
  "delivery.weekday3",
  "delivery.weekday4",
  "delivery.weekday5",
  "delivery.weekday6",
  "delivery.weekday7",
] as const;
const scopeKeys = {
  personal: "delivery.scope.personal",
  team: "delivery.scope.team",
  combined: "delivery.scope.combined",
} as const;
const scopes = ["personal", "team", "combined"] as const;

/** Whether a morning with nothing to act on still gets the Morning brief. */
export function QuietDayRow({
  settings,
  write,
  writing,
  readOnly,
  refusalFor,
}: SummaryRowProps) {
  const t = useT();
  const quiet = settings.quiet_day_notice === true;
  return (
    <SettingRow
      label={t("delivery.quietLabel")}
      testId="delivery-quiet"
      description={readOnly ? undefined : t("delivery.quietHelp")}
      {...answerOf(
        readOnly,
        t(quiet ? "delivery.quietAlso" : "delivery.onlyUseful"),
        (control) => (
          <Switch
            label={t("delivery.quietLabel")}
            labelHidden
            describedBy={describedByIds(
              control["aria-describedby"],
              refusalFor?.("quiet_day_notice"),
            )}
            checked={quiet}
            pending={writing?.quiet_day_notice !== undefined}
            onChange={(next) => write({ quiet_day_notice: next })}
          />
        ),
      )}
    />
  );
}

/** The earliest weekday the Weekly review goes out. */
export function WeekdayRow({
  settings,
  save,
  readOnly,
  refusalFor,
}: SummaryRowProps) {
  const t = useT();
  const day = settings.weekly_delivery_day ?? 1;
  return (
    <SettingRow
      label={t("delivery.weekdayLabel")}
      testId="delivery-weekday"
      description={t("delivery.weekdayHelp")}
      {...answerOf(
        readOnly,
        t(weekdayKeys[day - 1] ?? "delivery.weekday1"),
        (control) => (
          <Select
            {...control}
            className="settingrow-measure"
            aria-describedby={describedByIds(
              control["aria-describedby"],
              refusalFor?.("weekly_delivery_day"),
            )}
            value={identifierNumber(day)}
            options={Array.from({ length: 7 }, (_, index) => ({
              value: String(index + 1),
              label: t(weekdayKeys[index] ?? "delivery.weekday1"),
            }))}
            onChange={(value) => {
              const picked = Number(value);
              if (picked >= 1 && picked <= 7)
                save({ weekly_delivery_day: picked });
            }}
          />
        ),
      )}
    />
  );
}

/** When every routine email goes out. */
function TimeRow({ settings, save, readOnly, refusalFor }: SummaryRowProps) {
  const t = useT();
  const legacyHour =
    settings.routine_delivery_time === undefined &&
    settings.delivery_hour_local !== undefined
      ? `${t("delivery.legacyTime")} ${String(settings.delivery_hour_local).padStart(2, "0")}:00`
      : undefined;
  const time =
    settings.routine_delivery_time ??
    (legacyHour === undefined ? "working" : "legacy");
  const timeOptions = [
    ...(legacyHour === undefined
      ? []
      : [{ value: "legacy", label: legacyHour }]),
    { value: "working", label: t("delivery.workingStart") },
    ...Array.from({ length: 24 }, (_, hour) => ({
      value: `${String(hour).padStart(2, "0")}:00`,
      label: `${String(hour).padStart(2, "0")}:00`,
    })),
  ];
  return (
    <SettingRow
      label={t("delivery.hourLabel")}
      testId="delivery-time"
      description={t(
        time === "legacy" ? "delivery.legacyHelp" : "delivery.scheduleHelp",
      )}
      {...answerOf(
        readOnly,
        timeOptions.find((option) => option.value === time)?.label ?? time,
        (control) => (
          <Select
            {...control}
            className="settingrow-measure"
            aria-describedby={describedByIds(
              control["aria-describedby"],
              refusalFor?.("routine_delivery_time"),
            )}
            value={time}
            options={timeOptions}
            onChange={(value) => {
              if (
                value === "working" ||
                /^(?:[01][0-9]|2[0-3]):00$/.test(value)
              )
                save({ routine_delivery_time: value });
            }}
          />
        ),
      )}
    />
  );
}

/** Whether the routine emails of one day arrive as one. */
function CombineRow({
  settings,
  write,
  writing,
  readOnly,
  refusalFor,
}: SummaryRowProps) {
  const t = useT();
  const combined = settings.combine_routine_email === true;
  return (
    <SettingRow
      label={t("delivery.combineLabel")}
      testId="delivery-combine"
      description={t("delivery.combineHelp")}
      {...answerOf(
        readOnly,
        t(combined ? "delivery.combined" : "delivery.separate"),
        (control) => (
          <Switch
            label={t("delivery.combineLabel")}
            labelHidden
            describedBy={describedByIds(
              control["aria-describedby"],
              refusalFor?.("combine_routine_email"),
            )}
            checked={combined}
            pending={writing?.combine_routine_email !== undefined}
            onChange={(next) => write({ combine_routine_email: next })}
          />
        ),
      )}
    />
  );
}

/** Whose work the routine emails cover. */
function ScopeRow({ settings, save, readOnly, refusalFor }: SummaryRowProps) {
  const t = useT();
  const selectedScope = settings.routine_mail_scope ?? "personal";
  return (
    <SettingRow
      label={t("delivery.scopeLabel")}
      testId="delivery-scope"
      {...answerOf(
        readOnly,
        t(labelFor(scopeKeys, selectedScope)),
        (control) => (
          <Select
            {...control}
            className="settingrow-measure"
            aria-describedby={describedByIds(
              control["aria-describedby"],
              refusalFor?.("routine_mail_scope"),
            )}
            value={selectedScope}
            options={scopes
              .filter(
                (scope) =>
                  scope === "personal" || settings.routine_mail_team_id,
              )
              .map((scope) => ({
                value: scope,
                label: t(labelFor(scopeKeys, scope)),
              }))}
            onChange={(value) => {
              const scope = scopes.find((candidate) => candidate === value);
              if (
                scope &&
                (scope === "personal" || settings.routine_mail_team_id)
              )
                save({ routine_mail_scope: scope });
            }}
          />
        ),
      )}
    />
  );
}

/** The team the routine emails cover when the scope includes one. */
function TeamRow({ settings, save, readOnly, refusalFor }: SummaryRowProps) {
  const t = useT();
  const me = useMe();
  const teams = useTeams();
  const selectedScope = settings.routine_mail_scope ?? "personal";
  const teamOptions = weekTeamsFor(teams.data ?? [], me.data).map((team) => ({
    value: team.id,
    label: team.name,
  }));
  const teamId = settings.routine_mail_team_id;
  // A saved team missing from the list is not "no team": it may be gone.
  const teamName = teamId
    ? (teamOptions.find((team) => team.value === teamId)?.label ??
      t("delivery.teamUnavailable"))
    : t("delivery.noTeam");
  return (
    <SettingRow
      label={t("teamweekly.pickTeam")}
      testId="delivery-team"
      description={t("delivery.teamHelp")}
      // A team list still loading, or one that failed, is not "no teams":
      // an empty picker would tell a lead they lead nobody.
      {...(teams.isSuccess
        ? answerOf(readOnly, teamName, (control) => (
            <Select
              {...control}
              className="settingrow-measure"
              aria-describedby={describedByIds(
                control["aria-describedby"],
                refusalFor?.("routine_mail_team_id"),
              )}
              value={settings.routine_mail_team_id ?? ""}
              placeholder={t("teamweekly.pickTeam")}
              options={[
                { value: "", label: t("delivery.noTeam") },
                ...teamOptions,
              ]}
              onChange={(value) => {
                if (value === "") {
                  save({
                    routine_mail_team_id: undefined,
                    clear_routine_mail_team: true,
                    ...(selectedScope === "personal"
                      ? null
                      : { routine_mail_scope: "personal" }),
                  });
                } else if (teamOptions.some((team) => team.value === value))
                  save({
                    routine_mail_team_id: value,
                    clear_routine_mail_team: undefined,
                  });
              }}
            />
          ))
        : {
            control: (
              <QueryStates
                query={teams}
                pendingLabel={t("teamweekly.pickTeam")}
                pendingLines={1}
              >
                {null}
              </QueryStates>
            ),
          })}
    />
  );
}

/** The rows every routine email shares: when, whether combined, and whose work. */
export function RoutineDeliveryRows(props: SummaryRowProps) {
  const me = useMe();
  // From /me, not the worklist: assembling the whole day to learn one answer
  // made this screen wait on the slowest read in the app.
  const reach = me.data?.team_week ?? "none";
  const selectedScope = props.settings.routine_mail_scope ?? "personal";
  return (
    <>
      <TimeRow {...props} />
      <CombineRow {...props} />
      {(reach !== "none" || selectedScope !== "personal") && (
        <>
          <ScopeRow {...props} />
          <TeamRow {...props} />
        </>
      )}
    </>
  );
}
