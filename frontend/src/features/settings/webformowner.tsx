// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Users } from "lucide-react";
import { useRecordOwnerOptions } from "../../components/assigneepicker";
import {
  EntityRef,
  OwnerName,
  RosterFailedLine,
  RosterPartialNote,
  useRosterPartial,
} from "../../components/entityref";
import { type RosterEntry, useRoster } from "../../components/roster";
import { Checkbox, Field } from "../../design-system/atoms";
import { Select, type SelectOption } from "../../design-system/select";
import { useT } from "../../i18n";
import { useDepartedName } from "../../lib/membernames";
import type { WebForm } from "./webformkinds";

// A team's option carries its id behind this prefix, since one list offers
// colleagues and teams and their ids look alike.
const TEAM_OPTION = "team:";

export type LeadDestination = Readonly<{
  ownerId: string;
  claimTeamId: string;
}>;

function destinationOf(option: string): LeadDestination {
  return option.startsWith(TEAM_OPTION)
    ? { ownerId: "", claimTeamId: option.slice(TEAM_OPTION.length) }
    : { ownerId: option, claimTeamId: "" };
}

// Who each new lead from the form goes to: a colleague, a team whose first
// taker gets it, or nobody. Any colleague may be named, since the installation
// writes the lead, not the one who set up the form. A saved owner the list does
// not hold stays chosen; one the server names as departed is shown as such,
// since their leads arrive unassigned.
function OwnerField({
  ownerId,
  claimTeamId,
  error,
  onChange,
}: Readonly<
  LeadDestination & {
    error?: string;
    onChange: (destination: LeadDestination) => void;
  }
>) {
  const t = useT();
  const { options, roster } = useRecordOwnerOptions();
  const teams = useRoster("team", true);
  const usersPartial = useRosterPartial("user", true);
  const teamsPartial = useRosterPartial("team", true);
  const departed = useDepartedName(ownerId || null);
  const unlisted =
    ownerId !== "" && !options.some((option) => option.value === ownerId);
  return (
    <div className="form-stack webform-part">
      <Field
        label={t("webForms.field.owner")}
        hint={t(
          claimTeamId === ""
            ? "webForms.field.ownerHint"
            : "webForms.field.claimTeamHint",
        )}
        error={error}
      >
        {(field) => (
          <Select
            {...field}
            options={[
              { value: "", label: t("webForms.field.ownerNone") },
              ...teamOptions(teams.data ?? [], claimTeamId, t),
              ...(unlisted
                ? [
                    {
                      value: ownerId,
                      label: departed
                        ? t("webForms.field.ownerGone", { name: departed })
                        : t("webForms.field.ownerKept"),
                    },
                  ]
                : []),
              ...options,
            ]}
            value={claimTeamId === "" ? ownerId : TEAM_OPTION + claimTeamId}
            onChange={(option) => onChange(destinationOf(option))}
          />
        )}
      </Field>
      <RosterFailedLine kind="team" roster={teams} />
      <RosterFailedLine kind="user" roster={roster} />
      <RosterPartialNote partial={usersPartial || teamsPartial} />
    </div>
  );
}

// The drawer's part on where new leads go. A handling plan decides who gets the
// work, so the owner field goes. A team still named stays on show, because its
// archive waits for this form. A team is always told, so only an owner can be
// told or not.
export function DestinationFields({
  form,
  draft,
  errors,
  onChange,
}: Readonly<{
  form?: Pick<WebForm, "claim_team_id" | "handling_automation_id">;
  draft: LeadDestination & Readonly<{ notifyOwner: boolean }>;
  errors: ReadonlyMap<string, string>;
  onChange: (
    patch: Partial<LeadDestination & { notifyOwner: boolean }>,
  ) => void;
}>) {
  const t = useT();
  const planned = Boolean(form?.handling_automation_id);
  return (
    <>
      {(!planned || form?.claim_team_id) && (
        <OwnerField
          ownerId={draft.ownerId}
          claimTeamId={draft.claimTeamId}
          error={errors.get("owner_id") ?? errors.get("claim_team_id")}
          onChange={onChange}
        />
      )}
      {(planned || draft.claimTeamId === "") && (
        <Field
          label={t("webForms.field.notifyOwner")}
          hint={t("webForms.field.notifyOwnerHint")}
        >
          {(field) => (
            <Checkbox
              {...field}
              checked={draft.notifyOwner}
              label={null}
              onChange={(event) =>
                onChange({ notifyOwner: event.target.checked })
              }
            />
          )}
        </Field>
      )}
    </>
  );
}

// The teams to choose from. A saved team the list has not named yet keeps an
// entry of its own, so the closed face never reads as unassigned.
function teamOptions(
  roster: readonly RosterEntry[],
  chosen: string,
  t: ReturnType<typeof useT>,
): SelectOption[] {
  const listed = roster.flatMap((team) =>
    "name" in team
      ? [
          {
            value: TEAM_OPTION + team.id,
            label: t("webForms.field.claimTeam", { team: team.name }),
            adornment: <Users aria-hidden />,
          },
        ]
      : [],
  );
  const known =
    chosen === "" || listed.some(({ value }) => value === TEAM_OPTION + chosen);
  return known
    ? listed
    : [
        {
          value: TEAM_OPTION + chosen,
          label: t("webForms.field.claimTeamKept"),
          adornment: <Users aria-hidden />,
        },
        ...listed,
      ];
}

// Where the form's new leads go. An inquiry-handling policy decides that for
// itself, and an owner who left is named as gone rather than as a destination.
export function FormOwnerCell({
  form,
}: Readonly<{
  form: Pick<WebForm, "owner_id" | "claim_team_id" | "handling_automation_id">;
}>) {
  const { owner_id: ownerId, claim_team_id: claimTeamId } = form;
  const handled = Boolean(form.handling_automation_id);
  const t = useT();
  const departed = useDepartedName(handled ? null : (ownerId ?? null));
  if (handled) {
    return <span>{t("inquiry.handling")}</span>;
  }
  if (claimTeamId) {
    return (
      <span>
        <EntityRef kind="team" id={claimTeamId} />
        {" · "}
        {t("webForms.row.claimTeam")}
      </span>
    );
  }
  if (departed) {
    return <span>{t("webForms.row.ownerLeft", { name: departed })}</span>;
  }
  return (
    <OwnerName ownerId={ownerId} unowned={t("webForms.field.ownerNone")} face />
  );
}
