// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRecordOwnerOptions } from "../../components/assigneepicker";
import {
  RosterFailedLine,
  RosterPartialNote,
  useRosterPartial,
} from "../../components/entityref";
import { useRoster } from "../../components/roster";
import { SetPicker } from "../../design-system/setpicker";
import { listFormat } from "../../format/formatters";
import { type Translator, useLocale, useT } from "../../i18n";
import { useMemberSeats } from "../../lib/membernames";

// Who gets the form's new leads: nobody, one colleague who owns them right away,
// or several who are all told and share them out. Any colleague may be named,
// since the installation writes the lead, not the one who set up the form. A
// team can no longer be chosen; a form saved with one keeps it until colleagues
// replace it.
export function ColleaguesField({
  colleagues,
  claimTeamId,
  planned = false,
  idle,
  error,
  onChange,
}: Readonly<{
  colleagues: readonly string[];
  claimTeamId: string;
  /** A handling plan decides who gets the work, and nobody named here is told. */
  planned?: boolean;
  /** The saved colleagues who can take no lead now, as the server says. */
  idle: readonly string[];
  error?: string;
  onChange: (colleagues: readonly string[]) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const { options, roster } = useRecordOwnerOptions();
  const teams = useRoster("team", claimTeamId !== "");
  const partial = useRosterPartial("user", true);
  const seats = useMemberSeats(colleagues);
  const isGone = (id: string) =>
    idle.includes(id) || seats.get(id)?.departed === true;
  const nameOf = (id: string) =>
    seats.get(id)?.name ?? options.find(({ value }) => value === id)?.label;
  const labelOf = (id: string) => {
    const name = nameOf(id);
    if (name === undefined) return t("webForms.field.ownerKept");
    if (seats.get(id)?.departed) return t("ref.memberLeft", { name });
    return isGone(id) ? t("webForms.field.ownerIdle", { name }) : name;
  };
  const named = (ids: readonly string[]) =>
    listFormat(locale).format(ids.map((id) => nameOf(id) ?? labelOf(id)));
  // Everyone chosen keeps a row of their own, so nobody who is saved is out of
  // sight, whether the list still names them or not.
  const offered = [
    ...colleagues
      .filter((id) => isGone(id) || !options.some(({ value }) => value === id))
      .map((id) => ({ value: id, label: labelOf(id) })),
    ...options
      .filter(({ value }) => !(colleagues.includes(value) && isGone(value)))
      .map(({ value, label, keywords }) => ({
        value,
        label,
        detail: keywords?.[0],
      })),
  ];
  const team = teams.data?.find(({ id }) => id === claimTeamId);
  const teamLabel =
    team && "name" in team
      ? t("webForms.field.claimTeam", { team: team.name })
      : t("webForms.field.claimTeamKept");
  // Several colleagues share the leads out, and a single one owns them.
  const shared = colleagues.length > 1;
  const hint = () => {
    if (claimTeamId !== "") return t("webForms.field.claimTeamHint");
    if (planned && shared) return t("webForms.field.claimantsPlanned");
    if (planned && colleagues.length > 0) {
      return t("webForms.field.ownerPlanned");
    }
    return colleaguesHint(
      colleagues.filter((id) => !isGone(id)),
      colleagues.filter(isGone),
      named,
      t,
    );
  };
  return (
    <div className="form-stack webform-part">
      <SetPicker
        legend={t("webForms.field.owner")}
        options={
          claimTeamId === ""
            ? offered
            : [{ value: claimTeamId, label: teamLabel }, ...offered]
        }
        values={claimTeamId === "" ? colleagues : [claimTeamId]}
        onChange={(next) => onChange(next.filter((id) => id !== claimTeamId))}
        none={t("webForms.field.ownerNone")}
        addLabel={t("webForms.field.claimantsAdd")}
        searchLabel={t("webForms.field.claimantsSearch")}
        noMatch={t("webForms.field.claimantsNoMatch")}
        doneLabel={t("webForms.field.claimantsDone")}
        removeLabel={({ label }) =>
          t("webForms.field.claimantsRemove", { name: label })
        }
        hint={hint()}
        error={error}
      />
      {claimTeamId !== "" && <RosterFailedLine kind="team" roster={teams} />}
      <RosterFailedLine kind="user" roster={roster} />
      <RosterPartialNote partial={partial} />
    </div>
  );
}

// What happens to a new lead, for the colleagues chosen right now.
function colleaguesHint(
  live: readonly string[],
  gone: readonly string[],
  named: (ids: readonly string[]) => string,
  t: Translator,
): string {
  if (gone.length > 0) {
    return live.length === 0
      ? t("webForms.field.claimantsAllGone")
      : t("webForms.field.claimantsSomeGone", {
          gone: named(gone),
          live: named(live),
        });
  }
  if (live.length === 0) return t("webForms.field.ownerNoneHint");
  if (live.length > 1) return t("webForms.field.claimantsHint");
  return t("webForms.field.ownerHint");
}
