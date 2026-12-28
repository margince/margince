// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { EntityRef, OwnerName } from "../../components/entityref";
import { Checkbox, Field } from "../../design-system/atoms";
import { AvatarStack } from "../../design-system/avatarstack";
import { CellStack } from "../../design-system/cellstack";
import { formatNumber } from "../../format/format";
import { listFormat } from "../../format/formatters";
import { useLocale, usePlural, useT } from "../../i18n";
import { useMemberAvatars, useMemberSeats } from "../../lib/membernames";
import { ColleaguesField } from "./webformcolleagues";
import type { WebForm } from "./webformkinds";

export type LeadDestination = Readonly<{
  colleagues: readonly string[];
  claimTeamId: string;
}>;

// The drawer's part on where new leads go. A handling plan decides who gets the
// work, so the colleagues field goes. Anybody still named stays on show, because
// removing a colleague or archiving a team waits for this form. Whoever hands leads out is always told, so only a single owner can be
// told or not.
export function DestinationFields({
  form,
  draft,
  errors,
  onChange,
}: Readonly<{
  form?: Pick<
    WebForm,
    | "claim_team_id"
    | "claimant_ids"
    | "handling_automation_id"
    | "idle_owner_ids"
    | "owner_id"
  >;
  draft: LeadDestination & Readonly<{ notifyOwner: boolean }>;
  errors: ReadonlyMap<string, string>;
  onChange: (
    patch: Partial<LeadDestination & { notifyOwner: boolean }>,
  ) => void;
}>) {
  const t = useT();
  const planned = Boolean(form?.handling_automation_id);
  const namesSomebody = Boolean(
    form?.owner_id || form?.claim_team_id || form?.claimant_ids?.length,
  );
  const handsOut = draft.claimTeamId !== "" || draft.colleagues.length > 1;
  // Somebody the saved form always tells should not go quiet by becoming its one
  // owner.
  const alwaysTold = Boolean(form?.claim_team_id || form?.claimant_ids?.length);
  const setColleagues = (colleagues: readonly string[]) =>
    onChange({
      colleagues,
      claimTeamId: "",
      ...(!planned && alwaysTold && handsOut && colleagues.length === 1
        ? { notifyOwner: true }
        : {}),
    });
  return (
    <>
      {(!planned || namesSomebody) && (
        <ColleaguesField
          colleagues={draft.colleagues}
          claimTeamId={draft.claimTeamId}
          planned={planned}
          idle={form?.idle_owner_ids ?? []}
          error={
            errors.get("claimant_ids") ??
            errors.get("owner_id") ??
            errors.get("claim_team_id")
          }
          onChange={setColleagues}
        />
      )}
      {(planned || !handsOut) && (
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

// Where the form's new leads go. An inquiry-handling policy decides that for
// itself, and a colleague who can take no lead is named as such rather than as a
// destination.
export function FormOwnerCell({
  form,
}: Readonly<{
  form: Pick<
    WebForm,
    | "owner_id"
    | "claim_team_id"
    | "claimant_ids"
    | "idle_owner_ids"
    | "handling_automation_id"
  >;
}>) {
  const t = useT();
  if (form.handling_automation_id) {
    return <span>{t("inquiry.handling")}</span>;
  }
  if (form.claim_team_id) {
    return (
      <span>
        <EntityRef kind="team" id={form.claim_team_id} />
        {" · "}
        {t("webForms.row.claimTeam")}
      </span>
    );
  }
  const colleagues = form.owner_id
    ? [form.owner_id]
    : (form.claimant_ids ?? []);
  if (colleagues.length === 0) {
    return (
      <OwnerName ownerId={null} unowned={t("webForms.field.ownerNone")} face />
    );
  }
  return (
    <ColleaguesCell colleagues={colleagues} idle={form.idle_owner_ids ?? []} />
  );
}

function ColleaguesCell({
  colleagues,
  idle,
}: Readonly<{ colleagues: readonly string[]; idle: readonly string[] }>) {
  const t = useT();
  const { locale } = useLocale();
  const plural = usePlural();
  const seats = useMemberSeats(colleagues);
  const photos = useMemberAvatars(colleagues);
  const and = listFormat(locale);
  const gone = colleagues.filter(
    (id) => idle.includes(id) || seats.get(id)?.departed,
  );
  const live = colleagues.filter((id) => !gone.includes(id));
  const reasons = and.format(
    gone.flatMap((id) => {
      const seat = seats.get(id);
      if (!seat) return [];
      const key = seat.departed
        ? "webForms.row.ownerLeft"
        : "webForms.row.ownerIdle";
      return [t(key, { name: seat.name })];
    }),
  );
  const [first] = live;
  if (first === undefined) {
    return (
      <span>
        {reasons === ""
          ? t("webForms.row.nobodyLeft")
          : t("webForms.row.ownerNobody", { reasons })}
      </span>
    );
  }
  if (colleagues.length === 1) {
    return (
      <OwnerName ownerId={first} unowned={t("webForms.field.ownerNone")} face />
    );
  }
  const names = live.flatMap((id) => seats.get(id)?.name ?? []);
  let shown = and.format(names);
  if (names.length < live.length) {
    // Names still on their way, or a read that failed.
    shown = plural("webForms.row.claimantsCount", live.length, {
      count: formatNumber(live.length, locale),
    });
  } else if (live.length > 2) {
    shown = plural("webForms.row.claimantsMore", live.length - 1, {
      name: names[0] ?? "",
      count: formatNumber(live.length - 1, locale),
    });
  }
  return (
    <CellStack>
      <span className="webform-colleagues">
        <AvatarStack
          max={3}
          contacts={live.map((id) => ({
            identity: id,
            name: seats.get(id)?.name ?? "",
            photo: photos.get(id),
          }))}
        />
        {shown}
      </span>
      <span className="t-caption">
        {plural("webForms.row.claimants", live.length)}
        {reasons && ` · ${reasons}`}
      </span>
    </CellStack>
  );
}
