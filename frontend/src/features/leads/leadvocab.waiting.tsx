// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { useRecordOwnerOptions } from "../../components/assigneepicker";
import { useRosterHint, useRosterPartial } from "../../components/entityref";
import { describedByIds } from "../../design-system/describedby";
import { Select } from "../../design-system/select";
import { SettingRow } from "../../design-system/settingrow";
import { Switch } from "../../design-system/switch";
import { lockReasonOr } from "../../format/settinglocks";
import { useT } from "../../i18n";
import type { LeadSettings } from "./leadhandling";

type Patch = components["schemas"]["UpdateLeadSettingsRequest"];

type WaitingRowProps = Readonly<{
  settings: LeadSettings;
  save: (patch: Patch) => void;
  saving: boolean;
  canEdit: boolean;
  readOnly?: string;
  /** The id of the card's refusal while this row's own write was refused. */
  refusalId?: string;
}>;

/** Whether nights, weekends and days off count towards the target. */
export function BusinessHoursRow({
  settings,
  save,
  saving,
  canEdit,
  readOnly,
  refusalId,
}: WaitingRowProps) {
  const t = useT();
  return (
    <SettingRow
      label={t("leadHandling.businessHours")}
      description={t("leadHandling.businessHoursHint")}
      control={(control) => (
        <Switch
          describedBy={describedByIds(control["aria-describedby"], refusalId)}
          label={t("leadHandling.businessHours")}
          labelHidden
          checked={settings.first_response_business_hours}
          pending={saving}
          disabled={!canEdit || !settings.first_response_enabled}
          reason={lockReasonOr(
            settings.locks,
            "contacts.first_response_business_hours",
            t,
            readOnly,
          )}
          testId="lead-business-hours-switch"
          onChange={(next) => save({ first_response_business_hours: next })}
        />
      )}
    />
  );
}

const NOBODY = "";

/** The colleague who also hears of an overdue lead that nobody has. */
export function BackupRow({
  settings,
  save,
  saving,
  canEdit,
  readOnly,
  refusalId,
}: WaitingRowProps) {
  const t = useT();
  const { options, roster } = useRecordOwnerOptions();
  const rosterHint = useRosterHint(roster, useRosterPartial("user", true));
  const locked = lockReasonOr(
    settings.locks,
    "contacts.unassigned_escalation_user_id",
    t,
    readOnly,
  );
  const hints = [t("leadHandling.backupHint"), rosterHint, locked];
  return (
    <SettingRow
      label={t("leadHandling.backup")}
      description={hints.filter(Boolean).join(" ")}
      control={(control) => (
        <Select
          {...control}
          className="settingrow-measure"
          aria-describedby={describedByIds(
            control["aria-describedby"],
            refusalId,
          )}
          testId="lead-backup"
          disabled={
            !canEdit ||
            !settings.first_response_enabled ||
            saving ||
            locked !== undefined
          }
          value={settings.unassigned_escalation_user_id ?? NOBODY}
          options={[
            { value: NOBODY, label: t("leadHandling.backupNobody") },
            ...options,
          ]}
          onChange={(picked) =>
            save({
              unassigned_escalation_user_id: picked === NOBODY ? null : picked,
            })
          }
        />
      )}
    />
  );
}
